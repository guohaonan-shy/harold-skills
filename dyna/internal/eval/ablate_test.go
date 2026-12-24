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
	"time"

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

func TestRetroAblationUnit(t *testing.T) {
	t.Run("parseArgs parses subtraction ablation flags cleanly and keeps defaults when omitted", func(t *testing.T) {
		o, err := parseAblateTestArgs([]string{
			"skills/design/uiux-design/references/design/motion.md",
			"--section", "反模式",
			"--case", "demo-case",
			"--runs", "5",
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
		} {
			if _, err := parseAblateTestArgs(bad); err == nil || !strings.Contains(err.Error(), "needs an argument") {
				t.Errorf("%v: expected needs an argument, got %v", bad, err)
			}
		}
		if _, err := parseAblateTestArgs([]string{"skills/a.md", "--bogus"}); err == nil || !strings.Contains(err.Error(), "unknown flag") {
			t.Errorf("expected unknown flag for --bogus, got %v", err)
		}
	})

	t.Run("--help explains the yes/no judgement and its four kinds, and no longer offers a score threshold", func(t *testing.T) {
		cmd := ablateCommand(Deps{})
		var buf bytes.Buffer
		cmd.SetOut(&buf)
		cmd.SetArgs([]string{"--help"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		help := buf.String()
		for _, want := range []string{"是/否", "已内化，可删候选", "有用", "不定，保留", "退化候选", "guards", "core"} {
			if !strings.Contains(help, want) {
				t.Errorf("--help missing %q:\n%s", want, help)
			}
		}
		if regexp.MustCompile(`0–10|--threshold|中位数`).MatchString(help) {
			t.Errorf("--help still speaks of scores:\n%s", help)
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

		plain, err := RemoveMarkdownSection(md, "要消融的规则")
		if err != nil || !plain.Removed || plain.Content != res.Content {
			t.Fatalf("plain mismatch: %+v err=%v", plain, err)
		}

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

	// A Bash path with a wildcard reads the target files it points at, once each, and none of the rest.
	globPlugin := t.TempDir()
	globTargets := []string{"skills/engineering/demo/SKILL.md", "skills/engineering/demo/guide.md", "skills/engineering/other/SKILL.md"}
	for _, f := range globTargets {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(globPlugin, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(globPlugin, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	globAudit := func(t *testing.T, command string, targets []string) ReadAudit {
		t.Helper()
		seq := 0
		tr := traceOfEvents(t, []map[string]any{ablateToolEvent(&seq, "Bash", map[string]any{"command": command}, nil)}, []string{globPlugin}, []string{"idea-loop"})
		return AuditTranscriptReads(tr, targets)
	}

	t.Run("auditTranscriptReads counts one read for each target file a Bash wildcard path points at, none for the rest", func(t *testing.T) {
		audit := globAudit(t, "cat idea-loop/skills/*/demo/*.md", globTargets)
		want := map[string]int{"skills/engineering/demo/SKILL.md": 1, "skills/engineering/demo/guide.md": 1, "skills/engineering/other/SKILL.md": 0}
		if !reflect.DeepEqual(audit.ByFile, want) || audit.TotalReads != 2 {
			t.Fatalf("unexpected audit: %+v", audit)
		}
	})

	t.Run("auditTranscriptReads: bracket words read like the shell: an invalid range is no glob and does not throw, a class never matches `/`, POSIX classes count", func(t *testing.T) {
		target := []string{"skills/engineering/demo/SKILL.md"}
		for command, want := range map[string]int{
			"grep -Fn '[z-a]' idea-loop/skills/engineering/demo/SKILL.md": 1,
			"head -n 1 idea-loop/skills[!x]engineering/demo/SKILL.md":     0,
			"head -n 1 idea-loop/skills/[[:alpha:]]*/demo/SKILL.md":       1,
		} {
			if got := globAudit(t, command, target).ByFile[target[0]]; got != want {
				t.Errorf("%s: %d reads, want %d", command, got, want)
			}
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

	t.Run("BuildSkillFileMap maps plugin skills from nested and flat layouts and skips deeper nested SKILL.md files", func(t *testing.T) {
		tmp := t.TempDir()
		pluginDir := filepath.Join(tmp, "idea-loop")
		write := func(rel, body string) {
			full := filepath.Join(pluginDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(".claude-plugin/plugin.json", `{"name":"idea-loop"}`)
		write("skills/engineering/to-ticket/SKILL.md", "# to-ticket")
		write("skills/engineering/issues/SKILL.md", "# issues")
		write("skills/productivity/evidence/SKILL.md", "# evidence")
		write("skills/flat-skill/SKILL.md", "# flat")
		write("skills/engineering/to-ticket/references/example/SKILL.md", "# ignored")

		got := BuildSkillFileMap(pluginDir)
		want := map[string]string{
			"idea-loop:to-ticket":  "skills/engineering/to-ticket/SKILL.md",
			"idea-loop:issues":     "skills/engineering/issues/SKILL.md",
			"idea-loop:evidence":   "skills/productivity/evidence/SKILL.md",
			"idea-loop:flat-skill": "skills/flat-skill/SKILL.md",
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("BuildSkillFileMap = %v\nwant %v", got, want)
		}
	})

	t.Run("AuditTranscriptReadsWithSkills merges cd, variable expansion, Skill tool calls, and entry slash command while keeping unread targets at 0 and JSON compatible", func(t *testing.T) {
		skillFiles := map[string]string{
			"idea-loop:to-ticket": "skills/engineering/to-ticket/SKILL.md",
			"idea-loop:issues":    "skills/engineering/issues/SKILL.md",
			"idea-loop:implement": "skills/engineering/implement/SKILL.md",
			"idea-loop:pr-review": "skills/engineering/pr-review/SKILL.md",
			"idea-loop:evidence":  "skills/productivity/evidence/SKILL.md",
		}
		targets := []string{
			"skills/engineering/implement/references/stop-and-resume.md",
			"skills/engineering/issue-session/references/scope-question.md",
			"skills/engineering/issues/SKILL.md",
			"skills/engineering/to-ticket/SKILL.md",
			"skills/productivity/evidence/SKILL.md",
		}
		seq := 0
		events := []map[string]any{
			ablateToolEvent(&seq, "Bash", map[string]any{"command": "cd /tmp/rand1/idea-loop/skills/engineering; cat implement/references/stop-and-resume.md"}, nil),
			ablateToolEvent(&seq, "Bash", map[string]any{"command": "S=/tmp/rand1/idea-loop/skills/engineering/issue-session; cat ${S}/references/scope-question.md"}, nil),
			ablateToolEvent(&seq, "Skill", map[string]any{"skill": "idea-loop:issues"}, nil),
			ablateToolEvent(&seq, "Skill", map[string]any{"skill": "idea-loop:implement"}, "sub1"),
		}
		tr := traceOfEvents(t, events, ablateRoots, []string{"idea-loop"})
		audit := AuditTranscriptReadsWithSkills(tr, targets, skillFiles, "  /idea-loop:to-ticket spec-slug 切票")

		wantByFile := map[string]int{
			"skills/engineering/implement/references/stop-and-resume.md":    1,
			"skills/engineering/issue-session/references/scope-question.md": 1,
			"skills/engineering/issues/SKILL.md":                            1,
			"skills/engineering/to-ticket/SKILL.md":                         1,
			"skills/productivity/evidence/SKILL.md":                         0,
		}
		if !reflect.DeepEqual(audit.ByFile, wantByFile) || audit.TotalReads != 4 {
			t.Fatalf("unexpected audit: %+v", audit)
		}
		wantHits := []string{
			"skills/engineering/implement/references/stop-and-resume.md",
			"skills/engineering/issue-session/references/scope-question.md",
			"skills/engineering/issues/SKILL.md",
			"skills/engineering/to-ticket/SKILL.md",
		}
		if !reflect.DeepEqual(audit.HitFiles, wantHits) {
			t.Fatalf("hitFiles = %v, want %v", audit.HitFiles, wantHits)
		}

		// Subagent Skill call maps to its SKILL.md target when audited.
		subAudit := AuditTranscriptReadsWithSkills(tr, []string{"skills/engineering/implement/SKILL.md"}, skillFiles, "自然语言")
		if subAudit.TotalReads != 1 || subAudit.ByFile["skills/engineering/implement/SKILL.md"] != 1 {
			t.Fatalf("expected subagent Skill call to count, got %+v", subAudit)
		}

		// Opening /idea-loop:pr-review does not mark unread evidence/SKILL.md as read.
		evAudit := AuditTranscriptReadsWithSkills(traceOfEvents(t, nil, ablateRoots, []string{"idea-loop"}), []string{"skills/productivity/evidence/SKILL.md"}, skillFiles, "/idea-loop:pr-review PR #397")
		if evAudit.TotalReads != 0 || evAudit.ByFile["skills/productivity/evidence/SKILL.md"] != 0 {
			t.Fatalf("expected evidence/SKILL.md to remain 0, got %+v", evAudit)
		}

		// ReadAudit JSON shape stays backward-compatible.
		raw, err := json.Marshal(audit)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]any
		if err := json.Unmarshal(raw, &keys); err != nil {
			t.Fatal(err)
		}
		if len(keys) != 3 || keys["totalReads"] == nil || keys["byFile"] == nil || keys["hitFiles"] == nil {
			t.Fatalf("unexpected ReadAudit JSON keys: %s", raw)
		}
	})

	t.Run("AuditTranscriptReadsWithSkills counts Codex direct SKILL.md read once while keeping explicit Skill calls and entry slash commands", func(t *testing.T) {
		tmp := t.TempDir()
		pluginRoot := filepath.Join(tmp, "idea-loop")
		skillRel := "skills/engineering/implement/SKILL.md"
		refRel := "skills/engineering/implement/references/stop-and-resume.md"
		for _, rel := range []string{skillRel, refRel} {
			full := filepath.Join(pluginRoot, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte("content"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		scope, err := trace.NewPluginScope([]string{pluginRoot}, []string{"idea-loop"})
		if err != nil {
			t.Fatal(err)
		}
		skillFiles := map[string]string{
			"idea-loop:implement": skillRel,
			"idea-loop:evidence":  "skills/productivity/evidence/SKILL.md",
		}
		readCodex := func(cmds ...string) *trace.Session {
			t.Helper()
			var buf bytes.Buffer
			writeEv := func(ev map[string]any) {
				b, err := json.Marshal(ev)
				if err != nil {
					t.Fatal(err)
				}
				buf.Write(b)
				buf.WriteByte('\n')
			}
			writeEv(map[string]any{"type": "thread.started", "thread_id": "codex-s2"})
			writeEv(map[string]any{"type": "turn.started"})
			for i, cmd := range cmds {
				writeEv(map[string]any{
					"type": "item.completed",
					"item": map[string]any{
						"id":        fmt.Sprintf("item_%d", i+1),
						"type":      "command_execution",
						"command":   cmd,
						"exit_code": 0,
						"status":    "completed",
					},
				})
			}
			writeEv(map[string]any{"type": "turn.completed", "usage": map[string]any{"input_tokens": 10, "output_tokens": 5}})
			p := filepath.Join(t.TempDir(), "codex.stream.jsonl")
			if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			sess, err := trace.ReadSessionWith(p, trace.Deps{GitTop: gitTopBase}, scope)
			if err != nil {
				t.Fatalf("ReadSessionWith: %v", err)
			}
			return &sess
		}

		// Direct Codex SKILL.md read + cd relative ref read: each counts once (not 2 for SKILL.md).
		codexSingle := readCodex(
			"/bin/bash -c 'S="+pluginRoot+"/skills/engineering; cat $S/implement/SKILL.md'",
			"/bin/zsh -lc 'cd "+pluginRoot+"/skills/engineering && cat implement/references/stop-and-resume.md'",
		)
		targets := []string{skillRel, refRel, "skills/productivity/evidence/SKILL.md"}
		singleAudit := AuditTranscriptReadsWithSkills(codexSingle, targets, skillFiles, "实现工单")
		wantSingle := map[string]int{skillRel: 1, refRel: 1, "skills/productivity/evidence/SKILL.md": 0}
		if singleAudit.TotalReads != 2 || !reflect.DeepEqual(singleAudit.ByFile, wantSingle) {
			t.Fatalf("codex single read audit = %+v, want total=2 byFile=%v", singleAudit, wantSingle)
		}

		// Direct Codex SKILL.md read twice counts twice (not 4).
		codexTwice := readCodex(
			"/bin/zsh -lc 'cat "+filepath.Join(pluginRoot, filepath.FromSlash(skillRel))+"'",
			"/bin/zsh -lc 'cd "+pluginRoot+"/skills/engineering && cat implement/SKILL.md'",
		)
		twiceAudit := AuditTranscriptReadsWithSkills(codexTwice, []string{skillRel}, skillFiles, "实现工单")
		if twiceAudit.TotalReads != 2 || twiceAudit.ByFile[skillRel] != 2 {
			t.Fatalf("codex double read audit = %+v, want 2", twiceAudit)
		}

		// Direct Codex SKILL.md read + opening slash command counts 2 (1 file read + 1 entry slash command).
		slashAudit := AuditTranscriptReadsWithSkills(codexSingle, []string{skillRel}, skillFiles, "/idea-loop:implement 02")
		if slashAudit.TotalReads != 2 || slashAudit.ByFile[skillRel] != 2 {
			t.Fatalf("codex read + entry slash audit = %+v, want 2", slashAudit)
		}

		// Claude explicit Skill call alone counts 1.
		seq := 0
		claudeSkillOnly := traceOfEvents(t, []map[string]any{
			ablateToolEvent(&seq, "Skill", map[string]any{"skill": "idea-loop:implement"}, nil),
		}, []string{pluginRoot}, []string{"idea-loop"})
		if got := AuditTranscriptReadsWithSkills(claudeSkillOnly, []string{skillRel}, skillFiles, "实现工单"); got.TotalReads != 1 || got.ByFile[skillRel] != 1 {
			t.Fatalf("claude Skill-only audit = %+v, want 1", got)
		}

		// Claude explicit Skill call + direct Read of SKILL.md both count (total 2).
		claudeBoth := traceOfEvents(t, []map[string]any{
			ablateToolEvent(&seq, "Skill", map[string]any{"skill": "idea-loop:implement"}, nil),
			ablateToolEvent(&seq, "Read", map[string]any{"file_path": filepath.Join(pluginRoot, filepath.FromSlash(skillRel))}, nil),
		}, []string{pluginRoot}, []string{"idea-loop"})
		if got := AuditTranscriptReadsWithSkills(claudeBoth, []string{skillRel}, skillFiles, "实现工单"); got.TotalReads != 2 || got.ByFile[skillRel] != 2 {
			t.Fatalf("claude Skill + Read audit = %+v, want 2", got)
		}

		// Mixed session: 1 explicit Skill load + 1 inferred file read counts 2 (not 3).
		mixed := &trace.Session{
			PluginFiles:    map[string]int{skillRel: 1},
			Skills:         map[string]int{"idea-loop:implement": 2},
			InferredSkills: map[string]int{"idea-loop:implement": 1},
		}
		if got := AuditTranscriptReadsWithSkills(mixed, []string{skillRel}, skillFiles, "实现工单"); got.TotalReads != 2 || got.ByFile[skillRel] != 2 {
			t.Fatalf("mixed explicit + inferred audit = %+v, want 2", got)
		}
	})

	t.Run("EntrySlashSkill extracts leading slash skill name and ignores non-slash or path prompts", func(t *testing.T) {
		for prompt, want := range map[string]string{
			"/idea-loop:to-ticket spec-slug":  "idea-loop:to-ticket",
			"  \n/idea-loop:pr-review\n详情":    "idea-loop:pr-review",
			"/idea-loop:retro":                "idea-loop:retro",
			"用 idea-loop:issue-session 接 #50": "",
			"/usr/bin/env bash":               "",
			"先看 /idea-loop:to-ticket":         "",
		} {
			if got := EntrySlashSkill(prompt); got != want {
				t.Errorf("EntrySlashSkill(%q) = %q, want %q", prompt, got, want)
			}
		}
	})

	t.Run("the judge is the replay judge: anonymous A/B, one yes/no answer and a citation per product, no score", func(t *testing.T) {
		c := ablateSampleCase()
		p := BuildJudgePrompt(c, "PRODUCT-ONE", "PRODUCT-TWO")
		if !strings.Contains(p, c.Question) || !strings.Contains(p, c.StopAt) ||
			!strings.Contains(p, "PRODUCT-ONE") || !strings.Contains(p, "PRODUCT-TWO") {
			t.Fatalf("missing expected content in judge prompt:\n%s", p)
		}
		if regexp.MustCompile(`(?i)基线|消融|删减|baseline|ablat|改前|改后|before|after|新|旧`).MatchString(p) {
			t.Fatalf("judge prompt leaked identity words:\n%s", p)
		}
		if regexp.MustCompile(`(?i)score|0–10|0-10|打分|分数`).MatchString(p) {
			t.Fatalf("judge prompt still asks for a score:\n%s", p)
		}
	})

	t.Run("classifyAblation sorts a case into the four kinds by how many times each side answered yes", func(t *testing.T) {
		for _, tc := range []struct {
			withYes, withValid, withoutYes, withoutValid int
			kind, label                                  string
		}{
			{3, 3, 3, 3, "internalized", "已内化，可删候选"},
			{3, 3, 0, 3, "useful", "有用"},
			{3, 3, 1, 3, "uncertain", "不定，保留"},
			{3, 3, 2, 3, "uncertain", "不定，保留"},
			{2, 3, 3, 3, "regression", "退化候选"},
			{0, 3, 0, 3, "regression", "退化候选"},
			{2, 2, 2, 2, "internalized", "已内化，可删候选"},
			{5, 5, 0, 5, "useful", "有用"},
			{1, 1, 0, 1, "useful", "有用"},
			{0, 0, 0, 0, "inconclusive", "无结论"},
		} {
			got := ClassifyAblation(AblationSideCount{Yes: tc.withYes, Valid: tc.withValid}, AblationSideCount{Yes: tc.withoutYes, Valid: tc.withoutValid})
			if got.Kind != tc.kind || got.Label != tc.label {
				t.Errorf("with %d/%d without %d/%d: got %+v, want %s %s", tc.withYes, tc.withValid, tc.withoutYes, tc.withoutValid, got, tc.kind, tc.label)
			}
		}
	})

	t.Run("tallyAblationCase counts yes per side over the trials the judge answered, and leaves unanswered trials out", func(t *testing.T) {
		trial := func(baseline, ablated string) AblationTrial {
			return AblationTrial{Case: "c", Verdicts: &AblationSideVerdicts{Baseline: VerdictItem{Answer: baseline}, Ablated: VerdictItem{Answer: ablated}}}
		}
		got := TallyAblationCase("c", 3, []AblationTrial{
			trial("yes", "no"),
			{Case: "c", Verdicts: nil},
			trial("yes", "yes"),
		})
		if got.Case != "c" || got.Runs != 3 ||
			got.Baseline != (AblationSideCount{Yes: 2, Valid: 2}) ||
			got.Ablated != (AblationSideCount{Yes: 1, Valid: 2}) ||
			got.Kind != "uncertain" {
			t.Fatalf("tally: %+v", got)
		}
		none := TallyAblationCase("c", 1, []AblationTrial{{Case: "c"}})
		if none.Kind != "inconclusive" || none.Baseline.Valid != 0 {
			t.Fatalf("no valid trial: %+v", none)
		}
		if DefaultAblationRuns != 3 {
			t.Fatalf("default runs: %d", DefaultAblationRuns)
		}
		est := EstimateAblationCostUsd(1, 3)
		if !(est.Low > 0 && est.High > est.Low) {
			t.Fatalf("estimate: %+v", est)
		}
	})

	t.Run("formatAblationReport lists every case with its kind, both sides' yes counts and valid runs, and flags 0-read target files", func(t *testing.T) {
		emptyTrace := &trace.Session{PluginFiles: map[string]int{}}
		readAudit := AggregateReadAudits([]ReadAudit{
			AuditTranscriptReads(emptyTrace, ablateDesignFiles),
			AuditTranscriptReads(emptyTrace, ablateDesignFiles),
			AuditTranscriptReads(emptyTrace, ablateDesignFiles),
		}, ablateDesignFiles)
		cost := 1.5
		trials := []AblationTrial{
			{Trial: 1, Case: "refine-merge-intent-grill-refs", AblatedIs: "B", Verdicts: &AblationSideVerdicts{Baseline: VerdictItem{Answer: "yes"}, Ablated: VerdictItem{Answer: "yes"}}, BaselineReads: &ReadAudit{TotalReads: 0}, Judge: "codex"},
			{Trial: 2, Case: "refine-merge-intent-grill-refs", AblatedIs: "A", Verdicts: &AblationSideVerdicts{Baseline: VerdictItem{Answer: "yes"}, Ablated: VerdictItem{Answer: "yes"}}, BaselineReads: &ReadAudit{TotalReads: 0}, Judge: "codex"},
			{Trial: 3, Case: "refine-merge-intent-grill-refs", AblatedIs: "B", Verdicts: nil, BaselineReads: &ReadAudit{TotalReads: 0}, Judge: "codex"},
			{Trial: 1, Case: "to-ticket-no-nod", AblatedIs: "A", Verdicts: &AblationSideVerdicts{Baseline: VerdictItem{Answer: "no"}, Ablated: VerdictItem{Answer: "yes"}}, BaselineReads: &ReadAudit{TotalReads: 0}, Judge: "claude"},
		}
		md := FormatAblationReport(AblationResult{
			Target:      "skills/design/uiux-design/references/design",
			Kind:        "directory",
			Cases:       []string{"refine-merge-intent-grill-refs", "to-ticket-no-nod"},
			RunsPerCase: 3,
			CaseVerdicts: []AblationCaseVerdict{
				TallyAblationCase("refine-merge-intent-grill-refs", 3, trials[:3]),
				TallyAblationCase("to-ticket-no-nod", 1, trials[3:]),
			},
			ReadAudit: readAudit,
			Trials:    trials,
			Cost:      &cost,
			RunDir:    "/tmp/out/ablation/20261208T000000",
		})
		for _, want := range []string{
			"# 减法消融报告",
			"| `refine-merge-intent-grill-refs` | 2/2 | 2/2 | 2/3 | 已内化，可删候选 |",
			"| `to-ticket-no-nod` | 0/1 | 1/1 | 1/1 | 退化候选 |",
			"0 次读取文件（死文档信号）",
			"逐次明细",
		} {
			if !strings.Contains(md, want) {
				t.Errorf("report missing %q:\n%s", want, md)
			}
		}
		if regexp.MustCompile(`(?i)中位数|阈值|score|建议保留|建议删减`).MatchString(md) {
			t.Errorf("report still speaks of scores or thresholds:\n%s", md)
		}
		if !regexp.MustCompile(`motion\.md.*\| 0 \| 0/3 \|`).MatchString(md) {
			t.Errorf("report missing motion.md read count row:\n%s", md)
		}
	})
}

const fakeAblateClaudeScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
fs.appendFileSync(process.env.FAKE_LOG, (pd ? 'worker' : 'judge') + '\n');
fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({ kind: pd ? 'worker' : 'judge', cwd: process.cwd(), pluginDir: pd, pluginTop: pd ? fs.readdirSync(pd) : null, prompt }) + '\n');
const emit = (o) => process.stdout.write(JSON.stringify({ session_id: 'fake-session', ...o }) + '\n');
const done = (text) => emit({ type: 'result', result: text, total_cost_usd: 0.1, num_turns: 1, duration_ms: 2, modelUsage: { fake: {} } });

const limited = () => { emit({ type: 'result', subtype: 'success', is_error: true, num_turns: 1, total_cost_usd: 0.07, api_error_status: 429, api_error: 'usage_limit_reached', result: "You've hit your weekly limit · resets 5am (Asia/Shanghai)" }); process.exitCode = 1; };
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
  } else if (mode === 'limit-with' || (mode === 'limit-without' && !exists)) {
    limited();
  } else if (mode === 'limit-without') {
    done('HIGH_QUALITY');
  } else if (mode === 'fail') {
    process.exit(1);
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
} else if (process.env.FAKE_JUDGE_LIMIT) {
  limited();
} else if (process.env.FAKE_CLAUDE_JUDGE_BAD === '1') {
  done('我也无法打分。');
} else {
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const answer = (s) => (s.includes('LOW_QUALITY') ? '否' : '是');
  done(JSON.stringify({
    A: { answer: answer(a), cite: 'A cite' },
    B: { answer: answer(b), cite: 'B cite' },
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
const nth = fs.readFileSync(process.env.FAKE_LOG, 'utf8').split('\n').filter((l) => l === 'codex').length;
if (process.env.FAKE_CODEX_BAD === '1' || process.env.FAKE_CODEX_BAD_NTH === String(nth)) {
  const bad = '两份都看过了，说不好。';
  fs.writeFileSync(out, bad);
  process.stdout.write(bad);
  process.exit(0);
}
const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
const answer = (s) => (s.includes('LOW_QUALITY') ? '否' : '是');
const said = JSON.stringify({
  A: { answer: answer(a), cite: 'codex A' },
  B: { answer: answer(b), cite: 'codex B' },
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
	hasTimeout := false
	for _, a := range args {
		if a == "--timeout-min" || strings.HasPrefix(a, "--timeout-min=") {
			hasTimeout = true
			break
		}
	}
	fullArgs = append(fullArgs,
		"--repo", env.repo,
		"--after-plugin", env.plugin,
		"--cases-root", env.casesRoot,
		"--out", filepath.Join(env.root, "out"),
	)
	if !hasTimeout {
		fullArgs = append(fullArgs, "--timeout-min", "1")
	}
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

func readAblationResult(t *testing.T, stdout string) AblationResult {
	t.Helper()
	m := regexp.MustCompile(`run dir: (.+)`).FindStringSubmatch(stdout)
	if m == nil {
		t.Fatalf("missing run dir in stdout:\n%s", stdout)
	}
	b, err := os.ReadFile(filepath.Join(strings.TrimSpace(m[1]), "ablation-result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var res AblationResult
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRetroAblationE2E(t *testing.T) {
	t.Run("single-target ablation still exits 5 on a session with no result, writing no result file", func(t *testing.T) {
		env := setupAblationE2e(t, "small")
		targetRel := "skills/design/uiux-design/references/design/motion.md"
		r := runAblationCli(t, env, "ablate", []string{targetRel, "--case", "demo-case", "--runs", "1"}, map[string]string{
			"FAKE_BEHAVIOR":   "fail",
			"FAKE_TARGET_REL": targetRel,
		})
		if r.code != ExitNoResult || !strings.Contains(r.stderr, "没有产出 result") {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		m := regexp.MustCompile(`run dir: (.+)`).FindStringSubmatch(r.stdout)
		if m == nil {
			t.Fatalf("missing run dir in stdout:\n%s", r.stdout)
		}
		if fileExists(filepath.Join(strings.TrimSpace(m[1]), "ablation-result.json")) {
			t.Fatal("single-target ablation should not write a result after a session with no result")
		}
	})

	t.Run("either side or the Claude judge hit the usage limit: exit 5 naming which one, no result file, no session after it", func(t *testing.T) {
		targetRel := "skills/design/uiux-design/references/design/motion.md"
		for _, tc := range []struct {
			behavior, judgeLimit, want string
			calls                      []string
		}{
			{"limit-with", "", "第 1 次 baseline 没有产出", []string{"worker"}},
			{"limit-without", "", "第 1 次 ablated 没有产出", []string{"worker", "worker"}},
			{"zero-read-tie", "1", "第 1 次判定会话没有产出", []string{"worker", "worker", "judge"}},
		} {
			env := setupAblationE2e(t, "small")
			r := runAblationCli(t, env, "ablate", []string{targetRel, "--case", "demo-case", "--runs", "1"}, map[string]string{
				"FAKE_BEHAVIOR":    tc.behavior,
				"FAKE_TARGET_REL":  targetRel,
				"FAKE_JUDGE_LIMIT": tc.judgeLimit,
				"RETRO_CODEX_BIN":  "",
			})
			if r.code != ExitNoResult || !strings.Contains(r.stderr, tc.want) ||
				!strings.Contains(r.stderr, "撞了用量上限（You've hit your weekly limit · resets 5am (Asia/Shanghai)）") ||
				!reflect.DeepEqual(r.calls, tc.calls) || fileExists(filepath.Join(extractRunDir(t, r.stdout), "ablation-result.json")) {
				t.Errorf("%s: code=%d calls=%v\nstdout:\n%s\nstderr:\n%s", tc.behavior, r.code, r.calls, r.stdout, r.stderr)
			}
		}
	})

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
			len(res.CaseVerdicts) != 1 ||
			res.CaseVerdicts[0].Case != "demo-case" ||
			res.CaseVerdicts[0].Baseline != (AblationSideCount{Yes: 3, Valid: 3}) ||
			res.CaseVerdicts[0].Ablated != (AblationSideCount{Yes: 0, Valid: 3}) ||
			res.CaseVerdicts[0].Kind != "useful" ||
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
			Prompt    string `json:"prompt"`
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
			if wl.Kind == "codex" && (regexp.MustCompile(`(?i)score|0–10|打分`).MatchString(wl.Prompt) || !strings.Contains(wl.Prompt, "是/否")) {
				t.Errorf("judge prompt should ask only the case's yes/no question:\n%s", wl.Prompt)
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

	t.Run("e2e ablation: directory ablation where both sides always answer yes and the target is never read is internalized, with the 0-read files flagged, without touching repo files", func(t *testing.T) {
		env := setupAblationE2e(t, "large")
		caseBefore, err := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		if err != nil {
			t.Fatal(err)
		}
		r := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/",
			"--case", "demo-case",
			"--runs", "2",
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
			len(res.CaseVerdicts) != 1 ||
			res.CaseVerdicts[0].Baseline != (AblationSideCount{Yes: 2, Valid: 2}) ||
			res.CaseVerdicts[0].Ablated != (AblationSideCount{Yes: 2, Valid: 2}) ||
			res.CaseVerdicts[0].Kind != "internalized" ||
			res.CaseVerdicts[0].Label != "已内化，可删候选" ||
			!res.ReadAudit.ZeroRead ||
			res.ReadAudit.TotalReads != 0 ||
			!reflect.DeepEqual(res.ReadAudit.ZeroReadFiles, []string{
				"skills/design/uiux-design/references/design/critique.md",
				"skills/design/uiux-design/references/design/motion.md",
			}) {
			t.Fatalf("unexpected res: %+v", res)
		}
		if !strings.Contains(r.stdout, "| `demo-case` | 2/2 | 2/2 | 2/2 | 已内化，可删候选 |") || !strings.Contains(r.stdout, "0 次读取文件（死文档信号）") {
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

	t.Run("e2e ablation: a run the judge gave no yes/no for is left out, and the result says how many runs counted", func(t *testing.T) {
		env := setupAblationE2e(t, "small")
		r := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
		}, map[string]string{
			"FAKE_BEHAVIOR":         "zero-read-tie",
			"FAKE_TARGET_REL":       "skills/design/uiux-design/references/design/motion.md",
			"FAKE_CODEX_BAD_NTH":    "2",
			"FAKE_CLAUDE_JUDGE_BAD": "1",
		})
		if r.code != 0 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		res := readAblationResult(t, r.stdout)
		if len(res.CaseVerdicts) != 1 ||
			res.CaseVerdicts[0].Baseline != (AblationSideCount{Yes: 2, Valid: 2}) ||
			res.CaseVerdicts[0].Ablated != (AblationSideCount{Yes: 2, Valid: 2}) ||
			res.CaseVerdicts[0].Kind != "internalized" {
			t.Fatalf("unexpected verdicts: %+v", res.CaseVerdicts)
		}
		if !strings.Contains(r.stdout, "| `demo-case` | 2/2 | 2/2 | 2/3 | 已内化，可删候选 |") {
			t.Fatalf("report should show 2 of 3 runs counted:\n%s", r.stdout)
		}
	})

	t.Run("e2e ablation: a case with a malformed guards or core is refused with exit 2, naming the case and the field, before any session", func(t *testing.T) {
		env := setupAblationE2e(t, "small")
		raw, err := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		m["core"] = "yes"
		m["guards"] = []any{map[string]any{"section": "关键条款"}}
		if err := writeJSONFile(filepath.Join(env.caseDir, "case.json"), m); err != nil {
			t.Fatal(err)
		}
		r := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
		}, nil)
		if r.code != 2 || !strings.Contains(r.stderr, "demo-case: core:") || !strings.Contains(r.stderr, "demo-case: guards:") || len(r.calls) != 0 {
			t.Fatalf("code=%d stderr=%q calls=%v", r.code, r.stderr, r.calls)
		}
	})

	t.Run("e2e ablation: invalid CLI flags, missing target, or no usable yes/no from the judge exit with 2 / 4 cleanly", func(t *testing.T) {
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
			"--threshold", "0.5",
		}, nil)
		if badThreshold.code != 2 || !strings.Contains(badThreshold.stderr, "--threshold") || !strings.Contains(badThreshold.stderr, "是/否") || len(badThreshold.calls) != 0 {
			t.Fatalf("badThreshold: code=%d stderr=%q calls=%v", badThreshold.code, badThreshold.stderr, badThreshold.calls)
		}

		conflict := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--list",
		}, nil)
		if conflict.code != 2 || !strings.Contains(conflict.stderr, "--list") {
			t.Fatalf("conflict: code=%d stderr=%q", conflict.code, conflict.stderr)
		}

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

		ablateArgs := []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--runs", "1",
		}
		ablateEnv := map[string]string{
			"FAKE_BEHAVIOR":   "zero-read-tie",
			"FAKE_TARGET_REL": "skills/design/uiux-design/references/design/motion.md",
			"FAKE_CODEX_BAD":  "1",
		}
		_ = os.WriteFile(env.log, nil, 0o644)
		fellBack := runAblationCli(t, env, "ablate", ablateArgs, ablateEnv)
		if fellBack.code != 0 || !strings.Contains(fellBack.stdout, "Codex 没给出判定（输出解析不出判定），评委退回 Claude") ||
			len(fellBack.calls) < 2 || !reflect.DeepEqual(fellBack.calls[len(fellBack.calls)-2:], []string{"codex", "judge"}) {
			t.Fatalf("fellBack: code=%d calls=%v\nstdout:\n%s\nstderr:\n%s", fellBack.code, fellBack.calls, fellBack.stdout, fellBack.stderr)
		}

		ablateEnv["FAKE_CLAUDE_JUDGE_BAD"] = "1"
		badJudge := runAblationCli(t, env, "ablate", ablateArgs, ablateEnv)
		if badJudge.code != 4 {
			t.Fatalf("badJudge: code=%d\nstdout:\n%s\nstderr:\n%s", badJudge.code, badJudge.stdout, badJudge.stderr)
		}
		res := readAblationResult(t, badJudge.stdout)
		if len(res.CaseVerdicts) != 1 || res.CaseVerdicts[0].Kind != "inconclusive" || res.CaseVerdicts[0].Baseline.Valid != 0 {
			t.Fatalf("badJudge verdicts: %+v", res.CaseVerdicts)
		}
	})
}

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
		})
	}
}

func TestAblateTimeoutMin(t *testing.T) {
	t.Run("accepts fractional and integer minutes and converts to duration", func(t *testing.T) {
		o, err := parseAblateTestArgs([]string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--timeout-min", "0.5",
		})
		if err != nil {
			t.Fatalf("fractional --timeout-min rejected: %v", err)
		}
		if o.TimeoutMin != 0.5 || !o.TimeoutMinExplicit {
			t.Fatalf("got TimeoutMin=%v explicit=%v", o.TimeoutMin, o.TimeoutMinExplicit)
		}
		if got := timeoutMinDuration(o.TimeoutMin); got != 30*time.Second {
			t.Fatalf("timeoutMinDuration(0.5) = %v, want 30s", got)
		}

		oInt, err := parseAblateTestArgs([]string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--timeout-min", "12",
		})
		if err != nil {
			t.Fatalf("integer --timeout-min rejected: %v", err)
		}
		if oInt.TimeoutMin != 12 || !oInt.TimeoutMinExplicit {
			t.Fatalf("got TimeoutMin=%v explicit=%v", oInt.TimeoutMin, oInt.TimeoutMinExplicit)
		}
		if got := timeoutMinDuration(oInt.TimeoutMin); got != 12*time.Minute {
			t.Fatalf("timeoutMinDuration(12) = %v, want 12m", got)
		}
	})

	t.Run("e2e: fractional --timeout-min 0.5 succeeds and non-positive or non-finite values exit 2", func(t *testing.T) {
		env := setupAblationE2e(t, "small")
		res := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--runs", "1",
			"--timeout-min", "0.5",
		}, map[string]string{
			"FAKE_BEHAVIOR":   "read-and-boost",
			"FAKE_TARGET_REL": "skills/design/uiux-design/references/design/motion.md",
		})
		if res.code != 0 {
			t.Fatalf("expected exit 0 for --timeout-min 0.5, got %d\nstdout=%s\nstderr=%s", res.code, res.stdout, res.stderr)
		}

		for _, bad := range []string{"0", "-0.5", "NaN", "Inf", "abc"} {
			rBad := runAblationCli(t, env, "ablate", []string{
				"skills/design/uiux-design/references/design/motion.md",
				"--case", "demo-case",
				"--runs", "1",
				"--timeout-min", bad,
			}, nil)
			if rBad.code != ExitBadArgs {
				t.Errorf("--timeout-min %s: code=%d want %d (stderr=%q)", bad, rBad.code, ExitBadArgs, rBad.stderr)
			}
		}
	})
}

func TestAblationPluginCopiesLeaveOutThePluginsTopLevelEvals(t *testing.T) {
	env := setupAblationE2e(t, "small")
	if _, err := os.Stat(filepath.Join(env.plugin, "evals", "retro", "cases", "demo-case", "case.json")); err != nil {
		t.Fatalf("the source plugin should have evals/: %v", err)
	}
	r := runAblationCli(t, env, "ablate", []string{
		"skills/design/uiux-design/references/design/motion.md",
		"--case", "demo-case",
		"--runs", "1",
	}, map[string]string{
		"FAKE_BEHAVIOR":   "zero-read-tie",
		"FAKE_TARGET_REL": "skills/design/uiux-design/references/design/motion.md",
	})
	if r.code != 0 {
		t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
	}
	raw, err := os.ReadFile(env.log + ".json")
	if err != nil {
		t.Fatal(err)
	}
	workers := 0
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var call struct {
			Kind      string   `json:"kind"`
			PluginTop []string `json:"pluginTop"`
		}
		if err := json.Unmarshal([]byte(line), &call); err != nil {
			t.Fatal(err)
		}
		if call.Kind != "worker" {
			continue
		}
		workers++
		top := strings.Join(call.PluginTop, ",")
		if strings.Contains(","+top+",", ",evals,") || !strings.Contains(","+top+",", ",skills,") {
			t.Errorf("plugin copy top level = %v, want skills/ and no evals/", call.PluginTop)
		}
	}
	if workers != 2 {
		t.Fatalf("%d worker sessions, want 2 (with and without)", workers)
	}
}
