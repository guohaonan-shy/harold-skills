package eval

import (
	"crypto/rand"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

// AblateOptions holds all parsed flags and positional target for `dyna eval ablate`.
type AblateOptions struct {
	Target             string
	Section            string
	SectionExplicit    bool
	Case               string
	Cases              []string
	Runs               int
	RunsExplicit       bool
	Threshold          float64
	ThresholdExplicit  bool
	Repo               string
	Out                string
	Model              string
	TimeoutMin         float64
	TimeoutMinExplicit bool
	CasesRoot          string
	AfterPlugin        string
	Worktree           string
	HomeRepo           string
	AfterDyna          string
}

func ablateCommand(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "ablate <插件内路径>",
		Short: "跑减法消融：把插件复制到隔离临时目录并删去指定文件、目录或 Markdown 章节（--section），每个用例跑 --runs 次（默认 3）基线 vs 消融成对盲测，由判官 0–10 打分、通过 trace 审计基线对目标文件的实际读取次数并按 --threshold（默认 0.5）裁决保留或删减，写 ablation-result.json 与 ablation-report.md。退出码：0 完成（keep/prune） · 2 参数、目标或用例格式错 · 4 判定无结论 · 5 会话无产出",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: "用法：dyna eval ablate <插件内路径> [--section <标题>] (--case <名字> | --cases a,b) [--runs 3] [--threshold 0.5] [--worktree <dir>] [--out <dir>]"}
			}
			if len(args) > 1 {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("unknown argument: %s", args[1])}
			}
			return nil
		},
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			o, err := parseAblateOptions(cmd, args)
			if err != nil {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
			}
			return d.runAblate(o)
		},
	}
	c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	})

	f := c.Flags()
	f.String("section", "", "只删去指定 Markdown 文件中的这一章节（标题可带或不带 # 号）")
	f.String("case", "", "要跑的单个用例名")
	f.String("cases", "", "要跑的多个用例名，逗号分隔")
	f.Int("runs", DefaultAblationRuns, "每个用例跑的独立对照副本数")
	f.Float64("threshold", DefaultAblationThreshold, "预注册淘汰线：基线中位数至少需高出消融版的分差")
	f.String("repo", "", "被测项目的 git 仓库目录（默认从 --worktree 或当前目录的 git 根取）")
	f.String("out", DefaultReplayOut, "运行产物输出目录（结果落在 <out>/ablation/<runId>）")
	f.String("model", "", "传给 Claude 会话的模型别名")
	f.Float64("timeout-min", DefaultTimeoutMin, "单个会话超时分钟数（小用例默认 20，含大用例默认 45）")
	f.String("cases-root", "", "用例根目录（其下放 cases/）")
	f.String("after-plugin", "", "要消融的插件目录")
	f.String("worktree", "", "工作树目录，等价于 --repo <dir> --after-plugin <dir>/idea-loop --cases-root <dir>/idea-loop/evals/retro")
	f.String("home-repo", "", "home 仓库目录（用例带 home_commit 时必填）")
	f.String("after-dyna", "", "会话使用的 dyna 路径（覆盖 IDEA_LOOP_DYNA_BIN）")

	registry.Mark(c, registry.CallerSession, "dyna eval ablate --help")
	return c
}

func parseAblateOptions(cmd *cobra.Command, args []string) (AblateOptions, error) {
	f := cmd.Flags()
	var o AblateOptions
	var err error
	if len(args) > 0 {
		o.Target = args[0]
	}
	o.Section, _ = f.GetString("section")
	o.SectionExplicit = f.Changed("section")
	o.Case, _ = f.GetString("case")
	if rawCases := mustStr(f, "cases"); rawCases != "" {
		for _, part := range strings.Split(rawCases, ",") {
			if s := strings.TrimSpace(part); s != "" {
				o.Cases = append(o.Cases, s)
			}
		}
	}
	o.Runs, _ = f.GetInt("runs")
	o.RunsExplicit = f.Changed("runs")
	o.Threshold, _ = f.GetFloat64("threshold")
	o.ThresholdExplicit = f.Changed("threshold")
	if o.Repo, err = absIfSet(mustStr(f, "repo")); err != nil {
		return o, err
	}
	if o.Out, err = absIfSet(mustStr(f, "out")); err != nil {
		return o, err
	}
	o.Model, _ = f.GetString("model")
	o.TimeoutMin, _ = f.GetFloat64("timeout-min")
	o.TimeoutMinExplicit = f.Changed("timeout-min")
	if o.CasesRoot, err = absIfSet(mustStr(f, "cases-root")); err != nil {
		return o, err
	}
	if o.AfterPlugin, err = absIfSet(mustStr(f, "after-plugin")); err != nil {
		return o, err
	}
	if o.Worktree, err = absIfSet(mustStr(f, "worktree")); err != nil {
		return o, err
	}
	if o.HomeRepo, err = absIfSet(mustStr(f, "home-repo")); err != nil {
		return o, err
	}
	if o.AfterDyna, err = absIfSet(mustStr(f, "after-dyna")); err != nil {
		return o, err
	}
	return o, nil
}

func pickAblatedLetter(env []string) string {
	if v, _ := envLookup(env, "RETRO_JUDGE_ORDER"); v != "" {
		switch v {
		case "ablated-first", "after-first":
			return "A"
		case "baseline-first", "before-first":
			return "B"
		}
	}
	var b [1]byte
	if _, err := rand.Read(b[:]); err == nil && b[0]&1 == 0 {
		return "A"
	}
	return "B"
}

type ablationTrialParams struct {
	Ablated      PreparedAblatedPlugin
	PluginDiff   []string
	PluginRelDir string
	TrialIndex   int
	TrialDir     string
	Codex        string
	ChildEnv     []string
	TimeoutMin   float64
}

type ablationTrialOutcome struct {
	Code     int
	Trial    *AblationTrial
	Message  string
	TrialDir string
}

func (d Deps) executeAblationTrial(opts AblateOptions, t resolvedTargets, c Case, p ablationTrialParams) (ablationTrialOutcome, error) {
	out := d.out()
	env := d.envSlice()
	tmpBase := d.tmpBase(env)
	if err := os.MkdirAll(p.TrialDir, 0o755); err != nil {
		return ablationTrialOutcome{}, err
	}

	sides := []struct {
		side   string
		plugin string
	}{
		{side: "baseline", plugin: t.AfterPlugin},
		{side: "ablated", plugin: p.Ablated.Dir},
	}

	products := map[string]string{}
	var costs AblationTrialCosts
	traces := &AblationTrialTraces{}
	var baselineReads *ReadAudit
	timeout := timeoutMinDuration(p.TimeoutMin)
	claudeBin := claudeBinFromEnv(env)

	for _, s := range sides {
		dir := filepath.Join(p.TrialDir, s.side)
		projName := ProjectName(t.Repo)
		project, err := WorkDirFor(tmpBase, projName)
		if err != nil {
			return ablationTrialOutcome{}, err
		}
		stagedDir, removeStaged, err := StagePlugin(tmpBase, s.plugin, t.AfterPlugin)
		if err != nil {
			RemoveWorkDir(project)
			return ablationTrialOutcome{}, err
		}
		var preparedHome *PreparedHome

		resOutcome, runErr := func() (*ablationTrialOutcome, error) {
			defer func() {
				removeStaged()
				RemoveWorkDir(project)
				if preparedHome != nil {
					RemoveWorkDir(preparedHome.Dir)
				}
			}()

			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
			swapped := false
			err := PrepareProject(t.Repo, c.Commit, project, func(dest string) error {
				swapped = SwapPluginFiles(dest, p.PluginRelDir, t.AfterPlugin, s.plugin, p.PluginDiff)
				if c.Browser {
					if err := SeedBrowser(dest); err != nil {
						return err
					}
				}
				if c.Fixture != "" {
					if err := SeedFixture(dest, filepath.Join(t.CasesRoot, "cases", c.Name, c.Fixture)); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			if err := ConnectOrigin(project, HomeRemote(OriginOf(t.Repo), projName)); err != nil {
				return nil, err
			}
			sideDyna := opts.AfterDyna
			h, err := PrepareHome(PrepareHomeOptions{
				Case:      c,
				Side:      "after",
				Repo:      t.Repo,
				HomeRepo:  t.HomeRepo,
				CasesRoot: t.CasesRoot,
				Project:   project,
				Name:      projName,
				Plugin:    s.plugin,
				DynaBin:   sideDyna,
				Env:       p.ChildEnv,
				TmpBase:   tmpBase,
			})
			if err != nil {
				return nil, err
			}
			preparedHome = &h
			baseSHA, err := SeedRulesMemory(project, h.Rules)
			if err != nil {
				return nil, err
			}
			sideEnv := WithDyna(WithHome(p.ChildEnv, h.Dir), sideDyna)
			streamPath := filepath.Join(dir, "run.stream.jsonl")
			fmt.Fprintf(out, "  [第 %d 次] %s …", p.TrialIndex, s.side)

			sum, err := agent.RunClaude(agent.ClaudeRunOptions{
				Bin:              claudeBin,
				Prompt:           BuildWorkerPrompt(c),
				Cwd:              project,
				Env:              sideEnv,
				PluginDirs:       []string{stagedDir},
				SkipPermissions:  true,
				Model:            opts.Model,
				StreamPath:       streamPath,
				StopOnEscalation: false,
				Timeout:          timeout,
			})
			if err != nil {
				fmt.Fprintf(out, " 没有产出 result（%v），见 %s\n", err, dir)
				return &ablationTrialOutcome{
					Code:     ExitNoResult,
					Message:  fmt.Sprintf("第 %d 次 %s 没有产出 result（%v），现场在 %s", p.TrialIndex, s.side, err, dir),
					TrialDir: p.TrialDir,
				}, nil
			}

			keepProject := func() {
				_ = CopyDir(project, filepath.Join(dir, "project"))
				_ = CopyDir(h.Dir, filepath.Join(dir, "home"))
			}

			if sum.Stderr != "" {
				_ = os.WriteFile(filepath.Join(dir, "run.stderr.log"), []byte(sum.Stderr), 0o644)
			}

			if sum.Digest.Result != nil {
				projFiles, err := changedFiles(project, baseSHA)
				if err != nil {
					return nil, err
				}
				artIn := ArtifactInput{ResultText: sum.Digest.Result.Text, Files: projFiles}
				if h.Base != "" {
					homeFiles, err := changedFiles(h.Dir, h.Base)
					if err != nil {
						return nil, err
					}
					artIn.HasHome = true
					artIn.HomeFiles = homeFiles
					artIn.HomePath = h.Dir
				}
				products[s.side] = BuildArtifact(artIn, 0, 0)
			}
			keepProject()

			if sum.Digest.Result == nil {
				why := fmt.Sprintf("退出码 %d", sum.ExitCode)
				if sum.TimedOut {
					why = "超时"
				}
				fmt.Fprintf(out, " 没有产出 result（%s），见 %s\n", why, dir)
				return &ablationTrialOutcome{
					Code:     ExitNoResult,
					Message:  fmt.Sprintf("第 %d 次 %s 没有产出 result（%s），现场在 %s", p.TrialIndex, s.side, why, dir),
					TrialDir: p.TrialDir,
				}, nil
			}

			if s.side == "baseline" {
				costs.Baseline = sum.Digest.Result.Cost
			} else {
				costs.Ablated = sum.Digest.Result.Cost
			}
			_ = os.WriteFile(filepath.Join(dir, "result.txt"), []byte(sum.Digest.Result.Text), 0o644)
			_ = writeJSONFile(filepath.Join(dir, "digest.json"), digestFile{
				Session:   sum.Digest.Session,
				Subagents: sum.Digest.Subagents,
				Result: &digestFileResult{
					Cost:       sum.Digest.Result.Cost,
					Turns:      sum.Digest.Result.Turns,
					DurationMs: sum.Digest.Result.DurationMs,
					IsError:    sum.Digest.Result.IsError,
					Models:     sum.Digest.Result.Models,
				},
			})
			_ = os.WriteFile(filepath.Join(dir, "artifact.md"), []byte(products[s.side]), 0o644)

			roots := []string{stagedDir}
			if realStaged, err := filepath.EvalSymlinks(stagedDir); err == nil {
				roots = append(roots, realStaged)
			}
			if swapped {
				p1 := strings.TrimRight(filepath.Join(project, filepath.FromSlash(p.PluginRelDir)), "/")
				roots = append(roots, p1)
				if realProj, err := filepath.EvalSymlinks(project); err == nil {
					p2 := strings.TrimRight(filepath.Join(realProj, filepath.FromSlash(p.PluginRelDir)), "/")
					roots = append(roots, p2)
				}
			}
			roots = uniqueStrings(roots)
			var relDirs []string
			if swapped && p.PluginRelDir != "" {
				relDirs = []string{p.PluginRelDir}
			}
			scope, err := trace.NewPluginScope(roots, relDirs)
			if err != nil {
				fmt.Fprintf(out, " 体检读不了：%v\n", err)
				return &ablationTrialOutcome{
					Code:     ExitNoResult,
					Message:  fmt.Sprintf("第 %d 次 %s 的体检（dyna trace read）读不了：%v；现场在 %s", p.TrialIndex, s.side, err, dir),
					TrialDir: p.TrialDir,
				}, nil
			}
			session, err := trace.ReadSessionWith(streamPath, trace.Deps{GitTop: gitTopBase}, scope)
			if err != nil {
				fmt.Fprintf(out, " 体检读不了：%v\n", err)
				return &ablationTrialOutcome{
					Code:     ExitNoResult,
					Message:  fmt.Sprintf("第 %d 次 %s 的体检（dyna trace read）读不了：%v；现场在 %s", p.TrialIndex, s.side, err, dir),
					TrialDir: p.TrialDir,
				}, nil
			}
			if s.side == "baseline" {
				traces.Baseline = &session
				ra := AuditTranscriptReads(traces.Baseline, p.Ablated.TargetFiles)
				baselineReads = &ra
				_ = writeJSONFile(filepath.Join(dir, "read-audit.json"), baselineReads)
				fmt.Fprintf(out, " 完成，%s，读取目标 %d 次\n", formatUSD(sum.Digest.Result.Cost), baselineReads.TotalReads)
			} else {
				traces.Ablated = &session
				fmt.Fprintf(out, " 完成，%s\n", formatUSD(sum.Digest.Result.Cost))
			}
			return nil, nil
		}()
		if runErr != nil {
			return ablationTrialOutcome{}, runErr
		}
		if resOutcome != nil {
			return *resOutcome, nil
		}
	}

	judgeDir := filepath.Join(p.TrialDir, "judge")
	if err := os.MkdirAll(judgeDir, 0o755); err != nil {
		return ablationTrialOutcome{}, err
	}
	ablatedIs := pickAblatedLetter(env)
	prodA, prodB := products["baseline"], products["ablated"]
	if ablatedIs == "A" {
		prodA, prodB = products["ablated"], products["baseline"]
	}
	judgePrompt := BuildAblationJudgePrompt(c, prodA, prodB)
	judge := "claude"
	if p.Codex != "" {
		judge = "codex"
	}
	judgeText := ""

	if judge == "codex" {
		promptFile := filepath.Join(judgeDir, "prompt.md")
		_ = os.WriteFile(promptFile, []byte(judgePrompt), 0o644)
		outPath := filepath.Join(judgeDir, "codex.stdout.txt")
		fmt.Fprintf(out, "  [第 %d 次] 盲测评分（Codex）…", p.TrialIndex)
		text, err := agent.RunCodex(agent.CodexRunOptions{
			Bin:     p.Codex,
			Prompt:  judgePrompt,
			Cwd:     judgeDir,
			Env:     p.ChildEnv,
			Model:   codexJudgeModel,
			Effort:  codexJudgeEffort,
			Sandbox: "read-only",
			Out:     outPath,
			Timeout: timeout,
		})
		if err != nil {
			_ = os.WriteFile(outPath+".stderr.log", []byte(err.Error()), 0o644)
			why := codexFailureReason(err)
			fmt.Fprintf(out, " Codex 没给出判定（%s），评委退回 Claude\n", why)
			judge = "claude"
		} else if strings.TrimSpace(text) == "" {
			fmt.Fprintln(out, " Codex 没给出判定（没有输出），评委退回 Claude")
			judge = "claude"
		} else {
			judgeText = text
			fmt.Fprintln(out, " 完成（不占 Claude 额度）")
		}
	}

	if judge == "claude" {
		jStream := filepath.Join(judgeDir, "run.stream.jsonl")
		fmt.Fprintf(out, "  [第 %d 次] 盲测评分 …", p.TrialIndex)
		j, err := agent.RunClaude(agent.ClaudeRunOptions{
			Bin:        claudeBin,
			Prompt:     judgePrompt,
			Cwd:        judgeDir,
			Env:        p.ChildEnv,
			Model:      opts.Model,
			StreamPath: jStream,
			Timeout:    timeout,
		})
		if err != nil || j.Digest.Result == nil {
			codeStr := fmt.Sprintf("退出码 %d", j.ExitCode)
			if err != nil {
				codeStr = err.Error()
			}
			fmt.Fprintf(out, " 没有产出 result（%s），见 %s\n", codeStr, judgeDir)
			return ablationTrialOutcome{
				Code:     ExitNoResult,
				Message:  fmt.Sprintf("第 %d 次判定会话没有产出 result（%s），现场在 %s", p.TrialIndex, codeStr, judgeDir),
				TrialDir: p.TrialDir,
			}, nil
		}
		costs.Judge = j.Digest.Result.Cost
		fmt.Fprintf(out, " 完成，%s\n", formatUSD(j.Digest.Result.Cost))
		judgeText = j.Digest.Result.Text
	}
	_ = os.WriteFile(filepath.Join(judgeDir, "result.txt"), []byte(judgeText), 0o644)

	verdict := ParseAblationVerdict(judgeText)
	verdicts := AblationVerdictsBySide(verdict, ablatedIs)
	totalCost := 0.0
	if costs.Baseline != nil {
		totalCost += *costs.Baseline
	}
	if costs.Ablated != nil {
		totalCost += *costs.Ablated
	}
	if costs.Judge != nil {
		totalCost += *costs.Judge
	}

	trial := AblationTrial{
		Case:          c.Name,
		Trial:         p.TrialIndex,
		Commit:        c.Commit,
		AblatedIs:     ablatedIs,
		Judge:         judge,
		Verdicts:      verdicts,
		BaselineReads: baselineReads,
		Trace:         traces,
		Costs:         costs,
		Cost:          totalCost,
		TrialDir:      p.TrialDir,
	}
	if err := writeJSONFile(filepath.Join(p.TrialDir, "trial-result.json"), trial); err != nil {
		return ablationTrialOutcome{}, err
	}
	code := ExitPass
	if verdicts == nil {
		code = ExitInconclusive
	}
	return ablationTrialOutcome{Code: code, Trial: &trial, TrialDir: p.TrialDir}, nil
}

func (d Deps) runAblate(opts AblateOptions) error {
	bad := func(msg string) error {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: msg}
	}
	runsPerCase := opts.Runs
	if !opts.RunsExplicit && runsPerCase == 0 {
		runsPerCase = DefaultAblationRuns
	}
	if runsPerCase < 1 {
		return bad(fmt.Sprintf("--runs 必须是大于等于 1 的整数（现在是 %d）", runsPerCase))
	}
	threshold := opts.Threshold
	if !opts.ThresholdExplicit && threshold == 0 {
		threshold = DefaultAblationThreshold
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 {
		return bad(fmt.Sprintf("--threshold 必须是大于等于 0 的数字（现在是 %v）", threshold))
	}
	if opts.TimeoutMinExplicit && (math.IsNaN(opts.TimeoutMin) || math.IsInf(opts.TimeoutMin, 0) || opts.TimeoutMin <= 0) {
		return bad(fmt.Sprintf("--timeout-min 必须大于 0（现在是 %v）", opts.TimeoutMin))
	}
	var sectionPtr *string
	if opts.SectionExplicit || opts.Section != "" {
		if strings.TrimSpace(opts.Section) == "" {
			return bad("--section 需要非空的 Markdown 章节标题")
		}
		sec := opts.Section
		sectionPtr = &sec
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

	var names []string
	seen := map[string]bool{}
	if opts.Case != "" {
		names = append(names, opts.Case)
		seen[opts.Case] = true
	}
	for _, n := range opts.Cases {
		if n != "" && !seen[n] {
			names = append(names, n)
			seen[n] = true
		}
	}
	if len(names) == 0 {
		return bad("dyna eval ablate 需要用 --case <名字> 或 --cases a,b 指定要跑的用例")
	}

	cases, err := LoadCases(t.CasesRoot)
	if err != nil {
		return bad(err.Error())
	}
	known := make(map[string]Case, len(cases))
	knownNames := make([]string, len(cases))
	for i, c := range cases {
		known[c.Name] = c
		knownNames[i] = c.Name
	}
	repo := t.Repo
	if repo == "" {
		top, err := gitCmd(d.cwd(), "rev-parse", "--show-toplevel")
		if err != nil {
			return bad(err.Error())
		}
		repo = strings.TrimSpace(string(top))
	}
	found := make([]Case, 0, len(names))
	for _, name := range names {
		c, ok := known[name]
		if !ok {
			list := "(none)"
			if len(knownNames) > 0 {
				list = strings.Join(knownNames, ", ")
			}
			return bad(fmt.Sprintf("no case %q; cases: %s", name, list))
		}
		if problems := ValidateCase(c); len(problems) > 0 {
			lines := make([]string, len(problems))
			for i, p := range problems {
				lines[i] = fmt.Sprintf("%s: %s: %s", name, p.Field, p.Message)
			}
			return bad(strings.Join(lines, "\n"))
		}
		if msg := HomeProblem(c, t.HomeRepo); msg != "" {
			return bad(msg)
		}
		found = append(found, c)
	}

	env := d.envSlice()
	tmpBase := d.tmpBase(env)
	ablatedWorkDir, err := WorkDirFor(tmpBase, "ablated-plugin")
	if err != nil {
		return err
	}
	defer RemoveWorkDir(ablatedWorkDir)

	ablated, err := PrepareAblatedPlugin(PrepareAblatedPluginOptions{
		BaselinePlugin: t.AfterPlugin,
		Target:         opts.Target,
		Section:        sectionPtr,
		Dest:           ablatedWorkDir,
	})
	if err != nil {
		return bad(err.Error())
	}

	timeoutMin := opts.TimeoutMin
	if !opts.TimeoutMinExplicit {
		timeoutMin = DefaultTimeoutMin
		for _, c := range found {
			if c.Size == "large" {
				timeoutMin = RunLargeTimeoutMin
				break
			}
		}
	}

	out := d.out()
	est := EstimateAblationCostUsd(len(found), runsPerCase)
	codex := LocateCodex(env)
	secNote := ""
	if ablated.Section != nil && *ablated.Section != "" {
		secNote = fmt.Sprintf("（章节 %s）", *ablated.Section)
	}
	fmt.Fprintf(out, "--ablate 减法消融：目标 %s%s（%s，共 %d 个文件，移出 %d 字节）\n",
		ablated.Target, secNote, ablated.Kind, len(ablated.TargetFiles), ablated.RemovedBytes)
	fmt.Fprintf(out, "用例：%s · 每用例 %d 次独立对照 · 预注册淘汰线 %s · 预计花费约 %s–%s\n",
		strings.Join(names, "、"), runsPerCase, fmtFloat(threshold), formatUSDVal(est.Low), formatUSDVal(est.High))
	if codex != "" {
		fmt.Fprintf(out, "评委：Codex（%s）\n", codex)
	} else {
		fmt.Fprintln(out, "没找到 Codex，评委用 Claude")
	}

	runID := d.now().UTC().Format("20060102T150405")
	runDir := filepath.Join(opts.Out, "ablation", runID)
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

	pluginDiff := PluginDiffOf(t.AfterPlugin, ablated.Dir)
	pluginRelDir := PluginRelDirOf(t.AfterPlugin)
	targetCtx := t
	targetCtx.Repo = repo

	trials := make([]AblationTrial, 0, len(found)*runsPerCase)
	var baselineScores []float64
	var ablatedScores []float64
	var baselineAudits []ReadAudit
	anyInconclusive := false
	totalCost := 0.0

	for _, c := range found {
		fmt.Fprintf(out, "\n用例 %s（%d 次独立副本）：\n", c.Name, runsPerCase)
		for k := 1; k <= runsPerCase; k++ {
			trialDir := filepath.Join(runDir, "trials", c.Name, fmt.Sprintf("run-%d", k))
			res, err := d.executeAblationTrial(opts, targetCtx, c, ablationTrialParams{
				Ablated:      ablated,
				PluginDiff:   pluginDiff,
				PluginRelDir: pluginRelDir,
				TrialIndex:   k,
				TrialDir:     trialDir,
				Codex:        codex,
				ChildEnv:     childEnv,
				TimeoutMin:   timeoutMin,
			})
			if err != nil {
				return err
			}
			if res.Code == ExitNoResult {
				return &nexterr.Exit{Code: ExitNoResult, Msg: res.Message}
			}
			trials = append(trials, *res.Trial)
			totalCost += res.Trial.Cost
			if res.Trial.BaselineReads != nil {
				baselineAudits = append(baselineAudits, *res.Trial.BaselineReads)
			}
			if res.Trial.Verdicts != nil {
				baselineScores = append(baselineScores, res.Trial.Verdicts.Baseline.Score)
				ablatedScores = append(ablatedScores, res.Trial.Verdicts.Ablated.Score)
			} else {
				anyInconclusive = true
			}
		}
	}

	readAudit := AggregateReadAudits(baselineAudits, ablated.TargetFiles)
	decision := DecideAblationVerdict(baselineScores, ablatedScores, threshold, &readAudit)
	if anyInconclusive {
		decision.Recommendation = "inconclusive"
		decision.Label = "没有结论"
		decision.Reason = "部分或全部盲测副本未产出有效 0–10 分数，无法按预注册淘汰线裁决"
	}
	cost := round2(totalCost)
	var judgesUsed []string
	judgeSeen := map[string]bool{}
	for _, tr := range trials {
		if tr.Judge != "" && !judgeSeen[tr.Judge] {
			judgeSeen[tr.Judge] = true
			judgesUsed = append(judgesUsed, tr.Judge)
		}
	}
	judge := "claude"
	if codex != "" {
		judge = "codex"
	}
	if len(judgesUsed) == 1 {
		judge = judgesUsed[0]
	} else if len(judgesUsed) > 1 {
		judge = "mixed"
	}

	result := AblationResult{
		Mode:           "ablation",
		RunID:          runID,
		RunDir:         runDir,
		Target:         ablated.Target,
		Kind:           ablated.Kind,
		Section:        ablated.Section,
		TargetFiles:    ablated.TargetFiles,
		RemovedBytes:   ablated.RemovedBytes,
		Cases:          names,
		RunsPerCase:    runsPerCase,
		Threshold:      threshold,
		Judge:          judge,
		Recommendation: decision.Recommendation,
		Label:          decision.Label,
		Reason:         decision.Reason,
		DeadDocWarning: decision.DeadDocWarning,
		Baseline:       decision.Baseline,
		Ablated:        decision.Ablated,
		Comparison:     decision.Comparison,
		ReadAudit:      readAudit,
		Trials:         trials,
		Cost:           &cost,
	}
	reportMd := FormatAblationReport(result)
	if err := writeJSONFile(filepath.Join(runDir, "ablation-result.json"), result); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(runDir, "ablation-report.md"), []byte(reportMd), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "\n%s\n", reportMd)
	if decision.Recommendation == "inconclusive" {
		return &nexterr.Exit{Code: ExitInconclusive}
	}
	return nil
}
