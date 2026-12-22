package issues

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// ---------- PRs ----------

// refsRe finds `Refs <owner>/<repo>#<n>` and a bare `Refs #<n>` (the digits are checked for length by the caller).
var refsRe = regexp.MustCompile(`(?i)\bRefs\s+(?:([\w.-]+/[\w.-]+))?#(\d+)`)

// RefsIssue: whether a PR body attaches the PR to issue #n of issueRepo: `Refs <owner>/<repo>#n`, or a bare
// `Refs #n` in the issue's own repo.
func RefsIssue(body string, n int, issueRepo, prRepo string) bool {
	for _, m := range refsRe.FindAllStringSubmatchIndex(body, -1) {
		// RE2 has no lookahead: a longer number (`#2420` for n=242) is read whole by \d+ above, so compare it whole.
		repo := ""
		if m[2] >= 0 {
			repo = body[m[2]:m[3]]
		}
		var num int
		fmt.Sscanf(body[m[4]:m[5]], "%d", &num)
		if num != n {
			continue
		}
		if repo != "" {
			if strings.EqualFold(repo, issueRepo) {
				return true
			}
		} else if strings.EqualFold(prRepo, issueRepo) {
			return true
		}
	}
	return false
}

// PRState is draft / ready / merged, or closed for a PR closed without merging.
func PRState(state string, isDraft bool) string {
	switch {
	case state == "MERGED":
		return "merged"
	case state == "CLOSED":
		return "closed"
	case isDraft:
		return "draft"
	}
	return "ready"
}

type prRow struct {
	Number      int     `json:"number"`
	Title       string  `json:"title"`
	Body        string  `json:"body"`
	State       string  `json:"state"`
	IsDraft     bool    `json:"isDraft"`
	URL         *string `json:"url"`
	BaseRefName string  `json:"baseRefName"`
	HeadRefName string  `json:"headRefName"`
}

func listPRs(gh GH, repo, search, fields string) ([]prRow, error) {
	out, err := gh([]string{"pr", "list", "--repo", repo, "--state", "all", "--search", search, "--json", fields, "--limit", "100"})
	if err != nil {
		return nil, err
	}
	var rows []prRow
	if err := decode(out, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// PRsOf is the PRs of repo that attach to issue #n of that repo.
func PRsOf(gh GH, n int, repo string) ([]PR, error) { return prsIn(gh, n, repo, repo) }

// prsIn is the PRs of prRepo that attach to issue #n of issueRepo (a bare `Refs #n` counts only in issueRepo).
func prsIn(gh GH, n int, issueRepo, prRepo string) ([]PR, error) {
	rows, err := listPRs(gh, prRepo, fmt.Sprintf("%d in:body", n), "number,body,state,isDraft,url,baseRefName,headRefName")
	if err != nil {
		return nil, err
	}
	out := []PR{}
	for _, p := range rows {
		if RefsIssue(p.Body, n, issueRepo, prRepo) {
			out = append(out, PR{Repo: prRepo, Number: p.Number, URL: p.URL, State: PRState(p.State, p.IsDraft), BaseRef: p.BaseRefName, HeadRef: p.HeadRefName, Title: p.Title, Body: p.Body})
		}
	}
	return out, nil
}

// prRepos are the repositories whose PRs count for an issue of where: in a multi-repository project
// (ISSUE_TRACKER.md has a 「仓库」 table) every repository of the table, where first when the table does not list it;
// otherwise where alone. multi says which.
func prRepos(docs, where string) (list []string, multi bool, err error) {
	rs, err := repos.Read(docs)
	if err != nil {
		return nil, false, err
	}
	if len(rs) == 0 {
		return []string{where}, false, nil
	}
	seen := map[string]bool{}
	for _, r := range rs {
		slug, err := r.GitHubRepo()
		if err != nil {
			return nil, true, err
		}
		if !seen[strings.ToLower(slug)] {
			seen[strings.ToLower(slug)] = true
			list = append(list, slug)
		}
	}
	if where != "" && !seen[strings.ToLower(where)] {
		list = append([]string{where}, list...)
	}
	return list, true, nil
}

// RefsLinear: whether a PR belongs to the Linear issue key: its title starts with `[<key>]`, or its body has a
// line `Linear: <key>`.
func RefsLinear(title, body, key string) bool {
	k := regexp.QuoteMeta(key)
	return regexp.MustCompile(`(?i)^\s*\[`+k+`\]`).MatchString(title) || regexp.MustCompile(`(?im)^\s*Linear:\s*`+k+`\s*$`).MatchString(body)
}

// PRsOfLinear is the PRs of repo that belong to the Linear issue key.
func PRsOfLinear(gh GH, key, repo string) ([]PR, error) {
	out := []PR{}
	seen := map[int]bool{}
	for _, where := range []string{"title", "body"} {
		rows, err := listPRs(gh, repo, fmt.Sprintf("%s in:%s", key, where), "number,title,body,state,isDraft,url,baseRefName,headRefName")
		if err != nil {
			return nil, err
		}
		for _, p := range rows {
			if seen[p.Number] || !RefsLinear(p.Title, p.Body, key) {
				continue
			}
			seen[p.Number] = true
			out = append(out, PR{Repo: repo, Number: p.Number, URL: p.URL, State: PRState(p.State, p.IsDraft), BaseRef: p.BaseRefName, HeadRef: p.HeadRefName, Title: p.Title, Body: p.Body})
		}
	}
	return out, nil
}

// prsFor are the PRs of issue ref (a number, or a Linear key): by `Refs` for a GitHub number, by title / `Linear:`
// line for a key, in every repository whose PRs count (prRepos). issueRepo is the repo the issue was read from;
// multi says the project is a multi-repository one.
func prsFor(gh GH, docs string, ref spec.IssueRef, issueRepo, repo string) (prs []PR, multi bool, err error) {
	where := issueRepo
	if where == "" {
		where = repo
	}
	if where == "" {
		return nil, false, fmt.Errorf("没给项目的仓库，没法核 %s 的 PR", ref.Label())
	}
	list, multi, err := prRepos(docs, where)
	if err != nil {
		return nil, multi, err
	}
	prs = []PR{}
	for _, r := range list {
		var got []PR
		if ref.IsKey() {
			got, err = PRsOfLinear(gh, ref.Key, r)
		} else {
			got, err = prsIn(gh, ref.Num, where, r)
		}
		if err != nil {
			return nil, multi, err
		}
		prs = append(prs, got...)
	}
	return prs, multi, nil
}

// ---------- plans ----------

// Row is an open issue as the plans see it.
type Row struct {
	Number   int
	Labels   []string
	SubTotal int // its sub-issues, open and closed
	SubOpen  int // its sub-issues still open
	Parent   int // its parent issue; 0 when it has none
	Body     string
}

// Action is one flip that needs no one's judgement.
type Action struct {
	N        int
	From, To string
	Why      string
}

func prList(prs []PR) string {
	var parts []string
	for _, p := range prs {
		parts = append(parts, fmt.Sprintf("%s#%d", p.Repo, p.Number))
	}
	return strings.Join(parts, "、")
}

// ReconcilePlan is the flips that need no one's judgement. An issue in in-progress or in-review whose PRs (closed
// ones aside) are all merged goes to done; one in in-progress whose PRs are all ready or merged goes to in-review.
// A sub-issue goes to done from any open state but backlog once a PR names it and every PR naming it merged.
// A parent (an issue with sub-issues) is a one-off batch with no PR of its own: in in-progress with every
// sub-issue closed (counting the ones this plan closes) it goes to done; in in-design, todo or in-review it is a
// problem, to be flipped to in-progress the new way. A parent that does have a PR of its own is a group of the old
// way (one integration branch, the parent's PR closing the sub-issues its spec covers) and goes on as before: a
// parent whose PRs all merged with sub-issues still open after this plan goes back to triage instead of done.
// An issue with a label outside the states, or two status:* labels, is a problem.
func markParentPRs(prs []PR, parentRef spec.IssueRef, issueRepo string) {
	for i := range prs {
		if parentRef.IsKey() {
			if RefsLinear(prs[i].Title, prs[i].Body, parentRef.Key) {
				prs[i].RefsParent = true
			}
		} else if parentRef.Num != 0 {
			if RefsIssue(prs[i].Body, parentRef.Num, issueRepo, prs[i].Repo) {
				prs[i].RefsParent = true
			}
		}
	}
}

func prKey(p PR) string {
	return strings.ToLower(p.Repo) + "#" + strconv.Itoa(p.Number)
}

func effectivePRsForRow(it Row, prs map[int][]PR) []PR {
	list := prs[it.Number]
	if it.Parent == 0 {
		return list
	}
	parentSet := map[string]bool{}
	for _, pp := range prs[it.Parent] {
		parentSet[prKey(pp)] = true
	}
	return FilterSubIssuePRs(list, func(p PR) bool {
		return p.RefsParent || parentSet[prKey(p)]
	})
}

func ReconcilePlan(issues []Row, prs map[int][]PR) (actions []Action, problems []string) {
	allMergedOf := func(it Row) (bool, []PR) {
		var live []PR
		for _, p := range effectivePRsForRow(it, prs) {
			if p.State != "closed" {
				live = append(live, p)
			}
		}
		if len(live) == 0 {
			return false, nil
		}
		for _, p := range live {
			if p.State != "merged" {
				return false, live
			}
		}
		return true, live
	}
	closing := map[int]int{} // parent → its sub-issues this plan closes
	subDone := map[int]bool{}
	for _, it := range issues {
		cur := StateOf(it.Labels, true, "")
		if it.Parent == 0 || !contains(States, cur) || cur == "backlog" {
			continue
		}
		if ok, live := allMergedOf(it); ok {
			actions = append(actions, Action{N: it.Number, From: cur, To: "done", Why: "PR " + prList(live) + " 都已合并"})
			closing[it.Parent]++
			subDone[it.Number] = true
		}
	}
	for _, it := range issues {
		if subDone[it.Number] {
			continue
		}
		cur := StateOf(it.Labels, true, "")
		if !contains(States, cur) {
			n := 0
			for _, l := range it.Labels {
				if strings.HasPrefix(l, Prefix) {
					n++
				}
			}
			if n == 2 {
				problems = append(problems, fmt.Sprintf("#%d 有两个 status:* label（%s）：重跑 dyna issues set <docs> <要留的状态> %d 补完", it.Number, cur, it.Number))
			} else if n > 2 {
				problems = append(problems, fmt.Sprintf("#%d 有 %d 个 status:* label（%s）：请由人判断留哪一个，去掉多余的 status:* label", it.Number, n, cur))
			} else {
				problems = append(problems, fmt.Sprintf("#%d 的 label「%s」不是 issue 的状态（旧状态机留下的先跑 dyna issues migrate）", it.Number, cur))
			}
			continue
		}
		var live []PR
		for _, p := range effectivePRsForRow(it, prs) {
			if p.State != "closed" {
				live = append(live, p)
			}
		}
		if it.SubTotal > 0 && len(live) == 0 {
			switch cur {
			case "in-progress":
				if it.SubOpen-closing[it.Number] == 0 {
					actions = append(actions, Action{N: it.Number, From: cur, To: "done", Why: "子 issue 全关了"})
				}
			case "in-design", "todo", "in-review":
				problems = append(problems, fmt.Sprintf("#%d 是父 issue，却在 %s：父 issue 只走 triage → in-progress，讨论完照 idea-loop:issues 的「一组」翻 in-progress（dyna issues set <docs> in-progress %d）", it.Number, cur, it.Number))
			}
			continue
		}
		if cur != "in-progress" && cur != "in-review" {
			continue
		}
		if len(live) == 0 {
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
		if allMerged && it.SubOpen-closing[it.Number] > 0 {
			if cur == "in-review" || cur == "in-progress" {
				actions = append(actions, Action{N: it.Number, From: cur, To: "triage", Why: fmt.Sprintf("PR %s 都已合并，还有 %d 个子 issue 开着", prList(live), it.SubOpen-closing[it.Number])})
			}
		} else if allMerged {
			actions = append(actions, Action{N: it.Number, From: cur, To: "done", Why: "PR " + prList(live) + " 都已合并"})
		} else if cur == "in-progress" && noDraft {
			actions = append(actions, Action{N: it.Number, From: cur, To: "in-review", Why: "PR " + prList(live) + " 都已 ready"})
		}
	}
	return actions, problems
}

// OldStates are the old Chinese status labels and what each becomes. 实现中 is in-review when it has a ready PR.
var OldStates = map[string]string{"验证中": "triage", "审核中": "triage", "待设计": "triage", "设计中": "in-design", "待实现": "todo", "实现中": "in-progress", "搁置": "backlog"}

// Relabel is one old label becoming a new one.
type Relabel struct {
	N        int
	From, To string
	Remove   []string
	Add      []string
	Comment  string
}

// Unlink is a sub-issue link to remove.
type Unlink struct {
	Parent, Child int
	ChildID       int64
}

// ChildGroup is the sub-issues of one parent.
type ChildGroup struct {
	Parent int
	Kids   []Issue
}

// MigratePlan is how the old labels would change.
func MigratePlan(issues []Row, prs map[int][]PR, children []ChildGroup) (relabels []Relabel, unlinks []Unlink, problems []string) {
	for _, it := range issues {
		var own []string
		for _, l := range it.Labels {
			if strings.HasPrefix(l, Prefix) {
				own = append(own, strings.TrimPrefix(l, Prefix))
			}
		}
		var old, unknown []string
		for _, s := range own {
			if _, ok := OldStates[s]; ok {
				old = append(old, s)
			} else if !contains(Labeled, s) {
				unknown = append(unknown, s)
			}
		}
		if len(unknown) > 0 {
			problems = append(problems, fmt.Sprintf("#%d 的 label「%s」既不是旧状态也不是新状态，不动", it.Number, strings.Join(unknown, "、")))
		}
		if len(old) == 0 {
			continue
		}
		if len(own) > 1 {
			problems = append(problems, fmt.Sprintf("#%d 有多个 status:* label（%s），先留一个再迁移", it.Number, strings.Join(own, "、")))
			continue
		}
		from := old[0]
		to := OldStates[from]
		if from == "实现中" {
			var live []PR
			for _, p := range prs[it.Number] {
				if p.State != "closed" {
					live = append(live, p)
				}
			}
			anyReady, noDraft := false, true
			for _, p := range live {
				if p.State == "ready" {
					anyReady = true
				}
				if p.State == "draft" {
					noDraft = false
				}
			}
			if len(live) > 0 && anyReady && noDraft {
				to = "in-review"
			}
		}
		r := Relabel{N: it.Number, From: from, To: to, Remove: []string{Label(from)}, Add: []string{}}
		if to != "backlog" {
			r.Add = []string{Label(to)}
		}
		if from == "搁置" {
			r.Comment = "从搁置迁回 backlog（issue 状态模型换了：先放着 = backlog，停在哪看这条之前的评论）。"
		}
		relabels = append(relabels, r)
	}
	for _, g := range children {
		for _, k := range g.Kids {
			unlinks = append(unlinks, Unlink{Parent: g.Parent, Child: k.Number, ChildID: k.ID})
		}
	}
	return relabels, unlinks, problems
}

var statusBlock = regexp.MustCompile(`(?s)^(---\n)(.*?)(\n---)(.*)$`)
var statusLine = regexp.MustCompile(`(?m)^status:`)

// WithoutStatus drops the `status:` line left in a spec's frontmatter.
func WithoutStatus(md string) string {
	m := statusBlock.FindStringSubmatch(md)
	if m == nil || !statusLine.MatchString(m[2]) {
		return md
	}
	var kept []string
	for _, l := range strings.Split(m[2], "\n") {
		if !strings.HasPrefix(l, "status:") {
			kept = append(kept, l)
		}
	}
	return m[1] + strings.Join(kept, "\n") + m[3] + m[4]
}

// ---------- the writes ----------

func hasStatusLabel(labels []string) bool {
	for _, l := range labels {
		if strings.HasPrefix(l, Prefix) {
			return true
		}
	}
	return false
}

func relabel(gh GH, n int, labels []string, state string) error {
	plan, err := DefaultGitHubStageMap(false).PlanWrite(state, labels)
	if err != nil {
		return err
	}
	return replaceLabels(gh, n, labels, plan.FinalLabels)
}

// commentError marks a failure posting the flip comment after the status labels already switched.
type commentError struct{ err error }

func (e *commentError) Error() string { return e.err.Error() }
func (e *commentError) Unwrap() error { return e.err }

type closeRelabelError struct {
	reason string
	err    error
}

func (e *closeRelabelError) Error() string { return e.err.Error() }
func (e *closeRelabelError) Unwrap() error { return e.err }

// move moves #n to state. done / canceled close first (the comment goes with the close) and drop the label only
// once the close went through: a gh call that fails then leaves the issue as it was, not open with no label,
// which reads as backlog. The open states relabel, then comment.
func move(gh GH, it Issue, state, comment string) (string, error) {
	body := strings.TrimSpace(comment)
	if reason, ok := Closed[state]; ok {
		newID := ""
		if it.Open {
			args := []string{"issue", "close", fmt.Sprint(it.Number), "--reason", reason}
			if body != "" {
				args = append(args, "--comment", body)
			}
			out, err := gh(args)
			if err != nil {
				return "", err
			}
			if body != "" {
				newID = githubCommentRESTID(out)
				if newID == "" {
					if comments, cerr := githubComments(gh, it.Number); cerr == nil {
						for i := len(comments) - 1; i >= 0; i-- {
							if strings.TrimSpace(comments[i].Body) == body {
								if id := githubCommentRESTID(comments[i].URL); id != "" {
									newID = id
									break
								}
							}
						}
					}
				}
			}
		}
		if err := relabel(gh, it.Number, it.Labels, state); err != nil {
			return newID, &closeRelabelError{reason: reason, err: err}
		}
		if !it.Open && body != "" {
			out, err := gh([]string{"issue", "comment", fmt.Sprint(it.Number), "--body", body})
			if err != nil {
				return "", &commentError{err: err}
			}
			newID = githubCommentRESTID(urlRe.FindString(out))
		}
		return newID, nil
	}
	if !it.Open {
		if _, err := gh([]string{"issue", "reopen", fmt.Sprint(it.Number)}); err != nil {
			return "", err
		}
	}
	if err := relabel(gh, it.Number, it.Labels, state); err != nil {
		return "", err
	}
	if body != "" {
		out, err := gh([]string{"issue", "comment", fmt.Sprint(it.Number), "--body", body})
		if err != nil {
			return "", &commentError{err: err}
		}
		return githubCommentRESTID(urlRe.FindString(out)), nil
	}
	return "", nil
}

// SpecFor is the spec under docs whose `issues:` lists ref.
func SpecFor(docs string, ref spec.IssueRef) (slug, md string, ok bool) {
	return spec.Covering(docs, ref)
}

// Ensured is what EnsureLabels did.
type Ensured struct {
	Made    []string
	Surplus []Surplus
	Deleted []string
}

// Surplus is a label outside the kept set, with how many open issues carry it.
type Surplus struct {
	Name       string `json:"name"`
	OpenIssues int    `json:"openIssues"`
}

// EnsureLabels creates the missing status:*, priority:*, kind:* and type:* labels, and returns the labels outside
// the kept set with how many open issues carry each; with prune they are deleted. Without categories nothing is
// pruned: the keep-list lives in the same section, so every project label would look surplus.
func EnsureLabels(gh GH, types *Types, prune bool) (Ensured, error) {
	var res Ensured
	raw, err := gh([]string{"label", "list", "--limit", "500", "--json", "name"})
	if err != nil {
		return res, err
	}
	var listed []struct {
		Name string `json:"name"`
	}
	if err := decode(raw, &listed); err != nil {
		return res, err
	}
	have := map[string]bool{}
	for _, l := range listed {
		have[l.Name] = true
	}
	var want []LabelSpec
	for _, s := range Labeled {
		want = append(want, LabelSpec{Label(s), colors[s], "idea-loop：" + about[s]})
	}
	for _, p := range Priorities {
		want = append(want, LabelSpec{PriorityPrefix + p, priorityColors[p], "idea-loop：优先级 " + p})
	}
	for _, k := range Kinds {
		want = append(want, LabelSpec{KindPrefix + k, kindColors[k], "idea-loop：类型 " + k})
	}
	want = append(want, TypeLabels(types)...)
	for _, l := range want {
		if have[l.Name] {
			continue
		}
		desc := l.About
		if desc == "" {
			desc = "idea-loop：分类"
		}
		if _, err := gh([]string{"label", "create", l.Name, "--color", l.Color, "--description", desc}); err != nil {
			return res, err
		}
		res.Made = append(res.Made, l.Name)
	}
	if types == nil {
		if prune {
			return res, fmt.Errorf("没有「%s」一节，不知道该留哪些 label，不清理", TypesHeading)
		}
		return res, nil
	}
	kept := KeptLabels(types)
	uses := map[string]int{}
	open, err := OpenIssues(gh, "")
	if err != nil {
		return res, err
	}
	for _, i := range open {
		for _, l := range i.Labels {
			uses[l]++
		}
	}
	var names []string
	for l := range have {
		if !kept[l] {
			names = append(names, l)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		res.Surplus = append(res.Surplus, Surplus{Name: name, OpenIssues: uses[name]})
	}
	if prune {
		for _, s := range res.Surplus {
			if _, err := gh([]string{"label", "delete", s.Name, "--yes"}); err != nil {
				return res, err
			}
			res.Deleted = append(res.Deleted, s.Name)
		}
	}
	return res, nil
}

// SetTypes leaves #n carrying exactly the type:* labels of values.
func SetTypes(gh GH, types *Types, n int, values []string) ([]string, error) {
	want, err := TypeSet(types, values)
	if err != nil {
		return nil, err
	}
	have, err := labelsOf(gh, n)
	if err != nil {
		return nil, err
	}
	var add, remove []string
	for _, l := range want {
		if !contains(have, l) {
			add = append(add, l)
		}
	}
	for _, l := range have {
		if strings.HasPrefix(l, TypePrefix) && !contains(want, l) {
			remove = append(remove, l)
		}
	}
	return want, editLabels(gh, n, add, remove)
}

// inStateSince is when #n last got the `status:<state>` label (an ISO time), from the issue's events; "" when
// the events never show it. It is read off the status timeline (StateTimeline): the start of the latest stretch the
// issue had that state.
func inStateSince(gh GH, n int, state string) (string, error) {
	timeline, err := StateTimeline(gh, n)
	if err != nil {
		return "", err
	}
	since := ""
	for _, seg := range timeline {
		if seg.State == state && (since == "" || seg.Start > since) {
			since = seg.Start
		}
	}
	return since, nil
}

// DispatchStates are the states a dispatch round hands out.
var DispatchStates = []string{"todo", "triage", "in-design"}

// Candidate is an issue a dispatch round may hand out.
type Candidate struct {
	Number     int     `json:"number"`
	Title      string  `json:"title"`
	Priority   *string `json:"priority"`
	Assignee   *string `json:"assignee"`
	BaseBranch string  `json:"baseBranch,omitempty"`
}

// Candidates are the issues of one state (`todo` by default, or `triage`, `in-design`) a dispatch round may hand out, in the
// order to take them: none an open issue still blocks, a parent (an issue with sub-issues, a one-off batch) only
// while it is in triage (its triage session discusses the whole group; once in-progress it is never handed out
// again), and a sub-issue only while its parent is in-progress (the group is discussed first). Whose it is decides first. Those assigned to me (the login
// gh runs as) come alone, P0 → P1 → P2 → P3 → none, the lower number first within a priority; someone else's are never
// handed out. Only when none of mine can go do the unassigned ones, by priority first as well and, within a
// priority, the longest in the state first (since its `status:<state>` was last added; the creation time when the
// events never show it), the lower number on a tie. In `triage`, unassigned issues are narrowed to P0 / P1 so
// unassigned P2 / P3 / unprioritized issues stay in the triage queue; `todo` and `in-design` keep every priority.
// The login is read only when an issue has an assignee, and
// the events only for the kept unassigned ones that share a priority with another kept unassigned one.
func Candidates(gh GH, docs, repo string, limit int, state string) ([]Candidate, error) {
	if !contains(DispatchStates, state) {
		return nil, fmt.Errorf("--state 只能是 %s，不是「%s」", strings.Join(DispatchStates, " / "), state)
	}
	all, err := OpenIssues(gh, "")
	if err != nil {
		return nil, err
	}
	byNumber := map[int]Issue{}
	for _, i := range all {
		byNumber[i.Number] = i
	}
	var free []Issue
	for _, i := range all {
		if i.State != state || i.BlockedBy > 0 || (i.SubTotal > 0 && state != "triage") {
			continue
		}
		if i.Parent != 0 {
			par, ok := byNumber[i.Parent]
			if !ok || par.State != "in-progress" {
				continue
			}
		}
		free = append(free, i)
	}
	me := ""
	anyAssigned := false
	for _, i := range free {
		if len(i.Assignees) > 0 {
			anyAssigned = true
		}
	}
	if anyAssigned {
		raw, err := gh([]string{"api", "user"})
		if err != nil {
			return nil, err
		}
		var u struct {
			Login string `json:"login"`
		}
		if err := decode(raw, &u); err != nil {
			return nil, err
		}
		me = u.Login
	}
	var mine []Issue
	for _, i := range free {
		if me != "" && contains(i.Assignees, me) {
			mine = append(mine, i)
		}
	}
	sort.SliceStable(mine, func(a, b int) bool {
		ra, rb := priorityRank(mine[a].Labels), priorityRank(mine[b].Labels)
		if ra != rb {
			return ra < rb
		}
		return mine[a].Number < mine[b].Number
	})
	pick := mine
	if len(mine) == 0 {
		var unassigned []Issue
		for _, i := range free {
			if len(i.Assignees) != 0 {
				continue
			}
			if state == "triage" {
				p := PriorityOf(i.Labels)
				if p != "P0" && p != "P1" {
					continue
				}
			}
			unassigned = append(unassigned, i)
		}
		since := map[int]string{}
		for _, i := range unassigned {
			shares := false
			for _, o := range unassigned {
				if o.Number != i.Number && priorityRank(o.Labels) == priorityRank(i.Labels) {
					shares = true
				}
			}
			if !shares {
				continue
			}
			s, err := inStateSince(gh, i.Number, state)
			if err != nil {
				return nil, err
			}
			if s == "" && i.CreatedAt != nil {
				s = *i.CreatedAt
			}
			since[i.Number] = s
		}
		sort.SliceStable(unassigned, func(a, b int) bool {
			x, y := unassigned[a], unassigned[b]
			if rx, ry := priorityRank(x.Labels), priorityRank(y.Labels); rx != ry {
				return rx < ry
			}
			if sx, sy := since[x.Number], since[y.Number]; sx != sy {
				return sx < sy
			}
			return x.Number < y.Number
		})
		pick = unassigned
	}
	if limit >= 0 && len(pick) > limit {
		pick = pick[:limit]
	}
	out := make([]Candidate, 0, len(pick))
	multi := repos.IsTable(ReadTracker(docs))
	mainBranch := ""
	parentCache := map[string]string{}
	for _, i := range pick {
		c := Candidate{Number: i.Number, Title: i.Title}
		if p := PriorityOf(i.Labels); p != "" {
			c.Priority = &p
		}
		if len(mine) > 0 {
			me := "me"
			c.Assignee = &me
		}
		if !multi {
			target := repo
			if target == "" {
				target = i.Repo
			}
			if mainBranch == "" && target != "" {
				mainBranch = resolveBaseBranch(gh, docs, repoTarget{repo: target})
			}
			var parentRef spec.IssueRef
			if i.Parent != 0 {
				parentRef = spec.IssueRef{Num: i.Parent}
			}
			base, err := resolveIssueBaseBranch(gh, docs, i.Repo, target, parentRef, mainBranch, parentCache)
			if err != nil {
				return nil, err
			}
			c.BaseBranch = base
		}
		out = append(out, c)
	}
	return out, nil
}

const minute = time.Minute

func lastComment(gh GH, n int) (id, body, createdAt string, found bool, err error) {
	comments, err := githubComments(gh, n)
	if err != nil {
		return "", "", "", false, err
	}
	if len(comments) == 0 {
		return "", "", "", false, nil
	}
	last := comments[len(comments)-1]
	return githubCommentRESTID(last.URL), last.Body, last.CreatedAt, true, nil
}

// BacklogRow is an issue the weekly triage should look at.
type BacklogRow struct {
	Number    int      `json:"number"`
	Title     string   `json:"title"`
	Labels    []string `json:"labels"`
	CreatedAt *string  `json:"createdAt"`
}

// Backlog are the open issues with no status:* label, oldest first, at most limit. One whose newest comment
// is triage's 「还要你补」 (identified via <docs>/raw/issues/<n>.json or a legacy idea-loop marker) and that has
// not been updated since (up to a minute after the comment, which the comment itself causes) is left out and
// does not use up the limit: nobody has answered, asking again is noise. Comments are read only for the issues
// that would otherwise be listed.
func Backlog(gh GH, docs string, limit int) ([]BacklogRow, error) {
	all, err := OpenIssues(gh, "")
	if err != nil {
		return nil, err
	}
	var waiting []Issue
	for _, i := range all {
		if i.State == "backlog" {
			waiting = append(waiting, i)
		}
	}
	sort.SliceStable(waiting, func(a, b int) bool { return waiting[a].Number < waiting[b].Number })
	out := []BacklogRow{}
	for _, it := range waiting {
		if len(out) >= limit {
			break
		}
		id, body, created, found, err := lastComment(gh, it.Number)
		if err != nil {
			return nil, err
		}
		if found && strings.Contains(body, "还要你补") {
			idx, _ := ReadCommentIndex(docs, strconv.Itoa(it.Number))
			if idx.Has(id) || IsIdeaLoopComment(body) {
				upd, e1 := time.Parse(time.RFC3339, deref(it.UpdatedAt))
				cr, e2 := time.Parse(time.RFC3339, created)
				if e1 == nil && e2 == nil && upd.Sub(cr) <= minute {
					continue
				}
			}
		}
		out = append(out, BacklogRow{Number: it.Number, Title: it.Title, Labels: it.Labels, CreatedAt: it.CreatedAt})
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var repoArg = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
var createdRe = regexp.MustCompile(`/issues/(\d+)$`)

// NewIssueOpts is what `new` takes.
type NewIssueOpts struct {
	Title, Body string
	State       string
	Priority    string
	Kind        string
	Types       []string
	Repo        string
}

// checkNewIssue is what `new` checks before reading anything, on either platform: a title, the state (backlog by
// default, or todo with a priority), the priority and kind values, and the body's five sections. Returns the state.
func checkNewIssue(o NewIssueOpts) (string, error) {
	if strings.TrimSpace(o.Title) == "" {
		return "", fmt.Errorf("没给标题")
	}
	state := o.State
	if state == "" {
		state = "backlog"
	}
	if state != "backlog" && state != "todo" {
		return "", fmt.Errorf("--state 只能是 backlog 或 todo（给的是「%s」）", state)
	}
	if o.Priority != "" && !contains(Priorities, o.Priority) {
		return "", fmt.Errorf("--priority 只能是 %s（给的是「%s」）", strings.Join(Priorities, " / "), o.Priority)
	}
	if o.Kind != "" && !contains(Kinds, o.Kind) {
		return "", fmt.Errorf("--kind 只能是 %s（给的是「%s」）", strings.Join(Kinds, " / "), o.Kind)
	}
	if o.Kind == RolloutKind {
		return "", fmt.Errorf("--kind=%s 只给放量父 issue：带 --project=<号>… 和 --sub=<号>… 开（一个普通 issue 不带这个 kind）", RolloutKind)
	}
	if state == "todo" && o.Priority == "" {
		return "", fmt.Errorf("开成 todo 要带 --priority（%s）", strings.Join(Priorities, " / "))
	}
	if errs := BodyErrors(o.Body); len(errs) > 0 {
		return "", fmt.Errorf("正文不合格，没开：%s", strings.Join(errs, "；"))
	}
	return state, nil
}

// NewIssue opens an issue after checking it: the body has its five sections, the categories exist, `todo` comes
// with a priority, and no open issue has the same title. Labels: `status:todo` for todo (backlog has none),
// `priority:*`, `kind:*`, `type:*`. Returns the new number. Nothing is created unless every check passed.
func NewIssue(gh GH, types *Types, o NewIssueOpts) (int, error) {
	state, err := checkNewIssue(o)
	if err != nil {
		return 0, err
	}
	typeLabelsOf, err := TypeSet(types, o.Types)
	if err != nil {
		return 0, err
	}
	if o.Repo != "" && !repoArg.MatchString(o.Repo) {
		return 0, fmt.Errorf("--repo 要写成 owner/name（给的是「%s」）", o.Repo)
	}
	open, err := OpenIssues(gh, o.Repo)
	if err != nil {
		return 0, err
	}
	for _, i := range open {
		if strings.TrimSpace(i.Title) == strings.TrimSpace(o.Title) {
			return 0, fmt.Errorf("已经有同标题的 open issue #%d，没开", i.Number)
		}
	}
	var labels []string
	if state == "todo" {
		labels = append(labels, Label("todo"))
	}
	if o.Priority != "" {
		labels = append(labels, PriorityPrefix+o.Priority)
	}
	if o.Kind != "" {
		labels = append(labels, KindPrefix+o.Kind)
	}
	labels = append(labels, typeLabelsOf...)
	args := []string{"issue", "create"}
	if o.Repo != "" {
		args = append(args, "-R", o.Repo)
	}
	args = append(args, "--title", strings.TrimSpace(o.Title), "--body", o.Body)
	for _, l := range labels {
		args = append(args, "--label", l)
	}
	out, err := gh(args)
	if err != nil {
		return 0, err
	}
	out = strings.TrimSpace(out)
	m := createdRe.FindStringSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("gh issue create 没返回 issue 地址：%s", out)
	}
	var n int
	fmt.Sscanf(m[1], "%d", &n)
	return n, nil
}

// SetPriority leaves #n carrying `priority:<p>` (none: no priority label); returns the labels it ends with.
func SetPriority(gh GH, n int, p string) ([]string, error) {
	if p != "none" && !contains(Priorities, p) {
		return nil, fmt.Errorf("优先级只能是 %s / none（给的是「%s」）", strings.Join(Priorities, " / "), p)
	}
	have, err := labelsOf(gh, n)
	if err != nil {
		return nil, err
	}
	var want []string
	if p != "none" {
		want = []string{PriorityPrefix + p}
	}
	var add, remove []string
	for _, l := range want {
		if !contains(have, l) {
			add = append(add, l)
		}
	}
	for _, l := range have {
		if strings.HasPrefix(l, PriorityPrefix) && !contains(want, l) {
			remove = append(remove, l)
		}
	}
	return want, editLabels(gh, n, add, remove)
}

// SetKind leaves #n carrying `kind:<k>` and no other `kind:*`; returns the label it ends with. The new label is
// added before the old ones are removed (editLabels), and an issue that already has exactly that label is not
// edited at all.
func SetKind(gh GH, n int, k string) ([]string, error) {
	if !contains(Kinds, k) {
		return nil, fmt.Errorf("类型只能是 %s（给的是「%s」）", strings.Join(Kinds, " / "), k)
	}
	if k == RolloutKind {
		i, err := ReadIssue(gh, n)
		if err != nil {
			return nil, err
		}
		if i.SubTotal == 0 {
			return nil, fmt.Errorf("#%d 没有子 issue，没改：%s 只给放量父 issue（先用 dyna issues sub add 挂上各步，或用 new --kind=%s 开）", n, KindPrefix+k, k)
		}
	}
	have, err := labelsOf(gh, n)
	if err != nil {
		return nil, err
	}
	want := KindPrefix + k
	var add, remove []string
	if !contains(have, want) {
		add = []string{want}
	}
	for _, l := range have {
		if strings.HasPrefix(l, KindPrefix) && l != want {
			remove = append(remove, l)
		}
	}
	return []string{want}, editLabels(gh, n, add, remove)
}

// ListStates are the states `list` takes: every one but backlog, which has no label to list by (`backlog` lists it).
var ListStates = []string{"triage", "in-design", "todo", "in-progress", "in-review"}

// ListedIssue is one row of `list`.
type ListedIssue struct {
	Number    int      `json:"number"`
	Title     string   `json:"title"`
	Assignees []string `json:"assignees"`
	Parent    *int     `json:"parent"`    // the parent issue; null when it has none
	BlockedBy int      `json:"blockedBy"` // open issues blocking it
	SubOpen   int      `json:"subOpen"`   // its sub-issues still open
}

// ListFilter narrows `list`: Unblocked drops issues an open issue blocks, TopLevel drops sub-issues, Parent (not 0)
// keeps only the sub-issues of that issue.
type ListFilter struct {
	Unblocked bool
	TopLevel  bool
	Parent    int
}

// ListState is every open issue in state, lowest number first, whoever it is assigned to; narrowed by f.
func ListState(gh GH, state string, f ListFilter) ([]ListedIssue, error) {
	if state == "backlog" {
		return nil, nexterr.New("dyna issues backlog <docs>", "--state 不收 backlog：它没有 status label，要列没有状态的 issue 用 issues backlog")
	}
	if !contains(ListStates, state) {
		return nil, fmt.Errorf("--state 只能是 %s，不是「%s」", strings.Join(ListStates, " / "), state)
	}
	all, err := OpenIssues(gh, "")
	if err != nil {
		return nil, err
	}
	var in []Issue
	for _, i := range all {
		if i.State != state || (f.Unblocked && i.BlockedBy > 0) || (f.TopLevel && i.Parent != 0) || (f.Parent != 0 && i.Parent != f.Parent) {
			continue
		}
		in = append(in, i)
	}
	sort.SliceStable(in, func(a, b int) bool { return in[a].Number < in[b].Number })
	out := make([]ListedIssue, 0, len(in))
	for _, i := range in {
		as := append([]string{}, i.Assignees...)
		row := ListedIssue{Number: i.Number, Title: i.Title, Assignees: as, BlockedBy: i.BlockedBy, SubOpen: i.SubOpen}
		if i.Parent != 0 {
			p := i.Parent
			row.Parent = &p
		}
		out = append(out, row)
	}
	return out, nil
}

var urlRe = regexp.MustCompile(`https?://\S+`)

// NoteIssue comments on #n with clean text (no hidden markers). Returns the comment's URL (what `gh issue comment`
// prints), or "".
func NoteIssue(gh GH, n int, text string) (string, error) {
	t := strings.TrimSpace(text)
	if t == "" {
		return "", fmt.Errorf("评论是空的")
	}
	out, err := gh([]string{"issue", "comment", fmt.Sprint(n), "--body", t})
	if err != nil {
		return "", err
	}
	return urlRe.FindString(out), nil
}

// branchesOf are the branches of #n: `issue/<n>-<slug>`, local or remote, in the project's local clone.
func branchesOf(git GH, key string) []string {
	out, err := git([]string{"branch", "-a", "--format=%(refname:short)"})
	if err != nil {
		return nil
	}
	var res []string
	seen := map[string]bool{}
	for _, s := range strings.Split(out, "\n") {
		b := strings.TrimPrefix(strings.TrimSpace(s), "origin/")
		if b != "" && strings.HasPrefix(b, "issue/"+key+"-") && !seen[b] {
			seen[b] = true
			res = append(res, b)
		}
	}
	return res
}

// ShowPR is a PR of an issue as `show` prints it.
type ShowPR struct {
	Repo   string  `json:"repo"`
	Number int     `json:"number"`
	URL    *string `json:"url"`
	State  string  `json:"state"`
}

// Shown is what `show` prints.
type Shown struct {
	Number       any       `json:"number"`
	Title        *string   `json:"title"`
	State        *string   `json:"state"`
	Open         *bool     `json:"open"`
	ActualState  *string   `json:"actualState,omitempty"`
	ActualLabels *[]string `json:"actualLabels,omitempty"`
	Categories   []string  `json:"categories"`
	Kind         *string   `json:"kind"`
	PRs          []ShowPR  `json:"prs"`
	Spec         *string   `json:"spec"`
	Branch       *string   `json:"branch"`
	BaseBranch   string    `json:"baseBranch,omitempty"`
}

func showPRs(prs []PR) []ShowPR {
	out := make([]ShowPR, 0, len(prs))
	for _, p := range prs {
		out = append(out, ShowPR{p.Repo, p.Number, p.URL, p.State})
	}
	return out
}

// Show is #n with what a session needs to know where it is: state, categories, PRs, the spec that covers it, its
// branch. In a Linear project the issue is not read (state null, no title or categories): ref is its key. git runs
// in the project's clone (no branch without it); repo is the project's repository, which a Linear key needs.
func Show(gh GH, docs string, ref spec.IssueRef, git GH, repo string) (Shown, error) {
	return showWithPlatform(gh, docs, ref, git, repo, PlatformOf(ReadTracker(docs)) == "linear")
}

func showWithPlatform(gh GH, docs string, ref spec.IssueRef, git GH, repo string, linear bool) (Shown, error) {
	slug, _, hasSpec := SpecFor(docs, ref)
	var specSlug *string
	if hasSpec {
		specSlug = &slug
	}
	var branch *string
	if git != nil {
		if b := branchesOf(git, ref.String()); len(b) > 0 {
			branch = &b[0]
		}
	}
	if linear || ref.IsKey() {
		prs, _, err := prsFor(gh, docs, ref, "", repo)
		if err != nil {
			return Shown{}, err
		}
		return Shown{Number: numberOf(ref), Categories: []string{}, PRs: showPRs(prs), Spec: specSlug, Branch: branch}, nil
	}
	it, err := ReadIssue(gh, ref.Num)
	if err != nil {
		return Shown{}, err
	}
	var prs []PR
	if it.Repo != "" {
		if prs, _, err = prsFor(gh, docs, ref, it.Repo, repo); err != nil {
			return Shown{}, err
		}
	}
	cats := []string{}
	var kind *string
	for _, l := range it.Labels {
		if strings.HasPrefix(l, TypePrefix) {
			cats = append(cats, l)
		}
		if kind == nil && strings.HasPrefix(l, KindPrefix) {
			k := strings.TrimPrefix(l, KindPrefix)
			kind = &k
		}
	}
	var parentRef spec.IssueRef
	if it.Parent != 0 {
		parentRef = spec.IssueRef{Num: it.Parent}
	}
	baseBranch, err := resolveIssueBaseBranch(gh, docs, it.Repo, repo, parentRef, "", nil)
	if err != nil {
		return Shown{}, err
	}
	title, state, open := it.Title, it.State, it.Open
	return Shown{Number: it.Number, Title: &title, State: &state, Open: &open, Categories: cats, Kind: kind, PRs: showPRs(prs), Spec: specSlug, Branch: branch, BaseBranch: baseBranch}, nil
}

func numberOf(ref spec.IssueRef) any {
	if ref.IsKey() {
		return ref.Key
	}
	return ref.Num
}

// FlipOpts are the options of a flip.
type FlipOpts struct {
	Comment    string
	Supersede  bool
	SkipDesign bool
	From       *string // the state the caller says the issue is in; on GitHub skips reading, on Linear transitional notice only
	Parent     bool    // the caller says the issue has sub-issues; on GitHub counts when not read, on Linear transitional notice only
	ParentSet  bool    // whether --parent was explicitly passed on the command line
	Repair     bool    // bypass Next/spec/PR checks and write the target stage directly (requires --comment)
	Repo       string  // the project's repository
	// OnClose runs after a flip closed issue #n (done or canceled); its lines follow the flip's, its error stops
	// SetState with the issue already closed.
	OnClose func(n int) ([]string, error)
}

type flip struct {
	it  *Issue
	cur string
	prs []PR
}

// checkFlip is everything that can refuse the flip of #n to state, nothing written. With From the issue is not
// read: From is the state the caller says it is in, Parent whether it has sub-issues, and ref may be a Linear key;
// the PRs are then looked for in the project's repository.
func checkFlip(gh GH, docs, state string, ref spec.IssueRef, o FlipOpts) (flip, error) {
	var f flip
	f.cur = ""
	if o.From == nil {
		it, err := ReadIssue(gh, ref.Num)
		if err != nil {
			return f, err
		}
		f.it = &it
		f.cur = it.State
		if o.Repair {
			if !contains(States, state) {
				return f, fmt.Errorf("%s：「%s」不是 issue 的状态（%s）", ref.Label(), state, strings.Join(States, " / "))
			}
			if strings.TrimSpace(o.Comment) == "" {
				return f, fmt.Errorf("%s：--repair 必须带 --comment 写明修复原因", ref.Label())
			}
			sm, err := ReadStageMap(docs)
			if err != nil {
				return f, err
			}
			if rule, ok := sm.Rules[state]; !ok || rule.Unused {
				return f, fmt.Errorf("%s：项目对照表把阶段「%s」标为不用", ref.Label(), state)
			}
			if err := checkHandoff(docs, f.cur, state, repos.IsTable(ReadTracker(docs))); err != nil {
				return f, err
			}
			return f, nil
		}
		if !it.Open {
			if f.cur == state && hasStatusLabel(it.Labels) {
				return f, nil
			}
			return f, fmt.Errorf("#%d 已关闭（%s），done / canceled 之后不再翻；重开是人的事", ref.Num, f.cur)
		}
	} else {
		f.cur = *o.From
	}
	tracker := ReadTracker(docs)
	issueRepo := ""
	if f.it != nil {
		issueRepo = f.it.Repo
	}
	// a multi-repository project also needs the PRs for → in-review: every one of them has to be ready
	multi := repos.IsTable(tracker)
	if (state == "done" || (state == "in-review" && multi)) && (o.From != nil || issueRepo != "") {
		prs, _, err := prsFor(gh, docs, ref, issueRepo, o.Repo)
		if err != nil {
			return f, err
		}
		if f.it != nil && f.it.Parent != 0 {
			markParentPRs(prs, spec.IssueRef{Num: f.it.Parent}, issueRepo)
		}
		f.prs = prs
	}
	t := Transition{PRs: f.prs, Comment: o.Comment, SkipDesign: o.SkipDesign, SkipTriage: SkipsTriage(tracker), MultiRepo: multi}
	if f.it != nil {
		t.Sub, t.OpenSubs, t.Parent = f.it.Parent != 0, f.it.SubOpen, f.it.SubTotal > 0
	} else {
		t.Parent = o.Parent
	}
	if _, md, ok := SpecFor(docs, ref); ok {
		t.Spec = &md
	}
	if resolved, why := ResolveFrom(f.cur, state); why == "" {
		f.cur = resolved
	}
	if why := TransitionError(f.cur, state, t); why != "" {
		return f, fmt.Errorf("%s：%s", ref.Label(), why)
	}
	if err := checkHandoff(docs, f.cur, state, multi); err != nil {
		return f, err
	}
	if state == "done" && t.Parent && t.OpenSubs == 0 && !hasOpenPR(f.prs) {
		whereRepo := issueRepo
		if whereRepo == "" {
			whereRepo = o.Repo
		}
		unmerged, multi, err := unmergedParentBranches(gh, docs, ref.String(), whereRepo, nil)
		if err != nil {
			return f, err
		}
		if len(unmerged) > 0 {
			return f, fmt.Errorf("%s", formatUnmergedParentRefusal(ref.Label(), unmerged, multi))
		}
	}
	return f, nil
}

// CheckState is whether #n may flip to state: the reason when it may not, nothing written either way.
func CheckState(gh GH, docs, state string, ref spec.IssueRef, o FlipOpts) (line string, err error) {
	f, err := checkFlip(gh, docs, state, ref, o)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s: %s → %s 可以翻", ref.Label(), f.cur, state), nil
}

// SetState makes checked flips: every one is checked before any is made, so one refusal leaves them all where
// they were. Only an explicit comment from the caller is posted.
func SetState(gh GH, docs, state string, numbers []int, o FlipOpts) ([]string, error) {
	if o.Supersede && strings.TrimSpace(o.Comment) == "" {
		return nil, fmt.Errorf("--supersede 必须配合 --comment 使用（没有发新评论，不能替代旧评论；若只要清理旧评论请用 dyna issues clean）")
	}
	o.From = nil // a flip that writes always reads the issue
	var flips []flip
	for _, n := range numbers {
		f, err := checkFlip(gh, docs, state, spec.IssueRef{Num: n}, o)
		if err != nil {
			return nil, err
		}
		flips = append(flips, f)
	}
	var lines []string
	for _, f := range flips {
		newCommentID, err := move(gh, *f.it, state, o.Comment)
		if err != nil {
			var cre *closeRelabelError
			if errors.As(err, &cre) {
				return lines, fmt.Errorf("%w；#%d 已关闭（%s），status:* label 没去掉：网络恢复后重跑同一条命令补完", err, f.it.Number, cre.reason)
			}
			var rem *labelRemoveError
			if errors.As(err, &rem) && contains(Labeled, state) {
				return lines, fmt.Errorf("%w；新 label 已加上，旧的没去掉：网络恢复后重跑同一条命令补完", err)
			}
			var cmt *commentError
			if errors.As(err, &cmt) {
				return lines, fmt.Errorf("%w；状态已翻好，评论没发出：用 dyna issues note 补", err)
			}
			return lines, err
		}
		if newCommentID != "" {
			if err := RecordComment(docs, strconv.Itoa(f.it.Number), newCommentID, ""); err != nil {
				return lines, fmt.Errorf("#%d 评论已发出，但写入评论索引失败：%w", f.it.Number, err)
			}
		}
		suffix := ""
		if reason, ok := Closed[state]; ok {
			suffix = fmt.Sprintf("（关闭，%s）", reason)
		}
		lines = append(lines, fmt.Sprintf("#%d: %s → %s%s", f.it.Number, f.cur, state, suffix))
		if _, closes := Closed[state]; closes && o.OnClose != nil {
			after, err := o.OnClose(f.it.Number)
			lines = append(lines, after...)
			if err != nil {
				return lines, fmt.Errorf("#%d 已关闭；%w", f.it.Number, err)
			}
		}
		if o.Supersede {
			if newCommentID == "" {
				return lines, fmt.Errorf("#%d 未能确认新评论 ID，已跳过删除旧评论；可重跑 `dyna issues clean` 清理", f.it.Number)
			}
			if _, err := SupersedeGitHubComments(gh, docs, f.it.Number, newCommentID); err != nil {
				return lines, err
			}
		}
	}
	return lines, nil
}

// Reconcile flips what needs no judgement: every PR merged → done; every PR ready → in-review. Then, for every open
// rollout parent, it blocks the issues that joined its Projects since (BlockForRollouts), and says which. In a
// multi-repository project of docs the PRs of every repository of its 「仓库」 table count. onClose, when not nil, runs
// after each issue it closes, as FlipOpts.OnClose does for SetState.
func Reconcile(gh GH, docs string, onClose func(n int) ([]string, error)) (done, problems []string, err error) {
	open, err := OpenIssues(gh, "")
	if err != nil {
		return nil, nil, err
	}
	prs := map[int][]PR{}
	rows := make([]Row, 0, len(open))
	active := map[int]bool{}
	for _, it := range open {
		if it.State == "in-progress" || it.State == "in-review" {
			active[it.Number] = true
		}
	}
	for _, it := range open {
		rows = append(rows, Row{Number: it.Number, Labels: it.Labels, SubTotal: it.SubTotal, SubOpen: it.SubOpen, Parent: it.Parent})
		if (active[it.Number] || (it.Parent != 0 && active[it.Parent])) && it.Repo != "" {
			p, _, err := prsFor(gh, docs, spec.IssueRef{Num: it.Number}, it.Repo, "")
			if err != nil {
				return nil, nil, err
			}
			if it.Parent != 0 {
				markParentPRs(p, spec.IssueRef{Num: it.Parent}, it.Repo)
			}
			prs[it.Number] = p
		}
	}
	actions, problems := ReconcilePlan(rows, prs)
	byNumber := map[int]Issue{}
	for _, i := range open {
		byNumber[i.Number] = i
	}
	filtered := make([]Action, 0, len(actions))
	for _, a := range actions {
		it := byNumber[a.N]
		if it.SubTotal > 0 && a.To == "done" && a.Why == "子 issue 全关了" {
			extra := map[string][]string{}
			for _, sub := range open {
				if sub.Parent != a.N {
					continue
				}
				for _, p := range prs[sub.Number] {
					if p.State == "merged" && p.BaseRef != "" {
						extra[p.Repo] = append(extra[p.Repo], p.BaseRef)
					}
				}
			}
			unmerged, multi, err := unmergedParentBranches(gh, docs, fmt.Sprintf("%d", a.N), it.Repo, extra)
			if err != nil {
				return done, problems, err
			}
			if len(unmerged) > 0 {
				problems = append(problems, formatUnmergedParentProblem(fmt.Sprintf("#%d", a.N), unmerged, multi))
				continue
			}
		}
		filtered = append(filtered, a)
	}
	actions = filtered
	gone, moved := map[int]bool{}, map[int]string{}
	for _, a := range actions {
		comment := ""
		if a.To != "done" && a.To != "in-review" {
			comment = fmt.Sprintf("%s，翻成 %s。", a.Why, a.To)
		}
		if _, err := move(gh, byNumber[a.N], a.To, comment); err != nil {
			return done, problems, err
		}
		done = append(done, fmt.Sprintf("#%d: %s → %s（%s）", a.N, a.From, a.To, a.Why))
		moved[a.N] = a.To
		if _, closes := Closed[a.To]; closes {
			gone[a.N] = true
			if onClose != nil {
				after, err := onClose(a.N)
				done = append(done, after...)
				if err != nil {
					return done, problems, fmt.Errorf("#%d 已关闭；%w", a.N, err)
				}
			}
		}
	}
	crossProblems, err := crossGroupBlockProblemsGH(gh, docs, open, byNumber, gone, prs)
	if err != nil {
		return done, problems, err
	}
	problems = append(problems, crossProblems...)
	blocks, err := BlockForRollouts(gh, open, gone, moved)
	done = append(done, blocks...)
	return done, problems, err
}

func crossGroupBlockProblemsGH(gh GH, docs string, open []Issue, byNumber map[int]Issue, gone map[int]bool, prs map[int][]PR) ([]string, error) {
	hasOpenParent := false
	for _, it := range open {
		if it.SubTotal > 0 && !gone[it.Number] {
			hasOpenParent = true
			break
		}
	}
	if !hasOpenParent {
		return nil, nil
	}
	sorted := append([]Issue(nil), open...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Number < sorted[j].Number })

	type cachedBranch struct {
		branch string
		found  bool
	}
	cache := map[int]cachedBranch{}
	var problems []string
	for _, it := range sorted {
		if gone[it.Number] || it.BlockedBy == 0 {
			continue
		}
		blockers, err := ListBlockers(gh, it.Number)
		if err != nil {
			return nil, err
		}
		sort.Slice(blockers, func(i, j int) bool { return blockers[i].Number < blockers[j].Number })
		for _, blk := range blockers {
			if !blk.Open || gone[blk.Number] {
				continue
			}
			blkIssue, ok := byNumber[blk.Number]
			if !ok || blkIssue.Parent == 0 || blkIssue.Parent == it.Parent {
				continue
			}
			parentIssue, ok := byNumber[blkIssue.Parent]
			if !ok || gone[parentIssue.Number] {
				continue
			}
			res, seen := cache[parentIssue.Number]
			if !seen {
				var parentPRs []PR
				if fetched, ok := prs[parentIssue.Number]; ok {
					if fetched == nil {
						parentPRs = []PR{}
					} else {
						parentPRs = fetched
					}
				}
				branch, found, err := parentIntegrationBranch(gh, docs, spec.IssueRef{Num: parentIssue.Number}, parentIssue.Repo, parentPRs)
				if err != nil {
					return nil, err
				}
				res = cachedBranch{branch: branch, found: found}
				cache[parentIssue.Number] = res
			}
			if res.found {
				problems = append(problems, formatCrossGroupBlockProblem(
					docs,
					spec.IssueRef{Num: it.Number},
					spec.IssueRef{Num: blk.Number},
					spec.IssueRef{Num: parentIssue.Number},
					res.branch,
				))
			}
		}
	}
	return problems, nil
}

const consolidationMark = "由整合定时任务开出"

// IsConsolidationRoot is true for a root the old consolidation task opened: it has sub-issues and line 1 of its
// body names that task. Roots a human split are not.
func IsConsolidationRoot(it Issue) bool {
	return it.SubTotal > 0 && strings.HasPrefix(strings.TrimSpace(strings.Split(it.Body, "\n")[0]), consolidationMark)
}

// Migrate plans, and with apply makes, the move off the old model: the old Chinese status labels become the new
// ones (搁置 also gets a comment), `status:` lines leave the specs' frontmatter, and the sub-issue links under the
// roots the consolidation task opened are removed; those roots, which existed only to group, are closed as not
// planned with a comment (one already carrying a status:* label is being worked on: unlinked, not closed).
// Parent-child links a human made are left alone. Without apply nothing is written.
func Migrate(gh GH, docs string, apply bool) (lines []string, err error) {
	open, err := OpenIssues(gh, "")
	if err != nil {
		return nil, err
	}
	prs := map[int][]PR{}
	rows := make([]Row, 0, len(open))
	for _, it := range open {
		rows = append(rows, Row{Number: it.Number, Labels: it.Labels})
		if contains(it.Labels, Label("实现中")) && it.Repo != "" {
			p, err := PRsOf(gh, it.Number, it.Repo)
			if err != nil {
				return nil, err
			}
			prs[it.Number] = p
		}
	}
	var roots, closing []Issue
	for _, it := range open {
		if IsConsolidationRoot(it) {
			roots = append(roots, it)
		}
	}
	var children []ChildGroup
	for _, r := range roots {
		kids, err := SubIssues(gh, r.Number)
		if err != nil {
			return nil, err
		}
		children = append(children, ChildGroup{Parent: r.Number, Kids: kids})
		hasStatus := false
		for _, l := range r.Labels {
			if strings.HasPrefix(l, Prefix) {
				hasStatus = true
			}
		}
		if !hasStatus {
			closing = append(closing, r)
		}
	}
	relabels, unlinks, problems := MigratePlan(rows, prs, children)
	var statusSpecs []spec.Spec
	for _, s := range spec.Scan(docs) {
		b, err := os.ReadFile(s.File)
		if err != nil {
			continue
		}
		if _, has := spec.Frontmatter(string(b))["status"]; has {
			statusSpecs = append(statusSpecs, s)
		}
	}
	for _, r := range relabels {
		target := "回 backlog（去掉 status:*）"
		if len(r.Add) > 0 {
			target = r.Add[0]
		}
		line := fmt.Sprintf("#%d: %s → %s", r.N, Label(r.From), target)
		if r.Comment != "" {
			line += "，补评论"
		}
		lines = append(lines, line)
	}
	for _, s := range statusSpecs {
		lines = append(lines, fmt.Sprintf("spec %s: 删掉 frontmatter 的 status 行", s.Slug))
	}
	for _, u := range unlinks {
		lines = append(lines, fmt.Sprintf("#%d: 解除 #%d 的子 issue 关系", u.Child, u.Parent))
	}
	for _, r := range roots {
		isClosing := false
		for _, c := range closing {
			if c.Number == r.Number {
				isClosing = true
			}
		}
		if isClosing {
			lines = append(lines, fmt.Sprintf("#%d: 整合开出的根，解除后关成 not planned（补评论）", r.Number))
		} else {
			lines = append(lines, fmt.Sprintf("#%d: 整合开出的根，但已有 status:* label（有人在做），解除关系后不关", r.Number))
		}
	}
	for _, p := range problems {
		lines = append(lines, "问题："+p)
	}
	if !apply {
		return lines, nil
	}
	if _, err := EnsureLabels(gh, nil, false); err != nil {
		return lines, err
	}
	for _, r := range relabels {
		if err := editLabels(gh, r.N, r.Add, r.Remove); err != nil {
			return lines, err
		}
		if r.Comment != "" {
			if _, err := gh([]string{"issue", "comment", fmt.Sprint(r.N), "--body", strings.TrimSpace(r.Comment)}); err != nil {
				return lines, err
			}
		}
	}
	for _, s := range statusSpecs {
		b, err := os.ReadFile(s.File)
		if err != nil {
			return lines, err
		}
		if err := os.WriteFile(s.File, []byte(WithoutStatus(string(b))), 0o644); err != nil {
			return lines, err
		}
	}
	for _, u := range unlinks {
		if _, err := gh([]string{"api", "-X", "DELETE", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/sub_issue", u.Parent), "-F", fmt.Sprintf("sub_issue_id=%d", u.ChildID)}); err != nil {
			return lines, err
		}
	}
	for _, r := range closing {
		if _, err := move(gh, r, "canceled", "整合定时任务开出的归组 issue；issue 模型换了，不再用父子关系归组，子 issue 已解除关系，关成 not planned。"); err != nil {
			return lines, err
		}
	}
	return lines, nil
}

// Dump marshals v as JS `JSON.stringify(v, null, 2)` does (no HTML escaping).
func Dump(v any) string {
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return strings.TrimRight(sb.String(), "\n")
}
