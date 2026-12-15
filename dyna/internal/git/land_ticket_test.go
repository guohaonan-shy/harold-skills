package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/ledger"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func TestLandTicketSquashesMultipleCommitsOntoMovedBaseWithTicketTrailer(t *testing.T) {
	repo := newRepo(t)
	sh(t, repo, "checkout", "-q", "-b", "ticket-branch")
	write(t, repo, "feature1.txt", "one\n")
	sh(t, repo, "add", "feature1.txt")
	sh(t, repo, "commit", "-q", "-m", "wip: part 1")
	write(t, repo, "feature2.txt", "two\n")
	sh(t, repo, "add", "feature2.txt")
	sh(t, repo, "commit", "-q", "-m", "wip: part 2")

	// Move main forward with a non-conflicting change.
	sh(t, repo, "checkout", "-q", "main")
	write(t, repo, "other.txt", "from base\n")
	sh(t, repo, "add", "other.txt")
	sh(t, repo, "commit", "-q", "-m", "base moved forward")
	baseSHA := sh(t, repo, "rev-parse", "HEAD")

	sh(t, repo, "checkout", "-q", "ticket-branch")

	out, err := run("land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "03-demo-ticket", "-m", "feat: deliver demo")
	if err != nil {
		t.Fatalf("land-ticket failed: %v\n%s", err, out)
	}

	head := sh(t, repo, "rev-parse", "HEAD")
	if !strings.Contains(out, head) {
		t.Fatalf("expected stdout to contain HEAD sha %s, got %q", head, out)
	}
	if got := sh(t, repo, "show", "--no-patch", "--format=%P", "HEAD"); got != baseSHA {
		t.Fatalf("expected single parent equal to base %s, got %q", baseSHA, got)
	}
	if sh(t, repo, "show", "HEAD:feature1.txt") != "one" || sh(t, repo, "show", "HEAD:feature2.txt") != "two" || sh(t, repo, "show", "HEAD:other.txt") != "from base" {
		t.Fatal("final commit must contain both ticket changes and moved base changes")
	}
	msg := sh(t, repo, "log", "-1", "--format=%B", "HEAD")
	gotTicket, ok := ledger.TicketOf(msg)
	if !ok || gotTicket != "03-demo-ticket" {
		t.Fatalf("expected TicketOf HEAD = 03-demo-ticket, got (%q, %v)\nmessage:\n%s", gotTicket, ok, msg)
	}
}

func TestLandTicketCommitsUncommittedWorkingTreeChanges(t *testing.T) {
	repo := newRepo(t)
	sh(t, repo, "checkout", "-q", "-b", "ticket-dirty")

	// Advance main so merge happens too.
	sh(t, repo, "checkout", "-q", "main")
	write(t, repo, "base-only.txt", "base\n")
	sh(t, repo, "add", "base-only.txt")
	sh(t, repo, "commit", "-q", "-m", "base update")
	baseSHA := sh(t, repo, "rev-parse", "HEAD")

	sh(t, repo, "checkout", "-q", "ticket-dirty")
	write(t, repo, "a.txt", "modified locally\n")
	write(t, repo, "untracked.txt", "brand new\n")

	out, err := run("land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "04-dirty-tree", "-m", "feat: include dirty edits")
	if err != nil {
		t.Fatalf("land-ticket failed: %v\n%s", err, out)
	}

	if status := sh(t, repo, "status", "--porcelain"); status != "" {
		t.Fatalf("working tree should be clean after land-ticket, got %q", status)
	}
	if got := sh(t, repo, "show", "--no-patch", "--format=%P", "HEAD"); got != baseSHA {
		t.Fatalf("expected parent %s, got %q", baseSHA, got)
	}
	if sh(t, repo, "show", "HEAD:a.txt") != "modified locally" || sh(t, repo, "show", "HEAD:untracked.txt") != "brand new" {
		t.Fatal("both modified and untracked files must be in the landed commit")
	}
	gotTicket, ok := ledger.TicketOf(sh(t, repo, "log", "-1", "--format=%B", "HEAD"))
	if !ok || gotTicket != "04-dirty-tree" {
		t.Fatalf("expected ticket 04-dirty-tree, got (%q, %v)", gotTicket, ok)
	}
}

func TestLandTicketConflictPreservesStateAndRerunCompletes(t *testing.T) {
	repo := newRepo(t)
	sh(t, repo, "checkout", "-q", "-b", "ticket-conflict")
	write(t, repo, "a.txt", "ticket version\n")
	sh(t, repo, "add", "a.txt")
	sh(t, repo, "commit", "-q", "-m", "ticket change")

	// Conflicting change on main.
	sh(t, repo, "checkout", "-q", "main")
	write(t, repo, "a.txt", "base version\n")
	write(t, repo, "c.txt", "base extra\n")
	sh(t, repo, "add", "-A")
	sh(t, repo, "commit", "-q", "-m", "base conflict change")
	baseSHA := sh(t, repo, "rev-parse", "HEAD")

	sh(t, repo, "checkout", "-q", "ticket-conflict")

	_, err := run("land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "05-conflict-case", "-m", "feat: resolve later")
	var ne *nexterr.Error
	if err == nil || !errors.As(err, &ne) {
		t.Fatalf("expected nexterr on conflict, got %#v", err)
	}
	if !strings.Contains(ne.Msg, "a.txt") || strings.Contains(ne.Msg, "c.txt") {
		t.Fatalf("conflict error should list only conflicting files: %q", ne.Msg)
	}
	if !strings.Contains(ne.Next, "dyna git land-ticket") || !strings.Contains(ne.Next, "解决冲突后重跑") {
		t.Fatalf("conflict next hint should instruct rerunning land-ticket: %q", ne.Next)
	}
	if !merging(repo) {
		t.Fatal("MERGE_HEAD must be preserved on conflict")
	}
	data, _ := os.ReadFile(filepath.Join(repo, "a.txt"))
	if !strings.Contains(string(data), "<<<<<<<") {
		t.Fatalf("conflict markers must be preserved in a.txt, got %q", string(data))
	}

	// Rerunning before removing conflict markers must still fail and keep conflict state.
	if _, err := run("land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "05-conflict-case", "-m", "feat: resolve later"); err == nil {
		t.Fatal("rerunning while conflict markers remain must fail")
	}
	if !merging(repo) {
		t.Fatal("MERGE_HEAD must still be open when markers remain")
	}

	// Resolve conflict and rerun the exact same land-ticket command.
	write(t, repo, "a.txt", "merged version\n")
	out, err := run("land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "05-conflict-case", "-m", "feat: resolved conflict")
	if err != nil {
		t.Fatalf("rerun after resolving conflict failed: %v\n%s", err, out)
	}
	if merging(repo) {
		t.Fatal("merge must be concluded after rerun")
	}
	if got := sh(t, repo, "show", "--no-patch", "--format=%P", "HEAD"); got != baseSHA {
		t.Fatalf("expected single parent equal to base %s, got %q", baseSHA, got)
	}
	if sh(t, repo, "show", "HEAD:a.txt") != "merged version" || sh(t, repo, "show", "HEAD:c.txt") != "base extra" {
		t.Fatal("resolved content and clean base content must both be present")
	}
	gotTicket, ok := ledger.TicketOf(sh(t, repo, "log", "-1", "--format=%B", "HEAD"))
	if !ok || gotTicket != "05-conflict-case" {
		t.Fatalf("expected ticket 05-conflict-case, got (%q, %v)", gotTicket, ok)
	}
}

func TestLandTicketRejectsInvalidTicketIDOrMissingArgsWithoutTouchingRepo(t *testing.T) {
	repo := newRepo(t)
	baseSHA := sh(t, repo, "rev-parse", "HEAD")
	write(t, repo, "a.txt", "dirty\n")

	cases := [][]string{
		{"land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "", "-m", "msg"},
		{"land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "no-number-prefix", "-m", "msg"},
		{"land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "03 has space", "-m", "msg"},
		{"land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "03-ok\nextra", "-m", "msg"},
		{"land-ticket", "--repo", repo, "--base", "", "--ticket", "03-ok", "-m", "msg"},
		{"land-ticket", "--repo", repo, "--base", "deadbeefdeadbeef", "--ticket", "03-ok", "-m", "msg"},
		{"land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "03-ok"},
		{"land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "03-ok", "-m", "feat: x\n\nTicket: 99-other"},
	}
	for _, args := range cases {
		if _, err := run(args...); err == nil {
			t.Errorf("expected error for args %v", args)
		}
	}
	if sh(t, repo, "rev-list", "--count", "HEAD") != "1" || sh(t, repo, "status", "--porcelain") != "M a.txt" {
		t.Fatal("refused land-ticket calls must leave repository untouched")
	}
}

func TestLandTicketAvoidsDuplicateTicketTrailerWhenAlreadyInMessage(t *testing.T) {
	repo := newRepo(t)
	baseSHA := sh(t, repo, "rev-parse", "HEAD")
	sh(t, repo, "checkout", "-q", "-b", "ticket-dup")
	write(t, repo, "a.txt", "changed\n")

	out, err := run("land-ticket", "--repo", repo, "--base", baseSHA, "--ticket", "06-no-dup", "-m", "feat: done", "-m", "Ticket: 06-no-dup")
	if err != nil {
		t.Fatalf("land-ticket failed: %v\n%s", err, out)
	}
	msg := sh(t, repo, "log", "-1", "--format=%B", "HEAD")
	if strings.Count(msg, "Ticket: 06-no-dup") != 1 {
		t.Fatalf("expected exactly one Ticket trailer, got:\n%s", msg)
	}
}
