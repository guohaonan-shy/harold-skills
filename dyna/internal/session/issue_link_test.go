//go:build unix

package session_test

import (
	"reflect"
	"testing"
)

// A Linear project's dispatch counts open sessions by the Linear issue their workspace is linked to, so a Linear
// key has to be linked as one: Orca's --issue takes only a GitHub number.
func TestOpenLinksALinearKeyAsALinearIssueAndANumberAsAGitHubIssue(t *testing.T) {
	cases := []struct{ issue, flag string }{
		{"FA-954", "--linear-issue"},
		{"https://linear.app/hanabi-ai/issue/FA-954/x", "--linear-issue"},
		{"12", "--issue"},
	}
	for _, c := range cases {
		w := orcaWorld(t)
		repo := newRepo(t)
		w.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", "todo")}, 0)
		r := w.dyna(noCwd, "session", "open", "--repo", repo, "--name", "x", "--issue", c.issue, "--json")
		want := [][]string{{"worktree", "create", "--repo", "path:" + repo, "--name", "x", "--no-parent", c.flag, c.issue, "--json"}}
		if r.code != 0 || !reflect.DeepEqual(w.calls(), want) {
			t.Fatalf("%s: %+v\n%q\nwant\n%q", c.issue, r, w.calls(), want)
		}
	}
}

func TestListSaysWhichIssueEachWorkspaceIsLinkedTo(t *testing.T) {
	w := orcaWorld(t)
	gh := orcaRow("/ws/a", "issue/3-a", "app#3 A", "todo")
	gh["linkedIssue"] = 3
	lin := orcaRow("/ws/b", "issue/FA-9-b", "FA-9 B", "in-progress")
	lin["linkedLinearIssue"] = "FA-9"
	w.answer("worktree-list", map[string]any{"worktrees": []any{gh, lin, orcaRow("/ws/c", "c", "c", "todo")}}, 0)
	w.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	r := w.dyna(noCwd, "session", "list", "--json")
	var got struct {
		Workspaces []struct{ Path, Issue string }
	}
	decode(t, r, &got)
	if r.code != 0 || len(got.Workspaces) != 3 || got.Workspaces[0].Issue != "3" || got.Workspaces[1].Issue != "FA-9" || got.Workspaces[2].Issue != "" {
		t.Fatalf("%+v %+v", r, got)
	}
}
