package home_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestMemoryFeedbackListsPendingTopLevelAndNestedAndFiltersHandled(t *testing.T) {
	m := newMemHome(t)
	projMem := filepath.Join(m.home, "projects", "acme-shop", "memory")

	put(t, m.memory, map[string]string{
		"MEMORY.md": "# Memory\n",
		"top-level-pending.md": strings.Join([]string{
			"---",
			"name: top-level-rule",
			"description: 顶层 type feedback 待判条目",
			"type: feedback",
			"---",
			"",
			"不要在提交里带上本地临时配置。",
			"",
		}, "\n"),
		"nested-pending.md": strings.Join([]string{
			"---",
			"name: nested-rule",
			"description: 嵌套 metadata.type feedback 待判条目",
			"metadata:",
			"  node_type: memory",
			"  type: feedback",
			"---",
			"",
			"重建符号链接要用 ln -sfn。",
			"",
		}, "\n"),
		"already-mechanized.md": strings.Join([]string{
			"---",
			"name: done-rule",
			"description: 已机械化条目",
			"type: feedback",
			"---",
			"",
			"禁止把密钥写进日志。",
			"",
			"机械化：PR #123（scripts/no-secret.test.mjs）",
			"",
		}, "\n"),
		"not-mechanizable.md": strings.Join([]string{
			"---",
			"name: pref-rule",
			"description: 已判不可机械化条目",
			"metadata:",
			"  type: feedback",
			"---",
			"",
			"回复保持简短直给。",
			"",
			"不可机械化：纯沟通语气偏好，无法脚本判定",
			"",
		}, "\n"),
		"user-note.md": strings.Join([]string{
			"---",
			"name: user-profile",
			"description: 非 feedback 记忆",
			"type: user",
			"---",
			"",
			"偏好中文交流。",
			"",
		}, "\n"),
		"graduated/old-feedback.md": strings.Join([]string{
			"---",
			"name: old-rule",
			"description: 已毕业目录中的 feedback",
			"type: feedback",
			"---",
			"",
			"历史规则。",
			"",
		}, "\n"),
	})

	put(t, projMem, map[string]string{
		"MEMORY.md": "# acme-shop\n",
		"proj-pending.md": strings.Join([]string{
			"---",
			"name: proj-rule",
			"description: 项目记忆里的待判 feedback",
			"metadata:",
			"  type: feedback",
			"---",
			"",
			"项目内禁止直接改生产配置。",
			"",
		}, "\n"),
		"proj-done.md": strings.Join([]string{
			"---",
			"name: proj-done",
			"description: 项目内已机械化",
			"type: feedback",
			"---",
			"",
			"已落地检查。",
			"",
			"- 机械化：进行中（2026-12-20）",
			"",
		}, "\n"),
		"graduated/proj-old.md": strings.Join([]string{
			"---",
			"name: proj-old",
			"description: 项目已毕业条目",
			"type: feedback",
			"---",
			"",
			"旧规则。",
			"",
		}, "\n"),
	})

	// Default home (from IDEA_LOOP_HOME) with --json
	rj := m.run(m.root, "home", "memory", "feedback", "--json").ok(t)
	var out struct {
		Home  string `json:"home"`
		Count int    `json:"count"`
		Items []struct {
			Path    string `json:"path"`
			RelPath string `json:"relPath"`
			Project string `json:"project"`
			Name    string `json:"name"`
			Summary string `json:"summary"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(rj.out), &out); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, rj.out)
	}
	if out.Count != 3 || len(out.Items) != 3 {
		t.Fatalf("want 3 pending items, got %d: %+v", out.Count, out.Items)
	}

	got := map[string]struct {
		project string
		summary string
	}{}
	for _, it := range out.Items {
		got[it.RelPath] = struct {
			project string
			summary string
		}{it.Project, it.Summary}
	}
	want := map[string]struct {
		project string
		summary string
	}{
		"memory/nested-pending.md":                  {"global", "嵌套 metadata.type feedback 待判条目"},
		"memory/top-level-pending.md":               {"global", "顶层 type feedback 待判条目"},
		"projects/acme-shop/memory/proj-pending.md": {"acme-shop", "项目记忆里的待判 feedback"},
	}
	for k, wv := range want {
		gv, ok := got[k]
		if !ok {
			t.Errorf("missing expected item %q in %+v", k, got)
			continue
		}
		if gv.project != wv.project || gv.summary != wv.summary {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", k, gv.project, gv.summary, wv.project, wv.summary)
		}
	}

	// Explicit home path argument with default text output
	rt := m.run(m.root, "home", "memory", "feedback", m.home).ok(t)
	if !strings.Contains(rt.out, "3 条") ||
		!strings.Contains(rt.out, "top-level-pending.md") ||
		!strings.Contains(rt.out, "nested-pending.md") ||
		!strings.Contains(rt.out, "proj-pending.md") ||
		strings.Contains(rt.out, "already-mechanized.md") ||
		strings.Contains(rt.out, "not-mechanizable.md") ||
		strings.Contains(rt.out, "graduated") {
		t.Fatalf("unexpected text output:\n%s", rt.out)
	}
}
