package trace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/retro"
)

// All samples are made up. The record shapes (type / message.id / message.usage / message.content blocks /
// timestamp / cwd / version / sessionId / isSidechain) follow what Claude Code writes to
// ~/.claude/projects/<project>/<session>.jsonl, checked against a real log on 2026-12-07.

type rec = map[string]any

func base(r rec) rec {
	r["sessionId"] = "s1"
	r["cwd"] = "/work/app"
	r["version"] = "2.1.0"
	r["isSidechain"] = false
	return r
}

func usage(in, read, write, out int) rec {
	return rec{"input_tokens": in, "cache_read_input_tokens": read, "cache_creation_input_tokens": write, "output_tokens": out}
}

func asst(id, model, ts string, u rec, blocks ...any) rec {
	if len(blocks) == 0 {
		blocks = []any{rec{"type": "text", "text": "ok"}}
	}
	return base(rec{"type": "assistant", "timestamp": ts, "message": rec{"id": id, "role": "assistant", "model": model, "usage": u, "content": blocks}})
}

func toolUse(id, name string) rec {
	return rec{"type": "tool_use", "id": id, "name": name, "input": rec{}}
}

func said(ts, text string) rec {
	return base(rec{"type": "user", "timestamp": ts, "message": rec{"role": "user", "content": text}})
}

func toolResult(ts, id, text string, isErr bool) rec {
	return base(rec{"type": "user", "timestamp": ts, "message": rec{"role": "user", "content": []any{
		rec{"type": "tool_result", "tool_use_id": id, "content": text, "is_error": isErr},
	}}})
}

func write(t *testing.T, path string, recs ...rec) {
	t.Helper()
	var b strings.Builder
	for _, r := range recs {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// session writes recs as the log of session s1 and reads it.
func session(t *testing.T, recs ...rec) Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s1.jsonl")
	write(t, path, recs...)
	return read(t, path)
}

func read(t *testing.T, path string) Session {
	t.Helper()
	s, err := ReadSession(path, Deps{GitTop: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const opus = "claude-opus-5-5"

// subTokens is the subagents' tokens when their output is a number (a session log; a stream with no result summary).
func subTokens(in, read, write, out int64) SubagentTokens {
	return SubagentTokens{Input: in, CacheRead: read, CacheWrite: write, Output: &out}
}

func TestOneReplySplitOverThreeRowsIsOneTurnAndItsTokensCountOnce(t *testing.T) {
	u := usage(10, 1000, 200, 50)
	s := session(t,
		said("2026-01-01T00:00:00Z", "start"),
		asst("m1", opus, "2026-01-01T00:00:01Z", u, rec{"type": "thinking", "thinking": ""}),
		asst("m1", opus, "2026-01-01T00:00:02Z", u, rec{"type": "text", "text": "a"}),
		asst("m1", opus, "2026-01-01T00:00:03Z", u, toolUse("t1", "Bash")),
	)
	if s.Turns != 1 {
		t.Fatalf("turns = %d", s.Turns)
	}
	if s.Tokens != (Tokens{Input: 10, CacheRead: 1000, CacheWrite: 200, Output: 50}) {
		t.Fatalf("tokens = %+v", s.Tokens)
	}
	if s.ToolCalls["Bash"] != 1 {
		t.Fatalf("a tool_use in one of the rows counts once: %v", s.ToolCalls)
	}
}

func TestAReplyStreamedOverRowsKeepsItsLargestCounts(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "start"),
		asst("m1", opus, "2026-01-01T00:00:01Z", usage(10, 1000, 200, 5)),
		asst("m1", opus, "2026-01-01T00:00:02Z", usage(10, 1000, 200, 50)),
	)
	if s.Tokens.Output != 50 {
		t.Fatal(s.Tokens)
	}
}

func TestContextPeakAndMeanAndTheTwoClocks(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "opening prompt"),
		asst("m1", opus, "2026-01-01T00:00:10Z", usage(100, 900, 0, 10), toolUse("t1", "Bash")), // context 1000
		toolResult("2026-01-01T00:00:20Z", "t1", "fine", false),
		said("2026-01-01T00:10:20Z", "do the next thing"),                 // ten minutes of waiting for the human
		asst("m2", opus, "2026-01-01T00:10:30Z", usage(100, 1900, 0, 10)), // context 2000
		base(rec{"type": "queue-operation", "operation": "enqueue", "timestamp": "2026-01-01T00:20:30Z", "content": "one more thing"}),
		asst("m3", opus, "2026-01-01T00:20:40Z", usage(300, 2700, 0, 10)), // context 3000
		// A message sent while the AI is idle: the queue record has no text, and the user record follows a moment later.
		base(rec{"type": "queue-operation", "operation": "enqueue", "timestamp": "2026-01-01T00:30:40Z"}),
		base(rec{"type": "queue-operation", "operation": "dequeue", "timestamp": "2026-01-01T00:30:40Z"}),
		said("2026-01-01T00:30:40Z", "and then this"),
		asst("m4", opus, "2026-01-01T00:30:50Z", usage(400, 3600, 0, 10)), // context 4000
	)
	if s.Context.Peak != 4000 || s.Context.Mean != 2500 {
		t.Fatalf("context = %+v", s.Context)
	}
	if s.WallMS != 30*60*1000+50*1000 {
		t.Fatalf("wall = %d", s.WallMS)
	}
	// 10s to the first reply, 10s to its tool result, 10s to the second reply, 10s from the queued message to the
	// third reply, 10s to the fourth; the 600s before each of the three human messages are waiting.
	if s.AgentMS != 50*1000 {
		t.Fatalf("agent = %d", s.AgentMS)
	}
}

func TestCompactSummaryAndSyntheticWakeExcludeIdleWhileTaskNotificationCountsAsAgentTime(t *testing.T) {
	compact := said("2026-01-01T10:00:10Z", "This session is being continued from a previous conversation")
	compact["isCompactSummary"] = true
	s := session(t,
		said("2026-01-01T00:00:00Z", "opening prompt"),
		asst("m1", opus, "2026-01-01T00:00:10Z", usage(100, 900, 0, 10)),
		// 10h idle before empty enqueue + compact summary
		base(rec{"type": "queue-operation", "operation": "enqueue", "timestamp": "2026-01-01T10:00:10Z"}),
		compact,
		asst("m2", opus, "2026-01-01T10:00:20Z", usage(100, 900, 0, 10)),
		// 10h idle before empty enqueue + synthetic assistant record
		base(rec{"type": "queue-operation", "operation": "enqueue", "timestamp": "2026-01-01T20:00:20Z"}),
		asst("syn1", "<synthetic>", "2026-01-01T20:00:20Z", usage(0, 0, 0, 0), rec{"type": "text", "text": "No response requested."}),
		asst("m3", opus, "2026-01-01T20:00:30Z", usage(100, 900, 0, 10)),
		// 20m background task wait ending in task-notification
		said("2026-01-01T20:20:30Z", "<task-notification>\n<task-id>bg1</task-id>\n</task-notification>"),
		asst("m4", opus, "2026-01-01T20:20:40Z", usage(100, 900, 0, 10)),
	)
	want := int64(20*60*1000 + 40*1000)
	if s.AgentMS != want {
		t.Fatalf("agent = %d, want %d (two 10h idles excluded, 20m task-notification kept)", s.AgentMS, want)
	}
}

func TestARecordWrittenOutOfOrderNeverMakesAgentTimeExceedWallTime(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "start"),
		asst("m1", opus, "2026-01-01T00:00:30Z", usage(1, 1, 1, 1)),
		toolResult("2026-01-01T00:00:10Z", "x", "late", false),
		asst("m2", opus, "2026-01-01T00:01:00Z", usage(1, 1, 1, 1)),
	)
	if s.AgentMS > s.WallMS || s.WallMS != 60*1000 {
		t.Fatalf("wall %d agent %d", s.WallMS, s.AgentMS)
	}
}

func TestCostOfAPricedModelIncludesTheOneHourCacheWrite(t *testing.T) {
	u := usage(1000, 100000, 50000, 2000)
	u["cache_creation"] = rec{"ephemeral_5m_input_tokens": 30000, "ephemeral_1h_input_tokens": 20000}
	s := session(t, said("2026-01-01T00:00:00Z", "start"), asst("m1", opus, "2026-01-01T00:00:01Z", u))
	// 1000*4 + 2000*20 + 100000*0.2 + 30000*5 + 20000*8, per million
	if s.CostUSD == nil || *s.CostUSD != 0.374 {
		t.Fatalf("cost = %v", s.CostUSD)
	}
	if len(s.UnpricedModels) != 0 {
		t.Fatal(s.UnpricedModels)
	}
}

func TestACacheWriteTheLogDoesNotSplitIsChargedAtTheFiveMinutePrice(t *testing.T) {
	s := session(t, said("2026-01-01T00:00:00Z", "start"), asst("m1", opus, "2026-01-01T00:00:01Z", usage(0, 0, 10000, 0)))
	if s.CostUSD == nil || *s.CostUSD != 0.05 { // 10000 * 5 / 1e6
		t.Fatalf("cost = %v", s.CostUSD)
	}
}

func TestAModelWithADateSuffixIsPriced(t *testing.T) {
	s := session(t, said("2026-01-01T00:00:00Z", "start"), asst("m1", "claude-haiku-4-5-20251001", "2026-01-01T00:00:01Z", usage(1000000, 0, 0, 0)))
	if s.CostUSD == nil || *s.CostUSD != 1 {
		t.Fatalf("cost = %v", s.CostUSD)
	}
}

func TestAModelNotInTheTableLeavesTheCostNullAndIsNamed(t *testing.T) {
	s := session(t, said("2026-01-01T00:00:00Z", "start"),
		asst("m1", opus, "2026-01-01T00:00:01Z", usage(1, 1, 1, 1)),
		asst("m2", "some-new-model", "2026-01-01T00:00:02Z", usage(1, 1, 1, 1)),
	)
	if s.CostUSD != nil {
		t.Fatalf("cost = %v, want null", *s.CostUSD)
	}
	if !reflect.DeepEqual(s.UnpricedModels, []string{"some-new-model"}) {
		t.Fatal(s.UnpricedModels)
	}
	out, _ := json.Marshal(s)
	if !strings.Contains(string(out), `"cost_usd":null`) {
		t.Fatal(string(out))
	}
}

func TestOpus56AndHaiku55TieredPerReplyPricing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s1.jsonl")
	mainU1 := usage(1000, 100000, 50000, 2000)
	mainU1["cache_creation"] = rec{"ephemeral_5m_input_tokens": 30000, "ephemeral_1h_input_tokens": 20000}
	mainU2 := usage(50000, 0, 0, 10000)
	write(t, path,
		said("2026-01-01T00:00:00Z", "start"),
		asst("m1", "claude-opus-5-6-20261201", "2026-01-01T00:00:01Z", mainU1),
		asst("m2", "claude-opus-5-6[1m]", "2026-01-01T00:00:02Z", mainU2),
	)

	// prompt = 1000 + 69000 + 30000 = 100,000 (low tier)
	subU1 := usage(1000, 69000, 30000, 2000)
	subU1["cache_creation"] = rec{"ephemeral_5m_input_tokens": 20000, "ephemeral_1h_input_tokens": 10000}
	// prompt = 1000 + 69000 + 30001 = 100,001 (high tier)
	subU2 := usage(1000, 69000, 30001, 2000)
	subU2["cache_creation"] = rec{"ephemeral_5m_input_tokens": 20000, "ephemeral_1h_input_tokens": 10001}
	sa1 := asst("sa1", "claude-haiku-5-5", "2026-01-01T00:00:03Z", subU1)
	sa1["isSidechain"] = true
	sa2 := asst("sa2", "claude-haiku-5-5-20261201[1m]", "2026-01-01T00:00:04Z", subU2)
	sa2["isSidechain"] = true
	write(t, filepath.Join(dir, "s1", "subagents", "agent-a.jsonl"), sa1, sa2)

	s := read(t, path)
	// Main: (4000+40000+20000+150000+160000)/1e6 + (200000+200000)/1e6 = 0.374 + 0.400 = 0.774
	if s.CostUSD == nil || *s.CostUSD != 0.774 {
		t.Fatalf("main cost = %v, want 0.774", s.CostUSD)
	}
	// Sub low:  (100+1000+690+2500+2000)/1e6 = 0.00629
	// Sub high: (500+5000+3450+12500+10001)/1e6 = 0.031451
	// Total sub: 0.037741
	if s.Subagents.CostUSD == nil || *s.Subagents.CostUSD != 0.037741 {
		t.Fatalf("subagent cost = %v, want 0.037741", s.Subagents.CostUSD)
	}
	if len(s.UnpricedModels) != 0 {
		t.Fatalf("unpriced_models = %v, want empty", s.UnpricedModels)
	}
}

func TestPerReplyPricingDeduplicatesAndSortsUnpricedModelsAcrossMainAndSubagents(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s1.jsonl")
	write(t, path,
		said("2026-01-01T00:00:00Z", "start"),
		asst("m1", "claude-opus-5-6", "2026-01-01T00:00:01Z", usage(10, 0, 0, 10)),
		asst("m2", "unknown-b", "2026-01-01T00:00:02Z", usage(10, 0, 0, 10)),
		asst("m3", "unknown-a", "2026-01-01T00:00:03Z", usage(10, 0, 0, 10)),
		asst("m4", "unknown-b", "2026-01-01T00:00:04Z", usage(10, 0, 0, 10)),
	)
	sa1 := asst("sa1", "claude-haiku-5-5", "2026-01-01T00:00:05Z", usage(10, 0, 0, 10))
	sa1["isSidechain"] = true
	sa2 := asst("sa2", "unknown-b", "2026-01-01T00:00:06Z", usage(10, 0, 0, 10))
	sa2["isSidechain"] = true
	write(t, filepath.Join(dir, "s1", "subagents", "agent-a.jsonl"), sa1, sa2)

	s := read(t, path)
	if s.CostUSD != nil || s.Subagents.CostUSD != nil {
		t.Fatalf("cost = %v, subagent cost = %v, want both nil", s.CostUSD, s.Subagents.CostUSD)
	}
	if !reflect.DeepEqual(s.UnpricedModels, []string{"unknown-a", "unknown-b"}) {
		t.Fatalf("unpriced_models = %v, want [unknown-a unknown-b]", s.UnpricedModels)
	}
}

func TestToolErrorsAreCountedByToolNameAndRefusalsAreCountedApart(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "start"),
		asst("m1", opus, "2026-01-01T00:00:01Z", usage(1, 1, 1, 1), toolUse("t1", "Bash"), toolUse("t2", "Bash"), toolUse("t3", "Edit"), toolUse("t4", "Edit"), toolUse("t5", "Read")),
		toolResult("2026-01-01T00:00:02Z", "t1", "Exit code 1", true),
		toolResult("2026-01-01T00:00:03Z", "t2", "ok", false),
		toolResult("2026-01-01T00:00:04Z", "t3", "The user doesn't want to proceed with this tool use. The tool use was rejected", true),
		toolResult("2026-01-01T00:00:05Z", "t4", "Error: the tool use was rejected by the permission hook", true),
		toolResult("2026-01-01T00:00:06Z", "t5", "[Request interrupted by user for tool use]", true),
	)
	if !reflect.DeepEqual(s.ToolErrors, map[string]int{"Bash": 1}) {
		t.Fatalf("tool_errors = %v", s.ToolErrors)
	}
	if s.ToolRejected != 3 {
		t.Fatalf("tool_rejected = %d", s.ToolRejected)
	}
	if !reflect.DeepEqual(s.ToolCalls, map[string]int{"Bash": 2, "Edit": 2, "Read": 1}) {
		t.Fatalf("tool_calls = %v", s.ToolCalls)
	}
}

// What counts as a message of the human is the function dyna retro uses, and the opening prompt and the
// interruption notes Claude Code writes itself are taken off it.
func TestHumanMessagesAreTheRetroJudgementMinusTheOpeningPromptAndInterruptions(t *testing.T) {
	system := said("2026-01-01T00:00:09Z", "<task-notification>\n<task-id>x</task-id>\n</task-notification>")
	meta := said("2026-01-01T00:00:10Z", "Base directory for this skill: /x")
	meta["isMeta"] = true
	slash := said("2026-01-01T00:00:11Z", "<command-name>/idea-loop:grill</command-name>\n<command-args>an idea</command-args>")
	reminder := said("2026-01-01T00:00:12Z", "<system-reminder>injected</system-reminder>")
	summary := said("2026-01-01T00:00:13Z", "This session is being continued from a previous conversation")
	summary["isCompactSummary"] = true
	sidechain := said("2026-01-01T00:00:14Z", "a message inside a subagent")
	sidechain["isSidechain"] = true
	card := toolResult("2026-01-01T00:00:15Z", "ask1", "User has answered your questions", false)
	card["toolUseResult"] = rec{"answers": rec{"which?": "A"}}

	recs := []rec{
		said("2026-01-01T00:00:00Z", "the opening prompt"),
		asst("m1", opus, "2026-01-01T00:00:01Z", usage(1, 1, 1, 1), toolUse("ask1", "AskUserQuestion")),
		said("2026-01-01T00:00:05Z", "a real message"),
		said("2026-01-01T00:00:06Z", "[Request interrupted by user]"),
		system, meta, slash, reminder, summary, sidechain, card,
		said("2026-01-01T00:00:16Z", "another real message"),
	}
	s := session(t, recs...)
	if s.HumanMessages != 3 { // the real message, the slash command, the other real message
		t.Fatalf("human_messages = %d", s.HumanMessages)
	}
	// The same function: every record is judged the way retro judges it.
	want := 0
	for i, r := range recs {
		if i == 0 {
			continue
		}
		if u := retro.HumanUtterance(retro.Record(r)); u != "" && !strings.HasPrefix(u, interruptPrefix) {
			want++
		}
	}
	if want != s.HumanMessages {
		t.Fatalf("retro judges %d, trace counted %d", want, s.HumanMessages)
	}
}

func TestCompactionsAreTheCompactBoundaryRecords(t *testing.T) {
	boundary := func(ts string) rec {
		return base(rec{"type": "system", "subtype": "compact_boundary", "timestamp": ts, "content": "Conversation compacted"})
	}
	s := session(t,
		said("2026-01-01T00:00:00Z", "start"),
		boundary("2026-01-01T00:00:01Z"),
		base(rec{"type": "system", "subtype": "stop_hook_summary", "timestamp": "2026-01-01T00:00:02Z"}),
		boundary("2026-01-01T00:00:03Z"),
	)
	if s.Compactions != 2 {
		t.Fatalf("compactions = %d", s.Compactions)
	}
}

func TestSubagentLogsAreCountedApartAndNeverMixedIntoTheMainFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s1.jsonl")
	write(t, path,
		said("2026-01-01T00:00:00Z", "start"),
		asst("m1", opus, "2026-01-01T00:00:01Z", usage(100, 0, 0, 10)),
	)
	sub := func(id, model string, in, out int) rec {
		r := asst(id, model, "2026-01-01T00:00:02Z", usage(in, 0, 0, out), toolUse("x"+id, "Bash"))
		r["isSidechain"] = true
		return r
	}
	write(t, filepath.Join(dir, "s1", "subagents", "agent-a.jsonl"), sub("sa1", opus, 1000000, 0), sub("sa1", opus, 1000000, 0))
	write(t, filepath.Join(dir, "s1", "subagents", "agent-b.jsonl"), sub("sb1", opus, 0, 1000000))
	s := read(t, path)
	if s.Turns != 1 || s.Tokens != (Tokens{Input: 100, Output: 10}) {
		t.Fatalf("main fields were touched: turns %d, tokens %+v", s.Turns, s.Tokens)
	}
	if s.Subagents.Count != 2 || !reflect.DeepEqual(s.Subagents.Tokens, subTokens(1000000, 0, 0, 1000000)) {
		t.Fatalf("subagents = %+v", s.Subagents)
	}
	if s.Subagents.CostUSD == nil || *s.Subagents.CostUSD != 24 { // 1M input at $4 + 1M output at $20
		t.Fatalf("subagent cost = %v", s.Subagents.CostUSD)
	}
	if len(s.ToolCalls) != 0 {
		t.Fatalf("a subagent's tool calls are not the main session's: %v", s.ToolCalls)
	}
}

func TestSubagentsOfAnUnpricedModelLeaveOnlyTheirOwnCostNull(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s1.jsonl")
	write(t, path, said("2026-01-01T00:00:00Z", "start"), asst("m1", opus, "2026-01-01T00:00:01Z", usage(1, 1, 1, 1)))
	r := asst("sa1", "mystery", "2026-01-01T00:00:02Z", usage(1, 1, 1, 1))
	r["isSidechain"] = true
	write(t, filepath.Join(dir, "s1", "subagents", "agent-a.jsonl"), r)
	s := read(t, path)
	if s.CostUSD == nil || s.Subagents.CostUSD != nil || !reflect.DeepEqual(s.UnpricedModels, []string{"mystery"}) {
		t.Fatalf("cost %v, subagent cost %v, unpriced %v", s.CostUSD, s.Subagents.CostUSD, s.UnpricedModels)
	}
}

func TestTheModelIsTheOneWithTheMostOutputAndAllAreListed(t *testing.T) {
	s := session(t, said("2026-01-01T00:00:00Z", "start"),
		asst("m1", "claude-haiku-4-5", "2026-01-01T00:00:01Z", usage(1, 1, 1, 100)),
		asst("m2", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 300)),
		asst("m3", "claude-haiku-4-5", "2026-01-01T00:00:03Z", usage(1, 1, 1, 100)),
		asst("m4", "claude-sonnet-5-5", "2026-01-01T00:00:04Z", usage(1, 1, 1, 50)),
		asst("syn", "<synthetic>", "2026-01-01T00:00:05Z", usage(0, 0, 0, 0)),
	)
	if s.Model != opus || !reflect.DeepEqual(s.Models, []string{opus, "claude-haiku-4-5", "claude-sonnet-5-5"}) {
		t.Fatalf("model %q models %v", s.Model, s.Models)
	}
	if s.Turns != 4 {
		t.Fatalf("a synthetic reply is not a model reply: turns = %d", s.Turns)
	}
}

func TestTheClientVersionIsTheLastOneInTheLog(t *testing.T) {
	a := said("2026-01-01T00:00:00Z", "start")
	a["version"] = "2.1.1"
	b := asst("m1", opus, "2026-01-01T00:00:01Z", usage(1, 1, 1, 1))
	b["version"] = "2.1.2"
	if s := session(t, a, b); s.ClientVersion != "2.1.2" {
		t.Fatal(s.ClientVersion)
	}
}

func TestTheProjectAndIssueComeFromTheWorkingDirectory(t *testing.T) {
	cases := []struct {
		cwd     string
		project string
		issue   int // 0: null
		git     string
	}{
		{"/Users/h/orca/workspaces/harold-skills/610-local-trace", "harold-skills", 610, ""},
		{"/Users/h/orca/workspaces/harold-skills/610-local-trace/dyna/internal", "harold-skills", 610, ""},
		{"/Users/h/projects/harold-skills-worktrees/42-fix-it", "harold-skills", 42, ""},
		{"/Users/h/projects/harold-skills", "from-git", 0, "from-git"},
		{"/Users/h/orca/workspaces/harold-skills/notes", "from-git", 0, "from-git"}, // no <number>-<slug>
		{"/gone/dir", "", 0, ""},
	}
	for _, c := range cases {
		r := said("2026-01-01T00:00:00Z", "start")
		r["cwd"] = c.cwd
		path := filepath.Join(t.TempDir(), "s1.jsonl")
		write(t, path, r)
		s, err := ReadSession(path, Deps{GitTop: func(string) string { return c.git }})
		if err != nil {
			t.Fatal(err)
		}
		if s.Project != c.project || (s.Issue == nil) != (c.issue == 0) || (s.Issue != nil && *s.Issue != c.issue) {
			t.Errorf("%s: project %q issue %v, want %q %d", c.cwd, s.Project, s.Issue, c.project, c.issue)
		}
	}
}

func TestThePluginVersionIsTheFirstOneThePluginPathShows(t *testing.T) {
	load := func(version string) rec {
		return said("2026-01-01T00:00:00Z", "Base directory for this skill: /Users/h/.claude/plugins/cache/m/idea-loop/"+version+"/skills/engineering/implement")
	}
	if s := session(t, said("2026-01-01T00:00:00Z", "start"), load("0.2.0-beta.15"), load("0.2.0-beta.16")); s.PluginVersion == nil || *s.PluginVersion != "0.2.0-beta.15" {
		t.Fatalf("version = %v", s.PluginVersion)
	}
	if s := session(t, said("2026-01-01T00:00:00Z", "see /src/idea-loop/skills/engineering/implement")); s.PluginVersion != nil {
		t.Fatalf("a source checkout has no version: %v", *s.PluginVersion)
	}
}

func TestEveryFieldOfTheContractIsThereEvenForAnEmptySession(t *testing.T) {
	s := session(t, said("2026-01-01T00:00:00Z", "start"))
	b, _ := json.Marshal(s)
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"session_id", "project", "issue", "plugin_version", "model", "models", "client_version", "turns",
		"human_messages", "wall_ms", "agent_ms", "tokens", "context", "cost_usd", "unpriced_models", "subagents", "compactions",
		"tool_calls", "tool_errors", "tool_rejected", "skill_order"} {
		if _, ok := got[k]; !ok {
			t.Errorf("no %s in %s", k, b)
		}
	}
	for _, k := range []string{"models", "unpriced_models", "tool_calls", "tool_errors", "skill_order"} {
		if got[k] == nil {
			t.Errorf("%s is null, want empty", k)
		}
	}
}

func TestAFileThatIsNotASessionLogIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.jsonl")
	if err := os.WriteFile(path, []byte("{\"type\":\"result\",\"total_cost_usd\":1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSession(path, Deps{}); err == nil || !strings.Contains(err.Error(), "认不出") {
		t.Fatal(err)
	}
	if _, err := ReadSession(filepath.Join(t.TempDir(), "none.jsonl"), Deps{}); err == nil {
		t.Fatal("a missing file must be an error")
	}
}
