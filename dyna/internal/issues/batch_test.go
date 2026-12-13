package issues_test

import (
	"encoding/json"
	"testing"
)

// A parent issue is a one-off batch: its triage session discusses the whole group, the parent flips to
// in-progress, and from then on its sub-issues are dispatched like any issue while the parent never is.

func batchCandidates(t *testing.T, p project, f *fake, args ...string) []int {
	t.Helper()
	r := run(p, f, append([]string{"candidates", p.docs}, args...)...)
	eq(t, r.code, 0, r.err)
	var rows []map[string]any
	must(t, json.Unmarshal([]byte(r.out), &rows))
	return nums(rows)
}

func TestATriageParentIsATriageCandidateItsSubIssuesWaitUntilItIsInProgressThenOnlyTheSubIssuesAre(t *testing.T) {
	p := docsWith(t, map[string]string{"batch": specText(sp{Issues: "[2]"})}, nil, "")
	kid := open(3, "status:todo")
	kid.SubOf = 2
	f := newFake(open(2, "status:triage", "priority:P1"), kid)
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{})
	eq(t, batchCandidates(t, p, f, "--state=triage"), []int{2})
	r := run(p, f, "set", p.docs, "in-progress", "2")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#2: triage → in-progress"})
	eq(t, f.issues[2].Labels, []string{"priority:P1", "status:in-progress"})
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{3})
	eq(t, batchCandidates(t, p, f, "--state=triage"), []int{})
	eq(t, batchCandidates(t, p, f, "--state=in-design"), []int{})
}

func TestATriageParentIsTakenLikeAnyTriageIssueARolloutOneTooParentsInOtherStatesAreNot(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	var all []*fIssue
	for _, c := range [][3]any{{2, "status:triage", 20}, {3, "status:in-design", 21}, {4, "status:todo", 22}, {5, "status:in-review", 23}} {
		kid := open(c[2].(int), "status:triage")
		kid.SubOf = c[0].(int)
		all = append(all, open(c[0].(int), c[1].(string), "priority:P1"), kid)
	}
	rollout, step := open(6, "kind:rollout", "status:triage", "priority:P0"), open(24, "status:todo")
	step.SubOf = 6
	blocked, kidOfBlocked := open(7, "status:triage"), open(25, "status:todo")
	blocked.BlockedBy, kidOfBlocked.SubOf = []int{4}, 7
	nested, kidOfNested := open(8, "status:triage"), open(26, "status:todo")
	nested.SubOf, kidOfNested.SubOf = 2, 8
	f := newFake(append(all, rollout, step, blocked, kidOfBlocked, nested, kidOfNested, open(9, "status:triage", "priority:P1"))...)
	eq(t, batchCandidates(t, p, f, "--state=triage"), []int{6, 2, 9})
	eq(t, batchCandidates(t, p, f, "--state=in-design"), []int{})
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{})
}

func TestAParentInProgressDispatchesItsSubIssuesInTheirOwnStatesBlockedAndPrioritisedLikeAnyIssue(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	a, b, c, d := open(3, "status:todo", "priority:P2"), open(4, "status:todo", "priority:P0"), open(5, "status:todo"), open(6, "status:triage", "priority:P1")
	for _, k := range []*fIssue{a, b, c, d} {
		k.SubOf = 2
	}
	c.BlockedBy = []int{3}
	f := newFake(open(2, "status:in-progress"), a, b, c, d, open(7, "status:todo", "priority:P1"))
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{4, 7, 3})
	eq(t, batchCandidates(t, p, f, "--state=triage"), []int{6})
}

func TestASubIssueWhoseParentIsNotInProgressIsNotADispatchCandidate(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	var all []*fIssue
	for _, c := range [][3]any{{2, "status:triage", 10}, {3, "status:in-design", 11}, {4, "status:todo", 12}, {5, "status:in-review", 13}, {6, "", 14}} {
		parent := open(c[0].(int))
		if c[1] != "" {
			parent.Labels = []string{c[1].(string)}
		}
		kid := open(c[2].(int), "status:todo")
		kid.SubOf = c[0].(int)
		all = append(all, parent, kid)
	}
	f := newFake(all...)
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{})
}

func TestAParentWithAnOpenPRDoesNotReleaseItsSubIssuesUntilThePRMerges(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	kid := open(3, "status:todo")
	kid.SubOf = 2
	f := newFake(open(2, "status:in-progress"), kid, open(8, "status:todo"))
	f.prs["o/r"] = []*fPR{pr(10, "Refs o/r#2", "OPEN", true)}
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{8})
	f.prs["o/r"][0].IsDraft = false
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{8})
	f.prs["o/r"][0].State = "MERGED"
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{3, 8})
	f.prs["o/r"][0].State = "CLOSED"
	eq(t, batchCandidates(t, p, f, "--state=todo"), []int{3, 8})
}

func TestSetInProgressOnAParentRefusesASpecThatStillNeedsGrillOrHasAForkOrIsMissing(t *testing.T) {
	kid := open(3, "status:todo")
	kid.SubOf = 2
	f := newFake(open(2, "status:triage"), kid)
	for name, text := range map[string]string{
		"grill": specText(sp{Issues: "[2]", Grill: true}),
		"fork":  specText(sp{Issues: "[2]", Fork: true}),
	} {
		p := docsWith(t, map[string]string{"batch": text}, nil, "")
		refused(t, run(p, f, "set", p.docs, "in-progress", "2"), `#2：spec 里还有等人定的`)
		refused(t, run(p, f, "check", p.docs, "in-progress", "2"), `spec 里还有等人定的`)
		eq(t, f.issues[2].Labels, []string{"status:triage"}, name)
	}
	none := docsWith(t, nil, nil, "")
	refused(t, run(none, f, "set", none.docs, "in-progress", "2"), `没有 spec 的 issues`)
	eq(t, len(writes(f.calls)), 0)
}

func TestAParentCannotBeFlippedToInDesignTodoOrInReviewAndAPlainIssueStillCannotGoFromTriageToInProgress(t *testing.T) {
	p := docsWith(t, map[string]string{"batch": specText(sp{Issues: "[2]"}), "plain": specText(sp{Issues: "[9]"})}, nil, "")
	kid := open(3, "status:triage")
	kid.SubOf = 2
	f := newFake(open(2, "status:triage"), kid, open(9, "status:triage"))
	refused(t, run(p, f, "set", p.docs, "in-design", "2"), `#2：「triage」不能翻成「in-design」（能翻成：in-progress / backlog / canceled）`)
	refused(t, run(p, f, "set", p.docs, "todo", "2"), `不能翻成「todo」`)
	refused(t, run(p, f, "set", p.docs, "in-review", "2"), `不能翻成「in-review」`)
	f.issues[2].Labels = []string{}
	refused(t, run(p, f, "set", p.docs, "todo", "2"), `不能翻成「todo」（能翻成：triage / canceled）`)
	f.issues[2].Labels = []string{"status:in-progress"}
	refused(t, run(p, f, "set", p.docs, "in-review", "2"), `不能翻成「in-review」`)
	refused(t, run(p, f, "set", p.docs, "todo", "2"), `不能翻成「todo」`)
	refused(t, run(p, f, "set", p.docs, "in-progress", "9"), `#9：「triage」不能翻成「in-progress」`)
	eq(t, len(writes(f.calls)), 0)
}

func TestAParentStillInDesignTodoOrInReviewCanBeFlippedToInProgressTheNewWay(t *testing.T) {
	p := docsWith(t, map[string]string{"batch": specText(sp{Issues: "[2, 4, 5]"})}, nil, "")
	all := []*fIssue{open(2, "status:in-design"), open(4, "status:todo"), open(5, "status:in-review")}
	for _, n := range []int{20, 40, 50} {
		k := open(n, "status:triage")
		k.SubOf = n / 10
		all = append(all, k)
	}
	f := newFake(all...)
	eq(t, run(p, f, "set", p.docs, "in-progress", "2", "4", "5").code, 0)
	eq(t, f.issues[2].Labels, []string{"status:in-progress"})
	eq(t, f.issues[4].Labels, []string{"status:in-progress"})
	eq(t, f.issues[5].Labels, []string{"status:in-progress"})
}

func TestSubAddRefusesAParentAlreadyInProgressSubRemoveStillWorks(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	kid := open(3, "status:todo")
	kid.SubOf = 2
	f := newFake(open(2, "status:in-progress"), kid, open(9, "status:triage"))
	refused(t, run(p, f, "sub", "add", p.docs, "2", "9"), `#2 已经是 in-progress：这一组的范围已定.*单独开 issue`)
	eq(t, f.issues[9].SubOf, 0)
	eq(t, len(writes(f.calls)), 0)
	other := open(4, "status:todo")
	other.SubOf = 2
	f.issues[4] = other
	r := run(p, f, "sub", "remove", p.docs, "2", "3")
	eq(t, r.code, 0, r.err)
	eq(t, f.issues[3].SubOf, 0)
	f.issues[2].Labels = []string{"status:triage"}
	eq(t, run(p, f, "sub", "add", p.docs, "2", "9").code, 0)
	eq(t, f.issues[9].SubOf, 2)
}

func TestReconcileClosesAnInProgressParentOnceEverySubIssueIsClosedNotBefore(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	a, b := closed(3), open(4, "status:todo")
	a.SubOf, b.SubOf = 2, 2
	f := newFake(open(2, "status:in-progress"), a, b)
	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string(nil))
	if !f.issues[2].Open {
		t.Fatal("a sub-issue is still open: the parent stays")
	}
	b.Open, b.Reason = false, "completed"
	r = run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#2: in-progress → done（子 issue 全关了）"})
	if f.issues[2].Open || f.issues[2].Reason != "completed" {
		t.Fatalf("parent not closed as completed: %+v", f.issues[2])
	}
}

func TestReconcileDoesNotCloseAnInProgressIssueThatHasNoSubIssues(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f := newFake(open(2, "status:in-progress"))
	eq(t, run(p, f, "reconcile", p.docs).lines(), []string(nil))
	if !f.issues[2].Open {
		t.Fatal("an issue with no sub-issues is no parent")
	}
}

func TestASubIssuesOwnMergedPRClosesItWithoutAnyPROfTheParentsAndTheLastOneClosesTheParent(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	a, b := closed(3), open(4, "status:in-progress")
	a.SubOf, b.SubOf = 2, 2
	f := newFake(open(2, "status:in-progress"), a, b)
	f.prs["o/r"] = []*fPR{pr(10, "Refs o/r#4", "MERGED", false)}
	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{
		"#4: in-progress → done（PR o/r#10 都已合并）",
		"#2: in-progress → done（子 issue 全关了）",
	})
	if f.issues[4].Open || f.issues[2].Open {
		t.Fatal("both should be closed")
	}
}

func TestReconcileReportsAParentInDesignTodoOrInReviewAsAProblemWithoutFlippingIt(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	all := []*fIssue{open(2, "status:in-design"), open(4, "status:todo"), open(6, "status:in-review")}
	for _, n := range []int{2, 4, 6} {
		k := open(n+1, "status:triage")
		k.SubOf = n
		all = append(all, k)
	}
	f := newFake(all...)
	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{
		"问题：#2 是父 issue，却在 in-design：父 issue 只走 triage → in-progress，讨论完照 idea-loop:issues 的「一组」翻 in-progress（dyna issues set <docs> in-progress 2）",
		"问题：#4 是父 issue，却在 todo：父 issue 只走 triage → in-progress，讨论完照 idea-loop:issues 的「一组」翻 in-progress（dyna issues set <docs> in-progress 4）",
		"问题：#6 是父 issue，却在 in-review：父 issue 只走 triage → in-progress，讨论完照 idea-loop:issues 的「一组」翻 in-progress（dyna issues set <docs> in-progress 6）",
	})
	eq(t, f.issues[2].Labels, []string{"status:in-design"})
	eq(t, len(writes(f.calls)), 0)
}

func TestAnOldStyleParentWithItsOwnPRKeepsTheOldReconcileNoProblemNoAutoDone(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	a := closed(3)
	a.SubOf = 2
	f := newFake(open(2, "status:in-progress"), a)
	f.prs["o/r"] = []*fPR{pr(10, "Refs o/r#2", "OPEN", false)}
	eq(t, run(p, f, "reconcile", p.docs).lines(), []string{"#2: in-progress → in-review（PR o/r#10 都已 ready）"})
	eq(t, f.issues[2].Labels, []string{"status:in-review"})
	eq(t, run(p, f, "reconcile", p.docs).lines(), []string(nil), "an old-style parent in-review with its PR is no problem")
	f.prs["o/r"][0].State = "MERGED"
	eq(t, run(p, f, "reconcile", p.docs).lines(), []string{"#2: in-review → done（PR o/r#10 都已合并）"})
}

func TestSubRemoveRefusesTakingTheLastSubIssueOffAnInProgressParentAndWritesNothing(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	a, b := open(3, "status:todo"), closed(4)
	a.SubOf, b.SubOf = 2, 2
	f := newFake(open(2, "status:in-progress"), a, b)
	refused(t, run(p, f, "sub", "remove", p.docs, "2", "3", "4"), `#2 是 in-progress.*最后一个子 issue.*先把 #2 关成 done 或 canceled`)
	eq(t, f.issues[3].SubOf, 2)
	eq(t, f.issues[4].SubOf, 2)
	eq(t, len(writes(f.calls)), 0)
	refused(t, run(p, f, "sub", "remove", p.docs, "2", "3", "4"), `最后一个子 issue`)
	eq(t, run(p, f, "sub", "remove", p.docs, "2", "3").code, 0)
	refused(t, run(p, f, "sub", "remove", p.docs, "2", "4"), `最后一个子 issue`)
	f.issues[2].Labels = []string{"status:triage"}
	eq(t, run(p, f, "sub", "remove", p.docs, "2", "4").code, 0)
	eq(t, f.issues[4].SubOf, 0)
}

// In a Linear project check reads whether an issue has sub-issues directly from Linear (transitional --parent is
// ignored in favour of platform truth).

func TestCheckWithParentJudgesALinearIssueAsAParent(t *testing.T) {
	ready := docsWith(t, map[string]string{"batch": specText(sp{Issues: "[FA-10]"})}, str(linearStageTracker), "")
	forked := docsWith(t, map[string]string{"batch": specText(sp{Issues: "[FA-10]", Fork: true})}, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-10", 10, "父 issue", "Backlog", []string{"triage"})
	kid := srv.addIssue("FA-11", 11, "子 issue", "Todo", nil)
	kid.ParentKey = "FA-10"
	srv.addIssue("FA-20", 20, "普通 issue", "Backlog", []string{"triage"})
	f := newFake()
	eq(t, runLinear(ready, f, nil, srv, "check", ready.docs, "in-progress", "FA-10").lines(), []string{"FA-10: triage → in-progress 可以翻"})
	refused(t, runLinear(forked, f, nil, srv, "check", forked.docs, "in-progress", "FA-10"), `FA-10：spec 里还有等人定的`)
	refused(t, runLinear(ready, f, nil, srv, "check", ready.docs, "in-progress", "FA-20"), `FA-20：「triage」不能翻成「in-progress」`)
	for _, target := range []string{"todo", "in-design"} {
		refused(t, runLinear(ready, f, nil, srv, "check", ready.docs, target, "FA-10"), `不能翻成「`+target+`」.*父 issue 只走 triage → in-progress`)
	}
	srv.findIssue("FA-10").StateID = "st-inprog"
	srv.findIssue("FA-10").LabelIDs = []string{"lbl-coding"}
	refused(t, runLinear(ready, f, nil, srv, "check", ready.docs, "in-review", "FA-10"), `不能翻成「in-review」.*父 issue 只走 triage → in-progress`)
	eq(t, len(f.raw), 0, "no gh call at all")
}

func TestCheckWithParentOnGitHubGoesByWhatTheIssueSays(t *testing.T) {
	p := docsWith(t, map[string]string{"batch": specText(sp{Issues: "[2]"}), "plain": specText(sp{Issues: "[9]"})}, nil, "")
	kid := open(3, "status:triage")
	kid.SubOf = 2
	f := newFake(open(2, "status:triage"), kid, open(9, "status:triage"))
	eq(t, run(p, f, "check", p.docs, "in-progress", "2", "--parent").lines(), []string{"#2: triage → in-progress 可以翻"})
	eq(t, run(p, f, "check", p.docs, "in-progress", "2").lines(), []string{"#2: triage → in-progress 可以翻"})
	refused(t, run(p, f, "check", p.docs, "in-progress", "9", "--parent"), `#9：「triage」不能翻成「in-progress」`)
	refused(t, run(p, f, "set", p.docs, "todo", "2"), `父 issue 只走 triage → in-progress`)
}

func TestCheckHelpSaysWhatParentIsAndWhenALinearSessionPassesIt(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	r := run(p, nil, "check", "--help")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `--parent\s+.*有子 issue.*Linear`, r.out)
}

func TestCandidatesHelpSaysAParentIsTakenOnlyWhileInTriage(t *testing.T) {
	r := run(docsWith(t, nil, nil, ""), nil, "candidates", "--help")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `父 issue（有子 issue）只在它 triage 时当 triage 候选取`, r.out)
}
