package issues_test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// rolloutWorld is the repository o/r with one Project (#7) the rollout is about:
//
//	#3 A triage, #4 B in-progress, #5 C todo under #6 G (G is not in the Project), #10 S1 and #11 S2 (the rollout's
//	steps), #13 under S1, #9 closed, #20 a pull request, an issue #8 of another repository, a draft card.
//
// #8 of o/r is open and not in the Project, so a mix-up of numbers across repositories would block it.
func rolloutWorld() (*fake, *fProject) {
	a, b, c, g := open(3, "status:triage"), open(4, "status:in-progress"), open(5, "status:todo"), open(6, "status:triage")
	c.SubOf = 6
	s1, s2, s11 := open(10, "status:triage"), open(11, "status:triage"), open(13, "status:triage")
	s11.SubOf = 10
	pull := open(20)
	pull.Pull = true
	f := newFake(a, b, c, g, open(8, "status:triage"), closed(9), s1, s2, s11, pull)
	proj := &fProject{ID: "P7", Number: 7, Items: []fItem{
		{3, "o/r", "Issue"}, {4, "o/r", "Issue"}, {5, "o/r", "Issue"}, {9, "o/r", "Issue"}, {10, "o/r", "Issue"}, {11, "o/r", "Issue"},
		{13, "o/r", "Issue"}, {20, "o/r", "PullRequest"}, {8, "x/y", "Issue"}, {0, "", "DraftIssue"},
	}}
	f.projects = []*fProject{proj}
	f.itemPage = 3 // the Project is read page by page
	return f, proj
}

func newRollout(t *testing.T, p project, f *fake, extra ...string) result {
	t.Helper()
	argv := append([]string{"new", p.docs, "放量", fileWith(t, parentBody), "--kind=rollout"}, extra...)
	return run(p, f, argv...)
}

func blockedBy(f *fake, n int) []int { return f.issues[n].BlockedBy }

// blockPosts are the "n is blocked by m" writes in the calls, as "n<-m".
func blockPosts(f *fake) []string {
	var out []string
	re := regexp.MustCompile(`issues/(\d+)/dependencies/blocked_by$`)
	for _, c := range f.calls {
		if len(c) > 5 && c[0] == "api" && c[2] == "POST" {
			if m := re.FindStringSubmatch(c[3]); m != nil {
				var id int
				fmt.Sscanf(strings.Split(c[5], "=")[1], "%d", &id)
				out = append(out, fmt.Sprintf("%s<-%d", m[1], id-1000))
			}
		}
	}
	return out
}

func blockRemovals(f *fake) int {
	n := 0
	for _, c := range f.calls {
		if len(c) > 3 && c[0] == "api" && c[2] == "DELETE" && strings.Contains(c[3], "blocked_by") {
			n++
		}
	}
	return n
}

func TestNewRolloutBlocksTheProjectsOpenIssuesExceptItsOwnItsSubIssuesAndWhatIsNotAnIssueOfThisRepo(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, proj := rolloutWorld()
	r := newRollout(t, p, f, "--project=7", "--sub=10,11")
	eq(t, r.code, 0, r.err)
	lines := r.lines()
	eq(t, lines[0], "21", "the new number comes first")
	eq(t, lines[1:4], []string{"#3: 被放量 #21 挡着", "#4: 被放量 #21 挡着", "#5: 被放量 #21 挡着"})
	eq(t, len(lines), 5, r.out)
	mustMatch(t, `^放量 #21 标挡时已经在做的 issue.*：#4（in-progress）$`, lines[4])
	eq(t, sorted(f.issues[21].Labels), []string{"kind:rollout", "status:triage"})
	eq(t, []int{f.issues[10].SubOf, f.issues[11].SubOf}, []int{21, 21})
	if last := proj.Items[len(proj.Items)-1]; last.Number != 21 {
		t.Fatalf("the rollout parent was not put in the Project: %v", proj.Items)
	}
	for _, n := range []int{3, 4, 5} {
		eq(t, blockedBy(f, n), []int{21}, fmt.Sprint("#", n))
	}
	for _, n := range []int{21, 10, 11, 13, 6, 8, 9, 20} {
		eq(t, len(blockedBy(f, n)), 0, fmt.Sprint("#", n))
	}
	eq(t, blockRemovals(f), 0)
}

func TestNewRolloutWithoutAProjectIsRefusedAndNothingIsCreated(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, _ := rolloutWorld()
	r := newRollout(t, p, f, "--sub=10")
	refused(t, r, `--project`)
	eq(t, len(writes(f.calls)), 0)
	refused(t, newRollout(t, p, f, "--project=99", "--sub=10"), `#99`)
	eq(t, len(writes(f.calls)), 0, "a Project that does not exist is found before the issue is opened")
	refused(t, run(p, f, "new", p.docs, "普通", fileWith(t, parentBody), "--kind=bug", "--project=7"), `--kind=rollout`)
	refused(t, newRollout(t, p, f, "--project=7", "--priority=P1", "--sub=10"), `放量父 issue 不带`)
	eq(t, len(writes(f.calls)), 0)
	eq(t, len(f.issues), 10)
}

func TestNewRolloutWithoutASubIssueIsRefusedAndNothingIsCreated(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, _ := rolloutWorld()
	refused(t, newRollout(t, p, f, "--project=7"), `--sub`)
	refused(t, newRollout(t, p, f, "--project=7", "--sub=99"), `#99`)
	eq(t, len(writes(f.calls)), 0)
	eq(t, len(f.issues), 10)
}

func TestHangingAnIssueOfTheProjectUnderTheRolloutParentLaterFreesItFromTheRollout(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, _ := rolloutWorld()
	r := newRollout(t, p, f, "--project=7", "--sub=10")
	eq(t, r.code, 0, r.err)
	eq(t, blockedBy(f, 11), []int{21})
	r = run(p, f, "sub", "add", p.docs, "21", "11")
	eq(t, r.code, 0, r.err)
	eq(t, blockRemovals(f), 1)
	eq(t, len(f.issues[11].BlockedBy), 0)
	eq(t, blockedBy(f, 3), []int{21}, "the others stay blocked")
}

func TestReconcileBlocksWhatJoinedTheProjectSinceAndNothingTwice(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, proj := rolloutWorld()
	eq(t, newRollout(t, p, f, "--project=7", "--sub=10,11").code, 0)
	before := len(blockPosts(f))
	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, len(r.lines()), 0, r.out)
	eq(t, len(blockPosts(f)), before)
	f.issues[12] = open(12, "status:in-review")
	f.issues[14] = open(14, "status:triage")
	proj.Items = append(proj.Items, fItem{12, "o/r", "Issue"})
	r = run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	got := r.lines()
	eq(t, got[0], "#12: 被放量 #21 挡着（补标）")
	mustMatch(t, `#12（in-review）`, got[1])
	eq(t, len(got), 2, r.out)
	eq(t, blockedBy(f, 12), []int{21})
	eq(t, len(blockedBy(f, 14)), 0)
	eq(t, len(blockPosts(f)), before+1, "A, B and C are not marked a second time")
	eq(t, blockRemovals(f), 0)
}

func TestReconcileBlocksInAProjectTheRolloutParentJoinedLater(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, _ := rolloutWorld()
	eq(t, newRollout(t, p, f, "--project=7", "--sub=10,11").code, 0)
	f.issues[12] = open(12, "status:todo")
	other := &fProject{ID: "P8", Number: 8, Items: []fItem{{12, "o/r", "Issue"}, {21, "o/r", "Issue"}}}
	f.projects = append(f.projects, other)
	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#12: 被放量 #21 挡着（补标）"})
}

func TestAnIssueBlockedBySomethingElseIsStillBlockedByTheRollout(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, _ := rolloutWorld()
	f.issues[3].BlockedBy = []int{6}
	eq(t, newRollout(t, p, f, "--project=7", "--sub=10,11").code, 0)
	eq(t, blockedBy(f, 3), []int{6, 21})
}

func TestWhenTheRolloutParentClosesTheyAreFreeAgainWithoutAnyBlockBeingRemoved(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, _ := rolloutWorld()
	for _, n := range []int{3, 6, 8, 10} {
		f.issues[n].Labels = append(f.issues[n].Labels, "priority:P1")
	}
	eq(t, newRollout(t, p, f, "--project=7", "--sub=10,11").code, 0)
	triage := func() []int {
		r := run(p, f, "candidates", p.docs, "--state=triage")
		eq(t, r.code, 0, r.err)
		var rows []map[string]any
		must(t, json.Unmarshal([]byte(r.out), &rows))
		return nums(rows)
	}
	eq(t, triage(), []int{6, 8, 21}, "#3 is blocked by the rollout; #6 and #21 are parents in triage, #8 is outside the Project")
	f.issues[21].Open = false
	eq(t, triage(), []int{3, 6, 8})
	posts := len(blockPosts(f))
	f.issues[30] = open(30, "status:triage")
	f.projects[0].Items = append(f.projects[0].Items, fItem{30, "o/r", "Issue"})
	eq(t, len(run(p, f, "reconcile", p.docs).lines()), 0)
	eq(t, len(blockPosts(f)), posts)
	eq(t, blockRemovals(f), 0)
}

func TestTheRolloutsStepsAreDispatchedOneByOne(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	rollout, s1, s2 := open(2, "kind:rollout", "status:in-progress"), open(3, "status:todo", "priority:P1"), open(4, "status:todo", "priority:P1")
	s1.SubOf, s2.SubOf = 2, 2
	s2.BlockedBy = []int{3}
	f := newFake(rollout, s1, s2)
	r := run(p, f, "candidates", p.docs, "--state=todo")
	eq(t, r.code, 0, r.err)
	var rows []map[string]any
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, nums(rows), []int{3})
	s1.Open = false
	r = run(p, f, "candidates", p.docs, "--state=todo")
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, nums(rows), []int{4}, "the next step is free once the one before it closes")
}

func TestReconcileDoesNotBlockForARolloutParentItClosesInTheSamePass(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, _ := rolloutWorld()
	eq(t, newRollout(t, p, f, "--project=7", "--sub=10,11").code, 0)
	f.issues[21].Labels = []string{"kind:rollout", "status:in-progress"}
	f.issues[10].Open, f.issues[11].Open = false, false
	f.issues[13].SubOf = 0
	f.issues[40] = open(40, "status:triage")
	f.projects[0].Items = append(f.projects[0].Items, fItem{40, "o/r", "Issue"})
	posts := len(blockPosts(f))
	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	if f.issues[21].Open {
		t.Fatalf("the rollout parent should be done: %s", r.out)
	}
	eq(t, len(blockPosts(f)), posts, "a rollout parent closed in this pass blocks nobody new")
	eq(t, len(blockedBy(f, 40)), 0)
}

func TestKindSwapsToRolloutOnlyForAnIssueThatAlreadyHasSubIssuesAndLabelsMakesItsLabel(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	parent, step, plain := open(7, "status:todo", "kind:improvement"), open(8, "status:todo"), open(9, "status:todo", "kind:bug")
	step.SubOf = 7
	f := newFake(parent, step, plain)
	refused(t, run(p, f, "kind", p.docs, "9", "rollout"), `没有子 issue`)
	eq(t, sorted(f.issues[9].Labels), []string{"kind:bug", "status:todo"})
	eq(t, len(writes(f.calls)), 0)
	r := run(p, f, "kind", p.docs, "7", "rollout")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#7: kind:rollout"})
	eq(t, sorted(f.issues[7].Labels), []string{"kind:rollout", "status:todo"})
	f.labels = nil
	run(p, f, "labels", p.docs)
	if !contains(f.labels, "kind:rollout") {
		t.Fatalf("labels made %v", f.labels)
	}
}

func TestReconcileBlocksOnlyForARolloutParentThatHasSubIssues(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f, proj := rolloutWorld()
	f.issues[50] = open(50, "status:triage", "kind:rollout")
	proj.Items = append(proj.Items, fItem{50, "o/r", "Issue"})
	r := run(p, f, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, len(r.lines()), 0, r.out)
	eq(t, len(blockPosts(f)), 0)
}

func TestNewHelpSaysWhichStatesAnOrdinaryIssueAndAParentTake(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	r := run(p, nil, "new", "--help")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `--state string\s+普通 issue：backlog（默认）或 todo；父 issue 和放量父 issue：triage（默认）或 backlog`, r.out)
}
