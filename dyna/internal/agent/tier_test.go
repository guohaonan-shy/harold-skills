//go:build unix

package agent_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
)

func setupTierTestEnv(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("IDEA_LOOP_HOME", h)
	for _, k := range []string{
		"ANTIGRAVITY_AGENT", "ANTIGRAVITY_CONVERSATION_ID",
		"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_PID",
		"CODEX_THREAD_ID", "CODEX_SANDBOX", "CODEX_CI",
		"IDEA_LOOP_TIER_T1", "IDEA_LOOP_TIER_T2", "IDEA_LOOP_TIER_T3", "IDEA_LOOP_TIER_T4",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	return h
}

func writeEnvJSON(t *testing.T, homeDir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(homeDir, "env.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func decodeTierResolution(t *testing.T, stdout string) agent.TierResolution {
	t.Helper()
	var got agent.TierResolution
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	return got
}

func TestTierResolveDefaultFallbackBySessionProvider(t *testing.T) {
	setupTierTestEnv(t)

	t.Setenv("CLAUDECODE", "1")
	code, stdout, stderr := run("agent", "tier", "resolve", "t1", "--json")
	if code != 0 {
		t.Fatalf("claude t1 exit %d: %s", code, stderr)
	}
	got := decodeTierResolution(t, stdout)
	if got.Tier != "t1" || got.Dispatch != agent.DispatchNative || got.NativeModel != "haiku" || got.Source != "默认" {
		t.Errorf("claude t1 = %+v", got)
	}

	code, stdout, stderr = run("agent", "tier", "resolve", "t2", "--json")
	if code != 0 {
		t.Fatalf("claude t2 exit %d: %s", code, stderr)
	}
	got = decodeTierResolution(t, stdout)
	if got.Tier != "t2" || got.Dispatch != agent.DispatchNative || got.NativeModel != "inherit" {
		t.Errorf("claude t2 = %+v", got)
	}

	t.Setenv("CLAUDECODE", "")
	t.Setenv("ANTIGRAVITY_AGENT", "1")
	code, stdout, stderr = run("agent", "tier", "resolve", "t1", "--json")
	if code != 0 {
		t.Fatalf("agy t1 exit %d: %s", code, stderr)
	}
	got = decodeTierResolution(t, stdout)
	if got.Tier != "t1" || got.Dispatch != agent.DispatchNative || got.NativeModel != "flash" {
		t.Errorf("agy t1 = %+v", got)
	}

	code, stdout, stderr = run("agent", "tier", "resolve", "t2", "--json")
	if code != 0 {
		t.Fatalf("agy t2 exit %d: %s", code, stderr)
	}
	got = decodeTierResolution(t, stdout)
	if got.Tier != "t2" || got.Dispatch != agent.DispatchNative || got.NativeModel != "inherit" {
		t.Errorf("agy t2 = %+v", got)
	}
}

func TestTierResolveAntigravitySlugMappingAndCrossProviderSpawn(t *testing.T) {
	h := setupTierTestEnv(t)
	writeEnvJSON(t, h, `{"tier.t2": "antigravity:gemini-helium-high", "tier.t1": "antigravity:gemini-4-hydrogen-high"}`)

	t.Setenv("ANTIGRAVITY_AGENT", "1")
	code, stdout, stderr := run("agent", "tier", "resolve", "t2", "--json")
	if code != 0 {
		t.Fatalf("agy t2 exit %d: %s", code, stderr)
	}
	got := decodeTierResolution(t, stdout)
	if got.Provider != "antigravity" || got.Model != "gemini-helium-high" || got.Dispatch != agent.DispatchNative || got.NativeModel != "Gemini Helium (High)" || got.Source != "配置" {
		t.Errorf("agy t2 = %+v", got)
	}

	code, stdout, stderr = run("agent", "tier", "resolve", "t1", "--json")
	if code != 0 {
		t.Fatalf("agy t1 exit %d: %s", code, stderr)
	}
	got = decodeTierResolution(t, stdout)
	if got.Dispatch != agent.DispatchNative || got.NativeModel != "Gemini Hydrogen (High)" {
		t.Errorf("agy t1 = %+v", got)
	}

	t.Setenv("ANTIGRAVITY_AGENT", "")
	t.Setenv("CLAUDECODE", "1")
	code, stdout, stderr = run("agent", "tier", "resolve", "t2", "--json")
	if code != 0 {
		t.Fatalf("claude t2 exit %d: %s", code, stderr)
	}
	got = decodeTierResolution(t, stdout)
	if got.Provider != "antigravity" || got.Model != "gemini-helium-high" || got.Dispatch != agent.DispatchSpawn || got.NativeModel != "" {
		t.Errorf("claude t2 = %+v", got)
	}
}

func TestTierResolveAntigravityUnsupportedSlugFallsBackToSpawn(t *testing.T) {
	h := setupTierTestEnv(t)
	writeEnvJSON(t, h, `{"tier.t3": "antigravity:claude-opus-5-5-high", "tier.t4": "antigravity:some-future-unknown-model"}`)
	t.Setenv("ANTIGRAVITY_AGENT", "1")

	for _, tier := range []string{"t3", "t4"} {
		code, stdout, stderr := run("agent", "tier", "resolve", tier, "--json")
		if code != 0 {
			t.Fatalf("%s exit %d: %s", tier, code, stderr)
		}
		got := decodeTierResolution(t, stdout)
		if got.Dispatch != agent.DispatchSpawn || got.NativeModel != "" {
			t.Errorf("%s = %+v, want dispatch=spawn and empty nativeModel", tier, got)
		}
	}
}

func TestTierResolveEnvAndFlagPrecedence(t *testing.T) {
	h := setupTierTestEnv(t)
	writeEnvJSON(t, h, `{"tier.t2": "antigravity:gemini-helium-high"}`)
	t.Setenv("IDEA_LOOP_TIER_T2", "claude:sonnet:medium")
	t.Setenv("CLAUDECODE", "1")

	code, stdout, stderr := run("agent", "tier", "resolve", "t2", "--effort", "low", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got := decodeTierResolution(t, stdout)
	if got.Provider != "claude" || got.Model != "sonnet" || got.Effort != "low" || got.Source != "命令行" {
		t.Errorf("got = %+v", got)
	}
	if got.Dispatch != agent.DispatchSpawn || got.NativeModel != "" {
		t.Errorf("expected spawn when claude has effort constraint, got = %+v", got)
	}

	t.Setenv("IDEA_LOOP_TIER_T2", "claude:sonnet")
	code, stdout, stderr = run("agent", "tier", "resolve", "t2", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got = decodeTierResolution(t, stdout)
	if got.Provider != "claude" || got.Model != "sonnet" || got.Effort != "" || got.Source != "环境变量" || got.Dispatch != agent.DispatchNative || got.NativeModel != "sonnet" {
		t.Errorf("claude native sonnet = %+v", got)
	}

	code, stdout, stderr = run("agent", "tier", "resolve", "t2")
	if code != 0 {
		t.Fatalf("text exit %d: %s", code, stderr)
	}
	for _, want := range []string{"tier: t2", "provider: claude", "model: sonnet", "dispatch: native", "nativeModel: sonnet"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("text output missing %q:\n%s", want, stdout)
		}
	}
}

func TestTierResolveValidationAndEdgeCases(t *testing.T) {
	setupTierTestEnv(t)

	for _, args := range [][]string{
		{"agent", "tier", "resolve", "t5"},
		{"agent", "tier", "resolve", "t2", "--provider", "bad"},
		{"agent", "tier", "resolve", "t2", "--model", "bad model"},
		{"agent", "tier", "resolve", "t2", "--model", "bad:model"},
		{"agent", "tier", "resolve", "t2", "--effort", "ultra"},
	} {
		if code, _, _ := run(args...); code == 0 {
			t.Errorf("expected error for %v", args)
		}
	}

	t.Setenv("CLAUDECODE", "1")
	code, stdout, stderr := run("agent", "tier", "resolve", "t3", "--provider", "claude", "--model", "claude-sonnet-4-6", "--json")
	if code != 0 {
		t.Fatalf("claude full id exit %d: %s", code, stderr)
	}
	got := decodeTierResolution(t, stdout)
	if got.Dispatch != agent.DispatchNative || got.NativeModel != "claude-sonnet-4-6" {
		t.Errorf("claude full id = %+v", got)
	}

	t.Setenv("CLAUDECODE", "")
	t.Setenv("ANTIGRAVITY_AGENT", "1")
	code, stdout, stderr = run("agent", "tier", "resolve", "t2", "--provider", "agy", "--model", "gemini-helium-high", "--effort", "high", "--json")
	if code != 0 {
		t.Fatalf("agy matching effort exit %d: %s", code, stderr)
	}
	got = decodeTierResolution(t, stdout)
	if got.Provider != "antigravity" || got.Dispatch != agent.DispatchNative || got.NativeModel != "Gemini Helium (High)" {
		t.Errorf("agy matching effort = %+v", got)
	}

	code, stdout, stderr = run("agent", "tier", "resolve", "t2", "--provider", "agy", "--model", "gemini-helium-high", "--effort", "low", "--json")
	if code != 0 {
		t.Fatalf("agy conflicting effort exit %d: %s", code, stderr)
	}
	got = decodeTierResolution(t, stdout)
	if got.Dispatch != agent.DispatchSpawn || got.NativeModel != "" {
		t.Errorf("agy conflicting effort = %+v, want spawn", got)
	}
}

func TestTierResolveCodexNativeAndCrossProviderSpawn(t *testing.T) {
	h := setupTierTestEnv(t)
	t.Setenv("CODEX_THREAD_ID", "thread-codex-1")

	// Unconfigured t1 and t2 default to native inherit
	for _, tier := range []string{"t1", "t2"} {
		code, stdout, stderr := run("agent", "tier", "resolve", tier, "--json")
		if code != 0 {
			t.Fatalf("codex default %s exit %d: %s", tier, code, stderr)
		}
		got := decodeTierResolution(t, stdout)
		if got.SelfProvider != "codex" || got.Dispatch != agent.DispatchNative || got.NativeModel != "inherit" {
			t.Errorf("codex default %s = %+v", tier, got)
		}
	}

	// Explicit provider codex with empty model or inherit (with and without effort)
	for _, tc := range []struct {
		name   string
		args   []string
		effort string
	}{
		{"provider-only", []string{"--provider", "codex"}, ""},
		{"provider-with-effort", []string{"--provider", "codex", "--effort", "high"}, "high"},
		{"inherit", []string{"--provider", "codex", "--model", "inherit"}, ""},
		{"inherit-with-effort", []string{"--provider", "codex", "--model", "inherit", "--effort", "medium"}, "medium"},
	} {
		args := append([]string{"agent", "tier", "resolve", "t2"}, tc.args...)
		args = append(args, "--json")
		code, stdout, stderr := run(args...)
		if code != 0 {
			t.Fatalf("%s exit %d: %s", tc.name, code, stderr)
		}
		got := decodeTierResolution(t, stdout)
		if got.Dispatch != agent.DispatchNative || got.NativeModel != "inherit" || got.Effort != tc.effort {
			t.Errorf("%s = %+v, want dispatch=native nativeModel=inherit effort=%q", tc.name, got, tc.effort)
		}
	}

	// Valid Codex models (with and without effort) stay native and preserve model + effort
	for _, tc := range []struct {
		model  string
		effort string
	}{
		{"gpt-6.2-sol", "high"},
		{"gpt-5.3-codex", ""},
		{"o1-mini", "low"},
		{"o3", "xhigh"},
		{"o4-mini", "medium"},
		{"codex-mini-latest", ""},
	} {
		args := []string{"agent", "tier", "resolve", "t2", "--provider", "codex", "--model", tc.model, "--json"}
		if tc.effort != "" {
			args = append(args, "--effort", tc.effort)
		}
		code, stdout, stderr := run(args...)
		if code != 0 {
			t.Fatalf("model %s exit %d: %s", tc.model, code, stderr)
		}
		got := decodeTierResolution(t, stdout)
		if got.Dispatch != agent.DispatchNative || got.NativeModel != tc.model || got.Effort != tc.effort {
			t.Errorf("model %s effort %s = %+v", tc.model, tc.effort, got)
		}
	}

	// Non-Codex model under codex provider falls back to spawn
	for _, badModel := range []string{"claude-sonnet-4-6", "gemini-helium-high", "unknown-model"} {
		code, stdout, stderr := run("agent", "tier", "resolve", "t3", "--provider", "codex", "--model", badModel, "--json")
		if code != 0 {
			t.Fatalf("non-codex model %s exit %d: %s", badModel, code, stderr)
		}
		got := decodeTierResolution(t, stdout)
		if got.Dispatch != agent.DispatchSpawn || got.NativeModel != "" {
			t.Errorf("non-codex model %s = %+v, want spawn", badModel, got)
		}
	}

	// Cross-provider tier config in Codex session falls back to spawn
	writeEnvJSON(t, h, `{"tier.t4": "claude:opus:high"}`)
	code, stdout, stderr := run("agent", "tier", "resolve", "t4", "--json")
	if code != 0 {
		t.Fatalf("cross-provider t4 exit %d: %s", code, stderr)
	}
	got := decodeTierResolution(t, stdout)
	if got.Provider != "claude" || got.Dispatch != agent.DispatchSpawn || got.NativeModel != "" {
		t.Errorf("cross-provider t4 = %+v, want spawn", got)
	}
}
