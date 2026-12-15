package trace

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// scanCommand is `dyna trace scan`.
func scanCommand(d Deps) *cobra.Command {
	scan := &cobra.Command{
		Use:           "scan",
		Short:         "扫本机一个时间窗内的 Claude Code 会话日志，按「项目 × idea-loop 版本」出体检表（会话数、轮数、上下文、token、费用、AI 干活时间、工具报错率、dyna 报错、绕路、压缩占比），再列 dyna 报错最多的子命令、绕路最多的对照表行、零读取的 reference；对得上登记项目的 issue 还读它在 GitHub 上的结果、状态时间线和 PR 上的评论，算人工介入（纠正轮：实现阶段人打断、批示的次数，决策轮：评估、设计阶段人回答 grill 的次数），只读，--no-github 关掉；--json 出完整数据；不调模型、不写任何仓库",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	registry.Mark(scan, registry.CallerSession, "")
	scan.Flags().String("since", defaultSince, "窗口起点：7d、30d、12h、30m（从现在往回数）或 2026-12-01（日期，当天 0 点）；终点是现在")
	scan.Flags().String("project", "", "只看这个项目（仓库名，不分大小写）")
	scan.Flags().Bool("refs", false, "终端摘要里列出每份 reference 的读取次数（按次数升序）")
	scan.Flags().Bool("no-github", false, "不读 GitHub：会话的 outcome 和 intervention 留空，汇总里没有 done 组和纠正轮、决策轮")
	scan.Flags().Bool("json", false, "输出完整数据的 JSON，不打印摘要")
	scan.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return nexterr.Plain("用法：dyna trace scan [--since 7d] [--project <仓库名>] [--refs] [--no-github] [--json]")
		}
		since, _ := cmd.Flags().GetString("since")
		project, _ := cmd.Flags().GetString("project")
		noGitHub, _ := cmd.Flags().GetBool("no-github")
		res, err := Scan(ScanOptions{Since: since, Project: project, NoGitHub: noGitHub}, d)
		if err != nil {
			return err
		}
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			return writeJSON(d.out(), res)
		}
		refs, _ := cmd.Flags().GetBool("refs")
		_, err = io.WriteString(d.out(), res.Summary(refs))
		return err
	}
	return scan
}

// width is how many columns of a terminal a string takes: a Chinese character takes two.
func width(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r >= 0x1100 && r <= 0x115F, r >= 0x2E80 && r <= 0xA4CF, r >= 0xAC00 && r <= 0xD7A3,
			r >= 0xF900 && r <= 0xFAFF, r >= 0xFE30 && r <= 0xFE6F, r >= 0xFF00 && r <= 0xFF60, r >= 0xFFE0 && r <= 0xFFE6:
			n += 2
		default:
			n++
		}
	}
	return n
}

// table lays rows out in columns, each as wide as its widest cell, left-aligned.
func table(rows [][]string) string {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	w := make([]int, cols)
	for _, r := range rows {
		for i, c := range r {
			w[i] = max(w[i], width(c))
		}
	}
	var b strings.Builder
	for _, r := range rows {
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", w[i]-width(c)+2))
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// clock writes a span as "45s", "12m" or "1h05m".
func clock(ms float64) string {
	if ms < 60_000 {
		return fmt.Sprintf("%ds", int(math.Round(ms/1000)))
	}
	minutes := int(math.Round(ms / 60_000))
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}
	return fmt.Sprintf("%dh%02dm", minutes/60, minutes%60)
}

// size writes a token count as "980", "148k" or "2.3M".
func size(n float64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d", int(math.Round(n)))
	case n < 999_500:
		return fmt.Sprintf("%dk", int(math.Round(n/1000)))
	}
	return fmt.Sprintf("%.1fM", n/1e6)
}

const none = "—"

func (s Stat) text(f func(float64) string) string {
	if s.Median == nil {
		return none
	}
	return f(*s.Median)
}

func whole(x float64) string { return fmt.Sprintf("%d", int(math.Round(x))) }

func percent(r Rate) string {
	if r.Value == nil {
		return none
	}
	if p := *r.Value * 100; p > 0 && p < 1 {
		return "<1%"
	}
	return fmt.Sprintf("%d%%", int(math.Round(*r.Value*100)))
}

// countStat is the median of a count, with how many sessions it is over when that is fewer than all (a session on no
// issue has no count).
func countStat(s Stat, sessions int) string {
	if s.Median == nil {
		return none
	}
	t := whole(*s.Median)
	if s.N < sessions {
		t += fmt.Sprintf("（%d 个有数）", s.N)
	}
	return t
}

func moneyStat(s Stat, sessions int) string {
	if s.Median == nil {
		return none
	}
	t := fmt.Sprintf("$%.2f", *s.Median)
	if s.N < sessions {
		t += fmt.Sprintf("（%d 个有价）", s.N)
	}
	return t
}

// dynaErrors says the median dyna error count per source: what dyna itself recorded, and what the log shows.
func dynaErrors(m Metrics) string {
	var parts []string
	if m.DynaErrorsCallLog.N > 0 {
		parts = append(parts, "记录 "+m.DynaErrorsCallLog.text(whole))
	}
	if m.DynaErrorsTranscript.N > 0 {
		parts = append(parts, "日志 "+m.DynaErrorsTranscript.text(whole))
	}
	if len(parts) == 0 {
		return none
	}
	return strings.Join(parts, " / ")
}

func (g Group) row() []string {
	project, version := g.Project, "未用 idea-loop"
	if project == "" {
		project = "（项目未知）"
	}
	if g.PluginVersion != nil {
		version = *g.PluginVersion
	}
	a := g.All
	return []string{
		project, version,
		fmt.Sprintf("%d / %d", a.N, g.Done.N),
		a.Turns.text(whole), a.HumanMessages.text(whole), a.AgentMS.text(clock), a.ContextMean.text(size), a.TokensTotal.text(size),
		moneyStat(a.CostUSD, a.N), percent(a.ToolErrorRate), dynaErrors(a), a.Bypass.text(whole), percent(a.CompactionShare),
		countStat(a.InterventionCorrection, a.N), countStat(a.InterventionDecision, a.N),
	}
}

type counted struct {
	name         string
	calls, count int
}

// top5 is the five biggest by count, ties by the second number then the name; only those with a count above zero.
func top5(items []counted) []counted {
	var kept []counted
	for _, it := range items {
		if it.count > 0 {
			kept = append(kept, it)
		}
	}
	sort.Slice(kept, func(i, j int) bool {
		a, b := kept[i], kept[j]
		if a.count != b.count {
			return a.count > b.count
		}
		if a.calls != b.calls {
			return a.calls > b.calls
		}
		return a.name < b.name
	})
	if len(kept) > 5 {
		kept = kept[:5]
	}
	return kept
}

// Summary is the text `scan` prints without --json.
func (r ScanResult) Summary(listRefs bool) string {
	var b strings.Builder
	since, _ := time.Parse(time.RFC3339, r.Window.Since)
	until, _ := time.Parse(time.RFC3339, r.Window.Until)
	const stamp = "2006-01-02 15:04"
	fmt.Fprintf(&b, "窗口 %s ~ %s，会话 %d 个", since.Local().Format(stamp), until.Local().Format(stamp), len(r.Sessions))
	if r.project != "" {
		fmt.Fprintf(&b, "（只看项目 %s）", r.project)
	}
	b.WriteString("\n\n")

	rows := [][]string{{"项目", "idea-loop 版本", "会话数（全部 / done）", "轮数", "人的消息", "AI 干活时间", "上下文均值", "token", "费用",
		"工具报错率", "dyna 报错（来源）", "绕路", "压缩占比", "纠正轮", "决策轮"}}
	for _, g := range r.Groups {
		rows = append(rows, g.row())
	}
	if len(r.Groups) == 0 {
		b.WriteString("窗口里没有会话。\n")
	} else {
		b.WriteString(table(rows))
		b.WriteString("每格是组内中位数（会话数、工具报错率、压缩占比除外）；dyna 报错的「记录」取自 dyna 自己写的调用记录，「日志」是从会话日志里看出的，两种不混着比；纠正轮（实现阶段人打断、批示的次数，含 PR 上的批示）和决策轮（评估、设计阶段人回答 grill 的次数）、done 数要读 GitHub，没有 issue 或读不到的会话不进这三项，写了「有数」的是进了几个。\n")
	}

	var cmds []counted
	for name, c := range r.Dyna {
		cmds = append(cmds, counted{name, c.Calls, c.Errors})
	}
	b.WriteString("\ndyna 报错最多的子命令（调用数、报错数）\n")
	if top := top5(cmds); len(top) == 0 {
		b.WriteString("  无\n")
	} else {
		for _, c := range top {
			fmt.Fprintf(&b, "  %s：调用 %d，报错 %d\n", c.name, c.calls, c.count)
		}
	}

	var detours []counted
	for name, n := range r.Bypass {
		detours = append(detours, counted{name: name, count: n})
	}
	b.WriteString("\n绕路最多的对照表行（绕开 dyna 手写的 gh / git，只算加载过 idea-loop 的会话）\n")
	if top := top5(detours); len(top) == 0 {
		b.WriteString("  无\n")
	} else {
		for _, c := range top {
			fmt.Fprintf(&b, "  %s：%d 次\n", c.name, c.count)
		}
	}

	b.WriteString("\n零读取的 reference\n")
	if r.cacheVersion == "" {
		b.WriteString("  找不到插件缓存（~/.claude/plugins/cache/*/idea-loop/<版本>/），列不出 reference\n")
	} else {
		zero := 0
		for _, ref := range r.References {
			if ref.Reads == 0 {
				zero++
			}
		}
		fmt.Fprintf(&b, "  %d 个（idea-loop %s 共 %d 份 reference，窗口内一次没读到的）\n", zero, r.cacheVersion, len(r.References))
		if listRefs {
			refs := append([]Reference(nil), r.References...)
			sort.SliceStable(refs, func(i, j int) bool {
				if refs[i].Reads != refs[j].Reads {
					return refs[i].Reads < refs[j].Reads
				}
				return refs[i].Path < refs[j].Path
			})
			for _, ref := range refs {
				fmt.Fprintf(&b, "  %4d  %s\n", ref.Reads, ref.Path)
			}
		}
	}

	if lines := r.github.lines(); len(lines) > 0 {
		b.WriteString("\nGitHub\n")
		for _, l := range lines {
			fmt.Fprintf(&b, "  %s\n", l)
		}
	}

	fmt.Fprintf(&b, "\n跳过 %d 份读不了的日志\n", r.Skipped)
	return b.String()
}
