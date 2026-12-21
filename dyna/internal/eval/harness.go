package eval

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

const (
	// HarnessClaude runs under-test sessions with Claude Code (`claude -p`).
	HarnessClaude = "claude"
	// HarnessAgy runs under-test sessions with Antigravity (`agy -p`).
	HarnessAgy = "agy"

	// Claude429AgyHint is appended to Claude 429 usage-limit errors to point users to --harness agy.
	Claude429AgyHint = "可加 `--harness agy` 改用 Antigravity 重跑"
)

// NormalizeHarness normalizes --harness into "claude" or "agy" (accepting "antigravity" as an alias for "agy").
// Empty input defaults to "claude". Any other value returns an error.
func NormalizeHarness(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", HarnessClaude:
		return HarnessClaude, nil
	case HarnessAgy, "antigravity":
		return HarnessAgy, nil
	default:
		return "", fmt.Errorf("--harness 只能是 claude 或 agy（别名 antigravity），收到 %q", raw)
	}
}

// HarnessLabel returns a human-readable label for a normalized harness name.
func HarnessLabel(harness string) string {
	switch harness {
	case HarnessAgy:
		return "Antigravity（agy）"
	case HarnessClaude:
		return "Claude（claude）"
	default:
		return harness
	}
}

// FormatJudgeLabel formats the judge name for terminal and review-loop output, marking same-family agy judges.
func FormatJudgeLabel(judge, harness string) string {
	switch judge {
	case "codex":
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

// LocateCodex finds the codex binary to judge with, respecting RETRO_CODEX_BIN, RETRO_CLAUDE_BIN, and RETRO_AGY_BIN.
func LocateCodex(env []string) string {
	if override, ok := envLookup(env, "RETRO_CODEX_BIN"); ok {
		if override != "" && fileExists(override) {
			return override
		}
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

// LocateClaudeJudge finds the claude binary for cross-family judging when Codex is unavailable.
// When RETRO_AGY_BIN is set without RETRO_CLAUDE_BIN, it returns "" so fake-agy tests do not invoke real Claude.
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
	return onPathInEnv(env, "claude")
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

// ChooseInitialJudge selects the starting judge for a run under harness:
// Codex first (cross-family); if unavailable and harness is agy, prefers Claude (cross-family) then agy (same-family).
func ChooseInitialJudge(harness string, env []string) (judge, bin string, sameFamily bool) {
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

// HarnessRunOptions configures a single under-test session run across claude or agy.
type HarnessRunOptions struct {
	Harness            string
	Prompt             string
	Cwd                string
	Env                []string
	PluginDirs         []string // used by claude only; agy loads from .agents/plugins/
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

// RunHarnessSession dispatches an under-test session to agent.RunClaude or agent.RunAgy.
func RunHarnessSession(o HarnessRunOptions) (agent.ClaudeSummary, error) {
	return (Deps{}).runHarnessSession(o)
}

func (d Deps) runHarnessSession(o HarnessRunOptions) (agent.ClaudeSummary, error) {
	if o.Harness == HarnessAgy {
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
	}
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
