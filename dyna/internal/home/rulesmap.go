package home

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"
)

const rulesMapFilename = "RULES_MAP.md"

// RulesMapReport is the result of CheckRulesMap.
type RulesMapReport struct {
	Enabled    bool     `json:"enabled"`
	OK         bool     `json:"ok"`
	RulesMap   string   `json:"rulesMap"`
	ProjectDir string   `json:"projectDir"`
	RepoDir    string   `json:"repoDir"`
	Rows       int      `json:"rows"`
	Problems   []string `json:"problems"`
}

// RulesMapOptions configures CheckRulesMap.
type RulesMapOptions struct {
	ProjectDir string
	RepoDir    string
	HasCommand func(words []string) bool
}

type rulesMapFrontmatter struct {
	GuardGlobs []string `yaml:"guard_globs"`
}

type rulesMapRow struct {
	line        int
	rule        string
	level       string
	enforcement string
	docLocation string
}

type hooksFile struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

var (
	tableSepRe      = regexp.MustCompile(`^\|(\s*:?-+:?\s*\|)+\s*$`)
	lineSuffixRe    = regexp.MustCompile(`:\d+(?:-\d+)?$`)
	trailingNoteRe  = regexp.MustCompile(`\s*[（(][^）)]*[）)]\s*$`)
	mdLinkSingleRe  = regexp.MustCompile(`^\[[^\]]*\]\(([^)]+)\)$`)
	brSplitRe       = regexp.MustCompile(`(?i)<br\s*/?>`)
	rulesMapSkipDir = map[string]bool{
		".git":         true,
		"node_modules": true,
		".tmp":         true,
		"dist":         true,
	}
)

// CheckRulesMap verifies a project's RULES_MAP.md against its code repository and project directory.
// When RULES_MAP.md does not exist, it returns Enabled=false and OK=true so projects without one are not blocked.
func CheckRulesMap(opts RulesMapOptions) (RulesMapReport, error) {
	mapPath := filepath.Join(opts.ProjectDir, rulesMapFilename)
	rep := RulesMapReport{
		RulesMap:   mapPath,
		ProjectDir: opts.ProjectDir,
		RepoDir:    opts.RepoDir,
		Problems:   []string{},
	}
	if !isFile(mapPath) {
		rep.Enabled = false
		rep.OK = true
		return rep, nil
	}
	rep.Enabled = true

	raw, err := os.ReadFile(mapPath)
	if err != nil {
		return rep, err
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	fm, body, bodyStartLine, err := parseRulesMapFrontmatter(text)
	if err != nil {
		rep.Problems = append(rep.Problems, fmt.Sprintf("frontmatter 解析失败：%v", err))
		rep.OK = false
		return rep, nil
	}

	rows, foundTable := parseRulesMapTables(body, bodyStartLine)
	if !foundTable {
		rep.Problems = append(rep.Problems, "未找到四列表头（规则 | 强制层级 | 强制手段 | 文档/散文位置）")
		rep.OK = false
		return rep, nil
	}
	rep.Rows = len(rows)

	registeredPaths := map[string]bool{}
	var registeredGlobs []string

	for _, row := range rows {
		for _, item := range splitCellItems(row.enforcement) {
			checkEnforcementItem(opts, row, item, registeredPaths, &registeredGlobs, &rep.Problems)
		}
		for _, item := range splitCellItems(row.docLocation) {
			checkDocLocationItem(opts, row, item, &rep.Problems)
		}
	}

	if len(fm.GuardGlobs) > 0 && opts.RepoDir != "" {
		missing, err := findUnregisteredGuards(opts.RepoDir, fm.GuardGlobs, registeredPaths, registeredGlobs)
		if err != nil {
			return rep, err
		}
		for _, rel := range missing {
			rep.Problems = append(rep.Problems, fmt.Sprintf("漏登：%s 匹配 guard_globs 但未登记在 %s 中", rel, rulesMapFilename))
		}
	}

	rep.OK = len(rep.Problems) == 0
	return rep, nil
}

func parseRulesMapFrontmatter(text string) (rulesMapFrontmatter, string, int, error) {
	var fm rulesMapFrontmatter
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return fm, text, 1, nil
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return fm, text, 1, nil
	}
	fmText := strings.Join(lines[1:end], "\n")
	if err := yaml.Unmarshal([]byte(fmText), &fm); err != nil {
		return fm, "", 1, err
	}
	return fm, strings.Join(lines[end+1:], "\n"), end + 2, nil
}

func parseRulesMapTables(body string, startLine int) ([]rulesMapRow, bool) {
	lines := strings.Split(body, "\n")
	var rows []rulesMapRow
	found := false

	for i := 0; i < len(lines); i++ {
		cells, ok := splitMarkdownRow(lines[i])
		if !ok || len(cells) != 4 {
			continue
		}
		if cells[0] != "规则" || cells[1] != "强制层级" || cells[2] != "强制手段" || cells[3] != "文档/散文位置" {
			continue
		}
		if i+1 >= len(lines) || !tableSepRe.MatchString(strings.TrimSpace(lines[i+1])) {
			continue
		}
		found = true
		i += 2
		for ; i < len(lines); i++ {
			trimmed := strings.TrimSpace(lines[i])
			if !strings.HasPrefix(trimmed, "|") {
				i--
				break
			}
			c, ok := splitMarkdownRow(trimmed)
			if !ok || len(c) < 4 {
				continue
			}
			rows = append(rows, rulesMapRow{
				line:        startLine + i,
				rule:        c[0],
				level:       c[1],
				enforcement: c[2],
				docLocation: c[3],
			})
		}
	}
	return rows, found
}

func splitMarkdownRow(line string) ([]string, bool) {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "|") || !strings.HasSuffix(s, "|") || len(s) < 2 {
		return nil, false
	}
	inner := s[1 : len(s)-1]
	var cells []string
	var cur strings.Builder
	escaped := false
	for _, r := range inner {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	if escaped {
		cur.WriteRune('\\')
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells, true
}

func isNoneCell(s string) bool {
	c := strings.TrimSpace(strings.Trim(s, "`"))
	return c == "" || c == "无" || c == "-" || c == "—" || c == "N/A" || c == "none"
}

func splitCellItems(cell string) []string {
	if isNoneCell(cell) {
		return nil
	}
	normalized := brSplitRe.ReplaceAllString(cell, "\n")
	parts := strings.FieldsFunc(normalized, func(r rune) bool {
		return r == '\n' || r == '、' || r == ',' || r == ';' || r == '；'
	})
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if !isNoneCell(p) {
			out = append(out, p)
		}
	}
	return out
}

func cleanRefToken(raw string) string {
	s := strings.TrimSpace(raw)
	s = trailingNoteRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	if m := mdLinkSingleRe.FindStringSubmatch(s); m != nil {
		s = strings.TrimSpace(m[1])
	}
	s = strings.Trim(s, "`")
	return strings.TrimSpace(s)
}

func checkEnforcementItem(opts RulesMapOptions, row rulesMapRow, raw string, registeredPaths map[string]bool, registeredGlobs *[]string, problems *[]string) {
	tok := cleanRefToken(raw)
	if isNoneCell(tok) {
		return
	}
	if strings.HasPrefix(tok, "dyna ") || tok == "dyna" {
		words := extractDynaCommandWords(tok)
		if len(words) == 0 {
			*problems = append(*problems, fmt.Sprintf("死引用（第 %d 行「%s」）：dyna 子命令「%s」格式无效", row.line, row.rule, tok))
			return
		}
		if words[0] == "self" && len(words) == 2 && (words[1] == "install" || words[1] == "upgrade") {
			return
		}
		if opts.HasCommand == nil || !opts.HasCommand(words) {
			*problems = append(*problems, fmt.Sprintf("死引用（第 %d 行「%s」）：dyna 子命令「%s」不存在", row.line, row.rule, tok))
		}
		return
	}

	rel := strings.TrimPrefix(tok, "repo:")
	filePart, frag, hasFrag := strings.Cut(rel, "#")
	filePart = lineSuffixRe.ReplaceAllString(strings.TrimSpace(filePart), "")
	filePart = strings.TrimPrefix(filepath.ToSlash(filePart), "./")

	if filepath.Base(filePart) == "hooks.json" {
		full := filepath.Join(opts.RepoDir, filepath.FromSlash(filePart))
		if !isFile(full) {
			*problems = append(*problems, fmt.Sprintf("死引用（第 %d 行「%s」）：钩子文件「%s」不存在", row.line, row.rule, tok))
			return
		}
		registeredPaths[filePart] = true
		if err := verifyHookEntry(full, frag, hasFrag); err != nil {
			*problems = append(*problems, fmt.Sprintf("死引用（第 %d 行「%s」）：插件钩子配置项「%s」%v", row.line, row.rule, tok, err))
		}
		return
	}

	if hasGlobMeta(filePart) {
		matched, err := repoHasGlobMatch(opts.RepoDir, filePart)
		if err != nil || !matched {
			*problems = append(*problems, fmt.Sprintf("死引用（第 %d 行「%s」）：强制手段通配路径「%s」未匹配任何文件", row.line, row.rule, tok))
			return
		}
		*registeredGlobs = append(*registeredGlobs, filePart)
		return
	}

	full := filepath.Join(opts.RepoDir, filepath.FromSlash(filePart))
	if !exists(full) {
		*problems = append(*problems, fmt.Sprintf("死引用（第 %d 行「%s」）：强制手段文件「%s」不存在", row.line, row.rule, tok))
		return
	}
	registeredPaths[filePart] = true
}

func extractDynaCommandWords(cmdLine string) []string {
	fields := strings.Fields(cmdLine)
	if len(fields) < 2 || fields[0] != "dyna" {
		return nil
	}
	var words []string
	for _, f := range fields[1:] {
		if strings.HasPrefix(f, "-") || strings.HasPrefix(f, "<") || strings.HasPrefix(f, "[") || strings.ContainsAny(f, "/\\$") {
			break
		}
		words = append(words, f)
	}
	return words
}

func verifyHookEntry(hooksPath, frag string, hasFrag bool) error {
	b, err := os.ReadFile(hooksPath)
	if err != nil {
		return fmt.Errorf("无法读取：%v", err)
	}
	var hf hooksFile
	if err := json.Unmarshal(b, &hf); err != nil {
		return fmt.Errorf("JSON 解析失败：%v", err)
	}
	if len(hf.Hooks) == 0 {
		return fmt.Errorf("不含 hooks 配置")
	}
	if !hasFrag || strings.TrimSpace(frag) == "" {
		return nil
	}
	event := frag
	needle := ""
	if idx := strings.IndexAny(frag, ":/"); idx >= 0 {
		event = strings.TrimSpace(frag[:idx])
		needle = strings.TrimSpace(frag[idx+1:])
	}
	groups, ok := hf.Hooks[event]
	if !ok || len(groups) == 0 {
		return fmt.Errorf("事件「%s」不存在", event)
	}
	if needle == "" {
		return nil
	}
	for _, g := range groups {
		if strings.Contains(g.Matcher, needle) {
			return nil
		}
		for _, h := range g.Hooks {
			if strings.Contains(h.Command, needle) {
				return nil
			}
		}
	}
	return fmt.Errorf("在事件「%s」中未找到匹配「%s」的钩子项", event, needle)
}

func checkDocLocationItem(opts RulesMapOptions, row rulesMapRow, raw string, problems *[]string) {
	tok := cleanRefToken(raw)
	if isNoneCell(tok) {
		return
	}
	scope := "either"
	rel := tok
	switch {
	case strings.HasPrefix(rel, "home:"):
		scope = "project"
		rel = strings.TrimPrefix(rel, "home:")
	case strings.HasPrefix(rel, "project:"):
		scope = "project"
		rel = strings.TrimPrefix(rel, "project:")
	case strings.HasPrefix(rel, "repo:"):
		scope = "repo"
		rel = strings.TrimPrefix(rel, "repo:")
	}
	filePart, _, _ := strings.Cut(rel, "#")
	filePart = lineSuffixRe.ReplaceAllString(strings.TrimSpace(filePart), "")
	filePart = strings.TrimPrefix(filepath.ToSlash(filePart), "./")
	if filePart == "" {
		return
	}

	var found bool
	switch scope {
	case "project":
		found = opts.ProjectDir != "" && exists(filepath.Join(opts.ProjectDir, filepath.FromSlash(filePart)))
	case "repo":
		found = opts.RepoDir != "" && exists(filepath.Join(opts.RepoDir, filepath.FromSlash(filePart)))
	default:
		inRepo := opts.RepoDir != "" && exists(filepath.Join(opts.RepoDir, filepath.FromSlash(filePart)))
		inProj := opts.ProjectDir != "" && exists(filepath.Join(opts.ProjectDir, filepath.FromSlash(filePart)))
		found = inRepo || inProj
	}
	if !found {
		*problems = append(*problems, fmt.Sprintf("死引用（第 %d 行「%s」）：文档/散文位置「%s」不存在", row.line, row.rule, tok))
	}
}

func hasGlobMeta(p string) bool {
	return strings.ContainsAny(p, "*?[")
}

func repoHasGlobMatch(repoDir, pattern string) (bool, error) {
	matched := false
	err := walkRepoFiles(repoDir, func(rel string) error {
		if matchGlob(pattern, rel) {
			matched = true
			return fs.SkipAll
		}
		return nil
	})
	return matched, err
}

func findUnregisteredGuards(repoDir string, globs []string, registeredPaths map[string]bool, registeredGlobs []string) ([]string, error) {
	var includes, excludes []string
	for _, g := range globs {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if strings.HasPrefix(g, "!") {
			excludes = append(excludes, strings.TrimPrefix(g, "!"))
		} else {
			includes = append(includes, g)
		}
	}
	if len(includes) == 0 {
		return nil, nil
	}

	var missing []string
	err := walkRepoFiles(repoDir, func(rel string) error {
		if !matchesAnyGlob(includes, rel) || matchesAnyGlob(excludes, rel) {
			return nil
		}
		if registeredPaths[rel] || matchesAnyGlob(registeredGlobs, rel) {
			return nil
		}
		missing = append(missing, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(missing)
	return missing, nil
}

func walkRepoFiles(repoDir string, fn func(rel string) error) error {
	return filepath.WalkDir(repoDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != repoDir && rulesMapSkipDir[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(repoDir, p)
		if err != nil {
			return err
		}
		return fn(filepath.ToSlash(rel))
	})
}

func matchesAnyGlob(globs []string, slashPath string) bool {
	for _, g := range globs {
		if matchGlob(g, slashPath) {
			return true
		}
	}
	return false
}

// matchGlob matches slash-separated paths against patterns supporting `*`, `?`, `[...]`, and `**`.
func matchGlob(pattern, name string) bool {
	patSegs := strings.Split(path.Clean(filepath.ToSlash(pattern)), "/")
	nameSegs := strings.Split(path.Clean(filepath.ToSlash(name)), "/")
	return matchSegments(patSegs, nameSegs)
}

func matchSegments(pat, name []string) bool {
	if len(pat) == 0 {
		return len(name) == 0
	}
	if pat[0] == "**" {
		if matchSegments(pat[1:], name) {
			return true
		}
		if len(name) > 0 {
			return matchSegments(pat, name[1:])
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], name[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(pat[1:], name[1:])
}

// hasCobraCommand reports whether words identify an existing subcommand under root.
func hasCobraCommand(root *cobra.Command, words []string) bool {
	if root == nil || len(words) == 0 {
		return false
	}
	cur := root
	for _, w := range words {
		var next *cobra.Command
		for _, child := range cur.Commands() {
			if child.Name() == w && child.Name() != "help" {
				next = child
				break
			}
		}
		if next == nil {
			return false
		}
		cur = next
	}
	return cur != root
}
