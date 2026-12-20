// Package pluginroot resolves the idea-loop plugin root directory across host environments and provides the
// `dyna plugin root` command.
package pluginroot

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

// EnvVar is the primary environment variable naming the plugin root directory.
const EnvVar = "IDEA_LOOP_PLUGIN_ROOT"

const (
	envPluginRoot       = "PLUGIN_ROOT"
	envClaudePluginRoot = "CLAUDE_PLUGIN_ROOT"
)

// Env reads one environment variable by name.
type Env = func(string) string

// Deps is what the `plugin` command group reaches outside the process through.
type Deps struct {
	Env    Env
	Stdout io.Writer
}

func (d Deps) env(k string) string {
	if d.Env == nil {
		return os.Getenv(k)
	}
	return d.Env(k)
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

// Resolve finds the plugin root directory in precedence order:
//  1. IDEA_LOOP_PLUGIN_ROOT
//  2. PLUGIN_ROOT
//  3. CLAUDE_PLUGIN_ROOT
//  4. <HOME>/.idea-loop/plugin-root (when the recorded path is a valid plugin directory)
//  5. Installed plugin directories under <HOME>, ordered by the current host environment variables:
//     - Claude (CLAUDECODE, CLAUDE_CODE_ENTRYPOINT, CLAUDE_CODE_SESSION_ID, CLAUDE_PID): Claude → Antigravity → Codex
//     - Codex (CODEX_THREAD_ID, CODEX_SANDBOX, CODEX_CI): Codex → Antigravity → Claude
//     - Antigravity (ANTIGRAVITY_AGENT, ANTIGRAVITY_CONVERSATION_ID, ANTIGRAVITY_APP_DATA_DIR) or no host signal: Antigravity → Codex → Claude
//
// Home-based probes only run when env("HOME") is non-empty so tests with isolated Env maps never read the host user's files.
func Resolve(env Env) string {
	if env == nil {
		env = os.Getenv
	}
	for _, key := range []string{EnvVar, envPluginRoot, envClaudePluginRoot} {
		if v := strings.TrimSpace(env(key)); v != "" {
			return v
		}
	}
	homeDir := strings.TrimSpace(env("HOME"))
	if homeDir == "" {
		return ""
	}
	if p := readRecorded(homeDir); p != "" {
		return p
	}
	p, _ := findInstalled(homeDir, "idea-loop", env)
	return p
}

// ResolveSibling finds a named plugin directory (such as design-studio or seo-expert), checking
// first beside ideaLoopRoot and then in the host's installed plugin directories under HOME.
func ResolveSibling(env Env, ideaLoopRoot, name string) string {
	if env == nil {
		env = os.Getenv
	}
	if name == "idea-loop" && ideaLoopRoot != "" {
		return ideaLoopRoot
	}
	if ideaLoopRoot != "" {
		if sibling := filepath.Join(filepath.Dir(ideaLoopRoot), name); isPluginDir(sibling) {
			return sibling
		}
	}
	homeDir := strings.TrimSpace(env("HOME"))
	if homeDir == "" {
		return ""
	}
	p, _ := findInstalled(homeDir, name, env)
	return p
}

type hostKind int

const (
	hostAntigravity hostKind = iota
	hostCodex
	hostClaude
)

func anyEnvSet(env Env, keys ...string) bool {
	for _, k := range keys {
		if strings.TrimSpace(env(k)) != "" {
			return true
		}
	}
	return false
}

func probeOrder(env Env) []hostKind {
	if env != nil {
		switch {
		case anyEnvSet(env, "ANTIGRAVITY_AGENT", "ANTIGRAVITY_CONVERSATION_ID", "ANTIGRAVITY_APP_DATA_DIR"):
			return []hostKind{hostAntigravity, hostCodex, hostClaude}
		case anyEnvSet(env, "CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SESSION_ID", "CLAUDE_PID"):
			return []hostKind{hostClaude, hostAntigravity, hostCodex}
		case anyEnvSet(env, "CODEX_THREAD_ID", "CODEX_SANDBOX", "CODEX_CI"):
			return []hostKind{hostCodex, hostAntigravity, hostClaude}
		}
	}
	return []hostKind{hostAntigravity, hostCodex, hostClaude}
}

func findInstalled(homeDir, name string, env Env) (string, error) {
	var claudeErr error
	for _, h := range probeOrder(env) {
		switch h {
		case hostAntigravity:
			if p := filepath.Join(homeDir, ".gemini", "config", "plugins", name); isPluginDir(p) {
				return p, nil
			}
		case hostCodex:
			if p := readCodexPlugin(homeDir, name); p != "" {
				return p, nil
			}
		case hostClaude:
			p, err := readInstalledPlugins(filepath.Join(homeDir, ".claude", "plugins", "installed_plugins.json"), name)
			if p != "" {
				return p, nil
			}
			claudeErr = err
		}
	}
	return "", claudeErr
}

// Missing reports that the plugin name is installed in none of the three hosts under homeDir. It is false both when
// the plugin is installed and when that cannot be told: a place to look in that is there but cannot be read, or no
// place to look in at all.
func Missing(homeDir, name string) bool {
	if strings.TrimSpace(homeDir) == "" {
		return false
	}
	p, err := findInstalled(homeDir, name, nil)
	if p != "" || (err != nil && !os.IsNotExist(err)) {
		return false
	}
	looked := err == nil
	for _, dir := range []string{
		filepath.Join(homeDir, ".gemini", "config", "plugins"),
		filepath.Join(homeDir, ".codex", "plugins", "cache"),
		filepath.Join(homeDir, ".agents", "plugins"),
	} {
		switch _, err := os.ReadDir(dir); {
		case err == nil:
			looked = true
		case !os.IsNotExist(err):
			return false
		}
	}
	return looked
}

// RecordPath is where `dyna plugin root --set` persists the plugin root path.
func RecordPath(homeDir string) string {
	return filepath.Join(homeDir, ".idea-loop", "plugin-root")
}

// Save validates dir as a plugin directory and records its absolute path in <homeDir>/.idea-loop/plugin-root.
func Save(homeDir, dir string) (string, error) {
	if strings.TrimSpace(homeDir) == "" {
		return "", nexterr.Plain("找不到用户主目录（HOME 没设），写不了 plugin-root 记录")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", nexterr.Plain("解析路径 %s 失败：%v", dir, err)
	}
	if !isPluginDir(abs) {
		return "", nexterr.Plain("「%s」不是插件目录（缺少 .claude-plugin/plugin.json、.antigravity-plugin/plugin.json、.codex-plugin/plugin.json 或 plugin.json）", abs)
	}
	target := RecordPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", nexterr.Plain("建不了目录 %s：%v", filepath.Dir(target), err)
	}
	if err := os.WriteFile(target, []byte(abs+"\n"), 0o644); err != nil {
		return "", nexterr.Plain("写不了 %s：%v", target, err)
	}
	return abs, nil
}

func readRecorded(homeDir string) string {
	b, err := os.ReadFile(RecordPath(homeDir))
	if err != nil {
		return ""
	}
	p := strings.TrimSpace(string(b))
	if p == "" || !isPluginDir(p) {
		return ""
	}
	return p
}

type installedPluginsFile struct {
	Plugins map[string][]installedPluginEntry `json:"plugins"`
}

type installedPluginEntry struct {
	InstallPath string `json:"installPath"`
	LastUpdated string `json:"lastUpdated"`
	InstalledAt string `json:"installedAt"`
}

func readInstalledPlugins(file, name string) (string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	var parsed installedPluginsFile
	if err := json.Unmarshal(b, &parsed); err != nil {
		return "", err
	}
	if parsed.Plugins == nil {
		return "", fmt.Errorf("%s has no plugins", file)
	}
	var candidates []installedPluginEntry
	for key, entries := range parsed.Plugins {
		if key != name && !strings.HasPrefix(key, name+"@") {
			continue
		}
		for _, e := range entries {
			if e.InstallPath != "" && isPluginDir(e.InstallPath) {
				candidates = append(candidates, e)
			}
		}
	}
	if len(candidates) == 0 {
		return "", nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		ti := entryTime(candidates[i])
		tj := entryTime(candidates[j])
		if ti != tj {
			return ti > tj
		}
		return candidates[i].InstallPath < candidates[j].InstallPath
	})
	return candidates[0].InstallPath, nil
}

func entryTime(e installedPluginEntry) string {
	if e.LastUpdated != "" {
		return e.LastUpdated
	}
	return e.InstalledAt
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func readCodexPlugin(homeDir, name string) string {
	matches, _ := filepath.Glob(filepath.Join(homeDir, ".codex", "plugins", "cache", "*", name, "*"))
	var valid []string
	for _, m := range matches {
		if isPluginDir(m) {
			valid = append(valid, m)
		}
	}
	if len(valid) > 0 {
		sort.Strings(valid)
		return valid[len(valid)-1]
	}
	if p := filepath.Join(homeDir, ".agents", "plugins", name); isPluginDir(p) {
		return p
	}
	return ""
}

func isPluginDir(p string) bool {
	if !isDir(p) {
		return false
	}
	for _, rel := range []string{
		filepath.Join(".claude-plugin", "plugin.json"),
		filepath.Join(".antigravity-plugin", "plugin.json"),
		filepath.Join(".codex-plugin", "plugin.json"),
		"plugin.json",
	} {
		if isFile(filepath.Join(p, rel)) {
			return true
		}
	}
	return false
}

// Command is the `plugin` module (`dyna plugin root`).
func Command(d Deps) *cobra.Command {
	group := registry.Group("plugin", "插件定位：解析或记录 idea-loop 插件根目录")

	rootCmd := &cobra.Command{
		Use:           "root",
		Short:         "打印 idea-loop 插件根目录（按 IDEA_LOOP_PLUGIN_ROOT → PLUGIN_ROOT → CLAUDE_PLUGIN_ROOT → ~/.idea-loop/plugin-root → 已装插件目录依次查找）；--set <目录> 把路径记进 ~/.idea-loop/plugin-root",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			setDir, _ := cmd.Flags().GetString("set")
			if setDir != "" {
				homeDir := strings.TrimSpace(d.env("HOME"))
				if homeDir == "" {
					h, _ := os.UserHomeDir()
					homeDir = h
				}
				saved, err := Save(homeDir, setDir)
				if err != nil {
					return err
				}
				fmt.Fprintln(d.out(), saved)
				return nil
			}
			root := Resolve(d.env)
			if root == "" {
				return nexterr.New("跑 `dyna plugin root --set <插件目录>` 或设 "+EnvVar+"=<插件目录>", "找不到插件根目录：%s 没设，~/.idea-loop/plugin-root 与已装插件目录里也没有", EnvVar)
			}
			fmt.Fprintln(d.out(), root)
			return nil
		},
	}
	rootCmd.Flags().String("set", "", "把插件根目录路径记进 ~/.idea-loop/plugin-root")
	registry.Mark(rootCmd, registry.CallerSession, "")

	group.AddCommand(rootCmd)
	return group
}
