package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/env"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

// Dispatch modes returned by ResolveTier.
const (
	DispatchNative = "native"
	DispatchSpawn  = "spawn"
)

// TierOverrides holds optional single-call command-line overrides applied on top of a tier's configured triple.
type TierOverrides struct {
	Provider string
	Model    string
	Effort   string
}

// TierResolution is the effective configuration and subagent dispatch decision for a model tier.
type TierResolution struct {
	Tier         string `json:"tier"`
	Key          string `json:"key"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Effort       string `json:"effort"`
	Source       string `json:"source"`
	SelfProvider string `json:"selfProvider,omitempty"`
	Dispatch     string `json:"dispatch"`
	NativeModel  string `json:"nativeModel,omitempty"`
}

type agyNativeEntry struct {
	display string
	effort  string
}

// Antigravity's native invoke_subagent tool only accepts its fixed display-name enum and does not expose
// an effort parameter or the claude-* slugs returned by `agy models`.
var agySlugToNative = map[string]agyNativeEntry{
	"gemini-4-neon-high":           {display: "Gemini Neon (High)", effort: "high"},
	"gemini-4-neon-xhigh":          {display: "Gemini Neon (XHigh)", effort: "xhigh"},
	"gemini-4-neon-medium":         {display: "Gemini Neon (Medium)", effort: "medium"},
	"gemini-4-neon-low":            {display: "Gemini Neon (Low)", effort: "low"},
	"gemini-4-carbon-medium":       {display: "Gemini Carbon (Medium)", effort: "medium"},
	"gemini-4-carbon-high":         {display: "Gemini Carbon (High)", effort: "high"},
	"gemini-4-carbon-low":          {display: "Gemini Carbon (Low)", effort: "low"},
	"gemini-helium-high":           {display: "Gemini Helium (High)", effort: "high"},
	"gemini-helium-xhigh":          {display: "Gemini Helium (XHigh)", effort: "xhigh"},
	"gemini-helium-medium":         {display: "Gemini Helium (Medium)", effort: "medium"},
	"gemini-helium-low":            {display: "Gemini Helium (Low)", effort: "low"},
	"gemini-4-hydrogen-high":       {display: "Gemini Hydrogen (High)", effort: "high"},
	"gemini-4-hydrogen-xhigh":      {display: "Gemini Hydrogen (XHigh)", effort: "xhigh"},
	"gemini-4-hydrogen-medium":     {display: "Gemini Hydrogen (Medium)", effort: "medium"},
	"gemini-4-hydrogen-low":        {display: "Gemini Hydrogen (Low)", effort: "low"},
	"gemini-pro-orchestrator-neon": {display: "Orchestrator (Neon)"},
	"gemini-pro-orchestrator":      {display: "Orchestrator (Carbon)"},
}

var agyDisplayToNative = func() map[string]agyNativeEntry {
	m := make(map[string]agyNativeEntry, len(agySlugToNative))
	for _, entry := range agySlugToNative {
		m[entry.display] = entry
	}
	return m
}()

func validateOverrides(o TierOverrides) (TierOverrides, error) {
	var out TierOverrides
	if strings.TrimSpace(o.Provider) != "" {
		norm, err := normalizeProvider(o.Provider)
		if err != nil {
			return TierOverrides{}, fmt.Errorf("--provider：%w", err)
		}
		out.Provider = norm
	}
	if o.Model != "" {
		if strings.IndexFunc(o.Model, unicode.IsSpace) >= 0 || strings.Contains(o.Model, ":") {
			return TierOverrides{}, fmt.Errorf("--model「%s」不能包含空白字符或冒号", o.Model)
		}
		out.Model = o.Model
	}
	if strings.TrimSpace(o.Effort) != "" {
		eff := strings.ToLower(strings.TrimSpace(o.Effort))
		valid := false
		for _, allowed := range env.ValidTierEfforts {
			if eff == allowed {
				valid = true
				break
			}
		}
		if !valid {
			return TierOverrides{}, fmt.Errorf("--effort「%s」不合法；允许的值：%s", o.Effort, strings.Join(env.ValidTierEfforts, ", "))
		}
		out.Effort = eff
	}
	return out, nil
}

// ResolveTier resolves tier (t1–t4) from dyna env, overlays any single-call overrides, and decides whether
// subagent dispatch can stay native in the current session or must go through `dyna agent spawn`.
func ResolveTier(tier string, overrides TierOverrides, e home.Env, lookup home.LookupEnvFunc) (TierResolution, error) {
	if e == nil {
		e = home.OSEnv
	}
	normOver, err := validateOverrides(overrides)
	if err != nil {
		return TierResolution{}, err
	}
	opts := env.ResolveOptions{
		HomeDir:   home.Dir(e),
		LookupEnv: env.LookupEnvFunc(home.ResolveLookupEnv(lookup, e)),
	}
	base, err := env.ResolveTier(tier, opts)
	if err != nil {
		return TierResolution{}, err
	}

	spec := base.Spec
	source := base.Source
	if normOver.Provider != "" {
		spec.Provider = normOver.Provider
		source = env.SourceFlag
	}
	if normOver.Model != "" {
		spec.Model = normOver.Model
		source = env.SourceFlag
	}
	if normOver.Effort != "" {
		spec.Effort = normOver.Effort
		source = env.SourceFlag
	}

	selfProvider := DetectSelfProvider(e)
	res := TierResolution{
		Tier:         base.Tier,
		Key:          base.Key,
		Provider:     spec.Provider,
		Model:        spec.Model,
		Effort:       spec.Effort,
		Source:       source,
		SelfProvider: selfProvider,
	}

	if spec.Provider == "" && spec.Model == "" {
		res.Dispatch = DispatchNative
		res.NativeModel = defaultNativeModel(base.Tier, selfProvider)
		return res, nil
	}

	effProvider := spec.Provider
	if effProvider == "" {
		effProvider = selfProvider
		res.Provider = effProvider
	}

	if effProvider != "" && effProvider == selfProvider {
		if nm, ok := nativeModelFor(effProvider, base.Tier, spec.Model, spec.Effort); ok {
			res.Dispatch = DispatchNative
			res.NativeModel = nm
			return res, nil
		}
	}

	res.Dispatch = DispatchSpawn
	return res, nil
}

func defaultNativeModel(tier, selfProvider string) string {
	if tier == "t1" {
		switch selfProvider {
		case "claude":
			return "haiku"
		case "antigravity":
			return "flash"
		}
	}
	return "inherit"
}

func nativeModelFor(provider, tier, model, effort string) (string, bool) {
	switch provider {
	case "claude":
		if effort != "" {
			return "", false
		}
		if model == "" {
			return defaultNativeModel(tier, "claude"), true
		}
		lower := strings.ToLower(model)
		switch lower {
		case "inherit", "haiku", "sonnet", "opus":
			return lower, true
		}
		if strings.HasPrefix(lower, "claude-") {
			return model, true
		}
		return "", false
	case "antigravity":
		if model == "" {
			if effort != "" {
				return "", false
			}
			return defaultNativeModel(tier, "antigravity"), true
		}
		lower := strings.ToLower(model)
		switch lower {
		case "inherit", "flash_lite", "flash", "pro":
			if effort != "" {
				return "", false
			}
			return lower, true
		}
		if entry, ok := agySlugToNative[lower]; ok {
			if effort != "" && effort != entry.effort {
				return "", false
			}
			return entry.display, true
		}
		if entry, ok := agyDisplayToNative[model]; ok {
			if effort != "" && effort != entry.effort {
				return "", false
			}
			return entry.display, true
		}
		return "", false
	case "codex":
		if model == "" {
			return defaultNativeModel(tier, "codex"), true
		}
		lower := strings.ToLower(model)
		if lower == "inherit" {
			return "inherit", true
		}
		if strings.HasPrefix(lower, "gpt-") ||
			strings.HasPrefix(lower, "o1") ||
			strings.HasPrefix(lower, "o3") ||
			strings.HasPrefix(lower, "o4") ||
			strings.HasPrefix(lower, "codex-") {
			return model, true
		}
		return "", false
	default:
		return "", false
	}
}

func tierResolveCommand(d Deps) *cobra.Command {
	c := leaf("resolve <t1|t2|t3|t4>",
		"解析指定档位（t1–t4）在当前会话下的生效 provider、model、effort 与派发通道（native 或 spawn）：按 命令行覆盖 > 环境变量 > env.json > 默认 合并，自动识别当前会话 provider 并映射同族原生模型名",
		"dyna agent tier resolve --help",
		cobra.ExactArgs(1),
		func(cmd *cobra.Command, args []string) error {
			providerFlag, _ := cmd.Flags().GetString("provider")
			modelFlag, _ := cmd.Flags().GetString("model")
			effortFlag, _ := cmd.Flags().GetString("effort")
			asJSON, _ := cmd.Flags().GetBool("json")

			res, err := ResolveTier(args[0], TierOverrides{
				Provider: providerFlag,
				Model:    modelFlag,
				Effort:   effortFlag,
			}, d.env(), d.LookupEnv)
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(d.out())
				enc.SetEscapeHTML(false)
				enc.SetIndent("", "  ")
				return enc.Encode(res)
			}
			fmt.Fprintf(d.out(), "tier: %s\n", res.Tier)
			if res.Provider != "" {
				fmt.Fprintf(d.out(), "provider: %s\n", res.Provider)
			}
			if res.Model != "" {
				fmt.Fprintf(d.out(), "model: %s\n", res.Model)
			}
			if res.Effort != "" {
				fmt.Fprintf(d.out(), "effort: %s\n", res.Effort)
			}
			fmt.Fprintf(d.out(), "source: %s\n", res.Source)
			fmt.Fprintf(d.out(), "dispatch: %s\n", res.Dispatch)
			if res.NativeModel != "" {
				fmt.Fprintf(d.out(), "nativeModel: %s\n", res.NativeModel)
			}
			return nil
		})
	f := c.Flags()
	f.String("provider", "", "单次覆盖 provider（claude / codex / antigravity，别名 agy）")
	f.String("model", "", "单次覆盖模型 ID")
	f.String("effort", "", "单次覆盖思考强度（none / low / medium / high / xhigh / max）")
	f.Bool("json", false, "以 JSON 输出解析结果")
	return c
}
