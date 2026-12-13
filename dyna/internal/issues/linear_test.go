package issues_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

type memKeyring struct {
	data map[string]string
}

func newMemKeyring() *memKeyring {
	return &memKeyring{data: map[string]string{}}
}

func (m *memKeyring) Get(service, account string) (string, error) {
	v, ok := m.data[service+"\x00"+account]
	if !ok {
		return "", issues.ErrSecretNotFound
	}
	return v, nil
}

func (m *memKeyring) Set(service, account, secret string) error {
	m.data[service+"\x00"+account] = secret
	return nil
}

func TestPlatformOverrideFlags(t *testing.T) {
	// 1. GitHub project overridden with --linear refuses GitHub-only command.
	ghProj := docsWith(t, nil, nil, "")
	f := newFake(open(1, "status:todo"))
	r := run(ghProj, f, "labels", ghProj.docs, "--linear")
	refused(t, r, "Linear")

	// 2. Linear project overridden with --github runs against GitHub fake gh.
	linProj := docsWith(t, nil, str(linearTracker), "")
	r = run(linProj, f, "show", linProj.docs, "1", "--github")
	if r.code != 0 {
		t.Fatalf("show --github on Linear project should succeed, got exit %d, err=%q", r.code, r.err)
	}
	mustMatch(t, `"state":\s*"todo"`, r.out)

	// 3. Passing both --github and --linear is refused.
	r = run(ghProj, f, "show", ghProj.docs, "1", "--github", "--linear")
	refused(t, r, "不能同时")
}

func TestLinearLoginAndKeyResolution(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	kr := newMemKeyring()

	// 1. Login via stdin stores secret in injected keyring without echoing it.
	secret1 := "lin_api_from_stdin_secret"
	r := runIO(p, func(io *app.IO) {
		io.Stdin = strings.NewReader(secret1 + "\n")
		io.Keyring = kr
	}, "issues", "login", "--linear")
	if r.code != 0 {
		t.Fatalf("login --linear via stdin failed: code=%d err=%q", r.code, r.err)
	}
	if strings.Contains(r.out, secret1) || strings.Contains(r.err, secret1) {
		t.Fatalf("login output must not echo the API key: out=%q err=%q", r.out, r.err)
	}
	got, err := kr.Get(issues.LinearKeychainService, issues.LinearKeychainAccount)
	if err != nil || got != secret1 {
		t.Fatalf("keyring Get = (%q, %v), want (%q, nil)", got, err, secret1)
	}

	// 2. Login via positional argument overwrites key without echoing.
	secret2 := "lin_api_from_arg_secret"
	r = runIO(p, func(io *app.IO) {
		io.Keyring = kr
	}, "issues", "login", "--linear", secret2)
	if r.code != 0 {
		t.Fatalf("login --linear <key> failed: code=%d err=%q", r.code, r.err)
	}
	if strings.Contains(r.out, secret2) || strings.Contains(r.err, secret2) {
		t.Fatalf("login output must not echo the API key: out=%q err=%q", r.out, r.err)
	}
	got, err = kr.Get(issues.LinearKeychainService, issues.LinearKeychainAccount)
	if err != nil || got != secret2 {
		t.Fatalf("keyring Get = (%q, %v), want (%q, nil)", got, err, secret2)
	}

	// 3. ResolveLinearAPIKey: LINEAR_API_KEY env var takes precedence over keyring.
	envWithKey := func(k string) string {
		if k == "LINEAR_API_KEY" {
			return "lin_api_env_override"
		}
		return ""
	}
	resolved, err := issues.ResolveLinearAPIKey(envWithKey, kr)
	if err != nil || resolved != "lin_api_env_override" {
		t.Fatalf("ResolveLinearAPIKey(env) = (%q, %v), want env override", resolved, err)
	}

	// 4. ResolveLinearAPIKey: falls back to keyring when env var is empty.
	emptyEnv := func(string) string { return "" }
	resolved, err = issues.ResolveLinearAPIKey(emptyEnv, kr)
	if err != nil || resolved != secret2 {
		t.Fatalf("ResolveLinearAPIKey(keyring) = (%q, %v), want %q", resolved, err, secret2)
	}

	// 5. ResolveLinearAPIKey: when both missing, returns clear instructions.
	_, err = issues.ResolveLinearAPIKey(emptyEnv, newMemKeyring())
	if err == nil {
		t.Fatal("expected error when both LINEAR_API_KEY and keyring are missing")
	}
	for _, want := range []string{"Settings › Security & access › Personal API keys", "dyna issues login --linear"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing-key error %q should contain %q", err.Error(), want)
		}
	}

	// 6. Login without --linear or with --github is refused; blank key is refused.
	r = runIO(p, func(io *app.IO) { io.Keyring = kr }, "issues", "login")
	refused(t, r, "--linear")

	r = runIO(p, func(io *app.IO) { io.Keyring = kr }, "issues", "login", "--github", "--linear")
	refused(t, r, "不能同时")

	r = runIO(p, func(io *app.IO) {
		io.Stdin = strings.NewReader("   \n")
		io.Keyring = kr
	}, "issues", "login", "--linear")
	refused(t, r, "不能为空")
}

const linearStageTracker = `# Issue tracker：Linear

## 团队

Agent Platform（key ` + "`FA`" + `），issue 号形如 ` + "`FA-123`" + `。

## 状态

| 阶段 | 写成 | 也认作 | 谁翻 |
|---|---|---|---|
| backlog | Backlog + 无 | | 分拣 |
| triage | Backlog + triage | | 分拣 |
| in-design | Backlog + in-design | | 设计 |
| todo | Todo + 无 | | 调度 |
| in-progress | In Progress + coding | | 会话 |
| in-review | In Progress + in-review | In Review + in-review | 会话 |
| done | Done + 无 | | 集成 |
| canceled | Canceled + 无 | Duplicate + 无 | 会话 |
`

func TestLinearTeamKeyParse(t *testing.T) {
	key, err := issues.LinearTeamKey(linearStageTracker)
	if err != nil || key != "FA" {
		t.Fatalf("LinearTeamKey = (%q, %v), want (FA, nil)", key, err)
	}

	fallback := "# Issue tracker：Linear\n\n## 团队\n\nEngineering，issue 号形如 `ENG-42`。\n"
	key, err = issues.LinearTeamKey(fallback)
	if err != nil || key != "ENG" {
		t.Fatalf("LinearTeamKey(fallback) = (%q, %v), want (ENG, nil)", key, err)
	}

	templateMD := "# Issue tracker：Linear\n\n## 团队\n\n`<团队名>`（key `<KEY>`），issue 号形如 `<KEY>-123`。\n"
	if _, err := issues.LinearTeamKey(templateMD); err == nil {
		t.Fatal("expected error for unfilled template team key")
	}

	if _, err := issues.LinearTeamKey("# Issue tracker：Linear\n"); err == nil {
		t.Fatal("expected error when ## 团队 section is missing")
	}
}

func fakeFATeamMetaResponse() []byte {
	resp := map[string]any{
		"data": map[string]any{
			"teams": map[string]any{
				"nodes": []map[string]any{
					{
						"id":   "team-fa",
						"key":  "FA",
						"name": "Agent Platform",
						"states": map[string]any{
							"nodes": []map[string]any{
								{"id": "st-backlog", "name": "Backlog", "type": "backlog"},
								{"id": "st-todo", "name": "Todo", "type": "unstarted"},
								{"id": "st-prog", "name": "In Progress", "type": "started"},
								{"id": "st-review", "name": "In Review", "type": "started"},
								{"id": "st-done", "name": "Done", "type": "completed"},
								{"id": "st-canceled", "name": "Canceled", "type": "canceled"},
								{"id": "st-dup", "name": "Duplicate", "type": "canceled"},
							},
						},
						"labels": map[string]any{
							"nodes": []map[string]any{
								{"id": "lbl-grp", "name": "idea-loop", "isGroup": true, "parent": nil},
								{"id": "lbl-triage", "name": "triage", "isGroup": false, "parent": map[string]any{"id": "lbl-grp", "name": "idea-loop"}},
								{"id": "lbl-design", "name": "in-design", "isGroup": false, "parent": map[string]any{"id": "lbl-grp", "name": "idea-loop"}},
								{"id": "lbl-coding", "name": "coding", "isGroup": false, "parent": map[string]any{"id": "lbl-grp", "name": "idea-loop"}},
								{"id": "lbl-review", "name": "in-review", "isGroup": false, "parent": map[string]any{"id": "lbl-grp", "name": "idea-loop"}},
								{"id": "lbl-hold", "name": "on-hold", "isGroup": false, "parent": map[string]any{"id": "lbl-grp", "name": "idea-loop"}},
								{"id": "lbl-bug", "name": "Bug", "isGroup": false, "parent": nil},
							},
						},
					},
				},
			},
			"issueLabels": map[string]any{
				"nodes": []map[string]any{
					{"id": "lbl-ws", "name": "workspace-tag", "isGroup": false, "parent": nil},
				},
			},
		},
	}
	b, _ := json.Marshal(resp)
	return b
}

func TestLinearTeamMetaAndStageMapValidation(t *testing.T) {
	var gotKey string
	client := issues.NewLinearClient(func(query string, vars map[string]any) ([]byte, error) {
		if k, ok := vars["key"].(string); ok {
			gotKey = k
		}
		return fakeFATeamMetaResponse(), nil
	})

	meta, err := client.TeamMeta("FA")
	if err != nil {
		t.Fatalf("TeamMeta(FA) failed: %v", err)
	}
	if gotKey != "FA" || meta.ID != "team-fa" || len(meta.States) != 7 {
		t.Fatalf("unexpected meta: gotKey=%q meta=%+v", gotKey, meta)
	}
	if _, ok := meta.LabelByName("workspace-tag"); !ok {
		t.Errorf("expected workspace label to be merged into TeamMeta")
	}
	if _, ok := meta.LabelByName("idea-loop"); ok {
		t.Errorf("group label itself should not match LabelByName")
	}

	sm, err := issues.ParseStageMap(linearStageTracker)
	if err != nil {
		t.Fatalf("ParseStageMap failed: %v", err)
	}
	if err := sm.ValidateAgainstTeam(meta); err != nil {
		t.Fatalf("ValidateAgainstTeam should pass for complete team meta, got: %v", err)
	}

	// Missing workflow state: drop "In Review"
	metaMissingState := *meta
	metaMissingState.States = nil
	for _, s := range meta.States {
		if s.Name != "In Review" {
			metaMissingState.States = append(metaMissingState.States, s)
		}
	}
	err = sm.ValidateAgainstTeam(&metaMissingState)
	if err == nil {
		t.Fatal("expected error when workflow state In Review is missing")
	}
	for _, want := range []string{"In Review", "in-review"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err.Error(), want)
		}
	}

	// Missing label: drop "coding"
	metaMissingLabel := *meta
	metaMissingLabel.Labels = nil
	for _, l := range meta.Labels {
		if l.Name != "coding" {
			metaMissingLabel.Labels = append(metaMissingLabel.Labels, l)
		}
	}
	err = sm.ValidateAgainstTeam(&metaMissingLabel)
	if err == nil {
		t.Fatal("expected error when label coding is missing")
	}
	for _, want := range []string{"coding", "in-progress"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err.Error(), want)
		}
	}
}

func TestLinearClientReadViewerIssueAndPaginatedOpenIssues(t *testing.T) {
	var cursors []any
	client := issues.NewLinearClient(func(query string, vars map[string]any) ([]byte, error) {
		switch {
		case strings.Contains(query, "viewer"):
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"viewer": map[string]any{
						"id":          "u-1",
						"name":        "Alice",
						"displayName": "alice",
						"email":       "alice@example.com",
						"organization": map[string]any{
							"urlKey": "harold980421",
							"name":   "Test WS",
						},
					},
				},
			})
		case strings.Contains(query, "issue(id:"):
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"issue": map[string]any{
						"id":          "iss-714",
						"identifier":  "FA-714",
						"number":      714,
						"title":       "Fix stage flip",
						"description": "details",
						"url":         "https://linear.app/test/issue/FA-714",
						"priority":    2,
						"createdAt":   "2026-12-09T08:00:00.000Z",
						"updatedAt":   "2026-12-09T10:27:00.000Z",
						"state":       map[string]any{"id": "st-prog", "name": "In Progress", "type": "started"},
						"labels": map[string]any{
							"nodes": []map[string]any{
								{"id": "lbl-bug", "name": "Bug", "isGroup": false, "parent": nil},
								{"id": "lbl-coding", "name": "coding", "isGroup": false, "parent": map[string]any{"id": "lbl-grp", "name": "idea-loop"}},
							},
						},
						"assignee": map[string]any{"id": "u-1", "name": "Alice", "displayName": "alice", "email": "alice@example.com"},
						"parent":   map[string]any{"id": "iss-700", "identifier": "FA-700"},
						"children": map[string]any{
							"nodes": []map[string]any{
								{"id": "iss-715", "identifier": "FA-715", "state": map[string]any{"type": "started"}},
								{"id": "iss-716", "identifier": "FA-716", "state": map[string]any{"type": "completed"}},
							},
						},
						"inverseRelations": map[string]any{
							"nodes": []map[string]any{
								{"type": "blocks", "issue": map[string]any{"id": "iss-699", "identifier": "FA-699", "state": map[string]any{"type": "unstarted"}}},
								{"type": "blocks", "issue": map[string]any{"id": "iss-698", "identifier": "FA-698", "state": map[string]any{"type": "completed"}}},
								{"type": "related", "issue": map[string]any{"id": "iss-697", "identifier": "FA-697", "state": map[string]any{"type": "started"}}},
							},
						},
					},
				},
			})
		case strings.Contains(query, "issues("):
			cursors = append(cursors, vars["after"])
			if vars["after"] == nil || vars["after"] == "" {
				return json.Marshal(map[string]any{
					"data": map[string]any{
						"issues": map[string]any{
							"nodes": []map[string]any{
								{
									"id":         "iss-1",
									"identifier": "FA-1",
									"number":     1,
									"title":      "First",
									"priority":   1,
									"createdAt":  "2026-12-01T00:00:00Z",
									"updatedAt":  "2026-12-02T00:00:00Z",
									"state":      map[string]any{"id": "st-todo", "name": "Todo", "type": "unstarted"},
									"labels":     map[string]any{"nodes": []map[string]any{}},
									"assignee":   nil,
									"parent":     nil,
									"children":   map[string]any{"nodes": []map[string]any{}},
									"inverseRelations": map[string]any{
										"nodes": []map[string]any{},
									},
								},
							},
							"pageInfo": map[string]any{"hasNextPage": true, "endCursor": "cur-1"},
						},
					},
				})
			}
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"issues": map[string]any{
						"nodes": []map[string]any{
							{
								"id":         "iss-2",
								"identifier": "FA-2",
								"number":     2,
								"title":      "Second",
								"priority":   3,
								"createdAt":  "2026-12-03T00:00:00Z",
								"updatedAt":  "2026-12-04T00:00:00Z",
								"state":      map[string]any{"id": "st-prog", "name": "In Progress", "type": "started"},
								"labels": map[string]any{
									"nodes": []map[string]any{
										{"id": "lbl-review", "name": "in-review", "isGroup": false, "parent": map[string]any{"id": "lbl-grp", "name": "idea-loop"}},
									},
								},
								"assignee": map[string]any{"id": "u-2", "name": "Bob", "displayName": "bob", "email": "bob@example.com"},
								"parent":   map[string]any{"id": "iss-1", "identifier": "FA-1"},
								"children": map[string]any{"nodes": []map[string]any{}},
								"inverseRelations": map[string]any{
									"nodes": []map[string]any{
										{"type": "blocks", "issue": map[string]any{"id": "iss-1", "identifier": "FA-1", "state": map[string]any{"type": "unstarted"}}},
									},
								},
							},
						},
						"pageInfo": map[string]any{"hasNextPage": false, "endCursor": "cur-2"},
					},
				},
			})
		default:
			t.Fatalf("unexpected query: %s", query)
			return nil, nil
		}
	})

	viewer, err := client.Viewer()
	if err != nil {
		t.Fatalf("Viewer() failed: %v", err)
	}
	if viewer.ID != "u-1" || viewer.DisplayName != "alice" || viewer.OrganizationURLKey != "harold980421" {
		t.Fatalf("unexpected viewer: %+v", viewer)
	}

	iss, err := client.Issue("FA-714")
	if err != nil {
		t.Fatalf("Issue(FA-714) failed: %v", err)
	}
	if iss.Identifier != "FA-714" || iss.Title != "Fix stage flip" || iss.StateName != "In Progress" || iss.StateType != "started" {
		t.Errorf("unexpected issue basics: %+v", iss)
	}
	if !reflect.DeepEqual(iss.LabelNames(), []string{"Bug", "coding"}) {
		t.Errorf("LabelNames = %v, want [Bug coding]", iss.LabelNames())
	}
	if iss.ParentKey != "FA-700" || iss.SubTotal != 2 || iss.SubOpen != 1 {
		t.Errorf("parent/sub mismatch: parent=%q subTotal=%d subOpen=%d", iss.ParentKey, iss.SubTotal, iss.SubOpen)
	}
	if !reflect.DeepEqual(iss.BlockedBy, []string{"FA-699"}) {
		t.Errorf("BlockedBy = %v, want [FA-699]", iss.BlockedBy)
	}
	if iss.Assignee == nil || iss.Assignee.DisplayName != "alice" {
		t.Errorf("Assignee = %+v, want alice", iss.Assignee)
	}
	if iss.Priority != 2 || iss.PriorityLabel() != "P1" {
		t.Errorf("Priority = %d (%q), want 2 (P1)", iss.Priority, iss.PriorityLabel())
	}
	if iss.CreatedAt != "2026-12-09T08:00:00.000Z" || iss.UpdatedAt != "2026-12-09T10:27:00.000Z" {
		t.Errorf("timestamps mismatch: created=%q updated=%q", iss.CreatedAt, iss.UpdatedAt)
	}

	list, err := client.OpenIssues("FA")
	if err != nil {
		t.Fatalf("OpenIssues(FA) failed: %v", err)
	}
	if len(cursors) != 2 || cursors[1] != "cur-1" {
		t.Errorf("expected 2 pages with second cursor cur-1, got cursors=%v", cursors)
	}
	if len(list) != 2 {
		t.Fatalf("len(OpenIssues) = %d, want 2", len(list))
	}
	if list[0].Identifier != "FA-1" || list[0].PriorityLabel() != "P0" || list[0].Assignee != nil {
		t.Errorf("unexpected list[0]: %+v", list[0])
	}
	if list[1].Identifier != "FA-2" || list[1].ParentKey != "FA-1" || len(list[1].BlockedBy) != 1 || list[1].BlockedBy[0] != "FA-1" || list[1].Assignee == nil || list[1].Assignee.DisplayName != "bob" || list[1].UpdatedAt != "2026-12-04T00:00:00Z" {
		t.Errorf("unexpected list[1]: %+v", list[1])
	}
}

func TestLinearClientSetStageSingleMutationAndErrors(t *testing.T) {
	sm, err := issues.ParseStageMap(linearStageTracker)
	if err != nil {
		t.Fatalf("ParseStageMap failed: %v", err)
	}
	metaClient := issues.NewLinearClient(func(string, map[string]any) ([]byte, error) {
		return fakeFATeamMetaResponse(), nil
	})
	meta, err := metaClient.TeamMeta("FA")
	if err != nil {
		t.Fatalf("TeamMeta failed: %v", err)
	}

	type recordedCall struct {
		query string
		vars  map[string]any
	}
	var calls []recordedCall
	okClient := issues.NewLinearClient(func(query string, vars map[string]any) ([]byte, error) {
		calls = append(calls, recordedCall{query: query, vars: vars})
		return json.Marshal(map[string]any{
			"data": map[string]any{
				"issueUpdate": map[string]any{
					"success": true,
				},
			},
		})
	})

	// A. in-progress -> in-review: single issueUpdate keeping Bug and replacing coding with in-review
	iss := issues.LinearIssue{
		ID:         "iss-714",
		Identifier: "FA-714",
		StateID:    "st-prog",
		StateName:  "In Progress",
		Labels: []issues.LinearLabel{
			{ID: "lbl-bug", Name: "Bug"},
			{ID: "lbl-coding", Name: "coding", ParentID: "lbl-grp", ParentName: "idea-loop"},
		},
	}
	if err := okClient.SetStage(sm, meta, iss, "in-review"); err != nil {
		t.Fatalf("SetStage(in-review) failed: %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected 1 issueUpdate mutation, got %d", len(calls))
	}
	if !strings.Contains(calls[0].query, "issueUpdate") {
		t.Fatalf("expected issueUpdate mutation, got %s", calls[0].query)
	}
	input := calls[0].vars["input"].(map[string]any)
	if calls[0].vars["id"] != "iss-714" || input["stateId"] != "st-prog" {
		t.Errorf("unexpected id/stateId: vars=%+v", calls[0].vars)
	}
	if got := input["labelIds"].([]string); !reflect.DeepEqual(got, []string{"lbl-bug", "lbl-review"}) {
		t.Errorf("labelIds = %v, want [lbl-bug lbl-review]", got)
	}

	// B. Target stage with no label ("todo") removes any label in the stage group (including sibling on-hold) and keeps Bug
	calls = nil
	issHold := issues.LinearIssue{
		ID:         "iss-714",
		Identifier: "FA-714",
		Labels: []issues.LinearLabel{
			{ID: "lbl-bug", Name: "Bug"},
			{ID: "lbl-hold", Name: "on-hold", ParentID: "lbl-grp", ParentName: "idea-loop"},
		},
	}
	if err := okClient.SetStage(sm, meta, issHold, "todo"); err != nil {
		t.Fatalf("SetStage(todo) failed: %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected 1 issueUpdate mutation, got %d", len(calls))
	}
	input = calls[0].vars["input"].(map[string]any)
	if input["stateId"] != "st-todo" || !reflect.DeepEqual(input["labelIds"], []string{"lbl-bug"}) {
		t.Errorf("todo update mismatch: %+v", input)
	}

	// C. Removing the only label sends an empty non-nil slice so JSON marshals as [] rather than null
	calls = nil
	issOnlyStage := issues.LinearIssue{
		ID:     "iss-714",
		Labels: []issues.LinearLabel{{ID: "lbl-coding", Name: "coding", ParentID: "lbl-grp"}},
	}
	if err := okClient.SetStage(sm, meta, issOnlyStage, "todo"); err != nil {
		t.Fatalf("SetStage(todo, only stage label) failed: %v", err)
	}
	rawInput, _ := json.Marshal(calls[0].vars["input"])
	if !strings.Contains(string(rawInput), `"labelIds":[]`) {
		t.Errorf("expected non-null empty labelIds array, got %s", string(rawInput))
	}

	// D. Closed stage ("done") also uses a single issueUpdate with Done stateId and drops stage group label
	calls = nil
	issReview := issues.LinearIssue{
		ID: "iss-714",
		Labels: []issues.LinearLabel{
			{ID: "lbl-bug", Name: "Bug"},
			{ID: "lbl-review", Name: "in-review", ParentID: "lbl-grp"},
		},
	}
	if err := okClient.SetStage(sm, meta, issReview, "done"); err != nil {
		t.Fatalf("SetStage(done) failed: %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected 1 issueUpdate mutation for done, got %d", len(calls))
	}
	input = calls[0].vars["input"].(map[string]any)
	if input["stateId"] != "st-done" || !reflect.DeepEqual(input["labelIds"], []string{"lbl-bug"}) {
		t.Errorf("done update mismatch: %+v", input)
	}

	// E. GraphQL error & success:false both return clear errors
	gqlErrClient := issues.NewLinearClient(func(string, map[string]any) ([]byte, error) {
		return []byte(`{"errors":[{"message":"Label not found"}]}`), nil
	})
	if err := gqlErrClient.SetStage(sm, meta, iss, "in-review"); err == nil || !strings.Contains(err.Error(), "Label not found") {
		t.Errorf("expected GraphQL error, got %v", err)
	}

	falseClient := issues.NewLinearClient(func(string, map[string]any) ([]byte, error) {
		return []byte(`{"data":{"issueUpdate":{"success":false}}}`), nil
	})
	if err := falseClient.SetStage(sm, meta, iss, "in-review"); err == nil || !strings.Contains(err.Error(), "失败") {
		t.Errorf("expected failure error on success:false, got %v", err)
	}
}

func TestLinearClientCommentNoHTMLMarker(t *testing.T) {
	var gotVars map[string]any
	client := issues.NewLinearClient(func(query string, vars map[string]any) ([]byte, error) {
		if !strings.Contains(query, "commentCreate") {
			t.Fatalf("expected commentCreate mutation, got %s", query)
		}
		gotVars = vars
		return json.Marshal(map[string]any{
			"data": map[string]any{
				"commentCreate": map[string]any{
					"success": true,
					"comment": map[string]any{
						"id":  "c-1",
						"url": "https://linear.app/test/issue/FA-714#comment-1",
					},
				},
			},
		})
	})

	url, err := client.Comment("iss-714", "已转 ready")
	if err != nil {
		t.Fatalf("Comment failed: %v", err)
	}
	if url != "https://linear.app/test/issue/FA-714#comment-1" {
		t.Errorf("url = %q", url)
	}
	in := gotVars["input"].(map[string]any)
	if in["issueId"] != "iss-714" || in["body"] != "已转 ready" {
		t.Errorf("unexpected commentCreate input: %+v", in)
	}
	if strings.Contains(in["body"].(string), "<!--") {
		t.Errorf("Linear comment must not contain GitHub HTML comment marker: %q", in["body"])
	}
}

func TestLinearHTTPClientHeadersAndErrors(t *testing.T) {
	var gotAuth, gotCT string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCT = r.Header.Get("Content-Type")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{"data":{"viewer":{"id":"u-1","name":"Alice","displayName":"alice","email":"a@b.c"}}}`))
		} else {
			_, _ = w.Write([]byte(`{"errors":[{"message":"Authentication required"}]}`))
		}
	}))
	defer srv.Close()

	client := issues.NewLinearClient(issues.NewLinearHTTPClient("lin_api_test_key", srv.URL))
	v, err := client.Viewer()
	if err != nil {
		t.Fatalf("Viewer over HTTP failed: %v", err)
	}
	if gotAuth != "lin_api_test_key" {
		t.Errorf("Authorization = %q, want lin_api_test_key (no Bearer prefix)", gotAuth)
	}
	if gotCT != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotCT)
	}
	if v.ID != "u-1" {
		t.Errorf("unexpected viewer: %+v", v)
	}

	status = http.StatusUnauthorized
	if _, err := client.Viewer(); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("expected HTTP 401 error, got %v", err)
	}
}

func TestLinearClientIssuePaginatesLabelsAndSetStagePreservesAll(t *testing.T) {
	sm, err := issues.ParseStageMap(linearStageTracker)
	if err != nil {
		t.Fatalf("ParseStageMap failed: %v", err)
	}
	metaClient := issues.NewLinearClient(func(string, map[string]any) ([]byte, error) {
		return fakeFATeamMetaResponse(), nil
	})
	meta, err := metaClient.TeamMeta("FA")
	if err != nil {
		t.Fatalf("TeamMeta failed: %v", err)
	}

	// Build 25 business labels on page 1, 2 business labels on page 2, and 1 business label + stage label "coding" on page 3.
	page1Nodes := make([]map[string]any, 0, 25)
	wantKeptIDs := make([]string, 0, 28)
	for i := 1; i <= 25; i++ {
		id := "lbl-biz-" + string(rune('a'+(i-1)))
		name := "Biz-" + string(rune('A'+(i-1)))
		page1Nodes = append(page1Nodes, map[string]any{"id": id, "name": name, "isGroup": false, "parent": nil})
		wantKeptIDs = append(wantKeptIDs, id)
	}
	page2Nodes := []map[string]any{
		{"id": "lbl-biz-26", "name": "Biz-26", "isGroup": false, "parent": nil},
		{"id": "lbl-biz-27", "name": "Biz-27", "isGroup": false, "parent": nil},
	}
	page3Nodes := []map[string]any{
		{"id": "lbl-biz-28", "name": "Biz-28", "isGroup": false, "parent": nil},
		{"id": "lbl-coding", "name": "coding", "isGroup": false, "parent": map[string]any{"id": "lbl-grp", "name": "idea-loop"}},
	}
	wantKeptIDs = append(wantKeptIDs, "lbl-biz-26", "lbl-biz-27", "lbl-biz-28", "lbl-review")

	var labelCursors []any
	var updateInput map[string]any
	client := issues.NewLinearClient(func(query string, vars map[string]any) ([]byte, error) {
		switch {
		case strings.Contains(query, "issueUpdate"):
			updateInput = vars["input"].(map[string]any)
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"issueUpdate": map[string]any{"success": true},
				},
			})
		case strings.Contains(query, "issue(id:") && strings.Contains(query, "$after"):
			labelCursors = append(labelCursors, vars["after"])
			switch vars["after"] {
			case "lbl-cur-1":
				return json.Marshal(map[string]any{
					"data": map[string]any{
						"issue": map[string]any{
							"labels": map[string]any{
								"nodes":    page2Nodes,
								"pageInfo": map[string]any{"hasNextPage": true, "endCursor": "lbl-cur-2"},
							},
						},
					},
				})
			case "lbl-cur-2":
				return json.Marshal(map[string]any{
					"data": map[string]any{
						"issue": map[string]any{
							"labels": map[string]any{
								"nodes":    page3Nodes,
								"pageInfo": map[string]any{"hasNextPage": false, "endCursor": "lbl-cur-3"},
							},
						},
					},
				})
			default:
				t.Fatalf("unexpected label cursor: %v", vars["after"])
				return nil, nil
			}
		case strings.Contains(query, "issue(id:"):
			if !strings.Contains(query, "pageInfo") {
				t.Errorf("issue query must request labels pageInfo")
			}
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"issue": map[string]any{
						"id":         "iss-900",
						"identifier": "FA-900",
						"number":     900,
						"title":      "Many labels issue",
						"state":      map[string]any{"id": "st-prog", "name": "In Progress", "type": "started"},
						"labels": map[string]any{
							"nodes":    page1Nodes,
							"pageInfo": map[string]any{"hasNextPage": true, "endCursor": "lbl-cur-1"},
						},
						"children":         map[string]any{"nodes": []map[string]any{}},
						"inverseRelations": map[string]any{"nodes": []map[string]any{}},
					},
				},
			})
		default:
			t.Fatalf("unexpected query: %s", query)
			return nil, nil
		}
	})

	iss, err := client.Issue("FA-900")
	if err != nil {
		t.Fatalf("Issue(FA-900) failed: %v", err)
	}
	if len(iss.Labels) != 29 {
		t.Fatalf("len(iss.Labels) = %d, want 29 across 3 pages", len(iss.Labels))
	}
	if !reflect.DeepEqual(labelCursors, []any{"lbl-cur-1", "lbl-cur-2"}) {
		t.Errorf("label pagination cursors = %v, want [lbl-cur-1 lbl-cur-2]", labelCursors)
	}

	if err := client.SetStage(sm, meta, iss, "in-review"); err != nil {
		t.Fatalf("SetStage(in-review) failed: %v", err)
	}
	if updateInput == nil {
		t.Fatal("expected issueUpdate call")
	}
	if updateInput["stateId"] != "st-prog" {
		t.Errorf("stateId = %v, want st-prog", updateInput["stateId"])
	}
	gotIDs, _ := updateInput["labelIds"].([]string)
	if !reflect.DeepEqual(gotIDs, wantKeptIDs) {
		t.Errorf("labelIds = %v (len %d), want %v (len %d)", gotIDs, len(gotIDs), wantKeptIDs, len(wantKeptIDs))
	}
}
