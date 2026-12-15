package spec

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/hookio"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/skilldoc"
)

// MaxSkillBodyChars is the line for the body of a SKILL.md or an agent definition (frontmatter stripped, UTF-8
// characters): a body of more characters than this is too long. This is the only place the line is written down.
const MaxSkillBodyChars = 4500

// WarnAgentsBytes and MaxAgentsBytes are the byte-size budgets for root and subdirectory AGENTS.md files:
// over 6 KB emits a warning; over 8 KB fails the lint.
const (
	WarnAgentsBytes = 6 * 1024
	MaxAgentsBytes  = 8 * 1024
)

const idealoopPlugin = "idea-loop"

// adapterLayer lists the files that may spell out `gh` / `git` commands: the adapter layer, the one place that says
// how an operation is done on one tracker or host. Paths are relative to the idea-loop plugin root; each carries the
// reason it is on the list. Judged by the current tree, as no-project-leak.test.mjs and runtime-tripwire.test.mjs
// judge theirs: a file whose whole job is to name those commands is exempt, a file that merely uses one is not.
var adapterLayer = map[string]string{
	"skills/engineering/issues/references/github.md":         "how each issue operation is done on GitHub: the adapter of the issues skill",
	"skills/engineering/setup/references/issue-tracker.md":   "the template of a project's ISSUE_TRACKER.md: it names the tracker's commands",
	"skills/engineering/setup/references/preflight-table.md": "the template of the preflight table: it names the host commands that probe a setup",
	"skills/engineering/setup/references/development.md":     "the template of a project's DEVELOPMENT.md: it names the git commands of a worktree's setup",
}

var (
	skillFile    = regexp.MustCompile(`(^|/)skills/(.+/)?SKILL\.md$`)
	skillRefFile = regexp.MustCompile(`(^|/)skills/.+/references/.+\.md$`)
	agentFile    = regexp.MustCompile(`(^|/)agents/[^/]+\.md$`)
	agentsFile   = regexp.MustCompile(`(^|/)AGENTS\.md$`)
	skillDocFile = regexp.MustCompile(`(^|/)skills/.+\.md$`)
	// pluginRefFile is a Markdown file under a references/ directory; it is a plugin-level reference only when that
	// references/ sits right under a plugin root, which linkScope checks.
	pluginRefFile = regexp.MustCompile(`(^|/)references/.+\.md$`)
	inlineCode    = regexp.MustCompile("`([^`\n]+)`")
	fenceOpen     = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
	refLinkDef    = regexp.MustCompile(`^[ ]{0,3}\[[^\]]+\]:[ \t]+(.+)$`)
	uriScheme     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	// hostCommand is an inline code span that starts as a `gh <subcommand>` or `git <subcommand>` command. Options
	// (each with at most one value: `-C <dir>`, `--repo <repo>`, `-c k=v`, `--no-pager`) may sit between the command
	// name and the subcommand, as in `git -C <dir> pull`; options with nothing after them (`git --version`) are not.
	hostCommand = regexp.MustCompile(`^(?:gh|git)(?: +-{1,2}[A-Za-z][\w-]*(?:=\S+)?(?: +[^\s-]\S*)?)* +[a-z]`)
)

// IsLintedFile: is this path a SKILL.md under a skills/ directory, or an agent definition directly under agents/?
// Reference files (IsLinkOnlyFile) and AGENTS.md (IsAgentsFile) have checks of their own; CLAUDE.md has none.
func IsLintedFile(path string) bool {
	p := filepath.ToSlash(path)
	return skillFile.MatchString(p) || agentFile.MatchString(p)
}

// IsAgentsFile reports whether path is a root or subdirectory AGENTS.md file.
func IsAgentsFile(path string) bool {
	return agentsFile.MatchString(filepath.ToSlash(path))
}

// IsSkillRefFile reports whether path is a Markdown reference file under a skill's references/ directory.
func IsSkillRefFile(path string) bool {
	return skillRefFile.MatchString(filepath.ToSlash(path))
}

func isSkillFile(path string) bool {
	return skillFile.MatchString(filepath.ToSlash(path))
}

func isAgentFile(path string) bool {
	return agentFile.MatchString(filepath.ToSlash(path))
}

// IsLinkOnlyFile: is this path a Markdown file the lint checks for broken relative links and nothing else, a skill's
// reference (or any other Markdown file under skills/ that is not a SKILL.md) or a plugin-level reference? These are
// allowed to be long and some of them name host commands on purpose, so the length line and the inline-command
// tripwire are not theirs. By name only; linkScope decides whether the file is really in scope.
func IsLinkOnlyFile(path string) bool {
	p := filepath.ToSlash(path)
	if isSkillFile(p) {
		return false
	}
	return skillDocFile.MatchString(p) || pluginRefFile.MatchString(p)
}

// Problem is one thing the lint found in a file: the sentence to say, and where.
type Problem struct {
	File string
	Line int // 0 for a whole-file problem
	Warn bool
	Text string
}

// pluginRootOf is the nearest directory at or above the file's own directory that is a plugin (has
// .claude-plugin/plugin.json), with the plugin's name; "" when there is none.
func pluginRootOf(path string) (root, name string) {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		raw, err := os.ReadFile(filepath.Join(dir, ".claude-plugin", "plugin.json"))
		if err == nil {
			var pj struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(raw, &pj)
			return dir, pj.Name
		}
		if filepath.Dir(dir) == dir {
			return "", ""
		}
	}
}

func realPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

func within(dir, path string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// lintScope says whether the file is one the lint covers, and which plugin it belongs to. A file is covered when it
// is a SKILL.md or an agent definition and sits either under home (the directory `dyna home` knows), or, for the
// time before the projects have moved into home, under a plugin root. Anything else is let through silently.
func lintScope(path, homeDir string) (ok bool, pluginRoot, pluginName string) {
	if !IsLintedFile(path) {
		return false, "", ""
	}
	real := realPath(path)
	if root, name := pluginRootOf(real); root != "" {
		return true, root, name
	}
	if homeDir != "" && within(realPath(homeDir), real) {
		return true, "", ""
	}
	return false, "", ""
}

func linkScope(path, homeDir string) (ok bool, pluginRoot string) {
	if !IsLinkOnlyFile(path) {
		return false, ""
	}
	real := realPath(path)
	if root, _ := pluginRootOf(real); root != "" {
		rel, err := filepath.Rel(root, real)
		if err != nil {
			return false, ""
		}
		rel = filepath.ToSlash(rel)
		if skillDocFile.MatchString(rel) || strings.HasPrefix(rel, "references/") {
			return true, root
		}
		return false, ""
	}
	if homeDir != "" && within(realPath(homeDir), real) {
		if skillDocFile.MatchString(filepath.ToSlash(path)) {
			return true, ""
		}
	}
	return false, ""
}

// LintText is what the lint says about the text of one file. relToPlugin is the file's path under the plugin root,
// which tells the adapter layer from other files; inIdeaLoop switches the inline-command tripwire on.
func LintText(display, text, relToPlugin string, inIdeaLoop bool) []Problem {
	var out []Problem
	body := skilldoc.Body(text)
	if n := skilldoc.Chars(text); n > MaxSkillBodyChars {
		out = append(out, Problem{File: display, Text: fmt.Sprintf("%s 主体 %d 字，线 %d。调 idea-loop:writing-for-agents 精简这份文件", display, n, MaxSkillBodyChars)})
	}
	if !inIdeaLoop {
		return out
	}
	if _, adapter := adapterLayer[relToPlugin]; adapter {
		return out
	}
	// the frontmatter is not body, so its allowed-tools line is never scanned; the line numbers are the file's
	first := strings.Count(text[:len(text)-len(body)], "\n") + 1
	fenced := false
	for i, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced || strings.Contains(line, "坑") {
			continue
		}
		for _, m := range inlineCode.FindAllStringSubmatch(line, -1) {
			cmd := strings.TrimSpace(m[1])
			if hostCommand.MatchString(cmd) {
				out = append(out, Problem{File: display, Line: first + i, Text: fmt.Sprintf("%s:%d 写了行内命令 %s。调 idea-loop:writing-for-agents，照它的命令归类改写；确实是坑就在同一行标「坑」", display, first+i, cmd)})
			}
		}
	}
	return out
}

// LintAgentsBytes checks the byte-size budget of an AGENTS.md file: >6 KB warns, >8 KB fails.
func LintAgentsBytes(display string, size int) []Problem {
	if size > MaxAgentsBytes {
		return []Problem{{
			File: display,
			Text: fmt.Sprintf("%s 体积 %d 字节（%.1f KB），上限 %d 字节（8 KB）。按三分类精简（删代码复述与可机械检查规则，只留不可自动化约束）", display, size, float64(size)/1024, MaxAgentsBytes),
		}}
	}
	if size > WarnAgentsBytes {
		return []Problem{{
			File: display,
			Warn: true,
			Text: fmt.Sprintf("警告: %s 体积 %d 字节（%.1f KB），超告警线 %d 字节（6 KB），上限 %d 字节（8 KB）。把细节挪到参考文档或子目录，保留不可自动化规则", display, size, float64(size)/1024, WarnAgentsBytes, MaxAgentsBytes),
		}}
	}
	return nil
}

type mdLink struct {
	line   int
	target string
}

// LintMarkdownLinks checks relative Markdown links (inline links/images and reference definitions) in text,
// banning file: URIs, reporting targets that do not exist on disk, and (when pluginRoot != "") reporting targets
// that resolve (after symlink expansion) outside pluginRoot.
func LintMarkdownLinks(display, filePath, text, pluginRoot string) []Problem {
	baseDir := filepath.Dir(filePath)
	realRoot := ""
	if pluginRoot != "" {
		realRoot = realPath(pluginRoot)
	}
	var out []Problem
	for _, l := range extractMarkdownLinks(text) {
		trimmed := strings.TrimSpace(l.target)
		if strings.HasPrefix(strings.ToLower(trimmed), "file:") {
			out = append(out, Problem{
				File: display,
				Line: l.line,
				Text: fmt.Sprintf("%s:%d 禁止使用 file: 链接 %s", display, l.line, l.target),
			})
			continue
		}
		rel, ok := relativeTargetPath(l.target)
		if !ok {
			continue
		}
		resolved := filepath.Join(baseDir, filepath.FromSlash(rel))
		if _, err := os.Stat(resolved); err != nil {
			out = append(out, Problem{
				File: display,
				Line: l.line,
				Text: fmt.Sprintf("%s:%d 断链 %s（目标不存在）", display, l.line, l.target),
			})
			continue
		}
		if realRoot != "" {
			realTarget := realPath(resolved)
			if realTarget != realRoot && !within(realRoot, realTarget) {
				out = append(out, Problem{
					File: display,
					Line: l.line,
					Text: fmt.Sprintf("%s:%d 链接越出插件根目录 %s", display, l.line, l.target),
				})
			}
		}
	}
	return out
}

func extractMarkdownLinks(text string) []mdLink {
	body := skilldoc.Body(text)
	first := strings.Count(text[:len(text)-len(body)], "\n") + 1
	var out []mdLink
	fence := ""
	for i, line := range strings.Split(body, "\n") {
		if fence != "" {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if m := fenceOpen.FindStringSubmatch(line); m != nil {
			fence = m[1]
			continue
		}
		lineNum := first + i
		if m := refLinkDef.FindStringSubmatch(line); m != nil {
			if target := parseRefTarget(m[1]); target != "" {
				out = append(out, mdLink{line: lineNum, target: target})
			}
			continue
		}
		clean := stripInlineCode(line)
		for _, target := range inlineLinkTargets(clean) {
			out = append(out, mdLink{line: lineNum, target: target})
		}
	}
	return out
}

// stripInlineCode blanks backtick code spans so links inside inline code are skipped, while preserving
// backticked link labels such as [`ref`](references/a.md) where brackets sit outside the backticks.
func stripInlineCode(line string) string {
	if !strings.Contains(line, "`") {
		return line
	}
	var sb strings.Builder
	rs := []rune(line)
	for i := 0; i < len(rs); {
		if rs[i] != '`' {
			sb.WriteRune(rs[i])
			i++
			continue
		}
		j := i
		for j < len(rs) && rs[j] == '`' {
			j++
		}
		n := j - i
		closeAt := -1
		for k := j; k < len(rs); {
			if rs[k] != '`' {
				k++
				continue
			}
			e := k
			for e < len(rs) && rs[e] == '`' {
				e++
			}
			if e-k == n {
				closeAt = e
				break
			}
			k = e
		}
		if closeAt < 0 {
			for ; i < j; i++ {
				sb.WriteRune('`')
			}
			continue
		}
		sb.WriteString(strings.Repeat(" ", closeAt-i))
		i = closeAt
	}
	return sb.String()
}

// inlineLinkTargets extracts destinations from Markdown inline links/images `[text](dest)` on a single line.
func inlineLinkTargets(line string) []string {
	var out []string
	for i := 0; i+1 < len(line); i++ {
		if line[i] != ']' || line[i+1] != '(' {
			continue
		}
		if !hasUnescapedOpenBracket(line, i) {
			continue
		}
		target, end, ok := parseParenTarget(line, i+2)
		if !ok {
			continue
		}
		if target != "" {
			out = append(out, target)
		}
		i = end
	}
	return out
}

func hasUnescapedOpenBracket(line string, closeIdx int) bool {
	if isEscaped(line, closeIdx) {
		return false
	}
	depth := 0
	for j := closeIdx - 1; j >= 0; j-- {
		if isEscaped(line, j) {
			continue
		}
		if line[j] == ']' {
			depth++
		} else if line[j] == '[' {
			if depth == 0 {
				return true
			}
			depth--
		}
	}
	return false
}

func isEscaped(s string, idx int) bool {
	slashes := 0
	for i := idx - 1; i >= 0 && s[i] == '\\'; i-- {
		slashes++
	}
	return slashes%2 == 1
}

// parseParenTarget parses the destination inside `(...)` starting right after `(`.
// Returns the destination, the index of the closing `)`, and whether a closing `)` was found.
func parseParenTarget(line string, start int) (target string, closeIdx int, ok bool) {
	i := start
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return "", 0, false
	}
	if line[i] == '<' {
		j := i + 1
		for j < len(line) && line[j] != '>' {
			j++
		}
		if j >= len(line) {
			return "", 0, false
		}
		dest := strings.TrimSpace(line[i+1 : j])
		k := j + 1
		for k < len(line) && line[k] != ')' {
			k++
		}
		if k >= len(line) {
			return "", 0, false
		}
		return dest, k, true
	}
	depth := 0
	destEnd := -1
	for j := i; j < len(line); j++ {
		switch line[j] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				if destEnd < 0 {
					destEnd = j
				}
				return strings.TrimSpace(line[i:destEnd]), j, true
			}
			depth--
		case ' ', '\t':
			if destEnd < 0 && depth == 0 {
				destEnd = j
			}
		}
	}
	return "", 0, false
}

func parseRefTarget(rest string) string {
	s := strings.TrimSpace(rest)
	if s == "" {
		return ""
	}
	if s[0] == '<' {
		if end := strings.IndexByte(s[1:], '>'); end >= 0 {
			return strings.TrimSpace(s[1 : 1+end])
		}
		return ""
	}
	if sp := strings.IndexAny(s, " \t"); sp >= 0 {
		s = s[:sp]
	}
	return strings.TrimSpace(s)
}

// relativeTargetPath normalizes a raw Markdown link destination into a slash-separated relative file path.
// Returns ok=false for external URLs, anchors, absolute/home paths, or template placeholders.
func relativeTargetPath(raw string) (string, bool) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return "", false
	}
	if uriScheme.MatchString(t) ||
		strings.HasPrefix(t, "//") ||
		strings.HasPrefix(t, "#") ||
		strings.HasPrefix(t, "/") ||
		strings.HasPrefix(t, "~/") {
		return "", false
	}
	if strings.ContainsAny(t, "<>{}$*") {
		return "", false
	}
	if i := strings.IndexAny(t, "#?"); i >= 0 {
		t = t[:i]
	}
	if t == "" {
		return "", false
	}
	if unescaped, err := url.PathUnescape(t); err == nil {
		t = unescaped
	}
	return t, true
}

// repoRootOf walks up from start looking for a .git directory or file (worktree) and returns its parent directory.
func repoRootOf(start string) string {
	for dir := start; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
	}
}

func hasFileExt(base string) bool {
	if base == "" || base == "." || base == ".." {
		return false
	}
	dot := strings.LastIndexByte(base, '.')
	return dot > 0 && dot < len(base)-1
}

// normalizeBacktickToken strips surrounding punctuation and query/fragment suffixes from a whitespace-delimited
// token inside an inline backtick code span, returning ("", false) when it is not a candidate relative path.
func normalizeBacktickToken(raw string) (string, bool) {
	t := strings.Trim(raw, "'\"(),;[]")
	if t == "" {
		return "", false
	}
	if i := strings.IndexAny(t, "#?"); i >= 0 {
		t = t[:i]
	}
	if t == "" || !strings.Contains(t, "/") {
		return "", false
	}
	if uriScheme.MatchString(t) ||
		strings.HasPrefix(t, "//") ||
		strings.HasPrefix(t, "#") ||
		strings.HasPrefix(t, "/") ||
		strings.HasPrefix(t, "~/") ||
		strings.HasPrefix(t, "-") {
		return "", false
	}
	if strings.ContainsAny(t, "<>{}$*") {
		return "", false
	}
	isUpward := strings.HasPrefix(t, "../")
	if !isUpward {
		if strings.HasSuffix(t, "/") || !hasFileExt(filepath.Base(t)) {
			return "", false
		}
	}
	return t, true
}

// LintBacktickPaths scans inline backtick spans in the Markdown body (skipping fenced code blocks) for tokens
// that point to a concrete file (with extension) or start with ../, exist on disk relative to the current file,
// plugin root, or repository root, and resolve outside pluginRoot.
func LintBacktickPaths(display, filePath, text, pluginRoot string) []Problem {
	if pluginRoot == "" {
		return nil
	}
	realFile := realPath(filePath)
	fileDir := filepath.Dir(realFile)
	realRoot := realPath(pluginRoot)
	repoRoot := repoRootOf(realRoot)

	body := skilldoc.Body(text)
	first := strings.Count(text[:len(text)-len(body)], "\n") + 1
	var out []Problem
	fence := ""
	for i, line := range strings.Split(body, "\n") {
		if fence != "" {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if m := fenceOpen.FindStringSubmatch(line); m != nil {
			fence = m[1]
			continue
		}
		lineNum := first + i
		for _, m := range inlineCode.FindAllStringSubmatch(line, -1) {
			for _, field := range strings.Fields(m[1]) {
				tok, ok := normalizeBacktickToken(field)
				if !ok {
					continue
				}
				if backtickPathEscapes(tok, fileDir, realRoot, repoRoot) {
					out = append(out, Problem{
						File: display,
						Line: lineNum,
						Text: fmt.Sprintf("%s:%d 反引号路径越出插件根目录 %s", display, lineNum, tok),
					})
				}
			}
		}
	}
	return out
}

func backtickPathEscapes(tok, fileDir, realPluginRoot, repoRoot string) bool {
	bases := []string{fileDir, realPluginRoot}
	if repoRoot != "" && repoRoot != realPluginRoot {
		bases = append(bases, repoRoot)
	}
	relPath := filepath.FromSlash(tok)
	for _, base := range bases {
		cand := filepath.Join(base, relPath)
		if _, err := os.Stat(cand); err != nil {
			continue
		}
		realCand := realPath(cand)
		if realCand == realPluginRoot || within(realPluginRoot, realCand) {
			return false
		}
		return true
	}
	return false
}

// extractFrontmatter splits leading YAML frontmatter bounded by --- lines.
// Returns the raw YAML text inside the fence and true when a closing --- fence is present.
func extractFrontmatter(text string) (string, bool) {
	s := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return "", false
	}
	rest := s[len("---\n"):]
	if strings.HasPrefix(rest, "---") && (len(rest) == 3 || rest[3] == '\n') {
		return "", true
	}
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return "", false
	}
	after := idx + len("\n---")
	if after < len(rest) && rest[after] != '\n' {
		return "", false
	}
	return rest[:idx], true
}

var forbiddenPluginAgentFields = []string{"model", "effort", "tools"}

// LintFrontmatter validates YAML frontmatter for SKILL.md and agents/*.md files:
// valid YAML mapping, non-empty name and description, name matching the skill directory or agent filename,
// and (for plugin-internal agents) no model / effort / tools keys.
func LintFrontmatter(display, filePath, text string, inPlugin bool) []Problem {
	fmRaw, ok := extractFrontmatter(text)
	if !ok {
		return []Problem{{File: display, Text: fmt.Sprintf("%s 缺少 YAML frontmatter", display)}}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(fmRaw), &doc); err != nil {
		return []Problem{{File: display, Text: fmt.Sprintf("%s frontmatter 不是合法 YAML：%v", display, err)}}
	}
	var mapping *yaml.Node
	if len(doc.Content) > 0 {
		if doc.Content[0].Kind != yaml.MappingNode {
			return []Problem{{File: display, Text: fmt.Sprintf("%s frontmatter 必须是合法 YAML 键值对对象", display)}}
		}
		mapping = doc.Content[0]
	}
	fields := map[string]*yaml.Node{}
	if mapping != nil {
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			fields[mapping.Content[i].Value] = mapping.Content[i+1]
		}
	}
	var out []Problem
	nameVal := ""
	if n, exists := fields["name"]; exists && n.Kind == yaml.ScalarNode {
		nameVal = strings.TrimSpace(n.Value)
	}
	if nameVal == "" {
		out = append(out, Problem{File: display, Text: fmt.Sprintf("%s frontmatter 缺少非空 name 字段", display)})
	} else {
		wantName := ""
		if isSkillFile(filePath) {
			wantName = filepath.Base(filepath.Dir(filePath))
		} else if isAgentFile(filePath) {
			wantName = strings.TrimSuffix(filepath.Base(filePath), ".md")
		}
		if wantName != "" && nameVal != wantName {
			out = append(out, Problem{File: display, Text: fmt.Sprintf("%s frontmatter 的 name=%q 与路径期望 %q 不一致", display, nameVal, wantName)})
		}
	}
	descVal := ""
	if d, exists := fields["description"]; exists && d.Kind == yaml.ScalarNode {
		descVal = strings.TrimSpace(d.Value)
	}
	if descVal == "" {
		out = append(out, Problem{File: display, Text: fmt.Sprintf("%s frontmatter 缺少非空 description 字段", display)})
	}
	if inPlugin && isAgentFile(filePath) {
		for _, k := range forbiddenPluginAgentFields {
			if _, exists := fields[k]; exists {
				out = append(out, Problem{File: display, Text: fmt.Sprintf("%s 插件内 agent 定义禁止在 frontmatter 中写 %s（由启动方选择）", display, k)})
			}
		}
	}
	return out
}

// lintFile lints one file when it is in scope; checked says whether it was.
func lintFile(display, path, homeDir string) (problems []Problem, checked bool, err error) {
	if IsAgentsFile(path) {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, false, fmt.Errorf("读不到「%s」：%v", display, err)
		}
		root, _ := pluginRootOf(realPath(path))
		var out []Problem
		out = append(out, LintAgentsBytes(display, len(raw))...)
		out = append(out, LintMarkdownLinks(display, path, string(raw), root)...)
		return out, true, nil
	}
	if ok, root := linkScope(path, homeDir); ok {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, false, fmt.Errorf("读不到「%s」：%v", display, err)
		}
		text := string(raw)
		out := LintMarkdownLinks(display, path, text, root)
		if root != "" && skillDocFile.MatchString(filepath.ToSlash(path)) {
			out = append(out, LintBacktickPaths(display, path, text, root)...)
		}
		return out, true, nil
	}
	ok, root, name := lintScope(path, homeDir)
	if !ok {
		return nil, false, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("读不到「%s」：%v", display, err)
	}
	rel := ""
	if root != "" {
		if r, err := filepath.Rel(root, realPath(path)); err == nil {
			rel = filepath.ToSlash(r)
		}
	}
	text := string(raw)
	out := LintText(display, text, rel, name == idealoopPlugin)
	out = append(out, LintFrontmatter(display, path, text, root != "")...)
	out = append(out, LintMarkdownLinks(display, path, text, root)...)
	out = append(out, LintBacktickPaths(display, path, text, root)...)
	return out, true, nil
}

func skillLintCommand(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:           "skill-lint [file]...",
		Short:         "skill、agent 定义、参考文件与 AGENTS.md 的结构检查：SKILL.md / agent 定义主体超 4500 字、frontmatter 缺失/非法或 name 错配、插件内 agent 写 model/effort/tools 报；idea-loop 插件正文写行内 gh / git 命令报；插件内 skills/ 与 agents/ 反引号具体文件或 ../ 相对路径越出插件根报；AGENTS.md 超 6 KB 告警、超 8 KB 报；受检 Markdown 相对链接断链、越出插件根（含符号链接）与 file: 链接报（参考文件仅查链接与越界，--changed 时分支删了或挪了文件会再查全仓断链）；--hook 从 PostToolUse 事件取被写的文件，--changed <base-ref> 只查 <base-ref>...HEAD 里改到的",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().Bool("hook", false, "从标准输入读 PostToolUse 事件；有问题时退出码 2、报错写到 stderr，不在范围内或干净时静默")
	c.Flags().String("changed", "", "只查 <base-ref>...HEAD 里改到的（没删掉的）、在范围内的文件")
	registry.Mark(c, registry.CallerSession, "")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if hook, _ := cmd.Flags().GetBool("hook"); hook {
			return skillLintHook(cmd.InOrStdin(), d.out(), d.homeDir())
		}
		var files []lintTarget
		for _, a := range args {
			files = append(files, lintTarget{display: a, path: a})
		}
		base, _ := cmd.Flags().GetString("changed")
		if base != "" {
			changed, err := d.changedFiles(base)
			if err != nil {
				return err
			}
			files = append(files, changed...)
		}
		if len(files) == 0 && base == "" {
			return &nexterr.Exit{Code: 1, Msg: "用法：dyna spec skill-lint <文件>... | --changed <base-ref>（hook 里用 dyna spec skill-lint --hook，事件从标准输入读）"}
		}
		var all []Problem
		checked := 0
		for _, f := range files {
			lint := lintFile
			if f.linksOnly {
				lint = lintLinks
			}
			ps, ok, err := lint(f.display, f.path, d.homeDir())
			if err != nil {
				return &nexterr.Exit{Code: 1, Msg: err.Error()}
			}
			if ok {
				checked++
			}
			all = append(all, ps...)
		}
		out := d.out()
		hasErr := false
		warns := 0
		for _, p := range all {
			fmt.Fprintln(out, p.Text)
			if p.Warn {
				warns++
			} else {
				hasErr = true
			}
		}
		if hasErr {
			return &nexterr.Exit{Code: 1}
		}
		if warns > 0 {
			fmt.Fprintf(out, "ok: 查了 %d 份文件（%d 条警告）\n", checked, warns)
		} else {
			fmt.Fprintf(out, "ok: 查了 %d 份文件\n", checked)
		}
		return nil
	}
	return c
}

// lintTarget is a file to lint: the path it opens at, the name the report calls it, and whether only its relative
// links are checked (a file the branch did not change, looked at because the branch removed or moved something).
type lintTarget struct {
	display, path string
	linksOnly     bool
}

func lintLinks(display, path, homeDir string) (problems []Problem, checked bool, err error) {
	var root string
	if IsAgentsFile(path) {
		root, _ = pluginRootOf(realPath(path))
	} else if ok, r := linkScope(path, homeDir); ok {
		root = r
	} else if ok, r, _ := lintScope(path, homeDir); ok {
		root = r
	} else {
		return nil, false, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("读不到「%s」：%v", display, err)
	}
	return LintMarkdownLinks(display, path, string(raw), root), true, nil
}

func inScopeByName(f string) bool {
	return IsLintedFile(f) || IsAgentsFile(f) || IsLinkOnlyFile(f)
}

// changedFiles are the files <base-ref>...HEAD changed and did not delete, in scope by name; reported by their path
// in the repository. When the branch removed or renamed any file, a link pointing at the old path may now be broken
// in a file the branch never touched, so every other in-scope file in the tree is added for its links alone.
func (d Deps) changedFiles(base string) ([]lintTarget, error) {
	top, err := d.git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	top = strings.TrimSpace(top)
	raw, err := d.git("diff", "--name-only", "--diff-filter=d", base+"...HEAD")
	if err != nil {
		return nil, err
	}
	var out []lintTarget
	seen := map[string]bool{}
	for _, f := range strings.Split(raw, "\n") {
		if f != "" && inScopeByName(f) {
			seen[f] = true
			out = append(out, lintTarget{display: f, path: filepath.Join(top, f)})
		}
	}
	gone, err := d.git("diff", "--name-only", "--diff-filter=DR", base+"...HEAD")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(gone) == "" {
		return out, nil
	}
	tracked, err := d.git("-C", top, "ls-files")
	if err != nil {
		return nil, err
	}
	for _, f := range strings.Split(tracked, "\n") {
		if f != "" && !seen[f] && inScopeByName(f) {
			out = append(out, lintTarget{display: f, path: filepath.Join(top, f), linksOnly: true})
		}
	}
	return out, nil
}

// skillLintHook is the PostToolUse hook: the file a Write or Edit just wrote is linted when it is in scope, and the
// blocking problems go back to the model (stderr, exit 2). Silent for warnings, any other file, and an event it
// cannot read: this hook must never slow normal work down.
func skillLintHook(stdin io.Reader, stdout io.Writer, homeDir string) error {
	ev, ok := hookio.Parse(stdin)
	if !ok {
		return nil
	}
	path := ev.FilePath
	if path == "" {
		return ev.PostToolAllow(stdout)
	}
	problems, _, err := lintFile(path, path, homeDir)
	if err != nil || len(problems) == 0 {
		return ev.PostToolAllow(stdout)
	}
	var lines []string
	for _, p := range problems {
		if !p.Warn {
			lines = append(lines, p.Text)
		}
	}
	if len(lines) == 0 {
		return ev.PostToolAllow(stdout)
	}
	return ev.PostToolFeedback(stdout, strings.Join(lines, "\n"))
}
