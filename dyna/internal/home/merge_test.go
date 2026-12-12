package home_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// When a multi-repository project's issue closes, home's issue branch (where the issue's spec, design and tickets
// were committed) is merged into home's main branch and pushed: fast-forward when it can, a merge commit otherwise;
// a conflict in docs/spec/index.md only is settled by writing the index again from the specs, any other conflict
// stops with main where it was and the conflicting files named.

func envOf(w world) home.Env {
	return func(k string) string { return map[string]string{"IDEA_LOOP_HOME": w.home, "HOME": w.root}[k] }
}

const specDocs = "projects/example-app/docs"

// addSpec writes a spec in the checkout dir and docs/spec/index.md rewritten from the specs there, and commits both.
func addSpec(t *testing.T, dir, slug string) {
	t.Helper()
	write(t, dir, specDocs+"/spec/"+slug+"/"+slug+".md", "---\ntitle: "+slug+"\nsummary: "+slug+" 的一句话\n---\n\n# "+slug+"\n")
	if err := spec.Reindex(filepath.Join(dir, specDocs)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "spec "+slug)
}

// withOrigin gives home a bare origin holding its main branch.
func withOrigin(t *testing.T, w world) string {
	t.Helper()
	bare := filepath.Join(w.root, "home-origin.git")
	gitIn(t, w.root, "init", "-q", "--bare", "-b", "main", bare)
	gitIn(t, w.home, "remote", "add", "origin", bare)
	gitIn(t, w.home, "push", "-q", "-u", "origin", "main")
	return bare
}

func TestClosingMergesTheIssueBranchIntoHomesMainFastForwardAndPushes(t *testing.T) {
	w, wt := homeWorktree(t)
	bare := withOrigin(t, w)
	addSpec(t, wt, "cross")
	lines, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err != nil {
		t.Fatal(err)
	}
	if gitIn(t, w.home, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "issue/7-cross") {
		t.Fatal("main is not the issue branch's commit:", lines)
	}
	if gitIn(t, bare, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "main") {
		t.Fatal("not pushed:", lines)
	}
	if !strings.Contains(readFile(t, filepath.Join(w.home, specDocs, "spec", "index.md")), "[[cross]]") {
		t.Fatal("index in home lacks the spec")
	}
	if !strings.Contains(strings.Join(lines, "\n"), "快进") {
		t.Fatal(lines)
	}
}

func TestClosingMakesAMergeCommitWhenHomesMainMovedOn(t *testing.T) {
	w, wt := homeWorktree(t)
	addSpec(t, wt, "cross")
	write(t, w.home, "memory/MEMORY.md", "- a memory\n")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "memory")
	lines, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err != nil {
		t.Fatal(err)
	}
	parents := strings.Fields(gitIn(t, w.home, "log", "-1", "--format=%P", "main"))
	if len(parents) != 2 {
		t.Fatal("not a merge commit:", parents, lines)
	}
	if _, err := os.Stat(filepath.Join(w.home, specDocs, "spec", "cross", "cross.md")); err != nil {
		t.Fatal("the spec is not in home:", err)
	}
	if _, err := os.Stat(filepath.Join(w.home, "memory", "MEMORY.md")); err != nil {
		t.Fatal("main's own commit lost:", err)
	}
}

func TestAConflictInTheSpecIndexOnlyIsSettledByWritingTheIndexAgain(t *testing.T) {
	w, wt := homeWorktree(t)
	addSpec(t, wt, "cross")
	addSpec(t, w.home, "other") // main gets another spec meanwhile: both sides changed the index's table
	if _, err := home.MergeIssueBranch("example-app", 7, envOf(w)); err != nil {
		t.Fatal(err)
	}
	index := readFile(t, filepath.Join(w.home, specDocs, "spec", "index.md"))
	if !strings.Contains(index, "[[cross]]") || !strings.Contains(index, "[[other]]") || strings.Contains(index, "<<<<<<<") {
		t.Fatal(index)
	}
	if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
		t.Fatal("home left unclean:", st)
	}
	if len(strings.Fields(gitIn(t, w.home, "log", "-1", "--format=%P", "main"))) != 2 {
		t.Fatal("not merged")
	}
}

func TestAnyOtherConflictStopsWithMainUntouchedAndNamesTheFiles(t *testing.T) {
	w, wt := homeWorktree(t)
	write(t, wt, "projects/example-app/AGENTS.md", "# 分支上改的地图\n")
	gitIn(t, wt, "commit", "-q", "-am", "map on the branch")
	write(t, w.home, "projects/example-app/AGENTS.md", "# 主分支上改的地图\n")
	gitIn(t, w.home, "commit", "-q", "-am", "map on main")
	before := gitIn(t, w.home, "rev-parse", "main")
	_, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err == nil || !strings.Contains(err.Error(), "projects/example-app/AGENTS.md") {
		t.Fatal("want a stop naming the file, got", err)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved")
	}
	if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
		t.Fatal("merge left half done:", st)
	}
}

func TestNoIssueBranchOfTheProjectMeansNothingToMerge(t *testing.T) {
	w, _ := homeWorktree(t)
	before := gitIn(t, w.home, "rev-parse", "main")
	lines, err := home.MergeIssueBranch("example-app", 8, envOf(w)) // #8 has no branch
	if err != nil || len(lines) != 0 {
		t.Fatal(lines, err)
	}
	lines, err = home.MergeIssueBranch("other-app", 7, envOf(w)) // issue/7-cross is example-app's
	if err != nil || len(lines) != 0 {
		t.Fatal(lines, err)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved")
	}
}

func TestAnIssueBranchLeftOnlyOnOriginIsMergedWhenItHoldsTheProjectsKnowledge(t *testing.T) {
	w, wt := homeWorktree(t)
	bare := withOrigin(t, w)
	addSpec(t, wt, "cross")
	gitIn(t, wt, "push", "-q", "origin", "issue/7-cross")
	gitIn(t, w.home, "worktree", "remove", wt)
	gitIn(t, w.home, "branch", "-D", "issue/7-cross") // a session cleaned up before the issue closed
	if _, err := home.MergeIssueBranch("other-app", 7, envOf(w)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.home, specDocs, "spec", "cross")); err == nil {
		t.Fatal("other-app's close merged example-app's branch")
	}
	lines, err := home.MergeIssueBranch("example-app", 7, envOf(w))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(w.home, specDocs, "spec", "index.md")), "[[cross]]") {
		t.Fatal("not merged from origin:", lines)
	}
	if gitIn(t, bare, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "main") {
		t.Fatal("not pushed:", lines)
	}
}
