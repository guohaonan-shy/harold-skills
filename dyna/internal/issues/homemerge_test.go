package issues_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// A multi-repository project's issue keeps its spec on home's issue branch; closing the issue (set done / canceled,
// reconcile's done) merges that branch into home's main branch, so the spec and its line in docs/spec/index.md are
// there afterwards. A one-repository project's close touches no branch of home.

func gitAt(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// homeBranch makes p's home a git repository and gives it a worktree on issue/<n>-cross, opened for example-app,
// whose commit adds the spec `cross` and the index listing it. It returns home.
func homeBranch(t *testing.T, p project, branch string) string {
	t.Helper()
	h := p.env["IDEA_LOOP_HOME"]
	gitAt(t, h, "init", "-q", "-b", "main")
	gitAt(t, h, "config", "user.name", "t")
	gitAt(t, h, "config", "user.email", "t@example.com")
	gitAt(t, h, "config", "commit.gpgsign", "false")
	must(t, os.MkdirAll(filepath.Join(p.docs, "spec"), 0o755))
	must(t, spec.Reindex(p.docs))
	gitAt(t, h, "add", "-A")
	gitAt(t, h, "commit", "-q", "-m", "home")
	wt := filepath.Join(filepath.Dir(h), "workspace")
	gitAt(t, h, "worktree", "add", "-q", "-b", branch, wt)
	must(t, home.Bind(branch, "example-app", func(k string) string { return p.env[k] }))
	docs := filepath.Join(wt, "projects", "example-app", "docs")
	must(t, os.MkdirAll(filepath.Join(docs, "spec", "cross"), 0o755))
	must(t, os.WriteFile(filepath.Join(docs, "spec", "cross", "cross.md"), []byte("---\ntitle: 跨仓库登录\nsummary: 跨仓库登录\n---\n\n# 跨仓库登录\n"), 0o644))
	must(t, spec.Reindex(docs))
	gitAt(t, wt, "add", "-A")
	gitAt(t, wt, "commit", "-q", "-m", "spec cross")
	return h
}

func TestClosingAMultiRepositoryIssueBringsItsSpecFromHomesIssueBranchIntoHomesMain(t *testing.T) {
	p := docsWith(t, nil, str(multiTracker), "")
	h := homeBranch(t, p, "issue/5-cross")
	f := newFake(open(5, "status:in-review"))
	f.prs["o/api"] = []*fPR{pr(1, "Refs o/r#5", "MERGED", false)}
	f.prs["o/web"] = []*fPR{pr(2, "Refs o/r#5", "MERGED", false)}
	r := run(p, f, "set", p.docs, "done", "5")
	eq(t, r.lines(), []string{"#5: in-review → done（关闭，completed）", "home：issue/5-cross 已快进合进 main"})
	if _, err := os.Stat(filepath.Join(p.docs, "spec", "cross", "cross.md")); err != nil {
		t.Fatal("home's main has no spec:", err)
	}
	b, _ := os.ReadFile(filepath.Join(p.docs, "spec", "index.md"))
	mustMatch(t, `\[\[cross\]\]`, string(b))
	eq(t, gitAt(t, h, "rev-parse", "main"), gitAt(t, h, "rev-parse", "issue/5-cross"))
}

func TestReconcileClosingAMultiRepositoryIssueMergesItsHomeBranchAndCancelingDoesToo(t *testing.T) {
	p := docsWith(t, nil, str(multiTracker), "")
	h := homeBranch(t, p, "issue/8-cross")
	f := newFake(open(8, "status:in-review"), open(9, "status:in-progress"))
	f.prs["o/api"] = []*fPR{pr(1, "Refs o/r#8", "MERGED", false)}
	f.prs["o/web"] = []*fPR{pr(2, "Refs o/r#8", "MERGED", false)}
	eq(t, run(p, f, "reconcile", p.docs).lines(), []string{"#8: in-review → done（PR o/api#1、o/web#2 都已合并）", "home：issue/8-cross 已快进合进 main"})
	eq(t, gitAt(t, h, "rev-parse", "main"), gitAt(t, h, "rev-parse", "issue/8-cross"))

	// #9 is canceled: its out-of-scope record on its branch reaches main the same way
	wt := filepath.Join(filepath.Dir(h), "workspace-9")
	gitAt(t, h, "worktree", "add", "-q", "-b", "issue/9-drop", wt)
	must(t, home.Bind("issue/9-drop", "example-app", func(k string) string { return p.env[k] }))
	must(t, os.MkdirAll(filepath.Join(wt, "projects", "example-app", "docs", "out-of-scope"), 0o755))
	must(t, os.WriteFile(filepath.Join(wt, "projects", "example-app", "docs", "out-of-scope", "drop.md"), []byte("# 不做\n"), 0o644))
	gitAt(t, wt, "add", "-A")
	gitAt(t, wt, "commit", "-q", "-m", "out of scope")
	r := run(p, f, "set", p.docs, "canceled", "9", "--comment=不做了")
	eq(t, r.lines(), []string{"#9: in-progress → canceled（关闭，not planned）", "home：issue/9-drop 已快进合进 main"})
	if _, err := os.Stat(filepath.Join(p.docs, "out-of-scope", "drop.md")); err != nil {
		t.Fatal("the out-of-scope record is not on main:", err)
	}
}

func TestClosingAOneRepositoryProjectsIssueLeavesHomesBranchesAlone(t *testing.T) {
	p := docsWith(t, nil, str("# Issue tracker：GitHub\n\n## 调度\n\n每小时一轮。\n"), "")
	h := homeBranch(t, p, "issue/5-cross")
	before := gitAt(t, h, "rev-parse", "main")
	f := newFake(open(5, "status:in-review"))
	f.prs["o/r"] = []*fPR{pr(1, "Refs #5", "MERGED", false)}
	eq(t, run(p, f, "set", p.docs, "done", "5").lines(), []string{"#5: in-review → done（关闭，completed）"})
	eq(t, gitAt(t, h, "rev-parse", "main"), before)
}

func TestAConflictInHomeStopsAfterTheIssueIsClosedAndSaysWhere(t *testing.T) {
	p := docsWith(t, nil, str(multiTracker), "")
	h := homeBranch(t, p, "issue/5-cross")
	wt := filepath.Join(filepath.Dir(h), "workspace")
	must(t, os.WriteFile(filepath.Join(h, "notes.md"), []byte("main\n"), 0o644))
	gitAt(t, h, "add", "notes.md")
	gitAt(t, h, "commit", "-q", "-m", "main")
	must(t, os.WriteFile(filepath.Join(wt, "notes.md"), []byte("branch\n"), 0o644))
	gitAt(t, wt, "add", "notes.md")
	gitAt(t, wt, "commit", "-q", "-m", "branch")
	before := gitAt(t, h, "rev-parse", "main")
	f := newFake(open(5, "status:in-review"))
	f.prs["o/api"] = []*fPR{pr(1, "Refs o/r#5", "MERGED", false)}
	f.prs["o/web"] = []*fPR{pr(2, "Refs o/r#5", "MERGED", false)}
	r := run(p, f, "set", p.docs, "done", "5")
	if r.code == 0 || !strings.Contains(r.err, "notes.md") || !strings.Contains(r.err, "#5 已关闭") {
		t.Fatalf("%d %q %q", r.code, r.out, r.err)
	}
	eq(t, gitAt(t, h, "rev-parse", "main"), before)
}
