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
			// First two polls: PR still points to old SHA whose checks already passed long ago.
			{headSHA: "sha-old", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", oldDone)}},
			{headSHA: "sha-old", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", oldDone)}},
			// Third poll (t=30s): PR updates to new SHA, checks are pending.
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("test", "IN_PROGRESS", "", time.Time{})}},
			// Fourth poll (t=45s): new SHA checks pass, grace starts from t=30s so waits until t>=90s and stable.
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("test", "COMPLETED", "SUCCESS", newDone)}},
		},
	}
	out, code, waited := h.run(t)
	if code != 0 || strings.TrimSpace(out) != "green" {
		t.Fatalf("out %q code %d waited %s", out, code, waited)
	}
	// Head matched at 30s, grace is 60s from match -> at least 90s.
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
			// t=0s: only fast skipped check registered
			{headSHA: "sha-new", checks: []rollupItem{checkRunItem("linear-e2e", "COMPLETED", "SKIPPED", recent)}},
			// t=15s: slow workflow registers as pending
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("linear-e2e", "COMPLETED", "SKIPPED", recent),
				checkRunItem("behavior", "IN_PROGRESS", "", time.Time{}),
			}},
			// t=30s+: both pass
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
			// t=60s: list changes right at grace boundary -> must wait one more poll to confirm stability
			{headSHA: "sha-new", checks: []rollupItem{
				checkRunItem("a", "COMPLETED", "SUCCESS", recent),
				checkRunItem("b", "COMPLETED", "SUCCESS", testStart.Add(58*time.Second)),
			}},
			// t=75s: same list again -> now stable and green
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
			// Poll 1: github-actions suite still in_progress (downstream job not yet created)
			{
				{Status: "queued", LatestCheckRunsCount: 0},
				{Status: "in_progress", LatestCheckRunsCount: 1},
			},
			// Poll 2: github-actions suite completed; third-party app suite remains queued with 0 runs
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
