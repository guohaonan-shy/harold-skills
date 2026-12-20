package issues

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// DefaultLinearEndpoint is Linear's GraphQL API endpoint.
const DefaultLinearEndpoint = "https://api.linear.app/graphql"

// LinearGraphQL sends one GraphQL query/mutation to Linear and returns the raw JSON response body.
// Tests inject a fake function to inspect requests and return canned responses without network I/O.
type LinearGraphQL func(query string, variables map[string]any) ([]byte, error)

// NewLinearHTTPClient returns a LinearGraphQL backed by HTTP POST against Linear's GraphQL API.
// Linear personal API keys are sent directly in the Authorization header (without a Bearer prefix).
func NewLinearHTTPClient(apiKey, endpoint string) LinearGraphQL {
	if endpoint == "" {
		endpoint = DefaultLinearEndpoint
	}
	httpClient := &http.Client{Timeout: 30 * time.Second}
	return func(query string, variables map[string]any) ([]byte, error) {
		payload := map[string]any{"query": query}
		if len(variables) > 0 {
			payload["variables"] = variables
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("构造 Linear GraphQL 请求失败：%v", err)
		}
		req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("构造 Linear HTTP 请求失败：%v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", apiKey)

		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("请求 Linear API 失败：%v", err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("读取 Linear API 响应失败：%v", err)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			snippet := strings.TrimSpace(string(raw))
			if len(snippet) > 300 {
				snippet = snippet[:300] + "…"
			}
			return nil, fmt.Errorf("Linear API 返回 HTTP %d：%s", resp.StatusCode, snippet)
		}
		return raw, nil
	}
}

// LinearClient wraps Linear GraphQL operations over an injectable LinearGraphQL transport.
type LinearClient struct {
	do LinearGraphQL
}

// NewLinearClient creates a LinearClient using the given GraphQL transport.
func NewLinearClient(do LinearGraphQL) *LinearClient {
	return &LinearClient{do: do}
}

type graphQLEnvelope struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func (c *LinearClient) doJSON(query string, variables map[string]any, out any) error {
	if c == nil || c.do == nil {
		return fmt.Errorf("Linear GraphQL 客户端未初始化")
	}
	raw, err := c.do(query, variables)
	if err != nil {
		return err
	}
	var env graphQLEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("Linear GraphQL 响应解析失败：%v", err)
	}
	if len(env.Errors) > 0 {
		msgs := make([]string, 0, len(env.Errors))
		for _, e := range env.Errors {
			if s := strings.TrimSpace(e.Message); s != "" {
				msgs = append(msgs, s)
			}
		}
		return fmt.Errorf("Linear GraphQL 错误：%s", strings.Join(msgs, "；"))
	}
	if out != nil {
		if len(env.Data) == 0 || string(env.Data) == "null" {
			return fmt.Errorf("Linear GraphQL 响应缺少 data")
		}
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("Linear GraphQL data 解析失败：%v", err)
		}
	}
	return nil
}

var (
	teamKeyExplicitRe = regexp.MustCompile("(?i)\\bkey\\b\\s*[:：]?\\s*`?([A-Za-z][A-Za-z0-9]*)`?")
	teamKeyIssueRefRe = regexp.MustCompile("`([A-Za-z][A-Za-z0-9]*)-\\d+`")
)

// LinearTeamKey extracts the Linear team key (e.g. "FA") from the `## 团队` section of ISSUE_TRACKER.md.
func LinearTeamKey(md string) (string, error) {
	lines := strings.Split(md, "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "## 团队" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", fmt.Errorf("ISSUE_TRACKER.md 缺少「## 团队」一节，找不到 Linear 团队 key")
	}
	var secLines []string
	for _, l := range lines[start:] {
		if hdrRe.MatchString(l) {
			break
		}
		secLines = append(secLines, l)
	}
	sec := strings.Join(secLines, "\n")
	if m := teamKeyExplicitRe.FindStringSubmatch(sec); m != nil {
		return m[1], nil
	}
	if m := teamKeyIssueRefRe.FindStringSubmatch(sec); m != nil {
		return m[1], nil
	}
	return "", fmt.Errorf("ISSUE_TRACKER.md 的「## 团队」里找不到 Linear 团队 key（如：key `FA`）")
}

// LinearState is one workflow state in a Linear team.
type LinearState struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // triage, backlog, unstarted, started, completed, canceled
}

// LinearLabel is one Linear label (team-scoped or workspace-scoped, possibly inside a single-select group).
type LinearLabel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IsGroup    bool   `json:"isGroup"`
	ParentID   string `json:"parentId,omitempty"`
	ParentName string `json:"parentName,omitempty"`
}

// LinearTeamMeta holds a Linear team's workflow states and available labels (including workspace labels), and the
// two team settings setup reads: whether the Triage state is on and whether parents close with their sub-issues
// (nil when Linear leaves it unset).
type LinearTeamMeta struct {
	ID                    string
	Key                   string
	Name                  string
	States                []LinearState
	Labels                []LinearLabel
	TriageEnabled         bool
	AutoCloseParentIssues *bool
}

// StateByName finds a workflow state by name (exact match first, case-insensitive fallback).
func (m *LinearTeamMeta) StateByName(name string) (LinearState, bool) {
	if m == nil {
		return LinearState{}, false
	}
	for _, s := range m.States {
		if s.Name == name {
			return s, true
		}
	}
	for _, s := range m.States {
		if strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return LinearState{}, false
}

// LabelByName finds an assignable (non-group) label by name (exact match first, case-insensitive fallback).
func (m *LinearTeamMeta) LabelByName(name string) (LinearLabel, bool) {
	if m == nil {
		return LinearLabel{}, false
	}
	for _, l := range m.Labels {
		if !l.IsGroup && l.Name == name {
			return l, true
		}
	}
	for _, l := range m.Labels {
		if !l.IsGroup && strings.EqualFold(l.Name, name) {
			return l, true
		}
	}
	return LinearLabel{}, false
}

// StageGroupLabelIDs returns the set of label IDs managed by the stage map, including any sibling labels
// belonging to the same single-select label group (e.g. `idea-loop`).
func (m *LinearTeamMeta) StageGroupLabelIDs(sm *StageMap) map[string]bool {
	ids := map[string]bool{}
	if m == nil || sm == nil {
		return ids
	}
	groupIDs := map[string]bool{}
	for name := range sm.ManagedLabels {
		if l, ok := m.LabelByName(name); ok {
			ids[l.ID] = true
			if l.ParentID != "" {
				groupIDs[l.ParentID] = true
			}
		}
	}
	if len(groupIDs) > 0 {
		for _, l := range m.Labels {
			if !l.IsGroup && groupIDs[l.ParentID] {
				ids[l.ID] = true
			}
		}
	}
	return ids
}

const queryTeamMeta = `query($key: String!) {
  teams(first: 1, filter: { key: { eq: $key } }) {
    nodes {
      id
      key
      name
      triageEnabled
      autoCloseParentIssues
      states(first: 100) {
        nodes {
          id
          name
          type
        }
      }
      labels(first: 100) {
        nodes {
          id
          name
          isGroup
          parent {
            id
            name
          }
        }
      }
    }
  }
  issueLabels(first: 100, filter: { team: { null: true } }) {
    nodes {
      id
      name
      isGroup
      parent {
        id
        name
      }
    }
  }
}`

type rawLinearLabel struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	IsGroup bool   `json:"isGroup"`
	Parent  *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"parent"`
}

func toLinearLabel(r rawLinearLabel) LinearLabel {
	l := LinearLabel{
		ID:      r.ID,
		Name:    r.Name,
		IsGroup: r.IsGroup,
	}
	if r.Parent != nil {
		l.ParentID = r.Parent.ID
		l.ParentName = r.Parent.Name
	}
	return l
}

// TeamMeta fetches a Linear team's workflow states and available labels (team + workspace labels).
func (c *LinearClient) TeamMeta(teamKey string) (*LinearTeamMeta, error) {
	if strings.TrimSpace(teamKey) == "" {
		return nil, fmt.Errorf("Linear 团队 key 不能为空")
	}
	var resp struct {
		Teams struct {
			Nodes []struct {
				ID                    string `json:"id"`
				Key                   string `json:"key"`
				Name                  string `json:"name"`
				TriageEnabled         bool   `json:"triageEnabled"`
				AutoCloseParentIssues *bool  `json:"autoCloseParentIssues"`
				States                struct {
					Nodes []LinearState `json:"nodes"`
				} `json:"states"`
				Labels struct {
					Nodes []rawLinearLabel `json:"nodes"`
				} `json:"labels"`
			} `json:"nodes"`
		} `json:"teams"`
		IssueLabels struct {
			Nodes []rawLinearLabel `json:"nodes"`
		} `json:"issueLabels"`
	}
	if err := c.doJSON(queryTeamMeta, map[string]any{"key": teamKey}, &resp); err != nil {
		return nil, err
	}
	if len(resp.Teams.Nodes) == 0 {
		return nil, fmt.Errorf("Linear 中找不到团队「%s」", teamKey)
	}
	t := resp.Teams.Nodes[0]
	meta := &LinearTeamMeta{
		ID:                    t.ID,
		Key:                   t.Key,
		Name:                  t.Name,
		States:                t.States.Nodes,
		TriageEnabled:         t.TriageEnabled,
		AutoCloseParentIssues: t.AutoCloseParentIssues,
	}
	seen := map[string]bool{}
	for _, r := range t.Labels.Nodes {
		if !seen[r.ID] {
			seen[r.ID] = true
			meta.Labels = append(meta.Labels, toLinearLabel(r))
		}
	}
	for _, r := range resp.IssueLabels.Nodes {
		if !seen[r.ID] {
			seen[r.ID] = true
			meta.Labels = append(meta.Labels, toLinearLabel(r))
		}
	}
	return meta, nil
}

// ValidateAgainstTeam checks that every Linear workflow state and label referenced in the StageMap
// exists in the given team metadata. Missing names are reported with their stage and column.
func (m *StageMap) ValidateAgainstTeam(meta *LinearTeamMeta) error {
	if m == nil {
		return fmt.Errorf("阶段对照表为空")
	}
	if meta == nil {
		return fmt.Errorf("Linear 团队元数据为空")
	}
	var errs []string
	checkExpr := func(stage, col string, expr PlatformExpr) {
		if _, ok := meta.StateByName(expr.State); !ok {
			errs = append(errs, fmt.Sprintf("阶段「%s」（%s）的状态「%s」在团队 %s 中不存在", stage, col, expr.State, meta.Key))
		}
		if !isClosedStage(stage) && !expr.Local && expr.Label != "" {
			if _, ok := meta.LabelByName(expr.Label); !ok {
				errs = append(errs, fmt.Sprintf("阶段「%s」（%s）的 label「%s」在团队 %s 中不存在", stage, col, expr.Label, meta.Key))
			}
		}
	}
	for _, s := range States {
		r := m.Rules[s]
		if r.Unused {
			continue
		}
		checkExpr(s, "写成", r.Write)
		for _, a := range r.Also {
			checkExpr(s, "也认作", a)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("阶段对照表与 Linear 团队 %s 不一致：%s", meta.Key, strings.Join(errs, "；"))
	}
	return nil
}

// LinearUser is a Linear user (viewer or issue assignee).
type LinearUser struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
}

// LinearViewer is the currently authenticated Linear user and their workspace.
type LinearViewer struct {
	LinearUser
	OrganizationURLKey string `json:"organizationUrlKey,omitempty"`
	OrganizationName   string `json:"organizationName,omitempty"`
}

const queryViewer = `query {
  viewer {
    id
    name
    displayName
    email
    organization {
      urlKey
      name
    }
  }
}`

// Viewer fetches the currently authenticated Linear user.
func (c *LinearClient) Viewer() (LinearViewer, error) {
	var resp struct {
		Viewer struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			DisplayName  string `json:"displayName"`
			Email        string `json:"email"`
			Organization *struct {
				URLKey string `json:"urlKey"`
				Name   string `json:"name"`
			} `json:"organization"`
		} `json:"viewer"`
	}
	if err := c.doJSON(queryViewer, nil, &resp); err != nil {
		return LinearViewer{}, err
	}
	v := LinearViewer{
		LinearUser: LinearUser{
			ID:          resp.Viewer.ID,
			Name:        resp.Viewer.Name,
			DisplayName: resp.Viewer.DisplayName,
			Email:       resp.Viewer.Email,
		},
	}
	if resp.Viewer.Organization != nil {
		v.OrganizationURLKey = resp.Viewer.Organization.URLKey
		v.OrganizationName = resp.Viewer.Organization.Name
	}
	return v, nil
}

// LinearIssue is one Linear issue with state, labels, hierarchy, blockers, assignee, priority and timestamps.
type LinearIssue struct {
	ID          string
	Identifier  string
	Number      int
	Title       string
	Description string
	URL         string
	StateID     string
	StateName   string
	StateType   string // triage, backlog, unstarted, started, completed, canceled
	Labels      []LinearLabel
	ParentID    string
	ParentKey   string
	SubTotal    int
	SubOpen     int
	BlockedBy   []string // identifiers of open issues blocking this issue
	Assignee    *LinearUser
	Priority    int // 0=none, 1=urgent(P0), 2=high(P1), 3=medium(P2), 4=low(P3)
	CreatedAt   string
	UpdatedAt   string
}

// LabelNames returns the names of all labels currently on the issue.
func (i LinearIssue) LabelNames() []string {
	out := make([]string, 0, len(i.Labels))
	for _, l := range i.Labels {
		out = append(out, l.Name)
	}
	return out
}

// PriorityLabel converts Linear's numeric priority (1..4) to idea-loop's P0..P3 label ("" for 0/none).
func (i LinearIssue) PriorityLabel() string {
	switch i.Priority {
	case 1:
		return "P0"
	case 2:
		return "P1"
	case 3:
		return "P2"
	case 4:
		return "P3"
	default:
		return ""
	}
}

func isLinearStateClosed(stateType string) bool {
	t := strings.ToLower(strings.TrimSpace(stateType))
	return t == "completed" || t == "canceled"
}

const linearIssueFields = `
  id
  identifier
  number
  title
  description
  url
  priority
  createdAt
  updatedAt
  state {
    id
    name
    type
  }
  labels(first: 25) {
    nodes {
      id
      name
      isGroup
      parent {
        id
        name
      }
    }
    pageInfo {
      hasNextPage
      endCursor
    }
  }
  assignee {
    id
    name
    displayName
    email
  }
  parent {
    id
    identifier
  }
  children(first: 50) {
    nodes {
      id
      identifier
      state {
        type
      }
    }
  }
  inverseRelations(first: 25) {
    nodes {
      type
      issue {
        id
        identifier
        state {
          type
        }
      }
    }
  }
`

const queryIssueByID = `query($id: String!) {
  issue(id: $id) {` + linearIssueFields + `
  }
}`

const queryIssueLabelsPage = `query($id: String!, $after: String) {
  issue(id: $id) {
    labels(first: 100, after: $after) {
      nodes {
        id
        name
        isGroup
        parent {
          id
          name
        }
      }
      pageInfo {
        hasNextPage
        endCursor
      }
    }
  }
}`

const queryOpenIssues = `query($teamKey: String!, $after: String) {
  issues(
    first: 20
    after: $after
    filter: {
      team: { key: { eq: $teamKey } }
      state: { type: { nin: ["completed", "canceled"] } }
    }
  ) {
    nodes {` + linearIssueFields + `
    }
    pageInfo {
      hasNextPage
      endCursor
    }
  }
}`

type rawLinearIssue struct {
	ID          string `json:"id"`
	Identifier  string `json:"identifier"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Priority    int    `json:"priority"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	State       *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"state"`
	Labels struct {
		Nodes    []rawLinearLabel `json:"nodes"`
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
	} `json:"labels"`
	Assignee *LinearUser `json:"assignee"`
	Parent   *struct {
		ID         string `json:"id"`
		Identifier string `json:"identifier"`
	} `json:"parent"`
	Children struct {
		Nodes []struct {
			ID         string `json:"id"`
			Identifier string `json:"identifier"`
			State      *struct {
				Type string `json:"type"`
			} `json:"state"`
		} `json:"nodes"`
	} `json:"children"`
	InverseRelations struct {
		Nodes []struct {
			Type  string `json:"type"`
			Issue *struct {
				ID         string `json:"id"`
				Identifier string `json:"identifier"`
				State      *struct {
					Type string `json:"type"`
				} `json:"state"`
			} `json:"issue"`
		} `json:"nodes"`
	} `json:"inverseRelations"`
}

func toLinearIssue(r rawLinearIssue) LinearIssue {
	it := LinearIssue{
		ID:          r.ID,
		Identifier:  r.Identifier,
		Number:      r.Number,
		Title:       r.Title,
		Description: r.Description,
		URL:         r.URL,
		Priority:    r.Priority,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
		Assignee:    r.Assignee,
		Labels:      make([]LinearLabel, 0, len(r.Labels.Nodes)),
		BlockedBy:   []string{},
	}
	if r.State != nil {
		it.StateID = r.State.ID
		it.StateName = r.State.Name
		it.StateType = r.State.Type
	}
	for _, l := range r.Labels.Nodes {
		it.Labels = append(it.Labels, toLinearLabel(l))
	}
	if r.Parent != nil {
		it.ParentID = r.Parent.ID
		it.ParentKey = r.Parent.Identifier
	}
	it.SubTotal = len(r.Children.Nodes)
	for _, ch := range r.Children.Nodes {
		if ch.State == nil || !isLinearStateClosed(ch.State.Type) {
			it.SubOpen++
		}
	}
	for _, rel := range r.InverseRelations.Nodes {
		if strings.EqualFold(rel.Type, "blocks") && rel.Issue != nil {
			if rel.Issue.State == nil || !isLinearStateClosed(rel.Issue.State.Type) {
				it.BlockedBy = append(it.BlockedBy, rel.Issue.Identifier)
			}
		}
	}
	return it
}

func (c *LinearClient) hydrateIssue(r rawLinearIssue, fallbackID string) (LinearIssue, error) {
	it := toLinearIssue(r)
	if !r.Labels.PageInfo.HasNextPage || r.Labels.PageInfo.EndCursor == "" {
		return it, nil
	}
	seen := make(map[string]bool, len(it.Labels))
	for _, l := range it.Labels {
		if l.ID != "" {
			seen[l.ID] = true
		}
	}
	targetID := r.ID
	if targetID == "" {
		targetID = fallbackID
	}
	cursor := r.Labels.PageInfo.EndCursor
	for {
		var pageResp struct {
			Issue *struct {
				Labels struct {
					Nodes    []rawLinearLabel `json:"nodes"`
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
				} `json:"labels"`
			} `json:"issue"`
		}
		if err := c.doJSON(queryIssueLabelsPage, map[string]any{"id": targetID, "after": cursor}, &pageResp); err != nil {
			return LinearIssue{}, err
		}
		if pageResp.Issue == nil {
			break
		}
		for _, raw := range pageResp.Issue.Labels.Nodes {
			if raw.ID != "" && seen[raw.ID] {
				continue
			}
			if raw.ID != "" {
				seen[raw.ID] = true
			}
			it.Labels = append(it.Labels, toLinearLabel(raw))
		}
		next := pageResp.Issue.Labels.PageInfo.EndCursor
		if !pageResp.Issue.Labels.PageInfo.HasNextPage || next == "" || next == cursor {
			break
		}
		cursor = next
	}
	return it, nil
}

// Issue reads a single Linear issue by UUID or identifier (e.g. "FA-714").
func (c *LinearClient) Issue(idOrKey string) (LinearIssue, error) {
	if strings.TrimSpace(idOrKey) == "" {
		return LinearIssue{}, fmt.Errorf("Linear issue 标识不能为空")
	}
	var resp struct {
		Issue *rawLinearIssue `json:"issue"`
	}
	if err := c.doJSON(queryIssueByID, map[string]any{"id": idOrKey}, &resp); err != nil {
		return LinearIssue{}, err
	}
	if resp.Issue == nil {
		return LinearIssue{}, fmt.Errorf("Linear 中找不到 issue「%s」", idOrKey)
	}
	return c.hydrateIssue(*resp.Issue, idOrKey)
}

// OpenIssues reads all non-closed issues of a Linear team across pages.
func (c *LinearClient) OpenIssues(teamKey string) ([]LinearIssue, error) {
	if strings.TrimSpace(teamKey) == "" {
		return nil, fmt.Errorf("Linear 团队 key 不能为空")
	}
	var out []LinearIssue
	var after any
	for {
		vars := map[string]any{"teamKey": teamKey}
		if after != nil {
			vars["after"] = after
		}
		var resp struct {
			Issues struct {
				Nodes    []rawLinearIssue `json:"nodes"`
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
			} `json:"issues"`
		}
		if err := c.doJSON(queryOpenIssues, vars, &resp); err != nil {
			return nil, err
		}
		for _, n := range resp.Issues.Nodes {
			it, err := c.hydrateIssue(n, n.Identifier)
			if err != nil {
				return nil, err
			}
			out = append(out, it)
		}
		if !resp.Issues.PageInfo.HasNextPage || resp.Issues.PageInfo.EndCursor == "" {
			return out, nil
		}
		after = resp.Issues.PageInfo.EndCursor
	}
}

// PlanLinearStageUpdate resolves the target stage into a Linear workflow stateId and final labelIds list.
// Non-stage labels on the issue are preserved; any label belonging to the stage map's managed label group
// is replaced with the target label (or removed when the target stage has no label or is a closed stage).
func PlanLinearStageUpdate(sm *StageMap, meta *LinearTeamMeta, issue LinearIssue, targetStage string) (string, []string, error) {
	if sm == nil {
		return "", nil, fmt.Errorf("阶段对照表为空")
	}
	if meta == nil {
		return "", nil, fmt.Errorf("Linear 团队元数据为空")
	}
	plan, err := sm.PlanWrite(targetStage, issue.LabelNames())
	if err != nil {
		return "", nil, err
	}
	st, ok := meta.StateByName(plan.State)
	if !ok {
		return "", nil, fmt.Errorf("阶段「%s」对应的 Linear 状态「%s」在团队 %s 中不存在", targetStage, plan.State, meta.Key)
	}
	var targetLabelID string
	if plan.Label != "" {
		lbl, ok := meta.LabelByName(plan.Label)
		if !ok {
			return "", nil, fmt.Errorf("阶段「%s」对应的 Linear label「%s」在团队 %s 中不存在", targetStage, plan.Label, meta.Key)
		}
		targetLabelID = lbl.ID
	}

	managedIDs := meta.StageGroupLabelIDs(sm)
	labelIDs := make([]string, 0, len(issue.Labels)+1)
	seen := map[string]bool{}
	for _, l := range issue.Labels {
		if managedIDs[l.ID] || sm.isStageLabel(l.Name) {
			continue
		}
		if l.ID != "" && !seen[l.ID] {
			seen[l.ID] = true
			labelIDs = append(labelIDs, l.ID)
		}
	}
	if targetLabelID != "" && !seen[targetLabelID] {
		labelIDs = append(labelIDs, targetLabelID)
	}
	return st.ID, labelIDs, nil
}

const mutationIssueUpdate = `mutation($id: String!, $input: IssueUpdateInput!) {
  issueUpdate(id: $id, input: $input) {
    success
    issue {
      id
      identifier
      state {
        id
        name
        type
      }
      labels(first: 100) {
        nodes {
          id
          name
        }
      }
    }
  }
}`

func linearStageUnchanged(meta *LinearTeamMeta, issue LinearIssue, targetStateID string, targetLabelIDs []string) bool {
	curStateID := issue.StateID
	if curStateID == "" && issue.StateName != "" && meta != nil {
		if st, ok := meta.StateByName(issue.StateName); ok {
			curStateID = st.ID
		}
	}
	if curStateID == "" || curStateID != targetStateID {
		return false
	}
	curLabels := map[string]bool{}
	for _, l := range issue.Labels {
		if l.ID != "" {
			curLabels[l.ID] = true
		}
	}
	targetLabels := map[string]bool{}
	for _, id := range targetLabelIDs {
		if id != "" {
			targetLabels[id] = true
		}
	}
	if len(curLabels) != len(targetLabels) {
		return false
	}
	for id := range targetLabels {
		if !curLabels[id] {
			return false
		}
	}
	return true
}

// SetStage atomically writes both stateId and labelIds for targetStage in a single issueUpdate mutation.
// When the issue already carries the target state and exact label set, no mutation is sent.
func (c *LinearClient) SetStage(sm *StageMap, meta *LinearTeamMeta, issue LinearIssue, targetStage string) error {
	stateID, labelIDs, err := PlanLinearStageUpdate(sm, meta, issue, targetStage)
	if err != nil {
		return err
	}
	if linearStageUnchanged(meta, issue, stateID, labelIDs) {
		return nil
	}
	id := issue.ID
	if id == "" {
		id = issue.Identifier
	}
	if id == "" {
		return fmt.Errorf("Linear issue 缺少 id")
	}
	var resp struct {
		IssueUpdate struct {
			Success bool `json:"success"`
		} `json:"issueUpdate"`
	}
	vars := map[string]any{
		"id": id,
		"input": map[string]any{
			"stateId":  stateID,
			"labelIds": labelIDs,
		},
	}
	if err := c.doJSON(mutationIssueUpdate, vars, &resp); err != nil {
		return err
	}
	if !resp.IssueUpdate.Success {
		ref := issue.Identifier
		if ref == "" {
			ref = id
		}
		return fmt.Errorf("Linear 更新 %s 到阶段「%s」失败（issueUpdate 返回 success=false）", ref, targetStage)
	}
	return nil
}

const mutationCommentCreate = `mutation($input: CommentCreateInput!) {
  commentCreate(input: $input) {
    success
    comment {
      id
      url
    }
  }
}`

// Comment posts a comment on a Linear issue and returns its URL.
func (c *LinearClient) Comment(issueID, body string) (string, error) {
	_, url, err := c.CommentWithID(issueID, body)
	return url, err
}

// CommentWithID posts a comment on a Linear issue and returns its ID and URL.
func (c *LinearClient) CommentWithID(issueID, body string) (string, string, error) {
	if strings.TrimSpace(issueID) == "" {
		return "", "", fmt.Errorf("Linear issue 标识不能为空")
	}
	var resp struct {
		CommentCreate struct {
			Success bool `json:"success"`
			Comment *struct {
				ID  string `json:"id"`
				URL string `json:"url"`
			} `json:"comment"`
		} `json:"commentCreate"`
	}
	vars := map[string]any{
		"input": map[string]any{
			"issueId": issueID,
			"body":    body,
		},
	}
	if err := c.doJSON(mutationCommentCreate, vars, &resp); err != nil {
		return "", "", err
	}
	if !resp.CommentCreate.Success {
		return "", "", fmt.Errorf("Linear 评论失败（commentCreate 返回 success=false）")
	}
	if resp.CommentCreate.Comment != nil {
		return resp.CommentCreate.Comment.ID, resp.CommentCreate.Comment.URL, nil
	}
	return "", "", nil
}
