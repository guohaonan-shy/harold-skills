// Package issues is the one way an issue's status changes. The issue's status is the only record of how far a
// piece of work has got: a spec is a document without a status of its own, and is done once every issue its
// frontmatter lists (`issues: [12]`) is closed.
//
// Eight states. The five open ones each have a `status:<name>` label: triage (verified, a human is assessing
// it), in-design (the spec is final and touches UI, the design is being made and frozen), todo (ready for
// dispatch), in-progress (a session is on it), in-review (the PRs are ready, waiting for the human). backlog is open with no `status:*` label. done and canceled are the closed states and carry no label:
// GitHub's close reason says which. `set` checks every flip against Next and, where the flip depends on
// something outside the issue, against that.
//
// A PR belongs to an issue when its body says `Refs <owner>/<repo>#<n>` (a bare `Refs #<n>` counts for a PR in
// the issue's own repo). Only the project's own repository is searched.
//
// <docs> is `<home>/projects/<名字>/docs`, the project's knowledge base in home. The project's repository and
// its local clone come from the project list in home, never from the directory the command runs in.
package issues

import (
	"fmt"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// Prefix of every status label.
const Prefix = "status:"

// Label is the status label of a state.
func Label(state string) string { return Prefix + state }

// States is every state, in the order work goes through them.
var States = []string{"backlog", "triage", "in-design", "todo", "in-progress", "in-review", "done", "canceled"}

// Labeled are the five open states that carry a label.
var Labeled = []string{"triage", "in-design", "todo", "in-progress", "in-review"}

// Closed maps the closed states to GitHub's close reason.
var Closed = map[string]string{"done": "completed", "canceled": "not planned"}

// Working are the states a session works in, the four the dispatch counts open sessions in: the same list the caps
// `dyna home dispatch` reads follow.
var Working = home.States

var about = map[string]string{
	"triage":      "验证过，要人评估（grill、起草 spec）",
	"in-design":   "spec 定稿、碰 UI，设计会话在做设计，冻结后翻 todo",
	"todo":        "可以被调度派成会话",
	"in-progress": "会话在做，spec 提交后开 draft PR",
	"in-review":   "PR 都转 ready，等人看",
}

var colors = map[string]string{"triage": "1d76db", "in-design": "5319e7", "todo": "0e8a16", "in-progress": "fbca04", "in-review": "d93f0b"}

// Kinds and their labels. `rollout` marks a rollout parent (see rollout.go) and sits on nothing else.
var Kinds = []string{"bug", "feature", "improvement", RolloutKind}

const KindPrefix = "kind:"

var kindColors = map[string]string{"bug": "d73a4a", "feature": "a2eeef", "improvement": "7057ff", RolloutKind: "bfd4f2"}

// Priorities and their labels.
var Priorities = []string{"P0", "P1", "P2", "P3"}

const PriorityPrefix = "priority:"

var priorityColors = map[string]string{"P0": "b60205", "P1": "d93f0b", "P2": "fbca04", "P3": "bfdadc"}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

func contains(list []string, s string) bool { return indexOf(list, s) >= 0 }

// PriorityOf is the priority an issue carries (the highest when it wrongly has several); "" when none.
func PriorityOf(labels []string) string {
	var own []string
	for _, l := range labels {
		if strings.HasPrefix(l, PriorityPrefix) {
			own = append(own, strings.TrimPrefix(l, PriorityPrefix))
		}
	}
	for _, p := range Priorities {
		if contains(own, p) {
			return p
		}
	}
	return ""
}

func priorityRank(labels []string) int {
	p := PriorityOf(labels)
	if p == "" {
		return len(Priorities)
	}
	return indexOf(Priorities, p)
}

// Next are the flips `set` allows. done and canceled are final: reopening is the human's call.
var Next = map[string][]string{
	"backlog":     {"triage", "todo", "canceled"},
	"triage":      {"in-design", "todo", "backlog", "canceled"},
	"in-design":   {"todo", "triage", "backlog", "canceled"},
	"todo":        {"in-progress", "backlog", "canceled"},
	"in-progress": {"in-review", "in-design", "triage", "backlog", "canceled"},
	"in-review":   {"in-progress", "done", "backlog", "canceled"},
	"done":        {},
	"canceled":    {},
}

// ParentNext are the flips `set` allows a parent issue (one with sub-issues). A parent is a one-off batch: its
// triage session discusses the whole group, then it goes triage → in-progress and is never dispatched again; its
// sub-issues go on as issues of their own and `reconcile` flips the parent to done once they are all closed. It
// goes through no in-design, todo or in-review. A parent already in in-design, todo or in-review (the old way)
// goes to in-progress the new way; in-review → done stays for the groups whose parent still has a PR of its own.
var ParentNext = map[string][]string{
	"backlog":     {"triage", "canceled"},
	"triage":      {"in-progress", "backlog", "canceled"},
	"in-design":   {"in-progress", "triage", "backlog", "canceled"},
	"todo":        {"in-progress", "triage", "backlog", "canceled"},
	"in-progress": {"triage", "backlog", "canceled"},
	"in-review":   {"in-progress", "done", "backlog", "canceled"},
	"done":        {},
	"canceled":    {},
}

// NeedsComment are the flips that must say, in a comment on the issue, where the work stopped.
var NeedsComment = map[string]bool{"backlog": true}

// AIMarker is the first line of every comment idea-loop writes on an issue: a Markdown reference-link comment
// followed by a blank line, which both GitHub and Linear hide in rendered UI while keeping intact in the API.
const AIMarker = "[//]: # (idea-loop)"

// legacyHTMLMarker is the HTML comment marker idea-loop used previously; comments already posted keep it, so it is
// still recognised.
const legacyHTMLMarker = "<!-- idea-loop -->"

// legacyPrefix is the visible prefix idea-loop used to put on its comments; comments already posted keep it, so it
// is still recognised.
const legacyPrefix = "🤖 idea-loop："

// IsIdeaLoopComment says whether a comment was written by idea-loop: it carries the current or legacy HTML marker,
// or starts with the old prefix.
func IsIdeaLoopComment(body string) bool {
	return strings.Contains(body, AIMarker) || strings.Contains(body, legacyHTMLMarker) || strings.HasPrefix(body, legacyPrefix)
}

// withMarker is the text of a comment as posted: the marker on its own first line followed by a blank line, then the
// text; legacy markers and the old prefix are replaced, and a marker already there is not doubled.
func withMarker(text string) string {
	t := strings.TrimSpace(text)
	switch {
	case strings.HasPrefix(t, AIMarker):
		t = strings.TrimSpace(strings.TrimPrefix(t, AIMarker))
	case strings.HasPrefix(t, legacyHTMLMarker):
		t = strings.TrimSpace(strings.TrimPrefix(t, legacyHTMLMarker))
	case strings.HasPrefix(t, legacyPrefix):
		t = strings.TrimSpace(strings.TrimPrefix(t, legacyPrefix))
	}
	if t == "" {
		return AIMarker
	}
	return AIMarker + "\n\n" + t
}

// StateOf is an issue's state: closed ones by their close reason (not planned = canceled, anything else = done),
// open ones by the status:* label, backlog when there is none. A label that is not a state, or two status
// labels, come back as that text, so callers can tell the issue is outside the machine.
func StateOf(labels []string, open bool, reason string) string {
	if !open {
		if reason == "not_planned" || reason == "not planned" {
			return "canceled"
		}
		return "done"
	}
	var own []string
	for _, l := range labels {
		if strings.HasPrefix(l, Prefix) {
			own = append(own, strings.TrimPrefix(l, Prefix))
		}
	}
	switch len(own) {
	case 0:
		return "backlog"
	case 1:
		return own[0]
	}
	return strings.Join(own, " + ")
}

// PR is a pull request of the project's repository that is attached to an issue.
type PR struct {
	Repo    string
	Number  int
	URL     *string
	State   string // draft | ready | merged | closed
	BaseRef string
}

// Transition is what TransitionError needs besides the two states.
type Transition struct {
	Spec       *string // the text of the spec that covers the issue; nil when there is none
	PRs        []PR    // needed for → done, and for → in-review in a multi-repository project
	MultiRepo  bool    // the project's ISSUE_TRACKER.md has a 「仓库」 table: one PR in each changed repository
	Comment    string
	SkipDesign bool
	SkipTriage bool
	Sub        bool // the issue is another issue's sub-issue
	Parent     bool // the issue has sub-issues of its own
	OpenSubs   int  // the issue's own sub-issues still open
}

// ResolveFrom resolves the starting state when an open issue carries multiple status:* labels (joined by " + " in
// StateOf). When there are exactly two and `to` is one of them, the other is treated as the state before an
// interrupted flip so the normal state-machine gates still run; otherwise it refuses, naming the labels and how to
// recover. Single states and invalid targets pass through untouched.
func ResolveFrom(from, to string) (resolved, why string) {
	if !contains(States, to) || !strings.Contains(from, " + ") {
		return from, ""
	}
	parts := strings.Split(from, " + ")
	if len(parts) == 2 {
		if parts[0] == to {
			return parts[1], ""
		}
		if parts[1] == to {
			return parts[0], ""
		}
		return "", fmt.Sprintf("issue 现在同时挂着两个 status:* label（%s、%s），目标「%s」不在其中：先用 dyna issues set 指定其中之一（%s 或 %s）补完上次翻转", Label(parts[0]), Label(parts[1]), to, parts[0], parts[1])
	}
	labeled := make([]string, len(parts))
	for i, p := range parts {
		labeled[i] = Label(p)
	}
	return "", fmt.Sprintf("issue 现在同时挂着 %d 个 status:* label（%s），无法自动判断要留哪一个：请由人判断要留哪个状态，去掉多余的 status:* label 后再用 dyna issues set 补完", len(parts), strings.Join(labeled, "、"))
}

// TransitionError is why flipping an issue from `from` to `to` is refused; "" when it may be flipped.
func TransitionError(from, to string, t Transition) string {
	if !contains(States, to) {
		return fmt.Sprintf("「%s」不是 issue 的状态（%s）", to, strings.Join(States, " / "))
	}
	if resolved, why := ResolveFrom(from, to); why != "" {
		return why
	} else {
		from = resolved
	}
	if !contains(States, from) {
		return fmt.Sprintf("issue 现在的状态「%s」不在状态机里（旧状态机留下的先跑 dyna issues migrate，或用 --repair --comment=<原因> 修复）", from)
	}
	if from == to {
		return fmt.Sprintf("issue 已经是「%s」", to)
	}
	next := Next[from]
	if t.Parent {
		next = ParentNext[from]
	}
	var choices []string
	for _, s := range next {
		if !(t.SkipTriage && (s == "triage" || s == "in-design")) {
			choices = append(choices, s)
		}
	}
	list := strings.Join(choices, " / ")
	if list == "" {
		list = "无"
	}
	if to == "triage" && t.SkipTriage {
		return fmt.Sprintf("项目文档（ISSUE_TRACKER.md）写了跳过 triage：不翻 triage，backlog 直接翻 todo（能翻成：%s）", list)
	}
	if to == "in-design" && t.SkipTriage {
		return fmt.Sprintf("项目文档（ISSUE_TRACKER.md）写了跳过 triage：不用 in-design，设计在 todo 会话里做（能翻成：%s）", list)
	}
	// A sub-issue a parent's spec covers is closed by the parent's PR (its `Refs` line), from whatever open state
	// it waited in; a parent whose PR merged with sub-issues left goes back to triage to take up the rest.
	subDone := to == "done" && t.Sub && from != "backlog"
	parentBack := from == "in-review" && to == "triage" && t.OpenSubs > 0
	parentDone := to == "done" && t.Parent && from == "in-progress" && t.OpenSubs == 0
	// A PR is alive when it is not closed; open are the alive ones not yet merged.
	var live, unmerged []PR
	if to == "done" {
		for _, p := range t.PRs {
			if p.State != "closed" {
				live = append(live, p)
				if p.State != "merged" {
					unmerged = append(unmerged, p)
				}
			}
		}
	}
	// Closing on evidence: an open issue with no live PR (none, or every one closed unmerged) and a comment that
	// says what the evidence is. Whether the comment really is evidence is up to whoever wrote it.
	evidenceDone := to == "done" && len(next) > 0 && len(live) == 0 && strings.TrimSpace(t.Comment) != ""
	if !contains(next, to) && !subDone && !parentBack && !evidenceDone && !parentDone {
		if len(unmerged) > 0 {
			return unmergedError(unmerged)
		}
		why := fmt.Sprintf("「%s」不能翻成「%s」（能翻成：%s）", from, to, list)
		if t.Parent && (to == "in-design" || to == "todo" || to == "in-review") {
			why += "；父 issue 只走 triage → in-progress，不进 in-design / todo / in-review"
		}
		if to == "done" && len(next) > 0 && len(live) == 0 {
			why += "；" + evidenceHint
		}
		return why
	}
	if to == "in-review" && t.MultiRepo {
		var drafts []string
		for _, p := range t.PRs {
			if p.State == "draft" {
				drafts = append(drafts, fmt.Sprintf("%s#%d", p.Repo, p.Number))
			}
		}
		if len(drafts) > 0 {
			return "还有 PR 是 draft：" + strings.Join(drafts, "、") + "——多仓库项目每个改到的仓库一个 PR，全部转 ready 才翻 in-review"
		}
	}
	if to == "done" && t.OpenSubs > 0 {
		return fmt.Sprintf("还有 %d 个子 issue 开着：spec 覆盖了的由 PR 的 Refs 行一起关，没覆盖的留在父 issue 下，父 issue 翻 triage 接着评估", t.OpenSubs)
	}
	if parentBack && strings.TrimSpace(t.Comment) == "" {
		return "父 issue 翻回 triage 要带 --comment：写清已合并的 PR 关了哪些子 issue、还剩哪些"
	}
	if NeedsComment[to] && strings.TrimSpace(t.Comment) == "" {
		return "翻「backlog」要带 --comment：写清停在哪个阶段、分支叫什么，下一个会话靠它接上"
	}
	if from == "in-design" && to == "triage" && strings.TrimSpace(t.Comment) == "" {
		return "翻回 triage 要带 --comment：写清设计里推翻了 spec 的哪一句、为什么，grill 靠它接上"
	}
	if t.Parent && to == "in-progress" {
		if t.Spec == nil {
			return "没有 spec 的 issues: 列着这个父 issue——整组讨论的产出是父 issue 的 spec，写好才翻 in-progress"
		}
		if human := spec.ForHuman(*t.Spec); len(human) > 0 {
			return "spec 里还有等人定的，整组讨论完才翻 in-progress：" + strings.Join(human, "；")
		}
	}
	if to == "in-design" {
		if why := inDesignError(t); why != "" {
			return why
		}
	}
	if from == "in-design" && to == "todo" {
		if t.Spec == nil {
			return "没有 spec 的 issues: 列着这个 issue——设计冻结在 spec 里，写好才翻 todo"
		}
		if !t.SkipDesign {
			if why := designSummaryError(*t.Spec, true); why != "" {
				return why
			}
		}
	}
	if from == "triage" && to == "todo" {
		if t.Spec == nil {
			return "没有 spec 的 issues: 列着这个 issue——triage 的产出是 spec，写好才翻 todo"
		}
		if human := spec.ForHuman(*t.Spec); len(human) > 0 {
			return "spec 里还有等人定的：" + strings.Join(human, "；")
		}
		if spec.TouchesUI(*t.Spec) && !t.SkipDesign {
			if why := designSummaryError(*t.Spec, false); why != "" {
				return why
			}
		}
	}
	if to == "done" && !evidenceDone && !parentDone {
		if len(live) == 0 {
			return "没有 PR 挂在这个 issue 上（PR 正文要有 `Refs <owner>/<repo>#<号>`）——全部 PR 合并才能翻 done；" + evidenceHint
		}
		if len(unmerged) > 0 {
			return unmergedError(unmerged)
		}
	}
	return ""
}

func designSummaryError(md string, fromInDesign bool) string {
	if spec.HasFreezeSummary(md) {
		return ""
	}
	light := spec.LightSummary(md)
	if light.Complete() {
		return ""
	}
	if light.Present {
		quoted := make([]string, len(light.Missing))
		for i, m := range light.Missing {
			quoted[i] = "「" + m + "」"
		}
		return "spec 的「轻档摘要」缺少" + strings.Join(quoted, "、") + "——「画布」「选定的块」「人的原话」三项都写全才翻 todo"
	}
	if fromInDesign {
		return "spec 的「实现决策」里还没有「冻结摘要」（重档）或「轻档摘要」（轻档）——设计冻结写进「冻结摘要」，或改走轻档挑定零件写进「轻档摘要」才翻 todo；没装 design 插件时带 --skip-design，并在汇报里写明跳过了设计"
	}
	return "spec 碰 UI，「实现决策」里还没有「冻结摘要」（重档）或「轻档摘要」（轻档）——走重档进 in-design 设计冻结，或走轻档挑定零件写进「轻档摘要」；没装 design 插件时带 --skip-design，并在汇报里写明跳过了设计"
}

func inDesignError(t Transition) string {
	if t.Spec == nil {
		return "没有 spec 的 issues: 列着这个 issue——进 in-design 的是定稿的 spec，写好才翻"
	}
	if human := spec.ForHuman(*t.Spec); len(human) > 0 {
		return "spec 里还有等人定的，先 grill 再进 in-design：" + strings.Join(human, "；")
	}
	if !spec.TouchesUI(*t.Spec) {
		return "spec 不碰 UI（没有「前端交互」），不用设计，直接翻 todo"
	}
	if spec.HasFreezeSummary(*t.Spec) {
		return "spec 已有冻结摘要，设计做完了，直接翻 todo"
	}
	if spec.LightSummary(*t.Spec).Present {
		return "spec 已有轻档摘要——要改走重档，先删轻档摘要"
	}
	return ""
}

// evidenceHint is the way out of a refusal to flip to done when no PR is attached.
const evidenceHint = "没有 PR 时带 `--comment` 写明证据（线上数据、已合并的 PR、代码里能指到的检查）可以翻 done"

func unmergedError(open []PR) string {
	var parts []string
	for _, p := range open {
		parts = append(parts, fmt.Sprintf("%s#%d（%s）", p.Repo, p.Number, p.State))
	}
	return "还有 PR 没合并：" + strings.Join(parts, "、")
}

// sortedKeys is the keys of a set, sorted.
func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
