package eval

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

const (
	// DefaultReplayOut is the default output root for replay runs.
	DefaultReplayOut = "/tmp/idea-loop-retro"
	// DefaultTimeoutMin is the default per-session timeout (in minutes) for small cases.
	DefaultTimeoutMin = 20
	// RunLargeTimeoutMin is the default per-session timeout (in minutes) for --run-large.
	RunLargeTimeoutMin = 45

	codexJudgeModel  = "gpt-5.6-sol"
	codexJudgeEffort = "high"

	ExitPass         = 0
	ExitFail         = 1
	ExitBadArgs      = 2
	ExitLarge        = 3
	ExitInconclusive = 4
	ExitNoResult     = 5
)

// ReplayOptions holds all parsed flags for `dyna eval replay`.
type ReplayOptions struct {
	List               bool
	Case               string
	Cases              []string
	Settle             string
	Run                string
	Base               string
	Repo               string
	Out                string
	Model              string
	Harness            string
	TimeoutMin         float64
	TimeoutMinExplicit bool
	CasesRoot          string
	BeforePlugin       string
	AfterPlugin        string
	Worktree           string
	RunLarge           bool
	PR                 int
	HomeRepo           string
	BeforeDyna         string
	AfterDyna          string
	MCPConfig          string
	KeepWorkdirs       bool
	KeepDays           int
	KeepDaysExplicit   bool
}

type resolvedTargets struct {
	Repo        string
	AfterPlugin string
	CasesRoot   string
	HomeRepo    string
}

func (d Deps) resolveTargets(o ReplayOptions, needPlugin, needCases bool) (resolvedTargets, error) {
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
			t.CasesRoot = filepath.Join(o.Worktree, "idea-loop", "evals", "retro")
		}
	}
	cwdTop := gitTopLevel(d.cwd())
	if t.AfterPlugin == "" && needPlugin {
		switch {
		case cwdTop != "" && fileExists(filepath.Join(cwdTop, "idea-loop", ".claude-plugin")):
			t.AfterPlugin = filepath.Join(cwdTop, "idea-loop")
		case t.Repo != "" && fileExists(filepath.Join(t.Repo, "idea-loop", ".claude-plugin")):
			t.AfterPlugin = filepath.Join(t.Repo, "idea-loop")
		default:
			return t, fmt.Errorf("找不到要测的插件目录：用 --worktree <dir>（或 --after-plugin 加 --cases-root）指明要测的那份")
		}
	}
	if t.CasesRoot == "" && needCases {
		switch {
		case t.AfterPlugin != "" && fileExists(filepath.Join(t.AfterPlugin, "evals", "retro", "cases")):
			t.CasesRoot = filepath.Join(t.AfterPlugin, "evals", "retro")
		case cwdTop != "" && fileExists(filepath.Join(cwdTop, "idea-loop", "evals", "retro", "cases")):
			t.CasesRoot = filepath.Join(cwdTop, "idea-loop", "evals", "retro")
		case t.Repo != "" && fileExists(filepath.Join(t.Repo, "idea-loop", "evals", "retro", "cases")):
			t.CasesRoot = filepath.Join(t.Repo, "idea-loop", "evals", "retro")
		default:
			return t, fmt.Errorf("找不到回放用例目录（cases/）：用 --worktree <dir>（或 --cases-root）指明用例在哪")
		}
	}
	return t, nil
}

func gitTopLevel(dir string) string {
	if dir == "" {
		return ""
	}
	out, err := gitCmd(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func gitTopBase(dir string) string {
	top := gitTopLevel(dir)
	if top == "" {
		return ""
	}
	return filepath.Base(top)
}

func onPathInEnv(env []string, name string) string {
	pathVal, _ := envLookup(env, "PATH")
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, name)
		if fileExists(cand) {
			return cand
		}
	}
	return ""
}

func pickAfterLetter(env []string) string {
	if v, _ := envLookup(env, "RETRO_JUDGE_ORDER"); v != "" {
		switch v {
		case "after-first":
			return "A"
		case "before-first":
			return "B"
		}
	}
	var b [1]byte
	if _, err := rand.Read(b[:]); err == nil && b[0]&1 == 0 {
		return "A"
	}
	return "B"
}

func sessionRuntimeName(env []string, cwd string) string {
	det, err := rt.Detect(envFuncOf(env), cwd)
	if err != nil || det.None() {
		return ""
	}
	return det.Name
}

func changedFiles(dir, base string) ([]ArtifactFile, error) {
	if base == "" {
		base = "HEAD"
	}
	splitNul := func(b []byte) []string {
		var out []string
		for _, part := range strings.Split(string(b), "\x00") {
			if part != "" {
				out = append(out, part)
			}
		}
		return out
	}
	diffOut, err := gitCmd(dir, "diff", "--name-only", "-z", "--diff-filter=AMTR", base)
	if err != nil {
		return nil, err
	}
	untrackedOut, err := gitCmd(dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var paths []string
	for _, p := range append(splitNul(diffOut), splitNul(untrackedOut)...) {
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	files := make([]ArtifactFile, 0, len(paths))
	for _, rel := range paths {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		st, err := os.Stat(full)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 200_000 {
			continue
		}
		b, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		files = append(files, ArtifactFile{Path: rel, Content: FileBody(b)})
	}
	return files, nil
}

func uniqueStrings(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// digestFileResult mirrors digest.json without result.text.
type digestFileResult struct {
	Cost       *float64 `json:"cost"`
	Turns      *float64 `json:"turns"`
	DurationMs *float64 `json:"durationMs"`
	IsError    bool     `json:"isError"`
	Models     []string `json:"models"`
}

type digestFile struct {
	Session   claudestream.Bucket `json:"session"`
	Subagents claudestream.Bucket `json:"subagents"`
	Result    *digestFileResult   `json:"result"`
}

type executeReplayOutcome struct {
	Code    int
	Result  *ReplayResult
	RunDir  string
	Message string
}

func (d Deps) tmpBase(env []string) string {
	if v, _ := envLookup(env, "TMPDIR"); v != "" {
		return v
	}
	return os.TempDir()
}

func (d Deps) executeReplay(opts ReplayOptions, t resolvedTargets, c Case, runLarge bool, mcpCfg *EvalMCPConfig) (executeReplayOutcome, error) {
	out := d.out()
	env := d.envSlice()
	tmpBase := d.tmpBase(env)
	harness := opts.Harness
	if harness == "" {
		harness = HarnessClaude
	}
	est := EstimateCostUsd(1)
	judge, judgeBin, _ := ChooseInitialJudge(harness, env)
	sizeWord := "小"
	if c.Size == "large" {
		sizeWord = "大"
	}
	if harness != HarnessClaude {
		fmt.Fprintf(out, "%s: %s用例，当场跑（被测：%s）。\n", c.Name, sizeWord, HarnessLabel(harness))
	} else {
		fmt.Fprintf(out, "%s: %s用例，当场跑。预计花费约 %s–%s（改前、改后各一次 claude -p，加一次判定；空跑一次约 $0.3–0.5，完整跑一个 skill 约 $1.5；评委走 Codex 时判定不占 Claude 额度，估计仍按这个算）\n",
			c.Name, sizeWord, formatUSDVal(est.Low), formatUSDVal(est.High))
	}
	fmt.Fprintln(out, formatInitialJudgeLine(harness, judge, judgeBin))

	runID := d.now().UTC().Format("20060102T150405")
	runDir := filepath.Join(opts.Out, c.Name, runID)
	keepDays, _ := resolveKeepDays(opts.KeepDays, opts.KeepDaysExplicit)
	cleanupExpiredRuns(opts.Out, keepDays, d.now(), runDir, d.errOut())
	if err := os.RemoveAll(runDir); err != nil {
		return executeReplayOutcome{}, err
	}
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return executeReplayOutcome{}, err
	}
	fmt.Fprintf(out, "run dir: %s\n", runDir)

	ghConfigDir := filepath.Join(runDir, "gh-config")
	if err := os.MkdirAll(ghConfigDir, 0o755); err != nil {
		return executeReplayOutcome{}, err
	}
	childEnv := ReplayChildEnv(env, ghConfigDir)

	afterPlugin := t.AfterPlugin
	beforePlugin := opts.BeforePlugin
	if beforePlugin == "" {
		pluginRepoBytes, err := gitCmd(afterPlugin, "rev-parse", "--show-toplevel")
		if err != nil {
			return executeReplayOutcome{}, err
		}
		pluginRepo := strings.TrimSpace(string(pluginRepoBytes))
		prefixBytes, err := gitCmd(afterPlugin, "rev-parse", "--show-prefix")
		if err != nil {
			return executeReplayOutcome{}, err
		}
		prefix := strings.TrimSpace(string(prefixBytes))
		base := opts.Base
		if base == "" {
			base = "main"
		}
		treeish := strings.TrimSuffix(base+":"+prefix, ":")
		beforePlugin = filepath.Join(runDir, "before-plugin")
		if err := ExtractArchive(pluginRepo, treeish, beforePlugin); err != nil {
			return executeReplayOutcome{}, err
		}
	}

	sides := []struct {
		side   string
		plugin string
	}{
		{side: "before", plugin: beforePlugin},
		{side: "after", plugin: afterPlugin},
	}
	change := ChangeSetOf(beforePlugin, afterPlugin, "")
	pluginDiff := PluginDiffOf(beforePlugin, afterPlugin)
	pluginRelDir := PluginRelDirOf(afterPlugin)

	var exercised *Exercised
	products := map[string]string{}
	var costs ReplayCosts
	traces := &ReplayTraces{}
	timeout := timeoutMinDuration(opts.TimeoutMin)
	caseMCPConfig, err := WriteCaseMCPConfig(mcpCfg, c.MCP, filepath.Join(runDir, "mcp-config.json"))
	if err != nil {
		return executeReplayOutcome{}, err
	}
	strictMCP := StrictMCPForCase(mcpCfg, c.MCP)

	for _, s := range sides {
		dir := filepath.Join(runDir, s.side)
		projName := ProjectName(t.Repo)
		project, err := WorkDirFor(tmpBase, projName)
		if err != nil {
			return executeReplayOutcome{}, err
		}
		var stagedDir string
		removeStaged := func() {}
		if harness == HarnessClaude {
			var stageErr error
			stagedDir, removeStaged, stageErr = StagePlugin(tmpBase, s.plugin, afterPlugin)
			if stageErr != nil {
				RemoveWorkDir(project)
				return executeReplayOutcome{}, stageErr
			}
		}
		var preparedHome *PreparedHome

		resOutcome, runErr := func() (*executeReplayOutcome, error) {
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
				swapped = SwapPluginFiles(dest, pluginRelDir, afterPlugin, s.plugin, pluginDiff)
				if harness == HarnessAgy {
					var agyErr error
					agyPluginDir, agyPluginRel, agyErr = StageAgyPlugin(dest, s.plugin, afterPlugin)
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
			if s.side == "before" {
				sideDyna = opts.BeforeDyna
			}
			h, err := PrepareHome(PrepareHomeOptions{
				Case:      c,
				Side:      s.side,
				Repo:      t.Repo,
				HomeRepo:  t.HomeRepo,
				CasesRoot: t.CasesRoot,
				Project:   project,
				Name:      projName,
				Plugin:    s.plugin,
				DynaBin:   sideDyna,
				Env:       childEnv,
				TmpBase:   tmpBase,
			})
			if err != nil {
				return nil, err
			}
			preparedHome = &h
			sideEnv, dynaBinDir, removeDyna, err := StageDynaBin(WithHome(childEnv, h.Dir), sideDyna, tmpBase)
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
					AfterPlugin: afterPlugin,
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
			allowPaths := []string{project, h.Dir, stagedDir, dynaBinDir}
			readOnlyAllowPaths := []string{ghConfigDir, caseMCPConfig, originBareDir, shellDir}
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
			fmt.Fprintf(out, "— %s: %s …", s.side, s.plugin)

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
				MCPConfig:          caseMCPConfig,
				ExtraMCPConfigs:    extraMCPConfigsForCase(project, c.Browser, strictMCP),
				StrictMCPConfig:    strictMCP,
				RequiredMCP:        c.MCP,
				SkipPermissions:    true,
				Model:              opts.Model,
				StreamPath:         streamPath,
				StopOnEscalation:   !runLarge,
				Timeout:            timeout,
				DenyPaths:          denyPaths,
				AllowPaths:         allowPaths,
				ReadOnlyAllowPaths: readOnlyAllowPaths,
				WarnWriter:         out,
			})
			if err != nil {
				sideLabel := "改后"
				if s.side == "before" {
					sideLabel = "改前"
				}
				fmt.Fprintf(out, " 没有产出 result（%v），见 %s\n", err, dir)
				return &executeReplayOutcome{
					Code:    ExitNoResult,
					RunDir:  runDir,
					Message: fmt.Sprintf("%s那一遍没有产出 result（%v），现场在 %s", sideLabel, err, dir),
				}, nil
			}

			keepProject := func() {
				_ = CopyDir(project, filepath.Join(dir, "project"))
				_ = CopyDir(h.Dir, filepath.Join(dir, "home"))
			}

			if len(sum.MCPProblems) > 0 {
				keepProject()
				sideLabel := "改后"
				if s.side == "before" {
					sideLabel = "改前"
				}
				msg := FormatInitMCPProblem(sideLabel, sum.MCPProblems, dir)
				fmt.Fprintf(out, " %s\n", msg)
				return &executeReplayOutcome{
					Code:    ExitBadArgs,
					RunDir:  runDir,
					Message: msg,
				}, nil
			}

			if sum.Escalation != nil {
				keepProject()
				what := "开了浏览器"
				if sum.Escalation.Kind == "agent" {
					what = "起了 agent"
				}
				fmt.Fprintf(out, " 中止：%s（%s）\n", what, sum.Escalation.Tool)
				caseFile := filepath.Join(t.CasesRoot, "cases", c.Name, "case.json")
				if err := writeJSONFile(caseFile, RelabelLarge(c, *sum.Escalation)); err != nil {
					return nil, err
				}
				aborted := map[string]any{"side": s.side, "kind": sum.Escalation.Kind, "tool": sum.Escalation.Tool}
				_ = writeJSONFile(filepath.Join(runDir, "aborted.json"), aborted)
				fmt.Fprintf(out, "大用例由编排者在 PR 开出后用 --run-large --pr <N> 跑：%s 原标成小，跑到一半发现不是；已把 %s 改标成大。\n", c.Name, caseFile)
				return &executeReplayOutcome{Code: ExitLarge, RunDir: runDir}, nil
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

			if why := noResultReasonForHarness(sum, harness); why != "" {
				sideLabel := "改后"
				if s.side == "before" {
					sideLabel = "改前"
				}
				fmt.Fprintf(out, " 没有产出 result（%s），见 %s\n", why, dir)
				return &executeReplayOutcome{
					Code:    ExitNoResult,
					RunDir:  runDir,
					Message: fmt.Sprintf("%s那一遍没有产出 result（%s），现场在 %s", sideLabel, why, dir),
				}, nil
			}

			if s.side == "before" {
				costs.Before = sum.Digest.Result.Cost
			} else {
				costs.After = sum.Digest.Result.Cost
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
			if (harness == HarnessAgy || harness == HarnessCodex) && sum.Digest.Result.Cost == nil {
				fmt.Fprintln(out, " 完成（不占 Claude 额度）")
			} else {
				fmt.Fprintf(out, " 完成，%s\n", formatUSD(sum.Digest.Result.Cost))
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
				sideLabel := "改后"
				if s.side == "before" {
					sideLabel = "改前"
				}
				fmt.Fprintf(out, " 体检读不了：%v\n", err)
				return &executeReplayOutcome{
					Code:    ExitNoResult,
					RunDir:  runDir,
					Message: fmt.Sprintf("%s那一遍的体检（dyna trace read）读不了：%v；现场在 %s", sideLabel, err, dir),
				}, nil
			}
			session, err := trace.ReadSessionWith(streamPath, trace.Deps{GitTop: gitTopBase}, scope)
			if err != nil {
				sideLabel := "改后"
				if s.side == "before" {
					sideLabel = "改前"
				}
				fmt.Fprintf(out, " 体检读不了：%v\n", err)
				return &executeReplayOutcome{
					Code:    ExitNoResult,
					RunDir:  runDir,
					Message: fmt.Sprintf("%s那一遍的体检（dyna trace read）读不了：%v；现场在 %s", sideLabel, err, dir),
				}, nil
			}
			if s.side == "before" {
				traces.Before = &session
			} else {
				traces.After = &session
				var alsoInjected []string
				if h.Rules != "" {
					alsoInjected = []string{RulesFile}
				}
				ex := ExercisedBy(traces.After, change, ExercisedOptions{
					Prompt:   BuildWorkerPrompt(c),
					Runtime:  sessionRuntimeName(env, d.cwd()),
					Injected: alsoInjected,
				})
				exercised = &ex
				fmt.Fprintf(out, "改动核对：%s\n", DescribeExercised(exercised))
			}
			return nil, nil
		}()
		if runErr != nil {
			return executeReplayOutcome{}, runErr
		}
		if resOutcome != nil {
			return *resOutcome, nil
		}
	}

	judgeDir := filepath.Join(runDir, "judge")
	if err := os.MkdirAll(judgeDir, 0o755); err != nil {
		return executeReplayOutcome{}, err
	}
	afterIs := pickAfterLetter(env)
	prodA, prodB := ProductsInOrder(products["before"], products["after"], afterIs)
	judgePrompt := BuildJudgePrompt(c, prodA, prodB)
	judgeText := ""

	for attempts := 0; judge != "" && attempts < 4; attempts++ {
		switch judge {
		case "codex":
			promptFile := filepath.Join(judgeDir, "prompt.md")
			_ = os.WriteFile(promptFile, []byte(judgePrompt), 0o644)
			outPath := filepath.Join(judgeDir, "codex.stdout.txt")
			fmt.Fprintf(out, "— 判定（%s）…", FormatJudgeLabel(judge, harness))
			text, err := agent.RunCodex(agent.CodexRunOptions{
				Bin:     judgeBin,
				Prompt:  judgePrompt,
				Cwd:     judgeDir,
				Env:     childEnv,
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
				return executeReplayOutcome{
					Code:    ExitNoResult,
					RunDir:  runDir,
					Message: fmt.Sprintf("判定会话没有产出 result（%s），现场在 %s", why, judgeDir),
				}, nil
			} else {
				judgeText = answer
				fmt.Fprintln(out, " 完成（不占 Claude 额度）")
			}
		case "claude":
			jStream := filepath.Join(judgeDir, "run.stream.jsonl")
			fmt.Fprint(out, "— 判定 …")
			j, err := d.runClaude(agent.ClaudeRunOptions{
				Bin:        judgeBin,
				Prompt:     judgePrompt,
				Cwd:        judgeDir,
				Env:        childEnv,
				Model:      opts.Model,
				StreamPath: jStream,
				Timeout:    timeout,
			})
			why := noResultReason(j)
			if err != nil {
				why = err.Error()
			}
			if why != "" {
				if fb, fbBin, _ := FallbackJudge(harness, "claude", env); fb != "" {
					fmt.Fprintf(out, " Claude 没给出判定（%s），评委退回 %s\n", why, FormatJudgeLabel(fb, harness))
					judge = fb
					judgeBin = fbBin
					continue
				}
				fmt.Fprintf(out, " 没有产出 result（%s），见 %s\n", why, judgeDir)
				return executeReplayOutcome{
					Code:    ExitNoResult,
					RunDir:  runDir,
					Message: fmt.Sprintf("判定会话没有产出 result（%s），现场在 %s", why, judgeDir),
				}, nil
			}
			costs.Judge = j.Digest.Result.Cost
			fmt.Fprintf(out, " 完成，%s\n", formatUSD(j.Digest.Result.Cost))
			judgeText = j.Digest.Result.Text
		case "agy":
			jStream := filepath.Join(judgeDir, "run.stream.jsonl")
			fmt.Fprintf(out, "— 判定（%s）…", FormatJudgeLabel(judge, harness))
			j, err := agent.RunAgy(agent.AgyRunOptions{
				Bin:        judgeBin,
				Prompt:     judgePrompt,
				Cwd:        judgeDir,
				Env:        childEnv,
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
				return executeReplayOutcome{
					Code:    ExitNoResult,
					RunDir:  runDir,
					Message: fmt.Sprintf("判定会话没有产出 result（%s），现场在 %s", why, judgeDir),
				}, nil
			}
			fmt.Fprintln(out, " 完成（不占 Claude 额度）")
			judgeText = j.Digest.Result.Text
		}
		break
	}
	_ = os.WriteFile(filepath.Join(judgeDir, "result.txt"), []byte(judgeText), 0o644)

	verdict := ParseVerdict(judgeText)
	verdicts := VerdictsBySide(verdict, afterIs)
	var judged JudgedAnswers
	if len(verdicts) == 2 {
		judged = JudgedAnswers{Before: verdicts[0].Answer, After: verdicts[1].Answer}
	}
	decision := ApplyExercised(DecideOutcome(judged.Before, judged.After, c.Guard, c.GoalFrom != ""), exercised)
	totalCost := 0.0
	if costs.Before != nil {
		totalCost += *costs.Before
	}
	if costs.After != nil {
		totalCost += *costs.After
	}
	if costs.Judge != nil {
		totalCost += *costs.Judge
	}

	result := ReplayResult{
		Case:          c.Name,
		RunID:         runID,
		Commit:        c.Commit,
		Harness:       harness,
		Question:      c.Question,
		Judge:         judge,
		AfterIs:       afterIs,
		Verdicts:      verdicts,
		Judged:        judged,
		Exercised:     exercised,
		Trace:         traces,
		Outcome:       decision.Outcome,
		Reason:        decision.Reason,
		JudgedOutcome: decision.JudgedOutcome,
		Guard:         c.Guard,
		Goal:          c.GoalFrom != "",
		Costs:         costs,
		Cost:          totalCost,
		Settled:       false,
	}
	if err := writeJSONFile(filepath.Join(runDir, "result.json"), result); err != nil {
		return executeReplayOutcome{}, err
	}
	code := d.reportReplay(result, runDir, c.Name, t.CasesRoot)
	if !opts.KeepWorkdirs {
		slimReplayRunDir(runDir, d.errOut())
	}
	return executeReplayOutcome{Code: code, Result: &result, RunDir: runDir}, nil
}

func codexFailureReason(err error) string {
	var exit *nexterr.Exit
	if errors.As(err, &exit) {
		if exit.Code == agent.ExitTimeout {
			return "超时"
		}
		return fmt.Sprintf("退出码 %d", exit.Code)
	}
	return "退出码 1"
}

func (d Deps) reportReplay(result ReplayResult, runDir, name, casesRoot string) int {
	out := d.out()
	label := outcomeLabels[result.Outcome]
	fmt.Fprintf(out, "\n%s: %s（%s）\n  %s\n", name, label, result.Outcome, result.Reason)
	if result.Harness != "" {
		fmt.Fprintf(out, "  被测：%s\n", HarnessLabel(result.Harness))
	}
	if result.Judge != "" {
		fmt.Fprintf(out, "  评委：%s\n", FormatJudgeLabel(result.Judge, result.Harness))
	}
	if result.Exercised != nil {
		fmt.Fprintf(out, "  改动核对：%s\n", DescribeExercised(result.Exercised))
	}
	for _, v := range result.Verdicts {
		side := "改后"
		if v.Side == "before" {
			side = "改前"
		}
		ans := "否"
		if v.Answer == "yes" {
			ans = "是"
		}
		fmt.Fprintf(out, "  %s：%s  出处：%s\n", side, ans, v.Cite)
	}
	if eff := EfficiencyLine(result.Trace, result.Judged); eff != "" {
		fmt.Fprintf(out, "  %s\n", eff)
	}
	formatSideCost := func(c *float64) string {
		if c == nil && (result.Harness == HarnessAgy || result.Harness == HarnessCodex) {
			return "不占 Claude 额度"
		}
		return formatUSD(c)
	}
	judgeCost := formatUSD(result.Costs.Judge)
	switch result.Judge {
	case "codex":
		judgeCost = "Codex，不占 Claude 额度"
	case "agy":
		judgeCost = "Antigravity，不占 Claude 额度"
	}
	fmt.Fprintf(out, "  实际花费：%s（改前 %s，改后 %s，判定 %s）\n",
		formatUSDVal(result.Cost), formatSideCost(result.Costs.Before), formatSideCost(result.Costs.After), judgeCost)
	fmt.Fprintf(out, "  产物：%s/{before,after}/artifact.md\n", runDir)
	fmt.Fprintf(out, "  不同意判定？在 %s 里记一行「- 推翻 %s 改前=是|否 ｜ 理由」，再跑 --settle %s --run %s\n",
		filepath.Join(casesRoot, "cases", name, "annotations.md"), result.RunID, name, runDir)

	switch result.Outcome {
	case "pass":
		return ExitPass
	case "inconclusive":
		return ExitInconclusive
	default:
		return ExitFail
	}
}

func (d Deps) runList(t resolvedTargets) error {
	cases, err := LoadCases(t.CasesRoot)
	if err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	}
	for _, c := range cases {
		fmt.Fprintf(d.out(), "%s  [%s]\n  %s\n  题：%s\n\n", c.Name, c.Size, c.Prompt, c.Question)
	}
	for _, p := range CheckCasesDir(t.CasesRoot) {
		fmt.Fprintf(d.out(), "格式问题 %s: %s: %s\n", p.Case, p.Field, p.Message)
	}
	return nil
}

func (d Deps) runSingleReplay(opts ReplayOptions, t resolvedTargets) error {
	cases, err := LoadCases(t.CasesRoot)
	if err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	}
	var found *Case
	names := make([]string, len(cases))
	for i := range cases {
		names[i] = cases[i].Name
		if cases[i].Name == opts.Case {
			found = &cases[i]
		}
	}
	if found == nil {
		list := "(none)"
		if len(names) > 0 {
			list = strings.Join(names, ", ")
		}
		return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("no case %q; cases: %s", opts.Case, list)}
	}
	problems := ValidateCase(*found)
	if len(problems) > 0 {
		var msgs []string
		for _, p := range problems {
			msgs = append(msgs, fmt.Sprintf("%s: %s: %s", found.Name, p.Field, p.Message))
		}
		return &nexterr.Exit{Code: ExitBadArgs, Msg: strings.Join(msgs, "\n")}
	}
	if found.Size == "large" {
		fmt.Fprintf(d.out(), "%s 标成大（%s），这里不跑。大用例由编排者在 PR 开出后用 --run-large --pr <N> 跑。\n", found.Name, found.SizeBasis)
		return &nexterr.Exit{Code: ExitLarge}
	}
	if msg := HomeProblem(*found, t.HomeRepo); msg != "" {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: msg}
	}
	mcpCfg, mcpProblem := d.preflightMCP([]Case{*found}, opts.MCPConfig)
	if mcpProblem != "" {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: mcpProblem}
	}
	repo := t.Repo
	if repo == "" {
		top, err := gitCmd(d.cwd(), "rev-parse", "--show-toplevel")
		if err != nil {
			return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
		}
		repo = strings.TrimSpace(string(top))
	}
	t.Repo = repo
	res, err := d.executeReplay(opts, t, *found, false, mcpCfg)
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return &nexterr.Exit{Code: res.Code, Msg: res.Message}
	}
	return nil
}

func (d Deps) runSettle(opts ReplayOptions, t resolvedTargets) error {
	if opts.Run == "" {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: "--settle 需要带 --run <dir>"}
	}
	file := filepath.Join(opts.Run, "result.json")
	b, err := os.ReadFile(file)
	if err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("no result.json in %s", opts.Run)}
	}
	var res ReplayResult
	if err := json.Unmarshal(b, &res); err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("result.json 不是合法 JSON：%v", err)}
	}
	notesPath := filepath.Join(t.CasesRoot, "cases", opts.Settle, "annotations.md")
	overrides := map[string]JudgedAnswers{}
	if nb, err := os.ReadFile(notesPath); err == nil {
		overrides = ParseOverrides(string(nb))
	}
	judged := SettleVerdicts(res.Judged, overrides, res.RunID)
	decision := ApplyExercised(DecideOutcome(judged.Before, judged.After, res.Guard, res.Goal), res.Exercised)
	res.Judged = judged
	res.Outcome = decision.Outcome
	res.Reason = decision.Reason
	res.JudgedOutcome = decision.JudgedOutcome
	if ov, ok := overrides[res.RunID]; ok {
		res.Settled = true
		ovBytes, _ := json.Marshal(ov)
		res.Overridden = ovBytes
	} else {
		res.Settled = false
		res.Overridden = json.RawMessage("null")
	}
	if err := writeJSONFile(file, res); err != nil {
		return err
	}
	code := d.reportReplay(res, opts.Run, opts.Settle, t.CasesRoot)
	if code != 0 {
		return &nexterr.Exit{Code: code}
	}
	return nil
}

func (d Deps) replayOneLarge(opts ReplayOptions, t resolvedTargets, name string, mcpCfg *EvalMCPConfig) (ReplayCaseRecord, *nexterr.Exit) {
	cases, err := LoadCases(t.CasesRoot)
	if err != nil {
		return ReplayCaseRecord{Case: name, Outcome: "bad-case", Reason: fmt.Sprintf("读不了用例：%v", err)}, nil
	}
	var c *Case
	for i := range cases {
		if cases[i].Name == name {
			c = &cases[i]
			break
		}
	}
	if c == nil {
		return ReplayCaseRecord{Case: name, Outcome: "bad-case", Reason: fmt.Sprintf("%s/cases/ 下没有用例 %s", t.CasesRoot, name)}, nil
	}
	if problems := ValidateCase(*c); len(problems) > 0 {
		parts := make([]string, len(problems))
		for i, p := range problems {
			parts[i] = fmt.Sprintf("%s: %s", p.Field, p.Message)
		}
		return ReplayCaseRecord{Case: name, Outcome: "bad-case", Reason: "用例格式不对：" + strings.Join(parts, "；")}, nil
	}
	res, err := d.executeReplay(opts, t, *c, true, mcpCfg)
	if err != nil {
		var exit *nexterr.Exit
		if errors.As(err, &exit) && exit.Code == ExitBadArgs {
			return ReplayCaseRecord{}, exit
		}
		return ReplayCaseRecord{Case: name, Outcome: "no-result", Reason: fmt.Sprintf("跑的时候出错：%v", err)}, nil
	}
	if res.Code == ExitBadArgs {
		return ReplayCaseRecord{}, &nexterr.Exit{Code: ExitBadArgs, Msg: res.Message}
	}
	if res.Result != nil {
		cost := res.Result.Cost
		return ReplayCaseRecord{
			Case:      name,
			Harness:   res.Result.Harness,
			Outcome:   res.Result.Outcome,
			Reason:    res.Result.Reason,
			Judge:     res.Result.Judge,
			Exercised: res.Result.Exercised,
			Verdicts:  res.Result.Verdicts,
			Judged:    res.Result.Judged,
			Trace:     res.Result.Trace,
			Cost:      &cost,
			RunDir:    res.RunDir,
		}, nil
	}
	msg := res.Message
	if msg == "" {
		msg = "没有产出结果"
	}
	return ReplayCaseRecord{Case: name, Harness: opts.Harness, Outcome: "no-result", Reason: msg, RunDir: res.RunDir}, nil
}

func writeReplayEntry(worktree string, pr int, ranAt time.Time, results []ReplayCaseRecord) (int, error) {
	loopFile := ReviewLoopPath(worktree, pr)
	existing := ""
	if b, err := os.ReadFile(loopFile); err == nil {
		existing = string(b)
	}
	text, round := AppendReplayResults(existing, pr, ranAt, results)
	if err := os.MkdirAll(filepath.Dir(loopFile), 0o755); err != nil {
		return 0, err
	}
	if err := os.WriteFile(loopFile, []byte(text), 0o644); err != nil {
		return 0, err
	}
	return round, nil
}

func (d Deps) runLarge(opts ReplayOptions, t resolvedTargets) error {
	bad := func(msg string) error {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: msg}
	}
	if opts.PR < 1 {
		return bad("--run-large 必带 --pr <PR 号>：结果要写进这个 PR 的 review loop 文件，没有 PR 号写不进去")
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
		return bad("--run-large 要用 --case <名字> 或 --cases a,b 说明跑哪些用例")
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

	worktree := opts.Worktree
	if worktree == "" {
		worktree = opts.Repo
	}
	if worktree == "" {
		worktree = repo
	}
	est := EstimateCostUsd(len(names))
	fmt.Fprintf(d.out(), "--run-large：%d 个用例（%s），大的也跑，起 agent、开浏览器都不中止。每个用例改前、改后、判定各一个会话，每个会话超时 %s 分钟，一个用例最长约 3×%s 分钟；预计花费约 %s–%s（起 agent 的会比这高；评委走 Codex 时判定不占 Claude 额度，估计仍按这个算）。\n",
		len(names), strings.Join(names, "、"), fmtFloat(opts.TimeoutMin), fmtFloat(opts.TimeoutMin), formatUSDVal(est.Low), formatUSDVal(est.High))

	runOpts := opts
	if runOpts.Base == "" {
		runOpts.Base = "main"
	}
	t.Repo = repo
	results := make([]ReplayCaseRecord, 0, len(found))
	for _, c := range found {
		rec, abortErr := d.replayOneLarge(runOpts, t, c.Name, mcpCfg)
		if abortErr != nil {
			return abortErr
		}
		results = append(results, rec)
	}

	loopFile := ReviewLoopPath(worktree, opts.PR)
	round, err := writeReplayEntry(worktree, opts.PR, d.now(), results)
	if err != nil {
		return &nexterr.Exit{Code: ExitFail, Msg: fmt.Sprintf("结果没能写进 %s：%v", loopFile, err)}
	}
	fmt.Fprintf(d.out(), "\n结果写进 %s（规则回放第 %d 次）\n", loopFile, round)
	s := SummarizeResults(results)
	fmt.Fprintf(d.out(), "%d/%d 个用例过，花费 %s\n", s.Passed, s.Total, formatUSDVal(s.Cost))
	if s.AllPassed {
		return nil
	}
	for _, r := range results {
		if r.Outcome == "no-result" {
			return &nexterr.Exit{Code: ExitNoResult}
		}
	}
	for _, r := range results {
		if r.Outcome == "inconclusive" {
			return &nexterr.Exit{Code: ExitInconclusive}
		}
	}
	return &nexterr.Exit{Code: ExitFail}
}

func (d Deps) runReplay(opts ReplayOptions) error {
	harness, err := NormalizeHarness(opts.Harness)
	if err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	}
	opts.Harness = harness
	if !opts.TimeoutMinExplicit {
		if opts.RunLarge {
			opts.TimeoutMin = RunLargeTimeoutMin
		} else {
			opts.TimeoutMin = DefaultTimeoutMin
		}
	} else if math.IsNaN(opts.TimeoutMin) || math.IsInf(opts.TimeoutMin, 0) || opts.TimeoutMin <= 0 {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: fmt.Sprintf("--timeout-min 必须大于 0（现在是 %v）", opts.TimeoutMin)}
	}
	keepDays, err := resolveKeepDays(opts.KeepDays, opts.KeepDaysExplicit)
	if err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	}
	opts.KeepDays = keepDays
	opts.KeepDaysExplicit = true
	if opts.Out == "" {
		opts.Out = DefaultReplayOut
	}
	if opts.RunLarge && (opts.Settle != "" || opts.List) {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: "--run-large 不跟 --list、--settle 一起用"}
	}
	needPlugin := opts.Case != "" || opts.RunLarge
	t, err := d.resolveTargets(opts, needPlugin, true)
	if err != nil {
		return &nexterr.Exit{Code: ExitBadArgs, Msg: err.Error()}
	}
	if opts.List {
		return d.runList(t)
	}
	if opts.RunLarge {
		return d.runLarge(opts, t)
	}
	if opts.Settle != "" {
		return d.runSettle(opts, t)
	}
	if opts.Case != "" {
		return d.runSingleReplay(opts, t)
	}
	return &nexterr.Exit{Code: ExitBadArgs, Msg: "usage: dyna eval replay --list | --case <name> | --settle <name> --run <dir> | --run-large --pr <N> (--case <name> | --cases a,b)"}
}

func timeoutMinDuration(minutes float64) time.Duration {
	d := time.Duration(math.Round(minutes * float64(time.Minute)))
	if minutes > 0 && d <= 0 {
		return time.Nanosecond
	}
	return d
}
