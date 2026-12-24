package hookio_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/hookio"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func TestParseSnakeCasePayloads(t *testing.T) {
	ev, ok := hookio.Parse(strings.NewReader(`{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_use_id":"u1","cwd":"/repo","tool_input":{"command":"git worktree remove x"}}`))
	if !ok {
		t.Fatal("expected ok")
	}
	if ev.Protocol != hookio.ProtocolSnake {
		t.Fatalf("got protocol %v, want ProtocolSnake", ev.Protocol)
	}
	if ev.EventName != "PreToolUse" || ev.ToolName != "Bash" || ev.ToolID != "u1" || ev.Cwd != "/repo" || ev.Command != "git worktree remove x" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if !ev.IsShellTool() {
		t.Fatal("Bash must be shell tool")
	}

	ev2, ok := hookio.Parse(strings.NewReader(`{"hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"/repo/GLOSSARY.md"}}`))
	if !ok || ev2.Protocol != hookio.ProtocolSnake || ev2.FilePath != "/repo/GLOSSARY.md" {
		t.Fatalf("unexpected post event: %+v ok=%v", ev2, ok)
	}

	ss, ok := hookio.Parse(strings.NewReader(`{"hook_event_name":"SessionStart","session_id":"019d-codex-thread","transcript_path":"/Users/u/.codex/sessions/2026/12/24/rollout-2026-12-24.jsonl","cwd":"/repo"}`))
	if !ok {
		t.Fatal("expected ok")
	}
	if ss.Protocol != hookio.ProtocolSnake {
		t.Fatalf("got protocol %v, want ProtocolSnake", ss.Protocol)
	}
	if ss.SessionID != "019d-codex-thread" || ss.TranscriptPath != "/Users/u/.codex/sessions/2026/12/24/rollout-2026-12-24.jsonl" {
		t.Fatalf("unexpected snake session fields: %+v", ss)
	}
}

func TestParseCamelCasePayloads(t *testing.T) {
	preJSON := `{"conversationId":"c1","hookEventName":"PreToolUse","cwd":"/ws","toolCall":{"id":"tc1","name":"run_command","args":{"CommandLine":"gh issue edit 1 --add-label status:todo"}}}`
	ev, ok := hookio.Parse(strings.NewReader(preJSON))
	if !ok {
		t.Fatal("expected ok")
	}
	if ev.Protocol != hookio.ProtocolCamel {
		t.Fatalf("got protocol %v, want ProtocolCamel", ev.Protocol)
	}
	if ev.EventName != "PreToolUse" || ev.ToolName != "run_command" || ev.ToolID != "tc1" || ev.Cwd != "/ws" || ev.Command != "gh issue edit 1 --add-label status:todo" {
		t.Fatalf("unexpected camel pre event: %+v", ev)
	}
	if !ev.IsShellTool() {
		t.Fatal("run_command must be shell tool")
	}

	postJSON := `{"conversationId":"c1","hookEventName":"PostToolUse","workspacePaths":["/ws2"],"toolCall":{"id":"tc2","name":"write_file","args":{"Path":"/ws2/docs/spec/a/a.md"}}}`
	ev2, ok := hookio.Parse(strings.NewReader(postJSON))
	if !ok || ev2.Protocol != hookio.ProtocolCamel || ev2.Cwd != "/ws2" || ev2.FilePath != "/ws2/docs/spec/a/a.md" {
		t.Fatalf("unexpected camel post event: %+v ok=%v", ev2, ok)
	}
	if ev2.IsShellTool() {
		t.Fatal("write_file must not be shell tool")
	}

	ss, ok := hookio.Parse(strings.NewReader(`{"conversationId":"conv-42","hookEventName":"SessionStart","transcriptPath":"/Users/u/.gemini/transcript.jsonl","workspacePaths":["/ws2"]}`))
	if !ok {
		t.Fatal("expected ok")
	}
	if ss.Protocol != hookio.ProtocolCamel {
		t.Fatalf("got protocol %v, want ProtocolCamel", ss.Protocol)
	}
	if ss.SessionID != "conv-42" || ss.TranscriptPath != "/Users/u/.gemini/transcript.jsonl" {
		t.Fatalf("unexpected camel session fields: %+v", ss)
	}
}

func TestParseCamelCaseMCPToolCall(t *testing.T) {
	cases := []struct {
		name       string
		json       string
		wantServer string
		wantTool   string
	}{
		{
			name:       "PascalCase",
			json:       `{"conversationId":"c1","hookEventName":"PreToolUse","cwd":"/ws","toolCall":{"id":"tc1","name":"call_mcp_tool","args":{"ServerName":"linear-mock_linear","ToolName":"save_issue"}}}`,
			wantServer: "linear-mock_linear",
			wantTool:   "save_issue",
		},
		{
			name:       "camelCase",
			json:       `{"conversationId":"c1","hookEventName":"PreToolUse","toolCall":{"id":"tc2","name":"call_mcp_tool","args":{"serverName":"linear","toolName":"save_comment"}}}`,
			wantServer: "linear",
			wantTool:   "save_comment",
		},
		{
			name:       "snake_case",
			json:       `{"conversationId":"c1","hookEventName":"PreToolUse","toolCall":{"id":"tc3","name":"call_mcp_tool","args":{"server_name":"Linear","tool_name":"get_issue"}}}`,
			wantServer: "Linear",
			wantTool:   "get_issue",
		},
		{
			name:       "missing args",
			json:       `{"conversationId":"c1","hookEventName":"PreToolUse","toolCall":{"id":"tc4","name":"call_mcp_tool","args":{}}}`,
			wantServer: "",
			wantTool:   "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev, ok := hookio.Parse(strings.NewReader(tc.json))
			if !ok {
				t.Fatal("expected ok")
			}
			if ev.Protocol != hookio.ProtocolCamel {
				t.Fatalf("got protocol %v, want ProtocolCamel", ev.Protocol)
			}
			if ev.ToolName != "call_mcp_tool" {
				t.Fatalf("got ToolName %q, want call_mcp_tool", ev.ToolName)
			}
			if ev.MCPServer != tc.wantServer || ev.MCPTool != tc.wantTool {
				t.Fatalf("got MCP (%q, %q), want (%q, %q)", ev.MCPServer, ev.MCPTool, tc.wantServer, tc.wantTool)
			}
			if ev.IsShellTool() {
				t.Fatal("call_mcp_tool must not be shell tool")
			}
		})
	}
}

func TestSnakeCaseOutputs(t *testing.T) {
	ev := hookio.Event{Protocol: hookio.ProtocolSnake}

	var out bytes.Buffer
	if err := ev.WriteSessionStart(&out, "hello\n"); err != nil || out.String() != "hello\n" {
		t.Fatalf("session start: out=%q err=%v", out.String(), err)
	}

	out.Reset()
	if err := ev.PreToolAllow(&out); err != nil || out.Len() != 0 {
		t.Fatalf("pre allow: out=%q err=%v", out.String(), err)
	}

	err := ev.PreToolDeny(&out, "blocked")
	var exit *nexterr.Exit
	if !errors.As(err, &exit) || exit.Code != 2 || exit.Msg != "blocked" {
		t.Fatalf("pre deny: got %v", err)
	}

	out.Reset()
	if err := ev.PostToolAllow(&out); err != nil || out.Len() != 0 {
		t.Fatalf("post allow: out=%q err=%v", out.String(), err)
	}

	err = ev.PostToolFeedback(&out, "lint failed")
	exit = nil
	if !errors.As(err, &exit) || exit.Code != 2 || exit.Msg != "lint failed" {
		t.Fatalf("post feedback: got %v", err)
	}
}

func TestCamelCaseOutputs(t *testing.T) {
	ev := hookio.Event{Protocol: hookio.ProtocolCamel}

	var out bytes.Buffer
	if err := ev.WriteSessionStart(&out, "injected text"); err != nil {
		t.Fatal(err)
	}
	var ss struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal(out.Bytes(), &ss); err != nil {
		t.Fatalf("invalid json %q: %v", out.String(), err)
	}
	if len(ss.InjectSteps) != 1 || ss.InjectSteps[0].SystemMessage.SystemMessage != "injected text" {
		t.Fatalf("unexpected session start json: %s", out.String())
	}

	out.Reset()
	if err := ev.WriteSessionStart(&out, "   \n"); err != nil || strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("empty session start: out=%q err=%v", out.String(), err)
	}

	out.Reset()
	if err := ev.PreToolAllow(&out); err != nil {
		t.Fatal(err)
	}
	var dec map[string]string
	if err := json.Unmarshal(out.Bytes(), &dec); err != nil || dec["decision"] != "allow" {
		t.Fatalf("pre allow json: %q err=%v", out.String(), err)
	}

	out.Reset()
	if err := ev.PreToolDeny(&out, "stop now"); err != nil {
		t.Fatalf("camel deny must return nil (exit 0), got %v", err)
	}
	dec = nil
	if err := json.Unmarshal(out.Bytes(), &dec); err != nil || dec["decision"] != "deny" || dec["reason"] != "stop now" {
		t.Fatalf("pre deny json: %q err=%v", out.String(), err)
	}

	out.Reset()
	if err := ev.PostToolAllow(&out); err != nil || strings.TrimSpace(out.String()) != "{}" {
		t.Fatalf("post allow json: %q err=%v", out.String(), err)
	}

	out.Reset()
	if err := ev.PostToolFeedback(&out, "fix lint"); err != nil {
		t.Fatalf("camel post feedback must return nil (exit 0), got %v", err)
	}
	dec = nil
	if err := json.Unmarshal(out.Bytes(), &dec); err != nil || dec["overwriteResult"] != "fix lint" {
		t.Fatalf("post feedback json: %q err=%v", out.String(), err)
	}
}
