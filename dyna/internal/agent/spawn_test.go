//go:build unix

package agent_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

const fakeOrcaSpawn = `#!/bin/sh
[ "$FAKE_MODE" = warm ] && exit 0
printf '%s\n' "$@" > "$FAKE_DIR/args.txt"
spec=""
prev=""
for a in "$@"; do
  if [ "$prev" = "--spec-file" ]; then spec="$a"; fi
  prev="$a"
done
if [ -n "$spec" ] && [ -f "$spec" ]; then
  cp "$spec" "$FAKE_DIR/spec.md"
fi
case "$FAKE_MODE" in
  fail)
    echo "worker-start failed: bad agent" >&2
    exit 2
    ;;
  *)
    printf '{"ok":true,"result":{"dispatchId":"disp-42","sessionId":"sess-9"}}\n'
    ;;
esac
`

func runWithStdin(stdin string, args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := app.Run(args, app.IO{
		Stdin:     strings.NewReader(stdin),
		Stdout:    &out,
		Stderr:    &errb,
		Env:       home.OSEnv,
		LookupEnv: home.OSLookupEnv,
	})
	return code, out.String(), errb.String()
}

func setupSpawnTest(t *testing.T) (homeDir, binPath, logDir, repoRoot string) {
	t.Helper()
	homeDir = setupTierTestEnv(t)
	binDir := t.TempDir()
	logDir = t.TempDir()
	binPath = writeExec(t, binDir, "orca", fakeOrcaSpawn)
	t.Setenv("FAKE_DIR", logDir)
	t.Setenv("FAKE_MODE", "")
	repoRoot, _ = filepath.Abs(filepath.Join("..", "..", ".."))
	t.Setenv("IDEA_LOOP_PLUGIN_ROOT", filepath.Join(repoRoot, "idea-loop"))
	return homeDir, binPath, logDir, repoRoot
}

func TestSpawnPassesTierArgsAndInjectsContractAndRole(t *testing.T) {
	homeDir, binPath, logDir, repoRoot := setupSpawnTest(t)
	writeEnvJSON(t, homeDir, `{"tier.t2": "antigravity:gemini-helium-high"}`)
	specPath := writeFile(t, filepath.Join(t.TempDir(), "task.md"), "请实现工单 02。\n")

	code, stdout, stderr := run("agent", "spawn",
		"--tier", "t2",
		"--role", "implementer",
		"--spec-file", specPath,
		"--bin", binPath,
		"--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}

	var resp map[string]any
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("stdout not JSON %q: %v", stdout, err)
	}
	if resp["ok"] != true {
		t.Errorf("resp = %v", resp)
	}

	argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
	args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	if len(args) < 12 {
		t.Fatalf("unexpected args: %q", args)
	}
	wantPrefix := []string{
		"orchestration", "worker-start",
		"--environment", "local",
		"--worktree", "current",
		"--agent", "antigravity",
		"--model", "gemini-helium-high",
		"--spec-file",
	}
	for i, w := range wantPrefix {
		if args[i] != w {
			t.Errorf("args[%d] = %q, want %q (all=%q)", i, args[i], w, args)
		}
	}
	if args[len(args)-1] != "--json" {
		t.Errorf("last arg = %q, want --json", args[len(args)-1])
	}
	for _, a := range args {
		if a == "--effort" {
			t.Errorf("unexpected --effort when tier has no effort: %q", args)
		}
	}

	specBody, err := os.ReadFile(filepath.Join(logDir, "spec.md"))
	if err != nil {
		t.Fatalf("generated spec not captured: %v", err)
	}
	lines := strings.Split(string(specBody), "\n")
	wantContract := "先读 " + filepath.Join(repoRoot, "idea-loop", "runtime", "worker-contract.md")
	wantRole := "再读 " + filepath.Join(repoRoot, "idea-loop", "agents", "implementer.md") + " 并按其职责执行。"
	if lines[0] != wantContract {
		t.Errorf("line 0 = %q, want %q", lines[0], wantContract)
	}
	if len(lines) < 2 || lines[1] != wantRole {
		t.Errorf("line 1 = %q, want %q", lines[1], wantRole)
	}
	if !strings.Contains(string(specBody), "请实现工单 02。") {
		t.Errorf("spec body missing original task:\n%s", specBody)
	}
}

func TestSpawnForwardsEffortWithModelAndFindsSiblingPluginRole(t *testing.T) {
	homeDir, binPath, logDir, _ := setupSpawnTest(t)
	fakeMarketplace := t.TempDir()
	for _, dir := range []string{
		filepath.Join(fakeMarketplace, "idea-loop", "runtime"),
		filepath.Join(fakeMarketplace, "design-studio", ".claude-plugin"),
		filepath.Join(fakeMarketplace, "design-studio", "agents"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(fakeMarketplace, "idea-loop", "runtime", "worker-contract.md"), "# contract\n")
	writeFile(t, filepath.Join(fakeMarketplace, "design-studio", ".claude-plugin", "plugin.json"), `{"name":"design-studio"}`)
	wantRole := writeFile(t, filepath.Join(fakeMarketplace, "design-studio", "agents", "designer-master.md"), "# designer-master\n")
	t.Setenv("IDEA_LOOP_PLUGIN_ROOT", filepath.Join(fakeMarketplace, "idea-loop"))

	writeEnvJSON(t, homeDir, `{"tier.t4": "codex:gpt-5.4:high"}`)
	specPath := writeFile(t, filepath.Join(t.TempDir(), "judge.md"), "评审这一版界面。\n")

	code, _, stderr := run("agent", "spawn",
		"--tier", "t4",
		"--effort", "xhigh",
		"--role", "designer-master",
		"--worktree", "path:/tmp/wt",
		"--spec-file", specPath,
		"--bin", binPath)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}

	argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
	args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--worktree path:/tmp/wt",
		"--agent codex",
		"--model gpt-5.4",
		"--effort xhigh",
		"--json",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %q", want, joined)
		}
	}

	specBody, _ := os.ReadFile(filepath.Join(logDir, "spec.md"))
	if !strings.Contains(string(specBody), wantRole) {
		t.Errorf("spec missing design-studio role pointer %q:\n%s", wantRole, specBody)
	}
}

func TestSpawnOmitsEffortWhenModelIsEmptyAndReadsStdinSpec(t *testing.T) {
	_, binPath, logDir, _ := setupSpawnTest(t)

	code, _, stderr := runWithStdin("来自 stdin 的任务内容。\n",
		"agent", "spawn",
		"--provider", "claude",
		"--effort", "high",
		"--spec-file", "-",
		"--bin", binPath)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}

	argsRaw, _ := os.ReadFile(filepath.Join(logDir, "args.txt"))
	args := strings.Split(strings.TrimSpace(string(argsRaw)), "\n")
	for _, a := range args {
		if a == "--model" || a == "--effort" {
			t.Errorf("must not pass %s when model is empty: %q", a, args)
		}
	}
	specBody, _ := os.ReadFile(filepath.Join(logDir, "spec.md"))
	if !strings.Contains(string(specBody), "来自 stdin 的任务内容。") {
		t.Errorf("spec body missing stdin task:\n%s", specBody)
	}
}

func TestSpawnPropagatesOrcaFailure(t *testing.T) {
	_, binPath, _, _ := setupSpawnTest(t)
	t.Setenv("FAKE_MODE", "fail")
	specPath := writeFile(t, filepath.Join(t.TempDir(), "task.md"), "do work\n")

	code, _, stderr := run("agent", "spawn",
		"--provider", "codex",
		"--model", "gpt-5.4",
		"--spec-file", specPath,
		"--bin", binPath)
	if code != 2 {
		t.Errorf("exit = %d, want 2 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stderr, "bad agent") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestSpawnUnknownRoleSkipsRoleLineAndRequiresSpecFile(t *testing.T) {
	_, binPath, logDir, repoRoot := setupSpawnTest(t)

	if code, _, _ := run("agent", "spawn", "--provider", "codex", "--bin", binPath); code == 0 {
		t.Error("expected error when --spec-file is missing")
	}

	specPath := writeFile(t, filepath.Join(t.TempDir(), "task.md"), "ad-hoc task\n")
	code, _, stderr := run("agent", "spawn",
		"--provider", "codex",
		"--role", "nonexistent-role",
		"--spec-file", specPath,
		"--bin", binPath)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	specBody, _ := os.ReadFile(filepath.Join(logDir, "spec.md"))
	wantContract := "先读 " + filepath.Join(repoRoot, "idea-loop", "runtime", "worker-contract.md")
	if !strings.HasPrefix(string(specBody), wantContract+"\n\nad-hoc task") {
		t.Errorf("unexpected spec body for unknown role:\n%q", string(specBody))
	}
}
