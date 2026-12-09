package writing

// `dyna seo writing map`: the counts a writing judge reads instead of counting by eye. It never judges, so the
// assertions are on the numbers and on what the exit code does and does not mean.

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

type mapResult struct {
	code   int
	stdout string
	stderr string
	report *MapReport
}

func mapCmd(args ...string) mapResult {
	var out bytes.Buffer
	c := Command(Deps{Stdout: &out})
	c.SetArgs(append([]string{"map"}, args...))
	c.SetOut(&out)
	c.SetErr(&out)
	r := mapResult{}
	if err := c.Execute(); err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			r.code, r.stderr = ex.Code, ex.Msg
		} else {
			r.code, r.stderr = 1, err.Error()
		}
	}
	r.stdout = out.String()
	var rep MapReport
	if json.Unmarshal(out.Bytes(), &rep) == nil {
		r.report = &rep
	}
	return r
}

func rep(t *testing.T, r mapResult) fileMap {
	t.Helper()
	if r.code != 0 || r.report == nil || len(r.report.Files) != 1 {
		t.Fatalf("%+v", r)
	}
	return r.report.Files[0]
}

// zhTwoSections: the first H2 holds 90 word-equivalents (2 + 88) and two internal links, the second 293 (1 + 292) and
// one external link.
func zhTwoSections() string {
	return front("zh", "") + "\n## 先做这个\n\n" +
		"[文](/blog/a)[文](/blog/b)" + strings.Repeat("字", 88) + "\n\n" +
		"## 再做那个\n\n" +
		"[外](https://other.com/x)" + strings.Repeat("字", 292) + "\n"
}

func TestMapCountsWordEquivalentsAndInternalLinksPerH2(t *testing.T) {
	d := t.TempDir()
	f := put(t, d, "post.zh-CN.md", zhTwoSections())
	r := mapCmd("--site=example.com", f)
	m := rep(t, r)
	if len(m.Sections) != 2 {
		t.Fatalf("%+v", m.Sections)
	}
	s0, s1 := m.Sections[0], m.Sections[1]
	if s0.Heading != "先做这个" || s0.Words != 90 || s0.InternalLinks != 2 {
		t.Errorf("%+v", s0)
	}
	if s1.Heading != "再做那个" || s1.Words != 293 || s1.InternalLinks != 0 {
		t.Errorf("%+v", s1)
	}
	if s0.Line != lineOf(t, zhTwoSections(), "## 先做这个") || s1.Line != lineOf(t, zhTwoSections(), "## 再做那个") {
		t.Errorf("lines %d %d", s0.Line, s1.Line)
	}
}

func TestMapUsesTheSameCountAsLint(t *testing.T) {
	// 6 Latin words and 4 CJK characters: the section count is wordEquiv of the prose with its markup stripped.
	text := front("en", "") + "\n## Mixed\n\nOne **two** [three four](/x) five six 中文字符\n"
	m := rep(t, mapCmd(put(t, t.TempDir(), "post.en.md", text)))
	want := wordEquiv(stripInline("One **two** [three four](/x) five six 中文字符"))
	if want != 10 || m.Sections[0].Words != want {
		t.Fatalf("want %d got %+v", want, m.Sections)
	}
}

func TestMapCountsRelativeLinksAndTheSiteDomainButNotImagesAnchorsOrOtherDomains(t *testing.T) {
	text := front("en", "") + "\n## Links\n\n" +
		"[a](/relative) [b](../up) [c](https://example.com/x) [d](https://www.example.com/y) [e](https://other.com/z) " +
		"[f](#anchor) [g](mailto:me@example.com) [h](https://blog.example.com/w)\n\n" +
		"![alt](/img/a.png)\n\n" +
		"[![alt](/img/b.png)](/page)\n\n" +
		`<a href="/html-rel">x</a> <a href='https://example.com/q'>y</a>` + "\n"
	m := rep(t, mapCmd("--site=https://Example.com/", put(t, t.TempDir(), "post.en.md", text)))
	// relative, up, example.com, www.example.com, the linked image's outer link, two <a href>
	if got := m.Sections[0].InternalLinks; got != 7 {
		t.Errorf("with --site: %d", got)
	}
	m = rep(t, mapCmd(put(t, t.TempDir(), "post.en.md", text)))
	// no --site: only the relative ones
	if got := m.Sections[0].InternalLinks; got != 4 {
		t.Errorf("without --site: %d", got)
	}
}

func TestMapAnImageIsNotALink(t *testing.T) {
	text := front("en", "") + "\n## Pic\n\nWords here.\n\n![alt](/img/a.png)\n"
	m := rep(t, mapCmd(put(t, t.TempDir(), "post.en.md", text)))
	if m.Sections[0].InternalLinks != 0 {
		t.Fatalf("%+v", m.Sections)
	}
}

func TestMapIgnoresCodeBlocksAndTheIntroBeforeTheFirstH2(t *testing.T) {
	text := front("en", "") + "\nIntro [x](/intro) words.\n\n## One\n\nTwo words.\n\n```\n## Not a heading\n[y](/code)\n```\n"
	m := rep(t, mapCmd(put(t, t.TempDir(), "post.en.md", text)))
	if len(m.Sections) != 1 || m.Sections[0].Words != 2 || m.Sections[0].InternalLinks != 0 {
		t.Fatalf("%+v", m.Sections)
	}
}

func TestMapListsTheBoldHeavyParagraphTheOverlapAndEachQuoteBox(t *testing.T) {
	text := front("zh", "") + "\n## 格式\n\n" +
		"**甲** 和 **乙** 和 **丙** 和 **丁** 一起出现。\n\n" + // line A: four bolds
		"这里只有三处 **一** **二** **三**。\n\n" + // three bolds: not listed
		"这一处是 **“引号加粗”** 叠用。\n\n" + // line B
		"> 第一个引用框的首行\n> 第二行\n\n" +
		"中间一段。\n\n" +
		"> **引用里的加粗** 首行\n"
	m := rep(t, mapCmd(put(t, t.TempDir(), "post.zh-CN.md", text)))
	f := m.Format
	if len(f.BoldHeavyParagraphs) != 1 || f.BoldHeavyParagraphs[0].Count != 4 || f.BoldHeavyParagraphs[0].Line != lineOf(t, text, "**甲**") {
		t.Errorf("bold heavy %+v", f.BoldHeavyParagraphs)
	}
	if len(f.QuoteBoldOverlaps) != 1 || f.QuoteBoldOverlaps[0].Line != lineOf(t, text, "引号加粗") || f.QuoteBoldOverlaps[0].Text != "**“引号加粗”**" {
		t.Errorf("overlaps %+v", f.QuoteBoldOverlaps)
	}
	if len(f.Blockquotes) != 2 {
		t.Fatalf("quotes %+v", f.Blockquotes)
	}
	if q := f.Blockquotes[0]; q.Line != lineOf(t, text, "> 第一个引用框") || q.FirstLine != "第一个引用框的首行" {
		t.Errorf("%+v", q)
	}
	if q := f.Blockquotes[1]; q.Line != lineOf(t, text, "> **引用里的加粗**") || q.FirstLine != "**引用里的加粗** 首行" {
		t.Errorf("%+v", q)
	}
}

func TestMapOverlapRecognisesQuotesAroundABoldAndStraightQuotesButNotApostrophes(t *testing.T) {
	text := front("en", "") + "\n## Q\n\n" +
		"Say “**this**” now.\n\n" +
		`Say **"that"** now.` + "\n\n" +
		"It **doesn't** overlap, and neither does **plain**.\n"
	f := rep(t, mapCmd(put(t, t.TempDir(), "post.en.md", text))).Format
	if len(f.QuoteBoldOverlaps) != 2 {
		t.Fatalf("%+v", f.QuoteBoldOverlaps)
	}
}

func TestMapOnACleanArticleEmitsEmptyListsNotNull(t *testing.T) {
	r := mapCmd(put(t, t.TempDir(), "post.en.md", front("en", "")+"\nNo headings here.\n"))
	if r.code != 0 || !strings.Contains(r.stdout, `"sections": []`) || !strings.Contains(r.stdout, `"boldHeavyParagraphs": []`) ||
		!strings.Contains(r.stdout, `"quoteBoldOverlaps": []`) || !strings.Contains(r.stdout, `"blockquotes": []`) {
		t.Fatalf("%q", r.stdout)
	}
}

func TestMapTheExitCodeSaysOnlyThatTheCommandRanAndNamesTheFileItCouldNotRead(t *testing.T) {
	d := t.TempDir()
	// an article full of things lint reports still maps with exit 0
	noisy := put(t, d, "noisy.en.md", article("en", "It takes ~20 minutes. Moreover, so be it."))
	if r := mapCmd(noisy); r.code != 0 {
		t.Errorf("a noisy article: %+v", r)
	}
	missing := filepath.Join(d, "nope.md")
	r := mapCmd(noisy, missing)
	if r.code == 0 || !strings.Contains(r.stderr, missing) || r.stdout != "" {
		t.Errorf("a missing file: %+v", r)
	}
	if r := mapCmd(); r.code != 2 || !strings.Contains(r.stderr, "usage: dyna seo writing map") {
		t.Errorf("no arguments: %+v", r)
	}
	if r := mapCmd("--nope", noisy); r.code != 2 {
		t.Errorf("an unknown flag: %+v", r)
	}
}

func TestMapTakesSeveralFilesAndADirectoryInOrder(t *testing.T) {
	d := t.TempDir()
	put(t, d, "b.en.md", front("en", "")+"\n## B\n\nWord.\n")
	put(t, d, "a.en.md", front("en", "")+"\n## A\n\nWord.\n")
	put(t, d, "notes.txt", "not an article")
	r := mapCmd(d)
	if r.code != 0 || len(r.report.Files) != 2 || !strings.HasSuffix(r.report.Files[0].File, "a.en.md") || !strings.HasSuffix(r.report.Files[1].File, "b.en.md") {
		t.Fatalf("%+v", r)
	}
}

func TestMapHelpSaysHowItDiffersFromLint(t *testing.T) {
	var out bytes.Buffer
	c := Command(Deps{Stdout: &out})
	c.SetArgs([]string{"map", "--help"})
	c.SetOut(&out)
	c.SetErr(&out)
	_ = c.Execute()
	h := out.String()
	for _, want := range []string{"lint", "只出数、不判对错", "退出码只表示命令本身成没成", "--site"} {
		if !strings.Contains(h, want) {
			t.Errorf("--help lacks %q", want)
		}
	}
}
