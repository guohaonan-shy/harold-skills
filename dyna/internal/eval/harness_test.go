package eval

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

func TestNormalizeHarness(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "claude", false},
		{"claude", "claude", false},
		{"CLAUDE", "claude", false},
		{"agy", "agy", false},
		{"AGY", "agy", false},
		{"antigravity", "agy", false},
		{"  AntiGravity  ", "agy", false},
		{"codex", "codex", false},
		{"  CODEX ", "codex", false},
		{"unknown", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeHarness(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeHarness(%q): expected error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("NormalizeHarness(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
}

func TestLocateCodexAndJudgeSelection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fakeCodex := filepath.Join(dir, "codex")
	fakeClaude := filepath.Join(dir, "claude")
	fakeAgy := filepath.Join(dir, "agy")
	for _, p := range []string{fakeCodex, fakeClaude, fakeAgy} {
		_ = os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	}

	t.Run("RETRO_AGY_BIN without RETRO_CODEX_BIN does not pick PATH codex or PATH claude", func(t *testing.T) {
		env := []string{"PATH=" + dir, "RETRO_AGY_BIN=" + fakeAgy}
		if got := LocateCodex(env); got != "" {
			t.Fatalf("LocateCodex = %q, want empty", got)
		}
		if got := LocateClaudeJudge(env); got != "" {
			t.Fatalf("LocateClaudeJudge = %q, want empty", got)
		}
		judge, bin, same := ChooseInitialJudge(HarnessAgy, env)
		if judge != "agy" || bin != fakeAgy || !same {
			t.Fatalf("ChooseInitialJudge = (%q, %q, %v), want (agy, %q, true)", judge, bin, same, fakeAgy)
		}
	})

	t.Run("RETRO_AGY_BIN with RETRO_CLAUDE_BIN falls back to cross-family claude when codex absent", func(t *testing.T) {
		env := []string{"PATH=" + dir, "RETRO_AGY_BIN=" + fakeAgy, "RETRO_CLAUDE_BIN=" + fakeClaude}
		if got := LocateCodex(env); got != "" {
			t.Fatalf("LocateCodex = %q, want empty", got)
		}
		judge, bin, same := ChooseInitialJudge(HarnessAgy, env)
		if judge != "claude" || bin != fakeClaude || same {
			t.Fatalf("ChooseInitialJudge = (%q, %q, %v), want (claude, %q, false)", judge, bin, same, fakeClaude)
		}
	})

	t.Run("RETRO_AGY_BIN with RETRO_CODEX_BIN picks codex first, and FallbackJudge prefers claude then agy", func(t *testing.T) {
		envBoth := []string{"PATH=" + dir, "RETRO_AGY_BIN=" + fakeAgy, "RETRO_CODEX_BIN=" + fakeCodex, "RETRO_CLAUDE_BIN=" + fakeClaude}
		judge, bin, same := ChooseInitialJudge(HarnessAgy, envBoth)
		if judge != "codex" || bin != fakeCodex || same {
			t.Fatalf("ChooseInitialJudge = (%q, %q, %v), want (codex, %q, false)", judge, bin, same, fakeCodex)
		}
		fb, fbBin, fbSame := FallbackJudge(HarnessAgy, "codex", envBoth)
		if fb != "claude" || fbBin != fakeClaude || fbSame {
			t.Fatalf("FallbackJudge = (%q, %q, %v), want (claude, %q, false)", fb, fbBin, fbSame, fakeClaude)
		}

		envNoClaude := []string{"PATH=" + dir, "RETRO_AGY_BIN=" + fakeAgy, "RETRO_CODEX_BIN=" + fakeCodex}
		fb2, fbBin2, fbSame2 := FallbackJudge(HarnessAgy, "codex", envNoClaude)
		if fb2 != "agy" || fbBin2 != fakeAgy || !fbSame2 {
			t.Fatalf("FallbackJudge(no claude) = (%q, %q, %v), want (agy, %q, true)", fb2, fbBin2, fbSame2, fakeAgy)
		}
	})
}

func TestNoResultReasonForHarness429Hint(t *testing.T) {
	t.Parallel()
	claudeLimit := agent.ClaudeSummary{
		ExitCode: 1,
		Digest:   claudestream.DigestText(`{"type":"result","subtype":"success","is_error":true,"api_error_status":429,"api_error":"usage_limit_reached","result":"You've hit your weekly limit"}`),
	}
	whyClaude := noResultReasonForHarness(claudeLimit, HarnessClaude)
	if !strings.Contains(whyClaude, "撞了用量上限（You've hit your weekly limit）") || !strings.Contains(whyClaude, "可加 `--harness agy` 改用 Antigravity 重跑") {
		t.Fatalf("claude 429 reason = %q", whyClaude)
	}

	agyLimit := agent.ClaudeSummary{
		ExitCode: 1,
		Digest:   claudestream.DigestAgyText(`{"event":"result","result":{"status":"ERROR","error":"429 quota exceeded"}}`),
	}
	whyAgy := noResultReasonForHarness(agyLimit, HarnessAgy)
	if !strings.Contains(whyAgy, "撞了用量上限") || strings.Contains(whyAgy, "--harness agy") {
		t.Fatalf("agy quota reason = %q", whyAgy)
	}
}

func TestStageAgyPluginAndSeedAgyRules(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	_ = os.MkdirAll(filepath.Join(repo, ".agents", "plugins", "idea-loop"), 0o755)
	_ = os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, ".agents", "plugins", "idea-loop", "STALE.md"), []byte("stale\n"), 0o644)
	commit := commitAll(t, repo)

	srcPlugin := filepath.Join(root, "src-plugin")
	_ = os.MkdirAll(filepath.Join(srcPlugin, ".claude-plugin"), 0o755)
	_ = os.WriteFile(filepath.Join(srcPlugin, ".claude-plugin", "plugin.json"), []byte(`{"name":"idea-loop"}`), 0o644)
	_ = os.MkdirAll(filepath.Join(srcPlugin, "skills", "demo"), 0o755)
	_ = os.WriteFile(filepath.Join(srcPlugin, "skills", "demo", "SKILL.md"), []byte("# demo\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(srcPlugin, "evals", "retro"), 0o755)
	_ = os.WriteFile(filepath.Join(srcPlugin, "evals", "retro", "secret.json"), []byte(`{}`), 0o644)
	_ = os.MkdirAll(filepath.Join(srcPlugin, "runtime"), 0o755)
	_ = os.WriteFile(filepath.Join(srcPlugin, "runtime", "capabilities.md"), []byte("# 能力清单\n\n## 能力清单\n\n| 能力 | 说明 |\n|---|---|\n\n## 退路\n\n退路正文\n"), 0o644)
	_ = os.WriteFile(filepath.Join(srcPlugin, "runtime", "demo-rt.md"), []byte("# demo-rt\n\n标记：`DEMO_RT_MARK`\n\n## 推送\n\n无\n"), 0o644)

	project := filepath.Join(root, "project")
	var agyPluginDest, agyPluginRel string
	err := PrepareProject(repo, commit, project, func(dest string) error {
		var sErr error
		agyPluginDest, agyPluginRel, sErr = StageAgyPlugin(dest, srcPlugin, srcPlugin)
		return sErr
	})
	if err != nil {
		t.Fatalf("PrepareProject: %v", err)
	}
	if agyPluginRel != ".agents/plugins/idea-loop" {
		t.Fatalf("agyPluginRel = %q, want .agents/plugins/idea-loop", agyPluginRel)
	}
	if fileExists(filepath.Join(agyPluginDest, "STALE.md")) {
		t.Fatal("stale file in .agents/plugins/idea-loop was not cleaned")
	}
	if fileExists(filepath.Join(agyPluginDest, "evals")) {
		t.Fatal("top-level evals/ must be excluded from .agents/plugins/idea-loop")
	}
	if !fileExists(filepath.Join(agyPluginDest, "skills", "demo", "SKILL.md")) {
		t.Fatal("skill file missing from .agents/plugins/idea-loop")
	}

	homeDir := filepath.Join(root, "home")
	_ = os.MkdirAll(filepath.Join(homeDir, "projects", "repo"), 0o755)
	_ = os.WriteFile(filepath.Join(homeDir, "AGENTS.md"), []byte(HomeAgentsMd(home.Entry{
		Name:   "repo",
		Path:   project,
		Remote: "https://example.invalid/repo/repo.git",
	})), 0o644)
	_ = os.WriteFile(filepath.Join(homeDir, "projects", "repo", "AGENTS.md"), []byte("# repo 项目地图\n"), 0o644)
	if err := ConnectOrigin(project, "https://example.invalid/repo/repo.git"); err != nil {
		t.Fatalf("ConnectOrigin: %v", err)
	}

	env := []string{"IDEA_LOOP_HOME=" + homeDir, "DEMO_RT_MARK=1"}
	baseSHA, err := SeedAgyRules(project, AgyRulesOptions{
		PluginDir: agyPluginDest,
		HomeDir:   homeDir,
		Rules:     "## 沟通\n\n测试规则\n",
		Env:       env,
	})
	if err != nil {
		t.Fatalf("SeedAgyRules: %v", err)
	}

	for _, name := range []string{"runtime-capabilities.md", "runtime-reference.md", "home-map.md", "home-rules.md"} {
		b, err := os.ReadFile(filepath.Join(project, ".agents", "rules", name))
		if err != nil {
			t.Fatalf("expected rule file %s: %v", name, err)
		}
		if !strings.HasPrefix(string(b), "---\ntrigger: always_on\n---\n") {
			t.Fatalf("rule file %s missing always_on frontmatter:\n%s", name, string(b))
		}
	}
	refBytes, _ := os.ReadFile(filepath.Join(project, ".agents", "rules", "runtime-reference.md"))
	if !strings.Contains(string(refBytes), "# demo-rt") {
		t.Fatalf("runtime-reference.md missing demo-rt:\n%s", string(refBytes))
	}
	mapBytes, _ := os.ReadFile(filepath.Join(project, ".agents", "rules", "home-map.md"))
	if !strings.Contains(string(mapBytes), "# repo 项目地图") {
		t.Fatalf("home-map.md missing project map:\n%s", string(mapBytes))
	}

	changed, err := changedFiles(project, baseSHA)
	if err != nil {
		t.Fatalf("changedFiles: %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("expected no changed files after initial commit, got %+v", changed)
	}
}

func TestCodexJudgeSelectionAndLabels(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fakeCodex := filepath.Join(dir, "codex")
	fakeClaude := filepath.Join(dir, "claude")
	fakeAgy := filepath.Join(dir, "agy")
	fakeUnderTest := filepath.Join(dir, "codex-under-test")
	for _, p := range []string{fakeCodex, fakeClaude, fakeAgy, fakeUnderTest} {
		_ = os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	}

	if got := HarnessLabel(HarnessCodex); got != "Codex（codex）" {
		t.Fatalf("HarnessLabel(codex) = %q", got)
	}
	if got := FormatJudgeLabel("codex", HarnessCodex); got != "Codex（同家族）" {
		t.Fatalf("FormatJudgeLabel(codex, codex) = %q", got)
	}
	if got := FormatJudgeLabel("codex", HarnessClaude); got != "Codex" {
		t.Fatalf("FormatJudgeLabel(codex, claude) = %q", got)
	}

	t.Run("prefers claude then agy then same-family codex", func(t *testing.T) {
		envAll := []string{
			"PATH=" + dir,
			"RETRO_CODEX_UNDER_TEST_BIN=" + fakeUnderTest,
			"RETRO_CLAUDE_BIN=" + fakeClaude,
			"RETRO_AGY_BIN=" + fakeAgy,
			"RETRO_CODEX_BIN=" + fakeCodex,
		}
		j, b, same := ChooseInitialJudge(HarnessCodex, envAll)
		if j != "claude" || b != fakeClaude || same {
			t.Fatalf("ChooseInitialJudge(all) = (%q, %q, %v), want (claude, %q, false)", j, b, same, fakeClaude)
		}
		fb1, fbBin1, fbSame1 := FallbackJudge(HarnessCodex, "claude", envAll)
		if fb1 != "agy" || fbBin1 != fakeAgy || fbSame1 {
			t.Fatalf("FallbackJudge(claude) = (%q, %q, %v), want (agy, %q, false)", fb1, fbBin1, fbSame1, fakeAgy)
		}
		fb2, fbBin2, fbSame2 := FallbackJudge(HarnessCodex, "agy", envAll)
		if fb2 != "codex" || fbBin2 != fakeCodex || !fbSame2 {
			t.Fatalf("FallbackJudge(agy) = (%q, %q, %v), want (codex, %q, true)", fb2, fbBin2, fbSame2, fakeCodex)
		}
		fb3, _, _ := FallbackJudge(HarnessCodex, "codex", envAll)
		if fb3 != "" {
			t.Fatalf("FallbackJudge(codex) = %q, want empty", fb3)
		}
	})

	t.Run("RETRO_CODEX_UNDER_TEST_BIN alone does not invoke PATH claude or agy", func(t *testing.T) {
		envOnly := []string{"PATH=" + dir, "RETRO_CODEX_UNDER_TEST_BIN=" + fakeUnderTest}
		if got := LocateClaudeJudge(envOnly); got != "" {
			t.Fatalf("LocateClaudeJudge = %q, want empty", got)
		}
		if got := LocateAgyJudge(envOnly); got != "" {
			t.Fatalf("LocateAgyJudge = %q, want empty", got)
		}
		if got := LocateCodex(envOnly); got != "" {
			t.Fatalf("LocateCodex = %q, want empty", got)
		}
		j, b, same := ChooseInitialJudge(HarnessCodex, envOnly)
		if j != "codex" || b != fakeUnderTest || !same {
			t.Fatalf("ChooseInitialJudge(only under-test) = (%q, %q, %v), want (codex, %q, true)", j, b, same, fakeUnderTest)
		}
	})

	t.Run("without claude falls back to cross-family agy", func(t *testing.T) {
		envAgy := []string{"PATH=" + dir, "RETRO_CODEX_UNDER_TEST_BIN=" + fakeUnderTest, "RETRO_AGY_BIN=" + fakeAgy}
		j, b, same := ChooseInitialJudge(HarnessCodex, envAgy)
		if j != "agy" || b != fakeAgy || same {
			t.Fatalf("ChooseInitialJudge(agy) = (%q, %q, %v), want (agy, %q, false)", j, b, same, fakeAgy)
		}
	})
}

func TestAdaptPromptForHarness(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		harness string
		in      string
		wantSub []string
		exact   string
	}{
		{
			name:    "codex leading slash with args",
			harness: HarnessCodex,
			in:      "/idea-loop:issue-session 803\n补充说明",
			wantSub: []string{"idea-loop:issue-session", "SKILL.md", "803\n补充说明"},
		},
		{
			name:    "codex leading slash without args",
			harness: HarnessCodex,
			in:      "  /idea-loop:retro  ",
			wantSub: []string{"idea-loop:retro", "SKILL.md"},
		},
		{
			name:    "codex non-leading slash untouched",
			harness: HarnessCodex,
			in:      "请帮我检查为什么提示跑 /idea-loop:setup 没反应",
			exact:   "请帮我检查为什么提示跑 /idea-loop:setup 没反应",
		},
		{
			name:    "codex filesystem path untouched",
			harness: HarnessCodex,
			in:      "/usr/local/bin/dyna status",
			exact:   "/usr/local/bin/dyna status",
		},
		{
			name:    "claude leading slash untouched",
			harness: HarnessClaude,
			in:      "/idea-loop:issue-session 803",
			exact:   "/idea-loop:issue-session 803",
		},
		{
			name:    "agy leading slash untouched",
			harness: HarnessAgy,
			in:      "/idea-loop:issue-session 803",
			exact:   "/idea-loop:issue-session 803",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := AdaptPromptForHarness(tc.in, tc.harness)
			if tc.exact != "" {
				if got != tc.exact {
					t.Fatalf("got %q, want %q", got, tc.exact)
				}
				return
			}
			if strings.HasPrefix(strings.TrimSpace(got), "/") {
				t.Fatalf("rewritten prompt must not start with /: %q", got)
			}
			for _, sub := range tc.wantSub {
				if !strings.Contains(got, sub) {
					t.Fatalf("got %q, want substring %q", got, sub)
				}
			}
		})
	}
}

func TestStageCodexHomeMissingAuthFailsInRealMode(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	srcPlugin := filepath.Join(root, "idea-loop")
	_ = os.MkdirAll(filepath.Join(srcPlugin, ".codex-plugin"), 0o755)
	_ = os.WriteFile(filepath.Join(srcPlugin, ".codex-plugin", "plugin.json"), []byte(`{"name":"idea-loop","version":"0.0.1"}`), 0o644)

	hostEnv := []string{
		"HOME=" + filepath.Join(root, "empty-home"),
		"PATH=/usr/bin:/bin",
	}
	_, err := StageCodexHome(CodexHomeOptions{
		TmpBase:     root,
		SrcPlugin:   srcPlugin,
		AfterPlugin: srcPlugin,
		HostEnv:     hostEnv,
		ExecEnv:     hostEnv,
	})
	if err == nil {
		t.Fatal("expected error when host auth.json is missing in non-fake mode")
	}
	var exit *nexterr.Exit
	if !errors.As(err, &exit) || exit.Code != ExitBadArgs {
		t.Fatalf("err = %v, want ExitBadArgs (2)", err)
	}
}

func TestStageCodexHomeAndRunHarnessSessionStripForeignHostMarkers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	envLog := filepath.Join(root, "codex-env.jsonl")
	fakeBin := filepath.Join(root, "fake-codex")
	script := `#!/usr/bin/env node
const fs = require('node:fs');
const args = process.argv.slice(2);
const keys = [
  'ORCA_APP_VERSION',
  'ANTIGRAVITY_APP_DATA_DIR',
  'ANTIGRAVITY_AGENT',
  'ANTIGRAVITY_CONVERSATION_ID',
  'CLAUDECODE',
  'CLAUDE_CODE_ENTRYPOINT',
  'CLAUDE_CODE_SESSION_ID',
  'CLAUDE_PID',
];
const captured = {};
for (const k of keys) {
  if (Object.prototype.hasOwnProperty.call(process.env, k)) captured[k] = process.env[k];
}
fs.appendFileSync(process.env.FAKE_ENV_LOG, JSON.stringify({ cmd: args.slice(0, 3), env: captured }) + '\n');
if (args[0] === 'plugin' && args[1] === 'marketplace' && args[2] === 'add') {
  process.stdout.write(JSON.stringify({ marketplaceName: 'eval-local' }) + '\n');
  process.exit(0);
}
if (args[0] === 'plugin' && args[1] === 'add') {
  process.stdout.write(JSON.stringify({ installedPath: process.env.CODEX_HOME }) + '\n');
  process.exit(0);
}
process.stdout.write(JSON.stringify({ type: 'thread.started', thread_id: 't-1' }) + '\n');
process.stdout.write(JSON.stringify({ type: 'item.completed', item: { id: 'm1', type: 'agent_message', text: 'ok' } }) + '\n');
process.stdout.write(JSON.stringify({ type: 'turn.completed', usage: { input_tokens: 1, output_tokens: 1 } }) + '\n');
`
	if err := os.WriteFile(fakeBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	srcPlugin := filepath.Join(root, "idea-loop")
	_ = os.MkdirAll(filepath.Join(srcPlugin, ".codex-plugin"), 0o755)
	_ = os.WriteFile(filepath.Join(srcPlugin, ".codex-plugin", "plugin.json"), []byte(`{"name":"idea-loop","version":"0.0.1"}`), 0o644)
	_ = os.MkdirAll(filepath.Join(srcPlugin, "runtime"), 0o755)
	_ = os.WriteFile(filepath.Join(srcPlugin, "runtime", "orca.md"), []byte("# orca\n\n标记：`ORCA_APP_VERSION`\n\n## 推送\n\n无\n"), 0o644)
	_ = os.WriteFile(filepath.Join(srcPlugin, "runtime", "orca-antigravity.md"), []byte("# orca-antigravity\n\n标记：`ORCA_APP_VERSION` + `ANTIGRAVITY_APP_DATA_DIR`\n基于：orca\n\n## 推送\n\n无\n"), 0o644)
	_ = os.WriteFile(filepath.Join(srcPlugin, "runtime", "orca-codex.md"), []byte("# orca-codex\n\n标记：`ORCA_APP_VERSION` + `CODEX_THREAD_ID`\n基于：orca\n\n## 推送\n\n无\n"), 0o644)

	parentEnv := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + root,
		"FAKE_ENV_LOG=" + envLog,
		"RETRO_CODEX_UNDER_TEST_BIN=" + fakeBin,
		"ORCA_APP_VERSION=1.2.3",
		"ANTIGRAVITY_APP_DATA_DIR=/tmp/agy",
		"ANTIGRAVITY_AGENT=1",
		"ANTIGRAVITY_CONVERSATION_ID=conv-1",
		"CLAUDECODE=1",
		"CLAUDE_CODE_ENTRYPOINT=cli",
		"CLAUDE_CODE_SESSION_ID=sess-1",
		"CLAUDE_PID=99999",
	}

	staged, err := StageCodexHome(CodexHomeOptions{
		TmpBase:     root,
		SrcPlugin:   srcPlugin,
		AfterPlugin: srcPlugin,
		HostEnv:     parentEnv,
		ExecEnv:     parentEnv,
	})
	if err != nil {
		t.Fatalf("StageCodexHome: %v", err)
	}
	defer staged.Remove()

	runEnv := setEnvVar(parentEnv, "CODEX_HOME", staged.CodexHome)
	sum, err := RunHarnessSession(HarnessRunOptions{
		Harness: HarnessCodex,
		Prompt:  "hello",
		Cwd:     root,
		Env:     runEnv,
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("RunHarnessSession: %v", err)
	}
	if sum.ExitCode != 0 {
		t.Fatalf("exit %d, stderr %q", sum.ExitCode, sum.Stderr)
	}

	raw, err := os.ReadFile(envLog)
	if err != nil {
		t.Fatalf("read env log: %v", err)
	}
	var records []struct {
		Cmd []string          `json:"cmd"`
		Env map[string]string `json:"env"`
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var rec struct {
			Cmd []string          `json:"cmd"`
			Env map[string]string `json:"env"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		records = append(records, rec)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 codex invocations (marketplace add, plugin add, exec), got %d", len(records))
	}
	foreign := []string{
		"ANTIGRAVITY_APP_DATA_DIR",
		"ANTIGRAVITY_AGENT",
		"ANTIGRAVITY_CONVERSATION_ID",
		"CLAUDECODE",
		"CLAUDE_CODE_ENTRYPOINT",
		"CLAUDE_CODE_SESSION_ID",
		"CLAUDE_PID",
	}
	for _, rec := range records {
		if rec.Env["ORCA_APP_VERSION"] != "1.2.3" {
			t.Errorf("cmd %v: ORCA_APP_VERSION = %q, want 1.2.3", rec.Cmd, rec.Env["ORCA_APP_VERSION"])
		}
		for _, k := range foreign {
			if v, ok := rec.Env[k]; ok {
				t.Errorf("cmd %v: foreign host marker %s=%q leaked", rec.Cmd, k, v)
			}
		}
		det, err := rt.Detect(func(k string) string {
			switch k {
			case "CODEX_THREAD_ID":
				return "thread-1"
			case "IDEA_LOOP_PLUGIN_ROOT":
				return srcPlugin
			default:
				return rec.Env[k]
			}
		}, t.TempDir())
		if err != nil {
			t.Fatalf("cmd %v: rt.Detect: %v", rec.Cmd, err)
		}
		if det.Name != "orca-codex" || len(det.Notes) != 0 {
			t.Fatalf("cmd %v: rt.Detect = (name=%q, notes=%v), want (orca-codex, nil)", rec.Cmd, det.Name, det.Notes)
		}
	}
}
