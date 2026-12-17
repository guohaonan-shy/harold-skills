package canvas

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

const usage = "用法：dyna design canvas init <画布目录>"

// Command is the `canvas` group: `init` today.
func Command() *cobra.Command {
	g := registry.Group("canvas", "设计画布（无限画布，一块一个页面在一端的一个状态）：init 建一张新画布")
	g.AddCommand(initCommand())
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
