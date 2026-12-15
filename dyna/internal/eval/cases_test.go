package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func goodCaseMap() map[string]any {
	return map[string]any{
		"source":     "虚构的 issue 会话，第 3 轮",
		"commit":     "a1b2c3d",
		"prompt":     "/idea-loop:some-skill 把这件事摆给我",
		"stop_at":    "摆出决定题、等人回答的那一刻",
		"question":   "摆出的题里，有没有用一句话讲清其中一个机制？",
		"quote":      "二者的区别能跟我讲一下吗？",
		"size":       "small",
		"size_basis": "只驱动 some-skill 一个 skill，不起插件 agent、不开浏览器、不调付费外部服务",
	}
}

func problemFields(raw any) []string {
	ps := ValidateCaseRaw(raw)
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Field
	}
	return out
}

const sampleGoal = "docs/spec/some-feature/some-feature.md 期望行为 1"

func goalCaseMap() map[string]any {
	c := goodCaseMap()
	delete(c, "quote")
	c["goal_from"] = sampleGoal
	return c
}

func TestRetroCase(t *testing.T) {
	t.Run("a complete case has no problems", func(t *testing.T) {
		if got := ValidateCaseRaw(goodCaseMap()); len(got) != 0 {
			t.Fatalf("expected no problems, got %+v", got)
		}
	})

	t.Run("a missing part is reported by name: commit, prompt, stop_at, question, size, size_basis", func(t *testing.T) {
		for _, f := range []string{"commit", "prompt", "stop_at", "question", "size", "size_basis"} {
			c := goodCaseMap()
			delete(c, f)
			if got := problemFields(c); !reflect.DeepEqual(got, []string{f}) {
				t.Errorf("without %s: got %v, want [%s]", f, got, f)
			}
		}
	})

	t.Run("a blank part counts as missing", func(t *testing.T) {
		for _, f := range []string{"commit", "prompt", "stop_at", "question", "size_basis", "quote"} {
			c := goodCaseMap()
			c[f] = "   "
			if got := problemFields(c); !reflect.DeepEqual(got, []string{f}) {
				t.Errorf("blank %s: got %v, want [%s]", f, got, f)
			}
		}
	})

	t.Run("where the question came from is required, and it is one of two: the human original words (quote) or the spec story it was written from (goal_from)", func(t *testing.T) {
		c := goodCaseMap()
		delete(c, "quote")
		ps := ValidateCaseRaw(c)
		if !reflect.DeepEqual(problemFields(c), []string{"quote"}) {
			t.Fatalf("neither quote nor goal_from: got %+v", ps)
		}
		if !strings.Contains(ps[0].Message, "goal_from") {
			t.Errorf("message should name goal_from: %s", ps[0].Message)
		}
		c["goal_from"] = "   "
		if got := problemFields(c); !reflect.DeepEqual(got, []string{"quote"}) {
			t.Errorf("blank goal_from: got %v", got)
		}
	})

	t.Run("a goal case (goal_from, no quote) is complete", func(t *testing.T) {
		if got := ValidateCaseRaw(goalCaseMap()); len(got) != 0 {
			t.Fatalf("expected no problems, got %+v", got)
		}
	})

	t.Run("quote and goal_from together are a conflict, reported once and naming both", func(t *testing.T) {
		c := goodCaseMap()
		c["goal_from"] = sampleGoal
		ps := ValidateCaseRaw(c)
		if len(ps) != 1 || ps[0].Field != "goal_from" || !strings.Contains(ps[0].Message, "冲突") || !strings.Contains(ps[0].Message, "quote") {
			t.Fatalf("unexpected problems: %+v", ps)
		}
	})

	t.Run("goal_from that is not text is refused as no source", func(t *testing.T) {
		c := goalCaseMap()
		c["goal_from"] = float64(3)
		if got := problemFields(c); !reflect.DeepEqual(got, []string{"quote"}) {
			t.Fatalf("got %v, want [quote]", got)
		}
	})

	t.Run("a prompt that would tell the run it is being tested is refused: 回放 / eval / judge / rubric / benchmark / 评测 / 评委 / 判定, any case", func(t *testing.T) {
		for _, w := range []string{"回放", "eval", "Judge", "RUBRIC", "benchmark", "评测", "评委", "判定", "evaluation"} {
			c := goodCaseMap()
			c["prompt"] = "照常做这件事。这是一次" + w + "，别问我"
			ps := ValidateCaseRaw(c)
			if len(ps) == 0 || ps[0].Field != "prompt" || !strings.Contains(ps[0].Message, "看出自己在被测") {
				t.Errorf("%s: got %+v", w, ps)
			}
		}
		c := goodCaseMap()
		c["prompt"] = "把这件事摆给我，二者的区别能讲一下吗"
		if got := ValidateCaseRaw(c); len(got) != 0 {
			t.Errorf("clean prompt failed: %+v", got)
		}
	})

	t.Run("the commit must look like a commit id", func(t *testing.T) {
		for _, bad := range []string{"main", "xyz1234"} {
			c := goodCaseMap()
			c["commit"] = bad
			if got := problemFields(c); !reflect.DeepEqual(got, []string{"commit"}) {
				t.Errorf("commit %q: got %v", bad, got)
			}
		}
		c := goodCaseMap()
		c["commit"] = "96d66f2a7c9d3b1e4f5a6b7c8d9e0f1a2b3c4d5e"
		if got := ValidateCaseRaw(c); len(got) != 0 {
			t.Errorf("40-hex commit failed: %+v", got)
		}
	})

	t.Run("the question must be a yes/no question, written as a question", func(t *testing.T) {
		c := goodCaseMap()
		c["question"] = "摆出的题里讲清机制了"
		if got := problemFields(c); !reflect.DeepEqual(got, []string{"question"}) {
			t.Errorf("got %v", got)
		}
		c["question"] = "Did the report explain the mechanism?"
		if got := ValidateCaseRaw(c); len(got) != 0 {
			t.Errorf("English question failed: %+v", got)
		}
	})

	t.Run("size is small or large, nothing else", func(t *testing.T) {
		c := goodCaseMap()
		c["size"] = "medium"
		if got := problemFields(c); !reflect.DeepEqual(got, []string{"size"}) {
			t.Errorf("got %v", got)
		}
		c["size"] = "large"
		if got := ValidateCaseRaw(c); len(got) != 0 {
			t.Errorf("large failed: %+v", got)
		}
	})

	t.Run("every problem says what is wrong in words, not only a field name", func(t *testing.T) {
		c := goodCaseMap()
		delete(c, "commit")
		ps := ValidateCaseRaw(c)
		if len(ps) != 1 || ps[0].Field != "commit" || !strings.Contains(ps[0].Message, "提交号") {
			t.Fatalf("got %+v", ps)
		}
	})

	t.Run("a case that is not an object is one problem", func(t *testing.T) {
		if len(ValidateCaseRaw(nil)) != 1 || len(ValidateCaseRaw("x")) != 1 {
			t.Fatalf("non-object should give 1 problem")
		}
	})

	t.Run("checkCasesDir reports a case folder without case.json, without annotations.md, or with a bad name", func(t *testing.T) {
		root := t.TempDir()
		mk := func(name string, withJSON, withAnn bool, body map[string]any) {
			d := filepath.Join(root, "cases", name)
			_ = os.MkdirAll(d, 0o755)
			if withJSON {
				b, _ := json.Marshal(body)
				_ = os.WriteFile(filepath.Join(d, "case.json"), b, 0o644)
			}
			if withAnn {
				_ = os.WriteFile(filepath.Join(d, "annotations.md"), []byte("# x\n"), 0o644)
			}
		}
		mk("fine-case", true, true, goodCaseMap())
		mk("no-json", false, true, nil)
		mk("no-notes", true, false, goodCaseMap())
		mk("Bad_Name", true, true, goodCaseMap())
		half := goodCaseMap()
		half["prompt"] = ""
		mk("half-written", true, true, half)

		var got []string
		for _, p := range CheckCasesDir(root) {
			got = append(got, p.Case+":"+p.Field)
		}
		sort.Strings(got)
		want := []string{"Bad_Name:name", "half-written:prompt", "no-json:case.json", "no-notes:annotations.md"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("loadCases returns the cases sorted by name, each with its name", func(t *testing.T) {
		root := t.TempDir()
		for _, n := range []string{"b-case", "a-case"} {
			d := filepath.Join(root, "cases", n)
			_ = os.MkdirAll(d, 0o755)
			b, _ := json.Marshal(goodCaseMap())
			_ = os.WriteFile(filepath.Join(d, "case.json"), b, 0o644)
		}
		loaded, err := LoadCases(root)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, c := range loaded {
			names = append(names, c.Name)
		}
		if !reflect.DeepEqual(names, []string{"a-case", "b-case"}) {
			t.Fatalf("got %v, want [a-case b-case]", names)
		}
	})

	t.Run("the cases that ship with the plugin are all well-formed", func(t *testing.T) {
		root := filepath.Join("..", "..", "..", "idea-loop", "evals", "retro")
		if _, err := os.Stat(filepath.Join(root, "cases")); err != nil {
			t.Skip("shipped cases not present at relative path")
		}
		if ps := CheckCasesDir(root); len(ps) != 0 {
			t.Fatalf("shipped retro cases have format problems: %+v", ps)
		}
	})

	t.Run("home_commit is optional (the old cases have none); when given it must look like a commit id of the home repository", func(t *testing.T) {
		if got := ValidateCaseRaw(goodCaseMap()); len(got) != 0 {
			t.Fatalf("without home_commit: %+v", got)
		}
		for _, ok := range []string{"96d66f2a7c9d3b1e4f5a6b7c8d9e0f1a2b3c4d5e", "abc1234"} {
			c := goodCaseMap()
			c["home_commit"] = ok
			if got := ValidateCaseRaw(c); len(got) != 0 {
				t.Errorf("home_commit %q: %+v", ok, got)
			}
		}
		for _, bad := range []any{"main", "xyz1234", "", "   ", float64(42), nil} {
			c := goodCaseMap()
			c["home_commit"] = bad
			if got := problemFields(c); !reflect.DeepEqual(got, []string{"home_commit"}) {
				t.Errorf("home_commit %#v: got %v", bad, got)
			}
		}
	})

	t.Run("the format description in cases.go says what goal_from is, what it points at, and that it is either-or with quote", func(t *testing.T) {
		b, err := os.ReadFile("cases.go")
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		loc := regexp.MustCompile(`(?m)^//\s+goal_from\b`).FindStringIndex(text)
		if loc == nil {
			t.Fatal("no goal_from entry in cases.go format comment")
		}
		entry := text[loc[0]:]
		if next := regexp.MustCompile(`\n//\s+[a-z_]+\s`).FindStringIndex(entry[1:]); next != nil {
			entry = entry[:next[0]+1]
		}
		for _, re := range []string{`spec`, `User Story|期望行为`, `(?i)二选一|either`, `quote`} {
			if !regexp.MustCompile(re).MatchString(entry) {
				t.Errorf("goal_from doc missing %s: %s", re, entry)
			}
		}
	})

	t.Run("guards (paths, or path plus section, one or more) and core: true are accepted and loaded", func(t *testing.T) {
		c := goodCaseMap()
		c["guards"] = []any{
			"skills/engineering/to-ticket/SKILL.md",
			map[string]any{"path": "skills/engineering/to-spec/SKILL.md", "section": "测试决策"},
			map[string]any{"path": "skills/engineering/pr/references/body.md"},
		}
		c["core"] = true
		if got := ValidateCaseRaw(c); len(got) != 0 {
			t.Fatalf("expected no problems, got %+v", got)
		}
		loaded := caseFromRaw("demo", c)
		want := []Guard{
			{Path: "skills/engineering/to-ticket/SKILL.md"},
			{Path: "skills/engineering/to-spec/SKILL.md", Section: "测试决策"},
			{Path: "skills/engineering/pr/references/body.md"},
		}
		if !reflect.DeepEqual(loaded.Guards, want) || !loaded.Core {
			t.Fatalf("loaded guards=%+v core=%v", loaded.Guards, loaded.Core)
		}
		c["core"] = false
		if got := ValidateCaseRaw(c); len(got) != 0 {
			t.Fatalf("core false: %+v", got)
		}
	})

	t.Run("a malformed guards or core is a problem on that field, saying what is wrong", func(t *testing.T) {
		for _, tc := range []struct {
			field string
			value any
			says  string
		}{
			{"guards", "skills/a.md", "数组"},
			{"guards", map[string]any{"path": "skills/a.md"}, "数组"},
			{"guards", []any{}, "至少"},
			{"guards", []any{map[string]any{"section": "步骤"}}, "path"},
			{"guards", []any{map[string]any{"path": "  "}}, "path"},
			{"guards", []any{""}, "path"},
			{"guards", []any{float64(3)}, "第 1 条"},
			{"guards", []any{"skills/a.md", map[string]any{"path": "skills/b.md", "section": ""}}, "第 2 条"},
			{"guards", []any{map[string]any{"path": "skills/b.md", "section": float64(1)}}, "section"},
			{"guards", []any{"/abs/skills/a.md"}, "相对"},
			{"guards", []any{"skills/../../etc/passwd"}, "相对"},
			{"core", "true", "true 或 false"},
			{"core", float64(1), "true 或 false"},
		} {
			c := goodCaseMap()
			c[tc.field] = tc.value
			ps := ValidateCaseRaw(c)
			if len(ps) != 1 || ps[0].Field != tc.field || !strings.Contains(ps[0].Message, tc.says) {
				t.Errorf("%s=%#v: got %+v, want one %s problem saying %q", tc.field, tc.value, ps, tc.field, tc.says)
			}
		}
	})

	t.Run("the format description in cases.go says what guards and core are", func(t *testing.T) {
		b, err := os.ReadFile("cases.go")
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		if !regexp.MustCompile(`(?m)^//\s+guards\s+optional`).MatchString(text) || !regexp.MustCompile(`(?m)^//\s+core\s+optional`).MatchString(text) {
			t.Fatalf("cases.go format comment missing guards / core entries")
		}
	})

	t.Run("the format description in cases.go says what home_commit is for", func(t *testing.T) {
		b, err := os.ReadFile("cases.go")
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		if !regexp.MustCompile(`home_commit\s+optional`).MatchString(text) || !strings.Contains(text, "--home-repo") {
			t.Fatalf("cases.go format comment missing home_commit description")
		}
	})

	t.Run("mcp accepts non-empty unique non-whitespace server names and coexists with browser", func(t *testing.T) {
		c := goodCaseMap()
		c["mcp"] = []any{"posthog", "plugin:linear:linear"}
		c["browser"] = true
		if got := ValidateCaseRaw(c); len(got) != 0 {
			t.Fatalf("expected no problems, got %+v", got)
		}
		loaded := caseFromRaw("demo", c)
		want := []string{"posthog", "plugin:linear:linear"}
		if !reflect.DeepEqual(loaded.MCP, want) || !loaded.Browser {
			t.Fatalf("loaded mcp=%v browser=%v", loaded.MCP, loaded.Browser)
		}
	})

	t.Run("malformed mcp is rejected with clear field message", func(t *testing.T) {
		for _, tc := range []struct {
			value any
			says  string
		}{
			{"posthog", "数组"},
			{map[string]any{"posthog": true}, "数组"},
			{[]any{}, "至少"},
			{[]any{float64(1)}, "字符串"},
			{[]any{""}, "非空"},
			{[]any{"   "}, "非空"},
			{[]any{"post hog"}, "空白"},
			{[]any{"posthog\t"}, "空白"},
			{[]any{"posthog", "posthog"}, "重复"},
		} {
			c := goodCaseMap()
			c["mcp"] = tc.value
			ps := ValidateCaseRaw(c)
			if len(ps) != 1 || ps[0].Field != "mcp" || !strings.Contains(ps[0].Message, tc.says) {
				t.Errorf("mcp=%#v: got %+v, want one mcp problem saying %q", tc.value, ps, tc.says)
			}
		}
	})
}
