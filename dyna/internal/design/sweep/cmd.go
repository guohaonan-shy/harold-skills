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
	fmt.Fprintf(&b, "上次没判完的状态：%d 个 %s", len(o.PendingStates), strings.Join(o.PendingStates, " "))
	return b.String()
}

// CommandWith is `dyna design sweep …`. Exit 0 = done, 1 = bad arguments or the record cannot be read or written,
// 2 = refused (the judgement says no; the record is left as it was).
func CommandWith(d Deps) *cobra.Command {
	root := registry.Group("sweep", "设计库清扫的清扫记录（<项目目录>/docs/design/sweep.json）：start 开跑、finish 跑完、show 读")

	start := leaf("start <项目目录> [--interval <天>] [--json]", "开跑：读上次的起点和没判完的状态，报上次有没有没跑完，再记一笔开跑（不提交）", "", func(cmd *cobra.Command, args []string) error {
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
	start.Flags().Bool("json", false, "输出 JSON（unfinished、base、scope、pendingStates、interval、lastFinish）")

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
		return d.print(cmd, r, fmt.Sprintf("上次跑完：%s；起点：%s；没判完的状态 %d 个", last, r.Base, len(r.PendingStates)))
	})
	show.Flags().Bool("json", false, "输出 JSON（整份记录）")

	root.AddCommand(start, finish, show)
	return root
}
