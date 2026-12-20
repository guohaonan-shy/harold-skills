package claudestream

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func agyStream(events ...map[string]any) string {
	var lines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		lines = append(lines, string(b))
	}
	return strings.Join(lines, "\n")
}

func agyToolStep(index int, state, toolName string, params map[string]any) map[string]any {
	if params == nil {
		params = map[string]any{}
	}
	return map[string]any{
		"event": "step_update",
		"step_update": map[string]any{
			"conversation_id": "conv-1",
			"step_index":      index,
			"state":           state,
			"step_type":       "tool",
			"tool_name":       toolName,
			"tool_info": map[string]any{
				"name":       toolName,
				"parameters": params,
			},
		},
	}
}

func TestAgyDigesterDeduplicatesToolStepsAndSummarizesResult(t *testing.T) {
	text := agyStream(
		map[string]any{
			"event":           "init",
			"conversation_id": "conv-1",
			"init": map[string]any{
				"cwd":   "/tmp/work",
				"model": "gemini-3-pro",
			},
		},
		agyToolStep(2, "ACTIVE", "read_file", map[string]any{"Path": "/tmp/work/a.md"}),
		agyToolStep(2, "DONE", "read_file", map[string]any{"Path": "/tmp/work/a.md"}),
		agyToolStep(3, "ACTIVE", "run_command", map[string]any{"CommandLine": "ls"}),
		agyToolStep(3, "DONE", "run_command", map[string]any{"CommandLine": "ls"}),
		map[string]any{
			"event": "result",
			"result": map[string]any{
				"conversation_id":  "conv-1",
				"status":           "SUCCESS",
				"response":         "all done\n",
				"duration_seconds": 4.5,
				"num_turns":        2,
				"usage": map[string]any{
					"input_tokens":  1000,
					"output_tokens": 50,
				},
			},
		},
	)

	d := DigestAgyText(text)
	if want := map[string]int{"read_file": 1, "run_command": 1}; !reflect.DeepEqual(d.Session.Tools, want) {
		t.Errorf("session tools = %v, want %v", d.Session.Tools, want)
	}
	want := &Result{
		Text:       "all done\n",
		Cost:       nil,
		Turns:      ptr(2),
		DurationMs: ptr(4500),
		IsError:    false,
		Models:     []string{"gemini-3-pro"},
	}
	if !reflect.DeepEqual(d.Result, want) {
		t.Errorf("result = %+v, want %+v", d.Result, want)
	}
	if d.Result.HitUsageLimit() {
		t.Error("successful result must not be flagged as usage limit")
	}
}

func TestAgyDigesterSkipsCutOffLineAndBlankLines(t *testing.T) {
	text := agyStream(agyToolStep(1, "ACTIVE", "view_file", nil)) + "\n\n" + `{"event":"step_update","step_update":{"step_index":2`
	d := DigestAgyText(text)
	if want := map[string]int{"view_file": 1}; !reflect.DeepEqual(d.Session.Tools, want) {
		t.Errorf("tools = %v, want %v", d.Session.Tools, want)
	}
	if d.Result != nil {
		t.Errorf("result = %+v, want nil", d.Result)
	}
}

func TestParseAgyEventIgnoresClaudeEvents(t *testing.T) {
	claudeLine := `{"type":"assistant","session_id":"s1","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{}}]}}`
	if ev := ParseAgyEvent(claudeLine); ev != nil {
		t.Errorf("ParseAgyEvent(%s) = %+v, want nil", claudeLine, ev)
	}
}

func TestAgyDigesterFlagsNonSuccessResultOrQuotaKeywordsAsUsageLimit(t *testing.T) {
	cases := []struct {
		name      string
		result    map[string]any
		stderr    string
		wantLimit bool
		wantErr   bool
	}{
		{
			name:      "non-success status",
			result:    map[string]any{"status": "ERROR", "error": "request failed"},
			wantLimit: true,
			wantErr:   true,
		},
		{
			name:      "rate limit in response",
			result:    map[string]any{"status": "FAILED", "response": "HTTP 429: quota exceeded"},
			wantLimit: true,
			wantErr:   true,
		},
		{
			name:      "usage limit keyword in stderr without result",
			result:    nil,
			stderr:    "Error: You have reached your rate limit (429)",
			wantLimit: true,
			wantErr:   true,
		},
		{
			name:      "quota keyword in stderr overrides success result when exit failed",
			result:    map[string]any{"status": "SUCCESS", "response": "You hit your usage limit"},
			wantLimit: true,
			wantErr:   true,
		},
		{
			name:      "ordinary warning in stderr with success result",
			result:    map[string]any{"status": "SUCCESS", "response": "ok"},
			stderr:    "warning: cache miss",
			wantLimit: false,
			wantErr:   false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := NewAgyDigester()
			if tc.result != nil {
				g.Add(agyStream(map[string]any{"event": "result", "result": tc.result}))
			}
			if tc.stderr != "" {
				g.NoteStderr(tc.stderr)
			}
			d := g.Digest()
			if d.Result == nil {
				t.Fatalf("expected non-nil Result")
			}
			if d.Result.HitUsageLimit() != tc.wantLimit {
				t.Errorf("HitUsageLimit() = %v, want %v", d.Result.HitUsageLimit(), tc.wantLimit)
			}
			if d.Result.IsError != tc.wantErr {
				t.Errorf("IsError = %v, want %v", d.Result.IsError, tc.wantErr)
			}
		})
	}
}

func TestAgyEscalationDetectsSubagentsAndBrowserTools(t *testing.T) {
	for _, tool := range []string{"invoke_subagent", "run_workflow"} {
		ev := ParseAgyEvent(agyStream(agyToolStep(1, "ACTIVE", tool, nil)))
		got := EscalationOfAgyEvent(ev)
		if want := (&Escalation{Kind: "agent", Tool: tool}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: escalation = %+v, want %+v", tool, got, want)
		}
	}
	for _, tool := range []string{
		"browser_click_element",
		"browser_subagent",
		"open_browser_url",
		"read_browser_page",
		"capture_browser_screenshot",
		"mcp__playwright__browser_navigate",
	} {
		ev := ParseAgyEvent(agyStream(agyToolStep(1, "ACTIVE", tool, nil)))
		got := EscalationOfAgyEvent(ev)
		if want := (&Escalation{Kind: "browser", Tool: tool}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: escalation = %+v, want %+v", tool, got, want)
		}
	}
	safe := agyStream(
		agyToolStep(1, "ACTIVE", "read_file", nil),
		agyToolStep(2, "ACTIVE", "view_file", nil),
		agyToolStep(3, "ACTIVE", "run_command", nil),
		agyToolStep(4, "ACTIVE", "read_url_content", nil),
		agyToolStep(5, "ACTIVE", "search_web", nil),
	)
	if got := DetectAgyEscalation(slices.Values(strings.Split(safe, "\n"))); got != nil {
		t.Errorf("safe stream escalation = %+v, want nil", got)
	}
}
