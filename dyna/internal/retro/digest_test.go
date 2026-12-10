package retro_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/retro"
)

// The assertions of the old session-digest.test.mjs, one for one. All samples are made up. The record shapes
// (type / subtype / isMeta / isCompactSummary / message.content blocks) follow what Claude Code writes to
// ~/.claude/projects/<project>/<session>.jsonl.

type rec = retro.Record

func human(text string, extra ...rec) rec {
	r := rec{"type": "user", "timestamp": "2026-01-01T00:00:00Z", "message": map[string]any{"role": "user", "content": text}}
	for _, e := range extra {
		for k, v := range e {
			r[k] = v
		}
	}
	return r
}

func ai(blocks ...any) rec {
	return rec{"type": "assistant", "message": map[string]any{"role": "assistant", "model": "m", "content": blocks}}
}

func say(text string) rec { return ai(map[string]any{"type": "text", "text": text}) }
func call(id string) rec {
	return ai(map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": "SECRET-TOOL-INPUT"}})
}
func result(id, text string) rec {
	return rec{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": text}}}}
}

var (
	boundary = rec{"type": "system", "subtype": "compact_boundary", "content": "Conversation compacted", "compactMetadata": map[string]any{"trigger": "auto", "preTokens": float64(123456)}}
	summary  = rec{"type": "user", "isCompactSummary": true, "message": map[string]any{"role": "user", "content": "This session is being continued ... SUMMARY-TEXT"}}
)

func session() []rec {
	return []rec{
		human("第一句：先看看登录页"),
		say("我先去读代码。"),
		call("t1"),
		result("t1", "TOOL-OUTPUT-ONE"),
		say("登录页有两处问题：A 和 B。要先修哪个？"),
		human("先修 B，别动 A"),
		call("t2"),
		result("t2", "TOOL-OUTPUT-TWO"),
		boundary,
		summary,
		say("B 修好了，A 没动。"),
		human("A 为什么不用修？你没讲清楚"),
	}
}

func squeeze(records []rec, aiMax ...int) retro.Digest {
	max := retro.AIMaxDefault
	if len(aiMax) > 0 {
		max = aiMax[0]
	}
	return retro.Squeeze(records, max)
}

func humans(d retro.Digest) []string {
	var out []string
	for _, t := range d.Turns {
		out = append(out, t.Human)
	}
	return out
}

func TestKeepsEveryHumanUtteranceFromBeforeAndAfterACompactionMarker(t *testing.T) {
	if got := fmt.Sprint(humans(squeeze(session()))); got != "[第一句：先看看登录页 先修 B，别动 A A 为什么不用修？你没讲清楚]" {
		t.Fatal(got)
	}
}

func TestDropsToolCallsToolOutputsAndTheCompactionSummary(t *testing.T) {
	text := retro.Render(squeeze(session()))
	for _, leaked := range []string{"SECRET-TOOL-INPUT", "TOOL-OUTPUT-ONE", "TOOL-OUTPUT-TWO", "SUMMARY-TEXT", "Conversation compacted"} {
		if strings.Contains(text, leaked) {
			t.Fatal("leaked:", leaked)
		}
	}
}

func TestEachHumanUtteranceCarriesTheConclusionOfTheAIReplyBeforeItNotItsWorkingNotes(t *testing.T) {
	turns := squeeze(session()).Turns
	if turns[0].AI != "" || turns[1].AI != "登录页有两处问题：A 和 B。要先修哪个？" || turns[2].AI != "B 修好了，A 没动。" {
		t.Fatalf("%+v", turns)
	}
}

func TestWhenAReplyEndsOnAToolCallTheLastThingItSaidIsTheConclusion(t *testing.T) {
	turns := squeeze([]rec{human("go"), say("我会先改 X，再跑测试。"), call("t1"), result("t1", "ok"), human("好")}).Turns
	if turns[1].AI != "我会先改 X，再跑测试。" {
		t.Fatal(turns)
	}
}

func TestLongConclusionsKeepTheirTailWhereTheQuestionToTheHumanUsuallySits(t *testing.T) {
	long := strings.Repeat("前文。", 200) + "最后问你：选 A 还是 B？"
	turns := squeeze([]rec{say(long), human("A")}, 40).Turns
	if !strings.HasSuffix(turns[0].AI, "最后问你：选 A 还是 B？") || len([]rune(turns[0].AI)) >= 80 || !strings.Contains(turns[0].AI, "前略") {
		t.Fatal(turns[0].AI)
	}
}

func TestSlashCommandsBecomeNameArgsSystemOriginatedUserRecordsAreNotHuman(t *testing.T) {
	records := []rec{
		human("<command-message>idea-loop:issue-session</command-message>\n<command-name>/idea-loop:issue-session</command-name>\n<command-args>51</command-args>"),
		human("<task-notification>\n<task-id>x</task-id>\n</task-notification>"),
		human("<local-command-stdout>hi</local-command-stdout>"),
		human("<bash-input>ls</bash-input><bash-stdout>x</bash-stdout>"),
		human("skill body injected by the harness", rec{"isMeta": true}),
		human("sidechain chatter", rec{"isSidechain": true}),
		human("<system-reminder>\nnoise\n</system-reminder>真正的话"),
		{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": "带图的话"}, map[string]any{"type": "image", "source": map[string]any{}}}}},
	}
	if got := humans(squeeze(records)); fmt.Sprintf("%q", got) != `["/idea-loop:issue-session 51" "真正的话" "带图的话\n[图片]"]` {
		t.Fatalf("%q", got)
	}
}

func TestTheCompactionItselfIsNotedInOrderSoTheReaderKnowsWhereContextWasLost(t *testing.T) {
	d := squeeze(session())
	if d.Compactions != 1 {
		t.Fatal(d.Compactions)
	}
	var kinds []string
	for _, e := range d.Events {
		if e.Compact {
			kinds = append(kinds, "compact")
		} else {
			kinds = append(kinds, "turn")
		}
	}
	if fmt.Sprint(kinds) != "[turn turn compact turn]" || !strings.Contains(retro.Render(d), "压缩") {
		t.Fatal(kinds)
	}
}

func TestParseJSONLSkipsBlankAndBrokenLines(t *testing.T) {
	enc := func(r rec) string { b, _ := json.Marshal(r); return string(b) }
	text := enc(human("a")) + "\n\n{not json\n" + enc(human("b")) + "\n"
	if n := len(retro.ParseJSONL(text)); n != 2 {
		t.Fatal(n)
	}
}

func TestRenderedDigestListsUtterancesNumberedWithTheAIConclusionQuotedAboveEach(t *testing.T) {
	text := retro.Render(squeeze(session()))
	if !strings.Contains(text, "## 2 ") || !regexp.MustCompile(`> 登录页有两处问题：A 和 B。要先修哪个？\n[\s\S]*人：\n先修 B，别动 A`).MatchString(text) {
		t.Fatal(text)
	}
}

func TestExactlyOneCandidateIsTheAnswerHoweverManySessionsExistElsewhere(t *testing.T) {
	if p := retro.PickSession([]string{"mine"}); !p.OK || p.Path != "mine" {
		t.Fatal(p)
	}
}

func TestNoCandidateNoAnswer(t *testing.T) {
	if p := retro.PickSession(nil); p.OK || p.Reason != "none" || len(p.Candidates) != 0 {
		t.Fatal(p)
	}
}

func TestSeveralCandidatesNoAnswerAndNeverTheNewest(t *testing.T) {
	if p := retro.PickSession([]string{"old", "resumed"}); p.OK || p.Reason != "ambiguous" || fmt.Sprint(p.Candidates) != "[old resumed]" {
		t.Fatal(p)
	}
}

// ---------- command line ----------

func writeSession(t *testing.T, path string, records ...rec) {
	t.Helper()
	var lines []string
	for _, r := range records {
		b, _ := json.Marshal(r)
		lines = append(lines, string(b))
	}
	writeFile(t, path, strings.Join(lines, "\n")+"\n")
}

func TestCLILocateThenDigestOnADirectoryOfSessionFiles(t *testing.T) {
	dir := t.TempDir()
	writeSession(t, filepath.Join(dir, "a.jsonl"), human("an older session"), say("收到"))
	writeSession(t, filepath.Join(dir, "b.jsonl"), human("opening MARKER-51"), say("收到"), human("后来的话"))
	writeSession(t, filepath.Join(dir, "c.jsonl"), human("another session"))

	located := dyna(nil, "retro", "locate", "--dir", dir, "--marker", "MARKER-51")
	if located.code != 0 || strings.TrimSpace(located.stdout) != filepath.Join(dir, "b.jsonl") {
		t.Fatal(located)
	}
	out := dyna(nil, "retro", "digest", filepath.Join(dir, "b.jsonl"))
	if out.code != 0 || !strings.Contains(out.stdout, "后来的话") {
		t.Fatal(out)
	}
	missing := dyna(nil, "retro", "locate", "--dir", dir, "--marker", "NOT-THERE")
	if missing.code != 2 || !strings.Contains(missing.stderr, "export_transcript") {
		t.Fatal(missing)
	}
}

func TestDigestOfAFileThatIsNotThereOrNoFileIsAUsageErrorAndAiMaxMustBeANumber(t *testing.T) {
	if r := dyna(nil, "retro", "digest", filepath.Join(t.TempDir(), "gone.jsonl")); r.code != 1 {
		t.Fatal(r)
	}
	if r := dyna(nil, "retro", "digest"); r.code != 1 {
		t.Fatal(r)
	}
	f := filepath.Join(t.TempDir(), "s.jsonl")
	writeSession(t, f, say(strings.Repeat("前文。", 100)+"问你"), human("A"))
	if r := dyna(nil, "retro", "digest", f, "--ai-max", "abc"); r.code != 1 {
		t.Fatal(r)
	}
	r := dyna(nil, "retro", "digest", f, "--ai-max", "10")
	if r.code != 0 || !strings.Contains(r.stdout, "[前略 ") {
		t.Fatal(r)
	}
}

const (
	marker   = "issue-session，参数 87"
	cardTask = "用 Skill 工具调 idea-loop:issue-session，参数 87，按它从开场做起。"
)

// fakeHome is a HOME with ~/.claude/projects/<project>/<id>.jsonl files; put returns the path it wrote.
type fakeHome struct {
	t    *testing.T
	home string
}

func newFakeHome(t *testing.T) *fakeHome {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &fakeHome{t: t, home: filepath.Join(root, "home")}
}

func (h *fakeHome) put(project, id string, records ...rec) string {
	path := filepath.Join(h.home, ".claude", "projects", project, id+".jsonl")
	writeSession(h.t, path, records...)
	return path
}

func (h *fakeHome) projects(project string) string {
	return filepath.Join(h.home, ".claude", "projects", project)
}

func (h *fakeHome) locate(sessionID string, args ...string) outcome {
	env := map[string]string{"HOME": h.home}
	if sessionID != "" {
		env["CLAUDE_CODE_SESSION_ID"] = sessionID
	}
	return dyna(env, append([]string{"retro", "locate"}, args...)...)
}

// The dispatcher session: the marker is only inside a tool_use input (the card prompt the AI wrote).
var dispatcherRecords = []rec{
	human("/idea-loop:issue-dispatch"),
	ai(map[string]any{"type": "tool_use", "id": "x", "name": "start_session", "input": map[string]any{"prompt": cardTask}}),
}

func TestCLIAfterCdToTheDispatcherProjectDirectoryTheMarkerStillFindsThisSessionNotTheDispatcher(t *testing.T) {
	h := newFakeHome(t)
	own := h.put("-wt", "self-id", human(cardTask), say("收到"))
	h.put("-main", "dispatch-id", dispatcherRecords...)
	r := h.locate("", "--marker", marker)
	if r.code != 0 || strings.TrimSpace(r.stdout) != own {
		t.Fatal(r)
	}
}

func TestCLITheSessionIDComesFirstFromTheEnvironmentOrSessionWhereverTheCurrentDirectoryIs(t *testing.T) {
	h := newFakeHome(t)
	own := h.put("-wt", "self-id", human(cardTask))
	h.put("-main", "dispatch-id", dispatcherRecords...)
	fromEnv := h.locate("self-id")
	if fromEnv.code != 0 || strings.TrimSpace(fromEnv.stdout) != own {
		t.Fatal(fromEnv)
	}
	explicit := h.locate("", "--session", "self-id")
	if explicit.code != 0 || strings.TrimSpace(explicit.stdout) != own {
		t.Fatal(explicit)
	}
}

func TestCLITheIDWinsOverAMarkerThatPointsAtAnotherFile(t *testing.T) {
	h := newFakeHome(t)
	own := h.put("-wt", "self-id", human("something else entirely"))
	h.put("-other", "other-id", human(cardTask))
	r := h.locate("self-id", "--marker", marker)
	if r.code != 0 || strings.TrimSpace(r.stdout) != own {
		t.Fatal(r)
	}
}

func TestCLIAnIDWithNoFileFallsBackToTheMarker(t *testing.T) {
	h := newFakeHome(t)
	own := h.put("-wt", "self-id", human(cardTask))
	r := h.locate("gone-id", "--marker", marker)
	if r.code != 0 || strings.TrimSpace(r.stdout) != own {
		t.Fatal(r)
	}
}

func TestCLITheSameIDInTwoProjectDirectoriesIsNotAnAnswer(t *testing.T) {
	h := newFakeHome(t)
	a := h.put("-one", "dup-id", human("x"))
	b := h.put("-two", "dup-id", human("x"))
	r := h.locate("dup-id")
	if r.code != 2 || !strings.Contains(r.stderr, "dup-id") || !strings.Contains(r.stderr, a) || !strings.Contains(r.stderr, b) || !strings.Contains(r.stderr, "export_transcript") {
		t.Fatal(r)
	}
}

func TestCLITwoProjectDirectoriesWhoseFirstHumanUtteranceHoldsTheMarkerExitTwoBothListed(t *testing.T) {
	h := newFakeHome(t)
	a := h.put("-one", "id-a", human(cardTask))
	b := h.put("-two", "id-b", human(cardTask))
	r := h.locate("", "--marker", marker)
	if r.code != 2 || !strings.Contains(r.stderr, "export_transcript") || !strings.Contains(r.stderr, a) || !strings.Contains(r.stderr, b) || !strings.Contains(r.stderr, "marker") {
		t.Fatal(r)
	}
}

func TestCLIAResumedSessionIsAmbiguousNotTheNewestWins(t *testing.T) {
	h := newFakeHome(t)
	old := h.put("-wt", "old-id", human(cardTask), say("收到"))
	resumed := h.put("-wt", "resumed-id", human(cardTask), say("收到"), human("后来的话"))
	past, later := time.Unix(1_000_000, 0), time.Unix(2_000_000, 0)
	_ = os.Chtimes(old, past, past)
	_ = os.Chtimes(resumed, later, later)
	for _, extra := range [][]string{nil, {"--dir", h.projects("-wt")}} {
		r := h.locate("", append([]string{"--marker", marker}, extra...)...)
		if r.code != 2 || !strings.Contains(r.stderr, "export_transcript") || !strings.Contains(r.stderr, old) || !strings.Contains(r.stderr, resumed) {
			t.Fatal(r)
		}
	}
}

func TestCLINothingMatchesTheIDAndNothingMatchesTheMarkerExitTwoAndTheMessageSaysWhatWasLookedFor(t *testing.T) {
	h := newFakeHome(t)
	h.put("-wt", "self-id", human("unrelated"))
	r := h.locate("gone-id", "--marker", marker)
	if r.code != 2 || !strings.Contains(r.stderr, "gone-id") || !strings.Contains(r.stderr, marker) || !strings.Contains(r.stderr, "export_transcript") {
		t.Fatal(r)
	}
	if h.locate("gone-id").code != 2 {
		t.Fatal("an id alone, with no file, is exit 2")
	}
}

func TestCLIWithNeitherAnIDNorAMarkerThereIsNothingToLookForExitTwo(t *testing.T) {
	h := newFakeHome(t)
	h.put("-wt", "self-id", human("hello"))
	r := h.locate("")
	if r.code != 2 || !strings.Contains(r.stderr, "export_transcript") {
		t.Fatal(r)
	}
}

func TestCLIOnlyTheFirstHumanUtteranceCountsForTheMarker(t *testing.T) {
	h := newFakeHome(t)
	h.put("-later", "later-id", human("开场白"), say("好"), human(cardTask))
	h.put("-reminder", "reminder-id", human("<system-reminder>\n"+cardTask+"\n</system-reminder>开场白"))
	h.put("-notice", "notice-id", human("<task-notification>"+cardTask+"</task-notification>"), human("开场白"))
	h.put("-tool", "tool-id", human("开场白"), call("t1"), result("t1", cardTask))
	if h.locate("", "--marker", marker).code != 2 {
		t.Fatal("none of those is a first utterance holding the marker")
	}
	// ... and the first human utterance is the first one that is not injected by the harness:
	own := h.put("-own", "own-id", human("<task-notification>x</task-notification>"), human("<local-command-stdout>y</local-command-stdout>"), human(cardTask))
	r := h.locate("", "--marker", marker)
	if r.code != 0 || strings.TrimSpace(r.stdout) != own {
		t.Fatal(r)
	}
}

func TestCLITheFirstHumanUtteranceIsFoundEvenWhenTheLinesAroundItAreHuge(t *testing.T) {
	h := newFakeHome(t)
	big := strings.Repeat("x", 300_000)
	own := h.put("-big", "big-id", ai(map[string]any{"type": "text", "text": big}), human(cardTask), ai(map[string]any{"type": "text", "text": big}))
	r := h.locate("", "--marker", marker)
	if r.code != 0 || strings.TrimSpace(r.stdout) != own {
		t.Fatal(r)
	}
}

func TestCLIDirKeepsTheSearchToThatOneDirectory(t *testing.T) {
	h := newFakeHome(t)
	inside := h.put("-in", "in-id", human(cardTask))
	h.put("-out", "out-id", human(cardTask))
	r := h.locate("", "--dir", h.projects("-in"), "--marker", marker)
	if r.code != 0 || strings.TrimSpace(r.stdout) != inside {
		t.Fatal(r)
	}
}

// ---------- answers given in an AskUserQuestion card ----------
//
// Record shapes follow what Claude Code writes (checked 2026-12-03 against local transcripts): the AI's card is an
// assistant tool_use named AskUserQuestion; the human's answer is a user record whose message.content holds a
// tool_result block (tool_use_id = the card's id, content = text), with a structured `toolUseResult` at the top of
// the record ({questions, answers, annotations?}). Closing the card writes is_error with a string toolUseResult.

func card(id string) rec {
	return ai(map[string]any{"type": "tool_use", "id": id, "name": "AskUserQuestion", "input": map[string]any{"questions": []any{}}})
}

func cardAnswer(id, text string, structured any, isError bool) rec {
	block := map[string]any{"type": "tool_result", "tool_use_id": id, "content": text}
	if isError {
		block["is_error"] = true
	}
	r := rec{"type": "user", "timestamp": "2026-01-01T00:00:01Z", "message": map[string]any{"role": "user", "content": []any{block}}}
	if structured != nil {
		r["toolUseResult"] = structured
	}
	return r
}

func twoQuestionAnswer() map[string]any {
	opt := func(label string) map[string]any {
		return map[string]any{"label": label, "description": "说明-" + label}
	}
	return map[string]any{
		"questions": []any{
			map[string]any{"question": "外观保留现在的，还是换新的？", "header": "外观", "multiSelect": false, "options": []any{opt("保留现在的外观 (Recommended)"), opt("换新的")}},
			map[string]any{"question": "要不要顺手改登录页？", "header": "范围", "multiSelect": false, "options": []any{opt("改 (Recommended)"), opt("不改")}},
		},
		"answers": map[string]any{
			"外观保留现在的，还是换新的？": "保留现在的外观 (Recommended)",
			"要不要顺手改登录页？":     "登录页先别动，等 #12 合了再说\n第二行也要保留",
		},
		"annotations": map[string]any{
			"要不要顺手改登录页？": map[string]any{"notes": "#12 还没合"},
		},
	}
}

func TestACardAnswerIsAHumanUtteranceWithQuestionOptionsAnswerAndNotesAmongTheTypedOnes(t *testing.T) {
	d := squeeze([]rec{
		human("先看看设计"),
		say("两个设计问题我还没定。"),
		card("q1"),
		cardAnswer("q1", "The user answered: ...", twoQuestionAnswer(), false),
	})
	if len(d.Turns) != 2 || !d.Turns[1].Card {
		t.Fatalf("%+v", d.Turns)
	}
	if d.Turns[1].AI != "两个设计问题我还没定。" {
		t.Fatal(d.Turns[1].AI)
	}
	text := retro.Render(d)
	for _, want := range []string{
		"人的发言 2 条（其中 1 条在提问卡片里）",
		"## 2 · ",
		"> 两个设计问题我还没定。",
		"人（提问卡片）：\n问：外观保留现在的，还是换新的？\n选项：保留现在的外观 (Recommended) / 换新的\n答：保留现在的外观 (Recommended)\n\n问：要不要顺手改登录页？\n选项：改 (Recommended) / 不改\n答：登录页先别动，等 #12 合了再说\n第二行也要保留\n备注：#12 还没合\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "说明-") || strings.Contains(text, "The user answered") {
		t.Fatal("option descriptions or the raw tool text leaked:\n" + text)
	}
}

func TestWithoutCardsTheHeaderHasNoParenthesis(t *testing.T) {
	if text := retro.Render(squeeze(session())); strings.Contains(text, "提问卡片") {
		t.Fatal(text)
	}
}

func TestACardTheHumanClosedOrASessionInterruptedIsNoUtteranceAndWhatHeTypesNextStillIs(t *testing.T) {
	d := squeeze([]rec{
		say("要改哪个？"),
		card("q1"),
		cardAnswer("q1", "The user doesn't want to proceed with this tool use.", "User rejected tool use", true),
		human("先别问了，直接改 A"),
		card("q2"),
		cardAnswer("q2", "[Tool call interrupted by user]", "[Tool call interrupted by user]", true),
	})
	if fmt.Sprint(humans(d)) != "[先别问了，直接改 A]" || d.Turns[0].Card {
		t.Fatalf("%+v", d.Turns)
	}
	if text := retro.Render(d); !strings.Contains(text, "人的发言 1 条，") || strings.Contains(text, "提问卡片") {
		t.Fatal(text)
	}
}

func TestACardInASubAgentAndAToolResultThatMerelySoundsLikeAnAnswerAreNoUtterance(t *testing.T) {
	sub := func(r rec) rec { r["isSidechain"] = true; return r }
	d := squeeze([]rec{
		human("go"),
		sub(card("s1")),
		sub(cardAnswer("s1", "The user answered: x", twoQuestionAnswer(), false)),
		// a main-session card id that is never asked, and another tool whose output starts like an answer
		call("t1"),
		cardAnswer("t1", "The user answered: 这是 Bash 的输出", nil, false),
		cardAnswer("never-asked", "Your questions have been answered: ...", twoQuestionAnswer(), false),
	})
	if fmt.Sprint(humans(d)) != "[go]" {
		t.Fatalf("%+v", d.Turns)
	}
}

func TestACardAnswerWithoutTheStructuredResultFallsBackToTheToolResultTextAsTheAnswer(t *testing.T) {
	d := squeeze([]rec{
		say("选哪个？"),
		card("q1"),
		cardAnswer("q1", `Your questions have been answered: "选哪个？"="B". You can now continue.`, nil, false),
	})
	if len(d.Turns) != 1 || !d.Turns[0].Card {
		t.Fatalf("%+v", d.Turns)
	}
	text := retro.Render(d)
	if !strings.Contains(text, "人（提问卡片）：\n") || !strings.Contains(text, `"选哪个？"="B"`) || !strings.Contains(text, "人的发言 1 条（其中 1 条在提问卡片里）") {
		t.Fatal(text)
	}
}

func TestTextTheHumanTypedInTheSameRecordAsTheCardAnswerComesAfterTheCardContent(t *testing.T) {
	r := cardAnswer("q1", "x", twoQuestionAnswer(), false)
	r["message"].(map[string]any)["content"] = append(r["message"].(map[string]any)["content"].([]any), map[string]any{"type": "text", "text": "补一句：别忘了测试"})
	d := squeeze([]rec{say("问你"), card("q1"), r})
	if len(d.Turns) != 1 {
		t.Fatalf("%+v", d.Turns)
	}
	h := d.Turns[0].Human
	if !strings.Contains(h, "备注：#12 还没合") || strings.Index(h, "补一句：别忘了测试") < strings.Index(h, "备注：#12 还没合") {
		t.Fatal(h)
	}
}

func TestLocateStillReadsOnlyTypedWordsNotCardAnswers(t *testing.T) {
	h := newFakeHome(t)
	path := h.put("-p", "id-a", human("开场任务"), say("问"), card("q1"), cardAnswer("q1", "x", twoQuestionAnswer(), false))
	if got := retro.FirstHumanUtterance(path); got != "开场任务" {
		t.Fatal(got)
	}
	if got := dyna(map[string]string{"HOME": h.home}, "retro", "locate", "--marker", "登录页先别动"); got.code != 2 {
		t.Fatal(got)
	}
}

// ---------- Antigravity & Codex multi-provider transcripts ----------

func agyUser(text, ts string) rec {
	return rec{"step_index": 0, "source": "USER_EXPLICIT", "type": "USER_INPUT", "status": "DONE", "created_at": ts, "content": text}
}

func agyPlanner(text, thinking string, toolCalls ...map[string]any) rec {
	r := rec{"source": "MODEL", "type": "PLANNER_RESPONSE", "status": "DONE", "created_at": "2026-12-09T01:00:01Z"}
	if text != "" {
		r["content"] = text
	}
	if thinking != "" {
		r["thinking"] = thinking
	}
	if len(toolCalls) > 0 {
		arr := make([]any, len(toolCalls))
		for i, tc := range toolCalls {
			arr[i] = tc
		}
		r["tool_calls"] = arr
	}
	return r
}

func TestAntigravityDigestExtractsTurnsDropsThinkingToolsAndTracksCheckpoints(t *testing.T) {
	records := []rec{
		{"type": "SYSTEM_MESSAGE", "source": "SYSTEM", "content": "SYSTEM-HOOK-NOISE", "created_at": "2026-12-09T01:00:00Z"},
		agyUser("先排查配置命令报错", "2026-12-09T01:00:00Z"),
		agyPlanner("我先看代码。", "SECRET-THINKING-1", map[string]any{"name": "read_file", "args": map[string]any{"Path": "SECRET-TOOL-ARG"}}),
		{"type": "GENERIC", "source": "MODEL", "content": "SECRET-TOOL-OUTPUT", "created_at": "2026-12-09T01:00:02Z"},
		agyPlanner("找到原因了：PluginKey 写死了 Claude 路径。要不要同时支持 Codex？", "SECRET-THINKING-2"),
		{"type": "CHECKPOINT", "source": "SYSTEM", "content": "SECRET-CHECKPOINT-SUMMARY", "input_tokens": float64(4000), "cache_read_tokens": float64(96000), "created_at": "2026-12-09T01:05:00Z"},
		{"type": "ERROR_MESSAGE", "source": "SYSTEM", "error": "SECRET-ERROR-TRACE"},
		agyUser("要，一起支持 Antigravity 和 Codex", "2026-12-09T01:06:00Z"),
		agyPlanner("我会先改 config.go，再补单测。", "", map[string]any{"name": "edit_file", "args": map[string]any{}}),
		agyUser("好，记得跑全量测试", "2026-12-09T01:10:00Z"),
	}
	d := squeeze(records)
	if got := fmt.Sprint(humans(d)); got != "[先排查配置命令报错 要，一起支持 Antigravity 和 Codex 好，记得跑全量测试]" {
		t.Fatalf("humans: %s", got)
	}
	if d.Turns[0].Timestamp != "2026-12-09T01:00:00Z" || d.Turns[1].AI != "找到原因了：PluginKey 写死了 Claude 路径。要不要同时支持 Codex？" || d.Turns[2].AI != "我会先改 config.go，再补单测。" {
		t.Fatalf("turns: %+v", d.Turns)
	}
	if d.Compactions != 1 {
		t.Fatalf("compactions: %d", d.Compactions)
	}
	text := retro.Render(d)
	for _, want := range []string{"checkpoint", "100000", "先排查配置命令报错", "找到原因了：PluginKey 写死了 Claude 路径。要不要同时支持 Codex？"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	for _, leaked := range []string{"SYSTEM-HOOK-NOISE", "SECRET-THINKING-1", "SECRET-THINKING-2", "SECRET-TOOL-ARG", "SECRET-TOOL-OUTPUT", "SECRET-CHECKPOINT-SUMMARY", "SECRET-ERROR-TRACE"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("leaked %q in:\n%s", leaked, text)
		}
	}
}

func TestAntigravityLocateByEnvSessionMarkerAndAppDirSkipsTranscriptFull(t *testing.T) {
	h := newFakeHome(t)
	convID := "11111111-2222-3333-4444-555555555555"
	logDir := filepath.Join(h.home, ".gemini", "antigravity-cli", "brain", convID, ".system_generated", "logs")
	tr := filepath.Join(logDir, "transcript.jsonl")
	trFull := filepath.Join(logDir, "transcript_full.jsonl")
	writeSession(t, tr,
		rec{"type": "SYSTEM_MESSAGE", "source": "SYSTEM", "content": "hook injected"},
		agyUser("issue-session，参数 573 — Antigravity 开场", "2026-12-09T01:00:00Z"),
		agyPlanner("收到，开始排查。", ""),
		agyUser("下一步做 Codex", "2026-12-09T01:05:00Z"),
	)
	// Sibling transcript_full.jsonl must never trigger ambiguity
	writeSession(t, trFull, agyUser("issue-session，参数 573 — Antigravity 开场", "2026-12-09T01:00:00Z"))

	byEnv := dyna(map[string]string{"HOME": h.home, "ANTIGRAVITY_CONVERSATION_ID": convID}, "retro", "locate")
	if byEnv.code != 0 || strings.TrimSpace(byEnv.stdout) != tr {
		t.Fatalf("byEnv: %+v", byEnv)
	}
	byFlag := dyna(map[string]string{"HOME": h.home}, "retro", "locate", "--session", convID)
	if byFlag.code != 0 || strings.TrimSpace(byFlag.stdout) != tr {
		t.Fatalf("byFlag: %+v", byFlag)
	}
	byMarker := dyna(map[string]string{"HOME": h.home}, "retro", "locate", "--marker", "参数 573")
	if byMarker.code != 0 || strings.TrimSpace(byMarker.stdout) != tr {
		t.Fatalf("byMarker: %+v", byMarker)
	}
	digested := dyna(map[string]string{"HOME": h.home}, "retro", "digest", tr)
	if digested.code != 0 || !strings.Contains(digested.stdout, "下一步做 Codex") || !strings.Contains(digested.stdout, "收到，开始排查。") {
		t.Fatalf("digest: %+v", digested)
	}

	// Orca-hosted agy session under ANTIGRAVITY_APP_DATA_DIR
	appDir := filepath.Join(h.home, "orca-agy-app")
	orcaConv := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	orcaTr := filepath.Join(appDir, "brain", orcaConv, ".system_generated", "logs", "transcript.jsonl")
	writeSession(t, orcaTr, agyUser("Orca 宿主会话 MARKER-ORCA", "2026-12-09T02:00:00Z"))
	byAppDir := dyna(map[string]string{"HOME": h.home, "ANTIGRAVITY_APP_DATA_DIR": appDir, "ANTIGRAVITY_CONVERSATION_ID": orcaConv}, "retro", "locate")
	if byAppDir.code != 0 || strings.TrimSpace(byAppDir.stdout) != orcaTr {
		t.Fatalf("byAppDir: %+v", byAppDir)
	}
}

func codexMsg(role, blockType, text, ts string) rec {
	return rec{
		"timestamp": ts,
		"type":      "response_item",
		"payload": map[string]any{
			"type": "message",
			"role": role,
			"content": []any{
				map[string]any{"type": blockType, "text": text},
			},
		},
	}
}

func TestCodexDigestExtractsTurnsFiltersHarnessWrappersDropsToolsAndTracksCompaction(t *testing.T) {
	records := []rec{
		{"timestamp": "2026-12-09T03:00:00Z", "type": "session_meta", "payload": map[string]any{"id": "01a258e3-0000-7000-8000-000000000001", "cwd": "/tmp/demo"}},
		codexMsg("developer", "input_text", "DEVELOPER-SYSTEM-INSTRUCTIONS", "2026-12-09T03:00:00Z"),
		codexMsg("user", "input_text", "# AGENTS.md instructions for /tmp/demo\n\n<INSTRUCTIONS>\nwrapper\n</INSTRUCTIONS>", "2026-12-09T03:00:00Z"),
		codexMsg("user", "input_text", "<environment_context>\n  <cwd>/tmp/demo</cwd>\n</environment_context>", "2026-12-09T03:00:00Z"),
		{
			"timestamp": "2026-12-09T03:00:01Z",
			"type":      "response_item",
			"payload": map[string]any{
				"type": "message",
				"role": "user",
				"content": []any{
					map[string]any{"type": "input_text", "text": "帮我审查这个 PR"},
					map[string]any{"type": "input_image", "image_url": "data:image/png;base64,AAA"},
				},
			},
		},
		{"timestamp": "2026-12-09T03:00:02Z", "type": "response_item", "payload": map[string]any{"type": "reasoning", "summary": []any{"SECRET-REASONING"}}},
		codexMsg("assistant", "output_text", "我先跑测试检查一下。", "2026-12-09T03:00:03Z"),
		{"timestamp": "2026-12-09T03:00:04Z", "type": "response_item", "payload": map[string]any{"type": "custom_tool_call", "name": "exec", "input": "SECRET-EXEC-CMD"}},
		{"timestamp": "2026-12-09T03:00:05Z", "type": "response_item", "payload": map[string]any{"type": "custom_tool_call_output", "output": "SECRET-EXEC-OUT"}},
		codexMsg("assistant", "output_text", "发现 1 处越界问题，要我直接修吗？", "2026-12-09T03:00:06Z"),
		{"timestamp": "2026-12-09T03:01:00Z", "type": "compacted", "payload": map[string]any{"message": "SECRET-COMPACT-SUMMARY"}},
		codexMsg("user", "input_text", "直接修并补单测", "2026-12-09T03:02:00Z"),
		codexMsg("assistant", "output_text", "准备提交改动。", "2026-12-09T03:02:10Z"),
		{"timestamp": "2026-12-09T03:02:11Z", "type": "response_item", "payload": map[string]any{"type": "function_call", "name": "shell", "arguments": "SECRET-SHELL"}},
		codexMsg("user", "input_text", "收工", "2026-12-09T03:03:00Z"),
	}
	d := squeeze(records)
	if got := fmt.Sprintf("%q", humans(d)); got != `["帮我审查这个 PR\n[图片]" "直接修并补单测" "收工"]` {
		t.Fatalf("humans: %s", got)
	}
	if d.Turns[0].AI != "" || d.Turns[1].AI != "发现 1 处越界问题，要我直接修吗？" || d.Turns[2].AI != "准备提交改动。" {
		t.Fatalf("turns: %+v", d.Turns)
	}
	if d.Compactions != 1 {
		t.Fatalf("compactions: %d", d.Compactions)
	}
	text := retro.Render(d)
	for _, leaked := range []string{"DEVELOPER-SYSTEM-INSTRUCTIONS", "AGENTS.md instructions", "environment_context", "SECRET-REASONING", "SECRET-EXEC-CMD", "SECRET-EXEC-OUT", "SECRET-COMPACT-SUMMARY", "SECRET-SHELL"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("leaked %q in:\n%s", leaked, text)
		}
	}
}

func TestCodexLocateByThreadIDSessionMarkerAndDir(t *testing.T) {
	h := newFakeHome(t)
	threadID := "01a258e3-20c2-71d2-a64f-5896f57ff66e"
	rollout := filepath.Join(h.home, ".codex", "sessions", "2026", "12", "09", "rollout-2026-12-09T11-40-09-"+threadID+".jsonl")
	writeSession(t, rollout,
		rec{"timestamp": "2026-12-09T03:40:09Z", "type": "session_meta", "payload": map[string]any{"id": threadID, "cwd": "/tmp/ws"}},
		codexMsg("user", "input_text", "# AGENTS.md instructions for /tmp/ws\n", "2026-12-09T03:40:10Z"),
		codexMsg("user", "input_text", "<environment_context>\n<cwd>/tmp/ws</cwd>\n</environment_context>", "2026-12-09T03:40:10Z"),
		codexMsg("user", "input_text", "Codex 审查任务 CODEX-MARKER-99", "2026-12-09T03:40:11Z"),
		codexMsg("assistant", "output_text", "已完成检查。", "2026-12-09T03:40:20Z"),
		codexMsg("user", "input_text", "再看一下边界用例", "2026-12-09T03:41:00Z"),
	)

	if first := retro.FirstHumanUtterance(rollout); first != "Codex 审查任务 CODEX-MARKER-99" {
		t.Fatalf("FirstHumanUtterance=%q", first)
	}
	byEnv := dyna(map[string]string{"HOME": h.home, "CODEX_THREAD_ID": threadID}, "retro", "locate")
	if byEnv.code != 0 || strings.TrimSpace(byEnv.stdout) != rollout {
		t.Fatalf("byEnv: %+v", byEnv)
	}
	bySession := dyna(map[string]string{"HOME": h.home}, "retro", "locate", "--session", threadID)
	if bySession.code != 0 || strings.TrimSpace(bySession.stdout) != rollout {
		t.Fatalf("bySession: %+v", bySession)
	}
	byMarker := dyna(map[string]string{"HOME": h.home}, "retro", "locate", "--marker", "CODEX-MARKER-99")
	if byMarker.code != 0 || strings.TrimSpace(byMarker.stdout) != rollout {
		t.Fatalf("byMarker: %+v", byMarker)
	}
	byDir := dyna(map[string]string{"HOME": h.home}, "retro", "locate", "--dir", filepath.Join(h.home, ".codex", "sessions"), "--session", threadID)
	if byDir.code != 0 || strings.TrimSpace(byDir.stdout) != rollout {
		t.Fatalf("byDir: %+v", byDir)
	}
	digested := dyna(map[string]string{"HOME": h.home}, "retro", "digest", rollout)
	if digested.code != 0 || !strings.Contains(digested.stdout, "再看一下边界用例") || !strings.Contains(digested.stdout, "已完成检查。") {
		t.Fatalf("digest: %+v", digested)
	}
}
