package trace_test

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	streamInit   = `{"type":"system","subtype":"init","session_id":"s9","cwd":"/Users/h/orca/workspaces/harold-skills/611-x","claude_code_version":"2.1.0","model":"claude-opus-5-5"}`
	streamReply  = `{"type":"assistant","session_id":"s9","parent_tool_use_id":null,"message":{"id":"m1","role":"assistant","model":"claude-opus-5-5","usage":{"input_tokens":3,"cache_read_input_tokens":7,"cache_creation_input_tokens":11,"output_tokens":13},"content":[{"type":"text","text":"hi"}]}}`
	streamResult = `{"type":"result","subtype":"success","session_id":"s9","is_error":false,"duration_ms":4200,"num_turns":1,"total_cost_usd":0.0123,"result":"hi"}`
)

// The file is told by the shape of its records, not by its name or extension.
func TestReadRecognisesAStreamJSONFileByItsShapeAndGivesTheSameNamesAsASessionLog(t *testing.T) {
	out, errs, code := dyna("trace", "read", "--json", logFile(t, streamInit, streamReply, streamResult))
	if code != 0 {
		t.Fatal(errs, code)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err, out)
	}
	if got["session_id"] != "s9" || got["project"] != "harold-skills" || got["issue"] != float64(611) || got["turns"] != float64(1) ||
		got["cost_usd"] != 0.0123 || got["wall_ms"] != float64(4200) || got["human_messages"] != float64(0) || got["client_version"] != "2.1.0" {
		t.Fatal(out)
	}
	tokens := got["tokens"].(map[string]any)
	if tokens["input"] != float64(3) || tokens["cache_read"] != float64(7) || tokens["cache_write"] != float64(11) || tokens["output"] != float64(13) {
		t.Fatal(tokens)
	}
}

func TestReadRefusesAFileThatLooksLikeNeitherFormatAndSaysWhy(t *testing.T) {
	for name, lines := range map[string][]string{
		"plain JSON":                      {`{"hello":"world"}`},
		"text":                            {"not json at all"},
		"events with no session id":       {`{"type":"assistant","message":{"id":"m1"}}`, `{"type":"result","total_cost_usd":1}`},
		"a session id of the wrong shape": {`{"sessionid":"x","type":"user"}`},
	} {
		_, errs, code := dyna("trace", "read", logFile(t, lines...))
		if code == 0 || !strings.Contains(errs, "认不出") || !strings.Contains(errs, "sessionId") || !strings.Contains(errs, "stream-json") {
			t.Errorf("%s: code %d, stderr %q", name, code, errs)
		}
	}
}
