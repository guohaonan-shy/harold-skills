package agent

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pluginroot"
)

var roleSearchPlugins = []string{"idea-loop", "design-studio", "seo-expert"}

func spawnCommand(d Deps) *cobra.Command {
	c := leaf("spawn",
		"经 Orca 编排（orca orchestration worker-start）启动跨 provider 或原生工具不支持模型的子代理：按 --tier 与可选单次覆盖解析最终 provider/model/effort，自动在任务书头部注入操作者底线文档与角色定义指针，并透传 worker-start 的返回结果",
		"dyna agent spawn --help",
		cobra.NoArgs,
		func(cmd *cobra.Command, args []string) error { return runSpawn(d, cmd) })
	f := c.Flags()
	f.String("tier", "", "模型档位（t1 / t2 / t3 / t4）")
	f.String("provider", "", "单次覆盖 provider（claude / codex / antigravity，别名 agy）")
	f.String("model", "", "单次覆盖模型 ID")
	f.String("effort", "", "单次覆盖思考强度（none / low / medium / high / xhigh / max）")
	f.String("role", "", "可选角色名（如 implementer / designer-master）；对应插件存在 agents/<role>.md 时自动注入读取指针")
	f.String("spec-file", "", "任务书文件路径，或传 - 从标准输入读取（必填）")
	f.String("worktree", "current", "传给 orca orchestration worker-start 的 --worktree 值（默认 current）")
	f.Bool("json", false, "以 JSON 输出结果（默认透传 orca orchestration worker-start --json 的输出）")
	f.String("bin", "", "覆盖 orca 命令行路径（默认取 ORCA_CLI_COMMAND 或 PATH 上的 orca；测试放假的）")
	return c
}

func runSpawn(d Deps, cmd *cobra.Command) error {
	tierFlag, _ := cmd.Flags().GetString("tier")
	providerFlag, _ := cmd.Flags().GetString("provider")
	modelFlag, _ := cmd.Flags().GetString("model")
	effortFlag, _ := cmd.Flags().GetString("effort")
	roleFlag, _ := cmd.Flags().GetString("role")
	specFileFlag, _ := cmd.Flags().GetString("spec-file")
	worktreeFlag, _ := cmd.Flags().GetString("worktree")
	binFlag, _ := cmd.Flags().GetString("bin")

	if strings.TrimSpace(specFileFlag) == "" {
		return fmt.Errorf("要给 --spec-file <任务书路径或 ->")
	}

	var provider, model, effort string
	if strings.TrimSpace(tierFlag) != "" {
		res, err := ResolveTier(tierFlag, TierOverrides{
			Provider: providerFlag,
			Model:    modelFlag,
			Effort:   effortFlag,
		}, d.env(), d.LookupEnv)
		if err != nil {
			return err
		}
		provider, model, effort = res.Provider, res.Model, res.Effort
	} else {
		over, err := validateOverrides(TierOverrides{
			Provider: providerFlag,
			Model:    modelFlag,
			Effort:   effortFlag,
		})
		if err != nil {
			return err
		}
		provider, model, effort = over.Provider, over.Model, over.Effort
	}

	if provider == "" {
		provider = DetectSelfProvider(d.env())
	}
	if provider == "" {
		return nexterr.New("配置对应档位（dyna env set tier.<档位> <provider>:<model>）或显式传 --provider 再重跑",
			"解析不到子代理的 provider：档位未配置且无法从当前会话环境变量识别默认 provider")
	}

	specBody, err := readSpecInput(specFileFlag, d.in())
	if err != nil {
		return err
	}

	ideaLoopRoot := pluginroot.Resolve(envWithHome(d.env()))
	if ideaLoopRoot == "" {
		return nexterr.New("经插件的 bin/dyna 调用，或设 "+EnvPluginRoot+"=<插件目录> 再重跑",
			"没设 %s：读不到操作者底线文档（runtime/worker-contract.md）", EnvPluginRoot)
	}

	generatedSpec, err := buildSpawnSpec(ideaLoopRoot, envWithHome(d.env()), roleFlag, specBody)
	if err != nil {
		return err
	}

	specTmp, err := os.CreateTemp("", "dyna-spawn-spec-*.md")
	if err != nil {
		return fmt.Errorf("建不了临时任务书：%v", err)
	}
	if _, err := specTmp.WriteString(generatedSpec); err != nil {
		_ = specTmp.Close()
		_ = os.Remove(specTmp.Name())
		return fmt.Errorf("写不了临时任务书：%v", err)
	}
	if err := specTmp.Close(); err != nil {
		_ = os.Remove(specTmp.Name())
		return fmt.Errorf("写不了临时任务书：%v", err)
	}

	orcaBin, err := resolveOrcaBin(binFlag, d.env())
	if err != nil {
		return err
	}

	if strings.TrimSpace(worktreeFlag) == "" {
		worktreeFlag = "current"
	}

	args := []string{
		"orchestration", "worker-start",
		"--environment", "local",
		"--worktree", worktreeFlag,
		"--agent", provider,
	}
	if model != "" {
		args = append(args, "--model", model)
		if effort != "" {
			args = append(args, "--effort", effort)
		}
	}
	args = append(args, "--spec-file", specTmp.Name(), "--json")

	proc := exec.Command(orcaBin, args...)
	var out, errb bytes.Buffer
	proc.Stdout = &out
	proc.Stderr = &errb
	if err := proc.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			msg := strings.TrimSpace(errb.String())
			if msg == "" {
				msg = strings.TrimSpace(out.String())
			}
			if msg == "" {
				msg = fmt.Sprintf("orca orchestration worker-start 退出 %d", ee.ExitCode())
			}
			return &nexterr.Exit{Code: ee.ExitCode(), Msg: msg}
		}
		return fmt.Errorf("起不来 %s：%v", orcaBin, err)
	}

	if _, err := d.out().Write(out.Bytes()); err != nil {
		return err
	}
	if len(out.Bytes()) > 0 && out.Bytes()[len(out.Bytes())-1] != '\n' {
		fmt.Fprintln(d.out())
	}
	return nil
}

func readSpecInput(specFile string, stdin io.Reader) (string, error) {
	var raw []byte
	var err error
	if specFile == "-" {
		raw, err = io.ReadAll(stdin)
		if err != nil {
			return "", fmt.Errorf("读不到标准输入任务书：%v", err)
		}
	} else {
		raw, err = os.ReadFile(specFile)
		if err != nil {
			return "", fmt.Errorf("读不到 --spec-file：%v", err)
		}
	}
	if strings.TrimSpace(string(raw)) == "" {
		return "", fmt.Errorf("--spec-file %s 是空的", specFile)
	}
	return string(raw), nil
}

func buildSpawnSpec(ideaLoopRoot string, env home.Env, role, body string) (string, error) {
	contractPath := filepath.Join(ideaLoopRoot, "runtime", "worker-contract.md")
	var header []string
	header = append(header, "先读 "+contractPath)

	if rolePath := resolveRoleDoc(ideaLoopRoot, env, role); rolePath != "" {
		header = append(header, "再读 "+rolePath+" 并按其职责执行。")
	}

	return strings.Join(header, "\n") + "\n\n" + body, nil
}

func resolveRoleDoc(ideaLoopRoot string, env home.Env, role string) string {
	r := strings.TrimSpace(role)
	if r == "" {
		return ""
	}
	var plugins []string
	if prefix, name, hasPrefix := strings.Cut(r, ":"); hasPrefix {
		plugins = []string{strings.TrimSpace(prefix)}
		r = strings.TrimSpace(name)
	} else {
		plugins = roleSearchPlugins
	}
	if r == "" || strings.ContainsAny(r, "/\\") || r == "." || r == ".." {
		return ""
	}
	for _, pluginName := range plugins {
		root := pluginroot.ResolveSibling(env, ideaLoopRoot, pluginName)
		if root == "" {
			continue
		}
		cand := filepath.Join(root, "agents", r+".md")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}

func resolveOrcaBin(binFlag string, env home.Env) (string, error) {
	target := strings.TrimSpace(binFlag)
	if target == "" && env != nil {
		target = strings.TrimSpace(env("ORCA_CLI_COMMAND"))
	}
	if target == "" {
		target = "orca"
	}
	path, err := exec.LookPath(target)
	if err != nil {
		return "", nexterr.New("确认 Orca CLI 在 PATH 上或设置 ORCA_CLI_COMMAND 后重跑",
			"没找到 %s 命令（PATH 上没有）", target)
	}
	return path, nil
}
