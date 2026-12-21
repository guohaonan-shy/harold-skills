package eval

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

const (
	// HarnessClaude runs under-test sessions with Claude Code (`claude -p`).
	HarnessClaude = "claude"
	// HarnessAgy runs under-test sessions with Antigravity (`agy -p`).
	HarnessAgy = "agy"
	// HarnessCodex runs under-test sessions with Codex (`codex exec --json`).
	HarnessCodex = "codex"

	// Claude429AgyHint is appended to Claude 429 usage-limit errors to point users to --harness agy.
	Claude429AgyHint = "可加 `--harness agy` 改用 Antigravity 重跑"

	codexEvalMarketplaceName = "eval-local"
)

// NormalizeHarness normalizes --harness into "claude", "agy" (accepting "antigravity" as an alias), or "codex".
// Empty input defaults to "claude". Any other value returns an error.
func NormalizeHarness(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", HarnessClaude:
		return HarnessClaude, nil
	case HarnessAgy, "antigravity":
		return HarnessAgy, nil
	case HarnessCodex:
		return HarnessCodex, nil
	default:
		return "", fmt.Errorf("--harness 只能是 claude、agy（别名 antigravity）或 codex，收到 %q", raw)
	}
}

// HarnessLabel returns a human-readable label for a normalized harness name.
func HarnessLabel(harness string) string {
	switch harness {
	case HarnessAgy:
		return "Antigravity（agy）"
	case HarnessCodex:
		return "Codex（codex）"
	case HarnessClaude:
		return "Claude（claude）"
	default:
		return harness
	}
}

// FormatJudgeLabel formats the judge name for terminal and review-loop output, marking same-family judges.
func FormatJudgeLabel(judge, harness string) string {
	switch judge {
	case "codex":
		if harness == HarnessCodex {
			return "Codex（同家族）"
		}
		return "Codex"
	case "claude":
		return "Claude"
	case "agy":
		if harness == HarnessAgy {
			return "Antigravity（同家族）"
		}
		return "Antigravity"
	default:
		return judge
	}
}

func formatInitialJudgeLine(harness, judge, judgeBin string) string {
	switch judge {
	case "codex":
		if harness == HarnessCodex {
			return fmt.Sprintf("没找到 Claude 或 Antigravity，评委用 %s（%s）", FormatJudgeLabel(judge, harness), judgeBin)
		}
		return fmt.Sprintf("评委：Codex（%s）", judgeBin)
	case "claude":
		if harness == HarnessCodex {
			return fmt.Sprintf("评委：Claude（%s）", judgeBin)
		}
		return "没找到 Codex，评委用 Claude"
	case "agy":
		if harness == HarnessCodex {
			return fmt.Sprintf("没找到 Claude，评委用 %s", FormatJudgeLabel(judge, harness))
		}
		return fmt.Sprintf("没找到 Codex 或 Claude，评委用 %s", FormatJudgeLabel(judge, harness))
	default:
		return fmt.Sprintf("评委：%s", FormatJudgeLabel(judge, harness))
	}
}

// LocateCodex finds the codex binary to judge with, respecting RETRO_CODEX_BIN and test stand-in isolation.
func LocateCodex(env []string) string {
	if override, ok := envLookup(env, "RETRO_CODEX_BIN"); ok {
		if override != "" && fileExists(override) {
			return override
		}
		return ""
	}
	if codexUnderTest, _ := envLookup(env, "RETRO_CODEX_UNDER_TEST_BIN"); codexUnderTest != "" {
		return ""
	}
	if claudeOverride, _ := envLookup(env, "RETRO_CLAUDE_BIN"); claudeOverride != "" {
		return ""
	}
	if agyOverride, _ := envLookup(env, "RETRO_AGY_BIN"); agyOverride != "" {
		return ""
	}
	return onPathInEnv(env, "codex")
}

// LocateClaudeJudge finds the claude binary for cross-family judging when needed.
// When an under-test stand-in (RETRO_AGY_BIN or RETRO_CODEX_UNDER_TEST_BIN) is set without RETRO_CLAUDE_BIN,
// it returns "" so fake-harness tests do not invoke real Claude.
func LocateClaudeJudge(env []string) string {
	if override, ok := envLookup(env, "RETRO_CLAUDE_BIN"); ok {
		if override != "" && fileExists(override) {
			return override
		}
		return ""
	}
	if agyOverride, _ := envLookup(env, "RETRO_AGY_BIN"); agyOverride != "" {
		return ""
	}
	if codexUnderTest, _ := envLookup(env, "RETRO_CODEX_UNDER_TEST_BIN"); codexUnderTest != "" {
		return ""
	}
	return onPathInEnv(env, "claude")
}

// LocateAgyJudge finds the agy binary for cross-family judging when needed.
// When another harness stand-in is set without RETRO_AGY_BIN, it returns "" so tests do not invoke real agy.
func LocateAgyJudge(env []string) string {
	if override, ok := envLookup(env, "RETRO_AGY_BIN"); ok {
		if override != "" && fileExists(override) {
			return override
		}
		return ""
	}
	if claudeOverride, _ := envLookup(env, "RETRO_CLAUDE_BIN"); claudeOverride != "" {
		return ""
	}
	if codexUnderTest, _ := envLookup(env, "RETRO_CODEX_UNDER_TEST_BIN"); codexUnderTest != "" {
		return ""
	}
	if codexOverride, _ := envLookup(env, "RETRO_CODEX_BIN"); codexOverride != "" {
		return ""
	}
	return onPathInEnv(env, "agy")
}

func claudeBinFromEnv(env []string) string {
	if v, _ := envLookup(env, "RETRO_CLAUDE_BIN"); v != "" {
		return v
	}
	return "claude"
}

func agyBinFromEnv(env []string) string {
	if v, _ := envLookup(env, "RETRO_AGY_BIN"); v != "" {
		return v
	}
	return "agy"
}

func codexUnderTestBinFromEnv(env []string) string {
	if v, _ := envLookup(env, "RETRO_CODEX_UNDER_TEST_BIN"); v != "" {
		return v
	}
	if v, _ := envLookup(env, "RETRO_CODEX_BIN"); v != "" {
		return v
	}
	return "codex"
}

func codexJudgeFallbackBin(env []string) string {
	if v := LocateCodex(env); v != "" {
		return v
	}
	return codexUnderTestBinFromEnv(env)
}

// ChooseInitialJudge selects the starting judge for a run under harness:
// for codex, prefers Claude (cross-family) then agy (cross-family) then codex (same-family);
// for claude/agy, prefers Codex (cross-family), then cross-family Claude for agy, then same-family.
func ChooseInitialJudge(harness string, env []string) (judge, bin string, sameFamily bool) {
	if harness == HarnessCodex {
		if cb := LocateClaudeJudge(env); cb != "" {
			return "claude", cb, false
		}
		if ab := LocateAgyJudge(env); ab != "" {
			return "agy", ab, false
		}
		return "codex", codexJudgeFallbackBin(env), true
	}
	if codex := LocateCodex(env); codex != "" {
		return "codex", codex, false
	}
	if harness == HarnessAgy {
		if cb := LocateClaudeJudge(env); cb != "" {
			return "claude", cb, false
		}
		return "agy", agyBinFromEnv(env), true
	}
	return "claude", claudeBinFromEnv(env), true
}

// FallbackJudge selects the next judge after failedJudge did not produce a usable verdict.
func FallbackJudge(harness, failedJudge string, env []string) (judge, bin string, sameFamily bool) {
	if harness == HarnessCodex {
		switch failedJudge {
		case "claude":
			if ab := LocateAgyJudge(env); ab != "" {
				return "agy", ab, false
			}
			return "codex", codexJudgeFallbackBin(env), true
		case "agy":
			return "codex", codexJudgeFallbackBin(env), true
		}
		return "", "", false
	}
	switch failedJudge {
	case "codex":
		if harness == HarnessAgy {
			if cb := LocateClaudeJudge(env); cb != "" {
				return "claude", cb, false
			}
			return "agy", agyBinFromEnv(env), true
		}
		return "claude", claudeBinFromEnv(env), true
	case "claude":
		if harness == HarnessAgy {
			return "agy", agyBinFromEnv(env), true
		}
	}
	return "", "", false
}

func noResultReason(sum agent.ClaudeSummary) string {
	return noResultReasonForHarness(sum, "")
}

func noResultReasonForHarness(sum agent.ClaudeSummary, harness string) string {
	r := sum.Digest.Result
	switch {
	case r.HitUsageLimit():
		base := fmt.Sprintf("撞了用量上限（%s）", strings.TrimSpace(r.Text))
		if harness == HarnessClaude {
			return base + "；" + Claude429AgyHint
		}
		return base
	case r != nil:
		return ""
	case sum.TimedOut:
		return "超时"
	}
	return fmt.Sprintf("退出码 %d", sum.ExitCode)
}

// StageAgyPlugin copies srcPlugin into `<project>/.agents/plugins/<pluginName>/` (removing any stale copy first
// and excluding top-level `evals/`). Returns the destination path and its slash-separated relative path.
func StageAgyPlugin(project, srcPlugin, afterPlugin string) (dest, relDir string, err error) {
	name := pluginNameOf(afterPlugin, "")
	if !IsPlainName(name) {
		name = "plugin"
	}
	relDir = filepath.ToSlash(filepath.Join(".agents", "plugins", name))
	dest = filepath.Join(project, ".agents", "plugins", name)
	if err := os.RemoveAll(dest); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", "", err
	}
	if err := copyDirSkipping(srcPlugin, dest, filepath.Join(srcPlugin, "evals")); err != nil {
		return "", "", err
	}
	return dest, relDir, nil
}

// AgyRulesOptions configures SeedAgyRules.
type AgyRulesOptions struct {
	PluginDir string
	HomeDir   string
	Rules     string
	DynaBin   string
	Env       []string
}

// SeedAgyRules writes runtime injection (capabilities + reference), home project map, and fixed home rules into
// `<project>/.agents/rules/*.md` with `trigger: always_on`, commits them if tracked, and returns HEAD SHA.
func SeedAgyRules(project string, opts AgyRulesOptions) (string, error) {
	baseEnv := opts.Env
	if baseEnv == nil {
		baseEnv = os.Environ()
	}
	runEnv := append([]string(nil), baseEnv...)
	if opts.HomeDir != "" {
		runEnv = setEnvVar(runEnv, HomeEnv, opts.HomeDir)
	}
	if opts.PluginDir != "" {
		runEnv = setEnvVar(runEnv, "IDEA_LOOP_PLUGIN_ROOT", opts.PluginDir)
	}

	rtCap := runAgyContextText(project, opts.DynaBin, runEnv, []string{"runtime", "inject", "runtime"}, func() string {
		s, err := rt.Inject("runtime", envFuncOf(runEnv), project)
		if err != nil {
			return ""
		}
		return s
	})
	rtRef := runAgyContextText(project, opts.DynaBin, runEnv, []string{"runtime", "inject", "reference"}, func() string {
		s, err := rt.Inject("reference", envFuncOf(runEnv), project)
		if err != nil {
			return ""
		}
		return s
	})
	homeMap := runAgyContextText(project, opts.DynaBin, runEnv, []string{"home", "map"}, func() string {
		return home.ProjectMap(project, envFuncOf(runEnv))
	})

	files := []struct {
		name string
		body string
	}{
		{"runtime-capabilities.md", rtCap},
		{"runtime-reference.md", rtRef},
		{"home-map.md", homeMap},
		{"home-rules.md", opts.Rules},
	}

	rulesDir := filepath.Join(project, ".agents", "rules")
	wrote := false
	for _, f := range files {
		body := strings.TrimSpace(f.body)
		if body == "" {
			continue
		}
		if err := os.MkdirAll(rulesDir, 0o755); err != nil {
			return "", err
		}
		content := "---\ntrigger: always_on\n---\n\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(rulesDir, f.name), []byte(content), 0o644); err != nil {
			return "", err
		}
		wrote = true
	}

	if wrote {
		if _, err := gitCmd(project, "add", "-A"); err != nil {
			return "", err
		}
		status, err := gitCmd(project, "status", "--porcelain")
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(string(status)) != "" {
			if _, err := gitCmd(project, "commit", "-q", "-m", "agy workspace rules"); err != nil {
				return "", err
			}
		}
	}
	out, err := gitCmd(project, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func runAgyContextText(project, dynaBin string, env []string, args []string, fallback func() string) string {
	if dynaBin != "" {
		cmd := exec.Command(dynaBin, args...)
		cmd.Dir = project
		cmd.Env = env
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		if err := cmd.Run(); err == nil {
			return stdout.String()
		}
		return ""
	}
	return fallback()
}

var leadingSlashSkillRe = regexp.MustCompile(`^(\s*)/([a-zA-Z0-9][a-zA-Z0-9_-]*:[a-zA-Z0-9][a-zA-Z0-9_-]*)(?:([ \t\r\n]+)([\s\S]*))?$`)

// AdaptPromptForHarness rewrites a leading `/<plugin>:<skill>` command into an explicit Codex skill
// invocation when harness is HarnessCodex, preserving trailing arguments and body verbatim.
// Non-leading slash mentions and prompts under claude/agy are returned unchanged.
func AdaptPromptForHarness(prompt, harness string) string {
	if harness != HarnessCodex {
		return prompt
	}
	m := leadingSlashSkillRe.FindStringSubmatch(prompt)
	if m == nil {
		return prompt
	}
	skillRef := m[2]
	rest := m[4]
	if strings.TrimSpace(rest) == "" {
		return fmt.Sprintf("请先读取并遵循 skill「%s」（先找到并读完它的 SKILL.md 再按其中的流程执行）。", skillRef)
	}
	return fmt.Sprintf("请先读取并遵循 skill「%s」（先找到并读完它的 SKILL.md 再按其中的流程执行），然后处理以下请求：\n\n%s", skillRef, rest)
}

// BuildWorkerPromptForHarness builds the under-test session prompt for a case under harness.
func BuildWorkerPromptForHarness(c Case, harness string) string {
	return AdaptPromptForHarness(BuildWorkerPrompt(c), harness)
}

// CodexHomeOptions configures StageCodexHome for an isolated Codex under-test run.
type CodexHomeOptions struct {
	TmpBase     string
	SrcPlugin   string
	AfterPlugin string
	Rules       string
	HostEnv     []string
	ExecEnv     []string
}

// StagedCodexHome holds the isolated CODEX_HOME and installed plugin cache directory for one run.
type StagedCodexHome struct {
	CodexHome      string
	PluginCache    string
	MarketplaceDir string
	Remove         func()
}

func isCodexFakeMode(env []string) bool {
	if v, _ := envLookup(env, "RETRO_CODEX_UNDER_TEST_BIN"); strings.TrimSpace(v) != "" {
		return true
	}
	if v, _ := envLookup(env, "RETRO_CODEX_BIN"); strings.TrimSpace(v) != "" {
		return true
	}
	return false
}

// StageCodexHome prepares an isolated temporary CODEX_HOME containing only the host auth.json
// (required unless a test stand-in binary is configured), writes fixed home rules into
// CODEX_HOME/AGENTS.md, assembles a temporary local marketplace with top-level evals/ excluded,
// and installs the plugin into that CODEX_HOME via `codex plugin marketplace add` and `codex plugin add`.
func StageCodexHome(o CodexHomeOptions) (*StagedCodexHome, error) {
	codexHome, err := WorkDirFor(o.TmpBase, "codex-home")
	if err != nil {
		return nil, err
	}
	mktDir, err := WorkDirFor(o.TmpBase, "codex-mkt")
	if err != nil {
		RemoveWorkDir(codexHome)
		return nil, err
	}
	cleanup := func() {
		RemoveWorkDir(codexHome)
		RemoveWorkDir(mktDir)
	}

	hostEnv := o.HostEnv
	if hostEnv == nil {
		hostEnv = os.Environ()
	}
	execEnv := o.ExecEnv
	if execEnv == nil {
		execEnv = hostEnv
	}

	isFake := isCodexFakeMode(hostEnv) || isCodexFakeMode(execEnv)
	hostCodexHome := ""
	if v, ok := envLookup(hostEnv, "CODEX_HOME"); ok && strings.TrimSpace(v) != "" {
		hostCodexHome = strings.TrimSpace(v)
	} else if uh := home.UserHome(envFuncOf(hostEnv)); uh != "" {
		hostCodexHome = filepath.Join(uh, ".codex")
	}
	authSrc := filepath.Join(hostCodexHome, "auth.json")
	if hostCodexHome != "" && fileExists(authSrc) {
		if err := copyFile(authSrc, filepath.Join(codexHome, "auth.json"), 0o600); err != nil {
			cleanup()
			return nil, fmt.Errorf("复制 Codex 认证文件失败：%w", err)
		}
	} else if !isFake {
		cleanup()
		return nil, &nexterr.Exit{
			Code: ExitBadArgs,
			Msg:  fmt.Sprintf("没找到 Codex 认证文件 %s；请先运行 `codex login` 登录后再跑 --harness codex", authSrc),
		}
	}

	if rules := strings.TrimSpace(o.Rules); rules != "" {
		if err := os.WriteFile(filepath.Join(codexHome, "AGENTS.md"), []byte(rules+"\n"), 0o644); err != nil {
			cleanup()
			return nil, fmt.Errorf("写入隔离 CODEX_HOME/AGENTS.md 失败：%w", err)
		}
	}

	pluginName := pluginNameOf(o.AfterPlugin, "")
	if !IsPlainName(pluginName) {
		pluginName = "plugin"
	}
	pluginDst := filepath.Join(mktDir, pluginName)
	if err := os.MkdirAll(pluginDst, 0o755); err != nil {
		cleanup()
		return nil, err
	}
	if err := copyDirSkipping(o.SrcPlugin, pluginDst, filepath.Join(o.SrcPlugin, "evals")); err != nil {
		cleanup()
		return nil, err
	}
	codexManifest := filepath.Join(pluginDst, ".codex-plugin", "plugin.json")
	claudeManifest := filepath.Join(pluginDst, ".claude-plugin", "plugin.json")
	if !fileExists(codexManifest) && fileExists(claudeManifest) {
		if err := os.MkdirAll(filepath.Dir(codexManifest), 0o755); err != nil {
			cleanup()
			return nil, err
		}
		if err := copyFile(claudeManifest, codexManifest, 0o644); err != nil {
			cleanup()
			return nil, err
		}
	}

	mktJSON := map[string]any{
		"name": codexEvalMarketplaceName,
		"interface": map[string]any{
			"displayName": "Eval Local",
		},
		"plugins": []map[string]any{
			{
				"name": pluginName,
				"source": map[string]any{
					"source": "local",
					"path":   "./" + pluginName,
				},
				"policy": map[string]any{
					"installation":   "AVAILABLE",
					"authentication": "ON_INSTALL",
				},
				"category": "Developer Tools",
			},
		},
	}
	mktManifest := filepath.Join(mktDir, ".agents", "plugins", "marketplace.json")
	if err := os.MkdirAll(filepath.Dir(mktManifest), 0o755); err != nil {
		cleanup()
		return nil, err
	}
	if err := writeJSONFile(mktManifest, mktJSON); err != nil {
		cleanup()
		return nil, err
	}

	codexBin := codexUnderTestBinFromEnv(execEnv)
	if codexBin == "codex" {
		codexBin = codexUnderTestBinFromEnv(hostEnv)
	}
	installEnv := setEnvVar(agent.SanitizeCodexChildEnv(execEnv), "CODEX_HOME", codexHome)

	if _, stderrText, err := runCodexPluginCmd(codexBin, installEnv, "plugin", "marketplace", "add", mktDir, "--json"); err != nil {
		cleanup()
		return nil, fmt.Errorf("注册临时 Codex 插件市场失败：%w%s", err, formatCmdStderrSuffix(stderrText))
	}
	addOut, stderrText, err := runCodexPluginCmd(codexBin, installEnv, "plugin", "add", pluginName+"@"+codexEvalMarketplaceName, "--json")
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("安装待测 Codex 插件失败：%w%s", err, formatCmdStderrSuffix(stderrText))
	}

	pluginCache := parseCodexInstalledPath(addOut)
	if pluginCache == "" || !fileExists(pluginCache) {
		pluginCache = resolveCodexPluginCacheDir(codexHome, codexEvalMarketplaceName, pluginName, pluginDst)
	}

	return &StagedCodexHome{
		CodexHome:      codexHome,
		PluginCache:    pluginCache,
		MarketplaceDir: mktDir,
		Remove:         cleanup,
	}, nil
}

func runCodexPluginCmd(bin string, env []string, args ...string) (stdout, stderr string, err error) {
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

func formatCmdStderrSuffix(stderr string) string {
	s := strings.TrimSpace(stderr)
	if s == "" {
		return ""
	}
	return "（" + s + "）"
}

func parseCodexInstalledPath(stdout string) string {
	type addResult struct {
		InstalledPath string `json:"installedPath"`
	}
	trimmed := strings.TrimSpace(stdout)
	if trimmed == "" {
		return ""
	}
	var direct addResult
	if json.Unmarshal([]byte(trimmed), &direct) == nil && strings.TrimSpace(direct.InstalledPath) != "" {
		return strings.TrimSpace(direct.InstalledPath)
	}
	for start := strings.IndexByte(trimmed, '{'); start >= 0; {
		sub := trimmed[start:]
		dec := json.NewDecoder(strings.NewReader(sub))
		var res addResult
		if err := dec.Decode(&res); err == nil && strings.TrimSpace(res.InstalledPath) != "" {
			return strings.TrimSpace(res.InstalledPath)
		}
		next := strings.IndexByte(trimmed[start+1:], '{')
		if next < 0 {
			break
		}
		start = start + 1 + next
	}
	return ""
}

func resolveCodexPluginCacheDir(codexHome, marketplace, pluginName, fallback string) string {
	base := filepath.Join(codexHome, "plugins", "cache", marketplace, pluginName)
	entries, err := os.ReadDir(base)
	if err == nil {
		var dirs []string
		for _, e := range entries {
			if e.IsDir() {
				dirs = append(dirs, filepath.Join(base, e.Name()))
			}
		}
		if len(dirs) == 1 {
			return dirs[0]
		}
		if fileExists(base) {
			return base
		}
	}
	return fallback
}

// HarnessRunOptions configures a single under-test session run across claude, agy, or codex.
type HarnessRunOptions struct {
	Harness            string
	Prompt             string
	Cwd                string
	Env                []string
	PluginDirs         []string // used by claude only; agy uses .agents/plugins/, codex uses CODEX_HOME
	MCPConfig          string   // used by claude only
	ExtraMCPConfigs    []string // used by claude only
	StrictMCPConfig    bool     // used by claude only
	RequiredMCP        []string // used by claude only
	SkipPermissions    bool
	Model              string
	MaxTurns           int // used by claude only
	StreamPath         string
	StopOnEscalation   bool
	Timeout            time.Duration
	DenyPaths          []string
	AllowPaths         []string
	ReadOnlyAllowPaths []string
	WarnWriter         io.Writer
}

// RunHarnessSession dispatches an under-test session to agent.RunClaude, agent.RunAgy, or agent.RunCodexSession.
func RunHarnessSession(o HarnessRunOptions) (agent.ClaudeSummary, error) {
	return (Deps{}).runHarnessSession(o)
}

func (d Deps) runHarnessSession(o HarnessRunOptions) (agent.ClaudeSummary, error) {
	switch o.Harness {
	case HarnessAgy:
		return agent.RunAgy(agent.AgyRunOptions{
			Bin:                agyBinFromEnv(o.Env),
			Prompt:             o.Prompt,
			Cwd:                o.Cwd,
			Env:                o.Env,
			SkipPermissions:    o.SkipPermissions,
			Model:              o.Model,
			StreamPath:         o.StreamPath,
			StopOnEscalation:   o.StopOnEscalation,
			Timeout:            o.Timeout,
			DenyPaths:          o.DenyPaths,
			AllowPaths:         o.AllowPaths,
			ReadOnlyAllowPaths: o.ReadOnlyAllowPaths,
			WarnWriter:         o.WarnWriter,
		})
	case HarnessCodex:
		codexEnv := agent.SanitizeCodexChildEnv(o.Env)
		return agent.RunCodexSession(agent.CodexSessionOptions{
			Bin:                codexUnderTestBinFromEnv(codexEnv),
			Prompt:             o.Prompt,
			Cwd:                o.Cwd,
			Env:                codexEnv,
			SkipPermissions:    o.SkipPermissions,
			Model:              o.Model,
			StreamPath:         o.StreamPath,
			StopOnEscalation:   o.StopOnEscalation,
			Timeout:            o.Timeout,
			DenyPaths:          o.DenyPaths,
			AllowPaths:         o.AllowPaths,
			ReadOnlyAllowPaths: o.ReadOnlyAllowPaths,
			WarnWriter:         o.WarnWriter,
		})
	default:
		return d.runClaude(agent.ClaudeRunOptions{
			Bin:                claudeBinFromEnv(o.Env),
			Prompt:             o.Prompt,
			Cwd:                o.Cwd,
			Env:                o.Env,
			PluginDirs:         o.PluginDirs,
			MCPConfig:          o.MCPConfig,
			ExtraMCPConfigs:    o.ExtraMCPConfigs,
			StrictMCPConfig:    o.StrictMCPConfig,
			RequiredMCP:        o.RequiredMCP,
			SkipPermissions:    o.SkipPermissions,
			Model:              o.Model,
			MaxTurns:           o.MaxTurns,
			StreamPath:         o.StreamPath,
			StopOnEscalation:   o.StopOnEscalation,
			Timeout:            o.Timeout,
			DenyPaths:          o.DenyPaths,
			AllowPaths:         o.AllowPaths,
			ReadOnlyAllowPaths: o.ReadOnlyAllowPaths,
			WarnWriter:         o.WarnWriter,
		})
	}
}
