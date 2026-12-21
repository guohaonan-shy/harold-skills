// Package spec reads what a spec says. A spec is a document with no status of its own: how far the work has
// got is the status:* label of the issues it lists. This package never touches GitHub.
//
// Layout: docs/spec/<slug>/<slug>.md, tickets in docs/spec/<slug>/tickets/.
package spec

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// IssueRef is an issue a spec covers: a GitHub number, or (Key set) a Linear key such as FA-577.
type IssueRef struct {
	Num int
	Key string
}

// IsKey reports whether the ref is a Linear key.
func (r IssueRef) IsKey() bool { return r.Key != "" }

// String is the ref as a bare value: "12" or "FA-577".
func (r IssueRef) String() string {
	if r.IsKey() {
		return r.Key
	}
	return strconv.Itoa(r.Num)
}

// Label is the ref as a person reads it: "#12" or "FA-577".
func (r IssueRef) Label() string {
	if r.IsKey() {
		return r.Key
	}
	return "#" + strconv.Itoa(r.Num)
}

var fmLine = regexp.MustCompile(`^(\w+):\s*(.*)$`)
var fmBlock = regexp.MustCompile(`^---\n([\s\S]*?)\n---`)

// Frontmatter reads the top-level `key: value` lines of the frontmatter. The value is trimmed and has a trailing
// comment removed (see stripComment); quotes around it stay, the caller strips them.
func Frontmatter(md string) map[string]string {
	out := map[string]string{}
	m := fmBlock.FindStringSubmatch(md)
	if m == nil {
		return out
	}
	for _, line := range strings.Split(m[1], "\n") {
		if kv := fmLine.FindStringSubmatch(line); kv != nil {
			out[kv[1]] = stripComment(kv[2])
		}
	}
	return out
}

// stripComment cuts a value at the first `#` that starts a comment and trims what is left. A `#` starts a comment
// only when all three hold: it is outside single or double quotes; it is at the start of the value or follows
// whitespace; it is followed by whitespace or the end of the line. So `#601` or `#og` inside a title stay in the
// value, while `global   # note` loses its note. A quote that is never closed runs to the end of the line.
//
// This is deliberately looser than YAML, where ` #601` is a comment too: the files this reads are written by
// people who mean `#601` as part of a title.
func stripComment(v string) string {
	var quote rune
	rs := []rune(v)
	for i, r := range rs {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '#':
			startsWord := i == 0 || unicode.IsSpace(rs[i-1])
			endsWord := i == len(rs)-1 || unicode.IsSpace(rs[i+1])
			if startsWord && endsWord {
				return strings.TrimSpace(string(rs[:i]))
			}
		}
	}
	return strings.TrimSpace(v)
}

var refRe = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*-\d+|\d+`)
var digits = regexp.MustCompile(`^\d+$`)

// IssuesOf is the issues a spec covers: frontmatter `issues: [12, FA-577]`.
func IssuesOf(md string) []IssueRef {
	raw := Frontmatter(md)["issues"]
	if raw == "" {
		return nil
	}
	var out []IssueRef
	for _, m := range refRe.FindAllString(raw, -1) {
		if digits.MatchString(m) {
			n, _ := strconv.Atoi(m)
			out = append(out, IssueRef{Num: n})
		} else {
			out = append(out, IssueRef{Key: m})
		}
	}
	return out
}

var headingRe = regexp.MustCompile(`^#{1,6}\s`)

// Section is the body of the first heading whose text includes title, up to the next heading of the same or
// higher level; ok is false when there is no such heading.
func Section(md, title string) (string, bool) {
	lines := strings.Split(md, "\n")
	start := -1
	for i, l := range lines {
		if headingRe.MatchString(l) && strings.Contains(l, title) {
			start = i
			break
		}
	}
	if start < 0 {
		return "", false
	}
	level := countHashes(lines[start])
	rest := lines[start+1:]
	end := len(rest)
	for i, l := range rest {
		if h := countHashesIfHeading(l); h > 0 && h <= level {
			end = i
			break
		}
	}
	return strings.Join(rest[:end], "\n"), true
}

func countHashes(l string) int {
	n := 0
	for n < len(l) && l[n] == '#' {
		n++
	}
	return n
}

var anyHeading = regexp.MustCompile(`^(#+)\s`)

func countHashesIfHeading(l string) int {
	if m := anyHeading.FindStringSubmatch(l); m != nil {
		return len(m[1])
	}
	return 0
}

var notTouching = regexp.MustCompile(`^\s*(>\s*)?不涉及`)

// TouchesUI: 「前端交互」 says 不涉及 → the spec does not touch UI. A missing section counts as touching nothing.
func TouchesUI(md string) bool {
	ui, ok := Section(md, "前端交互")
	return ok && !notTouching.MatchString(strings.TrimSpace(ui))
}

var grillRe = regexp.MustCompile(`(?m)^>\s*需要 grill`)

// NeedsGrill: the spec opens by saying it still needs a grill.
func NeedsGrill(md string) bool { return grillRe.MatchString(md) }

// HasFreezeSummary: the design is frozen — 「实现决策」 has a 「冻结摘要」.
func HasFreezeSummary(md string) bool {
	impl, _ := Section(md, "实现决策")
	_, ok := Section(impl, "冻结摘要")
	return ok
}

// LightSummaryState describes the 「轻档摘要」 section under 「实现决策」.
type LightSummaryState struct {
	Present bool
	Missing []string
}

// Complete reports whether 「轻档摘要」 is present with all required fields non-empty.
func (s LightSummaryState) Complete() bool {
	return s.Present && len(s.Missing) == 0
}

var lightSummaryFields = []string{"画布", "选定的块", "人的原话"}

var designFinalSummaryFields = []string{"档位", "参考指针", "拍板方向与关键决策", "状态与数据契约变更"}

func summaryFieldsState(md, heading string, required []string) LightSummaryState {
	impl, _ := Section(md, "实现决策")
	body, ok := Section(impl, heading)
	if !ok {
		return LightSummaryState{}
	}
	found := map[string]bool{}
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		line = strings.TrimLeft(line, "-*")
		line = strings.TrimSpace(line)
		idx := strings.IndexAny(line, "：:")
		if idx < 0 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(line[:idx]), "*")
		val := line[idx:]
		if strings.HasPrefix(val, "：") {
			val = val[len("："):]
		} else {
			val = val[1:]
		}
		if hasLightSummaryValue(val) {
			found[key] = true
		}
	}
	var missing []string
	for _, f := range required {
		if !found[f] {
			missing = append(missing, f)
		}
	}
	return LightSummaryState{Present: true, Missing: missing}
}

// LightSummary inspects 「轻档摘要」 under 「实现决策」 for its three required fields:
// 画布, 选定的块, and 人的原话.
func LightSummary(md string) LightSummaryState {
	return summaryFieldsState(md, "轻档摘要", lightSummaryFields)
}

// DesignFinalSummary inspects 「设计定稿摘要」 under 「实现决策」 for its four required fields.
func DesignFinalSummary(md string) LightSummaryState {
	return summaryFieldsState(md, "设计定稿摘要", designFinalSummaryFields)
}

func hasLightSummaryValue(raw string) bool {
	v := strings.TrimSpace(raw)
	for _, pair := range [][2]string{{"「", "」"}, {`"`, `"`}, {"'", "'"}} {
		if strings.HasPrefix(v, pair[0]) && strings.HasSuffix(v, pair[1]) && len(v) >= len(pair[0])+len(pair[1]) {
			v = strings.TrimSpace(v[len(pair[0]) : len(v)-len(pair[1])])
			break
		}
	}
	return v != ""
}

var forkRe = regexp.MustCompile(`^#{2,6}\s+待定`)

// ForHuman is what in the spec still waits for a human; empty when it can go ahead.
func ForHuman(md string) []string {
	var out []string
	if NeedsGrill(md) {
		out = append(out, "开头标着「需要 grill」")
	}
	impl, _ := Section(md, "实现决策")
	forks := 0
	for _, l := range strings.Split(impl, "\n") {
		if forkRe.MatchString(l) {
			forks++
		}
	}
	if forks > 0 {
		out = append(out, "「实现决策」里还有 "+strconv.Itoa(forks)+" 条「待定」")
	}
	return out
}

// Spec is one spec found under docs/spec/.
type Spec struct {
	Slug string
	File string
}

// Scan lists the specs under <docs>/spec/ (one directory each, holding <slug>.md).
func Scan(docs string) []Spec {
	root := filepath.Join(docs, "spec")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var specs []Spec
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "tickets" {
			continue
		}
		file := filepath.Join(root, e.Name(), e.Name()+".md")
		if _, err := os.Stat(file); err != nil {
			continue
		}
		specs = append(specs, Spec{Slug: e.Name(), File: file})
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Slug < specs[j].Slug })
	return specs
}

// Covering is the first spec under docs whose `issues:` lists ref, with its text; ok is false when none does.
func Covering(docs string, ref IssueRef) (slug, md string, ok bool) {
	for _, s := range Scan(docs) {
		b, err := os.ReadFile(s.File)
		if err != nil {
			continue
		}
		for _, x := range IssuesOf(string(b)) {
			if x == ref {
				return s.Slug, string(b), true
			}
		}
	}
	return "", "", false
}
