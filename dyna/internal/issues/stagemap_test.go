package issues

import (
	"reflect"
	"strings"
	"testing"
)

const faLikeLinearTracker = `# Issue tracker：Linear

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

func TestStageMapParseLinearNewFormat(t *testing.T) {
	sm, err := ParseStageMap(faLikeLinearTracker)
	if err != nil {
		t.Fatalf("ParseStageMap failed: %v", err)
	}
	if sm.Platform != "linear" {
		t.Fatalf("Platform = %q, want linear", sm.Platform)
	}
	if got := sm.Rules["backlog"].Write; got != (PlatformExpr{State: "Backlog", Label: ""}) {
		t.Errorf("backlog Write = %+v", got)
	}
	if got := sm.Rules["in-progress"].Write; got != (PlatformExpr{State: "In Progress", Label: "coding"}) {
		t.Errorf("in-progress Write = %+v", got)
	}
	if got := sm.Rules["in-review"].Write; got != (PlatformExpr{State: "In Progress", Label: "in-review"}) {
		t.Errorf("in-review Write = %+v", got)
	}
	if got := sm.Rules["in-review"].Also; !reflect.DeepEqual(got, []PlatformExpr{{State: "In Review", Label: "in-review"}}) {
		t.Errorf("in-review Also = %+v", got)
	}
	if got := sm.Rules["canceled"].Also; !reflect.DeepEqual(got, []PlatformExpr{{State: "Duplicate", Label: ""}}) {
		t.Errorf("canceled Also = %+v", got)
	}
	for _, wantLabel := range []string{"triage", "in-design", "coding", "in-review"} {
		if !sm.ManagedLabels[wantLabel] {
			t.Errorf("ManagedLabels missing %q: %v", wantLabel, sm.ManagedLabels)
		}
	}
}

func TestStageMapParseUnusedAndLegacySkipTriage(t *testing.T) {
	md := `# Issue tracker：Linear

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | 不用 | |
| in-design | 不用 | |
| todo | Todo + 无 | |
| in-progress | In Progress + coding | |
| in-review | In Review + 无 | |
| done | Done + 无 | |
| canceled | Canceled + 无 | |
`
	sm, err := ParseStageMap(md)
	if err != nil {
		t.Fatalf("ParseStageMap failed: %v", err)
	}
	if !sm.Rules["triage"].Unused || !sm.Rules["in-design"].Unused {
		t.Fatalf("expected triage and in-design unused, got triage=%v in-design=%v", sm.Rules["triage"].Unused, sm.Rules["in-design"].Unused)
	}
	if !SkipsTriage(md) {
		t.Fatalf("SkipsTriage should be true when triage is marked 不用")
	}

	ghLegacy := "# Issue tracker：GitHub\n\ntriage：跳过\n"
	smGH, err := ParseStageMap(ghLegacy)
	if err != nil {
		t.Fatalf("ParseStageMap(ghLegacy) failed: %v", err)
	}
	if smGH.Platform != "github" {
		t.Fatalf("Platform = %q, want github", smGH.Platform)
	}
	if !smGH.Rules["triage"].Unused || !smGH.Rules["in-design"].Unused {
		t.Fatalf("legacy triage：跳过 should mark triage and in-design unused")
	}
}

func TestStageMapDefaultGitHubWhenNoTable(t *testing.T) {
	for _, md := range []string{"", "# Issue tracker：GitHub\n\n## 状态\n\n| 状态 | 说明 |\n|---|---|\n| todo | 准备好了 |\n"} {
		sm, err := ParseStageMap(md)
		if err != nil {
			t.Fatalf("ParseStageMap(%q) failed: %v", md, err)
		}
		if sm.Platform != "github" {
			t.Errorf("Platform = %q, want github", sm.Platform)
		}
		if sm.Rules["backlog"].Write != (PlatformExpr{State: "open", Label: ""}) {
			t.Errorf("backlog = %+v", sm.Rules["backlog"].Write)
		}
		if sm.Rules["in-progress"].Write != (PlatformExpr{State: "open", Label: "status:in-progress"}) {
			t.Errorf("in-progress = %+v", sm.Rules["in-progress"].Write)
		}
		if sm.Rules["done"].Write != (PlatformExpr{State: "completed", Label: ""}) {
			t.Errorf("done = %+v", sm.Rules["done"].Write)
		}
		if sm.Rules["canceled"].Write != (PlatformExpr{State: "not_planned", Label: ""}) {
			t.Errorf("canceled = %+v", sm.Rules["canceled"].Write)
		}
	}
}

func TestStageMapValidationDetectsConflictsAndNamesStagesAndLines(t *testing.T) {
	conflictWrite := `# Issue tracker：Linear

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | Backlog + triage | |
| in-design | Backlog + triage | |
| todo | Todo + 无 | |
| in-progress | In Progress + coding | |
| in-review | In Review + 无 | |
| done | Done + 无 | |
| canceled | Canceled + 无 | |
`
	_, err := ParseStageMap(conflictWrite)
	if err == nil {
		t.Fatal("expected conflict error for overlapping Write")
	}
	for _, want := range []string{"triage", "in-design", "第"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err.Error(), want)
		}
	}

	conflictAlso := `# Issue tracker：Linear

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | Backlog + triage | |
| in-design | Backlog + in-design | |
| todo | Todo + 无 | |
| in-progress | In Progress + coding | In Progress + in-review |
| in-review | In Progress + in-review | |
| done | Done + 无 | |
| canceled | Canceled + 无 | |
`
	_, err = ParseStageMap(conflictAlso)
	if err == nil {
		t.Fatal("expected conflict error for Write vs Also overlap")
	}
	for _, want := range []string{"in-progress", "in-review", "第"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err.Error(), want)
		}
	}

	conflictClosed := `# Issue tracker：Linear

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | Backlog + triage | |
| in-design | 不用 | |
| todo | Todo + 无 | |
| in-progress | In Progress + coding | |
| in-review | Done + in-review | |
| done | Done + 无 | |
| canceled | Canceled + 无 | |
`
	_, err = ParseStageMap(conflictClosed)
	if err == nil {
		t.Fatal("expected conflict error when open stage uses closed stage's state")
	}
	for _, want := range []string{"in-review", "done"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err.Error(), want)
		}
	}
}

func TestStageMapMatchLinearAndGitHub(t *testing.T) {
	sm, err := ParseStageMap(faLikeLinearTracker)
	if err != nil {
		t.Fatalf("ParseStageMap failed: %v", err)
	}
	cases := []struct {
		name   string
		state  string
		labels []string
		want   string
	}{
		{"write hit without stage label", "Backlog", []string{"Bug", "backend"}, "backlog"},
		{"write hit with stage label", "In Progress", []string{"Bug", "coding"}, "in-progress"},
		{"write hit in-review", "In Progress", []string{"in-review"}, "in-review"},
		{"also hit in-review", "In Review", []string{"in-review", "Bug"}, "in-review"},
		{"done ignores label", "Done", []string{"in-review", "Bug"}, "done"},
		{"canceled ignores label", "Canceled", []string{"coding"}, "canceled"},
		{"also canceled duplicate ignores label", "Duplicate", []string{"in-review"}, "canceled"},
		{"mismatch out-of-table combo", "Todo", []string{"in-review"}, StageMismatch},
		{"mismatch missing required stage label", "In Progress", []string{"Bug"}, StageMismatch},
		{"mismatch two stage labels", "In Progress", []string{"coding", "in-review"}, StageMismatch},
	}
	for _, tc := range cases {
		got := sm.Match(tc.state, tc.labels)
		if got.Stage != tc.want {
			t.Errorf("%s: Match(%q, %v).Stage = %q, want %q", tc.name, tc.state, tc.labels, got.Stage, tc.want)
		}
		if got.ActualState != tc.state || !reflect.DeepEqual(got.ActualLabels, tc.labels) {
			t.Errorf("%s: actuals = (%q, %v), want (%q, %v)", tc.name, got.ActualState, got.ActualLabels, tc.state, tc.labels)
		}
	}

	gh := DefaultGitHubStageMap(false)
	if m := gh.MatchGitHub([]string{"kind:bug", "status:in-review"}, true, ""); m.Stage != "in-review" {
		t.Errorf("gh open in-review = %+v", m)
	}
	if m := gh.MatchGitHub([]string{"kind:bug"}, true, ""); m.Stage != "backlog" {
		t.Errorf("gh open backlog = %+v", m)
	}
	if m := gh.MatchGitHub([]string{"status:in-review"}, false, "completed"); m.Stage != "done" {
		t.Errorf("gh closed done ignores label = %+v", m)
	}
	if m := gh.MatchGitHub([]string{"status:todo"}, false, "not_planned"); m.Stage != "canceled" {
		t.Errorf("gh closed canceled ignores label = %+v", m)
	}
	if m := gh.MatchGitHub([]string{"status:todo", "status:in-progress"}, true, ""); m.Stage != StageMismatch {
		t.Errorf("gh two status labels should mismatch, got %+v", m)
	}
}

func TestStageMapPlanWrite(t *testing.T) {
	sm, err := ParseStageMap(faLikeLinearTracker)
	if err != nil {
		t.Fatalf("ParseStageMap failed: %v", err)
	}
	p, err := sm.PlanWrite("in-review", []string{"Bug", "coding"})
	if err != nil {
		t.Fatalf("PlanWrite(in-review): %v", err)
	}
	if p.State != "In Progress" || p.Label != "in-review" || p.Close {
		t.Errorf("unexpected plan: %+v", p)
	}
	if !reflect.DeepEqual(p.RemoveLabels, []string{"coding"}) {
		t.Errorf("RemoveLabels = %v, want [coding]", p.RemoveLabels)
	}
	if !reflect.DeepEqual(p.FinalLabels, []string{"Bug", "in-review"}) {
		t.Errorf("FinalLabels = %v, want [Bug in-review]", p.FinalLabels)
	}

	pTodo, err := sm.PlanWrite("todo", []string{"Bug", "coding"})
	if err != nil {
		t.Fatalf("PlanWrite(todo): %v", err)
	}
	if pTodo.State != "Todo" || pTodo.Label != "" || !reflect.DeepEqual(pTodo.RemoveLabels, []string{"coding"}) || !reflect.DeepEqual(pTodo.FinalLabels, []string{"Bug"}) {
		t.Errorf("unexpected todo plan: %+v", pTodo)
	}

	gh := DefaultGitHubStageMap(false)
	pGH, err := gh.PlanWrite("in-progress", []string{"kind:bug", "priority:P1", "status:todo"})
	if err != nil {
		t.Fatalf("gh PlanWrite(in-progress): %v", err)
	}
	if pGH.Close || pGH.Label != "status:in-progress" || !reflect.DeepEqual(pGH.FinalLabels, []string{"kind:bug", "priority:P1", "status:in-progress"}) {
		t.Errorf("unexpected gh plan: %+v", pGH)
	}

	pDone, err := gh.PlanWrite("done", []string{"kind:bug", "status:in-review"})
	if err != nil {
		t.Fatalf("gh PlanWrite(done): %v", err)
	}
	if !pDone.Close || pDone.State != "completed" || pDone.Label != "" || !reflect.DeepEqual(pDone.FinalLabels, []string{"kind:bug"}) {
		t.Errorf("unexpected gh done plan: %+v", pDone)
	}
}

func TestStageMapParseLegacyLinearAndNewGitHubTable(t *testing.T) {
	legacyLinear := `# Issue tracker：Linear

## 状态

| 状态 | Linear 上 | 谁翻 |
|---|---|---|
| backlog | Backlog | 分拣 |
| triage | — | 分拣 |
| in-design | — | 设计 |
| todo | Todo | 调度 |
| in-progress | In Progress | 会话 |
| in-review | In Review | 集成 |
| done | Done | 集成 |
| canceled | Canceled、Duplicate | 会话 |

triage：跳过
`
	sm, err := ParseStageMap(legacyLinear)
	if err != nil {
		t.Fatalf("ParseStageMap(legacyLinear): %v", err)
	}
	if !sm.Rules["triage"].Unused || !sm.Rules["in-design"].Unused {
		t.Errorf("legacy linear unused stages not detected")
	}
	if sm.Match("Duplicate", nil).Stage != "canceled" {
		t.Errorf("legacy linear Duplicate should match canceled")
	}

	newGH := `# Issue tracker：GitHub

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | 无 | |
| triage | 不用 | |
| in-design | 不用 | |
| todo | status:todo | |
| in-progress | status:in-progress | |
| in-review | status:in-review | |
| done | completed | |
| canceled | not_planned | |
`
	smGH, err := ParseStageMap(newGH)
	if err != nil {
		t.Fatalf("ParseStageMap(newGH): %v", err)
	}
	if !smGH.Rules["triage"].Unused || smGH.Rules["todo"].Write.Label != "status:todo" {
		t.Errorf("unexpected newGH map: %+v", smGH.Rules)
	}
}

const linearLocalStageTracker = `# Issue tracker：Linear

## 团队

- 团队：Demo，key ` + "`FA`" + `

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | ` + "`Backlog + 本地`" + ` | |
| in-design | Backlog　+　Local | |
| todo | Todo + 无 | |
| in-progress | In Progress + 无 | |
| in-review | In Review + 无 | |
| done | Done + 无 | |
| canceled | Canceled + 无 | Duplicate |
`

func TestStageMapLocalStageParseAndValidate(t *testing.T) {
	sm, err := ParseStageMap(linearLocalStageTracker)
	if err != nil {
		t.Fatalf("ParseStageMap(linearLocalStageTracker): %v", err)
	}
	if !sm.Rules["triage"].Write.Local || sm.Rules["triage"].Write.State != "Backlog" || sm.Rules["triage"].Write.Label != "" {
		t.Fatalf("triage rule = %+v, want Backlog + Local", sm.Rules["triage"].Write)
	}
	if got := sm.Rules["triage"].Write.String(); got != "Backlog + 本地" {
		t.Errorf("triage String() = %q, want %q", got, "Backlog + 本地")
	}
	if !sm.Rules["in-design"].Write.Local || sm.Rules["in-design"].Write.State != "Backlog" || sm.Rules["in-design"].Write.Label != "" {
		t.Fatalf("in-design rule = %+v, want Backlog + Local", sm.Rules["in-design"].Write)
	}
	if !sm.IsLocalStage("triage") || !sm.IsLocalStage("in-design") || sm.IsLocalStage("backlog") || sm.IsLocalStage("todo") {
		t.Errorf("unexpected IsLocalStage results")
	}
	if len(sm.ManagedLabels) != 0 {
		t.Errorf("ManagedLabels = %v, want empty", sm.ManagedLabels)
	}

	meta := &LinearTeamMeta{
		Key: "FA",
		States: []LinearState{
			{ID: "s-backlog", Name: "Backlog", Type: "backlog"},
			{ID: "s-todo", Name: "Todo", Type: "unstarted"},
			{ID: "s-prog", Name: "In Progress", Type: "started"},
			{ID: "s-rev", Name: "In Review", Type: "started"},
			{ID: "s-done", Name: "Done", Type: "completed"},
			{ID: "s-can", Name: "Canceled", Type: "canceled"},
			{ID: "s-dup", Name: "Duplicate", Type: "canceled"},
		},
	}
	if err := sm.ValidateAgainstTeam(meta); err != nil {
		t.Fatalf("ValidateAgainstTeam should succeed for 7-state team without labels: %v", err)
	}

	missingStateMeta := &LinearTeamMeta{
		Key:    "FA",
		States: meta.States[1:],
	}
	if err := sm.ValidateAgainstTeam(missingStateMeta); err == nil || !strings.Contains(err.Error(), "Backlog") {
		t.Fatalf("expected missing anchored state error, got: %v", err)
	}
}

func TestStageMapLocalStageRejectsIllegalConfigs(t *testing.T) {
	cases := []struct {
		name string
		md   string
	}{
		{
			name: "github open stage with local",
			md: `# Issue tracker：GitHub

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | 无 | |
| triage | open + 本地 | |
| in-design | status:in-design | |
| todo | status:todo | |
| in-progress | status:in-progress | |
| in-review | status:in-review | |
| done | completed | |
| canceled | not_planned | |
`,
		},
		{
			name: "github closed stage with local",
			md: `# Issue tracker：GitHub

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | 无 | |
| triage | status:triage | |
| in-design | status:in-design | |
| todo | status:todo | |
| in-progress | status:in-progress | |
| in-review | status:in-review | |
| done | completed + 本地 | |
| canceled | not_planned | |
`,
		},
		{
			name: "linear closed stage with local",
			md: `# Issue tracker：Linear

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | Backlog + 本地 | |
| in-design | Backlog + 本地 | |
| todo | Todo + 无 | |
| in-progress | In Progress + 无 | |
| in-review | In Review + 无 | |
| done | Done + 本地 | |
| canceled | Canceled + 无 | |
`,
		},
		{
			name: "linear also column with local",
			md: `# Issue tracker：Linear

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | Triage + 无 | Backlog + 本地 |
| in-design | Backlog + 本地 | |
| todo | Todo + 无 | |
| in-progress | In Progress + 无 | |
| in-review | In Review + 无 | |
| done | Done + 无 | |
| canceled | Canceled + 无 | |
`,
		},
		{
			name: "linear local anchored on closed state",
			md: `# Issue tracker：Linear

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | Done + 本地 | |
| in-design | Backlog + 本地 | |
| todo | Todo + 无 | |
| in-progress | In Progress + 无 | |
| in-review | In Review + 无 | |
| done | Done + 无 | |
| canceled | Canceled + 无 | |
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseStageMap(tc.md); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestStageMapMatchWithLocalAndDrift(t *testing.T) {
	sm, err := ParseStageMap(linearLocalStageTracker)
	if err != nil {
		t.Fatalf("ParseStageMap: %v", err)
	}
	cases := []struct {
		name   string
		state  string
		labels []string
		local  string
		want   string
	}{
		{"backlog without local", "Backlog", []string{"Bug"}, "", "backlog"},
		{"backlog with leftover unmanaged label", "Backlog", []string{"coding", "Bug"}, "", "backlog"},
		{"local triage hit", "Backlog", []string{"coding"}, "triage", "triage"},
		{"local in-design hit", "Backlog", nil, "in-design", "in-design"},
		{"drift to in-progress auto-heals", "In Progress", nil, "triage", "in-progress"},
		{"drift to todo auto-heals", "Todo", nil, "in-design", "todo"},
		{"drift to done ignores local", "Done", nil, "triage", "done"},
		{"drift to canceled duplicate ignores local", "Duplicate", nil, "triage", "canceled"},
		{"stale non-local stage ignored", "Backlog", nil, "todo", "backlog"},
		{"unknown local stage ignored", "Backlog", nil, "nonexistent", "backlog"},
	}
	for _, tc := range cases {
		got := sm.MatchWithLocal(tc.state, tc.labels, tc.local)
		if got.Stage != tc.want {
			t.Errorf("%s: MatchWithLocal(%q, %v, %q) = %q, want %q", tc.name, tc.state, tc.labels, tc.local, got.Stage, tc.want)
		}
	}

	plan, err := sm.PlanWrite("triage", []string{"Bug"})
	if err != nil {
		t.Fatalf("PlanWrite(triage): %v", err)
	}
	if plan.State != "Backlog" || plan.Label != "" || !plan.Local || plan.Close {
		t.Errorf("PlanWrite(triage) = %+v", plan)
	}

	hybridTracker := `# Issue tracker：Linear

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | Backlog + 本地 | |
| in-design | Backlog + design | |
| todo | Todo + 无 | |
| in-progress | In Progress + 无 | |
| in-review | In Review + 无 | |
| done | Done + 无 | |
| canceled | Canceled + 无 | |
`
	smHybrid, err := ParseStageMap(hybridTracker)
	if err != nil {
		t.Fatalf("ParseStageMap(hybrid): %v", err)
	}
	if got := smHybrid.MatchWithLocal("Backlog", []string{"design"}, "triage"); got.Stage != "in-design" {
		t.Errorf("managed label should override local stage, got %+v", got)
	}
}
