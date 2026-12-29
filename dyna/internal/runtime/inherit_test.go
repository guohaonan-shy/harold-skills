package runtime_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

func TestCompoundMarkersAndSpecificity(t *testing.T) {
	if ms, ok := rt.MarkersOf("# a\n\n标记：`VAR_A` + `VAR_B`\n"); !ok || len(ms) != 2 || ms[0] != "VAR_A" || ms[1] != "VAR_B" {
		t.Fatalf("MarkersOf compound: got %v ok=%v", ms, ok)
	}
	if ms, ok := rt.MarkersOf("# a\n\n标记：`VAR_A` + `VAR_A`\n"); !ok || len(ms) != 1 || ms[0] != "VAR_A" {
		t.Fatalf("MarkersOf dedup: got %v ok=%v", ms, ok)
	}
	if _, ok := rt.MarkersOf("# a\n\n标记：`VAR_A` + bad\n"); ok {
		t.Fatal("expected invalid compound marker to fail")
	}

	base := "# alpha\n\n标记：`VAR_A`\n\n## 推送\n\nalpha 推送\n"
	child := "# alpha-beta\n\n标记：`VAR_A` + `VAR_B`\n\n## 推送\n\nalpha-beta 推送\n"
	peer := "# alpha-gamma\n\n标记：`VAR_A` + `VAR_C`\n\n## 推送\n\nalpha-gamma 推送\n"
	h := homeWith(t, map[string]string{
		"alpha.md":       base,
		"alpha-beta.md":  child,
		"alpha-gamma.md": peer,
	})

	// Only VAR_A -> alpha
	if r := dyna(env("IDEA_LOOP_HOME", h, "VAR_A", "1"), "runtime", "name"); r.code != 0 || r.stdout != "alpha\n" {
		t.Fatalf("only VAR_A: %+v", r)
	}
	// Only VAR_B -> no match
	if r := dyna(env("IDEA_LOOP_HOME", h, "VAR_B", "1"), "runtime", "name"); r.code != 1 {
		t.Fatalf("only VAR_B should not match: %+v", r)
	}
	// VAR_A + VAR_B -> alpha-beta wins cleanly with no conflict note
	if r := dyna(env("IDEA_LOOP_HOME", h, "VAR_A", "1", "VAR_B", "1"), "runtime", "name"); r.code != 0 || r.stdout != "alpha-beta\n" {
		t.Fatalf("VAR_A + VAR_B: %+v", r)
	}
	if r := dyna(env("IDEA_LOOP_HOME", h, "VAR_A", "1", "VAR_B", "1"), "runtime", "inject", "reference"); r.code != 0 || strings.Contains(r.stdout, "同时有值") {
		t.Fatalf("most-specific match should have no conflict note: %+v", r)
	}
	// Equal-specificity tie (VAR_A + VAR_B and VAR_A + VAR_C) -> alphabetical + conflict note
	if r := dyna(env("IDEA_LOOP_HOME", h, "VAR_A", "1", "VAR_B", "1", "VAR_C", "1"), "runtime", "inject", "reference"); r.code != 0 || !strings.Contains(r.stdout, "同时有值") || !strings.Contains(r.stdout, "用了 alpha-beta") {
		t.Fatalf("equal specificity tie should report note: %+v", r)
	}
}

func TestBaseInheritanceMergeShowInjectAndMultiLevel(t *testing.T) {
	base := "# alpha\n\n标记：`VAR_A`\n\n基础共享说明。\n\n## 定时任务\n\nalpha 定时任务\n\n## 推送\n\nalpha 推送\n\n## 向人提问\n\nalpha 提问\n"
	child := "# alpha-sub\n\n标记：`VAR_A` + `VAR_B`\n基于：alpha\n\n子环境补充。\n\n## 向人提问\n\nalpha-sub 提问\n"
	grand := "# alpha-leaf\n\n标记：`VAR_A` + `VAR_B` + `VAR_C`\n基于：`alpha-sub`\n\n## 推送\n\nalpha-leaf 推送\n"

	h := homeWith(t, map[string]string{
		"alpha.md":      base,
		"alpha-sub.md":  child,
		"alpha-leaf.md": grand,
	})

	// Child inherits 定时任务 & 推送, overrides 向人提问, keeps base intro + child intro
	eSub := env("IDEA_LOOP_HOME", h, "VAR_A", "1", "VAR_B", "1")
	if r := dyna(eSub, "runtime", "show", "定时任务"); r.code != 0 || !strings.Contains(r.stdout, "alpha 定时任务") {
		t.Fatalf("child inherited 定时任务: %+v", r)
	}
	if r := dyna(eSub, "runtime", "show", "向人提问"); r.code != 0 || !strings.Contains(r.stdout, "alpha-sub 提问") || strings.Contains(r.stdout, "alpha 提问") {
		t.Fatalf("child overridden 向人提问: %+v", r)
	}
	ref := dyna(eSub, "runtime", "inject", "reference")
	if ref.code != 0 {
		t.Fatalf("inject reference: %+v", ref)
	}
	for _, want := range []string{"基础共享说明", "子环境补充", "alpha 定时任务", "alpha 推送", "alpha-sub 提问"} {
		if !strings.Contains(ref.stdout, want) {
			t.Fatalf("merged reference missing %q:\n%s", want, ref.stdout)
		}
	}
	if strings.Contains(ref.stdout, "alpha 提问") {
		t.Fatalf("overridden section leaked into merged reference:\n%s", ref.stdout)
	}

	// Multi-level grandchild overrides 推送, inherits 向人提问 from child and 定时任务 from base
	eLeaf := env("IDEA_LOOP_HOME", h, "VAR_A", "1", "VAR_B", "1", "VAR_C", "1")
	if r := dyna(eLeaf, "runtime", "show", "推送"); r.code != 0 || !strings.Contains(r.stdout, "alpha-leaf 推送") {
		t.Fatalf("leaf overridden 推送: %+v", r)
	}
	if r := dyna(eLeaf, "runtime", "show", "向人提问"); r.code != 0 || !strings.Contains(r.stdout, "alpha-sub 提问") {
		t.Fatalf("leaf inherited 向人提问 from child: %+v", r)
	}
	if r := dyna(eLeaf, "runtime", "show", "定时任务"); r.code != 0 || !strings.Contains(r.stdout, "alpha 定时任务") {
		t.Fatalf("leaf inherited 定时任务 from base: %+v", r)
	}
}

func TestBaseInheritanceCycleAndMissingBaseErrors(t *testing.T) {
	// Missing base
	hMissing := homeWith(t, map[string]string{
		"orphan.md": "# orphan\n\n标记：`ORPHAN`\n基于：ghost\n\n## 推送\n\nx\n",
	})
	if r := dyna(env("IDEA_LOOP_HOME", hMissing, "ORPHAN", "1"), "runtime", "show", "推送"); r.code != 1 || !strings.Contains(r.stderr, "ghost") {
		t.Fatalf("missing base show: %+v", r)
	}
	if r := dyna(env("IDEA_LOOP_HOME", hMissing, "ORPHAN", "1"), "runtime", "inject", "reference"); r.code != 1 || !strings.Contains(r.stderr, "ghost") {
		t.Fatalf("missing base inject: %+v", r)
	}
	if r := dyna(env("IDEA_LOOP_HOME", hMissing), "runtime", "check"); r.code != 1 || !strings.Contains(r.stdout, "ghost") {
		t.Fatalf("missing base check: %+v", r)
	}

	// Cycle: a -> b -> a
	hCycle := homeWith(t, map[string]string{
		"a.md": "# a\n\n标记：`A`\n基于：b\n\n## 推送\n\na\n",
		"b.md": "# b\n\n标记：`B`\n基于：a\n\n## 推送\n\nb\n",
	})
	if r := dyna(env("IDEA_LOOP_HOME", hCycle, "A", "1"), "runtime", "show", "推送"); r.code != 1 || !strings.Contains(r.stderr, "循环") {
		t.Fatalf("cycle show: %+v", r)
	}
	if r := dyna(env("IDEA_LOOP_HOME", hCycle), "runtime", "check"); r.code != 1 || !strings.Contains(r.stdout, "循环") {
		t.Fatalf("cycle check: %+v", r)
	}

	// Self cycle: s -> s
	hSelf := homeWith(t, map[string]string{
		"s.md": "# s\n\n标记：`S`\n基于：s\n\n## 推送\n\ns\n",
	})
	if r := dyna(env("IDEA_LOOP_HOME", hSelf, "S", "1"), "runtime", "inject", "reference"); r.code != 1 || !strings.Contains(r.stderr, "循环") {
		t.Fatalf("self cycle: %+v", r)
	}
}

func TestRuntimeCheckPassesChildInheritingFromCompleteBase(t *testing.T) {
	caps, err := (rt.Plugin{Root: pluginRoot()}).Capabilities()
	if err != nil {
		t.Fatal(err)
	}
	var baseBuf strings.Builder
	baseBuf.WriteString("# base\n\n标记：`BASE_V`\n\n")
	for _, c := range caps {
		baseBuf.WriteString("## " + c + "\n\n没有\n\n")
	}
	child := "# child\n\n标记：`BASE_V` + `CHILD_V`\n基于：base\n\n## 推送\n\n没有\n"
	h := homeWith(t, map[string]string{
		"base.md":  baseBuf.String(),
		"child.md": child,
	})
	if r := dyna(env("IDEA_LOOP_HOME", h), "runtime", "check"); r.code != 0 {
		t.Fatalf("check should pass inherited child:\nstdout=%s\nstderr=%s", r.stdout, r.stderr)
	}
	// Checking the child file directly by path finds sibling base.md too
	childPath := filepath.Join(h, "runtime", "child.md")
	if r := dyna(env("IDEA_LOOP_HOME", noHome), "runtime", "check", childPath); r.code != 0 {
		t.Fatalf("check by file path should find sibling base.md:\nstdout=%s\nstderr=%s", r.stdout, r.stderr)
	}
}

func TestSessionStartHookCamelCaseJSONAndCwd(t *testing.T) {
	repo := projectWith(t, map[string]string{
		"proj.md": "# proj\n\n标记：`PROJ_V`\n\n## 推送\n\n项目推送\n",
	})
	var stdout, stderr bytes.Buffer
	stdin := strings.NewReader(`{"conversationId":"c1","hookEventName":"SessionStart","cwd":` + jsonString(repo) + `}`)
	code := app.Run([]string{"runtime", "inject", "reference", "--hook"}, app.IO{
		Stdin:  stdin,
		Stdout: &stdout,
		Stderr: &stderr,
		Env:    envFunc(env("IDEA_LOOP_HOME", noHome, "PROJ_V", "1")),
		// Cwd intentionally empty so hook reads ev.Cwd from stdin JSON
	})
	if code != 0 {
		t.Fatalf("exit %d stderr=%s", code, stderr.String())
	}
	var parsed struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json %q: %v", stdout.String(), err)
	}
	if len(parsed.InjectSteps) != 1 || !strings.Contains(parsed.InjectSteps[0].SystemMessage.SystemMessage, "项目推送") {
		t.Fatalf("expected project runtime from camelCase cwd, got %s", stdout.String())
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func envFunc(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestPluginOrcaCodexRuntimeDetectionInheritanceAndCheck(t *testing.T) {
	p := pluginRoot()
	base := map[string]string{
		rt.EnvPluginRoot: p,
		"IDEA_LOOP_HOME": noHome,
		"HOME":           noUser,
	}
	withEnv := func(kv ...string) map[string]string {
		m := make(map[string]string, len(base)+len(kv)/2)
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}

	if r := dyna(withEnv("ORCA_APP_VERSION", "1.0.0"), "runtime", "name"); r.code != 0 || r.stdout != "orca\n" {
		t.Fatalf("orca only: %+v", r)
	}
	if r := dyna(withEnv("ORCA_APP_VERSION", "1.0.0", "ANTIGRAVITY_APP_DATA_DIR", "/tmp/agy"), "runtime", "name"); r.code != 0 || r.stdout != "orca-antigravity\n" {
		t.Fatalf("orca-antigravity: %+v", r)
	}
	codexEnv := withEnv("ORCA_APP_VERSION", "1.0.0", "CODEX_THREAD_ID", "thread-123")
	if r := dyna(codexEnv, "runtime", "name"); r.code != 0 || r.stdout != "orca-codex\n" {
		t.Fatalf("orca-codex: %+v", r)
	}

	if r := dyna(base, "runtime", "check"); r.code != 0 {
		t.Fatalf("runtime check failed:\nstdout=%s\nstderr=%s", r.stdout, r.stderr)
	}

	full := dyna(codexEnv, "runtime", "inject", "reference")
	if full.code != 0 {
		t.Fatalf("runtime inject reference failed: %+v", full)
	}
	for _, heading := range []string{
		"## 定时任务", "## 会话内循环", "## 会话管理", "## 子代理",
		"## 浏览器", "## 交互浏览器", "## 向人提问", "## 发布审阅页",
		"## 推送", "## 发文件给人", "## 调用 MCP", "## 装与设置", "## 盯 PR",
	} {
		if !strings.Contains(full.stdout, heading) {
			t.Errorf("runtime inject reference missing section %q", heading)
		}
	}

	checkSection := func(capName string, mustHave, mustNotHave []string) {
		t.Helper()
		r := dyna(codexEnv, "runtime", "show", capName)
		if r.code != 0 {
			t.Fatalf("show %s: %+v", capName, r)
		}
		for _, want := range mustHave {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("show %s missing %q:\n%s", capName, want, r.stdout)
			}
		}
		for _, ban := range mustNotHave {
			if strings.Contains(r.stdout, ban) {
				t.Errorf("show %s must not contain %q:\n%s", capName, ban, r.stdout)
			}
		}
	}

	checkSection("会话内循环", []string{"没有"}, []string{"CronCreate", "ToolSearch"})
	checkSection("会话管理", []string{"~/.codex/sessions/", "CODEX_THREAD_ID", `dyna session close "$P"`}, []string{"--end-self", "~/.claude/projects"})
	checkSection("子代理", []string{"dyna agent tier resolve", "spawn_agent", "send_input", "wait", "worker-contract.md", "dyna worktree add", "dyna worktree remove", "dyna agent spawn"}, []string{"原生 `Agent`", "SendMessage"})
	checkSection("向人提问", []string{"编号选项", "orca orchestration ask"}, []string{"AskUserQuestion"})
	checkSection("调用 MCP", []string{"mcp__"}, []string{"ToolSearch", "~/.claude.json"})
	checkSection("装与设置", []string{"~/.codex/config.toml", "codex plugin marketplace add", "codex plugin add", "/hooks", "orca mcp list --json"}, []string{"claude mcp add", "~/.claude/settings.json"})
}

func TestPluginOrcaWatchPRCapabilityCheckAndInheritance(t *testing.T) {
	p := pluginRoot()
	base := map[string]string{
		rt.EnvPluginRoot: p,
		"IDEA_LOOP_HOME": noHome,
		"HOME":           noUser,
	}
	withEnv := func(kv ...string) map[string]string {
		m := make(map[string]string, len(base)+len(kv)/2)
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}

	if r := dyna(base, "runtime", "check"); r.code != 0 {
		t.Fatalf("runtime check failed:\nstdout=%s\nstderr=%s", r.stdout, r.stderr)
	}

	envs := []struct {
		name string
		env  map[string]string
	}{
		{"orca", withEnv("ORCA_APP_VERSION", "1.0.0")},
		{"orca-antigravity", withEnv("ORCA_APP_VERSION", "1.0.0", "ANTIGRAVITY_APP_DATA_DIR", "/tmp/agy")},
		{"orca-codex", withEnv("ORCA_APP_VERSION", "1.0.0", "CODEX_THREAD_ID", "thread-123")},
	}
	for _, tc := range envs {
		if r := dyna(tc.env, "runtime", "name"); r.code != 0 || strings.TrimSpace(r.stdout) != tc.name {
			t.Fatalf("%s detection: %+v", tc.name, r)
		}
		r := dyna(tc.env, "runtime", "show", "盯 PR")
		if r.code != 0 {
			t.Fatalf("%s show 盯 PR: %+v", tc.name, r)
		}
		for _, want := range []string{"挂载监听", "取消监听", "orca automations watch-pr", "--once", "24h", "orca.watch-pr.bot", "orca automations remove"} {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("%s show 盯 PR missing %q:\n%s", tc.name, want, r.stdout)
			}
		}
		if strings.Contains(r.stdout, "Harold 2nd Brain") {
			t.Errorf("%s show 盯 PR must not hardcode personal bot name:\n%s", tc.name, r.stdout)
		}
	}
}
