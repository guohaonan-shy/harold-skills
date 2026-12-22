// Package session is the `session` module: session management (workspaces, chats, messages, the board's groups)
// through the control console this session runs in. Which console follows the runtime (`dyna runtime name`, and
// each `基于：` under it); a runtime with no implementation here is an error, never a guess at its commands.
package session

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/console"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/env"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

// Deps is what the commands reach outside the process through.
type Deps struct {
	Env           home.Env
	LookupEnv     home.LookupEnvFunc
	Stdout        io.Writer
	GH            func(dir string) issues.GH
	Keyring       issues.Keyring
	LinearGraphQL issues.LinearGraphQL
	// Cwd is the directory the session runs in (the project's runtime place is found from it); empty is the process's.
	Cwd string
}

func (d Deps) env() home.Env {
	if d.Env == nil {
		return home.OSEnv
	}
	return d.Env
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func (d Deps) cwd() string {
	if d.Cwd != "" {
		return d.Cwd
	}
	wd, _ := os.Getwd()
	return wd
}

// implementations are the consoles dyna drives, by the runtime they serve.
var implementations = map[string]func(e home.Env, lookup home.LookupEnvFunc) (console.Console, error){
	"orca": func(e home.Env, lookup home.LookupEnvFunc) (console.Console, error) {
		opts := env.ResolveOptions{
			HomeDir:   home.Dir(e),
			LookupEnv: env.LookupEnvFunc(home.ResolveLookupEnv(lookup, e)),
		}
		inDesign, err := env.Resolve(env.KeyOrcaStatusInDesign, opts)
		if err != nil {
			return nil, err
		}
		blocked, err := env.Resolve(env.KeyOrcaStatusBlocked, opts)
		if err != nil {
			return nil, err
		}
		todo, err := env.Resolve(env.KeyOrcaStatusTodo, opts)
		if err != nil {
			return nil, err
		}
		return console.Orca{
			Status: map[string]string{
				"in-design": inDesign.Value,
				"blocked":   blocked.Value,
				"todo":      todo.Value,
			},
			Env: e,
		}, nil
	},
}

// Implemented are the runtimes with an implementation, sorted.
func Implemented() []string {
	var out []string
	for n := range implementations {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Pick is the console for this session: the implementation named by the runtime, or by the first runtime it is
// based on that has one.
func Pick(e home.Env, cwd string) (console.Console, string, error) {
	return PickWith(e, nil, cwd)
}

// PickWith is like Pick, using lookup for environment variable presence checks when resolving dyna env keys.
func PickWith(e home.Env, lookup home.LookupEnvFunc, cwd string) (console.Console, string, error) {
	cur, err := runtime.CurrentOf(e, cwd)
	if err != nil {
		return nil, "", err
	}
	for _, name := range cur.Lineage {
		if newConsole, ok := implementations[name]; ok {
			c, err := newConsole(e, lookup)
			if err != nil {
				return nil, "", err
			}
			return c, name, nil
		}
	}
	return nil, "", nexterr.Plain("运行环境「%s」没有 dyna 的会话管理实现（有实现的：%s）：dyna session 用不了，会话管理照能力清单的退路做（dyna runtime show）",
		cur.Name, strings.Join(Implemented(), "、"))
}

func leaf(use, short string, run func(c console.Console, cmd *cobra.Command, args []string) error, d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: short, SilenceUsage: true, SilenceErrors: true}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		c, _, err := PickWith(d.env(), d.LookupEnv, d.cwd())
		if err != nil {
			return err
		}
		return run(c, cmd, args)
	}
	cmd.Flags().Bool("json", false, "打印 JSON")
	registry.Mark(cmd, registry.CallerSession, "")
	return cmd
}

func str(cmd *cobra.Command, name string) string {
	v, _ := cmd.Flags().GetString(name)
	return v
}

func emit(d Deps, cmd *cobra.Command, v any, text string) error {
	if j, _ := cmd.Flags().GetBool("json"); j {
		enc := json.NewEncoder(d.out())
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	_, err := fmt.Fprintln(d.out(), text)
	return err
}

// projectWorkspace fills the repository (and, for home, the base) of a workspace opened for a project's issue:
// home for a multi-repository project (the issue branch is then bound to the project); the clone otherwise.
func projectWorkspace(d Deps, o *console.OpenOptions, project string) error {
	if project == "" {
		return nil
	}
	if o.Repo != "" {
		return nexterr.Plain("--repo 和 --project 只给一个：--project 由 dyna 选 clone 还是 home")
	}
	ws, err := home.SessionWorkspace(project, d.env())
	if err != nil {
		return err
	}
	o.Repo = ws.Repo
	if !ws.MultiRepo {
		if o.Issue != "" {
			base, err := issues.ResolveSessionBase(issues.Deps{
				Env:           d.env(),
				GH:            d.GH,
				Keyring:       d.Keyring,
				LinearGraphQL: d.LinearGraphQL,
			}, ws.Docs, o.Issue, o.Base)
			if err != nil {
				return err
			}
			o.Base = base
		}
		return nil
	}
	o.Base = ws.Base
	if o.Issue == "" {
		return home.Bind(o.Branch, project, d.env())
	}
	return nil
}

func describe(w console.Workspace) string {
	group := w.Group
	if group == "" {
		group = "（" + w.Status + "）"
	}
	return fmt.Sprintf("%s  %s  %s  %s", w.Path, w.Branch, group, w.Title)
}

func applyTier(d Deps, tierFlag string, agent, model, effort *string) error {
	if strings.TrimSpace(tierFlag) == "" {
		return nil
	}
	rt, err := env.ResolveTier(tierFlag, env.ResolveOptions{
		HomeDir:   home.Dir(d.env()),
		LookupEnv: env.LookupEnvFunc(home.ResolveLookupEnv(d.LookupEnv, d.env())),
	})
	if err != nil {
		return err
	}
	if rt.Spec.IsEmpty() {
		return nil
	}
	if *agent == "" {
		*agent = rt.Spec.Provider
	}
	if *model == "" {
		*model = rt.Spec.Model
	}
	if *effort == "" && *model != "" {
		*effort = rt.Spec.Effort
	}
	return nil
}

const moduleLong = `会话管理：开工作区和 chat、给会话发消息、等这一轮结束、读回复、列会话与工作区、设分组与标题、收工作区。

由哪个控制台做，跟着运行环境走（dyna runtime name；说明开头写「基于：<名>」的，往上找到第一个有实现的）。现在有实现的：orca。运行环境没有实现的，每条命令都报错退出 1，会话管理照能力清单的退路做。

分组：triage、in-design、todo、in-progress、in-review、blocked、done。人加的列在 Orca 里对应的看板列 id 读 dyna env 的 orca.status.in-design（默认 status-7）与 orca.status.blocked（默认 status-6）、orca.status.todo（默认空，未配置时保留原列，list 返回空），其余四个用控制台默认列。

每条命令加 --json 打印机器可读的结果。`

// Command is the `session` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("session", "会话管理：开工作区和 chat、发消息、等这一轮结束、读回复、列会话、设分组与标题、收工作区；由当前运行环境的控制台做")
	root.Long = moduleLong

	open := leaf("open", "开一个工作区（--project 与 --issue 会复用同项目同号工作区或接回已有 issue 分支，复用返回 reused: true；--repo 的 worktree），给了 --prompt 就在里面开一个 chat 并发出它；再按 --title、--group 归位。打印工作区（路径、分支、标题、分组）和 chat 的会话 id；开了但归位没成也退出 1，报错里有路径和会话 id",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			o := console.OpenOptions{Repo: str(cmd, "repo"), Name: str(cmd, "name"), Branch: str(cmd, "branch"), Base: str(cmd, "base"),
				Title: str(cmd, "title"), Group: str(cmd, "group"), Issue: str(cmd, "issue"),
				Agent: str(cmd, "agent"), Model: str(cmd, "model"), Effort: str(cmd, "effort"), Prompt: str(cmd, "prompt")}
			tierFlag := str(cmd, "tier")
			if strings.TrimSpace(tierFlag) != "" {
				if err := applyTier(d, tierFlag, &o.Agent, &o.Model, &o.Effort); err != nil {
					return err
				}
			} else if o.Group == "in-design" && o.Prompt != "" {
				pref, err := env.ResolveDesignLaunch(env.ResolveOptions{
					HomeDir:   home.Dir(d.env()),
					LookupEnv: env.LookupEnvFunc(home.ResolveLookupEnv(d.LookupEnv, d.env())),
				}, false)
				if err != nil {
					return err
				}
				if o.Agent == "" {
					o.Agent = pref.Agent
				}
				if o.Model == "" {
					o.Model = pref.Model
				}
				if o.Effort == "" && o.Model != "" {
					o.Effort = pref.Effort
				}
			}
			res, err := openProject(d, c, o, str(cmd, "project"))
			if err != nil {
				return err
			}
			text := describe(res.Workspace)
			if res.Session != nil {
				text += "\n会话 " + res.Session.ID
			}
			return emit(d, cmd, res, text)
		}, d)
	open.Args = cobra.NoArgs
	open.Flags().String("repo", "", "主 checkout 的目录（工作区是它的 worktree）；给了 --project 就不用给")
	open.Flags().String("project", "", "issue 所在的项目（dyna home projects 的名字）：多仓库项目（ISSUE_TRACKER.md 有「仓库」表）的工作区开在 home 上、从 home 的主分支起，要给 --branch；其余开在项目的 clone 上")
	open.Flags().String("name", "", "工作区的名字（也是目录名）")
	open.Flags().String("branch", "", "分支；只有 origin 有时先在本地建出来；不给由控制台定")
	open.Flags().String("base", "", "新分支从哪个 ref 起，如 origin/main；单仓库项目带 --project 和 --issue 且未传或传入项目主分支时，集成分支子 issue 自动改用 origin/<父集成分支>；其余不给用仓库默认")
	open.Flags().String("title", "", "标题，如「<仓库名>#<号> <标题>」")
	open.Flags().String("group", "", "分组：triage、in-design、todo、in-progress、in-review、blocked、done")
	open.Flags().String("issue", "", "关联的 issue：GitHub 的号（12），或 Linear 的号（FA-123）、链接；Linear 的挂成 Linear issue")
	open.Flags().String("tier", "", "模型档位：t1 / t2 / t3 / t4（读 dyna env 的 tier.<档位>，可被 --agent / --model / --effort 逐字段覆盖；传入时不再读 design.*）")
	open.Flags().String("agent", "", "chat 用哪个 agent；不给用控制台的默认 agent（in-design 会先读 dyna env 的 design.agent）")
	open.Flags().String("model", "", "chat 用哪个模型 id；不给用默认（in-design 会先读 dyna env 的 design.model）")
	open.Flags().String("effort", "", "模型的思考强度（如 low / medium / high，需配 --model；in-design 会先读 dyna env 的 design.effort）")
	open.Flags().String("prompt", "", "在工作区里开 chat 并发出的第一条消息；不给就只开工作区")

	chat := leaf("chat", "在已有工作区里开一个 chat 并发出 --prompt，打印会话 id",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			focus, _ := cmd.Flags().GetBool("focus")
			o := console.ChatOptions{
				Workspace: str(cmd, "workspace"),
				Agent:     str(cmd, "agent"),
				Model:     str(cmd, "model"),
				Effort:    str(cmd, "effort"),
				Prompt:    str(cmd, "prompt"),
				Focus:     focus,
			}
			if err := applyTier(d, str(cmd, "tier"), &o.Agent, &o.Model, &o.Effort); err != nil {
				return err
			}
			s, err := c.Chat(o)
			if err != nil {
				return err
			}
			return emit(d, cmd, s, "会话 "+s.ID)
		}, d)
	chat.Args = cobra.NoArgs
	chat.Flags().String("workspace", "", "工作区路径")
	chat.Flags().String("tier", "", "模型档位：t1 / t2 / t3 / t4（读 dyna env 的 tier.<档位>，可被 --agent / --model / --effort 逐字段覆盖）")
	chat.Flags().String("agent", "", "用哪个 agent；不给用控制台的默认 agent")
	chat.Flags().String("model", "", "用哪个模型 id；不给用默认")
	chat.Flags().String("effort", "", "模型的思考强度（如 low / medium / high，需配 --model）")
	chat.Flags().String("prompt", "", "第一条消息")
	chat.Flags().Bool("focus", false, "开完把焦点切到这个新 chat")

	send := leaf("send <会话 id|self> <原文>", "给一个会话发一条消息（会话忙就排在这一轮后面），打印 request id，交给 wait 等这一轮结束",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			s, err := c.Send(args[0], args[1])
			if err != nil {
				return err
			}
			return emit(d, cmd, s, "request "+s.Request)
		}, d)
	send.Args = cobra.ExactArgs(2)

	wait := leaf("wait <request id>", "等 send 发出的那条消息所在的一轮结束：反复等，每次最多控制台允许的上限，直到结束或 --limit 用完。结束退出 0（outcome 是 success 才是答了，读回复用 read）；--limit 用完退出 2（status timed_out）；控制台说不清的（status 写原因）退出 1",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetDuration("limit")
			w, err := c.Wait(args[0], limit)
			if err != nil {
				return err
			}
			if err := emit(d, cmd, w, fmt.Sprintf("%s %s（等了 %d 轮、%d 秒）", w.Status, w.Outcome, w.Rounds, w.Waited)); err != nil {
				return err
			}
			switch w.Status {
			case "done":
				return nil
			case "timed_out":
				return &nexterr.Exit{Code: 2}
			}
			return &nexterr.Exit{Code: 1}
		}, d)
	wait.Args = cobra.ExactArgs(1)
	wait.Flags().Duration("limit", 10*time.Minute, "最多等多久，如 30m")

	read := leaf("read <会话 id|self>", "读一个会话的对话（最新的在最后）和它这一轮的状态",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			t, err := c.Read(args[0], limit)
			if err != nil {
				return err
			}
			var b strings.Builder
			fmt.Fprintf(&b, "会话 %s（%s）", t.Session, t.State)
			for _, e := range t.Entries {
				fmt.Fprintf(&b, "\n[%s] %s", e.Role, e.Text)
			}
			return emit(d, cmd, t, b.String())
		}, d)
	read.Args = cobra.ExactArgs(1)
	read.Flags().Int("limit", 20, "最新的几条")

	list := leaf("list", "列没归档的工作区（路径、分支、标题、分组、看板列 id）和各自的会话（id、状态）",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			ws, err := c.List(str(cmd, "group"), limit)
			if err != nil {
				return err
			}
			lines := make([]string, len(ws))
			for i, w := range ws {
				lines[i] = describe(w)
				for _, s := range w.Sessions {
					lines[i] += "\n  会话 " + s.ID + " " + s.State
				}
			}
			return emit(d, cmd, map[string]any{"workspaces": ws}, strings.Join(lines, "\n"))
		}, d)
	list.Args = cobra.NoArgs
	list.Flags().String("group", "", "只列这个分组的")
	list.Flags().Int("limit", 0, "最多几个（0 不限）")

	set := leaf("set", "把工作区移到 --group、标题改成 --title（只给一个就只改一个）",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			w, err := c.Set(str(cmd, "workspace"), str(cmd, "group"), str(cmd, "title"))
			if err != nil {
				return err
			}
			if str(cmd, "group") == "todo" && w.Group != "todo" {
				fmt.Fprintln(cmd.ErrOrStderr(), "提示：orca.status.todo 未配置，已跳过改列，保留工作区原分组")
			}
			return emit(d, cmd, w, describe(w))
		}, d)
	set.Args = cobra.NoArgs
	set.Flags().String("workspace", "", "工作区路径（自己的就是 $PWD）")
	set.Flags().String("group", "", "分组：triage、in-design、todo、in-progress、in-review、blocked、done")
	set.Flags().String("title", "", "标题")

	closeCmd := leaf("close <工作区路径>", "收工作区：照 dyna worktree remove 停掉里面的进程、删 worktree 和分支（有没提交的改动就拒绝，--force 才删）；--end-self 再结束本会话。先 cd 出工作区再跑",
		func(c console.Console, cmd *cobra.Command, args []string) error {
			force, _ := cmd.Flags().GetBool("force")
			end, _ := cmd.Flags().GetBool("end-self")
			if j, _ := cmd.Flags().GetBool("json"); j {
				var log strings.Builder
				if err := c.Close(&log, args[0], str(cmd, "repo"), force, end); err != nil {
					return err
				}
				lines := strings.FieldsFunc(log.String(), func(r rune) bool { return r == '\n' })
				return emit(d, cmd, map[string]any{"closed": args[0], "endSelf": end, "log": lines}, "")
			}
			return c.Close(d.out(), args[0], str(cmd, "repo"), force, end)
		}, d)
	closeCmd.Args = cobra.ExactArgs(1)
	closeCmd.Flags().String("repo", "", "主 checkout 的目录；不给就从工作区自己找")
	closeCmd.Flags().Bool("force", false, "有没提交的改动也删")
	closeCmd.Flags().Bool("end-self", false, "收完再结束本会话（会话收尾用）")

	root.AddCommand(open, chat, send, wait, read, list, set, closeCmd, blockCommand(d), unblockCommand(d), blockedCommand(d))
	return root
}
