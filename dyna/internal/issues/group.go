package issues

// A group is a parent issue and its sub-issues (GitHub sub-issues): the issues that change the same thing, or
// whose plans would overturn one another, discussed together in the parent's triage session. The parent is a
// one-off batch: once the group is discussed it goes in-progress (ParentNext), takes no new sub-issue (AddSub),
// is never dispatched, and its sub-issues are dispatched like any issue; `reconcile` flips it to done when they
// are all closed. The parent's body gathers each sub-issue's problem (ParentSections); its priority is the
// highest of its open sub-issues.

import (
	"fmt"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
	"github.com/spf13/cobra"
)

// SubIssue is one row of `sub list`.
type SubIssue struct {
	Number   int     `json:"number"`
	Title    string  `json:"title"`
	State    string  `json:"state"`
	Open     bool    `json:"open"`
	Priority *string `json:"priority"`
}

// AddSub hangs #child under #parent, moving it off any parent it had. A parent already in-progress takes no new
// sub-issue: its group was settled when it went there, what turns up later is an issue of its own.
func AddSub(gh GH, parent, child int) error {
	p, err := ReadIssue(gh, parent)
	if err != nil {
		return err
	}
	if p.State == "in-progress" {
		return fmt.Errorf("#%d 已经是 in-progress：这一组的范围已定，不再挂进新的子 issue；新发现的问题单独开 issue（摘出已有的子 issue 用 dyna issues sub remove）", parent)
	}
	c, err := ReadIssue(gh, child)
	if err != nil {
		return err
	}
	if _, err = gh([]string{"api", "-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/sub_issues", parent), "-F", fmt.Sprintf("sub_issue_id=%d", c.ID), "-F", "replace_parent=true"}); err != nil {
		return err
	}
	if IsRollout(p) && c.BlockedBy > 0 {
		// a step of a rollout is not held back by the rollout itself: the block it got while it was an issue of the
		// Project (before it was hung here) would never lift, the parent being open until the steps are done
		blockers, err := ListBlockers(gh, child)
		if err != nil {
			return err
		}
		for _, b := range blockers {
			if b.Number == parent {
				return RemoveBlocker(gh, child, parent)
			}
		}
	}
	return nil
}

// RemoveSub takes #child off #parent.
func RemoveSub(gh GH, parent, child int) error {
	c, err := ReadIssue(gh, child)
	if err != nil {
		return err
	}
	_, err = gh([]string{"api", "-X", "DELETE", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/sub_issue", parent), "-F", fmt.Sprintf("sub_issue_id=%d", c.ID)})
	return err
}

// CheckRemoveSubs refuses, before anything is written, taking every sub-issue off a parent that is in-progress:
// without sub-issues it is no parent, and an in-progress issue with none has no way to done.
func CheckRemoveSubs(gh GH, parent int, kids []int) error {
	p, err := ReadIssue(gh, parent)
	if err != nil {
		return err
	}
	if p.State != "in-progress" {
		return nil
	}
	subs, err := SubIssues(gh, parent)
	if err != nil {
		return err
	}
	gone := map[int]bool{}
	for _, k := range kids {
		gone[k] = true
	}
	for _, s := range subs {
		if !gone[s.Number] {
			return nil
		}
	}
	if len(subs) == 0 {
		return nil
	}
	return fmt.Errorf("#%d 是 in-progress，这次要摘的包括它最后一个子 issue：摘光后它不再是父 issue，却卡在 in-progress 没有出口，没摘；先把 #%d 关成 done 或 canceled（dyna issues set <docs> done|canceled %d）", parent, parent, parent)
}

// ListSubs are the sub-issues of #parent, open and closed.
func ListSubs(gh GH, parent int) ([]SubIssue, error) {
	kids, err := SubIssues(gh, parent)
	if err != nil {
		return nil, err
	}
	out := make([]SubIssue, 0, len(kids))
	for _, k := range kids {
		row := SubIssue{Number: k.Number, Title: k.Title, State: k.State, Open: k.Open}
		if p := PriorityOf(k.Labels); p != "" {
			row.Priority = &p
		}
		out = append(out, row)
	}
	return out, nil
}

// SyncParentPriority leaves #parent carrying the highest priority among its open sub-issues (none when none of
// them has one); returns that priority, "none" for none.
func SyncParentPriority(gh GH, parent int) (string, error) {
	kids, err := SubIssues(gh, parent)
	if err != nil {
		return "", err
	}
	best := len(Priorities)
	for _, k := range kids {
		if k.Open {
			if r := priorityRank(k.Labels); r < best {
				best = r
			}
		}
	}
	p := "none"
	if best < len(Priorities) {
		p = Priorities[best]
	}
	_, err = SetPriority(gh, parent, p)
	return p, err
}

// NewParent opens a parent issue over subs: the body has the parent's four sections, every sub-issue is open, and
// no open issue has the same title. It opens in triage (or backlog), hangs the sub-issues under it and gives it
// their highest priority. Nothing is created unless every check passed.
func NewParent(gh GH, title, body, state string, subs []int) (int, error) {
	return newParent(gh, title, body, state, subs, "")
}

// checkNewParent is what opening a parent checks before reading anything, on either platform: a title, the state
// (triage by default, or backlog) and the parent's four sections. Returns the state.
func checkNewParent(title, body, state string) (string, error) {
	if strings.TrimSpace(title) == "" {
		return "", fmt.Errorf("没给标题")
	}
	if state == "" {
		state = "triage"
	}
	if state != "backlog" && state != "triage" {
		return "", fmt.Errorf("父 issue 的 --state 只能是 backlog 或 triage（给的是「%s」）", state)
	}
	if errs := ParentBodyErrors(body); len(errs) > 0 {
		return "", fmt.Errorf("父 issue 的正文不合格，没开：%s", strings.Join(errs, "；"))
	}
	return state, nil
}

// newParent is NewParent that also gives the parent a `kind:` label when kind is not empty (a rollout parent).
func newParent(gh GH, title, body, state string, subs []int, kind string) (int, error) {
	state, err := checkNewParent(title, body, state)
	if err != nil {
		return 0, err
	}
	open, err := OpenIssues(gh, "")
	if err != nil {
		return 0, err
	}
	byNumber := map[int]Issue{}
	for _, i := range open {
		byNumber[i.Number] = i
		if strings.TrimSpace(i.Title) == strings.TrimSpace(title) {
			return 0, fmt.Errorf("已经有同标题的 open issue #%d，没开", i.Number)
		}
	}
	for _, n := range subs {
		if _, ok := byNumber[n]; !ok {
			return 0, fmt.Errorf("#%d 不是开着的 issue，没开", n)
		}
	}
	args := []string{"issue", "create", "--title", strings.TrimSpace(title), "--body", body}
	if state == "triage" {
		args = append(args, "--label", Label("triage"))
	}
	if kind != "" {
		args = append(args, "--label", KindPrefix+kind)
	}
	out, err := gh(args)
	if err != nil {
		return 0, err
	}
	m := createdRe.FindStringSubmatch(strings.TrimSpace(out))
	if m == nil {
		return 0, fmt.Errorf("gh issue create 没返回 issue 地址：%s", out)
	}
	var n int
	fmt.Sscanf(m[1], "%d", &n)
	for _, c := range subs {
		if err := AddSub(gh, n, c); err != nil {
			return n, fmt.Errorf("开了 #%d，挂 #%d 时出错（之后用 dyna issues sub add 补）：%v", n, c, err)
		}
	}
	if _, err := SyncParentPriority(gh, n); err != nil {
		return n, fmt.Errorf("开了 #%d 并挂好子 issue，同步优先级时出错（之后用 dyna issues sub add 重挂一个会再同步）：%v", n, err)
	}
	return n, nil
}

func subCommand(d Deps) *cobra.Command {
	group := registry.Group("sub", "父子 issue：挂、摘、列（GitHub 包 sub-issues，Linear 写 parentId）；挂和摘之后父 issue 的优先级取开着的子 issue 里最高的")
	// refs parses <parent> <child>... as Linear keys (FA-577).
	refs := func(args []string) (spec.IssueRef, []spec.IssueRef, error) {
		p, err := linearRef(args[1], "父 issue")
		if err != nil {
			return spec.IssueRef{}, nil, err
		}
		var kids []spec.IssueRef
		for _, a := range args[2:] {
			k, err := linearRef(a, "子 issue")
			if err != nil {
				return spec.IssueRef{}, nil, err
			}
			kids = append(kids, k)
		}
		return p, kids, nil
	}
	run := func(name, verb string, op func(GH, int, int) error, check func(GH, int, []int) error, linearOp func(*LinearClient, string, spec.IssueRef, []spec.IssueRef) ([]string, error)) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "sub", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 3 {
				return fmt.Errorf("usage: dyna issues sub %s <docs> <父 issue 号> <子 issue 号>...", name)
			}
			if s.linear {
				p, kids, err := refs(args)
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				lines, err := linearOp(lc, s.docs, p, kids)
				s.println(lines...)
				return err
			}
			p, err := num(args[1], "父 issue")
			if err != nil {
				return err
			}
			var kids []int
			for _, a := range args[2:] {
				k, err := num(a, "子 issue")
				if err != nil {
					return err
				}
				kids = append(kids, k)
			}
			if check != nil {
				if err := check(s.gh, p, kids); err != nil {
					return err
				}
			}
			for _, k := range kids {
				if err := op(s.gh, p, k); err != nil {
					return err
				}
				s.println(fmt.Sprintf("#%d: %s #%d", k, verb, p))
			}
			got, err := SyncParentPriority(s.gh, p)
			if err != nil {
				return err
			}
			s.println(fmt.Sprintf("#%d: 优先级 %s", p, got))
			return nil
		}
	}
	add := leaf("add <docs> <parent> <child>...", "挂：子 issue 挂到父 issue 下（原来挂在别处的移过来），再同步父 issue 的优先级；父 issue 已是 in-progress 的拒绝（范围已定，新问题单独开 issue）", registry.CallerSession, "dyna issues sub list <docs> <parent>",
		run("add", "挂到", AddSub, nil, LinearSubAdd))
	remove := leaf("remove <docs> <parent> <child>...", "摘：子 issue 从父 issue 下摘掉，再同步父 issue 的优先级；父 issue 已是 in-progress 时，摘光它的子 issue 会被拒绝（先把父 issue 关成 done 或 canceled），还有别的子 issue 时照旧", registry.CallerSession, "dyna issues sub list <docs> <parent>",
		run("remove", "摘离", RemoveSub, CheckRemoveSubs, LinearSubRemove))
	list := leaf("list <docs> <parent>", "列：JSON，父 issue 下的子 issue（开着的和关了的）", registry.CallerSession, "dyna issues show <docs> <n>",
		func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "sub", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues sub list <docs> <父 issue 号>")
			}
			if s.linear {
				p, err := linearRef(args[1], "父 issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				rows, err := LinearSubList(lc, s.docs, p)
				if err != nil {
					return err
				}
				s.json(rows)
				return nil
			}
			p, err := num(args[1], "父 issue")
			if err != nil {
				return err
			}
			rows, err := ListSubs(s.gh, p)
			if err != nil {
				return err
			}
			s.json(rows)
			return nil
		})
	group.AddCommand(add, remove, list)
	return group
}
