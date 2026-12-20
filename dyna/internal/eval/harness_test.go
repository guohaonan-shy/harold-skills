package eval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/agent"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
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
		{"codex", "", true},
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
