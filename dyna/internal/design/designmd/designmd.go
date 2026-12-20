// Package designmd implements offline minimal-harness lint and diff for DESIGN.md (`dyna design md`).
package designmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/hookio"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// MaxBodyChars is the maximum allowed UTF-8 character count of a minimal DESIGN.md body
// (excluding YAML frontmatter and leading/trailing whitespace).
const MaxBodyChars = 2000

// Finding is a single lint error or warning with its rule name and 1-based line number.
type Finding struct {
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

// Summary counts error and warning findings.
type Summary struct {
	Errors   int `json:"errors"`
	Warnings int `json:"warnings"`
}

// Report is the JSON output of `dyna design md lint`.
type Report struct {
	Findings []Finding `json:"findings"`
	Summary  Summary   `json:"summary"`
}

// DiffFindings lists findings added or resolved between before and after.
type DiffFindings struct {
	Added    []Finding `json:"added"`
	Resolved []Finding `json:"resolved"`
}

// DiffReport is the JSON output of `dyna design md diff`.
type DiffReport struct {
	Regression bool         `json:"regression"`
	Before     Summary      `json:"before"`
	After      Summary      `json:"after"`
	Findings   DiffFindings `json:"findings"`
}

// IsDesignMd reports whether path names a file called exactly DESIGN.md.
func IsDesignMd(path string) bool { return path != "" && filepath.Base(path) == "DESIGN.md" }

// Command returns the `design md` command group.
func Command() *cobra.Command {
	g := registry.Group("md", "项目的 DESIGN.md：离线极简护栏检查（lint、diff）")
	g.AddCommand(lintCommand(), diffCommand())
	return g
}

func lintCommand() *cobra.Command {
	c := &cobra.Command{
		Use:           "lint [DESIGN.md]",
		Short:         "离线极简护栏 lint：校验 4 节骨架、2000 字上限、禁 token 镜像、禁裸色号/数值表与日期先例（旧 13 章文件仅给迁移 warning）；直接跑有 error 退出 1，--hook 有 error 退出 2 写 stderr",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().Bool("hook", false, "从标准输入读 PostToolUse 事件")
	registry.Mark(c, registry.CallerSession, "")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if hook, _ := cmd.Flags().GetBool("hook"); hook {
			return lintHook(cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		}
		if len(args) != 1 {
			return &nexterr.Exit{Code: 1, Msg: "用法：dyna design md lint <DESIGN.md>（hook 里用 dyna design md lint --hook）"}
		}
		raw, err := os.ReadFile(args[0])
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design md lint: 读不了 %s（%v）", args[0], err)}
		}
		rep := Lint(string(raw))
		if err := writeJSON(cmd.OutOrStdout(), rep); err != nil {
			return err
		}
		if rep.Summary.Errors > 0 {
			return &nexterr.Exit{Code: 1}
		}
		return nil
	}
	return c
}

func lintHook(stdin io.Reader, outw, errw io.Writer) error {
	ev, ok := hookio.Parse(stdin)
	if !ok {
		return nil
	}
	path := ev.FilePath
	if !IsDesignMd(path) {
		return ev.PostToolAllow(outw)
	}
	if st, err := os.Stat(path); err != nil || st == nil {
		return ev.PostToolAllow(outw)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ev.PostToolAllow(outw)
	}
	rep := Lint(string(raw))
	if msg := renderErrors(rep, path); msg != "" {
		return ev.PostToolFeedback(outw, msg)
	}
	if msg := renderWarnings(rep, path); msg != "" {
		fmt.Fprintln(errw, msg)
	}
	return ev.PostToolAllow(outw)
}

func renderErrors(rep Report, path string) string {
	var lines []string
	for _, f := range rep.Findings {
		if f.Severity != "error" {
			continue
		}
		lines = append(lines, fmt.Sprintf("- [%s] 第 %d 行：%s", f.Rule, f.Line, f.Message))
	}
	if len(lines) == 0 {
		return ""
	}
	header := fmt.Sprintf("dyna design md lint 在 %s 发现 %d 处错误：", path, len(lines))
	footer := "\n请按极简 DESIGN.md 规范修复后再继续（4 节固定骨架、正文 ≤2000 字、无 frontmatter token 镜像、无裸色号/数值表、无日期或页面先例）。"
	return strings.Join(append(append([]string{header}, lines...), footer), "\n")
}

func renderWarnings(rep Report, path string) string {
	var parts []string
	for _, f := range rep.Findings {
		if f.Severity != "warning" {
			continue
		}
		parts = append(parts, fmt.Sprintf("[%s] %s", f.Rule, f.Message))
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("dyna design md lint 提示（%s）：%s", path, strings.Join(parts, "；"))
}

func diffCommand() *cobra.Command {
	c := &cobra.Command{
		Use:           "diff <before> <after>",
		Short:         "离线极简护栏 diff：比较改前与改后的 DESIGN.md，输出结构化 JSON；新增 error 时 regression 为 true 并退出 1",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	registry.Mark(c, registry.CallerSession, "")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 2 {
			return &nexterr.Exit{Code: 1, Msg: "用法：dyna design md diff <改前的 DESIGN.md> <改后的 DESIGN.md>"}
		}
		beforeRaw, err := os.ReadFile(args[0])
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design md diff: 读不了 %s（%v）", args[0], err)}
		}
		afterRaw, err := os.ReadFile(args[1])
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design md diff: 读不了 %s（%v）", args[1], err)}
		}
		rep := Diff(string(beforeRaw), string(afterRaw))
		if err := writeJSON(cmd.OutOrStdout(), rep); err != nil {
			return err
		}
		if rep.Regression {
			return &nexterr.Exit{Code: 1}
		}
		return nil
	}
	return c
}

func writeJSON(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}
