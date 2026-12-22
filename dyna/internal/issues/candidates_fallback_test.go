package issues_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

func TestCandidatesTriageP2BucketsUseStateTimeAndNumber(t *testing.T) {
	var list []*fIssue
	for n := 1; n <= 8; n++ {
		priority, kind := "priority:P2", "kind:improvement"
		if n <= 2 {
			priority = "priority:P1"
		}
		if n == 2 || n == 3 || n == 4 {
			kind = "kind:bug"
		}
		if n == 7 {
			priority = "priority:P0"
		}
		if n == 8 {
			priority = "priority:P3"
		}
		it := open(n, "status:triage", priority, kind)
		it.CreatedAt = "2026-01-01T00:00:00Z"
		if n == 2 || n == 4 {
			it.Events = []event{labeled("status:triage", "2026-02-02T00:00:00Z")}
		}
		if n == 3 {
			it.Events = []event{labeled("status:triage", "2026-02-01T00:00:00Z"), labeled("status:todo", "2026-02-02T00:00:00Z"), labeled("status:triage", "2026-03-01T00:00:00Z")}
		}
		list = append(list, it)
	}
	f := newFake(list...)
	eq(t, nums(candidatesOf(t, f, "--state=triage")), []int{7, 1, 2, 4, 3, 5, 6})
	eq(t, reads(f), []string{"api repos/o/r/issues/1/events", "api repos/o/r/issues/2/events", "api repos/o/r/issues/3/events", "api repos/o/r/issues/4/events", "api repos/o/r/issues/5/events", "api repos/o/r/issues/6/events"})
}

func TestCandidatesEventReadsHaveBoundedConcurrency(t *testing.T) {
	var list []*fIssue
	for n := 1; n <= 20; n++ {
		list = append(list, open(n, "status:triage", "priority:P2", "kind:bug"))
	}
	mine := open(30, "status:triage", "priority:P3")
	mine.Assignees = []string{"me"}
	f := newFake(append(list, mine)...)
	var active, peak atomic.Int32
	var once sync.Once
	release := make(chan struct{})
	timer := time.AfterFunc(3*time.Second, func() { once.Do(func() { close(release) }) })
	defer timer.Stop()
	gh := func(args []string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "/events") {
			n := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); n > old; old = peak.Load() {
				if peak.CompareAndSwap(old, n) {
					break
				}
			}
			if n == 8 {
				once.Do(func() { close(release) })
			}
			<-release
		}
		return f.gh(args)
	}
	p := docsWith(t, nil, nil, "")
	r := cliWithGH(p, gh, "issues", "candidates", p.docs, "--state=triage")
	eq(t, r.code, 0, r.err)
	eq(t, peak.Load(), int32(8))
	var rows []map[string]any
	must(t, json.Unmarshal([]byte(r.out), &rows))
	want := []int{30}
	for n := 1; n <= 20; n++ {
		want = append(want, n)
	}
	eq(t, nums(rows), want)
	eq(t, len(reads(f)), 21, "only the twenty unassigned issues and viewer are read")
}

func TestCandidatesTriageP2FallbackAndMineConcat(t *testing.T) {
	for _, state := range []string{"triage", "todo", "in-design"} {
		t.Run(state, func(t *testing.T) {
			status := "status:" + state
			mine := open(10, status, "priority:P3", "kind:feature")
			mine.Assignees = []string{"other", "me"}
			other := open(11, status, "priority:P0")
			other.Assignees = []string{"other"}
			f := newFake(mine, other, open(1, status, "priority:P0"), open(2, status, "priority:P1"), open(3, status, "priority:P2"), open(4, status, "priority:P2", "kind:bug"), open(5, status, "priority:P3"), open(6, status))
			rows := candidatesOf(t, f, "--state="+state)
			want := []int{10, 1, 2, 3, 4, 5, 6}
			if state == "triage" {
				want = []int{10, 1, 2, 4, 3}
			}
			eq(t, nums(rows), want)
			for j, row := range rows {
				if j == 0 {
					eq(t, row["assignee"], "me")
					eq(t, row["kind"], "feature")
				} else {
					eq(t, row["assignee"], nil)
				}
				if row["number"] == float64(4) {
					eq(t, row["kind"], "bug")
				}
				if row["number"] == float64(1) {
					_, present := row["kind"]
					eq(t, present, false)
				}
			}
			if state == "triage" {
				eq(t, reads(f), []string{"api user"}, "single-entry buckets need no events")
			}
			eq(t, nums(candidatesOf(t, f, "2", "--state="+state)), []int{10, 1})
		})
	}
}

func TestLinearCandidatesTriageP2FallbackAndMineConcat(t *testing.T) {
	for _, state := range []string{"triage", "todo", "in-design"} {
		t.Run(state, func(t *testing.T) {
			p := docsWith(t, nil, str(linearStageTracker), "")
			srv := newFakeLinearServer()
			srv.labels = append(srv.labels, issues.LinearLabel{ID: "feature", Name: "Feature"}, issues.LinearLabel{ID: "improvement", Name: "Improvement"})
			for n, priority := range []int{1, 2, 3, 3, 4, 0, 4, 1} {
				labels := []string{}
				st := "Backlog"
				if state == "todo" {
					st = "Todo"
				} else {
					labels = append(labels, state)
				}
				if n == 2 {
					labels = append(labels, "Improvement")
				}
				if n == 3 {
					labels = append(labels, "Bug")
				}
				if n == 6 {
					labels = append(labels, "Feature")
				}
				it := srv.addIssue(fmt.Sprintf("FA-%d", n+1), n+1, "candidate", st, labels)
				it.Priority = priority
				it.UpdatedAt = fmt.Sprintf("2026-12-%02dT00:00:00Z", n+1)
				if n == 6 {
					it.Assignee = &issues.LinearUser{ID: "u-me"}
				}
				if n == 7 {
					it.Assignee = &issues.LinearUser{ID: "u-other"}
				}
			}
			r := runLinear(p, newFake(), nil, srv, "candidates", p.docs, "--state="+state)
			eq(t, r.code, 0, r.err)
			var rows []map[string]any
			must(t, json.Unmarshal([]byte(r.out), &rows))
			var got []string
			for j, row := range rows {
				got = append(got, row["number"].(string))
				if j == 0 {
					eq(t, row["assignee"], "me")
					eq(t, row["kind"], "feature")
				} else {
					eq(t, row["assignee"], nil)
				}
				if row["number"] == "FA-3" {
					eq(t, row["kind"], "improvement")
				}
				if row["number"] == "FA-4" {
					eq(t, row["kind"], "bug")
				}
				if row["number"] == "FA-1" {
					_, has := row["kind"]
					eq(t, has, false)
				}
			}
			want := "FA-7 FA-1 FA-2 FA-3 FA-4 FA-5 FA-6"
			if state == "triage" {
				want = "FA-7 FA-1 FA-2 FA-4 FA-3"
			}
			eq(t, strings.Join(got, " "), want)
		})
	}
}

func TestLinearCandidatesKindGroupAndTimeFallback(t *testing.T) {
	for _, group := range []string{"", "Kinds"} {
		t.Run(group, func(t *testing.T) {
			tracker := linearStageTracker
			if group != "" {
				tracker += "\n## 分类 label\n\n- 类型：label 组 `Kinds`\n"
			}
			p := docsWith(t, nil, str(tracker), "")
			srv := newFakeLinearServer()
			srv.labels = append(srv.labels,
				issues.LinearLabel{ID: "kind-bug", Name: "bUg", ParentName: "Kinds", ParentID: "kind-group"},
				issues.LinearLabel{ID: "kind-feature", Name: "Feature", ParentName: "Kinds", ParentID: "kind-group"})
			for n := 1; n <= 6; n++ {
				it := srv.addIssue(fmt.Sprintf("FA-%d", n), n, "candidate", "Backlog", []string{"triage"})
				it.Priority = 3
				it.UpdatedAt = "2026-12-10T00:00:00Z"
				if n == 1 {
					it.LabelIDs = append(it.LabelIDs, "lbl-bug")
				}
				if n == 2 || n == 3 {
					it.LabelIDs = append(it.LabelIDs, "kind-bug")
				}
				if n == 4 {
					it.LabelIDs = append(it.LabelIDs, "kind-feature")
					it.UpdatedAt = ""
					it.CreatedAt = "2026-11-01T00:00:00Z"
				}
				if n == 5 || n == 6 {
					it.Assignee = &issues.LinearUser{ID: "u-me"}
					if n == 6 {
						it.LabelIDs = append(it.LabelIDs, "kind-bug")
					}
				}
			}
			r := runLinear(p, newFake(), nil, srv, "candidates", p.docs, "--state=triage")
			eq(t, r.code, 0, r.err)
			var rows []map[string]any
			must(t, json.Unmarshal([]byte(r.out), &rows))
			var got []string
			for _, row := range rows {
				got = append(got, row["number"].(string))
			}
			want := []string{"FA-5", "FA-6", "FA-1", "FA-2", "FA-3", "FA-4"}
			if group != "" {
				want = []string{"FA-5", "FA-6", "FA-2", "FA-3", "FA-4", "FA-1"}
			}
			eq(t, got, want)
			if group != "" {
				_, has := rows[5]["kind"]
				eq(t, has, false)
			}
		})
	}
}
