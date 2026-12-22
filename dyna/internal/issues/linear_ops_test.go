package issues_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

type fakeLinearServer struct {
	teamID   string
	teamKey  string
	teamName string
	states   []issues.LinearState
	labels   []issues.LinearLabel
	viewer   issues.LinearViewer
	issues   map[string]*fakeLinearIssue

	failUpdateOn  string
	failCommentOn string
	failDeleteOn  string

	triageEnabled bool
	autoClose     *bool
	otherTeams    []issues.LinearTeam

	updateCalls  []map[string]any
	commentCalls []map[string]any
	deleteCalls  []string
	queries      []string

	relations      []fakeLinearRelation
	nextRelation   int
	createCalls    []map[string]any
	relationCalls  []map[string]any // issueRelationCreate inputs, and {"delete": id} for issueRelationDelete
	failRelationOn string           // issueRelationCreate of this type fails
}

// fakeLinearRelation is From <Type> To, by identifier.
type fakeLinearRelation struct {
	ID, Type, From, To string
}

type fakeLinearIssue struct {
	ID          string
	Identifier  string
	Number      int
	Title       string
	Description string
	URL         string
	StateID     string
	LabelIDs    []string
	ParentKey   string
	BlockedBy   []string
	Assignee    *issues.LinearUser
	Priority    int
	CreatedAt   string
	UpdatedAt   string
	Comments    []fakeLinearComment
}

type fakeLinearComment struct {
	ID, Body, CreatedAt, ResolvedAt, ParentID string
	User                                      issues.LinearUser
}

func newFakeLinearServer() *fakeLinearServer {
	return &fakeLinearServer{
		teamID:   "team-fa",
		teamKey:  "FA",
		teamName: "Agent Platform",
		states: []issues.LinearState{
			{ID: "st-backlog", Name: "Backlog", Type: "backlog"},
			{ID: "st-todo", Name: "Todo", Type: "unstarted"},
			{ID: "st-inprog", Name: "In Progress", Type: "started"},
			{ID: "st-inrev", Name: "In Review", Type: "started"},
			{ID: "st-done", Name: "Done", Type: "completed"},
			{ID: "st-canceled", Name: "Canceled", Type: "canceled"},
			{ID: "st-dup", Name: "Duplicate", Type: "canceled"},
		},
		labels: []issues.LinearLabel{
			{ID: "grp-il", Name: "idea-loop", IsGroup: true},
			{ID: "lbl-triage", Name: "triage", ParentID: "grp-il", ParentName: "idea-loop"},
			{ID: "lbl-design", Name: "in-design", ParentID: "grp-il", ParentName: "idea-loop"},
			{ID: "lbl-coding", Name: "coding", ParentID: "grp-il", ParentName: "idea-loop"},
			{ID: "lbl-review", Name: "in-review", ParentID: "grp-il", ParentName: "idea-loop"},
			{ID: "lbl-hold", Name: "on-hold", ParentID: "grp-il", ParentName: "idea-loop"},
			{ID: "lbl-bug", Name: "Bug"},
		},
		viewer: issues.LinearViewer{
			LinearUser: issues.LinearUser{
				ID:          "u-me",
				Name:        "Harold",
				DisplayName: "harold",
				Email:       "harold@example.com",
			},
			OrganizationURLKey: "test-org",
			OrganizationName:   "Test Org",
		},
		issues: map[string]*fakeLinearIssue{},
	}
}

func (s *fakeLinearServer) stateByID(id string) issues.LinearState {
	for _, st := range s.states {
		if st.ID == id {
			return st
		}
	}
	return issues.LinearState{}
}

func (s *fakeLinearServer) stateByName(name string) issues.LinearState {
	for _, st := range s.states {
		if strings.EqualFold(st.Name, name) {
			return st
		}
	}
	return issues.LinearState{}
}

func (s *fakeLinearServer) labelByID(id string) (issues.LinearLabel, bool) {
	for _, l := range s.labels {
		if l.ID == id {
			return l, true
		}
	}
	return issues.LinearLabel{}, false
}

func (s *fakeLinearServer) labelByName(name string) (issues.LinearLabel, bool) {
	for _, l := range s.labels {
		if !l.IsGroup && strings.EqualFold(l.Name, name) {
			return l, true
		}
	}
	return issues.LinearLabel{}, false
}

func (s *fakeLinearServer) addIssue(key string, number int, title, stateName string, labelNames []string) *fakeLinearIssue {
	st := s.stateByName(stateName)
	var lids []string
	for _, ln := range labelNames {
		if l, ok := s.labelByName(ln); ok {
			lids = append(lids, l.ID)
		}
	}
	it := &fakeLinearIssue{
		ID:         "id-" + key,
		Identifier: key,
		Number:     number,
		Title:      title,
		URL:        "https://linear.app/test/issue/" + key,
		StateID:    st.ID,
		LabelIDs:   lids,
		CreatedAt:  "2026-12-01T00:00:00Z",
		UpdatedAt:  "2026-12-01T00:00:00Z",
	}
	s.issues[key] = it
	return it
}

func (s *fakeLinearServer) findIssue(idOrKey string) *fakeLinearIssue {
	if it, ok := s.issues[idOrKey]; ok {
		return it
	}
	for _, it := range s.issues {
		if it.ID == idOrKey || strings.EqualFold(it.Identifier, idOrKey) {
			return it
		}
	}
	return nil
}

func (s *fakeLinearServer) encodeIssue(it *fakeLinearIssue) map[string]any {
	st := s.stateByID(it.StateID)
	lblNodes := make([]map[string]any, 0, len(it.LabelIDs))
	for _, lid := range it.LabelIDs {
		if l, ok := s.labelByID(lid); ok {
			node := map[string]any{"id": l.ID, "name": l.Name, "isGroup": l.IsGroup}
			if l.ParentID != "" {
				node["parent"] = map[string]any{"id": l.ParentID, "name": l.ParentName}
			}
			lblNodes = append(lblNodes, node)
		}
	}
	var parent any
	if it.ParentKey != "" {
		pid := "id-" + it.ParentKey
		if p := s.findIssue(it.ParentKey); p != nil {
			pid = p.ID
		}
		parent = map[string]any{"id": pid, "identifier": it.ParentKey}
	}
	childNodes := []map[string]any{}
	for _, other := range s.issues {
		if strings.EqualFold(other.ParentKey, it.Identifier) {
			ost := s.stateByID(other.StateID)
			childNodes = append(childNodes, map[string]any{
				"id":         other.ID,
				"identifier": other.Identifier,
				"state":      map[string]any{"type": ost.Type},
			})
		}
	}
	relNodes := []map[string]any{}
	blockedBy := append([]string{}, it.BlockedBy...)
	for _, r := range s.relations {
		if r.Type == "blocks" && strings.EqualFold(r.To, it.Identifier) {
			blockedBy = append(blockedBy, r.From)
		}
	}
	for _, bkey := range blockedBy {
		b := s.findIssue(bkey)
		bType := "started"
		bid := "id-" + bkey
		if b != nil {
			bid = b.ID
			bType = s.stateByID(b.StateID).Type
		}
		relNodes = append(relNodes, map[string]any{
			"type": "blocks",
			"issue": map[string]any{
				"id":         bid,
				"identifier": bkey,
				"state":      map[string]any{"type": bType},
			},
		})
	}
	var assignee any
	if it.Assignee != nil {
		assignee = map[string]any{
			"id":          it.Assignee.ID,
			"name":        it.Assignee.Name,
			"displayName": it.Assignee.DisplayName,
			"email":       it.Assignee.Email,
		}
	}
	return map[string]any{
		"id":          it.ID,
		"identifier":  it.Identifier,
		"number":      it.Number,
		"title":       it.Title,
		"description": it.Description,
		"url":         it.URL,
		"priority":    it.Priority,
		"createdAt":   it.CreatedAt,
		"updatedAt":   it.UpdatedAt,
		"state":       map[string]any{"id": st.ID, "name": st.Name, "type": st.Type},
		"labels":      map[string]any{"nodes": lblNodes},
		"assignee":    assignee,
		"parent":      parent,
		"children":    map[string]any{"nodes": childNodes},
		"inverseRelations": map[string]any{
			"nodes": relNodes,
		},
	}
}

func (s *fakeLinearServer) sortedKeys() []string {
	keys := make([]string, 0, len(s.issues))
	for k := range s.issues {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// encodeBrief is an issue as a relation or a child node carries it.
func (s *fakeLinearServer) encodeBrief(it *fakeLinearIssue) map[string]any {
	if it == nil {
		return nil
	}
	st := s.stateByID(it.StateID)
	lbls := []map[string]any{}
	for _, lid := range it.LabelIDs {
		if l, ok := s.labelByID(lid); ok {
			lbls = append(lbls, map[string]any{"name": l.Name})
		}
	}
	return map[string]any{
		"id": it.ID, "identifier": it.Identifier, "title": it.Title, "priority": it.Priority,
		"state": map[string]any{"name": st.Name, "type": st.Type}, "labels": map[string]any{"nodes": lbls},
	}
}

func (s *fakeLinearServer) gql() issues.LinearGraphQL {
	return func(query string, vars map[string]any) ([]byte, error) {
		s.queries = append(s.queries, query)
		switch {
		case strings.Contains(query, "teams("):
			key, _ := vars["key"].(string)
			nodes := []map[string]any{}
			if strings.EqualFold(key, s.teamKey) {
				lblNodes := make([]map[string]any, 0, len(s.labels))
				for _, l := range s.labels {
					node := map[string]any{"id": l.ID, "name": l.Name, "isGroup": l.IsGroup}
					if l.ParentID != "" {
						node["parent"] = map[string]any{"id": l.ParentID, "name": l.ParentName}
					}
					lblNodes = append(lblNodes, node)
				}
				nodes = append(nodes, map[string]any{
					"id":                    s.teamID,
					"key":                   s.teamKey,
					"name":                  s.teamName,
					"triageEnabled":         s.triageEnabled,
					"autoCloseParentIssues": s.autoClose,
					"states":                map[string]any{"nodes": s.states},
					"labels":                map[string]any{"nodes": lblNodes},
				})
			}
			if key == "" {
				nodes = append(nodes, map[string]any{"key": s.teamKey, "name": s.teamName})
				for _, t := range s.otherTeams {
					nodes = append(nodes, map[string]any{"key": t.Key, "name": t.Name})
				}
			}
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"teams":       map[string]any{"nodes": nodes},
					"issueLabels": map[string]any{"nodes": []any{}},
				},
			})

		case strings.Contains(query, "viewer {"):
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"viewer": map[string]any{
						"id":          s.viewer.ID,
						"name":        s.viewer.Name,
						"displayName": s.viewer.DisplayName,
						"email":       s.viewer.Email,
						"organization": map[string]any{
							"urlKey": s.viewer.OrganizationURLKey,
							"name":   s.viewer.OrganizationName,
						},
					},
				},
			})

		case strings.Contains(query, "comments("):
			id, _ := vars["id"].(string)
			it := s.findIssue(id)
			if it == nil {
				return json.Marshal(map[string]any{"data": map[string]any{"issue": nil}})
			}
			nodes := []map[string]any{}
			for _, c := range it.Comments {
				var resolved any
				if c.ResolvedAt != "" {
					resolved = c.ResolvedAt
				}
				var parent any
				if c.ParentID != "" {
					parent = map[string]any{"id": c.ParentID}
				}
				nodes = append(nodes, map[string]any{
					"id": c.ID, "body": c.Body, "url": "https://linear.app/test/comment/" + c.ID, "createdAt": c.CreatedAt, "resolvedAt": resolved, "parent": parent,
					"user": map[string]any{"id": c.User.ID, "name": c.User.Name, "displayName": c.User.DisplayName, "email": c.User.Email},
				})
			}
			return json.Marshal(map[string]any{"data": map[string]any{"issue": map[string]any{"comments": map[string]any{
				"nodes": nodes, "pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""},
			}}}})

		case strings.Contains(query, "children(first: 100)"):
			id, _ := vars["id"].(string)
			it := s.findIssue(id)
			if it == nil {
				return json.Marshal(map[string]any{"data": map[string]any{"issue": nil}})
			}
			nodes := []map[string]any{}
			for _, key := range s.sortedKeys() {
				if other := s.issues[key]; strings.EqualFold(other.ParentKey, it.Identifier) {
					nodes = append(nodes, s.encodeBrief(other))
				}
			}
			return json.Marshal(map[string]any{"data": map[string]any{"issue": map[string]any{"children": map[string]any{"nodes": nodes}}}})

		case strings.Contains(query, "relatedIssue {"):
			id, _ := vars["id"].(string)
			it := s.findIssue(id)
			if it == nil {
				return json.Marshal(map[string]any{"data": map[string]any{"issue": nil}})
			}
			out, in := []map[string]any{}, []map[string]any{}
			for _, r := range s.relations {
				if strings.EqualFold(r.From, it.Identifier) {
					out = append(out, map[string]any{"id": r.ID, "type": r.Type, "relatedIssue": s.encodeBrief(s.findIssue(r.To))})
				}
				if strings.EqualFold(r.To, it.Identifier) {
					in = append(in, map[string]any{"id": r.ID, "type": r.Type, "issue": s.encodeBrief(s.findIssue(r.From))})
				}
			}
			return json.Marshal(map[string]any{"data": map[string]any{"issue": map[string]any{
				"id": it.ID, "identifier": it.Identifier, "title": it.Title,
				"relations": map[string]any{"nodes": out}, "inverseRelations": map[string]any{"nodes": in},
			}}})

		case strings.Contains(query, "issueCreate("):
			input, _ := vars["input"].(map[string]any)
			s.createCalls = append(s.createCalls, input)
			n := 100 + len(s.createCalls)
			key := fmt.Sprintf("%s-%d", s.teamKey, n)
			title, _ := input["title"].(string)
			it := s.addIssue(key, n, title, "", nil)
			it.Description, _ = input["description"].(string)
			it.StateID, _ = input["stateId"].(string)
			if ids, ok := input["labelIds"].([]string); ok {
				it.LabelIDs = append([]string{}, ids...)
			}
			if p, ok := input["priority"].(int); ok {
				it.Priority = p
			}
			return json.Marshal(map[string]any{"data": map[string]any{"issueCreate": map[string]any{
				"success": true, "issue": map[string]any{"id": it.ID, "identifier": it.Identifier, "url": it.URL},
			}}})

		case strings.Contains(query, "issueRelationCreate("):
			input, _ := vars["input"].(map[string]any)
			s.relationCalls = append(s.relationCalls, input)
			typ, _ := input["type"].(string)
			if s.failRelationOn != "" && s.failRelationOn == typ {
				return []byte(`{"errors":[{"message":"injected issueRelationCreate failure"}]}`), nil
			}
			from, _ := input["issueId"].(string)
			to, _ := input["relatedIssueId"].(string)
			a, b := s.findIssue(from), s.findIssue(to)
			if a == nil || b == nil {
				return nil, fmt.Errorf("relation between unknown issues %s %s", from, to)
			}
			s.nextRelation++
			s.relations = append(s.relations, fakeLinearRelation{ID: fmt.Sprintf("rel-%d", s.nextRelation), Type: typ, From: a.Identifier, To: b.Identifier})
			return json.Marshal(map[string]any{"data": map[string]any{"issueRelationCreate": map[string]any{"success": true}}})

		case strings.Contains(query, "issueRelationDelete("):
			id, _ := vars["id"].(string)
			s.relationCalls = append(s.relationCalls, map[string]any{"delete": id})
			before := len(s.relations)
			s.relations = slices.DeleteFunc(s.relations, func(r fakeLinearRelation) bool { return r.ID == id })
			return json.Marshal(map[string]any{"data": map[string]any{"issueRelationDelete": map[string]any{"success": len(s.relations) < before}}})

		case strings.Contains(query, "issue(id:"):
			id, _ := vars["id"].(string)
			it := s.findIssue(id)
			if it == nil {
				return json.Marshal(map[string]any{"data": map[string]any{"issue": nil}})
			}
			return json.Marshal(map[string]any{"data": map[string]any{"issue": s.encodeIssue(it)}})

		case strings.Contains(query, "issues("):
			nodes := []map[string]any{}
			for _, it := range s.issues {
				st := s.stateByID(it.StateID)
				if st.Type == "completed" || st.Type == "canceled" {
					continue
				}
				nodes = append(nodes, s.encodeIssue(it))
			}
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"issues": map[string]any{
						"nodes":    nodes,
						"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""},
					},
				},
			})

		case strings.Contains(query, "issueUpdate("):
			id, _ := vars["id"].(string)
			input, _ := vars["input"].(map[string]any)
			s.updateCalls = append(s.updateCalls, map[string]any{"id": id, "input": input})
			it := s.findIssue(id)
			if it == nil {
				return nil, fmt.Errorf("issue %s not found", id)
			}
			if s.failUpdateOn != "" && (s.failUpdateOn == it.Identifier || s.failUpdateOn == it.ID) {
				return []byte(`{"errors":[{"message":"injected issueUpdate failure"}]}`), nil
			}
			if sid, ok := input["stateId"].(string); ok && sid != "" {
				it.StateID = sid
			}
			if p, ok := input["priority"].(int); ok {
				it.Priority = p
			}
			if pid, ok := input["parentId"]; ok {
				it.ParentKey = ""
				if id, _ := pid.(string); id != "" {
					p := s.findIssue(id)
					if p == nil {
						return nil, fmt.Errorf("parent %s not found", id)
					}
					it.ParentKey = p.Identifier
				}
			}
			if add, ok := input["addedLabelIds"].([]string); ok {
				for _, id := range add {
					if !slices.Contains(it.LabelIDs, id) {
						it.LabelIDs = append(it.LabelIDs, id)
					}
				}
			}
			if rm, ok := input["removedLabelIds"].([]string); ok {
				it.LabelIDs = slices.DeleteFunc(it.LabelIDs, func(id string) bool { return slices.Contains(rm, id) })
			}
			if rawIDs, ok := input["labelIds"].([]string); ok {
				it.LabelIDs = append([]string{}, rawIDs...)
			} else if rawAny, ok := input["labelIds"].([]any); ok {
				ids := make([]string, 0, len(rawAny))
				for _, x := range rawAny {
					if str, ok := x.(string); ok {
						ids = append(ids, str)
					}
				}
				it.LabelIDs = ids
			}
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"issueUpdate": map[string]any{
						"success": true,
						"issue":   s.encodeIssue(it),
					},
				},
			})

		case strings.Contains(query, "commentCreate("):
			input, _ := vars["input"].(map[string]any)
			s.commentCalls = append(s.commentCalls, input)
			issueID, _ := input["issueId"].(string)
			body, _ := input["body"].(string)
			it := s.findIssue(issueID)
			if s.failCommentOn != "" && (s.failCommentOn == issueID || (it != nil && s.failCommentOn == it.Identifier)) {
				return []byte(`{"errors":[{"message":"injected commentCreate failure"}]}`), nil
			}
			newID := fmt.Sprintf("cmt-%d", len(s.commentCalls))
			if it != nil {
				it.Comments = append(it.Comments, fakeLinearComment{
					ID:        newID,
					Body:      body,
					CreatedAt: fmt.Sprintf("2026-01-01T00:%02d:00Z", len(it.Comments)+1),
					User:      issues.LinearUser{ID: s.viewer.ID, Name: s.viewer.Name, DisplayName: s.viewer.DisplayName, Email: s.viewer.Email},
				})
			}
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"commentCreate": map[string]any{
						"success": true,
						"comment": map[string]any{
							"id":  newID,
							"url": "https://linear.app/test/comment/" + newID,
						},
					},
				},
			})

		case strings.Contains(query, "commentDelete("):
			id, _ := vars["id"].(string)
			s.deleteCalls = append(s.deleteCalls, id)
			if s.failDeleteOn != "" && s.failDeleteOn == id {
				return []byte(`{"errors":[{"message":"injected commentDelete failure"}]}`), nil
			}
			for _, it := range s.issues {
				for idx := range it.Comments {
					if it.Comments[idx].ID == id {
						it.Comments = append(it.Comments[:idx], it.Comments[idx+1:]...)
						return json.Marshal(map[string]any{
							"data": map[string]any{
								"commentDelete": map[string]any{"success": true},
							},
						})
					}
				}
			}
			return []byte(`{"errors":[{"message":"Entity not found: Comment"}]}`), nil

		default:
			return nil, fmt.Errorf("unexpected GraphQL query: %s", query)
		}
	}
}

func runLinear(p project, f *fake, git func([]string) (string, error), srv *fakeLinearServer, argv ...string) result {
	return runIO(p, func(io *app.IO) {
		if f != nil {
			io.GH = func(string) issues.GH { return f.gh }
		}
		if git != nil {
			io.Git = func(string) issues.GH { return git }
		}
		if srv != nil {
			io.LinearGraphQL = srv.gql()
		}
	}, append([]string{"issues"}, argv...)...)
}

func TestLinearStillRefusesOnlyTheCommandsLinearHasNoWayFor(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	body := fileWith(t, goodBody)
	refusedCmds := map[string][]string{
		"migrate": {"migrate", p.docs},
	}
	for cmd, argv := range refusedCmds {
		r := cli(p, nil, nil, append([]string{"issues"}, argv...)...)
		refused(t, r, `Linear`)
		mustMatch(t, `references/linear\.md`, r.err)
		if !strings.Contains(r.err, "「"+cmd+"」") {
			t.Errorf("%s: want refusal naming %q, got %s", cmd, cmd, r.err)
		}
		if strings.Contains(r.err, "MCP") {
			t.Errorf("%s: refusal still sends the session to the Linear connector: %s", cmd, r.err)
		}
	}
	// on Linear, the field commands go through the provider (here: the fake server) and exit 0
	srv := newFakeLinearServer()
	srv.addIssue("FA-1", 1, "一个 issue", "Backlog", nil)
	for _, argv := range [][]string{
		{"priority", p.docs, "P0", "FA-1"},
		{"note", p.docs, "FA-1", body},
		{"read", p.docs, "FA-1"},
		{"backlog", p.docs},
		{"labels", p.docs},
		{"sub", "list", p.docs, "FA-1"},
		{"block", "list", p.docs, "FA-1"},
		{"related", "list", p.docs, "FA-1"},
	} {
		r := runLinear(p, nil, nil, srv, argv...)
		eq(t, r.code, 0, argv[0], r.err)
	}
	f := newFake()
	r := run(p, f, "new", p.docs, "跨仓库问题", body, "--repo=plugin/repo")
	eq(t, r.code, 0, r.err)
}

func TestLinearShow(t *testing.T) {
	p := docsWith(t, map[string]string{"retry": specText(sp{Issues: "[FA-714]"})}, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-714", 714, "支持阶段读写", "In Progress", []string{"coding", "Bug"})
	srv.addIssue("FA-715", 715, "QA 中", "In Review", []string{"in-review"})
	srv.addIssue("FA-716", 716, "已合并", "Done", []string{"in-review"})
	srv.addIssue("FA-717", 717, "手改乱了", "Todo", []string{"in-review", "Bug"})
	srv.addIssue("FA-718", 718, "缺标签", "In Progress", nil)

	f := newFake()
	f.prs["o/r"] = []*fPR{
		linearPR(1, "[FA-714] draft pr", "", "OPEN", true),
		linearPR(2, "feat", "Linear: FA-714", "MERGED", false),
	}
	git := func([]string) (string, error) { return "main\nissue/FA-714-retry\n", nil }

	r := runLinear(p, f, git, srv, "show", p.docs, "FA-714")
	eq(t, r.code, 0, r.err)
	var got map[string]any
	must(t, json.Unmarshal([]byte(r.out), &got))
	eq(t, got["number"], "FA-714")
	eq(t, got["title"], "支持阶段读写")
	eq(t, got["state"], "in-progress")
	eq(t, got["open"], true)
	eq(t, got["spec"], "retry")
	eq(t, got["branch"], "issue/FA-714-retry")
	if _, has := got["actualState"]; has {
		t.Fatalf("matched show should not emit actualState: %s", r.out)
	}
	if _, has := got["actualLabels"]; has {
		t.Fatalf("matched show should not emit actualLabels: %s", r.out)
	}
	prs, _ := got["prs"].([]any)
	eq(t, len(prs), 2)

	r = runLinear(p, f, git, srv, "show", p.docs, "FA-715")
	eq(t, r.code, 0, r.err)
	got = nil
	must(t, json.Unmarshal([]byte(r.out), &got))
	eq(t, got["state"], "in-review")
	eq(t, got["open"], true)

	r = runLinear(p, f, git, srv, "show", p.docs, "FA-716")
	eq(t, r.code, 0, r.err)
	got = nil
	must(t, json.Unmarshal([]byte(r.out), &got))
	eq(t, got["state"], "done")
	eq(t, got["open"], false)

	r = runLinear(p, f, git, srv, "show", p.docs, "FA-717")
	eq(t, r.code, 0, r.err)
	got = nil
	must(t, json.Unmarshal([]byte(r.out), &got))
	eq(t, got["state"], issues.StageMismatch)
	eq(t, got["actualState"], "Todo")
	eq(t, got["open"], true)
	rawLabels, ok := got["actualLabels"].([]any)
	if !ok || len(rawLabels) != 2 {
		t.Fatalf("want actualLabels with 2 entries, got %#v (%s)", got["actualLabels"], r.out)
	}

	r = runLinear(p, f, git, srv, "show", p.docs, "FA-718")
	eq(t, r.code, 0, r.err)
	got = nil
	must(t, json.Unmarshal([]byte(r.out), &got))
	eq(t, got["state"], issues.StageMismatch)
	eq(t, got["actualState"], "In Progress")
	rawLabels, ok = got["actualLabels"].([]any)
	if !ok || len(rawLabels) != 0 {
		t.Fatalf("want empty actualLabels array, got %#v (%s)", got["actualLabels"], r.out)
	}
}

func TestLinearCheck(t *testing.T) {
	p := docsWith(t, map[string]string{
		"parent-spec": specText(sp{Issues: "[FA-10]"}),
	}, str(linearStageTracker), "")

	srv := newFakeLinearServer()
	srv.addIssue("FA-714", 714, "普通任务", "In Progress", []string{"coding"})
	srv.addIssue("FA-10", 10, "父任务", "Backlog", []string{"triage"})
	child := srv.addIssue("FA-11", 11, "子任务", "Todo", nil)
	child.ParentKey = "FA-10"
	srv.addIssue("FA-717", 717, "乱了", "Todo", []string{"in-review"})

	f := newFake()

	r := runLinear(p, f, nil, srv, "check", p.docs, "in-review", "FA-714")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-714: in-progress → in-review 可以翻"})

	r = runLinear(p, f, nil, srv, "check", p.docs, "todo", "FA-714")
	refused(t, r, `能翻成`)

	r = runLinear(p, f, nil, srv, "check", p.docs, "in-design", "FA-10")
	refused(t, r, `父 issue`)

	r = runLinear(p, f, nil, srv, "check", p.docs, "in-progress", "FA-10")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-10: triage → in-progress 可以翻"})

	r = runLinear(p, f, nil, srv, "check", p.docs, "in-review", "FA-714", "--from=todo")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `提示.*--from`, r.out)
	mustMatch(t, `FA-714: in-progress → in-review 可以翻`, r.out)

	r = runLinear(p, f, nil, srv, "check", p.docs, "in-review", "FA-714", "--parent")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `提示.*--parent`, r.out)
	mustMatch(t, `FA-714: in-progress → in-review 可以翻`, r.out)

	r = runLinear(p, f, nil, srv, "check", p.docs, "in-review", "FA-714", "--from=in-progress")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-714: in-progress → in-review 可以翻"})

	r = runLinear(p, f, nil, srv, "check", p.docs, "in-progress", "FA-717")
	refused(t, r, `mismatch`)
	mustMatch(t, `--repair`, r.err)
}

func TestLinearSetAndRepair(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-714", 714, "写阶段", "In Progress", []string{"coding", "Bug"})
	srv.addIssue("FA-1", 1, "任务1", "In Progress", []string{"coding"})
	srv.addIssue("FA-2", 2, "任务2", "Todo", nil)
	srv.addIssue("FA-717", 717, "乱了", "Todo", []string{"in-review"})

	f := newFake()

	r := runLinear(p, f, nil, srv, "set", p.docs, "in-review", "FA-714")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 1)
	eq(t, r.lines(), []string{"FA-714: in-progress → in-review"})
	rShow := runLinear(p, f, nil, srv, "show", p.docs, "FA-714")
	eq(t, rShow.code, 0, rShow.err)
	mustMatch(t, `"state":\s*"in-review"`, rShow.out)
	it714 := srv.findIssue("FA-714")
	eq(t, len(it714.LabelIDs), 2)
	hasBug, hasReview := false, false
	for _, lid := range it714.LabelIDs {
		if lid == "lbl-bug" {
			hasBug = true
		}
		if lid == "lbl-review" {
			hasReview = true
		}
	}
	if !hasBug || !hasReview {
		t.Fatalf("expected Bug + in-review on FA-714, got labelIDs=%v", it714.LabelIDs)
	}

	srv.updateCalls = nil
	r = runLinear(p, f, nil, srv, "set", p.docs, "in-review", "FA-1", "FA-2")
	refused(t, r, `FA-2`)
	eq(t, len(srv.updateCalls), 0)

	srv.failUpdateOn = "FA-1"
	r = runLinear(p, f, nil, srv, "set", p.docs, "in-review", "FA-1")
	refused(t, r, `FA-1`)
	eq(t, srv.findIssue("FA-1").StateID, "st-inprog")
	eq(t, srv.findIssue("FA-1").LabelIDs, []string{"lbl-coding"})
	srv.failUpdateOn = ""

	srv.failCommentOn = "FA-1"
	r = runLinear(p, f, nil, srv, "set", p.docs, "backlog", "FA-1", "--comment=暂停在第一步")
	refused(t, r, `状态已翻好，评论没发出`)
	eq(t, srv.findIssue("FA-1").StateID, "st-backlog")
	eq(t, len(srv.findIssue("FA-1").LabelIDs), 0)
	srv.failCommentOn = ""

	srv.updateCalls = nil
	srv.commentCalls = nil
	r = runLinear(p, f, nil, srv, "set", p.docs, "in-progress", "FA-717")
	refused(t, r, `mismatch`)
	mustMatch(t, `--repair`, r.err)
	eq(t, len(srv.updateCalls), 0)

	r = runLinear(p, f, nil, srv, "set", p.docs, "in-progress", "FA-717", "--repair")
	refused(t, r, `--comment`)
	eq(t, len(srv.updateCalls), 0)

	r = runLinear(p, f, nil, srv, "set", p.docs, "in-progress", "FA-717", "--repair", "--comment=修复手工改乱的状态")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 1)
	eq(t, len(srv.commentCalls), 1)
	eq(t, srv.commentCalls[0]["body"], "修复手工改乱的状态")
	eq(t, srv.findIssue("FA-717").StateID, "st-inprog")
	eq(t, srv.findIssue("FA-717").LabelIDs, []string{"lbl-coding"})
}

func TestGitHubSetRepair(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f := newFake(
		open(1, "status:broken", "type:bug"),
		open(2, "status:todo"),
	)

	r := run(p, f, "set", p.docs, "in-progress", "1")
	refused(t, r, `不在状态机里`)

	r = run(p, f, "set", p.docs, "in-progress", "1", "--repair")
	refused(t, r, `--comment`)

	r = run(p, f, "set", p.docs, "in-progress", "1", "--repair", "--comment=修复异常标签")
	eq(t, r.code, 0, r.err)
	eq(t, f.issues[1].Labels, []string{"type:bug", "status:in-progress"})

	r = run(p, f, "set", p.docs, "in-review", "2", "--repair", "--comment=直接对齐")
	eq(t, r.code, 0, r.err)
	eq(t, f.issues[2].Labels, []string{"status:in-review"})
}

func TestLinearList(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()

	srv.addIssue("FA-10", 10, "父任务", "In Progress", []string{"coding"})
	srv.addIssue("FA-50", 50, "挡路中", "In Progress", []string{"coding"})
	srv.addIssue("FA-51", 51, "已关挡路", "Done", nil)

	i1 := srv.addIssue("FA-20", 20, "顶级正常", "Todo", nil)
	i1.Assignee = &issues.LinearUser{ID: "u-me", Name: "Harold", DisplayName: "harold"}

	i2 := srv.addIssue("FA-21", 21, "被挡顶级", "Todo", nil)
	i2.BlockedBy = []string{"FA-50"}

	i3 := srv.addIssue("FA-22", 22, "子任务正常", "Todo", nil)
	i3.ParentKey = "FA-10"
	i3.BlockedBy = []string{"FA-51"}

	i4 := srv.addIssue("FA-23", 23, "子任务被挡", "Todo", nil)
	i4.ParentKey = "FA-10"
	i4.BlockedBy = []string{"FA-50"}

	srv.addIssue("FA-30", 30, "设计中", "Backlog", []string{"in-design"})

	r := runLinear(p, nil, nil, srv, "list", p.docs, "--state", "todo")
	eq(t, r.code, 0, r.err)
	var rows []issues.LinearListedIssue
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 4)
	eq(t, rows[0].Number, "FA-20")
	eq(t, rows[0].Assignees, []string{"harold"})
	eq(t, rows[0].BlockedBy, 0)
	eq(t, rows[1].Number, "FA-21")
	eq(t, rows[1].BlockedBy, 1)
	eq(t, rows[2].Number, "FA-22")
	eq(t, *rows[2].Parent, "FA-10")
	eq(t, rows[2].BlockedBy, 0)
	eq(t, rows[3].Number, "FA-23")
	eq(t, rows[3].BlockedBy, 1)

	r = runLinear(p, nil, nil, srv, "list", p.docs, "--state", "todo", "--unblocked")
	eq(t, r.code, 0, r.err)
	rows = nil
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 2)
	eq(t, rows[0].Number, "FA-20")
	eq(t, rows[1].Number, "FA-22")

	r = runLinear(p, nil, nil, srv, "list", p.docs, "--state", "todo", "--top-level")
	eq(t, r.code, 0, r.err)
	rows = nil
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 2)
	eq(t, rows[0].Number, "FA-20")
	eq(t, rows[1].Number, "FA-21")

	r = runLinear(p, nil, nil, srv, "list", p.docs, "--state", "todo", "--parent", "FA-10")
	eq(t, r.code, 0, r.err)
	rows = nil
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 2)
	eq(t, rows[0].Number, "FA-22")
	eq(t, rows[1].Number, "FA-23")
}

func TestLinearCandidatesAndQueues(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")

	r := runLinear(p, nil, nil, nil, "queues", p.docs)
	eq(t, r.code, 0, r.err)
	mustMatch(t, `"states": \[\s*"triage",\s*"in-design",\s*"in-progress",\s*"in-review"\s*\]`, r.out)

	srv := newFakeLinearServer()
	me := &issues.LinearUser{ID: "u-me", Name: "Harold", DisplayName: "harold", Email: "harold@example.com"}
	other := &issues.LinearUser{ID: "u-other", Name: "Alice", DisplayName: "alice", Email: "alice@example.com"}

	srv.addIssue("FA-99", 99, "挡路", "In Progress", []string{"coding"})
	srv.addIssue("FA-100", 100, "进行中父", "In Progress", []string{"coding"})
	srv.addIssue("FA-101", 101, "评估中父", "Backlog", []string{"triage"})
	srv.addIssue("FA-102", 102, "待办父", "Todo", nil)
	c102 := srv.addIssue("FA-103", 103, "待办父的子", "Todo", nil)
	c102.ParentKey = "FA-102"

	m1 := srv.addIssue("FA-201", 201, "我的较新P1", "Todo", nil)
	m1.Assignee = me
	m1.Priority = 2
	m1.UpdatedAt = "2026-12-10T10:00:00Z"

	m2 := srv.addIssue("FA-202", 202, "我的较早P1", "Todo", nil)
	m2.Assignee = me
	m2.Priority = 2
	m2.UpdatedAt = "2026-12-08T10:00:00Z"

	m3 := srv.addIssue("FA-203", 203, "我的P0", "Todo", nil)
	m3.Assignee = me
	m3.Priority = 1
	m3.UpdatedAt = "2026-12-12T10:00:00Z"

	mBlocked := srv.addIssue("FA-204", 204, "我的被挡", "Todo", nil)
	mBlocked.Assignee = me
	mBlocked.Priority = 1
	mBlocked.BlockedBy = []string{"FA-99"}

	subOK := srv.addIssue("FA-205", 205, "进行中父的子", "Todo", nil)
	subOK.Assignee = me
	subOK.Priority = 3
	subOK.ParentKey = "FA-100"
	subOK.UpdatedAt = "2026-12-09T00:00:00Z"

	subHeld := srv.addIssue("FA-206", 206, "评估中父的子", "Todo", nil)
	subHeld.Assignee = me
	subHeld.Priority = 1
	subHeld.ParentKey = "FA-101"

	o1 := srv.addIssue("FA-207", 207, "别人的", "Todo", nil)
	o1.Assignee = other
	o1.Priority = 1

	u1 := srv.addIssue("FA-208", 208, "未指派P0", "Todo", nil)
	u1.Priority = 1

	f := newFake()
	r = runLinear(p, f, nil, srv, "candidates", p.docs, "--state", "todo")
	eq(t, r.code, 0, r.err)
	var cands []issues.LinearCandidate
	must(t, json.Unmarshal([]byte(r.out), &cands))
	eq(t, len(cands), 5)
	eq(t, cands[0].Number, "FA-203")
	eq(t, *cands[0].Priority, "P0")
	eq(t, *cands[0].Assignee, "me")
	eq(t, cands[1].Number, "FA-202")
	eq(t, cands[2].Number, "FA-201")
	eq(t, cands[3].Number, "FA-205")
	eq(t, cands[4].Number, "FA-208")
	eq(t, cands[4].Assignee, (*string)(nil))

	srvTriage := newFakeLinearServer()
	t1 := srvTriage.addIssue("FA-301", 301, "未指派P1较新", "Backlog", []string{"triage"})
	t1.Priority = 2
	t1.UpdatedAt = "2026-12-11T00:00:00Z"

	t2 := srvTriage.addIssue("FA-302", 302, "未指派P1较早", "Backlog", []string{"triage"})
	t2.Priority = 2
	t2.UpdatedAt = "2026-12-09T00:00:00Z"

	t3 := srvTriage.addIssue("FA-303", 303, "未指派P2兜底", "Backlog", []string{"triage"})
	t3.Priority = 3

	t4 := srvTriage.addIssue("FA-304", 304, "未指派无优先级忽略", "Backlog", []string{"triage"})
	t4.Priority = 0

	tParent := srvTriage.addIssue("FA-305", 305, "父任务P0", "Backlog", []string{"triage"})
	tParent.Priority = 1
	tParent.UpdatedAt = "2026-12-12T00:00:00Z"
	tChild := srvTriage.addIssue("FA-306", 306, "子任务", "Backlog", []string{"triage"})
	tChild.Priority = 1
	tChild.ParentKey = "FA-305"

	r = runLinear(p, f, nil, srvTriage, "candidates", p.docs, "--state", "triage")
	eq(t, r.code, 0, r.err)
	cands = nil
	must(t, json.Unmarshal([]byte(r.out), &cands))
	eq(t, len(cands), 4)
	eq(t, cands[0].Number, "FA-305")
	eq(t, cands[1].Number, "FA-302")
	eq(t, cands[2].Number, "FA-301")
	eq(t, cands[3].Number, "FA-303")
	if cands[0].Assignee != nil {
		t.Fatalf("unassigned candidate should have nil assignee, got %v", *cands[0].Assignee)
	}
}

func TestLinearReconcile(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()

	srv.addIssue("FA-10", 10, "子全关父", "In Progress", []string{"coding"})
	c11 := srv.addIssue("FA-11", 11, "子1", "Done", nil)
	c11.ParentKey = "FA-10"
	c12 := srv.addIssue("FA-12", 12, "子2", "Canceled", nil)
	c12.ParentKey = "FA-10"

	srv.addIssue("FA-20", 20, "子未关父", "In Progress", []string{"coding"})
	c21 := srv.addIssue("FA-21", 21, "未关子", "Todo", nil)
	c21.ParentKey = "FA-20"

	srv.addIssue("FA-30", 30, "普通任务", "In Progress", []string{"coding"})

	srv.addIssue("FA-40", 40, "非法阶段父", "Todo", nil)
	c41 := srv.addIssue("FA-41", 41, "子", "Todo", nil)
	c41.ParentKey = "FA-40"

	srv.addIssue("FA-50", 50, "失配任务", "Todo", []string{"in-review"})

	f := newFake()
	f.prs["o/r"] = []*fPR{linearPR(1, "[FA-30] merged", "", "MERGED", false)}

	r := runLinear(p, f, nil, srv, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	eq(t, len(writes(f.calls)), 0)
	for _, call := range f.raw {
		if len(call) > 0 && call[0] == "pr" && strings.Contains(strings.Join(call, " "), "FA-30") {
			t.Fatalf("linear reconcile must not inspect PRs of standalone issues directly, got %v", call)
		}
	}
	eq(t, len(srv.updateCalls), 1)
	eq(t, len(srv.commentCalls), 0)
	eq(t, srv.findIssue("FA-10").StateID, "st-done")
	eq(t, srv.findIssue("FA-20").StateID, "st-inprog")
	eq(t, srv.findIssue("FA-30").StateID, "st-inprog")

	mustMatch(t, `FA-10: in-progress → done（子 issue 全关了）`, r.out)
	mustMatch(t, `问题：FA-40 是父 issue，却在 todo`, r.out)
	mustMatch(t, `问题：FA-50 .*mismatch.*--repair`, r.out)
}

func TestLinearSetDoneWithMergedPRPostsNoCommentAndWithoutPRRequiresComment(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-60", 60, "带合并 PR", "In Review", []string{"in-review"})
	srv.addIssue("FA-61", 61, "无 PR", "In Review", []string{"in-review"})

	f := newFake()
	f.prs["o/r"] = []*fPR{linearPR(10, "[FA-60] merged", "", "MERGED", false)}

	r := runLinear(p, f, nil, srv, "set", p.docs, "done", "FA-60")
	eq(t, r.code, 0, r.err)
	eq(t, srv.findIssue("FA-60").StateID, "st-done")
	eq(t, len(srv.commentCalls), 0)

	refused(t, runLinear(p, f, nil, srv, "set", p.docs, "done", "FA-61"), `--comment`)
	r = runLinear(p, f, nil, srv, "set", p.docs, "done", "FA-61", "--comment=线上核对无残留")
	eq(t, r.code, 0, r.err)
	eq(t, srv.findIssue("FA-61").StateID, "st-done")
	eq(t, len(srv.commentCalls), 1)
	eq(t, srv.commentCalls[0]["body"], "线上核对无残留")
}
