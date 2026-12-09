package eval

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// Deps holds external dependencies for `eval` commands so tests can run them in memory.
type Deps struct {
	Env    home.Env
	EnvRaw []string // optional full environment slice; nil means os.Environ()
	Stdout io.Writer
	Stderr io.Writer
	Cwd    string
	Now    func() time.Time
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

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d Deps) envSlice() []string {
	if d.EnvRaw != nil {
		return append([]string(nil), d.EnvRaw...)
	}
	return os.Environ()
}

// Command is the `eval` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("eval", "skill 评测执行器：改前 / 改后回放（replay）、路由回归（route）、减法消融（ablate）")
	root.AddCommand(replayCommand(d), routeCommand(d), ablateCommand(d))
	return root
}

func absIfSet(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	return filepath.Abs(p)
}

func replayCommand(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "replay",
		Short: "跑 skill 规则改动的改前 / 改后回放：用改前插件（--base）与当前插件各跑一遍，匿名交给判官答是/否题，记录每边体检（trace）与改动核对（exercised），写 result.json；--run-large 跑大用例并追加到 PR 的 review loop 文件；--settle 按 annotations.md 重新结算；--list 列出用例与格式问题。退出码：0 过 · 1 不过/没测到改动 · 2 参数或用例格式错 · 3 大用例交 --run-large · 4 判定无结论 · 5 会话无产出",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("unknown argument: %s", args[0])}
			}
			return nil
		},
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			var o ReplayOptions
			var err error
			o.List, _ = f.GetBool("list")
			o.Case, _ = f.GetString("case")
			o.Settle, _ = f.GetString("settle")
			if o.Run, err = absIfSet(mustStr(f, "run")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			o.Base, _ = f.GetString("base")
			if o.Repo, err = absIfSet(mustStr(f, "repo")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.Out, err = absIfSet(mustStr(f, "out")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			o.Model, _ = f.GetString("model")
			o.TimeoutMin, _ = f.GetInt("timeout-min")
			o.TimeoutMinExplicit = f.Changed("timeout-min")
			if o.CasesRoot, err = absIfSet(mustStr(f, "cases-root")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.BeforePlugin, err = absIfSet(mustStr(f, "before-plugin")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.AfterPlugin, err = absIfSet(mustStr(f, "after-plugin")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.Worktree, err = absIfSet(mustStr(f, "worktree")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			o.RunLarge, _ = f.GetBool("run-large")
			o.PR, _ = f.GetInt("pr")
			if o.HomeRepo, err = absIfSet(mustStr(f, "home-repo")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.BeforeDyna, err = absIfSet(mustStr(f, "before-dyna")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.AfterDyna, err = absIfSet(mustStr(f, "after-dyna")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if rawCases := mustStr(f, "cases"); rawCases != "" {
				for _, part := range strings.Split(rawCases, ",") {
					if s := strings.TrimSpace(part); s != "" {
						o.Cases = append(o.Cases, s)
					}
				}
			}
			return d.runReplay(o)
		},
	}
	c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	})

	f := c.Flags()
	f.Bool("list", false, "列出全部回放用例并检查格式问题")
	f.String("case", "", "要跑的单个用例名")
	f.String("cases", "", "要跑的多个用例名，逗号分隔（用于 --run-large）")
	f.String("settle", "", "按用例旁的 annotations.md 推翻记录重新结算指定用例（配 --run）")
	f.String("run", "", "要结算的运行目录（配 --settle）")
	f.String("base", "", "改前插件取自哪个 git 引用（默认 main）")
	f.String("repo", "", "被测项目的 git 仓库目录（默认从 --worktree 或当前目录的 git 根取）")
	f.String("out", DefaultReplayOut, "运行产物输出目录")
	f.String("model", "", "传给 Claude 会话的模型别名")
	f.Int("timeout-min", DefaultTimeoutMin, "单个会话超时分钟数（普通回放默认 20，--run-large 默认 45）")
	f.String("cases-root", "", "用例根目录（其下放 cases/）")
	f.String("before-plugin", "", "改前插件目录（跳过从 --base 导出）")
	f.String("after-plugin", "", "改后插件目录")
	f.String("worktree", "", "工作树目录，等价于 --repo <dir> --after-plugin <dir>/idea-loop --cases-root <dir>/idea-loop/evals/retro")
	f.Bool("run-large", false, "当场跑大用例（起 agent、开浏览器不中止），结果追加到 PR 的 review loop 文件（必带 --pr）")
	f.Int("pr", 0, "PR 号（--run-large 必填，写进 <worktree>/.tmp/review-loop/<PR>.md）")
	f.String("home-repo", "", "home 仓库目录（用例带 home_commit 时必填）")
	f.String("before-dyna", "", "改前会话使用的 dyna 路径（覆盖 IDEA_LOOP_DYNA_BIN）")
	f.String("after-dyna", "", "改后会话使用的 dyna 路径（覆盖 IDEA_LOOP_DYNA_BIN）")

	registry.Mark(c, registry.CallerSession, "dyna eval replay --help")
	return c
}

func mustStr(f interface{ GetString(string) (string, error) }, name string) string {
	v, _ := f.GetString(name)
	return v
}
