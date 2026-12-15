package sweep

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// prList writes what `gh pr list --state all --json number,url,state,headRefName,createdAt,body` returned to a file.
func prList(t *testing.T, prs ...map[string]any) string {
	t.Helper()
	b, err := json.Marshal(prs)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "prs.json")
	if err := os.WriteFile(f, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

// branchList writes what `git ls-remote --heads origin` printed to a file.
func branchList(t *testing.T, names ...string) string {
	t.Helper()
	lines := []string{}
	for _, n := range names {
		lines = append(lines, "0123abcd\trefs/heads/"+n)
	}
	f := filepath.Join(t.TempDir(), "branches.txt")
	if err := os.WriteFile(f, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func pr(n int, state, branch, created, body string) map[string]any {
	return map[string]any{
		"number": n, "url": "https://example.com/pull/" + itoa(n),
		"state": state, "headRefName": branch, "createdAt": created, "body": body,
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func marker(key string) string {
	return "改了什么……\n\n<!-- design-sweep-key: " + key + " -->\n"
}

func TestAnOpenSweepPRMeansNoNewOneAndReportsTheLinkAndTheDaysWaited(t *testing.T) {
	prs := prList(t,
		pr(41, "MERGED", "design-sweep/duplicate-card", "2026-11-30T02:00:00Z", marker("duplicate-card")),
		pr(57, "OPEN", "design-sweep/stale-banner", "2026-12-10T19:00:00Z", marker("stale-banner")),
		pr(58, "OPEN", "feature/checkout", "2026-12-01T00:00:00Z", ""),
	)
	got, code := run(t, day(15), "pr", "--prs", prs, "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got["verdict"] != PROpen || got["mayOpen"] != false {
		t.Fatalf("an open sweep PR: %v", got)
	}
	open := got["open"].([]any)
	if len(open) != 1 {
		t.Fatalf("only the sweep-prefixed open PR counts: %v", open)
	}
	o := open[0].(map[string]any)
	if o["url"] != "https://example.com/pull/57" || o["key"] != "stale-banner" {
		t.Fatalf("open: %v", o)
	}
	// opened 12-11 03:00 CST, now 12-15 03:00 CST: four whole days
	if o["days"] != float64(4) {
		t.Fatalf("days waited: %v", o["days"])
	}
}

func TestAPushedBranchThatNeverHadAPRIsReopenedAsThisRunsOne(t *testing.T) {
	prs := prList(t,
		pr(41, "MERGED", "design-sweep/duplicate-card", "2026-11-30T02:00:00Z", marker("duplicate-card")),
	)
	branches := branchList(t, "main", "design-sweep/duplicate-card", "design-sweep/unused-tooltip")
	got, code := run(t, day(15), "pr", "--prs", prs, "--branches", branches, "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got["verdict"] != PRUnopened || got["mayOpen"] != true {
		t.Fatalf("a branch with no PR: %v", got)
	}
	un := got["unopened"].([]any)
	if len(un) != 1 {
		t.Fatalf("a branch whose PR was merged is not unopened; main is not a sweep branch: %v", un)
	}
	u := un[0].(map[string]any)
	if u["branch"] != "design-sweep/unused-tooltip" || u["key"] != "unused-tooltip" {
		t.Fatalf("unopened: %v", u)
	}
}

func TestAClosedUnmergedPRsMarkerIsNotProposedAgain(t *testing.T) {
	prs := prList(t,
		pr(41, "MERGED", "design-sweep/duplicate-card", "2026-11-30T02:00:00Z", marker("duplicate-card")),
		pr(44, "CLOSED", "design-sweep/blur-header", "2026-12-01T02:00:00Z", marker("low-contrast-header")),
		// closed with no marker line: the branch name stands in for it
		pr(45, "CLOSED", "design-sweep/old-modal", "2026-12-02T02:00:00Z", "no marker here"),
	)
	branches := branchList(t, "design-sweep/blur-header")
	got, code := run(t, day(15), "pr", "--prs", prs, "--branches", branches, "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got["verdict"] != PRFree || got["mayOpen"] != true {
		t.Fatalf("nothing open, nothing half way: %v", got)
	}
	if c := strings.Join(list(got["closed"]), ","); c != "low-contrast-header,old-modal" {
		t.Fatalf("closed markers: %s", c)
	}
	if len(got["unopened"].([]any)) != 0 {
		t.Fatalf("a branch whose PR was closed is not unopened: %v", got["unopened"])
	}
}

func TestWhenThePRListCannotBeHadNothingIsOpenedAndTheReasonIsSaid(t *testing.T) {
	got, code := run(t, day(15), "pr", "--unavailable", "gh: authentication required", "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got["verdict"] != PRUnavailable || got["mayOpen"] != false || got["reason"] != "gh: authentication required" {
		t.Fatalf("unavailable: %v", got)
	}
}

func TestAnOpenPRWinsOverAHalfWayBranch(t *testing.T) {
	prs := prList(t, pr(57, "OPEN", "design-sweep/stale-banner", "2026-12-10T19:00:00Z", marker("stale-banner")))
	branches := branchList(t, "design-sweep/stale-banner", "design-sweep/unused-tooltip")
	got, _ := run(t, day(15), "pr", "--prs", prs, "--branches", branches, "--json")
	if got["verdict"] != PROpen || got["mayOpen"] != false {
		t.Fatalf("an open PR means nothing new, even a half-way branch waits: %v", got)
	}
}

func TestThePrefixIsTheCallersAndABadListIsRefused(t *testing.T) {
	prs := prList(t, pr(9, "OPEN", "ui-sweep/x", "2026-12-14T19:00:00Z", ""))
	got, _ := run(t, day(15), "pr", "--prs", prs, "--prefix", "ui-sweep/", "--json")
	if got["verdict"] != PROpen {
		t.Fatalf("a caller's own prefix: %v", got)
	}
	if _, code := run(t, day(15), "pr", "--json"); code != 1 {
		t.Fatalf("no --prs and no --unavailable: want exit 1, got %d", code)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(bad, []byte("not json"), 0o644)
	if _, code := run(t, day(15), "pr", "--prs", bad, "--json"); code != 1 {
		t.Fatalf("a list that is not JSON: want exit 1, got %d", code)
	}
}
