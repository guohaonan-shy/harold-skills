package eval

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

func TestStageDynaBin(t *testing.T) {
	t.Run("copies binary to temp bin dir, prepends PATH, aligns IDEA_LOOP_DYNA_BIN, and preserves input slice", func(t *testing.T) {
		base := t.TempDir()
		src := filepath.Join(base, "my-dyna")
		if err := os.WriteFile(src, []byte("#!/bin/sh\necho custom-v2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		tmpBase := filepath.Join(base, "tmp")
		origEnv := []string{"PATH=/usr/bin:/bin", "IDEA_LOOP_DYNA_BIN=/old/dyna", "KEEP=1"}
		snapshot := append([]string(nil), origEnv...)

		nextEnv, binDir, remove, err := StageDynaBin(origEnv, src, tmpBase)
		if err != nil {
			t.Fatalf("StageDynaBin: %v", err)
		}
		defer remove()

		if !reflect.DeepEqual(origEnv, snapshot) {
			t.Fatalf("input env was mutated: got %v, want %v", origEnv, snapshot)
		}
		if binDir == "" {
			t.Fatal("expected non-empty binDir")
		}
		copied := filepath.Join(binDir, "dyna")
		st, err := os.Stat(copied)
		if err != nil {
			t.Fatalf("staged dyna missing: %v", err)
		}
		if st.Mode()&0o111 == 0 {
			t.Fatalf("staged dyna is not executable: mode=%o", st.Mode())
		}
		gotBin, _ := envLookup(nextEnv, "IDEA_LOOP_DYNA_BIN")
		if gotBin != copied {
			t.Fatalf("IDEA_LOOP_DYNA_BIN = %q, want %q", gotBin, copied)
		}
		gotPath, _ := envLookup(nextEnv, "PATH")
		wantPath := binDir + string(os.PathListSeparator) + "/usr/bin:/bin"
		if gotPath != wantPath {
			t.Fatalf("PATH = %q, want %q", gotPath, wantPath)
		}
		if keep, _ := envLookup(nextEnv, "KEEP"); keep != "1" {
			t.Fatalf("KEEP = %q, want 1", keep)
		}

		remove()
		if _, err := os.Stat(binDir); !os.IsNotExist(err) {
			t.Fatalf("expected binDir %q to be removed after cleanup", binDir)
		}
	})

	t.Run("empty dynaBin leaves PATH and IDEA_LOOP_DYNA_BIN unchanged without mutating input", func(t *testing.T) {
		origEnv := []string{"PATH=/usr/bin:/bin", "IDEA_LOOP_DYNA_BIN=/orig/dyna"}
		snapshot := append([]string(nil), origEnv...)
		nextEnv, binDir, remove, err := StageDynaBin(origEnv, "", t.TempDir())
		if err != nil {
			t.Fatalf("StageDynaBin: %v", err)
		}
		remove()
		if binDir != "" {
			t.Fatalf("expected empty binDir, got %q", binDir)
		}
		if !reflect.DeepEqual(origEnv, snapshot) || !reflect.DeepEqual(nextEnv, snapshot) {
			t.Fatalf("env changed: orig=%v next=%v", origEnv, nextEnv)
		}
	})
}

func TestBuildEvalDenyPaths(t *testing.T) {
	base := t.TempDir()
	userHome := filepath.Join(base, "userhome")
	defaultHome := filepath.Join(userHome, "home")
	customHome := filepath.Join(base, "custom-home")
	mainRepo := filepath.Join(base, "main-repo")
	wt1 := filepath.Join(base, "wt-1")
	wt2 := filepath.Join(base, "wt-2")
	otherRepo := filepath.Join(base, "other-repo")
	outRoot := filepath.Join(base, "out")
	tempProject := filepath.Join(base, "tmp", "project")
	tempHome := filepath.Join(base, "tmp", "home")
	tempPlugin := filepath.Join(base, "tmp", "plugin")
	tempBin := filepath.Join(base, "tmp", "bin")

	for _, d := range []string{defaultHome, customHome, mainRepo, otherRepo, outRoot, tempProject, tempHome, tempPlugin, tempBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := gitCmd(mainRepo, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRepo, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(mainRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(mainRepo, "commit", "-q", "-m", "init"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(mainRepo, "worktree", "add", "-q", "-b", "b1", wt1); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(mainRepo, "worktree", "add", "-q", "-b", "b2", wt2); err != nil {
		t.Fatal(err)
	}

	hostEnv := []string{
		"HOME=" + userHome,
		"IDEA_LOOP_HOME=" + customHome,
	}
	got := BuildEvalDenyPaths(SandboxDenyOptions{
		HostEnv:    hostEnv,
		Repos:      []string{wt1, otherRepo},
		OutRoot:    outRoot,
		AllowPaths: []string{tempProject, tempHome, tempPlugin, tempBin},
	})

	resolvedSet := map[string]bool{}
	for _, p := range got {
		resolvedSet[evalSymlinksOrClean(p)] = true
	}
	for _, want := range []string{defaultHome, customHome, mainRepo, wt1, wt2, otherRepo, outRoot} {
		rw := evalSymlinksOrClean(want)
		if !resolvedSet[rw] {
			t.Errorf("expected %q (%q) in DenyPaths, got %v", want, rw, got)
		}
	}

	overlapping := BuildEvalDenyPaths(SandboxDenyOptions{
		HostEnv:    hostEnv,
		Repos:      []string{wt1},
		OutRoot:    filepath.Join(base, "tmp"),
		AllowPaths: []string{tempProject, tempHome, tempPlugin, tempBin},
	})
	tmpResolved := evalSymlinksOrClean(filepath.Join(base, "tmp"))
	for _, p := range overlapping {
		if evalSymlinksOrClean(p) == tmpResolved {
			t.Errorf("expected ancestor OutRoot %q to be excluded when overlapping AllowPaths, got %v", tmpResolved, overlapping)
		}
	}
}

func TestBuildEvalDenyPathsIncludesHostCredentialsAndOtherProjects(t *testing.T) {
	base := t.TempDir()
	userHome := filepath.Join(base, "userhome")
	realHome := filepath.Join(userHome, "home")
	projectsDir := filepath.Join(userHome, "projects")
	orcaWorkspacesDir := filepath.Join(userHome, "orca", "workspaces")
	registeredRepo := filepath.Join(userHome, "registered-app")
	registeredWT := filepath.Join(base, "registered-app-wt")
	tempProject := filepath.Join(base, "tmp", "project")
	tempHome := filepath.Join(base, "tmp", "home")

	for _, d := range []string{realHome, projectsDir, orcaWorkspacesDir, registeredRepo, tempProject, tempHome} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := gitCmd(registeredRepo, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(registeredRepo, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(registeredRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(registeredRepo, "commit", "-q", "-m", "init"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(registeredRepo, "worktree", "add", "-q", "-b", "wt1", registeredWT); err != nil {
		t.Fatal(err)
	}

	agentsMd := "# home\n\n## 项目\n\nregistered-app（项目）: ~/registered-app. Clone from https://github.com/example/registered-app.git if missing.\n"
	if err := os.WriteFile(filepath.Join(realHome, "AGENTS.md"), []byte(agentsMd), 0o644); err != nil {
		t.Fatal(err)
	}

	credRels := []string{
		".zshrc", ".zshenv", ".zprofile", ".zlogin",
		".bashrc", ".bash_profile", ".profile",
		".netrc", ".env", ".aws", ".kube", ".docker", ".gnupg", ".ssh",
		".config/gh", ".config/gcloud", ".config/stripe",
		".supabase", ".npmrc", ".pypirc",
	}
	for _, rel := range credRels {
		p := filepath.Join(userHome, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(userHome, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userHome, ".claude.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	hostEnv := []string{"HOME=" + userHome}
	got := BuildEvalDenyPaths(SandboxDenyOptions{
		HostEnv:    hostEnv,
		AllowPaths: []string{tempProject, tempHome},
	})

	resolvedSet := map[string]bool{}
	for _, p := range got {
		resolvedSet[evalSymlinksOrClean(p)] = true
	}

	wantPaths := []string{realHome, projectsDir, orcaWorkspacesDir, registeredRepo, registeredWT}
	for _, rel := range credRels {
		wantPaths = append(wantPaths, filepath.Join(userHome, filepath.FromSlash(rel)))
	}
	for _, want := range wantPaths {
		rw := evalSymlinksOrClean(want)
		if !resolvedSet[rw] {
			t.Errorf("expected %q (%q) in DenyPaths, got %v", want, rw, got)
		}
	}
	for _, keep := range []string{filepath.Join(userHome, ".claude"), filepath.Join(userHome, ".claude.json")} {
		rk := evalSymlinksOrClean(keep)
		if resolvedSet[rk] {
			t.Errorf("Claude auth path %q must not be denied", keep)
		}
	}

	nestedAllowed := filepath.Join(projectsDir, "session-copy")
	if err := os.MkdirAll(nestedAllowed, 0o755); err != nil {
		t.Fatal(err)
	}
	overlapping := BuildEvalDenyPaths(SandboxDenyOptions{
		HostEnv:    hostEnv,
		AllowPaths: []string{nestedAllowed},
	})
	projectsResolved := evalSymlinksOrClean(projectsDir)
	for _, p := range overlapping {
		if evalSymlinksOrClean(p) == projectsResolved {
			t.Errorf("expected projects dir %q to be skipped when overlapping AllowPaths", projectsResolved)
		}
	}
}

func TestSandboxBlocksHostShellStartupAndOtherProjectOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS sandbox-exec integration test")
	}

	base := t.TempDir()
	userHome := filepath.Join(base, "userhome")
	realHome := filepath.Join(userHome, "home")
	otherProj := filepath.Join(userHome, "projects", "other-app")
	otherWS := filepath.Join(userHome, "orca", "workspaces", "other-ws")
	regRepo := filepath.Join(base, "reg-repo")
	tempProject := filepath.Join(base, "tmp", "project")
	tempHome := filepath.Join(base, "tmp", "home")

	for _, d := range []string{realHome, otherProj, otherWS, regRepo, tempProject, tempHome} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	zshrc := filepath.Join(userHome, ".zshrc")
	if err := os.WriteFile(zshrc, []byte("export SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherProj, "secret.txt"), []byte("other-proj"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherWS, "ws.txt"), []byte("other-ws"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(regRepo, "code.txt"), []byte("reg-code"), 0o644); err != nil {
		t.Fatal(err)
	}
	agentsMd := "# home\n\n## 项目\n\nreg-repo（项目）: " + regRepo + ". Clone from https://github.com/example/reg-repo.git if missing.\n"
	if err := os.WriteFile(filepath.Join(realHome, "AGENTS.md"), []byte(agentsMd), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempProject, "ok.txt"), []byte("project-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempHome, "AGENTS.md"), []byte("home-ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	denyPaths := BuildEvalDenyPaths(SandboxDenyOptions{
		HostEnv:    []string{"HOME=" + userHome},
		AllowPaths: []string{tempProject, tempHome},
	})

	fakeClaude := filepath.Join(base, "fake-claude")
	script := `#!/bin/sh
check() {
  label="$1"
  p="$2"
  err=$(cat "$p" 2>&1 >/dev/null)
  rc=$?
  printf '%s_rc=%d;%s_err=%s;' "$label" "$rc" "$label" "$err"
}
out=""
out="${out}$(check zshrc "$TEST_ZSHRC")"
out="${out}$(check proj "$TEST_OTHER_PROJ")"
out="${out}$(check ws "$TEST_OTHER_WS")"
out="${out}$(check reg "$TEST_REG_FILE")"
ok_proj=$(cat "$PWD/ok.txt" 2>&1)
ok_home=$(cat "$IDEA_LOOP_HOME/AGENTS.md" 2>&1)
out="${out}ok_proj=${ok_proj};ok_home=${ok_home}"
python3 -c 'import json,sys; print(json.dumps({"type":"result","result":sys.argv[1],"total_cost_usd":0.01,"num_turns":1,"duration_ms":1,"modelUsage":{"fake":{}}}))' "$out"
`
	if err := os.WriteFile(fakeClaude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	env := append(os.Environ(),
		"IDEA_LOOP_HOME="+tempHome,
		"TEST_ZSHRC="+zshrc,
		"TEST_OTHER_PROJ="+filepath.Join(otherProj, "secret.txt"),
		"TEST_OTHER_WS="+filepath.Join(otherWS, "ws.txt"),
		"TEST_REG_FILE="+filepath.Join(regRepo, "code.txt"),
	)
	sum, err := agent.RunClaude(agent.ClaudeRunOptions{
		Bin:        fakeClaude,
		Prompt:     "check sandbox",
		Cwd:        tempProject,
		Env:        env,
		DenyPaths:  denyPaths,
		AllowPaths: []string{tempHome},
	})
	if err != nil {
		t.Fatalf("RunClaude failed: %v", err)
	}
	if sum.ExitCode != 0 || sum.Digest.Result == nil {
		t.Fatalf("unexpected summary: exit=%d stderr=%q", sum.ExitCode, sum.Stderr)
	}
	text := sum.Digest.Result.Text
	for _, label := range []string{"zshrc", "proj", "ws", "reg"} {
		if strings.Contains(text, label+"_rc=0;") {
			t.Errorf("%s read succeeded unexpectedly: %s", label, text)
		}
		if !strings.Contains(text, label+"_err=") || !strings.Contains(text, "Operation not permitted") {
			t.Errorf("%s missing Operation not permitted: %s", label, text)
		}
	}
	if !strings.Contains(text, "ok_proj=project-ok;") || !strings.Contains(text, "ok_home=home-ok") {
		t.Errorf("expected temp project and temp home readable, got: %s", text)
	}
}

func TestStagedDynaInsideDeniedRepoWorksOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS sandbox-exec integration test")
	}

	base := t.TempDir()
	fakeRealRepo := filepath.Join(base, "real-repo")
	oldPathDir := filepath.Join(base, "old-path")
	tempProject := filepath.Join(base, "temp-project")
	tmpBase := filepath.Join(base, "tmp")
	for _, d := range []string{fakeRealRepo, oldPathDir, tempProject, tmpBase} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(fakeRealRepo, "secret.txt"), []byte("repo-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	customDyna := filepath.Join(fakeRealRepo, "dyna")
	if err := os.WriteFile(customDyna, []byte("#!/bin/sh\necho custom-dyna-ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldDyna := filepath.Join(oldPathDir, "dyna")
	if err := os.WriteFile(oldDyna, []byte("#!/bin/sh\necho old-dyna\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	fakeClaude := filepath.Join(base, "fake-claude")
	script := `#!/bin/sh
w=$(which dyna 2>&1)
out1=$(dyna 2>&1)
out2=$("$IDEA_LOOP_DYNA_BIN" 2>&1)
repo_err=$(cat "$TEST_REAL_REPO/secret.txt" 2>&1 >/dev/null)
repo_rc=$?
python3 -c 'import json,sys; print(json.dumps({"type":"result","result":json.dumps({"which":sys.argv[1],"dyna_out":sys.argv[2],"env_bin":sys.argv[3],"env_out":sys.argv[4],"repo_rc":int(sys.argv[5]),"repo_err":sys.argv[6]}),"total_cost_usd":0.01,"num_turns":1,"duration_ms":1,"modelUsage":{"fake":{}}}))' "$w" "$out1" "$IDEA_LOOP_DYNA_BIN" "$out2" "$repo_rc" "$repo_err"
`
	if err := os.WriteFile(fakeClaude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	baseEnv := append([]string(nil), os.Environ()...)
	curPath, _ := envLookup(baseEnv, "PATH")
	baseEnv = setEnvVar(baseEnv, "PATH", oldPathDir+string(os.PathListSeparator)+curPath)
	baseEnv = setEnvVar(baseEnv, "TEST_REAL_REPO", fakeRealRepo)

	sideEnv, dynaBinDir, removeDyna, err := StageDynaBin(baseEnv, customDyna, tmpBase)
	if err != nil {
		t.Fatalf("StageDynaBin: %v", err)
	}
	defer removeDyna()

	sum, err := agent.RunClaude(agent.ClaudeRunOptions{
		Bin:        fakeClaude,
		Prompt:     "check dyna",
		Cwd:        tempProject,
		Env:        sideEnv,
		DenyPaths:  []string{fakeRealRepo},
		AllowPaths: []string{dynaBinDir},
	})
	if err != nil {
		t.Fatalf("RunClaude: %v", err)
	}
	if sum.ExitCode != 0 || sum.Digest.Result == nil {
		t.Fatalf("unexpected summary: exit=%d stderr=%q", sum.ExitCode, sum.Stderr)
	}
	var got struct {
		Which   string `json:"which"`
		DynaOut string `json:"dyna_out"`
		EnvBin  string `json:"env_bin"`
		EnvOut  string `json:"env_out"`
		RepoRC  int    `json:"repo_rc"`
		RepoErr string `json:"repo_err"`
	}
	if err := json.Unmarshal([]byte(sum.Digest.Result.Text), &got); err != nil {
		t.Fatalf("parse result %q: %v", sum.Digest.Result.Text, err)
	}
	wantBin := filepath.Join(dynaBinDir, "dyna")
	if evalSymlinksOrClean(got.Which) != evalSymlinksOrClean(wantBin) {
		t.Errorf("which dyna = %q, want %q", got.Which, wantBin)
	}
	if strings.TrimSpace(got.DynaOut) != "custom-dyna-ok" {
		t.Errorf("dyna output = %q, want custom-dyna-ok", got.DynaOut)
	}
	if evalSymlinksOrClean(got.EnvBin) != evalSymlinksOrClean(wantBin) {
		t.Errorf("IDEA_LOOP_DYNA_BIN = %q, want %q", got.EnvBin, wantBin)
	}
	if strings.TrimSpace(got.EnvOut) != "custom-dyna-ok" {
		t.Errorf("$IDEA_LOOP_DYNA_BIN output = %q, want custom-dyna-ok", got.EnvOut)
	}
	if got.RepoRC == 0 || !strings.Contains(got.RepoErr, "Operation not permitted") {
		t.Errorf("expected real repo read to be blocked: rc=%d err=%q", got.RepoRC, got.RepoErr)
	}
}

func TestEvalEntrypointsPassDenyPathsToWorkersAndNotJudges(t *testing.T) {
	hasPath := func(list []string, target string) bool {
		want := evalSymlinksOrClean(target)
		for _, p := range list {
			if evalSymlinksOrClean(p) == want {
				return true
			}
		}
		return false
	}

	t.Run("replay passes DenyPaths to before/after workers and not to Claude judge", func(t *testing.T) {
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		hostHome := filepath.Join(env.root, "real-host-home")
		outDir := filepath.Join(env.root, "out")
		beforePlugin := filepath.Join(env.root, "before", "idea-loop")
		afterPlugin := filepath.Join(env.root, "after", "idea-loop")
		if err := os.MkdirAll(hostHome, 0o755); err != nil {
			t.Fatal(err)
		}
		var calls []agent.ClaudeRunOptions
		var stdout, stderr bytes.Buffer
		childEnv := append(os.Environ(),
			"RETRO_CLAUDE_BIN="+env.bin,
			"RETRO_CODEX_BIN=",
			"FAKE_LOG="+env.log,
			"IDEA_LOOP_HOME="+hostHome,
			"IDEA_LOOP_DYNA_BIN="+testDynaBin(t),
			"RETRO_JUDGE_ORDER=after-first",
		)
		d := Deps{
			EnvRaw: childEnv,
			Stdout: &stdout,
			Stderr: &stderr,
			Cwd:    env.repo,
			RunClaude: func(o agent.ClaudeRunOptions) (agent.ClaudeSummary, error) {
				calls = append(calls, o)
				return agent.RunClaude(o)
			},
		}
		cmd := Command(d)
		cmd.SetArgs([]string{
			"replay", "--case", "demo-case", "--repo", env.repo, "--out", outDir,
			"--cases-root", env.casesRoot, "--before-plugin", beforePlugin, "--after-plugin", afterPlugin,
		})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("replay failed: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
		}
		if len(calls) != 3 {
			t.Fatalf("expected 3 RunClaude calls (before, after, judge), got %d", len(calls))
		}
		for i, name := range []string{"before", "after"} {
			if !hasPath(calls[i].DenyPaths, hostHome) || !hasPath(calls[i].DenyPaths, env.repo) || !hasPath(calls[i].DenyPaths, outDir) {
				t.Errorf("%s worker missing expected DenyPaths: %v", name, calls[i].DenyPaths)
			}
			zdot, _ := envLookup(calls[i].Env, "ZDOTDIR")
			if zdot == "" || !hasPath(calls[i].ReadOnlyAllowPaths, zdot) {
				t.Errorf("%s worker expected ZDOTDIR in ReadOnlyAllowPaths, got ZDOTDIR=%q ReadOnlyAllowPaths=%v", name, zdot, calls[i].ReadOnlyAllowPaths)
			}
		}
		if len(calls[2].DenyPaths) != 0 {
			t.Errorf("judge should not receive DenyPaths, got %v", calls[2].DenyPaths)
		}
		judgeZdot, _ := envLookup(calls[2].Env, "ZDOTDIR")
		for i, name := range []string{"before", "after"} {
			workerZdot, _ := envLookup(calls[i].Env, "ZDOTDIR")
			if judgeZdot != "" && judgeZdot == workerZdot {
				t.Errorf("judge inherited %s worker ZDOTDIR %q", name, workerZdot)
			}
			if fileExists(workerZdot) {
				t.Errorf("expected %s worker shell dir %q to be removed after replay", name, workerZdot)
			}
		}
	})

	t.Run("ablate and core pass DenyPaths to workers and not to Claude judge", func(t *testing.T) {
		for _, mode := range []string{"ablate", "core"} {
			t.Run(mode, func(t *testing.T) {
				env := setupE2E(t, e2eSetupOpts{
					before: "reply: plain",
					after:  "reply: FIXED",
					pluginFiles: map[string]map[string]string{
						"after": {"skills/demo/SKILL.md": "# demo\n\nrule text\n"},
					},
					caseExtra: map[string]any{
						"core":   true,
						"guards": []string{"skills/demo/SKILL.md"},
					},
				})
				hostHome := filepath.Join(env.root, "real-host-home")
				outDir := filepath.Join(env.root, "out")
				afterPlugin := filepath.Join(env.root, "after", "idea-loop")
				if err := os.MkdirAll(hostHome, 0o755); err != nil {
					t.Fatal(err)
				}
				var calls []agent.ClaudeRunOptions
				var stdout, stderr bytes.Buffer
				childEnv := append(os.Environ(),
					"RETRO_CLAUDE_BIN="+env.bin,
					"RETRO_CODEX_BIN=",
					"FAKE_LOG="+env.log,
					"HOME="+filepath.Join(env.root, "fake-user-home"),
					"IDEA_LOOP_HOME="+hostHome,
					"IDEA_LOOP_DYNA_BIN="+testDynaBin(t),
					"RETRO_JUDGE_ORDER=after-first",
				)
				d := Deps{
					EnvRaw: childEnv,
					Stdout: &stdout,
					Stderr: &stderr,
					Cwd:    env.repo,
					RunClaude: func(o agent.ClaudeRunOptions) (agent.ClaudeSummary, error) {
						calls = append(calls, o)
						return agent.RunClaude(o)
					},
				}
				cmd := Command(d)
				var args []string
				if mode == "ablate" {
					args = []string{
						"ablate", "skills/demo/SKILL.md", "--case", "demo-case", "--runs", "1",
						"--repo", env.repo, "--out", outDir,
						"--cases-root", env.casesRoot, "--after-plugin", afterPlugin,
					}
				} else {
					args = []string{
						"ablate", "--core", "--model", "claude-test", "--runs", "1",
						"--repo", env.repo, "--out", outDir,
						"--cases-root", env.casesRoot, "--after-plugin", afterPlugin,
					}
				}
				cmd.SetArgs(args)
				if err := cmd.Execute(); err != nil {
					t.Fatalf("%s failed: %v\nstdout=%s\nstderr=%s", mode, err, stdout.String(), stderr.String())
				}
				if len(calls) != 3 {
					t.Fatalf("%s: expected 3 RunClaude calls (baseline, ablated, judge), got %d", mode, len(calls))
				}
				for i, name := range []string{"baseline", "ablated"} {
					if !hasPath(calls[i].DenyPaths, hostHome) || !hasPath(calls[i].DenyPaths, env.repo) || !hasPath(calls[i].DenyPaths, outDir) {
						t.Errorf("%s %s worker missing expected DenyPaths: %v", mode, name, calls[i].DenyPaths)
					}
					zdot, _ := envLookup(calls[i].Env, "ZDOTDIR")
					if zdot == "" || !hasPath(calls[i].ReadOnlyAllowPaths, zdot) {
						t.Errorf("%s %s worker expected ZDOTDIR in ReadOnlyAllowPaths, got ZDOTDIR=%q ReadOnlyAllowPaths=%v", mode, name, zdot, calls[i].ReadOnlyAllowPaths)
					}
				}
				if len(calls[2].DenyPaths) != 0 {
					t.Errorf("%s judge should not receive DenyPaths, got %v", mode, calls[2].DenyPaths)
				}
				judgeZdot, _ := envLookup(calls[2].Env, "ZDOTDIR")
				for i, name := range []string{"baseline", "ablated"} {
					workerZdot, _ := envLookup(calls[i].Env, "ZDOTDIR")
					if judgeZdot != "" && judgeZdot == workerZdot {
						t.Errorf("%s judge inherited %s worker ZDOTDIR %q", mode, name, workerZdot)
					}
					if fileExists(workerZdot) {
						t.Errorf("%s expected %s worker shell dir %q to be removed after run", mode, name, workerZdot)
					}
				}
			})
		}
	})

	t.Run("route passes DenyPaths and stages --dyna on PATH", func(t *testing.T) {
		base := t.TempDir()
		repo := filepath.Join(base, "repo")
		out := filepath.Join(base, "out")
		hostHome := filepath.Join(base, "real-host-home")
		for _, d := range []string{repo, out, hostHome} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		pluginDir := filepath.Join(repo, "idea-loop")
		if err := os.MkdirAll(filepath.Join(pluginDir, ".claude-plugin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, ".claude-plugin", "plugin.json"), []byte(`{"name":"idea-loop","version":"0.0.1"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(pluginDir, "skills", "demo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pluginDir, "skills", "demo", "SKILL.md"), []byte("---\nname: demo\ndescription: demo\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := gitCmd(repo, "init", "-q", "-b", "main"); err != nil {
			t.Fatal(err)
		}
		if _, err := gitCmd(repo, "add", "-A"); err != nil {
			t.Fatal(err)
		}
		if _, err := gitCmd(repo, "commit", "-q", "-m", "init"); err != nil {
			t.Fatal(err)
		}
		headOut, err := gitCmd(repo, "rev-parse", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		commit := strings.TrimSpace(string(headOut))

		casesRoot := filepath.Join(pluginDir, "evals", "route")
		caseDir := filepath.Join(casesRoot, "cases", "r1")
		if err := os.MkdirAll(caseDir, 0o755); err != nil {
			t.Fatal(err)
		}
		caseJSON, _ := json.Marshal(map[string]any{
			"prompt":          "run demo",
			"commit":          commit,
			"expect_skills":   []string{"idea-loop:demo"},
			"synthetic_basis": "test case",
		})
		if err := os.WriteFile(filepath.Join(caseDir, "case.json"), caseJSON, 0o644); err != nil {
			t.Fatal(err)
		}

		fakeClaude := filepath.Join(base, "fake-claude")
		claudeScript := "#!/bin/sh\n" +
			`printf '%s\n' '{"type":"system","subtype":"init","session_id":"s1","model":"fake","skills":["idea-loop:demo"]}'` + "\n" +
			`printf '%s\n' '{"type":"assistant","parent_tool_use_id":null,"message":{"content":[{"type":"tool_use","id":"t1","name":"Skill","input":{"skill":"idea-loop:demo"}}]}}'` + "\n" +
			`printf '%s\n' '{"type":"result","result":"done","total_cost_usd":0.01,"num_turns":1,"duration_ms":1,"modelUsage":{"fake":{}}}'` + "\n"
		if err := os.WriteFile(fakeClaude, []byte(claudeScript), 0o755); err != nil {
			t.Fatal(err)
		}
		customDyna := filepath.Join(repo, "custom-dyna")
		if err := os.WriteFile(customDyna, []byte("#!/bin/sh\necho route-dyna\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		var calls []agent.ClaudeRunOptions
		var sawGhShim bool
		var stdout, stderr bytes.Buffer
		childEnv := append(os.Environ(),
			"RETRO_CLAUDE_BIN="+fakeClaude,
			"IDEA_LOOP_HOME="+hostHome,
		)
		d := Deps{
			EnvRaw: childEnv,
			Stdout: &stdout,
			Stderr: &stderr,
			Cwd:    repo,
			RunClaude: func(o agent.ClaudeRunOptions) (agent.ClaudeSummary, error) {
				calls = append(calls, o)
				if b, _ := envLookup(o.Env, "IDEA_LOOP_DYNA_BIN"); b != "" {
					sawGhShim = fileExists(filepath.Join(filepath.Dir(b), "gh"))
				}
				return agent.RunClaude(o)
			},
		}
		cmd := Command(d)
		cmd.SetArgs([]string{
			"route", "--case", "r1", "--worktree", repo, "--out", out, "--dyna", customDyna,
		})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("route failed: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
		}
		if len(calls) != 1 {
			t.Fatalf("expected 1 RunClaude call, got %d", len(calls))
		}
		if !hasPath(calls[0].DenyPaths, hostHome) || !hasPath(calls[0].DenyPaths, repo) || !hasPath(calls[0].DenyPaths, out) {
			t.Errorf("route worker missing expected DenyPaths: %v", calls[0].DenyPaths)
		}
		gotBin, _ := envLookup(calls[0].Env, "IDEA_LOOP_DYNA_BIN")
		gotPath, _ := envLookup(calls[0].Env, "PATH")
		if gotBin == "" || gotBin == customDyna || !strings.HasSuffix(gotBin, string(os.PathSeparator)+"dyna") {
			t.Errorf("expected staged IDEA_LOOP_DYNA_BIN copy, got %q", gotBin)
		}
		wantPrefix := filepath.Dir(gotBin) + string(os.PathListSeparator)
		if !strings.HasPrefix(gotPath, wantPrefix) {
			t.Errorf("expected PATH to start with %q, got %q", wantPrefix, gotPath)
		}
		if !sawGhShim {
			t.Errorf("expected staged gh shim next to staged dyna in %q while worker ran", filepath.Dir(gotBin))
		}
		if fileExists(filepath.Dir(gotBin)) {
			t.Errorf("expected staged bin dir %q to be removed after route run", filepath.Dir(gotBin))
		}
		routeZdot, _ := envLookup(calls[0].Env, "ZDOTDIR")
		if routeZdot == "" || !hasPath(calls[0].ReadOnlyAllowPaths, routeZdot) {
			t.Errorf("route worker expected ZDOTDIR in ReadOnlyAllowPaths, got ZDOTDIR=%q ReadOnlyAllowPaths=%v", routeZdot, calls[0].ReadOnlyAllowPaths)
		}
		if fileExists(routeZdot) {
			t.Errorf("expected route shell dir %q to be removed after route run", routeZdot)
		}
	})
}

func TestConnectFrozenOrigin(t *testing.T) {
	root := t.TempDir()
	hostRepo := filepath.Join(root, "host")
	if err := os.MkdirAll(hostRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostRepo, "state.txt"), []byte("commit-a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "commit", "-q", "-m", "commit A"); err != nil {
		t.Fatal(err)
	}
	commitAOut, err := gitCmd(hostRepo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	commitA := strings.TrimSpace(string(commitAOut))

	if err := os.WriteFile(filepath.Join(hostRepo, "state.txt"), []byte("commit-b-future\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "commit", "-q", "-m", "commit B"); err != nil {
		t.Fatal(err)
	}
	commitBOut, err := gitCmd(hostRepo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	commitB := strings.TrimSpace(string(commitBOut))

	project := filepath.Join(root, "project")
	if err := PrepareProject(hostRepo, commitA, project, nil); err != nil {
		t.Fatalf("PrepareProject: %v", err)
	}
	remote := "https://github.com/acme/demo.git"
	tmpBase := filepath.Join(root, "tmp")
	bareDir, removeOrigin, err := ConnectFrozenOrigin(project, remote, tmpBase)
	if err != nil {
		t.Fatalf("ConnectFrozenOrigin: %v", err)
	}

	if _, err := gitCmd(project, "fetch", "origin"); err != nil {
		t.Fatalf("git fetch origin failed: %v", err)
	}
	headOut, err := gitCmd(project, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	originMainOut, err := gitCmd(project, "rev-parse", "origin/main")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(originMainOut)) != strings.TrimSpace(string(headOut)) {
		t.Fatalf("origin/main = %q, want sandbox HEAD %q", strings.TrimSpace(string(originMainOut)), strings.TrimSpace(string(headOut)))
	}
	stateOut, err := gitCmd(project, "show", "origin/main:state.txt")
	if err != nil || strings.TrimSpace(string(stateOut)) != "commit-a" {
		t.Fatalf("origin/main state.txt = %q (err=%v), want commit-a", strings.TrimSpace(string(stateOut)), err)
	}
	if _, err := gitCmd(project, "cat-file", "-e", commitB); err == nil {
		t.Fatalf("future commit B %s leaked into sandbox", commitB)
	}
	if _, err := gitCmd(bareDir, "cat-file", "-e", commitB); err == nil {
		t.Fatalf("future commit B %s leaked into bare origin", commitB)
	}
	if _, err := gitCmd(project, "push", "origin", "HEAD:main"); err == nil {
		t.Fatal("expected push to origin to fail")
	}

	homeDir := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(homeDir, "projects", "demo", "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, "AGENTS.md"), []byte(HomeAgentsMd(home.Entry{
		Name:   "demo",
		Path:   project,
		Remote: remote,
	})), 0o644); err != nil {
		t.Fatal(err)
	}
	found := home.Locate(project, envFuncOf([]string{HomeEnv + "=" + homeDir}), "")
	if !found.OK || found.Project != "demo" {
		t.Fatalf("home.Locate failed with frozen origin: %+v", found)
	}

	removeOrigin()
	if fileExists(bareDir) {
		t.Fatalf("expected temporary bare repo %q to be removed after cleanup", bareDir)
	}
}

func TestConnectFrozenOriginSkipsPrePushHook(t *testing.T) {
	root := t.TempDir()
	hostRepo := filepath.Join(root, "host")
	if err := os.MkdirAll(hostRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostRepo, "state.txt"), []byte("commit-a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "commit", "-q", "-m", "commit A"); err != nil {
		t.Fatal(err)
	}
	commitAOut, err := gitCmd(hostRepo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	commitA := strings.TrimSpace(string(commitAOut))

	project := filepath.Join(root, "project")
	if err := PrepareProject(hostRepo, commitA, project, nil); err != nil {
		t.Fatalf("PrepareProject: %v", err)
	}
	hooksDir := filepath.Join(project, ".git", "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookPath := filepath.Join(hooksDir, "pre-push")
	if err := os.WriteFile(hookPath, []byte("#!/bin/sh\necho 'pre-push hook must be skipped' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(project, "config", "--local", "core.hooksPath", hooksDir); err != nil {
		t.Fatal(err)
	}

	remote := "https://github.com/acme/demo.git"
	tmpBase := filepath.Join(root, "tmp")
	bareDir, removeOrigin, err := ConnectFrozenOrigin(project, remote, tmpBase)
	if err != nil {
		t.Fatalf("ConnectFrozenOrigin failed with pre-push hook: %v", err)
	}
	defer removeOrigin()

	headOut, err := gitCmd(project, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	originMainOut, err := gitCmd(project, "rev-parse", "origin/main")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(originMainOut)) != strings.TrimSpace(string(headOut)) {
		t.Fatalf("origin/main = %q, want sandbox HEAD %q", strings.TrimSpace(string(originMainOut)), strings.TrimSpace(string(headOut)))
	}
	if _, err := gitCmd(project, "push", "--no-verify", "origin", "HEAD:main"); err == nil {
		t.Fatal("expected push to origin to fail even with --no-verify")
	}
	if _, err := gitCmd(project, "push", "origin", "HEAD:main"); err == nil {
		t.Fatal("expected push to origin to fail")
	}
	gotPushURL, err := gitCmd(project, "remote", "get-url", "--push", "origin")
	if err != nil || strings.TrimSpace(string(gotPushURL)) != noPushURL {
		t.Fatalf("origin push url = %q (err=%v), want %q", strings.TrimSpace(string(gotPushURL)), err, noPushURL)
	}
	if !fileExists(bareDir) {
		t.Fatalf("expected temporary bare repo %q to exist before cleanup", bareDir)
	}
}

func TestInstallGhShim(t *testing.T) {
	t.Run("reuses existing binDir without modifying PATH and blocks gh", func(t *testing.T) {
		base := t.TempDir()
		binDir := filepath.Join(base, "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		origEnv := []string{"PATH=" + binDir + string(os.PathListSeparator) + "/usr/bin:/bin"}
		nextEnv, outDir, remove, err := InstallGhShim(origEnv, binDir, filepath.Join(base, "tmp"))
		if err != nil {
			t.Fatalf("InstallGhShim: %v", err)
		}
		defer remove()
		if outDir != binDir {
			t.Fatalf("outDir = %q, want %q", outDir, binDir)
		}
		if gotPath, _ := envLookup(nextEnv, "PATH"); gotPath != binDir+string(os.PathListSeparator)+"/usr/bin:/bin" {
			t.Fatalf("PATH changed unexpectedly: %q", gotPath)
		}
		cmd := exec.Command("sh", "-c", "gh issue view 1")
		cmd.Env = nextEnv
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected gh shim to fail, stdout/stderr=%q", string(out))
		}
		if !strings.Contains(string(out), "评测沙箱已禁用远端 GitHub 查询") {
			t.Fatalf("unexpected gh shim output: %q", string(out))
		}
		if !fileExists(filepath.Join(binDir, "gh")) {
			t.Fatal("expected gh shim file to exist")
		}
	})

	t.Run("creates temp binDir when existingBinDir is empty and cleans up", func(t *testing.T) {
		base := t.TempDir()
		origEnv := []string{"PATH=/usr/bin:/bin"}
		snapshot := append([]string(nil), origEnv...)
		nextEnv, outDir, remove, err := InstallGhShim(origEnv, "", filepath.Join(base, "tmp"))
		if err != nil {
			t.Fatalf("InstallGhShim: %v", err)
		}
		if !reflect.DeepEqual(origEnv, snapshot) {
			t.Fatalf("input env was mutated: %v", origEnv)
		}
		gotPath, _ := envLookup(nextEnv, "PATH")
		if !strings.HasPrefix(gotPath, outDir+string(os.PathListSeparator)) {
			t.Fatalf("PATH = %q, want prefix %q", gotPath, outDir+string(os.PathListSeparator))
		}
		cmd := exec.Command("sh", "-c", "gh issue view 1")
		cmd.Env = nextEnv
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "评测沙箱已禁用远端 GitHub 查询") {
			t.Fatalf("unexpected gh result: err=%v out=%q", err, string(out))
		}
		remove()
		if fileExists(outDir) {
			t.Fatalf("expected temp binDir %q to be removed", outDir)
		}
	})
}

func TestConnectFrozenOriginWithOldDynaLookup(t *testing.T) {
	root := t.TempDir()
	hostRepo := filepath.Join(root, "host")
	if err := os.MkdirAll(hostRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostRepo, "state.txt"), []byte("commit-a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "commit", "-q", "-m", "commit A"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostRepo, "state.txt"), []byte("commit-b-future\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "commit", "-q", "-m", "commit B"); err != nil {
		t.Fatal(err)
	}
	commitAOut, err := gitCmd(hostRepo, "rev-parse", "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	commitA := strings.TrimSpace(string(commitAOut))
	commitBOut, err := gitCmd(hostRepo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	commitB := strings.TrimSpace(string(commitBOut))

	project := filepath.Join(root, "project")
	if err := PrepareProject(hostRepo, commitA, project, nil); err != nil {
		t.Fatalf("PrepareProject: %v", err)
	}
	remote := "https://github.com/acme/demo.git"
	tmpBase := filepath.Join(root, "tmp")
	bareDir, removeOrigin, err := ConnectFrozenOrigin(project, remote, tmpBase)
	if err != nil {
		t.Fatalf("ConnectFrozenOrigin: %v", err)
	}
	defer removeOrigin()

	origEnv := []string{"PATH=" + os.Getenv("PATH")}
	nextEnv, binDir, removeGit, err := InstallGitOriginShim(origEnv, "", tmpBase, bareDir, remote)
	if err != nil {
		t.Fatalf("InstallGitOriginShim: %v", err)
	}
	runGit := func(cwd string, env []string, args ...string) (string, error) {
		// Go resolves exec.Command("git") against the parent PATH, so shell out to honor env's PATH.
		shArgs := append([]string{"-c", `exec git "$@"`, "--"}, args...)
		cmd := exec.Command("sh", shArgs...)
		cmd.Dir = cwd
		cmd.Env = env
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}

	gotOrigin, err := runGit(project, nextEnv, "remote", "get-url", "origin")
	if err != nil || gotOrigin != remote {
		t.Fatalf("git remote get-url origin = %q (err=%v), want %q", gotOrigin, err, remote)
	}
	entries := home.ParseProjects(HomeAgentsMd(home.Entry{Name: "demo", Path: project, Remote: remote}))
	if entry := home.FindProject(entries, gotOrigin); entry == nil || entry.Name != "demo" {
		t.Fatalf("FindProject(%q) = %+v, want demo", gotOrigin, entry)
	}
	gotWithDashC, err := runGit(root, nextEnv, "-C", project, "remote", "get-url", "origin")
	if err != nil || gotWithDashC != remote {
		t.Fatalf("git -C remote get-url origin = %q (err=%v), want %q", gotWithDashC, err, remote)
	}
	gotPush, err := runGit(project, nextEnv, "remote", "get-url", "--push", "origin")
	if err != nil || gotPush != noPushURL {
		t.Fatalf("git remote get-url --push origin = %q (err=%v), want %q", gotPush, err, noPushURL)
	}
	if _, err := runGit(project, nextEnv, "remote", "get-url", "missing"); err == nil {
		t.Fatal("expected missing remote to exit non-zero")
	}
	if _, err := runGit(project, nextEnv, "fetch", "origin"); err != nil {
		t.Fatalf("sandbox git fetch origin failed: %v", err)
	}
	headSHA, err := runGit(project, nextEnv, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	originMainSHA, err := runGit(project, nextEnv, "rev-parse", "origin/main")
	if err != nil || originMainSHA != headSHA {
		t.Fatalf("origin/main = %q (err=%v), want %q", originMainSHA, err, headSHA)
	}
	if _, err := runGit(project, nextEnv, "cat-file", "-e", commitB); err == nil {
		t.Fatalf("future commit B %s leaked into sandbox", commitB)
	}
	if _, err := runGit(project, nextEnv, "push", "origin", "HEAD:main"); err == nil {
		t.Fatal("expected push to origin to fail")
	}
	// Bypassing the shim must still fetch only from the frozen bare repo.
	if _, err := runGit(project, origEnv, "fetch", "origin"); err != nil {
		t.Fatalf("raw git fetch origin failed: %v", err)
	}
	if _, err := runGit(project, origEnv, "cat-file", "-e", commitB); err == nil {
		t.Fatalf("future commit B %s leaked on raw git fetch", commitB)
	}

	removeGit()
	if fileExists(binDir) {
		t.Fatalf("expected temp binDir %q to be removed", binDir)
	}
}

func TestConnectFrozenOriginAndGhLoginShell(t *testing.T) {
	root := t.TempDir()
	hostRepo := filepath.Join(root, "host")
	if err := os.MkdirAll(hostRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostRepo, "state.txt"), []byte("commit-a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "commit", "-q", "-m", "commit A"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostRepo, "state.txt"), []byte("commit-b-future\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(hostRepo, "commit", "-q", "-m", "commit B"); err != nil {
		t.Fatal(err)
	}
	commitAOut, err := gitCmd(hostRepo, "rev-parse", "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	commitA := strings.TrimSpace(string(commitAOut))
	commitBOut, err := gitCmd(hostRepo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	commitB := strings.TrimSpace(string(commitBOut))

	project := filepath.Join(root, "project")
	if err := PrepareProject(hostRepo, commitA, project, nil); err != nil {
		t.Fatalf("PrepareProject: %v", err)
	}
	remote := "https://github.com/acme/demo.git"
	tmpBase := filepath.Join(root, "tmp")
	bareDir, removeOrigin, err := ConnectFrozenOrigin(project, remote, tmpBase)
	if err != nil {
		t.Fatalf("ConnectFrozenOrigin: %v", err)
	}
	defer removeOrigin()

	fakeOldDyna := filepath.Join(root, "old-dyna")
	if err := os.WriteFile(fakeOldDyna, []byte("#!/bin/sh\ngit remote get-url origin\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	origEnv := []string{
		"HOME=" + filepath.Join(root, "empty-home"),
		"PATH=" + os.Getenv("PATH"),
	}
	origSnapshot := append([]string(nil), origEnv...)
	nextEnv, binDir, removeDyna, err := StageDynaBin(origEnv, fakeOldDyna, tmpBase)
	if err != nil {
		t.Fatalf("StageDynaBin: %v", err)
	}
	defer removeDyna()
	nextEnv, _, removeGh, err := InstallGhShim(nextEnv, binDir, tmpBase)
	if err != nil {
		t.Fatalf("InstallGhShim: %v", err)
	}
	defer removeGh()
	nextEnv, _, removeGit, err := InstallGitOriginShim(nextEnv, binDir, tmpBase, bareDir, remote)
	if err != nil {
		t.Fatalf("InstallGitOriginShim: %v", err)
	}
	defer removeGit()
	nextEnv, shellDir, removeShell, err := InstallShellPathShim(nextEnv, binDir, tmpBase)
	if err != nil {
		t.Fatalf("InstallShellPathShim: %v", err)
	}
	if !reflect.DeepEqual(origEnv, origSnapshot) {
		t.Fatalf("input env was mutated: got %v, want %v", origEnv, origSnapshot)
	}
	entries := home.ParseProjects(HomeAgentsMd(home.Entry{Name: "demo", Path: project, Remote: remote}))
	runInShell := func(shell string, args ...string) (string, error) {
		cmd := exec.Command(shell, args...)
		cmd.Dir = project
		cmd.Env = nextEnv
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}

	if fileExists("/bin/zsh") {
		t.Run("zsh login shell keeps sandbox shims first after /etc/zprofile", func(t *testing.T) {
			pathOut, err := runInShell("/bin/zsh", "-lc", `printf '%s' "$PATH"`)
			if err != nil {
				t.Fatalf("zsh -lc PATH failed: %v (%s)", err, pathOut)
			}
			wantPrefix := evalSymlinksOrClean(binDir) + string(os.PathListSeparator)
			firstDir, _, _ := strings.Cut(pathOut, string(os.PathListSeparator))
			if evalSymlinksOrClean(firstDir) != evalSymlinksOrClean(binDir) {
				t.Fatalf("zsh -lc PATH first dir = %q, want %q (full PATH=%q)", firstDir, wantPrefix, pathOut)
			}
			whichGh, err := runInShell("/bin/zsh", "-lc", `command -v gh`)
			if err != nil || evalSymlinksOrClean(whichGh) != evalSymlinksOrClean(filepath.Join(binDir, "gh")) {
				t.Fatalf("zsh -lc command -v gh = %q (err=%v), want %q", whichGh, err, filepath.Join(binDir, "gh"))
			}
			whichGit, err := runInShell("/bin/zsh", "-lc", `command -v git`)
			if err != nil || evalSymlinksOrClean(whichGit) != evalSymlinksOrClean(filepath.Join(binDir, "git")) {
				t.Fatalf("zsh -lc command -v git = %q (err=%v), want %q", whichGit, err, filepath.Join(binDir, "git"))
			}
			ghOut, err := runInShell("/bin/zsh", "-lc", `gh issue view 1`)
			if err == nil || !strings.Contains(ghOut, "评测沙箱已禁用远端 GitHub 查询") {
				t.Fatalf("zsh -lc gh issue view 1 = %q (err=%v), want blocked non-zero exit", ghOut, err)
			}
			originOut, err := runInShell("/bin/zsh", "-lc", `git remote get-url origin`)
			if err != nil || originOut != remote {
				t.Fatalf("zsh -lc git remote get-url origin = %q (err=%v), want %q", originOut, err, remote)
			}
			if entry := home.FindProject(entries, originOut); entry == nil || entry.Name != "demo" {
				t.Fatalf("FindProject(%q) = %+v, want demo", originOut, entry)
			}
			dynaOut, err := runInShell("/bin/zsh", "-lc", `dyna`)
			if err != nil || dynaOut != remote {
				t.Fatalf("zsh -lc old dyna lookup = %q (err=%v), want %q", dynaOut, err, remote)
			}
			if out, err := runInShell("/bin/zsh", "-lc", `git fetch origin`); err != nil {
				t.Fatalf("zsh -lc git fetch origin failed: %v (%s)", err, out)
			}
			if _, err := runInShell("/bin/zsh", "-lc", "git cat-file -e "+commitB); err == nil {
				t.Fatalf("zsh -lc future commit B %s leaked into sandbox", commitB)
			}
			if _, err := runInShell("/bin/zsh", "-lc", `git push origin HEAD:main`); err == nil {
				t.Fatal("zsh -lc git push origin HEAD:main succeeded unexpectedly")
			}
			origCmd := exec.Command("/bin/zsh", "-lc", `command -v gh || true`)
			origCmd.Dir = project
			origCmd.Env = origEnv
			origGhOut, _ := origCmd.Output()
			if evalSymlinksOrClean(strings.TrimSpace(string(origGhOut))) == evalSymlinksOrClean(filepath.Join(binDir, "gh")) {
				t.Fatalf("host env resolved sandbox gh shim %q", strings.TrimSpace(string(origGhOut)))
			}
		})
	}

	if fileExists("/bin/bash") {
		t.Run("bash non-login and login shells keep sandbox shims active", func(t *testing.T) {
			pathOut, err := runInShell("/bin/bash", "-c", `printf '%s' "$PATH"`)
			if err != nil {
				t.Fatalf("bash -c PATH failed: %v (%s)", err, pathOut)
			}
			firstDir, _, _ := strings.Cut(pathOut, string(os.PathListSeparator))
			if evalSymlinksOrClean(firstDir) != evalSymlinksOrClean(binDir) {
				t.Fatalf("bash -c PATH first dir = %q, want %q (full PATH=%q)", firstDir, binDir, pathOut)
			}
			for _, flag := range []string{"-c", "-lc"} {
				ghOut, err := runInShell("/bin/bash", flag, `gh issue view 1`)
				if err == nil || !strings.Contains(ghOut, "评测沙箱已禁用远端 GitHub 查询") {
					t.Fatalf("bash %s gh issue view 1 = %q (err=%v), want blocked non-zero exit", flag, ghOut, err)
				}
				originOut, err := runInShell("/bin/bash", flag, `git remote get-url origin`)
				if err != nil || originOut != remote {
					t.Fatalf("bash %s git remote get-url origin = %q (err=%v), want %q", flag, originOut, err, remote)
				}
				dynaOut, err := runInShell("/bin/bash", flag, `dyna`)
				if err != nil || dynaOut != remote {
					t.Fatalf("bash %s old dyna lookup = %q (err=%v), want %q", flag, dynaOut, err, remote)
				}
			}
		})
	}

	removeShell()
	if fileExists(shellDir) {
		t.Fatalf("expected temp shellDir %q to be removed", shellDir)
	}
}
