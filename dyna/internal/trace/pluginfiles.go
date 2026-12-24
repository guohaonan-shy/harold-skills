package trace

import (
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"strings"
)

// Which files of a plugin a run read, and which of its agents it started: what the replay runner asks of a run to
// know whether a change was used ("exercised"). The files are counted as paths inside the plugin, so a run that read
// them through the plugin cache, through a checkout, or through the project's own copy gives the same keys.

// PluginScope says where a plugin is, in the spellings a run's paths can have. The zero value is "no plugin asked
// about": no file is counted. A scope with no Roots is the same: RelDirs only add spellings to a plugin whose root was
// given, they never say a plugin was asked about by themselves.
type PluginScope struct {
	// Roots are absolute directories the plugin was loaded from (a plugin cache directory, a checkout's `idea-loop/`).
	// A Read of a path under one, or a Bash command naming one, counts.
	Roots []string
	// RelDirs are where the plugin sits relative to the project (`idea-loop`). Only with Roots given: a Bash command that
	// names a file under one as a project-relative path then also counts; a Read always has an absolute path, so it is
	// matched by Roots.
	RelDirs []string
	// files is what is under the roots (paths inside the plugin, `.git` left out), listed when the scope is made: a
	// Bash path with a wildcard counts the files of it that the wildcard points at, and fileSet lets extensionless
	// plugin files count as files rather than being dropped as directories.
	files   []string
	fileSet map[string]bool
}

func (p PluginScope) empty() bool { return len(p.Roots) == 0 }

// NewPluginScope tidies the spellings (no trailing slash; a root that exists also by its real path, since a run
// started under /tmp may report /private/tmp) and refuses what cannot be matched.
func NewPluginScope(roots, relDirs []string) (PluginScope, error) {
	var p PluginScope
	seen := map[string]bool{}
	add := func(dst *[]string, s string) {
		if !seen[s] {
			seen[s] = true
			*dst = append(*dst, s)
		}
	}
	for _, r := range roots {
		if !filepath.IsAbs(r) {
			return p, fmt.Errorf("--plugin-root 要绝对路径，拿到 %q", r)
		}
		clean := filepath.Clean(r)
		add(&p.Roots, clean)
		if real, err := filepath.EvalSymlinks(clean); err == nil && real != clean {
			add(&p.Roots, real)
		}
	}
	for _, d := range relDirs {
		clean := strings.Trim(filepath.ToSlash(filepath.Clean(d)), "/")
		if clean == "" || clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(d) {
			return p, fmt.Errorf("--plugin-rel-dir 要项目内的相对目录（如 idea-loop），拿到 %q", d)
		}
		add(&p.RelDirs, clean)
	}
	p.files = filesUnder(p.Roots)
	if len(p.files) > 0 {
		p.fileSet = make(map[string]bool, len(p.files))
		for _, f := range p.files {
			p.fileSet[f] = true
		}
	}
	return p, nil
}

func filesUnder(roots []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range roots {
		_ = filepath.WalkDir(r, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if e.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(r, p)
			if err != nil {
				return nil
			}
			if rel = filepath.ToSlash(rel); !seen[rel] {
				seen[rel] = true
				out = append(out, rel)
			}
			return nil
		})
	}
	return out
}

// pathChars stops at glob and expansion characters too, so a pattern or `$VAR` is never read as a file name.
const pathChars = "[^\\s'\"`;|&<>()*?$\\\\{}\\[\\]!]+"

// before keeps the tail of a longer path (`/other/idea-loop/…`) from counting as a path under the scope. It is the
// same rule as the replay runner's `namesRelativePath`.
const before = "(?:^|[\\s'\"`=(;|&<>]|\\./)"

// matchers: the one group of each regexp is the path under the directory a command names.
func (p PluginScope) matchers() []*regexp.Regexp {
	if p.empty() {
		return nil
	}
	var out []*regexp.Regexp
	for _, r := range p.Roots {
		out = append(out, regexp.MustCompile(before+regexp.QuoteMeta(r)+"/("+pathChars+")"))
	}
	for _, d := range p.RelDirs {
		out = append(out, regexp.MustCompile(before+regexp.QuoteMeta(d)+"/("+pathChars+")"))
	}
	return out
}

// tidyPath is a plugin-relative path without trailing sentence punctuation; "" when what is left is not a file
// (a directory or a glob that stops at its `*`: globsIn counts a glob). Extensionless files listed in p.fileSet
// are kept; when the root is absent (so p.fileSet is empty), only names with an extension are kept to avoid
// counting directory names as files.
func (p PluginScope) tidyPath(rel string) string {
	rel = strings.TrimRight(rel, ".,:")
	if rel == "" || strings.HasSuffix(rel, "/") {
		return ""
	}
	if p.fileSet[rel] {
		return rel
	}
	if !strings.Contains(filepath.Base(rel), ".") {
		return ""
	}
	return rel
}

// filesOf gives a file once per call: a command that names one file twice read it once.
func (p PluginScope) filesOf(matchers []*regexp.Regexp, name string, input map[string]any) []string {
	if p.empty() {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(rel string) {
		if rel != "" && !seen[rel] {
			seen[rel] = true
			out = append(out, rel)
		}
	}
	switch name {
	case "Read":
		path := str(input["file_path"])
		if path == "" || !filepath.IsAbs(path) {
			return nil
		}
		path = filepath.Clean(path)
		for _, r := range p.Roots {
			if rel, ok := strings.CutPrefix(path, r+"/"); ok {
				add(rel)
			}
		}
	case "Bash":
		command := str(input["command"])
		for _, re := range matchers {
			for _, m := range re.FindAllStringSubmatch(command, -1) {
				add(p.tidyPath(m[1]))
			}
		}
		// A wildcard path reads what the shell expands it to: the files under a root, or under a project-relative
		// directory, it points at.
		dirs := append(append([]string{}, p.Roots...), p.RelDirs...)
		for _, glob := range globsIn(command) {
			for _, f := range p.files {
				for _, d := range dirs {
					if glob.MatchString(d + "/" + f) {
						add(f)
						break
					}
				}
			}
		}
		for _, rel := range p.bashResolvedFiles(command, dirs) {
			add(rel)
		}
	}
	return out
}

var (
	bashAssignRe  = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	bashHeredocRe = regexp.MustCompile(`^<<-?\s*(?:'([^']+)'|"([^"]+)"|([A-Za-z_]\w*))`)
)

const maxBashShellDepth = 4

func (p PluginScope) bashResolvedFiles(command string, dirs []string) []string {
	var out []string
	p.walkBashResolvedFiles(command, dirs, "", map[string]string{}, 0, &out)
	return out
}

func (p PluginScope) walkBashResolvedFiles(command string, dirs []string, cwd string, vars map[string]string, depth int, out *[]string) {
	for _, seg := range splitBashSegments(command) {
		tokens := tokenizeBashSegment(seg, vars)
		if len(tokens) == 0 {
			continue
		}
		if updateBashVars(tokens, vars) {
			continue
		}
		if tokens[0] == "cd" {
			cwd = nextBashCwd(tokens[1:], cwd)
			continue
		}
		if depth < maxBashShellDepth {
			if inner, ok := shellWrapperCommand(tokens); ok {
				p.walkBashResolvedFiles(inner, dirs, cwd, maps.Clone(vars), depth+1, out)
				continue
			}
		}
		for _, tok := range tokens {
			if tok == "" || strings.HasPrefix(tok, "-") || strings.Contains(tok, "://") {
				continue
			}
			if idx := strings.IndexByte(tok, '='); idx > 0 {
				rhs := tok[idx+1:]
				if !filepath.IsAbs(rhs) {
					continue
				}
				tok = rhs
			}
			if strings.ContainsAny(tok, "$`") {
				continue
			}
			resolved := tok
			if !filepath.IsAbs(tok) && cwd != "" {
				resolved = filepath.Join(cwd, tok)
				if !filepath.IsAbs(cwd) {
					resolved = filepath.ToSlash(resolved)
				}
			}
			if strings.ContainsAny(resolved, "*?[") {
				re, err := globRegexp(trimDotSlash(resolved))
				if err != nil {
					continue
				}
				for _, f := range p.files {
					for _, d := range dirs {
						if re.MatchString(d + "/" + f) {
							*out = append(*out, f)
							break
						}
					}
				}
				continue
			}
			trimmed := strings.TrimRight(resolved, ".,:")
			if trimmed == "" || strings.HasSuffix(trimmed, "/") {
				continue
			}
			if rel := p.tidyPath(p.matchResolvedPath(trimmed)); rel != "" {
				*out = append(*out, rel)
			}
		}
	}
}

func shellWrapperCommand(tokens []string) (string, bool) {
	if len(tokens) < 3 {
		return "", false
	}
	base := filepath.Base(tokens[0])
	if base != "sh" && base != "bash" && base != "zsh" {
		return "", false
	}
	for i := 1; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "--" {
			return "", false
		}
		if tok == "-o" || tok == "+o" || tok == "-O" || tok == "+O" || tok == "--rcfile" || tok == "--init-file" {
			i++
			continue
		}
		if strings.HasPrefix(tok, "--") {
			continue
		}
		if len(tok) < 2 || (tok[0] != '-' && tok[0] != '+') {
			return "", false
		}
		flags := tok[1:]
		if !isShortShellFlags(flags) {
			return "", false
		}
		if tok[0] == '-' {
			for j := 0; j < len(flags); j++ {
				if flags[j] == 'c' {
					if i+1 < len(tokens) {
						return tokens[i+1], true
					}
					return "", false
				}
				if flags[j] == 'o' || flags[j] == 'O' {
					if j == len(flags)-1 {
						i++
					}
					break
				}
			}
		} else if flags[len(flags)-1] == 'o' || flags[len(flags)-1] == 'O' {
			i++
		}
	}
	return "", false
}

func isShortShellFlags(s string) bool {
	for _, r := range s {
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')) {
			return false
		}
	}
	return len(s) > 0
}

func (p PluginScope) matchResolvedPath(path string) string {
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		clean := filepath.Clean(path)
		for _, r := range p.Roots {
			if rel, ok := strings.CutPrefix(clean, r+"/"); ok {
				return rel
			}
		}
		return ""
	}
	clean := filepath.ToSlash(filepath.Clean(path))
	for _, d := range p.RelDirs {
		if rel, ok := strings.CutPrefix(clean, d+"/"); ok {
			return rel
		}
	}
	return ""
}

func updateBashVars(tokens []string, vars map[string]string) bool {
	start := 0
	if tokens[0] == "export" {
		if len(tokens) == 1 {
			return true
		}
		start = 1
	}
	parsed := make([][2]string, 0, len(tokens)-start)
	for _, tok := range tokens[start:] {
		m := bashAssignRe.FindStringSubmatch(tok)
		if m == nil {
			return false
		}
		parsed = append(parsed, [2]string{m[1], m[2]})
	}
	for _, kv := range parsed {
		if strings.ContainsAny(kv[1], "$`") {
			delete(vars, kv[0])
			continue
		}
		vars[kv[0]] = kv[1]
	}
	return true
}

func nextBashCwd(args []string, cwd string) string {
	i := 0
	for i < len(args) && (args[i] == "-P" || args[i] == "-L" || args[i] == "--") {
		if args[i] == "--" {
			i++
			break
		}
		i++
	}
	if i >= len(args) {
		return ""
	}
	dir := args[i]
	if dir == "" || dir == "-" || strings.HasPrefix(dir, "~") || strings.ContainsAny(dir, "$`") {
		return ""
	}
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	if cwd != "" {
		next := filepath.Clean(filepath.Join(cwd, dir))
		if !filepath.IsAbs(cwd) {
			return filepath.ToSlash(next)
		}
		return next
	}
	return filepath.ToSlash(filepath.Clean(dir))
}

func splitBashSegments(command string) []string {
	rs := []rune(command)
	var out []string
	var cur strings.Builder
	var quote rune
	var pending []string
	atWordStart := true
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
		atWordStart = true
	}
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case quote == 0 && c == '\\' && i+1 < len(rs):
			cur.WriteRune(c)
			cur.WriteRune(rs[i+1])
			i++
			atWordStart = false
		case quote == '"' && c == '\\' && i+1 < len(rs):
			cur.WriteRune(c)
			cur.WriteRune(rs[i+1])
			i++
		case quote != 0 && c == quote:
			cur.WriteRune(c)
			quote = 0
		case quote != 0:
			cur.WriteRune(c)
		case c == '\'' || c == '"':
			quote = c
			cur.WriteRune(c)
			atWordStart = false
		case c == '#' && atWordStart:
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
			i--
		case c == '<' && i+2 < len(rs) && rs[i+1] == '<' && rs[i+2] != '<' && (i == 0 || rs[i-1] != '<'):
			m := bashHeredocRe.FindStringSubmatch(string(rs[i:]))
			if m == nil {
				cur.WriteRune(c)
				atWordStart = false
				continue
			}
			pending = append(pending, m[1]+m[2]+m[3])
			cur.WriteString(m[0])
			i += len([]rune(m[0])) - 1
			atWordStart = false
		case c == '\n':
			flush()
			if len(pending) > 0 {
				i = skipHeredocBodies(rs, i+1, pending) - 1
				pending = nil
			}
		case c == ';':
			flush()
		case c == '&' && i+1 < len(rs) && rs[i+1] == '&':
			flush()
			i++
		case c == '|' && i+1 < len(rs) && rs[i+1] == '|':
			flush()
			i++
		case c == '|':
			flush()
		default:
			cur.WriteRune(c)
			atWordStart = c == ' ' || c == '\t'
		}
	}
	flush()
	return out
}

func skipHeredocBodies(rs []rune, pos int, delims []string) int {
	for _, delim := range delims {
		for pos < len(rs) {
			end := pos
			for end < len(rs) && rs[end] != '\n' {
				end++
			}
			line := strings.TrimSpace(string(rs[pos:end]))
			pos = min(end+1, len(rs))
			if line == delim {
				break
			}
		}
	}
	return pos
}

func tokenizeBashSegment(seg string, vars map[string]string) []string {
	rs := []rune(seg)
	var out []string
	var cur strings.Builder
	hasToken := false
	var quote rune
	flush := func() {
		if hasToken {
			out = append(out, cur.String())
			cur.Reset()
			hasToken = false
		}
	}
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case quote == '\'' && c == '\'':
			quote = 0
		case quote == '\'':
			cur.WriteRune(c)
		case quote == '"' && c == '\\' && i+1 < len(rs):
			cur.WriteRune(rs[i+1])
			i++
		case quote == '"' && c == '"':
			quote = 0
		case quote == 0 && c == '\\' && i+1 < len(rs):
			cur.WriteRune(rs[i+1])
			i++
			hasToken = true
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
			hasToken = true
		case quote == 0 && (c == ' ' || c == '\t' || c == '>' || c == '<'):
			flush()
		case c == '$':
			expanded, consumed := expandBashVar(rs[i:], vars)
			cur.WriteString(expanded)
			i += consumed - 1
			hasToken = true
		default:
			cur.WriteRune(c)
			hasToken = true
		}
	}
	flush()
	return out
}

func expandBashVar(rs []rune, vars map[string]string) (string, int) {
	if len(rs) < 2 {
		return "$", 1
	}
	if rs[1] == '{' {
		end := 2
		for end < len(rs) && rs[end] != '}' {
			end++
		}
		if end >= len(rs) {
			return string(rs[0]), 1
		}
		name := string(rs[2:end])
		if isBashVarName(name) {
			if val, ok := vars[name]; ok {
				return val, end + 1
			}
		}
		return string(rs[:end+1]), end + 1
	}
	end := 1
	if !isBashVarStart(rs[end]) {
		return "$", 1
	}
	end++
	for end < len(rs) && isBashVarPart(rs[end]) {
		end++
	}
	name := string(rs[1:end])
	if val, ok := vars[name]; ok {
		return val, end
	}
	return string(rs[:end]), end
}

func isBashVarStart(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_'
}

func isBashVarPart(r rune) bool {
	return isBashVarStart(r) || (r >= '0' && r <= '9')
}

func isBashVarName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 && !isBashVarStart(r) {
			return false
		}
		if !isBashVarPart(r) {
			return false
		}
	}
	return true
}

// agentOf: Task is the older name of the Agent tool, and older logs still have it.
func agentOf(name string, input map[string]any) string {
	if name == "Agent" || name == "Task" {
		return str(input["subagent_type"])
	}
	return ""
}
