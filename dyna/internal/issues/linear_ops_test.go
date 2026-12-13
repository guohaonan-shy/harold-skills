package issues_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

// fakeLinearServer is an in-memory mock of Linear's GraphQL API for CLI-level seam tests.
type fakeLinearServer struct {
	teamID   string
	teamKey  string
	teamName string
	states   []issues.LinearState
	labels   []issues.LinearLabel
	viewer   issues.LinearViewer
	issues   map[string]*fakeLinearIssue // keyed by identifier (e.g. "FA-1")

	failUpdateOn  string // identifier on which issueUpdate returns error
	failCommentOn string // issue ID or identifier on which commentCreate returns error

	updateCalls  []map[string]any
	commentCalls []map[string]any
	queries      []string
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
	BlockedBy   []string // identifiers
	Assignee    *issues.LinearUser
	Priority    int
	CreatedAt   string
	UpdatedAt   string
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
	for _, bkey := range it.BlockedBy {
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

func (s *fakeLinearServer) gql() issues.LinearGraphQL {
	return func(query string, vars map[string]any) ([]byte, error) {
		s.queries = append(s.queries, query)
		switch {
		case strings.Contains(query, "teams(filter:"):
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
					"id":     s.teamID,
					"key":    s.teamKey,
					"name":   s.teamName,
					"states": map[string]any{"nodes": s.states},
					"labels": map[string]any{"nodes": lblNodes},
				})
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
			it := s.findIssue(issueID)
			if s.failCommentOn != "" && (s.failCommentOn == issueID || (it != nil && s.failCommentOn == it.Identifier)) {
				return []byte(`{"errors":[{"message":"injected commentCreate failure"}]}`), nil
			}
			return json.Marshal(map[string]any{
				"data": map[string]any{
					"commentCreate": map[string]any{
						"success": true,
						"comment": map[string]any{
							"id":  "cmt-1",
							"url": "https://linear.app/test/comment/cmt-1",
						},
					},
				},
			})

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

func TestLinearStillRefusesNonStageWriteCommands(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	body := fileWith(t, goodBody)
	refusedCmds := map[string][]string{
		"new":      {"new", p.docs, "标题", body},
		"priority": {"priority", p.docs, "P0", "1"},
		"kind":     {"kind", p.docs, "1", "bug"},
		"type":     {"type", p.docs, "1", "seo"},
		"note":     {"note", p.docs, "1", body},
		"sub":      {"sub", "list", p.docs, "1"},
		"block":    {"block", "list", p.docs, "1"},
		"backlog":  {"backlog", p.docs},
		"labels":   {"labels", p.docs},
		"migrate":  {"migrate", p.docs},
	}
	for cmd, argv := range refusedCmds {
		r := cli(p, nil, nil, append([]string{"issues"}, argv...)...)
		refused(t, r, `Linear`)
		mustMatch(t, `references/linear\.md`, r.err)
		if !strings.Contains(r.err, "「"+cmd+"」") {
			t.Errorf("%s: want refusal naming %q, got %s", cmd, cmd, r.err)
		}
	}
	// new --repo=... exception still works on Linear projects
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

	// 1. Normal matched stage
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

	// 2. "Also" matched stage (In Review + in-review -> in-review)
	r = runLinear(p, f, git, srv, "show", p.docs, "FA-715")
	eq(t, r.code, 0, r.err)
	got = nil
	must(t, json.Unmarshal([]byte(r.out), &got))
	eq(t, got["state"], "in-review")
	eq(t, got["open"], true)

	// 3. Closed stage ignores label (Done + in-review -> done)
	r = runLinear(p, f, git, srv, "show", p.docs, "FA-716")
	eq(t, r.code, 0, r.err)
	got = nil
	must(t, json.Unmarshal([]byte(r.out), &got))
	eq(t, got["state"], "done")
	eq(t, got["open"], false)

	// 4. Mismatch outputs actualState and actualLabels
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

	// 5. Mismatch with no labels still emits actualLabels: []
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

	// 1. Works without --from: valid flip succeeds, invalid flip refused
	r := runLinear(p, f, nil, srv, "check", p.docs, "in-review", "FA-714")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-714: in-progress → in-review 可以翻"})

	r = runLinear(p, f, nil, srv, "check", p.docs, "todo", "FA-714")
	refused(t, r, `能翻成`)

	// 2. Automatically detects parent relationship without --parent
	r = runLinear(p, f, nil, srv, "check", p.docs, "in-design", "FA-10")
	refused(t, r, `父 issue`)

	r = runLinear(p, f, nil, srv, "check", p.docs, "in-progress", "FA-10")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-10: triage → in-progress 可以翻"})

	// 3. Transitional --from and --parent: platform wins, mismatch prints a notice without failing
	r = runLinear(p, f, nil, srv, "check", p.docs, "in-review", "FA-714", "--from=todo")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `提示.*--from`, r.out)
	mustMatch(t, `FA-714: in-progress → in-review 可以翻`, r.out)

	r = runLinear(p, f, nil, srv, "check", p.docs, "in-review", "FA-714", "--parent")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `提示.*--parent`, r.out)
	mustMatch(t, `FA-714: in-progress → in-review 可以翻`, r.out)

	// Matching --from produces no notice
	r = runLinear(p, f, nil, srv, "check", p.docs, "in-review", "FA-714", "--from=in-progress")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-714: in-progress → in-review 可以翻"})

	// 4. Mismatch issue is refused and suggests --repair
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

	// 1. Single issueUpdate atomically switches state+label while preserving non-stage labels
	r := runLinear(p, f, nil, srv, "set", p.docs, "in-review", "FA-714")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 1)
	eq(t, r.lines(), []string{"FA-714: in-progress → in-review"})
	rShow := runLinear(p, f, nil, srv, "show", p.docs, "FA-714")
	eq(t, rShow.code, 0, rShow.err)
	mustMatch(t, `"state":\s*"in-review"`, rShow.out)
	// Bug label must be preserved, coding removed, in-review present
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

	// 2. Multi-key pre-check: if FA-2 fails validation, FA-1 is NOT updated either
	srv.updateCalls = nil
	r = runLinear(p, f, nil, srv, "set", p.docs, "in-review", "FA-1", "FA-2")
	refused(t, r, `FA-2`)
	eq(t, len(srv.updateCalls), 0)

	// 3. issueUpdate failure leaves platform unchanged and reports where it stopped
	srv.failUpdateOn = "FA-1"
	r = runLinear(p, f, nil, srv, "set", p.docs, "in-review", "FA-1")
	refused(t, r, `FA-1`)
	eq(t, srv.findIssue("FA-1").StateID, "st-inprog")
	eq(t, srv.findIssue("FA-1").LabelIDs, []string{"lbl-coding"})
	srv.failUpdateOn = ""

	// 4. Comment failure after stage update reports "状态已翻好，评论没发出"
	srv.failCommentOn = "FA-1"
	r = runLinear(p, f, nil, srv, "set", p.docs, "backlog", "FA-1", "--comment=暂停在第一步")
	refused(t, r, `状态已翻好，评论没发出`)
	// Stage itself is already updated to backlog (Backlog + no stage label)
	eq(t, srv.findIssue("FA-1").StateID, "st-backlog")
	eq(t, len(srv.findIssue("FA-1").LabelIDs), 0)
	srv.failCommentOn = ""

	// 5. Mismatch: normal set refused; --repair without --comment refused; --repair with --comment succeeds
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
	eq(t, srv.findIssue("FA-717").StateID, "st-inprog")
	eq(t, srv.findIssue("FA-717").LabelIDs, []string{"lbl-coding"})
}

func TestGitHubSetRepair(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f := newFake(
		open(1, "status:broken", "type:bug"),
		open(2, "status:todo"),
	)

	// 1. Unknown status label refused on normal set
	r := run(p, f, "set", p.docs, "in-progress", "1")
	refused(t, r, `不在状态机里`)

	// 2. --repair without --comment is refused
	r = run(p, f, "set", p.docs, "in-progress", "1", "--repair")
	refused(t, r, `--comment`)

	// 3. --repair with --comment repairs #1 directly and preserves non-status labels
	r = run(p, f, "set", p.docs, "in-progress", "1", "--repair", "--comment=修复异常标签")
	eq(t, r.code, 0, r.err)
	eq(t, f.issues[1].Labels, []string{"type:bug", "status:in-progress"})

	// 4. --repair bypasses Next (todo -> in-review directly)
	r = run(p, f, "set", p.docs, "in-review", "2", "--repair", "--comment=直接对齐")
	eq(t, r.code, 0, r.err)
	eq(t, f.issues[2].Labels, []string{"status:in-review"})
}

func TestLinearList(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()

	// Parent FA-10 in in-progress
	srv.addIssue("FA-10", 10, "父任务", "In Progress", []string{"coding"})
	// Blocker open FA-50 and closed FA-51
	srv.addIssue("FA-50", 50, "挡路中", "In Progress", []string{"coding"})
	srv.addIssue("FA-51", 51, "已关挡路", "Done", nil)

	// todo issues
	i1 := srv.addIssue("FA-20", 20, "顶级正常", "Todo", nil)
	i1.Assignee = &issues.LinearUser{ID: "u-me", Name: "Harold", DisplayName: "harold"}

	i2 := srv.addIssue("FA-21", 21, "被挡顶级", "Todo", nil)
	i2.BlockedBy = []string{"FA-50"}

	i3 := srv.addIssue("FA-22", 22, "子任务正常", "Todo", nil)
	i3.ParentKey = "FA-10"
	i3.BlockedBy = []string{"FA-51"} // closed blocker does not count

	i4 := srv.addIssue("FA-23", 23, "子任务被挡", "Todo", nil)
	i4.ParentKey = "FA-10"
	i4.BlockedBy = []string{"FA-50"}

	// Another stage (should not appear in --state todo)
	srv.addIssue("FA-30", 30, "设计中", "Backlog", []string{"in-design"})

	// 1. --state todo: all 4 sorted by number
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

	// 2. --unblocked
	r = runLinear(p, nil, nil, srv, "list", p.docs, "--state", "todo", "--unblocked")
	eq(t, r.code, 0, r.err)
	rows = nil
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 2)
	eq(t, rows[0].Number, "FA-20")
	eq(t, rows[1].Number, "FA-22")

	// 3. --top-level
	r = runLinear(p, nil, nil, srv, "list", p.docs, "--state", "todo", "--top-level")
	eq(t, r.code, 0, r.err)
	rows = nil
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 2)
	eq(t, rows[0].Number, "FA-20")
	eq(t, rows[1].Number, "FA-21")

	// 4. --parent FA-10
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

	// 1. queues on Linear returns the four working states
	r := runLinear(p, nil, nil, nil, "queues", p.docs)
	eq(t, r.code, 0, r.err)
	mustMatch(t, `"states": \[\s*"triage",\s*"in-design",\s*"in-progress",\s*"in-review"\s*\]`, r.out)

	// 2. candidates --state=todo: mine first, priority then updatedAt, blocked/parent/sub rules
	srv := newFakeLinearServer()
	me := &issues.LinearUser{ID: "u-me", Name: "Harold", DisplayName: "harold", Email: "harold@example.com"}
	other := &issues.LinearUser{ID: "u-other", Name: "Alice", DisplayName: "alice", Email: "alice@example.com"}

	// Blocker
	srv.addIssue("FA-99", 99, "挡路", "In Progress", []string{"coding"})
	// Parent in in-progress vs parent in triage
	srv.addIssue("FA-100", 100, "进行中父", "In Progress", []string{"coding"})
	srv.addIssue("FA-101", 101, "评估中父", "Backlog", []string{"triage"})
	// Parent in todo (should NOT be picked in todo)
	srv.addIssue("FA-102", 102, "待办父", "Todo", nil)
	c102 := srv.addIssue("FA-103", 103, "待办父的子", "Todo", nil)
	c102.ParentKey = "FA-102"

	// Assigned to me: two P1 issues with different updatedAt (FA-202 updated earlier than FA-201)
	m1 := srv.addIssue("FA-201", 201, "我的较新P1", "Todo", nil)
	m1.Assignee = me
	m1.Priority = 2 // P1
	m1.UpdatedAt = "2026-12-10T10:00:00Z"

	m2 := srv.addIssue("FA-202", 202, "我的较早P1", "Todo", nil)
	m2.Assignee = me
	m2.Priority = 2 // P1
	m2.UpdatedAt = "2026-12-08T10:00:00Z"

	m3 := srv.addIssue("FA-203", 203, "我的P0", "Todo", nil)
	m3.Assignee = me
	m3.Priority = 1 // P0
	m3.UpdatedAt = "2026-12-12T10:00:00Z"

	// Blocked mine (excluded)
	mBlocked := srv.addIssue("FA-204", 204, "我的被挡", "Todo", nil)
	mBlocked.Assignee = me
	mBlocked.Priority = 1
	mBlocked.BlockedBy = []string{"FA-99"}

	// Sub of in-progress parent (included) vs sub of triage parent (excluded)
	subOK := srv.addIssue("FA-205", 205, "进行中父的子", "Todo", nil)
	subOK.Assignee = me
	subOK.Priority = 3 // P2
	subOK.ParentKey = "FA-100"
	subOK.UpdatedAt = "2026-12-09T00:00:00Z"

	subHeld := srv.addIssue("FA-206", 206, "评估中父的子", "Todo", nil)
	subHeld.Assignee = me
	subHeld.Priority = 1 // P0
	subHeld.ParentKey = "FA-101"

	// Assigned to someone else (excluded)
	o1 := srv.addIssue("FA-207", 207, "别人的", "Todo", nil)
	o1.Assignee = other
	o1.Priority = 1

	// Unassigned P0 (excluded because mine is non-empty)
	u1 := srv.addIssue("FA-208", 208, "未指派P0", "Todo", nil)
	u1.Priority = 1

	r = runLinear(p, nil, nil, srv, "candidates", p.docs, "--state", "todo")
	eq(t, r.code, 0, r.err)
	var cands []issues.LinearCandidate
	must(t, json.Unmarshal([]byte(r.out), &cands))
	eq(t, len(cands), 4)
	eq(t, cands[0].Number, "FA-203") // P0
	eq(t, *cands[0].Priority, "P0")
	eq(t, *cands[0].Assignee, "me")
	eq(t, cands[1].Number, "FA-202") // P1, earlier updatedAt
	eq(t, cands[2].Number, "FA-201") // P1, later updatedAt
	eq(t, cands[3].Number, "FA-205") // P2, sub of in-progress parent

	// 3. candidates --state=triage: unassigned only P0/P1, sorted by priority then updatedAt, parent allowed
	srvTriage := newFakeLinearServer()
	t1 := srvTriage.addIssue("FA-301", 301, "未指派P1较新", "Backlog", []string{"triage"})
	t1.Priority = 2
	t1.UpdatedAt = "2026-12-11T00:00:00Z"

	t2 := srvTriage.addIssue("FA-302", 302, "未指派P1较早", "Backlog", []string{"triage"})
	t2.Priority = 2
	t2.UpdatedAt = "2026-12-09T00:00:00Z"

	t3 := srvTriage.addIssue("FA-303", 303, "未指派P2忽略", "Backlog", []string{"triage"})
	t3.Priority = 3 // P2 -> excluded in unassigned triage

	t4 := srvTriage.addIssue("FA-304", 304, "未指派无优先级忽略", "Backlog", []string{"triage"})
	t4.Priority = 0 // none -> excluded in unassigned triage

	tParent := srvTriage.addIssue("FA-305", 305, "父任务P0", "Backlog", []string{"triage"})
	tParent.Priority = 1
	tParent.UpdatedAt = "2026-12-12T00:00:00Z"
	tChild := srvTriage.addIssue("FA-306", 306, "子任务", "Backlog", []string{"triage"})
	tChild.Priority = 1
	tChild.ParentKey = "FA-305"

	r = runLinear(p, nil, nil, srvTriage, "candidates", p.docs, "--state", "triage")
	eq(t, r.code, 0, r.err)
	cands = nil
	must(t, json.Unmarshal([]byte(r.out), &cands))
	eq(t, len(cands), 3)
	eq(t, cands[0].Number, "FA-305") // P0 parent in triage
	eq(t, cands[1].Number, "FA-302") // P1 earlier updatedAt
	eq(t, cands[2].Number, "FA-301") // P1 later updatedAt
	if cands[0].Assignee != nil {
		t.Fatalf("unassigned candidate should have nil assignee, got %v", *cands[0].Assignee)
	}
}

func TestLinearReconcile(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()

	// 1. in-progress parent with all children closed -> done
	srv.addIssue("FA-10", 10, "子全关父", "In Progress", []string{"coding"})
	c11 := srv.addIssue("FA-11", 11, "子1", "Done", nil)
	c11.ParentKey = "FA-10"
	c12 := srv.addIssue("FA-12", 12, "子2", "Canceled", nil)
	c12.ParentKey = "FA-10"

	// 2. in-progress parent with an open child -> untouched
	srv.addIssue("FA-20", 20, "子未关父", "In Progress", []string{"coding"})
	c21 := srv.addIssue("FA-21", 21, "未关子", "Todo", nil)
	c21.ParentKey = "FA-20"

	// 3. normal in-progress issue with merged PR -> untouched (PR transitions left to Linear integration)
	srv.addIssue("FA-30", 30, "普通任务", "In Progress", []string{"coding"})

	// 4. parent in illegal stage (todo) -> reported in problems
	srv.addIssue("FA-40", 40, "非法阶段父", "Todo", nil)
	c41 := srv.addIssue("FA-41", 41, "子", "Todo", nil)
	c41.ParentKey = "FA-40"

	// 5. mismatch issue -> reported in problems
	srv.addIssue("FA-50", 50, "失配任务", "Todo", []string{"in-review"})

	f := newFake()
	f.prs["o/r"] = []*fPR{linearPR(1, "[FA-30] merged", "", "MERGED", false)}

	r := runLinear(p, f, nil, srv, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)
	// gh must never be called for PR-based transitions on Linear reconcile
	eq(t, len(f.raw), 0)
	// Only FA-10 should be updated
	eq(t, len(srv.updateCalls), 1)
	eq(t, srv.findIssue("FA-10").StateID, "st-done")
	eq(t, srv.findIssue("FA-20").StateID, "st-inprog")
	eq(t, srv.findIssue("FA-30").StateID, "st-inprog")

	mustMatch(t, `FA-10: in-progress → done（子 issue 全关了）`, r.out)
	mustMatch(t, `问题：FA-40 是父 issue，却在 todo`, r.out)
	mustMatch(t, `问题：FA-50 .*mismatch.*--repair`, r.out)
}
