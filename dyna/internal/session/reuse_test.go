//go:build unix

package session_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

func TestOpenReusesTheProjectsIssueWorkspace(t *testing.T) {
	w := orcaWorld(t)
	h, _ := projectHome(t, w, true)
	wt := filepath.Join(t.TempDir(), "triage")
	git(t, h, "worktree", "add", "-b", "issue/7-triage", wt)
	git(t, h, "config", "branch.issue/7-triage.idea-loop-project", "app")
	row := orcaRow(wt, "issue/7-triage", "app#7 triage", "todo")
	row["linkedIssue"] = 7
	w.answer("worktree-list", map[string]any{"worktrees": []any{row}}, 0)
	w.answer("worktree-set", map[string]any{"worktree": row}, 0)
	r := w.dyna(noCwd, "session", "open", "--project", "app", "--issue", "7", "--branch", "issue/7-new", "--group", "in-progress", "--title", "app#7 implement", "--json")
	if r.code != 0 || !strings.Contains(r.stdout, `"reused": true`) || !strings.Contains(r.stdout, wt) {
		t.Fatalf("%+v", r)
	}
	placed := false
	for _, c := range w.calls() {
		call := strings.Join(c, " ")
		if strings.Contains(call, "worktree set") && strings.Contains(call, "--display-name app#7 implement") && strings.Contains(call, "--workspace-status in-progress") {
			placed = true
		}
		if len(c) > 1 && c[0] == "worktree" && c[1] == "create" {
			t.Fatal(c)
		}
	}
	if !placed {
		t.Fatalf("workspace was not placed: %q", w.calls())
	}
}

func TestOpenReusesOnlyOneWorkspaceOfTheSameProjectAndIssue(t *testing.T) {
	for _, tc := range []struct {
		name      string
		multi     bool
		linked    any
		title     string
		bound     string
		foreign   bool
		count     int
		wantReuse bool
		wantError bool
	}{
		{"single", false, 7, "app#7 triage", "", false, 1, true, false},
		{"legacy", true, nil, "app#7 triage", "", false, 1, true, false},
		{"other project", true, 7, "other#7 triage", "other", false, 1, false, false},
		{"other repository", false, 7, "app#7 triage", "", true, 1, false, false},
		{"other issue", true, 8, "app#7 triage", "app", false, 1, false, false},
		{"duplicate", true, 7, "app#7 triage", "app", false, 2, false, true},
		{"linear URL", true, "ENG-7", "app#ENG-7 triage", "app", false, 1, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := orcaWorld(t)
			h, clone := projectHome(t, w, tc.multi)
			repo := clone
			if tc.multi {
				repo = h
			}
			if tc.foreign {
				repo = newRepo(t)
			}
			wt := filepath.Join(t.TempDir(), "triage")
			git(t, repo, "worktree", "add", "-b", "issue/7-triage", wt)
			if tc.bound != "" {
				git(t, repo, "config", "branch.issue/7-triage.idea-loop-project", tc.bound)
			}
			row := orcaRow(wt, "issue/7-triage", tc.title, "todo")
			if s, ok := tc.linked.(string); ok {
				row["linkedLinearIssue"] = s
			} else if tc.linked != nil {
				row["linkedIssue"] = tc.linked
			}
			rows := []any{row}
			if tc.count == 2 {
				rows = append(rows, row)
			}
			w.answer("worktree-list", map[string]any{"worktrees": rows}, 0)
			w.answer("worktree-create", map[string]any{"worktree": orcaRow("/new", "issue/7-new", "new", "todo")}, 0)
			w.answer("agent-launch", map[string]any{"outcome": map[string]any{"sessionId": "new-chat", "kind": "chat"}}, 0)
			issue := "7"
			if tc.name == "linear URL" {
				issue = "https://linear.app/acme/issue/ENG-7/title"
			}
			args := []string{"session", "open", "--project", "app", "--issue", issue, "--name", "new", "--branch", "issue/7-new", "--json"}
			if tc.wantReuse {
				args = append(args, "--prompt", "implement", "--agent", "codex", "--model", "example", "--effort", "high")
			}
			r := w.dynaWithIO(noCwd, func(io *app.IO) { io.GH = func(string) issues.GH { return (&fakeSessionGH{repo: "acme/app"}).run } }, args...)
			if tc.wantError {
				if r.code == 0 || !strings.Contains(r.stderr, "多个") {
					t.Fatalf("%+v", r)
				}
				return
			}
			if r.code != 0 || strings.Contains(r.stdout, `"reused": true`) != tc.wantReuse {
				t.Fatalf("%+v", r)
			}
			if tc.wantReuse {
				if !strings.Contains(r.stdout, "new-chat") {
					t.Fatal(r.stdout)
				}
				launched := false
				for _, call := range w.calls() {
					joined := strings.Join(call, " ")
					if strings.Contains(joined, "agent launch") && strings.Contains(joined, "--agent codex") && strings.Contains(joined, "--model example --effort high") && strings.Contains(joined, "--prompt implement") {
						launched = true
					}
					if len(call) > 1 && call[0] == "worktree" && call[1] == "create" {
						t.Fatal(call)
					}
				}
				if !launched {
					t.Fatalf("chat configuration missing: %q", w.calls())
				}
			}
		})
	}
}

func TestOpenRecoversUniqueLocalAndRemoteBranchesAndRejectsAmbiguity(t *testing.T) {
	for _, multi := range []bool{false, true} {
		for _, remote := range []bool{false, true} {
			for _, count := range []int{1, 2} {
				t.Run(fmt.Sprintf("multi=%v/remote=%v/count=%d", multi, remote, count), func(t *testing.T) {
					w := orcaWorld(t)
					h, clone := projectHome(t, w, multi)
					repo := clone
					if multi {
						repo = h
					}
					origin := filepath.Join(t.TempDir(), "origin.git")
					git(t, repo, "init", "--bare", origin)
					git(t, repo, "remote", "add", "origin", origin)
					git(t, repo, "push", "origin", "main")
					for i := 0; i < count; i++ {
						branch := fmt.Sprintf("issue/7-previous%d", i)
						git(t, repo, "checkout", "-b", branch)
						if multi {
							write(t, filepath.Join(repo, "projects/app/docs/spec/example.md"), "spec")
							git(t, repo, "add", "-A")
							git(t, repo, "commit", "-m", "spec")
							git(t, repo, "config", "branch."+branch+".idea-loop-project", "app")
						}
						git(t, repo, "checkout", "main")
						if remote {
							git(t, repo, "push", "origin", branch)
							git(t, repo, "branch", "-D", branch)
						}
					}
					w.answer("worktree-create", map[string]any{"worktree": orcaRow("/recovered", "issue/7-previous0", "recovered", "todo")}, 0)
					r := w.dynaWithIO(noCwd, func(io *app.IO) { io.GH = func(string) issues.GH { return (&fakeSessionGH{repo: "acme/app"}).run } }, "session", "open", "--project", "app", "--issue", "7", "--name", "new", "--branch", "issue/7-new", "--json")
					if count == 2 {
						if r.code == 0 || !strings.Contains(r.stderr, "留一条") {
							t.Fatalf("%+v", r)
						}
						return
					}
					if r.code != 0 {
						t.Fatalf("%+v", r)
					}
					if got := strings.Join(createCall(t, w), " "); !strings.Contains(got, "--branch issue/7-previous0 ") {
						t.Fatal(got)
					}
					git(t, repo, "rev-parse", "refs/heads/issue/7-previous0")
				})
			}
		}
	}
}

func TestRepoOnlyOpenDoesNotLookForProjectWorkspaces(t *testing.T) {
	w := orcaWorld(t)
	repo := newRepo(t)
	w.refuse("worktree-list", "unexpected", "must not list")
	w.answer("worktree-create", map[string]any{"worktree": orcaRow("/new", "issue/7-new", "new", "todo")}, 0)
	r := w.dyna(noCwd, "session", "open", "--repo", repo, "--issue", "7", "--name", "new", "--branch", "issue/7-new", "--json")
	if r.code != 0 || strings.Contains(r.stdout, "reused") {
		t.Fatalf("%+v", r)
	}
}
