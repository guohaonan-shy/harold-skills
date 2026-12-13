package app_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/env"
)

type envWorld struct {
	t    *testing.T
	home string
	cwd  string
}

func newEnvWorld(t *testing.T, withGit bool) envWorld {
	t.Helper()
	root := t.TempDir()
	h := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(h, "runtime"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Provide two runtime descriptions in home/runtime/
	writeFile(t, filepath.Join(h, "runtime", "orca.md"), "# orca\n\n标记：`ORCA_APP_VERSION`\n\n## 定时任务\n\n无\n")
	writeFile(t, filepath.Join(h, "runtime", "claude-desktop.md"), "# claude-desktop\n\n标记：没有\n\n## 定时任务\n\n无\n")
	if withGit {
		gitRun(t, h, "init", "-q", "-b", "main")
		gitRun(t, h, "config", "user.name", "Test")
		gitRun(t, h, "config", "user.email", "test@example.com")
		gitRun(t, h, "add", "-A")
		gitRun(t, h, "commit", "-q", "-m", "init")
	}
	cwd := filepath.Join(root, "work")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	return envWorld{t: t, home: h, cwd: cwd}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (w envWorld) run(extra map[string]string, args ...string) (stdout, stderr string, code int) {
	m := map[string]string{
		"IDEA_LOOP_HOME": w.home,
		"HOME":           filepath.Dir(w.home),
	}
	for k, v := range extra {
		m[k] = v
	}
	var out, errb bytes.Buffer
	code = app.Run(args, app.IO{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Env:    func(k string) string { return m[k] },
		Cwd:    w.cwd,
	})
	return out.String(), errb.String(), code
}

func TestEnvSetUnsetCommitsAndNoOp(t *testing.T) {
	w := newEnvWorld(t, true)

	// set dispatch.cap.triage 10
	out, errs, code := w.run(nil, "env", "set", "dispatch.cap.triage", "10")
	if code != 0 {
		t.Fatalf("set failed: code=%d out=%q err=%q", code, out, errs)
	}
	raw, err := os.ReadFile(filepath.Join(w.home, env.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"dispatch.cap.triage": 10`) {
		t.Fatalf("env.json missing expected entry: %s", string(raw))
	}
	msg := gitRun(t, w.home, "log", "-1", "--format=%s")
	if msg != "env: dispatch.cap.triage 6 → 10" {
		t.Fatalf("commit message = %q, want %q", msg, "env: dispatch.cap.triage 6 → 10")
	}
	headAfterSet := gitRun(t, w.home, "rev-parse", "HEAD")

	// set same value again -> 没有变化, exit 0, no new commit
	out, errs, code = w.run(nil, "env", "set", "dispatch.cap.triage", "10")
	if code != 0 || !strings.Contains(out, "没有变化") {
		t.Fatalf("same set: code=%d out=%q err=%q", code, out, errs)
	}
	if got := gitRun(t, w.home, "rev-parse", "HEAD"); got != headAfterSet {
		t.Fatalf("expected no new commit on same value")
	}

	// unset restores default and commits
	out, errs, code = w.run(nil, "env", "unset", "dispatch.cap.triage")
	if code != 0 {
		t.Fatalf("unset failed: code=%d out=%q err=%q", code, out, errs)
	}
	msg = gitRun(t, w.home, "log", "-1", "--format=%s")
	if msg != "env: dispatch.cap.triage 10 → 6" {
		t.Fatalf("unset commit message = %q, want %q", msg, "env: dispatch.cap.triage 10 → 6")
	}
	headAfterUnset := gitRun(t, w.home, "rev-parse", "HEAD")

	// unset an already-unset key -> 没有变化, exit 0, no new commit
	out, errs, code = w.run(nil, "env", "unset", "dispatch.cap.triage")
	if code != 0 || !strings.Contains(out, "没有变化") {
		t.Fatalf("unset unset-key: code=%d out=%q err=%q", code, out, errs)
	}
	if got := gitRun(t, w.home, "rev-parse", "HEAD"); got != headAfterUnset {
		t.Fatalf("expected no new commit on unset of unset key")
	}
}

func TestEnvSetInvalidValuesLeaveFileAndGitUntouched(t *testing.T) {
	w := newEnvWorld(t, true)
	// Seed a valid env.json first so we can check byte-for-byte immutability.
	_, errs, code := w.run(nil, "env", "set", "dispatch.cap.triage", "8")
	if code != 0 {
		t.Fatalf("seed set failed: %s", errs)
	}
	envPath := filepath.Join(w.home, env.FileName)
	beforeBytes, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeHead := gitRun(t, w.home, "rev-parse", "HEAD")

	cases := []struct {
		key       string
		val       string
		wantParts []string
	}{
		{"dispatch.cap.triage", "三个", []string{"正整数", "不设"}},
		{"dispatch.cap.triage", "0", []string{"正整数", "不设"}},
		{"dispatch.foo", "1", []string{"dispatch.cap.triage", "runtime"}},
		{"runtime", "nope", []string{"claude-desktop", "orca"}},
		{"dispatch.periods", "08:00–16:30 triage,in-design 2; 07:00–09:00 todo 1", []string{"08:00–16:30", "07:00–09:00", "重叠"}},
	}
	for _, tc := range cases {
		_, errs, code := w.run(nil, "env", "set", tc.key, tc.val)
		if code == 0 {
			t.Errorf("set %s %q: expected non-zero exit", tc.key, tc.val)
			continue
		}
		for _, want := range tc.wantParts {
			if !strings.Contains(errs, want) {
				t.Errorf("set %s %q: stderr %q missing %q", tc.key, tc.val, errs, want)
			}
		}
		afterBytes, err := os.ReadFile(envPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(beforeBytes, afterBytes) {
			t.Errorf("set %s %q: env.json changed!", tc.key, tc.val)
		}
		if got := gitRun(t, w.home, "rev-parse", "HEAD"); got != beforeHead {
			t.Errorf("set %s %q: unexpected new commit", tc.key, tc.val)
		}
	}
}

func TestEnvGetLayersInvalidEnvAndList(t *testing.T) {
	w := newEnvWorld(t, true)
	_, errs, code := w.run(nil, "env", "set", "runtime", "claude-desktop")
	if code != 0 {
		t.Fatalf("set runtime failed: %s", errs)
	}

	// Config layer
	out, errs, code := w.run(nil, "env", "get", "runtime")
	if code != 0 || !strings.Contains(out, "claude-desktop") || !strings.Contains(out, env.SourceConfig) {
		t.Fatalf("get runtime (config): code=%d out=%q err=%q", code, out, errs)
	}

	// Marker layer beats config
	out, errs, code = w.run(map[string]string{"ORCA_APP_VERSION": "1.4.277"}, "env", "get", "runtime")
	if code != 0 || !strings.Contains(out, "orca") || !strings.Contains(out, env.SourceMarker) {
		t.Fatalf("get runtime (marker): code=%d out=%q err=%q", code, out, errs)
	}

	// Env var layer beats marker
	out, errs, code = w.run(map[string]string{
		"ORCA_APP_VERSION":  "1.4.277",
		"IDEA_LOOP_RUNTIME": "claude-desktop",
	}, "env", "get", "runtime")
	if code != 0 || !strings.Contains(out, "claude-desktop") || !strings.Contains(out, env.SourceEnv) {
		t.Fatalf("get runtime (env): code=%d out=%q err=%q", code, out, errs)
	}

	// Invalid env var errors and names variable
	_, errs, code = w.run(map[string]string{"IDEA_LOOP_DISPATCH_CAP_TRIAGE": "abc"}, "env", "get", "dispatch.cap.triage")
	if code == 0 || !strings.Contains(errs, "IDEA_LOOP_DISPATCH_CAP_TRIAGE") {
		t.Fatalf("invalid env var: code=%d err=%q", code, errs)
	}

	// list shows every closed key with effective value, source, and default
	out, errs, code = w.run(map[string]string{"ORCA_APP_VERSION": "1.4.277"}, "env", "list")
	if code != 0 {
		t.Fatalf("list failed: code=%d err=%q", code, errs)
	}
	for _, k := range env.KeyNames() {
		if !strings.Contains(out, k) {
			t.Errorf("list output missing key %q:\n%s", k, out)
		}
	}
	if !strings.Contains(out, env.SourceMarker) || !strings.Contains(out, env.SourceDefault) {
		t.Errorf("list output missing sources:\n%s", out)
	}
}

func TestEnvSetWriteSucceedsButCommitFailsKeepsFile(t *testing.T) {
	// Home directory is not a git repo -> WriteFile succeeds, home.Commit fails.
	w := newEnvWorld(t, false)
	_, errs, code := w.run(nil, "env", "set", "dispatch.cap.triage", "10")
	if code == 0 {
		t.Fatal("expected non-zero exit when home is not a git repo")
	}
	if !strings.Contains(errs, "已写入，未提交：跑 `dyna home commit") {
		t.Fatalf("stderr should guide manual commit, got: %q", errs)
	}
	raw, err := os.ReadFile(filepath.Join(w.home, env.FileName))
	if err != nil {
		t.Fatalf("env.json should remain written: %v", err)
	}
	if !strings.Contains(string(raw), `"dispatch.cap.triage": 10`) {
		t.Fatalf("env.json should keep new value, got: %s", string(raw))
	}
}
