package pr_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if _, err := os.Stat(filepath.Join(tree, ".tmp")); err == nil {
		t.Error("refused calls must not create .tmp")
	}

	badPath := write(t, filepath.Join(tree, ".tmp", "pr-review", "55", "steward.json"), "{not-json")
	if _, errs, code := s.run("pr", "steward", "status", "55"); code != 1 || !strings.Contains(errs, "损坏") {
		t.Fatalf("corrupted %s should fail clearly: code=%d errs=%q", badPath, code, errs)
	}
}
