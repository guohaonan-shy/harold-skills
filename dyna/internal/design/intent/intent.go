// Package intent is the shape check of the intent file, `design/tmp/<spec-slug>/intent.md`: the one place the
// design intent of a spec lives (what each block is meant to be, the references the human picked, the human's own
// words, the execution-level decisions the human made, what was ruled out). The design session, the designer and
// the critic all read it, so its shape is fixed here.
//
// The file has these `## ` sections, each once:
//
//	## 意图条目          one `### <哪一块>` per intent, each with `意图：`, optional `参考点：` (a list of
//	                    `- <来源> | <截图路径，没有写「无」> | <这个点是什么>`) and `人的原话：` (a `>` quote)
//	## 人的决定          one `- ` line per decision the human made at the execution level
//	## 已排除            one `- ` line per ruled-out intent (not shown when the human asks for the current intent)
//	## 还没定的分叉      optional; one `- ` line per fork the designer may show side by side
//
// Check lists every problem at once; the first thing it holds a file to is that no intent is without the human's
// words.
package intent

import (
	"fmt"
	"regexp"
	"strings"
)

// The section titles.
const (
	SectionEntries   = "意图条目"
	SectionDecisions = "人的决定"
	SectionExcluded  = "已排除"
	SectionForks     = "还没定的分叉"
)

var required = []string{SectionEntries, SectionDecisions, SectionExcluded}

// Reference is one reference point the human picked: where it comes from, the screenshot (empty = none), and what
// the point is.
type Reference struct {
	Source string
	Image  string
	Point  string
}

// Entry is one intent: the block it is about, what it is, the references behind it, and the human's own words.
type Entry struct {
	Block      string
	Intent     string
	References []Reference
	Quote      string
}

// Doc is a parsed intent file.
type Doc struct {
	Entries   []Entry
	Decisions []string
	Excluded  []string
	Forks     []string
}

var (
	headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	labelRe   = regexp.MustCompile(`^\s*(意图|参考点|人的原话)\s*[：:]\s*(.*)$`)
	bulletRe  = regexp.MustCompile(`^\s*[-*]\s+(.*)$`)
)

type section struct {
	title string
	line  int // 1-based line of the heading
	body  []numbered
}

type numbered struct {
	n    int
	text string
}

// Parse reads an intent file. The problems are every way it falls short of the shape, one per line of the result;
// the Doc holds what could be read.
func Parse(md string) (Doc, []string) {
	var errs []string
	add := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }

	var sections []*section
	var cur *section
	fence := false
	for i, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
		}
		if m := headingRe.FindStringSubmatch(line); m != nil && !fence {
			switch len(m[1]) {
			case 1:
				cur = nil
				continue
			case 2:
				cur = &section{title: strings.TrimSpace(m[2]), line: i + 1}
				sections = append(sections, cur)
				continue
			}
		}
		if cur != nil {
			cur.body = append(cur.body, numbered{i + 1, line})
		}
	}

	byTitle := map[string]*section{}
	for _, s := range sections {
		known := s.title == SectionForks
		for _, r := range required {
			known = known || s.title == r
		}
		switch {
		case !known:
			add("「%s」（第 %d 行）不是意图文件的节：只有「%s」「%s」「%s」和可选的「%s」", s.title, s.line, SectionEntries, SectionDecisions, SectionExcluded, SectionForks)
		case byTitle[s.title] != nil:
			add("「%s」重复出现（第 %d 行与第 %d 行）", s.title, byTitle[s.title].line, s.line)
		default:
			byTitle[s.title] = s
		}
	}
	for _, r := range required {
		if byTitle[r] == nil {
			add("缺「%s」这一节", r)
		}
	}

	var d Doc
	if s := byTitle[SectionEntries]; s != nil {
		d.Entries = parseEntries(s, add)
		if len(d.Entries) == 0 {
			add("「%s」下没有一条意图：每条意图写成「### <哪一块>」，下面写意图、参考点、人的原话", SectionEntries)
		}
	}
	d.Decisions = parseList(byTitle[SectionDecisions], add)
	d.Excluded = parseList(byTitle[SectionExcluded], add)
	d.Forks = parseList(byTitle[SectionForks], add)
	return d, errs
}

func parseList(s *section, add func(string, ...any)) []string {
	if s == nil {
		return nil
	}
	var out []string
	for _, l := range s.body {
		t := strings.TrimSpace(l.text)
		if t == "" {
			continue
		}
		m := bulletRe.FindStringSubmatch(l.text)
		if m == nil {
			if t == "无" {
				continue
			}
			add("「%s」第 %d 行：一行一条，以「- 」开头（没有就写「无」）", s.title, l.n)
			continue
		}
		if item := strings.TrimSpace(m[1]); item != "" && item != "无" {
			out = append(out, item)
		}
	}
	return out
}

func parseEntries(s *section, add func(string, ...any)) []Entry {
	type raw struct {
		block string
		line  int
		body  []numbered
	}
	var raws []*raw
	var cur *raw
	for _, l := range s.body {
		if m := headingRe.FindStringSubmatch(l.text); m != nil && len(m[1]) == 3 {
			cur = &raw{block: strings.TrimSpace(m[2]), line: l.n}
			raws = append(raws, cur)
			continue
		}
		if cur == nil {
			if strings.TrimSpace(l.text) != "" {
				add("「%s」第 %d 行：每条意图要写在「### <哪一块>」下面", s.title, l.n)
			}
			continue
		}
		cur.body = append(cur.body, l)
	}

	var out []Entry
	seen := map[string]bool{}
	for _, r := range raws {
		name := r.block
		if name == "" {
			add("「%s」第 %d 行：「###」后面要写是哪一块", s.title, r.line)
			continue
		}
		if seen[name] {
			add("「%s」这一块写了两次（第 %d 行）：同一块的意图写在一条里", name, r.line)
			continue
		}
		seen[name] = true
		e := Entry{Block: name}

		labels := map[string][]numbered{}
		var label string
		for _, l := range r.body {
			if m := labelRe.FindStringSubmatch(l.text); m != nil {
				label = m[1]
				if _, dup := labels[label]; dup {
					add("「%s」写了两个「%s：」（第 %d 行）", name, label, l.n)
				}
				labels[label] = []numbered{}
				if rest := strings.TrimSpace(m[2]); rest != "" {
					labels[label] = append(labels[label], numbered{l.n, rest})
				}
				continue
			}
			if label == "" {
				if strings.TrimSpace(l.text) != "" {
					add("「%s」第 %d 行：内容要写在「意图：」「参考点：」「人的原话：」下面", name, l.n)
				}
				continue
			}
			labels[label] = append(labels[label], l)
		}

		e.Intent = strings.TrimSpace(joinText(labels["意图"]))
		if e.Intent == "" {
			add("「%s」缺「意图」：写这一块的意图是什么", name)
		}
		e.Quote = quoteText(labels["人的原话"])
		if e.Quote == "" {
			add("「%s」没有人的原话：每条意图都要附人说过的话（「人的原话：」下面用 > 引用）", name)
		}
		for _, l := range labels["参考点"] {
			t := strings.TrimSpace(l.text)
			if t == "" || t == "无" {
				continue
			}
			m := bulletRe.FindStringSubmatch(l.text)
			if m == nil && !strings.Contains(t, "|") {
				add("「%s」的参考点第 %d 行：一行一个，写成「- 来源 | 截图路径（没有写「无」）| 这个点是什么」", name, l.n)
				continue
			}
			if m != nil {
				t = strings.TrimSpace(m[1])
			}
			parts := strings.Split(t, "|")
			for i := range parts {
				parts[i] = strings.TrimSpace(parts[i])
			}
			if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
				add("「%s」的参考点第 %d 行不合格：要写成「- 来源 | 截图路径（没有写「无」）| 这个点是什么」三段都有", name, l.n)
				continue
			}
			ref := Reference{Source: parts[0], Image: parts[1], Point: parts[2]}
			if ref.Image == "无" {
				ref.Image = ""
			}
			e.References = append(e.References, ref)
		}
		out = append(out, e)
	}
	return out
}

func joinText(ls []numbered) string {
	parts := make([]string, len(ls))
	for i, l := range ls {
		parts[i] = strings.TrimSpace(l.text)
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

// quoteText is the human's words under 「人的原话：」: the `>` lines with the marker taken off (a line not quoted
// counts too), blank lines at the edges dropped.
func quoteText(ls []numbered) string {
	var lines []string
	for _, l := range ls {
		t := strings.TrimSpace(l.text)
		t = strings.TrimSpace(strings.TrimPrefix(t, ">"))
		lines = append(lines, t)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// Report is the result as the text a person reads.
func Report(errs []string, file string) string {
	at := ""
	if file != "" {
		at = " (" + file + ")"
	}
	if len(errs) == 0 {
		return "intent: green ✓" + at
	}
	lines := []string{"intent: 意图文件校验失败" + at + " —— 先补齐："}
	for _, e := range errs {
		lines = append(lines, "  - "+e)
	}
	return strings.Join(lines, "\n")
}

// ExcludedDestinations are the four valid destination tags at the end of a line in 「已排除」.
var ExcludedDestinations = map[string]bool{
	"只这一页": true,
	"项目":   true,
	"个人":   true,
	"候选":   true,
}

// HasExcludedDestination reports whether an 「已排除」 line ends with a valid destination column (`| <去处>`).
func HasExcludedDestination(item string) bool {
	parts := strings.Split(item, "|")
	if len(parts) < 2 {
		return false
	}
	return ExcludedDestinations[strings.TrimSpace(parts[len(parts)-1])]
}

// UnroutedExcluded returns the 「已排除」 lines that do not end with a valid destination.
func UnroutedExcluded(items []string) []string {
	var out []string
	for _, item := range items {
		if !HasExcludedDestination(item) {
			out = append(out, item)
		}
	}
	return out
}
