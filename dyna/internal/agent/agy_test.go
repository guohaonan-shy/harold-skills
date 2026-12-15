//go:build unix

package agent_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
)

const fakeAgy = `#!/bin/sh
[ "$FAKE_MODE" = warm ] && exit 0
printf '%s\n' "$@" > "$FAKE_DIR/args.txt"
cat > "$FAKE_DIR/stdin.txt"
case "$FAKE_MODE" in
  agent)
    sleep 300 &
    echo $! > "$FAKE_DIR/helper.pid"
    echo '{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp"}}'
    echo '{"event":"step_update","step_update":{"conversation_id":"c1","step_index":1,"state":"ACTIVE","step_type":"tool","tool_name":"invoke_subagent","tool_info":{"name":"invoke_subagent","parameters":{"TypeName":"explorer"}}}}'
    sleep 300
    ;;
  browser)
    sleep 300 &
    echo $! > "$FAKE_DIR/helper.pid"
    echo '{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp"}}'
    echo '{"event":"step_update","step_update":{"conversation_id":"c1","step_index":1,"state":"ACTIVE","step_type":"tool","tool_name":"open_browser_url","tool_info":{"name":"open_browser_url","parameters":{"Url":"https://example.com"}}}}'
    sleep 300
    ;;
  hang)
    sleep 300 &
    echo $! > "$FAKE_DIR/helper.pid"
    echo '{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp"}}'
    echo '{"event":"step_update","step_update":{"conversation_id":"c1","step_index":1,"state":"ACTIVE","step_type":"tool","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"/tmp/a"}}}}'
    sleep 300
    ;;
  quota_result)
    echo '{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp"}}'
    echo '{"event":"result","result":{"conversation_id":"c1","status":"ERROR","error":"HTTP 429 quota exceeded","duration_seconds":0.5,"num_turns":0}}'
    exit 1
    ;;
  quota_stderr)
    echo "Error: rate limit exceeded (429)" >&2
    exit 1
    ;;
  fail)
    echo "auth missing" >&2
    exit 2
    ;;
  noresult)
    echo '{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp"}}'
    ;;
  *)
    echo '{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp","model":"gemini-3-pro"}}'
    echo '{"event":"step_update","step_update":{"conversation_id":"c1","step_index":1,"state":"ACTIVE","step_type":"tool","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"/tmp/a"}}}}'
    echo '{"event":"step_update","step_update":{"conversation_id":"c1","step_index":1,"state":"DONE","step_type":"tool","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"/tmp/a"}}}}'
    echo 'not json, cut-off line'
    printf '%s' '{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"agy done","duration_seconds":1.25,"num_turns":2}}'
    echo "agy warning" >&2
    ;;
esac
`

var (
	fakeAgyOnce sync.Once
	fakeAgyBin  string
)

func agyFakeDir(t *testing.T) string {
	t.Helper()
	fakeAgyOnce.Do(func() {
		dir, err := os.MkdirTemp("", "dyna-agy-fake-")
		if err != nil {
			t.Fatal(err)
		}
		fakeAgyBin = dir
		path := filepath.Join(dir, "agy")
		if err := os.WriteFile(path, []byte(fakeAgy), 0o755); err != nil {
			t.Fatal(err)
		}
		warm := exec.Command(path)
		warm.Env = append(os.Environ(), "FAKE_MODE=warm")
		if err := warm.Run(); err != nil {
			t.Fatal(err)
		}
	})
	return fakeAgyBin
}

func setupAgy(t *testing.T) env {
	t.Helper()
	bin, dir := agyFakeDir(t), t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DIR", dir)
	t.Setenv("FAKE_MODE", "")
	return env{dir: dir, bin: bin}
}

func TestAgyRunDigestsStreamPassesFlagsClosesStdinAndKeepsRawStream(t *testing.T) {
	e := setupAgy(t)
	cwd := t.TempDir()
	stream := filepath.Join(t.TempDir(), "s", "agy.stream.jsonl")
	code, stdout, stderr := run("agent", "agy", "run",
		"--prompt", "做这件事",
		"--cwd", cwd,
		"--skip-permissions",
		"--model", "gemini-3-pro",
		"--stream", stream,
		"--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var s summary
	if err := json.Unmarshal([]byte(stdout), &s); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, stdout)
	}
	if s.ExitCode != 0 || s.TimedOut || s.Escalation != nil || s.Stream != stream || s.Stderr != "agy warning" {
		t.Errorf("summary = %+v", s)
	}
	if s.Digest.Session.Tools["read_file"] != 1 {
		t.Errorf("read_file count = %d, want 1", s.Digest.Session.Tools["read_file"])
	}
	if r := s.Digest.Result; r == nil || r.Text != "agy done" || r.Cost != nil || r.Turns == nil || *r.Turns != 2 || len(r.Models) != 1 || r.Models[0] != "gemini-3-pro" {
		t.Errorf("result = %+v", s.Digest.Result)
	}
	raw, _ := os.ReadFile(stream)
	if !strings.Contains(string(raw), "not json, cut-off line") || !strings.Contains(string(raw), `"response":"agy done"`) {
		t.Errorf("raw stream = %q", raw)
	}
	want := []string{"--output-format", "stream-json", "--dangerously-skip-permissions", "--model", "gemini-3-pro", "-p", "做这件事"}
	if got := strings.Split(strings.TrimSpace(e.read("args.txt")), "\n"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("agy args = %q, want %q", got, want)
	}
	if e.read("stdin.txt") != "" {
		t.Errorf("stdin was not closed empty: %q", e.read("stdin.txt"))
	}
}

func TestAgyRunWithoutJSONPrintsFinalResponseAndSupportsCustomBin(t *testing.T) {
	e := setupAgy(t)
	customBin := filepath.Join(e.bin, "agy")
	t.Setenv("PATH", t.TempDir()) // not on PATH; must use --bin
	code, stdout, stderr := run("agent", "agy", "run", "--prompt", "hi", "--bin", customBin)
	if code != 0 || strings.TrimSpace(stdout) != "agy done" {
		t.Errorf("exit %d, stdout %q: %s", code, stdout, stderr)
	}
}

func TestAgyRunStopsImmediatelyOnSubagentAndBrowserEscalation(t *testing.T) {
	for _, tc := range []struct {
		mode     string
		wantKind string
		wantTool string
	}{
		{"agent", "agent", "invoke_subagent"},
		{"browser", "browser", "open_browser_url"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			e := setupAgy(t)
			t.Setenv("FAKE_MODE", tc.mode)
			start := time.Now()
			code, stdout, stderr := run("agent", "agy", "run", "--prompt", "x", "--stop-on-escalation", "--timeout", "30s", "--json")
			if code != agent.ExitStopped {
				t.Fatalf("exit %d, want %d: %s", code, agent.ExitStopped, stderr)
			}
			if took := time.Since(start); took > 15*time.Second {
				t.Errorf("took %s, escalation did not stop promptly", took)
			}
			var s summary
			if err := json.Unmarshal([]byte(stdout), &s); err != nil {
				t.Fatalf("not JSON: %v\n%s", err, stdout)
			}
			if s.Escalation == nil || s.Escalation.Kind != tc.wantKind || s.Escalation.Tool != tc.wantTool {
				t.Errorf("escalation = %+v, want %s/%s", s.Escalation, tc.wantKind, tc.wantTool)
			}
			if !gone(e.pid(t, "helper.pid")) {
				t.Error("sleeping child survived escalation kill")
			}
		})
	}
}

func TestAgyRunTimeoutKillsWholeProcessGroup(t *testing.T) {
	e := setupAgy(t)
	t.Setenv("FAKE_MODE", "hang")
	start := time.Now()
	code, stdout, stderr := run("agent", "agy", "run", "--prompt", "x", "--timeout", "2s", "--json")
	if code != agent.ExitTimeout {
		t.Fatalf("exit %d, want %d: %s", code, agent.ExitTimeout, stderr)
	}
	if took := time.Since(start); took > 15*time.Second {
		t.Errorf("took %s", took)
	}
	var s summary
	if err := json.Unmarshal([]byte(stdout), &s); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, stdout)
	}
	if !s.TimedOut {
		t.Errorf("timedOut = false, want true")
	}
	if !gone(e.pid(t, "helper.pid")) {
		t.Error("sleeping child survived timeout kill")
	}
}

func TestRunAgyDetectsUsageLimitFromResultAndStderr(t *testing.T) {
	for _, mode := range []string{"quota_result", "quota_stderr"} {
		t.Run(mode, func(t *testing.T) {
			setupAgy(t)
			t.Setenv("FAKE_MODE", mode)
			sum, err := agent.RunAgy(agent.AgyRunOptions{
				Prompt:  "x",
				Cwd:     t.TempDir(),
				Timeout: 10 * time.Second,
			})
			if err != nil {
				t.Fatalf("RunAgy error: %v", err)
			}
			if !sum.Digest.Result.HitUsageLimit() {
				t.Errorf("mode %s: HitUsageLimit() = false, result = %+v, stderr = %q", mode, sum.Digest.Result, sum.Stderr)
			}
		})
	}
}

func TestRunAgyHandsLongPromptOverStdin(t *testing.T) {
	e := setupAgy(t)
	long := strings.Repeat("长", 40_000)
	sum, err := agent.RunAgy(agent.AgyRunOptions{
		Prompt:  long,
		Cwd:     t.TempDir(),
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("RunAgy error: %v", err)
	}
	if sum.ExitCode != 0 {
		t.Fatalf("exit %d, stderr %q", sum.ExitCode, sum.Stderr)
	}
	if e.read("stdin.txt") != long {
		t.Errorf("stdin len = %d, want %d", len(e.read("stdin.txt")), len(long))
	}
}

func TestAgyRunMissingBinaryReportsNextStep(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	code, _, stderr := run("agent", "agy", "run", "--prompt", "x")
	if code != 1 || !strings.Contains(stderr, "没找到 agy") || !strings.Contains(stderr, "下一条：") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}
