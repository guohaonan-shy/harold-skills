package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A multi-repository issue: a worktree of home on issue/7-cross, the code repositories api and web embedded in
// it by `embed`, and `remove` taking all of them down together.

type multi struct {
	home, api, web string // main checkouts, each pushed to its own bare origin
	ws             string // the worktree of home on issue/7-cross
	spec           string // the spec in the workspace
}

// repoAt makes <root>/<name> on main with one commit pushed to <root>/<name>.git.
func repoAt(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "init", "-q", "-b", "main")
	sh(t, dir, "config", "user.email", "t@example.com")
	sh(t, dir, "config", "user.name", "T")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "add", "-A")
	sh(t, dir, "commit", "-q", "-m", "init")
	sh(t, root, "init", "-q", "--bare", "-b", "main", dir+".git")
	sh(t, dir, "remote", "add", "origin", dir+".git")
	sh(t, dir, "push", "-q", "-u", "origin", "main")
	return dir
}

func writeFile(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newMulti: home registers the project's 「仓库」 table (api, web); the spec in the workspace lists involved.
func newMulti(t *testing.T, involved ...string) multi {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	root := real(t, t.TempDir())
	m := multi{home: repoAt(t, root, "home"), api: repoAt(t, filepath.Join(root, "code"), "api"), web: repoAt(t, filepath.Join(root, "code"), "web")}
	writeFile(t, filepath.Join(m.home, "projects/app/ISSUE_TRACKER.md"), "# Issue tracker\n\n## 仓库\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n"+
		"| acme/api | "+m.api+" | main | 后端 |\n| acme/web | "+m.web+" | main | 前端 |\n")
	sh(t, m.home, "add", "-A")
	sh(t, m.home, "commit", "-q", "-m", "repos")
	sh(t, m.home, "push", "-q")
	m.ws = filepath.Join(root, "workspaces", "7-cross")
	sh(t, m.home, "worktree", "add", "-q", "-b", "issue/7-cross", m.ws)
	var items strings.Builder
	for _, n := range involved {
		items.WriteString("- " + n + "：改它\n")
	}
	m.spec = filepath.Join(m.ws, "projects/app/docs/spec/cross/cross.md")
	writeFile(t, m.spec, "# cross\n\n## 涉及仓库\n\n"+items.String()+"\n## 方案\n\nx\n")
	sh(t, m.ws, "add", "-A")
	sh(t, m.ws, "commit", "-q", "-m", "spec")
	return m
}

func TestEmbedPutsEachInvolvedRepositoryInTheWorkspaceOnItsBranchAndHomeStaysClean(t *testing.T) {
	m := newMulti(t, "api", "web")
	if _, err := run("embed", m.spec); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"api", "web"} {
		dir := filepath.Join(m.ws, n)
		if got := sh(t, dir, "branch", "--show-current"); got != "issue/7-cross" {
			t.Fatalf("%s on %q", n, got)
		}
		if got := sh(t, dir, "rev-parse", "HEAD"); got != sh(t, dir, "rev-parse", "origin/main") {
			t.Fatalf("%s does not start from its main branch", n)
		}
	}
	if s := sh(t, m.ws, "status", "--porcelain"); s != "" {
		t.Fatal("home's status sees the embedded repositories:", s)
	}
	if s := sh(t, m.home, "status", "--porcelain"); s != "" {
		t.Fatal(s)
	}
	// again: nothing new, the same two
	out, err := run("embed", m.spec)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "\n") != 2 {
		t.Fatal(out)
	}
	if got := strings.Count(sh(t, m.api, "worktree", "list"), "\n"); got != 1 {
		t.Fatal("api has", got+1, "worktrees")
	}
	ex, _ := os.ReadFile(filepath.Join(m.home, ".git", "info", "exclude"))
	if strings.Count(string(ex), "/api/") != 1 {
		t.Fatal(string(ex))
	}
}

func TestEmbedLeavesOutARepositoryTheSpecDoesNotList(t *testing.T) {
	m := newMulti(t, "api")
	if _, err := run("embed", m.spec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.ws, "api", ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.ws, "web")); !os.IsNotExist(err) {
		t.Fatal("web was made:", err)
	}
}

func TestEmbedInHomeItselfOrForARepositoryTheTableLacksMakesNothing(t *testing.T) {
	m := newMulti(t, "api", "mobile")
	if _, err := run("embed", m.spec); err == nil || !strings.Contains(err.Error(), "mobile") {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.ws, "api")); !os.IsNotExist(err) {
		t.Fatal("api was made before the refusal")
	}
	inHome := filepath.Join(m.home, "projects/app/docs/spec/cross/cross.md")
	writeFile(t, inHome, "# cross\n\n## 涉及仓库\n\n- api\n")
	if _, err := run("embed", inHome); err == nil || !strings.Contains(err.Error(), "home 本身") {
		t.Fatal(err)
	}
}

func TestRemoveOfTheWorkspaceRefusesUnpushedCommitsInAnEmbeddedRepositoryThenTakesAllThreeDown(t *testing.T) {
	m := newMulti(t, "api", "web")
	if _, err := run("embed", m.spec); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"api", "web"} {
		dir := filepath.Join(m.ws, n)
		writeFile(t, filepath.Join(dir, "change.txt"), n+"\n")
		sh(t, dir, "add", "-A")
		sh(t, dir, "commit", "-q", "-m", "change "+n)
	}
	_, err := run("remove", m.ws, "--repo", m.home)
	if err == nil || !strings.Contains(err.Error(), "没推上去的提交") || !strings.Contains(err.Error(), "api") {
		t.Fatal(err)
	}
	for _, p := range []string{m.ws, filepath.Join(m.ws, "api"), filepath.Join(m.ws, "web")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal("removed after the refusal:", p)
		}
	}
	// uncommitted work in one of them is refused too, naming it
	writeFile(t, filepath.Join(m.ws, "web", "loose.txt"), "x\n")
	sh(t, filepath.Join(m.ws, "api"), "push", "-q", "-u", "origin", "issue/7-cross")
	if _, err := run("remove", m.ws, "--repo", m.home); err == nil || !strings.Contains(err.Error(), "web") || !strings.Contains(err.Error(), "没提交的改动") {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(m.ws, "web", "loose.txt"))
	sh(t, filepath.Join(m.ws, "web"), "push", "-q", "-u", "origin", "issue/7-cross")

	if _, err := run("remove", m.ws, "--repo", m.home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.ws); !os.IsNotExist(err) {
		t.Fatal("the workspace is still there")
	}
	for _, repo := range []string{m.home, m.api, m.web} {
		if branchExists(t, repo, "issue/7-cross") {
			t.Fatal("branch left in", repo)
		}
		if got := strings.Count(sh(t, repo, "worktree", "list"), "\n"); got != 0 {
			t.Fatal("worktrees left in", repo, sh(t, repo, "worktree", "list"))
		}
	}
}
