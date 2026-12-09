package trace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The same run written in the two formats a log comes in: Claude Code's session log (jsonl, a sub-agent's records in
// their own file) and the event stream of `claude -p --output-format stream-json --verbose` (one file, a sub-agent's
// events marked by parent_tool_use_id). All made up; the event shapes follow what Claude Code 2.1.x emits:
// system/init with session_id, cwd and claude_code_version, assistant and user events with a message, a system event
// of subtype compact_boundary, and a closing result event.

// A step of the run. sub is the parent_tool_use_id of the sub-agent that did it, "" for the main session.
type step struct {
	typ, subtype string
	msg          rec
	sub          string
}

func amsg(id, model string, u rec, blocks ...any) rec {
	if len(blocks) == 0 {
		blocks = []any{rec{"type": "text", "text": "ok"}}
	}
	return rec{"id": id, "role": "assistant", "model": model, "usage": u, "content": blocks}
}

func rmsg(results ...rec) rec {
	var blocks []any
	for _, r := range results {
		blocks = append(blocks, r)
	}
	return rec{"role": "user", "content": blocks}
}

func res(id, text string, isErr bool) rec {
	return rec{"type": "tool_result", "tool_use_id": id, "content": text, "is_error": isErr}
}

func asStep(msg rec, sub string) step   { return step{typ: "assistant", msg: msg, sub: sub} }
func userStep(msg rec, sub string) step { return step{typ: "user", msg: msg, sub: sub} }

const (
	sonnet   = "claude-sonnet-5-5"
	loadText = "Base directory for this skill: " + plugin + "skills/engineering/implement"
	refKey   = "skills/engineering/implement/references/a.md"
)

// theRun is what the two formats must agree on.
func theRun() []step {
	return []step{
		asStep(amsg("m1", opus, usage(10, 1000, 200, 50),
			call("t0", "Skill", rec{"skill": "idea-loop:implement"}),
			call("t1", "Read", rec{"file_path": plugin + refKey}),
			bash("t2", "~/.idea-loop/bin/dyna issues set /d done 5"),
			bash("t3", "cd x && git push"),
			bash("t4", "ls"),
			bash("t5", "ls")), ""),
		userStep(rmsg(
			res("t0", loadText, false), res("t1", "text", false),
			res("t2", "Exit code 1", true), res("t3", "ok", false),
			res("t4", "boom", true), res("t5", "The user doesn't want to proceed with this tool use.", true)), ""),
		{typ: "system", subtype: "compact_boundary"},
		asStep(amsg("m2", sonnet, usage(5, 2000, 0, 70)), ""),
		asStep(amsg("sa1", opus, usage(1, 2, 3, 4), bash("s1", "git push origin x")), "toolu_A"),
		userStep(rmsg(res("s1", "ok", false)), "toolu_A"),
	}
}

func jsonlOf(t *testing.T, steps []step, path string) []rec {
	var main []rec
	subs := map[string][]rec{}
	main = append(main, said("2026-01-01T00:00:00Z", "go"))
	for i, st := range steps {
		ts := fmt.Sprintf("2026-01-01T00:00:%02dZ", i+1)
		r := base(rec{"type": st.typ, "timestamp": ts})
		if st.subtype != "" {
			r["subtype"] = st.subtype
		}
		if st.msg != nil {
			r["message"] = st.msg
		}
		if st.sub == "" {
			main = append(main, r)
			continue
		}
		r["isSidechain"] = true
		subs[st.sub] = append(subs[st.sub], r)
	}
	n := 0
	for _, recs := range subs {
		n++
		write(t, filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents", fmt.Sprintf("agent-%d.jsonl", n)), recs...)
	}
	return main
}

func streamOf(steps []step, final rec) string {
	events := []rec{{"type": "system", "subtype": "init", "session_id": "s1", "cwd": "/Users/h/orca/workspaces/harold-skills/610-x", "claude_code_version": "2.1.0", "model": opus}}
	for _, st := range steps {
		e := rec{"type": st.typ, "session_id": "s1", "parent_tool_use_id": nil}
		if st.sub != "" {
			e["parent_tool_use_id"] = st.sub
		}
		if st.subtype != "" {
			e["subtype"] = st.subtype
		}
		if st.msg != nil {
			e["message"] = st.msg
		}
		events = append(events, e)
	}
	if final != nil {
		events = append(events, final)
	}
	var b strings.Builder
	for _, e := range events {
		line, _ := json.Marshal(e)
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func readStreamText(t *testing.T, text string) Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "run.jsonl")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return read(t, path)
}

func readTranscriptOf(t *testing.T, steps []step) Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s1.jsonl")
	write(t, path, jsonlOf(t, steps, path)...)
	return read(t, path)
}

// view is the fields the two formats must give alike.
type view struct {
	Turns        int
	Tokens       Tokens
	Context      Context
	ToolCalls    map[string]int
	ToolErrors   map[string]int
	ToolRejected int
	Compactions  int
	Skills       map[string]int
	References   map[string]int
	Dyna         DynaUse
	Bypass       map[string]int
	Model        string
	Models       []string
	Subagents    int
	SubTokens    SubagentTokens
}

// viewOf leaves the output tokens out of the view: the two formats differ there by design. A session log has the
// replies' own counts (main 120, subagent 4); a stream's replies hold only a snapshot taken as each reply began, so
// its output is the result event's per-model summary, one number for the whole run (124) with the subagent part null.
// TestTheOutputTokensOfAStream… checks that difference; every other field must still agree.
func viewOf(s Session) view {
	tokens := s.Tokens
	tokens.Output = 0
	sub := s.Subagents.Tokens
	sub.Output = nil
	return view{s.Turns, tokens, s.Context, s.ToolCalls, s.ToolErrors, s.ToolRejected, s.Compactions, s.Skills, s.References,
		s.Dyna, s.Bypass, s.Model, s.Models, s.Subagents.Count, sub}
}

// theRunsSummary is the result event that sums theRun by model, as Claude Code writes it: opus 50 + 4, sonnet 70.
func theRunsSummary() rec {
	return rec{"type": "result", "session_id": "s1", "total_cost_usd": 1, "duration_ms": 9000, "modelUsage": rec{
		opus: rec{"outputTokens": 54}, sonnet: rec{"outputTokens": 70},
	}}
}

func TestTheSameRunInASessionLogAndInAStreamGivesTheSameFields(t *testing.T) {
	steps := theRun()
	fromLog := readTranscriptOf(t, steps)
	fromStream := readStreamText(t, streamOf(steps, theRunsSummary()))
	if a, b := viewOf(fromLog), viewOf(fromStream); !reflect.DeepEqual(a, b) {
		t.Fatalf("session log:\n%+v\nstream:\n%+v", a, b)
	}
	// And the numbers are the ones the run holds, not two empty sessions agreeing.
	v := viewOf(fromStream)
	want := view{
		Turns:        2,
		Tokens:       Tokens{Input: 15, CacheRead: 3000, CacheWrite: 200},
		Context:      Context{Peak: 2005, Mean: 1608},
		ToolCalls:    map[string]int{"Skill": 1, "Read": 1, "Bash": 4},
		ToolErrors:   map[string]int{"Bash": 2},
		ToolRejected: 1,
		Compactions:  1,
		Skills:       map[string]int{"idea-loop:implement": 1},
		References:   map[string]int{refKey: 1},
		Dyna:         DynaUse{Calls: map[string]int{"issues set": 1}, Errors: map[string]int{"issues set": 1}, Source: "transcript"},
		Bypass:       map[string]int{"git push": 2},
		Model:        sonnet, // the model with the most output: 70 against 50
		Models:       []string{sonnet, opus},
		Subagents:    1,
		SubTokens:    SubagentTokens{Input: 1, CacheRead: 2, CacheWrite: 3},
	}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("got\n%+v\nwant\n%+v", v, want)
	}
}

func outputOf(s Session) (main int64, sub string, from string) {
	sub = "null"
	if s.Subagents.Tokens.Output != nil {
		sub = fmt.Sprint(*s.Subagents.Tokens.Output)
	}
	return s.Tokens.Output, sub, s.OutputTokensFrom
}

func TestTheOutputTokensOfAStreamAreTheResultEventsSummedOverModelsAndSayWhereTheyCameFrom(t *testing.T) {
	steps := theRun() // the replies' own outputs, as the stream shows them: 120 in the main session, 4 in the subagent

	// The result event sums two models to 3,000; the replies add up to 40. The summary is the whole run, subagents included.
	summed := readStreamText(t, streamOf(steps, rec{"type": "result", "session_id": "s1", "total_cost_usd": 1, "duration_ms": 9000, "modelUsage": rec{
		opus: rec{"outputTokens": 2500}, sonnet: rec{"outputTokens": 500},
	}}))
	if main, sub, from := outputOf(summed); main != 3000 || sub != "null" || from != "result" {
		t.Fatalf("with a result event: main %d, subagents %s, from %q", main, sub, from)
	}

	// The same run cut off before its result event: the replies are all there is, and the field says they are too small.
	cut := readStreamText(t, streamOf(steps, nil))
	if main, sub, from := outputOf(cut); main != 120 || sub != "4" || from != "replies" {
		t.Fatalf("without a result event: main %d, subagents %s, from %q", main, sub, from)
	}

	// A result event with no per-model summary (or one that counts no output) is no source either.
	for name, final := range map[string]rec{
		"no modelUsage":      {"type": "result", "session_id": "s1", "total_cost_usd": 1, "duration_ms": 9000},
		"empty modelUsage":   {"type": "result", "session_id": "s1", "modelUsage": rec{}},
		"models without out": {"type": "result", "session_id": "s1", "modelUsage": rec{opus: rec{"inputTokens": 5}}},
	} {
		if _, _, from := outputOf(readStreamText(t, streamOf(steps, final))); from != "replies" {
			t.Errorf("%s: from %q, want replies", name, from)
		}
	}

	// A session log has no summary and no snapshot problem: its replies are the source.
	if main, sub, from := outputOf(readTranscriptOf(t, steps)); main != 120 || sub != "4" || from != "transcript" {
		t.Fatalf("session log: main %d, subagents %s, from %q", main, sub, from)
	}

	// The input and cache counts stay the replies' own, whichever the output's source.
	if summed.Tokens.Input != cut.Tokens.Input || summed.Tokens.CacheRead != cut.Tokens.CacheRead || summed.Tokens.CacheWrite != cut.Tokens.CacheWrite {
		t.Fatalf("input and cache differ: %+v against %+v", summed.Tokens, cut.Tokens)
	}
}

// Two models sum to 3,000 in the result event and the replies add up to 40: with the result event the output is
// 3,000 from the result, without it 40 from the replies.
func TestThreeThousandInTheSummaryAgainstFortyInTheReplies(t *testing.T) {
	steps := []step{
		asStep(amsg("m1", opus, usage(10, 100, 0, 30)), ""),
		asStep(amsg("m2", sonnet, usage(10, 100, 0, 10)), ""),
	}
	with := readStreamText(t, streamOf(steps, rec{"type": "result", "session_id": "s1", "duration_ms": 1, "modelUsage": rec{
		opus: rec{"outputTokens": 2000}, sonnet: rec{"outputTokens": 1000},
	}}))
	if main, sub, from := outputOf(with); main != 3000 || sub != "null" || from != "result" {
		t.Errorf("with the result event: %d, %s, %q", main, sub, from)
	}
	without := readStreamText(t, streamOf(steps, nil))
	if main, _, from := outputOf(without); main != 40 || from != "replies" {
		t.Errorf("without it: %d, %q", main, from)
	}
}

func TestTheOutputTokensFieldsAreInTheJSON(t *testing.T) {
	steps := theRun()
	b, err := json.Marshal(readStreamText(t, streamOf(steps, theRunsSummary())))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	subs := m["subagents"].(map[string]any)["tokens"].(map[string]any)
	if v, ok := subs["output"]; !ok || v != nil {
		t.Errorf("subagents.tokens.output should be present and null: %v (present: %v)", v, ok)
	}
	if m["output_tokens_from"] != "result" || m["tokens"].(map[string]any)["output"] != float64(124) {
		t.Errorf("output_tokens_from %v, tokens %v", m["output_tokens_from"], m["tokens"])
	}
	for _, key := range []string{"plugin_files", "agents"} {
		if o, ok := m[key].(map[string]any); !ok || len(o) != 0 {
			t.Errorf("%s should be an empty object when no plugin was asked about: %v", key, m[key])
		}
	}
}

func TestAStreamsHeaderResultAndTheTimeAHeadlessRunHas(t *testing.T) {
	s := readStreamText(t, streamOf(theRun(), rec{"type": "result", "session_id": "s1", "total_cost_usd": 0.5, "duration_ms": 9000}))
	if s.SessionID != "s1" || s.ClientVersion != "2.1.0" || s.Project != "harold-skills" || s.Issue == nil || *s.Issue != 610 {
		t.Fatalf("labels: %q %q %q %v", s.SessionID, s.ClientVersion, s.Project, s.Issue)
	}
	if s.PluginVersion == nil || *s.PluginVersion != "0.2.0-beta.15" {
		t.Fatalf("plugin version = %v", s.PluginVersion)
	}
	if s.WallMS != 9000 || s.AgentMS != 9000 || s.HumanMessages != 0 {
		t.Fatalf("wall %d, agent %d, human %d", s.WallMS, s.AgentMS, s.HumanMessages)
	}
}

func TestAStreamWithATotalCostUsesItAndAStreamWithoutAResultEventUsesThePriceTable(t *testing.T) {
	steps := []step{
		asStep(amsg("m1", opus, usage(1000000, 0, 0, 0)), ""),
		asStep(amsg("sa1", opus, usage(0, 0, 0, 1000000)), "toolu_A"),
	}
	given := readStreamText(t, streamOf(steps, rec{"type": "result", "session_id": "s1", "total_cost_usd": 7.25, "duration_ms": 10}))
	if given.CostUSD == nil || *given.CostUSD != 7.25 || given.Subagents.CostUSD != nil {
		t.Fatalf("cost %v, subagents %v", given.CostUSD, given.Subagents.CostUSD)
	}
	cut := readStreamText(t, streamOf(steps, nil))
	if cut.CostUSD == nil || *cut.CostUSD != 4 || cut.Subagents.CostUSD == nil || *cut.Subagents.CostUSD != 20 {
		t.Fatalf("by the table: cost %v, subagents %v", cut.CostUSD, cut.Subagents.CostUSD)
	}
	if cut.WallMS != 0 {
		t.Fatalf("no result, no duration: %d", cut.WallMS)
	}
}

func TestAStreamCutOffByATimeoutIsStillRead(t *testing.T) {
	text := streamOf(theRun(), nil) + `{"type":"assistant","session_id":"s1","mess`
	s := readStreamText(t, text)
	if s.Turns != 2 {
		t.Fatalf("turns = %d", s.Turns)
	}
}

func TestEventsOfASubagentGoOnlyToSubagentsAndTheirCountIsTheNumberOfParentIDs(t *testing.T) {
	steps := []step{
		asStep(amsg("m1", opus, usage(1, 0, 0, 1), call("t1", "Agent", rec{})), ""),
		asStep(amsg("a1", opus, usage(10, 0, 0, 10), bash("x1", "git push")), "toolu_A"),
		asStep(amsg("a1", opus, usage(10, 0, 0, 10)), "toolu_A"),
		userStep(rmsg(res("x1", "boom", true)), "toolu_A"),
		asStep(amsg("b1", sonnet, usage(100, 0, 0, 100), call("y1", "Skill", rec{"skill": "idea-loop:grill"})), "toolu_B"),
		{typ: "system", subtype: "compact_boundary", sub: "toolu_B"},
	}
	s := readStreamText(t, streamOf(steps, nil))
	if s.Turns != 1 || s.Tokens != (Tokens{Input: 1, Output: 1}) {
		t.Fatalf("main fields were touched: %d, %+v", s.Turns, s.Tokens)
	}
	if want := map[string]int{"Agent": 1}; !reflect.DeepEqual(s.ToolCalls, want) {
		t.Fatalf("tool calls = %v", s.ToolCalls)
	}
	if len(s.ToolErrors) != 0 || len(s.Skills) != 0 || s.Compactions != 0 {
		t.Fatalf("a subagent's errors, skills and compactions are not the main session's: %v %v %d", s.ToolErrors, s.Skills, s.Compactions)
	}
	if s.Subagents.Count != 2 || !reflect.DeepEqual(s.Subagents.Tokens, subTokens(110, 0, 0, 110)) {
		t.Fatalf("subagents = %+v", s.Subagents)
	}
}

// A hand-written git push in a subagent counts in the session that loaded idea-loop, in both formats; in a session
// that never loaded it, in neither.
func TestAGitPushInASubagentIsABypassOfTheSessionInBothFormatsWhenItLoadedIdeaLoop(t *testing.T) {
	sub := asStep(amsg("sa1", opus, usage(1, 1, 1, 1), bash("s1", "cd x && git push && npm test")), "toolu_A")
	loadedMain := []step{
		asStep(amsg("m1", opus, usage(1, 1, 1, 1), call("t0", "Skill", rec{"skill": "idea-loop:implement"})), ""),
		userStep(rmsg(res("t0", loadText, false)), ""),
		sub,
	}
	plain := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1)), ""), sub}

	for name, c := range map[string]struct {
		steps []step
		want  map[string]int
	}{"loaded idea-loop": {loadedMain, map[string]int{"git push": 1}}, "never loaded it": {plain, map[string]int{}}} {
		fromLog := readTranscriptOf(t, c.steps)
		fromStream := readStreamText(t, streamOf(c.steps, nil))
		if !reflect.DeepEqual(fromLog.Bypass, c.want) || !reflect.DeepEqual(fromStream.Bypass, c.want) {
			t.Errorf("%s: session log %v, stream %v, want %v", name, fromLog.Bypass, fromStream.Bypass, c.want)
		}
	}
}

func TestTheIdeaLoopVersionASubagentLoadedIsTheSessionsWhenTheMainLogNeverShowedOne(t *testing.T) {
	steps := []step{
		asStep(amsg("m1", opus, usage(1, 1, 1, 1)), ""),
		asStep(amsg("sa1", opus, usage(1, 1, 1, 1), call("s0", "Skill", rec{"skill": "idea-loop:tdd"}), bash("s1", "git merge origin/main")), "toolu_A"),
		userStep(rmsg(res("s0", loadText, false)), "toolu_A"),
	}
	fromLog := readTranscriptOf(t, steps)
	fromStream := readStreamText(t, streamOf(steps, nil))
	for name, s := range map[string]Session{"session log": fromLog, "stream": fromStream} {
		if s.PluginVersion == nil || *s.PluginVersion != "0.2.0-beta.15" || !reflect.DeepEqual(s.Bypass, map[string]int{"git merge": 1}) {
			t.Errorf("%s: version %v, bypass %v", name, s.PluginVersion, s.Bypass)
		}
	}
}

func TestSkillOrderIsTheMainSessionsLoadsAsTheyHappenedInBothFormats(t *testing.T) {
	steps := []step{
		userStep(rec{"role": "user", "content": "<command-name>/idea-loop:issues</command-name>"}, ""),
		asStep(amsg("m1", opus, usage(1, 0, 0, 1),
			call("t1", "Skill", rec{"skill": "idea-loop:to-spec"}),
			call("t2", "Skill", rec{"skill": "grill"})), ""),
		userStep(rmsg(res("t1", "ok", false), res("t2", "ok", false)), ""),
		asStep(amsg("a1", opus, usage(1, 0, 0, 1), call("y1", "Skill", rec{"skill": "idea-loop:pr"})), "toolu_A"),
		asStep(amsg("m2", opus, usage(1, 0, 0, 1), call("t3", "Skill", rec{"skill": "idea-loop:to-spec"})), ""),
	}
	want := []string{"idea-loop:issues", "idea-loop:to-spec", "grill", "idea-loop:to-spec"}
	fromLog := readTranscriptOf(t, steps)
	fromStream := readStreamText(t, streamOf(steps, nil))
	for name, s := range map[string]Session{"session log": fromLog, "stream": fromStream} {
		if !reflect.DeepEqual(s.SkillOrder, want) {
			t.Errorf("%s: skill_order = %q, want %q (a subagent's load is not in it)", name, s.SkillOrder, want)
		}
	}
}
