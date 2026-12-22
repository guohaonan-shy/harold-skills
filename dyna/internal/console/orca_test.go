package console_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/console"
)

func TestOrcaBlockedGroupDefaultAndOverride(t *testing.T) {
	if !console.IsGroup("blocked") {
		t.Fatal("expected blocked to be in console.Groups")
	}

	var calls [][]string
	o := console.Orca{
		Run: func(args []string) ([]byte, int, error) {
			calls = append(calls, append([]string(nil), args...))
			switch args[0] + " " + args[1] {
			case "worktree set":
				return mustJSON(t, map[string]any{
					"ok": true,
					"result": map[string]any{
						"worktree": map[string]any{
							"id":              "repo::/ws/a",
							"path":            "/ws/a",
							"branch":          "refs/heads/issue/1-a",
							"displayName":     "app#1 A",
							"workspaceStatus": "status-6",
						},
					},
				}), 0, nil
			case "worktree list":
				return mustJSON(t, map[string]any{
					"ok": true,
					"result": map[string]any{
						"worktrees": []any{
							map[string]any{
								"id":              "repo::/ws/a",
								"path":            "/ws/a",
								"branch":          "refs/heads/issue/1-a",
								"displayName":     "app#1 A",
								"workspaceStatus": "status-6",
							},
						},
					},
				}), 0, nil
			case "agent list":
				return mustJSON(t, map[string]any{"ok": true, "result": map[string]any{"agents": []any{}}}), 0, nil
			default:
				t.Fatalf("unexpected orca call: %v", args)
				return nil, 1, nil
			}
		},
	}

	ws, err := o.Set("/ws/a", "blocked", "")
	if err != nil {
		t.Fatalf("Set blocked: %v", err)
	}
	wantSet := []string{"worktree", "set", "--worktree", "path:/ws/a", "--workspace-status", "status-6", "--json"}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0], wantSet) {
		t.Fatalf("Set calls = %q, want %q", calls, wantSet)
	}
	if ws.Group != "blocked" || ws.Status != "status-6" {
		t.Fatalf("Set workspace = %+v", ws)
	}

	list, err := o.List("blocked", 0)
	if err != nil {
		t.Fatalf("List blocked: %v", err)
	}
	if len(list) != 1 || list[0].Group != "blocked" || list[0].Status != "status-6" {
		t.Fatalf("List blocked = %+v", list)
	}

	var customCalls [][]string
	custom := console.Orca{
		Status: map[string]string{"blocked": "status-99"},
		Run: func(args []string) ([]byte, int, error) {
			customCalls = append(customCalls, append([]string(nil), args...))
			switch args[0] + " " + args[1] {
			case "worktree set":
				return mustJSON(t, map[string]any{
					"ok": true,
					"result": map[string]any{
						"worktree": map[string]any{
							"id":              "repo::/ws/b",
							"path":            "/ws/b",
							"branch":          "refs/heads/issue/2-b",
							"displayName":     "app#2 B",
							"workspaceStatus": "status-99",
						},
					},
				}), 0, nil
			case "worktree list":
				return mustJSON(t, map[string]any{
					"ok": true,
					"result": map[string]any{
						"worktrees": []any{
							map[string]any{
								"id":              "repo::/ws/b",
								"path":            "/ws/b",
								"branch":          "refs/heads/issue/2-b",
								"displayName":     "app#2 B",
								"workspaceStatus": "status-99",
							},
							map[string]any{
								"id":              "repo::/ws/old",
								"path":            "/ws/old",
								"branch":          "refs/heads/issue/3-old",
								"displayName":     "app#3 Old",
								"workspaceStatus": "status-6",
							},
						},
					},
				}), 0, nil
			case "agent list":
				return mustJSON(t, map[string]any{"ok": true, "result": map[string]any{"agents": []any{}}}), 0, nil
			default:
				t.Fatalf("unexpected orca call: %v", args)
				return nil, 1, nil
			}
		},
	}

	ws, err = custom.Set("/ws/b", "blocked", "")
	if err != nil {
		t.Fatalf("custom Set blocked: %v", err)
	}
	wantCustom := []string{"worktree", "set", "--worktree", "path:/ws/b", "--workspace-status", "status-99", "--json"}
	if len(customCalls) != 1 || !reflect.DeepEqual(customCalls[0], wantCustom) {
		t.Fatalf("custom Set calls = %q, want %q", customCalls, wantCustom)
	}
	if ws.Group != "blocked" || ws.Status != "status-99" {
		t.Fatalf("custom Set workspace = %+v", ws)
	}

	all, err := custom.List("", 0)
	if err != nil {
		t.Fatalf("custom List: %v", err)
	}
	if len(all) != 2 || all[0].Group != "blocked" || all[1].Group != "" {
		t.Fatalf("custom List mapping = %+v", all)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestGroupsIncludeTodoBetweenDesignAndProgress(t *testing.T) {
	want := []string{"triage", "in-design", "todo", "in-progress", "in-review", "blocked", "done"}
	if !reflect.DeepEqual(console.Groups, want) {
		t.Fatalf("groups: %v", console.Groups)
	}
}
