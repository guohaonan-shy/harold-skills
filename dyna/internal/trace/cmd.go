package trace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/gitrun"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// Deps is what the commands reach outside the process through.
type Deps struct {
	Stdout io.Writer
	// Env is where HOME is read (nil: the process's); a scan looks for logs under it. Now is the clock of a scan
	// (nil: time.Now).
	Env home.Env
	Now func() time.Time
	// GH is gh aimed at a project's clone directory, for the reads of a scan (nil: the real gh).
	GH func(dir string) issues.GH
	// GitTop is the name of the git repository whose top directory contains dir, "" when dir is gone or not in
	// one; nil means ask git.
	GitTop func(dir string) string
	// refFiles is the reference files (paths from `skills/` on) of the installed idea-loop a scan lists: a Bash path
	// with a wildcard that points at one counts as a read of it. Only a scan sets it.
	refFiles []string
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func (d Deps) read() Deps {
	if d.GitTop == nil {
		d.GitTop = gitTop
	}
	return d
}

// gitTop is the directory name of the repository top that dir is in, "" when dir does not exist or is in none.
func gitTop(dir string) string {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	top, err := gitrun.Run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return filepath.Base(strings.TrimSpace(top))
}

// Command is the `trace` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("trace", "trace：本机 Claude Code 会话日志的体检（轮数、token、上下文、费用、耗时、压缩、工具报错、人发了几条消息），read 只读日志；scan 再只读 GitHub 上 issue 的结果、状态时间线与 PR 上的评论，算人工介入（--no-github 关掉）；health 按固定红线出周常健康度体检和提议表「健康度」节的行，只在 --write 时写快照文件；都不调模型、不写任何仓库")

	read := &cobra.Command{
		Use:           "read <日志文件>",
		Short:         "把一份会话日志读成会话级指标（轮数、token、上下文、费用、耗时、压缩、工具报错、人的消息数，加载的 skill（子代理加载的另列在 subagents.skills；主会话加载的先后另列在 skill_order，一次加载一项）、读过的 reference、dyna 调用与报错、绕开 dyna 手写 gh/git 的次数，及项目、issue、idea-loop 版本等标签）；同名目录下的子代理日志一并读；也读 claude -p --output-format stream-json 的事件流（回放留下的），按记录形状认格式，字段同名（事件流的输出 token 取结尾 result 事件按模型的汇总，output_tokens_from 说取自哪里）；给 --plugin-root 时另数读过的插件文件（plugin_files）和起过的 agent（agents）；--json 出 JSON",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	registry.Mark(read, registry.CallerSession, "")
	read.Flags().Bool("json", false, "输出一个 JSON 对象，不打印摘要")
	read.Flags().StringArray("plugin-root", nil, "插件所在的绝对目录（可多次）：给了才统计 plugin_files（Read 的路径，或 Bash 命令里写出的路径，落在它下面的，按相对插件根的路径计数）；不给时 plugin_files 和 agents 都是空对象")
	read.Flags().StringArray("plugin-rel-dir", nil, "插件在项目里的相对目录，如 idea-loop（可多次），只在同时给了 --plugin-root 时作补充：Bash 命令里以项目相对路径点名的插件文件也算进 plugin_files；Read 的路径是绝对的，由 --plugin-root 认；单给它不统计，plugin_files 和 agents 仍是空对象")
	read.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] == "" {
			return nexterr.Plain("用法：dyna trace read <日志文件> [--json] [--plugin-root <目录>]… [--plugin-rel-dir <相对目录>]…")
		}
		roots, _ := cmd.Flags().GetStringArray("plugin-root")
		relDirs, _ := cmd.Flags().GetStringArray("plugin-rel-dir")
		scope, err := NewPluginScope(roots, relDirs)
		if err != nil {
			return nexterr.Plain("%v", err)
		}
		s, err := ReadSessionWith(args[0], d.read(), scope)
		if err != nil {
			return nexterr.Plain("%v", err)
		}
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			return writeJSON(d.out(), s)
		}
		_, err = io.WriteString(d.out(), summary(s))
		return err
	}
	root.AddCommand(read, scanCommand(d), healthCommand(d))
	return root
}

func writeJSON(w io.Writer, v any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	_, err := w.Write(b.Bytes())
	return err
}

func duration(ms int64) string {
	s := ms / 1000
	h, m, sec := s/3600, s%3600/60, s%60
	switch {
	case h > 0:
		return fmt.Sprintf("%d 小时 %d 分", h, m)
	case m > 0:
		return fmt.Sprintf("%d 分 %d 秒", m, sec)
	}
	return fmt.Sprintf("%d 秒", sec)
}

func money(c *float64) string {
	if c == nil {
		return "未定价"
	}
	return fmt.Sprintf("$%.2f", *c)
}

func counts(m map[string]int) string {
	if len(m) == 0 {
		return "无"
	}
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if m[names[i]] != m[names[j]] {
			return m[names[i]] > m[names[j]]
		}
		return names[i] < names[j]
	})
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = fmt.Sprintf("%s %d", n, m[n])
	}
	return strings.Join(parts, "、")
}

// summary is the few lines `read` prints without --json.
func summary(s Session) string {
	var b strings.Builder
	issue, version := "无 issue", "未加载 idea-loop"
	if s.Issue != nil {
		issue = fmt.Sprintf("issue #%d", *s.Issue)
	}
	if s.PluginVersion != nil {
		version = "idea-loop " + *s.PluginVersion
	}
	project := s.Project
	if project == "" {
		project = "（项目未知）"
	}
	fmt.Fprintf(&b, "会话 %s：%s，%s，%s\n", s.SessionID, project, issue, version)
	fmt.Fprintf(&b, "模型 %s，Claude Code %s\n", s.Model, s.ClientVersion)
	fmt.Fprintf(&b, "%d 轮，人发了 %d 条消息，上下文压缩 %d 次\n", s.Turns, s.HumanMessages, s.Compactions)
	fmt.Fprintf(&b, "耗时 %s，其中 AI 干活 %s\n", duration(s.WallMS), duration(s.AgentMS))
	fmt.Fprintf(&b, "token：输入 %d，缓存读 %d，缓存写 %d，输出 %d（%s）；上下文峰值 %d，均值 %d\n",
		s.Tokens.Input, s.Tokens.CacheRead, s.Tokens.CacheWrite, s.Tokens.Output, outputFrom(s.OutputTokensFrom), s.Context.Peak, s.Context.Mean)
	fmt.Fprintf(&b, "费用 %s；子代理 %d 个，%s\n", money(s.CostUSD), s.Subagents.Count, money(s.Subagents.CostUSD))
	if len(s.UnpricedModels) > 0 {
		fmt.Fprintf(&b, "没有价格的模型：%s\n", strings.Join(s.UnpricedModels, "、"))
	}
	fmt.Fprintf(&b, "工具调用：%s\n", counts(s.ToolCalls))
	fmt.Fprintf(&b, "工具报错：%s；被人拒绝或打断 %d 次\n", counts(s.ToolErrors), s.ToolRejected)
	fmt.Fprintf(&b, "加载的 skill：%s\n", counts(s.Skills))
	fmt.Fprintf(&b, "读过的 reference：%s\n", counts(s.References))
	fmt.Fprintf(&b, "dyna 调用（日志里看得出的）：%s；报错：%s\n", counts(s.Dyna.Calls), counts(s.Dyna.Errors))
	fmt.Fprintf(&b, "绕开 dyna 手写的命令：%s\n", counts(s.Bypass))
	if len(s.PluginFiles) > 0 || len(s.Agents) > 0 {
		fmt.Fprintf(&b, "读过的插件文件：%s\n起过的 agent：%s\n", counts(s.PluginFiles), counts(s.Agents))
	}
	return b.String()
}

func outputFrom(from string) string {
	switch from {
	case OutputFromResult:
		return "取自汇总"
	case OutputFromReplies:
		return "取自逐条回复，没有汇总，偏小"
	case OutputFromTranscript:
		return "取自会话日志"
	}
	return from
}
