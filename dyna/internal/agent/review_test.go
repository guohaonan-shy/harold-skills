//go:build unix

package agent_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

// A fake headless text-output CLI (`claude -p --output-format text` / `agy -p --output-format text`).
const fakeTextCLI = `#!/bin/sh
[ "$FAKE_MODE" = warm ] && exit 0
printf '%s\n' "$@" > "$FAKE_DIR/args.txt"
cat > "$FAKE_DIR/stdin.txt"
case "$FAKE_MODE" in
  hang)
    sleep 300 &
    echo $! > "$FAKE_DIR/helper.pid"
    echo $$ > "$FAKE_DIR/leader.pid"
    echo "partial stderr progress" >&2
    echo "partial stdout answer"
    sleep 300
    ;;
  fail)
    echo "provider auth failed" >&2
    exit 4
    ;;
  silent)
    echo "stderr only" >&2
    exit 0
    ;;
  *)
    echo "progress on stderr" >&2
    echo "REVIEW RESULT FROM $FAKE_PROVIDER_TAG"
    ;;
esac
`

func writeExec(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	// Warm up the new script once so macOS first-run scanning does not eat a short test timeout.
	warm := exec.Command(p)
	warm.Env = append(os.Environ(), "FAKE_MODE=warm")
	if err := warm.Run(); err != nil {
		t.Fatal(err)
	}
	return p
}

func setupReviewFakes(t *testing.T, providers ...string) (binDir, logDir string) {
	t.Helper()
	binDir = t.TempDir()
	logDir = t.TempDir()
	for _, p := range providers {
		switch p {
		case "codex":
			writeExec(t, binDir, "codex", fakeCodex)
		case "claude":
			writeExec(t, binDir, "claude", strings.ReplaceAll(fakeTextCLI, "$FAKE_PROVIDER_TAG", "CLAUDE"))
		case "agy":
			writeExec(t, binDir, "agy", strings.ReplaceAll(fakeTextCLI, "$FAKE_PROVIDER_TAG", "ANTIGRAVITY"))
		}
	}
	// Restrict PATH so LookPath sees only the fakes + standard system utilities (/bin, /usr/bin) for /bin/sh & sleep.
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+"/bin"+string(os.PathListSeparator)+"/usr/bin")
	t.Setenv("FAKE_DIR", logDir)
	t.Setenv("FAKE_MODE", "")
	// Clear provider self-detection env vars so host session env never leaks into unit tests.
	for _, k := range []string{
		"ANTIGRAVITY_AGENT", "ANTIGRAVITY_CONVERSATION_ID",
		"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_PID",
		"CODEX_THREAD_ID", "CODEX_SANDBOX", "CODEX_CI",
	} {
		t.Setenv(k, "")
	}
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "idea-loop"))
	t.Setenv("IDEA_LOOP_PLUGIN_ROOT", root)
	return binDir, logDir
}

// ---- agent review prompt ----

func TestReviewPromptResolvesHomeAgentsMdAndFillsTemplate(t *testing.T) {
	setupReviewFakes(t)
	h := t.TempDir()
	homeAgents := filepath.Join(h, "AGENTS.md")
	writeFile(t, homeAgents, "# home rules\n")
	t.Setenv("IDEA_LOOP_HOME", h)

	out := filepath.Join(t.TempDir(), "spec-prompt.md")
	code, stdout, stderr := run("agent", "review", "prompt", "spec", out,
		"worktree=/w", "base=abc123", "spec=/s/a.md", "tickets=/s/tickets/", "wontfix=无")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if strings.TrimSpace(stdout) != out {
		t.Errorf("stdout = %q, want %q", stdout, out)
	}
	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), homeAgents) {
		t.Errorf("prompt did not resolve IDEA_LOOP_HOME/AGENTS.md (%s):\n%s", homeAgents, body)
	}
	if strings.Contains(string(body), "{{") {
		t.Errorf("unfilled placeholder left in prompt:\n%s", body)
	}
}

// ---- agent review run across providers ----

func TestReviewRunClaudeProviderPassesReadOnlyFlagsModelEffortAndSavesOut(t *testing.T) {
	_, logDir := setupReviewFakes(t, "claude")
	prompt := writeFile(t, filepath.Join(t.TempDir(), "p.md"), "请审查这段改动。")
	out := filepath.Join(t.TempDir(), "claude-out.md")
	cwd := t.TempDir()

	code, stdout, stderr := run("agent", "review", "run",
		"--provider", "claude", "--model", "opus", "--effort", "high",
		"--prompt-file", prompt, "--cwd", cwd, "--out", out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if strings.TrimSpace(stdout) != "REVIEW RESULT FROM CLAUDE" {
		t.Errorf("stdout = %q", stdout)
	}
	if b, _ := os.ReadFile(out); strings.TrimSpace(string(b)) != "REVIEW RESULT FROM CLAUDE" {
		t.Errorf("out file = %q", b)
	}
	if b, _ := os.ReadFile(out + ".log"); !strings.Contains(string(b), "progress on stderr") {
		t.Errorf("log file = %q", b)
	}
	argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
	args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	want := []string{"-p", "--output-format", "text", "--permission-mode", "plan", "--disallowedTools", "Edit,Write,NotebookEdit", "--model", "opus", "--effort", "high", "请审查这段改动。"}
	if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("args = %q, want %q", args, want)
	}
	if st, _ := os.ReadFile(filepath.Join(logDir, "stdin.txt")); len(st) != 0 {
		t.Errorf("stdin was not closed/empty: %q", st)
	}
}

func TestReviewRunAntigravityProviderPassesReadOnlyFlagsModelEffortAndSupportsAlias(t *testing.T) {
	_, logDir := setupReviewFakes(t, "agy")
	out := filepath.Join(t.TempDir(), "agy-out.md")
	cwd := t.TempDir()

	code, stdout, stderr := run("agent", "review", "run",
		"--provider", "antigravity", "--model", "gemini-4-neon", "--effort", "high",
		"--prompt", "-leading-dash prompt", "--cwd", cwd, "--out", out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if strings.TrimSpace(stdout) != "REVIEW RESULT FROM ANTIGRAVITY" {
		t.Errorf("stdout = %q", stdout)
	}
	argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
	args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	want := []string{"--output-format", "text", "--mode", "plan", "--sandbox", "--model", "gemini-4-neon", "--effort", "high", "-p=-leading-dash prompt"}
	if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("args = %q, want %q", args, want)
	}

	// Alias "agy" also resolves to antigravity.
	code, stdout, stderr = run("agent", "review", "run", "--provider", "agy", "--prompt", "hi", "--sandbox", "workspace-write")
	if code != 0 || strings.TrimSpace(stdout) != "REVIEW RESULT FROM ANTIGRAVITY" {
		t.Fatalf("alias agy failed: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	argsRaw, _ = os.ReadFile(filepath.Join(logDir, "args.txt"))
	args = strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	wantAlias := []string{"--output-format", "text", "--mode", "accept-edits", "-p", "hi"}
	if strings.Join(args, "\x00") != strings.Join(wantAlias, "\x00") {
		t.Errorf("workspace-write args = %q, want %q", args, wantAlias)
	}
}

func TestReviewRunCodexProviderAndLongPromptViaStdin(t *testing.T) {
	_, logDir := setupReviewFakes(t, "codex", "claude")
	out := filepath.Join(t.TempDir(), "codex-out.md")
	code, stdout, stderr := run("agent", "review", "run",
		"--provider", "codex", "--effort", "high", "--prompt", "check diff", "--out", out)
	if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
		t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Long prompt (> 100KB) goes over stdin for claude too.
	big := strings.Repeat("x", 100_500)
	bigFile := writeFile(t, filepath.Join(t.TempDir(), "big.md"), big)
	code, stdout, stderr = run("agent", "review", "run", "--provider", "claude", "--prompt-file", bigFile)
	if code != 0 || strings.TrimSpace(stdout) != "REVIEW RESULT FROM CLAUDE" {
		t.Fatalf("long prompt claude: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	gotStdin, _ := os.ReadFile(filepath.Join(logDir, "stdin.txt"))
	if len(gotStdin) != len(big) {
		t.Errorf("stdin length = %d, want %d", len(gotStdin), len(big))
	}
}

func TestReviewRunTimeoutKillsProviderAndChildProcesses(t *testing.T) {
	_, logDir := setupReviewFakes(t, "agy")
	t.Setenv("FAKE_MODE", "hang")
	out := filepath.Join(t.TempDir(), "hang.md")
	e := env{dir: logDir}

	start := time.Now()
	code, _, stderr := run("agent", "review", "run", "--provider", "antigravity", "--prompt", "go", "--timeout", "2s", "--out", out)
	if code != 124 {
		t.Fatalf("exit %d, want 124: %s", code, stderr)
	}
	if time.Since(start) > 15*time.Second {
		t.Errorf("timeout took too long: %s", time.Since(start))
	}
	if !strings.Contains(stderr, "超时") || !strings.Contains(stderr, out+".log") {
		t.Errorf("stderr lacks timeout/log details: %s", stderr)
	}
	if !gone(e.pid(t, "leader.pid")) {
		t.Error("fake agy leader is still running")
	}
	if !gone(e.pid(t, "helper.pid")) {
		t.Error("fake agy sleeping child is still running")
	}
}

func TestReviewRunFailureAndEmptyOutput(t *testing.T) {
	setupReviewFakes(t, "claude")
	t.Setenv("FAKE_MODE", "fail")
	code, _, stderr := run("agent", "review", "run", "--provider", "claude", "--prompt", "go")
	if code != 4 || !strings.Contains(stderr, "provider auth failed") {
		t.Errorf("fail mode: exit %d, stderr=%q", code, stderr)
	}

	t.Setenv("FAKE_MODE", "silent")
	code, _, stderr = run("agent", "review", "run", "--provider", "claude", "--prompt", "go")
	if code != 1 || !strings.Contains(stderr, "没有写出最终消息") {
		t.Errorf("silent mode: exit %d, stderr=%q", code, stderr)
	}
}

// ---- --exclude-provider & cross-family selection ----

func TestReviewRunExcludeProviderAutoSelectsCrossFamilyProvider(t *testing.T) {
	// All three providers available on PATH.
	setupReviewFakes(t, "codex", "claude", "agy")

	// Excluding codex picks claude.
	code, stdout, stderr := run("agent", "review", "run", "--exclude-provider", "codex", "--prompt", "go")
	if code != 0 || strings.TrimSpace(stdout) != "REVIEW RESULT FROM CLAUDE" {
		t.Fatalf("exclude codex: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Excluding codex,claude picks antigravity.
	code, stdout, stderr = run("agent", "review", "run", "--exclude-provider", "codex,claude", "--prompt", "go")
	if code != 0 || strings.TrimSpace(stdout) != "REVIEW RESULT FROM ANTIGRAVITY" {
		t.Fatalf("exclude codex,claude: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// --exclude-provider self in a codex session avoids codex and picks claude.
	t.Setenv("CODEX_THREAD_ID", "thread-123")
	code, stdout, stderr = run("agent", "review", "run", "--exclude-provider", "self", "--prompt", "go")
	if code != 0 || strings.TrimSpace(stdout) != "REVIEW RESULT FROM CLAUDE" {
		t.Fatalf("exclude self (codex): exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Explicit --provider conflicting with --exclude-provider is refused.
	code, _, stderr = run("agent", "review", "run", "--provider", "codex", "--exclude-provider", "self", "--prompt", "go")
	if code != 1 || !strings.Contains(stderr, "被排除的 provider") {
		t.Errorf("conflict with self: exit %d stderr=%q", code, stderr)
	}
}

func TestSelectReviewProviderUnitMatrix(t *testing.T) {
	only := func(have ...string) func(string) (string, error) {
		set := map[string]bool{}
		for _, h := range have {
			set[h] = true
		}
		return func(name string) (string, error) {
			if set[name] {
				return "/mock/bin/" + name, nil
			}
			return "", errors.New("not found")
		}
	}
	envOf := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	// Antigravity session with only agy + claude installed -> picks claude.
	p, bin, err := agent.SelectReviewProvider("", "self", "", envOf(map[string]string{"ANTIGRAVITY_AGENT": "1"}), only("agy", "claude"))
	if err != nil || p != "claude" || bin != "/mock/bin/claude" {
		t.Fatalf("agy self -> got (%q, %q, %v), want claude", p, bin, err)
	}

	// Claude session with only claude + agy installed -> picks antigravity.
	p, bin, err = agent.SelectReviewProvider("", "self", "", envOf(map[string]string{"CLAUDECODE": "1"}), only("claude", "agy"))
	if err != nil || p != "antigravity" || bin != "/mock/bin/agy" {
		t.Fatalf("claude self -> got (%q, %q, %v), want antigravity", p, bin, err)
	}

	// All excluded -> error.
	if _, _, err := agent.SelectReviewProvider("", "codex,claude,antigravity", "", envOf(nil), only("codex", "claude", "agy")); err == nil || !strings.Contains(err.Error(), "排除了") {
		t.Errorf("all excluded: %v", err)
	}

	// Unknown provider -> error.
	if _, _, err := agent.SelectReviewProvider("mystery", "", "", envOf(nil), only("codex")); err == nil || !strings.Contains(err.Error(), "不认识的 provider") {
		t.Errorf("unknown provider: %v", err)
	}
}

func TestReviewRunTierResolvesTripleAndAllowsFieldOverrides(t *testing.T) {
	_, logDir := setupReviewFakes(t, "codex", "claude", "agy")
	homeDir := t.TempDir()
	writeFile(t, filepath.Join(homeDir, "env.json"), `{"tier.t3":"codex:gpt-5.4:high","tier.t2":"antigravity:gemini-helium:high"}`+"\n")
	t.Setenv("IDEA_LOOP_HOME", homeDir)
	t.Setenv("CLAUDECODE", "1")

	code, stdout, stderr := run("agent", "review", "run", "--tier", "t3", "--exclude-provider", "self", "--prompt", "check diff")
	if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
		t.Fatalf("tier t3: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
	args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	if !containsPair(args, "-m", "gpt-5.4") || !containsPair(args, "-c", `model_reasoning_effort="high"`) {
		t.Errorf("codex args = %q, want -m gpt-5.4 and -c model_reasoning_effort=\"high\"", args)
	}

	code, stdout, stderr = run("agent", "review", "run", "--tier", "t3", "--exclude-provider", "self", "--effort", "medium", "--prompt", "check diff")
	if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
		t.Fatalf("tier t3 + --effort medium: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	argsRaw, _ = os.ReadFile(filepath.Join(logDir, "args.txt"))
	args = strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	if !containsPair(args, "-m", "gpt-5.4") || !containsPair(args, "-c", `model_reasoning_effort="medium"`) {
		t.Errorf("codex override args = %q, want -m gpt-5.4 and -c model_reasoning_effort=\"medium\"", args)
	}

	code, stdout, stderr = run("agent", "review", "run", "--tier", "t2", "--exclude-provider", "self", "--model", "gemini-helium-pro", "--prompt", "check diff")
	if code != 0 || strings.TrimSpace(stdout) != "REVIEW RESULT FROM ANTIGRAVITY" {
		t.Fatalf("tier t2 + --model: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	argsRaw, _ = os.ReadFile(filepath.Join(logDir, "args.txt"))
	args = strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	if !containsPair(args, "--model", "gemini-helium-pro") || !containsPair(args, "--effort", "high") {
		t.Errorf("agy override args = %q, want --model gemini-helium-pro and --effort high", args)
	}

	t.Setenv("CLAUDECODE", "")
	t.Setenv("CODEX_THREAD_ID", "thread-1")
	t.Setenv("IDEA_LOOP_TIER_T3", "claude:sonnet:low")
	code, stdout, stderr = run("agent", "review", "run", "--tier", "t3", "--exclude-provider", "self", "--prompt", "check diff")
	if code != 0 || strings.TrimSpace(stdout) != "REVIEW RESULT FROM CLAUDE" {
		t.Fatalf("env override tier t3: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	argsRaw, _ = os.ReadFile(filepath.Join(logDir, "args.txt"))
	args = strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	if !containsPair(args, "--model", "sonnet") || !containsPair(args, "--effort", "low") {
		t.Errorf("claude env override args = %q, want --model sonnet and --effort low", args)
	}
}

func containsPair(args []string, flag, val string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == val {
			return true
		}
	}
	return false
}

func TestReviewRunTierExcludedProviderFallsBackCrossFamily(t *testing.T) {
	_, logDir := setupReviewFakes(t, "codex", "claude", "agy")
	homeDir := t.TempDir()
	writeFile(t, filepath.Join(homeDir, "env.json"), `{"tier.t2":"antigravity:gemini-helium-high:high","tier.t3":"claude:opus:high"}`+"\n")
	t.Setenv("IDEA_LOOP_HOME", homeDir)

	t.Run("antigravity tier excluded by self falls back to codex without leaking model or effort", func(t *testing.T) {
		t.Setenv("ANTIGRAVITY_AGENT", "1")
		t.Setenv("CLAUDECODE", "")
		_ = os.Remove(filepath.Join(logDir, "args.txt"))
		code, stdout, stderr := run("agent", "review", "run", "--tier", "t2", "--exclude-provider", "self", "--prompt", "check diff")
		if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		for _, want := range []string{"tier.t2", "antigravity", "--exclude-provider=self", "codex"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr = %q, missing %q", stderr, want)
			}
		}
		argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
		args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
		if slices.Contains(args, "-m") || slices.Contains(args, "gemini-helium-high") {
			t.Errorf("excluded tier model leaked into fallback codex args: %q", args)
		}
		if slices.Contains(args, "-c") {
			t.Errorf("excluded tier effort leaked into fallback codex args: %q", args)
		}
	})

	t.Run("fallback drops tier model and effort while keeping explicit --effort", func(t *testing.T) {
		t.Setenv("ANTIGRAVITY_AGENT", "")
		t.Setenv("CLAUDECODE", "1")
		_ = os.Remove(filepath.Join(logDir, "args.txt"))
		code, stdout, stderr := run("agent", "review", "run", "--tier", "t3", "--exclude-provider", "self", "--effort", "medium", "--prompt", "check diff")
		if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		for _, want := range []string{"tier.t3", "claude", "--exclude-provider=self", "codex"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr = %q, missing %q", stderr, want)
			}
		}
		argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
		args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
		if slices.Contains(args, "-m") || slices.Contains(args, "opus") {
			t.Errorf("excluded tier model leaked into fallback codex args: %q", args)
		}
		if !containsPair(args, "-c", `model_reasoning_effort="medium"`) {
			t.Errorf("explicit --effort medium missing from codex args: %q", args)
		}
	})

	t.Run("explicit cross-provider override does not inherit tier model or effort", func(t *testing.T) {
		t.Setenv("ANTIGRAVITY_AGENT", "")
		t.Setenv("CLAUDECODE", "1")
		_ = os.Remove(filepath.Join(logDir, "args.txt"))
		code, stdout, stderr := run("agent", "review", "run", "--tier", "t2", "--provider", "codex", "--exclude-provider", "self", "--prompt", "check diff")
		if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		if strings.Contains(stderr, "已自动跨家族回退") {
			t.Errorf("explicit --provider should not print auto-fallback hint: %q", stderr)
		}
		argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
		args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
		if slices.Contains(args, "-m") || slices.Contains(args, "gemini-helium-high") || slices.Contains(args, "-c") {
			t.Errorf("tier model/effort polluted explicit codex override: %q", args)
		}
	})

	t.Run("explicit --provider alias matching tier provider still inherits tier model and effort", func(t *testing.T) {
		t.Setenv("ANTIGRAVITY_AGENT", "")
		t.Setenv("CLAUDECODE", "1")
		_ = os.Remove(filepath.Join(logDir, "args.txt"))
		code, stdout, stderr := run("agent", "review", "run", "--tier", "t2", "--provider", "agy", "--exclude-provider", "self", "--prompt", "check diff")
		if code != 0 || strings.TrimSpace(stdout) != "REVIEW RESULT FROM ANTIGRAVITY" {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
		args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
		if !containsPair(args, "--model", "gemini-helium-high") || !containsPair(args, "--effort", "high") {
			t.Errorf("alias agy args = %q, want --model gemini-helium-high and --effort high", args)
		}
	})

	t.Run("explicit --provider conflicting with --exclude-provider still exits 1", func(t *testing.T) {
		t.Setenv("ANTIGRAVITY_AGENT", "1")
		t.Setenv("CLAUDECODE", "")
		_ = os.Remove(filepath.Join(logDir, "args.txt"))
		code, _, stderr := run("agent", "review", "run", "--tier", "t2", "--provider", "antigravity", "--exclude-provider", "self", "--prompt", "check diff")
		if code != 1 || !strings.Contains(stderr, "被排除的 provider") {
			t.Fatalf("expected exit 1 conflict, got %d stderr=%q", code, stderr)
		}
		if _, err := os.Stat(filepath.Join(logDir, "args.txt")); !os.IsNotExist(err) {
			t.Errorf("external provider process should not have been invoked")
		}
	})

	t.Run("all providers excluded still exits 1", func(t *testing.T) {
		t.Setenv("ANTIGRAVITY_AGENT", "1")
		t.Setenv("CLAUDECODE", "")
		_ = os.Remove(filepath.Join(logDir, "args.txt"))
		code, _, stderr := run("agent", "review", "run", "--tier", "t2", "--exclude-provider", "codex,claude,antigravity", "--prompt", "check diff")
		if code != 1 || !strings.Contains(stderr, "排除了") {
			t.Fatalf("expected exit 1 all excluded, got %d stderr=%q", code, stderr)
		}
		if _, err := os.Stat(filepath.Join(logDir, "args.txt")); !os.IsNotExist(err) {
			t.Errorf("external provider process should not have been invoked")
		}
	})

	t.Run("unknown tier exits 1 without spawning process", func(t *testing.T) {
		_ = os.Remove(filepath.Join(logDir, "args.txt"))
		code, _, stderr := run("agent", "review", "run", "--tier", "t9", "--exclude-provider", "self", "--prompt", "check diff")
		if code != 1 || !strings.Contains(stderr, "t9") {
			t.Fatalf("unknown tier: exit %d stderr=%q", code, stderr)
		}
		if _, err := os.Stat(filepath.Join(logDir, "args.txt")); !os.IsNotExist(err) {
			t.Errorf("external provider process should not have been invoked on invalid tier")
		}
	})
}

func TestReviewRunEmptyTierFallsBackToAutoProviderSelectionAndKeepsExplicitEffort(t *testing.T) {
	_, logDir := setupReviewFakes(t, "codex", "claude", "agy")
	homeDir := t.TempDir()
	t.Setenv("IDEA_LOOP_HOME", homeDir)
	t.Setenv("CLAUDECODE", "1")

	code, stdout, stderr := run("agent", "review", "run", "--tier", "t3", "--exclude-provider", "self", "--effort", "high", "--prompt", "check diff")
	if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
		t.Fatalf("empty tier t3: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
	args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	if !containsPair(args, "-c", `model_reasoning_effort="high"`) {
		t.Errorf("codex args = %q, want -c model_reasoning_effort=\"high\"", args)
	}
}

func TestCodexEntrypointsStripForeignHostMarkers(t *testing.T) {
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
	writeFile(t, filepath.Join(rtDir, "orca.md"), "# orca\n\n标记：`ORCA_APP_VERSION`\n\n## 推送\n\n无\n")
	writeFile(t, filepath.Join(rtDir, "orca-antigravity.md"), "# orca-antigravity\n\n标记：`ORCA_APP_VERSION` + `ANTIGRAVITY_APP_DATA_DIR`\n基于：orca\n\n## 推送\n\n无\n")
	writeFile(t, filepath.Join(rtDir, "orca-codex.md"), "# orca-codex\n\n标记：`ORCA_APP_VERSION` + `CODEX_THREAD_ID`\n基于：orca\n\n## 推送\n\n无\n")

	setHostEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("ORCA_APP_VERSION", "1.2.3")
		t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "/tmp/agy")
		t.Setenv("ANTIGRAVITY_AGENT", "1")
		t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "conv-1")
		t.Setenv("CLAUDECODE", "1")
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "cli")
		t.Setenv("CLAUDE_CODE_SESSION_ID", "sess-1")
		t.Setenv("CLAUDE_PID", "99999")
	}

	assertSanitized := func(t *testing.T, logDir string) map[string]string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(logDir, "env.txt"))
		if err != nil {
			t.Fatalf("read env.txt: %v", err)
		}
		got := parseEnvDump(string(raw))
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
		return got
	}

	t.Run("review run --provider codex", func(t *testing.T) {
		_, logDir := setupReviewFakes(t, "codex")
		setHostEnv(t)
		code, stdout, stderr := run("agent", "review", "run", "--provider", "codex", "--prompt", "check diff")
		if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertSanitized(t, logDir)
	})

	t.Run("review run --tier resolving to codex", func(t *testing.T) {
		_, logDir := setupReviewFakes(t, "codex", "claude")
		homeDir := t.TempDir()
		writeFile(t, filepath.Join(homeDir, "env.json"), `{"tier.t3":"codex:gpt-5.4:high"}`+"\n")
		t.Setenv("IDEA_LOOP_HOME", homeDir)
		setHostEnv(t)
		t.Setenv("ANTIGRAVITY_AGENT", "")
		t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "")
		code, stdout, stderr := run("agent", "review", "run", "--tier", "t3", "--exclude-provider", "self", "--prompt", "check diff")
		if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertSanitized(t, logDir)
	})

	t.Run("codex run", func(t *testing.T) {
		_, logDir := setupReviewFakes(t, "codex")
		setHostEnv(t)
		code, stdout, stderr := run("agent", "codex", "run", "--prompt", "check diff")
		if code != 0 || strings.TrimSpace(stdout) != "FINAL ANSWER" {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertSanitized(t, logDir)
	})

	t.Run("RunCodex with nil Env", func(t *testing.T) {
		_, logDir := setupReviewFakes(t, "codex")
		setHostEnv(t)
		got, err := agent.RunCodex(agent.CodexRunOptions{
			Prompt:  "check env",
			Cwd:     t.TempDir(),
			Timeout: 10 * time.Second,
		})
		if err != nil || strings.TrimSpace(got) != "FINAL ANSWER" {
			t.Fatalf("RunCodex nil Env: got=%q err=%v", got, err)
		}
		assertSanitized(t, logDir)
	})

	t.Run("RunCodex with explicit Env does not mutate caller slice", func(t *testing.T) {
		_, logDir := setupReviewFakes(t, "codex")
		explicit := []string{
			"PATH=" + os.Getenv("PATH"),
			"FAKE_DIR=" + logDir,
			"CUSTOM_KEEP=yes",
			"ORCA_APP_VERSION=1.2.3",
			"ANTIGRAVITY_APP_DATA_DIR=/tmp/agy",
			"ANTIGRAVITY_AGENT=1",
			"ANTIGRAVITY_CONVERSATION_ID=conv-1",
			"CLAUDECODE=1",
			"CLAUDE_CODE_ENTRYPOINT=cli",
			"CLAUDE_CODE_SESSION_ID=sess-1",
			"CLAUDE_PID=99999",
		}
		snapshot := slices.Clone(explicit)
		got, err := agent.RunCodex(agent.CodexRunOptions{
			Prompt:  "check explicit env",
			Cwd:     t.TempDir(),
			Env:     explicit,
			Timeout: 10 * time.Second,
		})
		if err != nil || strings.TrimSpace(got) != "FINAL ANSWER" {
			t.Fatalf("RunCodex explicit Env: got=%q err=%v", got, err)
		}
		if !slices.Equal(explicit, snapshot) {
			t.Fatalf("caller env slice mutated: got %v, want %v", explicit, snapshot)
		}
		childEnv := assertSanitized(t, logDir)
		if childEnv["CUSTOM_KEEP"] != "yes" {
			t.Errorf("CUSTOM_KEEP = %q, want yes", childEnv["CUSTOM_KEEP"])
		}
	})

	t.Run("codex image", func(t *testing.T) {
		_, logDir := setupReviewFakes(t, "codex")
		setHostEnv(t)
		t.Setenv("FAKE_MODE", "image")
		t.Setenv("FAKE_SESSION", fakeSession)
		out := filepath.Join(t.TempDir(), "hero.png")
		t.Setenv("FAKE_IMAGE_OUT", out)
		code, stdout, stderr := run("agent", "codex", "image", "--prompt", "draw a cat", "--out", out)
		if code != 0 || !strings.Contains(stdout, out) {
			t.Fatalf("exit %d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertSanitized(t, logDir)
	})
}
