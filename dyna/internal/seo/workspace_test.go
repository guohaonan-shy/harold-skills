package seo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mapEnv(m map[string]string) Env {
	return func(k string) string { return m[k] }
}

func writeFile(t *testing.T, p, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestResolveWorkspaceDefaultsToDotSeoExpertWithEmptyHome(t *testing.T) {
	homeDir := t.TempDir()
	ws, err := ResolveWorkspace(mapEnv(map[string]string{"HOME": homeDir}))
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(homeDir, ".seo-expert")
	if ws.WorkspaceDir != wantDir || ws.Source != "default" || ws.ProjectsDir != filepath.Join(wantDir, "projects") || ws.ConfigPath != filepath.Join(wantDir, "config.json") {
		t.Fatalf("unexpected default workspace: %+v", ws)
	}
}

func TestResolveWorkspaceConfigOverridesDefaultAndEnvOverridesConfig(t *testing.T) {
	homeDir := t.TempDir()
	customCfgDir := filepath.Join(homeDir, "my-seo-data")
	envDir := filepath.Join(homeDir, "env-seo-data")

	writeFile(t, filepath.Join(homeDir, ".seo-expert", "config.json"), `{"workspaceDir":"~/my-seo-data"}`+"\n")

	ws, err := ResolveWorkspace(mapEnv(map[string]string{"HOME": homeDir}))
	if err != nil {
		t.Fatal(err)
	}
	if ws.WorkspaceDir != customCfgDir || ws.Source != "config" {
		t.Fatalf("config should override default: %+v", ws)
	}

	wsEnv, err := ResolveWorkspace(mapEnv(map[string]string{"HOME": homeDir, EnvHome: envDir}))
	if err != nil {
		t.Fatal(err)
	}
	if wsEnv.WorkspaceDir != envDir || wsEnv.Source != "env" {
		t.Fatalf("SEO_EXPERT_HOME should override config.json: %+v", wsEnv)
	}
}

func TestLocateProjectReadsCustomRecordsDirOrDefaultsToRecords(t *testing.T) {
	homeDir := t.TempDir()
	customDir := filepath.Join(homeDir, "home")
	if _, err := SaveWorkspaceDir(customDir, mapEnv(map[string]string{"HOME": homeDir})); err != nil {
		t.Fatal(err)
	}
	env := mapEnv(map[string]string{"HOME": homeDir})

	// Project without 记录目录 → defaults to records
	writeFile(t, filepath.Join(customDir, "projects", "site-a", "SEO.md"), "## 站点\n- 域名：`a.example`\n")
	resA, err := LocateProject("", "site-a", env)
	if err != nil {
		t.Fatal(err)
	}
	wantDirA := filepath.Join(customDir, "projects", "site-a")
	if resA.ProjectDir != wantDirA || resA.SeoMd != filepath.Join(wantDirA, "SEO.md") || resA.RecordsDir != filepath.Join(wantDirA, "records") {
		t.Fatalf("unexpected site-a: %+v", resA)
	}

	// Project with 记录目录：`docs/records` → overrides default
	writeFile(t, filepath.Join(customDir, "projects", "site-b", "SEO.md"), "## 站点\n- 域名：`b.example`\n- 记录目录：`docs/records`\n")
	resB, err := LocateProject("", "site-b", env)
	if err != nil {
		t.Fatal(err)
	}
	wantDirB := filepath.Join(customDir, "projects", "site-b")
	if resB.RecordsDir != filepath.Join(wantDirB, "docs", "records") {
		t.Fatalf("expected docs/records, got %q", resB.RecordsDir)
	}
}

func TestRegisterAndLocateProjectByRepoSubdirAndGitRemoteWorktree(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	homeDir := filepath.Join(base, "u")
	repo := filepath.Join(base, "repo")
	wt := filepath.Join(base, "repo-wt")
	env := mapEnv(map[string]string{"HOME": homeDir})

	if err := os.MkdirAll(filepath.Join(repo, "apps", "site"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "init", "-q", "-b", "main")
	gitRun(t, repo, "remote", "add", "origin", "git@github.com:acme/cookbook.git")
	writeFile(t, filepath.Join(repo, "README.md"), "hi\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "init")
	gitRun(t, repo, "worktree", "add", "-q", "-b", "feat", wt)

	reg, err := RegisterProject("cookbook", repo, "", env)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Project != "cookbook" || reg.Repo != repo {
		t.Fatalf("unexpected register result: %+v", reg)
	}

	// Lookup from repo subdirectory
	sub, err := LocateProject(filepath.Join(repo, "apps", "site"), "", env)
	if err != nil || sub.Project != "cookbook" {
		t.Fatalf("subdir lookup failed: %+v %v", sub, err)
	}

	// Lookup from a separate worktree sharing the same origin remote
	fromWT, err := LocateProject(wt, "", env)
	if err != nil || fromWT.Project != "cookbook" {
		t.Fatalf("worktree remote lookup failed: %+v %v", fromWT, err)
	}

	// Unregistered directory returns workspace info with empty project
	other := filepath.Join(base, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	unmatched, err := LocateProject(other, "", env)
	if err != nil || unmatched.Project != "" || unmatched.WorkspaceDir != filepath.Join(homeDir, ".seo-expert") {
		t.Fatalf("unmatched lookup: %+v %v", unmatched, err)
	}

	// ListProjects includes cookbook
	list, err := ListProjects(env)
	if err != nil || len(list) != 1 || list[0].Name != "cookbook" || list[0].Remote != "github.com/acme/cookbook" {
		t.Fatalf("list: %+v %v", list, err)
	}
}

func TestNormalizeRemoteHandlesSSHAndHTTPS(t *testing.T) {
	for raw, want := range map[string]string{
		"git@github.com:Acme/Site.git":          "github.com/acme/site",
		"https://github.com/Acme/Site.git":      "github.com/acme/site",
		"https://github.com/Acme/Site/":         "github.com/acme/site",
		"ssh://git@github.com/Acme/Site.git":    "github.com/acme/site",
		"https://user@github.com/Acme/Site.git": "github.com/acme/site",
	} {
		if got := normalizeRemote(raw); got != want {
			t.Errorf("%q -> %q, want %q", raw, got, want)
		}
	}
}

func TestResolveWorkspaceRejectsInvalidConfigJSON(t *testing.T) {
	homeDir := t.TempDir()
	writeFile(t, filepath.Join(homeDir, ".seo-expert", "config.json"), "{bad json")
	if _, err := ResolveWorkspace(mapEnv(map[string]string{"HOME": homeDir})); err == nil || !strings.Contains(err.Error(), "读不懂") {
		t.Fatalf("expected parse error, got %v", err)
	}
}
