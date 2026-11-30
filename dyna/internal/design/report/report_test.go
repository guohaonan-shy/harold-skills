package report

// The page `dyna design report` builds: one directory, one page, three blocks. Everything below goes through Build
// (or the command) on files in a throwaway directory, and reads the page back the way the human's browser would: by
// its structure, never by its styling.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/intent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/jsx"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// A 1x1 PNG; every picture in these fixtures is this one, which is enough to see it copied.
var pixel = []byte("\x89PNG\r\n\x1a\n-fixture-")

// J is a JSON value written as Go values; marshalled and read back as the command reads a file.
type J = map[string]any
type L = []any

func parsed(t *testing.T, v any) any {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	p, err := jsx.ParseJSON(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// ---- fixtures ----

// Four judge opinions: a direction one, a pattern one and two craft ones.
func fixtureJudge() J {
	return J{
		"findings": L{
			J{"kind": "direction", "state": "quiz-exit", "where": "退出入口", "detail": "退出入口应该整个挪进二级菜单", "why": "一级入口太抢眼"},
			J{"kind": "pattern", "state": "quiz-exit", "where": "确认窗", "detail": "确认窗的主按钮应该是留下", "why": "防止误退出"},
			J{"kind": "craft", "state": "results", "where": "分数卡", "detail": "分数字号比标题小", "why": "层级倒了"},
			J{"kind": "craft", "state": "results", "where": "空状态", "detail": "空状态没有重试按钮", "why": "用户走不下去"},
		},
		"reasoning": L{
			J{"id": "1", "verdict": "成立", "why": "保持一级入口符合人的意图"},
			J{"id": "2", "verdict": "存疑", "why": "卡片阴影与整体扁平不一致"},
		},
		"score": 7,
		"note":  "整体接近，退出入口的取舍要人定",
	}
}

// What the human wrote this round: the two thoughts the critic assessed, and one kept after discussion.
const thoughtsMD = "1 | 退出入口我想保持在一级，不要藏起来\n2 | 卡片阴影可以留一点，\n但不要太重\n3 | 三卡布局我就要这样\n"

func fixtureThoughts(t *testing.T) []Thought {
	th, err := ParseThoughts(thoughtsMD)
	if err != nil {
		t.Fatal(err)
	}
	return th
}

const intentMD = `# 意图

## 意图条目

### 首页首屏
意图：首屏一眼看到产品是什么，留白多
参考点：
- Mobbin · Linear 首页 | research/linear-hero.png | 大标题居左、留白多
人的原话：
> 我喜欢这种留白，标题别居中

### 订阅卡片
意图：价格一眼看清
人的原话：
> 价格要大

## 人的决定

- 标题小 2px
- 保持三卡

## 已排除

- 深色首屏方案
- 拼贴式布局

## 还没定的分叉

- 首屏用大图还是纯文字
`

// fixtureDiff is a canvas-diff result: one block that grew (listed), one that moved less than the tolerance, one
// whose area differs by a speck of pixels, one that only moved because the first grew, and one added.
func fixtureDiff(shots J) J {
	return J{"mode": "canvas-diff", "classified": false, "declared": L{}, "undeclared": L{}, "declaredUnchanged": L{}, "unchecked": L{}, "humanReviewCells": L{},
		"changed": L{
			J{"cell": "default", "state": "default", "anchor": "hero", "kind": "changed",
				"changes":      L{J{"property": "height", "before": 300, "after": 360, "delta": 60}},
				"pixelPercent": 12.0, "shots": shots},
			J{"cell": "empty", "state": "empty", "anchor": "tagline", "kind": "changed",
				"changes":      L{J{"property": "top", "before": 10, "after": 10.4, "delta": 0.4}},
				"pixelPercent": 0.05, "shots": nil},
			J{"cell": "default", "state": "default", "anchor": "footer-line", "kind": "changed", "changes": L{}, "pixelPercent": 0.02, "shots": nil},
			J{"cell": "default", "state": "default", "anchor": "cards", "kind": "changed",
				"changes":      L{J{"property": "top", "before": 400, "after": 460, "delta": 60}},
				"pixelPercent": 30.0, "shots": nil},
			J{"cell": "default", "state": "default", "anchor": "badge", "kind": "added", "changes": L{}, "pixelPercent": nil, "shots": nil},
		}}
}

type fixture struct {
	dir       string
	canvasDir string
	intentDir string
	shots     J
}

// setup writes a canvas directory with v1–v4 (v4 uses a stylesheet and pictures, v1–v3 something the page must not
// copy), an intent file's pictures and the two area shots.
func setup(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	put := func(rel string, b []byte) string {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	put("canvas/v1.html", []byte(`<html><img src="img/old-one.png">v1</html>`))
	put("canvas/v2.html", []byte(`<html>v2</html>`))
	put("canvas/v3.html", []byte(`<html><img src="img/old-three.png">v3</html>`))
	put("canvas/v4.html", []byte(`<html><head><link rel="stylesheet" href="style.css?x=1"><script src="https://cdn.example.com/lib.js"></script></head>
<body style="background:url('img/bg.png')"><img src="img/hero.png" srcset="img/hero.png 1x, img/hero@2x.png 2x"><a href="v3.html">earlier</a>
<img src="data:image/png;base64,AAAA"></body></html>`))
	put("canvas/style.css", []byte(`@font-face{font-family:A;src:url("fonts/a.woff2")} .x{background:url(img/card.png)}`))
	for _, rel := range []string{"img/hero.png", "img/hero@2x.png", "img/bg.png", "img/card.png", "img/old-one.png", "img/old-three.png", "fonts/a.woff2"} {
		put("canvas/"+rel, pixel)
	}
	put("canvas/work/notes.md", []byte("not for the page"))
	put("intent/research/linear-hero.png", pixel)
	before := put("shots/default--hero--before.png", pixel)
	after := put("shots/default--hero--after.png", pixel)
	return fixture{dir: dir, canvasDir: filepath.Join(dir, "canvas"), intentDir: filepath.Join(dir, "intent"), shots: J{"before": before, "after": after}}
}

func parseIntent(t *testing.T, md string) intent.Doc {
	t.Helper()
	d, errs := intent.Parse(md)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return d
}

type over struct {
	judge, diff, dissatisfied, selfCheck any
	hasSelfCheck                         bool
	thoughts                             []Thought
	noThoughts                           bool
	noDiff                               bool
	intentMD                             string
	scores                               map[string]float64
	viewports                            []Viewport
	canvasDir                            string
	questions                            *Questions
}

// two is the phase-two inputs of a round; one() the phase-one inputs.
func buildWith(t *testing.T, f fixture, o over) (Report, error) {
	t.Helper()
	md := intentMD
	if o.intentMD != "" {
		md = o.intentMD
	}
	in := Inputs{Title: "首页改版", Intent: parseIntent(t, md), IntentDir: f.intentDir, CanvasDir: f.canvasDir, Scores: map[string]float64{"v1": 6.5, "v2": 7, "v3": 7.4}, Viewports: o.viewports}
	if o.scores != nil {
		in.Scores = o.scores
	}
	if o.canvasDir != "" {
		in.CanvasDir = o.canvasDir
	}
	if o.questions != nil {
		in.Questions = o.questions
	} else {
		round := &Round{Judge: parsed(t, fixtureJudge()), Diff: parsed(t, fixtureDiff(f.shots)), HasDiff: true, Thoughts: fixtureThoughts(t)}
		if o.judge != nil {
			round.Judge = parsed(t, o.judge)
		}
		if o.diff != nil {
			round.Diff = parsed(t, o.diff)
		}
		if o.noDiff {
			round.Diff, round.HasDiff = nil, false
		}
		if o.dissatisfied != nil {
			round.Dissatisfied = parsed(t, o.dissatisfied)
		}
		if o.hasSelfCheck {
			round.SelfCheck, round.HasSelfCheck = parsed(t, o.selfCheck), true
		}
		if o.thoughts != nil {
			round.Thoughts = o.thoughts
		}
		if o.noThoughts {
			round.Thoughts = nil
		}
		in.Round = round
	}
	return Build(in)
}

func build(t *testing.T, f fixture, o over) Report {
	t.Helper()
	r, err := buildWith(t, f, o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func refused(t *testing.T, f fixture, o over, re string) {
	t.Helper()
	_, err := buildWith(t, f, o)
	if err == nil || !regexp.MustCompile(re).MatchString(err.Error()) {
		t.Errorf("want an error matching %s, got %v", re, err)
	}
}

func fixtureQuestions(f fixture) *Questions {
	return &Questions{
		Questions: []string{"首屏用大图还是纯文字？", "标题居左还是居中？"},
		Candidates: []Candidate{
			{Source: "Mobbin · Linear 首页", What: "大标题居左、留白多", Image: filepath.Join(f.intentDir, "research/linear-hero.png"), Block: "首页首屏"},
			{Source: "Mobbin · Stripe 定价", What: "价格数字最大", Block: "订阅卡片"},
		},
	}
}

// ---- reading the page back ----

func sectionOrder(html string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`<section data-section="([a-z]+)"`).FindAllStringSubmatch(html, -1) {
		out = append(out, m[1])
	}
	return out
}

func partOrder(html string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`<div data-part="([a-z]+)"`).FindAllStringSubmatch(html, -1) {
		out = append(out, m[1])
	}
	return out
}

// sectionOf is the text of one top-level block.
func sectionOf(html, name string) string {
	return regexp.MustCompile(`<section data-section="` + name + `"[\s\S]*?</section>`).FindString(html)
}

func partOf(html, name string) string {
	return regexp.MustCompile(`<div data-part="` + name + `"[\s\S]*?<!-- /` + name + ` -->`).FindString(html)
}

func textOf(s string) string {
	s = regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, "")
	return strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(s, " "))
}

type frame struct{ src, width, height string }

func framesOf(html string) []frame {
	var out []frame
	for _, m := range regexp.MustCompile(`<iframe[^>]*>`).FindAllString(html, -1) {
		attr := func(n string) string {
			if x := regexp.MustCompile(`\b` + n + `="([^"]*)"`).FindStringSubmatch(m); x != nil {
				return x[1]
			}
			return ""
		}
		out = append(out, frame{attr("src"), attr("width"), attr("height")})
	}
	return out
}

func match(t *testing.T, s, re string) {
	t.Helper()
	if !regexp.MustCompile(re).MatchString(s) {
		t.Errorf("%s does not match:\n%s", re, s)
	}
}

func count(s, re string) int { return len(regexp.MustCompile(re).FindAllStringIndex(s, -1)) }

func fileNames(r Report) []string {
	var out []string
	for _, f := range r.Files {
		out = append(out, f.Path)
	}
	return out
}

func has(r Report, path string) bool {
	for _, f := range r.Files {
		if f.Path == path {
			return true
		}
	}
	return false
}

func entryOf(entries []Entry, pred func(Entry) bool) Entry {
	for _, e := range entries {
		if pred(e) {
			return e
		}
	}
	return Entry{}
}

func byOpinion(n int) func(Entry) bool { return func(e Entry) bool { return e.Opinion == n } }

// ---- the page, both phases ----

func TestPhaseTwoPageHasTheThreeBlocksInOrder(t *testing.T) {
	r := build(t, setup(t), over{})
	if got := sectionOrder(r.Page); !reflect.DeepEqual(got, []string{"current", "decide", "intent"}) {
		t.Fatal(got)
	}
	if got := partOrder(sectionOf(r.Page, "decide")); !reflect.DeepEqual(got, []string{"opinions", "reasoning", "changes"}) {
		t.Fatal(got)
	}
}

func TestPhaseOnePageHasTheThreeBlocksInOrderWithTheQuestionsAndTheCandidates(t *testing.T) {
	f := setup(t)
	r := build(t, f, over{questions: fixtureQuestions(f)})
	if got := sectionOrder(r.Page); !reflect.DeepEqual(got, []string{"current", "decide", "intent"}) {
		t.Fatal(got)
	}
	decide := sectionOf(r.Page, "decide")
	if got := partOrder(decide); !reflect.DeepEqual(got, []string{"questions", "candidates"}) {
		t.Fatal(got)
	}
	match(t, partOf(decide, "questions"), `首屏用大图还是纯文字？`)
	match(t, partOf(decide, "questions"), `标题居左还是居中？`)
	cands := partOf(decide, "candidates")
	match(t, cands, `Mobbin · Linear 首页`)
	match(t, cands, `大标题居左、留白多`)
	match(t, cands, `价格数字最大`)
	// the picture of a candidate travels with the page; the one without a picture just has none
	if n := count(cands, `<img `); n != 1 {
		t.Fatal(n)
	}
	// numbers are unique and consecutive from 1 across the questions and then the candidates
	var nums []string
	for _, m := range regexp.MustCompile(`class="num">#(\d+)<`).FindAllStringSubmatch(decide, -1) {
		nums = append(nums, m[1])
	}
	if !reflect.DeepEqual(nums, []string{"1", "2", "3", "4"}) {
		t.Fatal(nums)
	}
	if strings.Contains(r.Page, "评委") {
		t.Fatal("phase one has no critic")
	}
}

func TestACandidatePictureThatIsMissingStopsThePage(t *testing.T) {
	f := setup(t)
	q := fixtureQuestions(f)
	q.Candidates[0].Image = filepath.Join(f.dir, "nope.png")
	refused(t, f, over{questions: q}, `candidate .*nope\.png`)
}

func TestAPhaseOneRoundWithNothingToAskIsRefused(t *testing.T) {
	f := setup(t)
	refused(t, f, over{questions: &Questions{}}, `at least one question`)
}

func TestExactlyOnePhaseIsGiven(t *testing.T) {
	f := setup(t)
	_, err := Build(Inputs{Title: "x", Intent: parseIntent(t, intentMD), IntentDir: f.intentDir, CanvasDir: f.canvasDir})
	if err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatal(err)
	}
	q := fixtureQuestions(f)
	_, err = Build(Inputs{Title: "x", Intent: parseIntent(t, intentMD), IntentDir: f.intentDir, CanvasDir: f.canvasDir, Questions: q, Round: &Round{}})
	if err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatal(err)
	}
}

// ---- block one: the current design ----

func TestTheTopFrameIsTheLatestVersionAndOnlyItsFilesTravelWithThePage(t *testing.T) {
	r := build(t, setup(t), over{})
	frames := framesOf(sectionOf(r.Page, "current"))
	if len(frames) != 1 || frames[0].src != "v4.html" {
		t.Fatal(frames)
	}
	if !has(r, "index.html") || !has(r, "v4.html") {
		t.Fatal(fileNames(r))
	}
	for _, old := range []string{"v1.html", "v2.html", "v3.html"} {
		if has(r, old) {
			t.Errorf("an older version is only listed, never copied: %s", old)
		}
	}
	// no switch bar: the page never links the other versions as pages
	if strings.Contains(sectionOf(r.Page, "current"), "v3.html") {
		t.Fatal("no switcher")
	}
}

func TestTheLatestVersionIsTheHighestNumberNotTheLastInTheAlphabet(t *testing.T) {
	f := setup(t)
	os.WriteFile(filepath.Join(f.canvasDir, "v10.html"), []byte("<html>v10</html>"), 0o644)
	r := build(t, f, over{scores: map[string]float64{"v1": 6.5}})
	if got := framesOf(r.Page); len(got) != 1 || got[0].src != "v10.html" {
		t.Fatal(got)
	}
}

func TestTheVersionHistoryListsEveryVersionWithItsScoreTheLatestFromTheJudge(t *testing.T) {
	r := build(t, setup(t), over{})
	m := regexp.MustCompile(`<p class="versions"[\s\S]*?</p>`).FindString(r.Page)
	if got := textOf(m); got != "v1 6.5 · v2 7 · v3 7.4 · v4 7" {
		t.Fatal(got)
	}
	// the judge's score for this round is the latest version's, and wins over a score file entry for it
	r = build(t, setup(t), over{scores: map[string]float64{"v1": 6.5, "v4": 3}})
	if got := textOf(regexp.MustCompile(`<p class="versions"[\s\S]*?</p>`).FindString(r.Page)); got != "v1 6.5 · v2 · v3 · v4 7" {
		t.Fatal(got)
	}
}

func TestInPhaseOneTheVersionsHaveNoScoreAndStillAreListed(t *testing.T) {
	f := setup(t)
	r := build(t, f, over{questions: fixtureQuestions(f), scores: map[string]float64{}})
	if got := textOf(regexp.MustCompile(`<p class="versions"[\s\S]*?</p>`).FindString(r.Page)); got != "v1 · v2 · v3 · v4" {
		t.Fatal(got)
	}
}

func TestAScoreForAVersionThatIsNotThereIsRefused(t *testing.T) {
	refused(t, setup(t), over{scores: map[string]float64{"v9": 5}}, `v9`)
}

func TestOneFrameForEachViewportInTheOrderGiven(t *testing.T) {
	r := build(t, setup(t), over{viewports: []Viewport{{"手机", 390, 844}, {"桌面", 1280, 800}}})
	frames := framesOf(sectionOf(r.Page, "current"))
	if len(frames) != 2 || frames[0] != (frame{"v4.html", "390", "844"}) || frames[1] != (frame{"v4.html", "1280", "800"}) {
		t.Fatal(frames)
	}
	cur := sectionOf(r.Page, "current")
	if strings.Index(cur, "手机") > strings.Index(cur, "桌面") || strings.Index(cur, "手机") < 0 {
		t.Fatal("each frame says whose viewport it is")
	}
}

func TestTheLatestVersionTravelsWithEverythingItLoadsAndNothingMore(t *testing.T) {
	r := build(t, setup(t), over{})
	for _, want := range []string{"style.css", "img/hero.png", "img/hero@2x.png", "img/bg.png", "img/card.png", "fonts/a.woff2"} {
		if !has(r, want) {
			t.Errorf("missing %s in %v", want, fileNames(r))
		}
	}
	for _, not := range []string{"img/old-one.png", "img/old-three.png", "work/notes.md"} {
		if has(r, not) {
			t.Errorf("must not travel: %s", not)
		}
	}
}

func TestACanvasThatLoadsAFileThatIsNotThereIsRefusedWithTheFileNamed(t *testing.T) {
	f := setup(t)
	os.Remove(filepath.Join(f.canvasDir, "img/bg.png"))
	refused(t, f, over{}, `v4\.html[\s\S]*img/bg\.png`)
}

func TestACanvasThatLoadsAFileOutsideItsDirectoryIsRefused(t *testing.T) {
	f := setup(t)
	os.WriteFile(filepath.Join(f.canvasDir, "v5.html"), []byte(`<img src="../intent/research/linear-hero.png">`), 0o644)
	refused(t, f, over{}, `outside the canvas directory`)
}

func TestACanvasDirectoryWithNoVersionIsRefused(t *testing.T) {
	refused(t, setup(t), over{canvasDir: t.TempDir()}, `no v<N>\.html`)
}

// ---- block two, phase two: what the human is asked to settle ----

func TestTheOpinionsTheAssessmentsAndTheChangesAreNumberedOnlyWhereTheHumanAnswers(t *testing.T) {
	r := build(t, setup(t), over{})
	decide := sectionOf(r.Page, "decide")
	var nums []string
	for _, m := range regexp.MustCompile(`class="num">#(\d+)<`).FindAllStringSubmatch(decide, -1) {
		nums = append(nums, m[1])
	}
	if !reflect.DeepEqual(nums, []string{"1", "2", "3", "4", "5", "6"}) {
		t.Fatal(nums)
	}
	if partOf(decide, "changes") == "" || strings.Contains(partOf(decide, "changes"), `class="num"`) {
		t.Fatal("changes are shown, not answered")
	}
	var kinds []string
	for _, e := range r.Entries {
		kinds = append(kinds, e.Section)
	}
	if !reflect.DeepEqual(kinds, []string{"opinions", "opinions", "opinions", "opinions", "reasoning", "reasoning"}) {
		t.Fatal(kinds)
	}
}

func TestTheCriticsScoreAndNoteHeadTheOpinions(t *testing.T) {
	r := build(t, setup(t), over{})
	op := partOf(sectionOf(r.Page, "decide"), "opinions")
	match(t, op, `<strong>7</strong> / 10`)
	match(t, op, `整体接近，退出入口的取舍要人定`)
	if strings.Contains(r.Page, "停由你定") {
		t.Fatal("the score now decides when the loop stops")
	}
}

func TestADirectionOpinionTheHumanWasUnhappyAboutRecommendsReopeningTheIntentGrillWithTheirWords(t *testing.T) {
	r := build(t, setup(t), over{dissatisfied: L{J{"opinion": 1, "quote": "退出入口放二级菜单我不要，找不到"}}})
	e := entryOf(r.Entries, byOpinion(1))
	if e.Recommend != RecommendReopen || RecommendReopen != "回意图 grill 重开这一块" {
		t.Fatal(e)
	}
	match(t, r.Page, `推荐：回意图 grill 重开这一块`)
	match(t, r.Page, `退出入口放二级菜单我不要，找不到`)
	if strings.Contains(r.Page, "imagine") {
		t.Fatal("imagine is gone")
	}
}

func TestADirectionOpinionWithNoMarkRecommendsKeeping(t *testing.T) {
	r := build(t, setup(t), over{})
	e := entryOf(r.Entries, byOpinion(1))
	if e.Recommend != RecommendKeep || strings.Contains(r.Page, RecommendReopen) {
		t.Fatal(e)
	}
}

func TestAMarkOnAnOpinionThatIsNotADirectionOneOrOutOfRangeIsRefused(t *testing.T) {
	f := setup(t)
	refused(t, f, over{dissatisfied: L{J{"opinion": 2, "quote": "不满意"}}}, `not a direction opinion`)
	refused(t, f, over{dissatisfied: L{J{"opinion": 9, "quote": "不满意"}}}, `opinion numbers 1–4`)
	refused(t, f, over{dissatisfied: L{J{"opinion": 1, "quote": " "}}}, `human's own words`)
}

func TestEachAssessedThoughtShowsTheHumansOwnWordsThenTheVerdictAndReason(t *testing.T) {
	r := build(t, setup(t), over{})
	re := partOf(sectionOf(r.Page, "decide"), "reasoning")
	match(t, re, `你说：「退出入口我想保持在一级，不要藏起来」`)
	match(t, re, `→ 评委：<span class="tag">成立</span>，理由：保持一级入口符合人的意图`)
	match(t, re, `你说：「卡片阴影可以留一点，<br>但不要太重」`)
	if strings.Contains(r.Page, "三卡布局我就要这样") {
		t.Fatal("the thought nobody assessed is not shown")
	}
}

func TestAThoughtTheCriticAssessedWithNoWordsIsRefusedEveryMissingOneListed(t *testing.T) {
	f := setup(t)
	refused(t, f, over{thoughts: []Thought{{ID: "1", Quote: "退出入口我想保持在一级"}}}, `no words from the human[\s\S]*: 2$`)
	refused(t, f, over{thoughts: []Thought{}}, `thoughts the critic assessed: 1, 2`)
	refused(t, f, over{noThoughts: true}, `thoughts must be an array`)
}

func TestThoughtsMdIsReadOneThoughtPerLineWithContinuationLines(t *testing.T) {
	got, err := ParseThoughts("1 | 甲\n\n1.2 | 乙\n丙\n")
	if err != nil || !reflect.DeepEqual(got, []Thought{{"1", "甲"}, {"1.2", "乙\n丙"}}) {
		t.Fatal(got, err)
	}
	if _, err := ParseThoughts("开头没有编号\n1 | 甲"); err == nil || !strings.Contains(err.Error(), "line 1: expected") {
		t.Fatal(err)
	}
	if _, err := ParseThoughts("1 | 甲\n1 | 乙"); err == nil || !strings.Contains(err.Error(), "thought 1 appears twice") {
		t.Fatal(err)
	}
}

func TestAQuietRoundSaysThereIsNothingToSettle(t *testing.T) {
	judge := J{"findings": L{}, "reasoning": L{}, "score": 9, "note": nil}
	r := build(t, setup(t), over{judge: judge, noDiff: true})
	match(t, r.Page, `评委这一轮没有提意见`)
	match(t, r.Page, `这一轮没有要评估的思路`)
	match(t, r.Page, `评委没有写总评`)
	match(t, r.Page, `没有可比的上一版`)
	match(t, r.Summary, `没有要特别注意的项`)
}

// ---- block two, phase two: what changed since the version the human last saw ----

func changesOf(r Report) string { return partOf(sectionOf(r.Page, "decide"), "changes") }

func TestAChangeBelowTheToleranceIsNotListedAndABlockLevelOneAboveItIs(t *testing.T) {
	r := build(t, setup(t), over{})
	ch := changesOf(r)
	match(t, ch, `hero`)
	match(t, ch, `height：300 → 360`)
	match(t, ch, `badge`)
	for _, hidden := range []string{"tagline", "footer-line"} {
		if strings.Contains(ch, hidden) {
			t.Errorf("below the tolerance, must not be listed: %s", hidden)
		}
	}
}

func TestABlockThatOnlyMovedBecauseAnotherInTheSameStateGrewIsNotListed(t *testing.T) {
	r := build(t, setup(t), over{})
	if strings.Contains(changesOf(r), "cards") {
		t.Fatal("a ripple shift")
	}
	// the same move with nothing that could have pushed it is a change of its own
	d := J{"mode": "canvas-diff", "changed": L{J{"state": "default", "anchor": "cards", "kind": "changed",
		"changes": L{J{"property": "top", "before": 400, "after": 460, "delta": 60}}, "pixelPercent": 30.0, "shots": nil}}}
	r = build(t, setup(t), over{diff: d})
	match(t, changesOf(r), `cards`)
}

func TestAMoveJustOverTheToleranceCountsAndJustUnderDoesNot(t *testing.T) {
	mk := func(delta float64) Report {
		d := J{"mode": "canvas-diff", "changed": L{J{"state": "default", "anchor": "title", "kind": "changed",
			"changes": L{J{"property": "left", "before": 10, "after": 10 + delta, "delta": delta}}, "pixelPercent": 0.0, "shots": nil}}}
		return build(t, setup(t), over{diff: d})
	}
	if !strings.Contains(changesOf(mk(1.5)), "title") || strings.Contains(changesOf(mk(1.0)), "title") || strings.Contains(changesOf(mk(-0.9)), "title") {
		t.Fatal("tolerance is ±1px")
	}
}

func TestATokenChangeIsAlwaysListedAndAPixelOnlyDifferenceNeedsMoreThanTheBudget(t *testing.T) {
	d := J{"mode": "canvas-diff", "changed": L{
		J{"state": "default", "anchor": "cta", "kind": "changed", "changes": L{J{"property": "backgroundColor", "before": "rgb(0, 0, 0)", "after": "rgb(10, 10, 10)", "delta": nil}}, "pixelPercent": 0.01, "shots": nil},
		J{"state": "default", "anchor": "photo", "kind": "changed", "changes": L{}, "pixelPercent": 4.2, "shots": nil},
		J{"state": "default", "anchor": "dots", "kind": "changed", "changes": L{}, "pixelPercent": 1.0, "shots": nil},
	}}
	ch := changesOf(build(t, setup(t), over{diff: d}))
	match(t, ch, `cta`)
	match(t, ch, `photo`)
	if strings.Contains(ch, "dots") {
		t.Fatal("exactly the budget is not over it")
	}
}

func TestTheChangesShowTheBeforeAndAfterPicturesAsFilesOfThePage(t *testing.T) {
	r := build(t, setup(t), over{})
	ch := changesOf(r)
	srcs := regexp.MustCompile(`<img [^>]*src="([^"]+)"`).FindAllStringSubmatch(ch, -1)
	if len(srcs) != 2 {
		t.Fatal(srcs)
	}
	for _, s := range srcs {
		if strings.HasPrefix(s[1], "data:") || strings.HasPrefix(s[1], "/") || !has(r, s[1]) {
			t.Errorf("%s must be a file the page carries: %v", s[1], fileNames(r))
		}
	}
}

func TestACountOfWhatWasLeftOutIsSaidSoNobodyWondersWhereItWent(t *testing.T) {
	r := build(t, setup(t), over{})
	match(t, changesOf(r), `另有 3 处没列`)
	match(t, r.Summary, `变了什么：2 处`)
}

func TestADiffThatIsNotACanvasDiffIsRefused(t *testing.T) {
	f := setup(t)
	refused(t, f, over{diff: J{"mode": "measure"}}, `canvas-diff`)
	refused(t, f, over{diff: J{"mode": "canvas-diff", "changed": "x"}}, `diff\.changed must be an array`)
}

func TestTheDesignersSelfCheckReasonSitsBesideTheChangeItIsAbout(t *testing.T) {
	sc := L{J{"state": "default", "anchor": "hero", "what": "标题加粗", "why": "层次不够"}, J{"state": "other", "anchor": "x", "what": "w", "why": "y"}}
	r := build(t, setup(t), over{selfCheck: sc, hasSelfCheck: true})
	match(t, changesOf(r), `designer 自检：</strong>层次不够`)
	match(t, changesOf(r), `designer 没说明为什么改`) // the added badge has no entry
	if len(r.UnmatchedSelfCheck) != 1 || r.UnmatchedSelfCheck[0].Anchor != "x" {
		t.Fatal(r.UnmatchedSelfCheck)
	}
	if strings.Contains(build(t, setup(t), over{}).Page, "designer 自检") {
		t.Fatal("without the input the page says nothing about reasons")
	}
	f := setup(t)
	refused(t, f, over{selfCheck: J{"state": "a"}, hasSelfCheck: true}, `selfCheck must be an array`)
	refused(t, f, over{selfCheck: L{J{"state": "a", "anchor": "x", "what": "w"}}, hasSelfCheck: true}, `selfCheck\[0\]\.why`)
	refused(t, f, over{selfCheck: L{sc[0], sc[0]}, hasSelfCheck: true}, `written twice`)
}

// ---- block three: the current intent ----

func TestTheIntentBlockHoldsOnlyWhatTheFileKeepsAndNeverTheExcluded(t *testing.T) {
	r := build(t, setup(t), over{})
	in := sectionOf(r.Page, "intent")
	for _, want := range []string{"首页首屏", "首屏一眼看到产品是什么，留白多", "我喜欢这种留白，标题别居中", "Mobbin · Linear 首页", "大标题居左、留白多", "订阅卡片", "价格要大", "标题小 2px", "保持三卡", "首屏用大图还是纯文字"} {
		if !strings.Contains(in, want) {
			t.Errorf("the intent block lacks %s", want)
		}
	}
	for _, gone := range []string{"深色首屏方案", "拼贴式布局", "已排除"} {
		if strings.Contains(r.Page, gone) {
			t.Errorf("the excluded must not be on the page: %s", gone)
		}
	}
	if n := count(in, `<article `); n != 2 {
		t.Fatalf("two intent entries, got %d", n)
	}
}

func TestAnIntentPictureTravelsWithThePage(t *testing.T) {
	r := build(t, setup(t), over{})
	srcs := regexp.MustCompile(`<img [^>]*src="([^"]+)"`).FindAllStringSubmatch(sectionOf(r.Page, "intent"), -1)
	if len(srcs) != 1 || !has(r, srcs[0][1]) {
		t.Fatal(srcs, fileNames(r))
	}
}

func TestAnIntentPictureThatIsMissingStopsThePage(t *testing.T) {
	f := setup(t)
	os.Remove(filepath.Join(f.intentDir, "research/linear-hero.png"))
	refused(t, f, over{}, `linear-hero\.png`)
}

func TestWithNoForksThereIsNoForksPart(t *testing.T) {
	md := strings.Replace(intentMD, "## 还没定的分叉\n\n- 首屏用大图还是纯文字\n", "", 1)
	r := build(t, setup(t), over{intentMD: md})
	if strings.Contains(r.Page, "还没定") {
		t.Fatal("no fork, no part")
	}
}

// ---- the page as a whole ----

func TestTextFromTheInputsIsEscaped(t *testing.T) {
	judge := fixtureJudge()
	judge["findings"].(L)[0].(J)["detail"] = `<script>alert(1)</script> & "x"`
	r := build(t, setup(t), over{judge: judge, intentMD: strings.Replace(intentMD, "价格要大", "<b>价格</b>要大", 1)})
	if strings.Contains(r.Page, "<script>alert(1)") || strings.Contains(r.Page, "<b>价格") {
		t.Fatal("not escaped")
	}
	match(t, r.Page, `&lt;script&gt;alert\(1\)&lt;/script&gt; &amp; &quot;x&quot;`)
}

func TestThePageIsSelfContainedInItsDirectory(t *testing.T) {
	r := build(t, setup(t), over{})
	if regexp.MustCompile(`(?i)<link[^>]+href=["']?(https?:|/)`).MatchString(r.Page) || regexp.MustCompile(`(?i)<script`).MatchString(r.Page) {
		t.Fatal("the page itself loads nothing from outside and runs nothing")
	}
	for _, m := range regexp.MustCompile(`(?:src|href)="([^"#][^"]*)"`).FindAllStringSubmatch(r.Page, -1) {
		if strings.HasPrefix(m[1], "http") || strings.HasPrefix(m[1], "/") {
			t.Errorf("an outside address: %s", m[1])
		}
		p := strings.SplitN(m[1], "?", 2)[0]
		if !has(r, p) {
			t.Errorf("the page points at %s, which it does not carry: %v", p, fileNames(r))
		}
	}
}

func TestTheConversationTextHoldsTheVersionTheScoreAndTheItemsNeedingAttention(t *testing.T) {
	s := build(t, setup(t), over{dissatisfied: L{J{"opinion": 1, "quote": "退出入口放二级菜单我不要，找不到"}}}).Summary
	match(t, s, `v4`)
	match(t, s, `7 分`)
	match(t, s, `#1 方向性意见（quiz-exit），推荐回意图 grill 重开这一块`)
	for _, body := range []string{"退出入口应该整个挪进二级菜单", "保持一级入口符合人的意图", "整体接近", "http", "data:", "<"} {
		if strings.Contains(s, body) {
			t.Errorf("summary must not carry: %s", body)
		}
	}
}

func TestPhaseOneSummaryCountsWhatIsAsked(t *testing.T) {
	f := setup(t)
	s := build(t, f, over{questions: fixtureQuestions(f)}).Summary
	match(t, s, `v4`)
	match(t, s, `2 个问题`)
	match(t, s, `2 个候选参考`)
}

func TestInputsThatCannotMakeASoundPageAreRefusedWithEveryProblemNamed(t *testing.T) {
	f := setup(t)
	bad := fixtureJudge()
	bad["findings"].(L)[0].(J)["kind"] = "other"
	bad["score"] = 11
	refused(t, f, over{judge: bad}, `kind must be one of[\s\S]*score must be an integer`)
}

// ---- Write ----

func TestWriteMakesTheDirectoryAndReplacesWhatAnEarlierRoundLeft(t *testing.T) {
	f := setup(t)
	out := filepath.Join(t.TempDir(), "page")
	if err := Write(out, build(t, f, over{})); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"index.html", "v4.html", "style.css", "img/hero.png", "fonts/a.woff2"} {
		if _, err := os.Stat(filepath.Join(out, p)); err != nil {
			t.Errorf("not written: %s", p)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(out, "index.html")); !bytes.Contains(b, []byte(`src="v4.html"`)) {
		t.Fatal("the page written is the page built")
	}
	// a later round with a newer version leaves no v4 behind
	os.WriteFile(filepath.Join(f.canvasDir, "v5.html"), []byte("<html>v5</html>"), 0o644)
	if err := Write(out, build(t, f, over{scores: map[string]float64{}})); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "v4.html")); err == nil {
		t.Fatal("the earlier round's version is still there")
	}
	if _, err := os.Stat(filepath.Join(out, "v5.html")); err != nil {
		t.Fatal("v5 is not there")
	}
}

func TestWriteWillNotEmptyADirectoryThatIsNotAPageOfItsOwn(t *testing.T) {
	f := setup(t)
	out := t.TempDir()
	os.WriteFile(filepath.Join(out, "precious.txt"), []byte("x"), 0o644)
	err := Write(out, build(t, f, over{}))
	if err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "precious.txt")); err != nil {
		t.Fatal("it was removed")
	}
}

// ---- the command line ----

func run(args ...string) (stdout, stderr string, code int) {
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

type cli struct {
	f   fixture
	out string
	arg map[string]string
}

// cliArgs writes the input files of a phase-two round and returns the arguments.
func cliTwo(t *testing.T) cli {
	t.Helper()
	f := setup(t)
	put := func(name string, v any) string {
		p := filepath.Join(f.dir, "in", name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		b, ok := v.([]byte)
		if !ok {
			if s, isStr := v.(string); isStr {
				b = []byte(s)
			} else {
				b, _ = json.Marshal(v)
			}
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := os.WriteFile(filepath.Join(f.intentDir, "intent.md"), []byte(intentMD), 0o644); err != nil {
		t.Fatal(err)
	}
	return cli{f: f, out: filepath.Join(f.dir, "page"), arg: map[string]string{
		"intent":   filepath.Join(f.intentDir, "intent.md"),
		"canvas":   f.canvasDir,
		"scores":   put("scores.json", map[string]float64{"v1": 6.5, "v2": 7, "v3": 7.4}),
		"judge":    put("judge.json", fixtureJudge()),
		"thoughts": put("thoughts.md", thoughtsMD),
		"diff":     put("diff.json", fixtureDiff(f.shots)),
		"out":      filepath.Join(f.dir, "page"),
	}}
}

func (c cli) args(extra ...string) []string {
	var a []string
	for _, k := range []string{"intent", "canvas", "scores", "judge", "thoughts", "diff", "out"} {
		if v, ok := c.arg[k]; ok {
			a = append(a, "--"+k, v)
		}
	}
	return append(a, extra...)
}

func TestTheCommandLineWritesTheDirectoryAndPrintsTheShortText(t *testing.T) {
	c := cliTwo(t)
	stdout, stderr, code := run(c.args("--title", "首页改版", "--viewport", "手机=390x844", "--viewport", "桌面=1280x800")...)
	if code != 0 {
		t.Fatal(code, stderr)
	}
	page, err := os.ReadFile(filepath.Join(c.out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if frames := framesOf(string(page)); len(frames) != 2 || frames[0].width != "390" {
		t.Fatal(frames)
	}
	match(t, string(page), `<title>首页改版`)
	match(t, stdout, `7 分`)
	match(t, stdout, `v4`)
	for _, p := range []string{"v4.html", "style.css", "img/hero.png"} {
		if _, err := os.Stat(filepath.Join(c.out, p)); err != nil {
			t.Errorf("not written: %s", p)
		}
	}
}

func TestTheCommandLineTakesTheQuestionsOfPhaseOne(t *testing.T) {
	c := cliTwo(t)
	q := filepath.Join(c.f.dir, "in", "questions.json")
	b, _ := json.Marshal(J{"questions": L{"首屏用大图还是纯文字？"}, "candidates": L{J{"source": "Mobbin · Linear 首页", "what": "大标题居左", "image": "../intent/research/linear-hero.png"}}})
	os.WriteFile(q, b, 0o644)
	stdout, stderr, code := run("--intent", c.arg["intent"], "--canvas", c.arg["canvas"], "--questions", q, "--out", c.out)
	if code != 0 {
		t.Fatal(code, stderr)
	}
	match(t, stdout, `1 个问题`)
	page, _ := os.ReadFile(filepath.Join(c.out, "index.html"))
	match(t, string(page), `data-part="questions"`)
}

func TestTheCommandLineExits2WhenAnInputIsUnsoundAnd1WhenCalledWrong(t *testing.T) {
	c := cliTwo(t)
	only2 := filepath.Join(c.f.dir, "in", "only2.md")
	os.WriteFile(only2, []byte("2 | 只写了第二条"), 0o644)
	c.arg["thoughts"] = only2
	_, stderr, code := run(c.args()...)
	if code != 2 {
		t.Fatal(code, stderr)
	}
	match(t, stderr, `no words from the human[\s\S]*: 1`)

	bad := cliTwo(t)
	os.WriteFile(bad.arg["intent"], []byte("## 意图条目\n\n### 页脚\n意图：收紧\n"), 0o644)
	_, stderr, code = run(bad.args()...)
	if code != 2 {
		t.Fatal(code, stderr)
	}
	match(t, stderr, `页脚[\s\S]*人的原话`)

	_, stderr, code = run()
	if code != 1 {
		t.Fatal(code)
	}
	match(t, stderr, `usage: dyna design report`)
	match(t, stderr, `missing: --intent --canvas --out`)
	if _, _, code := run("--nope"); code != 1 {
		t.Fatal("an unknown flag exits 1:", code)
	}
	ok := cliTwo(t)
	if _, _, code := run(ok.args("--judge", filepath.Join(ok.f.dir, "nope.json"))...); code != 1 {
		t.Fatal("an unreadable input file exits 1:", code)
	}
}

func TestTheOldResearchFlagIsGone(t *testing.T) {
	c := cliTwo(t)
	_, stderr, code := run(c.args("--research", "research-light.json")...)
	if code != 1 || !strings.Contains(stderr, "usage: dyna design report") || strings.Contains(stderr, "--research <") {
		t.Fatal(code, stderr)
	}
	if strings.Contains(Command().UsageString(), "research") {
		t.Fatal("the help still names it")
	}
}

func TestTheCommandLineNeedsExactlyOnePhase(t *testing.T) {
	c := cliTwo(t)
	delete(c.arg, "judge")
	_, stderr, code := run(c.args()...)
	if code != 1 {
		t.Fatal(code, stderr)
	}
	match(t, stderr, `--judge`)
	match(t, stderr, `--questions`)
	both := cliTwo(t)
	_, _, code = run(both.args("--questions", "q.json")...)
	if code != 1 {
		t.Fatal(code)
	}
}

func TestTheViewportFlagTakesNameEqualsWidthXHeight(t *testing.T) {
	c := cliTwo(t)
	_, stderr, code := run(c.args("--viewport", "手机390x844")...)
	if code != 1 || !strings.Contains(stderr, "手机390x844") {
		t.Fatal(code, stderr)
	}
	_, _, code = run(c.args("--viewport", "手机=390x844", "--viewport", "手机=100x100")...)
	if code != 1 {
		t.Fatal("a name twice", code)
	}
}

func TestTheCommandLineSaysWhichSelfCheckEntriesMatchedNothing(t *testing.T) {
	c := cliTwo(t)
	sc := filepath.Join(c.f.dir, "in", "self-check.json")
	b, _ := json.Marshal(L{J{"state": "default", "anchor": "hero", "what": "w", "why": "层次不够"}, J{"state": "results", "anchor": "sidebar", "what": "w", "why": "y"}})
	os.WriteFile(sc, b, 0o644)
	_, stderr, code := run(c.args("--self-check", sc)...)
	if code != 0 {
		t.Fatal(code, stderr)
	}
	match(t, stderr, `self-check entry results · sidebar matches no change on the page`)
}
