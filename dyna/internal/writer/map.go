package writer

// `dyna writer map`: the numbers a writing judge would otherwise count by eye. It only counts; it never says a
// number is wrong, so its exit code means "the command ran", not "the article is fine".

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

const (
	mapUsage      = "usage: dyna writer map [--site=<domain>] <file|dir>..."
	aliasMapUsage = "usage: dyna seo writing map [--site=<domain>] <file|dir>..."
)

const mapLong = `给写作评委的计数：每个 H2 一行的词数和站内链接数，加上格式分布。只出数、不判对错。和 lint 的区别：lint 判有没有问题（有发现退出 1），map 只给数，退出码只表示命令本身成没成。

目录 = 它下面直接的每个 .md / .mdx。

输出（标准输出，JSON）：{ files: [ { file, sections: [ { heading, line, words, internalLinks } ], format: { boldHeavyParagraphs: [ { line, count } ], quoteBoldOverlaps: [ { line, text } ], blockquotes: [ { line, firstLine } ] } } ] }
  sections：每个 H2 一项（第一个 H2 之前的开头不列）。words 是本节段落、列表、引用、表格去掉标记后的词数，数法跟 lint 一样（拉丁词数加 CJK 字数，所以中文是字当量）；标题、代码块、图片、HTML 不算。
  internalLinks：本节站内链接数。站内 = 相对路径的链接（纯 #锚点不算），加 --site 给的域名的绝对链接（www. 不论）。图片语法 ![]() 不算链接；[![]()](/p) 的外层链接算一个；<a href> 也算。
  boldHeavyParagraphs：加粗 **…** 出现 4 处或更多的单个段落；count 是处数。
  quoteBoldOverlaps：加粗和引号叠用的位置（**“…”**、“**…**”、加粗里含引号）；认 “ ” 「 」 『 』 和直引号 "，不认单引号（英文里是撇号）。
  blockquotes：每个引用框的位置和首行。
  line 是文件里的行号，从 1 起。

退出码：0 成功（不管数出来什么），2 用法不对或文件读不了（原因在标准错误，写明哪个文件）。`

var (
	hrefRe     = regexp.MustCompile(`(?i)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	mdLinkRe   = regexp.MustCompile(`\[[^\]]*\]\(\s*<?([^\s)>]*)`)
	schemeRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	quoteChars = "“”「」『』\""
)

// siteHost is the host a --site value names: "example.com", "www.example.com" and "https://example.com/blog" all
// give "example.com".
func siteHost(site string) string {
	s := strings.TrimSpace(site)
	if s == "" {
		return ""
	}
	if !schemeRe.MatchString(s) {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return strings.TrimPrefix(strings.ToLower(strings.Trim(site, "/")), "www.")
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// isInternal says whether a link target stays on the site: a relative path, or an absolute URL on the --site host.
func isInternal(target, host string) bool {
	t := strings.TrimSpace(target)
	switch {
	case t == "" || strings.HasPrefix(t, "#"):
		return false
	case strings.HasPrefix(t, "//"):
		t = "https:" + t
	case !schemeRe.MatchString(t):
		return true
	}
	if host == "" {
		return false
	}
	u, err := url.Parse(t)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") == host
}

// countInternalLinks counts the links in one block of text. Images are taken out first so ![](/a.png) is not a link
// while the outer link of [![](/a.png)](/p) still is.
func countInternalLinks(text, host string) int {
	n := 0
	text = mdImageRe.ReplaceAllString(text, "IMG")
	for _, m := range mdLinkRe.FindAllStringSubmatch(text, -1) {
		if isInternal(m[1], host) {
			n++
		}
	}
	for _, m := range hrefRe.FindAllStringSubmatch(text, -1) {
		target := m[1]
		if target == "" {
			target = m[2]
		}
		if isInternal(target, host) {
			n++
		}
	}
	return n
}

type sectionRow struct {
	Heading       string `json:"heading"`
	Line          int    `json:"line"`
	Words         int    `json:"words"`
	InternalLinks int    `json:"internalLinks"`
}

type boldHeavy struct {
	Line  int `json:"line"`
	Count int `json:"count"`
}

type overlap struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

type quoteBox struct {
	Line      int    `json:"line"`
	FirstLine string `json:"firstLine"`
}

type formatMap struct {
	BoldHeavyParagraphs []boldHeavy `json:"boldHeavyParagraphs"`
	QuoteBoldOverlaps   []overlap   `json:"quoteBoldOverlaps"`
	Blockquotes         []quoteBox  `json:"blockquotes"`
}

type fileMap struct {
	File     string       `json:"file"`
	Sections []sectionRow `json:"sections"`
	Format   formatMap    `json:"format"`
}

// MapReport is the output of `map`.
type MapReport struct {
	Files []fileMap `json:"files"`
}

// boldQuoteOverlaps finds the bold spans in text that mix with quote marks, as offsets of the span.
func boldQuoteOverlaps(text string) [][2]int {
	var out [][2]int
	for _, m := range boldRe.FindAllStringIndex(text, -1) {
		span := text[m[0]:m[1]]
		overlapping := strings.ContainsAny(span[2:len(span)-2], quoteChars)
		if !overlapping && m[0] > 0 {
			r := []rune(text[:m[0]])
			overlapping = strings.ContainsRune(quoteChars, r[len(r)-1])
		}
		if !overlapping && m[1] < len(text) {
			r := []rune(text[m[1]:])
			overlapping = strings.ContainsRune(quoteChars, r[0])
		}
		if overlapping {
			out = append(out, [2]int{m[0], m[1]})
		}
	}
	return out
}

// MapText is the map of one article's text.
func MapText(raw, file, site string) fileMap {
	host := siteHost(site)
	_, blocks := parse(raw)
	fm := fileMap{File: file, Sections: []sectionRow{}, Format: formatMap{[]boldHeavy{}, []overlap{}, []quoteBox{}}}
	cur := -1
	for _, b := range blocks {
		if b.typ == "code" {
			continue
		}
		bt := blockText(b, nil)
		if b.typ == "heading" && h2Re.MatchString(b.lines[0]) {
			fm.Sections = append(fm.Sections, sectionRow{
				Heading: strings.TrimSpace(headingStrip.ReplaceAllString(b.lines[0], "")),
				Line:    b.start,
			})
			cur = len(fm.Sections) - 1
		}
		if cur >= 0 {
			fm.Sections[cur].InternalLinks += countInternalLinks(bt.text, host)
			switch b.typ {
			case "para", "list", "quote", "table":
				fm.Sections[cur].Words += wordEquiv(stripInline(bt.text))
			}
		}

		if b.typ == "para" {
			if n := len(boldRe.FindAllStringIndex(bt.text, -1)); n >= 4 {
				fm.Format.BoldHeavyParagraphs = append(fm.Format.BoldHeavyParagraphs, boldHeavy{Line: b.start, Count: n})
			}
		}
		if b.typ != "html" && b.typ != "heading" {
			for _, o := range boldQuoteOverlaps(bt.text) {
				fm.Format.QuoteBoldOverlaps = append(fm.Format.QuoteBoldOverlaps, overlap{Line: bt.lineAt(o[0]), Text: bt.text[o[0]:o[1]]})
			}
		}
		if b.typ == "quote" {
			first := ""
			for _, l := range b.lines {
				if t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "> \t")); t != "" {
					first = t
					break
				}
			}
			fm.Format.Blockquotes = append(fm.Format.Blockquotes, quoteBox{Line: b.start, FirstLine: first})
		}
	}
	return fm
}

// MapPaths maps every article under paths.
func MapPaths(paths []string, site string) (MapReport, error) {
	files, err := expand(paths)
	if err != nil {
		return MapReport{}, err
	}
	rep := MapReport{Files: []fileMap{}}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return MapReport{}, err
		}
		rep.Files = append(rep.Files, MapText(string(b), f, site))
	}
	return rep, nil
}

// JSON is the report, indented two spaces, without escaping <, > and & (article text has plenty).
func (r MapReport) JSON() string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return fmt.Sprintf(`{"error": %q}`, err.Error())
	}
	return strings.TrimRight(buf.String(), "\n")
}

func newMapCommand(d Deps, usageStr string) *cobra.Command {
	cmd := &cobra.Command{
		Use:           "map [--site=<domain>] <file|dir>...",
		Short:         "写作评委的计数：每个 H2 的词数和站内链接数、加粗引号引用框的分布；只出数不判对错（判对错用 lint），退出 0 表示命令成功",
		Long:          mapLong,
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return bad(usageStr)
			}
			site, _ := cmd.Flags().GetString("site")
			rep, err := MapPaths(args, site)
			if err != nil {
				return bad(err.Error())
			}
			fmt.Fprintln(d.out(), rep.JSON())
			return nil
		},
	}
	cmd.Flags().String("site", "", "站点域名（如 example.com）：这个域名的绝对链接也算站内链接；不给就只数相对路径")
	cmd.SetFlagErrorFunc(func(*cobra.Command, error) error { return bad(usageStr) })
	registry.Mark(cmd, registry.CallerSession, "")
	return cmd
}
