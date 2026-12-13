package home_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

// A multi-repository project's issue works in a worktree of home on the issue branch: there `where`, the map's
// 「项目目录：」 line and `commit` go to the worktree's projects/<名字>/, so the issue's spec is committed on the issue
// branch; in home itself nothing changes.

const reposTable = "# Issue tracker\n\nGitHub。\n\n## 仓库\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n" +
	"| acme/api | ~/code/api | main | 后端 |\n| acme/web | ~/code/web | main | 前端 |\n"

// homeWorktree: example-app is a multi-repository project, and home has a worktree on issue/7-cross opened for it.
func homeWorktree(t *testing.T) (world, string) {
	t.Helper()
	w := moved(t, opts{})
	write(t, w.home, "projects/example-app/ISSUE_TRACKER.md", reposTable)
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "repos")
	wt := filepath.Join(w.root, "workspaces", "7-cross")
	gitIn(t, w.home, "worktree", "add", "-q", "-b", "issue/7-cross", wt)
	if err := home.Bind("issue/7-cross", "example-app", func(k string) string {
		return map[string]string{"IDEA_LOOP_HOME": w.home, "HOME": w.root}[k]
	}); err != nil {
		t.Fatal(err)
	}
	return w, wt
}

func whereOf(t *testing.T, r result) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(r.out), &v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, r.out)
	}
	return v
}

func TestWhereInAWorktreeOfHomeIsTheWorktreesProjectDirectoryAndInHomeItIsHomes(t *testing.T) {
	w, wt := homeWorktree(t)
	got := whereOf(t, w.run(wt, "home", "where").ok(t))
	if got["projectDir"] != filepath.Join(wt, "projects", "example-app") || got["docs"] != filepath.Join(wt, docsRel) {
		t.Fatal(got)
	}
	if got := whereOf(t, w.run(wt, "home", "where", "--project", "example-app").ok(t)); got["projectDir"] != filepath.Join(wt, "projects", "example-app") {
		t.Fatal("--project in the worktree:", got)
	}
	if got := whereOf(t, w.run(w.home, "home", "where", "--project", "example-app").ok(t)); got["projectDir"] != filepath.Join(w.home, "projects", "example-app") {
		t.Fatal("home itself:", got)
	}
	if got := whereOf(t, w.run(w.code, "home", "where").ok(t)); got["projectDir"] != filepath.Join(w.home, "projects", "example-app") {
		t.Fatal("the code repository:", got)
	}
}

func TestTheMapInAWorktreeOfHomeNamesTheWorktreesProjectDirectory(t *testing.T) {
	w, wt := homeWorktree(t)
	if r := w.run(wt, "home", "map").ok(t); !strings.HasPrefix(r.out, "项目目录："+filepath.Join(wt, "projects", "example-app")+"\n") {
		t.Fatal(r.out)
	}
	if r := w.run(w.code, "home", "map").ok(t); !strings.HasPrefix(r.out, "项目目录："+filepath.Join(w.home, "projects", "example-app")+"\n") {
		t.Fatal("the code repository:", r.out)
	}
}

func TestCommitInAWorktreeOfHomeLandsOnTheIssueBranchAndHomesMainBranchIsUntouched(t *testing.T) {
	w, wt := homeWorktree(t)
	before := gitIn(t, w.home, "rev-parse", "main")
	write(t, wt, docsRel+"/spec/cross/cross.md", "# cross\n")
	r := w.run(wt, "home", "commit", "docs(spec): cross", docsRel+"/spec/cross/cross.md").ok(t)
	if !strings.Contains(r.out, "已提交到 home") {
		t.Fatal(r.out)
	}
	if got := filesOf(t, wt, "issue/7-cross"); len(got) != 1 || got[0] != docsRel+"/spec/cross/cross.md" {
		t.Fatal(got)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("home's main branch moved")
	}
	if s := gitIn(t, wt, "status", "--porcelain"); s != "" {
		t.Fatal(s)
	}
}

func TestCommitMixingHomeAndAWorktreeOfHomeIsRefused(t *testing.T) {
	w, wt := homeWorktree(t)
	write(t, wt, docsRel+"/a.md", "x\n")
	write(t, w.home, "memory/b.md", "x\n")
	r := w.run(wt, "home", "commit", "mixed", docsRel+"/a.md", filepath.Join(w.home, "memory", "b.md"))
	if r.code == 0 || !strings.Contains(r.err, "一次只提交 home 的一个 checkout") {
		t.Fatalf("exit %d: %s%s", r.code, r.out, r.err)
	}
	// memory goes to home itself, from wherever the session is
	w.run(wt, "home", "commit", "memory", filepath.Join(w.home, "memory", "b.md")).ok(t)
	if got := filesOf(t, w.home, "main"); len(got) != 1 || got[0] != "memory/b.md" {
		t.Fatal(got)
	}
}

func TestIssuesOfTheWorktreesDocsAreTheProjectInThatWorktree(t *testing.T) {
	w, wt := homeWorktree(t)
	env := func(k string) string { return map[string]string{"IDEA_LOOP_HOME": w.home, "HOME": w.root}[k] }
	f := home.LocateByDocs(filepath.Join(wt, docsRel), env)
	if !f.OK || f.Project != "example-app" || f.Docs != filepath.Join(wt, docsRel) {
		t.Fatalf("%+v", f)
	}
}

func TestAWorktreeOfHomeNobodyBoundIsTheOnlyMultiRepositoryProjectOrAsksForTheName(t *testing.T) {
	w, _ := homeWorktree(t)
	other := filepath.Join(w.root, "workspaces", "loose")
	gitIn(t, w.home, "worktree", "add", "-q", "-b", "loose", other)
	if got := whereOf(t, w.run(other, "home", "where").ok(t)); got["project"] != "example-app" {
		t.Fatal(got)
	}
	write(t, w.home, "projects/other-app/ISSUE_TRACKER.md", reposTable)
	write(t, w.home, "projects/other-app/docs/index.md", "# docs\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "second multi-repository project")
	gitIn(t, other, "merge", "-q", "main")
	if r := w.run(other, "home", "where"); r.code == 0 || !strings.Contains(r.err, "--project") {
		t.Fatalf("exit %d: %s%s", r.code, r.out, r.err)
	}
}
