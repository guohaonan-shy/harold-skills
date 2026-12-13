//go:build linear_e2e

package issues_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

const (
	linearE2EKeyEnv       = "LINEAR_TEST_API_KEY"
	linearE2EWorkspaceKey = "harold980421"
	linearE2ETeamKey      = "DYNA"
	linearE2ETeamName     = "dyna-e2e"
	linearE2EStageIssue   = "[dyna-e2e] stage-transitions"
	linearE2EParentIssue  = "[dyna-e2e] parent-issue"
	linearE2EChildIssue   = "[dyna-e2e] child-issue"
	linearE2EInvalidUUID  = "00000000-0000-0000-0000-000000000000"
)

const linearE2ETracker = `# Issue tracker：Linear

## 团队

dyna-e2e（key ` + "`" + linearE2ETeamKey + "`" + `），issue 号形如 ` + "`" + linearE2ETeamKey + "-1`" + `。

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

func verifyLinearTestWorkspace(lc *issues.LinearClient) error {
	viewer, err := lc.Viewer()
	if err != nil {
		return fmt.Errorf("查询 Linear viewer 失败：%w", err)
	}
	if viewer.OrganizationURLKey != linearE2EWorkspaceKey {
		return fmt.Errorf("拒绝运行真 Linear 测试：当前 key 所属 workspace 为 %q，必须为 %q",
			viewer.OrganizationURLKey, linearE2EWorkspaceKey)
	}
	return nil
}

func TestLinearE2EWorkspaceGuard(t *testing.T) {
	wrongOrg := func(query string, _ map[string]any) ([]byte, error) {
		return []byte(`{"data":{"viewer":{"id":"u1","name":"Test","displayName":"test","email":"t@example.com","organization":{"urlKey":"other-workspace","name":"Other"}}}}`), nil
	}
	err := verifyLinearTestWorkspace(issues.NewLinearClient(wrongOrg))
	if err == nil {
		t.Fatal("expected workspace guard to reject non-harold980421 workspace")
	}
	if !strings.Contains(err.Error(), "other-workspace") || !strings.Contains(err.Error(), linearE2EWorkspaceKey) {
		t.Fatalf("unexpected guard error: %v", err)
	}

	rightOrg := func(query string, _ map[string]any) ([]byte, error) {
		return []byte(`{"data":{"viewer":{"id":"u1","name":"Test","displayName":"test","email":"t@example.com","organization":{"urlKey":"harold980421","name":"Harold980421"}}}}`), nil
	}
	if err := verifyLinearTestWorkspace(issues.NewLinearClient(rightOrg)); err != nil {
		t.Fatalf("expected workspace guard to accept %s, got: %v", linearE2EWorkspaceKey, err)
	}
}

type linearE2EEnv struct {
	do        issues.LinearGraphQL
	lc        *issues.LinearClient
	meta      *issues.LinearTeamMeta
	stageKey  string
	stageID   string
	parentKey string
	parentID  string
	childKey  string
	childID   string
}

func gqlDo(do issues.LinearGraphQL, query string, vars map[string]any, out any) error {
	raw, err := do(query, vars)
	if err != nil {
		return err
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("解析 GraphQL 响应失败：%w", err)
	}
	if len(env.Errors) > 0 {
		msgs := make([]string, 0, len(env.Errors))
		for _, e := range env.Errors {
			msgs = append(msgs, e.Message)
		}
		return fmt.Errorf("GraphQL 错误：%s", strings.Join(msgs, "；"))
	}
	if out != nil {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("解析 GraphQL data 失败：%w", err)
		}
	}
	return nil
}

func ensureLinearE2EEnv(t *testing.T, do issues.LinearGraphQL) *linearE2EEnv {
	t.Helper()
	lc := issues.NewLinearClient(do)

	// 1. Ensure test team exists.
	meta, err := lc.TeamMeta(linearE2ETeamKey)
	if err != nil {
		var created struct {
			TeamCreate struct {
				Success bool `json:"success"`
			} `json:"teamCreate"`
		}
		errCreate := gqlDo(do, `mutation($input: TeamCreateInput!) {
			teamCreate(input: $input) { success team { id key name } }
		}`, map[string]any{
			"input": map[string]any{
				"name": linearE2ETeamName,
				"key":  linearE2ETeamKey,
			},
		}, &created)
		if errCreate != nil || !created.TeamCreate.Success {
			t.Fatalf("创建测试团队 %s 失败（查询错误：%v；创建错误：%v）", linearE2ETeamKey, err, errCreate)
		}
		meta, err = lc.TeamMeta(linearE2ETeamKey)
		if err != nil {
			t.Fatalf("创建测试团队后读取元数据失败：%v", err)
		}
	}

	// 2. Ensure required workflow states exist.
	requiredStates := []struct {
		name  string
		stype string
		color string
	}{
		{"Backlog", "backlog", "#bec2c8"},
		{"Todo", "unstarted", "#e2e2e2"},
		{"In Progress", "started", "#f2c94c"},
		{"In Review", "started", "#5e6ad2"},
		{"Done", "completed", "#5e6ad2"},
		{"Canceled", "canceled", "#95a2b3"},
		{"Duplicate", "canceled", "#95a2b3"},
	}
	statesChanged := false
	for _, rs := range requiredStates {
		if _, ok := meta.StateByName(rs.name); ok {
			continue
		}
		var resp struct {
			WorkflowStateCreate struct {
				Success bool `json:"success"`
			} `json:"workflowStateCreate"`
		}
		if err := gqlDo(do, `mutation($input: WorkflowStateCreateInput!) {
			workflowStateCreate(input: $input) { success workflowState { id name type } }
		}`, map[string]any{
			"input": map[string]any{
				"teamId": meta.ID,
				"name":   rs.name,
				"type":   rs.stype,
				"color":  rs.color,
			},
		}, &resp); err != nil || !resp.WorkflowStateCreate.Success {
			t.Fatalf("创建状态 %q 失败：%v", rs.name, err)
		}
		statesChanged = true
	}

	// 3. Ensure single-select label group `idea-loop` and its child labels exist.
	var groupID string
	for _, l := range meta.Labels {
		if l.IsGroup && l.Name == "idea-loop" {
			groupID = l.ID
			break
		}
	}
	labelsChanged := false
	if groupID == "" {
		var resp struct {
			IssueLabelCreate struct {
				Success    bool `json:"success"`
				IssueLabel *struct {
					ID string `json:"id"`
				} `json:"issueLabel"`
			} `json:"issueLabelCreate"`
		}
		if err := gqlDo(do, `mutation($input: IssueLabelCreateInput!) {
			issueLabelCreate(input: $input) { success issueLabel { id name isGroup } }
		}`, map[string]any{
			"input": map[string]any{
				"teamId":  meta.ID,
				"name":    "idea-loop",
				"isGroup": true,
				"color":   "#5e6ad2",
			},
		}, &resp); err != nil || !resp.IssueLabelCreate.Success || resp.IssueLabelCreate.IssueLabel == nil {
			t.Fatalf("创建 label 组 idea-loop 失败：%v", err)
		}
		groupID = resp.IssueLabelCreate.IssueLabel.ID
		labelsChanged = true
	}

	requiredLabels := []struct {
		name  string
		color string
	}{
		{"triage", "#eb5757"},
		{"in-design", "#bb87fc"},
		{"coding", "#f2c94c"},
		{"in-review", "#26b5ce"},
		{"on-hold", "#95a2b3"},
	}
	for _, rl := range requiredLabels {
		if _, ok := meta.LabelByName(rl.name); ok {
			continue
		}
		var resp struct {
			IssueLabelCreate struct {
				Success bool `json:"success"`
			} `json:"issueLabelCreate"`
		}
		if err := gqlDo(do, `mutation($input: IssueLabelCreateInput!) {
			issueLabelCreate(input: $input) { success issueLabel { id name } }
		}`, map[string]any{
			"input": map[string]any{
				"teamId":   meta.ID,
				"name":     rl.name,
				"parentId": groupID,
				"color":    rl.color,
			},
		}, &resp); err != nil || !resp.IssueLabelCreate.Success {
			t.Fatalf("创建 label %q 失败：%v", rl.name, err)
		}
		labelsChanged = true
	}

	if statesChanged || labelsChanged {
		meta, err = lc.TeamMeta(linearE2ETeamKey)
		if err != nil {
			t.Fatalf("刷新团队元数据失败：%v", err)
		}
	}

	// 4. Ensure reusable fixed test issues exist (including closed ones so we never leak new issues).
	type existingIssue struct {
		ID         string `json:"id"`
		Identifier string `json:"identifier"`
		Title      string `json:"title"`
		Parent     *struct {
			ID string `json:"id"`
		} `json:"parent"`
	}
	var listResp struct {
		Issues struct {
			Nodes []existingIssue `json:"nodes"`
		} `json:"issues"`
	}
	if err := gqlDo(do, `query($teamKey: String!) {
		issues(first: 100, filter: { team: { key: { eq: $teamKey } } }) {
			nodes { id identifier title parent { id } }
		}
	}`, map[string]any{"teamKey": linearE2ETeamKey}, &listResp); err != nil {
		t.Fatalf("列出测试团队 issue 失败：%v", err)
	}

	byTitle := map[string]existingIssue{}
	for _, it := range listResp.Issues.Nodes {
		if _, exists := byTitle[it.Title]; !exists {
			byTitle[it.Title] = it
		}
	}

	createIssue := func(title, parentID string) existingIssue {
		input := map[string]any{
			"teamId": meta.ID,
			"title":  title,
		}
		if parentID != "" {
			input["parentId"] = parentID
		}
		var resp struct {
			IssueCreate struct {
				Success bool           `json:"success"`
				Issue   *existingIssue `json:"issue"`
			} `json:"issueCreate"`
		}
		if err := gqlDo(do, `mutation($input: IssueCreateInput!) {
			issueCreate(input: $input) { success issue { id identifier title parent { id } } }
		}`, map[string]any{"input": input}, &resp); err != nil || !resp.IssueCreate.Success || resp.IssueCreate.Issue == nil {
			t.Fatalf("创建固定测试 issue %q 失败：%v", title, err)
		}
		return *resp.IssueCreate.Issue
	}

	stageIssue, ok := byTitle[linearE2EStageIssue]
	if !ok {
		stageIssue = createIssue(linearE2EStageIssue, "")
	}
	parentIssue, ok := byTitle[linearE2EParentIssue]
	if !ok {
		parentIssue = createIssue(linearE2EParentIssue, "")
	}
	childIssue, ok := byTitle[linearE2EChildIssue]
	if !ok {
		childIssue = createIssue(linearE2EChildIssue, parentIssue.ID)
	} else if childIssue.Parent == nil || childIssue.Parent.ID != parentIssue.ID {
		var resp struct {
			IssueUpdate struct {
				Success bool `json:"success"`
			} `json:"issueUpdate"`
		}
		if err := gqlDo(do, `mutation($id: String!, $input: IssueUpdateInput!) {
			issueUpdate(id: $id, input: $input) { success }
		}`, map[string]any{
			"id":    childIssue.ID,
			"input": map[string]any{"parentId": parentIssue.ID},
		}, &resp); err != nil || !resp.IssueUpdate.Success {
			t.Fatalf("绑定子 issue %s 到父 issue %s 失败：%v", childIssue.Identifier, parentIssue.Identifier, err)
		}
	}

	return &linearE2EEnv{
		do:        do,
		lc:        lc,
		meta:      meta,
		stageKey:  stageIssue.Identifier,
		stageID:   stageIssue.ID,
		parentKey: parentIssue.Identifier,
		parentID:  parentIssue.ID,
		childKey:  childIssue.Identifier,
		childID:   childIssue.ID,
	}
}

func (e *linearE2EEnv) rawSetStateAndLabels(t *testing.T, issueID, stateName string, labelNames []string) {
	t.Helper()
	st, ok := e.meta.StateByName(stateName)
	if !ok {
		t.Fatalf("团队元数据里找不到状态 %q", stateName)
	}
	labelIDs := make([]string, 0, len(labelNames))
	for _, ln := range labelNames {
		lbl, ok := e.meta.LabelByName(ln)
		if !ok {
			t.Fatalf("团队元数据里找不到 label %q", ln)
		}
		labelIDs = append(labelIDs, lbl.ID)
	}
	var resp struct {
		IssueUpdate struct {
			Success bool `json:"success"`
		} `json:"issueUpdate"`
	}
	if err := gqlDo(e.do, `mutation($id: String!, $input: IssueUpdateInput!) {
		issueUpdate(id: $id, input: $input) { success }
	}`, map[string]any{
		"id": issueID,
		"input": map[string]any{
			"stateId":  st.ID,
			"labelIds": labelIDs,
		},
	}, &resp); err != nil || !resp.IssueUpdate.Success {
		t.Fatalf("直接更新 issue %s 到 %s + %v 失败：%v", issueID, stateName, labelNames, err)
	}
}

type emptyKeyring struct{}

func (emptyKeyring) Get(string, string) (string, error) { return "", issues.ErrSecretNotFound }
func (emptyKeyring) Set(string, string, string) error   { return nil }

func runLinearE2E(p project, apiKey string, gql issues.LinearGraphQL, argv ...string) result {
	f := newFake()
	return runIO(p, func(io *app.IO) {
		io.GH = func(string) issues.GH { return f.gh }
		io.Git = func(string) issues.GH { return func([]string) (string, error) { return "", nil } }
		io.Keyring = emptyKeyring{}
		baseEnv := io.Env
		io.Env = func(k string) string {
			if k == issues.LinearAPIKeyEnv {
				return apiKey
			}
			return baseEnv(k)
		}
		if gql != nil {
			io.LinearGraphQL = gql
		}
	}, append([]string{"issues"}, argv...)...)
}

func resetIssueStage(t *testing.T, p project, apiKey, stage, key, why string) {
	t.Helper()
	r := runLinearE2E(p, apiKey, nil, "set", p.docs, stage, key, "--repair", "--comment="+why)
	if r.code != 0 {
		t.Fatalf("reset %s to %s failed (code=%d): stdout=%s stderr=%s", key, stage, r.code, r.out, r.err)
	}
}

func parseShowJSON(t *testing.T, out string) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("解析 show JSON 失败：%v\nraw: %s", err, out)
	}
	return got
}

func TestLinearE2E(t *testing.T) {
	apiKey := strings.TrimSpace(os.Getenv(linearE2EKeyEnv))
	if apiKey == "" {
		t.Skipf("跳过真 Linear 端到端测试：未设置环境变量 %s", linearE2EKeyEnv)
	}

	do := issues.NewLinearHTTPClient(apiKey, "")
	lc := issues.NewLinearClient(do)
	if err := verifyLinearTestWorkspace(lc); err != nil {
		t.Fatal(err)
	}

	env := ensureLinearE2EEnv(t, do)
	p := docsWith(t, nil, str(linearE2ETracker), "")

	t.Run("1_normal_flip_in_progress_to_in_review", func(t *testing.T) {
		resetIssueStage(t, p, apiKey, "in-progress", env.stageKey, "e2e reset: normal flip")

		r := runLinearE2E(p, apiKey, nil, "set", p.docs, "in-review", env.stageKey)
		eq(t, r.code, 0, r.err)

		it, err := env.lc.Issue(env.stageKey)
		must(t, err)
		eq(t, it.StateName, "In Progress")
		labels := it.LabelNames()
		if !slices.Contains(labels, "in-review") {
			t.Fatalf("期望平台上有 in-review label，实际：%v", labels)
		}
		if slices.Contains(labels, "coding") {
			t.Fatalf("期望平台上已移除 coding label，实际：%v", labels)
		}

		sh := runLinearE2E(p, apiKey, nil, "show", p.docs, env.stageKey)
		eq(t, sh.code, 0, sh.err)
		got := parseShowJSON(t, sh.out)
		eq(t, got["state"], "in-review")
		eq(t, got["open"], true)
	})

	t.Run("2_single_write_failure_leaves_platform_unchanged", func(t *testing.T) {
		resetIssueStage(t, p, apiKey, "in-progress", env.stageKey, "e2e reset: atomic failure")

		inReviewLbl, ok := env.meta.LabelByName("in-review")
		if !ok {
			t.Fatal("团队元数据里找不到 in-review label")
		}
		updateSent := false
		injectedDo := func(query string, vars map[string]any) ([]byte, error) {
			if strings.Contains(query, "issueUpdate(") {
				updateSent = true
			}
			raw, err := do(query, vars)
			if err != nil {
				return nil, err
			}
			// Inject a nonexistent label ID for "in-review" in TeamMeta so ValidateAgainstTeam passes
			// and the real Linear API rejects the atomic issueUpdate mutation.
			if strings.Contains(query, "teams(") {
				replaced := strings.ReplaceAll(string(raw), inReviewLbl.ID, linearE2EInvalidUUID)
				return []byte(replaced), nil
			}
			return raw, nil
		}

		r := runLinearE2E(p, apiKey, injectedDo, "set", p.docs, "in-review", env.stageKey)
		if r.code == 0 {
			t.Fatalf("期望注入不存在的 label id 后命令报错，实际成功：stdout=%s", r.out)
		}
		if !updateSent {
			t.Fatalf("期望错误来自真 Linear 的 issueUpdate，而非本地提前拒绝：stderr=%s", r.err)
		}

		it, err := env.lc.Issue(env.stageKey)
		must(t, err)
		eq(t, it.StateName, "In Progress")
		labels := it.LabelNames()
		if !slices.Contains(labels, "coding") || slices.Contains(labels, "in-review") {
			t.Fatalf("单写失败后平台上 label 不应变化，实际：%v", labels)
		}
	})

	t.Run("3_rule_refusal_in_progress_to_todo", func(t *testing.T) {
		resetIssueStage(t, p, apiKey, "in-progress", env.stageKey, "e2e reset: rule refusal")

		r := runLinearE2E(p, apiKey, nil, "set", p.docs, "todo", env.stageKey)
		if r.code == 0 {
			t.Fatalf("期望 in-progress → todo 被拒绝，实际成功：stdout=%s", r.out)
		}
		mustMatch(t, `能翻成`, r.err)
		mustMatch(t, `in-review`, r.err)
		mustMatch(t, `canceled`, r.err)

		it, err := env.lc.Issue(env.stageKey)
		must(t, err)
		eq(t, it.StateName, "In Progress")
		labels := it.LabelNames()
		if !slices.Contains(labels, "coding") {
			t.Fatalf("规则拒绝后平台不应变化，实际：%v", labels)
		}
	})

	t.Run("4_mismatch_and_repair", func(t *testing.T) {
		resetIssueStage(t, p, apiKey, "in-progress", env.stageKey, "e2e reset: mismatch")
		env.rawSetStateAndLabels(t, env.stageID, "Todo", []string{"in-review"})

		sh := runLinearE2E(p, apiKey, nil, "show", p.docs, env.stageKey)
		eq(t, sh.code, 0, sh.err)
		got := parseShowJSON(t, sh.out)
		eq(t, got["state"], "mismatch")
		eq(t, got["actualState"], "Todo")
		rawLabels, ok := got["actualLabels"].([]any)
		if !ok || len(rawLabels) != 1 || rawLabels[0] != "in-review" {
			t.Fatalf("期望 actualLabels=[in-review]，实际：%v", got["actualLabels"])
		}

		refuse := runLinearE2E(p, apiKey, nil, "set", p.docs, "in-progress", env.stageKey)
		if refuse.code == 0 {
			t.Fatalf("期望 mismatch 上不带 --repair 的 set 拒绝，实际成功：stdout=%s", refuse.out)
		}
		mustMatch(t, `mismatch`, refuse.err)
		mustMatch(t, `--repair`, refuse.err)

		repaired := runLinearE2E(p, apiKey, nil, "set", p.docs, "in-progress", env.stageKey, "--repair", "--comment=e2e repair mismatch")
		eq(t, repaired.code, 0, repaired.err)

		it, err := env.lc.Issue(env.stageKey)
		must(t, err)
		eq(t, it.StateName, "In Progress")
		labels := it.LabelNames()
		if !slices.Contains(labels, "coding") || slices.Contains(labels, "in-review") {
			t.Fatalf("--repair 后应为 In Progress + coding，实际：%v", labels)
		}
	})

	t.Run("5_integration_automation_combinations", func(t *testing.T) {
		resetIssueStage(t, p, apiKey, "in-progress", env.stageKey, "e2e reset: integration combos")

		env.rawSetStateAndLabels(t, env.stageID, "In Review", []string{"in-review"})
		sh1 := runLinearE2E(p, apiKey, nil, "show", p.docs, env.stageKey)
		eq(t, sh1.code, 0, sh1.err)
		got1 := parseShowJSON(t, sh1.out)
		eq(t, got1["state"], "in-review")
		eq(t, got1["open"], true)

		env.rawSetStateAndLabels(t, env.stageID, "Done", []string{"in-review"})
		sh2 := runLinearE2E(p, apiKey, nil, "show", p.docs, env.stageKey)
		eq(t, sh2.code, 0, sh2.err)
		got2 := parseShowJSON(t, sh2.out)
		eq(t, got2["state"], "done")
		eq(t, got2["open"], false)
	})

	t.Run("6_parent_issue_auto_detection", func(t *testing.T) {
		resetIssueStage(t, p, apiKey, "triage", env.parentKey, "e2e reset: parent")
		resetIssueStage(t, p, apiKey, "triage", env.childKey, "e2e reset: child")

		r := runLinearE2E(p, apiKey, nil, "check", p.docs, "in-design", env.parentKey)
		if r.code == 0 {
			t.Fatalf("期望父 issue 翻 in-design 被拒绝，实际成功：stdout=%s", r.out)
		}
		mustMatch(t, `父 issue|in-progress`, r.err)
	})
}
