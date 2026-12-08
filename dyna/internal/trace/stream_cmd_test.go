package trace_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// The result event's per-model summary, and the three calls the plugin flags are about.
const (
	streamSummary = `{"type":"result","subtype":"success","session_id":"s9","is_error":false,"duration_ms":4200,"num_turns":1,"total_cost_usd":0.0123,"result":"hi","modelUsage":{"claude-opus-5-5":{"outputTokens":2900},"claude-haiku-5-5":{"outputTokens":100}}}`
	streamCalls   = `{"type":"assistant","session_id":"s9","parent_tool_use_id":null,"message":{"id":"m2","role":"assistant","model":"claude-opus-5-5","usage":{"input_tokens":1,"output_tokens":1},"content":[` +
		`{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"/p/idea-loop/skills/x/references/a.md"}},` +
		`{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"sed -n 1,5p idea-loop/skills/x/SKILL.md"}},` +
		`{"type":"tool_use","id":"t3","name":"Agent","input":{"subagent_type":"idea-loop:designer"}}]}}`
)

func readJSON(t *testing.T, args ...string) map[string]any {
	t.Helper()
	out, errs, code := dyna(append([]string{"trace", "read", "--json"}, args...)...)
	if code != 0 {
		t.Fatal(errs, code)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err, out)
	}
	return got
}

func TestReadGivesTheSummedOutputAndSaysWhereItCameFrom(t *testing.T) {
	got := readJSON(t, logFile(t, streamInit, streamReply, streamSummary))
	if got["tokens"].(map[string]any)["output"] != float64(3000) || got["output_tokens_from"] != "result" {
		t.Fatal(got["tokens"], got["output_tokens_from"])
	}
	if sub := got["subagents"].(map[string]any)["tokens"].(map[string]any); sub["output"] != nil {
		t.Fatal(sub)
	}
	cut := readJSON(t, logFile(t, streamInit, streamReply))
	if cut["tokens"].(map[string]any)["output"] != float64(13) || cut["output_tokens_from"] != "replies" {
		t.Fatal(cut["tokens"], cut["output_tokens_from"])
	}
	log := readJSON(t, logFile(t, opener, reply))
	if log["tokens"].(map[string]any)["output"] != float64(13) || log["output_tokens_from"] != "transcript" {
		t.Fatal(log["tokens"], log["output_tokens_from"])
	}
}

func TestReadPluginFlagsFillPluginFilesAndAgentsAndWithoutThemBothAreEmpty(t *testing.T) {
	file := logFile(t, streamInit, streamReply, streamCalls, streamSummary)
	with := readJSON(t, file, "--plugin-root", "/p/idea-loop", "--plugin-rel-dir", "idea-loop")
	files, agents := with["plugin_files"].(map[string]any), with["agents"].(map[string]any)
	if len(files) != 2 || files["skills/x/references/a.md"] != float64(1) || files["skills/x/SKILL.md"] != float64(1) || len(agents) != 1 || agents["idea-loop:designer"] != float64(1) {
		t.Fatal(files, agents)
	}
	without := readJSON(t, file)
	if f, a := without["plugin_files"].(map[string]any), without["agents"].(map[string]any); len(f) != 0 || len(a) != 0 {
		t.Fatal(f, a)
	}
	// Each flag alone works, and the other fields are the same either way.
	rootOnly := readJSON(t, file, "--plugin-root", "/p/idea-loop")
	if f := rootOnly["plugin_files"].(map[string]any); len(f) != 1 || f["skills/x/references/a.md"] != float64(1) {
		t.Fatal(f)
	}
	for _, m := range []map[string]any{with, without} {
		delete(m, "plugin_files")
		delete(m, "agents")
	}
	if !reflect.DeepEqual(with, without) {
		t.Fatalf("the other fields moved:\n%v\n%v", with, without)
	}
}

func TestReadRefusesAPluginRootThatIsNotAbsolute(t *testing.T) {
	_, errs, code := dyna("trace", "read", logFile(t, streamInit, streamReply), "--plugin-root", "idea-loop")
	if code == 0 || !strings.Contains(errs, "--plugin-root") {
		t.Fatal(code, errs)
	}
}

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
