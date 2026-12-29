package home_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

// An issue closed without `dyna issues set` / `reconcile` (Linear's integration or MCP closed it) still has its
// knowledge on home's issue branch: `dyna home merge-issue <号>` merges it, the same way the close does, and is what
// a person reruns after resolving a conflict the merge stopped on.

func TestMergeIssueMergesTheBranchAndARerunDoesNothing(t *testing.T) {
	w, wt := homeWorktree(t)
	bare := withOrigin(t, w)
	addSpec(t, wt, "cross")
	out := w.run(w.home, "home", "merge-issue", "7", "--project", "example-app").ok(t).out
	if !strings.Contains(out, "快进") || !strings.Contains(out, "已推送到 origin") {
		t.Fatal(out)
	}
	if !strings.Contains(readFile(t, filepath.Join(w.home, specDocs, "spec", "index.md")), "[[cross]]") {
		t.Fatal("index in home lacks the spec:", out)
	}
	if gitIn(t, bare, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "main") {
		t.Fatal("not pushed:", out)
	}
	before := gitIn(t, w.home, "rev-parse", "main")
	again := w.run(wt, "home", "merge-issue", "#7").ok(t).out // from the issue's worktree, the project is its own
	if !strings.Contains(again, "不用再合") || strings.Contains(again, "推送") {
		t.Fatal("a rerun did something:", again)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("a rerun moved main")
	}
}

func TestMergeIssueTakesALinearKey(t *testing.T) {
	w := moved(t, opts{})
	write(t, w.home, "projects/example-app/ISSUE_TRACKER.md", reposTable)
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "repos")
	wt := filepath.Join(w.root, "workspaces", "ENG-12-cross")
	gitIn(t, w.home, "worktree", "add", "-q", "-b", "issue/ENG-12-cross", wt)
	if err := home.Bind("issue/ENG-12-cross", "example-app", envOf(w)); err != nil {
		t.Fatal(err)
	}
	addSpec(t, wt, "cross")
	out := w.run(w.home, "home", "merge-issue", "ENG-12", "--project", "example-app").ok(t).out
	if gitIn(t, w.home, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "issue/ENG-12-cross") {
		t.Fatal("not merged:", out)
	}
}

func TestAfterAConflictStopThePersonResolvesInHomeAndTheRerunCommitsAndPushes(t *testing.T) {
	w, wt := homeWorktree(t)
	bare := withOrigin(t, w)
	write(t, wt, "projects/example-app/AGENTS.md", "# 分支上改的地图\n")
	gitIn(t, wt, "commit", "-q", "-am", "map on the branch")
	write(t, w.home, "projects/example-app/AGENTS.md", "# 主分支上改的地图\n")
	gitIn(t, w.home, "commit", "-q", "-am", "map on main")
	before := gitIn(t, w.home, "rev-parse", "main")

	stopped := w.run(w.home, "home", "merge-issue", "7", "--project", "example-app")
	if stopped.code == 0 || !strings.Contains(stopped.all(), "projects/example-app/AGENTS.md") || !strings.Contains(stopped.all(), "dyna home merge-issue 7 --project example-app") {
		t.Fatalf("want a stop naming the file and the rerun, got %d %s", stopped.code, stopped.all())
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved on a stop")
	}

	// the person merges in home and leaves a conflict unresolved: the rerun says so and commits nothing
	gitMayFail(w.home, "merge", "issue/7-cross")
	if r := w.run(w.home, "home", "merge-issue", "7", "--project", "example-app"); r.code == 0 || !strings.Contains(r.all(), "冲突还没解完") {
		t.Fatalf("want a stop on the unresolved file, got %d %s", r.code, r.all())
	}
	// staging a file that still has conflict markers is refused too
	write(t, w.home, "projects/example-app/AGENTS.md", "# 标题\n<<<<<<< HEAD\nmain\n=======\nbranch\n>>>>>>> issue/7-cross\n")
	gitIn(t, w.home, "add", "projects/example-app/AGENTS.md")
	if r := w.run(w.home, "home", "merge-issue", "7", "--project", "example-app"); r.code == 0 || !strings.Contains(r.all(), "projects/example-app/AGENTS.md:2、4、6") || !strings.Contains(r.all(), "未解决的冲突标记") {
		t.Fatalf("want a stop on staged conflict markers, got %d %s", r.code, r.all())
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved when staged conflict markers were refused")
	}
	write(t, w.home, "projects/example-app/AGENTS.md", "# 两边合起来的地图\n")
	gitIn(t, w.home, "add", "projects/example-app/AGENTS.md")
	out := w.run(w.home, "home", "merge-issue", "7", "--project", "example-app").ok(t).out
	if len(strings.Fields(gitIn(t, w.home, "log", "-1", "--format=%P", "main"))) != 2 {
		t.Fatal("not a merge commit:", out)
	}
	if st := gitIn(t, w.home, "status", "--porcelain"); st != "" {
		t.Fatal("home left unclean:", st)
	}
	if gitIn(t, bare, "rev-parse", "main") != gitIn(t, w.home, "rev-parse", "main") {
		t.Fatal("not pushed:", out)
	}
}

func TestMergeIssueInASingleRepositoryProjectLeavesHomesBranchesAlone(t *testing.T) {
	w := moved(t, opts{}) // no 「仓库」 table
	gitIn(t, w.home, "branch", "issue/7-cross")
	write(t, w.home, "projects/example-app/notes.md", "on a branch\n")
	gitIn(t, w.home, "checkout", "-q", "issue/7-cross")
	gitIn(t, w.home, "add", "-A")
	gitIn(t, w.home, "commit", "-q", "-m", "branch")
	gitIn(t, w.home, "checkout", "-q", "main")
	before := gitIn(t, w.home, "rev-parse", "main")
	out := w.run(w.home, "home", "merge-issue", "7", "--project", "example-app").ok(t).out
	if !strings.Contains(out, "单仓库") {
		t.Fatal(out)
	}
	if gitIn(t, w.home, "rev-parse", "main") != before {
		t.Fatal("main moved")
	}
	if _, err := os.Stat(filepath.Join(w.home, "projects/example-app/notes.md")); err == nil {
		t.Fatal("the branch was merged")
	}
}

// gitMayFail runs git in dir where a non-zero exit is expected (a merge that conflicts).
func gitMayFail(dir string, args ...string) {
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	_ = cmd.Run()
}

func TestMergeIssueRefusesSomethingThatIsNotAnIssueKey(t *testing.T) {
	w, _ := homeWorktree(t)
	if r := w.run(w.home, "home", "merge-issue", "7/../x", "--project", "example-app"); r.code == 0 {
		t.Fatal("took a non-key:", r.all())
	}
}
