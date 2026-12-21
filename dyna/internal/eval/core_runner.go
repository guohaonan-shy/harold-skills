package eval

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

func (d Deps) evolveRunsPath() string {
	env := d.envSlice()
	return EvolveRunsPath(home.UserHome(func(k string) string {
		v, _ := envLookup(env, k)
		return v
	}))
}

func (d Deps) runAblateLastRun() error {
	last, err := ReadLastEvolveRun(d.evolveRunsPath())
	if err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	}
	fmt.Fprintln(d.out(), FormatLastEvolveRun(last))
	return nil
}

// coreCaseRun is what a finished case keeps for the regression check after all cases ran.
type coreCaseRun struct {
	c          Case
	ablated    GuardsRemovedPlugin
	pluginDiff []string
	mcpConfig  string
	strictMCP  bool
	// withProduct is the last "with" product on the new model, judged next to the old model's.
	withProduct string
}

func (d Deps) runAblateCore(opts AblateOptions) error {
	bad := func(msg string) error {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: msg}
	}
	if strings.TrimSpace(opts.Model) == "" {
		return bad("--core 要配 --model <新模型>：换代对照记下的就是这次跑的模型")
	}
	if opts.ThresholdGiven {
		return bad("--threshold 已去掉：判定改成了用例自己的是/否题（见 dyna eval ablate --help）")
	}
	runsPerCase := opts.Runs
	if runsPerCase < 1 {
		return bad(fmt.Sprintf("--runs 必须是大于等于 1 的整数（现在是 %d）", runsPerCase))
	}
	if opts.TimeoutMinExplicit && (math.IsNaN(opts.TimeoutMin) || math.IsInf(opts.TimeoutMin, 0) || opts.TimeoutMin <= 0) {
		return bad(fmt.Sprintf("--timeout-min 必须大于 0（现在是 %v）", opts.TimeoutMin))
	}
	keepDays, err := resolveKeepDays(opts.KeepDays, opts.KeepDaysExplicit)
	if err != nil {
		return bad(err.Error())
	}
	if opts.Out == "" {
		opts.Out = DefaultReplayOut
	}

	t, err := d.resolveTargets(ReplayOptions{
		Repo:        opts.Repo,
		AfterPlugin: opts.AfterPlugin,
		CasesRoot:   opts.CasesRoot,
		Worktree:    opts.Worktree,
		HomeRepo:    opts.HomeRepo,
	}, true, true)
	if err != nil {
		return bad(err.Error())
	}
	all, err := LoadCases(t.CasesRoot)
	if err != nil {
		return bad(err.Error())
	}
	var core []Case
	var problems []string
	for _, c := range all {
		if !c.Core {
			continue
		}
		core = append(core, c)
		for _, p := range ValidateCase(c) {
			problems = append(problems, fmt.Sprintf("%s: %s: %s", c.Name, p.Field, p.Message))
		}
		for _, p := range GuardProblems(t.AfterPlugin, c) {
			problems = append(problems, fmt.Sprintf("%s: guards: %s", c.Name, p))
		}
		if msg := HomeProblem(c, t.HomeRepo); msg != "" {
			problems = append(problems, fmt.Sprintf("%s: %s", c.Name, msg))
		}
	}
	if len(core) == 0 {
		return bad(fmt.Sprintf("%s 下没有 core: true 的用例：换代对照的代表集是空的", filepath.Join(t.CasesRoot, "cases")))
	}
	if len(problems) > 0 {
		return bad(strings.Join(problems, "\n"))
	}
	mcpCfg, mcpProblem := d.preflightMCP(core, opts.MCPConfig)
	if mcpProblem != "" {
		return bad(mcpProblem)
	}
	repo := t.Repo
	if repo == "" {
		top, err := gitCmd(d.cwd(), "rev-parse", "--show-toplevel")
		if err != nil {
			return bad(err.Error())
		}
		repo = strings.TrimSpace(string(top))
	}
	runsPath := d.evolveRunsPath()
	prev, err := ReadLastEvolveRun(runsPath)
	if err != nil {
		return bad(err.Error())
	}

	timeoutMin := opts.TimeoutMin
	if !opts.TimeoutMinExplicit {
		timeoutMin = DefaultTimeoutMin
		for _, c := range core {
			if c.Size == "large" {
				timeoutMin = RunLargeTimeoutMin
				break
			}
		}
	}

	out := d.out()
	env := d.envSlice()
	harness := opts.Harness
	if harness == "" {
		harness = HarnessClaude
	}
	opts.Harness = harness
	names := make([]string, len(core))
	for i, c := range core {
		names[i] = c.Name
	}
	est := EstimateCoreCostUsd(len(core), runsPerCase)
	pluginVersion := PluginVersionOf(t.AfterPlugin)
	fmt.Fprintf(out, "换代对照：模型 %s，插件 %s\n", opts.Model, pluginVersion)
	if harness == HarnessAgy {
		fmt.Fprintf(out, "被测：%s\n", HarnessLabel(harness))
	}
	fmt.Fprintf(out, "代表集：%d 个用例（%s）\n", len(core), strings.Join(names, "、"))
	fmt.Fprintf(out, "次数：每例「带」「不带」各 %d 次，共 %d 次会话（判官另计）\n", runsPerCase, len(core)*2*runsPerCase)
	fmt.Fprintf(out, "预计花费：%s–%s（单边按本机回放花费的 p50 %s 到 p90 %s 算）\n", formatUSDVal(est.Low), formatUSDVal(est.High), formatUSDVal(CoreSideCostMedian), formatUSDVal(CoreSideCostP90))
	fmt.Fprintf(out, "整轮上限：%s（累计花费到了就不再开新用例）\n", formatUSDVal(opts.Budget))
	fmt.Fprintln(out, FormatLastEvolveRun(prev))
	initJudge, initJudgeBin, _ := ChooseInitialJudge(harness, env)
	if initJudge == "codex" {
		fmt.Fprintf(out, "评委：Codex（%s）\n", initJudgeBin)
	} else if harness == HarnessClaude {
		fmt.Fprintln(out, "没找到 Codex，评委用 Claude")
	} else {
		fmt.Fprintf(out, "没找到 Codex，评委：%s\n", FormatJudgeLabel(initJudge, harness))
	}

	runID := d.now().UTC().Format("20060102T150405")
	runDir := filepath.Join(opts.Out, "ablation", runID)
	cleanupExpiredRuns(opts.Out, keepDays, d.now(), runDir, d.errOut())
	if err := os.RemoveAll(runDir); err != nil {
		return err
	}
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return err
	}
	fmt.Fprintf(out, "run dir: %s\n", runDir)
	ghConfigDir := filepath.Join(runDir, "gh-config")
	if err := os.MkdirAll(ghConfigDir, 0o755); err != nil {
		return err
	}
	childEnv := ReplayChildEnv(env, ghConfigDir)
	tmpBase := d.tmpBase(env)
	pluginRelDir := PluginRelDirOf(t.AfterPlugin)
	targetCtx := t
	targetCtx.Repo = repo

	trialParams := func(c Case, a GuardsRemovedPlugin, diff []string, trialDir string, k int, mcpConfig string, strictMCP bool) ablationTrialParams {
		return ablationTrialParams{
			Ablated:      PreparedAblatedPlugin{Dir: a.Dir, Kind: "guards", TargetFiles: a.TargetFiles, RemovedBytes: a.RemovedBytes},
			PluginDiff:   diff,
			PluginRelDir: pluginRelDir,
			TrialIndex:   k,
			TrialDir:     trialDir,
			Judge:        initJudge,
			JudgeBin:     initJudgeBin,
			ChildEnv:     childEnv,
			TimeoutMin:   timeoutMin,
			MCPConfig:    mcpConfig,
			StrictMCP:    strictMCP,
		}
	}

	spent := 0.0
	var results []CoreCaseResult
	var runs []coreCaseRun
	var notRun []string
	var noResult []CoreNoResultCase
	// recorded keeps every case that ran or had no result, in run order, for runs.jsonl.
	var recorded []string
	anyInconclusive := false
	for _, c := range core {
		if spent >= opts.Budget {
			notRun = append(notRun, c.Name)
			continue
		}
		workDir, err := WorkDirFor(tmpBase, "ablated-plugin")
		if err != nil {
			return err
		}
		ablated, err := PrepareGuardsRemovedPlugin(t.AfterPlugin, c.Guards, workDir)
		if err != nil {
			RemoveWorkDir(workDir)
			return bad(fmt.Sprintf("%s: guards: %v", c.Name, err))
		}
		diff := PluginDiffOf(t.AfterPlugin, ablated.Dir)
		labels := make([]string, len(ablated.Removed))
		for i, r := range ablated.Removed {
			labels[i] = r.Label()
		}
		fmt.Fprintf(out, "\n用例 %s（不带：去掉 %s；%d 次独立副本）：\n", c.Name, strings.Join(labels, "、"), runsPerCase)
		caseMCPConfig, err := WriteCaseMCPConfig(mcpCfg, c.MCP, filepath.Join(runDir, "trials", c.Name, "mcp-config.json"))
		if err != nil {
			RemoveWorkDir(workDir)
			return err
		}
		strictMCP := StrictMCPForCase(mcpCfg, c.MCP)
		var trials []AblationTrial
		var audits []ReadAudit
		caseCost := 0.0
		lastWith := ""
		var failed *CoreNoResultCase
		for k := 1; k <= runsPerCase; k++ {
			trialDir := filepath.Join(runDir, "trials", c.Name, fmt.Sprintf("run-%d", k))
			res, err := d.executeAblationTrial(opts, targetCtx, c, trialParams(c, ablated, diff, trialDir, k, caseMCPConfig, strictMCP))
			if err != nil {
				RemoveWorkDir(workDir)
				return err
			}
			if res.Code == ExitBadArgs {
				RemoveWorkDir(workDir)
				return &nexterr.Exit{Code: ExitBadArgs, Msg: res.Message}
			}
			if res.Code == ExitNoResult {
				caseCost += res.SpentCost
				failed = &CoreNoResultCase{Case: c.Name, Run: k, Side: res.Side, Message: res.Message}
				break
			}
			trials = append(trials, *res.Trial)
			caseCost += res.Trial.Cost
			if res.Trial.BaselineReads != nil {
				audits = append(audits, *res.Trial.BaselineReads)
			}
			if b, err := os.ReadFile(filepath.Join(trialDir, "baseline", "artifact.md")); err == nil {
				lastWith = string(b)
			}
		}
		RemoveWorkDir(workDir)
		spent += caseCost
		recorded = append(recorded, c.Name)
		if failed != nil {
			fmt.Fprintf(out, "用例 %s 没跑成（第 %d 次「%s」没有产出），接着跑下一个\n", c.Name, failed.Run, failed.Side)
			noResult = append(noResult, *failed)
			continue
		}
		v := TallyAblationCase(c.Name, runsPerCase, trials)
		if v.Kind == "inconclusive" {
			anyInconclusive = true
		}
		results = append(results, CoreCaseResult{
			AblationCaseVerdict: v,
			Guards:              ablated.Removed,
			ReadAudit:           AggregateReadAudits(audits, ablated.TargetFiles),
			Cost:                round2(caseCost),
		})
		runs = append(runs, coreCaseRun{c: c, ablated: ablated, pluginDiff: diff, mcpConfig: caseMCPConfig, strictMCP: strictMCP, withProduct: lastWith})
	}

	for i := range results {
		r := &results[i]
		if r.Kind != "regression" {
			continue
		}
		r.Confirm = ConfirmUnconfirmed
		switch {
		case prev == nil:
			r.ConfirmReason = "没有上一次换代对照的记录"
			continue
		case prev.Model == opts.Model:
			r.ConfirmReason = "上一次记录的模型就是这次的模型"
			continue
		case spent >= opts.Budget:
			r.ConfirmReason = "整轮上限到了，没补跑"
			continue
		}
		r.ConfirmModel = prev.Model
		run := runs[i]
		fmt.Fprintf(out, "\n用例 %s 退化候选：用上一次的模型 %s 补跑「带」一次：\n", run.c.Name, prev.Model)
		trialDir := filepath.Join(runDir, "trials", run.c.Name, "confirm")
		p := trialParams(run.c, run.ablated, run.pluginDiff, trialDir, 1, run.mcpConfig, run.strictMCP)
		p.Model = prev.Model
		p.BaselineOnly = true
		p.CompareProduct = run.withProduct
		res, err := d.executeAblationTrial(opts, targetCtx, run.c, p)
		if err != nil {
			return err
		}
		if res.Code == ExitBadArgs {
			return &nexterr.Exit{Code: ExitBadArgs, Msg: res.Message}
		}
		if res.Code == ExitNoResult {
			spent += res.SpentCost
			r.Cost = round2(r.Cost + res.SpentCost)
			if res.Side == "判官" {
				r.ConfirmReason = "判官没有产出：" + res.Message
			} else {
				r.ConfirmReason = "旧模型跑不起来：" + res.Message
			}
			continue
		}
		spent += res.Trial.Cost
		r.Cost = round2(r.Cost + res.Trial.Cost)
		switch {
		case res.Trial.Verdicts == nil:
			r.ConfirmReason = "判官没给出可解析的是/否"
		case res.Trial.Verdicts.Baseline.Answer == "yes":
			r.Confirm = ConfirmConfirmed
		default:
			r.Confirm = ConfirmOldModelNo
		}
	}

	result := CoreResult{
		Mode:          "core",
		Harness:       harness,
		RunID:         runID,
		RunDir:        runDir,
		Model:         opts.Model,
		PluginVersion: pluginVersion,
		RunsPerCase:   runsPerCase,
		Budget:        opts.Budget,
		Cases:         results,
		NotRun:        append([]string{}, notRun...),
		NoResult:      noResult,
		Cost:          round2(spent),
	}
	if prev != nil {
		result.PreviousModel = prev.Model
	}
	report := FormatCoreReport(result)
	if err := writeJSONFile(filepath.Join(runDir, "core-result.json"), result); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(runDir, "core-report.md"), []byte(report), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "\n%s\n", report)

	record := EvolveRun{
		Date:          d.now().Format("2006-01-02"),
		Model:         opts.Model,
		PluginVersion: pluginVersion,
		Cases:         make([]EvolveRunCase, 0, len(recorded)),
	}
	if harness != HarnessClaude {
		record.Harness = harness
	}
	byName := map[string]EvolveRunCase{}
	for _, r := range results {
		byName[r.Case] = EvolveRunCase{Case: r.Case, With: r.Baseline, Without: r.Ablated, Kind: r.Kind, Confirm: r.Confirm}
	}
	for _, n := range noResult {
		byName[n.Case] = EvolveRunCase{Case: n.Case, Kind: KindNoResult}
	}
	for _, name := range recorded {
		record.Cases = append(record.Cases, byName[name])
	}
	if err := AppendEvolveRun(runsPath, record); err != nil {
		return err
	}
	fmt.Fprintf(out, "已记进 %s\n", runsPath)
	if len(noResult) > 0 {
		names := make([]string, len(noResult))
		for i, n := range noResult {
			names[i] = n.Case
		}
		return &nexterr.Exit{Code: ExitNoResult, Msg: fmt.Sprintf("%d 个用例有会话没有产出、没跑成（%s），结果不完整；其余已写出", len(noResult), strings.Join(names, "、"))}
	}
	if anyInconclusive {
		return &nexterr.Exit{Code: ExitInconclusive}
	}
	return nil
}
