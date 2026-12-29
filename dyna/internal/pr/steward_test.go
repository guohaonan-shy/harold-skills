package pr_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pr"
)

type stewardView struct {
	Repo                 string         `json:"repo"`
	PR                   int            `json:"pr"`
	SessionID            string         `json:"sessionId"`
	Workspace            string         `json:"workspace"`
	RoundsUsed           int            `json:"roundsUsed"`
	MaxRounds            int            `json:"maxRounds"`
	AutomationID         string         `json:"automationId"`
	Status               string         `json:"status"`
	Rounds               []stewardRound `json:"rounds"`
	UpdatedAt            string         `json:"updatedAt"`
	CanAutoFix           bool           `json:"canAutoFix"`
	PreviousAutomationID string         `json:"previousAutomationId"`
}

type stewardRound struct {
	Round   int    `json:"round"`
	Event   string `json:"event"`
	Summary string `json:"summary"`
	At      string `json:"at"`
}

func decodeSteward(t *testing.T, raw string) stewardView {
	t.Helper()
	var v stewardView
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("decode steward JSON: %v\nraw:\n%s", err, raw)
	}
	return v
}

func TestStewardInitCreatesLedgerAndIsIdempotent(t *testing.T) {
	s := newSession(t)
	tree := t.TempDir()
	worktreeAt(s, tree)

	out, errs, code := s.run("pr", "steward", "init", "o/r", "42", "--session", "sess-1", "--workspace", "/ws/42")
	if code != 0 {
		t.Fatalf("init failed: code=%d errs=%q", code, errs)
	}
	got := decodeSteward(t, out)
	if got.Repo != "o/r" || got.PR != 42 || got.SessionID != "sess-1" || got.Workspace != "/ws/42" ||
		got.RoundsUsed != 0 || got.MaxRounds != 2 || got.AutomationID != "" || got.Status != "watching" ||
		!got.CanAutoFix || got.UpdatedAt == "" {
		t.Fatalf("unexpected init output: %+v", got)
	}

	ledgerPath := filepath.Join(tree, ".tmp", "pr-review", "42", "steward.json")
	raw, err := os.ReadFile(ledgerPath)
	if err != nil {
		t.Fatalf("ledger file missing: %v", err)
	}
	persisted := decodeSteward(t, string(raw))
	if persisted.Repo != "o/r" || persisted.PR != 42 || persisted.RoundsUsed != 0 || persisted.MaxRounds != 2 || persisted.Status != "watching" {
		t.Fatalf("unexpected persisted ledger: %+v", persisted)
	}

	out, errs, code = s.run("pr", "steward", "record-round", "42", "--event", "ci_failed", "--summary", "fixed unit test")
	if code != 0 {
		t.Fatalf("record-round failed: code=%d errs=%q", code, errs)
	}
	out, errs, code = s.run("pr", "steward", "set-watch", "42", "auto-1")
	if code != 0 {
		t.Fatalf("set-watch failed: code=%d errs=%q", code, errs)
	}

	out, errs, code = s.run("pr", "steward", "init", "o/r", "42", "--session", "sess-1", "--workspace", "/ws/42")
	if code != 0 {
		t.Fatalf("repeat init failed: code=%d errs=%q", code, errs)
	}
	again := decodeSteward(t, out)
	if again.RoundsUsed != 1 || again.AutomationID != "auto-1" || again.MaxRounds != 2 || again.Status != "watching" || !again.CanAutoFix {
		t.Fatalf("repeat init must preserve existing state: %+v", again)
	}

	_, errs, code = s.run("pr", "steward", "init", "other/repo", "42", "--session", "sess-2", "--workspace", "/ws/42")
	if code == 0 || !strings.Contains(errs, "o/r") {
		t.Fatalf("mismatched repo on repeat init must fail: code=%d errs=%q", code, errs)
	}
}

func TestStewardSetWatchOverwritesIDWithoutConsumingRounds(t *testing.T) {
	s := newSession(t)
	tree := t.TempDir()
	worktreeAt(s, tree)

	if _, errs, code := s.run("pr", "steward", "init", "o/r", "42", "--session", "sess-1", "--workspace", "/ws/42"); code != 0 {
		t.Fatalf("init failed: %d %s", code, errs)
	}
	out, errs, code := s.run("pr", "steward", "set-watch", "42", "a1")
	if code != 0 {
		t.Fatalf("set-watch a1 failed: %d %s", code, errs)
	}
	first := decodeSteward(t, out)
	if first.AutomationID != "a1" || first.RoundsUsed != 0 || !first.CanAutoFix {
		t.Fatalf("unexpected after set-watch a1: %+v", first)
	}

	out, errs, code = s.run("pr", "steward", "set-watch", "42", "a2")
	if code != 0 {
		t.Fatalf("set-watch a2 failed: %d %s", code, errs)
	}
	second := decodeSteward(t, out)
	if second.AutomationID != "a2" || second.RoundsUsed != 0 || !second.CanAutoFix {
		t.Fatalf("consecutive set-watch must overwrite ID without consuming rounds: %+v", second)
	}
}

func TestStewardRecordRoundEnforcesMaxRoundsCap(t *testing.T) {
	s := newSession(t)
	tree := t.TempDir()
	worktreeAt(s, tree)

	if _, errs, code := s.run("pr", "steward", "init", "o/r", "42", "--session", "sess-1", "--workspace", "/ws/42"); code != 0 {
		t.Fatalf("init failed: %d %s", code, errs)
	}

	out, errs, code := s.run("pr", "steward", "record-round", "42", "--event", "ci_failed", "--summary", "fix flake")
	if code != 0 {
		t.Fatalf("round 1 failed: %d %s", code, errs)
	}
	r1 := decodeSteward(t, out)
	if r1.RoundsUsed != 1 || r1.MaxRounds != 2 || !r1.CanAutoFix || len(r1.Rounds) != 1 {
		t.Fatalf("unexpected after round 1: %+v", r1)
	}
	if r1.Rounds[0].Round != 1 || r1.Rounds[0].Event != "ci_failed" || r1.Rounds[0].Summary != "fix flake" || r1.Rounds[0].At == "" {
		t.Fatalf("unexpected round 1 entry: %+v", r1.Rounds[0])
	}

	if _, errs, code := s.run("pr", "steward", "set-watch", "42", "a2"); code != 0 {
		t.Fatalf("set-watch a2 failed: %d %s", code, errs)
	}

	out, errs, code = s.run("pr", "steward", "record-round", "42", "--event", "review_comment", "--summary", "address review")
	if code != 0 {
		t.Fatalf("round 2 failed: %d %s", code, errs)
	}
	r2 := decodeSteward(t, out)
	if r2.RoundsUsed != 2 || r2.MaxRounds != 2 || r2.CanAutoFix || len(r2.Rounds) != 2 {
		t.Fatalf("unexpected after round 2: %+v", r2)
	}

	_, errs, code = s.run("pr", "steward", "record-round", "42", "--event", "merge_conflict", "--summary", "should be refused")
	if code == 0 || !strings.Contains(errs, "2/2") {
		t.Fatalf("round 3 must be refused: code=%d errs=%q", code, errs)
	}

	out, errs, code = s.run("pr", "steward", "status", "42")
	if code != 0 {
		t.Fatalf("status failed: %d %s", code, errs)
	}
	after := decodeSteward(t, out)
	if after.RoundsUsed != 2 || after.CanAutoFix || len(after.Rounds) != 2 {
		t.Fatalf("refused round 3 must leave ledger unchanged: %+v", after)
	}
}

func TestStewardStopReasonsClearWatchAndReturnPreviousID(t *testing.T) {
	for _, reason := range []string{"merged", "closed", "expired", "escalated", "stopped"} {
		t.Run(reason, func(t *testing.T) {
			s := newSession(t)
			tree := t.TempDir()
			worktreeAt(s, tree)

			if _, errs, code := s.run("pr", "steward", "init", "o/r", "7", "--session", "sess-7", "--workspace", "/ws/7"); code != 0 {
				t.Fatalf("init failed: %d %s", code, errs)
			}
			if _, errs, code := s.run("pr", "steward", "set-watch", "7", "watch-7"); code != 0 {
				t.Fatalf("set-watch failed: %d %s", code, errs)
			}

			out, errs, code := s.run("pr", "steward", "stop", "7", "--reason", reason)
			if code != 0 {
				t.Fatalf("stop failed: %d %s", code, errs)
			}
			stopped := decodeSteward(t, out)
			if stopped.Status != reason || stopped.AutomationID != "" || stopped.PreviousAutomationID != "watch-7" || stopped.CanAutoFix {
				t.Fatalf("unexpected stop output for %s: %+v", reason, stopped)
			}

			if _, _, code := s.run("pr", "steward", "set-watch", "7", "watch-new"); code == 0 {
				t.Fatalf("set-watch after stop (%s) must fail", reason)
			}
			if _, _, code := s.run("pr", "steward", "record-round", "7", "--event", "ci_failed", "--summary", "nope"); code == 0 {
				t.Fatalf("record-round after stop (%s) must fail", reason)
			}

			out, errs, code = s.run("pr", "steward", "stop", "7", "--reason", reason)
			if code != 0 {
				t.Fatalf("idempotent stop failed: %d %s", code, errs)
			}
			if !strings.Contains(out, `"previousAutomationId": ""`) {
				t.Fatalf("expected explicit empty previousAutomationId on repeat stop:\n%s", out)
			}
		})
	}
}

func TestStewardStatusAndValidationErrors(t *testing.T) {
	s := newSession(t)
	tree := t.TempDir()
	worktreeAt(s, tree)

	out, errs, code := s.run("pr", "steward", "status", "99")
	if code != 2 || out != "" || !strings.Contains(errs, "99") {
		t.Fatalf("missing status should exit 2: code=%d out=%q errs=%q", code, out, errs)
	}

	for _, args := range [][]string{
		{"pr", "steward", "init", "o/r", "0", "--session", "s", "--workspace", "/ws"},
		{"pr", "steward", "init", "o/r", "../x", "--session", "s", "--workspace", "/ws"},
		{"pr", "steward", "init", "badrepo", "42", "--session", "s", "--workspace", "/ws"},
		{"pr", "steward", "init", "o/r", "42", "--session", "   ", "--workspace", "/ws"},
		{"pr", "steward", "init", "o/r", "42", "--session", "s", "--workspace", ""},
		{"pr", "steward", "init", "o/r", "42", "--session", "s", "--workspace", "/ws", "--max-rounds", "0"},
		{"pr", "steward", "status"},
		{"pr", "steward", "status", "../x"},
		{"pr", "steward", "set-watch", "42", "   "},
		{"pr", "steward", "record-round", "42", "--event", "", "--summary", "x"},
		{"pr", "steward", "record-round", "42", "--event", "ci_failed", "--summary", "  "},
		{"pr", "steward", "stop", "42", "--reason", "unknown"},
	} {
		if _, errs, code := s.run(args...); code != 1 || !strings.Contains(errs, "usage:") {
			t.Errorf("%v: expected usage error (code 1), got code=%d errs=%q", args, code, errs)
		}
	}
	if _, errs, code := s.run("pr", "steward", "init", "o/r", "42", "--session", "s", "--workspace", "/ws", "--max-rounds", "3"); code == 0 || !strings.Contains(errs, "不得超过 2") {
		t.Fatalf("init with --max-rounds 3 must fail with cap message: code=%d errs=%q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(tree, ".tmp")); err == nil {
		t.Error("refused calls must not create .tmp")
	}

	badPath := write(t, filepath.Join(tree, ".tmp", "pr-review", "55", "steward.json"), "{not-json")
	if _, errs, code := s.run("pr", "steward", "status", "55"); code != 1 || !strings.Contains(errs, "损坏") {
		t.Fatalf("corrupted %s should fail clearly: code=%d errs=%q", badPath, code, errs)
	}
}

func TestStewardTamperedMaxRoundsStillCappedAtTwo(t *testing.T) {
	s := newSession(t)
	tree := t.TempDir()
	worktreeAt(s, tree)

	tampered := `{
  "repo": "o/r",
  "pr": 66,
  "sessionId": "sess-66",
  "workspace": "/ws/66",
  "roundsUsed": 1,
  "maxRounds": 3,
  "automationId": "watch-66",
  "status": "watching",
  "rounds": [
    {"round": 1, "event": "ci_failed", "summary": "round-1", "at": "2026-12-29T00:00:00Z"}
  ],
  "updatedAt": "2026-12-29T00:00:00Z"
}`
	write(t, filepath.Join(tree, ".tmp", "pr-review", "66", "steward.json"), tampered)

	out, errs, code := s.run("pr", "steward", "status", "66")
	if code != 0 {
		t.Fatalf("status failed: code=%d errs=%q", code, errs)
	}
	if v := decodeSteward(t, out); !v.CanAutoFix || v.RoundsUsed != 1 {
		t.Fatalf("expected canAutoFix=true at 1/2 even with tampered maxRounds=3: %+v", v)
	}

	out, errs, code = s.run("pr", "steward", "record-round", "66", "--event", "review_comment", "--summary", "round-2")
	if code != 0 {
		t.Fatalf("round 2 failed: code=%d errs=%q", code, errs)
	}
	if v := decodeSteward(t, out); v.RoundsUsed != 2 || v.CanAutoFix || len(v.Rounds) != 2 {
		t.Fatalf("expected roundsUsed=2 and canAutoFix=false after round 2: %+v", v)
	}

	out, errs, code = s.run("pr", "steward", "status", "66")
	if code != 0 {
		t.Fatalf("status after round 2 failed: code=%d errs=%q", code, errs)
	}
	if v := decodeSteward(t, out); v.CanAutoFix {
		t.Fatalf("expected canAutoFix=false at 2/2 even with tampered maxRounds=3: %+v", v)
	}

	_, errs, code = s.run("pr", "steward", "record-round", "66", "--event", "merge_conflict", "--summary", "should-reject")
	if code != 2 || !strings.Contains(errs, "2/2") {
		t.Fatalf("round 3 must be refused with exit 2 and 2/2 message: code=%d errs=%q", code, errs)
	}

	out, errs, code = s.run("pr", "steward", "status", "66")
	if code != 0 {
		t.Fatalf("final status failed: code=%d errs=%q", code, errs)
	}
	if v := decodeSteward(t, out); v.RoundsUsed != 2 || len(v.Rounds) != 2 || v.CanAutoFix {
		t.Fatalf("refused round 3 must leave ledger unchanged: %+v", v)
	}
}

func runStewardInTree(home, tree string, args ...string) (stdout, stderr string, code int) {
	var out, errb bytes.Buffer
	code = app.Run(args, app.IO{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Env: func(k string) string {
			if k == "HOME" {
				return home
			}
			return ""
		},
		PR: pr.Deps{
			Git: func(gargs []string) (string, error) {
				if len(gargs) == 2 && gargs[0] == "rev-parse" && gargs[1] == "--show-toplevel" {
					return tree + "\n", nil
				}
				return "", nil
			},
		},
	})
	return out.String(), errb.String(), code
}

func TestStewardRecordRoundConcurrentGoroutines(t *testing.T) {
	home := t.TempDir()
	tree := t.TempDir()
	const iterations = 20
	const racers = 4

	for i := 1; i <= iterations; i++ {
		prStr := strconv.Itoa(100 + i)
		if _, errs, code := runStewardInTree(home, tree, "pr", "steward", "init", "o/r", prStr, "--session", "sess-c", "--workspace", "/ws/c"); code != 0 {
			t.Fatalf("iter %d init failed: code=%d errs=%q", i, code, errs)
		}
		if _, errs, code := runStewardInTree(home, tree, "pr", "steward", "record-round", prStr, "--event", "ci_failed", "--summary", "round-1"); code != 0 {
			t.Fatalf("iter %d round 1 failed: code=%d errs=%q", i, code, errs)
		}

		type result struct {
			idx     int
			summary string
			out     string
			errs    string
			code    int
		}
		results := make([]result, racers)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for r := range racers {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				summary := fmt.Sprintf("racer-%d", idx)
				<-start
				out, errs, code := runStewardInTree(home, tree, "pr", "steward", "record-round", prStr, "--event", "review_comment", "--summary", summary)
				results[idx] = result{idx: idx, summary: summary, out: out, errs: errs, code: code}
			}(r)
		}
		close(start)
		wg.Wait()

		wins := 0
		refused := 0
		var winnerSummary string
		for _, res := range results {
			switch res.code {
			case 0:
				wins++
				winnerSummary = res.summary
			case 2:
				if !strings.Contains(res.errs, "2/2") {
					t.Fatalf("iter %d racer %d exit 2 without 2/2 cap message: %q", i, res.idx, res.errs)
				}
				refused++
			default:
				t.Fatalf("iter %d racer %d unexpected exit %d: out=%q errs=%q", i, res.idx, res.code, res.out, res.errs)
			}
		}
		if wins != 1 || refused != racers-1 {
			t.Fatalf("iter %d expected 1 win and %d exit-2 refusals, got wins=%d refused=%d results=%+v", i, racers-1, wins, refused, results)
		}

		ledgerPath := filepath.Join(tree, ".tmp", "pr-review", prStr, "steward.json")
		raw, err := os.ReadFile(ledgerPath)
		if err != nil {
			t.Fatalf("iter %d read ledger: %v", i, err)
		}
		state := decodeSteward(t, string(raw))
		if state.RoundsUsed != 2 || len(state.Rounds) != 2 || state.Rounds[0].Round != 1 || state.Rounds[1].Round != 2 ||
			state.Rounds[0].Summary != "round-1" || state.Rounds[1].Summary != winnerSummary {
			t.Fatalf("iter %d corrupted or inconsistent ledger (winner=%s): %+v", i, winnerSummary, state)
		}
	}
}

func TestStewardConcurrentMutationsPreserveAllUpdates(t *testing.T) {
	home := t.TempDir()
	tree := t.TempDir()
	const watchCalls = 12
	const roundCalls = 6

	var initWG sync.WaitGroup
	initStart := make(chan struct{})
	for i := range 6 {
		initWG.Add(1)
		go func(idx int) {
			defer initWG.Done()
			<-initStart
			if _, errs, code := runStewardInTree(home, tree, "pr", "steward", "init", "o/r", "200", "--session", "sess-m", "--workspace", "/ws/m"); code != 0 {
				t.Errorf("concurrent init %d failed: code=%d errs=%q", idx, code, errs)
			}
		}(i)
	}
	close(initStart)
	initWG.Wait()

	type roundResult struct {
		summary string
		code    int
		errs    string
		out     string
	}
	roundResults := make([]roundResult, roundCalls)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range roundCalls {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			summary := fmt.Sprintf("fix-%d", idx)
			<-start
			out, errs, code := runStewardInTree(home, tree, "pr", "steward", "record-round", "200", "--event", "ci_failed", "--summary", summary)
			roundResults[idx] = roundResult{summary: summary, code: code, errs: errs, out: out}
		}(i)
	}
	for i := range watchCalls {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			if _, errs, code := runStewardInTree(home, tree, "pr", "steward", "set-watch", "200", fmt.Sprintf("watch-%d", idx)); code != 0 {
				t.Errorf("set-watch %d failed: code=%d errs=%q", idx, code, errs)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	winners := make(map[string]bool, 2)
	refused := 0
	for i, res := range roundResults {
		switch res.code {
		case 0:
			winners[res.summary] = true
		case 2:
			if !strings.Contains(res.errs, "2/2") {
				t.Fatalf("record-round %d exit 2 without 2/2 cap message: %q", i, res.errs)
			}
			refused++
		default:
			t.Fatalf("record-round %d unexpected exit %d: out=%q errs=%q", i, res.code, res.out, res.errs)
		}
	}
	if len(winners) != 2 || refused != roundCalls-2 {
		t.Fatalf("expected 2 wins and %d exit-2 refusals, got wins=%d refused=%d results=%+v", roundCalls-2, len(winners), refused, roundResults)
	}

	out, errs, code := runStewardInTree(home, tree, "pr", "steward", "status", "200")
	if code != 0 {
		t.Fatalf("status failed: code=%d errs=%q", code, errs)
	}
	state := decodeSteward(t, out)
	if state.RoundsUsed != 2 || state.MaxRounds != 2 || len(state.Rounds) != 2 || state.CanAutoFix || !strings.HasPrefix(state.AutomationID, "watch-") {
		t.Fatalf("lost update or wrong state: %+v", state)
	}
	seen := make(map[string]bool, 2)
	for i, r := range state.Rounds {
		if r.Round != i+1 {
			t.Fatalf("expected sequential round %d, got %+v", i+1, state.Rounds)
		}
		if !winners[r.Summary] || seen[r.Summary] {
			t.Fatalf("unexpected round summary %q (winners=%v): %+v", r.Summary, winners, state.Rounds)
		}
		seen[r.Summary] = true
	}
}

func TestStewardSubprocessHelper(t *testing.T) {
	if os.Getenv("DYNA_STEWARD_TEST_HELPER") != "1" {
		return
	}
	args := os.Args
	idx := -1
	for i, a := range args {
		if a == "--" {
			idx = i + 1
			break
		}
	}
	if idx < 0 {
		os.Exit(99)
	}
	// Block until the parent closes stdin so sibling processes enter record-round together.
	var waitBuf [1]byte
	_, _ = os.Stdin.Read(waitBuf[:])
	code := app.Run(args[idx:], app.IO{
		Stdin:  strings.NewReader(""),
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Env:    os.Getenv,
	})
	os.Exit(code)
}

func TestStewardRecordRoundConcurrentSubprocesses(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	home := t.TempDir()
	tree := t.TempDir()
	gitInit := exec.Command("git", "init", "-q", tree)
	if out, err := gitInit.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}

	const iterations = 10
	const racers = 2

	for i := 1; i <= iterations; i++ {
		prStr := strconv.Itoa(300 + i)
		if _, errs, code := runStewardInTree(home, tree, "pr", "steward", "init", "o/r", prStr, "--session", "sess-p", "--workspace", tree); code != 0 {
			t.Fatalf("iter %d init failed: code=%d errs=%q", i, code, errs)
		}
		if _, errs, code := runStewardInTree(home, tree, "pr", "steward", "record-round", prStr, "--event", "ci_failed", "--summary", "round-1"); code != 0 {
			t.Fatalf("iter %d round 1 failed: code=%d errs=%q", i, code, errs)
		}

		type procRes struct {
			idx     int
			summary string
			code    int
			stdout  string
			stderr  string
		}
		results := make([]procRes, racers)
		cmds := make([]*exec.Cmd, racers)
		pipes := make([]*os.File, racers)
		stdouts := make([]bytes.Buffer, racers)
		stderrs := make([]bytes.Buffer, racers)

		for r := range racers {
			summary := fmt.Sprintf("proc-%d", r)
			prReader, pwWriter, err := os.Pipe()
			if err != nil {
				t.Fatalf("iter %d pipe: %v", i, err)
			}
			cmd := exec.Command(exe, "-test.run=^TestStewardSubprocessHelper$", "--",
				"pr", "steward", "record-round", prStr, "--event", "merge_conflict", "--summary", summary)
			cmd.Dir = tree
			cmd.Env = append(os.Environ(), "HOME="+home, "DYNA_STEWARD_TEST_HELPER=1")
			cmd.Stdin = prReader
			cmd.Stdout = &stdouts[r]
			cmd.Stderr = &stderrs[r]
			if err := cmd.Start(); err != nil {
				_ = prReader.Close()
				_ = pwWriter.Close()
				t.Fatalf("iter %d start racer %d: %v", i, r, err)
			}
			_ = prReader.Close()
			cmds[r] = cmd
			pipes[r] = pwWriter
		}

		for r := range racers {
			_ = pipes[r].Close()
		}
		for r := range racers {
			err := cmds[r].Wait()
			code := 0
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					code = ee.ExitCode()
				} else {
					t.Fatalf("iter %d wait racer %d: %v", i, r, err)
				}
			}
			results[r] = procRes{
				idx:     r,
				summary: fmt.Sprintf("proc-%d", r),
				code:    code,
				stdout:  stdouts[r].String(),
				stderr:  stderrs[r].String(),
			}
		}

		wins := 0
		refused := 0
		var winnerSummary string
		for _, res := range results {
			switch res.code {
			case 0:
				wins++
				winnerSummary = res.summary
			case 2:
				if !strings.Contains(res.stderr, "2/2") {
					t.Fatalf("iter %d proc %d exit 2 without 2/2 cap message: %q", i, res.idx, res.stderr)
				}
				refused++
			default:
				t.Fatalf("iter %d proc %d unexpected exit %d: out=%q errs=%q", i, res.idx, res.code, res.stdout, res.stderr)
			}
		}
		if wins != 1 || refused != racers-1 {
			t.Fatalf("iter %d expected 1 win and %d exit-2 refusals, got wins=%d refused=%d results=%+v", i, racers-1, wins, refused, results)
		}

		ledgerPath := filepath.Join(tree, ".tmp", "pr-review", prStr, "steward.json")
		raw, err := os.ReadFile(ledgerPath)
		if err != nil {
			t.Fatalf("iter %d read ledger: %v", i, err)
		}
		state := decodeSteward(t, string(raw))
		if state.RoundsUsed != 2 || len(state.Rounds) != 2 || state.Rounds[0].Round != 1 || state.Rounds[1].Round != 2 ||
			state.Rounds[0].Summary != "round-1" || state.Rounds[1].Summary != winnerSummary {
			t.Fatalf("iter %d corrupted or inconsistent ledger (winner=%s): %+v", i, winnerSummary, state)
		}
	}
}
