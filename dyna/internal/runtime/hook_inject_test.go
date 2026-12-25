package runtime_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

func runRuntimeCmd(cwd string, e map[string]string, stdin string, args ...string) outcome {
	var out, errb bytes.Buffer
	cmd := rt.Command(rt.Deps{
		Env:       func(k string) string { return e[k] },
		LookupEnv: func(k string) (string, bool) { v, ok := e[k]; return v, ok },
		Stdin:     strings.NewReader(stdin),
		Stdout:    &out,
		Stderr:    &errb,
		Cwd:       cwd,
	})
	cmd.SetArgs(args)
	code := 0
	if err := cmd.Execute(); err != nil {
		errb.WriteString(err.Error() + "\n")
		code = 1
	}
	return outcome{stdout: out.String(), stderr: errb.String(), code: code}
}

func symlinkPluginAt(t *testing.T, dst string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(pluginRoot(), dst); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestInjectHookDetectsCodexInOrca(t *testing.T) {
	codexPlugin := symlinkPluginAt(t, filepath.Join(t.TempDir(), ".codex", "plugins", "cache", "harold-skills", "idea-loop", "0.2.0"))
	customCodexHome := filepath.Join(t.TempDir(), "custom-codex")
	customCodexPlugin := symlinkPluginAt(t, filepath.Join(customCodexHome, "plugins", "cache", "harold-skills", "idea-loop", "0.2.0"))

	cases := []struct {
		name  string
		env   map[string]string
		stdin string
	}{
		{
			name:  "transcript_path primary signal",
			env:   env("ORCA_APP_VERSION", "1.4.314"),
			stdin: `{"hook_event_name":"SessionStart","session_id":"019d-thread-1","transcript_path":"/Users/u/.codex/sessions/2026/12/24/rollout-2026-12-24T15-00-00-019d.jsonl","cwd":"/repo"}`,
		},
		{
			name:  "custom CODEX_HOME transcript_path",
			env:   env("ORCA_APP_VERSION", "1.4.314", "CODEX_HOME", customCodexHome),
			stdin: `{"hook_event_name":"SessionStart","session_id":"019d-thread-2","transcript_path":"` + customCodexHome + `/sessions/2026/12/24/rollout-custom.jsonl"}`,
		},
		{
			name:  "missing session_id falls back to placeholder",
			env:   env("ORCA_APP_VERSION", "1.4.314"),
			stdin: `{"hook_event_name":"SessionStart","transcript_path":"/Users/u/.codex/sessions/2026/12/24/rollout-no-sid.jsonl"}`,
		},
		{
			name:  "IDEA_LOOP_PLUGIN_ROOT under .codex/plugins fallback",
			env:   env(rt.EnvPluginRoot, codexPlugin, "ORCA_APP_VERSION", "1.4.314"),
			stdin: `{"hook_event_name":"SessionStart","session_id":"019d-thread-3"}`,
		},
		{
			name:  "CLAUDE_PLUGIN_ROOT under .codex/plugins fallback",
			env:   env(rt.EnvPluginRoot, pluginRoot(), "CLAUDE_PLUGIN_ROOT", codexPlugin, "ORCA_APP_VERSION", "1.4.314"),
			stdin: `{"hook_event_name":"SessionStart"}`,
		},
		{
			name:  "PLUGIN_ROOT under custom CODEX_HOME/plugins fallback",
			env:   env(rt.EnvPluginRoot, pluginRoot(), "PLUGIN_ROOT", customCodexPlugin, "CODEX_HOME", customCodexHome, "ORCA_APP_VERSION", "1.4.314"),
			stdin: `{"hook_event_name":"SessionStart","session_id":"019d-thread-4"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runRuntimeCmd(noCwd, tc.env, tc.stdin, "inject", "runtime", "--hook")
			if r.code != 0 {
				t.Fatalf("inject runtime --hook failed: %+v", r)
			}
			if got := firstLine(r.stdout); got != "当前运行环境：orca-codex" {
				t.Errorf("runtime first line = %q, want %q", got, "当前运行环境：orca-codex")
			}

			ref := runRuntimeCmd(noCwd, tc.env, tc.stdin, "inject", "reference", "--hook")
			if ref.code != 0 {
				t.Fatalf("inject reference --hook failed: %+v", ref)
			}
			wantHeader := "以下是运行环境「orca-codex」的做法全文，开场注入，不必再取。"
			if got := firstLine(ref.stdout); got != wantHeader {
				t.Errorf("reference first line = %q, want %q", got, wantHeader)
			}
		})
	}
}

func TestInjectHookBoundaries(t *testing.T) {
	codexStdin := `{"hook_event_name":"SessionStart","session_id":"019d-codex","transcript_path":"/Users/u/.codex/sessions/2026/12/24/rollout-abc.jsonl"}`

	t.Run("existing CODEX_THREAD_ID passes through", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314", "CODEX_THREAD_ID", "existing-thread"), `{"hook_event_name":"SessionStart"}`, "inject", "runtime", "--hook")
		if r.code != 0 || firstLine(r.stdout) != "当前运行环境：orca-codex" {
			t.Fatalf("unexpected: %+v", r)
		}
	})

	t.Run("IDEA_LOOP_RUNTIME explicit override wins", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314", rt.EnvRuntime, "orca"), codexStdin, "inject", "runtime", "--hook")
		if r.code != 0 || firstLine(r.stdout) != "当前运行环境：orca" {
			t.Fatalf("unexpected: %+v", r)
		}
	})

	t.Run("without ORCA_APP_VERSION does not match orca-codex", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env(), codexStdin, "inject", "runtime", "--hook")
		if r.code != 0 {
			t.Fatalf("unexpected error: %+v", r)
		}
		if strings.Contains(firstLine(r.stdout), "orca-codex") {
			t.Fatalf("must not match orca-codex without ORCA_APP_VERSION: %q", firstLine(r.stdout))
		}
		if firstLine(r.stdout) != "当前运行环境：没有（跑 /idea-loop:setup）" {
			t.Fatalf("unexpected first line: %q", firstLine(r.stdout))
		}
	})

	t.Run("Claude snake_case hook stays orca", func(t *testing.T) {
		claudeStdin := `{"hook_event_name":"SessionStart","session_id":"claude-sid","transcript_path":"/Users/u/.claude/projects/repo/claude-sid.jsonl"}`
		r := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314"), claudeStdin, "inject", "runtime", "--hook")
		if r.code != 0 || firstLine(r.stdout) != "当前运行环境：orca" {
			t.Fatalf("unexpected: %+v", r)
		}
	})

	t.Run("Antigravity camelCase hook fills ANTIGRAVITY_APP_DATA_DIR instead of matching Codex", func(t *testing.T) {
		codexPlugin := symlinkPluginAt(t, filepath.Join(t.TempDir(), ".codex", "plugins", "cache", "harold-skills", "idea-loop", "0.2.0"))
		agyStdin := `{"hookEventName":"SessionStart","conversationId":"conv-1","transcriptPath":"/Users/u/.codex/sessions/2026/12/24/rollout-fake.jsonl"}`
		r := runRuntimeCmd(noCwd, env(rt.EnvPluginRoot, codexPlugin, "ORCA_APP_VERSION", "1.4.314"), agyStdin, "inject", "runtime", "--hook")
		if r.code != 0 {
			t.Fatalf("unexpected error: %+v", r)
		}
		var payload struct {
			InjectSteps []struct {
				SystemMessage struct {
					SystemMessage string `json:"systemMessage"`
				} `json:"systemMessage"`
			} `json:"injectSteps"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &payload); err != nil {
			t.Fatalf("invalid camelCase JSON %q: %v", r.stdout, err)
		}
		if len(payload.InjectSteps) != 1 || firstLine(payload.InjectSteps[0].SystemMessage.SystemMessage) != "当前运行环境：orca-antigravity" {
			t.Fatalf("unexpected camelCase injection: %s", r.stdout)
		}
	})

	t.Run("without --hook does not read stdin or fill CODEX_THREAD_ID", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314"), codexStdin, "inject", "runtime")
		if r.code != 0 || firstLine(r.stdout) != "当前运行环境：orca" {
			t.Fatalf("unexpected: %+v", r)
		}
	})
}

func decodeCamelSystemMessage(t *testing.T, raw string) string {
	t.Helper()
	var payload struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("invalid camelCase JSON %q: %v", raw, err)
	}
	if len(payload.InjectSteps) != 1 {
		t.Fatalf("injectSteps len = %d, want 1: %s", len(payload.InjectSteps), raw)
	}
	return payload.InjectSteps[0].SystemMessage.SystemMessage
}

func TestInjectHookDetectsAntigravityInOrca(t *testing.T) {
	agyStdin := `{"hookEventName":"SessionStart","conversationId":"conv-agy-1","workspacePaths":["/repo"]}`

	t.Run("missing ANTIGRAVITY_APP_DATA_DIR with ORCA_APP_VERSION resolves orca-antigravity", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314"), agyStdin, "inject", "runtime", "--hook")
		if r.code != 0 {
			t.Fatalf("inject runtime --hook failed: %+v", r)
		}
		if got := firstLine(decodeCamelSystemMessage(t, r.stdout)); got != "当前运行环境：orca-antigravity" {
			t.Errorf("runtime first line = %q, want %q", got, "当前运行环境：orca-antigravity")
		}

		ref := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314"), agyStdin, "inject", "reference", "--hook")
		if ref.code != 0 {
			t.Fatalf("inject reference --hook failed: %+v", ref)
		}
		body := decodeCamelSystemMessage(t, ref.stdout)
		wantHeader := "以下是运行环境「orca-antigravity」的做法全文，开场注入，不必再取。"
		if got := firstLine(body); got != wantHeader {
			t.Errorf("reference first line = %q, want %q", got, wantHeader)
		}
		if !strings.Contains(body, `TypeName: "self"`) {
			t.Errorf("reference body missing orca-antigravity self dispatch rule:\n%s", body)
		}
	})

	t.Run("existing ANTIGRAVITY_APP_DATA_DIR passes through", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314", "ANTIGRAVITY_APP_DATA_DIR", "/custom/agy"), agyStdin, "inject", "runtime", "--hook")
		if r.code != 0 {
			t.Fatalf("inject runtime --hook failed: %+v", r)
		}
		if got := firstLine(decodeCamelSystemMessage(t, r.stdout)); got != "当前运行环境：orca-antigravity" {
			t.Errorf("runtime first line = %q, want %q", got, "当前运行环境：orca-antigravity")
		}
	})

	t.Run("without ORCA_APP_VERSION does not match orca-antigravity", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env(), agyStdin, "inject", "runtime", "--hook")
		if r.code != 0 {
			t.Fatalf("unexpected error: %+v", r)
		}
		got := firstLine(decodeCamelSystemMessage(t, r.stdout))
		if strings.Contains(got, "orca-antigravity") {
			t.Fatalf("must not match orca-antigravity without ORCA_APP_VERSION: %q", got)
		}
		if got != "当前运行环境：没有（跑 /idea-loop:setup）" {
			t.Fatalf("unexpected first line: %q", got)
		}
	})

	t.Run("IDEA_LOOP_RUNTIME explicit override wins", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314", rt.EnvRuntime, "orca"), agyStdin, "inject", "runtime", "--hook")
		if r.code != 0 {
			t.Fatalf("unexpected error: %+v", r)
		}
		if got := firstLine(decodeCamelSystemMessage(t, r.stdout)); got != "当前运行环境：orca" {
			t.Fatalf("runtime first line = %q, want %q", got, "当前运行环境：orca")
		}
	})

	t.Run("without --hook does not read stdin or fill ANTIGRAVITY_APP_DATA_DIR", func(t *testing.T) {
		r := runRuntimeCmd(noCwd, env("ORCA_APP_VERSION", "1.4.314"), agyStdin, "inject", "runtime")
		if r.code != 0 || firstLine(r.stdout) != "当前运行环境：orca" {
			t.Fatalf("unexpected: %+v", r)
		}
	})
}
