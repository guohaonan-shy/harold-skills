package home

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// The layers whose index.md is generated from the files' frontmatter. A layer's index is its title, its one-line
// contract and a table; the table is rewritten, everything above and below it stays as a person left it.
//
//	spec  docs/spec/<slug>/<slug>.md            文件 | summary            (a spec has no status of its own; the
//	                                            table is written by spec.IndexText, the one copy `dyna spec index` uses too)
//	adr   docs/adr/<编号>-<名字>.md              文件 | status | summary
//	raw   docs/raw/**.md                         文件 | source_type | captured | summary
//	domain, reference, records
//	      docs/<层>/**.md                        文件 | summary            (sorted by the path inside the layer)
//
// A layer with nothing to index and no index.md yet is skipped, so a placeholder directory gets no empty index.
var Layers = []string{"spec", "adr", "raw", "domain", "reference", "records"}

type layerSpec struct {
	header  []string
	initial string // the index of a layer that has none yet
}

var layerSpecs = map[string]layerSpec{
	"adr": {
		header:  []string{"文件", "status", "summary"},
		initial: "# adr\n> 契约：spec 的归档总结——永久。做了的记 why/how/result，决定不做的记 why-not。取代默认是 section 级，不是整份作废。\n\n",
	},
	"raw": {
		header:  []string{"文件", "source_type", "captured", "summary"},
		initial: "# raw\n> 契约：素材与事实——忠实，不编辑。\n\n",
	},
	"domain": {
		header:  []string{"文件", "summary"},
		initial: "# domain\n> 契约：领域知识——业务机制、规则、数据结论，跨特性、长期有效。\n\n",
	},
	"reference": {
		header:  []string{"文件", "summary"},
		initial: "# reference\n> 契约：常驻手册——随时查询的约定、工作流定义与参考资料。\n\n",
	},
	"records": {
		header:  []string{"文件", "summary"},
		initial: "# records\n> 契约：运营台账——会话起头、之后由人持续更新的记录，不进 spec 生命周期。\n\n",
	},
}

type indexRow struct {
	slug  string
	cells []string // the columns after the first
	sort  string
}

var headerLine = regexp.MustCompile(`^\|\s*文件\s*\|`)

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}

func cell(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "|", `\|`) }

// RenderIndex replaces the index table of existing (the whole file when it has none) with rows, keeping what is
// above and below it. A table that has the wrong columns for the layer, a status column on a spec, say, is
// rewritten. Rows of the old table that a stray line cut off from it are dropped too.
func RenderIndex(layer, existing string, rows []indexRow) string {
	ls := layerSpecs[layer]
	if strings.TrimSpace(existing) == "" {
		existing = ls.initial
	}
	lines := strings.Split(existing, "\n")
	header := -1
	for i, l := range lines {
		if headerLine.MatchString(l) {
			header = i
			break
		}
	}
	var before, after []string
	if header < 0 {
		before = append(strings.Split(strings.TrimRight(existing, "\n"), "\n"), "")
	} else {
		end := header + 2
		for end < len(lines) && strings.HasPrefix(lines[end], "|") {
			end++
		}
		before = lines[:header]
		for _, l := range lines[min(end, len(lines)):] {
			if strings.HasPrefix(l, "| [") { // a row of the table that something cut off
				continue
			}
			after = append(after, l)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].sort < rows[j].sort })
	out := append([]string{}, before...)
	out = append(out, "| "+strings.Join(ls.header, " | ")+" |", "|"+strings.Repeat("---|", len(ls.header)))
	for _, r := range rows {
		cells := []string{"[[" + r.slug + "]]"}
		for _, c := range r.cells {
			cells = append(cells, cell(c))
		}
		out = append(out, "| "+strings.Join(cells, " | ")+" |")
	}
	out = append(out, after...)
	text := strings.Join(out, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text
}

func summaryOf(fm map[string]string) string {
	if s := unquote(fm["summary"]); s != "" {
		return s
	}
	return unquote(fm["title"])
}

func readFM(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return spec.Frontmatter(string(b)), nil
}

func slugOf(path string) string { return strings.TrimSuffix(filepath.Base(path), ".md") }

// rowsOf reads the files of every layer but spec into table rows. A layer whose directory is not there has none (ok false).
func rowsOf(docs, layer string) (rows []indexRow, ok bool, err error) {
	dir := filepath.Join(docs, layer)
	if !isDir(dir) {
		return nil, false, nil
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != dir && (layer == "adr" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") || d.Name() == "index.md" {
			return nil
		}
		fm, err := readFM(p)
		if err != nil {
			return err
		}
		switch layer {
		case "adr":
			rows = append(rows, indexRow{slug: slugOf(p), cells: []string{fm["status"], summaryOf(fm)}, sort: d.Name()})
		case "raw":
			rows = append(rows, indexRow{slug: slugOf(p), cells: []string{fm["source_type"], fm["captured"], summaryOf(fm)}, sort: fm["captured"] + " " + d.Name()})
		default:
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			rows = append(rows, indexRow{slug: slugOf(p), cells: []string{summaryOf(fm)}, sort: filepath.ToSlash(rel)})
		}
		return nil
	})
	return rows, true, err
}

// WriteIndexes regenerates the index.md of the given layers (all of them when none is given) under docs and
// says, one line per layer, what it did. A file whose text would not change is not written.
func WriteIndexes(docs string, layers []string) ([]string, error) {
	if len(layers) == 0 {
		layers = Layers
	}
	var lines []string
	for _, layer := range layers {
		known := false
		for _, l := range Layers {
			known = known || l == layer
		}
		if !known {
			return lines, fmt.Errorf("层「%s」没有生成的索引（%s）", layer, strings.Join(Layers, " / "))
		}
		if !isDir(filepath.Join(docs, layer)) {
			lines = append(lines, fmt.Sprintf("%s：没有 docs/%s/，跳过", layer, layer))
			continue
		}
		file := filepath.Join(docs, layer, "index.md")
		old, _ := os.ReadFile(file)
		if bad := spec.ConflictMarkerLines(string(old), true); len(bad) > 0 {
			return lines, fmt.Errorf("%s 第 %s 行有未解决的冲突标记，先解完冲突再重跑 dyna home index", file, spec.FormatConflictLines(bad))
		}
		var text string
		var n int
		if layer == "spec" {
			text, n = spec.IndexText(docs, string(old))
		} else {
			rows, _, err := rowsOf(docs, layer)
			if err != nil {
				return lines, err
			}
			text, n = RenderIndex(layer, string(old), rows), len(rows)
		}
		if n == 0 {
			if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
				lines = append(lines, fmt.Sprintf("%s：0 条，跳过", layer))
				continue
			}
		}
		if text == string(old) {
			lines = append(lines, fmt.Sprintf("%s：%d 条，索引没有变化", layer, n))
			continue
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			return lines, err
		}
		lines = append(lines, fmt.Sprintf("%s：%d 条，已写入 %s", layer, n, file))
	}
	return lines, nil
}
