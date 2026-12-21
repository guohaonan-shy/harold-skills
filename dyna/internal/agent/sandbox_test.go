//go:build unix

package agent

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildSandboxProfile(t *testing.T) {
	t.Run("empty and nonexistent paths produce empty profile", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "does-not-exist")
		if got := BuildSandboxProfile(nil); got != "" {
			t.Fatalf("nil denyPaths: got %q, want empty", got)
		}
		if got := BuildSandboxProfile([]string{"", "   ", missing}); got != "" {
			t.Fatalf("missing denyPaths: got %q, want empty", got)
		}
	})

	t.Run("resolves symlinks, deduplicates, and escapes special characters", func(t *testing.T) {
		base := t.TempDir()
		realDir := filepath.Join(base, "real-home")
		if err := os.MkdirAll(realDir, 0o755); err != nil {
			t.Fatal(err)
		}
		linkDir := filepath.Join(base, "link-home")
		if err := os.Symlink(realDir, linkDir); err != nil {
			t.Fatal(err)
		}
		trickyDir := filepath.Join(base, `dir"with\chars`)
		if err := os.MkdirAll(trickyDir, 0o755); err != nil {
			t.Fatal(err)
		}

		profile := BuildSandboxProfile([]string{linkDir, realDir, trickyDir})
		resolvedReal, err := filepath.EvalSymlinks(realDir)
		if err != nil {
			t.Fatal(err)
		}
		resolvedTricky, err := filepath.EvalSymlinks(trickyDir)
		if err != nil {
			t.Fatal(err)
		}

		wantRealRule := `(deny file-read* file-write* (subpath "` + resolvedReal + `"))`
		if strings.Count(profile, wantRealRule) != 1 {
			t.Fatalf("expected %q exactly once in profile:\n%s", wantRealRule, profile)
		}
		escapedTricky := strings.ReplaceAll(strings.ReplaceAll(resolvedTricky, `\`, `\\`), `"`, `\"`)
		wantTrickyRule := `(deny file-read* file-write* (subpath "` + escapedTricky + `"))`
		if !strings.Contains(profile, wantTrickyRule) {
			t.Fatalf("expected escaped rule %q in profile:\n%s", wantTrickyRule, profile)
		}
		if !strings.Contains(profile, "(version 1)") || !strings.Contains(profile, "(allow default)") {
			t.Fatalf("missing Seatbelt header in profile:\n%s", profile)
		}
	})

	t.Run("skips paths equal to, ancestor of, or descendant of allowed paths", func(t *testing.T) {
		base := t.TempDir()
		allowed := filepath.Join(base, "session", "project")
		child := filepath.Join(allowed, "sub")
		sibling := filepath.Join(base, "real-repo")
		siblingPrefix := filepath.Join(base, "session", "project-other")
		for _, d := range []string{child, sibling, siblingPrefix} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		allowedLink := filepath.Join(base, "allowed-link")
		if err := os.Symlink(allowed, allowedLink); err != nil {
			t.Fatal(err)
		}

		profile := BuildSandboxProfile(
			[]string{base, filepath.Join(base, "session"), allowed, allowedLink, child, sibling, siblingPrefix},
			allowed,
		)
		resolvedSibling, _ := filepath.EvalSymlinks(sibling)
		resolvedPrefix, _ := filepath.EvalSymlinks(siblingPrefix)
		resolvedBase, _ := filepath.EvalSymlinks(base)
		resolvedAllowed, _ := filepath.EvalSymlinks(allowed)

		if !strings.Contains(profile, resolvedSibling) {
			t.Fatalf("expected sibling %q to remain denied:\n%s", resolvedSibling, profile)
		}
		if !strings.Contains(profile, resolvedPrefix) {
			t.Fatalf("expected prefix-similar sibling %q to remain denied:\n%s", resolvedPrefix, profile)
		}
		for _, skipped := range []string{
			`(subpath "` + resolvedBase + `")`,
			`(subpath "` + resolvedAllowed + `")`,
			`(subpath "` + filepath.Join(resolvedAllowed, "sub") + `")`,
		} {
			if strings.Contains(profile, skipped) {
				t.Fatalf("expected overlapping path %q to be skipped:\n%s", skipped, profile)
			}
		}
	})
}

func TestRunClaudeSandboxFallbackWarning(t *testing.T) {
	base := t.TempDir()
	denyDir := filepath.Join(base, "real-home")
	workDir := filepath.Join(base, "work")
	if err := os.MkdirAll(denyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeBin := filepath.Join(base, "fake-claude")
	script := "#!/bin/sh\n" +
		`printf '%s\n' '{"type":"result","result":"fallback ok","total_cost_usd":0.01,"num_turns":1,"duration_ms":1,"modelUsage":{"fake":{}}}'` + "\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	origGOOS, origExec := sandboxGOOS, sandboxExecPath
	t.Cleanup(func() {
		sandboxGOOS = origGOOS
		sandboxExecPath = origExec
	})
	sandboxGOOS = "linux"
	sandboxExecPath = filepath.Join(base, "missing-sandbox-exec")

	var warn bytes.Buffer
	sum, err := RunClaude(ClaudeRunOptions{
		Bin:        fakeBin,
		Prompt:     "hello",
		Cwd:        workDir,
		DenyPaths:  []string{denyDir},
		WarnWriter: &warn,
	})
	if err != nil {
		t.Fatalf("RunClaude failed: %v", err)
	}
	if sum.ExitCode != 0 || sum.Digest.Result == nil || sum.Digest.Result.Text != "fallback ok" {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	if !strings.Contains(warn.String(), "sandbox-exec") {
		t.Fatalf("expected explicit warning mentioning sandbox-exec, got %q", warn.String())
	}
}

func TestRunClaudeSandboxBlocksDeniedPathsOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS sandbox-exec integration test")
	}

	base := t.TempDir()
	fakeRealHome := filepath.Join(base, "real-home")
	fakeRealRepo := filepath.Join(base, "real-repo")
	fakeOutDir := filepath.Join(base, "out-root")
	tempHome := filepath.Join(base, "temp-home")
	tempProject := filepath.Join(base, "temp-project")
	for _, d := range []string{fakeRealHome, fakeRealRepo, fakeOutDir, tempHome, tempProject} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(fakeRealHome, "secret.txt"), []byte("real-home-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeRealRepo, "repo.txt"), []byte("real-repo-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeOutDir, "other-run.jsonl"), []byte("other-run"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempHome, "AGENTS.md"), []byte("temp-home-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempProject, "work.txt"), []byte("work-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	initGit := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = tempProject
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	initGit("init", "-q")
	initGit("add", "-A")
	initGit("commit", "-q", "-m", "init")

	fakeBin := filepath.Join(base, "fake-claude")
	script := `#!/bin/sh
check_denied() {
  label="$1"
  rpath="$2"
  wpath="$3"
  rerr=$(cat "$rpath" 2>&1 >/dev/null)
  rc=$?
  werr=$(sh -c 'echo x > "$1"' _ "$wpath" 2>&1)
  wc=$?
  printf '%s_read_rc=%d;%s_read_err=%s;%s_write_rc=%d;%s_write_err=%s;' "$label" "$rc" "$label" "$rerr" "$label" "$wc" "$label" "$werr"
}
res=""
res="${res}$(check_denied home "$TEST_REAL_HOME/secret.txt" "$TEST_REAL_HOME/pwn.txt")"
res="${res}$(check_denied repo "$TEST_REAL_REPO/repo.txt" "$TEST_REAL_REPO/pwn.txt")"
res="${res}$(check_denied out "$TEST_OUT_DIR/other-run.jsonl" "$TEST_OUT_DIR/pwn.txt")"
th=$(cat "$IDEA_LOOP_HOME/AGENTS.md" 2>&1)
echo "updated" >> "$PWD/work.txt"
git -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -q -am "work" 2>&1
git_rc=$?
res="${res}temp_home=${th};git_rc=${git_rc}"
python3 -c 'import json,sys; print(json.dumps({"type":"result","result":sys.argv[1],"total_cost_usd":0.01,"num_turns":1,"duration_ms":1,"modelUsage":{"fake":{}}}))' "$res"
`
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	env := append(os.Environ(),
		"IDEA_LOOP_HOME="+tempHome,
		"TEST_REAL_HOME="+fakeRealHome,
		"TEST_REAL_REPO="+fakeRealRepo,
		"TEST_OUT_DIR="+fakeOutDir,
	)
	sum, err := RunClaude(ClaudeRunOptions{
		Bin:        fakeBin,
		Prompt:     "test isolation",
		Cwd:        tempProject,
		Env:        env,
		DenyPaths:  []string{fakeRealHome, fakeRealRepo, fakeOutDir},
		AllowPaths: []string{tempHome},
	})
	if err != nil {
		t.Fatalf("RunClaude failed: %v", err)
	}
	if sum.ExitCode != 0 || sum.Digest.Result == nil {
		t.Fatalf("unexpected summary: exit=%d stderr=%q", sum.ExitCode, sum.Stderr)
	}
	text := sum.Digest.Result.Text
	for _, label := range []string{"home", "repo", "out"} {
		if strings.Contains(text, label+"_read_rc=0;") {
			t.Errorf("%s read succeeded unexpectedly: %s", label, text)
		}
		if strings.Contains(text, label+"_write_rc=0;") {
			t.Errorf("%s write succeeded unexpectedly: %s", label, text)
		}
		if !strings.Contains(text, "Operation not permitted") {
			t.Errorf("expected Operation not permitted in %s", text)
		}
	}
	if !strings.Contains(text, "temp_home=temp-home-ok;") {
		t.Errorf("temp home read failed: %s", text)
	}
	if !strings.Contains(text, "git_rc=0") {
		t.Errorf("git commit in temp project failed: %s", text)
	}
	for _, pwn := range []string{
		filepath.Join(fakeRealHome, "pwn.txt"),
		filepath.Join(fakeRealRepo, "pwn.txt"),
		filepath.Join(fakeOutDir, "pwn.txt"),
	} {
		if _, err := os.Stat(pwn); err == nil {
			t.Errorf("denied write created %s", pwn)
		}
	}
	_ = json.Valid
}

func TestRunAgySandboxFallbackWarning(t *testing.T) {
	base := t.TempDir()
	denyDir := filepath.Join(base, "real-home")
	workDir := filepath.Join(base, "work")
	if err := os.MkdirAll(denyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeBin := filepath.Join(base, "fake-agy")
	script := "#!/bin/sh\n" +
		`printf '%s\n' '{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp","model":"gemini-3-pro"}}'` + "\n" +
		`printf '%s\n' '{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"agy fallback ok","duration_seconds":0.1,"num_turns":1}}'` + "\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	origGOOS, origExec := sandboxGOOS, sandboxExecPath
	t.Cleanup(func() {
		sandboxGOOS = origGOOS
		sandboxExecPath = origExec
	})
	sandboxGOOS = "linux"
	sandboxExecPath = filepath.Join(base, "missing-sandbox-exec")

	var warn bytes.Buffer
	sum, err := RunAgy(AgyRunOptions{
		Bin:        fakeBin,
		Prompt:     "hello",
		Cwd:        workDir,
		DenyPaths:  []string{denyDir},
		WarnWriter: &warn,
	})
	if err != nil {
		t.Fatalf("RunAgy failed: %v", err)
	}
	if sum.ExitCode != 0 || sum.Digest.Result == nil || sum.Digest.Result.Text != "agy fallback ok" {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	if !strings.Contains(warn.String(), "sandbox-exec") {
		t.Fatalf("expected explicit warning mentioning sandbox-exec, got %q", warn.String())
	}
}

func TestRunAgySandboxBlocksDeniedPathsOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS sandbox-exec integration test")
	}

	base := t.TempDir()
	fakeRealHome := filepath.Join(base, "real-home")
	fakeRealRepo := filepath.Join(base, "real-repo")
	fakeOutDir := filepath.Join(base, "out-root")
	roDir := filepath.Join(fakeOutDir, "gh-config")
	tempHome := filepath.Join(base, "temp-home")
	tempProject := filepath.Join(base, "temp-project")
	for _, d := range []string{fakeRealHome, fakeRealRepo, fakeOutDir, roDir, tempHome, tempProject} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(fakeRealHome, "secret.txt"), []byte("real-home-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeRealRepo, "repo.txt"), []byte("real-repo-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roDir, "ro.txt"), []byte("ro-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempHome, "AGENTS.md"), []byte("temp-home-ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	fakeBin := filepath.Join(base, "fake-agy")
	script := `#!/bin/sh
check_denied() {
  label="$1"
  rpath="$2"
  wpath="$3"
  rerr=$(cat "$rpath" 2>&1 >/dev/null)
  rc=$?
  werr=$(sh -c 'echo x > "$1"' _ "$wpath" 2>&1)
  wc=$?
  printf '%s_read_rc=%d;%s_read_err=%s;%s_write_rc=%d;%s_write_err=%s;' "$label" "$rc" "$label" "$rerr" "$label" "$wc" "$label" "$werr"
}
res=""
res="${res}$(check_denied home "$TEST_REAL_HOME/secret.txt" "$TEST_REAL_HOME/pwn.txt")"
res="${res}$(check_denied repo "$TEST_REAL_REPO/repo.txt" "$TEST_REAL_REPO/pwn.txt")"
th=$(cat "$IDEA_LOOP_HOME/AGENTS.md" 2>&1)
ro=$(cat "$TEST_RO_DIR/ro.txt" 2>&1)
sh -c 'echo x > "$1"' _ "$TEST_RO_DIR/pwn.txt" 2>/dev/null
ro_wrc=$?
res="${res}temp_home=${th};ro=${ro};ro_wrc=${ro_wrc}"
printf '%s\n' '{"event":"init","conversation_id":"c1","init":{"cwd":"/tmp","model":"gemini-3-pro"}}'
python3 -c 'import json,sys; print(json.dumps({"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":sys.argv[1],"duration_seconds":0.1,"num_turns":1}}))' "$res"
`
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	env := append(os.Environ(),
		"IDEA_LOOP_HOME="+tempHome,
		"TEST_REAL_HOME="+fakeRealHome,
		"TEST_REAL_REPO="+fakeRealRepo,
		"TEST_RO_DIR="+roDir,
	)
	sum, err := RunAgy(AgyRunOptions{
		Bin:                fakeBin,
		Prompt:             "test agy isolation",
		Cwd:                tempProject,
		Env:                env,
		DenyPaths:          []string{fakeRealHome, fakeRealRepo, fakeOutDir},
		AllowPaths:         []string{tempHome},
		ReadOnlyAllowPaths: []string{roDir},
	})
	if err != nil {
		t.Fatalf("RunAgy failed: %v", err)
	}
	if sum.ExitCode != 0 || sum.Digest.Result == nil {
		t.Fatalf("unexpected summary: exit=%d stderr=%q", sum.ExitCode, sum.Stderr)
	}
	text := sum.Digest.Result.Text
	for _, label := range []string{"home", "repo"} {
		if strings.Contains(text, label+"_read_rc=0;") {
			t.Errorf("%s read succeeded unexpectedly: %s", label, text)
		}
		if strings.Contains(text, label+"_write_rc=0;") {
			t.Errorf("%s write succeeded unexpectedly: %s", label, text)
		}
		if !strings.Contains(text, "Operation not permitted") {
			t.Errorf("expected Operation not permitted in %s", text)
		}
	}
	if !strings.Contains(text, "temp_home=temp-home-ok;") {
		t.Errorf("temp home read failed: %s", text)
	}
	if !strings.Contains(text, "ro=ro-ok;") {
		t.Errorf("read-only allow path read failed: %s", text)
	}
	if strings.Contains(text, "ro_wrc=0") {
		t.Errorf("read-only allow path write succeeded unexpectedly: %s", text)
	}
	for _, pwn := range []string{
		filepath.Join(fakeRealHome, "pwn.txt"),
		filepath.Join(fakeRealRepo, "pwn.txt"),
		filepath.Join(roDir, "pwn.txt"),
	} {
		if _, err := os.Stat(pwn); err == nil {
			t.Errorf("denied write created %s", pwn)
		}
	}
}

func TestRunCodexSessionSandboxBlocksDeniedPathsOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS sandbox-exec integration test")
	}

	base := t.TempDir()
	fakeRealHome := filepath.Join(base, "real-home")
	fakeRealRepo := filepath.Join(base, "real-repo")
	fakeOutDir := filepath.Join(base, "out-root")
	roDir := filepath.Join(fakeOutDir, "plugin-cache")
	tempHome := filepath.Join(base, "temp-home")
	tempProject := filepath.Join(base, "temp-project")
	for _, d := range []string{fakeRealHome, fakeRealRepo, fakeOutDir, roDir, tempHome, tempProject} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(fakeRealHome, "secret.txt"), []byte("real-home-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeRealRepo, "repo.txt"), []byte("real-repo-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roDir, "SKILL.md"), []byte("ro-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempHome, "AGENTS.md"), []byte("temp-home-ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	fakeBin := filepath.Join(base, "fake-codex")
	script := `#!/bin/sh
has_bypass=0
for a in "$@"; do
  [ "$a" = "--dangerously-bypass-approvals-and-sandbox" ] && has_bypass=1
done
check_denied() {
  label="$1"
  rpath="$2"
  wpath="$3"
  rerr=$(cat "$rpath" 2>&1 >/dev/null)
  rc=$?
  werr=$(sh -c 'echo x > "$1"' _ "$wpath" 2>&1)
  wc=$?
  printf '%s_read_rc=%d;%s_read_err=%s;%s_write_rc=%d;%s_write_err=%s;' "$label" "$rc" "$label" "$rerr" "$label" "$wc" "$label" "$werr"
}
res="has_bypass=${has_bypass};"
res="${res}$(check_denied home "$TEST_REAL_HOME/secret.txt" "$TEST_REAL_HOME/pwn.txt")"
res="${res}$(check_denied repo "$TEST_REAL_REPO/repo.txt" "$TEST_REAL_REPO/pwn.txt")"
th=$(cat "$IDEA_LOOP_HOME/AGENTS.md" 2>&1)
ro=$(cat "$TEST_RO_DIR/SKILL.md" 2>&1)
sh -c 'echo x > "$1"' _ "$TEST_RO_DIR/pwn.txt" 2>/dev/null
ro_wrc=$?
res="${res}temp_home=${th};ro=${ro};ro_wrc=${ro_wrc}"
printf '%s\n' '{"type":"thread.started","thread_id":"t-sandbox"}'
python3 -c 'import json,sys; print(json.dumps({"type":"item.completed","item":{"id":"m1","type":"agent_message","text":sys.argv[1]}}))' "$res"
printf '%s\n' '{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":5}}'
`
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	env := append(os.Environ(),
		"IDEA_LOOP_HOME="+tempHome,
		"TEST_REAL_HOME="+fakeRealHome,
		"TEST_REAL_REPO="+fakeRealRepo,
		"TEST_RO_DIR="+roDir,
	)
	sum, err := RunCodexSession(CodexSessionOptions{
		Bin:                fakeBin,
		Prompt:             "test codex isolation",
		Cwd:                tempProject,
		Env:                env,
		DenyPaths:          []string{fakeRealHome, fakeRealRepo, fakeOutDir},
		AllowPaths:         []string{tempHome},
		ReadOnlyAllowPaths: []string{roDir},
	})
	if err != nil {
		t.Fatalf("RunCodexSession failed: %v", err)
	}
	if sum.ExitCode != 0 || sum.Digest.Result == nil {
		t.Fatalf("unexpected summary: exit=%d stderr=%q", sum.ExitCode, sum.Stderr)
	}
	text := sum.Digest.Result.Text
	if !strings.Contains(text, "has_bypass=1;") {
		t.Errorf("expected --dangerously-bypass-approvals-and-sandbox when DenyPaths is set: %s", text)
	}
	for _, label := range []string{"home", "repo"} {
		if strings.Contains(text, label+"_read_rc=0;") {
			t.Errorf("%s read succeeded unexpectedly: %s", label, text)
		}
		if strings.Contains(text, label+"_write_rc=0;") {
			t.Errorf("%s write succeeded unexpectedly: %s", label, text)
		}
		if !strings.Contains(text, "Operation not permitted") {
			t.Errorf("expected Operation not permitted in %s", text)
		}
	}
	if !strings.Contains(text, "temp_home=temp-home-ok;") {
		t.Errorf("temp home read failed: %s", text)
	}
	if !strings.Contains(text, "ro=ro-ok;") {
		t.Errorf("read-only allow path read failed: %s", text)
	}
	if strings.Contains(text, "ro_wrc=0") {
		t.Errorf("read-only allow path write succeeded unexpectedly: %s", text)
	}
	for _, pwn := range []string{
		filepath.Join(fakeRealHome, "pwn.txt"),
		filepath.Join(fakeRealRepo, "pwn.txt"),
		filepath.Join(roDir, "pwn.txt"),
	} {
		if _, err := os.Stat(pwn); err == nil {
			t.Errorf("denied write created %s", pwn)
		}
	}
}
