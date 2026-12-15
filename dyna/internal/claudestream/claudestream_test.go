package claudestream

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// These are the assertions of the old claude-stream.test.mjs, one for one. The samples are made up; the shapes
// follow what Claude Code 2.1.x really emits.

func toolUse(name string, parent any) map[string]any {
	return map[string]any{
		"type":               "assistant",
		"parent_tool_use_id": parent,
		"message":            map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": "id-" + name, "name": name, "input": map[string]any{}}}},
	}
}

func stream(events ...map[string]any) string {
	var lines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		lines = append(lines, string(b))
	}
	return strings.Join(lines, "\n")
}

func ptr(f float64) *float64 { return &f }

func TestDigestSeparatesTheCallingSessionFromSubagentsAndCountsMobbinCalls(t *testing.T) {
	d := DigestText(stream(
		toolUse("Agent", nil),
		toolUse("mcp__plugin_idea-loop_mobbin__search_screens", "a"),
		toolUse("Bash", "a"),
		map[string]any{"type": "result", "result": "done", "total_cost_usd": 1.5, "num_turns": 3, "duration_ms": 10, "modelUsage": map[string]any{"claude-opus": map[string]any{}}},
	))
	if d.Session.MobbinCalls != 0 || d.Subagents.MobbinCalls != 1 {
		t.Fatalf("mobbin calls: session %d, subagents %d", d.Session.MobbinCalls, d.Subagents.MobbinCalls)
	}
	if n := DigestText(stream(toolUse("mcp__plugin_idea-loop_openseo__whoami", "a"))).Subagents.MobbinCalls; n != 0 {
		t.Errorf("an OpenSEO tool is not a Mobbin call: %d", n)
	}
	if want := map[string]int{"Agent": 1}; !reflect.DeepEqual(d.Session.Tools, want) {
		t.Errorf("session tools = %v", d.Session.Tools)
	}
	if want := map[string]int{"mcp__plugin_idea-loop_mobbin__search_screens": 1, "Bash": 1}; !reflect.DeepEqual(d.Subagents.Tools, want) {
		t.Errorf("subagent tools = %v", d.Subagents.Tools)
	}
	want := &Result{Text: "done", Cost: ptr(1.5), Turns: ptr(3), DurationMs: ptr(10), IsError: false, Models: []string{"claude-opus"}}
	if !reflect.DeepEqual(d.Result, want) {
		t.Errorf("result = %+v, want %+v", d.Result, want)
	}
}

func TestDigestSkipsALastLineCutOffByATimeoutAndBlankLines(t *testing.T) {
	text := stream(toolUse("Read", nil)) + "\n\n" + `{"type":"assistant","message":{"content":[{"type":"tool_u`
	d := DigestText(text)
	if want := map[string]int{"Read": 1}; !reflect.DeepEqual(d.Session.Tools, want) {
		t.Errorf("tools = %v", d.Session.Tools)
	}
	if d.Result != nil {
		t.Errorf("result = %+v, want none", d.Result)
	}
}

func TestDigestTakesAnyIterableOfLinesNotOnlyText(t *testing.T) {
	b, _ := json.Marshal(toolUse("Read", nil))
	d := DigestLines(slices.Values([]string{string(b), string(b)}))
	if want := map[string]int{"Read": 2}; !reflect.DeepEqual(d.Session.Tools, want) {
		t.Errorf("tools = %v", d.Session.Tools)
	}
}

func TestLinesYieldsAFileLineByLineIncludingALastLineWithNoNewline(t *testing.T) {
	a, _ := json.Marshal(toolUse("Read", nil))
	b, _ := json.Marshal(toolUse("Edit", nil))
	f := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(f, []byte(string(a)+"\n"+string(b)), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := os.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	lines := slices.Collect(Lines(h))
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(lines))
	}
	d := DigestLines(slices.Values(lines))
	if want := map[string]int{"Read": 1, "Edit": 1}; !reflect.DeepEqual(d.Session.Tools, want) {
		t.Errorf("tools = %v", d.Session.Tools)
	}
}

func TestDetectEscalationReportsNothingForARunThatOnlyReadsAndWritesFiles(t *testing.T) {
	text := stream(toolUse("Read", nil), toolUse("Bash", nil), toolUse("Skill", nil))
	if e := DetectEscalation(slices.Values(strings.Split(text, "\n"))); e != nil {
		t.Errorf("escalation = %+v, want none", e)
	}
}

func TestDetectEscalationReportsTheFirstAgentTheSessionStarted(t *testing.T) {
	text := stream(toolUse("Read", nil), toolUse("Agent", nil), toolUse("mcp__playwright__browser_navigate", nil))
	e := DetectEscalation(slices.Values(strings.Split(text, "\n")))
	if want := (&Escalation{Kind: "agent", Tool: "Agent"}); !reflect.DeepEqual(e, want) {
		t.Errorf("escalation = %+v, want %+v", e, want)
	}
}

func TestDetectEscalationReportsABrowserWhicheverBrowserToolFamilyOpenedIt(t *testing.T) {
	for _, name := range []string{"mcp__playwright__browser_navigate", "mcp__Claude_Browser__navigate", "mcp__claude-in-chrome__navigate", "mcp__plugin_idea-loop_playwright__browser_snapshot"} {
		e := DetectEscalation(slices.Values(strings.Split(stream(toolUse(name, nil)), "\n")))
		if want := (&Escalation{Kind: "browser", Tool: name}); !reflect.DeepEqual(e, want) {
			t.Errorf("%s: escalation = %+v, want %+v", name, e, want)
		}
	}
}

func bash(command string) map[string]any {
	return map[string]any{
		"type":    "assistant",
		"message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": "id-bash", "name": "Bash", "input": map[string]any{"command": command}}}},
	}
}

func TestDetectEscalationReportsABrowserWhenBashRunsPlaywrightCli(t *testing.T) {
	for _, command := range []string{"playwright-cli -s=x open http://localhost:4512/", "npx -y @playwright/cli open http://localhost:4512/"} {
		e := DetectEscalation(slices.Values(strings.Split(stream(toolUse("Read", nil), bash(command)), "\n")))
		if want := (&Escalation{Kind: "browser", Tool: "Bash: playwright-cli"}); !reflect.DeepEqual(e, want) {
			t.Errorf("%s: escalation = %+v, want %+v", command, e, want)
		}
	}
}

func TestAToolWhoseInputHasANonStringCommandStillLetsALaterBrowserCallBeSeen(t *testing.T) {
	odd := map[string]any{
		"type": "assistant",
		"message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "id": "id-x", "name": "mcp__x__run", "input": map[string]any{"command": map[string]any{"argv": []string{"a"}}}},
			map[string]any{"type": "tool_use", "id": "id-p", "name": "mcp__playwright__browser_navigate", "input": map[string]any{}},
		}},
	}
	e := DetectEscalation(slices.Values(strings.Split(stream(odd), "\n")))
	if want := (&Escalation{Kind: "browser", Tool: "mcp__playwright__browser_navigate"}); !reflect.DeepEqual(e, want) {
		t.Errorf("escalation = %+v, want %+v", e, want)
	}
}

func TestABashCommandThatDoesNotRunPlaywrightCliIsNotAnEscalation(t *testing.T) {
	text := stream(bash("ls"), bash("orca tab create --url http://localhost:4512/"), bash("orca snapshot"))
	if e := DetectEscalation(slices.Values(strings.Split(text, "\n"))); e != nil {
		t.Errorf("escalation = %+v, want none", e)
	}
}

func TestAToolThatMerelyHasAgentOrBrowserInItsNameIsNotAnEscalation(t *testing.T) {
	text := stream(toolUse("Bash", nil), toolUse("mcp__plugin_idea-loop_mobbin__search_screens", nil), toolUse("mcp__x__reagent_check", nil))
	if e := DetectEscalation(slices.Values(strings.Split(text, "\n"))); e != nil {
		t.Errorf("escalation = %+v, want none", e)
	}
}

func TestEscalationOfEventReadsOneEventSoARunnerCanStopARunMidStream(t *testing.T) {
	line := func(e map[string]any) *Event {
		b, _ := json.Marshal(e)
		return ParseEvent(string(b))
	}
	if e := EscalationOfEvent(line(toolUse("Read", nil))); e != nil {
		t.Errorf("Read: %+v", e)
	}
	if e := EscalationOfEvent(line(toolUse("Task", nil))); !reflect.DeepEqual(e, &Escalation{Kind: "agent", Tool: "Task"}) {
		t.Errorf("Task: %+v", e)
	}
	if e := EscalationOfEvent(line(map[string]any{"type": "result", "result": "x"})); e != nil {
		t.Errorf("result: %+v", e)
	}
	if e := EscalationOfEvent(nil); e != nil {
		t.Errorf("nil: %+v", e)
	}
}

// Beyond the old assertions: the digest is what the runners write into digest.json, so its JSON keeps the old names.
func TestDigestJSONKeepsTheNamesTheRunnersWrite(t *testing.T) {
	d := DigestText(stream(toolUse("Read", nil)) + "\n" + `{"type":"result","result":"ok","modelUsage":{"b":1,"a":2}}`)
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	res := got["result"].(map[string]any)
	for _, k := range []string{"text", "cost", "turns", "durationMs", "isError", "models"} {
		if _, ok := res[k]; !ok {
			t.Errorf("result has no %q: %s", k, b)
		}
	}
	if res["cost"] != nil {
		t.Errorf("a missing cost is null, got %v", res["cost"])
	}
	if !reflect.DeepEqual(d.Result.Models, []string{"b", "a"}) {
		t.Errorf("models keep the order they were written in: %v", d.Result.Models)
	}
	if _, ok := got["session"].(map[string]any)["mobbinCalls"]; !ok {
		t.Errorf("session has no mobbinCalls: %s", b)
	}
}

func TestModelOutputTokensAddsUpTheModelsOfAResultEventAndSaysWhenThereIsNothingToAdd(t *testing.T) {
	for name, c := range map[string]struct {
		line string
		want int64
		ok   bool
	}{
		"two models":        {`{"type":"result","modelUsage":{"a":{"outputTokens":2956,"inputTokens":12},"b":{"outputTokens":29}}}`, 2985, true},
		"a zero is a count": {`{"type":"result","modelUsage":{"a":{"outputTokens":0}}}`, 0, true},
		"no summary":        {`{"type":"result","total_cost_usd":1}`, 0, false},
		"no models":         {`{"type":"result","modelUsage":{}}`, 0, false},
		"no output counts":  {`{"type":"result","modelUsage":{"a":{"inputTokens":5}}}`, 0, false},
		"not an object":     {`{"type":"result","modelUsage":[1]}`, 0, false},
	} {
		got, ok := ParseEvent(c.line).ModelOutputTokens()
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %d, %v; want %d, %v", name, got, ok, c.want, c.ok)
		}
	}
}

func TestAnEventWithAFieldOfTheWrongTypeStillCounts(t *testing.T) {
	// a user event's content is a string, not a list; the event is not a tool call, and nothing breaks
	text := `{"type":"user","message":{"content":"hello"}}` + "\n" + `{"type":"assistant","parent_tool_use_id":null,"message":{"content":"text only"}}`
	d := DigestText(text)
	if len(d.Session.Tools) != 0 || len(d.Subagents.Tools) != 0 {
		t.Errorf("tools = %v / %v", d.Session.Tools, d.Subagents.Tools)
	}
}

func TestDigestTellsASessionEndedByTheUsageLimitFromOtherEndings(t *testing.T) {
	for _, tc := range []struct {
		name, line string
		want       bool
	}{
		{"the limit", `{"type":"result","subtype":"success","is_error":true,"num_turns":1,"total_cost_usd":0,"api_error_status":429,"api_error":"usage_limit_reached","result":"You've hit your weekly limit · resets 5am (Asia/Shanghai)"}`, true},
		{"the turn limit", `{"type":"result","subtype":"error_max_turns","is_error":true,"num_turns":4,"total_cost_usd":0.2}`, false},
		{"another API error", `{"type":"result","is_error":true,"api_error_status":403,"result":"no"}`, false},
		{"a 429 the session got past", `{"type":"result","is_error":false,"api_error_status":429,"result":"done"}`, false},
		{"no result event", `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}`, false},
	} {
		if got := DigestText(tc.line).Result.HitUsageLimit(); got != tc.want {
			t.Errorf("%s: hit the usage limit = %v, want %v", tc.name, got, tc.want)
		}
	}
	b, err := json.Marshal(DigestText(`{"type":"result","is_error":true,"api_error_status":429,"result":"limit"}`).Result)
	if want := `{"text":"limit","cost":null,"turns":null,"durationMs":null,"isError":true,"models":[]}`; err != nil || string(b) != want {
		t.Errorf("the digest JSON of `dyna agent claude run` changed: %s (%v)", b, err)
	}
}

func TestCheckInitMCPMatchesFullOrLastColonSegmentAndRequiresConnectedStatus(t *testing.T) {
	initLine := func(servers ...map[string]string) *Event {
		b, _ := json.Marshal(map[string]any{
			"type":        "system",
			"subtype":     "init",
			"mcp_servers": servers,
		})
		return ParseEvent(string(b))
	}

	ev := initLine(
		map[string]string{"name": "posthog", "status": "connected"},
		map[string]string{"name": "plugin:linear:linear", "status": "Connected"},
		map[string]string{"name": "plugin:stripe:stripe", "status": "needs-auth"},
		map[string]string{"name": "broken", "status": "failed"},
		map[string]string{"name": "PostHog", "status": "connected"},
	)

	checked, probs := CheckInitMCP(ev, []string{"posthog", "linear", "plugin:linear:linear"})
	if !checked || len(probs) != 0 {
		t.Fatalf("expected all connected, got checked=%v probs=%+v", checked, probs)
	}

	checked, probs = CheckInitMCP(ev, []string{"stripe", "broken", "workspace-mcp", "posthog"})
	want := []MCPProblem{
		{Name: "stripe", Status: "needs-auth", Actual: "plugin:stripe:stripe"},
		{Name: "broken", Status: "failed", Actual: "broken"},
		{Name: "workspace-mcp", Status: "missing"},
	}
	if !checked || !reflect.DeepEqual(probs, want) {
		t.Fatalf("got checked=%v probs=%+v, want %+v", checked, probs, want)
	}

	caseEv := initLine(map[string]string{"name": "PostHog", "status": "connected"})
	_, probs = CheckInitMCP(caseEv, []string{"posthog"})
	if len(probs) != 1 || probs[0].Status != "missing" {
		t.Fatalf("expected case-sensitive miss for posthog vs PostHog, got %+v", probs)
	}

	mixedEv := initLine(
		map[string]string{"name": "plugin:posthog:posthog", "status": "needs-auth"},
		map[string]string{"name": "posthog", "status": "connected"},
	)
	_, probs = CheckInitMCP(mixedEv, []string{"posthog"})
	if len(probs) != 0 {
		t.Fatalf("expected connected entry to satisfy posthog, got %+v", probs)
	}

	nonInit := ParseEvent(`{"type":"assistant","message":{"content":[]}}`)
	if c, p := CheckInitMCP(nonInit, []string{"posthog"}); c || len(p) != 0 {
		t.Fatalf("non-init should not check: %v %+v", c, p)
	}
	if c, p := CheckInitMCP(ev, nil); c || len(p) != 0 {
		t.Fatalf("empty required should not check: %v %+v", c, p)
	}
}
