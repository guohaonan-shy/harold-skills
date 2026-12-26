package eval

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

func goodRouteCaseMap() map[string]any {
	return map[string]any{
		"commit":          "a1b2c3d",
		"prompt":          "我有个想法，帮我拷问一下，把暗中的假设问出来",
		"expect_skills":   []any{"idea-loop:grill"},
		"forbid_skills":   []any{"idea-loop:to-spec"},
		"synthetic_basis": "grill 的 description：人要拷问自己的想法",
	}
}

func goodRouteCase() RouteCase {
	return RouteCase{
		Commit:         "a1b2c3d",
		Prompt:         "我有个想法，帮我拷问一下，把暗中的假设问出来",
		ExpectSkills:   []string{"idea-loop:grill"},
		ForbidSkills:   []string{"idea-loop:to-spec"},
		SyntheticBasis: "grill 的 description：人要拷问自己的想法",
	}
}

func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func hasRouteProblem(ps []CaseProblem, field string, sub string) bool {
	for _, p := range ps {
		if p.Field == field && (sub == "" || strings.Contains(p.Message, sub)) {
			return true
		}
	}
	return false
}

func skillMdText(name, description, body string) string {
	if body == "" {
		body = "body"
	}
	return "---\nname: " + name + "\ndescription: " + description + "\n---\n\n" + body + "\n"
}

func mapTrees(base, work map[string]string) func(path, side string) (string, bool) {
	return func(p, side string) (string, bool) {
		m := work
		if side == "base" {
			m = base
		}
		v, ok := m[p]
		return v, ok
	}
}

func TestRouteUnit(t *testing.T) {
	t.Run("a complete case has no problems; a case that names a project, a home commit, references and a smaller turn limit still has none", func(t *testing.T) {
		if got := ValidateRouteCaseRaw(goodRouteCaseMap()); len(got) != 0 {
			t.Fatalf("goodCase problems: %+v", got)
		}
		c := goodRouteCaseMap()
		c["repo"] = "tofelair"
		c["home_commit"] = "abcdef1"
		c["expect_references"] = []any{"skills/productivity/grill/references/x.md"}
		c["known_fail"] = float64(12)
		c["max_turns"] = float64(3)
		delete(c, "synthetic_basis")
		c["source"] = "2026-12-01 的 grill 会话"
		if got := ValidateRouteCaseRaw(c); len(got) != 0 {
			t.Fatalf("full case problems: %+v", got)
		}
	})

	t.Run("a prompt that starts with a slash command is a format error: a slash command is not routed", func(t *testing.T) {
		for _, prompt := range []string{"/idea-loop:grill 我的想法", "  /grill x"} {
			c := goodRouteCaseMap()
			c["prompt"] = prompt
			p := ValidateRouteCaseRaw(c)
			if len(p) != 1 || p[0].Field != "prompt" || !strings.Contains(p[0].Message, "斜杠命令") {
				t.Fatalf("prompt %q: got %+v", prompt, p)
			}
		}
		c := goodRouteCaseMap()
		c["prompt"] = "看一下 /tmp/x 这个路径"
		if got := ValidateRouteCaseRaw(c); len(got) != 0 {
			t.Fatalf("slash later in sentence should be fine: %+v", got)
		}
	})

	t.Run("a prompt with a word that tells the session it is a test is a format error, as for a replay case", func(t *testing.T) {
		for _, word := range []string{"回放", "eval", "judge", "评测"} {
			c := goodRouteCaseMap()
			c["prompt"] = "这是一次 " + word + "：帮我拷问"
			p := ValidateRouteCaseRaw(c)
			if !hasRouteProblem(p, "prompt", word) {
				t.Fatalf("word %q not reported: %+v", word, p)
			}
		}
	})

	t.Run("expect_skills is required, a skill cannot be expected and forbidden, and the source is exactly one of source / synthetic_basis", func(t *testing.T) {
		noExpect := goodRouteCaseMap()
		delete(noExpect, "expect_skills")
		if !hasRouteProblem(ValidateRouteCaseRaw(noExpect), "expect_skills", "") {
			t.Fatal("missing expect_skills not reported")
		}
		emptyExpect := goodRouteCaseMap()
		emptyExpect["expect_skills"] = []any{}
		if !hasRouteProblem(ValidateRouteCaseRaw(emptyExpect), "expect_skills", "") {
			t.Fatal("empty expect_skills not reported")
		}
		overlap := goodRouteCaseMap()
		overlap["forbid_skills"] = []any{"idea-loop:grill"}
		if !hasRouteProblem(ValidateRouteCaseRaw(overlap), "forbid_skills", "同时在 expect_skills") {
			t.Fatal("overlap forbid/expect not reported")
		}
		both := goodRouteCaseMap()
		both["source"] = "某会话"
		if !hasRouteProblem(ValidateRouteCaseRaw(both), "synthetic_basis", "冲突") {
			t.Fatal("source + synthetic_basis conflict not reported")
		}
		neither := goodRouteCaseMap()
		delete(neither, "synthetic_basis")
		if !hasRouteProblem(ValidateRouteCaseRaw(neither), "source", "二选一") {
			t.Fatal("missing both source and synthetic_basis not reported")
		}
	})

	t.Run("known_fail is an issue number, max_turns is 1 to 6, a bad commit and a misspelled field are named", func(t *testing.T) {
		c1 := goodRouteCaseMap()
		c1["known_fail"] = "x"
		if !hasRouteProblem(ValidateRouteCaseRaw(c1), "known_fail", "") {
			t.Fatal("string known_fail not reported")
		}
		c2 := goodRouteCaseMap()
		c2["known_fail"] = float64(0)
		if !hasRouteProblem(ValidateRouteCaseRaw(c2), "known_fail", "") {
			t.Fatal("zero known_fail not reported")
		}
		c3 := goodRouteCaseMap()
		c3["max_turns"] = float64(RouteMaxTurns + 1)
		if !hasRouteProblem(ValidateRouteCaseRaw(c3), "max_turns", "") {
			t.Fatal("max_turns > 6 not reported")
		}
		c4 := goodRouteCaseMap()
		c4["commit"] = "zzz"
		if !hasRouteProblem(ValidateRouteCaseRaw(c4), "commit", "") {
			t.Fatal("bad commit not reported")
		}
		c5 := goodRouteCaseMap()
		c5["expect_skill"] = []any{"x"}
		if !hasRouteProblem(ValidateRouteCaseRaw(c5), "expect_skill", "没有 expect_skill 这个字段") {
			t.Fatal("misspelled field not reported")
		}
		c6 := goodRouteCaseMap()
		c6["expect_references"] = []any{"/abs/x.md"}
		if !hasRouteProblem(ValidateRouteCaseRaw(c6), "expect_references", "") {
			t.Fatal("absolute expect_references not reported")
		}
	})

	t.Run("a route passes when every expected skill and reference is there and no forbidden skill is", func(t *testing.T) {
		c := goodRouteCase()
		c.ExpectReferences = []string{"skills/productivity/grill/references/x.md"}
		ok := JudgeRoute(c, []string{"idea-loop:grill"}, nil, map[string]int{"skills/productivity/grill/references/x.md": 1})
		if !ok.Pass {
			t.Fatalf("expected pass, got %+v", ok)
		}
		noRef := JudgeRoute(c, []string{"idea-loop:grill"}, nil, map[string]int{})
		if noRef.Pass || !reflect.DeepEqual(noRef.MissingReferences, []string{"skills/productivity/grill/references/x.md"}) {
			t.Fatalf("expected missing ref, got %+v", noRef)
		}
	})

	t.Run("a failure says what was missing, what was too much and everything that was loaded, next to the sentence", func(t *testing.T) {
		c := goodRouteCase()
		j := JudgeRoute(c, []string{"idea-loop:to-spec", "idea-loop:issues"}, nil, nil)
		if j.Pass || !reflect.DeepEqual(j.MissingSkills, []string{"idea-loop:grill"}) || !reflect.DeepEqual(j.ExtraSkills, []string{"idea-loop:to-spec"}) {
			t.Fatalf("unexpected verdict: %+v", j)
		}
		text := strings.Join(FailureLines(c, j), "\n")
		for _, want := range []string{c.Prompt, "缺了：idea-loop:grill", "多了：idea-loop:to-spec", "实际加载了：idea-loop:to-spec、idea-loop:issues"} {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %q in:\n%s", want, text)
			}
		}
		emptyText := strings.Join(FailureLines(c, JudgeRoute(c, []string{}, nil, nil)), "\n")
		if !strings.Contains(emptyText, "没有加载任何 skill") {
			t.Fatalf("expected no-skill line in:\n%s", emptyText)
		}
	})

	t.Run("a forbidden skill counts only when it was loaded before the first expected one; with no expected one loaded, anywhere", func(t *testing.T) {
		c := goodRouteCase()
		judge := func(order []string) RouteVerdict {
			return JudgeRoute(c, LoadedSkills(order, nil), order, nil)
		}
		before := judge([]string{"idea-loop:to-spec", "idea-loop:grill"})
		if before.Pass || !reflect.DeepEqual(before.ExtraSkills, []string{"idea-loop:to-spec"}) {
			t.Fatalf("before: %+v", before)
		}
		beforeText := strings.Join(FailureLines(c, before), "\n")
		if !strings.Contains(beforeText, "多了：idea-loop:to-spec（不该加载，在期望的 skill 之前加载了）") ||
			!strings.Contains(beforeText, "加载的先后：idea-loop:to-spec → idea-loop:grill") {
			t.Fatalf("unexpected beforeText:\n%s", beforeText)
		}

		after := judge([]string{"idea-loop:grill", "idea-loop:to-spec", "idea-loop:grill"})
		if !after.Pass || len(after.ExtraSkills) != 0 {
			t.Fatalf("expected pass when forbidden loaded after expected: %+v", after)
		}

		none := judge([]string{"idea-loop:issues", "idea-loop:to-spec"})
		if none.Pass || !reflect.DeepEqual(none.MissingSkills, []string{"idea-loop:grill"}) || !reflect.DeepEqual(none.ExtraSkills, []string{"idea-loop:to-spec"}) {
			t.Fatalf("none: %+v", none)
		}
		noneText := strings.Join(FailureLines(c, none), "\n")
		if !strings.Contains(noneText, "多了：idea-loop:to-spec（不该加载，加载了）") {
			t.Fatalf("unexpected noneText:\n%s", noneText)
		}

		twoExpected := goodRouteCase()
		twoExpected.ExpectSkills = []string{"idea-loop:grill", "idea-loop:retro"}
		secondFirst := JudgeRoute(twoExpected, []string{"idea-loop:grill", "idea-loop:retro", "idea-loop:to-spec"}, []string{"idea-loop:retro", "idea-loop:to-spec", "idea-loop:grill"}, nil)
		if !secondFirst.Pass {
			t.Fatalf("expected pass when first of any expected skill comes first: %+v", secondFirst)
		}
	})

	t.Run("a bare skill name the session used is read as the one listed skill that ends with it; an ambiguous one stays as it is", func(t *testing.T) {
		available := []string{"idea-loop:grill", "idea-loop:retro", "other:retro"}
		if got := LoadedSkills([]string{"grill", "idea-loop:retro"}, available); !reflect.DeepEqual(got, []string{"idea-loop:grill", "idea-loop:retro"}) {
			t.Fatalf("got %v", got)
		}
		if got := LoadedSkills([]string{"retro"}, available); !reflect.DeepEqual(got, []string{"retro"}) {
			t.Fatalf("ambiguous got %v", got)
		}
		if got := LoadOrder([]string{"retro", "grill", "idea-loop:retro", "grill"}, available); !reflect.DeepEqual(got, []string{"retro", "idea-loop:grill", "idea-loop:retro", "idea-loop:grill"}) {
			t.Fatalf("loadOrder got %v", got)
		}
	})

	t.Run("a name the case asks for that the skill list does not have is reported", func(t *testing.T) {
		c := goodRouteCase()
		c.ExpectSkills = []string{"idea-loop:grill", "idea-loop:nope"}
		c.ForbidSkills = []string{"idea-loop:to-spec", "idea-loop:gone"}
		got := UnknownSkills(c, []string{"idea-loop:grill", "idea-loop:to-spec"})
		if !reflect.DeepEqual(got, []string{"idea-loop:nope", "idea-loop:gone"}) {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("descriptionOf reads a one-line, a folded and a literal description, and squeezes the spaces", func(t *testing.T) {
		if got := DescriptionOf(skillMdText("a", "拷问式访谈  做 x", "")); got != "拷问式访谈 做 x" {
			t.Fatalf("one-line: %q", got)
		}
		if got := DescriptionOf("---\nname: a\ndescription: >\n  第一行\n  第二行\nallowed-tools: Read\n---\nbody"); got != "> 第一行 第二行" {
			t.Fatalf("folded: %q", got)
		}
		if got := DescriptionOf("no frontmatter"); got != "" {
			t.Fatalf("no frontmatter: %q", got)
		}
	})

	t.Run("a skill whose reference changed is touched; the suite is not run whole", func(t *testing.T) {
		base := map[string]string{
			"skills/p/grill/SKILL.md":        skillMdText("grill", "d", ""),
			"skills/p/grill/references/x.md": "a",
		}
		work := map[string]string{
			"skills/p/grill/SKILL.md":        skillMdText("grill", "d", ""),
			"skills/p/grill/references/x.md": "b",
		}
		out := ChangeOfSkills([]SkillFileChange{{Status: "M", Path: "skills/p/grill/references/x.md"}}, mapTrees(base, work), "idea-loop")
		if out.All || !reflect.DeepEqual(out.Touched, []string{"idea-loop:grill"}) {
			t.Fatalf("got %+v", out)
		}
	})

	t.Run("a body-only change to a SKILL.md touches that skill; a description change runs the whole suite", func(t *testing.T) {
		base := map[string]string{"skills/p/grill/SKILL.md": skillMdText("grill", "d", "old")}
		body := ChangeOfSkills([]SkillFileChange{{Status: "M", Path: "skills/p/grill/SKILL.md"}}, mapTrees(base, map[string]string{"skills/p/grill/SKILL.md": skillMdText("grill", "d", "new")}), "idea-loop")
		if body.All || !reflect.DeepEqual(body.Touched, []string{"idea-loop:grill"}) {
			t.Fatalf("body: %+v", body)
		}
		desc := ChangeOfSkills([]SkillFileChange{{Status: "M", Path: "skills/p/grill/SKILL.md"}}, mapTrees(base, map[string]string{"skills/p/grill/SKILL.md": skillMdText("grill", "d2", "old")}), "idea-loop")
		if !desc.All || !strings.Contains(desc.Reason, "idea-loop:grill 的 description 变了") {
			t.Fatalf("desc: %+v", desc)
		}
	})

	t.Run("a skill added or deleted runs the whole suite; a file outside any skill touches nothing", func(t *testing.T) {
		added := ChangeOfSkills([]SkillFileChange{{Status: "A", Path: "skills/p/new/SKILL.md"}}, mapTrees(map[string]string{}, map[string]string{"skills/p/new/SKILL.md": skillMdText("new", "d", "")}), "idea-loop")
		if !added.All {
			t.Fatalf("added: %+v", added)
		}
		deleted := ChangeOfSkills([]SkillFileChange{{Status: "D", Path: "skills/p/old/SKILL.md"}}, mapTrees(map[string]string{"skills/p/old/SKILL.md": skillMdText("old", "d", "")}, map[string]string{}), "idea-loop")
		if !deleted.All {
			t.Fatalf("deleted: %+v", deleted)
		}
		other := ChangeOfSkills([]SkillFileChange{{Status: "M", Path: "skills/README.md"}, {Status: "M", Path: "agents/x.md"}}, mapTrees(map[string]string{}, map[string]string{}), "idea-loop")
		if other.All || len(other.Touched) != 0 {
			t.Fatalf("other: %+v", other)
		}
	})

	t.Run("selectByChange: the whole suite, or the cases that expect a touched skill, or nothing", func(t *testing.T) {
		cases := []RouteCase{
			{Name: "a", ExpectSkills: []string{"idea-loop:grill"}},
			{Name: "b", ExpectSkills: []string{"idea-loop:retro", "idea-loop:grill"}},
			{Name: "c", ExpectSkills: []string{"idea-loop:retro"}},
		}
		namesOf := func(sel SelectedRouteCases) []string {
			out := make([]string, len(sel.Cases))
			for i, c := range sel.Cases {
				out[i] = c.Name
			}
			return out
		}
		if got := namesOf(SelectByChange(cases, SkillChangeResult{All: true, Reason: "x"}, nil)); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
			t.Fatalf("all: %v", got)
		}
		if got := namesOf(SelectByChange(cases, SkillChangeResult{Touched: []string{"idea-loop:grill"}}, nil)); !reflect.DeepEqual(got, []string{"a", "b"}) {
			t.Fatalf("touched: %v", got)
		}
		if got := namesOf(SelectByChange(cases, SkillChangeResult{}, nil)); len(got) != 0 {
			t.Fatalf("none: %v", got)
		}
	})

	t.Run("selectByChange: the cases a diff added or changed are picked next to the cases of a touched skill, and the whole suite already holds them", func(t *testing.T) {
		cases := []RouteCase{
			{Name: "a", ExpectSkills: []string{"idea-loop:grill"}},
			{Name: "b", ExpectSkills: []string{"idea-loop:retro"}},
			{Name: "c", ExpectSkills: []string{"idea-loop:to-spec"}},
		}
		namesOf := func(sel SelectedRouteCases) []string {
			out := make([]string, len(sel.Cases))
			for i, c := range sel.Cases {
				out[i] = c.Name
			}
			return out
		}
		nothing := SkillChangeResult{}
		onlyNew := SelectByChange(cases, nothing, []string{"c"})
		if !reflect.DeepEqual(namesOf(onlyNew), []string{"c"}) || !strings.Contains(onlyNew.Why, "新增或改动的用例 c") {
			t.Fatalf("onlyNew: %+v", onlyNew)
		}
		both := SelectByChange(cases, SkillChangeResult{Touched: []string{"idea-loop:grill"}}, []string{"c"})
		if !reflect.DeepEqual(namesOf(both), []string{"a", "c"}) {
			t.Fatalf("both: %v", namesOf(both))
		}
		dedup := SelectByChange(cases, SkillChangeResult{Touched: []string{"idea-loop:retro"}}, []string{"b"})
		if !reflect.DeepEqual(namesOf(dedup), []string{"b"}) {
			t.Fatalf("dedup: %v", namesOf(dedup))
		}
		all := SelectByChange(cases, SkillChangeResult{All: true, Reason: "x"}, []string{"c"})
		if !reflect.DeepEqual(namesOf(all), []string{"a", "b", "c"}) {
			t.Fatalf("all: %v", namesOf(all))
		}
		if got := SelectByChange(cases, nothing, []string{"gone"}).Cases; len(got) != 0 {
			t.Fatalf("gone: %v", got)
		}
		if got := SelectByChange(cases, nothing, nil).Cases; len(got) != 0 {
			t.Fatalf("nil third arg: %v", got)
		}
	})

	t.Run("modelKey: nothing set anywhere is null; the organisation's settings beat the project's and the user's; the settings' model is left out when the flag or ANTHROPIC_MODEL decides", func(t *testing.T) {
		root := t.TempDir()
		user := filepath.Join(root, ".claude")
		_ = os.MkdirAll(user, 0o755)
		managed := filepath.Join(root, "managed-settings.json")
		cases := []RouteCase{{Name: "a", Commit: "HEAD"}}
		key := func(flag string, env []string) string {
			if env == nil {
				env = []string{"HOME=" + root}
			}
			return ModelKey(ModelKeyOptions{
				Flag:        flag,
				Env:         env,
				Cases:       cases,
				CloneOf:     func(string) string { return root },
				ManagedFile: managed,
			})
		}
		if got := key("", nil); got != "" {
			t.Fatalf("expected empty when nothing set, got %q", got)
		}
		_ = writeJSONFile(filepath.Join(user, "settings.json"), map[string]any{"model": "opus"})
		userOnly := key("", nil)
		if !strings.Contains(userOnly, "opus") {
			t.Fatalf("expected opus in %q", userOnly)
		}
		_ = writeJSONFile(managed, map[string]any{"model": "sonnet"})
		mgKey := key("", nil)
		if !strings.Contains(mgKey, "sonnet") || strings.Contains(mgKey, "opus") {
			t.Fatalf("managed should beat user: %q", mgKey)
		}
		flagKey := key("haiku", nil)
		if strings.Contains(flagKey, "sonnet") || strings.Contains(flagKey, "opus") || !strings.Contains(flagKey, "haiku") {
			t.Fatalf("flag should decide: %q", flagKey)
		}
		envKey := key("", []string{"HOME=" + root, "ANTHROPIC_MODEL=opus"})
		if strings.Contains(envKey, "sonnet") {
			t.Fatalf("ANTHROPIC_MODEL should beat managed: %q", envKey)
		}
		if key("haiku", nil) == key("opus", nil) {
			t.Fatal("different flags should give different keys")
		}
		_ = os.WriteFile(managed, []byte("not json"), 0o644)
		if got := key("", nil); got != userOnly {
			t.Fatalf("invalid managed json should fall back to userOnly: got %q, want %q", got, userOnly)
		}
		foundAM := false
		for _, k := range ModelEnvVars {
			if k == "ANTHROPIC_MODEL" {
				foundAM = true
			}
		}
		if !foundAM {
			t.Fatal("ModelEnvVars missing ANTHROPIC_MODEL")
		}
		if !regexp.MustCompile(`ClaudeCode/managed-settings\.json$`).MatchString(ManagedSettingsFile("darwin")) {
			t.Fatalf("darwin managed path: %q", ManagedSettingsFile("darwin"))
		}
		if got := ManagedSettingsFile("linux"); got != "/etc/claude-code/managed-settings.json" {
			t.Fatalf("linux managed path: %q", got)
		}
	})

	t.Run("modelsRan: the models the cached sessions ran on, from the traces of the selected cases only", func(t *testing.T) {
		results := map[string]RouteCaseResult{
			"a": {Attempts: []RouteAttemptRecord{
				{Trace: &trace.Session{Model: "claude-opus-5-5"}},
				{Trace: &trace.Session{Model: "claude-opus-5-5"}},
			}},
			"b": {Attempts: []RouteAttemptRecord{
				{Trace: &trace.Session{Model: "claude-sonnet-5-5"}},
			}},
			"c": {Attempts: []RouteAttemptRecord{
				{Trace: &trace.Session{}},
				{Status: "no-result"},
			}},
		}
		if got := ModelsRan(results, []RouteCase{{Name: "a"}, {Name: "b"}, {Name: "c"}}); !reflect.DeepEqual(got, []string{"claude-opus-5-5", "claude-sonnet-5-5"}) {
			t.Fatalf("all three: %v", got)
		}
		if got := ModelsRan(results, []RouteCase{{Name: "a"}}); !reflect.DeepEqual(got, []string{"claude-opus-5-5"}) {
			t.Fatalf("only a: %v", got)
		}
		if got := ModelsRan(results, []RouteCase{{Name: "c"}, {Name: "gone"}}); len(got) != 0 {
			t.Fatalf("c and gone: %v", got)
		}
		if got := ModelsRan(nil, []RouteCase{{Name: "a"}}); len(got) != 0 {
			t.Fatalf("nil results: %v", got)
		}
	})

	t.Run("route cases that ship with the plugin pass the format check", func(t *testing.T) {
		root := filepath.Join("..", "..", "..", "idea-loop", "evals", "route")
		if _, err := os.Stat(filepath.Join(root, "cases")); err != nil {
			t.Skip("shipped route cases not present at relative path")
		}
		if ps := RouteProblems(ReadRouteCases(root)); len(ps) != 0 {
			t.Fatalf("shipped route cases have format problems: %+v", ps)
		}
	})
}

func TestRouteCoverage(t *testing.T) {
	plugin := filepath.Join("..", "..", "..", "idea-loop")
	if _, err := os.Stat(filepath.Join(plugin, "evals", "route", "cases")); err != nil {
		t.Skip("idea-loop plugin not present at relative path")
	}
	entries := ReadRouteCases(filepath.Join(plugin, "evals", "route"))
	var cases []*RouteCase
	for _, e := range entries {
		if e.Case != nil {
			cases = append(cases, e.Case)
		}
	}

	t.Run("every skill the model can load on its own is expected by at least one route case", func(t *testing.T) {
		missing := UncoveredSkills(ModelInvocableSkills(plugin), cases)
		if len(missing) != 0 {
			t.Fatalf("这些 skill 没有路由用例（在 idea-loop/evals/route/cases/ 下加一个，expect_skills 写它）：\n%s", strings.Join(missing, "\n"))
		}
	})

	t.Run("the list of model-invocable skills leaves out the ones only a person can call", func(t *testing.T) {
		skills := ModelInvocableSkills(plugin)
		set := map[string]bool{}
		for _, s := range skills {
			set[s] = true
		}
		if !set["idea-loop:grill-with-everything"] {
			t.Fatal("grill-with-everything can be loaded by the model")
		}
		for _, only := range []string{"idea-loop:setup", "idea-loop:agent-builder"} {
			if set[only] {
				t.Fatalf("%s sets disable-model-invocation and must not be in list", only)
			}
		}
	})

	t.Run("removing the only case of a skill makes the check name that skill", func(t *testing.T) {
		skills := []string{"idea-loop:a", "idea-loop:b"}
		two := []*RouteCase{
			{ExpectSkills: []string{"idea-loop:a"}},
			{ExpectSkills: []string{"idea-loop:b", "idea-loop:a"}},
		}
		if got := UncoveredSkills(skills, two); len(got) != 0 {
			t.Fatalf("two: %v", got)
		}
		if got := UncoveredSkills(skills, []*RouteCase{two[0]}); !reflect.DeepEqual(got, []string{"idea-loop:b"}) {
			t.Fatalf("one: %v", got)
		}
		if got := UncoveredSkills(skills, []*RouteCase{two[0], nil}); !reflect.DeepEqual(got, []string{"idea-loop:b"}) {
			t.Fatalf("with nil case: %v", got)
		}
		if got := UncoveredSkills(skills, nil); !reflect.DeepEqual(got, skills) {
			t.Fatalf("empty: %v", got)
		}
	})

	t.Run("every route case has the right format, and the skills and references it names exist in the plugin", func(t *testing.T) {
		if ps := RouteProblems(entries); len(ps) != 0 {
			t.Fatalf("routeProblems: %+v", ps)
		}
		known := map[string]bool{}
		for _, s := range ModelInvocableSkills(plugin) {
			known[s] = true
		}
		var bad []string
		for _, c := range cases {
			for _, s := range append(append([]string{}, c.ExpectSkills...), c.ForbidSkills...) {
				if strings.HasPrefix(s, "idea-loop:") && !known[s] {
					bad = append(bad, c.Name+": "+s+" 不是这个插件里模型可调的 skill")
				}
			}
			for _, r := range c.ExpectReferences {
				if !fileExists(filepath.Join(plugin, filepath.FromSlash(r))) {
					bad = append(bad, c.Name+": "+r+" 在插件里不存在")
				}
			}
		}
		if len(bad) != 0 {
			t.Fatalf("bad cases:\n%s", strings.Join(bad, "\n"))
		}
	})

	t.Run("missing local commits reports absent commits, passes existing ones, skips cross-repo cases, and detects shallow clones", func(t *testing.T) {
		repo := t.TempDir()
		for _, args := range [][]string{
			{"init", "-q", "-b", "main"},
			{"config", "user.email", "test@example.com"},
			{"config", "user.name", "test"},
		} {
			if _, err := gitCmd(repo, args...); err != nil {
				t.Fatalf("git %v: %v", args, err)
			}
		}
		if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := gitCmd(repo, "add", "a.txt"); err != nil {
			t.Fatal(err)
		}
		if _, err := gitCmd(repo, "commit", "-q", "-m", "first"); err != nil {
			t.Fatal(err)
		}
		headBytes, err := gitCmd(repo, "rev-parse", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		head := strings.TrimSpace(string(headBytes))
		absent := "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"

		if got := MissingLocalCommits(repo, []*RouteCase{
			{Name: "real-local", Commit: head},
			{Name: "cross-repo", Repo: "tofelair", Commit: absent},
			nil,
		}); len(got) != 0 {
			t.Fatalf("expected no missing commits, got %v", got)
		}

		got := MissingLocalCommits(repo, []*RouteCase{
			{Name: "real-local", Commit: head},
			{Name: "bad-local", Commit: absent},
			{Name: "cross-repo", Repo: "tofelair", Commit: absent},
		})
		if len(got) != 1 || !strings.Contains(got[0], "bad-local") || !strings.Contains(got[0], absent) {
			t.Fatalf("expected bad-local with %s, got %v", absent, got)
		}

		if IsShallowRepo(repo) {
			t.Fatal("full local repo reported as shallow")
		}
		shallow := filepath.Join(t.TempDir(), "shallow")
		if _, err := gitCmd(repo, "clone", "-q", "--depth", "1", "file://"+repo, shallow); err != nil {
			t.Fatalf("shallow clone: %v", err)
		}
		if !IsShallowRepo(shallow) {
			t.Fatal("depth-1 clone not reported as shallow")
		}
	})

	t.Run("every local route case references an existing commit in this repository", func(t *testing.T) {
		repoRoot := gitTopLevel(plugin)
		if repoRoot == "" {
			t.Skip("not inside a git repository")
		}
		if IsShallowRepo(repoRoot) {
			t.Skip("shallow clone: skip local route commit existence check")
		}
		if missing := MissingLocalCommits(repoRoot, cases); len(missing) != 0 {
			t.Fatalf("本仓路由用例引用了不存在的提交：\n%s", strings.Join(missing, "\n"))
		}
	})
}

func TestRouteCLIHelp(t *testing.T) {
	var buf bytes.Buffer
	cmd := Command(Deps{Stdout: &buf, Stderr: &buf})
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("eval --help failed: %v", err)
	}
	if !strings.Contains(buf.String(), "route") {
		t.Fatalf("eval --help missing route:\n%s", buf.String())
	}

	buf.Reset()
	cmd = Command(Deps{Stdout: &buf, Stderr: &buf})
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"route", "--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("eval route --help failed: %v", err)
	}
	help := buf.String()
	wantFlags := []string{
		"--list", "--case", "--all", "--changed",
		"--repo", "--after-plugin", "--cases-root", "--worktree",
		"--home-repo", "--model", "--budget", "--dyna", "--out",
	}
	for _, flag := range wantFlags {
		if !strings.Contains(help, flag) {
			t.Errorf("dyna eval route --help missing flag %s:\n%s", flag, help)
		}
	}
	for _, want := range []string{"新增或改动的路由用例", "未命中 skill 与用例改动时零花费退出 0"} {
		if !strings.Contains(help, want) {
			t.Errorf("dyna eval route --help missing %q:\n%s", want, help)
		}
	}
	if strings.Contains(help, "没碰 skill 时零花费退出 0") {
		t.Errorf("dyna eval route --help still says '没碰 skill 时零花费退出 0':\n%s", help)
	}
}
