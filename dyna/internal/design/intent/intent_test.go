package intent

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// entryText is one well-formed intent entry; tests bend one line of it.
const entryText = `### 首页首屏
意图：首屏一眼看到产品是什么，留白多、标题居左
参考点：
- Mobbin · Linear 首页 | research/linear-hero.png | 大标题居左、留白多
人的原话：
> 我喜欢这种留白，标题别居中
`

// doc is a well-formed intent file; every test starts from this and bends one thing.
func doc(over map[string]string) string {
	sections := []struct{ title, body string }{
		{"意图条目", entryText},
		{"人的决定", "- 标题小 2px\n- 保持三卡\n"},
		{"已排除", "- 深色首屏\n"},
	}
	var parts []string
	for _, s := range sections {
		b, ok := over[s.title]
		if !ok {
			b = s.body
		}
		if b == "\x00drop" {
			continue
		}
		parts = append(parts, "## "+s.title+"\n\n"+b)
	}
	if extra, ok := over["还没定的分叉"]; ok {
		parts = append(parts, "## 还没定的分叉\n\n"+extra)
	}
	return "# 意图\n\n" + strings.Join(parts, "\n")
}

func mentions(errs []string, parts ...string) bool {
	for _, e := range errs {
		ok := true
		for _, p := range parts {
			ok = ok && strings.Contains(e, p)
		}
		if ok {
			return true
		}
	}
	return false
}

func TestAnIntentFileWithTheThreeSectionsAndAQuoteOnEveryEntryIsValid(t *testing.T) {
	d, errs := Parse(doc(nil))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if len(d.Entries) != 1 {
		t.Fatalf("%+v", d)
	}
	e := d.Entries[0]
	if e.Block != "首页首屏" || !strings.HasPrefix(e.Intent, "首屏一眼") || e.Quote != "我喜欢这种留白，标题别居中" {
		t.Fatalf("%+v", e)
	}
	if len(e.References) != 1 || e.References[0] != (Reference{Source: "Mobbin · Linear 首页", Image: "research/linear-hero.png", Point: "大标题居左、留白多"}) {
		t.Fatalf("%+v", e.References)
	}
	if strings.Join(d.Decisions, "|") != "标题小 2px|保持三卡" || strings.Join(d.Excluded, "|") != "深色首屏" || len(d.Forks) != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestDroppingASectionIsRefusedAndNamesIt(t *testing.T) {
	for _, dropped := range []string{"意图条目", "人的决定", "已排除"} {
		_, errs := Parse(doc(map[string]string{dropped: "\x00drop"}))
		if !mentions(errs, "缺", "「"+dropped+"」") {
			t.Errorf("dropping 「%s」: %v", dropped, errs)
		}
	}
}

func TestAnEntryWithoutTheHumansWordsIsRefusedAndNamesTheEntry(t *testing.T) {
	noQuote := strings.Replace(entryText, "人的原话：\n> 我喜欢这种留白，标题别居中\n", "", 1)
	_, errs := Parse(doc(map[string]string{"意图条目": noQuote}))
	if !mentions(errs, "首页首屏", "人的原话") {
		t.Fatal(errs)
	}
	// a label with nothing under it is the same as no label
	emptyQuote := strings.Replace(entryText, "> 我喜欢这种留白，标题别居中", ">", 1)
	_, errs = Parse(doc(map[string]string{"意图条目": emptyQuote}))
	if !mentions(errs, "首页首屏", "人的原话") {
		t.Fatal(errs)
	}
}

func TestOnlyTheEntryMissingItsWordsIsNamed(t *testing.T) {
	second := "### 订阅卡片\n意图：价格一眼看清\n人的原话：\n> 价格要大\n"
	third := "### 页脚\n意图：收紧\n"
	_, errs := Parse(doc(map[string]string{"意图条目": entryText + "\n" + second + "\n" + third}))
	if len(errs) != 1 || !mentions(errs, "页脚", "人的原话") {
		t.Fatal(errs)
	}
}

func TestAnEntryNeedsItsIntent(t *testing.T) {
	_, errs := Parse(doc(map[string]string{"意图条目": "### 页脚\n人的原话：\n> 收紧\n"}))
	if !mentions(errs, "页脚", "意图") {
		t.Fatal(errs)
	}
}

func TestAnIntentSectionWithNoEntryIsRefused(t *testing.T) {
	_, errs := Parse(doc(map[string]string{"意图条目": "还没写。\n"}))
	if !mentions(errs, "意图条目") {
		t.Fatal(errs)
	}
}

func TestAReferencePointNeedsItsThreeParts(t *testing.T) {
	bad := strings.Replace(entryText, "- Mobbin · Linear 首页 | research/linear-hero.png | 大标题居左、留白多", "- Mobbin · Linear 首页 | 大标题居左", 1)
	_, errs := Parse(doc(map[string]string{"意图条目": bad}))
	if !mentions(errs, "首页首屏", "参考点") {
		t.Fatal(errs)
	}
}

func TestAReferencePointWithoutAPictureWritesNone(t *testing.T) {
	d, errs := Parse(doc(map[string]string{"意图条目": strings.Replace(entryText, "research/linear-hero.png", "无", 1)}))
	if len(errs) != 0 || d.Entries[0].References[0].Image != "" {
		t.Fatal(errs, d)
	}
}

func TestAnEntryMayHaveNoReferencePoint(t *testing.T) {
	d, errs := Parse(doc(map[string]string{"意图条目": "### 页脚\n意图：收紧\n人的原话：\n> 页脚太松\n"}))
	if len(errs) != 0 || len(d.Entries[0].References) != 0 {
		t.Fatal(errs, d)
	}
}

func TestTheQuoteMayRunOverSeveralLines(t *testing.T) {
	d, errs := Parse(doc(map[string]string{"意图条目": "### 页脚\n意图：收紧\n人的原话：\n> 页脚太松\n> 再紧一点\n"}))
	if len(errs) != 0 || d.Entries[0].Quote != "页脚太松\n再紧一点" {
		t.Fatal(errs, d)
	}
}

func TestTheOptionalForksSectionIsReadAndAbsenceIsFine(t *testing.T) {
	d, errs := Parse(doc(map[string]string{"还没定的分叉": "- 首屏用大图还是纯文字\n"}))
	if len(errs) != 0 || len(d.Forks) != 1 || d.Forks[0] != "首屏用大图还是纯文字" {
		t.Fatal(errs, d)
	}
}

func TestDecisionsAndExcludedMayBeEmpty(t *testing.T) {
	d, errs := Parse(doc(map[string]string{"人的决定": "无\n", "已排除": "- 无\n"}))
	if len(errs) != 0 || len(d.Decisions) != 0 || len(d.Excluded) != 0 {
		t.Fatal(errs, d)
	}
}

func TestAListSectionIsOneItemPerLine(t *testing.T) {
	_, errs := Parse(doc(map[string]string{"已排除": "深色首屏，还有拼贴\n"}))
	if !mentions(errs, "已排除", "一行一条") {
		t.Fatal(errs)
	}
}

func TestASectionTwiceOrAStrangerSectionIsRefused(t *testing.T) {
	_, errs := Parse(doc(nil) + "\n## 已排除\n\n- 又一条\n")
	if !mentions(errs, "已排除", "重复") {
		t.Fatal(errs)
	}
	_, errs = Parse(doc(nil) + "\n## 备注\n\n随便写写\n")
	if !mentions(errs, "备注") {
		t.Fatal(errs)
	}
}

func TestTwoEntriesForTheSameBlockAreRefused(t *testing.T) {
	_, errs := Parse(doc(map[string]string{"意图条目": entryText + "\n" + entryText}))
	if !mentions(errs, "首页首屏", "两次") {
		t.Fatal(errs)
	}
}

func TestEveryProblemIsListedAtOnce(t *testing.T) {
	_, errs := Parse("## 意图条目\n\n### 页脚\n意图：收紧\n")
	if !mentions(errs, "页脚", "人的原话") || !mentions(errs, "缺", "「人的决定」") || !mentions(errs, "缺", "「已排除」") {
		t.Fatal(errs)
	}
}

// ---- the command ----

func check(args ...string) (out, errs string, code int) {
	c := Command()
	var o, e bytes.Buffer
	c.SetArgs(args)
	c.SetOut(&o)
	c.SetErr(&e)
	if err := c.Execute(); err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			if ex.Msg != "" {
				e.WriteString(ex.Msg + "\n")
			}
			return o.String(), e.String(), ex.Code
		}
		return o.String(), e.String() + err.Error(), 1
	}
	return o.String(), e.String(), 0
}

func intentAtHome(t *testing.T, md string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "docs/design/tmp/cookbook-redesign/intent.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestCommandAValidFilePassesWithExit0(t *testing.T) {
	file := intentAtHome(t, doc(nil))
	out, errs, code := check(file)
	if code != 0 || !strings.Contains(out, "green") || !strings.Contains(out, "intent.md") {
		t.Fatal(code, out, errs)
	}
}

func TestCommandAnEntryWithoutWordsExits2AndSaysWhich(t *testing.T) {
	file := intentAtHome(t, doc(map[string]string{"意图条目": "### 页脚\n意图：收紧\n"}))
	out, _, code := check(file)
	if code != 2 || !strings.Contains(out, "页脚") || !strings.Contains(out, "人的原话") {
		t.Fatal(code, out)
	}
}

func TestCommandNoPathOrAPathNobodyWroteIsAUsageError(t *testing.T) {
	if _, _, code := check(); code != 1 {
		t.Fatal(code)
	}
	if _, _, code := check(filepath.Join(t.TempDir(), "nope.md")); code != 1 {
		t.Fatal(code)
	}
}

func TestCommandAcceptsBothOldAndNewExcludedFormats(t *testing.T) {
	oldFile := intentAtHome(t, doc(map[string]string{
		"已排除": "- 结果页 · 分数徽章 | 渐变奖章 | 「这个渐变太像模板了」\n- 深色首屏\n",
	}))
	if out, errs, code := check(oldFile); code != 0 || !strings.Contains(out, "green") {
		t.Fatalf("old intent file should pass: code=%d out=%q errs=%q", code, out, errs)
	}

	newFile := intentAtHome(t, doc(map[string]string{
		"已排除": "- 结果页 · 分数徽章 | 渐变奖章 | 「这个渐变太像模板了」 | 个人\n" +
			"- 首页 · 顶部 | 大横幅 | 「太占空间」 | 只这一页\n" +
			"- 卡片 | 荧光绿描边 | 「不配这个产品」 | 项目\n" +
			"- 表单 | 全胶囊按钮 | 「再看看」 | 候选\n",
	}))
	if out, errs, code := check(newFile); code != 0 || !strings.Contains(out, "green") {
		t.Fatalf("new intent file should pass: code=%d out=%q errs=%q", code, out, errs)
	}
}

func TestUnroutedExcludedListsOnlyItemsWithoutValidDestination(t *testing.T) {
	d, errs := Parse(doc(map[string]string{
		"已排除": "- 结果页 | 渐变奖章 | 「像模板」 | 个人\n" +
			"- 首页 | 大横幅 | 「占空间」 | 只这一页\n" +
			"- 卡片 | 荧光绿 | 「不配」 | 项目\n" +
			"- 表单 | 全胶囊 | 「待定」 | 候选\n" +
			"- 标题 | 混排字体 | 「不喜欢混排」\n" +
			"- 按钮 | 紫粉渐变 | 「刺眼」 | 随便\n" +
			"- 深色首屏\n",
	}))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	got := UnroutedExcluded(d.Excluded)
	want := []string{
		"标题 | 混排字体 | 「不喜欢混排」",
		"按钮 | 紫粉渐变 | 「刺眼」 | 随便",
		"深色首屏",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got %q, want %q", got, want)
	}
}
