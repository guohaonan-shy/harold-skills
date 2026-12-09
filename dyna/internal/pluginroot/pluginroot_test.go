package pluginroot_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/pluginroot"
)

func makePlugin(t *testing.T, dir, manifestRel string) string {
	t.Helper()
	full := filepath.Join(dir, manifestRel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(`{"name":"idea-loop"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func envMap(m map[string]string) pluginroot.Env {
	return func(k string) string { return m[k] }
}

func TestResolvePrecedence(t *testing.T) {
	homeDir := t.TempDir()
	pIdea := makePlugin(t, filepath.Join(homeDir, "p-idea"), ".claude-plugin/plugin.json")
	pPlugin := makePlugin(t, filepath.Join(homeDir, "p-plugin"), ".antigravity-plugin/plugin.json")
	pClaude := makePlugin(t, filepath.Join(homeDir, "p-claude"), ".claude-plugin/plugin.json")
	pRecorded := makePlugin(t, filepath.Join(homeDir, "p-recorded"), "plugin.json")
	pGemini := makePlugin(t, filepath.Join(homeDir, ".gemini", "config", "plugins", "idea-loop"), ".antigravity-plugin/plugin.json")
	pCacheOld := makePlugin(t, filepath.Join(homeDir, ".claude", "plugins", "cache", "harold-skills", "idea-loop", "0.2.0-beta.27"), ".claude-plugin/plugin.json")
	pCacheNew := makePlugin(t, filepath.Join(homeDir, ".claude", "plugins", "cache", "harold-skills", "idea-loop", "0.2.0-beta.28"), ".claude-plugin/plugin.json")

	// Write recorded plugin-root and installed_plugins.json
	if _, err := pluginroot.Save(homeDir, pRecorded); err != nil {
		t.Fatal(err)
	}
	installedJSON := filepath.Join(homeDir, ".claude", "plugins", "installed_plugins.json")
	if err := os.MkdirAll(filepath.Dir(installedJSON), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := `{"version":2,"plugins":{"idea-loop@harold-skills":[{"installPath":"` + pCacheOld + `","lastUpdated":"2026-11-01T00:00:00Z"},{"installPath":"` + pCacheNew + `","lastUpdated":"2026-12-01T00:00:00Z"}]}}`
	if err := os.WriteFile(installedJSON, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. IDEA_LOOP_PLUGIN_ROOT wins over all
	if got := pluginroot.Resolve(envMap(map[string]string{
		"HOME":                  homeDir,
		"IDEA_LOOP_PLUGIN_ROOT": pIdea,
		"PLUGIN_ROOT":           pPlugin,
		"CLAUDE_PLUGIN_ROOT":    pClaude,
	})); got != pIdea {
		t.Fatalf("got %q, want %q", got, pIdea)
	}

	// 2. PLUGIN_ROOT wins over CLAUDE_PLUGIN_ROOT and file probes
	if got := pluginroot.Resolve(envMap(map[string]string{
		"HOME":               homeDir,
		"PLUGIN_ROOT":        pPlugin,
		"CLAUDE_PLUGIN_ROOT": pClaude,
	})); got != pPlugin {
		t.Fatalf("got %q, want %q", got, pPlugin)
	}

	// 3. CLAUDE_PLUGIN_ROOT wins over recorded and caches
	if got := pluginroot.Resolve(envMap(map[string]string{
		"HOME":               homeDir,
		"CLAUDE_PLUGIN_ROOT": pClaude,
	})); got != pClaude {
		t.Fatalf("got %q, want %q", got, pClaude)
	}

	// 4. ~/.idea-loop/plugin-root wins over installed caches
	if got := pluginroot.Resolve(envMap(map[string]string{"HOME": homeDir})); got != pRecorded {
		t.Fatalf("got %q, want %q", got, pRecorded)
	}

	// 5. Removing recorded file falls back to ~/.gemini/config/plugins/idea-loop
	if err := os.Remove(pluginroot.RecordPath(homeDir)); err != nil {
		t.Fatal(err)
	}
	if got := pluginroot.Resolve(envMap(map[string]string{"HOME": homeDir})); got != pGemini {
		t.Fatalf("got %q, want %q", got, pGemini)
	}

	// 6. Removing gemini plugin falls back to newest installed_plugins.json entry
	if err := os.RemoveAll(pGemini); err != nil {
		t.Fatal(err)
	}
	if got := pluginroot.Resolve(envMap(map[string]string{"HOME": homeDir})); got != pCacheNew {
		t.Fatalf("got %q, want %q", got, pCacheNew)
	}

	// 7. Empty HOME does not leak host files
	if got := pluginroot.Resolve(envMap(map[string]string{})); got != "" {
		t.Fatalf("expected empty with empty HOME, got %q", got)
	}
}

func TestResolveSkipsStaleRecordedPath(t *testing.T) {
	homeDir := t.TempDir()
	stale := filepath.Join(homeDir, "does-not-exist")
	rec := pluginroot.RecordPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(rec), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rec, []byte(stale+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pGemini := makePlugin(t, filepath.Join(homeDir, ".gemini", "config", "plugins", "idea-loop"), ".antigravity-plugin/plugin.json")
	if got := pluginroot.Resolve(envMap(map[string]string{"HOME": homeDir})); got != pGemini {
		t.Fatalf("stale recorded path should fall through to gemini plugin; got %q, want %q", got, pGemini)
	}
}

func TestCommandRootAndSet(t *testing.T) {
	homeDir := t.TempDir()
	pDir := makePlugin(t, filepath.Join(homeDir, "my-plugin"), ".antigravity-plugin/plugin.json")
	env := envMap(map[string]string{"HOME": homeDir})

	// Missing before --set
	var out bytes.Buffer
	cmd := pluginroot.Command(pluginroot.Deps{Env: env, Stdout: &out})
	cmd.SetArgs([]string{"root"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "IDEA_LOOP_PLUGIN_ROOT") {
		t.Fatalf("expected error before --set, got %v", err)
	}

	// Reject non-plugin directory
	notPlugin := t.TempDir()
	cmd = pluginroot.Command(pluginroot.Deps{Env: env, Stdout: &out})
	cmd.SetArgs([]string{"root", "--set", notPlugin})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "不是插件目录") {
		t.Fatalf("expected validation error for non-plugin dir, got %v", err)
	}

	// --set succeeds and persists
	out.Reset()
	cmd = pluginroot.Command(pluginroot.Deps{Env: env, Stdout: &out})
	cmd.SetArgs([]string{"root", "--set", pDir})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("--set failed: %v", err)
	}
	if strings.TrimSpace(out.String()) != pDir {
		t.Fatalf("got %q, want %q", out.String(), pDir)
	}

	// Subsequent `root` prints recorded path
	out.Reset()
	cmd = pluginroot.Command(pluginroot.Deps{Env: env, Stdout: &out})
	cmd.SetArgs([]string{"root"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("root after --set failed: %v", err)
	}
	if strings.TrimSpace(out.String()) != pDir {
		t.Fatalf("got %q, want %q", out.String(), pDir)
	}
}

func TestResolveRecognizesCodexPluginInstall(t *testing.T) {
	homeDir := t.TempDir()
	pCodex := makePlugin(t, filepath.Join(homeDir, ".codex", "plugins", "cache", "harold-skills", "idea-loop", "0.2.0-beta.33"), ".codex-plugin/plugin.json")
	if got := pluginroot.Resolve(envMap(map[string]string{"HOME": homeDir})); got != pCodex {
		t.Fatalf("got %q, want %q", got, pCodex)
	}
	if err := os.RemoveAll(filepath.Join(homeDir, ".codex")); err != nil {
		t.Fatal(err)
	}
	pAgents := makePlugin(t, filepath.Join(homeDir, ".agents", "plugins", "idea-loop"), ".codex-plugin/plugin.json")
	if got := pluginroot.Resolve(envMap(map[string]string{"HOME": homeDir})); got != pAgents {
		t.Fatalf("got %q, want %q", got, pAgents)
	}
}
