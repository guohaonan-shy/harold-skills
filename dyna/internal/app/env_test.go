package app_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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
		Stdin:     strings.NewReader(""),
		Stdout:    &out,
		Stderr:    &errb,
		Env:       func(k string) string { return m[k] },
		LookupEnv: func(k string) (string, bool) { v, ok := m[k]; return v, ok },
		Cwd:       w.cwd,
	})
	return out.String(), errb.String(), code
}

func TestEnvSetUnsetCommitsAndNoOp(t *testing.T) {
	w := newEnvWorld(t, true)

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

	out, errs, code = w.run(nil, "env", "set", "dispatch.cap.triage", "10")
	if code != 0 || !strings.Contains(out, "没有变化") {
		t.Fatalf("same set: code=%d out=%q err=%q", code, out, errs)
	}
	if got := gitRun(t, w.home, "rev-parse", "HEAD"); got != headAfterSet {
		t.Fatalf("expected no new commit on same value")
	}

	out, errs, code = w.run(nil, "env", "unset", "dispatch.cap.triage")
	if code != 0 {
		t.Fatalf("unset failed: code=%d out=%q err=%q", code, out, errs)
	}
	msg = gitRun(t, w.home, "log", "-1", "--format=%s")
	if msg != "env: dispatch.cap.triage 10 → 6" {
		t.Fatalf("unset commit message = %q, want %q", msg, "env: dispatch.cap.triage 10 → 6")
	}
	headAfterUnset := gitRun(t, w.home, "rev-parse", "HEAD")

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

	out, errs, code := w.run(nil, "env", "get", "runtime")
	if code != 0 || !strings.Contains(out, "claude-desktop") || !strings.Contains(out, env.SourceConfig) {
		t.Fatalf("get runtime (config): code=%d out=%q err=%q", code, out, errs)
	}

	out, errs, code = w.run(map[string]string{"ORCA_APP_VERSION": "1.4.277"}, "env", "get", "runtime")
	if code != 0 || !strings.Contains(out, "orca") || !strings.Contains(out, env.SourceMarker) {
		t.Fatalf("get runtime (marker): code=%d out=%q err=%q", code, out, errs)
	}

	out, errs, code = w.run(map[string]string{
		"ORCA_APP_VERSION":  "1.4.277",
		"IDEA_LOOP_RUNTIME": "claude-desktop",
	}, "env", "get", "runtime")
	if code != 0 || !strings.Contains(out, "claude-desktop") || !strings.Contains(out, env.SourceEnv) {
		t.Fatalf("get runtime (env): code=%d out=%q err=%q", code, out, errs)
	}

	_, errs, code = w.run(map[string]string{"IDEA_LOOP_DISPATCH_CAP_TRIAGE": "abc"}, "env", "get", "dispatch.cap.triage")
	if code == 0 || !strings.Contains(errs, "IDEA_LOOP_DISPATCH_CAP_TRIAGE") {
		t.Fatalf("invalid env var: code=%d err=%q", code, errs)
	}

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

func TestEnvImportEndToEnd(t *testing.T) {
	w := newEnvWorld(t, true)
	dispatchMD := `# 调度

| 时段 | 派什么 | 每轮最多新开 |
|---|---|---|
| 08:30–18:00 | triage, in-design | 2 |
| 22:00–07:00 | todo | 1 |

| 状态 | 同时开着最多 |
|---|---|
| triage | 3 |
| in-design | 5 |
| in-progress | 2 |
| in-review | 不设 |

不调度的项目：Foo, bar
`
	dispatchPath := filepath.Join(w.home, "DISPATCH.md")
	homeSelectedPath := filepath.Join(w.home, "runtime", "selected")
	userSelectedPath := filepath.Join(filepath.Dir(w.home), ".idea-loop", "runtime", "selected")
	writeFile(t, dispatchPath, dispatchMD)
	writeFile(t, homeSelectedPath, "claude-desktop\n")
	if err := os.MkdirAll(filepath.Dir(userSelectedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, userSelectedPath, "orca\n")
	gitRun(t, w.home, "add", "DISPATCH.md", "runtime/selected")
	gitRun(t, w.home, "commit", "-q", "-m", "add legacy files")
	headBefore := gitRun(t, w.home, "rev-parse", "HEAD")

	if _, errs, code := w.run(nil, "home", "dispatch", "--at=09:00"); code != 1 || !strings.Contains(errs, "dyna env import") {
		t.Fatalf("home dispatch before import: code=%d err=%q", code, errs)
	}
	if _, errs, code := w.run(nil, "runtime", "name"); code != 1 || !strings.Contains(errs, "dyna env import") {
		t.Fatalf("runtime name before import: code=%d err=%q", code, errs)
	}

	out, errs, code := w.run(nil, "env", "import")
	if code != 0 {
		t.Fatalf("env import failed: code=%d out=%q err=%q", code, out, errs)
	}

	for _, p := range []string{dispatchPath, homeSelectedPath, userSelectedPath} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("legacy file %s still exists (err=%v)", p, err)
		}
	}

	headAfter := gitRun(t, w.home, "rev-parse", "HEAD")
	if headAfter == headBefore {
		t.Fatal("expected a home commit from env import")
	}
	if parent := gitRun(t, w.home, "rev-parse", "HEAD~1"); parent != headBefore {
		t.Fatalf("expected exactly 1 commit, HEAD~1=%s want %s", parent, headBefore)
	}
	if st := gitRun(t, w.home, "status", "--porcelain"); st != "" {
		t.Fatalf("home working tree not clean after import:\n%s", st)
	}

	raw, err := os.ReadFile(filepath.Join(w.home, env.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"dispatch.cap.triage": 3`,
		`"dispatch.cap.in-design": 5`,
		`"dispatch.cap.in-progress": 2`,
		`"dispatch.cap.in-review": "不设"`,
		`"dispatch.periods": "08:30–18:00 triage,in-design 2; 22:00–07:00 todo 1"`,
		`"dispatch.skip": "Foo,bar"`,
		`"runtime": "claude-desktop"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("env.json missing %s:\n%s", want, string(raw))
		}
	}

	out, errs, code = w.run(nil, "home", "dispatch", "--at=09:00")
	if code != 0 {
		t.Fatalf("home dispatch after import: code=%d err=%q", code, errs)
	}
	var got struct {
		At       string   `json:"at"`
		Dispatch []string `json:"dispatch"`
		PerRound int      `json:"perRound"`
		Caps     struct {
			Triage     *int `json:"triage"`
			InDesign   *int `json:"in-design"`
			InProgress *int `json:"in-progress"`
			InReview   *int `json:"in-review"`
		} `json:"caps"`
		Skip []string `json:"skip"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.At != "09:00" || !reflect.DeepEqual(got.Dispatch, []string{"triage", "in-design"}) || got.PerRound != 2 ||
		*got.Caps.Triage != 3 || *got.Caps.InDesign != 5 || *got.Caps.InProgress != 2 || got.Caps.InReview != nil ||
		!reflect.DeepEqual(got.Skip, []string{"Foo", "bar"}) {
		t.Fatalf("unexpected dispatch output after import: %+v", got)
	}

	out, errs, code = w.run(nil, "runtime", "name")
	if code != 0 || strings.TrimSpace(out) != "claude-desktop" {
		t.Fatalf("runtime name after import: code=%d out=%q err=%q", code, out, errs)
	}
}

func TestEnvImportBoundaries(t *testing.T) {
	w := newEnvWorld(t, true)
	out, errs, code := w.run(nil, "env", "import")
	if code != 0 || !strings.Contains(out, "没有要迁移的") {
		t.Fatalf("no legacy files: code=%d out=%q err=%q", code, out, errs)
	}

	_, errs, code = w.run(nil, "env", "set", "dispatch.cap.triage", "10")
	if code != 0 {
		t.Fatalf("seed set: %s", errs)
	}
	_, errs, code = w.run(nil, "env", "set", "runtime", "orca")
	if code != 0 {
		t.Fatalf("seed runtime set: %s", errs)
	}
	envPath := filepath.Join(w.home, env.FileName)
	beforeEnv, _ := os.ReadFile(envPath)
	beforeHead := gitRun(t, w.home, "rev-parse", "HEAD")

	dispatchPath := filepath.Join(w.home, "DISPATCH.md")
	selectedPath := filepath.Join(w.home, "runtime", "selected")
	writeFile(t, dispatchPath, "| 状态 | 同时开着最多 |\n|---|---|\n| triage | 3 |\n")
	writeFile(t, selectedPath, "claude-desktop\n")

	_, errs, code = w.run(nil, "env", "import")
	if code == 0 {
		t.Fatal("expected conflict error")
	}
	for _, want := range []string{"dispatch.cap.triage", "10", "3", "runtime", "orca", "claude-desktop"} {
		if !strings.Contains(errs, want) {
			t.Errorf("conflict stderr missing %q:\n%s", want, errs)
		}
	}
	afterEnv, _ := os.ReadFile(envPath)
	if !bytes.Equal(beforeEnv, afterEnv) {
		t.Fatal("env.json changed on conflict")
	}
	if _, err := os.Stat(dispatchPath); err != nil {
		t.Fatal("DISPATCH.md should remain on conflict")
	}
	if _, err := os.Stat(selectedPath); err != nil {
		t.Fatal("selected should remain on conflict")
	}
	if got := gitRun(t, w.home, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatal("unexpected commit on conflict")
	}

	w2 := newEnvWorld(t, true)
	badDispatchPath := filepath.Join(w2.home, "DISPATCH.md")
	writeFile(t, badDispatchPath, "| 时段 | 派什么 | 每轮最多新开 |\n|---|---|---|\n| 08:00–16:30 | triage, in-design | 2 |\n| 07:00–09:00 | todo | 1 |\n")
	_, errs, code = w2.run(nil, "env", "import")
	if code == 0 || !strings.Contains(errs, "重叠") {
		t.Fatalf("overlap import: code=%d err=%q", code, errs)
	}
	if _, err := os.Stat(badDispatchPath); err != nil {
		t.Fatal("DISPATCH.md should remain on overlap error")
	}
	if _, err := os.Stat(filepath.Join(w2.home, env.FileName)); !os.IsNotExist(err) {
		t.Fatal("env.json should not be created on overlap error")
	}

	writeFile(t, badDispatchPath, "| 时段 | 派什么 | 每轮最多新开 |\n|---|---|---|\n| 08:00–16:30 | done | 2 |\n")
	_, errs, code = w2.run(nil, "env", "import")
	if code == 0 || !strings.Contains(errs, "DISPATCH.md") {
		t.Fatalf("bad format import: code=%d err=%q", code, errs)
	}
	if _, err := os.Stat(badDispatchPath); err != nil {
		t.Fatal("DISPATCH.md should remain on format error")
	}
}

func TestEnvWiredReadersAndOverrides(t *testing.T) {
	w := newEnvWorld(t, true)

	if _, errs, code := w.run(nil, "env", "set", "dispatch.cap.triage", "10"); code != 0 {
		t.Fatalf("set triage cap: %s", errs)
	}
	out, errs, code := w.run(nil, "home", "dispatch", "--at=10:00")
	if code != 0 {
		t.Fatalf("home dispatch: code=%d err=%q", code, errs)
	}
	if !strings.Contains(out, `"triage": 10`) {
		t.Fatalf("home dispatch did not reflect set cap:\n%s", out)
	}

	_, errs, code = w.run(map[string]string{"IDEA_LOOP_DISPATCH_CAP_TRIAGE": "abc"}, "home", "dispatch", "--at=10:00")
	if code != 1 || !strings.Contains(errs, "IDEA_LOOP_DISPATCH_CAP_TRIAGE") {
		t.Fatalf("bad env var on home dispatch: code=%d err=%q", code, errs)
	}

	if _, errs, code := w.run(nil, "env", "set", "runtime", "claude-desktop"); code != 0 {
		t.Fatalf("set runtime: %s", errs)
	}
	if out, errs, code := w.run(nil, "runtime", "name"); code != 0 || strings.TrimSpace(out) != "claude-desktop" {
		t.Fatalf("runtime name (config): code=%d out=%q err=%q", code, out, errs)
	}
	if out, errs, code := w.run(map[string]string{"ORCA_APP_VERSION": "1.4.277"}, "runtime", "name"); code != 0 || strings.TrimSpace(out) != "orca" {
		t.Fatalf("runtime name (marker): code=%d out=%q err=%q", code, out, errs)
	}
	if out, errs, code := w.run(map[string]string{"ORCA_APP_VERSION": "1.4.277", "IDEA_LOOP_RUNTIME": "claude-desktop"}, "runtime", "name"); code != 0 || strings.TrimSpace(out) != "claude-desktop" {
		t.Fatalf("runtime name (env): code=%d out=%q err=%q", code, out, errs)
	}
	if out, errs, code := w.run(map[string]string{"IDEA_LOOP_RUNTIME": " orca "}, "runtime", "name"); code != 0 || strings.TrimSpace(out) != "orca" {
		t.Fatalf("runtime name (trimmed env): code=%d out=%q err=%q", code, out, errs)
	}
	if out, errs, code := w.run(map[string]string{"IDEA_LOOP_RUNTIME": " orca "}, "env", "get", "runtime"); code != 0 || !strings.Contains(out, "orca") || !strings.Contains(out, env.SourceEnv) {
		t.Fatalf("env get runtime (trimmed env): code=%d out=%q err=%q", code, out, errs)
	}
}

func TestEnvEmptyEnvVarDistinguishesUnsetFromEmpty(t *testing.T) {
	w := newEnvWorld(t, true)
	for _, args := range [][]string{
		{"env", "set", "dispatch.skip", "Foo,bar"},
		{"env", "set", "dispatch.cap.triage", "10"},
		{"env", "set", "runtime", "claude-desktop"},
	} {
		if _, errs, code := w.run(nil, args...); code != 0 {
			t.Fatalf("%v failed: %s", args, errs)
		}
	}

	out, errs, code := w.run(map[string]string{"IDEA_LOOP_DISPATCH_SKIP": ""}, "env", "get", "dispatch.skip", "--json")
	if code != 0 {
		t.Fatalf("env get dispatch.skip with empty env: code=%d err=%q", code, errs)
	}
	var got env.Resolved
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Value != "" || !got.HasValue || got.Source != env.SourceEnv {
		t.Fatalf("unexpected resolved skip: %+v", got)
	}

	out, errs, code = w.run(map[string]string{"IDEA_LOOP_DISPATCH_SKIP": ""}, "env", "list", "--json")
	if code != 0 {
		t.Fatalf("env list with empty skip: code=%d err=%q", code, errs)
	}
	var items []env.Resolved
	if err := json.Unmarshal([]byte(out), &items); err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Key == "dispatch.skip" && (item.Value != "" || item.Source != env.SourceEnv) {
			t.Fatalf("env list dispatch.skip: %+v", item)
		}
	}

	out, errs, code = w.run(map[string]string{"IDEA_LOOP_DISPATCH_SKIP": ""}, "home", "dispatch", "--at=10:00")
	if code != 0 {
		t.Fatalf("home dispatch with empty skip: code=%d err=%q", code, errs)
	}
	var disp struct {
		Skip []string `json:"skip"`
	}
	if err := json.Unmarshal([]byte(out), &disp); err != nil {
		t.Fatal(err)
	}
	if disp.Skip == nil || len(disp.Skip) != 0 {
		t.Fatalf("home dispatch skip want [], got %#v", disp.Skip)
	}

	for _, cmd := range [][]string{
		{"env", "get", "dispatch.cap.triage"},
		{"env", "list"},
		{"home", "dispatch", "--at=10:00"},
	} {
		_, errs, code := w.run(map[string]string{"IDEA_LOOP_DISPATCH_CAP_TRIAGE": ""}, cmd...)
		if code == 0 || !strings.Contains(errs, "IDEA_LOOP_DISPATCH_CAP_TRIAGE") {
			t.Errorf("%v with empty IDEA_LOOP_DISPATCH_CAP_TRIAGE: code=%d err=%q", cmd, code, errs)
		}
	}

	for _, val := range []string{"", "   "} {
		for _, cmd := range [][]string{
			{"env", "get", "runtime"},
			{"env", "list"},
			{"runtime", "name"},
		} {
			_, errs, code := w.run(map[string]string{"ORCA_APP_VERSION": "1.4.277", "IDEA_LOOP_RUNTIME": val}, cmd...)
			if code == 0 || !strings.Contains(errs, "IDEA_LOOP_RUNTIME") {
				t.Errorf("%v with IDEA_LOOP_RUNTIME=%q: code=%d err=%q", cmd, val, code, errs)
			}
		}
	}
}

func TestEnvTierSetGetUnsetListAndEnvOverride(t *testing.T) {
	w := newEnvWorld(t, true)

	out, errs, code := w.run(nil, "env", "set", "tier.t2", "antigravity:gemini-helium-high")
	if code != 0 {
		t.Fatalf("set tier.t2 failed: code=%d out=%q err=%q", code, out, errs)
	}
	out, errs, code = w.run(nil, "env", "get", "tier.t2", "--json")
	if code != 0 {
		t.Fatalf("get tier.t2 --json failed: code=%d err=%q", code, errs)
	}
	var got env.Resolved
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Key != "tier.t2" || got.Value != "antigravity:gemini-helium-high" || got.Source != env.SourceConfig {
		t.Fatalf("get tier.t2 --json: %+v", got)
	}

	out, errs, code = w.run(nil, "env", "set", "tier.t2", "agy:gemini-helium-high:HIGH")
	if code != 0 {
		t.Fatalf("set tier.t2 alias failed: code=%d out=%q err=%q", code, out, errs)
	}
	out, errs, code = w.run(nil, "env", "get", "tier.t2", "--json")
	if code != 0 {
		t.Fatalf("get tier.t2 normalized failed: code=%d err=%q", code, errs)
	}
	got = env.Resolved{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Value != "antigravity:gemini-helium-high:high" || got.Source != env.SourceConfig {
		t.Fatalf("normalized tier.t2: %+v", got)
	}

	envPath := filepath.Join(w.home, env.FileName)
	beforeBytes, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeHead := gitRun(t, w.home, "rev-parse", "HEAD")

	badTriples := []string{
		"openai:gpt-4:high",
		"claude:sonnet:ultra",
		"claude:",
		"claude:sonnet:high:extra",
		"claude:son net",
		" claude:sonnet",
	}
	for _, bad := range badTriples {
		_, errs, code := w.run(nil, "env", "set", "tier.t2", bad)
		if code == 0 || errs == "" {
			t.Errorf("set tier.t2 %q: expected non-zero with error message, got code=%d err=%q", bad, code, errs)
		}
		afterBytes, err := os.ReadFile(envPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(beforeBytes, afterBytes) {
			t.Errorf("set tier.t2 %q modified env.json", bad)
		}
		if head := gitRun(t, w.home, "rev-parse", "HEAD"); head != beforeHead {
			t.Errorf("set tier.t2 %q created a commit", bad)
		}
	}

	out, errs, code = w.run(map[string]string{"IDEA_LOOP_TIER_T2": "CLAUDE:sonnet:Medium"}, "env", "get", "tier.t2", "--json")
	if code != 0 {
		t.Fatalf("get tier.t2 with env override: code=%d err=%q", code, errs)
	}
	got = env.Resolved{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Value != "claude:sonnet:medium" || got.Source != env.SourceEnv {
		t.Fatalf("env override tier.t2: %+v", got)
	}

	_, errs, code = w.run(map[string]string{"IDEA_LOOP_TIER_T2": "badprovider:x:high"}, "env", "get", "tier.t2")
	if code == 0 || !strings.Contains(errs, "IDEA_LOOP_TIER_T2") {
		t.Fatalf("invalid env IDEA_LOOP_TIER_T2: code=%d err=%q", code, errs)
	}

	out, errs, code = w.run(nil, "env", "unset", "tier.t2")
	if code != 0 {
		t.Fatalf("unset tier.t2 failed: code=%d out=%q err=%q", code, out, errs)
	}
	out, errs, code = w.run(nil, "env", "get", "tier.t2", "--json")
	if code != 0 {
		t.Fatalf("get tier.t2 after unset: code=%d err=%q", code, errs)
	}
	got = env.Resolved{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Value != "" || !got.HasValue || got.Source != env.SourceDefault {
		t.Fatalf("after unset tier.t2: %+v", got)
	}

	out, errs, code = w.run(nil, "env", "list")
	if code != 0 {
		t.Fatalf("env list failed: code=%d err=%q", code, errs)
	}
	for _, k := range []string{"tier.t1", "tier.t2", "tier.t3", "tier.t4"} {
		if !strings.Contains(out, k) {
			t.Errorf("env list missing %q:\n%s", k, out)
		}
	}
}

func TestEnvOrcaWatchPRBotGetSetUnsetAndRejectWhitespace(t *testing.T) {
	w := newEnvWorld(t, true)

	out, errs, code := w.run(nil, "env", "get", "orca.watch-pr.bot", "--json")
	if code != 0 {
		t.Fatalf("get default failed: code=%d err=%q", code, errs)
	}
	var got env.Resolved
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Key != "orca.watch-pr.bot" || got.Value != "" || !got.HasValue || got.Source != env.SourceDefault {
		t.Fatalf("default get orca.watch-pr.bot: %+v", got)
	}

	out, errs, code = w.run(nil, "env", "set", "orca.watch-pr.bot", "My Bot")
	if code != 0 {
		t.Fatalf("set My Bot failed: code=%d out=%q err=%q", code, out, errs)
	}
	out, errs, code = w.run(nil, "env", "get", "orca.watch-pr.bot", "--json")
	if code != 0 {
		t.Fatalf("get after set failed: code=%d err=%q", code, errs)
	}
	got = env.Resolved{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Value != "My Bot" || got.Source != env.SourceConfig {
		t.Fatalf("after set orca.watch-pr.bot: %+v", got)
	}

	envPath := filepath.Join(w.home, env.FileName)
	beforeBytes, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeHead := gitRun(t, w.home, "rev-parse", "HEAD")

	for _, bad := range []string{"   ", "\t", " \n "} {
		_, errs, code = w.run(nil, "env", "set", "orca.watch-pr.bot", bad)
		if code == 0 || errs == "" {
			t.Errorf("set whitespace %q: want non-zero with error, got code=%d err=%q", bad, code, errs)
		}
		afterBytes, err := os.ReadFile(envPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(beforeBytes, afterBytes) {
			t.Errorf("set whitespace %q modified env.json", bad)
		}
		if head := gitRun(t, w.home, "rev-parse", "HEAD"); head != beforeHead {
			t.Errorf("set whitespace %q created a commit", bad)
		}
	}

	out, errs, code = w.run(nil, "env", "unset", "orca.watch-pr.bot")
	if code != 0 {
		t.Fatalf("unset failed: code=%d out=%q err=%q", code, out, errs)
	}
	out, errs, code = w.run(nil, "env", "get", "orca.watch-pr.bot", "--json")
	if code != 0 {
		t.Fatalf("get after unset failed: code=%d err=%q", code, errs)
	}
	got = env.Resolved{}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Value != "" || !got.HasValue || got.Source != env.SourceDefault {
		t.Fatalf("after unset orca.watch-pr.bot: %+v", got)
	}
}
