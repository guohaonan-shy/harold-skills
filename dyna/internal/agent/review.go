package agent

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/env"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pluginroot"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/proctree"
)

// ReviewProviders are the supported cross-model review providers in default auto-selection order.
var ReviewProviders = []string{"codex", "claude", "antigravity"}

type reviewExecConfig struct {
	Provider string
	Bin      string
	Prompt   string
	Cwd      string
	Env      []string
	Model    string
	Effort   string
	Sandbox  string
	Out      string
	Timeout  time.Duration
}

func normalizeProvider(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "codex":
		return "codex", nil
	case "claude":
		return "claude", nil
	case "antigravity", "agy":
		return "antigravity", nil
	default:
		return "", fmt.Errorf("不认识的 provider「%s」：只认 codex、claude 或 antigravity", s)
	}
}

func providerDefaultBin(provider string) string {
	switch provider {
	case "codex":
		return "codex"
	case "claude":
		return "claude"
	case "antigravity":
		return "agy"
	default:
		return provider
	}
}

func providerInstallHint(provider string) string {
	switch provider {
	case "codex":
		return "装好 Codex 命令行（brew install codex，或 npm install -g @openai/codex）后重跑同一条命令"
	case "claude":
		return "装好 Claude Code 命令行后重跑同一条命令"
	case "antigravity":
		return "装好 Antigravity 命令行（agy）后重跑同一条命令"
	default:
		return "装好对应命令行后重跑同一条命令"
	}
}

// DetectSelfProvider infers the calling session's provider family from standard CLI environment variables,
// returning "antigravity", "claude", "codex", or "" when none is detected.
func DetectSelfProvider(env home.Env) string {
	if env == nil {
		return ""
	}
	if env("ANTIGRAVITY_AGENT") != "" || env("ANTIGRAVITY_CONVERSATION_ID") != "" {
		return "antigravity"
	}
	if env("CLAUDECODE") != "" || env("CLAUDE_CODE_ENTRYPOINT") != "" || env("CLAUDE_PID") != "" {
		return "claude"
	}
	if env("CODEX_THREAD_ID") != "" || env("CODEX_SANDBOX") != "" || env("CODEX_CI") != "" {
		return "codex"
	}
	return ""
}

func parseExcludedProviders(raw string, env home.Env) (map[string]bool, error) {
	excluded := map[string]bool{}
	if strings.TrimSpace(raw) == "" {
		return excluded, nil
	}
	for _, part := range strings.Split(raw, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		if p == "self" {
			if self := DetectSelfProvider(env); self != "" {
				excluded[self] = true
			}
			continue
		}
		norm, err := normalizeProvider(p)
		if err != nil {
			return nil, fmt.Errorf("--exclude-provider：%w", err)
		}
		excluded[norm] = true
	}
	return excluded, nil
}

// SelectReviewProvider resolves the provider and binary path for a review run.
// When requested is non-empty, it must not be excluded and its binary must exist.
// When requested is empty, it picks the first non-excluded provider in ReviewProviders whose binary is on PATH.
func SelectReviewProvider(requested, excludeRaw, binOverride string, env home.Env, lookPath func(string) (string, error)) (provider, bin string, err error) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	excluded, err := parseExcludedProviders(excludeRaw, env)
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(requested) != "" {
		norm, err := normalizeProvider(requested)
		if err != nil {
			return "", "", err
		}
		if excluded[norm] {
			return "", "", fmt.Errorf("跨模型评审不能选用被排除的 provider「%s」（--exclude-provider=%s）", norm, excludeRaw)
		}
		target := binOverride
		if target == "" {
			target = providerDefaultBin(norm)
		}
		path, err := lookPath(target)
		if err != nil {
			return "", "", nexterr.New(providerInstallHint(norm), "没找到 %s 命令（PATH 上没有）；不猜路径、不改配置", target)
		}
		return norm, path, nil
	}

	var tried []string
	for _, cand := range ReviewProviders {
		if excluded[cand] {
			continue
		}
		target := binOverride
		if target == "" {
			target = providerDefaultBin(cand)
		}
		if path, err := lookPath(target); err == nil {
			return cand, path, nil
		}
		tried = append(tried, fmt.Sprintf("%s(%s)", cand, target))
	}
	if len(tried) == 0 {
		return "", "", nexterr.Plain("所有支持的评审 provider（%s）都被 --exclude-provider=%s 排除了，没有可用的跨模型评审者", strings.Join(ReviewProviders, " / "), excludeRaw)
	}
	return "", "", nexterr.New("装好任一未排除的评审命令行（codex / claude / agy），或显式传 --provider 后重跑同一条命令",
		"PATH 上没找到可用的评审命令行（已尝试：%s）", strings.Join(tried, "、"))
}

func reviewPromptCommand(d Deps) *cobra.Command {
	return leaf("prompt <spec|standards|light> <out-file> [key=value...]",
		"把 pr-review 固定的评审 prompt 模板（Spec 轴、Standards 轴，或轻档一个进程审两轴的 light）填好写进 <out-file>：模板与 review-standards 的路径从插件目录读，用户规则依次取 home 的 AGENTS.md（其次 ~/.claude/CLAUDE.md、~/.gemini/GEMINI.md，都不在就填「无」），key=value 是这一轮不一样的引用；没填的占位或模板里没有的 key 都拒绝（退出 1）",
		"dyna agent review prompt --help",
		cobra.ArbitraryArgs,
		func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				return fmt.Errorf("用法：dyna agent review prompt <spec|standards|light> <out-file> key=value...")
			}
			root := pluginroot.Resolve(d.env())
			if root == "" {
				return nexterr.New("经插件的 bin/dyna 调用，或设 "+EnvPluginRoot+"=<插件目录> 再重跑", "没设 %s：prompt 模板放在插件目录里，读不到", EnvPluginRoot)
			}
			if err := FillPromptWithEnv(root, envWithHome(d.env()), args[0], args[1], args[2:]); err != nil {
				return err
			}
			fmt.Fprintln(d.out(), args[1])
			return nil
		})
}

func reviewRunCommand(d Deps) *cobra.Command {
	c := leaf("run",
		"按 provider（codex / claude / antigravity）只读跑一轮跨模型评审并等它结束：stdin 关掉，默认只读沙箱，默认 20 分钟超时，退出或超时时结束整个进程组；可用 --exclude-provider 排除作者同家族（支持 self 自动识别当前会话 provider）；成功时把最终消息写进 --out 并打印；超时退出 124，报已写出的部分输出在哪（--out 的 .log）；子命令非零退出时 dyna 以同一个码退出，其余失败退出 1",
		"dyna agent review run --help",
		cobra.NoArgs,
		func(cmd *cobra.Command, args []string) error { return reviewRun(d, cmd) })
	f := c.Flags()
	f.String("tier", "", "模型档位：t1 / t2 / t3 / t4（读 dyna env 的 tier.<档位>，可被 --provider / --model / --effort 逐字段覆盖；档位 provider 命中 --exclude-provider 时丢弃档位 model/effort 并自动跨家族回退；显式 --provider 异于档位 provider 时也不沿用档位 model/effort）")
	f.String("provider", "", "评审使用的 provider：codex / claude / antigravity（不填时在 PATH 上自动选第一个未被 --exclude-provider 排除的）")
	f.String("exclude-provider", "", "排除的 provider，逗号分隔（支持 codex / claude / antigravity / self；用于跨模型评审避开作者同家族）")
	f.String("prompt-file", "", "prompt 所在的文件（与 --prompt 二选一）")
	f.String("prompt", "", "prompt 文字（与 --prompt-file 二选一）")
	f.String("cwd", "", "评审的工作目录（默认当前目录）")
	f.String("model", "", "模型（默认用对应 provider 自己的配置）")
	f.String("effort", "", "思考强度（low / medium / high / xhigh / max 等）")
	f.String("sandbox", "read-only", "沙箱：read-only（默认）或 workspace-write")
	f.String("out", "", "最终消息写到这个文件（默认在临时目录）；过程日志写到 <out>.log")
	f.String("timeout", DefaultCodexTimeout.String(), "超过这个时长就结束它（如 20m、90s）")
	f.String("bin", "", "覆盖 provider 命令行路径（默认按 provider 从 PATH 查找；测试放假的）")
	return c
}

func reviewRun(d Deps, cmd *cobra.Command) error {
	prompt, err := promptOf(cmd)
	if err != nil {
		return err
	}
	cwd, err := workDir(cmd)
	if err != nil {
		return err
	}
	timeoutText, _ := cmd.Flags().GetString("timeout")
	timeout, err := parseTimeout(timeoutText)
	if err != nil {
		return err
	}
	sandbox, _ := cmd.Flags().GetString("sandbox")
	if sandbox != "read-only" && sandbox != "workspace-write" {
		return fmt.Errorf("--sandbox 只认 read-only 或 workspace-write；收到「%s」", sandbox)
	}
	effort, _ := cmd.Flags().GetString("effort")
	if effort != "" && !effortWord.MatchString(effort) {
		return fmt.Errorf("--effort 写成 low / medium / high 这样的词；收到「%s」", effort)
	}
	tierFlag, _ := cmd.Flags().GetString("tier")
	providerFlag, _ := cmd.Flags().GetString("provider")
	excludeFlag, _ := cmd.Flags().GetString("exclude-provider")
	binFlag, _ := cmd.Flags().GetString("bin")
	model, _ := cmd.Flags().GetString("model")

	var tierKey string
	var tierFallbackProvider string
	if strings.TrimSpace(tierFlag) != "" {
		rt, err := env.ResolveTier(tierFlag, env.ResolveOptions{
			HomeDir:   home.Dir(d.env()),
			LookupEnv: env.LookupEnvFunc(home.ResolveLookupEnv(d.LookupEnv, d.env())),
		})
		if err != nil {
			return err
		}
		tierKey = rt.Key
		if !rt.Spec.IsEmpty() {
			useTierSpec := true
			if strings.TrimSpace(providerFlag) == "" {
				excluded, err := parseExcludedProviders(excludeFlag, d.env())
				if err != nil {
					return err
				}
				if excluded[rt.Spec.Provider] {
					useTierSpec = false
					tierFallbackProvider = rt.Spec.Provider
				} else {
					providerFlag = rt.Spec.Provider
				}
			} else if norm, err := normalizeProvider(providerFlag); err == nil && norm != rt.Spec.Provider {
				useTierSpec = false
			}
			if useTierSpec {
				if strings.TrimSpace(model) == "" {
					model = rt.Spec.Model
				}
				if strings.TrimSpace(effort) == "" {
					effort = rt.Spec.Effort
				}
			}
		}
	}

	provider, bin, err := SelectReviewProvider(providerFlag, excludeFlag, binFlag, d.env(), exec.LookPath)
	if err != nil {
		return err
	}
	if tierFallbackProvider != "" {
		fmt.Fprintf(d.errOut(), "提示：档位 %s 解析出的 provider「%s」命中 --exclude-provider=%s，已自动跨家族回退到 provider「%s」\n", tierKey, tierFallbackProvider, excludeFlag, provider)
	}
	out, _ := cmd.Flags().GetString("out")
	return runReviewProvider(d, reviewExecConfig{
		Provider: provider,
		Bin:      bin,
		Prompt:   prompt,
		Cwd:      cwd,
		Model:    model,
		Effort:   effort,
		Sandbox:  sandbox,
		Out:      out,
		Timeout:  timeout,
	})
}

func runReviewProvider(d Deps, cfg reviewExecConfig) error {
	out := cfg.Out
	if out == "" {
		prefix := "dyna-review-*.md"
		if cfg.Provider == "codex" {
			prefix = "dyna-codex-*.md"
		}
		f, err := os.CreateTemp("", prefix)
		if err != nil {
			return err
		}
		out = f.Name()
		f.Close()
	}
	var err error
	if out, err = filepath.Abs(out); err != nil {
		return err
	}
	logPath := out + ".log"
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	_ = os.Remove(out) // whatever is there is from an earlier run; "written" must mean written by this one
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()

	var args []string
	var o proctree.Options
	var outFile *os.File

	switch cfg.Provider {
	case "codex":
		args = []string{"exec", "--sandbox", cfg.Sandbox, "--skip-git-repo-check", "--color", "never", "-C", cfg.Cwd}
		if cfg.Model != "" {
			args = append(args, "-m", cfg.Model)
		}
		if cfg.Effort != "" {
			args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", cfg.Effort))
		}
		args = append(args, "-o", out)
		o = proctree.Options{Dir: cfg.Cwd, Env: SanitizeCodexChildEnv(cfg.Env), Stdout: logFile, Stderr: logFile, Timeout: cfg.Timeout}
		if len(cfg.Prompt) <= maxArgPrompt {
			if strings.HasPrefix(cfg.Prompt, "-") {
				args = append(args, "--")
			}
			args = append(args, cfg.Prompt)
		} else {
			args = append(args, "-")
			o.Stdin = []byte(cfg.Prompt) // written and closed: the end of the input is what lets codex go on
		}
	case "claude":
		args = []string{"-p", "--output-format", "text"}
		if cfg.Sandbox == "read-only" {
			args = append(args, "--permission-mode", "plan", "--disallowedTools", "Edit,Write,NotebookEdit")
		} else {
			args = append(args, "--permission-mode", "acceptEdits")
		}
		if cfg.Model != "" {
			args = append(args, "--model", cfg.Model)
		}
		if cfg.Effort != "" {
			args = append(args, "--effort", cfg.Effort)
		}
		outFile, err = os.Create(out)
		if err != nil {
			return err
		}
		o = proctree.Options{Dir: cfg.Cwd, Env: cfg.Env, Stdout: outFile, Stderr: logFile, Timeout: cfg.Timeout}
		if len(cfg.Prompt) <= maxArgPrompt {
			if strings.HasPrefix(cfg.Prompt, "-") {
				args = append(args, "--")
			}
			args = append(args, cfg.Prompt)
		} else {
			o.Stdin = []byte(cfg.Prompt)
		}
	case "antigravity":
		args = []string{"--output-format", "text"}
		if cfg.Sandbox == "read-only" {
			args = append(args, "--mode", "plan", "--sandbox")
		} else {
			args = append(args, "--mode", "accept-edits")
		}
		if cfg.Model != "" {
			args = append(args, "--model", cfg.Model)
		}
		if cfg.Effort != "" {
			args = append(args, "--effort", cfg.Effort)
		}
		outFile, err = os.Create(out)
		if err != nil {
			return err
		}
		o = proctree.Options{Dir: cfg.Cwd, Env: cfg.Env, Stdout: outFile, Stderr: logFile, Timeout: cfg.Timeout}
		if len(cfg.Prompt) <= maxArgPrompt {
			if strings.HasPrefix(cfg.Prompt, "-") {
				args = append(args, "-p="+cfg.Prompt)
			} else {
				args = append(args, "-p", cfg.Prompt)
			}
		} else {
			args = append(args, "-p")
			o.Stdin = []byte(cfg.Prompt)
		}
	default:
		return fmt.Errorf("不认识的 provider「%s」：只认 codex、claude 或 antigravity", cfg.Provider)
	}

	res, runErr := proctree.Run(cfg.Bin, args, o)
	if outFile != nil {
		outFile.Close()
	}
	if runErr != nil {
		return fmt.Errorf("起不来 %s：%v", cfg.Bin, runErr)
	}
	partial := fmt.Sprintf("已写出的部分输出：%s", logPath)
	if st, err := os.Stat(out); err == nil && st.Size() > 0 {
		partial += fmt.Sprintf("；最终消息 %s", out)
	} else {
		partial += fmt.Sprintf("（最终消息 %s 没有写出）", out)
	}
	if e := endingError(cfg.Provider, res, cfg.Timeout, partial); e != nil {
		return e
	}
	if res.ExitCode != 0 {
		log, _ := os.ReadFile(logPath)
		if len(bytes.TrimSpace(log)) == 0 {
			log, _ = os.ReadFile(out)
		}
		return failedExit(cfg.Provider, res.ExitCode, partial, string(log))
	}
	final, err := os.ReadFile(out)
	if err != nil || len(bytes.TrimSpace(final)) == 0 {
		return nexterr.Plain("%s 退出码 0，但没有写出最终消息（%s）。%s", cfg.Provider, out, partial)
	}
	_, err = d.out().Write(final)
	return err
}
