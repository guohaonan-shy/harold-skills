package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/proctree"
)

// CodexSessionOptions configures a programmatic headless `codex exec --json` session run.
type CodexSessionOptions struct {
	Bin                string
	Prompt             string
	Cwd                string
	Env                []string
	SkipPermissions    bool
	Model              string
	StreamPath         string
	StopOnEscalation   bool
	Timeout            time.Duration
	DenyPaths          []string
	AllowPaths         []string
	ReadOnlyAllowPaths []string
	WarnWriter         io.Writer
}

func codexSessionCommand(d Deps) *cobra.Command {
	c := leaf("session",
		"起 codex exec --json 无头跑一个会话并等它结束：stdin 关掉（超长 prompt 改走 stdin），默认 20 分钟超时，退出或超时时结束整个进程组；事件流（JSONL）存进 --stream，边跑边读，不带 --json 时打印会话最后说的话，带 --json 时打印退出情况和做了什么；超时退出 124，因 --stop-on-escalation 中止退出 3，其余失败退出 1",
		"dyna agent codex session --help",
		cobra.NoArgs,
		func(cmd *cobra.Command, args []string) error { return codexSession(d, cmd) })
	f := c.Flags()
	f.String("prompt-file", "", "prompt 所在的文件（与 --prompt 二选一）")
	f.String("prompt", "", "prompt 文字（与 --prompt-file 二选一）")
	f.String("cwd", "", "会话的工作目录（默认当前目录）")
	f.String("model", "", "模型名称")
	f.Bool("skip-permissions", false, "跳过审批与内置沙箱（无人值守或外层已有沙箱时用）")
	f.String("stream", "", "事件流存到这个文件（默认不存）")
	f.Bool("stop-on-escalation", false, "会话一起子代理或一开浏览器就结束它（退出 3，summary 里写是哪个工具）")
	f.Bool("json", false, "打印 JSON：退出码、是否超时、escalation、stderr、digest；不带时只打印会话最后说的话")
	f.String("timeout", DefaultCodexTimeout.String(), "超过这个时长就结束它（如 20m、90s）")
	f.String("bin", "", "codex 命令（默认 PATH 上的 codex；测试放假的）")
	return c
}

var codexForeignHostMarkers = map[string]bool{
	"ANTIGRAVITY_APP_DATA_DIR":    true,
	"ANTIGRAVITY_AGENT":           true,
	"ANTIGRAVITY_CONVERSATION_ID": true,
	"CLAUDECODE":                  true,
	"CLAUDE_CODE_ENTRYPOINT":      true,
	"CLAUDE_CODE_SESSION_ID":      true,
	"CLAUDE_PID":                  true,
}

// SanitizeCodexChildEnv returns a copy of env (defaulting to os.Environ() when nil) with foreign host
// markers from Antigravity and Claude removed, preserving shared markers such as ORCA_APP_VERSION.
func SanitizeCodexChildEnv(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, ok := strings.Cut(kv, "=")
		if ok && codexForeignHostMarkers[k] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// RunCodexSession runs `codex exec --json --ephemeral --dangerously-bypass-hook-trust --skip-git-repo-check`
// in a process group of its own, writes its event stream to o.StreamPath (when set), digests events as they
// arrive, and returns the unified summary once the session ends.
func RunCodexSession(o CodexSessionOptions) (ClaudeSummary, error) {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = DefaultCodexTimeout
	}
	cwd := o.Cwd
	if cwd == "" {
		var err error
		if cwd, err = os.Getwd(); err != nil {
			return ClaudeSummary{}, err
		}
	}
	childEnv := SanitizeCodexChildEnv(o.Env)
	binName := o.Bin
	if binName == "" {
		binName = "codex"
	}
	bin, err := lookPathWithEnv(binName, childEnv)
	if err != nil {
		return ClaudeSummary{}, nexterr.New("装好 Codex 命令行（brew install codex，或 npm install -g @openai/codex）后重跑同一条命令",
			"没找到 %s 命令（PATH 上没有）；不猜路径、不改 Codex 配置", binName)
	}

	args := []string{
		"exec",
		"--json",
		"--ephemeral",
		"--dangerously-bypass-hook-trust",
		"--skip-git-repo-check",
		"-C", cwd,
	}
	if o.SkipPermissions || len(o.DenyPaths) > 0 {
		// Nested Seatbelt sandboxes fail on macOS; disable Codex's inner sandbox when wrapped by DenyPaths.
		args = append(args, "--dangerously-bypass-approvals-and-sandbox")
	}
	if o.Model != "" {
		args = append(args, "-m", o.Model)
	}
	var stdin []byte
	if len(o.Prompt) <= maxArgPrompt {
		args = append(args, o.Prompt)
	} else {
		args = append(args, "-")
		stdin = []byte(o.Prompt)
	}

	streamPath := o.StreamPath
	var streamFile *os.File
	if streamPath != "" {
		if streamPath, err = filepath.Abs(streamPath); err != nil {
			return ClaudeSummary{}, err
		}
		if err := os.MkdirAll(filepath.Dir(streamPath), 0o755); err != nil {
			return ClaudeSummary{}, err
		}
		if streamFile, err = os.Create(streamPath); err != nil {
			return ClaudeSummary{}, err
		}
		defer streamFile.Close()
	}

	digester := claudestream.NewCodexDigester()
	if o.Model != "" {
		digester.NoteModel(o.Model)
	}
	var proc *proctree.Proc
	started := make(chan struct{})
	var escalation *claudestream.Escalation
	var escMu sync.Mutex
	lines := &lineWriter{fn: func(line string) {
		ev := claudestream.ParseCodexEvent(line)
		if ev == nil {
			return
		}
		digester.AddEvent(ev)
		if !o.StopOnEscalation {
			return
		}
		escMu.Lock()
		defer escMu.Unlock()
		if escalation == nil {
			if hit := claudestream.EscalationOfCodexEvent(ev); hit != nil {
				escalation = hit
				<-started
				proc.Kill()
			}
		}
	}}
	var stdout io.Writer = lines
	if streamFile != nil {
		stdout = io.MultiWriter(streamFile, lines)
	}
	stderr := &capWriter{max: maxStderr}

	execBin, execArgs := bin, args
	if len(o.DenyPaths) > 0 {
		allow := make([]string, 0, 1+len(o.AllowPaths))
		allow = append(allow, cwd)
		allow = append(allow, o.AllowPaths...)
		profile := appendReadOnlyAllowRules(BuildSandboxProfile(o.DenyPaths, allow...), o.ReadOnlyAllowPaths)
		execBin, execArgs = wrapWithSandbox(bin, args, profile, o.WarnWriter)
	}

	proc, err = proctree.Start(execBin, execArgs, proctree.Options{
		Dir:     cwd,
		Env:     childEnv,
		Stdin:   stdin,
		Stdout:  stdout,
		Stderr:  stderr,
		Timeout: timeout,
	})
	close(started)
	if err != nil {
		return ClaudeSummary{}, fmt.Errorf("起不来 %s：%v", bin, err)
	}
	res := proc.Wait()
	lines.Close()

	stderrText := strings.TrimRight(stderr.buf.String(), "\n")
	digester.NoteStderr(stderrText)

	return ClaudeSummary{
		ExitCode:    res.ExitCode,
		TimedOut:    res.TimedOut,
		Interrupted: res.Interrupted,
		Escalation:  escalation,
		Stderr:      stderrText,
		Stream:      streamPath,
		Digest:      digester.Digest(),
	}, nil
}

func codexSession(d Deps, cmd *cobra.Command) error {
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
	binName, _ := cmd.Flags().GetString("bin")
	skip, _ := cmd.Flags().GetBool("skip-permissions")
	model, _ := cmd.Flags().GetString("model")
	streamPath, _ := cmd.Flags().GetString("stream")
	stop, _ := cmd.Flags().GetBool("stop-on-escalation")

	sum, err := RunCodexSession(CodexSessionOptions{
		Bin:              binName,
		Prompt:           prompt,
		Cwd:              cwd,
		SkipPermissions:  skip,
		Model:            model,
		StreamPath:       streamPath,
		StopOnEscalation: stop,
		Timeout:          timeout,
	})
	if err != nil {
		return err
	}
	if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(sum); err != nil {
			return err
		}
		if _, err := d.out().Write(b.Bytes()); err != nil {
			return err
		}
	} else if sum.Digest.Result != nil {
		fmt.Fprintln(d.out(), sum.Digest.Result.Text)
	}

	partial := ""
	if sum.Stream != "" {
		partial = fmt.Sprintf("已写出的事件流：%s", sum.Stream)
	}
	switch {
	case sum.Escalation != nil:
		what := "起了 agent"
		if sum.Escalation.Kind == "browser" {
			what = "开了浏览器"
		}
		return &nexterr.Exit{Code: ExitStopped, Msg: fmt.Sprintf("codex 中止：会话%s（%s）。已结束它和它起的所有子进程。%s", what, sum.Escalation.Tool, partial)}
	case sum.Interrupted || sum.TimedOut:
		return endingError("codex", proctree.Result{Interrupted: sum.Interrupted, TimedOut: sum.TimedOut}, timeout, partial)
	case sum.ExitCode != 0:
		msg := fmt.Sprintf("codex 退出码 %d。%s", sum.ExitCode, partial)
		if sum.Stderr != "" {
			msg += "\n" + tail(sum.Stderr, 10)
		}
		return nexterr.Plain("%s", msg)
	case sum.Digest.Result == nil:
		return nexterr.Plain("codex 退出码 0，但事件流里没有 result。%s", partial)
	}
	return nil
}
