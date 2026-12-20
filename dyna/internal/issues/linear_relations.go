package issues

// Linear's side of `new`, `sub`, `block`, `related` and `set canceled --duplicate-of`: the same commands as on
// GitHub, written through the Linear provider (issueCreate, issueUpdate.parentId, issueRelationCreate / Delete).

import (
	"fmt"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// ---------- client: create, children, relations ----------

const mutationIssueCreate = `mutation($input: IssueCreateInput!) {
  issueCreate(input: $input) {
    success
    issue {
      id
      identifier
      url
    }
  }
}`

// LinearCreated is the issue issueCreate made.
type LinearCreated struct {
	ID         string
	Identifier string
	URL        string
}

// CreateIssue opens an issue with the given IssueCreateInput fields in one issueCreate.
func (c *LinearClient) CreateIssue(input map[string]any) (LinearCreated, error) {
	var resp struct {
		IssueCreate struct {
			Success bool `json:"success"`
			Issue   *struct {
				ID         string `json:"id"`
				Identifier string `json:"identifier"`
				URL        string `json:"url"`
			} `json:"issue"`
		} `json:"issueCreate"`
	}
	if err := c.doJSON(mutationIssueCreate, map[string]any{"input": input}, &resp); err != nil {
		return LinearCreated{}, err
	}
	if !resp.IssueCreate.Success || resp.IssueCreate.Issue == nil {
		return LinearCreated{}, fmt.Errorf("Linear 开 issue 失败（issueCreate 返回 success=false）")
	}
	i := resp.IssueCreate.Issue
	return LinearCreated{ID: i.ID, Identifier: i.Identifier, URL: i.URL}, nil
}

const queryOpenIssuesByTitle = `query($teamKey: String!, $title: String!, $after: String) {
  issues(
    first: 50
    after: $after
    filter: {
      team: { key: { eq: $teamKey } }
      state: { type: { nin: ["completed", "canceled"] } }
      title: { containsIgnoreCase: $title }
    }
  ) {
    nodes {
      id
      identifier
      title
    }
    pageInfo {
      hasNextPage
      endCursor
    }
  }
}`

// OpenIssueWithTitle is the open issue of the team whose title is title (trimmed, exact), "" when there is none.
func (c *LinearClient) OpenIssueWithTitle(teamKey, title string) (string, error) {
	want := strings.TrimSpace(title)
	var after any
	for {
		vars := map[string]any{"teamKey": teamKey, "title": want}
		if after != nil {
			vars["after"] = after
		}
		var resp struct {
			Issues struct {
				Nodes []struct {
					Identifier string `json:"identifier"`
					Title      string `json:"title"`
				} `json:"nodes"`
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
			} `json:"issues"`
		}
		if err := c.doJSON(queryOpenIssuesByTitle, vars, &resp); err != nil {
			return "", err
		}
		for _, n := range resp.Issues.Nodes {
			if strings.TrimSpace(n.Title) == want {
				return n.Identifier, nil
			}
		}
		if !resp.Issues.PageInfo.HasNextPage || resp.Issues.PageInfo.EndCursor == "" {
			return "", nil
		}
		after = resp.Issues.PageInfo.EndCursor
	}
}

// LinearIssueBrief is an issue as a relation or a child shows it.
type LinearIssueBrief struct {
	ID         string
	Identifier string
	Title      string
	StateName  string
	StateType  string
	Priority   int
	Labels     []string
}

type rawLinearBrief struct {
	ID         string `json:"id"`
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	Priority   int    `json:"priority"`
	State      *struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"state"`
	Labels struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
}

func (r *rawLinearBrief) brief() LinearIssueBrief {
	b := LinearIssueBrief{ID: r.ID, Identifier: r.Identifier, Title: r.Title, Priority: r.Priority}
	if r.State != nil {
		b.StateName, b.StateType = r.State.Name, r.State.Type
	}
	for _, l := range r.Labels.Nodes {
		b.Labels = append(b.Labels, l.Name)
	}
	return b
}

const linearBriefFields = `
        id
        identifier
        title
        priority
        state {
          name
          type
        }
        labels(first: 20) {
          nodes {
            name
          }
        }`

const queryIssueChildren = `query($id: String!) {
  issue(id: $id) {
    children(first: 100) {
      nodes {` + linearBriefFields + `
      }
    }
  }
}`

// Children are the sub-issues of a Linear issue, open and closed.
func (c *LinearClient) Children(idOrKey string) ([]LinearIssueBrief, error) {
	var resp struct {
		Issue *struct {
			Children struct {
				Nodes []rawLinearBrief `json:"nodes"`
			} `json:"children"`
		} `json:"issue"`
	}
	if err := c.doJSON(queryIssueChildren, map[string]any{"id": idOrKey}, &resp); err != nil {
		return nil, err
	}
	if resp.Issue == nil {
		return nil, fmt.Errorf("Linear 中找不到 issue「%s」", idOrKey)
	}
	out := make([]LinearIssueBrief, 0, len(resp.Issue.Children.Nodes))
	for i := range resp.Issue.Children.Nodes {
		out = append(out, resp.Issue.Children.Nodes[i].brief())
	}
	return out, nil
}

// LinearRelation is one relation an issue takes part in: From <Type> To (From blocks To, From is a duplicate of To,
// From relates to To).
type LinearRelation struct {
	ID   string
	Type string
	From LinearIssueBrief
	To   LinearIssueBrief
}

const queryIssueRelations = `query($id: String!) {
  issue(id: $id) {
    id
    identifier
    title
    relations(first: 50) {
      nodes {
        id
        type
        relatedIssue {` + linearBriefFields + `
        }
      }
    }
    inverseRelations(first: 50) {
      nodes {
        id
        type
        issue {` + linearBriefFields + `
        }
      }
    }
  }
}`

// Relations are every relation the issue takes part in, its own (it is From) and the inverse ones (it is To).
func (c *LinearClient) Relations(idOrKey string) ([]LinearRelation, error) {
	type node struct {
		ID           string          `json:"id"`
		Type         string          `json:"type"`
		RelatedIssue *rawLinearBrief `json:"relatedIssue"`
		Issue        *rawLinearBrief `json:"issue"`
	}
	var resp struct {
		Issue *struct {
			ID         string `json:"id"`
			Identifier string `json:"identifier"`
			Title      string `json:"title"`
			Relations  struct {
				Nodes []node `json:"nodes"`
			} `json:"relations"`
			InverseRelations struct {
				Nodes []node `json:"nodes"`
			} `json:"inverseRelations"`
		} `json:"issue"`
	}
	if err := c.doJSON(queryIssueRelations, map[string]any{"id": idOrKey}, &resp); err != nil {
		return nil, err
	}
	if resp.Issue == nil {
		return nil, fmt.Errorf("Linear 中找不到 issue「%s」", idOrKey)
	}
	self := LinearIssueBrief{ID: resp.Issue.ID, Identifier: resp.Issue.Identifier, Title: resp.Issue.Title}
	var out []LinearRelation
	for _, n := range resp.Issue.Relations.Nodes {
		if n.RelatedIssue != nil {
			out = append(out, LinearRelation{ID: n.ID, Type: n.Type, From: self, To: n.RelatedIssue.brief()})
		}
	}
	for _, n := range resp.Issue.InverseRelations.Nodes {
		if n.Issue != nil {
			out = append(out, LinearRelation{ID: n.ID, Type: n.Type, From: n.Issue.brief(), To: self})
		}
	}
	return out, nil
}

const mutationIssueRelationCreate = `mutation($input: IssueRelationCreateInput!) {
  issueRelationCreate(input: $input) {
    success
  }
}`

// CreateRelation makes issueID <typ> relatedID (blocks, duplicate, related) in one issueRelationCreate.
func (c *LinearClient) CreateRelation(issueID, relatedID, typ string) error {
	var resp struct {
		IssueRelationCreate struct {
			Success bool `json:"success"`
		} `json:"issueRelationCreate"`
	}
	input := map[string]any{"issueId": issueID, "relatedIssueId": relatedID, "type": typ}
	if err := c.doJSON(mutationIssueRelationCreate, map[string]any{"input": input}, &resp); err != nil {
		return err
	}
	if !resp.IssueRelationCreate.Success {
		return fmt.Errorf("Linear 建 %s 关系失败（issueRelationCreate 返回 success=false）", typ)
	}
	return nil
}

const mutationIssueRelationDelete = `mutation($id: String!) {
  issueRelationDelete(id: $id) {
    success
  }
}`

// DeleteRelation removes one relation by its id.
func (c *LinearClient) DeleteRelation(id string) error {
	var resp struct {
		IssueRelationDelete struct {
			Success bool `json:"success"`
		} `json:"issueRelationDelete"`
	}
	if err := c.doJSON(mutationIssueRelationDelete, map[string]any{"id": id}, &resp); err != nil {
		return err
	}
	if !resp.IssueRelationDelete.Success {
		return fmt.Errorf("Linear 删关系失败（issueRelationDelete 返回 success=false）")
	}
	return nil
}

// ---------- rows ----------

// LinearIssueRow is one row of `block list` / `related list` on a Linear project.
type LinearIssueRow struct {
	Number string `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Open   bool   `json:"open"`
}

// LinearSubRow is one row of `sub list` on a Linear project.
type LinearSubRow struct {
	Number   string  `json:"number"`
	Title    string  `json:"title"`
	State    string  `json:"state"`
	Open     bool    `json:"open"`
	Priority *string `json:"priority"`
}

func linearRow(sm *StageMap, docs string, b LinearIssueBrief) (LinearIssueRow, error) {
	match, err := matchLinearStage(sm, docs, b.Identifier, b.StateName, b.Labels)
	if err != nil {
		return LinearIssueRow{}, err
	}
	return LinearIssueRow{Number: b.Identifier, Title: b.Title, State: match.Stage, Open: !isLinearStateClosed(b.StateType)}, nil
}

func linearPriorityName(p int) string { return LinearIssue{Priority: p}.PriorityLabel() }

// ---------- new ----------

// LinearNewIssue opens an issue on the project's Linear team after the checks GitHub's `new` makes (five sections,
// state, priority, kind, categories) and after making sure no open issue of the team has the same title. One
// issueCreate writes the stage as the stage map's 「写成」, the priority, the kind label and the module labels.
// Returns the new key.
func LinearNewIssue(lc *LinearClient, docs string, o NewIssueOpts) (string, error) {
	state, err := checkNewIssue(o)
	if err != nil {
		return "", err
	}
	tracker := ReadTracker(docs)
	sm, err := ParseStageMap(tracker)
	if err != nil {
		return "", err
	}
	meta, err := teamMetaOf(lc, tracker)
	if err != nil {
		return "", err
	}
	stateID, labelIDs, err := PlanLinearStageUpdate(sm, meta, LinearIssue{}, state)
	if err != nil {
		return "", err
	}
	if o.Kind != "" {
		group := LinearKindGroup(tracker)
		l, ok := linearKindLabel(meta, group, o.Kind)
		if !ok {
			return "", nexterr.New("dyna issues labels "+docs+" --linear", "Linear 团队 %s 里没有 label「%s」，没开", meta.Key, LinearKindLabelName(o.Kind))
		}
		labelIDs = append(labelIDs, l.ID)
	}
	if len(o.Types) > 0 {
		types, err := ParseTypes(tracker)
		if err != nil {
			return "", err
		}
		mods, _, err := linearModuleLabels(meta, types, o.Types)
		if err != nil {
			return "", err
		}
		for _, l := range mods {
			labelIDs = append(labelIDs, l.ID)
		}
	}
	input := map[string]any{
		"teamId":      meta.ID,
		"title":       strings.TrimSpace(o.Title),
		"description": o.Body,
		"stateId":     stateID,
		"labelIds":    labelIDs,
	}
	if o.Priority != "" {
		v, err := LinearPriorityValue(o.Priority)
		if err != nil {
			return "", err
		}
		input["priority"] = v
	}
	if dup, err := lc.OpenIssueWithTitle(meta.Key, o.Title); err != nil {
		return "", err
	} else if dup != "" {
		return "", fmt.Errorf("已经有同标题的开着的 issue %s，没开", dup)
	}
	created, err := lc.CreateIssue(input)
	if err != nil {
		return "", err
	}
	if sm.IsLocalStage(state) {
		if err := WriteLocalStage(docs, created.Identifier, state); err != nil {
			return created.Identifier, fmt.Errorf("开了 %s，但写入本地阶段「%s」失败：%w", created.Identifier, state, err)
		}
	}
	return created.Identifier, nil
}

// LinearNewParent opens a parent issue over subs on the project's Linear team: the body has the parent's four
// sections, every sub-issue is open, no open issue has the same title. It opens in triage (or backlog), hangs the
// sub-issues under it and gives it their highest priority, as on GitHub.
func LinearNewParent(lc *LinearClient, docs, title, body, state string, subs []spec.IssueRef) (string, error) {
	state, err := checkNewParent(title, body, state)
	if err != nil {
		return "", err
	}
	tracker := ReadTracker(docs)
	sm, err := ParseStageMap(tracker)
	if err != nil {
		return "", err
	}
	meta, err := teamMetaOf(lc, tracker)
	if err != nil {
		return "", err
	}
	stateID, labelIDs, err := PlanLinearStageUpdate(sm, meta, LinearIssue{}, state)
	if err != nil {
		return "", err
	}
	kids := make([]LinearIssue, 0, len(subs))
	for _, r := range subs {
		key, err := linearKeyOf(r)
		if err != nil {
			return "", err
		}
		it, err := lc.Issue(key)
		if err != nil {
			return "", err
		}
		if isLinearStateClosed(it.StateType) {
			return "", fmt.Errorf("%s 不是开着的 issue，没开", key)
		}
		kids = append(kids, it)
	}
	if dup, err := lc.OpenIssueWithTitle(meta.Key, title); err != nil {
		return "", err
	} else if dup != "" {
		return "", fmt.Errorf("已经有同标题的开着的 issue %s，没开", dup)
	}
	created, err := lc.CreateIssue(map[string]any{
		"teamId":      meta.ID,
		"title":       strings.TrimSpace(title),
		"description": body,
		"stateId":     stateID,
		"labelIds":    labelIDs,
	})
	if err != nil {
		return "", err
	}
	if sm.IsLocalStage(state) {
		if err := WriteLocalStage(docs, created.Identifier, state); err != nil {
			return created.Identifier, fmt.Errorf("开了 %s，但写入本地阶段「%s」失败：%w", created.Identifier, state, err)
		}
	}
	for _, k := range kids {
		if err := lc.UpdateIssue(k.ID, map[string]any{"parentId": created.ID}); err != nil {
			return created.Identifier, fmt.Errorf("开了 %s，挂 %s 时出错（之后用 dyna issues sub add 补）：%v", created.Identifier, k.Identifier, err)
		}
	}
	if _, err := LinearSyncParentPriority(lc, created.Identifier); err != nil {
		return created.Identifier, fmt.Errorf("开了 %s 并挂好子 issue，同步优先级时出错（之后用 dyna issues sub add 重挂一个会再同步）：%v", created.Identifier, err)
	}
	return created.Identifier, nil
}

// ---------- sub ----------

func linearKeys(refs []spec.IssueRef) ([]string, error) {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		k, err := linearKeyOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, nil
}

// LinearSubAdd hangs each child under parent (parentId; a child under another parent moves here), then gives parent
// the highest priority of its open sub-issues. A parent already in-progress takes no new sub-issue, as on GitHub.
func LinearSubAdd(lc *LinearClient, docs string, parent spec.IssueRef, children []spec.IssueRef) ([]string, error) {
	pk, err := linearKeyOf(parent)
	if err != nil {
		return nil, err
	}
	kids, err := linearKeys(children)
	if err != nil {
		return nil, err
	}
	sm, err := ReadStageMap(docs)
	if err != nil {
		return nil, err
	}
	p, err := lc.Issue(pk)
	if err != nil {
		return nil, err
	}
	pMatch, err := matchLinearStage(sm, docs, p.Identifier, p.StateName, p.LabelNames())
	if err != nil {
		return nil, err
	}
	if pMatch.Stage == "in-progress" {
		return nil, fmt.Errorf("%s 已经是 in-progress：这一组的范围已定，不再挂进新的子 issue；新发现的问题单独开 issue（摘出已有的子 issue 用 dyna issues sub remove）", pk)
	}
	var lines []string
	for _, k := range kids {
		if strings.EqualFold(k, pk) {
			return lines, fmt.Errorf("%s 不能挂到自己下面", k)
		}
		if err := lc.UpdateIssue(k, map[string]any{"parentId": p.ID}); err != nil {
			return lines, err
		}
		lines = append(lines, fmt.Sprintf("%s: 挂到 %s", k, pk))
	}
	got, err := LinearSyncParentPriority(lc, pk)
	if err != nil {
		return lines, err
	}
	return append(lines, fmt.Sprintf("%s: 优先级 %s", pk, got)), nil
}

// LinearSubRemove takes each child off parent (parentId null), then syncs parent's priority. Refused before anything
// is written: a child that is not under parent, and taking every sub-issue off a parent that is in-progress.
func LinearSubRemove(lc *LinearClient, docs string, parent spec.IssueRef, children []spec.IssueRef) ([]string, error) {
	pk, err := linearKeyOf(parent)
	if err != nil {
		return nil, err
	}
	kids, err := linearKeys(children)
	if err != nil {
		return nil, err
	}
	sm, err := ReadStageMap(docs)
	if err != nil {
		return nil, err
	}
	p, err := lc.Issue(pk)
	if err != nil {
		return nil, err
	}
	subs, err := lc.Children(pk)
	if err != nil {
		return nil, err
	}
	under := map[string]bool{}
	for _, s := range subs {
		under[strings.ToUpper(s.Identifier)] = true
	}
	gone := map[string]bool{}
	for _, k := range kids {
		if !under[strings.ToUpper(k)] {
			return nil, fmt.Errorf("%s 不在 %s 下面，没摘", k, pk)
		}
		gone[strings.ToUpper(k)] = true
	}
	pMatch, err := matchLinearStage(sm, docs, p.Identifier, p.StateName, p.LabelNames())
	if err != nil {
		return nil, err
	}
	if pMatch.Stage == "in-progress" && len(subs) > 0 && len(gone) == len(under) {
		return nil, fmt.Errorf("%s 是 in-progress，这次要摘的包括它最后一个子 issue：摘光后它不再是父 issue，却卡在 in-progress 没有出口，没摘；先把 %s 关成 done 或 canceled（dyna issues set <docs> done|canceled %s）", pk, pk, pk)
	}
	var lines []string
	for _, k := range kids {
		if err := lc.UpdateIssue(k, map[string]any{"parentId": nil}); err != nil {
			return lines, err
		}
		lines = append(lines, fmt.Sprintf("%s: 摘离 %s", k, pk))
	}
	got, err := LinearSyncParentPriority(lc, pk)
	if err != nil {
		return lines, err
	}
	return append(lines, fmt.Sprintf("%s: 优先级 %s", pk, got)), nil
}

// LinearSubList are the sub-issues of parent, open and closed.
func LinearSubList(lc *LinearClient, docs string, parent spec.IssueRef) ([]LinearSubRow, error) {
	pk, err := linearKeyOf(parent)
	if err != nil {
		return nil, err
	}
	sm, err := ReadStageMap(docs)
	if err != nil {
		return nil, err
	}
	kids, err := lc.Children(pk)
	if err != nil {
		return nil, err
	}
	out := make([]LinearSubRow, 0, len(kids))
	for _, k := range kids {
		r, err := linearRow(sm, docs, k)
		if err != nil {
			return nil, err
		}
		row := LinearSubRow{Number: r.Number, Title: r.Title, State: r.State, Open: r.Open}
		if p := linearPriorityName(k.Priority); p != "" {
			row.Priority = &p
		}
		out = append(out, row)
	}
	return out, nil
}

// LinearSyncParentPriority leaves parent with the highest priority among its open sub-issues (none when none of them
// has one), writing only when it differs; returns it, "none" for none.
func LinearSyncParentPriority(lc *LinearClient, parentKey string) (string, error) {
	kids, err := lc.Children(parentKey)
	if err != nil {
		return "", err
	}
	best := 0
	for _, k := range kids {
		if isLinearStateClosed(k.StateType) || k.Priority == 0 {
			continue
		}
		if best == 0 || k.Priority < best {
			best = k.Priority
		}
	}
	p, err := lc.Issue(parentKey)
	if err != nil {
		return "", err
	}
	if p.Priority != best {
		if err := lc.UpdateIssue(parentKey, map[string]any{"priority": best}); err != nil {
			return "", err
		}
	}
	if best == 0 {
		return "none", nil
	}
	return linearPriorityName(best), nil
}

// ---------- block and related ----------

func sameKey(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }

// linearPair reads both issues of a relation command, refusing an issue paired with itself.
func linearPair(lc *LinearClient, a, b spec.IssueRef, what string) (LinearIssue, LinearIssue, error) {
	ak, err := linearKeyOf(a)
	if err != nil {
		return LinearIssue{}, LinearIssue{}, err
	}
	bk, err := linearKeyOf(b)
	if err != nil {
		return LinearIssue{}, LinearIssue{}, err
	}
	if sameKey(ak, bk) {
		return LinearIssue{}, LinearIssue{}, fmt.Errorf("%s 不能跟自己设或取消%s关系", ak, what)
	}
	ai, err := lc.Issue(ak)
	if err != nil {
		return LinearIssue{}, LinearIssue{}, err
	}
	bi, err := lc.Issue(bk)
	if err != nil {
		return LinearIssue{}, LinearIssue{}, err
	}
	return ai, bi, nil
}

// findRelations are the relations of issue of type typ between from and to (from == "" or to == "": any).
func findRelations(rels []LinearRelation, typ, from, to string) []LinearRelation {
	var out []LinearRelation
	for _, r := range rels {
		if !strings.EqualFold(r.Type, typ) {
			continue
		}
		if (from == "" || sameKey(r.From.Identifier, from)) && (to == "" || sameKey(r.To.Identifier, to)) {
			out = append(out, r)
		}
	}
	return out
}

// LinearBlockAdd makes n blocked by blocker: blocker blocks n (issueRelationCreate, type blocks); already so: nothing written.
// Refuses cross-group dependencies on a sub-issue whose parent is in integration-branch mode, directing the caller to block on the parent issue instead.
func LinearBlockAdd(lc *LinearClient, gh GH, docs, repo string, n, blocker spec.IssueRef) error {
	it, b, err := linearPair(lc, n, blocker, "挡路")
	if err != nil {
		return err
	}
	if b.ParentKey != "" && !sameKey(it.ParentKey, b.ParentKey) {
		parentRef := spec.IssueRef{Key: b.ParentKey}
		branch, found, err := parentIntegrationBranch(gh, docs, parentRef, repo, nil)
		if err != nil {
			return err
		}
		if found {
			return fmt.Errorf("%s", formatCrossGroupBlockRefusal(docs, spec.IssueRef{Key: it.Identifier}, spec.IssueRef{Key: b.Identifier}, parentRef, branch))
		}
	}
	rels, err := lc.Relations(it.Identifier)
	if err != nil {
		return err
	}
	if len(findRelations(rels, "blocks", b.Identifier, it.Identifier)) > 0 {
		return nil
	}
	return lc.CreateRelation(b.ID, it.ID, "blocks")
}

// LinearBlockRemove makes n no longer blocked by blocker (issueRelationDelete of that blocks relation).
func LinearBlockRemove(lc *LinearClient, n, blocker spec.IssueRef) error {
	it, b, err := linearPair(lc, n, blocker, "挡路")
	if err != nil {
		return err
	}
	rels, err := lc.Relations(it.Identifier)
	if err != nil {
		return err
	}
	found := findRelations(rels, "blocks", b.Identifier, it.Identifier)
	if len(found) == 0 {
		return fmt.Errorf("%s 没有被 %s 挡着，没改", it.Identifier, b.Identifier)
	}
	for _, r := range found {
		if err := lc.DeleteRelation(r.ID); err != nil {
			return err
		}
	}
	return nil
}

// LinearBlockList are the issues that block n, open and closed.
func LinearBlockList(lc *LinearClient, docs string, n spec.IssueRef) ([]LinearIssueRow, error) {
	key, err := linearKeyOf(n)
	if err != nil {
		return nil, err
	}
	sm, err := ReadStageMap(docs)
	if err != nil {
		return nil, err
	}
	rels, err := lc.Relations(key)
	if err != nil {
		return nil, err
	}
	out := []LinearIssueRow{}
	for _, r := range findRelations(rels, "blocks", "", key) {
		row, err := linearRow(sm, docs, r.From)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

// LinearRelatedAdd marks n and other as related (issueRelationCreate, type related; undirected); already so: nothing written.
func LinearRelatedAdd(lc *LinearClient, n, other spec.IssueRef) error {
	it, o, err := linearPair(lc, n, other, "相关")
	if err != nil {
		return err
	}
	rels, err := lc.Relations(it.Identifier)
	if err != nil {
		return err
	}
	if len(findRelations(rels, "related", it.Identifier, o.Identifier))+len(findRelations(rels, "related", o.Identifier, it.Identifier)) > 0 {
		return nil
	}
	return lc.CreateRelation(it.ID, o.ID, "related")
}

// LinearRelatedRemove removes the related relation between n and other, whichever way it was set.
func LinearRelatedRemove(lc *LinearClient, n, other spec.IssueRef) error {
	it, o, err := linearPair(lc, n, other, "相关")
	if err != nil {
		return err
	}
	rels, err := lc.Relations(it.Identifier)
	if err != nil {
		return err
	}
	found := append(findRelations(rels, "related", it.Identifier, o.Identifier), findRelations(rels, "related", o.Identifier, it.Identifier)...)
	if len(found) == 0 {
		return fmt.Errorf("%s 与 %s 没有相关关系，没改", it.Identifier, o.Identifier)
	}
	for _, r := range found {
		if err := lc.DeleteRelation(r.ID); err != nil {
			return err
		}
	}
	return nil
}

// LinearRelatedList are the issues related to n, whichever way the relation was set.
func LinearRelatedList(lc *LinearClient, docs string, n spec.IssueRef) ([]LinearIssueRow, error) {
	key, err := linearKeyOf(n)
	if err != nil {
		return nil, err
	}
	sm, err := ReadStageMap(docs)
	if err != nil {
		return nil, err
	}
	rels, err := lc.Relations(key)
	if err != nil {
		return nil, err
	}
	out := []LinearIssueRow{}
	for _, r := range findRelations(rels, "related", "", "") {
		other := r.To
		if sameKey(other.Identifier, key) {
			other = r.From
		}
		row, err := linearRow(sm, docs, other)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

// ---------- set canceled --duplicate-of ----------

// DuplicateComment is the comment a flip to canceled as a duplicate of orig carries: 「跟 <orig> 重复。」 before the
// caller's comment, unless the caller's comment already says so.
func DuplicateComment(orig, comment string) string {
	line := "跟 " + orig + " 重复"
	c := strings.TrimSpace(comment)
	if strings.Contains(c, line) {
		return c
	}
	if c == "" {
		return line + "。"
	}
	return line + "。" + c
}

// LinearCancelDuplicate flips each issue to canceled as #715's set does (one issueUpdate, then the comment, which
// says 「跟 <orig> 重复」), then hangs a duplicate relation from it to orig. An issue already canceled only gets the
// relation (its stage is not written again, no second comment), so rerunning the same command after the relation
// failed finishes it.
func LinearCancelDuplicate(lc *LinearClient, gh GH, docs string, refs []spec.IssueRef, orig spec.IssueRef, o FlipOpts) ([]string, error) {
	origKey, err := linearKeyOf(orig)
	if err != nil {
		return nil, fmt.Errorf("--duplicate-of：%w", err)
	}
	keys, err := linearKeys(refs)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		if sameKey(k, origKey) {
			return nil, fmt.Errorf("%s 不能标成跟自己重复", k)
		}
	}
	sm, err := ReadStageMap(docs)
	if err != nil {
		return nil, err
	}
	original, err := lc.Issue(origKey)
	if err != nil {
		return nil, err
	}
	var flip []spec.IssueRef
	targets := make([]LinearIssue, 0, len(keys))
	for i, k := range keys {
		it, err := lc.Issue(k)
		if err != nil {
			return nil, err
		}
		targets = append(targets, it)
		match, err := matchLinearStage(sm, docs, it.Identifier, it.StateName, it.LabelNames())
		if err != nil {
			return nil, err
		}
		if match.Stage != "canceled" {
			flip = append(flip, refs[i])
		}
	}
	var lines []string
	if len(flip) > 0 {
		o.Comment = DuplicateComment(original.Identifier, o.Comment)
		got, err := LinearSet(lc, gh, docs, "canceled", flip, o)
		lines = append(lines, got...)
		if err != nil {
			return lines, err
		}
	}
	for _, it := range targets {
		rels, err := lc.Relations(it.Identifier)
		if err == nil && len(findRelations(rels, "duplicate", it.Identifier, original.Identifier)) > 0 {
			lines = append(lines, fmt.Sprintf("%s: 已是 %s 的重复", it.Identifier, original.Identifier))
			continue
		}
		if err == nil {
			err = lc.CreateRelation(it.ID, original.ID, "duplicate")
		}
		if err != nil {
			return lines, fmt.Errorf("%s 已取消，重复关系没挂上：%w（重跑同一条命令补上：已是 canceled 的只补关系，不重写状态）", it.Identifier, err)
		}
		lines = append(lines, fmt.Sprintf("%s: 标成 %s 的重复", it.Identifier, original.Identifier))
	}
	return lines, nil
}
