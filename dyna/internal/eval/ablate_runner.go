package eval

import (
	"crypto/rand"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	ThresholdGiven     bool
	Repo               string
	Out                string
	Model              string
	Harness            string
	TimeoutMin         float64
	TimeoutMinExplicit bool
	CasesRoot          string
	AfterPlugin        string
	Worktree           string
	HomeRepo           string
	AfterDyna          string
	MCPConfig          string
	Core               bool
	Budget             float64
	BudgetExplicit     bool
	LastRun            bool
	KeepWorkdirs       bool
	KeepDays           int
	KeepDaysExplicit   bool
}

func ablateCommand(d Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "ablate <插件内路径> | --core --model <模型> | --last-run",
		Short: "跑减法消融：去掉插件里一个文件、目录或 Markdown 章节，看用例的是/否题还答不答得出「是」",
		Long: `跑减法消融：把插件复制到隔离临时目录并删去指定文件、目录或 Markdown 章节（--section），每个用例「带」（完整插件）与「不带」（删去目标）各跑 --runs 次（默认 3）。判官是回放的匿名 A/B 判官，只答用例自己的是/否题并给出处，两边顺序随机。每个用例数两边答「是」的次数，判官没给出可解析的是/否的那一次不计入，结果里写有效次数。

归类（次数不是 3 时按同样的比例读）：
  带全是、不带全是 → 已内化，可删候选
  带全是、不带全否 → 有用
  带全是、不带部分是 → 不定，保留（不列可删）
  带不全是 → 退化候选

另数「带」那边对目标文件的读取次数，合并文件读取（含 Bash 词法路径提取，命令行点名即计）、主会话与子代理 Skill 工具调用，以及以 /<插件>:<skill> 开场的入口斜杠命令加载，0 次的标为死文档信号。写 ablation-result.json 与 ablation-report.md。

用例可写 guards（这个用例守的规则：插件内文件路径，或 {"path","section"}，数组）和 core（true 表示进换代代表集）；形状不对算格式错。

换代对照（--core --model <新模型>，不给插件内路径、--case、--cases）：跑全部 core: true 的用例，「不带」那边去掉这个用例 guards 的每一条。core 用例没写 guards，或 guards 指的文件、小节在插件里不存在，退出 2 并点名。开跑前打印用例数、次数、预计花费（单边按本机回放花费的 p50 $0.85 到 p90 $1.98 算）和整轮上限（--budget，默认 150 美元）；累计花费到了上限就不再开新用例，没跑的列出来。某个用例有一次会话（带、不带或判官）没有产出，这一例归「没跑成（会话无产出）」，写明第几次、哪一边，接着跑下一个用例，花掉的钱照样计入上限。退化候选用 ~/.idea-loop/evolve/runs.jsonl 里上一次记录的模型补跑「带」一次：旧模型答是 → 退化，已确认；也答否 → 旧模型也做不到；没有上次记录、上次就是这个模型、旧模型跑不起来或超预算 → 未确认，补跑花费计入上限。交回「已内化、可删」「退化」两张表和其余一张简表，写 core-result.json 与 core-report.md，再往 runs.jsonl 追加一行（日期、模型、插件版本、每例两边「是」的次数与归类，没跑成的记成 no-result、不记次数，不含对话内容）。--last-run 只读，打印上一次的模型与日期，没有记录时说还没跑过。

退出码：0 完成 · 2 参数、目标或用例格式错 · 4 有用例两边都没有有效次数（无结论） · 5 会话无产出（--core 下其余用例的结果和记录已写出，只是不完整）`,
		Args: func(cmd *cobra.Command, args []string) error {
			core, _ := cmd.Flags().GetBool("core")
			lastRun, _ := cmd.Flags().GetBool("last-run")
			if len(args) == 0 && !core && !lastRun {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: "用法：dyna eval ablate <插件内路径> [--section <标题>] (--case <名字> | --cases a,b) [--runs 3] [--worktree <dir>] [--out <dir>]；换代对照用 --core --model <模型>"}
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
			switch {
			case o.LastRun:
				if o.Core || o.Target != "" || o.Case != "" || len(o.Cases) > 0 {
					return &nexterr.Exit{Code: ExitBadArgs, Msg: "--last-run 只读上一次换代对照的记录，不跟插件内路径、--core、--case、--cases 一起给"}
				}
				return d.runAblateLastRun()
			case o.Core:
				if o.Target != "" || o.Case != "" || len(o.Cases) > 0 || o.SectionExplicit {
					return &nexterr.Exit{Code: ExitBadArgs, Msg: "--core 跑的是全部 core: true 的用例，去掉的是各用例 guards 写的规则：不跟插件内路径、--section、--case、--cases 一起给"}
				}
				return d.runAblateCore(o)
			}
			if o.BudgetExplicit {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: "--budget 只配 --core（换代对照的整轮上限）"}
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
	f.String("threshold", "", "已去掉：判定改成了用例的是/否题")
	_ = f.MarkHidden("threshold")
	f.String("repo", "", "被测项目的 git 仓库目录（默认从 --worktree 或当前目录的 git 根取）")
	f.String("out", DefaultReplayOut, "运行产物输出目录（结果落在 <out>/ablation/<runId>）")
	f.String("model", "", "传给被测会话的模型别名")
	f.String("harness", HarnessClaude, "被测会话使用的 harness：claude、agy（别名 antigravity）或 codex（默认 claude）")
	f.Float64("timeout-min", DefaultTimeoutMin, "单个会话超时分钟数（小用例默认 20，含大用例默认 45）")
	f.String("cases-root", "", "用例根目录（其下放 cases/）")
	f.String("after-plugin", "", "要消融的插件目录")
	f.String("worktree", "", "工作树目录，等价于 --repo <dir> --after-plugin <dir>/idea-loop --cases-root <dir>/idea-loop/evals/retro")
	f.String("home-repo", "", "home 仓库目录（用例带 home_commit 时必填）")
	f.String("after-dyna", "", "会话使用的 dyna 路径（覆盖 IDEA_LOOP_DYNA_BIN）")
	f.String("mcp-config", "", "评测连接器配置文件路径（JSON 含 mcpServers；未传时默认读 ~/.idea-loop/eval-mcp.json）")
	f.Bool("core", false, "换代对照：跑全部 core: true 的用例，「不带」去掉各用例 guards 的规则（要配 --model）")
	f.String("budget", strconv.FormatFloat(DefaultCoreBudget, 'f', -1, 64), "--core 整轮花费上限（美元，默认 150）")
	f.Bool("last-run", false, "只读：打印上一次换代对照的模型与日期")
	f.Bool("keep-workdirs", false, "每个 trial 跑完保留各对比分支下的项目副本，供排障检查（默认跑完自动删除以减容）")
	f.Int("keep-days", DefaultKeepDays, "启动时自动清理输出目录下超过该天数的旧运行记录（默认 7，0 表示跳过清理）")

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
	o.ThresholdGiven = f.Changed("threshold")
	if o.Repo, err = absIfSet(mustStr(f, "repo")); err != nil {
		return o, err
	}
	if o.Out, err = absIfSet(mustStr(f, "out")); err != nil {
		return o, err
	}
	o.Model, _ = f.GetString("model")
	if o.Harness, err = NormalizeHarness(mustStr(f, "harness")); err != nil {
		return o, err
	}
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
	if o.MCPConfig, err = absIfSet(mustStr(f, "mcp-config")); err != nil {
		return o, err
	}
	o.Core, _ = f.GetBool("core")
	o.LastRun, _ = f.GetBool("last-run")
	o.KeepWorkdirs, _ = f.GetBool("keep-workdirs")
	o.KeepDays, _ = f.GetInt("keep-days")
	o.KeepDaysExplicit = f.Changed("keep-days")
	o.BudgetExplicit = f.Changed("budget")
	o.Budget = DefaultCoreBudget
	if o.BudgetExplicit {
		bv, err := strconv.ParseFloat(strings.TrimSpace(mustStr(f, "budget")), 64)
		if err != nil || math.IsNaN(bv) || math.IsInf(bv, 0) || bv <= 0 {
			return o, fmt.Errorf("--budget 要写一个大于 0 的美元数")
		}
		o.Budget = bv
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
	Judge        string
	JudgeBin     string
	ChildEnv     []string
	TimeoutMin   float64
	// Model, when set, overrides opts.Model for the sessions (not the judge): the old model of a regression check.
	Model string
	// BaselineOnly runs only the "with" side and judges it against CompareProduct in the "without" slot.
	BaselineOnly   bool
	CompareProduct string
	MCPConfig      string
	StrictMCP      bool
}

type ablationTrialOutcome struct {
	Code     int
	Trial    *AblationTrial
	Message  string
	TrialDir string
	// Side is whose session had no result when Code is ExitNoResult: 带, 不带 or 判官.
	Side string
	// SpentCost is what the sessions that gave a cost (the one that hit the usage limit too) cost when Code is ExitNoResult.
	SpentCost float64
}

func sideLabel(side string) string {
	if side == "baseline" {
		return "带"
	}
	return "不带"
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
	if p.BaselineOnly {
		sides = sides[:1]
	}
	sessionModel := opts.Model
	if p.Model != "" {
		sessionModel = p.Model
	}

	harness := opts.Harness
	if harness == "" {
		harness = HarnessClaude
	}
	products := map[string]string{}
	var costs AblationTrialCosts
	traces := &AblationTrialTraces{}
	var baselineReads *ReadAudit
	timeout := timeoutMinDuration(p.TimeoutMin)

	for _, s := range sides {
		dir := filepath.Join(p.TrialDir, s.side)
		projName := ProjectName(t.Repo)
		project, err := WorkDirFor(tmpBase, projName)
		if err != nil {
			return ablationTrialOutcome{}, err
		}
		var stagedDir string
		removeStaged := func() {}
		if harness == HarnessClaude {
			var stageErr error
			stagedDir, removeStaged, stageErr = StagePlugin(tmpBase, s.plugin, t.AfterPlugin)
			if stageErr != nil {
				RemoveWorkDir(project)
				return ablationTrialOutcome{}, stageErr
			}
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
			var agyPluginDir, agyPluginRel string
			err := PrepareProject(t.Repo, c.Commit, project, func(dest string) error {
				swapped = SwapPluginFiles(dest, p.PluginRelDir, t.AfterPlugin, s.plugin, p.PluginDiff)
				if harness == HarnessAgy {
					var agyErr error
					agyPluginDir, agyPluginRel, agyErr = StageAgyPlugin(dest, s.plugin, t.AfterPlugin)
					if agyErr != nil {
						return agyErr
					}
				}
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
			originRemote := HomeRemote(OriginOf(t.Repo), projName)
			originBareDir, removeOrigin, err := ConnectFrozenOrigin(project, originRemote, tmpBase)
			if err != nil {
				return nil, err
			}
			defer removeOrigin()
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
			sideEnv, dynaBinDir, removeDyna, err := StageDynaBin(WithHome(p.ChildEnv, h.Dir), sideDyna, tmpBase)
			if err != nil {
				return nil, err
			}
			defer removeDyna()
			sideEnv, ghBinDir, removeGh, err := InstallGhShim(sideEnv, dynaBinDir, tmpBase)
			if err != nil {
				return nil, err
			}
			defer removeGh()
			if dynaBinDir == "" {
				dynaBinDir = ghBinDir
			}
			sideEnv, gitBinDir, removeGit, err := InstallGitOriginShim(sideEnv, dynaBinDir, tmpBase, originBareDir, originRemote)
			if err != nil {
				return nil, err
			}
			defer removeGit()
			if dynaBinDir == "" {
				dynaBinDir = gitBinDir
			}
			sideEnv, shellDir, removeShell, err := InstallShellPathShim(sideEnv, dynaBinDir, tmpBase)
			if err != nil {
				return nil, err
			}
			defer removeShell()
			var baseSHA string
			var stagedCodex *StagedCodexHome
			switch harness {
			case HarnessAgy:
				baseSHA, err = SeedAgyRules(project, AgyRulesOptions{
					PluginDir: agyPluginDir,
					HomeDir:   h.Dir,
					Rules:     h.Rules,
					DynaBin:   sideDyna,
					Env:       sideEnv,
				})
			case HarnessCodex:
				stagedCodex, err = StageCodexHome(CodexHomeOptions{
					TmpBase:     tmpBase,
					SrcPlugin:   s.plugin,
					AfterPlugin: t.AfterPlugin,
					Rules:       h.Rules,
					HostEnv:     env,
					ExecEnv:     sideEnv,
				})
				if err == nil {
					defer stagedCodex.Remove()
					sideEnv = setEnvVar(sideEnv, "CODEX_HOME", stagedCodex.CodexHome)
					var headOut []byte
					headOut, err = gitCmd(project, "rev-parse", "HEAD")
					if err == nil {
						baseSHA = strings.TrimSpace(string(headOut))
					}
				}
			default:
				baseSHA, err = SeedRulesMemory(project, h.Rules)
			}
			if err != nil {
				return nil, err
			}
			ghConfigDir, _ := envLookup(p.ChildEnv, "GH_CONFIG_DIR")
			allowPaths := []string{project, h.Dir, stagedDir, dynaBinDir}
			readOnlyAllowPaths := []string{ghConfigDir, p.MCPConfig, originBareDir, shellDir}
			if stagedCodex != nil {
				allowPaths = append(allowPaths, stagedCodex.CodexHome)
				if stagedCodex.PluginCache != "" {
					readOnlyAllowPaths = append(readOnlyAllowPaths, stagedCodex.PluginCache)
				}
			}
			denyPaths := BuildEvalDenyPaths(SandboxDenyOptions{
				HostEnv:    env,
				Repos:      []string{t.Repo, gitTopLevel(t.AfterPlugin)},
				HomeRepo:   t.HomeRepo,
				OutRoot:    opts.Out,
				AllowPaths: allowPaths,
			})
			streamPath := filepath.Join(dir, "run.stream.jsonl")
			fmt.Fprintf(out, "  [第 %d 次] %s …", p.TrialIndex, s.side)

			var pluginDirs []string
			if stagedDir != "" {
				pluginDirs = []string{stagedDir}
			}
			sum, err := d.runHarnessSession(HarnessRunOptions{
				Harness:            harness,
				Prompt:             BuildWorkerPromptForHarness(c, harness),
				Cwd:                project,
				Env:                sideEnv,
				PluginDirs:         pluginDirs,
				MCPConfig:          p.MCPConfig,
				ExtraMCPConfigs:    extraMCPConfigsForCase(project, c.Browser, p.StrictMCP),
				StrictMCPConfig:    p.StrictMCP,
				RequiredMCP:        c.MCP,
				SkipPermissions:    true,
				Model:              sessionModel,
				StreamPath:         streamPath,
				StopOnEscalation:   false,
				Timeout:            timeout,
				DenyPaths:          denyPaths,
				AllowPaths:         allowPaths,
				ReadOnlyAllowPaths: readOnlyAllowPaths,
				WarnWriter:         out,
			})
			if err != nil {
				fmt.Fprintf(out, " 没有产出 result（%v），见 %s\n", err, dir)
				return &ablationTrialOutcome{
					Code:     ExitNoResult,
					Message:  fmt.Sprintf("第 %d 次 %s 没有产出 result（%v），现场在 %s", p.TrialIndex, s.side, err, dir),
					TrialDir: p.TrialDir,
					Side:     sideLabel(s.side),
				}, nil
			}

			keepProject := func() {
				_ = CopyDir(project, filepath.Join(dir, "project"))
				_ = CopyDir(h.Dir, filepath.Join(dir, "home"))
			}

			if len(sum.MCPProblems) > 0 {
				keepProject()
				msg := FormatInitMCPProblem(fmt.Sprintf("第 %d 次 %s", p.TrialIndex, sideLabel(s.side)), sum.MCPProblems, dir)
				fmt.Fprintf(out, " %s\n", msg)
				return &ablationTrialOutcome{
					Code:     ExitBadArgs,
					Message:  msg,
					TrialDir: p.TrialDir,
					Side:     sideLabel(s.side),
				}, nil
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

			if sum.Digest.Result != nil {
				if s.side == "baseline" {
					costs.Baseline = sum.Digest.Result.Cost
				} else {
					costs.Ablated = sum.Digest.Result.Cost
				}
			}
			if why := noResultReasonForHarness(sum, harness); why != "" {
				fmt.Fprintf(out, " 没有产出 result（%s），见 %s\n", why, dir)
				return &ablationTrialOutcome{
					Code:     ExitNoResult,
					Message:  fmt.Sprintf("第 %d 次 %s 没有产出 result（%s），现场在 %s", p.TrialIndex, s.side, why, dir),
					TrialDir: p.TrialDir,
					Side:     sideLabel(s.side),
				}, nil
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
				p1 := strings.TrimRight(filepath.Join(project, filepath.FromSlash(p.PluginRelDir)), "/")
				roots = append(roots, p1)
				if realProj, err := filepath.EvalSymlinks(project); err == nil {
					p2 := strings.TrimRight(filepath.Join(realProj, filepath.FromSlash(p.PluginRelDir)), "/")
					roots = append(roots, p2)
				}
				if p.PluginRelDir != "" {
					relDirs = append(relDirs, p.PluginRelDir)
				}
			}
			roots = uniqueStrings(roots)
			relDirs = uniqueStrings(relDirs)
			scope, err := trace.NewPluginScope(roots, relDirs)
			if err != nil {
				fmt.Fprintf(out, " 体检读不了：%v\n", err)
				return &ablationTrialOutcome{
					Code:     ExitNoResult,
					Message:  fmt.Sprintf("第 %d 次 %s 的体检（dyna trace read）读不了：%v；现场在 %s", p.TrialIndex, s.side, err, dir),
					TrialDir: p.TrialDir,
					Side:     sideLabel(s.side),
				}, nil
			}
			session, err := trace.ReadSessionWith(streamPath, trace.Deps{GitTop: gitTopBase}, scope)
			if err != nil {
				fmt.Fprintf(out, " 体检读不了：%v\n", err)
				return &ablationTrialOutcome{
					Code:     ExitNoResult,
					Message:  fmt.Sprintf("第 %d 次 %s 的体检（dyna trace read）读不了：%v；现场在 %s", p.TrialIndex, s.side, err, dir),
					TrialDir: p.TrialDir,
					Side:     sideLabel(s.side),
				}, nil
			}
			if s.side == "baseline" {
				traces.Baseline = &session
				ra := AuditTranscriptReadsWithSkills(traces.Baseline, p.Ablated.TargetFiles, BuildSkillFileMap(s.plugin), c.Prompt)
				baselineReads = &ra
				_ = writeJSONFile(filepath.Join(dir, "read-audit.json"), baselineReads)
				if (harness == HarnessAgy || harness == HarnessCodex) && sum.Digest.Result.Cost == nil {
					fmt.Fprintf(out, " 完成（不占 Claude 额度），读取目标 %d 次\n", baselineReads.TotalReads)
				} else {
					fmt.Fprintf(out, " 完成，%s，读取目标 %d 次\n", formatUSD(sum.Digest.Result.Cost), baselineReads.TotalReads)
				}
			} else {
				traces.Ablated = &session
				if (harness == HarnessAgy || harness == HarnessCodex) && sum.Digest.Result.Cost == nil {
					fmt.Fprintln(out, " 完成（不占 Claude 额度）")
				} else {
					fmt.Fprintf(out, " 完成，%s\n", formatUSD(sum.Digest.Result.Cost))
				}
			}
			return nil, nil
		}()
		if runErr != nil {
			return ablationTrialOutcome{}, runErr
		}
		if resOutcome != nil {
			resOutcome.SpentCost = costs.sum()
			return *resOutcome, nil
		}
	}

	judgeDir := filepath.Join(p.TrialDir, "judge")
	if err := os.MkdirAll(judgeDir, 0o755); err != nil {
		return ablationTrialOutcome{}, err
	}
	if p.BaselineOnly {
		products["ablated"] = p.CompareProduct
	}
	ablatedIs := pickAblatedLetter(env)
	prodA, prodB := products["baseline"], products["ablated"]
	if ablatedIs == "A" {
		prodA, prodB = products["ablated"], products["baseline"]
	}
	judgePrompt := BuildJudgePrompt(c, prodA, prodB)
	judge, judgeBin := p.Judge, p.JudgeBin
	if judge == "" {
		judge, judgeBin, _ = ChooseInitialJudge(harness, env)
	}
	judgeText := ""

	for attempts := 0; judge != "" && attempts < 4; attempts++ {
		switch judge {
		case "codex":
			promptFile := filepath.Join(judgeDir, "prompt.md")
			_ = os.WriteFile(promptFile, []byte(judgePrompt), 0o644)
			outPath := filepath.Join(judgeDir, "codex.stdout.txt")
			fmt.Fprintf(out, "  [第 %d 次] 盲测判定（%s）…", p.TrialIndex, FormatJudgeLabel(judge, harness))
			text, err := agent.RunCodex(agent.CodexRunOptions{
				Bin:     judgeBin,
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
			}
			if answer, why := codexJudgeText(text, err); why != "" {
				if fb, fbBin, _ := FallbackJudge(harness, "codex", env); fb != "" {
					fmt.Fprintf(out, " Codex 没给出判定（%s），评委退回 %s\n", why, FormatJudgeLabel(fb, harness))
					judge = fb
					judgeBin = fbBin
					continue
				}
				fmt.Fprintf(out, " 没有产出 result（%s），见 %s\n", why, judgeDir)
				return ablationTrialOutcome{
					Code:      ExitNoResult,
					Message:   fmt.Sprintf("第 %d 次判定会话没有产出 result（%s），现场在 %s", p.TrialIndex, why, judgeDir),
					TrialDir:  p.TrialDir,
					Side:      "判官",
					SpentCost: costs.sum(),
				}, nil
			} else {
				judgeText = answer
				fmt.Fprintln(out, " 完成（不占 Claude 额度）")
			}
		case "claude":
			jStream := filepath.Join(judgeDir, "run.stream.jsonl")
			fmt.Fprintf(out, "  [第 %d 次] 盲测判定 …", p.TrialIndex)
			j, err := d.runClaude(agent.ClaudeRunOptions{
				Bin:        judgeBin,
				Prompt:     judgePrompt,
				Cwd:        judgeDir,
				Env:        p.ChildEnv,
				Model:      opts.Model,
				StreamPath: jStream,
				Timeout:    timeout,
			})
			why := noResultReason(j)
			if err != nil {
				why = err.Error()
			}
			if j.Digest.Result != nil {
				costs.Judge = j.Digest.Result.Cost
			}
			if why != "" {
				if fb, fbBin, _ := FallbackJudge(harness, "claude", env); fb != "" {
					fmt.Fprintf(out, " Claude 没给出判定（%s），评委退回 %s\n", why, FormatJudgeLabel(fb, harness))
					judge = fb
					judgeBin = fbBin
					continue
				}
				fmt.Fprintf(out, " 没有产出 result（%s），见 %s\n", why, judgeDir)
				return ablationTrialOutcome{
					Code:      ExitNoResult,
					Message:   fmt.Sprintf("第 %d 次判定会话没有产出 result（%s），现场在 %s", p.TrialIndex, why, judgeDir),
					TrialDir:  p.TrialDir,
					Side:      "判官",
					SpentCost: costs.sum(),
				}, nil
			}
			fmt.Fprintf(out, " 完成，%s\n", formatUSD(j.Digest.Result.Cost))
			judgeText = j.Digest.Result.Text
		case "agy":
			jStream := filepath.Join(judgeDir, "run.stream.jsonl")
			fmt.Fprintf(out, "  [第 %d 次] 盲测判定（%s）…", p.TrialIndex, FormatJudgeLabel(judge, harness))
			j, err := agent.RunAgy(agent.AgyRunOptions{
				Bin:        judgeBin,
				Prompt:     judgePrompt,
				Cwd:        judgeDir,
				Env:        p.ChildEnv,
				Model:      opts.Model,
				StreamPath: jStream,
				Timeout:    timeout,
			})
			why := noResultReason(j)
			if err != nil {
				why = err.Error()
			}
			if why != "" {
				if fb, fbBin, _ := FallbackJudge(harness, "agy", env); fb != "" {
					fmt.Fprintf(out, " Antigravity 没给出判定（%s），评委退回 %s\n", why, FormatJudgeLabel(fb, harness))
					judge = fb
					judgeBin = fbBin
					continue
				}
				fmt.Fprintf(out, " 没有产出 result（%s），见 %s\n", why, judgeDir)
				return ablationTrialOutcome{
					Code:      ExitNoResult,
					Message:   fmt.Sprintf("第 %d 次判定会话没有产出 result（%s），现场在 %s", p.TrialIndex, why, judgeDir),
					TrialDir:  p.TrialDir,
					Side:      "判官",
					SpentCost: costs.sum(),
				}, nil
			}
			fmt.Fprintln(out, " 完成（不占 Claude 额度）")
			judgeText = j.Digest.Result.Text
		}
		break
	}
	_ = os.WriteFile(filepath.Join(judgeDir, "result.txt"), []byte(judgeText), 0o644)

	verdict := ParseVerdict(judgeText)
	verdicts := AblationVerdictsBySide(verdict, ablatedIs)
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
		Cost:          costs.sum(),
		TrialDir:      p.TrialDir,
	}
	if err := writeJSONFile(filepath.Join(p.TrialDir, "trial-result.json"), trial); err != nil {
		return ablationTrialOutcome{}, err
	}
	if !opts.KeepWorkdirs {
		slimAblationTrialDir(p.TrialDir, d.errOut())
	}
	if verdicts == nil {
		fmt.Fprintf(out, "  [第 %d 次] 判官没给出可解析的是/否，这一次不计入，见 %s\n", p.TrialIndex, judgeDir)
	}
	return ablationTrialOutcome{Code: ExitPass, Trial: &trial, TrialDir: p.TrialDir}, nil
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
	if opts.ThresholdGiven {
		return bad("--threshold 已去掉：消融不再打 0–10 分，判定改成了用例自己的是/否题，按「带」「不带」答「是」的次数归类（见 dyna eval ablate --help），去掉这个参数再跑")
	}
	if opts.TimeoutMinExplicit && (math.IsNaN(opts.TimeoutMin) || math.IsInf(opts.TimeoutMin, 0) || opts.TimeoutMin <= 0) {
		return bad(fmt.Sprintf("--timeout-min 必须大于 0（现在是 %v）", opts.TimeoutMin))
	}
	keepDays, err := resolveKeepDays(opts.KeepDays, opts.KeepDaysExplicit)
	if err != nil {
		return bad(err.Error())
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
	mcpCfg, mcpProblem := d.preflightMCP(found, opts.MCPConfig)
	if mcpProblem != "" {
		return bad(mcpProblem)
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
	harness := opts.Harness
	if harness == "" {
		harness = HarnessClaude
	}
	opts.Harness = harness
	est := EstimateAblationCostUsd(len(found), runsPerCase)
	initJudge, initJudgeBin, _ := ChooseInitialJudge(harness, env)
	secNote := ""
	if ablated.Section != nil && *ablated.Section != "" {
		secNote = fmt.Sprintf("（章节 %s）", *ablated.Section)
	}
	fmt.Fprintf(out, "--ablate 减法消融：目标 %s%s（%s，共 %d 个文件，移出 %d 字节）\n",
		ablated.Target, secNote, ablated.Kind, len(ablated.TargetFiles), ablated.RemovedBytes)
	fmt.Fprintf(out, "用例：%s · 每用例「带」「不带」各 %d 次，判官答是/否题 · 预计花费约 %s–%s\n",
		strings.Join(names, "、"), runsPerCase, formatUSDVal(est.Low), formatUSDVal(est.High))
	if harness != HarnessClaude {
		fmt.Fprintf(out, "被测：%s\n", HarnessLabel(harness))
	}
	fmt.Fprintln(out, formatInitialJudgeLine(harness, initJudge, initJudgeBin))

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

	pluginDiff := PluginDiffOf(t.AfterPlugin, ablated.Dir)
	pluginRelDir := PluginRelDirOf(t.AfterPlugin)
	targetCtx := t
	targetCtx.Repo = repo

	trials := make([]AblationTrial, 0, len(found)*runsPerCase)
	caseVerdicts := make([]AblationCaseVerdict, 0, len(found))
	var baselineAudits []ReadAudit
	anyInconclusive := false
	totalCost := 0.0

	for _, c := range found {
		fmt.Fprintf(out, "\n用例 %s（%d 次独立副本）：\n", c.Name, runsPerCase)
		caseMCPConfig, err := WriteCaseMCPConfig(mcpCfg, c.MCP, filepath.Join(runDir, "trials", c.Name, "mcp-config.json"))
		if err != nil {
			return err
		}
		strictMCP := StrictMCPForCase(mcpCfg, c.MCP)
		caseStart := len(trials)
		for k := 1; k <= runsPerCase; k++ {
			trialDir := filepath.Join(runDir, "trials", c.Name, fmt.Sprintf("run-%d", k))
			res, err := d.executeAblationTrial(opts, targetCtx, c, ablationTrialParams{
				Ablated:      ablated,
				PluginDiff:   pluginDiff,
				PluginRelDir: pluginRelDir,
				TrialIndex:   k,
				TrialDir:     trialDir,
				Judge:        initJudge,
				JudgeBin:     initJudgeBin,
				ChildEnv:     childEnv,
				TimeoutMin:   timeoutMin,
				MCPConfig:    caseMCPConfig,
				StrictMCP:    strictMCP,
			})
			if err != nil {
				return err
			}
			if res.Code == ExitBadArgs {
				return &nexterr.Exit{Code: ExitBadArgs, Msg: res.Message}
			}
			if res.Code == ExitNoResult {
				return &nexterr.Exit{Code: ExitNoResult, Msg: res.Message}
			}
			trials = append(trials, *res.Trial)
			totalCost += res.Trial.Cost
			if res.Trial.BaselineReads != nil {
				baselineAudits = append(baselineAudits, *res.Trial.BaselineReads)
			}
		}
		v := TallyAblationCase(c.Name, runsPerCase, trials[caseStart:])
		if v.Kind == "inconclusive" {
			anyInconclusive = true
		}
		caseVerdicts = append(caseVerdicts, v)
	}

	readAudit := AggregateReadAudits(baselineAudits, ablated.TargetFiles)
	cost := round2(totalCost)
	var judgesUsed []string
	judgeSeen := map[string]bool{}
	for _, tr := range trials {
		if tr.Judge != "" && !judgeSeen[tr.Judge] {
			judgeSeen[tr.Judge] = true
			judgesUsed = append(judgesUsed, tr.Judge)
		}
	}
	judge := initJudge
	if len(judgesUsed) == 1 {
		judge = judgesUsed[0]
	} else if len(judgesUsed) > 1 {
		judge = "mixed"
	}

	result := AblationResult{
		Mode:         "ablation",
		Harness:      harness,
		RunID:        runID,
		RunDir:       runDir,
		Target:       ablated.Target,
		Kind:         ablated.Kind,
		Section:      ablated.Section,
		TargetFiles:  ablated.TargetFiles,
		RemovedBytes: ablated.RemovedBytes,
		Cases:        names,
		RunsPerCase:  runsPerCase,
		Judge:        judge,
		CaseVerdicts: caseVerdicts,
		ReadAudit:    readAudit,
		Trials:       trials,
		Cost:         &cost,
	}
	reportMd := FormatAblationReport(result)
	if err := writeJSONFile(filepath.Join(runDir, "ablation-result.json"), result); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(runDir, "ablation-report.md"), []byte(reportMd), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "\n%s\n", reportMd)
	if anyInconclusive {
		return &nexterr.Exit{Code: ExitInconclusive}
	}
	return nil
}
