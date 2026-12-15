package retro

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pluginroot"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// EnvPluginRoot is the plugin's directory, set by the plugin's own `bin/dyna`; `install` copies the runner from it.
const EnvPluginRoot = "IDEA_LOOP_PLUGIN_ROOT"

// Deps is what the commands reach outside the process through.
type Deps struct {
	Env    home.Env
	Stdout io.Writer
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func (d Deps) env(k string) string {
	if d.Env == nil {
		return os.Getenv(k)
	}
	return d.Env(k)
}

func (d Deps) homeDir() string {
	if h := d.env("HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

func leaf(use, short string, run func(cmd *cobra.Command, args []string) error) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short, Args: cobra.ArbitraryArgs, SilenceUsage: true, SilenceErrors: true, RunE: run}
	registry.Mark(c, registry.CallerSession, "")
	return c
}

// Command is the `retro` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("retro", "retro：会话记录的摘要与定位、回放 runner 的固定路径安装")

	root.AddCommand(d.installCommand())

	digest := leaf("digest <transcript.jsonl>", "把一份会话记录压成人的发言，每条带上它前一条 AI 回复的结论；人在提问卡片里的回答也是一条人的发言，标着「提问卡片」，带着题干和选项；别的工具调用和输出、压缩摘要都没有", func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 || args[0] == "" {
			return fmt.Errorf("usage: dyna retro digest <transcript.jsonl> [--ai-max N]")
		}
		b, err := os.ReadFile(args[0])
		if err != nil {
			return fmt.Errorf("读不到会话记录「%s」：%v", args[0], err)
		}
		max := AIMaxDefault
		if v, _ := cmd.Flags().GetString("ai-max"); v != "" {
			n, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return fmt.Errorf("--ai-max 要是数字：%s", v)
			}
			max = int(n)
		}
		fmt.Fprintln(d.out(), Render(Squeeze(ParseJSONL(string(b)), max)))
		return nil
	})
	digest.Flags().String("ai-max", "", fmt.Sprintf("每条保留 AI 结论的最后多少字（默认 %d）", AIMaxDefault))

	locate := leaf("locate", "找出这场会话自己的记录文件（支持 Claude Code / Antigravity / Codex）：先按会话 id，再按开场第一句人话里的标记；只认唯一的一份，零份或多份退出 2", func(cmd *cobra.Command, args []string) error {
		sessionID := d.env("CLAUDE_CODE_SESSION_ID")
		if sessionID == "" {
			sessionID = d.env("ANTIGRAVITY_CONVERSATION_ID")
		}
		if sessionID == "" {
			sessionID = d.env("CODEX_THREAD_ID")
		}
		q := LocateQuery{Home: d.homeDir(), Marker: "", SessionID: sessionID, AgyAppDir: d.env("ANTIGRAVITY_APP_DATA_DIR")}
		if cmd.Flags().Changed("session") {
			q.SessionID, _ = cmd.Flags().GetString("session")
		}
		q.Marker, _ = cmd.Flags().GetString("marker")
		q.Dir, _ = cmd.Flags().GetString("dir")
		found := Locate(q)
		if found.OK {
			fmt.Fprintln(d.out(), found.Path)
			return nil
		}
		return &nexterr.Exit{Code: 2, Msg: found.Why()}
	})
	locate.Flags().String("session", "", "会话 id；不给就依次读环境变量 CLAUDE_CODE_SESSION_ID、ANTIGRAVITY_CONVERSATION_ID、CODEX_THREAD_ID")
	locate.Flags().String("marker", "", "开场第一句人话里的一段话；没有 id 或按 id 找不到时用")
	locate.Flags().String("dir", "", "只在这一个目录里找（不给就找 ~/.claude/projects、~/.gemini/antigravity-cli/brain、~/.codex/sessions）")

	root.AddCommand(digest, locate)
	return root
}

func (d Deps) installCommand() *cobra.Command {
	use := "usage: dyna retro install [--dest <dir>]"
	c := leaf("install", "把回放 runner 装到固定路径（默认 ~/.idea-loop/bin），打印要加进权限设置的允许规则；不改任何权限设置", func(cmd *cobra.Command, args []string) error {
		dest, _ := cmd.Flags().GetString("dest")
		home := d.homeDir()
		if dest == "" {
			dest = filepath.Join(home, ".idea-loop", "bin")
		} else if abs, err := filepath.Abs(dest); err == nil {
			dest = abs
		}
		root := pluginroot.Resolve(d.env)
		if root == "" {
			return fmt.Errorf("retro install 要从插件目录取 runner，环境变量 %s 没设：经插件自带的 dyna 调用，或把它设成插件目录", EnvPluginRoot)
		}
		entry, err := Install(dest, root)
		if err != nil {
			return err
		}
		fmt.Fprintf(d.out(), "runner 已装到 %s\n", entry)
		fmt.Fprintf(d.out(), "允许规则（请你自己加进运行环境的 permissions.allow，位置见「dyna runtime show 装与设置」，这条命令不改权限设置）：\n  %s\n", AllowRule(dest, home))
		return nil
	})
	// a bad argument is a usage error with exit 2, as the old script ended
	c.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return &nexterr.Exit{Code: 2, Msg: use}
		}
		return nil
	}
	c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return &nexterr.Exit{Code: 2, Msg: use} })
	c.Flags().String("dest", "", "装到哪个目录（默认 ~/.idea-loop/bin）")
	return c
}
