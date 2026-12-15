package trace_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
)

func dyna(args ...string) (stdout, stderr string, code int) {
	var out, errb bytes.Buffer
	// HOME points at an empty directory: nothing here may touch the real one.
	home := os.TempDir()
	code = app.Run(args, app.IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb, Env: func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}})
	return out.String(), errb.String(), code
}

func logFile(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s1.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const (
	opener = `{"type":"user","timestamp":"2026-01-01T00:00:00Z","sessionId":"s1","cwd":"/Users/h/orca/workspaces/harold-skills/610-x","version":"2.1.0","isSidechain":false,"message":{"role":"user","content":"go"}}`
	reply  = `{"type":"assistant","timestamp":"2026-01-01T00:00:05Z","sessionId":"s1","cwd":"/Users/h/orca/workspaces/harold-skills/610-x","version":"2.1.0","isSidechain":false,"message":{"id":"m1","role":"assistant","model":"claude-opus-5-5","usage":{"input_tokens":3,"cache_read_input_tokens":7,"cache_creation_input_tokens":11,"output_tokens":13},"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{}}]}}`
)

func TestReadPrintsOneJSONObjectWithTheContractsFieldNames(t *testing.T) {
	out, errs, code := dyna("trace", "read", "--json", logFile(t, opener, reply))
	if code != 0 {
		t.Fatal(errs, code)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err, out)
	}
	for _, k := range []string{"session_id", "project", "issue", "plugin_version", "model", "models", "client_version", "turns",
		"human_messages", "wall_ms", "agent_ms", "tokens", "context", "cost_usd", "unpriced_models", "subagents", "compactions",
		"tool_calls", "tool_errors", "tool_rejected"} {
		if _, ok := got[k]; !ok {
			t.Errorf("no %q in the output", k)
		}
	}
	if got["project"] != "harold-skills" || got["issue"] != float64(610) || got["turns"] != float64(1) || got["plugin_version"] != nil {
		t.Fatal(out)
	}
	tokens := got["tokens"].(map[string]any)
	if tokens["input"] != float64(3) || tokens["cache_read"] != float64(7) || tokens["cache_write"] != float64(11) || tokens["output"] != float64(13) {
		t.Fatal(tokens)
	}
	for _, k := range []string{"outcome", "intervention"} {
		if _, ok := got[k]; ok {
			t.Errorf("read does not carry %q", k)
		}
	}
}

func TestReadWithoutJSONPrintsAShortSummary(t *testing.T) {
	out, _, code := dyna("trace", "read", logFile(t, opener, reply))
	if code != 0 || !strings.Contains(out, "harold-skills") || !strings.Contains(out, "#610") || !strings.Contains(out, "1 轮") || strings.Contains(out, "{") {
		t.Fatal(out, code)
	}
}

func TestTheSummaryNamesTheSkillsReferencesDynaCallsAndDetours(t *testing.T) {
	loadedLog := `{"type":"user","timestamp":"2026-01-01T00:00:01Z","sessionId":"s1","isMeta":true,"message":{"role":"user","content":"Base directory for this skill: /h/.claude/plugins/cache/harold-skills/idea-loop/0.2.0-beta.15/skills/engineering/implement"}}`
	calls := `{"type":"assistant","timestamp":"2026-01-01T00:00:05Z","sessionId":"s1","message":{"id":"m1","role":"assistant","model":"claude-opus-5-5","usage":{"output_tokens":1},"content":[{"type":"tool_use","id":"t1","name":"Skill","input":{"skill":"idea-loop:implement"}},{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"git push"}},{"type":"tool_use","id":"t3","name":"Bash","input":{"command":"dyna issues set d todo 1"}}]}}`
	out, errs, code := dyna("trace", "read", logFile(t, opener, loadedLog, calls))
	if code != 0 {
		t.Fatal(errs)
	}
	for _, want := range []string{"idea-loop:implement 1", "git push 1", "issues set 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestReadRefusesWhatIsNotASessionLogAndAMissingFile(t *testing.T) {
	_, errs, code := dyna("trace", "read", logFile(t, `{"type":"result","total_cost_usd":1}`))
	if code != 1 || !strings.Contains(errs, "认不出") {
		t.Fatal(errs, code)
	}
	_, errs, code = dyna("trace", "read", filepath.Join(t.TempDir(), "none.jsonl"))
	if code != 1 || !strings.Contains(errs, "读不了") {
		t.Fatal(errs, code)
	}
	_, errs, code = dyna("trace", "read")
	if code != 1 || !strings.Contains(errs, "用法") {
		t.Fatal(errs, code)
	}
}

func TestTheHelpIsInChinese(t *testing.T) {
	out, _, code := dyna("trace", "--help")
	if code != 0 || !strings.Contains(out, "会话日志") || !strings.Contains(out, "read") {
		t.Fatal(out)
	}
	out, _, code = dyna("trace", "read", "--help")
	if code != 0 || !strings.Contains(out, "会话级指标") || !strings.Contains(out, "--json") {
		t.Fatal(out)
	}
}
