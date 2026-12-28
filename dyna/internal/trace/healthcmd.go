package trace

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

const healthUsage = "用法：dyna trace health [--since 7d] [--refs-since 30d] [--snapshot <路径>] [--write] [--no-github] [--json]"

// healthCommand is `dyna trace health`.
func healthCommand(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:           "health",
		Short:         "本机的周常健康度体检：扫一次 --refs-since 窗口的会话日志，从中切出 --since 窗口，按固定红线判 dyna 子命令报错（去掉测试运行与校验类命令）、绕路、登记开发项目的趋势（纠正轮、AI 干活时间、单会话费用、压缩占比、工具报错率，样本 ≥ 10 个会话才判）、零读取的 reference（去掉插件仓库首次提交不满窗口的新文件）和换代提醒（主力模型比 ~/.idea-loop/evolve/runs.jsonl 最后一行），出提议表「健康度」节的行与要不要推送；--write 把当天的聚合数写进 --snapshot 文件（同一天覆盖那一行，不存会话正文），不带它不写任何文件；--json 出完整数据；不调模型",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	registry.Mark(c, registry.CallerSession, "")
	c.Flags().String("since", defaultSince, "报错、绕路、趋势与主力模型的窗口：7d、12h、30m（从现在往回数）或 2026-12-01（日期）")
	c.Flags().String("refs-since", defaultRefsSince, "零读取 reference 的窗口，写法同 --since")
	c.Flags().String("snapshot", "", "快照文件（每行一天的聚合数）；只在 --write 时写")
	c.Flags().Bool("write", false, "把当天这一行写进 --snapshot 文件（已有当天的行就覆盖它）")
	c.Flags().Bool("no-github", false, "不读 GitHub：不判纠正轮")
	c.Flags().Bool("json", false, "输出完整数据的 JSON，不打印摘要")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return nexterr.Plain(healthUsage)
		}
		since, _ := cmd.Flags().GetString("since")
		refsSince, _ := cmd.Flags().GetString("refs-since")
		snapshot, _ := cmd.Flags().GetString("snapshot")
		write, _ := cmd.Flags().GetBool("write")
		noGitHub, _ := cmd.Flags().GetBool("no-github")
		if write && strings.TrimSpace(snapshot) == "" {
			return nexterr.Plain("--write 要配 --snapshot <路径>：写进哪个快照文件。%s", healthUsage)
		}
		h, err := RunHealth(HealthOptions{Since: since, RefsSince: refsSince, NoGitHub: noGitHub}, d)
		if err != nil {
			return err
		}
		if write {
			if err := WriteSnapshot(snapshot, h); err != nil {
				return nexterr.Plain("写快照 %s 失败：%v", snapshot, err)
			}
		}
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			return writeJSON(d.out(), h)
		}
		s := h.Summary()
		if write {
			s += fmt.Sprintf("\n已写入快照 %s（%s 这一行）\n", snapshot, h.Date)
		}
		_, err = io.WriteString(d.out(), s)
		return err
	}
	return c
}

// Summary is the text `health` prints without --json.
func (h Health) Summary() string {
	var b strings.Builder
	stamp := func(s string) string {
		t, _ := time.Parse(time.RFC3339, s)
		return t.Local().Format("2006-01-02 15:04")
	}
	fmt.Fprintf(&b, "健康度体检 %s：窗口 %s ~ %s，会话 %d 个；reference 窗口从 %s 起\n\n",
		h.Date, stamp(h.Window7d.Since), stamp(h.Window7d.Until), h.sessions7d, stamp(h.Window30d.Since))

	b.WriteString("登记开发项目（只算加载 idea-loop 的会话；样本 ≥ 10 个才判红线）\n")
	if len(h.Projects) == 0 {
		b.WriteString("  无\n")
	} else {
		rows := [][]string{{"项目", "会话数", "AI 干活时间", "费用", "压缩占比", "工具报错率", "纠正轮"}}
		for _, p := range h.Projects {
			correction := "未读 GitHub"
			if p.CorrectionRounds != nil {
				correction = p.CorrectionRounds.text(whole)
			}
			toolErr := none
			if p.ToolErrorRate.Median != nil {
				toolErr = pct(*p.ToolErrorRate.Median)
			}
			rows = append(rows, []string{p.Project, fmt.Sprintf("%d", p.N), p.AgentMS.text(clock), moneyStat(p.CostUSD, p.N), percent(p.CompactionShare), toolErr, correction})
		}
		b.WriteString(table(rows))
	}

	b.WriteString("\n超线的项目趋势\n")
	if len(h.TrendAlerts) == 0 {
		b.WriteString("  无\n")
	}
	for _, a := range h.TrendAlerts {
		name, value := trendText(a.Metric, a.Value)
		_, line := trendText(a.Metric, a.Threshold)
		fmt.Fprintf(&b, "  %s：%s %s（红线 %s，%d 个会话）\n", a.Project, name, value, line, a.N)
	}

	b.WriteString("\n超线的 dyna 子命令（去掉测试运行与校验类命令）\n")
	if len(h.DynaAlerts) == 0 {
		b.WriteString("  无\n")
	}
	for _, a := range h.DynaAlerts {
		fmt.Fprintf(&b, "  %s：调用 %d，报错 %d（%s）\n", a.Command, a.Calls, a.Errors, pct(a.Rate))
	}

	b.WriteString("\n超线的绕路（手写 gh / git）\n")
	if len(h.BypassAlerts) == 0 {
		b.WriteString("  无\n")
	}
	for _, a := range h.BypassAlerts {
		fmt.Fprintf(&b, "  %s：%d 次%s，该用 dyna %s\n", a.Key, a.Count, a.sourceSuffix(), strings.Join(a.Dyna, " / dyna "))
	}

	b.WriteString("\n零读取的 reference\n")
	switch {
	case h.cacheVersion == "":
		b.WriteString("  找不到插件缓存（~/.claude/plugins/cache/*/idea-loop/<版本>/），列不出 reference\n")
	default:
		fmt.Fprintf(&b, "  %d 份（idea-loop %s 共 %d 份 reference）\n", len(h.ZeroReadRefs), h.cacheVersion, h.refsAvailable)
		if h.noClone {
			b.WriteString("  找不到插件仓库的本地 clone（登记项目里含 idea-loop/skills/ 的那个），新文件没有排除\n")
		}
		for _, z := range h.ZeroReadRefs {
			fmt.Fprintf(&b, "  %s\n", z.Path)
		}
	}

	b.WriteString("\n换代提醒\n")
	r := h.EvolveReminder
	switch {
	case r.Model == "":
		b.WriteString("  窗口里没有加载 idea-loop 的会话，不判\n")
	case r.LastModel == nil:
		fmt.Fprintf(&b, "  主力模型 %s；还没跑过换代对照：新模型平替选型走 /idea-loop:model-bench，主力底线模型整体换代走 /idea-loop:evolve\n", r.Model)
	case r.Needed:
		fmt.Fprintf(&b, "  主力模型 %s，上次换代对照（%s）是 %s：新模型平替选型走 /idea-loop:model-bench，主力底线模型整体换代走 /idea-loop:evolve\n", r.Model, *r.LastDate, *r.LastModel)
	default:
		fmt.Fprintf(&b, "  主力模型 %s，和上次换代对照（%s）相同，不用提醒\n", r.Model, *r.LastDate)
	}

	if lines := h.github.lines(); len(lines) > 0 {
		b.WriteString("\nGitHub\n")
		for _, l := range lines {
			fmt.Fprintf(&b, "  %s\n", l)
		}
	}
	push := "否"
	if h.ShouldPush {
		push = "是"
	}
	fmt.Fprintf(&b, "\n提议表「健康度」节 %d 行；要推送：%s\n", len(h.ProposalRows), push)
	return b.String()
}
