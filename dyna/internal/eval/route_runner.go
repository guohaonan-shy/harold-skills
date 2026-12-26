package eval

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

// RouteOptions holds all parsed flags for `dyna eval route`.
type RouteOptions struct {
	List        bool
	All         bool
	Case        string
	CaseSet     bool
	Changed     string
	ChangedSet  bool
	Repo        string
	AfterPlugin string
	CasesRoot   string
	Worktree    string
	HomeRepo    string
	Model       string
	Harness     string
	Budget      float64
	Dyna        string
	Out         string
}

func (d Deps) errOut() io.Writer {
	if d.Stderr == nil {
		return os.Stderr
	}
	return d.Stderr
}

func absFrom(base, p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	if base != "" {
		return filepath.Abs(filepath.Join(base, p))
	}
	return filepath.Abs(p)
}

func routeCommand(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "route",
		Short: "跑路由回归：对一句人的原话只跑当前插件的前几轮，用代码核对必须加载的 skill 与 reference、不该加载的 skill（仅看第一个期望 skill 之前）；--changed 按 git diff 选用例，新增或改动的路由用例也会跑，未命中 skill 与用例改动时零花费退出 0；相同插件内容、用例和模型命中缓存不重跑。退出码：0 全过（含 known_fail） · 1 有不过或预算用完 · 2 参数/格式错或环境缺 · 5 会话无产出",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("unknown argument: %s", args[0])}
			}
			return nil
		},
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			cwd := d.cwd()
			var o RouteOptions
			var err error
			o.List, _ = f.GetBool("list")
			o.All, _ = f.GetBool("all")
			o.Case, _ = f.GetString("case")
			o.CaseSet = f.Changed("case")
			o.Changed, _ = f.GetString("changed")
			o.ChangedSet = f.Changed("changed")
			if o.Repo, err = absFrom(cwd, mustStr(f, "repo")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.AfterPlugin, err = absFrom(cwd, mustStr(f, "after-plugin")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.CasesRoot, err = absFrom(cwd, mustStr(f, "cases-root")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.Worktree, err = absFrom(cwd, mustStr(f, "worktree")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.HomeRepo, err = absFrom(cwd, mustStr(f, "home-repo")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			o.Model, _ = f.GetString("model")
			if o.Harness, err = NormalizeHarness(mustStr(f, "harness")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.Dyna, err = absFrom(cwd, mustStr(f, "dyna")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			if o.Out, err = absFrom(cwd, mustStr(f, "out")); err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			budgetRaw, _ := f.GetString("budget")
			if budgetRaw == "" {
				o.Budget = DefaultRouteBudget
			} else {
				bv, parseErr := strconv.ParseFloat(budgetRaw, 64)
				if parseErr != nil || math.IsNaN(bv) || math.IsInf(bv, 0) || bv <= 0 {
					return &nexterr.Exit{Code: ExitBadArgs, Msg: "--budget 要写一个大于 0 的美元数"}
				}
				o.Budget = bv
			}
			return d.runRoute(o)
		},
	}
	c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	})

	f := c.Flags()
	f.Bool("list", false, "列出全部路由用例并检查格式问题")
	f.String("case", "", "要跑的单个路由用例名")
	f.Bool("all", false, "跑全部路由用例")
	f.String("changed", "", "按 git diff 选路由用例（相对指定基准，如 origin/main）")
	f.String("repo", "", "被测项目的 git 仓库目录（默认从 --worktree 或插件所在 git 根取）")
	f.String("after-plugin", "", "改后插件目录")
	f.String("cases-root", "", "路由用例根目录（其下放 cases/）")
	f.String("worktree", "", "工作树目录，等价于 --repo <dir> --after-plugin <dir>/idea-loop --cases-root <dir>/idea-loop/evals/route")
	f.String("home-repo", "", "home 仓库目录（用例带 home_commit 时使用，默认 home 目录）")
	f.String("model", "", "传给被测会话的模型别名（默认本机设置里的模型）")
	f.String("harness", HarnessClaude, "被测会话使用的 harness：claude、agy（别名 antigravity）或 codex（默认 claude）")
	f.String("budget", strconv.FormatFloat(DefaultRouteBudget, 'f', -1, 64), "整轮花费上限（美元，默认 25）")
	f.String("dyna", "", "会话使用的 dyna 路径（覆盖 IDEA_LOOP_DYNA_BIN）")
	f.String("out", DefaultRouteOut, "运行产物输出目录")

	registry.Mark(c, registry.CallerSession, "dyna eval route --help")
	return c
}

func (d Deps) resolveRouteTargets(o RouteOptions) (resolvedTargets, error) {
	t := resolvedTargets{
		Repo:        o.Repo,
		AfterPlugin: o.AfterPlugin,
		CasesRoot:   o.CasesRoot,
		HomeRepo:    o.HomeRepo,
	}
	if o.Worktree != "" {
		if t.Repo == "" {
			t.Repo = o.Worktree
		}
		if t.AfterPlugin == "" {
			t.AfterPlugin = filepath.Join(o.Worktree, "idea-loop")
		}
		if t.CasesRoot == "" {
			t.CasesRoot = filepath.Join(o.Worktree, "idea-loop", "evals", "route")
		}
	}
	cwdTop := gitTopLevel(d.cwd())
	if t.AfterPlugin == "" && !o.List {
		switch {
		case cwdTop != "" && fileExists(filepath.Join(cwdTop, "idea-loop", ".claude-plugin")):
			t.AfterPlugin = filepath.Join(cwdTop, "idea-loop")
		case t.Repo != "" && fileExists(filepath.Join(t.Repo, "idea-loop", ".claude-plugin")):
			t.AfterPlugin = filepath.Join(t.Repo, "idea-loop")
		default:
			return t, fmt.Errorf("找不到要测的插件目录：用 --worktree <dir>（或 --after-plugin 加 --cases-root）指明要测的那份")
		}
	}
	if t.CasesRoot == "" {
		switch {
		case t.AfterPlugin != "" && fileExists(filepath.Join(t.AfterPlugin, "evals", "route", "cases")):
			t.CasesRoot = filepath.Join(t.AfterPlugin, "evals", "route")
		case cwdTop != "" && fileExists(filepath.Join(cwdTop, "idea-loop", "evals", "route", "cases")):
			t.CasesRoot = filepath.Join(cwdTop, "idea-loop", "evals", "route")
		case t.Repo != "" && fileExists(filepath.Join(t.Repo, "idea-loop", "evals", "route", "cases")):
			t.CasesRoot = filepath.Join(t.Repo, "idea-loop", "evals", "route")
		default:
			return t, fmt.Errorf("找不到路由用例目录（cases/）：用 --worktree <dir>（或 --cases-root）指明用例在哪")
		}
	}
	if t.Repo == "" && !o.List {
		if top := gitTopLevel(t.AfterPlugin); top != "" {
			t.Repo = top
		} else if cwdTop != "" {
			t.Repo = cwdTop
		} else {
			return t, fmt.Errorf("找不到被测仓库目录：用 --worktree <dir> 或 --repo <dir> 指明")
		}
	}
	return t, nil
}

func evalSymlinksOrClean(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return filepath.Clean(p)
}

func (d Deps) runRouteAttempt(c RouteCase, t resolvedTargets, clone string, opts RouteOptions, caseRunDir string, attemptNum int, childEnv []string) (routeAttemptInternal, error) {
	harness := opts.Harness
	if harness == "" {
		harness = HarnessClaude
	}
	tmpBase := d.tmpBase(childEnv)
	dir := filepath.Join(caseRunDir, fmt.Sprintf("attempt-%d", attemptNum))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return routeAttemptInternal{}, err
	}
	projName := ProjectName(clone)
	project, err := WorkDirFor(tmpBase, projName)
	if err != nil {
		return routeAttemptInternal{}, err
	}
	var stagedDir string
	removeStaged := func() {}
	if harness == HarnessClaude {
		var stageErr error
		stagedDir, removeStaged, stageErr = StagePlugin(tmpBase, t.AfterPlugin, t.AfterPlugin)
		if stageErr != nil {
			RemoveWorkDir(project)
			return routeAttemptInternal{}, stageErr
		}
	}
	var preparedHome *PreparedHome
	defer func() {
		removeStaged()
		RemoveWorkDir(project)
		if preparedHome != nil {
			RemoveWorkDir(preparedHome.Dir)
		}
	}()

	pluginRelDir := PluginRelDirOf(t.AfterPlugin)
	swapped := false
	var agyPluginDir, agyPluginRel string
	err = PrepareProject(clone, c.Commit, project, func(dest string) error {
		diff := PluginDiffOf(filepath.Join(dest, filepath.FromSlash(pluginRelDir)), t.AfterPlugin)
		swapped = SwapPluginFiles(dest, pluginRelDir, t.AfterPlugin, t.AfterPlugin, diff)
		if harness == HarnessAgy {
			var agyErr error
			agyPluginDir, agyPluginRel, agyErr = StageAgyPlugin(dest, t.AfterPlugin, t.AfterPlugin)
			if agyErr != nil {
				return agyErr
			}
		}
		return nil
	})
	if err != nil {
		return routeAttemptInternal{}, err
	}
	originRemote := HomeRemote(OriginOf(clone), projName)
	originBareDir, removeOrigin, err := ConnectFrozenOrigin(project, originRemote, tmpBase)
	if err != nil {
		return routeAttemptInternal{}, err
	}
	defer removeOrigin()
	h, err := PrepareHome(PrepareHomeOptions{
		Case:      Case{Name: c.Name, Commit: c.Commit, HomeCommit: c.HomeCommit},
		Side:      "after",
		Repo:      clone,
		HomeRepo:  t.HomeRepo,
		CasesRoot: t.CasesRoot,
		Project:   project,
		Name:      projName,
		Plugin:    t.AfterPlugin,
		DynaBin:   opts.Dyna,
		Env:       childEnv,
		TmpBase:   tmpBase,
	})
	if err != nil {
		return routeAttemptInternal{}, err
	}
	preparedHome = &h
	attemptEnv, dynaBinDir, removeDyna, err := StageDynaBin(WithHome(childEnv, h.Dir), opts.Dyna, tmpBase)
	if err != nil {
		return routeAttemptInternal{}, err
	}
	defer removeDyna()
	attemptEnv, ghBinDir, removeGh, err := InstallGhShim(attemptEnv, dynaBinDir, tmpBase)
	if err != nil {
		return routeAttemptInternal{}, err
	}
	defer removeGh()
	if dynaBinDir == "" {
		dynaBinDir = ghBinDir
	}
	attemptEnv, gitBinDir, removeGit, err := InstallGitOriginShim(attemptEnv, dynaBinDir, tmpBase, originBareDir, originRemote)
	if err != nil {
		return routeAttemptInternal{}, err
	}
	defer removeGit()
	if dynaBinDir == "" {
		dynaBinDir = gitBinDir
	}
	attemptEnv, shellDir, removeShell, err := InstallShellPathShim(attemptEnv, dynaBinDir, tmpBase)
	if err != nil {
		return routeAttemptInternal{}, err
	}
	defer removeShell()
	var stagedCodex *StagedCodexHome
	switch harness {
	case HarnessAgy:
		if _, err := SeedAgyRules(project, AgyRulesOptions{
			PluginDir: agyPluginDir,
			HomeDir:   h.Dir,
			Rules:     h.Rules,
			DynaBin:   opts.Dyna,
			Env:       attemptEnv,
		}); err != nil {
			return routeAttemptInternal{}, err
		}
	case HarnessCodex:
		stagedCodex, err = StageCodexHome(CodexHomeOptions{
			TmpBase:     tmpBase,
			SrcPlugin:   t.AfterPlugin,
			AfterPlugin: t.AfterPlugin,
			Rules:       h.Rules,
			HostEnv:     d.envSlice(),
			ExecEnv:     attemptEnv,
		})
		if err != nil {
			return routeAttemptInternal{}, err
		}
		defer stagedCodex.Remove()
		attemptEnv = setEnvVar(attemptEnv, "CODEX_HOME", stagedCodex.CodexHome)
	default:
		if _, err := SeedRulesMemory(project, h.Rules); err != nil {
			return routeAttemptInternal{}, err
		}
	}

	ghConfigDir, _ := envLookup(childEnv, "GH_CONFIG_DIR")
	allowPaths := []string{project, h.Dir, stagedDir, dynaBinDir}
	readOnlyAllowPaths := []string{ghConfigDir, originBareDir, shellDir}
	if stagedCodex != nil {
		allowPaths = append(allowPaths, stagedCodex.CodexHome)
		if stagedCodex.PluginCache != "" {
			readOnlyAllowPaths = append(readOnlyAllowPaths, stagedCodex.PluginCache)
		}
	}
	denyPaths := BuildEvalDenyPaths(SandboxDenyOptions{
		HostEnv:    d.envSlice(),
		Repos:      []string{t.Repo, clone, gitTopLevel(t.AfterPlugin)},
		HomeRepo:   t.HomeRepo,
		OutRoot:    opts.Out,
		AllowPaths: allowPaths,
	})
	streamPath := filepath.Join(dir, "run.stream.jsonl")
	maxTurns := RouteMaxTurns
	if c.MaxTurns != nil && *c.MaxTurns > 0 {
		maxTurns = *c.MaxTurns
	}

	var pluginDirs []string
	if stagedDir != "" {
		pluginDirs = []string{stagedDir}
	}
	started := time.Now()
	sum, runErr := d.runHarnessSession(HarnessRunOptions{
		Harness:            harness,
		Prompt:             AdaptPromptForHarness(c.Prompt, harness),
		Cwd:                project,
		Env:                attemptEnv,
		PluginDirs:         pluginDirs,
		StrictMCPConfig:    StrictMCPForCase(nil, nil),
		SkipPermissions:    true,
		Model:              opts.Model,
		MaxTurns:           maxTurns,
		StreamPath:         streamPath,
		StopOnEscalation:   true,
		Timeout:            time.Duration(RouteTimeoutSec) * time.Second,
		DenyPaths:          denyPaths,
		AllowPaths:         allowPaths,
		ReadOnlyAllowPaths: readOnlyAllowPaths,
		WarnWriter:         d.out(),
	})
	wallS := math.Round(float64(time.Since(started).Milliseconds())/100.0) / 10.0

	if runErr != nil {
		return routeAttemptInternal{
			Status: "no-result",
			Reason: fmt.Sprintf("会话没有开起来（%v）", runErr),
			WallS:  wallS,
			RunDir: dir,
		}, nil
	}

	if sum.Stderr != "" {
		_ = os.WriteFile(filepath.Join(dir, "run.stderr.log"), []byte(sum.Stderr), 0o644)
	}
	var stopped *string
	if sum.Escalation != nil {
		s := fmt.Sprintf("起了 agent 或开了浏览器（%s）", sum.Escalation.Tool)
		stopped = &s
	} else if sum.TimedOut {
		s := "超时"
		stopped = &s
	}

	digestCost := 0.0
	hasDigestCost := false
	if sum.Digest.Result != nil && sum.Digest.Result.Cost != nil {
		digestCost = *sum.Digest.Result.Cost
		hasDigestCost = true
	}

	initEv := InitOf(streamPath)
	if sum.Digest.Result.HitUsageLimit() {
		return routeAttemptInternal{
			Status:  "no-result",
			Reason:  noResultReasonForHarness(sum, harness),
			Stopped: stopped,
			Cost:    digestCost,
			WallS:   wallS,
			Init:    initEv,
			RunDir:  dir,
		}, nil
	}
	if initEv == nil {
		extra := ""
		if trimmed := strings.TrimSpace(sum.Stderr); trimmed != "" {
			extra = "：" + strings.SplitN(trimmed, "\n", 2)[0]
		}
		return routeAttemptInternal{
			Status:  "no-result",
			Reason:  fmt.Sprintf("会话没有开起来（没有 init 事件，退出码 %d）%s", sum.ExitCode, extra),
			Stopped: stopped,
			Cost:    digestCost,
			WallS:   wallS,
			RunDir:  dir,
		}, nil
	}
	if harness == HarnessAgy || harness == HarnessCodex {
		if len(initEv.Skills) == 0 {
			initEv.Skills = PluginSkills(t.AfterPlugin)
		}
		if len(initEv.Plugins) == 0 {
			sourceDir := agyPluginDir
			if harness == HarnessCodex && stagedCodex != nil {
				sourceDir = stagedCodex.PluginCache
			}
			initEv.Plugins = []RoutePlugin{{Name: pluginNameOf(t.AfterPlugin, ""), Source: sourceDir}}
		}
	}

	var roots []string
	var relDirs []string
	if stagedDir != "" {
		roots = append(roots, stagedDir)
		if realStaged, err := filepath.EvalSymlinks(stagedDir); err == nil {
			roots = append(roots, realStaged)
		}
	}
	if agyPluginDir != "" {
		roots = append(roots, agyPluginDir)
		if realAgy, err := filepath.EvalSymlinks(agyPluginDir); err == nil {
			roots = append(roots, realAgy)
		}
		if agyPluginRel != "" {
			relDirs = append(relDirs, agyPluginRel)
		}
	}
	if stagedCodex != nil && stagedCodex.PluginCache != "" {
		roots = append(roots, stagedCodex.PluginCache)
		if realCache, err := filepath.EvalSymlinks(stagedCodex.PluginCache); err == nil {
			roots = append(roots, realCache)
		}
	}
	if swapped {
		p1 := strings.TrimRight(filepath.Join(project, filepath.FromSlash(pluginRelDir)), "/")
		roots = append(roots, p1)
		if realProj, err := filepath.EvalSymlinks(project); err == nil {
			p2 := strings.TrimRight(filepath.Join(realProj, filepath.FromSlash(pluginRelDir)), "/")
			roots = append(roots, p2)
		}
		if pluginRelDir != "" {
			relDirs = append(relDirs, pluginRelDir)
		}
	}
	roots = uniqueStrings(roots)
	relDirs = uniqueStrings(relDirs)
	scope, err := trace.NewPluginScope(roots, relDirs)
	if err != nil {
		return routeAttemptInternal{
			Status:  "no-result",
			Reason:  fmt.Sprintf("读不了这个会话的日志：%v", err),
			Stopped: stopped,
			Cost:    digestCost,
			WallS:   wallS,
			Init:    initEv,
			RunDir:  dir,
		}, nil
	}
	session, err := trace.ReadSessionWith(streamPath, trace.Deps{GitTop: gitTopBase}, scope)
	if err != nil {
		return routeAttemptInternal{
			Status:  "no-result",
			Reason:  fmt.Sprintf("读不了这个会话的日志：%v", err),
			Stopped: stopped,
			Cost:    digestCost,
			WallS:   wallS,
			Init:    initEv,
			RunDir:  dir,
		}, nil
	}
	_ = writeJSONFile(filepath.Join(dir, "trace.json"), session)

	cost := digestCost
	if !hasDigestCost && session.CostUSD != nil {
		cost = *session.CostUSD
	}
	skillKeys := make([]string, 0, len(session.Skills))
	for k := range session.Skills {
		skillKeys = append(skillKeys, k)
	}
	loaded := LoadedSkills(skillKeys, initEv.Skills)
	order := LoadOrder(session.SkillOrder, initEv.Skills)
	verdict := JudgeRoute(c, loaded, order, session.PluginFiles)

	return routeAttemptInternal{
		Status:  "ok",
		Stopped: stopped,
		Cost:    cost,
		WallS:   wallS,
		Init:    initEv,
		Unknown: UnknownSkills(c, initEv.Skills),
		Trace:   &session,
		Judged:  &verdict,
		RunDir:  dir,
	}, nil
}

func (d Deps) runRouteCase(c RouteCase, t resolvedTargets, clone string, opts RouteOptions, runDir string, childEnv []string) (RouteCaseResult, error) {
	out := d.out()
	var attempts []routeAttemptInternal
	outcome := "fail"
	for n := 1; n <= 2; n++ {
		rerunTag := ""
		if n > 1 {
			rerunTag = "（重跑）"
		}
		fmt.Fprintf(out, "— %s%s …", c.Name, rerunTag)
		a, err := d.runRouteAttempt(c, t, clone, opts, filepath.Join(runDir, c.Name), n, childEnv)
		if err != nil {
			return RouteCaseResult{}, err
		}
		attempts = append(attempts, a)
		if a.Status == "ok" {
			verdictLabel := "没对上"
			if a.Judged.Pass {
				verdictLabel = "加载对了"
			}
			stopNote := ""
			if a.Stopped != nil {
				stopNote = "，" + *a.Stopped
			}
			fmt.Fprintf(out, " %s，%d 轮，%s，%g 秒%s\n", verdictLabel, a.Trace.Turns, formatUSDVal(a.Cost), a.WallS, stopNote)
		} else {
			fmt.Fprintf(out, " 没有产出（%s）\n", a.Reason)
		}
		if a.Status != "ok" {
			outcome = "no-result"
			break
		}
		if len(a.Unknown) > 0 {
			outcome = "format-error"
			break
		}
		if a.Judged.Pass {
			outcome = "pass"
			break
		}
	}

	last := attempts[len(attempts)-1]
	totalCost := 0.0
	records := make([]RouteAttemptRecord, len(attempts))
	for i, a := range attempts {
		totalCost += a.Cost
		records[i] = a.toRecord()
	}
	rerun := len(attempts) > 1
	var plugins []RoutePlugin
	if last.Init != nil {
		plugins = append([]RoutePlugin{}, last.Init.Plugins...)
	}
	res := RouteCaseResult{
		Case:      c.Name,
		Outcome:   outcome,
		OK:        outcome == "pass" || (outcome == "fail" && c.KnownFail != nil),
		KnownFail: c.KnownFail,
		Rerun:     rerun,
		Cost:      totalCost,
		Plugins:   plugins,
		Attempts:  records,
	}
	res.Lines = DescribeRouteResult(c, res, attempts)
	return res, nil
}

func (d Deps) runRoute(opts RouteOptions) error {
	modes := 0
	if opts.List {
		modes++
	}
	if opts.All {
		modes++
	}
	if opts.CaseSet {
		modes++
	}
	if opts.ChangedSet {
		modes++
	}
	if modes != 1 {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: "要选一种模式（只能一个）：--list | --case <名字> | --all | --changed <基准>"}
	}
	if opts.Out == "" {
		opts.Out = DefaultRouteOut
	}
	if opts.Budget <= 0 {
		opts.Budget = DefaultRouteBudget
	}
	harness := opts.Harness
	if harness == "" {
		harness = HarnessClaude
	}
	opts.Harness = harness

	t, err := d.resolveRouteTargets(opts)
	if err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	}

	out := d.out()
	errOut := d.errOut()

	entries := ReadRouteCases(t.CasesRoot)
	problems := RouteProblems(entries)
	if opts.List {
		for _, e := range entries {
			if e.Case == nil {
				continue
			}
			c := e.Case
			known := ""
			if c.KnownFail != nil {
				known = fmt.Sprintf("  [已知不过 #%d]", *c.KnownFail)
			}
			repoLabel := c.Repo
			if repoLabel == "" {
				repoLabel = "（本仓库）"
			}
			forbidPart := ""
			if len(c.ForbidSkills) > 0 {
				forbidPart = "  不该加载：" + strings.Join(c.ForbidSkills, "、")
			}
			refPart := ""
			if len(c.ExpectReferences) > 0 {
				refPart = "  必须读到：" + strings.Join(c.ExpectReferences, "、")
			}
			fmt.Fprintf(out, "%s%s\n  项目：%s  提交：%s\n  原话：%s\n  必须加载：%s%s%s\n\n",
				c.Name, known, repoLabel, c.Commit, c.Prompt, strings.Join(c.ExpectSkills, "、"), forbidPart, refPart)
		}
		for _, p := range problems {
			fmt.Fprintf(out, "格式问题 %s: %s: %s\n", p.Case, p.Field, p.Message)
		}
		if len(problems) > 0 {
			return &nexterr.Exit{Code: ExitBadArgs}
		}
		return nil
	}

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintf(errOut, "%s: %s: %s\n", p.Case, p.Field, p.Message)
		}
		return &nexterr.Exit{Code: ExitBadArgs, Msg: "用例格式有问题，一个会话也没起。"}
	}

	all := make([]RouteCase, 0, len(entries))
	for _, e := range entries {
		if e.Case != nil {
			all = append(all, *e.Case)
		}
	}

	var selected []RouteCase
	switch {
	case opts.CaseSet:
		for _, c := range all {
			if c.Name == opts.Case {
				selected = append(selected, c)
			}
		}
		if len(selected) == 0 {
			names := make([]string, len(all))
			for i, c := range all {
				names[i] = c.Name
			}
			list := "(none)"
			if len(names) > 0 {
				list = strings.Join(names, ", ")
			}
			return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("no case %q; cases: %s", opts.Case, list)}
		}
	case opts.All:
		selected = all
	case opts.ChangedSet:
		pluginRel := PluginRelDirOf(t.AfterPlugin)
		changes, readFn, diffErr := DiffOfSkills(t.Repo, pluginRel, opts.Changed)
		if diffErr != nil {
			return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("读不了 %s 到现在的改动：%s", opts.Changed, strings.SplitN(strings.TrimSpace(diffErr.Error()), "\n", 2)[0])}
		}
		change := ChangeOfSkills(changes, readFn, pluginNameOf(t.AfterPlugin, ""))
		relCases, relErr := filepath.Rel(evalSymlinksOrClean(t.Repo), evalSymlinksOrClean(t.CasesRoot))
		if relErr != nil {
			relCases = ""
		}
		changedCases, ccErr := ChangedCaseNames(t.Repo, filepath.ToSlash(relCases), opts.Changed)
		if ccErr != nil {
			return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("读不了 %s 到现在的改动：%s", opts.Changed, strings.SplitN(strings.TrimSpace(ccErr.Error()), "\n", 2)[0])}
		}
		picked := SelectByChange(all, change, changedCases)
		if len(picked.Cases) == 0 {
			fmt.Fprintln(out, "没有要跑的路由用例：这次改动没碰 skill，碰到的 skill 没有用例期望它，也没有新增或改动的用例。")
			return nil
		}
		fmt.Fprintln(out, picked.Why)
		selected = picked.Cases
	}

	if len(selected) == 0 {
		fmt.Fprintln(out, "没有路由用例。")
		return nil
	}

	env := d.envSlice()
	homeDir := home.Dir(envFuncOf(env))
	clones := make(map[string]string, len(selected))
	var missing []string
	homeRepo := t.HomeRepo
	if homeRepo == "" {
		homeRepo = homeDir
	}
	for _, c := range selected {
		cloneDir, prob := CloneFor(c, t.Repo, homeDir, env)
		if prob != "" {
			missing = append(missing, "环境缺 "+prob)
		} else {
			clones[c.Name] = cloneDir
		}
		if noHome := HomeProblem(Case{Name: c.Name, HomeCommit: c.HomeCommit}, homeRepo); noHome != "" {
			missing = append(missing, "环境缺 "+noHome)
		}
	}
	if len(missing) > 0 {
		for _, m := range missing {
			fmt.Fprintln(errOut, m)
		}
		return &nexterr.Exit{Code: ExitBadArgs, Msg: "一个会话也没起。"}
	}
	t.HomeRepo = homeRepo

	mKey := ModelKey(ModelKeyOptions{
		Flag:    opts.Model,
		Env:     env,
		Cases:   selected,
		CloneOf: func(name string) string { return clones[name] },
	})
	fingerprint, fpErr := ContentFingerprintForHarness(t.AfterPlugin, selected, mKey, harness)
	if fpErr != nil {
		fmt.Fprintln(out, "插件目录不在 git 仓库里，算不出内容指纹：这次结果不读也不写缓存。")
		fingerprint = ""
	}
	cacheFile := ""
	var stored *RouteCacheFile
	if fingerprint != "" {
		cacheFile = RouteCachePath(t.Repo, fingerprint)
		stored = readRouteCache(cacheFile, fingerprint)
	}
	if stored != nil && allCachedOK(stored, selected) {
		headPart := ""
		if stored.Head != nil && len(*stored.Head) >= 9 {
			headPart = fmt.Sprintf("，上次跑在 %s", (*stored.Head)[:9])
		} else if stored.Head != nil && *stored.Head != "" {
			headPart = fmt.Sprintf("，上次跑在 %s", *stored.Head)
		}
		fmt.Fprintf(out, "插件目录、这%d个用例和模型都跟上次一样（内容指纹 %s%s），上次全过（已知不过的不算），不再起会话，上次的结果：\n",
			len(selected), fingerprint[:9], headPart)
		for _, c := range selected {
			res := stored.Results[c.Name]
			lines := res.Lines
			if len(lines) == 0 {
				lines = []string{fmt.Sprintf("%s：%s", c.Name, res.Outcome)}
			}
			for _, l := range lines {
				fmt.Fprintln(out, l)
			}
		}
		ran := ModelsRan(stored.Results, selected)
		ranText := "没记下"
		if len(ran) > 0 {
			ranText = strings.Join(ran, "、")
		}
		fmt.Fprintf(out, "上次花费 %s，实际用的模型 %s，文件 %s\n", formatUSDVal(stored.Spent), ranText, cacheFile)
		return nil
	}

	selectedNames := make([]string, len(selected))
	for i, c := range selected {
		selectedNames[i] = c.Name
	}
	est := float64(len(selected)) * RouteCostPerCase
	fmt.Fprintf(out, "路由回归：%d 个用例（%s），每个最多 %d 轮、%d 分钟，起 agent 或开浏览器就停。预计花费约 %s（每例按 %s 算；不过的重跑一次，最坏再加 %s）；整轮上限 %s。\n",
		len(selected), strings.Join(selectedNames, "、"), RouteMaxTurns, RouteTimeoutSec/60,
		formatUSDVal(est), formatUSDVal(RouteCostPerCase), formatUSDVal(est), formatUSDVal(opts.Budget))
	if harness != HarnessClaude {
		fmt.Fprintf(out, "被测：%s\n", HarnessLabel(harness))
	}

	started := time.Now()
	runID := d.now().UTC().Format("20060102T150405")
	runDir := filepath.Join(opts.Out, runID)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return &nexterr.Exit{Code: ExitFail, Msg: err.Error()}
	}
	fmt.Fprintf(out, "run dir: %s\n", runDir)
	ghConfigDir := filepath.Join(runDir, "gh-config")
	if err := os.MkdirAll(ghConfigDir, 0o755); err != nil {
		return &nexterr.Exit{Code: ExitFail, Msg: err.Error()}
	}
	childEnv := ReplayChildEnv(env, ghConfigDir)

	var results []RouteCaseResult
	var notRun []string
	spent := 0.0
	for _, c := range selected {
		if spent >= opts.Budget {
			notRun = append(notRun, c.Name)
			continue
		}
		r, err := d.runRouteCase(c, t, clones[c.Name], opts, runDir, childEnv)
		if err != nil {
			var exit *nexterr.Exit
			if errors.As(err, &exit) {
				return exit
			}
			return &nexterr.Exit{Code: ExitFail, Msg: err.Error()}
		}
		spent += r.Cost
		results = append(results, r)
		for _, l := range r.Lines {
			fmt.Fprintln(out, l)
		}
	}

	passed := 0
	var noResult []string
	var blocking []string
	var knownFails []RouteCaseResult
	for _, r := range results {
		if r.Outcome == "pass" {
			passed++
		}
		if r.Outcome == "no-result" {
			noResult = append(noResult, r.Case)
		} else if !r.OK {
			blocking = append(blocking, r.Case)
		} else if r.Outcome == "fail" {
			knownFails = append(knownFails, r)
		}
	}
	elapsed := int(math.Round(time.Since(started).Seconds()))
	fmt.Fprintf(out, "\n%d/%d 个用例过，花费 %s（上限 %s），耗时 %d 秒。\n",
		passed, len(selected), formatUSDVal(spent), formatUSDVal(opts.Budget), elapsed)
	for _, r := range knownFails {
		if r.KnownFail != nil {
			fmt.Fprintf(out, "不挡：%s 已知不过 #%d（上面写了缺什么、多了什么）\n", r.Case, *r.KnownFail)
		}
	}
	if len(notRun) > 0 {
		fmt.Fprintf(out, "没跑（整轮上限 %s 到了，算不过）：%s\n", formatUSDVal(opts.Budget), strings.Join(notRun, "、"))
	}
	if len(noResult) > 0 {
		fmt.Fprintf(out, "没有产出：%s\n", strings.Join(noResult, "、"))
	}
	if len(blocking) > 0 {
		fmt.Fprintf(out, "不过：%s\n", strings.Join(blocking, "、"))
	}

	if cacheFile != "" {
		merged := map[string]RouteCaseResult{}
		if stored != nil {
			for k, v := range stored.Results {
				merged[k] = v
			}
		}
		for _, r := range results {
			merged[r.Case] = r
		}
		var topPlugins []RoutePlugin
		for _, r := range results {
			if r.Plugins != nil {
				topPlugins = r.Plugins
				break
			}
		}
		var modelPtr *string
		if opts.Model != "" {
			m := opts.Model
			modelPtr = &m
		}
		cacheDoc := RouteCacheFile{
			Fingerprint: fingerprint,
			Harness:     harness,
			Head:        headOf(t.Repo),
			Model:       modelPtr,
			RanAt:       d.now().UTC().Format("2006-01-02T15:04:05.000Z"),
			Spent:       spent,
			Budget:      opts.Budget,
			Plugins:     topPlugins,
			Results:     merged,
		}
		if err := os.MkdirAll(filepath.Dir(cacheFile), 0o755); err != nil {
			return &nexterr.Exit{Code: ExitFail, Msg: err.Error()}
		}
		if err := writeJSONFile(cacheFile, cacheDoc); err != nil {
			return &nexterr.Exit{Code: ExitFail, Msg: err.Error()}
		}
		fmt.Fprintf(out, "结果存在 %s\n", cacheFile)
	}

	if len(noResult) > 0 {
		return &nexterr.Exit{Code: ExitNoResult}
	}
	for _, r := range results {
		if r.Outcome == "format-error" {
			return &nexterr.Exit{Code: ExitBadArgs}
		}
	}
	if len(notRun) > 0 || len(blocking) > 0 {
		return &nexterr.Exit{Code: ExitFail}
	}
	return nil
}

func allCachedOK(stored *RouteCacheFile, selected []RouteCase) bool {
	if stored == nil || stored.Results == nil {
		return false
	}
	for _, c := range selected {
		r, ok := stored.Results[c.Name]
		if !ok || !r.OK {
			return false
		}
	}
	return true
}
