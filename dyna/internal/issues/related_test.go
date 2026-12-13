package issues_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func containsInt(xs []int, target int) bool {
	for _, x := range xs {
		if x == target {
			return true
		}
	}
	return false
}

func removeInt(xs []int, target int) []int {
	var out []int
	for _, x := range xs {
		if x != target {
			out = append(out, x)
		}
	}
	return out
}

func TestRelatedAddListRemoveRoundTrip(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	done := closed(12)
	canceled := closed(13)
	canceled.Reason = "not_planned"
	f := newFake(open(10, "status:triage"), open(11, "status:todo"), done, canceled)

	// Empty list returns [].
	r := run(p, f, "related", "list", p.docs, "10")
	eq(t, r.code, 0, r.err)
	eq(t, strings.TrimSpace(r.out), "[]")

	// Add multiple related issues at once.
	r = run(p, f, "related", "add", p.docs, "10", "11", "12", "13")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#10: 相关 #11", "#10: 相关 #12", "#10: 相关 #13"})

	// Verify GraphQL mutation arguments included issueId and relatedIssueId.
	var sawAdd bool
	for _, call := range f.calls {
		joined := strings.Join(call, " ")
		if strings.Contains(joined, "addRelatesTo") && strings.Contains(joined, "issue=N10") && strings.Contains(joined, "related=N11") {
			sawAdd = true
		}
	}
	if !sawAdd {
		t.Fatalf("expected addRelatesTo graphql call with issue=N10 related=N11, calls=%v", f.calls)
	}

	// List on #10 returns all three with StateOf converted.
	r = run(p, f, "related", "list", p.docs, "10")
	eq(t, r.code, 0, r.err)
	var rows []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		State  string `json:"state"`
		Open   bool   `json:"open"`
	}
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 3)
	eq(t, rows[0].Number, 11)
	eq(t, rows[0].State, "todo")
	eq(t, rows[0].Open, true)
	eq(t, rows[1].Number, 12)
	eq(t, rows[1].State, "done")
	eq(t, rows[1].Open, false)
	eq(t, rows[2].Number, 13)
	eq(t, rows[2].State, "canceled")
	eq(t, rows[2].Open, false)

	// Symmetric: #11 also lists #10.
	r = run(p, f, "related", "list", p.docs, "11")
	eq(t, r.code, 0, r.err)
	rows = nil
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 1)
	eq(t, rows[0].Number, 10)
	eq(t, rows[0].State, "triage")

	// Remove #11 and #12 from #10.
	r = run(p, f, "related", "remove", p.docs, "10", "11", "12")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"#10: 取消相关 #11", "#10: 取消相关 #12"})

	// Only #13 remains on #10; #11 now lists [].
	r = run(p, f, "related", "list", p.docs, "10")
	eq(t, r.code, 0, r.err)
	rows = nil
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 1)
	eq(t, rows[0].Number, 13)

	r = run(p, f, "related", "list", p.docs, "11")
	eq(t, r.code, 0, r.err)
	eq(t, strings.TrimSpace(r.out), "[]")
}

func TestRelatedValidationAndErrors(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f := newFake(open(10), open(11))

	// Self-relation rejected before any writes.
	refused(t, run(p, f, "related", "add", p.docs, "10", "10"), `不能跟自己`)
	refused(t, run(p, f, "related", "add", p.docs, "10", "11", "10"), `不能跟自己`)
	refused(t, run(p, f, "related", "remove", p.docs, "10", "10"), `不能跟自己`)
	eq(t, len(f.calls), 0)

	// Non-numeric issue numbers rejected.
	refused(t, run(p, f, "related", "add", p.docs, "abc", "11"), `不是数字`)
	refused(t, run(p, f, "related", "add", p.docs, "10", "xyz"), `不是数字`)
	refused(t, run(p, f, "related", "list", p.docs, "abc"), `不是数字`)

	// Missing arguments rejected with usage.
	refused(t, run(p, f, "related", "add", p.docs, "10"), `usage: dyna issues related add`)
	refused(t, run(p, f, "related", "remove", p.docs, "10"), `usage: dyna issues related remove`)
	refused(t, run(p, f, "related", "list", p.docs), `usage: dyna issues related list`)

	// GraphQL / gh error is propagated, not swallowed.
	f.fails = func(args []string) bool {
		return len(args) >= 2 && args[0] == "api" && args[1] == "graphql"
	}
	r := run(p, f, "related", "add", p.docs, "10", "11")
	if r.code == 0 {
		t.Fatalf("expected error on graphql failure, got exit 0")
	}
	if !strings.Contains(r.err, "EOF") {
		t.Fatalf("expected EOF error, got %q", r.err)
	}
}

func TestRelatedRefusedOnLinearProject(t *testing.T) {
	linear := "# Issue tracker：Linear\n"
	p := docsWith(t, nil, &linear, "")
	f := newFake()

	for _, sub := range [][]string{
		{"related", "add", p.docs, "10", "11"},
		{"related", "remove", p.docs, "10", "11"},
		{"related", "list", p.docs, "10"},
	} {
		r := run(p, f, sub...)
		refused(t, r, `Linear`)
	}
	eq(t, len(f.calls), 0)
}
