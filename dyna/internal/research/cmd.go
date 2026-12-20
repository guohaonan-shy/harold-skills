// Package research implements `dyna research` for free-tier Monid external data access.
package research

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// Deps holds external dependencies for `dyna research`; nil fields fall back to OS defaults.
type Deps struct {
	Env        home.Env
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Keyring    Keyring
	HTTPClient *http.Client
	Sleep      func(time.Duration)
	Now        func() time.Time
}

func (d Deps) env() home.Env {
	if d.Env != nil {
		return d.Env
	}
	return home.OSEnv
}

func (d Deps) in() io.Reader {
	if d.Stdin != nil {
		return d.Stdin
	}
	return os.Stdin
}

func (d Deps) out() io.Writer {
	if d.Stdout != nil {
		return d.Stdout
	}
	return os.Stdout
}

func (d Deps) keyring() Keyring {
	if d.Keyring != nil {
		return d.Keyring
	}
	return OSKeyring{}
}

func (d Deps) newClient(timeout time.Duration) (*Client, error) {
	apiKey, err := ResolveAPIKey(d.env(), d.keyring())
	if err != nil {
		return nil, err
	}
	baseURL := ResolveBaseURL(d.env())
	return NewClient(baseURL, apiKey, d.HTTPClient, timeout, d.Sleep, d.Now), nil
}

// Command builds the `dyna research` command tree.
func Command(d Deps) *cobra.Command {
	root := registry.Group("research", "通过 Monid 免费层检索与采样外部社媒数据（纯免费，不扣费）")
	root.PersistentFlags().Duration("timeout", DefaultTimeout, "单次请求及异步轮询超时时间")

	login := &cobra.Command{
		Use:           "login",
		Short:         "将 Monid API key 存入系统钥匙串（仅支持交互式无回显终端或标准输入，禁止命令行传明文）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("禁止通过命令行参数传入明文 API key：请不带参数运行 dyna research login，通过交互式终端或标准输入传入")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			key, err := readSecretFromStdin(d.in(), cmd.ErrOrStderr())
			if err != nil {
				return fmt.Errorf("读取 Monid API key 失败：%v", err)
			}
			if key == "" {
				return fmt.Errorf("Monid API key 不能为空：请在 https://app.monid.ai 创建 API key 后重试")
			}
			if err := d.keyring().Set(KeychainService, KeychainAccount, key); err != nil {
				return err
			}
			fmt.Fprintln(d.out(), "已将 Monid API key 存入系统钥匙串")
			return nil
		},
	}
	registry.Mark(login, registry.CallerSession, "")

	balance := &cobra.Command{
		Use:           "balance",
		Short:         "查询当前 Monid 工作区余额与冻结额",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			timeout, _ := cmd.Flags().GetDuration("timeout")
			client, err := d.newClient(timeout)
			if err != nil {
				return err
			}
			raw, err := client.Balance(context.Background())
			if err != nil {
				return err
			}
			return writeCompactJSON(d.out(), raw)
		},
	}
	registry.Mark(balance, registry.CallerSession, "")

	discover := &cobra.Command{
		Use:           "discover <query>",
		Short:         "检索 Monid 端点目录（默认仅返回免费端点，--all 查看全量目录与价格）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			timeout, _ := cmd.Flags().GetDuration("timeout")
			allFlag, _ := cmd.Flags().GetBool("all")
			limit, _ := cmd.Flags().GetInt("limit")
			client, err := d.newClient(timeout)
			if err != nil {
				return err
			}
			raw, err := client.Discover(context.Background(), args[0], !allFlag, limit)
			if err != nil {
				return err
			}
			return writeCompactJSON(d.out(), raw)
		},
	}
	discover.Flags().Bool("all", false, "查看全量目录与价格（仅查看，不放开付费执行）")
	discover.Flags().Int("limit", 0, "最多返回的端点数量")
	registry.Mark(discover, registry.CallerSession, "")

	inspect := &cobra.Command{
		Use:           "inspect <provider> <endpoint>",
		Short:         "查看 Monid 端点的输入 schema、标签与价格信息",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			timeout, _ := cmd.Flags().GetDuration("timeout")
			client, err := d.newClient(timeout)
			if err != nil {
				return err
			}
			raw, err := client.Inspect(context.Background(), args[0], args[1])
			if err != nil {
				return err
			}
			return writeCompactJSON(d.out(), raw)
		},
	}
	registry.Mark(inspect, registry.CallerSession, "")

	runCmd := &cobra.Command{
		Use:           "run <provider> <endpoint>",
		Short:         "执行 Monid 免费端点（执行前实时校验免费标签或零价格，非免费直接拒绝）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			timeout, _ := cmd.Flags().GetDuration("timeout")
			inputStr, _ := cmd.Flags().GetString("input")
			inputFile, _ := cmd.Flags().GetString("input-file")
			outputPath, _ := cmd.Flags().GetString("output")

			inputJSON, err := parseInputFlags(inputStr, inputFile)
			if err != nil {
				return err
			}
			client, err := d.newClient(timeout)
			if err != nil {
				return err
			}
			raw, err := client.RunFree(context.Background(), args[0], args[1], inputJSON)
			if err != nil {
				return err
			}
			return WriteOutput(d.out(), raw, outputPath)
		},
	}
	runCmd.Flags().StringP("input", "i", "", "JSON 格式的请求输入")
	runCmd.Flags().StringP("input-file", "f", "", "从 JSON 文件读取请求输入")
	runCmd.Flags().StringP("output", "o", "", "将完整结果写入指定文件，标准输出仅打印路径与字节数摘要")
	registry.Mark(runCmd, registry.CallerSession, "")

	root.AddCommand(
		login,
		balance,
		discover,
		inspect,
		runCmd,
		redditCommand(d),
		youtubeCommand(d),
		xCommand(d),
		tiktokCommand(d),
	)
	return root
}

func parseInputFlags(inputStr, inputFile string) (json.RawMessage, error) {
	if strings.TrimSpace(inputStr) != "" && strings.TrimSpace(inputFile) != "" {
		return nil, fmt.Errorf("不能同时指定 --input 和 --input-file")
	}
	var raw []byte
	switch {
	case strings.TrimSpace(inputFile) != "":
		b, err := os.ReadFile(inputFile)
		if err != nil {
			return nil, fmt.Errorf("读取输入文件 %s 失败：%w", inputFile, err)
		}
		raw = bytes.TrimSpace(b)
	case strings.TrimSpace(inputStr) != "":
		raw = bytes.TrimSpace([]byte(inputStr))
	default:
		return nil, nil
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("输入不是合法 JSON")
	}
	return json.RawMessage(raw), nil
}

// WriteOutput writes compact JSON to stdout, or to outputPath when non-empty while printing a path/bytes summary.
func WriteOutput(stdout io.Writer, raw []byte, outputPath string) error {
	compacted := compactJSON(raw)
	if strings.TrimSpace(outputPath) == "" {
		_, err := stdout.Write(compacted)
		return err
	}
	if dir := filepath.Dir(outputPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建输出目录 %s 失败：%w", dir, err)
		}
	}
	if err := os.WriteFile(outputPath, compacted, 0o644); err != nil {
		return fmt.Errorf("写入输出文件 %s 失败：%w", outputPath, err)
	}
	summary, err := json.Marshal(struct {
		Path  string `json:"path"`
		Bytes int    `json:"bytes"`
	}{
		Path:  outputPath,
		Bytes: len(compacted),
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, string(summary))
	return err
}

func compactJSON(raw []byte) []byte {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		trimmed := bytes.TrimSpace(raw)
		buf.Reset()
		buf.Write(trimmed)
	}
	buf.WriteByte('\n')
	return buf.Bytes()
}

func writeCompactJSON(w io.Writer, raw []byte) error {
	_, err := w.Write(compactJSON(raw))
	return err
}
