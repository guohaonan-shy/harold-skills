package home

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/dreaming"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// The measuring step of dreaming's memory pass. One device has one memory, <home>/memory/, whose root index
// MEMORY.md Claude Code loads on every turn: past 140 lines a write is refused, past 25,000 bytes the tail is cut.
// Entries that belong to one project live under <home>/projects/<name>/memory/, with an index of their own whose
// links, orphan files, and 80-line / 12 KB budget warnings are checked here too. This measures and never judges content.
const (
	MemoryMaxLines         = 140
	MemoryMaxBytes         = 25000
	ProjectMemoryWarnLines = 80
	ProjectMemoryWarnBytes = 12 * 1024

	projectSection    = "项目"
	projectIndexShape = "projects/<名字>/memory/MEMORY.md"
)

var (
	projectIndexPath    = regexp.MustCompile(`^projects/[^/]+/memory/MEMORY\.md$`)
	rootMemEntryPath    = regexp.MustCompile(`^memory/[^/]+\.md$`)
	projectMemEntryPath = regexp.MustCompile(`^projects/[^/]+/memory/[^/]+\.md$`)
	multiPathSplitRe    = regexp.MustCompile(`[,，、+]+`)
	trailingParenNoteRe = regexp.MustCompile(`\s*[（(][^）)]*[）)]\s*$`)
	mdLink              = regexp.MustCompile(`\[[^\]]*\]\(\s*([^)\s]+)[^)]*\)`)
	schemeRe            = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	h2Re                = regexp.MustCompile(`^##\s`)
	bulletRe            = regexp.MustCompile(`^\s*[-*]\s`)

	removalDispositions = map[string]bool{
		"删除":   true,
		"合并":   true,
		"毕业":   true,
		"挪进项目": true,
	}
)

// MeasureIndex is the lines and bytes of an index text; a final newline does not add a line.
func MeasureIndex(text string) (lines, bytes int) {
	if text == "" {
		return 0, 0
	}
	return len(strings.Split(strings.TrimSuffix(text, "\n"), "\n")), len(text)
}

// LocalLinks are the local link targets of a text, in order: `[x](target)` without a scheme, `#anchor` or query.
func LocalLinks(text string) []string {
	var out []string
	for _, m := range mdLink.FindAllStringSubmatch(text, -1) {
		t := m[1]
		if schemeRe.MatchString(t) || strings.HasPrefix(t, "#") {
			continue
		}
		t = strings.SplitN(strings.SplitN(t, "#", 2)[0], "?", 2)[0]
		if u, err := url.PathUnescape(t); err == nil {
			t = u
		}
		out = append(out, t)
	}
	return out
}

// sectionLines are the lines of one `## <title>` section (up to the next `## ` heading), or none.
func sectionLines(text, title string) []string {
	lines := strings.Split(text, "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimRight(l, " \t\r") == "## "+title {
			start = i
			break
		}
	}
	if start < 0 {
		return nil
	}
	rest := lines[start+1:]
	for i, l := range rest {
		if h2Re.MatchString(l) {
			return rest[:i]
		}
	}
	return rest
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func resolveFrom(dir, target string) string {
	if filepath.IsAbs(target) {
		return filepath.Clean(target)
	}
	return filepath.Join(dir, target)
}

// MemoryReport is what CheckMemory found.
type MemoryReport struct {
	Problems []string
	Warnings []string
	Lines    int
	Bytes    int
}

// OK is true when nothing is wrong.
func (r MemoryReport) OK() bool { return len(r.Problems) == 0 }

// CheckMemory checks a memory directory: the root index is within 140 lines and 25,000 bytes; every link of the
// root index and of each project index points at a file that exists; every entry file of the root directory and
// of each project memory directory is listed in its index; every line of the root index's 项目 section points at
// an existing project memory index that sits where such an index belongs; and each project index warns past
// 80 lines or 12 KB (or if it exists on disk without being listed in the root index's 项目 section).
func CheckMemory(dir string) (MemoryReport, error) {
	root := filepath.Join(dir, "MEMORY.md")
	if !isFile(root) {
		return MemoryReport{Problems: []string{dir + " 里没有 MEMORY.md"}}, nil
	}
	b, err := os.ReadFile(root)
	if err != nil {
		return MemoryReport{}, err
	}
	text := string(b)
	lines, bytes := MeasureIndex(text)
	rep := MemoryReport{Lines: lines, Bytes: bytes}
	add := func(format string, a ...any) { rep.Problems = append(rep.Problems, fmt.Sprintf(format, a...)) }
	addWarn := func(format string, a ...any) { rep.Warnings = append(rep.Warnings, fmt.Sprintf(format, a...)) }
	if lines > MemoryMaxLines {
		add("根索引 %s 有 %d 行，超 %d 行", root, lines, MemoryMaxLines)
	}
	if bytes > MemoryMaxBytes {
		add("根索引 %s 有 %d 字节，超 25,000 字节", root, bytes)
	}

	// the project-pointer lines are judged as pointers, so the plain link check skips them
	var projectLines []string
	projectSet := map[string]bool{}
	for _, l := range sectionLines(text, projectSection) {
		if bulletRe.MatchString(l) {
			projectLines = append(projectLines, l)
			projectSet[l] = true
		}
	}
	rootLinked := map[string]bool{}
	linkedProjectIndexes := map[string]bool{}
	var projectIndexes []string

	for _, line := range strings.Split(text, "\n") {
		if projectSet[line] {
			continue
		}
		for _, t := range LocalLinks(line) {
			p := resolveFrom(dir, t)
			if isFile(p) {
				rootLinked[p] = true
			} else {
				add("根索引的链接 %s 指到的文件不存在", t)
			}
		}
	}

	for _, line := range projectLines {
		targets := LocalLinks(line)
		if len(targets) == 0 {
			l := strings.TrimSpace(line)
			if r := []rune(l); len(r) > 60 {
				l = string(r[:60])
			}
			add("「## %s」的这一行没有指到项目记忆索引的链接：%s", projectSection, l)
			continue
		}
		for _, t := range targets {
			p := resolveFrom(dir, t)
			if !isFile(p) {
				add("「## %s」的一行指到 %s，项目记忆索引不存在", projectSection, t)
				continue
			}
			rel, err := filepath.Rel(filepath.Dir(dir), p)
			if err != nil || !projectIndexPath.MatchString(filepath.ToSlash(rel)) {
				add("「## %s」的一行指到 %s，不在 %s 这个位置", projectSection, t, projectIndexShape)
			} else {
				clean := filepath.Clean(p)
				linkedProjectIndexes[clean] = true
				projectIndexes = append(projectIndexes, clean)
			}
		}
	}

	// also discover any projects/*/memory/MEMORY.md on disk so unlinked project indexes are governed too
	if discovered, err := filepath.Glob(filepath.Join(filepath.Dir(dir), "projects", "*", "memory", "MEMORY.md")); err == nil {
		sort.Strings(discovered)
		for _, p := range discovered {
			clean := filepath.Clean(p)
			if !isFile(clean) {
				continue
			}
			if !linkedProjectIndexes[clean] {
				addWarn("警告: 项目索引 %s 未在根索引「## %s」里登记", clean, projectSection)
				projectIndexes = append(projectIndexes, clean)
			}
		}
	}

	seen := map[string]bool{}
	for _, index := range projectIndexes {
		if seen[index] {
			continue
		}
		seen[index] = true
		ib, err := os.ReadFile(index)
		if err != nil {
			return rep, err
		}
		itext := string(ib)
		pLines, pBytes := MeasureIndex(itext)
		if pLines > ProjectMemoryWarnLines {
			addWarn("警告: 项目索引 %s 有 %d 行，超告警线 %d 行", index, pLines, ProjectMemoryWarnLines)
		}
		if pBytes > ProjectMemoryWarnBytes {
			addWarn("警告: 项目索引 %s 有 %d 字节（%.1f KB），超告警线 %d 字节（12 KB）", index, pBytes, float64(pBytes)/1024, ProjectMemoryWarnBytes)
		}
		projDir := filepath.Dir(index)
		projLinked := map[string]bool{}
		for _, t := range LocalLinks(itext) {
			p := filepath.Clean(resolveFrom(projDir, t))
			if isFile(p) {
				projLinked[p] = true
			} else {
				add("项目索引 %s 的链接 %s 指到的文件不存在", index, t)
			}
		}
		pEntries, err := os.ReadDir(projDir)
		if err != nil {
			return rep, err
		}
		pNames := make([]string, 0, len(pEntries))
		for _, e := range pEntries {
			pNames = append(pNames, e.Name())
		}
		sort.Strings(pNames)
		for _, name := range pNames {
			p := filepath.Clean(filepath.Join(projDir, name))
			if name == "MEMORY.md" || !strings.HasSuffix(name, ".md") || !isFile(p) {
				continue
			}
			if !projLinked[p] {
				add("项目目录 %s 的条目文件 %s 没进项目索引", projDir, name)
			}
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return rep, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		p := filepath.Join(dir, name)
		if name == "MEMORY.md" || !strings.HasSuffix(name, ".md") || !isFile(p) {
			continue
		}
		if !rootLinked[p] {
			add("根目录的条目文件 %s 没进根索引", name)
		}
	}
	return rep, nil
}

func gitOutNoQuote(cwd string, args ...string) (string, error) {
	full := append([]string{"-c", "core.quotepath=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func normalizeMemoryObject(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "`")
	s = strings.TrimSpace(s)
	if stripped := strings.TrimSpace(trailingParenNoteRe.ReplaceAllString(s, "")); strings.HasSuffix(stripped, ".md") {
		s = stripped
	}
	s = strings.Trim(s, "`")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = path.Clean(filepath.ToSlash(s))
	s = strings.TrimPrefix(s, "./")
	if !strings.Contains(s, "/") && strings.HasSuffix(s, ".md") {
		s = "memory/" + s
	}
	return s
}

func parseRemovalAllowlist(rows []dreaming.MemoryRow) map[string]bool {
	allow := map[string]bool{}
	for _, r := range rows {
		if !removalDispositions[r.Disposition] {
			continue
		}
		for _, raw := range multiPathSplitRe.Split(r.Object, -1) {
			if tok := normalizeMemoryObject(raw); tok != "" {
				allow[tok] = true
			}
		}
	}
	return allow
}

func indexLinkTargets(homeDir, idxRel, text string) map[string]bool {
	projectSet := map[string]bool{}
	if idxRel == "memory/MEMORY.md" {
		for _, l := range sectionLines(text, projectSection) {
			if bulletRe.MatchString(l) {
				projectSet[l] = true
			}
		}
	}
	out := map[string]bool{}
	idxDir := path.Dir(idxRel)
	for _, line := range strings.Split(text, "\n") {
		if projectSet[line] {
			continue
		}
		for _, t := range LocalLinks(line) {
			var rel string
			if filepath.IsAbs(t) {
				if r, err := filepath.Rel(homeDir, filepath.Clean(t)); err == nil && !strings.HasPrefix(r, "..") {
					rel = filepath.ToSlash(r)
				} else {
					rel = filepath.ToSlash(filepath.Clean(t))
				}
			} else {
				rel = path.Clean(path.Join(idxDir, t))
			}
			out[rel] = true
		}
	}
	return out
}

// CheckMemoryProposal verifies that every root/project memory file removed or moved relative to HEAD
// and every local link target removed from the root or any project MEMORY.md relative to HEAD is declared
// in proposalPath's `## 记忆` section with a removal disposition (删除 / 合并 / 毕业 / 挪进项目).
func CheckMemoryProposal(dir, proposalPath string) ([]string, error) {
	if strings.TrimSpace(proposalPath) == "" {
		return nil, nexterr.Plain("memory-check: --proposal 不能为空")
	}
	dir = filepath.Clean(dir)
	homeDir := filepath.Dir(dir)

	pb, err := os.ReadFile(proposalPath)
	if err != nil {
		return nil, nexterr.Plain("memory-check: 无法读取提议表 %s: %v", proposalPath, err)
	}
	rows, res := dreaming.ParseMemoryRows(string(pb))
	if !res.Valid {
		return []string{dreaming.Report(res, proposalPath)}, nil
	}

	topRaw, err := gitOutNoQuote(homeDir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, nexterr.Plain("memory-check: --proposal 需要 %s 是有效的 git 仓库", homeDir)
	}
	top := strings.TrimSpace(topRaw)
	if realish(top) != realish(homeDir) {
		return nil, nexterr.Plain("memory-check: --proposal 需要 %s 是 git 仓库根目录（当前仓库根为 %s）", homeDir, top)
	}
	if _, err := gitOutNoQuote(homeDir, "rev-parse", "--verify", "HEAD"); err != nil {
		return nil, nexterr.Plain("memory-check: --proposal 需要 %s 已有基准提交（HEAD）", homeDir)
	}

	allow := parseRemovalAllowlist(rows)
	treeRaw, err := gitOutNoQuote(homeDir, "ls-tree", "-r", "--name-only", "HEAD", "--", "memory", "projects")
	if err != nil {
		return nil, nexterr.Plain("memory-check: 读取 HEAD 记忆文件清单失败: %v", err)
	}

	var headFiles []string
	var headIndexes []string
	for _, raw := range strings.Split(treeRaw, "\n") {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if p == "memory/MEMORY.md" || projectIndexPath.MatchString(p) {
			headIndexes = append(headIndexes, p)
			continue
		}
		if rootMemEntryPath.MatchString(p) || projectMemEntryPath.MatchString(p) {
			headFiles = append(headFiles, p)
		}
	}
	sort.Strings(headFiles)
	sort.Strings(headIndexes)

	var problems []string
	for _, rel := range headFiles {
		abs := filepath.Join(homeDir, filepath.FromSlash(rel))
		if !isFile(abs) && !allow[rel] {
			problems = append(problems, fmt.Sprintf("未声明删除/移走文件：%s（未在提议表「记忆」节的移除白名单中声明）", rel))
		}
	}

	for _, idxRel := range headIndexes {
		headText, err := gitOutNoQuote(homeDir, "show", "HEAD:"+idxRel)
		if err != nil {
			return nil, nexterr.Plain("memory-check: 读取 HEAD:%s 失败: %v", idxRel, err)
		}
		headLinks := indexLinkTargets(homeDir, idxRel, headText)

		curLinks := map[string]bool{}
		curPath := filepath.Join(homeDir, filepath.FromSlash(idxRel))
		if isFile(curPath) {
			cb, err := os.ReadFile(curPath)
			if err != nil {
				return nil, err
			}
			curLinks = indexLinkTargets(homeDir, idxRel, string(cb))
		}

		var dropped []string
		for target := range headLinks {
			if !curLinks[target] {
				dropped = append(dropped, target)
			}
		}
		sort.Strings(dropped)
		for _, target := range dropped {
			if !allow[target] {
				problems = append(problems, fmt.Sprintf("未声明从索引移除条目：%s（原在 %s 中，未在提议表「记忆」节的移除白名单中声明）", target, idxRel))
			}
		}
	}

	return problems, nil
}
