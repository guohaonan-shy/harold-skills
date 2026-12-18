package issues_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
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

func TestFindParentIntegrationBranchPriorityGitHubAndLinear(t *testing.T) {
	t.Run("github open rollup PR wins over multiple remote branches", func(t *testing.T) {
		f := newFake()
		rollup := pr(1240, "Refs o/r#1187", "OPEN", true)
		rollup.HeadRefName = "issue/1187-eval-standalone-framework"
		f.prs["o/r"] = []*fPR{rollup}
		f.branches = map[string]map[string]int{
			"o/r": {
				"issue/1187-eval-standalone-framework": 5,
				"issue/1187-old-attempt":               1,
			},
		}

		branch, found, err := issues.FindParentIntegrationBranch(f.gh, spec.IssueRef{Num: 1187}, "o/r", "o/r")
		must(t, err)
		eq(t, found, true)
		eq(t, branch, "issue/1187-eval-standalone-framework")
	})

	t.Run("github falls back to unique remote parent branch when no open rollup PR", func(t *testing.T) {
		f := newFake()
		closedPR := pr(1200, "Refs o/r#1187", "CLOSED", false)
		closedPR.HeadRefName = "issue/1187-closed"
		f.prs["o/r"] = []*fPR{closedPR}
		f.branches = map[string]map[string]int{
			"o/r": {"issue/1187-eval-standalone-framework": 3},
		}

		branch, found, err := issues.FindParentIntegrationBranch(f.gh, spec.IssueRef{Num: 1187}, "o/r", "o/r")
		must(t, err)
		eq(t, found, true)
		eq(t, branch, "issue/1187-eval-standalone-framework")
	})

	t.Run("github errors when multiple remote parent branches exist without open rollup PR", func(t *testing.T) {
		f := newFake()
		f.branches = map[string]map[string]int{
			"o/r": {
				"issue/1187-a": 1,
				"issue/1187-b": 2,
			},
		}

		_, _, err := issues.FindParentIntegrationBranch(f.gh, spec.IssueRef{Num: 1187}, "o/r", "o/r")
		if err == nil {
			t.Fatal("expected error on multiple matching parent branches")
		}
		mustMatch(t, `issue/1187-a`, err.Error())
		mustMatch(t, `issue/1187-b`, err.Error())
	})

	t.Run("github returns not found when neither rollup PR nor remote branch exists", func(t *testing.T) {
		f := newFake()
		branch, found, err := issues.FindParentIntegrationBranch(f.gh, spec.IssueRef{Num: 1187}, "o/r", "o/r")
		must(t, err)
		eq(t, found, false)
		eq(t, branch, "")
	})

	t.Run("linear open rollup PR and lowercase remote branch priority", func(t *testing.T) {
		f := newFake()
		rollup := linearPR(90, "Rollup", "Linear: FA-10", "OPEN", true)
		rollup.HeadRefName = "feat/fa-10-integration"
		f.prs["o/r"] = []*fPR{rollup}
		f.branches = map[string]map[string]int{
			"o/r": {"issue/fa-10-a": 1, "issue/FA-10-b": 2},
		}

		branch, found, err := issues.FindParentIntegrationBranch(f.gh, spec.IssueRef{Key: "FA-10"}, "", "o/r")
		must(t, err)
		eq(t, found, true)
		eq(t, branch, "feat/fa-10-integration")

		f.prs["o/r"] = nil
		_, _, err = issues.FindParentIntegrationBranch(f.gh, spec.IssueRef{Key: "FA-10"}, "", "o/r")
		if err == nil {
			t.Fatal("expected error when multiple linear parent branches match")
		}

		f.branches["o/r"] = map[string]int{"issue/fa-10-eval-loop": 2}
		branch, found, err = issues.FindParentIntegrationBranch(f.gh, spec.IssueRef{Key: "FA-10"}, "", "o/r")
		must(t, err)
		eq(t, found, true)
		eq(t, branch, "issue/fa-10-eval-loop")

		f.branches["o/r"] = nil
		branch, found, err = issues.FindParentIntegrationBranch(f.gh, spec.IssueRef{Key: "FA-10"}, "", "o/r")
		must(t, err)
		eq(t, found, false)
		eq(t, branch, "")
	})
}

func TestSubIssueOwnMergedPRIgnoresParentDraftRollupPR(t *testing.T) {
	setup := func() (project, *fake) {
		p := docsWith(t, nil, nil, "")
		childA := open(1168, "status:in-review")
		childA.SubOf = 1187
		f := newFake(open(1187, "status:in-progress"), childA)
		rollup := pr(1240, "Refs o/r#1187\nRefs o/r#1168", "OPEN", true)
		rollup.HeadRefName = "issue/1187-eval-standalone-framework"
		ownPR := pr(1241, "Refs o/r#1168", "MERGED", false)
		ownPR.BaseRefName = "issue/1187-eval-standalone-framework"
		f.prs["o/r"] = []*fPR{rollup, ownPR}
		return p, f
	}

	t.Run("check and set done", func(t *testing.T) {
		p, f := setup()
		r := run(p, f, "check", p.docs, "done", "1168")
		eq(t, r.code, 0, r.err)
		eq(t, r.lines(), []string{"#1168: in-review → done 可以翻"})

		r = run(p, f, "set", p.docs, "done", "1168")
		eq(t, r.code, 0, r.err)
		if f.issues[1168].Open {
			t.Fatal("child issue should be closed after set done")
		}
		if !f.issues[1187].Open {
			t.Fatal("parent issue must remain open")
		}
		eq(t, f.issues[1187].Labels, []string{"status:in-progress"})
	})

	t.Run("reconcile flips child done and keeps parent in-progress", func(t *testing.T) {
		p, f := setup()
		r := run(p, f, "reconcile", p.docs)
		eq(t, r.code, 0, r.err)
		eq(t, r.lines(), []string{"#1168: in-review → done（PR o/r#1241 都已合并）"})
		if f.issues[1168].Open {
			t.Fatal("child issue should be closed by reconcile")
		}
		if !f.issues[1187].Open {
			t.Fatal("parent issue with draft rollup PR must remain open")
		}
		eq(t, f.issues[1187].Labels, []string{"status:in-progress"})
	})
}

func TestSubIssueWithoutOwnPRStillFollowsLegacyParentPR(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	child := open(3, "status:todo")
	child.SubOf = 2
	f := newFake(open(2, "status:in-progress"), child)
	rollup := pr(10, "Refs o/r#2\nRefs o/r#3", "OPEN", true)
	f.prs["o/r"] = []*fPR{rollup}

	refused(t, run(p, f, "check", p.docs, "done", "3"), `还有 PR 没合并.*o/r#10`)
	refused(t, run(p, f, "set", p.docs, "done", "3"), `还有 PR 没合并.*o/r#10`)
	eq(t, run(p, f, "reconcile", p.docs).lines(), []string(nil))
	if !f.issues[3].Open {
		t.Fatal("legacy sub-issue without own PR must stay open while parent PR is draft")
	}

	rollup.State = "MERGED"
	rollup.IsDraft = false
	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	if f.issues[3].Open || f.issues[2].Open {
		t.Fatal("legacy sub-issue and parent should both close when parent PR merges")
	}
}

func TestLinearSubIssueOwnMergedPRIgnoresParentDraftRollupPR(t *testing.T) {
	setup := func() (project, *fake, *fakeLinearServer) {
		p := docsWith(t, nil, str(linearStageTracker), "")
		srv := newFakeLinearServer()
		srv.addIssue("FA-10", 10, "父批次", "In Progress", []string{"coding"})
		c1 := srv.addIssue("FA-11", 11, "子1", "In Review", []string{"in-review"})
		c1.ParentKey = "FA-10"
		f := newFake()
		rollup := linearPR(100, "Rollup", "Linear: FA-10\nLinear: FA-11", "OPEN", true)
		rollup.HeadRefName = "issue/fa-10-integration"
		ownPR := linearPR(101, "[FA-11] child work", "Linear: FA-11", "MERGED", false)
		ownPR.BaseRefName = "issue/fa-10-integration"
		f.prs["o/r"] = []*fPR{rollup, ownPR}
		return p, f, srv
	}

	t.Run("check and set done", func(t *testing.T) {
		p, f, srv := setup()
		r := runLinear(p, f, nil, srv, "check", p.docs, "done", "FA-11")
		eq(t, r.code, 0, r.err)
		eq(t, r.lines(), []string{"FA-11: in-review → done 可以翻"})

		r = runLinear(p, f, nil, srv, "set", p.docs, "done", "FA-11")
		eq(t, r.code, 0, r.err)
		eq(t, srv.findIssue("FA-11").StateID, "st-done")
		eq(t, srv.findIssue("FA-10").StateID, "st-inprog")
	})

	t.Run("reconcile", func(t *testing.T) {
		p, f, srv := setup()
		r := runLinear(p, f, nil, srv, "reconcile", p.docs)
		eq(t, r.code, 0, r.err)
		eq(t, r.lines(), []string{"FA-11: in-review → done（PR o/r#101 都已合并）"})
		eq(t, srv.findIssue("FA-11").StateID, "st-done")
		eq(t, srv.findIssue("FA-10").StateID, "st-inprog")
	})
}

func TestCandidatesUnlocksDownstreamSubIssueWhenParentHasOpenRollupPR(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	childA := open(1168, "status:in-review")
	childA.SubOf = 1187
	childB := open(1254, "status:todo")
	childB.SubOf = 1187
	childB.BlockedBy = []int{1168}
	f := newFake(open(1187, "status:in-progress"), childA, childB)
	rollup := pr(1240, "Refs o/r#1187\nRefs o/r#1168", "OPEN", true)
	rollup.HeadRefName = "issue/1187-eval-standalone-framework"
	ownPR := pr(1241, "Refs o/r#1168", "MERGED", false)
	ownPR.BaseRefName = "issue/1187-eval-standalone-framework"
	f.prs["o/r"] = []*fPR{rollup, ownPR}

	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{})

	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	if f.issues[1168].Open {
		t.Fatal("childA should be closed")
	}

	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{1254})
	rollup.IsDraft = false
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{1254})
}

func TestParentRollupPRLifecycleGitHubAndLinear(t *testing.T) {
	t.Run("github draft -> ready -> merged", func(t *testing.T) {
		p := docsWith(t, nil, nil, "")
		a := closed(3)
		a.SubOf = 2
		f := newFake(open(2, "status:in-progress"), a)
		rollup := pr(10, "Refs o/r#2", "OPEN", true)
		rollup.HeadRefName = "issue/2-parent"
		f.prs["o/r"] = []*fPR{rollup}

		eq(t, run(p, f, "reconcile", p.docs).lines(), []string(nil))
		eq(t, f.issues[2].Labels, []string{"status:in-progress"})
		refused(t, run(p, f, "check", p.docs, "done", "2"), `还有 PR 没合并.*o/r#10`)
		refused(t, run(p, f, "set", p.docs, "done", "2"), `还有 PR 没合并.*o/r#10`)

		rollup.IsDraft = false
		eq(t, run(p, f, "reconcile", p.docs).lines(), []string{"#2: in-progress → in-review（PR o/r#10 都已 ready）"})
		eq(t, f.issues[2].Labels, []string{"status:in-review"})

		rollup.State = "MERGED"
		eq(t, run(p, f, "reconcile", p.docs).lines(), []string{"#2: in-review → done（PR o/r#10 都已合并）"})
		if f.issues[2].Open {
			t.Fatal("parent should be closed after rollup PR merges and all subs are closed")
		}
	})

	t.Run("linear draft -> ready -> merged and merged with open sub -> triage", func(t *testing.T) {
		p := docsWith(t, nil, str(linearStageTracker), "")
		srv := newFakeLinearServer()
		srv.addIssue("FA-10", 10, "父批次", "In Progress", []string{"coding"})
		c1 := srv.addIssue("FA-11", 11, "子1", "Done", nil)
		c1.ParentKey = "FA-10"
		f := newFake()
		rollup := linearPR(100, "Rollup", "Linear: FA-10", "OPEN", true)
		rollup.HeadRefName = "issue/fa-10-parent"
		f.prs["o/r"] = []*fPR{rollup}

		eq(t, runLinear(p, f, nil, srv, "reconcile", p.docs).lines(), []string(nil))
		eq(t, srv.findIssue("FA-10").StateID, "st-inprog")
		refused(t, runLinear(p, f, nil, srv, "check", p.docs, "done", "FA-10"), `还有 PR 没合并.*o/r#100`)
		refused(t, runLinear(p, f, nil, srv, "set", p.docs, "done", "FA-10"), `还有 PR 没合并.*o/r#100`)

		rollup.IsDraft = false
		eq(t, runLinear(p, f, nil, srv, "reconcile", p.docs).lines(), []string{"FA-10: in-progress → in-review（PR o/r#100 都已 ready）"})
		eq(t, srv.findIssue("FA-10").StateID, "st-inprog")
		eq(t, srv.findIssue("FA-10").LabelIDs, []string{"lbl-review"})

		rollup.State = "MERGED"
		eq(t, runLinear(p, f, nil, srv, "reconcile", p.docs).lines(), []string{"FA-10: in-review → done（PR o/r#100 都已合并）"})
		eq(t, srv.findIssue("FA-10").StateID, "st-done")

		srv2 := newFakeLinearServer()
		srv2.addIssue("FA-20", 20, "父批次2", "In Progress", []string{"in-review"})
		c2 := srv2.addIssue("FA-21", 21, "未关子", "Todo", nil)
		c2.ParentKey = "FA-20"
		f2 := newFake()
		f2.prs["o/r"] = []*fPR{linearPR(102, "Rollup", "Linear: FA-20", "MERGED", false)}
		eq(t, runLinear(p, f2, nil, srv2, "reconcile", p.docs).lines(), []string{"FA-20: in-review → triage（PR o/r#102 都已合并，还有 1 个子 issue 开着）"})
		eq(t, srv2.findIssue("FA-20").StateID, "st-backlog")
		eq(t, srv2.findIssue("FA-20").LabelIDs, []string{"lbl-triage"})
	})
}

func TestSetAndCheckDoneRefuseParentWithUnmergedIntegrationBranch(t *testing.T) {
	t.Run("github single repo", func(t *testing.T) {
		p := docsWith(t, nil, nil, "")
		a := closed(612)
		a.SubOf = 614
		f := newFake(open(614, "status:in-progress"), a)
		f.branches = map[string]map[string]int{
			"o/r": {"issue/614-eval": 5},
		}

		refused(t, run(p, f, "check", p.docs, "done", "614"), `issue/614-eval.*领先 main 5 个提交`)
		refused(t, run(p, f, "set", p.docs, "done", "614"), `issue/614-eval.*领先 main 5 个提交`)
		if !f.issues[614].Open {
			t.Fatal("parent must remain open when integration branch has unmerged commits")
		}

		f.branches["o/r"]["issue/614-eval"] = 0
		eq(t, run(p, f, "check", p.docs, "done", "614").code, 0)
		eq(t, run(p, f, "set", p.docs, "done", "614").code, 0)
		if f.issues[614].Open {
			t.Fatal("parent should close once integration branch has 0 commits ahead")
		}
	})

	t.Run("github multi repo checks all target repos", func(t *testing.T) {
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
			"o/web": {"issue/2-parent": 4},
		}

		refused(t, run(p, f, "check", p.docs, "done", "2"), `o/web:issue/2-parent.*领先 develop 4 个提交`)
		refused(t, run(p, f, "set", p.docs, "done", "2"), `o/web:issue/2-parent.*领先 develop 4 个提交`)
		if !f.issues[2].Open {
			t.Fatal("multi-repo parent must remain open when any repo has unmerged commits")
		}
	})

	t.Run("linear single repo", func(t *testing.T) {
		p := docsWith(t, nil, str(linearStageTracker), "")
		srv := newFakeLinearServer()
		srv.addIssue("FA-10", 10, "父批次", "In Progress", []string{"coding"})
		c1 := srv.addIssue("FA-11", 11, "子1", "Done", nil)
		c1.ParentKey = "FA-10"
		f := newFake()
		f.branches = map[string]map[string]int{
			"o/r": {"issue/fa-10-eval-loop": 7},
		}

		refused(t, runLinear(p, f, nil, srv, "check", p.docs, "done", "FA-10"), `issue/fa-10-eval-loop.*领先 main 7 个提交`)
		refused(t, runLinear(p, f, nil, srv, "set", p.docs, "done", "FA-10"), `issue/fa-10-eval-loop.*领先 main 7 个提交`)
		eq(t, srv.findIssue("FA-10").StateID, "st-inprog")

		f.branches["o/r"]["issue/fa-10-eval-loop"] = 0
		eq(t, runLinear(p, f, nil, srv, "check", p.docs, "done", "FA-10").code, 0)
		eq(t, runLinear(p, f, nil, srv, "set", p.docs, "done", "FA-10").code, 0)
		eq(t, srv.findIssue("FA-10").StateID, "st-done")
	})
}

func TestShowAndCandidatesEmitBaseBranch(t *testing.T) {
	t.Run("github single repo", func(t *testing.T) {
		p := docsWith(t, nil, nil, "")
		devPath := filepath.Join(filepath.Dir(p.docs), "DEVELOPMENT.md")
		must(t, os.WriteFile(devPath, []byte("# 开发\n\n## 分支\n\n- 基准分支：`develop`\n"), 0o644))

		pInt := open(100, "status:in-progress")
		cInt := open(101, "status:todo", "priority:P0")
		cInt.SubOf = 100

		pDirect := open(200, "status:in-progress")
		cDirect := open(201, "status:todo", "priority:P1")
		cDirect.SubOf = 200

		normal := open(300, "status:todo", "priority:P2")

		f := newFake(pInt, cInt, pDirect, cDirect, normal)
		rollup := pr(500, "Refs o/r#100", "OPEN", true)
		rollup.HeadRefName = "issue/100-integration-epic"
		f.prs["o/r"] = []*fPR{rollup}

		for _, tc := range []struct {
			num  string
			want string
		}{
			{"101", "issue/100-integration-epic"},
			{"201", "develop"},
			{"300", "develop"},
			{"100", "develop"},
		} {
			r := run(p, f, "show", p.docs, tc.num)
			eq(t, r.code, 0, r.err)
			var got map[string]any
			must(t, json.Unmarshal([]byte(r.out), &got))
			eq(t, got["baseBranch"], tc.want, "show #"+tc.num)
		}

		r := run(p, f, "candidates", p.docs, "--state=todo")
		eq(t, r.code, 0, r.err)
		var rows []map[string]any
		must(t, json.Unmarshal([]byte(r.out), &rows))
		eq(t, len(rows), 3)
		eq(t, rows[0]["number"], float64(101))
		eq(t, rows[0]["baseBranch"], "issue/100-integration-epic")
		eq(t, rows[1]["number"], float64(201))
		eq(t, rows[1]["baseBranch"], "develop")
		eq(t, rows[2]["number"], float64(300))
		eq(t, rows[2]["baseBranch"], "develop")
	})

	t.Run("linear single repo", func(t *testing.T) {
		p := docsWith(t, nil, str(linearStageTracker), "")
		srv := newFakeLinearServer()
		srv.addIssue("FA-100", 100, "集成分支父", "In Progress", []string{"coding"})
		cInt := srv.addIssue("FA-101", 101, "集成分支子", "Todo", nil)
		cInt.ParentKey = "FA-100"
		cInt.Priority = 1

		srv.addIssue("FA-200", 200, "直合主分支父", "In Progress", []string{"coding"})
		cDirect := srv.addIssue("FA-201", 201, "直合主分支子", "Todo", nil)
		cDirect.ParentKey = "FA-200"
		cDirect.Priority = 2

		normal := srv.addIssue("FA-300", 300, "普通单", "Todo", nil)
		normal.Priority = 3

		f := newFake()
		f.branches = map[string]map[string]int{
			"o/r": {"issue/fa-100-epic": 2},
		}

		for _, tc := range []struct {
			key  string
			want string
		}{
			{"FA-101", "issue/fa-100-epic"},
			{"FA-201", "main"},
			{"FA-300", "main"},
		} {
			r := runLinear(p, f, nil, srv, "show", p.docs, tc.key)
			eq(t, r.code, 0, r.err)
			var got map[string]any
			must(t, json.Unmarshal([]byte(r.out), &got))
			eq(t, got["baseBranch"], tc.want, "linear show "+tc.key)
		}

		r := runLinear(p, f, nil, srv, "candidates", p.docs, "--state=todo")
		eq(t, r.code, 0, r.err)
		var rows []map[string]any
		must(t, json.Unmarshal([]byte(r.out), &rows))
		eq(t, len(rows), 3)
		eq(t, rows[0]["number"], "FA-101")
		eq(t, rows[0]["baseBranch"], "issue/fa-100-epic")
		eq(t, rows[1]["number"], "FA-201")
		eq(t, rows[1]["baseBranch"], "main")
		eq(t, rows[2]["number"], "FA-300")
		eq(t, rows[2]["baseBranch"], "main")
	})

	t.Run("multi repo omits baseBranch", func(t *testing.T) {
		p := docsWith(t, nil, str(multiTracker), "")
		par := open(10, "status:in-progress")
		sub := open(11, "status:todo", "priority:P0")
		sub.SubOf = 10
		f := newFake(par, sub)
		f.branches = map[string]map[string]int{
			"o/api": {"issue/10-multi": 3},
		}

		r := run(p, f, "show", p.docs, "11")
		eq(t, r.code, 0, r.err)
		var shown map[string]any
		must(t, json.Unmarshal([]byte(r.out), &shown))
		if _, has := shown["baseBranch"]; has {
			t.Fatalf("multi-repo show must omit baseBranch, got %s", r.out)
		}

		r = run(p, f, "candidates", p.docs, "--state=todo")
		eq(t, r.code, 0, r.err)
		var rows []map[string]any
		must(t, json.Unmarshal([]byte(r.out), &rows))
		eq(t, len(rows), 1)
		if _, has := rows[0]["baseBranch"]; has {
			t.Fatalf("multi-repo candidates must omit baseBranch, got %s", r.out)
		}
	})
}
