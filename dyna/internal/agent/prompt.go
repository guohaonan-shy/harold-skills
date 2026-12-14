package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

// The fixed review prompts of pr-review are text that changes with the skill, so they stay in the plugin and are
// read from there (IDEA_LOOP_PLUGIN_ROOT); the command only fills them in.
const (
	templateDir   = "skills/engineering/pr-review/references"
	standardsPath = "skills/engineering/pr-review/references/review-standards.md"
	noUserRules   = "无"
)

// Axes are the prompt templates: one per review axis for the heavy tier, and `light`, the light tier's one
// process that reviews both axes (Spec first, then Standards) and takes the union of their references.
var Axes = []string{"spec", "standards", "light"}

var placeholder = regexp.MustCompile(`\{\{(\w+)\}\}`)

func userRulesPath(homeDir, userHome string) string {
	var candidates []string
	if homeDir != "" {
		candidates = append(candidates, filepath.Join(homeDir, "AGENTS.md"))
	}
	if userHome != "" {
		if homeDir == "" {
			candidates = append(candidates, filepath.Join(userHome, "home", "AGENTS.md"))
		}
		candidates = append(candidates,
			filepath.Join(userHome, ".claude", "CLAUDE.md"),
			filepath.Join(userHome, ".gemini", "GEMINI.md"),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return noUserRules
}

// ResolveUserRules finds the active user rules file: first <home>/AGENTS.md (via IDEA_LOOP_HOME or <HOME>/home),
// falling back to <HOME>/.claude/CLAUDE.md and <HOME>/.gemini/GEMINI.md, or "无" when none exists.
func ResolveUserRules(env home.Env) string {
	if env == nil {
		return noUserRules
	}
	homeDir := env("IDEA_LOOP_HOME")
	userHome := env("HOME")
	if homeDir == "" && userHome != "" {
		homeDir = filepath.Join(userHome, "home")
	}
	return userRulesPath(homeDir, userHome)
}

// BuiltinWithEnv returns the values filled in automatically from the plugin layout and active user rules resolved
// through env: review-standards under pluginRoot (as `standards` and `review_standards`) and `user_rules`
// (<home>/AGENTS.md, falling back to ~/.claude/CLAUDE.md / ~/.gemini/GEMINI.md, or "无").
func BuiltinWithEnv(pluginRoot string, env home.Env) (keys []string, values map[string]string) {
	return []string{"standards", "review_standards", "user_rules"}, map[string]string{
		"standards":        filepath.Join(pluginRoot, standardsPath),
		"review_standards": filepath.Join(pluginRoot, standardsPath),
		"user_rules":       ResolveUserRules(env),
	}
}

// Builtin is BuiltinWithEnv for callers that have only a user home directory (no IDEA_LOOP_HOME override).
func Builtin(pluginRoot, userHome string) (keys []string, values map[string]string) {
	return BuiltinWithEnv(pluginRoot, func(k string) string {
		if k == "HOME" {
			return userHome
		}
		return ""
	})
}

// TemplatePath is where the template of one axis is.
func TemplatePath(pluginRoot, axis string) string {
	return filepath.Join(pluginRoot, templateDir, "codex-"+axis+".md")
}

// Render fills `{{key}}` in template from values (keys in the order they were given). It refuses, naming every
// placeholder left empty and every key the template does not use, so a prompt never goes out half-written.
// builtin names the keys the command fills in itself: those may go unused.
func Render(template string, keys []string, values map[string]string, builtin []string) (string, error) {
	var used []string
	seen := map[string]bool{}
	for _, m := range placeholder.FindAllStringSubmatch(template, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			used = append(used, m[1])
		}
	}
	var missing, unknown []string
	for _, k := range used {
		if values[k] == "" {
			missing = append(missing, k)
		}
	}
	isBuiltin := map[string]bool{}
	for _, k := range builtin {
		isBuiltin[k] = true
	}
	for _, k := range keys {
		if !seen[k] && !isBuiltin[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown) // keys come from a map: the refusal must read the same every time
	if len(missing) > 0 || len(unknown) > 0 {
		var why []string
		if len(missing) > 0 {
			why = append(why, "没给："+strings.Join(missing, ", "))
		}
		if len(unknown) > 0 {
			why = append(why, "模板里没有："+strings.Join(unknown, ", "))
		}
		return "", fmt.Errorf("拒绝：%s", strings.Join(why, "；"))
	}
	return placeholder.ReplaceAllStringFunc(template, func(m string) string {
		return values[placeholder.FindStringSubmatch(m)[1]]
	}), nil
}

// FillPromptWithEnv reads the template of axis from the plugin, fills it from pairs (`key=value`) and the built-in
// paths resolved via env, and writes it to out.
func FillPromptWithEnv(pluginRoot string, env home.Env, axis, out string, pairs []string) error {
	ok := false
	for _, a := range Axes {
		ok = ok || a == axis
	}
	if !ok || out == "" {
		return fmt.Errorf("用法：dyna agent review prompt <spec|standards|light> <out-file> key=value...")
	}
	keys, values := BuiltinWithEnv(pluginRoot, env)
	builtin := append([]string{}, keys...)
	for _, p := range pairs {
		i := strings.Index(p, "=")
		if i < 1 {
			return fmt.Errorf("「%s」不是 key=value", p)
		}
		k := p[:i]
		if _, had := values[k]; !had {
			keys = append(keys, k)
		}
		values[k] = p[i+1:]
	}
	template, err := os.ReadFile(TemplatePath(pluginRoot, axis))
	if err != nil {
		return fmt.Errorf("读不到 %s 的 prompt 模板：%v", axis, err)
	}
	text, err := Render(string(template), keys, values, builtin)
	if err != nil {
		return err
	}
	return os.WriteFile(out, []byte(text), 0o644)
}

// FillPrompt reads the template of axis from the plugin, fills it from pairs (`key=value`) and the built-in
// paths for userHome, and writes it to out.
func FillPrompt(pluginRoot, userHome, axis, out string, pairs []string) error {
	return FillPromptWithEnv(pluginRoot, func(k string) string {
		if k == "HOME" {
			return userHome
		}
		return ""
	}, axis, out, pairs)
}
