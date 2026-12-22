package env

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// Deps is what the env commands reach outside the process through.
type Deps struct {
	Env        Lookup
	LookupEnv  LookupEnvFunc
	HomeDir    func() string
	Stdout     io.Writer
	Runtime    RuntimeSource
	Commit     func(message string, files []string) ([]string, error)
	LoadLegacy func() (LegacyImport, error)
}

func (d Deps) lookupEnv() LookupEnvFunc {
	if d.LookupEnv != nil {
		return d.LookupEnv
	}
	if d.Env == nil {
		return os.LookupEnv
	}
	return func(k string) (string, bool) {
		v := d.Env(k)
		return v, v != ""
	}
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func (d Deps) homeDir() string {
	if d.HomeDir != nil {
		return d.HomeDir()
	}
	return ""
}

func leaf(use, short string, run func(cmd *cobra.Command, args []string) error) *cobra.Command {
	c := &cobra.Command{
		Use:           use,
		Short:         short,
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          run,
	}
	registry.Mark(c, registry.CallerSession, "")
	return c
}

func dumpJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return buf.String()
}

func formatValueLabel(val string, hasVal bool) string {
	if !hasVal {
		return "（未设）"
	}
	if val == "" {
		return "（空）"
	}
	return val
}

// Command is the `env` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("env", "设备级设置：读写 home 里的 env.json，当场校验并提交，支持环境变量覆盖")
	root.Long = root.Short + "\n\n可选 orca.status.todo：待调度交接的看板列 id，默认空字符串；dyna env set orca.status.todo \"\" 可清空。未配置时 session set --group todo 保留原列并提示，session list --group todo 返回空列表。"

	getCmd := leaf("get <key>", "打印一个键的生效值和来源（命令行 / 环境变量 / 标记 / 配置 / 默认）；环境变量非法或 env.json 损坏时报错退出 1", func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return fmt.Errorf("usage: dyna env get <键>")
		}
		res, err := Resolve(args[0], ResolveOptions{
			HomeDir:   d.homeDir(),
			LookupEnv: d.lookupEnv(),
			Runtime:   d.Runtime,
		})
		if err != nil {
			return err
		}
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			_, err = io.WriteString(d.out(), dumpJSON(res))
			return err
		}
		fmt.Fprintf(d.out(), "值：%s\n来源：%s\n", formatValueLabel(res.Value, res.HasValue), res.Source)
		if res.HasConfig && res.Source != SourceConfig {
			fmt.Fprintf(d.out(), "说明：配置里是 %s，当前被%s盖住\n", formatValueLabel(res.ConfigValue, true), res.Source)
		}
		for _, n := range res.Notes {
			fmt.Fprintln(d.out(), n)
		}
		return nil
	})
	getCmd.Flags().Bool("json", false, "以 JSON 输出")

	setCmd := leaf("set <key> <value>", "校验并写入 home 的 env.json，然后当场提交到 home；值没变时不写不提交", func(cmd *cobra.Command, args []string) error {
		if len(args) != 2 {
			return fmt.Errorf("usage: dyna env set <键> <值>")
		}
		key, raw := args[0], args[1]
		norm, newDisp, err := Validate(key, raw, d.Runtime)
		if err != nil {
			return err
		}
		spec, _ := LookupKey(key)
		h := d.homeDir()
		data, err := ReadFile(h, d.Runtime)
		if err != nil {
			return err
		}
		oldVal, hadOld := data[key]
		var oldLabel string
		if hadOld {
			oldDisp := DisplayValue(oldVal)
			if oldDisp == newDisp {
				fmt.Fprintln(d.out(), "没有变化")
				return nil
			}
			oldLabel = formatValueLabel(oldDisp, true)
		} else {
			if spec.HasDefault && spec.Default == newDisp {
				fmt.Fprintln(d.out(), "没有变化")
				return nil
			}
			oldLabel = formatValueLabel(spec.Default, spec.HasDefault)
		}
		data[key] = norm
		if err := WriteFile(h, data); err != nil {
			return err
		}
		msg := fmt.Sprintf("env: %s %s → %s", key, oldLabel, formatValueLabel(newDisp, true))
		return commitChange(d, h, msg)
	})

	unsetCmd := leaf("unset <key>", "从 home 的 env.json 删掉这个键（回到默认值），并提交到 home；未设过时不写不提交", func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return fmt.Errorf("usage: dyna env unset <键>")
		}
		key := args[0]
		spec, ok := LookupKey(key)
		if !ok {
			return unknownKeyErr(key)
		}
		h := d.homeDir()
		data, err := ReadFile(h, d.Runtime)
		if err != nil {
			return err
		}
		oldVal, hadOld := data[key]
		if !hadOld {
			fmt.Fprintln(d.out(), "没有变化")
			return nil
		}
		oldLabel := formatValueLabel(DisplayValue(oldVal), true)
		delete(data, key)
		if err := WriteFile(h, data); err != nil {
			return err
		}
		newLabel := formatValueLabel(spec.Default, spec.HasDefault)
		msg := fmt.Sprintf("env: %s %s → %s", key, oldLabel, newLabel)
		return commitChange(d, h, msg)
	})

	listCmd := leaf("list", "列出全部设备设置的生效值、来源和默认值", func(cmd *cobra.Command, args []string) error {
		items, err := ResolveAll(ResolveOptions{
			HomeDir:   d.homeDir(),
			LookupEnv: d.lookupEnv(),
			Runtime:   d.Runtime,
		})
		if err != nil {
			return err
		}
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			_, err = io.WriteString(d.out(), dumpJSON(items))
			return err
		}
		tw := tabwriter.NewWriter(d.out(), 0, 2, 2, ' ', 0)
		for _, item := range items {
			fmt.Fprintf(tw, "%s\t%s\t来源：%s\t默认：%s\n",
				item.Key,
				formatValueLabel(item.Value, item.HasValue),
				item.Source,
				formatValueLabel(item.Default, item.HasDefault),
			)
		}
		return tw.Flush()
	})
	listCmd.Args = cobra.NoArgs
	listCmd.Flags().Bool("json", false, "以 JSON 输出")

	importCmd := leaf("import", "一次性迁移：把 home 的 DISPATCH.md 和三处的 runtime/selected 迁入 env.json，删掉旧文件并一次提交到 home", func(cmd *cobra.Command, args []string) error {
		return runImport(d)
	})
	importCmd.Args = cobra.NoArgs

	root.AddCommand(getCmd, setCmd, unsetCmd, listCmd, importCmd)
	return root
}

func commitChange(d Deps, homeDir, msg string) error {
	if d.Commit == nil {
		return nil
	}
	lines, err := d.Commit(msg, []string{FilePath(homeDir)})
	if err != nil {
		return nexterr.Plain("已写入，未提交：跑 `dyna home commit %q %s`（%v）", msg, FileName, err)
	}
	for _, l := range lines {
		fmt.Fprintln(d.out(), l)
	}
	return nil
}
