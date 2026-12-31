package canvas

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
)

const (
	usage        = "用法：dyna design canvas init <画布目录>"
	listUsage    = "用法：dyna design canvas list <file.html> [--json]"
	readUsage    = "用法：dyna design canvas read <file.html> --block <id> [--with-head] [--raw] [--json]"
	writeUsage   = "用法：dyna design canvas write <file.html> --block <id> --from <片段文件|-> [--out <目标文件>] [--append] [--delete] [--no-lint] [--json]"
	inspectUsage = "用法：dyna design canvas inspect <file.html> [--block <id>]... [--out <截图目录>] [--width <宽>] [--height <高>] [--json]"
)

// Command is the `canvas` group: `init`, `list`, `read`, `write`, `inspect`.
func Command() *cobra.Command {
	g := registry.Group("canvas", "设计画布（无限画布，一块一个页面在一端的一个状态）：init 建新画布，list/read/write 按块折叠列出与局部读写，inspect 渲染期截图与几何/资源自检")
	g.AddCommand(initCommand(), listCommand(), readCommand(), writeCommand(), inspectCommand())
	return g
}

// initCommand is `design canvas init <dir>`. Exit 0 = a new canvas written, or the directory already is one (nothing
// written); 1 = no directory given, an old canvas (v<N>.html without canvas.js: nothing written), or a directory
// that holds the files init would write without canvas.js.
func initCommand() *cobra.Command {
	c := &cobra.Command{
		Use:           "init <画布目录>",
		Short:         "建一张新画布：写上游原样的 canvas.js（连同它加载的 annotate.js）、灰色 Flow 箭头与 Frame 灰字描述脚本 flow.js、MIT 许可与一份带一块示例的 v1.html，用 file:// 直接打开；已有 canvas.js 不覆盖，退出 0；有 v<N>.html 而没有 canvas.js 是旧画布，照旧画下去，退出 1，一个文件都不写",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &nexterr.Exit{Code: 1, Msg: usage} })
	registry.Mark(c, registry.CallerSession, "dyna design canvas init <画布目录>")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] == "" {
			return &nexterr.Exit{Code: 1, Msg: usage}
		}
		dir := args[0]
		outcome, wrote, err := Init(dir)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: "design canvas init: " + err.Error()}
		}
		out := cmd.OutOrStdout()
		if outcome == AlreadyNew {
			fmt.Fprintf(out, "%s 已是新画布（有 %s），没有改动任何文件。\n", dir, Script)
			return nil
		}
		page := filepath.Join(dir, "v1.html")
		if abs, err := filepath.Abs(page); err == nil {
			page = abs
		}
		fmt.Fprintf(out, "建好新画布 %s：%s。\n用 file://%s 打开看；?solo=%s 单独打开示例块。把示例块换成设计稿，一块一个 <template>。\n",
			dir, strings.Join(wrote, "、"), filepath.ToSlash(page), ExampleID)
		return nil
	}
	return c
}

func listCommand() *cobra.Command {
	c := &cobra.Command{
		Use:           "list <file.html>",
		Short:         "折叠列出新画布全部 <template> 块的元数据摘要（起止行号、字节数、长内联资源数、是否关联 taste.setup），不输出块内 HTML",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().Bool("json", false, "输出 JSON")
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &nexterr.Exit{Code: 1, Msg: listUsage} })
	registry.Mark(c, registry.CallerSession, listUsage)
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] == "" {
			return &nexterr.Exit{Code: 1, Msg: listUsage}
		}
		res, err := ListBlocks(args[0])
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: "design canvas list: " + err.Error()}
		}
		asJSON, _ := cmd.Flags().GetBool("json")
		out := cmd.OutOrStdout()
		if asJSON {
			b, err := json.MarshalIndent(res, "", "  ")
			if err != nil {
				return &nexterr.Exit{Code: 1, Msg: "design canvas list: " + err.Error()}
			}
			fmt.Fprintln(out, string(b))
			return nil
		}
		fmt.Fprint(out, renderListText(res))
		return nil
	}
	return c
}

func readCommand() *cobra.Command {
	c := &cobra.Command{
		Use:           "read <file.html>",
		Short:         "读取新画布中指定 id 的 <template> 块，默认将超过 256 字符的内联 data: URL 折叠为确定性短句柄",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().String("block", "", "目标 <template> 块的 id（必填）")
	c.Flags().Bool("with-head", false, "附带 <head> 摘要")
	c.Flags().Bool("raw", false, "返回原始字节，不折叠长内联 data: URL")
	c.Flags().Bool("json", false, "输出 JSON")
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &nexterr.Exit{Code: 1, Msg: readUsage} })
	registry.Mark(c, registry.CallerSession, readUsage)
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] == "" {
			return &nexterr.Exit{Code: 1, Msg: readUsage}
		}
		blockID, _ := cmd.Flags().GetString("block")
		if blockID == "" {
			return &nexterr.Exit{Code: 1, Msg: readUsage}
		}
		withHead, _ := cmd.Flags().GetBool("with-head")
		raw, _ := cmd.Flags().GetBool("raw")
		res, err := ReadBlock(args[0], blockID, withHead, raw)
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: "design canvas read: " + err.Error()}
		}
		asJSON, _ := cmd.Flags().GetBool("json")
		out := cmd.OutOrStdout()
		if asJSON {
			b, err := json.MarshalIndent(res, "", "  ")
			if err != nil {
				return &nexterr.Exit{Code: 1, Msg: "design canvas read: " + err.Error()}
			}
			fmt.Fprintln(out, string(b))
			return nil
		}
		fmt.Fprint(out, renderReadText(res))
		return nil
	}
	return c
}

func writeCommand() *cobra.Command {
	c := &cobra.Command{
		Use:           "write <file.html>",
		Short:         "按精确字节范围无损替换、追加或删除新画布中的单个 <template> 块，还原短资源句柄并默认跑静态 design lint（命中 P0/P1 退出 2，文件已落盘）",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().String("block", "", "目标 <template> 块的 id（必填）")
	c.Flags().String("from", "", "片段文件路径，或 - 表示从标准输入读取（--delete 模式不传）")
	c.Flags().String("out", "", "写入的目标文件路径（省略时原地原子替换源文件）")
	c.Flags().Bool("append", false, "在 </body> 前追加新块")
	c.Flags().Bool("delete", false, "删除指定块")
	c.Flags().Bool("no-lint", false, "跳过写后静态 design lint")
	c.Flags().Bool("json", false, "输出 JSON")
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &nexterr.Exit{Code: 1, Msg: writeUsage} })
	registry.Mark(c, registry.CallerSession, writeUsage)
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] == "" {
			return &nexterr.Exit{Code: 1, Msg: writeUsage}
		}
		blockID, _ := cmd.Flags().GetString("block")
		from, _ := cmd.Flags().GetString("from")
		outPath, _ := cmd.Flags().GetString("out")
		appendMode, _ := cmd.Flags().GetBool("append")
		deleteMode, _ := cmd.Flags().GetBool("delete")
		noLint, _ := cmd.Flags().GetBool("no-lint")
		asJSON, _ := cmd.Flags().GetBool("json")

		res, err := WriteBlock(WriteOptions{
			File:   args[0],
			Block:  blockID,
			From:   from,
			Out:    outPath,
			Append: appendMode,
			Delete: deleteMode,
			NoLint: noLint,
			Stdin:  cmd.InOrStdin(),
		})
		if err != nil {
			return &nexterr.Exit{Code: 1, Msg: "design canvas write: " + err.Error()}
		}
		out := cmd.OutOrStdout()
		if asJSON {
			b, err := json.MarshalIndent(res, "", "  ")
			if err != nil {
				return &nexterr.Exit{Code: 1, Msg: "design canvas write: " + err.Error()}
			}
			fmt.Fprintln(out, string(b))
		} else {
			fmt.Fprint(out, renderWriteText(res))
		}
		if res.LintBlocking {
			return &nexterr.Exit{Code: 2}
		}
		return nil
	}
	return c
}

func inspectCommand() *cobra.Command {
	c := &cobra.Command{
		Use:           "inspect <file.html>",
		Short:         "用无头 Chrome 渲染新画布或单文件 HTML 原型，产出 1:1 PNG 截图与五类运行时几何/资源诊断（错误级命中退出 2，缺浏览器退出 3）",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.Flags().StringArray("block", nil, "仅新画布：指定要检查的块 id，可重复")
	c.Flags().String("out", "", "截图输出目录（省略时写入临时目录并在输出中返回路径）")
	c.Flags().Int("width", DefaultInspectWidth, "普通单文件 HTML 视口宽度")
	c.Flags().Int("height", DefaultInspectHeight, "普通单文件 HTML 视口高度")
	c.Flags().Bool("json", false, "输出 JSON")
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &nexterr.Exit{Code: 1, Msg: inspectUsage} })
	registry.Mark(c, registry.CallerSession, inspectUsage)
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] == "" {
			return &nexterr.Exit{Code: 1, Msg: inspectUsage}
		}
		blocks, _ := cmd.Flags().GetStringArray("block")
		outDir, _ := cmd.Flags().GetString("out")
		width, _ := cmd.Flags().GetInt("width")
		height, _ := cmd.Flags().GetInt("height")
		asJSON, _ := cmd.Flags().GetBool("json")
		if width <= 0 {
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design canvas inspect: --width 必须为正整数（当前 %d）", width)}
		}
		if height <= 0 {
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design canvas inspect: --height 必须为正整数（当前 %d）", height)}
		}

		res, err := Inspect(cmd.Context(), InspectOptions{
			File:   args[0],
			Blocks: blocks,
			Out:    outDir,
			Width:  width,
			Height: height,
		})
		if err != nil {
			if errors.Is(err, ui.ErrNoBrowser) {
				return &nexterr.Exit{Code: 3, Msg: "design canvas inspect: " + err.Error()}
			}
			return &nexterr.Exit{Code: 1, Msg: "design canvas inspect: " + err.Error()}
		}
		out := cmd.OutOrStdout()
		if asJSON {
			b, err := json.MarshalIndent(res, "", "  ")
			if err != nil {
				return &nexterr.Exit{Code: 1, Msg: "design canvas inspect: " + err.Error()}
			}
			fmt.Fprintln(out, string(b))
		} else {
			fmt.Fprint(out, renderInspectText(res))
		}
		if code := inspectExitCode(res); code != 0 {
			return &nexterr.Exit{Code: code}
		}
		return nil
	}
	return c
}
