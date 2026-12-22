//go:build unix

package session_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTodoGroupConfiguredAndOptional(t *testing.T) {
	for _, configured := range []bool{false, true} {
		for _, title := range []string{"", "New title"} {
			t.Run(strings.Join([]string{map[bool]string{false: "optional", true: "configured"}[configured], title}, "/"), func(t *testing.T) {
				w := orcaWorld(t)
				status := "todo"
				group := "triage"
				if configured {
					write(t, filepath.Join(w.env["IDEA_LOOP_HOME"], "env.json"), `{"orca.status.todo":"status-8"}`)
					status, group = "status-8", "todo"
				}
				w.answer("worktree-list", map[string]any{"worktrees": []any{orcaRow("/ws/x", "issue/1-a", "Old title", "todo")}}, 0)
				w.answer("agent-list", map[string]any{"agents": []any{}}, 0)
				wantTitle := "Old title"
				if title != "" {
					wantTitle = title
				}
				w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/x", "issue/1-a", wantTitle, status)}, 0)
				args := []string{"session", "set", "--workspace", "/ws/x", "--group", "todo", "--json"}
				if title != "" {
					args = append(args, "--title", title)
				}
				r := w.dyna(noCwd, args...)
				if r.code != 0 || !strings.Contains(r.stdout, `"group": "`+group+`"`) || !strings.Contains(r.stdout, wantTitle) {
					t.Fatalf("set: %+v", r)
				}
				if !configured && !strings.Contains(r.stderr, "orca.status.todo") {
					t.Fatalf("missing notice: %+v", r)
				}
				for _, call := range w.calls() {
					for _, arg := range call {
						if !configured && arg == "--workspace-status" {
							t.Fatalf("changed column: %q", call)
						}
					}
				}
				w.answer("worktree-list", map[string]any{"worktrees": []any{orcaRow("/ws/x", "issue/1-a", wantTitle, status)}}, 0)
				r = w.dyna(noCwd, "session", "list", "--group", "todo", "--json")
				var listed struct{ Workspaces []struct{ Group string } }
				decode(t, r, &listed)
				want := 0
				if configured {
					want = 1
				}
				if r.code != 0 || len(listed.Workspaces) != want {
					t.Fatalf("list: %+v %+v", r, listed)
				}
			})
		}
	}
}
