// Package dreaming is the `dreaming` module: the gate at the end of dreaming's proposal pass.
//
// A dreaming run writes every finding into one proposal table and carries out every row as its own 建议处置; no
// row is put to a human first. So a malformed table is dangerous in a specific way: a row whose disposition is not
// in the closed set is a row the execution pass cannot mechanically carry out (the closed set holds no
// "ask the human" disposition, so such a row is named at submit time and rewritten into one action).
//
// This package judges shape, never content: no model, no taste, no network. It checks that the row types (the
// `##` sections) are a closed set; that each row type has a closed set of dispositions; that every cell is filled;
// and whether the table is empty.
package dreaming

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/jsstr"
)

// Columns are the five columns every section's table has.
var Columns = []string{"对象", "发现", "证据", "建议处置", "选项"}

// RowType is one `##` section: its name and the closed set of 建议处置 a row of it may carry.
type RowType struct {
	Name         string
	Dispositions []string
}

// RowTypes is the closed set of row types, in the order the error messages list them.
//
// 记忆 is one memory file or index line of the device's memory that dreaming's memory pass has something
// to do with (conflicts check source authority before recency, routing unresolved or low-vs-high conflicts to
// 待裁决 instead of overwriting). 健康度 is one alert of `dyna trace health`, whose proposal_rows are written
// in this shape.
var RowTypes = []RowType{
	{"文档", []string{"写 ADR 删 spec", "写 ADR 未采纳删 spec", "报警", "订正", "标注被取代", "删漏网工单", "迁移布局", "删除", "提名消融"}},
	{"记忆", []string{"挪进项目", "合并", "订正", "毕业", "删除", "缩短索引行", "机械化", "待起名", "待裁决"}},
	{"健康度", []string{"开 issue：健康度", "提名消融", "提醒换代", "仅记录"}},
}

func RowTypeNamed(name string) (RowType, bool) {
	for _, t := range RowTypes {
		if t.Name == name {
			return t, true
		}
	}
	return RowType{}, false
}

func RowTypeNames() string {
	names := make([]string, len(RowTypes))
	for i, t := range RowTypes {
		names[i] = t.Name
	}
	return strings.Join(names, " / ")
}

var (
	fenceRe     = regexp.MustCompile("^" + jsstr.WS + "*(`{3,}|~{3,})")
	headingRe   = regexp.MustCompile("^(#{1,6})" + jsstr.WS + "+(.+?)" + jsstr.WS + "*#*" + jsstr.WS + "*$")
	tableRowRe  = regexp.MustCompile(`^` + jsstr.WS + `*\|`)
	separatorRe = regexp.MustCompile(`^:?-{2,}:?$`)
	parenRe     = regexp.MustCompile(jsstr.WS + `*[（(].*$`)
)

type row struct {
	line  int
	cells []string
}

type section struct {
	title  string
	line   int
	header *row
	rows   []row
}

// lines splits on \r?\n.
func lines(markdown string) []string {
	parts := strings.Split(markdown, "\n")
	for i, p := range parts {
		parts[i] = strings.TrimSuffix(p, "\r")
	}
	return parts
}

// sections parses ATX headings and pipe tables, skipping fenced code blocks.
func sections(markdown string) []*section {
	var out []*section
	var cur *section
	var fence byte
	for i, raw := range lines(markdown) {
		line := jsstr.TrimEnd(raw)
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			switch {
			case fence == 0:
				fence = m[1][0]
			case m[1][0] == fence:
				fence = 0
			}
			continue
		}
		if fence != 0 {
			continue
		}
		if h := headingRe.FindStringSubmatch(line); h != nil {
			cur = nil
			if len(h[1]) >= 2 {
				cur = &section{title: jsstr.Trim(h[2]), line: i + 1}
				out = append(out, cur)
			}
			continue
		}
		if cur == nil || jsstr.Trim(line) == "" {
			continue
		}
		if tableRowRe.MatchString(line) {
			cells := splitRow(line)
			sep := true
			for _, c := range cells {
				if !separatorRe.MatchString(c) {
					sep = false
					break
				}
			}
			if sep {
				continue // the |---|---| separator
			}
			if cur.header == nil {
				cur.header = &row{i + 1, cells}
			} else {
				cur.rows = append(cur.rows, row{i + 1, cells})
			}
		}
	}
	return out
}

// splitRow splits one table line into trimmed cells; `\|` is a literal pipe inside a cell.
func splitRow(line string) []string {
	body := jsstr.Trim(line)
	body = strings.TrimPrefix(body, "|")
	body = strings.TrimSuffix(body, "|")
	var cells []string
	start := 0
	for i := 0; i < len(body); i++ {
		if body[i] == '|' && (i == 0 || body[i-1] != '\\') {
			cells = append(cells, body[start:i])
			start = i + 1
		}
	}
	cells = append(cells, body[start:])
	for i, c := range cells {
		cells[i] = jsstr.Trim(strings.ReplaceAll(c, `\|`, "|"))
	}
	return cells
}

// leadingDisposition is the leading disposition of a 建议处置 cell: everything before an optional trailing note in
// parentheses, so `订正（路径改名）` reads as `订正`.
func leadingDisposition(cell string) string {
	return jsstr.Trim(parenRe.ReplaceAllString(cell, ""))
}

// dispositionProblem is a problem string when cell is not a legal disposition for the type, otherwise "".
func dispositionProblem(t RowType, cell string) string {
	if cell == "" {
		return "" // already reported as an empty cell
	}
	lead := leadingDisposition(cell)
	for _, d := range t.Dispositions {
		if d == lead {
			return ""
		}
	}
	return fmt.Sprintf("的建议处置「%s」不在这一类的闭集里——只能是：%s", lead, strings.Join(t.Dispositions, " / "))
}

// Counts maps each row type found to its row count, in the order the sections appear in the file.
type Counts struct {
	Names []string
	byKey map[string]int
}

// Get is the count of a row type; 0 when the type is not in the table.
func (c Counts) Get(name string) int { return c.byKey[name] }

func (c *Counts) set(name string, n int) {
	if c.byKey == nil {
		c.byKey = map[string]int{}
	}
	c.Names = append(c.Names, name)
	c.byKey[name] = n
}

func (c Counts) has(name string) bool { _, ok := c.byKey[name]; return ok }

// MarshalJSON writes the counts as an object in file order.
func (c Counts) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, name := range c.Names {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Quote(name))
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(c.byKey[name]))
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// Result is what the check found. Its JSON form is what `table submit --json` prints.
type Result struct {
	Valid  bool     `json:"valid"`
	Empty  bool     `json:"empty"`
	Errors []string `json:"errors"`
	Counts Counts   `json:"counts"`
}

// Check judges one proposal table's shape.
func Check(markdown string) Result {
	errs := []string{}
	var counts Counts
	counts.byKey = map[string]int{}
	secs := sections(markdown)

	if len(secs) == 0 {
		errs = append(errs, fmt.Sprintf("提议表一节都没有——空表也要写出跑过的那几节并标「无」，没有任何一节分不清是没事还是没跑成。行类型：%s", RowTypeNames()))
	}

	for _, s := range secs {
		typ, ok := RowTypeNamed(s.title)
		if !ok {
			errs = append(errs, fmt.Sprintf("第 %d 行「%s」不在闭集里——行类型只有：%s", s.line, s.title, RowTypeNames()))
			continue
		}
		if counts.has(s.title) {
			errs = append(errs, fmt.Sprintf("第 %d 行「%s」重复出现——同一类的行放进同一节", s.line, s.title))
			continue
		}
		counts.set(s.title, len(s.rows))

		if s.header != nil && strings.Join(s.header.cells, "|") != strings.Join(Columns, "|") {
			errs = append(errs, fmt.Sprintf("「%s」第 %d 行表头不对：应为 %s", s.title, s.header.line, strings.Join(Columns, " / ")))
		}
		for _, r := range s.rows {
			where := fmt.Sprintf("「%s」第 %d 行", s.title, r.line)
			if len(r.cells) != len(Columns) {
				errs = append(errs, fmt.Sprintf("%s有 %d 列，应为 %d 列（%s）", where, len(r.cells), len(Columns), strings.Join(Columns, " / ")))
				continue
			}
			for i, name := range Columns {
				if r.cells[i] == "" {
					errs = append(errs, fmt.Sprintf("%s的「%s」是空的", where, name))
				}
			}
			if bad := dispositionProblem(typ, r.cells[3]); bad != "" {
				errs = append(errs, where+bad)
			}
		}
	}

	valid := len(errs) == 0
	// Empty means "nothing to carry out": a well-formed table with zero rows. Notes are prose, not rows, so they do not make a table non-empty.
	empty := valid
	if valid {
		for _, n := range counts.byKey {
			if n != 0 {
				empty = false
			}
		}
	}
	return Result{Valid: valid, Empty: empty, Errors: errs, Counts: counts}
}

// MemoryRow is one parsed row from the `## 记忆` section of a proposal table.
type MemoryRow struct {
	Object      string
	Disposition string // leading disposition without trailing parenthetical note
}

// ParseMemoryRows validates markdown with Check and extracts rows from the `## 记忆` section.
// When res.Valid is false, the returned slice is nil.
func ParseMemoryRows(markdown string) ([]MemoryRow, Result) {
	res := Check(markdown)
	if !res.Valid {
		return nil, res
	}
	var out []MemoryRow
	for _, s := range sections(markdown) {
		if s.title != "记忆" {
			continue
		}
		for _, r := range s.rows {
			if len(r.cells) == len(Columns) {
				out = append(out, MemoryRow{
					Object:      r.cells[0],
					Disposition: leadingDisposition(r.cells[3]),
				})
			}
		}
	}
	return out, res
}

// Report is the human-readable form of a result.
func Report(r Result, file string) string {
	at := ""
	if file != "" {
		at = " (" + file + ")"
	}
	if !r.Valid {
		out := []string{"proposal-table: 校验失败" + at + " —— 先补齐再交回："}
		for _, e := range r.Errors {
			out = append(out, "  - "+e)
		}
		return strings.Join(out, "\n")
	}
	if r.Empty {
		return "proposal-table: 空表 ✓" + at + " —— 本周无事：什么都不用做，也不推送"
	}
	total := 0
	var parts []string
	for _, name := range r.Counts.Names {
		n := r.Counts.byKey[name]
		total += n
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", name, n))
		}
	}
	return fmt.Sprintf("proposal-table: green ✓%s —— %d 行：%s", at, total, strings.Join(parts, "、"))
}
