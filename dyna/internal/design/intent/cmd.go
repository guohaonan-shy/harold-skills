package intent

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

const usage = "用法：dyna design intent check <intent.md>"

// Command is `design intent check <intent.md>`: the file counts as written only when it passes. Exit 0 = valid,
// 2 = the shape is wrong (every wrong thing is listed), 1 = no file or it cannot be read.
func Command() *cobra.Command {
	c := &cobra.Command{
		Use:           "check <intent.md>",
		Short:         "校验意图文件（design/tmp/<spec-slug>/intent.md）：必有「意图条目」「人的决定」「已排除」三节，每条意图有意图和人的原话；不合格退出 2 并逐条说缺哪一条",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &nexterr.Exit{Code: 1, Msg: usage} })
	registry.Mark(c, registry.CallerSession, "dyna design intent check <intent.md>")
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return &nexterr.Exit{Code: 1, Msg: usage}
		}
		file := args[0]
		raw, err := os.ReadFile(file)
		if err != nil {
			reason := err.Error()
			if pe, ok := err.(*os.PathError); ok {
				reason = pe.Err.Error()
			}
			return &nexterr.Exit{Code: 1, Msg: fmt.Sprintf("design intent check: cannot read %s: %s", file, reason)}
		}
		_, errs := Parse(string(raw))
		fmt.Fprintln(cmd.OutOrStdout(), Report(errs, file))
		if len(errs) > 0 {
			return &nexterr.Exit{Code: 2}
		}
		return nil
	}
	return c
}
