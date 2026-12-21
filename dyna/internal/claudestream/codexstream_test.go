package claudestream

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func codexStream(events ...map[string]any) string {
	var lines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		lines = append(lines, string(b))
	}
	return strings.Join(lines, "\n")
}

func TestCodexDigesterSummarizesRealFormatFiltersHookTrustWarningAndDeduplicatesItems(t *testing.T) {
	text := codexStream(
		map[string]any{"type": "thread.started", "thread_id": "019d0000-0000-7000-8000-000000000001"},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":      "item_0",
				"type":    "error",
				"message": "`--dangerously-bypass-hook-trust` is enabled. Enabled hooks may run without review for this invocation.",
			},
		},
		map[string]any{"type": "turn.started"},
		map[string]any{
			"type": "item.started",
			"item": map[string]any{
				"id":      "item_1",
				"type":    "command_execution",
				"command": "/bin/zsh -lc 'cat idea-loop/skills/productivity/evidence/SKILL.md'",
				"status":  "in_progress",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":                "item_1",
				"type":              "command_execution",
				"command":           "/bin/zsh -lc 'cat idea-loop/skills/productivity/evidence/SKILL.md'",
				"aggregated_output": "# evidence",
				"exit_code":         0,
				"status":            "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":   "item_2",
				"type": "file_change",
				"changes": []map[string]any{
					{"path": "a.txt", "kind": "update"},
				},
				"status": "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":     "item_3",
				"type":   "mcp_tool_call",
				"server": "mobbin",
				"tool":   "search_screens",
				"status": "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":   "item_4",
				"type": "agent_message",
				"text": "all done\n",
			},
		},
		map[string]any{
			"type": "turn.completed",
			"usage": map[string]any{
				"input_tokens":             1000,
				"cached_input_tokens":      200,
				"cache_write_input_tokens": 50,
				"output_tokens":            80,
				"reasoning_output_tokens":  20,
			},
		},
	)

	g := NewCodexDigester()
	for _, line := range strings.Split(text, "\n") {
		g.Add(line)
	}
	d := g.Digest()

	if g.ThreadID() != "019d0000-0000-7000-8000-000000000001" {
		t.Errorf("ThreadID() = %q", g.ThreadID())
	}
	wantTools := map[string]int{
		"command_execution":           1,
		"file_change":                 1,
		"mcp__mobbin__search_screens": 1,
	}
	if !reflect.DeepEqual(d.Session.Tools, wantTools) {
		t.Errorf("session tools = %v, want %v", d.Session.Tools, wantTools)
	}
	if d.Session.MobbinCalls != 1 {
		t.Errorf("mobbinCalls = %d, want 1", d.Session.MobbinCalls)
	}
	wantResult := &Result{
		Text:    "all done\n",
		Cost:    nil,
		Turns:   ptr(1),
		IsError: false,
		Models:  []string{},
	}
	if !reflect.DeepEqual(d.Result, wantResult) {
		t.Errorf("result = %+v, want %+v", d.Result, wantResult)
	}
	if d.Result.HitUsageLimit() {
		t.Error("successful result must not be flagged as usage limit")
	}
}

func TestCodexDigesterSkipsBlankCutOffAndForeignLines(t *testing.T) {
	claudeLine := `{"type":"assistant","session_id":"s1","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{}}]}}`
	agyLine := `{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp"}}`
	if ev := ParseCodexEvent(claudeLine); ev != nil {
		t.Errorf("ParseCodexEvent(claude) = %+v, want nil", ev)
	}
	if ev := ParseCodexEvent(agyLine); ev != nil {
		t.Errorf("ParseCodexEvent(agy) = %+v, want nil", ev)
	}
	text := codexStream(
		map[string]any{"type": "thread.started", "thread_id": "t-1"},
		map[string]any{"type": "item.started", "item": map[string]any{"id": "i1", "type": "command_execution", "command": "ls"}},
	) + "\n\n" + `{"type":"item.completed","item":{"id":"i2`
	d := DigestCodexText(text)
	if want := map[string]int{"command_execution": 1}; !reflect.DeepEqual(d.Session.Tools, want) {
		t.Errorf("tools = %v, want %v", d.Session.Tools, want)
	}
	if d.Result != nil {
		t.Errorf("result = %+v, want nil", d.Result)
	}
}

func TestCodexDigesterFlagsUsageLimitOnlyOnNonTerminalFailure(t *testing.T) {
	cases := []struct {
		name      string
		events    []map[string]any
		stderr    string
		wantLimit bool
		wantErr   bool
	}{
		{
			name: "turn.failed with 429",
			events: []map[string]any{
				{"type": "thread.started", "thread_id": "t-1"},
				{"type": "turn.failed", "error": map[string]any{"message": "HTTP 429: rate limit exceeded"}},
			},
			wantLimit: true,
			wantErr:   true,
		},
		{
			name: "top-level error with usage limit",
			events: []map[string]any{
				{"type": "error", "message": "You have reached your usage limit"},
			},
			wantLimit: true,
			wantErr:   true,
		},
		{
			name: "error item with quota keyword and no turn.completed",
			events: []map[string]any{
				{"type": "item.completed", "item": map[string]any{"id": "e1", "type": "error", "message": "insufficient_quota: exceeded your current quota"}},
			},
			wantLimit: true,
			wantErr:   true,
		},
		{
			name: "stderr with rate limit and no turn.completed",
			events: []map[string]any{
				{"type": "thread.started", "thread_id": "t-1"},
			},
			stderr:    "Error: 429 Too Many Requests",
			wantLimit: true,
			wantErr:   true,
		},
		{
			name: "non-quota turn.failed is error but not usage limit",
			events: []map[string]any{
				{"type": "turn.failed", "error": map[string]any{"message": "invalid api key"}},
			},
			wantLimit: false,
			wantErr:   true,
		},
		{
			name: "normal turn.completed with warning on stderr is not usage limit",
			events: []map[string]any{
				{"type": "item.completed", "item": map[string]any{"id": "m1", "type": "agent_message", "text": "ok"}},
				{"type": "turn.completed", "usage": map[string]any{"input_tokens": 10, "output_tokens": 5}},
			},
			stderr:    "warning: something",
			wantLimit: false,
			wantErr:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := NewCodexDigester()
			for _, line := range strings.Split(codexStream(tc.events...), "\n") {
				g.Add(line)
			}
			if tc.stderr != "" {
				g.NoteStderr(tc.stderr)
			}
			d := g.Digest()
			if d.Result == nil {
				t.Fatalf("expected non-nil Result")
			}
			if d.Result.HitUsageLimit() != tc.wantLimit {
				t.Errorf("HitUsageLimit() = %v, want %v (result=%+v)", d.Result.HitUsageLimit(), tc.wantLimit, d.Result)
			}
			if d.Result.IsError != tc.wantErr {
				t.Errorf("IsError = %v, want %v", d.Result.IsError, tc.wantErr)
			}
		})
	}
}

func TestCodexEscalationDetectsSubagentsAndBrowserTools(t *testing.T) {
	agentEvents := []map[string]any{
		{"type": "item.started", "item": map[string]any{"id": "c1", "type": "collab_tool_call", "tool": "spawn_agent"}},
		{"type": "item.started", "item": map[string]any{"id": "c2", "type": "collab_tool_call"}},
	}
	for _, e := range agentEvents {
		got := EscalationOfCodexEvent(ParseCodexEvent(codexStream(e)))
		if got == nil || got.Kind != "agent" {
			t.Errorf("agent event %v: escalation = %+v, want kind=agent", e, got)
		}
	}

	browserEvents := []map[string]any{
		{"type": "item.started", "item": map[string]any{"id": "b1", "type": "command_execution", "command": "playwright-cli open https://example.com"}},
		{"type": "item.started", "item": map[string]any{"id": "b2", "type": "mcp_tool_call", "server": "playwright", "tool": "browser_navigate"}},
		{"type": "item.started", "item": map[string]any{"id": "b3", "type": "mcp_tool_call", "server": "claude-in-chrome", "tool": "tabs_context_mcp"}},
	}
	for _, e := range browserEvents {
		got := EscalationOfCodexEvent(ParseCodexEvent(codexStream(e)))
		if got == nil || got.Kind != "browser" {
			t.Errorf("browser event %v: escalation = %+v, want kind=browser", e, got)
		}
	}

	safe := codexStream(
		map[string]any{"type": "thread.started", "thread_id": "t-1"},
		map[string]any{"type": "item.started", "item": map[string]any{"id": "s1", "type": "command_execution", "command": "ls -la"}},
		map[string]any{"type": "item.started", "item": map[string]any{"id": "s2", "type": "file_change"}},
		map[string]any{"type": "item.started", "item": map[string]any{"id": "s3", "type": "mcp_tool_call", "server": "mobbin", "tool": "search_screens"}},
	)
	if got := DetectCodexEscalation(slices.Values(strings.Split(safe, "\n"))); got != nil {
		t.Errorf("safe stream escalation = %+v, want nil", got)
	}
}
