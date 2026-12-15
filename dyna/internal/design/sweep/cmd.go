package sweep

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// Deps is what the commands reach outside the process for.
type Deps struct {
	// Now is the clock; nil means the real one.
	Now func() time.Time
	// Stdout is where results go; nil means the process's.
	Stdout io.Writer
}

func (d Deps) now() time.Time {
	if d.Now == nil {
		return time.Now()
	}
	return d.Now()
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

// Command is the `sweep` group with the process's clock and stdout.
func Command() *cobra.Command { return CommandWith(Deps{}) }

func leaf(use, short, next string, run func(cmd *cobra.Command, args []string) error) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short, Args: cobra.ArbitraryArgs, SilenceUsage: true, SilenceErrors: true, RunE: run}
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &nexterr.Exit{Code: 1, Msg: err.Error() + "\n用法：dyna design sweep " + use}
	})
	registry.Mark(c, registry.CallerSession, next)
	return c
}

func (d Deps) print(cmd *cobra.Command, v any, text string) error {
	if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(v); err != nil {
			return err
		}
		_, err := d.out().Write(b.Bytes())
		return err
	}
	_, err := fmt.Fprintln(d.out(), text)
	return err
}

func dirArg(args []string, use string) (string, error) {
	if len(args) < 1 || args[0] == "" {
		return "", &nexterr.Exit{Code: 1, Msg: "用法：dyna design sweep " + use}
	}
	return args[0], nil
}

func refuse(err error) error { return &nexterr.Exit{Code: 2, Msg: err.Error()} }

func openingText(o Opening) string {
	var b strings.Builder
	if o.Unfinished != "" {
		fmt.Fprintln(&b, o.Unfinished)
	}
	base := o.Base
	if base == "" {
		base = "无"
	}
	fmt.Fprintf(&b, "范围：%s；起点：%s；隔 %d 天跑一次\n", o.Scope, base, o.Interval)
	fmt.Fprintf(&b, "上次没判完的状态：%d 个 %s\n", len(o.PendingStates), strings.Join(o.PendingStates, " "))
	fmt.Fprintf(&b, "没定的建议：%d 条；说过不要的：%d 条", o.OpenAdvice, len(o.Declined))
	return b.String()
}

// CommandWith is `dyna design sweep …`. Exit 0 = done, 1 = bad arguments or the record cannot be read or written,
// 2 = refused (the judgement says no; the record is left as it was).
func CommandWith(d Deps) *cobra.Command {
	root := registry.Group("sweep", "设计库清扫的清扫记录（<项目目录>/docs/design/sweep.json）：start 开跑、finish 跑完、show 读、advice 建议的记与定；pr 判这次能不能开清扫 PR")

	start := leaf("start <项目目录> [--interval <天>] [--json]", "开跑：读上次的起点、没判完的状态、没定的建议条数，报上次有没有没跑完，再记一笔开跑（不提交）", "", func(cmd *cobra.Command, args []string) error {
		dir, err := dirArg(args, "start <项目目录>")
		if err != nil {
			return err
		}
		r, err := Load(dir)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		interval, _ := cmd.Flags().GetInt("interval")
		r, o := Start(r, d.now(), interval)
		if err := Save(dir, r); err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		return d.print(cmd, o, openingText(o))
	})
	start.Flags().Int("interval", 0, "隔几天跑一次；给了就记下，没给用记录里的（默认 7）")
	start.Flags().Bool("json", false, "输出 JSON（unfinished、base、scope、pendingStates、openAdvice、declined、interval、lastFinish）")

	finish := leaf("finish <项目目录> --result <结论> [--base <提交>] [--pending <状态 id>]… [--json]", "跑完：记结论；不是「没跑成」时起点前移到 --base，--pending 记这次没判完的状态（下次一定在范围里）；没有开跑的清扫退出 2", "dyna design sweep start <项目目录>", func(cmd *cobra.Command, args []string) error {
		dir, err := dirArg(args, "finish <项目目录> --result <结论>")
		if err != nil {
			return err
		}
		r, err := Load(dir)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		result, _ := cmd.Flags().GetString("result")
		base, _ := cmd.Flags().GetString("base")
		pending, _ := cmd.Flags().GetStringArray("pending")
		r, err = End(r, d.now(), result, base, pending)
		if err != nil {
			return refuse(err)
		}
		if err := Save(dir, r); err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		return d.print(cmd, r, fmt.Sprintf("已记跑完：%s；起点 %s；没判完的状态 %d 个", result, r.Base, len(r.PendingStates)))
	})
	finish.Flags().String("result", "", "做完了 | 没做完 | 没跑成 | 没有要做的")
	finish.Flags().String("base", "", "这次对到的代码提交（基准分支的完整 SHA）；没跑成时不用给")
	finish.Flags().StringArray("pending", nil, "这次没判完的状态 id，可重复")
	finish.Flags().Bool("json", false, "输出 JSON（写好的整份记录）")

	show := leaf("show <项目目录> [--json]", "只读清扫记录，不写；从没清扫过的项目给空记录", "", func(cmd *cobra.Command, args []string) error {
		dir, err := dirArg(args, "show <项目目录>")
		if err != nil {
			return err
		}
		r, err := Load(dir)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		last := "从没跑完过"
		if r.LastFinish != nil {
			last = r.LastFinish.At + " " + r.LastFinish.Result
		}
		return d.print(cmd, r, fmt.Sprintf("上次跑完：%s；起点：%s；没判完的状态 %d 个；没定的建议 %d 条", last, r.Base, len(r.PendingStates), len(r.OpenAdvice)))
	})
	show.Flags().Bool("json", false, "输出 JSON（整份记录）")

	advice := registry.Group("advice", "DESIGN.md / TASTE.md 的建议：add 记一条没定的，decide 记人的采纳或不要")
	add := leaf("add <项目目录> --key <键> --target <文件> --text <一句话> [--json]", "记一条没定的建议；人说过不要的、已经开着的同一个键不再记（status 写 declined / open）", "", func(cmd *cobra.Command, args []string) error {
		dir, err := dirArg(args, "advice add <项目目录> --key <键> --target <文件> --text <一句话>")
		if err != nil {
			return err
		}
		key, _ := cmd.Flags().GetString("key")
		target, _ := cmd.Flags().GetString("target")
		text, _ := cmd.Flags().GetString("text")
		if key == "" || target == "" || text == "" {
			return &nexterr.Exit{Code: 1, Msg: "--key、--target、--text 都要给"}
		}
		r, err := Load(dir)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		r, status := AddAdvice(r, d.now(), Advice{Key: key, Target: target, Text: text})
		if status == "added" {
			if err := Save(dir, r); err != nil {
				return &nexterr.Exit{Code: 1, Msg: err.Error()}
			}
		}
		return d.print(cmd, map[string]any{"key": key, "status": status, "openAdvice": len(r.OpenAdvice)}, fmt.Sprintf("%s：%s", key, status))
	})
	add.Flags().String("key", "", "这条建议的键：同一件事每次用同一个（如目标文件加章节加一个短名）")
	add.Flags().String("target", "", "DESIGN.md 或 TASTE.md")
	add.Flags().String("text", "", "一句话：改什么；旧文、新文、为什么、图放在报告里")
	add.Flags().Bool("json", false, "输出 JSON（key、status、openAdvice）")
	decide := leaf("decide <项目目录> <键> <采纳|不要>", "记人对一条没定的建议的话：采纳的移出，不要的记下、之后 add 同一个键不再记", "dyna design sweep show <项目目录>", func(cmd *cobra.Command, args []string) error {
		if len(args) != 3 {
			return &nexterr.Exit{Code: 1, Msg: "用法：dyna design sweep advice decide <项目目录> <键> <采纳|不要>"}
		}
		r, err := Load(args[0])
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		r, err = Decide(r, args[1], args[2])
		if err != nil {
			return refuse(err)
		}
		if err := Save(args[0], r); err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		_, err = fmt.Fprintf(d.out(), "%s：%s；还没定的 %d 条\n", args[1], args[2], len(r.OpenAdvice))
		return err
	})
	advice.AddCommand(add, decide)

	prs := leaf("pr (--prs <文件> [--branches <文件>] | --unavailable <原因>) [--prefix <前缀>] [--json]", "判这次能不能开清扫 PR：读查到的 PR 列表和远端分支（不联网），只看分支名以前缀开头的，判四种情形之一：有开着的（不开新的，报链接和等了几天）、有没开的分支（对它重做自查、过了补开）、可以挑、查不了；人关掉没合并的记号列在 closed，不再提", "", func(cmd *cobra.Command, args []string) error {
		prefix, _ := cmd.Flags().GetString("prefix")
		if why, _ := cmd.Flags().GetString("unavailable"); why != "" {
			s := PRState{Verdict: PRUnavailable, Reason: why, Open: []OpenPR{}, Unopened: []Branch{}, Closed: []string{}}
			return d.print(cmd, s, prText(s))
		}
		prsFile, _ := cmd.Flags().GetString("prs")
		if prsFile == "" {
			return &nexterr.Exit{Code: 1, Msg: "要给 --prs（查到的 PR 列表）；查不了就给 --unavailable <原因>"}
		}
		b, err := os.ReadFile(prsFile)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		list, err := ParsePRs(b)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: err.Error()}
		}
		branches := []string{}
		if f, _ := cmd.Flags().GetString("branches"); f != "" {
			bb, err := os.ReadFile(f)
			if err != nil {
				return &nexterr.Exit{Code: 1, Msg: err.Error()}
			}
			branches = ParseBranches(bb)
		}
		s := JudgePRs(list, branches, prefix, d.now())
		return d.print(cmd, s, prText(s))
	})
	prs.Flags().String("prs", "", "PR 列表文件：gh pr list --state all --json number,url,state,headRefName,createdAt,body 的输出")
	prs.Flags().String("branches", "", "远端分支文件：git ls-remote --heads <远端> 的输出，或一行一个分支名；不给就不判没开的分支")
	prs.Flags().String("unavailable", "", "PR 列表查不了（没网、没权限）的原因；给了就判「查不了」")
	prs.Flags().String("prefix", DefaultPRPrefix, "清扫 PR 的分支名前缀")
	prs.Flags().Bool("json", false, "输出 JSON（verdict、mayOpen、open[number,url,branch,key,days]、unopened[branch,key]、closed、reason）")

	root.AddCommand(start, finish, show, advice, prs)
	return root
}
