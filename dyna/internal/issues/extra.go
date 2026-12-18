package issues

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/bypass"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/hookio"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// ---------- read: gh issue view ----------

// Comment is one comment on an issue.
type Comment struct {
	Author    string `json:"author"`
	CreatedAt string `json:"createdAt"`
	Body      string `json:"body"`
}

// Read is what `read` prints.
type Read struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	Open      bool      `json:"open"`
	URL       string    `json:"url"`
	Labels    []string  `json:"labels"`
	Assignees []string  `json:"assignees"`
	Body      string    `json:"body"`
	Comments  []Comment `json:"comments"`
}

// ReadView reads issue n with its comments (`gh issue view`).
func ReadView(gh GH, n int) (Read, error) {
	raw, err := gh([]string{"issue", "view", fmt.Sprint(n), "--json", "number,title,body,state,stateReason,url,labels,assignees,comments"})
	if err != nil {
		return Read{}, err
	}
	var v struct {
		Number      int    `json:"number"`
		Title       string `json:"title"`
		Body        string `json:"body"`
		State       string `json:"state"`
		StateReason string `json:"stateReason"`
		URL         string `json:"url"`
		Labels      []struct {
			Name string `json:"name"`
		} `json:"labels"`
		Assignees []struct {
			Login string `json:"login"`
		} `json:"assignees"`
		Comments []struct {
			Author struct {
				Login string `json:"login"`
			} `json:"author"`
			CreatedAt string `json:"createdAt"`
			Body      string `json:"body"`
		} `json:"comments"`
	}
	if err := decode(raw, &v); err != nil {
		return Read{}, err
	}
	r := Read{Number: v.Number, Title: v.Title, URL: v.URL, Body: v.Body, Labels: []string{}, Assignees: []string{}, Comments: []Comment{}}
	r.Open = strings.EqualFold(v.State, "open")
	for _, l := range v.Labels {
		r.Labels = append(r.Labels, l.Name)
	}
	for _, a := range v.Assignees {
		r.Assignees = append(r.Assignees, a.Login)
	}
	for _, c := range v.Comments {
		r.Comments = append(r.Comments, Comment{Author: c.Author.Login, CreatedAt: c.CreatedAt, Body: c.Body})
	}
	r.State = StateOf(r.Labels, r.Open, strings.ToLower(v.StateReason))
	return r, nil
}

func readCommand(d Deps) *cobra.Command {
	return leaf("read <docs> <n>", "JSON：#n 的标题、状态、label、负责人、正文和全部评论（包 gh issue view）；Linear 上另有优先级、父 issue，正文与评论里 uploads.linear.app 的文件带 key 下到本机临时目录，files 列出原链接与本地路径（下不了的写原因）", registry.CallerSession,
		"dyna issues show <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "read", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues read <docs> <issue 号>")
			}
			if s.linear {
				r, err := ref(args[1], "issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				files, why := s.linearFiles()
				v, err := LinearReadIssue(lc, s.docs, r, files, why, filepath.Join(s.tempDir(), "dyna-linear-files"))
				if err != nil {
					return err
				}
				s.json(v)
				return nil
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			r, err := ReadView(s.gh, n)
			if err != nil {
				return err
			}
			s.json(r)
			return nil
		})
}

// ---------- block: GitHub's "blocked by" relation ----------

// Blocker is an issue that blocks another.
type Blocker struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Open   bool   `json:"open"`
}

// AddBlocker makes #n blocked by #blocker. Refuses cross-group dependencies on a sub-issue whose parent is in
// integration-branch mode, directing the caller to block on the parent issue instead.
func AddBlocker(gh GH, docs string, n, blocker int) error {
	b, err := ReadIssue(gh, blocker)
	if err != nil {
		return err
	}
	if b.Parent != 0 {
		target, err := ReadIssue(gh, n)
		if err != nil {
			return err
		}
		if target.Parent != b.Parent {
			branch, found, err := parentIntegrationBranch(gh, docs, spec.IssueRef{Num: b.Parent}, b.Repo, nil)
			if err != nil {
				return err
			}
			if found {
				return fmt.Errorf("%s", formatCrossGroupBlockRefusal(docs, spec.IssueRef{Num: n}, spec.IssueRef{Num: blocker}, spec.IssueRef{Num: b.Parent}, branch))
			}
		}
	}
	_, err = gh([]string{"api", "-X", "POST", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/dependencies/blocked_by", n), "-F", fmt.Sprintf("issue_id=%d", b.ID)})
	return err
}

// RemoveBlocker makes #n no longer blocked by #blocker.
func RemoveBlocker(gh GH, n, blocker int) error {
	b, err := ReadIssue(gh, blocker)
	if err != nil {
		return err
	}
	_, err = gh([]string{"api", "-X", "DELETE", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/dependencies/blocked_by/%d", n, b.ID)})
	return err
}

// ListBlockers are the issues #n is blocked by.
func ListBlockers(gh GH, n int) ([]Blocker, error) {
	raw, err := gh([]string{"api", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/dependencies/blocked_by?per_page=100", n)})
	if err != nil {
		return nil, err
	}
	var rows []restIssue
	if err := decode(raw, &rows); err != nil {
		return nil, err
	}
	out := make([]Blocker, 0, len(rows))
	for _, r := range rows {
		it := rowOf(r)
		out = append(out, Blocker{Number: it.Number, Title: it.Title, State: it.State, Open: it.Open})
	}
	return out, nil
}

func blockCommand(d Deps) *cobra.Command {
	group := registry.Group("block", "挡路关系：标、去、列（GitHub 包 blocked_by，Linear 是 blocks 关系）")
	two := func(name string, op func(*session, int, int) error, linearOp func(*session, *LinearClient, spec.IssueRef, spec.IssueRef) error, done string) func(cmd *cobra.Command, args []string) error {
		return func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "block", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 3 {
				return fmt.Errorf("usage: dyna issues block %s <docs> <被挡的 issue 号> <挡路的 issue 号>", name)
			}
			if s.linear {
				n, err := linearRef(args[1], "issue")
				if err != nil {
					return err
				}
				b, err := linearRef(args[2], "挡路的 issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				if err := linearOp(s, lc, n, b); err != nil {
					return err
				}
				s.println(fmt.Sprintf("%s: "+done, n.Key, b.Key))
				return nil
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			b, err := num(args[2], "挡路的 issue")
			if err != nil {
				return err
			}
			if err := op(s, n, b); err != nil {
				return err
			}
			s.println(fmt.Sprintf("#%d: "+done, n, fmt.Sprintf("#%d", b)))
			return nil
		}
	}
	add := leaf("add <docs> <n> <blocker>", "标：#n 被 #blocker 挡着（非同组 issue 不能直接依赖集成分支父 issue 的子 issue，须改挂父 issue）", registry.CallerSession, "dyna issues block list <docs> <n>",
		two("add",
			func(s *session, n, b int) error { return AddBlocker(s.gh, s.docs, n, b) },
			func(s *session, lc *LinearClient, n, b spec.IssueRef) error {
				return LinearBlockAdd(lc, s.gh, s.docs, s.project.Repo, n, b)
			},
			"被 %s 挡着"))
	remove := leaf("remove <docs> <n> <blocker>", "去：#n 不再被 #blocker 挡着", registry.CallerSession, "dyna issues block list <docs> <n>",
		two("remove",
			func(s *session, n, b int) error { return RemoveBlocker(s.gh, n, b) },
			func(s *session, lc *LinearClient, n, b spec.IssueRef) error { return LinearBlockRemove(lc, n, b) },
			"不再被 %s 挡着"))
	list := leaf("list <docs> <n>", "列：JSON，挡着 #n 的 issue", registry.CallerSession, "dyna issues show <docs> <n>",
		func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "block", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues block list <docs> <issue 号>")
			}
			if s.linear {
				return s.linearRows(args[1], LinearBlockList)
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			rows, err := ListBlockers(s.gh, n)
			if err != nil {
				return err
			}
			s.json(rows)
			return nil
		})
	group.AddCommand(add, remove, list)
	return group
}

// ---------- guard: no hand-edited status labels ----------

// HandEditsStatus reports whether a shell command line adds or removes a status:* label with `gh issue edit`. What
// counts is decided by the row of the hand-written command table (internal/bypass) that is about it.
func HandEditsStatus(command string) bool { return bypass.Has(command, bypass.KeyIssueStatus) }

// GuardMessage is what a blocked command is told.
const GuardMessage = "不要用 gh issue edit 手改 status:* label：issue 的状态只从一个地方改，用 `dyna issues set <docs> <状态> <issue 号>`（先 `dyna issues check` 核对翻得了；`--help` 看参数）。别的 label（kind:、priority:、type:）照常用 gh issue edit。"

func guardCommand(d Deps) *cobra.Command {
	c := leaf("guard [command]", "拦下手写的 gh issue edit 加或去 status:* label，提示改用 dyna issues set；别的 label 放行。作钩子时也拦下会话对 Linear 连接器的写入工具，提示对应的 dyna issues 命令；读取工具放行", registry.CallerHook,
		"dyna issues set <docs> <状态> <issue 号>", func(cmd *cobra.Command, args []string) error {
			hook, _ := cmd.Flags().GetBool("hook")
			command := arg(args, 0)
			if hook {
				ev, ok := hookio.Parse(d.Stdin)
				if !ok {
					return nil
				}
				if msg, write := LinearConnectorWrite(ev.ToolName); write {
					return ev.PreToolDeny(d.out(), msg)
				}
				if ev.ToolName == "call_mcp_tool" {
					if msg, write := LinearConnectorWriteTool(ev.MCPServer, ev.MCPTool); write {
						return ev.PreToolDeny(d.out(), msg)
					}
				}
				if !ev.IsShellTool() {
					return ev.PreToolAllow(d.out())
				}
				if !HandEditsStatus(ev.Command) {
					return ev.PreToolAllow(d.out())
				}
				return ev.PreToolDeny(d.out(), GuardMessage)
			}
			if !HandEditsStatus(command) {
				return nil
			}
			return nexterr.Plain("%s", GuardMessage)
		})
	c.Flags().Bool("hook", false, "从 stdin 读 PreToolUse 事件；被拦时退出码 2、理由写到 stderr")
	return c
}
