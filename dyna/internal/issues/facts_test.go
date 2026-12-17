package issues_test

import (
	"fmt"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

func unlabeled(name, at string) event {
	e := labeled(name, at)
	e.Event = "unlabeled"
	return e
}

func closedAt(at string) event { return event{Event: "closed", CreatedAt: at} }

func TestTheStatusTimelineIsLaidOutFromLabeledAndUnlabeledEvents(t *testing.T) {
	i := open(1, "status:in-review")
	i.Events = []event{
		labeled("priority:P1", "2026-01-01T00:00:00Z"), // not a status
		labeled("status:triage", "2026-01-02T00:00:00Z"),
		unlabeled("status:triage", "2026-01-03T00:00:00Z"),
		labeled("status:in-design", "2026-01-03T00:00:00Z"),
		labeled("status:todo", "2026-01-04T00:00:00Z"), // the label of in-design was never taken off: a new status ends it
		labeled("status:in-progress", "2026-01-05T00:00:00Z"),
		unlabeled("status:in-progress", "2026-01-06T00:00:00Z"),
		labeled("status:in-review", "2026-01-06T00:00:00Z"),
		closedAt("2026-01-07T00:00:00Z"), // closed with its label still on
	}
	got, err := issues.StateTimeline(newFake(i).gh, 1)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, got, []issues.Segment{
		{State: "triage", Start: "2026-01-02T00:00:00Z", End: "2026-01-03T00:00:00Z"},
		{State: "in-design", Start: "2026-01-03T00:00:00Z", End: "2026-01-04T00:00:00Z"},
		{State: "todo", Start: "2026-01-04T00:00:00Z", End: "2026-01-05T00:00:00Z"},
		{State: "in-progress", Start: "2026-01-05T00:00:00Z", End: "2026-01-06T00:00:00Z"},
		{State: "in-review", Start: "2026-01-06T00:00:00Z", End: "2026-01-07T00:00:00Z"},
	})
}

func TestTheStatusTimelineReadsEveryPageOfEvents(t *testing.T) {
	i := open(1, "status:in-progress")
	for k := 0; k < 120; k++ {
		i.Events = append(i.Events, labeled("priority:P1", fmt.Sprintf("2026-01-%02dT00:00:00Z", k%28+1)))
	}
	i.Events = append(i.Events, labeled("status:triage", "2026-02-01T00:00:00Z"))
	for k := 0; k < 120; k++ {
		i.Events = append(i.Events, labeled("priority:P2", "2026-02-02T00:00:00Z"))
	}
	i.Events = append(i.Events, labeled("status:in-progress", "2026-03-01T00:00:00Z"))
	f := newFake(i)
	got, err := issues.StateTimeline(f.gh, 1)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, got, []issues.Segment{
		{State: "triage", Start: "2026-02-01T00:00:00Z", End: "2026-03-01T00:00:00Z"},
		{State: "in-progress", Start: "2026-03-01T00:00:00Z"},
	})
	pages := 0
	for _, c := range f.raw {
		if len(c) > 1 && c[0] == "api" {
			pages++
		}
	}
	eq(t, pages, 3, "243 events are three pages")
}

// the timeline is what the dispatch order reads: the start of the latest stretch in a state, the same value as when
// it was read straight off the labeled events (TestCandidatesAnIssueWithMoreEventsThanAPageIsReadPageByPage and the
// time-in-todo test above hold the rest).
func TestTheLatestStartOfAStateIsTheLatestLabeledEvenWhenTheLabelWasTakenOffBetween(t *testing.T) {
	t0 := "status:todo"
	mk := func(n int, ev ...event) *fIssue {
		i := open(n, t0)
		i.CreatedAt = "2026-01-01T00:00:00Z"
		i.Events = ev
		return i
	}
	f := newFake(
		mk(1, labeled(t0, "2026-03-01T00:00:00Z")),
		mk(2, labeled(t0, "2026-02-01T00:00:00Z"), unlabeled(t0, "2026-02-02T00:00:00Z"), labeled("status:in-progress", "2026-02-02T00:00:00Z"), unlabeled("status:in-progress", "2026-02-20T00:00:00Z"), labeled(t0, "2026-02-20T00:00:00Z")),
	)
	eq(t, nums(candidatesOf(t, f)), []int{2, 1})
}

func TestAnIssuesOutcomeIsDoneCanceledOrOpen(t *testing.T) {
	for _, c := range []struct {
		name string
		it   issues.Issue
		want string
	}{
		{"open", issues.Issue{Open: true, Labels: []string{"status:in-progress"}}, "open"},
		{"closed as completed", issues.Issue{Reason: "completed"}, "done"},
		{"closed without a reason", issues.Issue{}, "done"},
		{"closed as not planned", issues.Issue{Reason: "not_planned"}, "canceled"},
		{"closed as completed but labeled canceled", issues.Issue{Reason: "completed", Labels: []string{"status:canceled"}}, "canceled"},
		{"open and labeled canceled is still open", issues.Issue{Open: true, Labels: []string{"status:canceled"}}, "open"},
	} {
		eq(t, issues.OutcomeOf(c.it), c.want, c.name)
	}
}

func human() *account { return &account{Login: "harold", Type: "User"} }

func TestFactsCountWhatAHumanWroteOnThePullRequestsOfTheIssue(t *testing.T) {
	issue := closed(2)
	issue.Events = []event{labeled("status:in-progress", "2026-01-02T00:00:00Z")}
	prIssue := open(5)
	prIssue.Pull = true
	prIssue.Comments = []comment{
		{Body: "这里要改", User: human()},
		{Body: "bot 说的", User: &account{Login: "someone", Type: "Bot"}},
		{Body: "app 说的", User: &account{Login: "idea-loop-app[bot]", Type: "User"}},
		{Body: issues.AIMarker + "\n\nidea-loop 的评论", User: human()},
		{Body: "<!-- idea-loop -->\n历史 HTML 标记评论", User: human()},
		{Body: "<!-- idea-loop-archive {\"kind\":\"review\",\"round\":1} -->\n> 记录", User: human()},
		{Body: "🤖 idea-loop：旧前缀", User: human()},
		{Body: "   ", User: human()},
	}
	f := newFake(issue, prIssue)
	f.prs["o/r"] = []*fPR{pr(5, "Refs o/r#2", "OPEN", false), pr(6, "Refs o/r#9", "OPEN", false)}
	f.reviews = map[int][]comment{5: {
		{Body: "", State: "COMMENTED", User: human()},         // only wraps the inline comments below
		{Body: "整体要重做", State: "COMMENTED", User: human()},    // counts
		{Body: "", State: "CHANGES_REQUESTED", User: human()}, // counts
		{Body: "", State: "APPROVED", User: human()},          // does not
		{Body: "还没提交", State: "PENDING", User: human()},       // does not
		{Body: "bot 的", State: "COMMENTED", User: &account{Login: "x[bot]"}},
	}}
	f.reviewComments = map[int][]comment{5: {
		{Body: "这行不对", User: human()},
		{Body: "这行也不对", User: human()},
		{Body: "bot 的行评", User: &account{Login: "y", Type: "Bot"}},
	}}
	// a PR of another issue is not read
	f.reviewComments[6] = []comment{{Body: "别的 issue 的", User: human()}}

	got, err := issues.ReadFacts(f.gh, 2, "o/r")
	if err != nil {
		t.Fatal(err)
	}
	eq(t, got.Outcome, "done")
	eq(t, got.PRComments, 1+2+2, "1 plain comment, 2 reviews that say something, 2 review comments")
	eq(t, got.Timeline, []issues.Segment{{State: "in-progress", Start: "2026-01-02T00:00:00Z", End: ""}})
}

func TestFactsOfAnIssueWithNoPullRequestAreZeroComments(t *testing.T) {
	f := newFake(open(3, "status:todo"))
	got, err := issues.ReadFacts(f.gh, 3, "o/r")
	if err != nil {
		t.Fatal(err)
	}
	eq(t, got.Outcome, "open")
	eq(t, got.PRComments, 0)
}

func TestFactsPassOnWhatGHSaidWhenItFails(t *testing.T) {
	f := newFake(open(3, "status:todo"))
	f.fails = func(args []string) bool { return args[0] == "pr" }
	if _, err := issues.ReadFacts(f.gh, 3, "o/r"); err == nil {
		t.Fatal("a failed read is an error")
	}
}

func TestANotFoundIsToldFromAGHThatCannotReachGitHub(t *testing.T) {
	notFound := &issues.GHError{Stderr: "gh: Not Found (HTTP 404)", Err: fmt.Errorf("exit 1")}
	dropped := &issues.GHError{Stderr: `Post "https://api.github.com/graphql": EOF`, Err: fmt.Errorf("exit 1")}
	eq(t, []bool{issues.IsNotFound(notFound), issues.IsNotFound(dropped), issues.IsNotFound(nil)}, []bool{true, false, false})
}
