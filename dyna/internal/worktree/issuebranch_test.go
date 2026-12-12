package worktree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A worktree of home opened for a multi-repository project's issue (its branch bound to the project in home's git
// config) holds the issue's spec on its branch until the issue closes and the branch is merged into home's main.
// Removing that worktree deletes the branch, so a branch whose commits are neither on origin nor on main is the only
// copy of that knowledge: remove refuses unless the branch is kept.

func TestRemoveOfAnIssueWorkspaceRefusesToDeleteAnIssueBranchWhoseCommitsAreOnlyThere(t *testing.T) {
	f := newProject(t)
	out, _ := run("add", "50-cross", "--repo", f.main, "--base", "main")
	wt := strings.TrimSpace(out)
	sh(t, f.main, "config", "branch.issue/50-cross.idea-loop-project", "example-app")
	if err := os.WriteFile(filepath.Join(wt, "spec.md"), []byte("spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sh(t, wt, "add", "spec.md")
	sh(t, wt, "commit", "-q", "-m", "spec on the issue branch")

	out, err := run("remove", wt, "--repo", f.main)
	if err == nil || !strings.Contains(err.Error()+out, "issue/50-cross") {
		t.Fatal("want a refusal naming the branch:", err, out)
	}
	if _, err := os.Stat(wt); err != nil || !branchExists(t, f.main, "issue/50-cross") {
		t.Fatal("nothing is removed")
	}

	sh(t, wt, "push", "-q", "origin", "issue/50-cross")
	if out, err := run("remove", wt, "--repo", f.main); err != nil {
		t.Fatal("pushed: removable", err, out)
	}
}

func TestRemoveOfAnIssueWorkspaceKeepingItsBranchIsAllowed(t *testing.T) {
	f := newProject(t)
	out, _ := run("add", "51-cross", "--repo", f.main, "--base", "main")
	wt := strings.TrimSpace(out)
	sh(t, f.main, "config", "branch.issue/51-cross.idea-loop-project", "example-app")
	if err := os.WriteFile(filepath.Join(wt, "spec.md"), []byte("spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sh(t, wt, "add", "spec.md")
	sh(t, wt, "commit", "-q", "-m", "spec on the issue branch")
	if out, err := run("remove", wt, "--repo", f.main, "--keep-branch"); err != nil {
		t.Fatal(err, out)
	}
	if !branchExists(t, f.main, "issue/51-cross") {
		t.Fatal("the branch stays")
	}
}
