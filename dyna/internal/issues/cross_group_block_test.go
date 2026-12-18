package issues_test

import (
	"fmt"
	"testing"
)

func TestBlockAddRefusesCrossGroupDependencyOnIntegrationBranchSubIssue(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	parent := open(100, "status:in-progress")
	subA := open(101, "status:in-progress")
	subA.SubOf = 100
	subB := open(102, "status:todo")
	subB.SubOf = 100
	otherParent := open(200, "status:in-progress")
	otherSub := open(201, "status:todo")
	otherSub.SubOf = 200
	standalone := open(300, "status:todo")

	f := newFake(parent, subA, subB, otherParent, otherSub, standalone)
	f.branches = map[string]map[string]int{
		"o/r": {"issue/100-integration-feature": 3},
	}

	r := run(p, f, "block", "add", p.docs, "300", "101")
	refused(t, r, `dyna issues block add `+p.docs+` 300 100`)
	eq(t, len(f.issues[300].BlockedBy), 0, "must not write blocked_by relation when refused")

	r = run(p, f, "block", "add", p.docs, "201", "101")
	refused(t, r, `dyna issues block add `+p.docs+` 201 100`)
	eq(t, len(f.issues[201].BlockedBy), 0, "must not write blocked_by relation when refused")

	r = run(p, f, "block", "add", p.docs, "102", "101")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#102: 被 #101 挡着"})
	eq(t, f.issues[102].BlockedBy, []int{101})

	r = run(p, f, "block", "add", p.docs, "300", "201")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#300: 被 #201 挡着"})
	eq(t, f.issues[300].BlockedBy, []int{201})

	f.branches = nil
	rollup := pr(500, fmt.Sprintf("Refs o/r#%d", 100), "OPEN", true)
	rollup.HeadRefName = "feat/custom-rollup"
	f.prs["o/r"] = []*fPR{rollup}
	r = run(p, f, "block", "add", p.docs, "300", "101")
	refused(t, r, `dyna issues block add `+p.docs+` 300 100`)
	eq(t, f.issues[300].BlockedBy, []int{201}, "must not add #101 to blocked_by")
}

func TestLinearBlockAddRefusesCrossGroupDependencyOnIntegrationBranchSubIssue(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-10", 10, "集成分支父", "In Progress", []string{"coding"})
	subA := srv.addIssue("FA-11", 11, "子A", "In Progress", []string{"coding"})
	subA.ParentKey = "FA-10"
	subB := srv.addIssue("FA-12", 12, "子B", "Todo", nil)
	subB.ParentKey = "FA-10"
	srv.addIssue("FA-20", 20, "直合父", "In Progress", []string{"coding"})
	otherSub := srv.addIssue("FA-21", 21, "另一组子", "Todo", nil)
	otherSub.ParentKey = "FA-20"
	srv.addIssue("FA-30", 30, "独立任务", "Todo", nil)

	f := newFake()
	f.branches = map[string]map[string]int{
		"o/r": {"issue/fa-10-eval-loop": 4},
	}

	r := runLinear(p, f, nil, srv, "block", "add", p.docs, "FA-30", "FA-11")
	refused(t, r, `dyna issues block add `+p.docs+` FA-30 FA-10`)
	eq(t, len(srv.relationCalls), 0, "must not create relation when refused")

	r = runLinear(p, f, nil, srv, "block", "add", p.docs, "FA-21", "FA-11")
	refused(t, r, `dyna issues block add `+p.docs+` FA-21 FA-10`)
	eq(t, len(srv.relationCalls), 0, "must not create relation when refused")

	r = runLinear(p, f, nil, srv, "block", "add", p.docs, "FA-12", "FA-11")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-12: 被 FA-11 挡着"})
	eq(t, len(srv.relationCalls), 1)

	r = runLinear(p, f, nil, srv, "block", "add", p.docs, "FA-30", "FA-21")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-30: 被 FA-21 挡着"})
	eq(t, len(srv.relationCalls), 2)

	f.branches = nil
	rollup := linearPR(90, "Rollup", "Linear: FA-10", "OPEN", true)
	rollup.HeadRefName = "feat/fa-10-rollup"
	f.prs["o/r"] = []*fPR{rollup}
	r = runLinear(p, f, nil, srv, "block", "add", p.docs, "FA-30", "FA-11")
	refused(t, r, `dyna issues block add `+p.docs+` FA-30 FA-10`)
	eq(t, len(srv.relationCalls), 2, "must not create relation when refused via rollup PR")
}

func TestReconcileReportsCrossGroupBlockOnIntegrationBranchSubIssue(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	parent := open(100, "status:in-progress")
	subA := open(101, "status:in-progress")
	subA.SubOf = 100
	subB := open(102, "status:todo")
	subB.SubOf = 100
	subB.BlockedBy = []int{101}

	directParent := open(200, "status:in-progress")
	directSub := open(201, "status:in-progress")
	directSub.SubOf = 200
	otherGroupSub := open(202, "status:todo")
	otherGroupSub.SubOf = 200
	otherGroupSub.BlockedBy = []int{101}

	standalone := open(300, "status:todo")
	standalone.BlockedBy = []int{101, 201}

	f := newFake(parent, subA, subB, directParent, directSub, otherGroupSub, standalone)
	f.branches = map[string]map[string]int{
		"o/r": {"issue/100-integration-feature": 3},
	}

	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{
		"问题：#202 被非同组的集成分支子 issue #101（父 issue #100，分支 issue/100-integration-feature）挡着：请改挂父 issue（dyna issues block remove " + p.docs + " 202 101 && dyna issues block add " + p.docs + " 202 100）",
		"问题：#300 被非同组的集成分支子 issue #101（父 issue #100，分支 issue/100-integration-feature）挡着：请改挂父 issue（dyna issues block remove " + p.docs + " 300 101 && dyna issues block add " + p.docs + " 300 100）",
	})
	eq(t, len(writes(f.calls)), 0, "reconcile must not auto-mutate blocked_by relations")
	eq(t, f.issues[300].BlockedBy, []int{101, 201})
	eq(t, f.issues[202].BlockedBy, []int{101})
}

func TestLinearReconcileReportsCrossGroupBlockOnIntegrationBranchSubIssue(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-10", 10, "集成分支父", "In Progress", []string{"coding"})
	subA := srv.addIssue("FA-11", 11, "子A", "In Progress", []string{"coding"})
	subA.ParentKey = "FA-10"
	subB := srv.addIssue("FA-12", 12, "子B", "Todo", nil)
	subB.ParentKey = "FA-10"
	subB.BlockedBy = []string{"FA-11"}

	srv.addIssue("FA-20", 20, "直合父", "In Progress", []string{"coding"})
	directSub := srv.addIssue("FA-21", 21, "直合子", "In Progress", []string{"coding"})
	directSub.ParentKey = "FA-20"
	otherGroupSub := srv.addIssue("FA-22", 22, "另一组子", "Todo", nil)
	otherGroupSub.ParentKey = "FA-20"
	otherGroupSub.BlockedBy = []string{"FA-11"}

	standalone := srv.addIssue("FA-30", 30, "独立任务", "Todo", nil)
	standalone.BlockedBy = []string{"FA-11", "FA-21"}

	f := newFake()
	f.branches = map[string]map[string]int{
		"o/r": {"issue/fa-10-eval-loop": 4},
	}

	r := runLinear(p, f, nil, srv, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{
		"问题：FA-22 被非同组的集成分支子 issue FA-11（父 issue FA-10，分支 issue/fa-10-eval-loop）挡着：请改挂父 issue（dyna issues block remove " + p.docs + " FA-22 FA-11 && dyna issues block add " + p.docs + " FA-22 FA-10）",
		"问题：FA-30 被非同组的集成分支子 issue FA-11（父 issue FA-10，分支 issue/fa-10-eval-loop）挡着：请改挂父 issue（dyna issues block remove " + p.docs + " FA-30 FA-11 && dyna issues block add " + p.docs + " FA-30 FA-10）",
	})
	eq(t, len(srv.relationCalls), 0, "reconcile must not auto-mutate Linear block relations")
	eq(t, len(srv.updateCalls), 0)
}
