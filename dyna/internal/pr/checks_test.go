package pr_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/githubapp"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pr"
)

type rollupItem struct {
	Typename    string `json:"__typename"`
	Name        string `json:"name,omitempty"`
	Status      string `json:"status,omitempty"`
	Conclusion  string `json:"conclusion,omitempty"`
	DetailsURL  string `json:"detailsUrl,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`
	Context     string `json:"context,omitempty"`
	State       string `json:"state,omitempty"`
	TargetURL   string `json:"targetUrl,omitempty"`
	CreatedAt   string `json:"createdAt,omitempty"`
}

type prViewPayload struct {
	HeadRefOid     string `json:"headRefOid"`
	HeadRefName    string `json:"headRefName"`
	HeadRepository struct {
		Name string `json:"name"`
	} `json:"headRepository"`
	HeadRepositoryOwner struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
	StatusCheckRollup []rollupItem `json:"statusCheckRollup"`
}

type checkSuiteItem struct {
	Status               string `json:"status"`
	LatestCheckRunsCount int    `json:"latest_check_runs_count"`
}

type viewStep struct {
	headSHA string
	checks  []rollupItem
	err     error
}

type harness struct {
	views      []viewStep
	refSHA     string
	refErr     error
	suiteSteps [][]checkSuiteItem
	suiteCalls int
	viewCalls  int
	refCalls   int
	gitFn      func(args []string) (string, error)
	startTime  time.Time
}

var testStart = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func checkRunItem(name, status, conclusion string, completedAt time.Time) rollupItem {
	comp := "0001-01-01T00:00:00Z"
	if !completedAt.IsZero() {
		comp = completedAt.UTC().Format(time.RFC3339)
	}
	return rollupItem{
		Typename:    "CheckRun",
		Name:        name,
		Status:      status,
		Conclusion:  conclusion,
		DetailsURL:  "https://ci.example/" + name,
		CompletedAt: comp,
	}
}

func statusCtxItem(context, state string, createdAt time.Time) rollupItem {
	created := ""
	if !createdAt.IsZero() {
		created = createdAt.UTC().Format(time.RFC3339)
	}
	return rollupItem{
		Typename:  "StatusContext",
		Context:   context,
		State:     state,
		TargetURL: "https://ci.example/" + context,
		CreatedAt: created,
	}
}

func (h *harness) run(t *testing.T, args ...string) (string, int, time.Duration) {
	t.Helper()
	var waited time.Duration
	start := h.startTime
	if start.IsZero() {
		start = testStart
	}
	gh := func(a []string, stdin string, env []string) (string, error) {
		switch {
		case len(a) >= 2 && a[0] == "pr" && a[1] == "view":
			step := h.views[min(h.viewCalls, len(h.views)-1)]
			h.viewCalls++
			if step.err != nil {
				return "", step.err
			}
			head := step.headSHA
			if head == "" {
				head = "sha-new"
			}
			payload := prViewPayload{
				HeadRefOid:        head,
				HeadRefName:       "feature",
				StatusCheckRollup: step.checks,
			}
			payload.HeadRepository.Name = "r"
			payload.HeadRepositoryOwner.Login = "o"
			b, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			return string(b), nil

		case len(a) >= 2 && a[0] == "api" && strings.Contains(a[1], "/git/ref/heads/"):
			h.refCalls++
			if h.refErr != nil {
				return "", h.refErr
			}
			sha := h.refSHA
			if sha == "" {
				sha = "sha-new"
			}
			return `{"object":{"sha":"` + sha + `"}}`, nil

		case len(a) >= 2 && a[0] == "api" && strings.Contains(a[1], "/check-suites"):
			var suites []checkSuiteItem
			if len(h.suiteSteps) > 0 {
				suites = h.suiteSteps[min(h.suiteCalls, len(h.suiteSteps)-1)]
			}
			h.suiteCalls++
			b, err := json.Marshal(map[string]any{"check_suites": suites})
			if err != nil {
				t.Fatal(err)
			}
			return string(b), nil

		default:
			t.Fatalf("unexpected gh call: %v", a)
			return "", nil
		}
	}

	gitFn := h.gitFn
	if gitFn == nil {
		gitFn = func(args []string) (string, error) {
			return "", errors.New("not a git repo")
		}
	}

	var out, errb bytes.Buffer
	code := app.Run(append([]string{"pr", "checks", "o/r", "9"}, args...), app.IO{
		Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb,
		Env: func(string) string { return "" },
		PR: pr.Deps{
			GH:    gh,
			Git:   gitFn,
			Now:   func() time.Time { return start.Add(waited) },
			Sleep: func(d time.Duration) { waited += d },
		},
	})
	if code == 1 && out.Len() == 0 {
		t.Logf("stderr: %s", errb.String())
	}
	return out.String(), code, waited
}

func TestChecksWaitsWhenPRHeadLagsBehindRemoteRef(t *testing.T) {
	oldDone := testStart.Add(-5 * time.Minute)
	newDone := testStart.Add(30 * time.Second)
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-old", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", oldDone)}},
			{headSHA: "sha-old", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", oldDone)}},
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("test", "IN_PROGRESS", "", time.Time{})}},
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", newDone)}},
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
	if waited < 90*time.Second {
		t.Fatalf("expected grace period from head match (at least 90s), got %s", waited)
	}
}

func TestChecksUsesLocalRemoteTrackingRefWhenAPILags(t *testing.T) {
	oldDone := testStart.Add(-5 * time.Minute)
	h := &harness{
		refSHA: "sha-old", // GitHub ref API temporarily returns cached old SHA
		views: []viewStep{
			{headSHA: "sha-old", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", oldDone)}},
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("test", "IN_PROGRESS", "", time.Time{})}},
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", testStart.Add(20*time.Second))}},
		},
		gitFn: func(args []string) (string, error) {
			switch strings.Join(args, " ") {
			case "remote get-url origin":
				return "https://github.com/o/r.git\n", nil
			case "rev-parse --verify refs/remotes/origin/feature":
				return "sha-new\n", nil
			case "merge-base --is-ancestor sha-old sha-new":
				return "", nil
			default:
				return "", errors.New("unexpected git args: " + strings.Join(args, " "))
			}
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
	if h.viewCalls < 3 {
		t.Fatalf("should not accept sha-old as green; viewCalls=%d", h.viewCalls)
	}
}

func TestChecksIgnoresUnpushedLocalHead(t *testing.T) {
	oldDone := testStart.Add(-5 * time.Minute)
	h := &harness{
		refSHA: "sha-pushed",
		views: []viewStep{
			{headSHA: "sha-pushed", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", oldDone)}},
		},
		gitFn: func(args []string) (string, error) {
			switch strings.Join(args, " ") {
			case "remote get-url origin":
				return "git@github.com:o/r.git\n", nil
			case "rev-parse --verify refs/remotes/origin/feature":
				return "sha-pushed\n", nil
			default:
				return "", errors.New("unexpected git args: " + strings.Join(args, " "))
			}
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" || waited != 0 {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
}

func TestChecksDoesNotReturnGreenDuringGraceWhenPartialChecksPass(t *testing.T) {
	recent := testStart.Add(-2 * time.Second)
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("linear-e2e", "COMPLETED", "SKIPPED", recent)}},
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("linear-e2e", "COMPLETED", "SKIPPED", recent),
				checkRunItem("behavior", "IN_PROGRESS", "", time.Time{}),
			}},
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("linear-e2e", "COMPLETED", "SKIPPED", recent),
				checkRunItem("behavior", "COMPLETED", "SUCCESS", testStart.Add(25*time.Second)),
			}},
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
	if waited < 60*time.Second {
		t.Fatalf("should wait at least grace period 60s, got %s", waited)
	}
}

func TestChecksRequiresStableListAfterGrace(t *testing.T) {
	recent := testStart.Add(-2 * time.Second)
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("a", "COMPLETED", "SUCCESS", recent)}},
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("a", "COMPLETED", "SUCCESS", recent)}},
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("a", "COMPLETED", "SUCCESS", recent)}},
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("a", "COMPLETED", "SUCCESS", recent)}},
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("a", "COMPLETED", "SUCCESS", recent),
				checkRunItem("b", "COMPLETED", "SUCCESS", testStart.Add(58*time.Second)),
			}},
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("a", "COMPLETED", "SUCCESS", recent),
				checkRunItem("b", "COMPLETED", "SUCCESS", testStart.Add(58*time.Second)),
			}},
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
	if waited != 75*time.Second {
		t.Fatalf("expected 75s (one extra poll for stability), got %s", waited)
	}
}

func TestChecksWaitsForActiveCheckSuiteButIgnoresZeroRunSuites(t *testing.T) {
	oldDone := testStart.Add(-5 * time.Minute)
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("scope", "COMPLETED", "SUCCESS", oldDone)}},
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("scope", "COMPLETED", "SUCCESS", oldDone)}},
		},
		suiteSteps: [][]checkSuiteItem{
			{
				{Status: "queued", LatestCheckRunsCount: 0},
				{Status: "in_progress", LatestCheckRunsCount: 1},
			},
			{
				{Status: "queued", LatestCheckRunsCount: 0},
				{Status: "completed", LatestCheckRunsCount: 1},
			},
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
	if h.suiteCalls != 2 || waited != 15*time.Second {
		t.Fatalf("expected 2 suite checks and 15s wait, got calls=%d waited=%s", h.suiteCalls, waited)
	}
}

func TestChecksReturnsGreenImmediatelyWhenAllChecksCompletedBeforeGrace(t *testing.T) {
	oldDone := testStart.Add(-2 * time.Minute)
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("lint", "COMPLETED", "SUCCESS", oldDone),
				checkRunItem("deploy", "COMPLETED", "SKIPPED", oldDone),
				statusCtxItem("ci/ext", "SUCCESS", oldDone),
			}},
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" || waited != 0 || h.viewCalls != 1 {
		t.Fatalf("out %q code %d waited %s calls %d", out, code, waited, h.viewCalls)
	}
}

func TestChecksFallsBackWhenRemoteBranchDeleted(t *testing.T) {
	oldDone := testStart.Add(-2 * time.Minute)
	h := &harness{
		refErr: &githubapp.GHError{Stderr: "gh: Not Found (HTTP 404)"},
		views: []viewStep{
			{headSHA: "sha-merged", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", oldDone)}},
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" || waited != 0 {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
}

func TestChecksEmptyThenPendingThenPassIsGreenAndExitsZero(t *testing.T) {
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-new", checks: nil},
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("lint", "IN_PROGRESS", "", time.Time{}),
				checkRunItem("test", "COMPLETED", "SUCCESS", testStart.Add(10*time.Second)),
			}},
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("lint", "COMPLETED", "SUCCESS", testStart.Add(25*time.Second)),
				checkRunItem("test", "COMPLETED", "SUCCESS", testStart.Add(10*time.Second)),
			}},
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
	if waited < 60*time.Second {
		t.Fatalf("expected grace period wait, got %s", waited)
	}
}

func TestChecksSkippedCountsAsPassing(t *testing.T) {
	oldDone := testStart.Add(-2 * time.Minute)
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("lint", "COMPLETED", "SUCCESS", oldDone),
				checkRunItem("deploy", "COMPLETED", "SKIPPED", oldDone),
			}},
		},
	}
	out, code, _ := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" {
		t.Fatalf("out %q code %d", out, code)
	}
}

func TestChecksNothingFor60SecondsIsNoneAndExitsZero(t *testing.T) {
	h := &harness{
		refSHA: "sha-new",
		views:  []viewStep{{headSHA: "sha-new", checks: nil}},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "none" {
		t.Fatalf("out %q code %d", out, code)
	}
	if waited < 60*time.Second || waited > 80*time.Second {
		t.Fatalf("it waited the 60 seconds from the start and no longer: %s", waited)
	}
}

func TestChecksTheFirstFailureIsRedWithItsNameAndLinkWithoutWaitingForTheRest(t *testing.T) {
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("lint", "IN_PROGRESS", "", time.Time{})}},
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("lint", "IN_PROGRESS", "", time.Time{}),
				checkRunItem("test", "COMPLETED", "FAILURE", testStart.Add(15*time.Second)),
				checkRunItem("e2e", "QUEUED", "", time.Time{}),
			}},
		},
	}
	out, code, _ := h.run(t)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 1 || lines[0] != "red" || h.viewCalls != 2 {
		t.Fatalf("out %q code %d calls %d", out, code, h.viewCalls)
	}
	if !strings.Contains(out, "test") || !strings.Contains(out, "https://ci.example/test") || strings.Contains(out, "e2e") {
		t.Fatalf("red lists the failed check, its link, and not the ones still running: %q", out)
	}
}

func TestChecksACancelledCheckIsRedToo(t *testing.T) {
	h := &harness{
		refSHA: "sha-new",
		views: []viewStep{
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("build", "COMPLETED", "CANCELLED", testStart)}},
		},
	}
	out, code, _ := h.run(t)
	if code != 1 || !strings.HasPrefix(out, "red\n") || !strings.Contains(out, "build") {
		t.Fatalf("out %q code %d", out, code)
	}
}

func TestChecksHasNoIntervalFlagBecauseHowOftenItAsksIsFixed(t *testing.T) {
	h := &harness{
		refSHA: "sha-new",
		views:  []viewStep{{headSHA: "sha-new", checks: nil}},
	}
	_, code, _ := h.run(t, "--interval", "1s")
	if code == 0 || h.viewCalls != 0 {
		t.Fatalf("--interval is not a parameter: it must be refused before asking gh; code %d calls %d", code, h.viewCalls)
	}
}

func TestChecksAsksEveryFifteenSecondsWhateverTheTimeout(t *testing.T) {
	h := &harness{
		refSHA: "sha-new",
		views:  []viewStep{{headSHA: "sha-new", checks: []rollupItem{checkRunItem("lint", "IN_PROGRESS", "", time.Time{})}}},
	}
	_, _, waited := h.run(t, "--timeout", "2m")
	if h.viewCalls != 9 || waited != 2*time.Minute {
		t.Fatalf("2m at one question per 15s is 9 questions (at 0s, 15s ... 120s); got %d over %s", h.viewCalls, waited)
	}
}

func TestChecksPendingUntilTheTimeoutIsTimeoutAndExits124(t *testing.T) {
	h := &harness{
		refSHA: "sha-new",
		views:  []viewStep{{headSHA: "sha-new", checks: []rollupItem{checkRunItem("lint", "IN_PROGRESS", "", time.Time{})}}},
	}
	out, code, waited := h.run(t, "--timeout", "5m")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 124 || lines[0] != "timeout" {
		t.Fatalf("out %q code %d", out, code)
	}
	if !strings.Contains(out, "lint") {
		t.Fatalf("timeout names what was still running: %q", out)
	}
	if waited < 5*time.Minute || waited > 5*time.Minute+30*time.Second {
		t.Fatalf("waited %s", waited)
	}
}

func TestChecksTheDefaultTimeoutIs30Minutes(t *testing.T) {
	h := &harness{
		refSHA: "sha-new",
		views:  []viewStep{{headSHA: "sha-new", checks: []rollupItem{checkRunItem("lint", "IN_PROGRESS", "", time.Time{})}}},
	}
	_, code, waited := h.run(t)
	if code != 124 || waited < 30*time.Minute || waited > 31*time.Minute {
		t.Fatalf("code %d waited %s", code, waited)
	}
}

func TestChecksAGhFailureIsAnErrorNotAVerdict(t *testing.T) {
	h := &harness{
		views: []viewStep{{err: &githubapp.GHError{Stderr: "HTTP 401: Bad credentials"}}},
	}
	out, code, _ := h.run(t)
	if code != 1 || strings.TrimSpace(out) != "" {
		t.Fatalf("out %q code %d", out, code)
	}
}

func TestChecksNeedsARepoAndANumber(t *testing.T) {
	var out, errb bytes.Buffer
	code := app.Run([]string{"pr", "checks", "o/r"}, app.IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb, Env: func(string) string { return "" }})
	if code != 1 || !strings.Contains(errb.String(), "usage: dyna pr checks") {
		t.Fatalf("%d %q", code, errb.String())
	}
}

func TestChecksNoWaitSnapshotsAllVerdictsWithoutWaiting(t *testing.T) {
	cases := []struct {
		name     string
		checks   []rollupItem
		wantCode int
		wantHead string
		wantHas  []string
		wantNot  []string
	}{
		{
			name: "red with fail and cancel",
			checks: []rollupItem{
				checkRunItem("lint", "COMPLETED", "FAILURE", testStart),
				checkRunItem("build", "COMPLETED", "CANCELLED", testStart),
				checkRunItem("e2e", "IN_PROGRESS", "", time.Time{}),
			},
			wantCode: 1,
			wantHead: "red",
			wantHas:  []string{"- lint https://ci.example/lint", "- build https://ci.example/build"},
			wantNot:  []string{"e2e"},
		},
		{
			name: "pending",
			checks: []rollupItem{
				checkRunItem("lint", "IN_PROGRESS", "", time.Time{}),
				checkRunItem("unit", "COMPLETED", "SUCCESS", testStart),
			},
			wantCode: 0,
			wantHead: "pending",
			wantHas:  []string{"- lint https://ci.example/lint"},
			wantNot:  []string{"unit"},
		},
		{
			name: "green with pass and skipped",
			checks: []rollupItem{
				checkRunItem("unit", "COMPLETED", "SUCCESS", testStart),
				checkRunItem("deploy", "COMPLETED", "SKIPPED", testStart),
				statusCtxItem("ci/ext", "SUCCESS", testStart),
			},
			wantCode: 0,
			wantHead: "green",
		},
		{
			name:     "none",
			checks:   nil,
			wantCode: 0,
			wantHead: "none",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &harness{
				views: []viewStep{{headSHA: "sha-old", checks: tc.checks}},
			}
			out, code, waited := h.run(t, "--no-wait")
			lines := strings.Split(strings.TrimSpace(out), "\n")
			if code != tc.wantCode || lines[0] != tc.wantHead {
				t.Fatalf("got code=%d out=%q; want code=%d head=%q", code, out, tc.wantCode, tc.wantHead)
			}
			if waited != 0 || h.viewCalls != 1 || h.refCalls != 0 || h.suiteCalls != 0 {
				t.Fatalf("no-wait must make a single snapshot call without waiting: waited=%s view=%d ref=%d suite=%d",
					waited, h.viewCalls, h.refCalls, h.suiteCalls)
			}
			for _, s := range tc.wantHas {
				if !strings.Contains(out, s) {
					t.Errorf("expected %q in output %q", s, out)
				}
			}
			for _, s := range tc.wantNot {
				if strings.Contains(out, s) {
					t.Errorf("did not expect %q in output %q", s, out)
				}
			}
		})
	}
}

func TestChecksInfersRepoFromOriginAndRejectsNoWaitWithTimeout(t *testing.T) {
	var ghCalls [][]string
	gh := func(a []string, stdin string, env []string) (string, error) {
		ghCalls = append(ghCalls, a)
		return `{"headRefOid":"sha","headRefName":"main","statusCheckRollup":[{"__typename":"CheckRun","name":"ci","status":"COMPLETED","conclusion":"SUCCESS","detailsUrl":"https://ci.example/ci"}]}`, nil
	}
	gitOK := func(args []string) (string, error) {
		if strings.Join(args, " ") == "remote get-url origin" {
			return "git@github.com:foo/bar.git\n", nil
		}
		return "", errors.New("unexpected git args")
	}

	var out, errb bytes.Buffer
	code := app.Run([]string{"pr", "checks", "42", "--no-wait"}, app.IO{
		Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb,
		Env: func(string) string { return "" },
		PR:  pr.Deps{GH: gh, Git: gitOK},
	})
	if code != 0 || strings.TrimSpace(out.String()) != "green" {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
	if len(ghCalls) != 1 || !strings.Contains(strings.Join(ghCalls[0], " "), "pr view 42 --repo foo/bar") {
		t.Fatalf("unexpected gh calls: %v", ghCalls)
	}

	callsBefore := len(ghCalls)
	for _, badOrigin := range []struct {
		name string
		git  func(args []string) (string, error)
	}{
		{"missing origin", func([]string) (string, error) { return "", errors.New("no remote") }},
		{"unparseable origin", func([]string) (string, error) { return "bad-url", nil }},
		{"gitlab https origin", func([]string) (string, error) { return "https://gitlab.com/guohaonan-shy/harold-skills.git\n", nil }},
		{"nested group path", func([]string) (string, error) { return "https://github.com/group/sub/repo.git\n", nil }},
		{"local path", func([]string) (string, error) { return "/tmp/github.com/foo/bar\n", nil }},
	} {
		out.Reset()
		errb.Reset()
		code = app.Run([]string{"pr", "checks", "42", "--no-wait"}, app.IO{
			Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb,
			Env: func(string) string { return "" },
			PR:  pr.Deps{GH: gh, Git: badOrigin.git},
		})
		if code != 1 || !strings.Contains(errb.String(), "<owner/repo> <pr>") || len(ghCalls) != callsBefore {
			t.Fatalf("%s: code=%d err=%q calls=%d", badOrigin.name, code, errb.String(), len(ghCalls)-callsBefore)
		}
	}

	for _, bad := range [][]string{
		{"pr", "checks"},
		{"pr", "checks", "foo/bar", "42", "extra"},
		{"pr", "checks", "foo/bar", "42", "--no-wait", "--timeout", "5m"},
		{"pr", "checks", "42", "--no-wait", "--timeout", "30m"},
	} {
		out.Reset()
		errb.Reset()
		code = app.Run(bad, app.IO{
			Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb,
			Env: func(string) string { return "" },
			PR:  pr.Deps{GH: gh, Git: gitOK},
		})
		if code != 1 || len(ghCalls) != callsBefore {
			t.Fatalf("args %v: expected error without gh call, got code=%d err=%q calls=%d", bad, code, errb.String(), len(ghCalls)-callsBefore)
		}
	}
}
