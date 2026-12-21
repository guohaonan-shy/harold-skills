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

// DefaultAgyTimeout is how long `agy run` waits for a session.
const DefaultAgyTimeout = 20 * time.Minute

// AgyRunOptions configures a programmatic headless `agy -p` run.
type AgyRunOptions struct {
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

func agyRunCommand(d Deps) *cobra.Command {
	c := leaf("run",
		"起 agy -p 无头跑一个会话并等它结束：stdin 关掉，默认 20 分钟超时，退出或超时时结束整个进程组；事件流（stream-json）存进 --stream，边跑边读，不带 --json 时打印会话最后说的话，带 --json 时打印退出情况和做了什么；超时退出 124，因 --stop-on-escalation 中止退出 3，其余失败退出 1",
		"dyna agent agy run --help",
		cobra.NoArgs,
		func(cmd *cobra.Command, args []string) error { return agyRun(d, cmd) })
	f := c.Flags()
	f.String("prompt-file", "", "prompt 所在的文件（与 --prompt 二选一）")
	f.String("prompt", "", "prompt 文字（与 --prompt-file 二选一）")
	f.String("cwd", "", "会话的工作目录（默认当前目录）")
	f.String("model", "", "模型名称")
	f.Bool("skip-permissions", false, "跳过权限检查（无人值守的跑要它）")
	f.String("stream", "", "事件流存到这个文件（默认不存）")
	f.Bool("stop-on-escalation", false, "会话一起子代理或一开浏览器就结束它（退出 3，summary 里写是哪个工具）")
	f.Bool("json", false, "打印 JSON：退出码、是否超时、escalation、stderr、digest；不带时只打印会话最后说的话")
	f.String("timeout", DefaultAgyTimeout.String(), "超过这个时长就结束它（如 20m、90s）")
	f.String("bin", "", "agy 命令（默认 PATH 上的 agy；测试放假的）")
	return c
}

// RunAgy runs `agy --output-format stream-json -p` in a process group of its own, writes its event stream to
// o.StreamPath (when set), digests events as they arrive, and returns the unified summary once the session ends.
func RunAgy(o AgyRunOptions) (ClaudeSummary, error) {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = DefaultAgyTimeout
	}
	cwd := o.Cwd
	if cwd == "" {
		var err error
		if cwd, err = os.Getwd(); err != nil {
			return ClaudeSummary{}, err
		}
	}
	binName := o.Bin
	if binName == "" {
		binName = "agy"
	}
	bin, err := lookPathWithEnv(binName, o.Env)
	if err != nil {
		return ClaudeSummary{}, nexterr.New("装好 Antigravity 命令行（agy）后重跑同一条命令", "没找到 %s 命令（PATH 上没有）", binName)
	}

	args := []string{"--output-format", "stream-json"}
	if o.SkipPermissions {
		args = append(args, "--dangerously-skip-permissions")
	}
	if o.Model != "" {
		args = append(args, "--model", o.Model)
	}
	var stdin []byte
	if len(o.Prompt) <= maxArgPrompt {
		args = append(args, "-p", o.Prompt)
	} else {
		args = append(args, "-p")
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

	digester := claudestream.NewAgyDigester()
	var proc *proctree.Proc
	started := make(chan struct{})
	var escalation *claudestream.Escalation
	var escMu sync.Mutex
	lines := &lineWriter{fn: func(line string) {
		ev := claudestream.ParseAgyEvent(line)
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
			if hit := claudestream.EscalationOfAgyEvent(ev); hit != nil {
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
		Env:     o.Env,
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

func agyRun(d Deps, cmd *cobra.Command) error {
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

	sum, err := RunAgy(AgyRunOptions{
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
		return &nexterr.Exit{Code: ExitStopped, Msg: fmt.Sprintf("agy 中止：会话%s（%s）。已结束它和它起的所有子进程。%s", what, sum.Escalation.Tool, partial)}
	case sum.Interrupted || sum.TimedOut:
		return endingError("agy", proctree.Result{Interrupted: sum.Interrupted, TimedOut: sum.TimedOut}, timeout, partial)
	case sum.ExitCode != 0:
		msg := fmt.Sprintf("agy 退出码 %d。%s", sum.ExitCode, partial)
		if sum.Stderr != "" {
			msg += "\n" + tail(sum.Stderr, 10)
		}
		return nexterr.Plain("%s", msg)
	case sum.Digest.Result == nil:
		return nexterr.Plain("agy 退出码 0，但事件流里没有 result。%s", partial)
	}
	return nil
}
