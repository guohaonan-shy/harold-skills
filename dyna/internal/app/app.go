// Package app puts the modules' commands into one command tree (`dyna <module> <command>`), checks that this
// binary is a version the plugin accepts, and turns a command's error into what is printed and the exit code.
package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/calllog"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/design"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/dreaming"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/env"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/eval"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/git"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/gitrun"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pluginroot"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/research"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/retro"
	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/semver"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/seo"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/serve"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/session"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/testcmd"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/ui"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/version"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/worktree"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/writer"
)

// Environment variables the plugin's small script sets before it hands over to this binary.
const (
	// EnvRange is the dyna version range the plugin accepts, such as ">=0.0.1 <1.0.0".
	EnvRange = "IDEA_LOOP_CLI_RANGE"
	// EnvPluginRoot is the plugin's directory; commands read the plugin's own data files from it.
	EnvPluginRoot = "IDEA_LOOP_PLUGIN_ROOT"
)

// IO is everything the process touches, so tests can run it in memory.
type IO struct {
	Stdin         io.Reader
	Stdout        io.Writer
	Stderr        io.Writer
	Env           home.Env
	LookupEnv     home.LookupEnvFunc
	GH            func(dir string) issues.GH
	Git           func(dir string) issues.GH
	Keyring       issues.Keyring
	LinearGraphQL issues.LinearGraphQL
	LinearFiles   issues.LinearFiles
	// Cwd is the directory the session runs in; empty means the process's. Now is the clock; nil means time.Now.
	Cwd string
	Now func() time.Time
	// PR is the pr module's outside world (gh, git, GitHub's token endpoint); a field left nil is the real one.
	PR pr.Deps
	// Research is the research module's outside world (keyring, HTTP client, sleep); a field left nil is the real one.
	Research research.Deps
	// CallLog turns on the call log: one line per run in ~/.idea-loop/log (HOME read from Env). Only the real
	// process sets it, so a test that runs commands in memory never writes into the machine's own home.
	CallLog bool
}

// OSIO is the real process.
func OSIO() IO {
	return IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Env: home.OSEnv, LookupEnv: home.OSLookupEnv, CallLog: true}
}

// NewRoot is the command tree.
func NewRoot(io IO) *cobra.Command {
	root := &cobra.Command{
		Use:           "dyna",
		Short:         "idea-loop 的命令行：skill 里写 dyna <模块> <命令>，参数用 --help 查",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetOut(io.Stdout)
	root.SetErr(io.Stderr)
	if io.Stdin != nil {
		root.SetIn(io.Stdin)
	}
	root.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return nil
		}
		var names []string
		for _, c := range cmd.Commands() {
			if c.Name() != "help" {
				names = append(names, c.Name())
			}
		}
		return fmt.Errorf("不认识的模块「%s」（%s）", args[0], strings.Join(names, " / "))
	}
	root.RunE = func(cmd *cobra.Command, args []string) error { return cmd.Help() }
	root.SetFlagErrorFunc(flagError)

	lookupEnv := home.ResolveLookupEnv(io.LookupEnv, io.Env)

	root.AddCommand(issues.Command(issues.Deps{Env: io.Env, Stdin: io.Stdin, Stdout: io.Stdout, GH: io.GH, Git: io.Git, Keyring: io.Keyring, LinearGraphQL: io.LinearGraphQL, LinearFiles: io.LinearFiles}))
	root.AddCommand(design.CommandWith(design.Deps{Env: io.Env, Stdout: io.Stdout, Stderr: io.Stderr}), testcmd.CommandWith(testcmd.Deps{Env: io.Env, Cwd: io.Cwd}))
	root.AddCommand(home.Command(home.Deps{Env: io.Env, LookupEnv: lookupEnv, Stdin: io.Stdin, Stdout: io.Stdout, Cwd: io.Cwd, Now: io.Now}))
	root.AddCommand(envCommand(io, lookupEnv))
	root.AddCommand(spec.Command(spec.Deps{Stdout: io.Stdout, Home: func() string { return home.Dir(io.Env) }}))
	root.AddCommand(git.Command(git.Deps{Stdout: io.Stdout}))
	root.AddCommand(worktree.Command(worktree.Deps{Stdin: io.Stdin, Stdout: io.Stdout}))
	root.AddCommand(ui.Command(ui.Deps{Env: io.Env, Stdout: io.Stdout, Stderr: io.Stderr}))
	root.AddCommand(serve.Command(serve.Deps{Stdout: io.Stdout}))
	root.AddCommand(pr.Command(prDeps(io)))
	root.AddCommand(research.Command(researchDeps(io)))
	root.AddCommand(dreaming.Command(dreaming.Deps{Stdout: io.Stdout}))
	root.AddCommand(retro.Command(retro.Deps{Env: io.Env, Stdout: io.Stdout}))
	root.AddCommand(agent.Command(agent.Deps{Env: io.Env, LookupEnv: lookupEnv, Stdin: io.Stdin, Stdout: io.Stdout, Stderr: io.Stderr}))
	root.AddCommand(seo.Command(seo.Deps{Env: seo.Env(io.Env), Stdin: io.Stdin, Stdout: io.Stdout, Stderr: io.Stderr, Cwd: io.Cwd, Now: io.Now}))
	root.AddCommand(writer.Command(writer.Deps{Stdout: io.Stdout, ReadTypes: seo.ReadWritingTypes}))
	root.AddCommand(rt.Command(rt.Deps{Env: io.Env, LookupEnv: lookupEnv, Stdin: io.Stdin, Stdout: io.Stdout, Stderr: io.Stderr, Now: io.Now, Cwd: io.Cwd}))
	root.AddCommand(session.Command(session.Deps{Env: io.Env, LookupEnv: lookupEnv, Stdout: io.Stdout, Cwd: io.Cwd, GH: io.GH, Keyring: io.Keyring, LinearGraphQL: io.LinearGraphQL}))
	root.AddCommand(pluginroot.Command(pluginroot.Deps{Env: io.Env, Stdout: io.Stdout}))
	root.AddCommand(trace.Command(trace.Deps{Stdout: io.Stdout, Env: io.Env, Now: io.Now, GH: io.GH}))
	root.AddCommand(eval.Command(eval.Deps{Env: io.Env, Stdout: io.Stdout, Stderr: io.Stderr, Cwd: io.Cwd, Now: io.Now}))
	root.AddCommand(registryCommand(io), versionCommand(io))
	return root
}

func envCommand(io IO, lookupEnv home.LookupEnvFunc) *cobra.Command {
	e := io.Env
	if e == nil {
		e = home.OSEnv
	}
	cwd := func() string {
		if io.Cwd != "" {
			return io.Cwd
		}
		wd, _ := os.Getwd()
		return wd
	}
	return env.Command(env.Deps{
		Env:       env.Lookup(e),
		LookupEnv: env.LookupEnvFunc(lookupEnv),
		HomeDir:   func() string { return home.Dir(e) },
		Stdout:    io.Stdout,
		Runtime: env.RuntimeSource{
			KnownNames: func() []string { return rt.KnownNames(e, cwd()) },
			MatchMarker: func() (string, []string, bool) {
				doc, notes, ok := rt.MatchMarkers(e, cwd())
				if !ok {
					return "", nil, false
				}
				return doc.Name, notes, true
			},
		},
		Commit: func(message string, files []string) ([]string, error) {
			res, err := home.Commit(message, files, cwd(), e)
			return res.Lines, err
		},
		LoadLegacy: func() (env.LegacyImport, error) {
			return loadLegacyEnv(e, cwd())
		},
	})
}

func loadLegacyEnv(e home.Env, cwd string) (env.LegacyImport, error) {
	homeDir := home.Dir(e)
	out := env.LegacyImport{Keys: map[string]string{}}

	isTrackedInHome := func(absPath string) bool {
		if homeDir == "" {
			return false
		}
		realHome, err1 := filepath.EvalSymlinks(homeDir)
		realPath, err2 := filepath.EvalSymlinks(absPath)
		if err1 != nil || err2 != nil {
			realHome, realPath = homeDir, absPath
		}
		rel, err := filepath.Rel(realHome, realPath)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return false
		}
		_, err = gitrun.Run(realHome, "ls-files", "--error-unmatch", "--", rel)
		return err == nil
	}

	if homeDir != "" {
		dispatchPath := filepath.Join(homeDir, home.DispatchFile)
		if st, err := os.Stat(dispatchPath); err == nil && !st.IsDir() {
			b, err := os.ReadFile(dispatchPath)
			if err != nil {
				return env.LegacyImport{}, fmt.Errorf("读不了 %s：%v", dispatchPath, err)
			}
			keys, err := home.ParseDispatchImport(string(b))
			if err != nil {
				return env.LegacyImport{}, err
			}
			for k, v := range keys {
				out.Keys[k] = v
			}
			out.DeletePaths = append(out.DeletePaths, dispatchPath)
			if isTrackedInHome(dispatchPath) {
				out.HomeDeletePaths = append(out.HomeDeletePaths, dispatchPath)
			}
		}
	}

	pickedRuntime := false
	for _, p := range rt.LegacySelectedFiles(e, cwd) {
		b, err := os.ReadFile(p)
		if err != nil {
			return env.LegacyImport{}, fmt.Errorf("读不了 %s：%v", p, err)
		}
		if !pickedRuntime {
			if sel := strings.TrimSpace(string(b)); sel != "" {
				out.Keys["runtime"] = sel
				pickedRuntime = true
			}
		}
		out.DeletePaths = append(out.DeletePaths, p)
		if isTrackedInHome(p) {
			out.HomeDeletePaths = append(out.HomeDeletePaths, p)
		}
	}

	return out, nil
}

// prDeps is the pr module's dependencies: what the process already has, and what a test put in IO.PR.
func prDeps(io IO) pr.Deps {
	d := io.PR
	d.Env, d.Stdin, d.Stdout = io.Env, io.Stdin, io.Stdout
	return d
}

// researchDeps is the research module's dependencies: what the process already has, and what a test put in IO.Research.
func researchDeps(io IO) research.Deps {
	d := io.Research
	d.Env, d.Stdin, d.Stdout, d.Stderr = io.Env, io.Stdin, io.Stdout, io.Stderr
	return d
}

var needsValue = regexp.MustCompile(`^flag needs an argument: (--[\w-]+)`)

// flagError says a flag missing its value the way dyna always has.
func flagError(cmd *cobra.Command, err error) error {
	if m := needsValue.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Errorf("%s 要带值：%s=<…>", m[1], m[1])
	}
	return err
}

func registryCommand(io IO) *cobra.Command {
	c := &cobra.Command{
		Use:           "registry",
		Short:         "打印命令登记表：每条命令的名字、参数、说明、谁能调、出错时提示的下一条命令",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		reg := registry.Export(cmd.Root(), version.Version)
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			_, err := io.Stdout.Write(reg.JSON())
			return err
		}
		for _, r := range reg.Commands {
			fmt.Fprintf(io.Stdout, "dyna %s\t%s\t%s\n", r.Command, r.Caller, r.Summary)
		}
		return nil
	}
	c.Flags().Bool("json", false, "输出 JSON（改了命令就存进 dyna/registry/current.json，发版时归档成 <版本>.json）")
	registry.Mark(c, registry.CallerSession, "")
	return c
}

func versionCommand(io IO) *cobra.Command {
	c := &cobra.Command{
		Use:           "version",
		Short:         "打印这个 dyna 的版本号",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		fmt.Fprintln(io.Stdout, version.Version)
		return nil
	}
	registry.Mark(c, registry.CallerSession, "")
	return c
}

// Gate checks this binary against the range the plugin wrote down. It returns "" when the call may go ahead,
// or the sentence that says what is wrong and what to run next. With no range set (dyna run by hand, outside the
// plugin) every version passes.
func Gate(env home.Env, own string) string {
	text := env(EnvRange)
	if text == "" {
		return ""
	}
	r, err := semver.ParseRange(text)
	if err != nil {
		return fmt.Sprintf("插件写的命令行版本范围「%s」读不懂：%v。下一步：去 /plugin 更新插件。", text, err)
	}
	v, err := semver.Parse(own)
	if err != nil {
		return fmt.Sprintf("本机 dyna 的版本号「%s」读不懂：%v", own, err)
	}
	switch r.Where(v) {
	case semver.Below:
		return fmt.Sprintf("命令行版本不对：本机 dyna %s，插件要 %s。下一步：跑 /idea-loop:setup 升级命令行。", v, r)
	case semver.Above:
		return fmt.Sprintf("命令行版本不对：本机 dyna %s，插件要 %s，插件比命令行旧。下一步：去 /plugin 更新插件。", v, r)
	}
	return ""
}

func hasHookFlag(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "--hook" || strings.HasPrefix(a, "--hook=") {
			return true
		}
	}
	return false
}

// Run runs one command line and returns the exit code. With io.CallLog it leaves one line in the call log once the
// exit code is settled; a run with --hook leaves none (a hook is not a call the model made), and neither does a run
// under calllog.EnvOff (a test's).
func Run(args []string, io IO) int {
	if io.Env == nil {
		io.Env = home.OSEnv
	}
	if !io.CallLog || hasHookFlag(args) || calllog.Off(io.Env(calllog.EnvOff)) {
		code, _ := execute(args, io)
		return code
	}
	now := io.Now
	if now == nil {
		now = time.Now
	}
	start := now()
	seen := &stderrTee{w: io.Stderr}
	io.Stderr = seen
	code, name := execute(args, io)
	end := now()
	c := call{
		TS:        start.Format(time.RFC3339),
		SessionID: io.Env(EnvSessionID),
		Cwd:       io.Cwd,
		Command:   name,
		Exit:      code,
		Ms:        end.Sub(start).Milliseconds(),
	}
	if c.Cwd == "" {
		c.Cwd, _ = os.Getwd()
	}
	if code != 0 {
		c.Error = seen.firstLine()
	}
	writeCall(io.Env, c, end)
	return code
}

// execute runs the command line; it also says what was typed of the command, for the call log.
func execute(args []string, io IO) (int, string) {
	if msg := Gate(io.Env, version.Version); msg != "" {
		fmt.Fprintln(io.Stderr, msg)
		if hasHookFlag(args) {
			return 0, "" // a hook must never break the session over a version mismatch
		}
		return 1, commandName(NewRoot(io), args)
	}
	root := NewRoot(io)
	root.SetArgs(args)
	cmd, err := root.ExecuteC()
	name := commandName(root, args)
	if err == nil {
		return 0, name
	}
	var exit *nexterr.Exit
	if errors.As(err, &exit) {
		if exit.Msg != "" {
			fmt.Fprintln(io.Stderr, exit.Msg)
		}
		return exit.Code, name
	}
	msg := err.Error()
	var ne *nexterr.Error
	switch {
	case errors.As(err, &ne):
		if ne.Next != "" {
			msg += "\n下一条：" + ne.Next
		}
	case cmd != nil && registry.NextOf(cmd) != "":
		msg += "\n下一条：" + registry.NextOf(cmd)
	}
	fmt.Fprintln(io.Stderr, msg)
	return 1, name
}
