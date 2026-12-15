package issues_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReconcileBlocksParentDoneWhenIntegrationBranchHasUnmergedCommits(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	a, b := closed(612), closed(613)
	a.SubOf, b.SubOf = 614, 614
	f := newFake(open(614, "status:in-progress"), a, b)
	f.branches = map[string]map[string]int{
		"o/r": {"issue/614-skill-eval-health-loop": 75},
	}

	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{
		"问题：#614 的子 issue 已全关，但集成分支 issue/614-skill-eval-health-loop（领先 main 75 个提交）尚未合入主分支，未自动翻成 done：请先开 PR 合入主分支",
	})
	if !f.issues[614].Open {
		t.Fatal("parent with unmerged integration branch must stay open")
	}
	eq(t, f.issues[614].Labels, []string{"status:in-progress"})
	eq(t, len(writes(f.calls)), 0)
}

func TestReconcileClosesParentWhenIntegrationBranchIsFullyMerged(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	a, b := closed(612), closed(613)
	a.SubOf, b.SubOf = 614, 614
	f := newFake(open(614, "status:in-progress"), a, b)
	f.branches = map[string]map[string]int{
		"o/r": {"issue/614-skill-eval-health-loop": 0},
	}

	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#614: in-progress → done（子 issue 全关了）"})
	if f.issues[614].Open || f.issues[614].Reason != "completed" {
		t.Fatalf("parent with merged integration branch should close as completed: %+v", f.issues[614])
	}
}

func TestReconcileBlocksParentDoneWhenSubPRMergedIntoNonBaseBranchWithUnmergedCommits(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	a, b := closed(3), open(4, "status:in-progress")
	a.SubOf, b.SubOf = 2, 2
	f := newFake(open(2, "status:in-progress"), a, b)
	subPR := pr(10, "Refs o/r#4", "MERGED", false)
	subPR.BaseRefName = "feat/custom-integration"
	f.prs["o/r"] = []*fPR{subPR}
	f.branches = map[string]map[string]int{
		"o/r": {"feat/custom-integration": 3},
	}

	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{
		"#4: in-progress → done（PR o/r#10 都已合并）",
		"问题：#2 的子 issue 已全关，但集成分支 feat/custom-integration（领先 main 3 个提交）尚未合入主分支，未自动翻成 done：请先开 PR 合入主分支",
	})
	if f.issues[4].Open {
		t.Fatal("sub-issue whose PR merged should close")
	}
	if !f.issues[2].Open {
		t.Fatal("parent must stay open when sub-issue merged into an unmerged non-base branch")
	}
}

func TestReconcileBlocksParentDoneAcrossMultiRepoWhenAnyRepoHasUnmergedIntegrationBranch(t *testing.T) {
	tracker := `# Issue tracker：GitHub

## 仓库

| 仓库 | 本地路径 | 主分支 | 管什么 |
|---|---|---|---|
| o/r | ~/r | main | 主仓库 |
| o/web | ~/web | develop | 前端 |
`
	p := docsWith(t, nil, str(tracker), "")
	a := closed(3)
	a.SubOf = 2
	f := newFake(open(2, "status:in-progress"), a)
	f.branches = map[string]map[string]int{
		"o/r":   {"issue/2-parent": 0},
		"o/web": {"issue/2-parent": 5},
	}

	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{
		"问题：#2 的子 issue 已全关，但集成分支 o/web:issue/2-parent（领先 develop 5 个提交）尚未合入主分支，未自动翻成 done：请先开 PR 合入主分支",
	})
	eq(t, f.compareBase["o/web"], "develop")
	if !f.issues[2].Open {
		t.Fatal("parent must stay open when any repo in multi-repo table has unmerged integration commits")
	}
}

func TestReconcileUsesDevelopmentBaseBranchForParentBranchComparison(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	devPath := filepath.Join(filepath.Dir(p.docs), "DEVELOPMENT.md")
	must(t, os.WriteFile(devPath, []byte("# 开发\n\n## 分支\n\n- 基准分支：`release`\n"), 0o644))
	a := closed(3)
	a.SubOf = 2
	f := newFake(open(2, "status:in-progress"), a)
	f.branches = map[string]map[string]int{
		"o/r": {"issue/2-parent": 4},
	}

	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, f.compareBase["o/r"], "release")
	mustMatch(t, `领先 release 4 个提交`, r.out)

	must(t, os.Remove(devPath))
	f.defaultBranch = map[string]string{"o/r": "trunk"}
	r = run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, f.compareBase["o/r"], "trunk")
	mustMatch(t, `领先 trunk 4 个提交`, r.out)
}

func TestReconcileFallsBackToDefaultBranchInMultiRepoWhenIssueRepoNotInTable(t *testing.T) {
	tracker := `# Issue tracker：GitHub

## 仓库

| 仓库 | 本地路径 | 主分支 | 管什么 |
|---|---|---|---|
| o/web | ~/web | develop | 前端 |
`
	p := docsWith(t, nil, str(tracker), "")
	a := closed(3)
	a.SubOf = 2
	f := newFake(open(2, "status:in-progress"), a)
	f.defaultBranch = map[string]string{"o/r": "trunk"}
	f.branches = map[string]map[string]int{
		"o/r": {"issue/2-parent": 2},
	}

	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, f.compareBase["o/r"], "trunk")
	eq(t, r.lines(), []string{
		"问题：#2 的子 issue 已全关，但集成分支 o/r:issue/2-parent（领先 trunk 2 个提交）尚未合入主分支，未自动翻成 done：请先开 PR 合入主分支",
	})
	if !f.issues[2].Open {
		t.Fatal("parent must stay open when issue repo outside multi-repo table has unmerged commits")
	}
}

func TestReconcileFailsClosedWhenCheckingParentIntegrationBranchErrors(t *testing.T) {
	t.Run("matching-refs error", func(t *testing.T) {
		p := docsWith(t, nil, nil, "")
		a := closed(3)
		a.SubOf = 2
		f := newFake(open(2, "status:in-progress"), a)
		f.fails = func(args []string) bool {
			return len(args) >= 2 && args[0] == "api" && strings.Contains(args[1], "git/matching-refs/heads/")
		}

		r := run(p, f, "reconcile", p.docs)
		if r.code == 0 {
			t.Fatalf("expected non-zero exit when matching-refs fails, got 0 (out=%q)", r.out)
		}
		if !f.issues[2].Open {
			t.Fatal("parent must stay open when matching-refs fails")
		}
	})

	t.Run("compare error", func(t *testing.T) {
		p := docsWith(t, nil, nil, "")
		a := closed(3)
		a.SubOf = 2
		f := newFake(open(2, "status:in-progress"), a)
		f.branches = map[string]map[string]int{
			"o/r": {"issue/2-parent": 4},
		}
		f.fails = func(args []string) bool {
			return len(args) >= 2 && args[0] == "api" && strings.Contains(args[1], "/compare/")
		}

		r := run(p, f, "reconcile", p.docs)
		if r.code == 0 {
			t.Fatalf("expected non-zero exit when compare fails, got 0 (out=%q)", r.out)
		}
		if !f.issues[2].Open {
			t.Fatal("parent must stay open when compare fails")
		}
	})
}

func TestLinearReconcileBlocksParentDoneWhenIntegrationBranchHasUnmergedCommits(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-10", 10, "父批次", "In Progress", []string{"coding"})
	c1 := srv.addIssue("FA-11", 11, "子1", "Done", nil)
	c1.ParentKey = "FA-10"

	f := newFake()
	f.branches = map[string]map[string]int{
		"o/r": {"issue/fa-10-eval-loop": 12},
	}

	r := runLinear(p, f, nil, srv, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, srv.findIssue("FA-10").StateID, "st-inprog")
	eq(t, len(srv.updateCalls), 0)
	mustMatch(t, `问题：FA-10 的子 issue 已全关，但集成分支 issue/fa-10-eval-loop（领先 main 12 个提交）尚未合入主分支`, r.out)

	f.branches["o/r"]["issue/fa-10-eval-loop"] = 0
	r = runLinear(p, f, nil, srv, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, srv.findIssue("FA-10").StateID, "st-done")
	mustMatch(t, `FA-10: in-progress → done（子 issue 全关了）`, r.out)
}
