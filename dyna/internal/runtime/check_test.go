package runtime_test

// `dyna runtime check [<file>]`: a runtime description is checked against the capability template in
// capabilities.md. The fake plugin below has a three-capability list and template, so the tests do not move when
// the plugin's real list grows; the last tests run the real plugin.

import (
	"path/filepath"
	"strings"
	"testing"

	rt "github.com/guohaonan-shy/harold-skills/dyna/internal/runtime"
)

const checkCapabilities = `这是能力清单。

## 能力清单

| 能力 | 通用流程要它做什么 | 做不到时 |
|---|---|---|
| 定时任务 | 按时间开会话 | 退路 |
| 会话管理 | 开会话 | 退路 |
| 推送 | 提醒人 | 退路 |

## 退路

走退路。

## 能力模板

写说明时用。

### 定时任务

- **列出**：传入：无；拿回：任务；做不到时：退路。
- **创建**：传入：id；拿回：已建；做不到时：退路。

### 会话管理

- **开一个 issue 会话**：传入：worktree；拿回：会话 id；做不到时：停下。
- **分组**：传入：分组名；拿回：已归位；做不到时：跳过。

### 推送

- **推一句话**：传入：一句话；拿回：已推出；做不到时：退路。
`

const fakeGood = "# fake\n\n标记：`FAKE_SESSION`\n\n" +
	"## 定时任务\n\n- **列出**：`fake cron list`\n- **创建**：`fake cron create`\n\n" +
	"## 会话管理\n\n- **开一个 issue 会话**：`fake start`\n- **分组：没有**。\n\n" +
	"## 推送\n\n- **推一句话**：`fake push`\n"

// fakePlugin is a plugin directory with the fake capability list; the descriptions are not in it, the plugin
// carries none.
func fakePlugin(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, rt.DataDir, rt.CapabilitiesFile), checkCapabilities)
	return root
}

// checkEnv is the environment for a check against a fake plugin; home "" means a home that does not exist.
func checkEnv(root, home string) map[string]string {
	if home == "" {
		home = noHome
	}
	return map[string]string{rt.EnvPluginRoot: root, "IDEA_LOOP_HOME": home, "HOME": noUser}
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func TestCheckPassesAFullDescriptionWithOneLine(t *testing.T) {
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, fakeGood)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code != 0 || len(lines(r.stdout)) != 1 || !strings.Contains(r.stdout, "通过") || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
}

func TestCheckReportsAMissingSectionAndAnEmptyItemEachOnItsOwnLineWithTheSectionName(t *testing.T) {
	bad := "# fake\n\n标记：`FAKE_SESSION`\n\n" +
		"## 定时任务\n\n- **列出**：`fake cron list`\n- **创建**：\n\n" +
		"## 会话管理\n\n- **开一个 issue 会话**：`fake start`\n- **分组：没有**。\n"
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, bad)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code != 1 {
		t.Fatalf("exit code: %+v", r)
	}
	got := lines(r.all())
	if len(got) != 2 {
		t.Fatalf("want two lines, got %d: %q", len(got), got)
	}
	var push, empty string
	for _, l := range got {
		switch {
		case strings.Contains(l, "「推送」"):
			push = l
		case strings.Contains(l, "「定时任务」"):
			empty = l
		}
	}
	if push == "" || !strings.Contains(push, "缺") {
		t.Errorf("no line for the missing 推送 section: %q", got)
	}
	if empty == "" || !strings.Contains(empty, "「创建」") || !strings.Contains(empty, "没有") {
		t.Errorf("no line for the empty 创建 item under 定时任务: %q", got)
	}
}

func TestCheckReportsAMissingItemNameInASection(t *testing.T) {
	bad := strings.Replace(fakeGood, "- **列出**：`fake cron list`\n", "- 列出：`fake cron list`\n", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, bad)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	got := lines(r.all())
	if r.code != 1 || len(got) != 1 || !strings.Contains(got[0], "「定时任务」") || !strings.Contains(got[0], "「列出」") {
		t.Fatalf("%+v", r)
	}
}

func TestCheckReportsAFileWithoutAMarkerLine(t *testing.T) {
	bad := strings.Replace(fakeGood, "标记：`FAKE_SESSION`\n\n", "", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, bad)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	got := lines(r.all())
	if r.code != 1 || len(got) != 1 || !strings.Contains(got[0], "标记") {
		t.Fatalf("%+v", r)
	}
}

func TestCheckReportsAMisnamedSectionAndTheOneItShouldHaveBeen(t *testing.T) {
	bad := strings.Replace(fakeGood, "## 会话管理\n", "## 会话管理器\n", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, bad)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code != 1 {
		t.Fatalf("%+v", r)
	}
	var wrong, missing bool
	for _, l := range lines(r.all()) {
		wrong = wrong || (strings.Contains(l, "「会话管理器」") && strings.Contains(l, "能力清单"))
		missing = missing || (strings.Contains(l, "「会话管理」") && strings.Contains(l, "缺"))
	}
	if !wrong || !missing {
		t.Fatalf("misnamed section not reported: %+v", r)
	}
}

func TestCheckTakesASectionThatIsOnlyNoAsEveryItemNo(t *testing.T) {
	for _, body := range []string{"**没有**。走退路。", "没有。", "没有：这个环境做不到。"} {
		doc := strings.Replace(fakeGood, "- **推一句话**：`fake push`", body, 1)
		root := fakePlugin(t)
		file := filepath.Join(t.TempDir(), "fake.md")
		writeFile(t, file, doc)
		if r := dyna(checkEnv(root, ""), "runtime", "check", file); r.code != 0 {
			t.Errorf("%q: %+v", body, r)
		}
	}
	// 「没有」 as the start of a sentence that then says how it is done is not a whole-section no
	doc := strings.Replace(fakeGood, "- **推一句话**：`fake push`", "没有专门的工具，在对话里说。", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, doc)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code != 1 || !strings.Contains(r.all(), "「推送」") {
		t.Errorf("%+v", r)
	}
}

func TestCheckAcceptsTheWayToDoItOnTheLinesAfterTheItemName(t *testing.T) {
	doc := strings.Replace(fakeGood, "- **创建**：`fake cron create`", "- **创建**：\n  `fake cron create`，传入 id", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, doc)
	if r := dyna(checkEnv(root, ""), "runtime", "check", file); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	// but the next item is not the body of an empty one
	doc = strings.Replace(fakeGood, "- **创建**：`fake cron create`\n", "- **创建**：\n", 1)
	file2 := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file2, doc)
	if r := dyna(checkEnv(root, ""), "runtime", "check", file2); r.code != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestCheckTakesABoldNoAfterTheItemNameAsTheAnswerNotAsANewItemName(t *testing.T) {
	root := fakePlugin(t)
	for _, body := range []string{"- **创建**：**没有**", "- **创建**：**没有**。走退路。", "- **创建**: **没有**"} {
		doc := strings.Replace(fakeGood, "- **创建**：`fake cron create`", body, 1)
		file := filepath.Join(t.TempDir(), "fake.md")
		writeFile(t, file, doc)
		if r := dyna(checkEnv(root, ""), "runtime", "check", file); r.code != 0 {
			t.Errorf("%q: %+v", body, r)
		}
	}
	// the plain no still passes, and an item name with nothing after it is still reported
	doc := strings.Replace(fakeGood, "- **创建**：`fake cron create`", "- **创建**：没有", 1)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, doc)
	if r := dyna(checkEnv(root, ""), "runtime", "check", file); r.code != 0 {
		t.Errorf("plain no: %+v", r)
	}
	doc = strings.Replace(fakeGood, "- **创建**：`fake cron create`", "- **创建**：", 1)
	file = filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, doc)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code != 1 || !strings.Contains(r.all(), "「创建」") {
		t.Errorf("empty item: %+v", r)
	}
}

func TestTheModuleHelpDoesNotSayTheInjectionCarriesTheWholeCapabilitiesFile(t *testing.T) {
	r := dyna(checkEnv(fakePlugin(t), ""), "runtime", "--help")
	if r.code != 0 || strings.Contains(r.all(), "注入它的全文") || strings.Contains(r.all(), "插件不带任何运行环境的说明") || !strings.Contains(r.all(), "不带「能力模板」一节") || !strings.Contains(r.all(), "四处找得到的全部说明") {
		t.Fatalf("%+v", r)
	}
}

func TestCheckFindsItemsInSubsectionsAndIgnoresHeadingsInsideCodeFences(t *testing.T) {
	doc := strings.Replace(fakeGood, "## 推送\n\n- **推一句话**：`fake push`\n",
		"## 推送\n\n### 怎么推\n\n- **推一句话**：`fake push`\n\n```\n## 不是节\n```\n", 1)
	root := fakePlugin(t)
	file := filepath.Join(t.TempDir(), "fake.md")
	writeFile(t, file, doc)
	if r := dyna(checkEnv(root, ""), "runtime", "check", file); r.code != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestCheckOfAFileThatCannotBeReadSaysSo(t *testing.T) {
	root := fakePlugin(t)
	r := dyna(checkEnv(root, ""), "runtime", "check", filepath.Join(t.TempDir(), "nope.md"))
	if r.code == 0 || !strings.Contains(r.all(), "nope.md") {
		t.Fatalf("%+v", r)
	}
}

func TestCheckWithNoFileChecksEveryDescriptionWithAMarkerInTheThreePlaces(t *testing.T) {
	// a good description in each place, a bad one in each place, and files with no marker line (not descriptions)
	zed := "# zed\n\n标记：`ZED_SESSION`\n\n## 定时任务\n\n- **列出**：zed\n"
	repo := projectWith(t, map[string]string{"fake-p.md": fakeGood, "bad-p.md": strings.Replace(zed, "zed", "bad-p", 1), "notes.md": "# 细节文件，没有标记行\n\n## 随便\n"})
	h := homeWith(t, map[string]string{"fake-h.md": fakeGood, "bad-h.md": zed, "plain.md": "# 随手记\n"})
	u := userRootWith(t, map[string]string{"fake-u.md": fakeGood, "bad-u.md": zed})
	e := checkEnv(fakePlugin(t), h)
	e["HOME"] = u
	r := dynaIn(repo, e, "runtime", "check")
	if r.code != 1 {
		t.Fatalf("%+v", r)
	}
	out := r.all()
	for _, bad := range []string{"bad-p", "bad-h", "bad-u"} {
		if !strings.Contains(out, bad) {
			t.Errorf("the problems of %s are not reported: %s", bad, out)
		}
	}
	for _, l := range lines(out) {
		for _, fine := range []string{"fake-p", "fake-h", "fake-u", "plain", "notes"} {
			if strings.Contains(l, fine) {
				t.Errorf("a good description or a file that is not one is mentioned: %s", l)
			}
		}
		if !strings.Contains(l, "「推送」") && !strings.Contains(l, "「会话管理」") && !strings.Contains(l, "「定时任务」") {
			t.Errorf("a problem line names its section: %s", l)
		}
	}
	// the three good ones alone pass, and the line names how many were checked
	only := checkEnv(fakePlugin(t), homeWith(t, map[string]string{"fake-h.md": fakeGood}))
	only["HOME"] = userRootWith(t, map[string]string{"fake-u.md": fakeGood})
	ok := dynaIn(projectWith(t, map[string]string{"fake-p.md": fakeGood}), only, "runtime", "check")
	if ok.code != 0 || len(lines(ok.stdout)) != 1 || !strings.Contains(ok.stdout, "核了 3 份") {
		t.Fatalf("%+v", ok)
	}
}

func TestCheckWithNoFileAlsoChecksADescriptionAnEarlierPlaceShadows(t *testing.T) {
	// the same name in the project and in home: the project's is the one in use, and home's is checked too
	repo := projectWith(t, map[string]string{"fake.md": fakeGood})
	h := homeWith(t, map[string]string{"fake.md": "# fake\n\n标记：`FAKE_SESSION`\n\n## 推送\n\n- **推一句话**：`x`\n"})
	r := dynaIn(repo, checkEnv(fakePlugin(t), h), "runtime", "check")
	if r.code != 1 || !strings.Contains(r.all(), h) || !strings.Contains(r.all(), "「定时任务」") {
		t.Fatalf("%+v", r)
	}
}

func TestCheckWithNoFileAndNoDescriptionAtAllIsAnErrorThatPointsAtSetup(t *testing.T) {
	root := fakePlugin(t)
	if r := dyna(checkEnv(root, ""), "runtime", "check"); r.code != 1 || !strings.Contains(r.all(), "/idea-loop:setup") {
		t.Fatalf("%+v", r)
	}
}

func TestCheckWithNoFileChecksPluginDescriptionsAndInheritance(t *testing.T) {
	root := fakePlugin(t)
	writeFile(t, filepath.Join(root, rt.DataDir, "fake.md"), fakeGood)
	writeFile(t, filepath.Join(root, rt.DataDir, "fake-sub.md"),
		"# fake-sub\n\n标记：`FAKE_SESSION` + `FAKE_SUB`\n基于：fake\n\n## 推送\n\n- **推一句话**：`sub push`\n")
	writeFile(t, filepath.Join(root, rt.DataDir, "detail.md"), "# 细节参考\n\n没有标记行\n")

	r := dyna(checkEnv(root, ""), "runtime", "check")
	if r.code != 0 || len(lines(r.stdout)) != 1 || !strings.Contains(r.stdout, "核了 2 份") || strings.Contains(r.stdout, "detail") {
		t.Fatalf("%+v", r)
	}
}

func TestCheckWithNoFileNoticesWhenEarlierPlaceShadowsPluginWithoutChangingExitCode(t *testing.T) {
	root := fakePlugin(t)
	writeFile(t, filepath.Join(root, rt.DataDir, "fake.md"), fakeGood)

	h := homeWith(t, map[string]string{"fake.md": fakeGood})
	rHome := dyna(checkEnv(root, h), "runtime", "check")
	if rHome.code != 0 || !strings.Contains(rHome.stdout, "通过") || !strings.Contains(rHome.stdout, "home 的 fake.md 盖住了插件版") {
		t.Fatalf("home shadows valid: %+v", rHome)
	}

	repo := projectWith(t, map[string]string{"fake.md": fakeGood})
	rProj := dynaIn(repo, checkEnv(root, ""), "runtime", "check")
	if rProj.code != 0 || !strings.Contains(rProj.stdout, "通过") || !strings.Contains(rProj.stdout, "项目的 fake.md 盖住了插件版") {
		t.Fatalf("project shadows valid: %+v", rProj)
	}

	u := userRootWith(t, map[string]string{"fake.md": fakeGood})
	eUser := checkEnv(root, "")
	eUser["HOME"] = u
	rUser := dyna(eUser, "runtime", "check")
	if rUser.code != 0 || !strings.Contains(rUser.stdout, "通过") || !strings.Contains(rUser.stdout, "用户根目录的 fake.md 盖住了插件版") {
		t.Fatalf("user root shadows valid: %+v", rUser)
	}

	hBad := homeWith(t, map[string]string{"fake.md": "# fake\n\n标记：`FAKE_SESSION`\n\n## 推送\n\n- **推一句话**：`x`\n"})
	rBad := dyna(checkEnv(root, hBad), "runtime", "check")
	if rBad.code != 1 || !strings.Contains(rBad.stdout, "「定时任务」") || !strings.Contains(rBad.stdout, "home 的 fake.md 盖住了插件版") {
		t.Fatalf("home shadows invalid: %+v", rBad)
	}

	rFile := dyna(checkEnv(root, h), "runtime", "check", filepath.Join(h, "runtime", "fake.md"))
	if rFile.code != 0 || strings.Contains(rFile.stdout, "盖住了插件版") {
		t.Fatalf("explicit file should not emit shadowing notice: %+v", rFile)
	}
}

func TestCheckWithoutATemplateInCapabilitiesSaysSo(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, rt.DataDir, rt.CapabilitiesFile), strings.SplitN(checkCapabilities, "## 能力模板", 2)[0])
	file := filepath.Join(t.TempDir(), "x.md")
	writeFile(t, file, fakeGood)
	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code == 0 || !strings.Contains(r.all(), "能力模板") {
		t.Fatalf("%+v", r)
	}
}

// ---- the real plugin ----

func TestTheRealTemplateHasASectionPerCapabilityAndEveryItemSaysWhatGoesInWhatComesBackAndWhatIfNot(t *testing.T) {
	p := rt.Plugin{Root: pluginRoot()}
	caps, err := p.Capabilities()
	if err != nil {
		t.Fatal(err)
	}
	tmpl, err := p.Template()
	if err != nil {
		t.Fatal(err)
	}
	if len(tmpl) != len(caps) {
		t.Errorf("template has %d capabilities, list has %d", len(tmpl), len(caps))
	}
	for _, c := range caps {
		items := tmpl[c]
		if len(items) == 0 {
			t.Errorf("%s: no items in the template", c)
		}
		for _, it := range items {
			for _, part := range []string{"传入：", "拿回：", "做不到时："} {
				if !strings.Contains(it.Line, part) {
					t.Errorf("%s / %s: no 「%s」 in %q", c, it.Name, part, it.Line)
				}
			}
		}
	}
}

func TestACheckWithAHomeEnvironmentThatHasAProblemReportsItAndNamesIt(t *testing.T) {
	h := homeWith(t, map[string]string{"zed.md": zedDoc})
	r := dyna(env("IDEA_LOOP_HOME", h), "runtime", "check")
	if r.code != 1 || !strings.Contains(r.all(), "zed") || !strings.Contains(r.all(), "「会话管理」") {
		t.Fatalf("%+v", r)
	}
}

// ---- the injected capability list carries no template ----

func TestInjectRuntimeLeavesTheTemplateOutAndShowKeepsListAndFallbacks(t *testing.T) {
	r := dyna(env(), "runtime", "inject", "runtime")
	if r.code != 0 {
		t.Fatal(r)
	}
	for _, gone := range []string{"能力模板", "\n### ", "传入："} {
		if strings.Contains(r.stdout, gone) {
			t.Errorf("inject runtime still has %q", gone)
		}
	}
	for _, kept := range []string{"## 能力清单", "## 退路", "例外一", "例外二"} {
		if !strings.Contains(r.stdout, kept) {
			t.Errorf("inject runtime lost %q", kept)
		}
	}
	s := dyna(env(), "runtime", "show")
	if s.code != 0 || strings.Contains(s.stdout, "能力模板") || !strings.Contains(s.stdout, "## 能力清单") || !strings.Contains(s.stdout, "## 退路") {
		t.Fatalf("%+v", s)
	}
}

func TestTheCapabilityTableAndTheFallbacksAreTheOnesThatWereThereBeforeTheTemplate(t *testing.T) {
	// the table and the fallbacks are checked word for word by the plugin's own test (runtime-data-doc.test.mjs);
	// here the part that matters to the commands: the capability list is the closed set of thirteen
	if got := capabilities(t); len(got) != 13 {
		t.Fatalf("%v", got)
	}
}

// ---- subagent casting table coverage ----

const checkCapabilitiesWithSubagent = `这是能力清单。

## 能力清单

| 能力 | 通用流程要它做什么 | 做不到时 |
|---|---|---|
| 子代理 | 按角色起子代理 | 退路 |
| 推送 | 提醒人 | 退路 |

## 退路

走退路。

## 能力模板

### 子代理

- **派一个子代理**：传入：角色；拿回：交回；做不到时：退路。

### 推送

- **推一句话**：传入：一句话；拿回：已推出；做不到时：退路。
`

func fakePluginWithAgents(t *testing.T, agents ...string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, rt.DataDir, rt.CapabilitiesFile), checkCapabilitiesWithSubagent)
	for _, a := range agents {
		writeFile(t, filepath.Join(root, "agents", a+".md"), "---\nname: "+a+"\ndescription: test\n---\n\nbody\n")
	}
	return root
}

func TestCheckRequiresEveryPluginAgentInSubagentCastingTable(t *testing.T) {
	root := fakePluginWithAgents(t, "explorer", "implementer", "verifier")
	missingVerifier := "# env\n\n标记：`ENV_VAR`\n\n## 子代理\n\n### 角色选角表\n\n" +
		"| 角色 | 隔离 worktree | 模型 |\n|---|---|---|\n" +
		"| `explorer` | 否 | flash |\n" +
		"| `implementer` | 是 | inherit |\n\n" +
		"- **派一个子代理**：照上表。\n\n" +
		"## 推送\n\n- **推一句话**：`env push`\n"
	file := filepath.Join(t.TempDir(), "env.md")
	writeFile(t, file, missingVerifier)

	r := dyna(checkEnv(root, ""), "runtime", "check", file)
	if r.code != 1 || !strings.Contains(r.all(), "「子代理」") || !strings.Contains(r.all(), "verifier") {
		t.Fatalf("expected missing verifier error, got: %+v", r)
	}

	withVerifier := strings.Replace(missingVerifier,
		"| `implementer` | 是 | inherit |\n",
		"| `implementer` | 是 | inherit |\n| `verifier` | 否 | inherit |\n", 1)
	writeFile(t, file, withVerifier)
	if r := dyna(checkEnv(root, ""), "runtime", "check", file); r.code != 0 {
		t.Fatalf("expected pass after adding verifier, got: %+v", r)
	}
}

func TestCheckSkipsCastingTableCheckWhenSubagentSectionHasNoTable(t *testing.T) {
	root := fakePluginWithAgents(t, "explorer", "verifier")
	noTable := "# desk\n\n标记：没有\n\n## 子代理\n\n- **派一个子代理**：直接用原生工具。\n\n## 推送\n\n- **推一句话**：`desk push`\n"
	file := filepath.Join(t.TempDir(), "desk.md")
	writeFile(t, file, noTable)
	if r := dyna(checkEnv(root, ""), "runtime", "check", file); r.code != 0 {
		t.Fatalf("description without casting table should pass, got: %+v", r)
	}
}

func TestCheckValidatesCastingTableAfterBaseInheritanceMerge(t *testing.T) {
	root := fakePluginWithAgents(t, "explorer", "verifier")
	baseMissing := "# base\n\n标记：`BASE_VAR`\n\n## 子代理\n\n### 角色选角表\n\n" +
		"| 角色 | 模型 |\n|---|---|\n" +
		"| `explorer` | flash |\n\n" +
		"- **派一个子代理**：照上表。\n\n" +
		"## 推送\n\n- **推一句话**：`base push`\n"
	child := "# child\n\n标记：`BASE_VAR` + `CHILD_VAR`\n基于：base\n\n## 推送\n\n- **推一句话**：`child push`\n"

	h := homeWith(t, map[string]string{"base.md": baseMissing, "child.md": child})
	r := dyna(checkEnv(root, h), "runtime", "check", filepath.Join(h, "runtime", "child.md"))
	if r.code != 1 || !strings.Contains(r.all(), "「子代理」") || !strings.Contains(r.all(), "verifier") {
		t.Fatalf("inherited casting table missing verifier should fail, got: %+v", r)
	}

	baseFull := strings.Replace(baseMissing, "| `explorer` | flash |\n", "| `explorer` / `verifier` | inherit |\n", 1)
	writeFile(t, filepath.Join(h, "runtime", "base.md"), baseFull)
	if r := dyna(checkEnv(root, h), "runtime", "check", filepath.Join(h, "runtime", "child.md")); r.code != 0 {
		t.Fatalf("inherited casting table with verifier should pass, got: %+v", r)
	}
}
