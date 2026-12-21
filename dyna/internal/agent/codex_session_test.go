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
	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

const fakeCodexSession = `#!/bin/sh
[ "$FAKE_MODE" = warm ] && exit 0
printf '%s\n' "$@" > "$FAKE_DIR/args.txt"
env > "$FAKE_DIR/env.txt"
cat > "$FAKE_DIR/stdin.txt"
case "$FAKE_MODE" in
  agent)
    sleep 300 &
    echo $! > "$FAKE_DIR/helper.pid"
    echo '{"type":"thread.started","thread_id":"t-1"}'
    echo '{"type":"item.started","item":{"id":"c1","type":"collab_tool_call","tool":"spawn_agent"}}'
    sleep 300
    ;;
  browser_cmd)
    sleep 300 &
    echo $! > "$FAKE_DIR/helper.pid"
    echo '{"type":"thread.started","thread_id":"t-1"}'
    echo '{"type":"item.started","item":{"id":"b1","type":"command_execution","command":"playwright-cli open https://example.com"}}'
    sleep 300
    ;;
  browser_mcp)
    sleep 300 &
    echo $! > "$FAKE_DIR/helper.pid"
    echo '{"type":"thread.started","thread_id":"t-1"}'
    echo '{"type":"item.started","item":{"id":"b2","type":"mcp_tool_call","server":"playwright","tool":"browser_navigate"}}'
    sleep 300
    ;;
  hang)
    sleep 300 &
    echo $! > "$FAKE_DIR/helper.pid"
    echo '{"type":"thread.started","thread_id":"t-1"}'
    echo '{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls"}}'
    sleep 300
    ;;
  quota_failed)
    echo '{"type":"thread.started","thread_id":"t-1"}'
    echo '{"type":"turn.failed","error":{"message":"HTTP 429: rate limit exceeded"}}'
    exit 1
    ;;
  quota_stderr)
    echo "Error: You have reached your usage limit (429)" >&2
    exit 1
    ;;
  *)
    echo '{"type":"thread.started","thread_id":"t-1"}'
    echo '{"type":"item.completed","item":{"id":"w1","type":"error","message":"--dangerously-bypass-hook-trust is enabled. Enabled hooks may run without review for this invocation."}}'
    echo '{"type":"turn.started"}'
    echo '{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls","status":"in_progress"}}'
    echo '{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","exit_code":0,"status":"completed"}}'
    echo 'not json, cut-off line'
    echo '{"type":"item.completed","item":{"id":"m1","type":"agent_message","text":"codex done"}}'
    printf '%s' '{"type":"turn.completed","usage":{"input_tokens":100,"cached_input_tokens":20,"output_tokens":10}}'
    echo "codex warning" >&2
    ;;
esac
`

var (
	fakeCodexSessionOnce sync.Once
	fakeCodexSessionBin  string
)

func codexSessionFakeDir(t *testing.T) string {
	t.Helper()
	fakeCodexSessionOnce.Do(func() {
		dir, err := os.MkdirTemp("", "dyna-codex-session-fake-")
		if err != nil {
			t.Fatal(err)
		}
		fakeCodexSessionBin = dir
		path := filepath.Join(dir, "codex")
		if err := os.WriteFile(path, []byte(fakeCodexSession), 0o755); err != nil {
			t.Fatal(err)
		}
		warm := exec.Command(path)
		warm.Env = append(os.Environ(), "FAKE_MODE=warm")
		if err := warm.Run(); err != nil {
			t.Fatal(err)
		}
	})
	return fakeCodexSessionBin
}

func setupCodexSession(t *testing.T) env {
	t.Helper()
	bin, dir := codexSessionFakeDir(t), t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DIR", dir)
	t.Setenv("FAKE_MODE", "")
	return env{dir: dir, bin: bin}
}

func TestCodexSessionDigestsStreamPassesFlagsClosesStdinAndKeepsRawStream(t *testing.T) {
	e := setupCodexSession(t)
	cwd := t.TempDir()
	stream := filepath.Join(t.TempDir(), "s", "codex.stream.jsonl")
	code, stdout, stderr := run("agent", "codex", "session",
		"--prompt", "做这件事",
		"--cwd", cwd,
		"--skip-permissions",
		"--model", "gpt-5.4",
		"--stream", stream,
		"--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var s agent.ClaudeSummary
	if err := json.Unmarshal([]byte(stdout), &s); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, stdout)
	}
	if s.ExitCode != 0 || s.TimedOut || s.Escalation != nil || s.Stream != stream || s.Stderr != "codex warning" {
		t.Errorf("summary = %+v", s)
	}
	if s.Digest.Session.Tools["command_execution"] != 1 {
		t.Errorf("command_execution count = %d, want 1", s.Digest.Session.Tools["command_execution"])
	}
	if r := s.Digest.Result; r == nil || r.Text != "codex done" || r.Cost != nil || r.Turns == nil || *r.Turns != 1 || r.IsError || len(r.Models) != 1 || r.Models[0] != "gpt-5.4" {
		t.Errorf("result = %+v", s.Digest.Result)
	}
	raw, _ := os.ReadFile(stream)
	if !strings.Contains(string(raw), "not json, cut-off line") || !strings.Contains(string(raw), `"turn.completed"`) {
		t.Errorf("raw stream = %q", raw)
	}
	want := []string{
		"exec", "--json", "--ephemeral", "--dangerously-bypass-hook-trust", "--skip-git-repo-check",
		"-C", cwd, "--dangerously-bypass-approvals-and-sandbox", "-m", "gpt-5.4", "做这件事",
	}
	if got := strings.Split(strings.TrimSpace(e.read("args.txt")), "\n"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("codex args = %q, want %q", got, want)
	}
	if e.read("stdin.txt") != "" {
		t.Errorf("stdin was not closed empty: %q", e.read("stdin.txt"))
	}
}

func TestCodexSessionWithoutJSONPrintsFinalResponseAndSupportsCustomBin(t *testing.T) {
	e := setupCodexSession(t)
	customBin := filepath.Join(e.bin, "codex")
	t.Setenv("PATH", t.TempDir())
	code, stdout, stderr := run("agent", "codex", "session", "--prompt", "hi", "--bin", customBin)
	if code != 0 || strings.TrimSpace(stdout) != "codex done" {
		t.Errorf("exit %d, stdout %q: %s", code, stdout, stderr)
	}
}

func TestCodexSessionStopsImmediatelyOnSubagentAndBrowserEscalation(t *testing.T) {
	for _, tc := range []struct {
		mode     string
		wantKind string
		wantTool string
	}{
		{"agent", "agent", "spawn_agent"},
		{"browser_cmd", "browser", "command_execution: playwright-cli"},
		{"browser_mcp", "browser", "mcp__playwright__browser_navigate"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			e := setupCodexSession(t)
			t.Setenv("FAKE_MODE", tc.mode)
			start := time.Now()
			code, stdout, stderr := run("agent", "codex", "session", "--prompt", "x", "--stop-on-escalation", "--timeout", "30s", "--json")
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

func TestCodexSessionTimeoutKillsWholeProcessGroup(t *testing.T) {
	e := setupCodexSession(t)
	t.Setenv("FAKE_MODE", "hang")
	start := time.Now()
	code, stdout, stderr := run("agent", "codex", "session", "--prompt", "x", "--timeout", "2s", "--json")
	if code != agent.ExitTimeout {
		t.Fatalf("exit %d, want %d: %s", code, agent.ExitTimeout, stderr)
	}
	if took := time.Since(start); took > 15*time.Second {
		t.Errorf("took %s", took)
	}
	var s agent.ClaudeSummary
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

func TestRunCodexSessionDetectsUsageLimitFromTurnFailedAndStderr(t *testing.T) {
	for _, mode := range []string{"quota_failed", "quota_stderr"} {
		t.Run(mode, func(t *testing.T) {
			setupCodexSession(t)
			t.Setenv("FAKE_MODE", mode)
			sum, err := agent.RunCodexSession(agent.CodexSessionOptions{
				Prompt:  "x",
				Cwd:     t.TempDir(),
				Timeout: 10 * time.Second,
			})
			if err != nil {
				t.Fatalf("RunCodexSession error: %v", err)
			}
			if !sum.Digest.Result.HitUsageLimit() {
				t.Errorf("mode %s: HitUsageLimit() = false, result = %+v, stderr = %q", mode, sum.Digest.Result, sum.Stderr)
			}
		})
	}
}

func TestRunCodexSessionHandsLongPromptOverStdin(t *testing.T) {
	e := setupCodexSession(t)
	long := strings.Repeat("长", 40_000)
	sum, err := agent.RunCodexSession(agent.CodexSessionOptions{
		Prompt:  long,
		Cwd:     t.TempDir(),
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("RunCodexSession error: %v", err)
	}
	if sum.ExitCode != 0 {
		t.Fatalf("exit %d, stderr %q", sum.ExitCode, sum.Stderr)
	}
	args := strings.Split(strings.TrimSpace(e.read("args.txt")), "\n")
	if len(args) == 0 || args[len(args)-1] != "-" {
		t.Errorf("last arg = %q, want '-'", args)
	}
	if e.read("stdin.txt") != long {
		t.Errorf("stdin len = %d, want %d", len(e.read("stdin.txt")), len(long))
	}
}

func TestCodexSessionMissingBinaryReportsNextStep(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	code, _, stderr := run("agent", "codex", "session", "--prompt", "x")
	if code != 1 || !strings.Contains(stderr, "没找到 codex") || !strings.Contains(stderr, "下一条：") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func parseEnvDump(raw string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && k != "" {
			out[k] = v
		}
	}
	return out
}

func TestRunCodexSessionStripsForeignHostMarkers(t *testing.T) {
	foreign := []string{
		"ANTIGRAVITY_APP_DATA_DIR",
		"ANTIGRAVITY_AGENT",
		"ANTIGRAVITY_CONVERSATION_ID",
		"CLAUDECODE",
		"CLAUDE_CODE_ENTRYPOINT",
		"CLAUDE_CODE_SESSION_ID",
		"CLAUDE_PID",
	}

	pluginRoot := filepath.Join(t.TempDir(), "idea-loop")
	rtDir := filepath.Join(pluginRoot, "runtime")
	if err := os.MkdirAll(rtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtDir, "orca.md"), []byte("# orca\n\n标记：`ORCA_APP_VERSION`\n\n## 推送\n\n无\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtDir, "orca-antigravity.md"), []byte("# orca-antigravity\n\n标记：`ORCA_APP_VERSION` + `ANTIGRAVITY_APP_DATA_DIR`\n基于：orca\n\n## 推送\n\n无\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtDir, "orca-codex.md"), []byte("# orca-codex\n\n标记：`ORCA_APP_VERSION` + `CODEX_THREAD_ID`\n基于：orca\n\n## 推送\n\n无\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	assertStripped := func(t *testing.T, got map[string]string) {
		t.Helper()
		if got["ORCA_APP_VERSION"] != "1.2.3" {
			t.Fatalf("ORCA_APP_VERSION = %q, want 1.2.3", got["ORCA_APP_VERSION"])
		}
		for _, k := range foreign {
			if v, ok := got[k]; ok {
				t.Errorf("foreign host marker %s=%q leaked into codex child env", k, v)
			}
		}
		det, err := rt.Detect(func(k string) string {
			switch k {
			case "CODEX_THREAD_ID":
				return "thread-1"
			case "IDEA_LOOP_PLUGIN_ROOT":
				return pluginRoot
			case "IDEA_LOOP_RUNTIME":
				return ""
			default:
				return got[k]
			}
		}, t.TempDir())
		if err != nil {
			t.Fatalf("rt.Detect: %v", err)
		}
		if det.Name != "orca-codex" || len(det.Notes) != 0 {
			t.Fatalf("rt.Detect = (name=%q, notes=%v), want (orca-codex, nil)", det.Name, det.Notes)
		}
	}

	t.Run("inherits os.Environ when Env is nil", func(t *testing.T) {
		e := setupCodexSession(t)
		t.Setenv("ORCA_APP_VERSION", "1.2.3")
		t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "/tmp/agy")
		t.Setenv("ANTIGRAVITY_AGENT", "1")
		t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "conv-1")
		t.Setenv("CLAUDECODE", "1")
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
		t.Setenv("CLAUDE_CODE_SESSION_ID", "sess-1")
		t.Setenv("CLAUDE_PID", "99999")

		sum, err := agent.RunCodexSession(agent.CodexSessionOptions{
			Prompt:  "check env",
			Cwd:     t.TempDir(),
			Timeout: 10 * time.Second,
		})
		if err != nil {
			t.Fatalf("RunCodexSession error: %v", err)
		}
		if sum.ExitCode != 0 {
			t.Fatalf("exit %d, stderr %q", sum.ExitCode, sum.Stderr)
		}
		assertStripped(t, parseEnvDump(e.read("env.txt")))
	})

	t.Run("filters explicit Env without mutating caller slice", func(t *testing.T) {
		e := setupCodexSession(t)
		explicit := []string{
			"PATH=" + os.Getenv("PATH"),
			"FAKE_DIR=" + e.dir,
			"ORCA_APP_VERSION=1.2.3",
			"ANTIGRAVITY_APP_DATA_DIR=/tmp/agy",
			"ANTIGRAVITY_AGENT=1",
			"ANTIGRAVITY_CONVERSATION_ID=conv-1",
			"CLAUDECODE=1",
			"CLAUDE_CODE_ENTRYPOINT=cli",
			"CLAUDE_CODE_SESSION_ID=sess-1",
			"CLAUDE_PID=99999",
		}
		origLen := len(explicit)

		sum, err := agent.RunCodexSession(agent.CodexSessionOptions{
			Prompt:  "check explicit env",
			Cwd:     t.TempDir(),
			Env:     explicit,
			Timeout: 10 * time.Second,
		})
		if err != nil {
			t.Fatalf("RunCodexSession error: %v", err)
		}
		if sum.ExitCode != 0 {
			t.Fatalf("exit %d, stderr %q", sum.ExitCode, sum.Stderr)
		}
		if len(explicit) != origLen {
			t.Fatalf("caller env slice mutated: len %d -> %d", origLen, len(explicit))
		}
		assertStripped(t, parseEnvDump(e.read("env.txt")))
	})
}
