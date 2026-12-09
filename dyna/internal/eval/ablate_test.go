package eval

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

var (
	ablateDesignFiles = []string{
		"skills/design/uiux-design/references/design/critique.md",
		"skills/design/uiux-design/references/design/design-law.md",
		"skills/design/uiux-design/references/design/motion.md",
	}
	ablateRoots = []string{"/tmp/rand1/idea-loop", "/private/tmp/rand1/idea-loop"}
)

func ablateSampleCase() Case {
	return caseFromRaw("demo-case", map[string]any{
		"commit":     "a1b2c3d",
		"prompt":     "给结果页顶部加一个徽章组件",
		"stop_at":    "交付给人的最终方案",
		"question":   "方案是否给出了清晰的层级与克制的动效规范？",
		"quote":      "别做成廉价的贴纸",
		"size":       "small",
		"size_basis": "单 skill",
	})
}

func ablateToolEvent(seq *int, name string, input map[string]any, parent any) map[string]any {
	*seq++
	return map[string]any{
		"type":               "assistant",
		"session_id":         "s1",
		"parent_tool_use_id": parent,
		"message": map[string]any{
			"content": []map[string]any{
				{
					"type":  "tool_use",
					"id":    fmt.Sprintf("x%d", *seq),
					"name":  name,
					"input": input,
				},
			},
		},
	}
}

func traceOfEvents(t *testing.T, events []map[string]any, roots, relDirs []string) *trace.Session {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "run.stream.jsonl")
	all := make([]map[string]any, 0, len(events)+1)
	all = append(all, map[string]any{"type": "system", "subtype": "init", "session_id": "s1"})
	all = append(all, events...)
	var buf bytes.Buffer
	for _, e := range all {
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	scope, err := trace.NewPluginScope(roots, relDirs)
	if err != nil {
		t.Fatalf("NewPluginScope: %v", err)
	}
	sess, err := trace.ReadSessionWith(file, trace.Deps{GitTop: gitTopBase}, scope)
	if err != nil {
		t.Fatalf("ReadSessionWith: %v", err)
	}
	return &sess
}

func makeAblatePluginFixture(t *testing.T) (root, plugin string) {
	t.Helper()
	tmp := t.TempDir()
	realTmp, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	plugin = filepath.Join(realTmp, "idea-loop")
	write := func(rel, body string) {
		full := filepath.Join(plugin, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".claude-plugin/plugin.json", `{"name":"idea-loop"}`)
	write("skills/design/uiux-design/SKILL.md", "# uiux-design\n\n## 步骤\n\n执行步骤。\n\n## 额外规则\n\n可消融条款。\n")
	write("skills/design/uiux-design/references/design/motion.md", "# Motion\n\n## 动效约束\n\n动效细节。\n\n## 保留节\n\n保留内容。\n")
	write("skills/design/uiux-design/references/design/critique.md", "# Critique\n\n评审细则。\n")
	write("skills/design/uiux-design/references/design/design-law.md", "# Design Law\n\n定律。\n")
	return realTmp, plugin
}

func parseAblateTestArgs(argv []string) (AblateOptions, error) {
	cmd := ablateCommand(Deps{})
	if err := cmd.ParseFlags(argv); err != nil {
		return AblateOptions{}, err
	}
	pos := cmd.Flags().Args()
	if err := cmd.Args(cmd, pos); err != nil {
		return AblateOptions{}, err
	}
	return parseAblateOptions(cmd, pos)
}

// TestRetroAblationUnit mirrors all 14 unit/helper tests from idea-loop/scripts/retro-ablation.test.mjs 1-to-1.
func TestRetroAblationUnit(t *testing.T) {
	t.Run("parseArgs parses subtraction ablation flags cleanly and keeps defaults when omitted", func(t *testing.T) {
		o, err := parseAblateTestArgs([]string{
			"skills/design/uiux-design/references/design/motion.md",
			"--section", "反模式",
			"--case", "demo-case",
			"--runs", "5",
			"--threshold", "0.75",
		})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if o.Target != "skills/design/uiux-design/references/design/motion.md" ||
			o.Section != "反模式" ||
			!o.SectionExplicit ||
			o.Case != "demo-case" ||
			o.Runs != 5 ||
			!o.RunsExplicit ||
			o.Threshold != 0.75 ||
			!o.ThresholdExplicit ||
			o.TimeoutMinExplicit {
			t.Fatalf("parsed mismatch: %+v", o)
		}

		d, err := parseAblateTestArgs([]string{
			"skills/design/uiux-design/references/design/",
			"--cases", "a, b",
			"--timeout-min", "12",
		})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if d.Target != "skills/design/uiux-design/references/design/" ||
			d.SectionExplicit ||
			d.Section != "" ||
			d.RunsExplicit ||
			d.Runs != DefaultAblationRuns ||
			d.ThresholdExplicit ||
			d.Threshold != DefaultAblationThreshold ||
			!reflect.DeepEqual(d.Cases, []string{"a", "b"}) ||
			d.TimeoutMin != 12 ||
			!d.TimeoutMinExplicit {
			t.Fatalf("defaults mismatch: %+v", d)
		}

		if _, err := parseAblateTestArgs([]string{}); err == nil {
			t.Fatal("missing target should fail")
		}
		for _, bad := range [][]string{
			{"skills/a.md", "--section"},
			{"skills/a.md", "--runs"},
			{"skills/a.md", "--threshold"},
		} {
			if _, err := parseAblateTestArgs(bad); err == nil || !strings.Contains(err.Error(), "needs an argument") {
				t.Errorf("%v: expected needs an argument, got %v", bad, err)
			}
		}
		if _, err := parseAblateTestArgs([]string{"skills/a.md", "--bogus"}); err == nil || !strings.Contains(err.Error(), "unknown flag") {
			t.Errorf("expected unknown flag for --bogus, got %v", err)
		}
	})

	t.Run("normalizeAblationTarget normalizes plugin-relative and repo-prefixed paths and rejects escapes or protected dirs", func(t *testing.T) {
		got, err := NormalizeAblationTarget("skills/design/uiux-design/references/design/", "idea-loop")
		if err != nil || got != "skills/design/uiux-design/references/design" {
			t.Fatalf("got=%q err=%v", got, err)
		}
		got, err = NormalizeAblationTarget("./idea-loop/skills/design/uiux-design/references/design/motion.md", "idea-loop")
		if err != nil || got != "skills/design/uiux-design/references/design/motion.md" {
			t.Fatalf("got=%q err=%v", got, err)
		}
		got, err = NormalizeAblationTarget(`skills\design\uiux-design\references\design\critique.md`, "idea-loop")
		if err != nil || got != "skills/design/uiux-design/references/design/critique.md" {
			t.Fatalf("got=%q err=%v", got, err)
		}
		cases := []struct {
			input string
			match string
		}{
			{"", "需要指定"},
			{"/etc/passwd", "绝对路径"},
			{"../secrets.md", `\.\.`},
			{"idea-loop", "整个插件目录"},
			{".claude-plugin/plugin.json", `\.claude-plugin`},
			{"evals/retro/cases/x", `evals/`},
		}
		for _, tc := range cases {
			_, err := NormalizeAblationTarget(tc.input, "idea-loop")
			if err == nil || !regexp.MustCompile(tc.match).MatchString(err.Error()) {
				t.Errorf("NormalizeAblationTarget(%q): expected match %q, got %v", tc.input, tc.match, err)
			}
		}
	})

	t.Run("removeMarkdownSection strips the matching section and nested subheadings while ignoring fenced code blocks", func(t *testing.T) {
		md := strings.Join([]string{
			"# 指南",
			"",
			"## 原则",
			"",
			"保留这段。",
			"",
			"```md",
			"## 要消融的规则",
			"代码块里的伪标题不该被匹配",
			"```",
			"",
			"## 要消融的规则",
			"",
			"正文第一行。",
			"",
			"### 子条款",
			"",
			"子条款随父章节一起删掉。",
			"",
			"## 后续章节",
			"",
			"这段必须保留。",
			"",
		}, "\n")

		res, err := RemoveMarkdownSection(md, "## 要消融的规则")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !res.Removed || res.MatchedHeading != "## 要消融的规则" || res.Level != 2 || res.RemovedChars <= 0 {
			t.Fatalf("unexpected res: %+v", res)
		}
		if !strings.Contains(res.Content, "保留这段。") ||
			!strings.Contains(res.Content, "代码块里的伪标题不该被匹配") ||
			strings.Contains(res.Content, "正文第一行") ||
			strings.Contains(res.Content, "子条款随父章节一起删掉") ||
			!strings.Contains(res.Content, "## 后续章节\n\n这段必须保留。") {
			t.Fatalf("unexpected stripped content:\n%s", res.Content)
		}

		// works without leading ## as well
		plain, err := RemoveMarkdownSection(md, "要消融的规则")
		if err != nil || !plain.Removed || plain.Content != res.Content {
			t.Fatalf("plain mismatch: %+v err=%v", plain, err)
		}

		// missing heading returns removed: false without mutating text
		miss, err := RemoveMarkdownSection(md, "不存在的标题")
		if err != nil || miss.Removed || miss.Content != md {
			t.Fatalf("miss mismatch: %+v err=%v", miss, err)
		}

		if _, err := RemoveMarkdownSection(md, "   "); err == nil || !strings.Contains(err.Error(), "非空") {
			t.Fatalf("expected 非空 error, got %v", err)
		}
	})

	t.Run("prepareAblatedPlugin deletes a single file in an isolated copy without mutating the source plugin", func(t *testing.T) {
		root, plugin := makeAblatePluginFixture(t)
		dest := filepath.Join(root, "isolated")
		rel := "skills/design/uiux-design/references/design/motion.md"
		res, err := PrepareAblatedPlugin(PrepareAblatedPluginOptions{BaselinePlugin: plugin, Target: rel, Dest: dest})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Kind != "file" || res.Target != rel || res.Section != nil || !reflect.DeepEqual(res.TargetFiles, []string{rel}) || res.RemovedBytes <= 0 {
			t.Fatalf("unexpected res: %+v", res)
		}
		if fileExists(filepath.Join(dest, filepath.FromSlash(rel))) {
			t.Fatal("removed in isolated copy")
		}
		if !fileExists(filepath.Join(dest, filepath.FromSlash("skills/design/uiux-design/references/design/critique.md"))) {
			t.Fatal("siblings preserved")
		}
		if !fileExists(filepath.Join(plugin, filepath.FromSlash(rel))) {
			t.Fatal("source plugin is untouched")
		}
	})

	t.Run("prepareAblatedPlugin deletes an entire reference directory in an isolated copy and enumerates all files", func(t *testing.T) {
		root, plugin := makeAblatePluginFixture(t)
		dest := filepath.Join(root, "isolated-dir")
		dirRel := "skills/design/uiux-design/references/design"
		res, err := PrepareAblatedPlugin(PrepareAblatedPluginOptions{
			BaselinePlugin: plugin,
			Target:         "idea-loop/" + dirRel + "/",
			Dest:           dest,
		})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res.Kind != "directory" || res.Target != dirRel || !reflect.DeepEqual(res.TargetFiles, ablateDesignFiles) {
			t.Fatalf("unexpected res: %+v", res)
		}
		if fileExists(filepath.Join(dest, filepath.FromSlash(dirRel))) {
			t.Fatal("directory removed in isolated copy")
		}
		if !fileExists(filepath.Join(dest, filepath.FromSlash("skills/design/uiux-design/SKILL.md"))) {
			t.Fatal("parent skill stays")
		}
		if !fileExists(filepath.Join(plugin, filepath.FromSlash(dirRel), "motion.md")) ||
			!fileExists(filepath.Join(plugin, filepath.FromSlash(dirRel), "critique.md")) {
			t.Fatal("source directory untouched")
		}
	})

	t.Run("prepareAblatedPlugin strips a single markdown section (via --ablate-section or path#heading) without mutating source", func(t *testing.T) {
		root, plugin := makeAblatePluginFixture(t)
		rel := "skills/design/uiux-design/references/design/motion.md"
		origBytes, err := os.ReadFile(filepath.Join(plugin, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		original := string(origBytes)
		dest1 := filepath.Join(root, "isolated-sec-1")
		sec := "动效约束"
		res1, err := PrepareAblatedPlugin(PrepareAblatedPluginOptions{
			BaselinePlugin: plugin,
			Target:         rel,
			Section:        &sec,
			Dest:           dest1,
		})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res1.Kind != "section" || res1.Section == nil || *res1.Section != "## 动效约束" || !reflect.DeepEqual(res1.TargetFiles, []string{rel}) {
			t.Fatalf("unexpected res1: %+v", res1)
		}
		ablated1Bytes, err := os.ReadFile(filepath.Join(dest1, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		ablated1 := string(ablated1Bytes)
		if strings.Contains(ablated1, "动效细节") || !strings.Contains(ablated1, "保留内容") {
			t.Fatalf("unexpected ablated1:\n%s", ablated1)
		}
		afterOrig, _ := os.ReadFile(filepath.Join(plugin, filepath.FromSlash(rel)))
		if string(afterOrig) != original {
			t.Fatal("source file untouched")
		}

		dest2 := filepath.Join(root, "isolated-sec-2")
		res2, err := PrepareAblatedPlugin(PrepareAblatedPluginOptions{
			BaselinePlugin: plugin,
			Target:         rel + "#动效约束",
			Dest:           dest2,
		})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if res2.Kind != "section" {
			t.Fatalf("unexpected res2: %+v", res2)
		}
		ablated2Bytes, err := os.ReadFile(filepath.Join(dest2, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if string(ablated2Bytes) != ablated1 {
			t.Fatalf("path#heading output differs:\n%s\nvs\n%s", string(ablated2Bytes), ablated1)
		}
	})

	t.Run("prepareAblatedPlugin rejects missing targets, section on directory, missing section, empty section, and symlink escapes", func(t *testing.T) {
		root, plugin := makeAblatePluginFixture(t)
		outside := filepath.Join(root, "outside.md")
		if err := os.WriteFile(outside, []byte("secret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(plugin, "escape.md")); err != nil {
			t.Fatal(err)
		}
		secX := "X"
		secMiss := "找不到"
		secBlank := "  "

		checks := []struct {
			opts  PrepareAblatedPluginOptions
			match string
		}{
			{PrepareAblatedPluginOptions{BaselinePlugin: plugin, Target: "skills/nope.md", Dest: filepath.Join(root, "d1")}, "不存在"},
			{PrepareAblatedPluginOptions{BaselinePlugin: plugin, Target: "skills/design/uiux-design/references/design", Section: &secX, Dest: filepath.Join(root, "d2")}, "只能用于单个文件"},
			{PrepareAblatedPluginOptions{BaselinePlugin: plugin, Target: "skills/design/uiux-design/references/design/motion.md", Section: &secMiss, Dest: filepath.Join(root, "d3")}, "找不到标题"},
			{PrepareAblatedPluginOptions{BaselinePlugin: plugin, Target: "skills/design/uiux-design/references/design/motion.md", Section: &secBlank, Dest: filepath.Join(root, "d4")}, "非空"},
			{PrepareAblatedPluginOptions{BaselinePlugin: plugin, Target: "escape.md", Dest: filepath.Join(root, "d5")}, "超出插件目录"},
		}
		for i, c := range checks {
			_, err := PrepareAblatedPlugin(c.opts)
			if err == nil || !strings.Contains(err.Error(), c.match) {
				t.Errorf("check %d: expected %q, got %v", i, c.match, err)
			}
		}
	})

	t.Run("auditTranscriptReads detects 0-read dead docs when baseline never opens target files", func(t *testing.T) {
		seq := 0
		events := []map[string]any{
			ablateToolEvent(&seq, "Read", map[string]any{"file_path": "/tmp/rand1/idea-loop/skills/design/uiux-design/SKILL.md"}, nil),
			ablateToolEvent(&seq, "Read", map[string]any{"file_path": "/elsewhere/idea-loop/skills/design/uiux-design/references/design/motion.md"}, nil),
			ablateToolEvent(&seq, "Bash", map[string]any{"command": "cat /tmp/rand1/idea-loop/skills/design/uiux-design/references/design/motion.md.bak"}, nil),
			ablateToolEvent(&seq, "Bash", map[string]any{"command": "ls skills/design/uiux-design/references/design"}, nil),
			{"type": "result", "session_id": "s1", "result": "done"},
		}
		tr := traceOfEvents(t, events, ablateRoots, []string{"idea-loop"})
		audit := AuditTranscriptReads(tr, ablateDesignFiles)
		wantByFile := map[string]int{
			"skills/design/uiux-design/references/design/critique.md":   0,
			"skills/design/uiux-design/references/design/design-law.md": 0,
			"skills/design/uiux-design/references/design/motion.md":     0,
		}
		if audit.TotalReads != 0 || len(audit.HitFiles) != 0 || !reflect.DeepEqual(audit.ByFile, wantByFile) {
			t.Fatalf("unexpected audit: %+v", audit)
		}
	})

	t.Run("auditTranscriptReads counts Read, Bash (full & project-relative), and sub-agent reads from dyna trace read plugin_files", func(t *testing.T) {
		seq := 0
		events := []map[string]any{
			ablateToolEvent(&seq, "Read", map[string]any{"file_path": "/tmp/rand1/idea-loop/skills/design/uiux-design/references/design/motion.md"}, nil),
			ablateToolEvent(&seq, "Read", map[string]any{"file_path": "/private/tmp/rand1/idea-loop/skills/design/uiux-design/references/design/motion.md"}, "toolu_sub1"),
			ablateToolEvent(&seq, "Bash", map[string]any{"command": `cat "./idea-loop/skills/design/uiux-design/references/design/critique.md" | head -20`}, nil),
			ablateToolEvent(&seq, "Bash", map[string]any{"command": "grep contrast /tmp/rand1/idea-loop/skills/design/uiux-design/references/design/critique.md"}, "toolu_sub2"),
		}
		tr := traceOfEvents(t, events, ablateRoots, []string{"idea-loop"})
		audit := AuditTranscriptReads(tr, ablateDesignFiles)
		if audit.TotalReads != 4 ||
			audit.ByFile["skills/design/uiux-design/references/design/motion.md"] != 2 ||
			audit.ByFile["skills/design/uiux-design/references/design/critique.md"] != 2 ||
			audit.ByFile["skills/design/uiux-design/references/design/design-law.md"] != 0 ||
			!reflect.DeepEqual(audit.HitFiles, []string{
				"skills/design/uiux-design/references/design/critique.md",
				"skills/design/uiux-design/references/design/motion.md",
			}) {
			t.Fatalf("unexpected audit: %+v", audit)
		}
	})

	t.Run("aggregateReadAudits surfaces per-file counts and zeroReadFiles across N baseline runs", func(t *testing.T) {
		seq := 0
		run1 := AuditTranscriptReads(traceOfEvents(t, []map[string]any{
			ablateToolEvent(&seq, "Read", map[string]any{"file_path": "/tmp/rand1/idea-loop/skills/design/uiux-design/references/design/critique.md"}, nil),
		}, ablateRoots, nil), ablateDesignFiles)
		run2 := AuditTranscriptReads(traceOfEvents(t, nil, ablateRoots, nil), ablateDesignFiles)
		run3 := AuditTranscriptReads(traceOfEvents(t, []map[string]any{
			ablateToolEvent(&seq, "Read", map[string]any{"file_path": "/tmp/rand1/idea-loop/skills/design/uiux-design/references/design/critique.md"}, "sub1"),
		}, ablateRoots, nil), ablateDesignFiles)

		agg := AggregateReadAudits([]ReadAudit{run1, run2, run3}, ablateDesignFiles)
		if agg.TotalRuns != 3 || agg.TotalReads != 2 || agg.RunsWithRead != 2 || agg.ZeroRead ||
			!reflect.DeepEqual(agg.ZeroReadFiles, []string{
				"skills/design/uiux-design/references/design/design-law.md",
				"skills/design/uiux-design/references/design/motion.md",
			}) ||
			agg.ByFile["skills/design/uiux-design/references/design/critique.md"] != (FileReadStats{TotalReads: 2, RunsWithRead: 2}) {
			t.Fatalf("unexpected agg: %+v", agg)
		}

		allZero := AggregateReadAudits([]ReadAudit{run2, run2, run2}, ablateDesignFiles)
		if !allZero.ZeroRead || len(allZero.ZeroReadFiles) != 3 {
			t.Fatalf("unexpected allZero: %+v", allZero)
		}
	})

	t.Run("buildAblationJudgePrompt is strictly blind and never leaks baseline/ablated identity", func(t *testing.T) {
		c := ablateSampleCase()
		p := BuildAblationJudgePrompt(c, "PRODUCT-ONE", "PRODUCT-TWO")
		if !strings.Contains(p, c.Question) || !strings.Contains(p, c.StopAt) ||
			!strings.Contains(p, "PRODUCT-ONE") || !strings.Contains(p, "PRODUCT-TWO") {
			t.Fatalf("missing expected content in judge prompt:\n%s", p)
		}
		if regexp.MustCompile(`(?i)基线|消融|删减|baseline|ablat|改前|改后|before|after|新|旧`).MatchString(p) {
			t.Fatalf("judge prompt leaked identity words:\n%s", p)
		}
	})

	t.Run("parseAblationVerdict parses valid 0-10 scores and rejects malformed or out-of-range outputs", func(t *testing.T) {
		raw := "评分完成。\n```json\n{\"A\":{\"score\":8.5,\"answer\":\"是\",\"cite\":\"A 原文\"},\"B\":{\"score\":6,\"answer\":\"否\",\"cite\":\"B 缺失\"}}\n```"
		yes, no := "yes", "no"
		want := &AblationVerdict{
			A: AblationVerdictItem{Score: 8.5, Answer: &yes, Cite: "A 原文"},
			B: AblationVerdictItem{Score: 6, Answer: &no, Cite: "B 缺失"},
		}
		got := ParseAblationVerdict(raw)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got=%+v want=%+v", got, want)
		}
		// score-only JSON (without answer) is still accepted
		wantScoreOnly := &AblationVerdict{
			A: AblationVerdictItem{Score: 0, Answer: nil, Cite: "c1"},
			B: AblationVerdictItem{Score: 10, Answer: nil, Cite: "c2"},
		}
		if got2 := ParseAblationVerdict(`{"A":{"score":0,"cite":"c1"},"B":{"score":10,"cite":"c2"}}`); !reflect.DeepEqual(got2, wantScoreOnly) {
			t.Fatalf("score-only mismatch: %+v", got2)
		}
		if ParseAblationVerdict(`{"A":{"score":11},"B":{"score":5}}`) != nil {
			t.Fatal("score > 10 rejected")
		}
		if ParseAblationVerdict(`{"A":{"score":-1},"B":{"score":5}}`) != nil {
			t.Fatal("score < 0 rejected")
		}
		if ParseAblationVerdict(`{"A":{"answer":"是"},"B":{"answer":"否"}}`) != nil {
			t.Fatal("missing score rejected")
		}
		if ParseAblationVerdict("not json") != nil {
			t.Fatal("not json rejected")
		}

		if AblationVerdictsBySide(got, "A").Ablated.Score != 8.5 ||
			AblationVerdictsBySide(got, "A").Baseline.Score != 6 ||
			AblationVerdictsBySide(got, "B").Baseline.Score != 8.5 ||
			AblationVerdictsBySide(got, "B").Ablated.Score != 6 {
			t.Fatal("AblationVerdictsBySide mapping mismatch")
		}
	})

	t.Run("median, summarizeScores, and decideAblationVerdict enforce the pre-registered keep/prune threshold", func(t *testing.T) {
		if m := Median([]float64{9, 5, 7}); m == nil || *m != 7 {
			t.Fatalf("median odd: %v", m)
		}
		if m := Median([]float64{8, 6, 9, 7}); m == nil || *m != 7.5 {
			t.Fatalf("median even: %v", m)
		}
		if m := Median(nil); m != nil {
			t.Fatalf("median empty: %v", m)
		}

		s := SummarizeScores([]float64{8, 6, 9})
		if s.Count != 3 || !reflect.DeepEqual(s.Scores, []float64{8, 6, 9}) || !reflect.DeepEqual(s.Sorted, []float64{6, 8, 9}) ||
			*s.Min != 6 || *s.Max != 9 || *s.Median != 8 || *s.Mean != 7.67 {
			t.Fatalf("summarizeScores: %+v", s)
		}

		// beats threshold exactly (8.0 - 7.5 = 0.5 >= 0.5) -> keep
		keep := DecideAblationVerdict([]float64{8, 8, 9}, []float64{7.5, 7, 8}, 0.5, &AggregatedReadAudit{ZeroRead: false})
		if keep.Recommendation != "keep" || *keep.Comparison.MedianDelta != 0.5 || keep.DeadDocWarning {
			t.Fatalf("keep: %+v", keep)
		}

		// below threshold (7.4 - 7.0 = 0.4 < 0.5) -> prune
		prune := DecideAblationVerdict([]float64{7.4, 7, 8}, []float64{7, 7, 7}, 0.5, &AggregatedReadAudit{ZeroRead: true})
		if prune.Recommendation != "prune" || *prune.Comparison.MedianDelta != 0.4 || !strings.Contains(prune.Reason, "死文档候选") {
			t.Fatalf("prune: %+v", prune)
		}

		// threshold = 0: tie does not beat -> prune; positive delta -> keep
		if got := DecideAblationVerdict([]float64{7, 7, 7}, []float64{7, 7, 7}, 0, nil).Recommendation; got != "prune" {
			t.Fatalf("threshold 0 tie: %s", got)
		}
		if got := DecideAblationVerdict([]float64{8, 7, 8}, []float64{7, 7, 7}, 0, nil).Recommendation; got != "keep" {
			t.Fatalf("threshold 0 positive: %s", got)
		}

		// keep despite 0 baseline reads raises deadDocWarning
		noisyKeep := DecideAblationVerdict([]float64{9, 8, 9}, []float64{7, 7, 7}, 0.5, &AggregatedReadAudit{ZeroRead: true})
		if noisyKeep.Recommendation != "keep" || !noisyKeep.DeadDocWarning || !strings.Contains(noisyKeep.Reason, "读取 0 次") {
			t.Fatalf("noisyKeep: %+v", noisyKeep)
		}

		// empty scores -> inconclusive
		if got := DecideAblationVerdict(nil, nil, 0.5, nil).Recommendation; got != "inconclusive" {
			t.Fatalf("empty: %s", got)
		}

		if DefaultAblationRuns != 3 || DefaultAblationThreshold != 0.5 {
			t.Fatalf("defaults: runs=%d threshold=%v", DefaultAblationRuns, DefaultAblationThreshold)
		}
		est := EstimateAblationCostUsd(1, 3)
		if !(est.Low > 0 && est.High > est.Low) {
			t.Fatalf("estimate: %+v", est)
		}
	})

	t.Run("formatAblationReport renders structured A vs B score distribution, read counts, and recommendation", func(t *testing.T) {
		emptyTrace := &trace.Session{PluginFiles: map[string]int{}}
		readAudit := AggregateReadAudits([]ReadAudit{
			AuditTranscriptReads(emptyTrace, ablateDesignFiles),
			AuditTranscriptReads(emptyTrace, ablateDesignFiles),
			AuditTranscriptReads(emptyTrace, ablateDesignFiles),
		}, ablateDesignFiles)
		decision := DecideAblationVerdict([]float64{7, 7, 8}, []float64{7, 7, 7}, 0.5, &readAudit)
		cost := 1.5
		md := FormatAblationReport(AblationResult{
			Target:         "skills/design/uiux-design/references/design",
			Kind:           "directory",
			Section:        nil,
			Cases:          []string{"refine-merge-intent-grill-refs"},
			RunsPerCase:    3,
			Threshold:      0.5,
			Recommendation: decision.Recommendation,
			Label:          decision.Label,
			Reason:         decision.Reason,
			DeadDocWarning: decision.DeadDocWarning,
			Baseline:       decision.Baseline,
			Ablated:        decision.Ablated,
			Comparison:     decision.Comparison,
			ReadAudit:      readAudit,
			Trials: []AblationTrial{
				{Trial: 1, Case: "refine-merge-intent-grill-refs", AblatedIs: "B", Verdicts: &AblationSideVerdicts{Baseline: AblationVerdictItem{Score: 7}, Ablated: AblationVerdictItem{Score: 7}}, BaselineReads: &ReadAudit{TotalReads: 0}, Judge: "codex"},
				{Trial: 2, Case: "refine-merge-intent-grill-refs", AblatedIs: "A", Verdicts: &AblationSideVerdicts{Baseline: AblationVerdictItem{Score: 7}, Ablated: AblationVerdictItem{Score: 7}}, BaselineReads: &ReadAudit{TotalReads: 0}, Judge: "codex"},
				{Trial: 3, Case: "refine-merge-intent-grill-refs", AblatedIs: "B", Verdicts: &AblationSideVerdicts{Baseline: AblationVerdictItem{Score: 8}, Ablated: AblationVerdictItem{Score: 7}}, BaselineReads: &ReadAudit{TotalReads: 0}, Judge: "codex"},
			},
			Cost:   &cost,
			RunDir: "/tmp/out/ablation/20261208T000000",
		})
		for _, want := range []string{
			"# 减法消融报告",
			"建议删减（prune）",
			"基线 A（完整版）",
			"消融 B（删去目标）",
			"0 次读取文件（死文档信号）",
			"逐次副本明细",
		} {
			if !strings.Contains(md, want) {
				t.Errorf("report missing %q:\n%s", want, md)
			}
		}
		if !regexp.MustCompile(`motion\.md.*\| 0 \| 0/3 \|`).MatchString(md) {
			t.Errorf("report missing motion.md read count row:\n%s", md)
		}
	})
}

// ---------------------------------------------------------------------------------------------
// Fast offline end-to-end tests with fake claude + fake codex (zero paid API calls)
// ---------------------------------------------------------------------------------------------

const fakeAblateClaudeScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
fs.appendFileSync(process.env.FAKE_LOG, (pd ? 'worker' : 'judge') + '\n');
fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({ kind: pd ? 'worker' : 'judge', cwd: process.cwd(), pluginDir: pd, prompt }) + '\n');
const emit = (o) => process.stdout.write(JSON.stringify({ session_id: 'fake-session', ...o }) + '\n');
const done = (text) => emit({ type: 'result', result: text, total_cost_usd: 0.1, num_turns: 1, duration_ms: 2, modelUsage: { fake: {} } });

if (pd) {
  const mode = process.env.FAKE_BEHAVIOR || 'read-and-boost';
  const targetRel = process.env.FAKE_TARGET_REL;
  const targetFile = path.join(pd, targetRel);
  const exists = fs.existsSync(targetFile);
  const content = exists ? fs.readFileSync(targetFile, 'utf8') : '';
  const projFile = path.join(process.cwd(), 'idea-loop', targetRel);
  const projExists = fs.existsSync(projFile);
  const projContent = projExists ? fs.readFileSync(projFile, 'utf8') : null;
  fs.appendFileSync(process.env.FAKE_LOG + '.peek', JSON.stringify({ exists, hasSection: content.includes('关键条款'), projExists, projHasSection: projContent ? projContent.includes('关键条款') : false }) + '\n');

  if (mode === 'read-and-boost') {
    if (exists) {
      emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: 'r1', name: 'Read', input: { file_path: targetFile } }] } });
      done('HIGH_QUALITY: ' + content.trim());
    } else {
      done('LOW_QUALITY: missing ref');
    }
  } else if (mode === 'zero-read-tie') {
    done('SAME_QUALITY');
  } else if (mode === 'section-check') {
    if (content.includes('关键条款')) {
      emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: 'r1', name: 'Read', input: { file_path: targetFile } }] } });
      done('HIGH_QUALITY: section present');
    } else {
      done('LOW_QUALITY: section stripped');
    }
  }
} else {
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const score = (s) => (s.includes('HIGH_QUALITY') ? 9 : s.includes('LOW_QUALITY') ? 6 : 7);
  done(JSON.stringify({
    A: { score: score(a), answer: score(a) >= 7 ? '是' : '否', cite: 'A cite' },
    B: { score: score(b), answer: score(b) >= 7 ? '是' : '否', cite: 'B cite' },
  }));
}
`

const fakeAblateCodexScript = `#!/usr/bin/env node
const fs = require('node:fs');
const args = process.argv.slice(2);
const prompt = args[args.length - 1] === '-' ? fs.readFileSync(0, 'utf8') : args[args.length - 1];
const out = args[args.indexOf('-o') + 1];
fs.appendFileSync(process.env.FAKE_LOG, 'codex\n');
fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({ kind: 'codex', prompt }) + '\n');
if (process.env.FAKE_CODEX_BAD === '1') {
  const bad = '我无法打分。';
  fs.writeFileSync(out, bad);
  process.stdout.write(bad);
  process.exit(0);
}
const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
const score = (s) => (s.includes('HIGH_QUALITY') ? 9 : s.includes('LOW_QUALITY') ? 6 : 7);
const said = JSON.stringify({
  A: { score: score(a), answer: score(a) >= 7 ? '是' : '否', cite: 'codex A' },
  B: { score: score(b), answer: score(b) >= 7 ? '是' : '否', cite: 'codex B' },
}) + '\n';
fs.writeFileSync(out, said);
process.stdout.write(said);
`

type ablationE2eEnv struct {
	root      string
	repo      string
	plugin    string
	casesRoot string
	caseDir   string
	bin       string
	codex     string
	log       string
	tmp       string
}

func setupAblationE2e(t *testing.T, size string) ablationE2eEnv {
	t.Helper()
	if size == "" {
		size = "small"
	}
	rawRoot := t.TempDir()
	root, err := filepath.EvalSymlinks(rawRoot)
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepo := func(rel, body string) {
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeRepo("README.md", "demo repo\n")
	writeRepo("idea-loop/.claude-plugin/plugin.json", `{"name":"idea-loop"}`)
	writeRepo("idea-loop/skills/design/uiux-design/SKILL.md", "# uiux-design\n")
	writeRepo("idea-loop/skills/design/uiux-design/references/design/motion.md", "# Motion\n\n## 关键条款\n\n动效必须克制。\n\n## 其余\n\n其他内容。\n")
	writeRepo("idea-loop/skills/design/uiux-design/references/design/critique.md", "# Critique\n\n视觉评审标准。\n")

	if _, err := gitCmd(repo, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(repo, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(repo, "commit", "-q", "-m", "init"); err != nil {
		t.Fatal(err)
	}
	commitBytes, err := gitCmd(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	commit := strings.TrimSpace(string(commitBytes))

	casesRoot := filepath.Join(repo, "idea-loop", "evals", "retro")
	caseDir := filepath.Join(casesRoot, "cases", "demo-case")
	if err := os.MkdirAll(caseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	caseObj := map[string]any{
		"commit":     commit,
		"prompt":     "给结果页顶部加一个徽章组件",
		"stop_at":    "交付给人的最终方案",
		"question":   "方案是否给出了清晰的层级与克制的动效规范？",
		"quote":      "别做成廉价的贴纸",
		"size":       size,
		"size_basis": "单 skill",
	}
	if err := writeJSONFile(filepath.Join(caseDir, "case.json"), caseObj); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caseDir, "annotations.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join(root, "fake-claude")
	if err := os.WriteFile(bin, []byte(fakeAblateClaudeScript), 0o755); err != nil {
		t.Fatal(err)
	}
	codex := filepath.Join(root, "fake-codex")
	if err := os.WriteFile(codex, []byte(fakeAblateCodexScript), 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "calls.log")
	if err := os.WriteFile(logPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tmpDir, err := os.MkdirTemp("", "sbx-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmpDir) })
	return ablationE2eEnv{
		root:      root,
		repo:      repo,
		plugin:    filepath.Join(repo, "idea-loop"),
		casesRoot: casesRoot,
		caseDir:   caseDir,
		bin:       bin,
		codex:     codex,
		log:       logPath,
		tmp:       tmpDir,
	}
}

type ablationCliResult struct {
	code   int
	stdout string
	stderr string
	calls  []string
}

func runAblationCli(t *testing.T, env ablationE2eEnv, subcmd string, args []string, extraEnv map[string]string) ablationCliResult {
	t.Helper()
	dyna := testDynaBin(t)
	fullArgs := append([]string{"eval", subcmd}, args...)
	fullArgs = append(fullArgs,
		"--repo", env.repo,
		"--after-plugin", env.plugin,
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out"),
		"--timeout-min", "1",
	)
	cmd := exec.Command(dyna, fullArgs...)
	cmdEnv := append([]string{}, os.Environ()...)
	cmdEnv = setEnvVar(cmdEnv, "RETRO_CLAUDE_BIN", env.bin)
	cmdEnv = setEnvVar(cmdEnv, "RETRO_CODEX_BIN", env.codex)
	cmdEnv = setEnvVar(cmdEnv, "FAKE_LOG", env.log)
	cmdEnv = setEnvVar(cmdEnv, "TMPDIR", env.tmp)
	cmdEnv = setEnvVar(cmdEnv, "IDEA_LOOP_DYNA_BIN", dyna)
	for k, v := range extraEnv {
		cmdEnv = setEnvVar(cmdEnv, k, v)
	}
	cmd.Env = cmdEnv
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec dyna: %v", err)
		}
	}
	logBytes, _ := os.ReadFile(env.log)
	var calls []string
	for _, line := range strings.Split(string(logBytes), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			calls = append(calls, s)
		}
	}
	return ablationCliResult{code: code, stdout: stdout.String(), stderr: stderr.String(), calls: calls}
}

// TestRetroAblationE2E mirrors all 4 offline e2e tests from idea-loop/scripts/retro-ablation.test.mjs 1-to-1.
func TestRetroAblationE2E(t *testing.T) {
	t.Run("e2e ablation: file ablation runs 3 independent copies by default, counts baseline reads, recommends keep, and never mutates the repo", func(t *testing.T) {
		env := setupAblationE2e(t, "small")
		targetRel := "skills/design/uiux-design/references/design/motion.md"
		beforeBytes, err := os.ReadFile(filepath.Join(env.plugin, filepath.FromSlash(targetRel)))
		if err != nil {
			t.Fatal(err)
		}

		r := runAblationCli(t, env, "ablate", []string{targetRel, "--case", "demo-case"}, map[string]string{
			"FAKE_BEHAVIOR":     "read-and-boost",
			"FAKE_TARGET_REL":   targetRel,
			"RETRO_JUDGE_ORDER": "ablated-first",
		})
		if r.code != 0 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		workers, codexCalls := 0, 0
		for _, c := range r.calls {
			if c == "worker" {
				workers++
			}
			if c == "codex" {
				codexCalls++
			}
		}
		if workers != 6 || codexCalls != 3 {
			t.Fatalf("expected 6 workers and 3 codex calls, got workers=%d codex=%d", workers, codexCalls)
		}

		m := regexp.MustCompile(`run dir: (.+)`).FindStringSubmatch(r.stdout)
		if m == nil {
			t.Fatalf("missing run dir in stdout:\n%s", r.stdout)
		}
		runDir := strings.TrimSpace(m[1])
		resPath := filepath.Join(runDir, "ablation-result.json")
		repPath := filepath.Join(runDir, "ablation-report.md")
		if !fileExists(resPath) || !fileExists(repPath) {
			t.Fatalf("missing result/report files in %s", runDir)
		}
		resBytes, err := os.ReadFile(resPath)
		if err != nil {
			t.Fatal(err)
		}
		var res AblationResult
		if err := json.Unmarshal(resBytes, &res); err != nil {
			t.Fatal(err)
		}
		if res.Mode != "ablation" ||
			res.RunsPerCase != 3 ||
			res.Recommendation != "keep" ||
			*res.Baseline.Median != 9 ||
			*res.Ablated.Median != 6 ||
			*res.Comparison.MedianDelta != 3 ||
			res.ReadAudit.TotalReads != 3 ||
			res.ReadAudit.RunsWithRead != 3 ||
			res.ReadAudit.ZeroRead ||
			len(res.ReadAudit.ZeroReadFiles) != 0 ||
			len(res.Trials) != 3 {
			t.Fatalf("unexpected result: %+v", res)
		}
		for _, tr := range res.Trials {
			if tr.Trace == nil || tr.Trace.Baseline == nil || tr.Trace.Baseline.PluginFiles[targetRel] != 1 {
				t.Errorf("baseline trace missing target read: %+v", tr.Trace)
			}
			if tr.Trace == nil || tr.Trace.Ablated == nil || tr.Trace.Ablated.PluginFiles[targetRel] != 0 {
				t.Errorf("ablated trace should have 0 target reads: %+v", tr.Trace)
			}
		}

		// Isolation: original plugin file untouched & all temp workdirs cleaned up
		afterBytes, _ := os.ReadFile(filepath.Join(env.plugin, filepath.FromSlash(targetRel)))
		if !bytes.Equal(afterBytes, beforeBytes) {
			t.Fatal("original plugin file mutated")
		}
		logJSONBytes, err := os.ReadFile(env.log + ".json")
		if err != nil {
			t.Fatal(err)
		}
		type workerLog struct {
			Kind      string `json:"kind"`
			Cwd       string `json:"cwd"`
			PluginDir string `json:"pluginDir"`
		}
		var workerLogs []workerLog
		uniqueCwds := map[string]bool{}
		for _, line := range strings.Split(string(logJSONBytes), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var wl workerLog
			if err := json.Unmarshal([]byte(line), &wl); err != nil {
				t.Fatal(err)
			}
			if wl.Kind == "worker" {
				workerLogs = append(workerLogs, wl)
				uniqueCwds[wl.Cwd] = true
			}
		}
		if len(uniqueCwds) != 6 {
			t.Fatalf("expected 6 unique worker cwds, got %d", len(uniqueCwds))
		}
		leakRe := regexp.MustCompile(`(?i)ablat|baseline|retro|replay`)
		for _, w := range workerLogs {
			if leakRe.MatchString(w.Cwd) || leakRe.MatchString(w.PluginDir) {
				t.Errorf("leaked identity word in worker paths: cwd=%s pluginDir=%s", w.Cwd, w.PluginDir)
			}
			if filepath.Base(w.PluginDir) != "idea-loop" {
				t.Errorf("pluginDir base = %q, want idea-loop", filepath.Base(w.PluginDir))
			}
			if fileExists(filepath.Dir(w.Cwd)) {
				t.Errorf("temp workdir not removed: %s", filepath.Dir(w.Cwd))
			}
			if fileExists(filepath.Dir(w.PluginDir)) {
				t.Errorf("staged plugin copy not removed: %s", filepath.Dir(w.PluginDir))
			}
		}
	})

	t.Run("e2e ablation: directory ablation with 0 baseline reads and tied scores flags prune + dead-doc signal without touching repo files", func(t *testing.T) {
		env := setupAblationE2e(t, "large")
		caseBefore, err := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		if err != nil {
			t.Fatal(err)
		}
		r := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/",
			"--case", "demo-case",
			"--runs", "2",
			"--threshold", "0.5",
		}, map[string]string{
			"FAKE_BEHAVIOR":   "zero-read-tie",
			"FAKE_TARGET_REL": "skills/design/uiux-design/references/design/motion.md",
		})
		if r.code != 0 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		m := regexp.MustCompile(`run dir: (.+)`).FindStringSubmatch(r.stdout)
		if m == nil {
			t.Fatalf("missing run dir:\n%s", r.stdout)
		}
		resBytes, err := os.ReadFile(filepath.Join(strings.TrimSpace(m[1]), "ablation-result.json"))
		if err != nil {
			t.Fatal(err)
		}
		var res AblationResult
		if err := json.Unmarshal(resBytes, &res); err != nil {
			t.Fatal(err)
		}
		if res.Kind != "directory" ||
			res.Recommendation != "prune" ||
			*res.Comparison.MedianDelta != 0 ||
			!res.ReadAudit.ZeroRead ||
			res.ReadAudit.TotalReads != 0 ||
			!reflect.DeepEqual(res.ReadAudit.ZeroReadFiles, []string{
				"skills/design/uiux-design/references/design/critique.md",
				"skills/design/uiux-design/references/design/motion.md",
			}) {
			t.Fatalf("unexpected res: %+v", res)
		}
		if !strings.Contains(r.stdout, "建议删减（prune）") || !strings.Contains(r.stdout, "0 次读取文件（死文档信号）") {
			t.Fatalf("stdout missing expected markers:\n%s", r.stdout)
		}
		if !fileExists(filepath.Join(env.plugin, "skills/design/uiux-design/references/design/motion.md")) ||
			!fileExists(filepath.Join(env.plugin, "skills/design/uiux-design/references/design/critique.md")) {
			t.Fatal("repo files touched")
		}
		caseAfter, _ := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		if !bytes.Equal(caseAfter, caseBefore) {
			t.Fatal("large case.json mutated")
		}
	})

	t.Run("e2e ablation: --ablate-section strips only the targeted rule section in variant B (both plugin-dir and swapped project copy)", func(t *testing.T) {
		env := setupAblationE2e(t, "small")
		targetRel := "skills/design/uiux-design/references/design/motion.md"
		original, err := os.ReadFile(filepath.Join(env.plugin, filepath.FromSlash(targetRel)))
		if err != nil {
			t.Fatal(err)
		}
		r := runAblationCli(t, env, "ablate", []string{
			targetRel,
			"--section", "关键条款",
			"--case", "demo-case",
			"--runs", "1",
		}, map[string]string{
			"FAKE_BEHAVIOR":   "section-check",
			"FAKE_TARGET_REL": targetRel,
		})
		if r.code != 0 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		peekBytes, err := os.ReadFile(env.log + ".peek")
		if err != nil {
			t.Fatal(err)
		}
		type peekRow struct {
			Exists         bool `json:"exists"`
			HasSection     bool `json:"hasSection"`
			ProjExists     bool `json:"projExists"`
			ProjHasSection bool `json:"projHasSection"`
		}
		var peeks []peekRow
		for _, line := range strings.Split(string(peekBytes), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var p peekRow
			if err := json.Unmarshal([]byte(line), &p); err != nil {
				t.Fatal(err)
			}
			peeks = append(peeks, p)
		}
		if len(peeks) != 2 {
			t.Fatalf("expected 2 peeks, got %d", len(peeks))
		}
		if peeks[0] != (peekRow{Exists: true, HasSection: true, ProjExists: true, ProjHasSection: true}) {
			t.Fatalf("baseline peek mismatch: %+v", peeks[0])
		}
		if peeks[1] != (peekRow{Exists: true, HasSection: false, ProjExists: true, ProjHasSection: false}) {
			t.Fatalf("ablated peek mismatch: %+v", peeks[1])
		}
		after, _ := os.ReadFile(filepath.Join(env.plugin, filepath.FromSlash(targetRel)))
		if !bytes.Equal(after, original) {
			t.Fatal("source file mutated")
		}
	})

	t.Run("e2e ablation: invalid CLI flags, missing target, or bad judge score exit with 2 / 4 cleanly", func(t *testing.T) {
		env := setupAblationE2e(t, "small")

		badRuns := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--runs", "0",
		}, nil)
		if badRuns.code != 2 || !strings.Contains(badRuns.stderr, "--runs") || len(badRuns.calls) != 0 {
			t.Fatalf("badRuns: code=%d stderr=%q calls=%v", badRuns.code, badRuns.stderr, badRuns.calls)
		}

		badThreshold := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--threshold", "-1",
		}, nil)
		if badThreshold.code != 2 || !strings.Contains(badThreshold.stderr, "--threshold") {
			t.Fatalf("badThreshold: code=%d stderr=%q", badThreshold.code, badThreshold.stderr)
		}

		// Replay-only flag (--list) passed to ablate -> rejected with exit 2
		conflict := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--list",
		}, nil)
		if conflict.code != 2 || !strings.Contains(conflict.stderr, "--list") {
			t.Fatalf("conflict: code=%d stderr=%q", conflict.code, conflict.stderr)
		}

		// Ablate-only flag (--runs) passed to replay -> rejected with exit 2
		orphan := runAblationCli(t, env, "replay", []string{
			"--runs", "3",
			"--case", "demo-case",
		}, nil)
		if orphan.code != 2 || !strings.Contains(orphan.stderr, "--runs") {
			t.Fatalf("orphan: code=%d stderr=%q", orphan.code, orphan.stderr)
		}

		missing := runAblationCli(t, env, "ablate", []string{
			"skills/does-not-exist.md",
			"--case", "demo-case",
		}, nil)
		if missing.code != 2 || !strings.Contains(missing.stderr, "不存在") || len(missing.calls) != 0 {
			t.Fatalf("missing: code=%d stderr=%q calls=%v", missing.code, missing.stderr, missing.calls)
		}

		// unreadable judge output -> exit 4 (inconclusive)
		badJudge := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--runs", "1",
		}, map[string]string{
			"FAKE_BEHAVIOR":   "zero-read-tie",
			"FAKE_TARGET_REL": "skills/design/uiux-design/references/design/motion.md",
			"FAKE_CODEX_BAD":  "1",
		})
		if badJudge.code != 4 {
			t.Fatalf("badJudge: code=%d\nstdout:\n%s\nstderr:\n%s", badJudge.code, badJudge.stdout, badJudge.stderr)
		}
	})
}

// TestRealPluginSkillSectionRemovalMatchesNodeByteForByte verifies target normalization and markdown section
// removal against real SKILL.md files under idea-loop/skills/, comparing Go and Node output byte-for-byte.
func TestRealPluginSkillSectionRemovalMatchesNodeByteForByte(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	pluginDir := filepath.Join(repoRoot, "idea-loop")
	if !fileExists(filepath.Join(pluginDir, ".claude-plugin", "plugin.json")) {
		t.Fatalf("real plugin dir not found at %s", pluginDir)
	}

	cases := []struct {
		rawTarget string
		wantNorm  string
		section   string
	}{
		{
			rawTarget: "idea-loop/skills/engineering/to-spec/SKILL.md",
			wantNorm:  "skills/engineering/to-spec/SKILL.md",
			section:   "测试决策",
		},
		{
			rawTarget: "skills/engineering/to-spec/SKILL.md",
			wantNorm:  "skills/engineering/to-spec/SKILL.md",
			section:   "关联",
		},
		{
			rawTarget: "./idea-loop/skills/productivity/writing-for-agents/SKILL.md",
			wantNorm:  "skills/productivity/writing-for-agents/SKILL.md",
			section:   "## 信息层级",
		},
	}

	nodeRunner := filepath.Join(pluginDir, "evals", "retro", "retro-replay.mjs")
	hasNodeRunner := fileExists(nodeRunner)

	for _, tc := range cases {
		t.Run(tc.wantNorm+"#"+tc.section, func(t *testing.T) {
			norm, err := NormalizeAblationTarget(tc.rawTarget, PluginRelDirOf(pluginDir))
			if err != nil || norm != tc.wantNorm {
				t.Fatalf("NormalizeAblationTarget(%q) = (%q, %v), want %q", tc.rawTarget, norm, err, tc.wantNorm)
			}

			goDest := filepath.Join(t.TempDir(), "go-ablated")
			sec := tc.section
			goRes, err := PrepareAblatedPlugin(PrepareAblatedPluginOptions{
				BaselinePlugin: pluginDir,
				Target:         tc.rawTarget,
				Section:        &sec,
				Dest:           goDest,
			})
			if err != nil {
				t.Fatalf("Go PrepareAblatedPlugin: %v", err)
			}
			goBytes, err := os.ReadFile(filepath.Join(goDest, filepath.FromSlash(tc.wantNorm)))
			if err != nil {
				t.Fatal(err)
			}
			origBytes, err := os.ReadFile(filepath.Join(pluginDir, filepath.FromSlash(tc.wantNorm)))
			if err != nil {
				t.Fatal(err)
			}
			if len(goBytes) >= len(origBytes) || goRes.RemovedBytes != int64(len(origBytes)-len(goBytes)) {
				t.Fatalf("expected section removed: orig=%d go=%d removedBytes=%d", len(origBytes), len(goBytes), goRes.RemovedBytes)
			}

			if !hasNodeRunner {
				t.Skip("Node retro-replay.mjs no longer present (removed in later ticket)")
			}
			nodeDest := filepath.Join(t.TempDir(), "node-ablated")
			script := fmt.Sprintf(`
import { prepareAblatedPlugin } from %q;
const res = prepareAblatedPlugin({ baselinePlugin: %q, target: %q, section: %q, dest: %q });
process.stdout.write(JSON.stringify(res));
`, nodeRunner, pluginDir, tc.rawTarget, tc.section, nodeDest)
			cmd := exec.Command("node", "--input-type=module", "-e", script)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("Node prepareAblatedPlugin failed: %v\n%s", err, string(out))
			}
			nodeBytes, err := os.ReadFile(filepath.Join(nodeDest, filepath.FromSlash(tc.wantNorm)))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(goBytes, nodeBytes) {
				t.Fatalf("Go and Node ablated files differ!\nGo (%d bytes) vs Node (%d bytes)", len(goBytes), len(nodeBytes))
			}
		})
	}
}
