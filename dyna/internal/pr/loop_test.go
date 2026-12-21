package pr

import (
	"reflect"
	"strings"
	"testing"
)

// These are the assertions of the old review-loop.test.mjs, one test each, over the same inputs.

const loopText = `# PR #12 的 review loop

<!-- idea-loop-entry {"kind":"pause","round":1} -->
## 第 1 次停下 · 落地 3 张，等你决定 1 件
…汇报…

### 你的批示（2026-10-13 09:10）
> 03 选 A

### 做了什么
- 03 的决定写回工单，03 和 05 继续（提交链接）

<!-- idea-loop-entry {"kind":"review","round":1} -->
## Review 第 1 轮
…结论…

### 你的批示（2026-10-13 14:02）
> S1 接受，C1 修

### 做了什么
- S1 写回 spec；C1 已修

### 你的批示（2026-10-13 15:30）
> C1 的回归测试补一下
`

func parseText(t *testing.T, text string) []Entry {
	t.Helper()
	e, err := ParseLoop(text)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func settledOf(es []Entry) []bool {
	var out []bool
	for _, e := range es {
		out = append(out, e.Settled)
	}
	return out
}

func TestEntriesComeOutInOrderWithTheirKindRoundAndBody(t *testing.T) {
	e := parseText(t, loopText)
	type row struct {
		kind    string
		round   int
		rulings int
	}
	var got []row
	var sources []string
	for _, x := range e {
		got = append(got, row{x.Kind, x.Round, x.Rulings})
		sources = append(sources, x.Source)
	}
	if !reflect.DeepEqual(got, []row{{"pause", 1, 1}, {"review", 1, 2}}) {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(sources, []string{"impl", "review"}) { // a legacy pause entry is a report from implementation
		t.Fatal(sources)
	}
	mustMatch(t, "^## 第 1 次停下", e[0].Body)
	mustNotMatch(t, "review loop", e[0].Body) // the title is not part of an entry
}

func TestAnEntryIsSettledOnlyWhenItsLatestRulingHasBeenActedOn(t *testing.T) {
	e := parseText(t, loopText)
	if !reflect.DeepEqual(settledOf(e), []bool{true, false}) {
		t.Fatal(settledOf(e))
	}
	if got := Unsettled(e); !reflect.DeepEqual(got, []Ref{{"review", 1}}) {
		t.Fatal(got)
	}
	if parseText(t, `<!-- idea-loop-entry {"kind":"review","round":2} -->`+"\n## Review 第 2 轮")[0].Settled { // no ruling yet
		t.Fatal("no 做了什么, not settled")
	}
}

func TestTheNextRoundCountsPerKindStartingAt1ForAnEmptyFile(t *testing.T) {
	e := parseText(t, loopText)
	if NextRound(e, "review", "") != 2 || NextRound(e, "pause", "") != 2 || NextRound(parseText(t, ""), "review", "") != 1 {
		t.Fatal(NextRound(e, "review", ""), NextRound(e, "pause", ""))
	}
}

// One kind of report: stops during implementation and review rounds are both a Review 汇报. The marker says where
// it came from; rounds are counted per source, so review rounds keep starting at 1 and the two-round automatic cap
// is not eaten by implementation stops.
const mergedText = loopText + `
<!-- idea-loop-entry {"kind":"review","round":2,"from":"impl"} -->
## 第 3 次 · 来自实现
**结论**：落地 2 张。

### 做了什么
- 继续下一批
`

func TestAReview汇报FromImplementationIsAReviewEntryWithFromImplCountedApartFromReviewRounds(t *testing.T) {
	e := parseText(t, mergedText)
	type row struct {
		kind, source string
		round        int
	}
	var got []row
	for _, x := range e {
		got = append(got, row{x.Kind, x.Source, x.Round})
	}
	if !reflect.DeepEqual(got, []row{{"pause", "impl", 1}, {"review", "review", 1}, {"review", "impl", 2}}) {
		t.Fatal(got)
	}
	if NextRound(e, "review", "") != 2 { // implementation stops do not use up a review round
		t.Fatal("review")
	}
	if NextRound(e, "review", "impl") != 3 { // the legacy pause counts as an implementation report
		t.Fatal("impl")
	}
	if NextRound(parseText(t, ""), "review", "impl") != 1 {
		t.Fatal("empty")
	}
	_, err := ParseLoop(`<!-- idea-loop-entry {"kind":"review","round":1,"from":"nowhere"} -->`)
	wantErr(t, "bad entry marker", err)
}

func TestAnImplementationReportIsArchivedUnderItsOwnMarkerAndLabelTheSameRoundNumberOfAnotherSourceIsNotMistakenForIt(t *testing.T) {
	e := parseText(t, mergedText)
	body, err := ArchiveBody(e[2])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(body, ArchiveMarker("review", 2, "impl")) {
		t.Fatal(body)
	}
	mustMatch(t, "实现阶段第 2 次汇报在会话里进行", body)
	// legacy markers, written before the kinds were merged, still mark their entries as posted
	posted := []string{ArchiveMarker("pause", 1, ""), ArchiveMarker("review", 1, "")}
	left := ToArchive(e, posted)
	if len(left) != 1 || left[0].Kind != "review" || left[0].Source != "impl" || left[0].Round != 2 {
		t.Fatal(left)
	}
	// a review round 2 is not the implementation report 2
	if n := len(ToArchive(e, []string{ArchiveMarker("review", 2, "")})); n != 3 {
		t.Fatal(n)
	}
}

func TestTheOne要你决定HeadingHoldsAnEntryForARulingTheOlderBoldMarkAndTheOld需要你决定HeadingStillDo(t *testing.T) {
	entry := func(body string) string {
		return `<!-- idea-loop-entry {"kind":"review","round":3,"from":"impl"} -->` + "\n## 第 3 次 · 来自实现\n" + body
	}
	asks := func(heading string) string {
		return entry("\n" + heading + "\n\n#### T03 · 卡在哪\n现状……\n\n### 做了什么\n- 其余继续\n")
	}
	for _, h := range []string{"### 要你决定", "### 需要你决定", "#### S1 · 标题\n**要你决定**：A，还是 B？"} {
		if parseText(t, asks(h))[0].Settled {
			t.Errorf("%q should hold the entry", h)
		}
	}
	if !parseText(t, entry("\n### 已按规则处理\n- 一条\n\n### 做了什么\n- 继续\n"))[0].Settled {
		t.Fatal("nothing asked, and said what was done")
	}
	// and once ruled on and acted on, it is settled as before
	if !parseText(t, asks("### 要你决定")+"\n### 你的批示（2026-11-01 10:00）\n> T03 选 A\n\n### 做了什么\n- 03 按 A 做了\n")[0].Settled {
		t.Fatal("ruled on and acted on")
	}
}

func TestAMalformedMarkerIsAnErrorNotASilentlyDroppedEntry(t *testing.T) {
	_, err := ParseLoop(`<!-- idea-loop-entry {"kind":"note","round":1} -->`)
	wantErr(t, "bad entry marker", err)
	for _, bad := range []string{`{"kind":"review"}`, `{"kind":"review","round":1.5}`, `{"kind":"review","round":"1"}`, `{"kind":"review","round":1,"from":null}`, `{"kind":7,"round":1}`} {
		if _, err := ParseLoop("<!-- idea-loop-entry " + bad + " -->"); err == nil {
			t.Errorf("%s should be refused", bad)
		}
	}
}

func TestAnEntryCarriesItsTierAndAnOlderEntryWithoutOneIsHeavy(t *testing.T) {
	e := parseText(t, `<!-- idea-loop-entry {"kind":"review","round":1,"tier":"light"} -->
## Review 第 1 轮
<!-- idea-loop-entry {"kind":"review","round":2,"tier":"heavy"} -->
## Review 第 2 轮
<!-- idea-loop-entry {"kind":"review","round":3} -->
## Review 第 3 轮
`)
	var tiers []string
	for _, x := range e {
		tiers = append(tiers, x.Tier)
	}
	if !reflect.DeepEqual(tiers, []string{"light", "heavy", "heavy"}) {
		t.Fatal(tiers)
	}
	// the tier is not part of what tells entries apart: archiving an entry with a tier finds its older marker
	if left := ToArchive(e[:1], []string{ArchiveMarker("review", 1, "")}); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestATierOtherThanLightOrHeavyIsABadEntryMarker(t *testing.T) {
	for _, bad := range []string{`{"kind":"review","round":1,"tier":"fast"}`, `{"kind":"review","round":1,"tier":1}`, `{"kind":"review","round":1,"tier":null}`, `{"kind":"review","round":1,"tier":""}`} {
		_, err := ParseLoop("<!-- idea-loop-entry " + bad + " -->")
		wantErr(t, "bad entry marker", err)
	}
}

func TestArchivingPostsEachEntryOnceLabelledAsARecordSignedByNobody(t *testing.T) {
	e := parseText(t, loopText)
	already := []string{ArchiveMarker("pause", 1, "") + "\n…", "人写的评论"}
	left := ToArchive(e, already)
	if len(left) != 1 || left[0].Kind != "review" || left[0].Round != 1 {
		t.Fatal(left)
	}
	body, err := ArchiveBody(e[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(body, ArchiveMarker("review", 1, "")) {
		t.Fatal(body)
	}
	if strings.Contains(body, "由 Claude 代发") || strings.Contains(body, "🤖") {
		t.Fatal("the archive is signed by nobody:", body)
	}
	mustMatch(t, "review 第 1 轮在会话里进行", body)
}

func TestAnEntryTooLongForOneGitHubCommentIsRefusedBeforeItIsSent(t *testing.T) {
	_, err := ArchiveBody(Entry{Kind: "review", Round: 1, Source: "review", Body: strings.Repeat("x", 70000)})
	wantErr(t, "limit", err)
}

const ruledOnly = `<!-- idea-loop-entry {"kind":"review","round":1} -->
## Review 第 1 轮
**结论**：Spec 0 条、Standards 1 条，都已按规则处理。

### 已按规则处理
- C1：补了缺的说明文字（依据：仓库的文案规定；提交链接）

### 做了什么
- C1 已修并推送（提交链接）
`

func TestAReviewRoundWhoseFindingsWereAllHandledByRuleAndSaysWhatWasDoneIsSettledWithoutARuling(t *testing.T) {
	e := parseText(t, ruledOnly)[0]
	if e.Rulings != 0 || !e.Settled || len(Unsettled([]Entry{e})) != 0 {
		t.Fatal(e)
	}
}

func TestAReviewRoundThatStillAsksTheHumanSomethingOrHasNotSaidWhatWasDoneIsNotSettledWithoutARuling(t *testing.T) {
	asks := strings.Replace(ruledOnly, "### 做了什么", "#### S1 · 标题\n**要你决定**：A，还是 B？\n\n### 做了什么", 1)
	if parseText(t, asks)[0].Settled {
		t.Fatal("asks")
	}
	if parseText(t, ruledOnly[:strings.Index(ruledOnly, "### 做了什么")])[0].Settled {
		t.Fatal("has not said what was done")
	}
}

// A stop report is judged like a review round: it waits for the human only when it asks something (a 需要你决定
// section); otherwise saying what was done settles it. Unticked delivery items do not hold it: they go to the
// human in the final review report (pr-review's 交审核报告), not mid-implementation.
func pauseEntry(body string) string {
	return `<!-- idea-loop-entry {"kind":"pause","round":2} -->
## 第 2 次停下 · 落地 2 张，已按规则处理 1 件，等你决定 0 件

### 已按规则处理（不同意的，说「推翻某条」）
- **03 · 标题**：文案沿用全站写法。依据：首页的同类按钮
` + body
}

func TestAStopReportWithNoDecisionQuestionNoUntickedDeliveryItemAnd做了什么IsSettledWithoutARuling(t *testing.T) {
	e := parseText(t, pauseEntry("\n### 交付验收\n\n#### 03 · 标题\n无需人看\n\n### 做了什么\n- 继续下一批（提交链接）\n"))[0]
	if e.Rulings != 0 || !e.Settled || len(Unsettled([]Entry{e})) != 0 {
		t.Fatal(e)
	}
	if !parseText(t, pauseEntry("\n### 做了什么\n- 继续（提交链接）\n"))[0].Settled { // no delivery section at all
		t.Fatal("no delivery section")
	}
}

func TestAStopReportThatStillAsksTheHumanADecisionQuestionStaysUnsettledUntilRuledOn(t *testing.T) {
	asks := "\n### 需要你决定\n\n#### 03 · 卡在哪\n缺的是什么。\n\n- **A**：做法——代价\n- **B**：做法——代价\n\n推荐 A：理由\n\n### 做了什么\n- 其余继续\n"
	e := parseText(t, pauseEntry(asks))[0]
	if e.Rulings != 0 || e.Settled {
		t.Fatal(e)
	}
	if got := Unsettled([]Entry{e}); !reflect.DeepEqual(got, []Ref{{"pause", 2}}) {
		t.Fatal(got)
	}
	// ruled on and acted on: settled as before
	if !parseText(t, pauseEntry(asks+"\n### 你的批示（2026-10-20 10:00）\n> 03 选 A\n\n### 做了什么\n- 03 按 A 做了\n"))[0].Settled {
		t.Fatal("ruled on and acted on")
	}
}

func TestAStopReportWhoseDeliveryItemsAreStillUntickedIsSettledByItsActedOnTheyWaitForTheReviewReport(t *testing.T) {
	open := "\n### 交付验收\n\n#### 03 · 标题\n\n**动效**\n- [ ] 展开是否顺\n\n  ![..](x.gif)\n\n### 做了什么\n- 继续\n"
	if !parseText(t, pauseEntry(open))[0].Settled {
		t.Fatal("settled by 做了什么")
	}
	if parseText(t, pauseEntry(open[:strings.Index(open, "### 做了什么")]))[0].Settled {
		t.Fatal("without 做了什么 it is not settled")
	}
}

func TestAStopReportWithNoDecisionQuestionThatHasNotYetSaidWhatWasDoneIsUnsettled(t *testing.T) {
	if parseText(t, pauseEntry("\n### 交付验收\n\n#### 03 · 标题\n无需人看\n"))[0].Settled {
		t.Fatal("unsettled")
	}
}

func TestOverturningAHandledByRuleItemIsOneMoreRulingInTheSameEntryAndReopensItUntilItIsActedOn(t *testing.T) {
	overturned := ruledOnly + "\n### 你的批示（2026-10-19 16:00）\n> 推翻 C1，这个不用改\n\n"
	e := parseText(t, overturned)[0]
	if e.Rulings != 1 || e.Settled {
		t.Fatal(e)
	}
	mustMatch(t, "推翻 C1", e.Body)
	done := parseText(t, overturned+"### 做了什么\n- C1 改回去了（提交链接）\n")[0]
	if done.Rulings != 1 || !done.Settled {
		t.Fatal(done)
	}
}

func TestLocalFiguresAreFoundAndSwappedForTheirUploadedAddressesWebAddressesAreLeftAlone(t *testing.T) {
	body := "![重试流程](../pr-review/12/evidence/r1-s1-flow.png)\n![旧图](https://example.com/a.png)\n![同一张](../pr-review/12/evidence/r1-s1-flow.png)"
	if got := LocalFigures(body); !reflect.DeepEqual(got, []string{"../pr-review/12/evidence/r1-s1-flow.png"}) {
		t.Fatal(got)
	}
	out := WithFigureUrls(body, map[string]string{"r1-s1-flow.png": "https://github.com/a/b/blob/idea-loop-evidence-pr-12/r1-s1-flow.png?raw=true"})
	if strings.Count(out, "raw=true") != 2 {
		t.Fatal(out)
	}
	mustMatch(t, `example\.com`, out)
}

func TestAReplayIsAThirdKindOfEntryNumberedAmongReplaysArchivedWithItsOwnLabelAndTheOldKindsReadAsBefore(t *testing.T) {
	withReplay := loopText + `
<!-- idea-loop-entry {"kind":"replay","round":1} -->
## 规则回放 第 1 次 · 1 个用例，1 个过

### 做了什么
- 全部用例都过
`
	e := parseText(t, withReplay)
	type row struct {
		kind    string
		round   int
		settled bool
	}
	var got []row
	for _, x := range e {
		got = append(got, row{x.Kind, x.Round, x.Settled})
	}
	if !reflect.DeepEqual(got, []row{{"pause", 1, true}, {"review", 1, false}, {"replay", 1, true}}) {
		t.Fatal(got)
	}
	if NextRound(e, "replay", "") != 2 {
		t.Fatal("replay")
	}
	if NextRound(e, "review", "") != 2 { // a replay does not use up a review round
		t.Fatal("review")
	}
	body, err := ArchiveBody(e[2])
	if err != nil {
		t.Fatal(err)
	}
	mustMatch(t, "规则回放第 1 次在会话里进行", body)
}

func TestAVerifyEntryRecordsHeadIsSettledCountedIndependentlyAndArchivedWithItsRound(t *testing.T) {
	withVerify := loopText + `
<!-- idea-loop-entry {"kind":"verify","round":1,"head":"abc1234"} -->
## 全局验证 第 1 轮（head abc1234）
| 问题 | 结论 |
|---|---|
| 1 | 成立 |
`
	e := parseText(t, withVerify)
	if len(e) != 3 {
		t.Fatalf("want 3 entries, got %d", len(e))
	}
	v := e[2]
	if v.Kind != "verify" || v.Round != 1 || v.Source != "verify" || v.Head != "abc1234" || !v.Settled {
		t.Fatalf("unexpected verify entry: %+v", v)
	}
	if got := Unsettled(e); !reflect.DeepEqual(got, []Ref{{"review", 1}}) {
		t.Fatalf("verify should be settled, got unsettled: %+v", got)
	}
	if NextRound(e, "verify", "") != 2 {
		t.Fatalf("next verify round want 2, got %d", NextRound(e, "verify", ""))
	}
	if NextRound(parseText(t, ""), "verify", "") != 1 {
		t.Fatal("empty loop next verify should be 1")
	}
	if NextRound(e, "review", "") != 2 {
		t.Fatal("review round affected by verify")
	}
	if !HasVerifyForRound(e, 1) || HasVerifyForRound(e, 2) {
		t.Fatal("HasVerifyForRound mismatch")
	}
	for _, bad := range []string{`{"kind":"verify","round":1,"head":123}`, `{"kind":"verify","round":1,"head":null}`} {
		if _, err := ParseLoop("<!-- idea-loop-entry " + bad + " -->"); err == nil {
			t.Errorf("%s should be refused", bad)
		}
	}
	body, err := ArchiveBody(v)
	if err != nil {
		t.Fatal(err)
	}
	wantMarker := `<!-- idea-loop-archive {"kind":"verify","round":1,"head":"abc1234"} -->`
	if !strings.HasPrefix(body, wantMarker) {
		t.Fatalf("want prefix %s, got:\n%s", wantMarker, body)
	}
	mustMatch(t, "全局验证第 1 轮在会话里进行", body)
	posted := []string{ArchiveMarker("pause", 1, ""), ArchiveMarker("review", 1, ""), wantMarker}
	if left := ToArchive(e, posted); len(left) != 0 {
		t.Fatalf("expected all archived, left: %+v", left)
	}
}

func TestVerifyRetriesStayInCurrentReviewRoundAndArchiveSeparately(t *testing.T) {
	firstFail := `<!-- idea-loop-entry {"kind":"verify","round":1,"head":"aaa1111"} -->
## 全局验证 第 1 轮（head aaa1111）
1 条不成立
`
	e := parseText(t, firstFail)
	if got := NextRound(e, "verify", ""); got != 1 {
		t.Fatalf("retry before review round 1 must stay at round 1, got %d", got)
	}

	retryPass := firstFail + `
<!-- idea-loop-entry {"kind":"verify","round":1,"head":"bbb2222"} -->
## 全局验证 第 1 轮（head bbb2222）
全部成立
`
	e = parseText(t, retryPass)
	if got := NextRound(e, "review", ""); got != 1 {
		t.Fatalf("next review want 1, got %d", got)
	}
	if !HasVerifyForRound(e, 1) {
		t.Fatal("expected round 1 verify to be present")
	}

	b1, err := ArchiveBody(e[0])
	if err != nil {
		t.Fatal(err)
	}
	b2, err := ArchiveBody(e[1])
	if err != nil {
		t.Fatal(err)
	}
	if left := ToArchive(e, []string{b1}); len(left) != 1 || left[0].Head != "bbb2222" {
		t.Fatalf("second same-round verify must still be archived, got %+v", left)
	}
	if left := ToArchive(e, []string{b1, b2}); len(left) != 0 {
		t.Fatalf("both archived should be idempotent, left: %+v", left)
	}

	afterReview1 := retryPass + `
<!-- idea-loop-entry {"kind":"review","round":1} -->
## Review 第 1 轮

### 做了什么
- 修了问题
`
	e = parseText(t, afterReview1)
	if got := NextRound(e, "verify", ""); got != 2 {
		t.Fatalf("after review round 1, next verify want 2, got %d", got)
	}
	if HasVerifyForRound(e, 2) {
		t.Fatal("round 2 verify must be missing before round 2 verification runs")
	}

	misplaced := firstFail + `
<!-- idea-loop-entry {"kind":"verify","round":2,"head":"stale99"} -->
## 全局验证 第 2 轮（错位旧条目）

<!-- idea-loop-entry {"kind":"review","round":1} -->
## Review 第 1 轮

### 做了什么
- 修了问题
`
	if HasVerifyForRound(parseText(t, misplaced), 2) {
		t.Fatal("verify round 2 appearing before review round 1 must not satisfy round 2")
	}

	afterVerify2 := afterReview1 + `
<!-- idea-loop-entry {"kind":"verify","round":2,"head":"ccc3333"} -->
## 全局验证 第 2 轮（head ccc3333）
复验通过
`
	if !HasVerifyForRound(parseText(t, afterVerify2), 2) {
		t.Fatal("expected round 2 verify after review round 1 to satisfy round 2")
	}

	legacyNoHead := `<!-- idea-loop-entry {"kind":"verify","round":1} -->
## 全局验证 第 1 轮
`
	le := parseText(t, legacyNoHead)
	lb, err := ArchiveBody(le[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(lb, ArchiveMarker("verify", 1, "")) {
		t.Fatalf("legacy verify without head should keep compact marker, got:\n%s", lb)
	}
	if left := ToArchive(le, []string{ArchiveMarker("verify", 1, "")}); len(left) != 0 {
		t.Fatalf("legacy verify without head should be idempotent, left: %+v", left)
	}

	sameHeadRetries := `<!-- idea-loop-entry {"kind":"verify","round":1,"head":"aaa1111"} -->
## 第 1 次

<!-- idea-loop-entry {"kind":"verify","round":1,"head":"aaa1111"} -->
## 第 2 次
`
	se := parseText(t, sameHeadRetries)
	sb1, err := ArchiveBody(se[0])
	if err != nil {
		t.Fatal(err)
	}
	sb2, err := ArchiveBody(se[1])
	if err != nil {
		t.Fatal(err)
	}
	if left := ToArchive(se, []string{sb1}); len(left) != 1 {
		t.Fatalf("second attempt with same head must still be archived, got %+v", left)
	}
	if left := ToArchive(se, []string{sb1, sb2}); len(left) != 0 {
		t.Fatalf("both same-head attempts archived should be idempotent, left: %+v", left)
	}
}

func TestArchiveCommentsMergesMultiRoundIntoSingleTwoLayerCollapsedComment(t *testing.T) {
	text := `# PR #770 的 review loop

<!-- idea-loop-entry {"kind":"review","round":1,"from":"impl"} -->
## 来自实现 · 第 1 次
落地 2 张。

### 你的批示（2026-12-20 10:00）
> 选 A

### 做了什么
- 按 A 落地

<!-- idea-loop-entry {"kind":"verify","round":1,"head":"abc1234567890"} -->
## 全局验证 第 1 轮
| 件 | 结论 |
|---|---|
| 1 | 不成立 |

<!-- idea-loop-entry {"kind":"verify","round":1,"head":"def5678901234"} -->
## 全局验证 第 1 轮
| 件 | 结论 |
|---|---|
| 1 | 成立 |

<!-- idea-loop-entry {"kind":"review","round":1,"tier":"heavy"} -->
## Review 第 1 轮
发现 1 项。

### 做了什么
- 已修

<!-- idea-loop-entry {"kind":"review","round":2,"tier":"light"} -->
## Review 第 2 轮
最终全部通过。

### 做了什么
- 没有要修的
`
	entries := parseText(t, text)
	comments, err := ArchiveComments(entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 {
		t.Fatalf("want 1 merged comment, got %d", len(comments))
	}
	c := comments[0]
	if c.Primary.Kind != "review" || c.Primary.Round != 2 || c.Primary.Source != "review" {
		t.Fatalf("primary should be final review round 2, got %+v", c.Primary)
	}
	body := c.Body
	if !strings.HasPrefix(body, "<!-- idea-loop-archive ") {
		t.Fatalf("missing archive marker prefix:\n%s", body)
	}
	// Overview line counts all 5 entries by non-zero kind.
	mustMatch(t, `> 记录：.*5 条.*实现 1 · 验证 2 · review 2`, body)
	// Final review round 2 is expanded directly before the outer collapse block.
	outerIdx := strings.Index(body, "<details>\n<summary>展开更早记录（4 条：实现 1 · 验证 2 · review 1）</summary>")
	if outerIdx < 0 {
		t.Fatalf("missing outer details summary with counts:\n%s", body)
	}
	expandedPart := body[:outerIdx]
	if !strings.Contains(expandedPart, "最终全部通过。") {
		t.Fatalf("expected final review round 2 in expanded part:\n%s", expandedPart)
	}
	foldedPart := body[outerIdx:]
	// Inner entries appear in chronological order with expected labels.
	wantSummaries := []string{
		"<summary>实现阶段第 1 次汇报（含批示）</summary>",
		"<summary>全局验证第 1 轮（head abc1234）</summary>",
		"<summary>全局验证第 1 轮（head def5678）</summary>",
		"<summary>review 第 1 轮</summary>",
	}
	pos := 0
	for _, s := range wantSummaries {
		idx := strings.Index(foldedPart[pos:], s)
		if idx < 0 {
			t.Fatalf("missing inner summary %q in chronological order:\n%s", s, foldedPart)
		}
		pos += idx + len(s)
	}
	// Every </summary> is followed by a blank line and every </details> is preceded by a blank line.
	if strings.Count(foldedPart, "</summary>\n\n") != strings.Count(foldedPart, "</summary>") {
		t.Fatalf("every </summary> must be followed by a blank line:\n%s", foldedPart)
	}
	if strings.Count(foldedPart, "\n\n</details>") != strings.Count(foldedPart, "</details>") {
		t.Fatalf("every </details> must be preceded by a blank line:\n%s", foldedPart)
	}
	// Idempotency: ToArchive skips all 5 entries covered by the merged marker.
	if left := ToArchive(entries, []string{body}); len(left) != 0 {
		t.Fatalf("merged archive marker must cover all entries, left: %+v", left)
	}
}

func TestArchiveCommentsSingleEntryAndFallbackWithoutReview(t *testing.T) {
	single := parseText(t, `<!-- idea-loop-entry {"kind":"verify","round":1,"head":"abc1234"} -->
## 全局验证 第 1 轮
全部成立
`)
	comments, err := ArchiveComments(single)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 {
		t.Fatalf("want 1 comment, got %d", len(comments))
	}
	if strings.Contains(comments[0].Body, "<details>") {
		t.Fatalf("single entry must not render an empty outer collapse:\n%s", comments[0].Body)
	}
	if !strings.Contains(comments[0].Body, "全部成立") {
		t.Fatalf("single entry body missing:\n%s", comments[0].Body)
	}

	// Impl review + verify (no review-round entry): falls back to expanding the last entry (verify).
	noReviewRound := parseText(t, `<!-- idea-loop-entry {"kind":"review","round":1,"from":"impl"} -->
## 来自实现 · 第 1 次
实现汇报

<!-- idea-loop-entry {"kind":"verify","round":1,"head":"abc1234"} -->
## 全局验证 第 1 轮
验证通过
`)
	comments, err = ArchiveComments(noReviewRound)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 {
		t.Fatalf("want 1 comment, got %d", len(comments))
	}
	if comments[0].Primary.Kind != "verify" {
		t.Fatalf("fallback primary should be last entry (verify), got %+v", comments[0].Primary)
	}
	outerIdx := strings.Index(comments[0].Body, "<details>")
	if outerIdx < 0 {
		t.Fatalf("expected outer details for folded impl entry:\n%s", comments[0].Body)
	}
	if !strings.Contains(comments[0].Body[:outerIdx], "验证通过") {
		t.Fatalf("last entry should be expanded:\n%s", comments[0].Body)
	}
	if !strings.Contains(comments[0].Body[outerIdx:], "实现阶段第 1 次汇报") {
		t.Fatalf("impl entry should be folded:\n%s", comments[0].Body)
	}
}

func TestArchiveCommentsSplitsOverLimitAndSupportsResumeAndRejectsOversizedSingleEntry(t *testing.T) {
	big1 := strings.Repeat("a", 28000)
	big2 := strings.Repeat("b", 28000)
	big3 := strings.Repeat("c", 28000)
	entries := []Entry{
		{Kind: "verify", Round: 1, Source: "verify", Head: "aaa1111", Body: "## V1\n" + big1},
		{Kind: "verify", Round: 2, Source: "verify", Head: "bbb2222", Body: "## V2\n" + big2},
		{Kind: "review", Round: 1, Source: "review", Body: "## R1\n" + big3},
	}
	comments, err := ArchiveComments(entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) < 2 {
		t.Fatalf("expected split into multiple comments, got %d", len(comments))
	}
	for i, c := range comments {
		if n := jsLen(c.Body); n > maxComment {
			t.Fatalf("chunk %d exceeds limit: %d > %d", i, n, maxComment)
		}
		if !strings.HasPrefix(c.Body, "<!-- idea-loop-archive ") {
			t.Fatalf("chunk %d missing marker", i)
		}
	}
	// Earlier chunk is folded with part order label.
	if !strings.Contains(comments[0].Body, "第 1 部分") || !strings.Contains(comments[0].Body, "<details>") {
		t.Fatalf("prefix chunk should be folded with part order:\n%s", comments[0].Body[:200])
	}
	// Final chunk contains the expanded review round 1.
	last := comments[len(comments)-1]
	if last.Primary.Kind != "review" || last.Primary.Round != 1 {
		t.Fatalf("final chunk primary should be review round 1, got %+v", last.Primary)
	}
	if !strings.Contains(last.Body, "## R1") {
		t.Fatalf("final chunk missing expanded review body")
	}

	// Simulate failure after posting chunk 0: ToArchive skips entries in chunk 0 and leaves the rest.
	remaining := ToArchive(entries, []string{comments[0].Body})
	if len(remaining) == 0 || len(remaining) >= len(entries) {
		t.Fatalf("resume after chunk 0 should leave strict subset, got %d of %d", len(remaining), len(entries))
	}
	resumed, err := ArchiveComments(remaining)
	if err != nil {
		t.Fatal(err)
	}
	allBodies := []string{comments[0].Body}
	for _, r := range resumed {
		allBodies = append(allBodies, r.Body)
	}
	if left := ToArchive(entries, allBodies); len(left) != 0 {
		t.Fatalf("after resuming remaining chunks all entries must be archived, left: %+v", left)
	}

	// Single entry exceeding maxComment is rejected.
	_, err = ArchiveComments([]Entry{{Kind: "review", Round: 1, Source: "review", Body: strings.Repeat("x", 66000)}})
	wantErr(t, "limit", err)
	_, err = ArchiveComments([]Entry{
		{Kind: "verify", Round: 1, Source: "verify", Head: "aaa1111", Body: strings.Repeat("y", 66000)},
		{Kind: "review", Round: 1, Source: "review", Body: "ok"},
	})
	wantErr(t, "limit", err)
}

func TestToArchiveRecognizesBothLegacySingleAndMergedListMarkers(t *testing.T) {
	entries := parseText(t, mergedText)
	// Legacy single marker for pause:1 + merged list marker for review:1
	legacy := ArchiveMarker("pause", 1, "") + "\n> 记录"
	merged := `<!-- idea-loop-archive {"entries":[{"kind":"review","round":1}]} -->` + "\n> 记录"
	left := ToArchive(entries, []string{legacy, merged})
	if len(left) != 1 || left[0].Kind != "review" || left[0].Source != "impl" || left[0].Round != 2 {
		t.Fatalf("expected only impl review 2 left, got %+v", left)
	}
}
