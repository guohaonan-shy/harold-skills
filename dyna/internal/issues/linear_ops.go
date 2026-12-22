package issues

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

func matchLinearStage(sm *StageMap, docs, issueKey, stateName string, labels []string) (StageMatch, error) {
	localStage, err := ReadLocalStage(docs, issueKey)
	if err != nil {
		return StageMatch{}, err
	}
	return sm.MatchWithLocal(stateName, labels, localStage), nil
}

func syncLocalStage(sm *StageMap, docs, issueKey, targetStage string) error {
	localStage := ""
	if sm.IsLocalStage(targetStage) {
		localStage = targetStage
	}
	return WriteLocalStage(docs, issueKey, localStage)
}

func formatLabels(labels []string) string {
	if len(labels) == 0 {
		return "无"
	}
	return strings.Join(labels, "、")
}

// LinearShow reads a Linear issue, resolves its stage via the project's StageMap, and gathers its PRs, spec and branch.
// When the platform state+label combination does not match any rule in StageMap, State is StageMismatch ("mismatch")
// and ActualState / ActualLabels carry the raw platform values.
func LinearShow(lc *LinearClient, gh GH, docs string, r spec.IssueRef, git GH, repo string) (Shown, error) {
	if !r.IsKey() {
		return Shown{}, fmt.Errorf("Linear issue 号应为 KEY-123 形式（给的是「%s」）", r.String())
	}
	sm, err := ReadStageMap(docs)
	if err != nil {
		return Shown{}, err
	}
	it, err := lc.Issue(r.Key)
	if err != nil {
		return Shown{}, err
	}
	key := it.Identifier
	if key == "" {
		key = r.Key
	}
	match, err := matchLinearStage(sm, docs, key, it.StateName, it.LabelNames())
	if err != nil {
		return Shown{}, err
	}

	slug, _, hasSpec := SpecFor(docs, r)
	var specSlug *string
	if hasSpec {
		specSlug = &slug
	}
	var branch *string
	if git != nil {
		if b := branchesOf(git, r.String()); len(b) > 0 {
			branch = &b[0]
		}
	}
	prs, _, err := prsFor(gh, docs, r, "", repo)
	if err != nil {
		return Shown{}, err
	}

	var parentRef spec.IssueRef
	if it.ParentKey != "" {
		parentRef = spec.IssueRef{Key: it.ParentKey}
	}
	baseBranch, err := resolveIssueBaseBranch(gh, docs, "", repo, parentRef, "", nil)
	if err != nil {
		return Shown{}, err
	}

	numVal := it.Identifier
	if numVal == "" {
		numVal = r.Key
	}
	title := it.Title
	state := match.Stage
	open := !isLinearStateClosed(it.StateType)

	out := Shown{
		Number:     numVal,
		Title:      &title,
		State:      &state,
		Open:       &open,
		Categories: []string{},
		PRs:        showPRs(prs),
		Spec:       specSlug,
		Branch:     branch,
		BaseBranch: baseBranch,
	}
	if match.Stage == StageMismatch {
		actualState := match.ActualState
		actualLabels := match.ActualLabels
		if actualLabels == nil {
			actualLabels = []string{}
		}
		out.ActualState = &actualState
		out.ActualLabels = &actualLabels
	}
	return out, nil
}

type linearFlip struct {
	issue   LinearIssue
	cur     string
	match   StageMatch
	prs     []PR
	notices []string
}

func mismatchRefusal(label string, match StageMatch) error {
	return fmt.Errorf("%s 现在的状态组合（状态「%s」，label：%s）不在项目阶段对照表里（%s）：先用 dyna issues set <docs> <阶段> %s --repair --comment=<原因> 明确写成某个阶段",
		label, match.ActualState, formatLabels(match.ActualLabels), StageMismatch, label)
}

func checkLinearFlip(lc *LinearClient, gh GH, sm *StageMap, docs, targetStage string, r spec.IssueRef, o FlipOpts) (linearFlip, error) {
	var f linearFlip
	if !r.IsKey() {
		return f, fmt.Errorf("Linear issue 号应为 KEY-123 形式（给的是「%s」）", r.String())
	}
	if !contains(States, targetStage) {
		return f, fmt.Errorf("%s：「%s」不是 issue 的状态（%s）", r.Label(), targetStage, strings.Join(States, " / "))
	}
	it, err := lc.Issue(r.Key)
	if err != nil {
		return f, err
	}
	f.issue = it
	key := it.Identifier
	if key == "" {
		key = r.Key
	}
	f.match, err = matchLinearStage(sm, docs, key, it.StateName, it.LabelNames())
	if err != nil {
		return f, err
	}
	f.cur = f.match.Stage

	actualParent := it.SubTotal > 0
	if o.From != nil && *o.From != f.cur {
		f.notices = append(f.notices, fmt.Sprintf("提示：--from=%s 与 Linear 实际阶段「%s」不一致，已以平台为准（--from 将在下个版本移除）", *o.From, f.cur))
	}
	if o.ParentSet && o.Parent != actualParent {
		f.notices = append(f.notices, fmt.Sprintf("提示：--parent=%v 与 Linear 实际父子关系（是否父 issue：%v）不一致，已以平台为准（--parent 将在下个版本移除）", o.Parent, actualParent))
	}

	if o.Repair {
		if strings.TrimSpace(o.Comment) == "" {
			return f, fmt.Errorf("%s：--repair 必须带 --comment 写明修复原因", r.Label())
		}
		if rule, ok := sm.Rules[targetStage]; !ok || rule.Unused {
			return f, fmt.Errorf("%s：项目对照表把阶段「%s」标为不用", r.Label(), targetStage)
		}
		if err := checkHandoff(docs, f.cur, targetStage, repos.IsTable(ReadTracker(docs))); err != nil {
			return f, err
		}
		return f, nil
	}

	if f.cur == StageMismatch {
		return f, mismatchRefusal(r.Label(), f.match)
	}
	if isLinearStateClosed(it.StateType) || f.cur == "done" || f.cur == "canceled" {
		return f, fmt.Errorf("%s 已关闭（%s），done / canceled 之后不再翻；重开是人的事", r.Label(), f.cur)
	}

	tracker := ReadTracker(docs)
	multi := repos.IsTable(tracker)
	if (targetStage == "done" || (targetStage == "in-review" && multi)) && (o.Repo != "" || multi) {
		prs, _, err := prsFor(gh, docs, r, "", o.Repo)
		if err != nil {
			return f, err
		}
		if it.ParentKey != "" {
			markParentPRs(prs, spec.IssueRef{Key: it.ParentKey}, "")
		}
		f.prs = prs
	}
	t := Transition{
		PRs:        f.prs,
		Comment:    o.Comment,
		SkipDesign: o.SkipDesign,
		SkipTriage: SkipsTriage(tracker),
		MultiRepo:  multi,
		Sub:        it.ParentID != "" || it.ParentKey != "",
		Parent:     actualParent,
		OpenSubs:   it.SubOpen,
	}
	if _, md, ok := SpecFor(docs, r); ok {
		t.Spec = &md
	}
	if why := TransitionError(f.cur, targetStage, t); why != "" {
		return f, fmt.Errorf("%s：%s", r.Label(), why)
	}
	if err := checkHandoff(docs, f.cur, targetStage, multi); err != nil {
		return f, err
	}
	if targetStage == "done" && t.Parent && t.OpenSubs == 0 && !hasOpenPR(f.prs) {
		unmerged, multi, err := unmergedParentBranches(gh, docs, r.Key, o.Repo, nil)
		if err != nil {
			return f, err
		}
		if len(unmerged) > 0 {
			return f, fmt.Errorf("%s", formatUnmergedParentRefusal(r.Label(), unmerged, multi))
		}
	}
	if rule, ok := sm.Rules[targetStage]; !ok || rule.Unused {
		return f, fmt.Errorf("%s：项目对照表把阶段「%s」标为不用", r.Label(), targetStage)
	}
	return f, nil
}

// LinearCheck verifies whether a Linear issue may transition to targetStage by reading its actual stage,
// parent/child hierarchy and open sub-issues from Linear. Transitional --from and --parent flags are compared
// against the platform state and emit notices when inconsistent, without failing.
func LinearCheck(lc *LinearClient, gh GH, docs, targetStage string, r spec.IssueRef, o FlipOpts) ([]string, error) {
	sm, err := ReadStageMap(docs)
	if err != nil {
		return nil, err
	}
	f, err := checkLinearFlip(lc, gh, sm, docs, targetStage, r, o)
	if err != nil {
		return f.notices, err
	}
	lines := append([]string{}, f.notices...)
	lines = append(lines, fmt.Sprintf("%s: %s → %s 可以翻", r.Label(), f.cur, targetStage))
	return lines, nil
}

// LinearSet validates every Linear issue against the project's StageMap (including online team metadata validation),
// transition rules, spec and PRs before writing any of them. Once every issue passes, each is updated in a single
// issueUpdate mutation; comments are posted after the stage update succeeds.
func LinearSet(lc *LinearClient, gh GH, docs, targetStage string, refs []spec.IssueRef, o FlipOpts) ([]string, error) {
	if o.Supersede && strings.TrimSpace(o.Comment) == "" {
		return nil, fmt.Errorf("--supersede 必须配合 --comment 使用（没有发新评论，不能替代旧评论；若只要清理旧评论请用 dyna issues clean）")
	}
	o.From = nil
	o.ParentSet = false
	tracker := ReadTracker(docs)
	sm, err := ParseStageMap(tracker)
	if err != nil {
		return nil, err
	}
	teamKey, err := LinearTeamKey(tracker)
	if err != nil {
		return nil, err
	}
	meta, err := lc.TeamMeta(teamKey)
	if err != nil {
		return nil, err
	}
	if err := sm.ValidateAgainstTeam(meta); err != nil {
		return nil, err
	}

	flips := make([]linearFlip, 0, len(refs))
	for _, r := range refs {
		f, err := checkLinearFlip(lc, gh, sm, docs, targetStage, r, o)
		if err != nil {
			return nil, err
		}
		if _, _, err := PlanLinearStageUpdate(sm, meta, f.issue, targetStage); err != nil {
			return nil, fmt.Errorf("%s：%w", r.Label(), err)
		}
		flips = append(flips, f)
	}

	var lines []string
	for _, f := range flips {
		key := f.issue.Identifier
		if key == "" {
			key = f.issue.ID
		}
		if err := lc.SetStage(sm, meta, f.issue, targetStage); err != nil {
			return lines, fmt.Errorf("写入 %s 到阶段「%s」失败（平台状态与 label 未变，重跑同一条命令可继续）：%w", key, targetStage, err)
		}
		if err := syncLocalStage(sm, docs, key, targetStage); err != nil {
			return lines, fmt.Errorf("%s 平台状态已更新，但写入本地阶段失败：%w", key, err)
		}
		commentBody := strings.TrimSpace(o.Comment)
		newCommentID := ""
		if commentBody != "" {
			var err error
			newCommentID, _, err = lc.CommentWithID(f.issue.ID, commentBody)
			if err != nil {
				return lines, fmt.Errorf("%s 状态已翻好，评论没发出：%w（请补发评论）", key, err)
			}
			if err := RecordComment(docs, key, newCommentID, ""); err != nil {
				return lines, fmt.Errorf("%s 评论已发出，但写入评论索引失败：%w", key, err)
			}
		}
		lines = append(lines, fmt.Sprintf("%s: %s → %s", key, f.cur, targetStage))
		if o.Supersede {
			if _, err := SupersedeLinearComments(lc, docs, key, newCommentID); err != nil {
				return lines, err
			}
		}
	}
	return lines, nil
}

// LinearListedIssue is one row of `list` on a Linear project.
type LinearListedIssue struct {
	Number    string   `json:"number"`
	Title     string   `json:"title"`
	Assignees []string `json:"assignees"`
	Parent    *string  `json:"parent"`
	BlockedBy int      `json:"blockedBy"`
	SubOpen   int      `json:"subOpen"`
}

// LinearListFilter narrows `list` on Linear.
type LinearListFilter struct {
	Unblocked bool
	TopLevel  bool
	ParentKey string
}

func linearAssigneeName(u *LinearUser) string {
	if u == nil {
		return ""
	}
	if strings.TrimSpace(u.DisplayName) != "" {
		return u.DisplayName
	}
	if strings.TrimSpace(u.Name) != "" {
		return u.Name
	}
	return u.Email
}

// LinearList returns all open Linear issues matching state (via StageMap), filtered by f and ordered by number.
func LinearList(lc *LinearClient, docs, state string, f LinearListFilter) ([]LinearListedIssue, error) {
	if state == "backlog" {
		return nil, nexterr.New("dyna issues backlog <docs>", "--state 不收 backlog")
	}
	if !contains(ListStates, state) {
		return nil, fmt.Errorf("--state 只能是 %s，不是「%s」", strings.Join(ListStates, " / "), state)
	}
	tracker := ReadTracker(docs)
	sm, err := ParseStageMap(tracker)
	if err != nil {
		return nil, err
	}
	teamKey, err := LinearTeamKey(tracker)
	if err != nil {
		return nil, err
	}
	all, err := lc.OpenIssues(teamKey)
	if err != nil {
		return nil, err
	}
	var in []LinearIssue
	for _, it := range all {
		match, err := matchLinearStage(sm, docs, it.Identifier, it.StateName, it.LabelNames())
		if err != nil {
			return nil, err
		}
		if match.Stage != state {
			continue
		}
		if f.Unblocked && len(it.BlockedBy) > 0 {
			continue
		}
		if f.TopLevel && (it.ParentID != "" || it.ParentKey != "") {
			continue
		}
		if f.ParentKey != "" && !strings.EqualFold(it.ParentKey, f.ParentKey) {
			continue
		}
		in = append(in, it)
	}
	sort.SliceStable(in, func(a, b int) bool {
		if in[a].Number != in[b].Number {
			return in[a].Number < in[b].Number
		}
		return in[a].Identifier < in[b].Identifier
	})
	out := make([]LinearListedIssue, 0, len(in))
	for _, it := range in {
		assignees := []string{}
		if name := linearAssigneeName(it.Assignee); name != "" {
			assignees = append(assignees, name)
		}
		row := LinearListedIssue{
			Number:    it.Identifier,
			Title:     it.Title,
			Assignees: assignees,
			BlockedBy: len(it.BlockedBy),
			SubOpen:   it.SubOpen,
		}
		if it.ParentKey != "" {
			pk := it.ParentKey
			row.Parent = &pk
		}
		out = append(out, row)
	}
	return out, nil
}

// LinearCandidate is one row of `candidates` on a Linear project.
type LinearCandidate struct {
	Kind       string  `json:"kind,omitempty"`
	Number     string  `json:"number"`
	Title      string  `json:"title"`
	Priority   *string `json:"priority"`
	Assignee   *string `json:"assignee"`
	BaseBranch string  `json:"baseBranch,omitempty"`
}

func linearCandidateKind(it LinearIssue, group string) string {
	for _, kind := range Kinds {
		if kind == RolloutKind {
			continue
		}
		for _, label := range it.Labels {
			if !label.IsGroup && (group == "" || lowerEq(label.ParentName, group)) && lowerEq(label.Name, LinearKindLabelName(kind)) {
				return kind
			}
		}
	}
	return ""
}

func linearPriorityRank(p int) int {
	if p >= 1 && p <= 4 {
		return p - 1
	}
	return len(Priorities)
}

func linearOrderTime(it LinearIssue) string {
	if it.UpdatedAt != "" {
		return it.UpdatedAt
	}
	return it.CreatedAt
}

// LinearCandidates returns dispatch candidates on Linear using the same eligibility rules as GitHub:
// assigned-to-me first (others excluded), unassigned triage includes P0/P1/P2 with bugs first within P2, blocked issues dropped,
// parents only eligible in triage, sub-issues only when their parent is in-progress, ties broken by updatedAt
// (earliest first) then issue number.
func LinearCandidates(lc *LinearClient, gh GH, docs, repo string, limit int, state string) ([]LinearCandidate, error) {
	if !contains(DispatchStates, state) {
		return nil, fmt.Errorf("--state 只能是 %s，不是「%s」", strings.Join(DispatchStates, " / "), state)
	}
	tracker := ReadTracker(docs)
	group := LinearKindGroup(tracker)
	sm, err := ParseStageMap(tracker)
	if err != nil {
		return nil, err
	}
	teamKey, err := LinearTeamKey(tracker)
	if err != nil {
		return nil, err
	}
	all, err := lc.OpenIssues(teamKey)
	if err != nil {
		return nil, err
	}
	stageByKey := map[string]string{}
	byKey := map[string]LinearIssue{}
	byID := map[string]LinearIssue{}
	for _, it := range all {
		match, err := matchLinearStage(sm, docs, it.Identifier, it.StateName, it.LabelNames())
		if err != nil {
			return nil, err
		}
		stageByKey[it.Identifier] = match.Stage
		byKey[it.Identifier] = it
		if it.ID != "" {
			byID[it.ID] = it
		}
	}

	var free []LinearIssue
	for _, it := range all {
		st := stageByKey[it.Identifier]
		if st != state || len(it.BlockedBy) > 0 || (it.SubTotal > 0 && state != "triage") {
			continue
		}
		if it.ParentKey != "" || it.ParentID != "" {
			par, ok := byKey[it.ParentKey]
			if !ok && it.ParentID != "" {
				par, ok = byID[it.ParentID]
			}
			if !ok || stageByKey[par.Identifier] != "in-progress" {
				continue
			}
		}
		free = append(free, it)
	}

	var meID, meEmail string
	anyAssigned := false
	for _, it := range free {
		if it.Assignee != nil {
			anyAssigned = true
			break
		}
	}
	if anyAssigned {
		viewer, err := lc.Viewer()
		if err != nil {
			return nil, err
		}
		meID = viewer.ID
		meEmail = viewer.Email
	}

	var mine []LinearIssue
	for _, it := range free {
		if it.Assignee == nil {
			continue
		}
		if (meID != "" && it.Assignee.ID == meID) || (meEmail != "" && strings.EqualFold(it.Assignee.Email, meEmail)) {
			mine = append(mine, it)
		}
	}
	sortLinear := func(list []LinearIssue, unassigned bool) {
		sort.SliceStable(list, func(a, b int) bool {
			x, y := list[a], list[b]
			if rx, ry := linearPriorityRank(x.Priority), linearPriorityRank(y.Priority); rx != ry {
				return rx < ry
			}
			if unassigned && state == "triage" && x.Priority == 3 {
				xbug, ybug := linearCandidateKind(x, group) == "bug", linearCandidateKind(y, group) == "bug"
				if xbug != ybug {
					return xbug
				}
			}
			if tx, ty := linearOrderTime(x), linearOrderTime(y); tx != ty {
				return tx < ty
			}
			if x.Number != y.Number {
				return x.Number < y.Number
			}
			return x.Identifier < y.Identifier
		})
	}
	sortLinear(mine, false)

	var unassigned []LinearIssue
	for _, it := range free {
		if it.Assignee != nil || (state == "triage" && linearPriorityRank(it.Priority) > 2) {
			continue
		}
		unassigned = append(unassigned, it)
	}
	sortLinear(unassigned, true)
	pick := append(mine, unassigned...)
	if limit >= 0 && len(pick) > limit {
		pick = pick[:limit]
	}
	out := make([]LinearCandidate, 0, len(pick))
	multi := repos.IsTable(tracker)
	mainBranch := ""
	parentCache := map[string]string{}
	for _, it := range pick {
		c := LinearCandidate{Number: it.Identifier, Title: it.Title, Kind: linearCandidateKind(it, group)}
		if p := it.PriorityLabel(); p != "" {
			c.Priority = &p
		}
		if it.Assignee != nil {
			me := "me"
			c.Assignee = &me
		}
		if !multi && repo != "" {
			if mainBranch == "" {
				mainBranch = resolveBaseBranch(gh, docs, repoTarget{repo: repo})
			}
			var parentRef spec.IssueRef
			if it.ParentKey != "" {
				parentRef = spec.IssueRef{Key: it.ParentKey}
			}
			base, err := resolveIssueBaseBranch(gh, docs, "", repo, parentRef, mainBranch, parentCache)
			if err != nil {
				return nil, err
			}
			c.BaseBranch = base
		}
		out = append(out, c)
	}
	return out, nil
}

// LinearReconcile closes in-progress parent issues whose sub-issues are all closed (unless an integration branch
// still has commits not merged into the base branch; leaving PR-driven transitions to Linear's GitHub integration),
// and reports mismatched issues or parents sitting in illegal stages as problems.
func LinearReconcile(lc *LinearClient, docs string, gh GH, repo string) (done, problems []string, err error) {
	tracker := ReadTracker(docs)
	sm, err := ParseStageMap(tracker)
	if err != nil {
		return nil, nil, err
	}
	teamKey, err := LinearTeamKey(tracker)
	if err != nil {
		return nil, nil, err
	}
	meta, err := lc.TeamMeta(teamKey)
	if err != nil {
		return nil, nil, err
	}
	if err := sm.ValidateAgainstTeam(meta); err != nil {
		return nil, nil, err
	}
	open, err := lc.OpenIssues(teamKey)
	if err != nil {
		return nil, nil, err
	}
	sort.SliceStable(open, func(a, b int) bool {
		if open[a].Number != open[b].Number {
			return open[a].Number < open[b].Number
		}
		return open[a].Identifier < open[b].Identifier
	})

	type linearAction struct {
		issue LinearIssue
		from  string
		to    string
		why   string
	}
	stageByKey := map[string]string{}
	matchByKey := map[string]StageMatch{}
	activeParents := map[string]bool{}
	for _, it := range open {
		m, err := matchLinearStage(sm, docs, it.Identifier, it.StateName, it.LabelNames())
		if err != nil {
			return nil, nil, err
		}
		matchByKey[it.Identifier] = m
		stageByKey[it.Identifier] = m.Stage
		if it.SubTotal > 0 && (m.Stage == "in-progress" || m.Stage == "in-review") {
			activeParents[it.Identifier] = true
		}
	}

	canFetchPRs := gh != nil && (repo != "" || repos.IsTable(tracker))
	prsByKey := map[string][]PR{}
	if canFetchPRs {
		for _, it := range open {
			st := stageByKey[it.Identifier]
			need := activeParents[it.Identifier] || (it.ParentKey != "" && activeParents[it.ParentKey] && st != StageMismatch && st != "backlog")
			if !need {
				continue
			}
			p, _, err := prsFor(gh, docs, spec.IssueRef{Key: it.Identifier}, "", repo)
			if err != nil {
				return nil, nil, err
			}
			if it.ParentKey != "" {
				markParentPRs(p, spec.IssueRef{Key: it.ParentKey}, "")
			}
			prsByKey[it.Identifier] = p
		}
	}

	var actions []linearAction
	closing := map[string]int{}
	subDone := map[string]bool{}
	for _, it := range open {
		st := stageByKey[it.Identifier]
		if it.ParentKey == "" || !activeParents[it.ParentKey] || st == StageMismatch || st == "backlog" {
			continue
		}
		parentSet := map[string]bool{}
		for _, pp := range prsByKey[it.ParentKey] {
			parentSet[prKey(pp)] = true
		}
		eff := FilterSubIssuePRs(prsByKey[it.Identifier], func(p PR) bool {
			return p.RefsParent || parentSet[prKey(p)]
		})
		var live []PR
		allMerged := true
		for _, p := range eff {
			if p.State != "closed" {
				live = append(live, p)
				if p.State != "merged" {
					allMerged = false
				}
			}
		}
		if len(live) > 0 && allMerged {
			actions = append(actions, linearAction{
				issue: it,
				from:  st,
				to:    "done",
				why:   "PR " + prList(live) + " 都已合并",
			})
			closing[it.ParentKey]++
			subDone[it.Identifier] = true
		}
	}

	for _, it := range open {
		if subDone[it.Identifier] {
			continue
		}
		match := matchByKey[it.Identifier]
		if match.Stage == StageMismatch {
			problems = append(problems, fmt.Sprintf("%s 的状态组合（状态「%s」，label：%s）不在项目阶段对照表里（%s）：用 dyna issues set <docs> <阶段> %s --repair --comment=<原因> 修复",
				it.Identifier, match.ActualState, formatLabels(match.ActualLabels), StageMismatch, it.Identifier))
			continue
		}
		if it.SubTotal > 0 {
			var live []PR
			for _, p := range prsByKey[it.Identifier] {
				if p.State != "closed" {
					live = append(live, p)
				}
			}
			if len(live) == 0 {
				switch match.Stage {
				case "in-progress":
					if it.SubOpen-closing[it.Identifier] == 0 {
						extra := map[string][]string{}
						for _, sub := range open {
							if sub.ParentKey != it.Identifier {
								continue
							}
							for _, p := range prsByKey[sub.Identifier] {
								if p.State == "merged" && p.BaseRef != "" {
									extra[p.Repo] = append(extra[p.Repo], p.BaseRef)
								}
							}
						}
						unmerged, multi, err := unmergedParentBranches(gh, docs, it.Identifier, repo, extra)
						if err != nil {
							return done, problems, err
						}
						if len(unmerged) > 0 {
							problems = append(problems, formatUnmergedParentProblem(it.Identifier, unmerged, multi))
							continue
						}
						actions = append(actions, linearAction{
							issue: it,
							from:  "in-progress",
							to:    "done",
							why:   "子 issue 全关了",
						})
					}
				case "in-design", "todo", "in-review":
					problems = append(problems, fmt.Sprintf("%s 是父 issue，却在 %s：父 issue 只走 triage → in-progress，讨论完照 idea-loop:issues 的「一组」翻 in-progress（dyna issues set <docs> in-progress %s）",
						it.Identifier, match.Stage, it.Identifier))
				}
				continue
			}
			if match.Stage != "in-progress" && match.Stage != "in-review" {
				continue
			}
			allMerged, noDraft := true, true
			for _, p := range live {
				if p.State != "merged" {
					allMerged = false
				}
				if p.State == "draft" {
					noDraft = false
				}
			}
			remaining := it.SubOpen - closing[it.Identifier]
			if allMerged && remaining > 0 {
				actions = append(actions, linearAction{
					issue: it,
					from:  match.Stage,
					to:    "triage",
					why:   fmt.Sprintf("PR %s 都已合并，还有 %d 个子 issue 开着", prList(live), remaining),
				})
			} else if allMerged {
				actions = append(actions, linearAction{
					issue: it,
					from:  match.Stage,
					to:    "done",
					why:   "PR " + prList(live) + " 都已合并",
				})
			} else if match.Stage == "in-progress" && noDraft {
				actions = append(actions, linearAction{
					issue: it,
					from:  "in-progress",
					to:    "in-review",
					why:   "PR " + prList(live) + " 都已 ready",
				})
			}
		}
	}

	closedKeys := map[string]bool{}
	actionLocal := map[string]string{}
	for _, a := range actions {
		if err := lc.SetStage(sm, meta, a.issue, a.to); err != nil {
			return done, problems, fmt.Errorf("写入 %s 到阶段「%s」失败（平台状态与 label 未变）：%w", a.issue.Identifier, a.to, err)
		}
		if err := syncLocalStage(sm, docs, a.issue.Identifier, a.to); err != nil {
			return done, problems, fmt.Errorf("%s 平台状态已更新，但写入本地阶段失败：%w", a.issue.Identifier, err)
		}
		if sm.IsLocalStage(a.to) {
			actionLocal[strings.ToUpper(a.issue.Identifier)] = a.to
		}
		done = append(done, fmt.Sprintf("%s: %s → %s（%s）", a.issue.Identifier, a.from, a.to, a.why))
		if _, closes := Closed[a.to]; closes {
			closedKeys[strings.ToUpper(a.issue.Identifier)] = true
		}
	}
	if err := cleanStaleLocalStages(sm, docs, open, closedKeys, actionLocal); err != nil {
		return done, problems, err
	}
	if canFetchPRs {
		crossProblems, err := crossGroupBlockProblemsLinear(gh, docs, repo, open, closedKeys, prsByKey)
		if err != nil {
			return done, problems, err
		}
		problems = append(problems, crossProblems...)
	}
	return done, problems, nil
}

func crossGroupBlockProblemsLinear(gh GH, docs, repo string, open []LinearIssue, closedKeys map[string]bool, prsByKey map[string][]PR) ([]string, error) {
	byKey := map[string]LinearIssue{}
	hasOpenParent := false
	for _, it := range open {
		key := strings.ToUpper(it.Identifier)
		byKey[key] = it
		if it.SubTotal > 0 && !closedKeys[key] {
			hasOpenParent = true
		}
	}
	if !hasOpenParent {
		return nil, nil
	}
	type cachedBranch struct {
		branch string
		found  bool
	}
	cache := map[string]cachedBranch{}
	var problems []string
	for _, it := range open {
		if closedKeys[strings.ToUpper(it.Identifier)] || len(it.BlockedBy) == 0 {
			continue
		}
		blockers := append([]string(nil), it.BlockedBy...)
		sort.Strings(blockers)
		seenBlk := map[string]bool{}
		for _, blkKey := range blockers {
			blkUpper := strings.ToUpper(blkKey)
			if seenBlk[blkUpper] || closedKeys[blkUpper] {
				continue
			}
			seenBlk[blkUpper] = true
			blkIssue, ok := byKey[blkUpper]
			if !ok || blkIssue.ParentKey == "" || sameKey(it.ParentKey, blkIssue.ParentKey) {
				continue
			}
			parentUpper := strings.ToUpper(blkIssue.ParentKey)
			parentIssue, ok := byKey[parentUpper]
			if !ok || closedKeys[parentUpper] {
				continue
			}
			res, seen := cache[parentUpper]
			if !seen {
				var parentPRs []PR
				if fetched, ok := prsByKey[parentIssue.Identifier]; ok {
					if fetched == nil {
						parentPRs = []PR{}
					} else {
						parentPRs = fetched
					}
				}
				branch, found, err := parentIntegrationBranch(gh, docs, spec.IssueRef{Key: parentIssue.Identifier}, repo, parentPRs)
				if err != nil {
					return nil, err
				}
				res = cachedBranch{branch: branch, found: found}
				cache[parentUpper] = res
			}
			if res.found {
				problems = append(problems, formatCrossGroupBlockProblem(
					docs,
					spec.IssueRef{Key: it.Identifier},
					spec.IssueRef{Key: blkIssue.Identifier},
					spec.IssueRef{Key: parentIssue.Identifier},
					res.branch,
				))
			}
		}
	}
	return problems, nil
}

func cleanStaleLocalStages(sm *StageMap, docs string, open []LinearIssue, closedKeys map[string]bool, actionLocal map[string]string) error {
	if docs == "" {
		return nil
	}
	dir := filepath.Join(docs, "raw", "issues")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	openByUpper := map[string]LinearIssue{}
	for _, it := range open {
		openByUpper[strings.ToUpper(it.Identifier)] = it
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		key := strings.TrimSuffix(ent.Name(), ".json")
		idx, err := ReadCommentIndex(docs, key)
		if err != nil {
			return err
		}
		ls := strings.TrimSpace(idx.Stage)
		if ls == "" {
			continue
		}
		upper := strings.ToUpper(key)
		if want, ok := actionLocal[upper]; ok && want == ls {
			continue
		}
		if closedKeys[upper] {
			if err := WriteLocalStage(docs, key, ""); err != nil {
				return err
			}
			continue
		}
		it, isOpen := openByUpper[upper]
		valid := false
		if isOpen && sm.IsLocalStage(ls) {
			hasStageLabel := false
			for _, l := range it.LabelNames() {
				if sm.isStageLabel(l) {
					hasStageLabel = true
					break
				}
			}
			if !hasStageLabel && normalizePlatformState(sm.Rules[ls].Write.State) == normalizePlatformState(it.StateName) {
				valid = true
			}
		}
		if !valid {
			if err := WriteLocalStage(docs, key, ""); err != nil {
				return err
			}
		}
	}
	return nil
}
