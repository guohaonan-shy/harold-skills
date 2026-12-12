//go:build unix

package session_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// `dyna session open --project`: the workspace of a multi-repository project's issue is a worktree of home, on the
// issue branch from home's main branch, and that branch is recorded as the project's; any other project's is a
// worktree of its clone, as before.

// projectHome turns the world's home into a git repository that registers project app (clone at clone); with
// multi, app's ISSUE_TRACKER.md has the 「仓库」 table.
func projectHome(t *testing.T, w *world, multi bool) (homeDir, clone string) {
	t.Helper()
	homeDir = w.env["IDEA_LOOP_HOME"]
	clone = newRepo(t)
	write(t, filepath.Join(homeDir, "AGENTS.md"), "# 设备\n\n## 项目\n\napp（一个例子）: "+clone+". Clone from https://github.com/acme/app if missing.\n")
	write(t, filepath.Join(homeDir, "projects/app/docs/index.md"), "# docs\n")
	if multi {
		write(t, filepath.Join(homeDir, "projects/app/ISSUE_TRACKER.md"), "# Issue tracker\n\n## 仓库\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n| acme/api | /code/api | main | 后端 |\n")
	}
	git(t, homeDir, "init", "-q", "-b", "main")
	git(t, homeDir, "add", "-A")
	git(t, homeDir, "commit", "-q", "-m", "home")
	return homeDir, clone
}

func createCall(t *testing.T, w *world) []string {
	t.Helper()
	for _, c := range w.calls() {
		if len(c) > 1 && c[0] == "worktree" && c[1] == "create" {
			return c
		}
	}
	t.Fatalf("no worktree create: %q", w.calls())
	return nil
}

func TestOpenForAMultiRepositoryProjectMakesTheWorkspaceInHomeAndRecordsTheBranchAsTheProjects(t *testing.T) {
	w := orcaWorld(t)
	homeDir, _ := projectHome(t, w, true)
	w.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/7-cross", "issue/7-cross", "7-cross", "todo")}, 0)
	r := w.dyna(noCwd, "session", "open", "--project", "app", "--name", "7-cross", "--branch", "issue/7-cross", "--base", "origin/develop", "--json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	got := strings.Join(createCall(t, w), " ")
	if !strings.Contains(got, "--repo path:"+homeDir+" ") || !strings.Contains(got, "--branch issue/7-cross --base-branch main ") {
		t.Fatal(got)
	}
	if p := git(t, homeDir, "config", "--get", "branch.issue/7-cross.idea-loop-project"); p != "app" {
		t.Fatal(p)
	}
}

func TestOpenForAOneRepositoryProjectMakesTheWorkspaceInItsClone(t *testing.T) {
	w := orcaWorld(t)
	_, clone := projectHome(t, w, false)
	w.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/7-one", "issue/7-one", "7-one", "todo")}, 0)
	r := w.dyna(noCwd, "session", "open", "--project", "app", "--name", "7-one", "--branch", "issue/7-one", "--base", "origin/main", "--json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := strings.Join(createCall(t, w), " "); !strings.Contains(got, "--repo path:"+clone+" ") || !strings.Contains(got, "--base-branch origin/main ") {
		t.Fatal(got)
	}
}

func TestOpenForAMultiRepositoryProjectWithoutABranchIsRefusedBeforeOrcaIsCalled(t *testing.T) {
	w := orcaWorld(t)
	projectHome(t, w, true)
	r := w.dyna(noCwd, "session", "open", "--project", "app", "--name", "7-cross")
	if r.code == 0 || !strings.Contains(r.stderr, "--branch") || len(w.calls()) != 0 {
		t.Fatalf("%+v %q", r, w.calls())
	}
}
