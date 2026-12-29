package pr_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/githubapp"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/pr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/version"
)

// fakeGH is a GitHub that remembers: the description of PR 5, the comments on it, and every call it was asked for.
type fakeGH struct {
	body     string
	comments []string
	calls    [][]string
	stdins   []string
	pr       map[string]string // answers for `gh pr …`, by sub-command
	fail     map[string]string // sub-command or endpoint → stderr of a failure
}

func (f *fakeGH) run(args []string, stdin string, env []string) (string, error) {
	f.calls = append(f.calls, args)
	f.stdins = append(f.stdins, stdin)
	key := args[0]
	if len(args) > 1 {
		key += " " + args[1]
	}
	if msg, ok := f.fail[key]; ok {
		return "", &githubapp.GHError{Stderr: msg}
	}
	method := ""
	for i, a := range args {
		if a == "--method" {
			method = args[i+1]
		}
	}
	switch {
	case args[0] == "api" && args[1] == "repos/o/r/pulls/5" && method == "GET":
		b, _ := json.Marshal(map[string]string{"body": f.body})
		return string(b), nil
	case args[0] == "api" && args[1] == "repos/o/r/pulls/5" && method == "PATCH":
		var v struct{ Body string }
		if err := json.Unmarshal([]byte(stdin), &v); err != nil {
			return "", err
		}
		f.body = v.Body
		return "{}", nil
	case args[0] == "api" && strings.HasPrefix(args[1], "repos/o/r/issues/5/comments") && method == "GET":
		var page []map[string]string
		for _, c := range f.comments {
			page = append(page, map[string]string{"body": c})
		}
		b, _ := json.Marshal([][]map[string]string{page})
		return string(b), nil
	case args[0] == "api" && args[1] == "repos/o/r/issues/5/comments" && method == "POST":
		var v struct{ Body string }
		_ = json.Unmarshal([]byte(stdin), &v)
		f.comments = append(f.comments, v.Body)
		return fmt.Sprintf(`{"html_url":"https://github.com/o/r/pull/5#issuecomment-%d"}`, len(f.comments)), nil
	case args[0] == "pr":
		return f.pr[args[1]], nil
	}
	return "", &githubapp.GHError{Stderr: "fake gh: no route for " + strings.Join(args, " ")}
}

// session runs dyna with the fakes in place and reports what it printed and the exit code.
type session struct {
	t    *testing.T
	gh   *fakeGH
	home string
	git  func(args []string) (string, error)
	in   string
	// plugin is the plugin's directory the view menu is read from; empty means the environment has none.
	plugin string
}

func newSession(t *testing.T) *session {
	return &session{t: t, gh: &fakeGH{pr: map[string]string{}}, home: t.TempDir()}
}

func (s *session) run(args ...string) (stdout, stderr string, code int) {
	var out, errb bytes.Buffer
	code = app.Run(args, app.IO{
		Stdin: strings.NewReader(s.in), Stdout: &out, Stderr: &errb,
		Env: func(k string) string {
			return map[string]string{"HOME": s.home, "IDEA_LOOP_PLUGIN_ROOT": s.plugin}[k]
		},
		PR: pr.Deps{GH: s.gh.run, Git: s.git},
	})
	return out.String(), errb.String(), code
}

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func contains(t *testing.T, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Errorf("no %q in:\n%s", w, s)
		}
	}
}

// ---- pr body ----

func TestBodySetWritesOneSectionAndLeavesWhatTheHumanWrote(t *testing.T) {
	s := newSession(t)
	s.gh.body = "Refs o/r#3\n\n🤖 Generated with Claude Code"
	dir := t.TempDir()
	out, errs, code := s.run("pr", "body", "set", "o/r", "5", "outline", write(t, filepath.Join(dir, "a.md"), "学生重试失败的题不再扣次数"))
	if code != 0 || errs != "" {
		t.Fatal(out, errs, code)
	}
	if want := fmt.Sprintf("section outline written (%d characters)\n", len(utf16.Encode([]rune(s.gh.body)))); out != want {
		t.Fatalf("%q, want %q", out, want)
	}
	if !strings.HasPrefix(s.gh.body, "<!-- idea-loop:section outline -->\n## 概要\n\n学生重试失败的题不再扣次数\n<!-- /idea-loop:section outline -->\n\nRefs o/r#3") || !strings.HasSuffix(s.gh.body, "🤖 Generated with Claude Code\n") {
		t.Fatal(s.gh.body)
	}
	out, _, code = s.run("pr", "body", "get", "o/r", "5", "outline")
	if code != 0 || out != "学生重试失败的题不再扣次数\n" {
		t.Fatal(out, code)
	}
	out, _, code = s.run("pr", "body", "get", "o/r", "5", "problem")
	if code != 0 || out != "\n" {
		t.Fatalf("a section that is not there prints an empty line: %q %d", out, code)
	}
}

func TestBodySetRefusesCodeLevelWordsBeforeItWritesAnythingAndSaysWhich(t *testing.T) {
	s := newSession(t)
	s.gh.body = "before"
	file := write(t, filepath.Join(t.TempDir(), "a.md"), "重试时不再调 `retryAnalysis`，见 src/report/retry.ts:42\n\n```text\n一段\n```")
	_, errs, code := s.run("pr", "body", "set", "o/r", "5", "problem", file)
	if code != 2 {
		t.Fatal(code)
	}
	contains(t, errs, "section problem is read by a person; say it in words", "函数名「retryAnalysis」", "文件:行号「src/report/retry.ts:42」")
	if s.gh.body != "before" {
		t.Fatal("nothing may be written:", s.gh.body)
	}
	for _, c := range s.gh.calls {
		for i, a := range c {
			if a == "--method" && c[i+1] == "PATCH" {
				t.Fatal("a PATCH was sent")
			}
		}
	}
	// the outline is the one section that may name code
	if _, errs, code := s.run("pr", "body", "set", "o/r", "5", "outline", file); code != 0 {
		t.Fatal(errs)
	}
}

func TestBodySetRefusesBareUnverifiedLineAndAllowsCompleteOne(t *testing.T) {
	s := newSession(t)
	s.gh.body = "Refs o/r#664"
	dir := t.TempDir()
	bad := "- **之前**：旧写法漏加载。\n  **之后**：新写法加载正常。\n\n```text\n15/15\n```\n\n没验成：旧写法会不会真漏加载"
	badFile := write(t, filepath.Join(dir, "bad.md"), bad)
	_, errs, code := s.run("pr", "body", "set", "o/r", "5", "evidence", badFile)
	if code != 2 {
		t.Fatalf("bare 没验成 must exit 2, got %d (%q)", code, errs)
	}
	contains(t, errs, "没验成", "试过", "卡点")
	if s.gh.body != "Refs o/r#664" {
		t.Fatal("nothing may be written:", s.gh.body)
	}
	good := "- **之前**：旧写法漏加载。\n  **之后**：新写法加载正常。\n\n```text\n15/15\n```\n\n没验成：旧写法会不会真漏加载；试过：隔离环境跑 5 次、换默认配置再跑 5 次；卡在：缺少真实测试账号"
	goodFile := write(t, filepath.Join(dir, "good.md"), good)
	out, errs, code := s.run("pr", "body", "set", "o/r", "5", "evidence", goodFile)
	if code != 0 || errs != "" {
		t.Fatalf("expected write to succeed, got code=%d out=%q errs=%q", code, out, errs)
	}
	contains(t, out, "section evidence written")
}

const menuSkill = "---\nname: evidence\n---\n\n## 视图菜单\n\n| 要讲清的是什么 | 视图 |\n|---|---|\n| 一段逻辑 | 伪代码 |\n\n## 怎么摆\n\n不是菜单。\n"

func TestBodySetRefusesAProblemWithoutAViewAndPrintsTheEvidenceMenuFromThePlugin(t *testing.T) {
	s := newSession(t)
	s.plugin = t.TempDir()
	write(t, filepath.Join(s.plugin, "skills", "productivity", "evidence", "SKILL.md"), menuSkill)
	s.gh.body = "Refs o/r#3"
	file := write(t, filepath.Join(t.TempDir(), "a.md"), "分拣员看不出哪些 issue 值得做，每周都要人再看一遍。")
	out, errs, code := s.run("pr", "body", "set", "o/r", "5", "problem", file)
	if code != 2 || out != "" {
		t.Fatal(out, errs, code)
	}
	contains(t, errs, "问题节没有视图", "## 视图菜单", "| 一段逻辑 | 伪代码 |")
	if strings.Contains(errs, "不是菜单") {
		t.Fatal("only the menu is printed:", errs)
	}
	if s.gh.body != "Refs o/r#3" {
		t.Fatal("nothing may be written:", s.gh.body)
	}
}

func TestBodySetStillRefusesWhenTheMenuCannotBeReadAndSaysSo(t *testing.T) {
	s := newSession(t) // no plugin directory in the environment
	file := write(t, filepath.Join(t.TempDir(), "a.md"), "没有视图的问题。")
	_, errs, code := s.run("pr", "body", "set", "o/r", "5", "problem", file)
	if code != 2 {
		t.Fatalf("must exit 2, got %d (%q)", code, errs)
	}
	contains(t, errs, "问题节没有视图", "读不到视图菜单", "IDEA_LOOP_PLUGIN_ROOT")
	for _, c := range s.gh.calls {
		for i, a := range c {
			if a == "--method" && c[i+1] == "PATCH" {
				t.Fatal("a PATCH was sent")
			}
		}
	}
}

func TestBodySetOfAnOldSectionNameIsAUsageError(t *testing.T) {
	s := newSession(t)
	_, errs, code := s.run("pr", "body", "set", "o/r", "5", "summary", "f.md")
	if code != 1 || !strings.Contains(errs, "usage: dyna pr body set") {
		t.Fatal(errs, code)
	}
}

func TestBodyUsageErrorsAreExit1WithAUsageLine(t *testing.T) {
	s := newSession(t)
	for _, args := range [][]string{
		{"pr", "body", "get", "o", "5", "problem"},
		{"pr", "body", "get", "o/r", "x", "problem"},
		{"pr", "body", "get", "o/r", "5", "nope"},
		{"pr", "body", "set", "o/r", "5", "problem"},
		{"pr", "body", "set", "o/r", "5", "nope", "f.md"},
	} {
		_, errs, code := s.run(args...)
		if code != 1 || !strings.Contains(errs, "usage: dyna pr body") {
			t.Errorf("%v: %q %d", args, errs, code)
		}
	}
	_, errs, code := s.run("pr", "body", "set", "o/r", "5", "problem", "/nonexistent/a.md")
	if code != 1 || !strings.Contains(errs, "读不到内容文件") {
		t.Fatal(errs, code)
	}
	if len(s.gh.calls) != 0 {
		t.Fatalf("a bad call must not reach GitHub: %v", s.gh.calls)
	}
}

func TestAGhFailureIsPrintedAsGhSaidIt(t *testing.T) {
	s := newSession(t)
	s.gh.fail = map[string]string{"api repos/o/r/pulls/5": "gh: Not Found (HTTP 404)"}
	_, errs, code := s.run("pr", "body", "get", "o/r", "5", "problem")
	if code != 1 || strings.TrimSpace(errs) != "gh: Not Found (HTTP 404)" {
		t.Fatalf("%q %d", errs, code)
	}
	file := write(t, filepath.Join(t.TempDir(), "ok.md"), "正常内容")
	_, errs, code = s.run("pr", "body", "set", "o/r", "5", "outline", file)
	if code != 1 || strings.TrimSpace(errs) != "gh: Not Found (HTTP 404)" {
		t.Fatalf("body set API failure must exit 1: %q %d", errs, code)
	}
}

// ---- pr loop ----

func TestLoopNextAndCheckReadTheFile(t *testing.T) {
	s := newSession(t)
	file := write(t, filepath.Join(t.TempDir(), "5.md"), "# PR #5 的 review loop\n\n<!-- idea-loop-entry {\"kind\":\"review\",\"round\":1} -->\n## Review 第 1 轮\n\n### 要你决定\n问题\n")
	_, errs, code := s.run("pr", "loop", "next", file, "review")
	if code == 0 || !strings.Contains(errs, "第 2 轮") {
		t.Fatalf("expected verify gate refusal for round 2, got code=%d errs=%q", code, errs)
	}
	out, _, _ := s.run("pr", "loop", "next", file, "review", "impl")
	if out != "1\n" {
		t.Fatal(out)
	}
	out, _, _ = s.run("pr", "loop", "next", filepath.Join(t.TempDir(), "none.md"), "replay")
	if out != "1\n" {
		t.Fatal("a file that is not there is an empty loop:", out)
	}
	out, _, code = s.run("pr", "loop", "check", file)
	want := "{\n  \"entries\": [\n    {\n      \"kind\": \"review\",\n      \"round\": 1,\n      \"source\": \"review\",\n      \"tier\": \"heavy\",\n      \"rulings\": 0,\n      \"settled\": false\n    }\n  ],\n  \"unsettled\": [\n    {\n      \"kind\": \"review\",\n      \"round\": 1\n    }\n  ]\n}\n"
	if code != 0 || out != want {
		t.Fatalf("%q", out)
	}
	_, errs, code = s.run("pr", "loop", "next", file, "bogus")
	if code != 1 || !strings.Contains(errs, "usage: dyna pr loop next") {
		t.Fatal(errs, code)
	}
	bad := write(t, filepath.Join(t.TempDir(), "bad.md"), `<!-- idea-loop-entry {"kind":"note","round":1} -->`)
	_, errs, code = s.run("pr", "loop", "check", bad)
	if code != 1 || !strings.Contains(errs, "bad entry marker") {
		t.Fatal(errs, code)
	}
}

func TestLoopCheckShowsEachReviewRoundsTierAndNextAndCheckRefuseAnUnknownTier(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	text := "# PR #9 的 review loop\n\n" +
		"<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":1,\"head\":\"a1\"} -->\n## 全局验证 第 1 轮\n全部成立\n\n" +
		"<!-- idea-loop-entry {\"kind\":\"review\",\"round\":1,\"tier\":\"light\"} -->\n## Review 第 1 轮\n\n### 做了什么\n- 修了\n\n" +
		"<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":2,\"head\":\"b2\"} -->\n## 全局验证 第 2 轮\n全部成立\n\n" +
		"<!-- idea-loop-entry {\"kind\":\"review\",\"round\":2,\"tier\":\"heavy\"} -->\n## Review 第 2 轮\n\n### 做了什么\n- 修了\n\n" +
		"<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":3,\"head\":\"c3\"} -->\n## 全局验证 第 3 轮\n全部成立\n\n" +
		"<!-- idea-loop-entry {\"kind\":\"review\",\"round\":3} -->\n## Review 第 3 轮\n\n### 做了什么\n- 修了\n\n" +
		"<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":4,\"head\":\"d4\"} -->\n## 全局验证 第 4 轮\n全部成立\n"
	file := write(t, filepath.Join(dir, "9.md"), text)
	out, errs, code := s.run("pr", "loop", "next", file, "review")
	if code != 0 || out != "4\n" {
		t.Fatalf("code=%d out=%q errs=%q", code, out, errs)
	}
	out, _, code = s.run("pr", "loop", "check", file)
	if code != 0 {
		t.Fatal(out)
	}
	var got struct {
		Entries []struct {
			Kind string `json:"kind"`
			Tier string `json:"tier"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	var tiers []string
	for _, e := range got.Entries {
		if e.Kind == "review" {
			tiers = append(tiers, e.Tier)
		} else if e.Tier != "" {
			t.Errorf("a %s entry shows a tier: %q", e.Kind, e.Tier)
		}
	}
	if strings.Join(tiers, ",") != "light,heavy,heavy" {
		t.Fatalf("tiers %v in %s", tiers, out)
	}
	bad := write(t, filepath.Join(dir, "bad.md"), "<!-- idea-loop-entry {\"kind\":\"review\",\"round\":1,\"tier\":\"fast\"} -->\n")
	for _, sub := range [][]string{{"check", bad}, {"next", bad, "review"}} {
		_, errs, code = s.run(append([]string{"pr", "loop"}, sub...)...)
		if code != 1 || !strings.Contains(errs, "bad entry marker") {
			t.Fatalf("%v: code=%d errs=%q", sub, code, errs)
		}
	}
}

func TestLoopNextReviewRequiresVerifyForThatRoundAndCheckSeesVerifySettled(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	implOnly := "# PR #7 的 review loop\n\n<!-- idea-loop-entry {\"kind\":\"review\",\"round\":1,\"from\":\"impl\"} -->\n## 第 1 次 · 来自实现\n\n### 做了什么\n- 落地工单\n"
	file := write(t, filepath.Join(dir, "7.md"), implOnly)

	_, errs, code := s.run("pr", "loop", "next", file, "review")
	if code == 0 || !strings.Contains(errs, "第 1 轮") || !strings.Contains(errs, "全局验证") {
		t.Fatalf("want round 1 verify gate error, got code=%d errs=%q", code, errs)
	}
	out, _, code := s.run("pr", "loop", "next", file, "verify")
	if code != 0 || out != "1\n" {
		t.Fatalf("verify next want 1, got code=%d out=%q", code, out)
	}
	out, _, code = s.run("pr", "loop", "next", file, "review", "impl")
	if code != 0 || out != "2\n" {
		t.Fatalf("review impl want 2, got code=%d out=%q", code, out)
	}

	withV1Fail := implOnly + "\n<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":1,\"head\":\"deadbeef\"} -->\n## 全局验证 第 1 轮\n1 条不成立\n"
	write(t, file, withV1Fail)
	out, _, code = s.run("pr", "loop", "next", file, "verify")
	if code != 0 || out != "1\n" {
		t.Fatalf("verify retry before review 1 want 1, got code=%d out=%q", code, out)
	}

	withV1Retry := withV1Fail + "\n<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":1,\"head\":\"feedface\"} -->\n## 全局验证 第 1 轮\n复验全部成立\n"
	write(t, file, withV1Retry)
	out, errs, code = s.run("pr", "loop", "next", file, "review")
	if code != 0 || out != "1\n" {
		t.Fatalf("want review round 1 allowed, got code=%d out=%q errs=%q", code, out, errs)
	}
	out, _, code = s.run("pr", "loop", "check", file)
	if code != 0 {
		t.Fatalf("check failed: %d", code)
	}
	contains(t, out, `"kind": "verify"`, `"head": "deadbeef"`, `"head": "feedface"`, `"settled": true`, `"unsettled": []`)

	withR1 := withV1Retry + "\n<!-- idea-loop-entry {\"kind\":\"review\",\"round\":1} -->\n## Review 第 1 轮\n\n### 做了什么\n- 修了 C1\n"
	write(t, file, withR1)
	_, errs, code = s.run("pr", "loop", "next", file, "review")
	if code == 0 || !strings.Contains(errs, "第 2 轮") || !strings.Contains(errs, "全局验证") {
		t.Fatalf("want round 2 verify gate error, got code=%d errs=%q", code, errs)
	}
	out, _, code = s.run("pr", "loop", "next", file, "verify")
	if code != 0 || out != "2\n" {
		t.Fatalf("verify next after review 1 want 2, got code=%d out=%q", code, out)
	}

	withV2 := withR1 + "\n<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":2,\"head\":\"cafebabe\"} -->\n## 全局验证 第 2 轮\n复验通过\n"
	write(t, file, withV2)
	out, errs, code = s.run("pr", "loop", "next", file, "review")
	if code != 0 || out != "2\n" {
		t.Fatalf("want review round 2 allowed, got code=%d out=%q errs=%q", code, out, errs)
	}
}

func TestLoopArchivePostsVerifyEntryWithRoundLabel(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	file := write(t, filepath.Join(dir, "5.md"), "# PR #5 的 review loop\n\n<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":1,\"head\":\"abc1234\"} -->\n## 全局验证 第 1 轮\n结论：不成立\n\n<!-- idea-loop-entry {\"kind\":\"verify\",\"round\":1,\"head\":\"def5678\"} -->\n## 全局验证 第 1 轮\n结论：成立\n")
	out, errs, code := s.run("pr", "loop", "archive", file, "o/r", "5")
	if code != 0 {
		t.Fatalf("archive failed: code=%d errs=%q", code, errs)
	}
	contains(t, out, `"kind": "verify"`, `"round": 1`)
	if len(s.gh.comments) != 1 {
		t.Fatalf("want 1 merged comment, got %d", len(s.gh.comments))
	}
	contains(t, s.gh.comments[0],
		`<!-- idea-loop-archive {"entries":[{"kind":"verify","round":1,"head":"abc1234"},{"kind":"verify","round":1,"head":"def5678"}]} -->`,
		"结论：成立",
		"<summary>展开更早记录（1 条：验证 1）</summary>",
		"<summary>全局验证第 1 轮（head abc1234）</summary>",
		"结论：不成立",
	)

	out, errs, code = s.run("pr", "loop", "archive", file, "o/r", "5")
	if code != 0 || errs != "" || len(s.gh.comments) != 1 || !strings.Contains(out, `"posted": []`) {
		t.Fatalf("re-archive should be idempotent, got code=%d out=%q errs=%q comments=%d", code, out, errs, len(s.gh.comments))
	}
}

func TestLoopArchivePostsEachEntryOnceAsTheGhLoginWithAFigureUploadedFirst(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "evidence", "r1-s1-flow.png"), "PNG")
	file := write(t, filepath.Join(dir, "5.md"), "# PR #5 的 review loop\n\n<!-- idea-loop-entry {\"kind\":\"review\",\"round\":1} -->\n## Review 第 1 轮\n\n![流程](evidence/r1-s1-flow.png)\n\n### 做了什么\n- 继续\n")
	// the evidence branch does not exist yet; every write of it answers with a sha
	s.gh.fail = map[string]string{"api repos/o/r/git/ref/heads/idea-loop-evidence-pr-5": "Not Found"}
	run := s.gh
	wrapped := func(args []string, stdin string, env []string) (string, error) {
		if args[0] == "api" && strings.HasPrefix(args[1], "repos/o/r/git/") && args[1] != "repos/o/r/git/ref/heads/idea-loop-evidence-pr-5" {
			run.calls = append(run.calls, args)
			return `{"sha":"abc"}`, nil
		}
		return run.run(args, stdin, env)
	}
	var out, errb bytes.Buffer
	code := app.Run([]string{"pr", "loop", "archive", file, "o/r", "5"}, app.IO{
		Stdout: &out, Stderr: &errb, Env: func(k string) string { return map[string]string{"HOME": s.home}[k] },
		PR: pr.Deps{GH: wrapped},
	})
	if code != 0 {
		t.Fatal(errb.String())
	}
	var got struct {
		Posted []struct {
			Kind  string
			Round int
			URL   string
		}
		Identity string
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err, out.String())
	}
	if got.Identity != "gh-login" || len(got.Posted) != 1 || got.Posted[0].Kind != "review" || got.Posted[0].Round != 1 || !strings.HasPrefix(got.Posted[0].URL, "https://github.com/o/r/pull/5#issuecomment-") {
		t.Fatalf("%+v", got)
	}
	if len(s.gh.comments) != 1 {
		t.Fatal(s.gh.comments)
	}
	c := s.gh.comments[0]
	contains(t, c, `<!-- idea-loop-archive {"entries":[{"kind":"review","round":1}]} -->`,
		"![流程](https://github.com/o/r/blob/idea-loop-evidence-pr-5/r1-s1-flow.png?raw=true)")
	if strings.Contains(c, "<details>") {
		t.Fatal("single entry must not render an outer collapse:", c)
	}
	if strings.Contains(c, "由 Claude 代发") {
		t.Fatal("the gh login posts with no signature line:", c)
	}
	// the second run finds the marker on the PR and posts nothing
	out.Reset()
	code = app.Run([]string{"pr", "loop", "archive", file, "o/r", "5"}, app.IO{
		Stdout: &out, Stderr: &errb, Env: func(k string) string { return map[string]string{"HOME": s.home}[k] },
		PR: pr.Deps{GH: wrapped},
	})
	if code != 0 || len(s.gh.comments) != 1 || !strings.Contains(out.String(), `"posted": []`) {
		t.Fatal(code, out.String(), s.gh.comments)
	}
	_, errs, code := s.run("pr", "loop", "archive", filepath.Join(dir, "none.md"), "o/r", "5")
	if code != 1 || !strings.Contains(errs, "no review-loop file at") {
		t.Fatal(errs, code)
	}
}

func TestLoopArchiveMergesMultiRoundWithFiguresAndLegacyMarkerCompat(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "evidence", "r1-folded.png"), "PNG1")
	write(t, filepath.Join(dir, "evidence", "r2-expanded.png"), "PNG2")
	s.gh.comments = append(s.gh.comments, pr.ArchiveMarker("pause", 1, "")+"\n> 记录：第 1 次停下")

	file := write(t, filepath.Join(dir, "5.md"), `# PR #5 的 review loop

<!-- idea-loop-entry {"kind":"pause","round":1} -->
## 第 1 次停下
旧条目，已按旧标记归档。

<!-- idea-loop-entry {"kind":"review","round":1,"from":"impl"} -->
## 来自实现 · 第 1 次
![折叠图](evidence/r1-folded.png)

### 你的批示（2026-12-20 10:00）
> 选 A

### 做了什么
- 按 A 落地

<!-- idea-loop-entry {"kind":"verify","round":1,"head":"abc1234"} -->
## 全局验证 第 1 轮
通过

<!-- idea-loop-entry {"kind":"review","round":1} -->
## Review 第 1 轮
![复用图](evidence/r1-folded.png)
![展开图](evidence/r2-expanded.png)

### 做了什么
- 没有要修的
`)
	s.gh.fail = map[string]string{"api repos/o/r/git/ref/heads/idea-loop-evidence-pr-5": "Not Found"}
	run := s.gh
	blobCreates := 0
	wrapped := func(args []string, stdin string, env []string) (string, error) {
		if args[0] == "api" && strings.HasPrefix(args[1], "repos/o/r/git/") && args[1] != "repos/o/r/git/ref/heads/idea-loop-evidence-pr-5" {
			if args[1] == "repos/o/r/git/blobs" {
				blobCreates++
			}
			run.calls = append(run.calls, args)
			return `{"sha":"abc"}`, nil
		}
		return run.run(args, stdin, env)
	}
	var out, errb bytes.Buffer
	code := app.Run([]string{"pr", "loop", "archive", file, "o/r", "5"}, app.IO{
		Stdout: &out, Stderr: &errb, Env: func(k string) string { return map[string]string{"HOME": s.home}[k] },
		PR: pr.Deps{GH: wrapped},
	})
	if code != 0 {
		t.Fatalf("archive failed: code=%d errs=%q", code, errb.String())
	}
	if len(s.gh.comments) != 2 {
		t.Fatalf("want 2 total comments (1 legacy + 1 merged), got %d", len(s.gh.comments))
	}
	if blobCreates != 2 {
		t.Fatalf("want 2 deduplicated figure blobs uploaded, got %d", blobCreates)
	}
	merged := s.gh.comments[1]
	contains(t, merged,
		"![折叠图](https://github.com/o/r/blob/idea-loop-evidence-pr-5/r1-folded.png?raw=true)",
		"![复用图](https://github.com/o/r/blob/idea-loop-evidence-pr-5/r1-folded.png?raw=true)",
		"![展开图](https://github.com/o/r/blob/idea-loop-evidence-pr-5/r2-expanded.png?raw=true)",
		"<summary>展开更早记录（2 条：实现 1 · 验证 1）</summary>",
		"<summary>实现阶段第 1 次汇报（含批示）</summary>",
		"<summary>全局验证第 1 轮（head abc1234）</summary>",
	)
	if strings.Contains(merged, "旧条目，已按旧标记归档") {
		t.Fatalf("legacy archived entry must be skipped:\n%s", merged)
	}
	out.Reset()
	code = app.Run([]string{"pr", "loop", "archive", file, "o/r", "5"}, app.IO{
		Stdout: &out, Stderr: &errb, Env: func(k string) string { return map[string]string{"HOME": s.home}[k] },
		PR: pr.Deps{GH: wrapped},
	})
	if code != 0 || len(s.gh.comments) != 2 || !strings.Contains(out.String(), `"posted": []`) {
		t.Fatalf("re-run should post nothing, code=%d out=%q comments=%d", code, out.String(), len(s.gh.comments))
	}
}

func TestLoopArchiveSplitsOverLimitAndResumesAfterMidChunkFailure(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	file := write(t, filepath.Join(dir, "5.md"), fmt.Sprintf(`# PR #5 的 review loop

<!-- idea-loop-entry {"kind":"verify","round":1,"head":"aaa1111"} -->
## 全局验证 第 1 轮
%s

<!-- idea-loop-entry {"kind":"verify","round":2,"head":"bbb2222"} -->
## 全局验证 第 2 轮
%s

<!-- idea-loop-entry {"kind":"review","round":1} -->
## Review 第 1 轮
最终结论
%s
`, strings.Repeat("a", 28000), strings.Repeat("b", 28000), strings.Repeat("c", 28000)))

	posts := 0
	failSecond := true
	run := s.gh
	wrapped := func(args []string, stdin string, env []string) (string, error) {
		if args[0] == "api" && args[1] == "repos/o/r/issues/5/comments" {
			posts++
			if failSecond && posts == 2 {
				return "", fmt.Errorf("simulated network failure on chunk 2")
			}
		}
		return run.run(args, stdin, env)
	}
	var out, errb bytes.Buffer
	code := app.Run([]string{"pr", "loop", "archive", file, "o/r", "5"}, app.IO{
		Stdout: &out, Stderr: &errb, Env: func(k string) string { return map[string]string{"HOME": s.home}[k] },
		PR: pr.Deps{GH: wrapped},
	})
	if code == 0 {
		t.Fatal("expected failure on chunk 2")
	}
	if len(s.gh.comments) != 1 {
		t.Fatalf("expected 1 prefix chunk posted before failure, got %d", len(s.gh.comments))
	}

	failSecond = false
	out.Reset()
	errb.Reset()
	code = app.Run([]string{"pr", "loop", "archive", file, "o/r", "5"}, app.IO{
		Stdout: &out, Stderr: &errb, Env: func(k string) string { return map[string]string{"HOME": s.home}[k] },
		PR: pr.Deps{GH: wrapped},
	})
	if code != 0 {
		t.Fatalf("resume failed: code=%d errs=%q", code, errb.String())
	}
	if len(s.gh.comments) < 2 {
		t.Fatalf("expected remaining chunks posted, total comments=%d", len(s.gh.comments))
	}
	last := s.gh.comments[len(s.gh.comments)-1]
	if !strings.Contains(last, "最终结论") {
		t.Fatalf("expanded final review must land in the last comment")
	}

	count := len(s.gh.comments)
	out.Reset()
	code = app.Run([]string{"pr", "loop", "archive", file, "o/r", "5"}, app.IO{
		Stdout: &out, Stderr: &errb, Env: func(k string) string { return map[string]string{"HOME": s.home}[k] },
		PR: pr.Deps{GH: wrapped},
	})
	if code != 0 || len(s.gh.comments) != count || !strings.Contains(out.String(), `"posted": []`) {
		t.Fatalf("re-run after resume should be idempotent, code=%d out=%q", code, out.String())
	}
}

// ---- pr evidence ----

func TestEvidencePublishWithABadFileExits2AndListsEveryProblem(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	flow := write(t, filepath.Join(dir, "flow.png"), "x")
	zip := write(t, filepath.Join(dir, "t01-trace.zip"), "x")
	_, errs, code := s.run("pr", "evidence", "publish", "o/r", "5", flow, zip)
	if code != 2 {
		t.Fatal(code, errs)
	}
	contains(t, errs, "flow.png：要以归属开头", "t01-trace.zip：只收图片")
	if len(s.gh.calls) != 0 {
		t.Fatalf("nothing may be sent: %v", s.gh.calls)
	}
	_, errs, code = s.run("pr", "evidence", "publish", "o/r", "5")
	if code != 2 || !strings.Contains(errs, "没有要上传的文件") {
		t.Fatal(errs, code)
	}
	_, errs, code = s.run("pr", "evidence", "frobnicate", "o/r", "5")
	if code != 1 || !strings.Contains(errs, "不认识的命令") {
		t.Fatal(errs, code)
	}
}

// ---- pr candidates submit ----

func gitDiff(diff string) func([]string) (string, error) {
	return func(args []string) (string, error) {
		if len(args) >= 3 && args[0] == "diff" && args[len(args)-1] == "main...HEAD" {
			return diff, nil
		}
		return "", fmt.Errorf("fake git: %v", args)
	}
}

const handlerDiff = "--- a/src/api/handler.ts\n+++ b/src/api/handler.ts\n@@ -1,0 +2,3 @@\n+import { db } from '../db/client';\n+export async function handler(req) {\n"

func goodStandards(dir string) string {
	return `{"standards":[{"id":"C1","title":"接口直接查数据库","rule":{"file":"` + filepath.Join(dir, "layering.md") + `","text":"路由层不直接访问数据库"},"code":{"path":"src/api/handler.ts","snippet":"import { db } from '../db/client';"},"now":"分层规则写明路由层不直接访问数据库；分析接口直接查了数据库。","impact":"以后换存储时这一处会被漏掉。","example":"` + "```text\\n分析接口 → 直接查数据库\\n```" + `","decide":{"options":[{"do":"修：把查询挪进业务层","cost":"多一个函数","rollback":"能，纯代码改动"},{"do":"开 issue：这次不动","cost":"规则在这一处继续不成立","rollback":"能，随时可以改"}],"recommend":"修，改动很小。"}}]}`
}

func TestCandidatesSubmitAdmitsAGroundedCandidateAndExits0(t *testing.T) {
	s := newSession(t)
	s.git = gitDiff(handlerDiff)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "layering.md"), "路由层不直接访问数据库，\n统一经过 service 层。")
	file := write(t, filepath.Join(dir, "cands.json"), goodStandards(dir))
	out, errs, code := s.run("pr", "candidates", "submit", file, "main", filepath.Join(dir, "evidence"), "1")
	if code != 0 || errs != "" {
		t.Fatal(out, errs, code)
	}
	var res struct{ Standards, Spec, Discarded, Rewrite []json.RawMessage }
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res.Standards) != 1 || len(res.Discarded) != 0 || len(res.Rewrite) != 0 {
		t.Fatal(err, out)
	}
}

func TestCandidatesSubmitAdmitsInlineSubstringForExistingAndAddedStandardsCandidates(t *testing.T) {
	s := newSession(t)
	s.git = gitDiff(handlerDiff)
	dir := t.TempDir()
	ruleFile := write(t, filepath.Join(dir, "layering.md"), "路由层不直接访问数据库，\n统一经过 service 层。")
	stockFile := write(t, filepath.Join(dir, "README.md"), "# demo\n\nA personal collection of tool plugins, organized as a marketplace.\n")
	cands := fmt.Sprintf(`{"standards":[
		{"id":"C1","title":"仓库简介描述已过期","disposition":"照规则","action":"修","existing":true,"pollutes":"这次改了插件说明，这句存量描述随之过期。","rule":{"file":%q,"text":"路由层不直接访问数据库"},"code":{"path":%q,"snippet":"personal collection of tool plugins"},"now":"文档描述已过期。","impact":"读者会看到过期说明。"},
		{"id":"C2","title":"仓库简介整行描述已过期","disposition":"照规则","action":"修","existing":true,"pollutes":"这次改了插件说明，这句存量描述随之过期。","rule":{"file":%q,"text":"路由层不直接访问数据库"},"code":{"path":%q,"snippet":"A personal collection of tool plugins, organized as a marketplace."},"now":"文档描述已过期。","impact":"读者会看到过期说明。"},
		{"id":"C3","title":"新增行直接引入数据库客户端","disposition":"照规则","action":"修","rule":{"file":%q,"text":"路由层不直接访问数据库"},"code":{"path":"src/api/handler.ts","snippet":"from '../db/client'"},"now":"接口直接引入了数据库客户端。","impact":"分层规则被破坏。"}
	]}`, ruleFile, stockFile, ruleFile, stockFile, ruleFile)
	file := write(t, filepath.Join(dir, "cands.json"), cands)
	out, errs, code := s.run("pr", "candidates", "submit", file, "main", filepath.Join(dir, "evidence"), "1")
	if code != 0 || errs != "" {
		t.Fatal(out, errs, code)
	}
	var res struct{ Standards, Spec, Discarded, Rewrite []json.RawMessage }
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res.Standards) != 3 || len(res.Discarded) != 0 || len(res.Rewrite) != 0 {
		t.Fatal(err, out)
	}
}

func TestCandidatesSubmitTakesTheSpecForAGoalBasisAndDiscardsOneThatQuotesAnotherFile(t *testing.T) {
	s := newSession(t)
	s.git = gitDiff(handlerDiff)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "layering.md"), "路由层不直接访问数据库，\n统一经过 service 层。")
	spec := write(t, filepath.Join(dir, "spec.md"), "目标：路由层不直接访问数据库。")
	other := write(t, filepath.Join(dir, "other.md"), "目标：路由层不直接访问数据库。")
	withBasis := func(file string) string {
		return `{"standards":[{"id":"C1","title":"接口直接查数据库","rule":{"file":"` + filepath.Join(dir, "layering.md") + `","text":"路由层不直接访问数据库"},"code":{"path":"src/api/handler.ts","snippet":"import { db } from '../db/client';"},"now":"分层规则写明路由层不直接访问数据库；分析接口直接查了数据库。","impact":"以后换存储时这一处会被漏掉。","disposition":"照规则","action":"修","basis":{"kind":"目标","file":"` + file + `","text":"路由层不直接访问数据库","summary":"这次要的是路由层不碰数据库；这个做法达成了它。"}}]}`
	}
	run := func(file string, extra ...string) (counts struct{ Standards, Discarded []json.RawMessage }, out string) {
		cands := write(t, filepath.Join(dir, "cands.json"), withBasis(file))
		out, errs, code := s.run(append([]string{"pr", "candidates", "submit", cands, "main", filepath.Join(dir, "evidence"), "1"}, extra...)...)
		if code != 0 {
			t.Fatal(out, errs, code)
		}
		if err := json.Unmarshal([]byte(out), &counts); err != nil {
			t.Fatal(err, out)
		}
		return counts, out
	}
	if c, out := run(spec, "--spec", spec); len(c.Standards) != 1 || len(c.Discarded) != 0 {
		t.Fatal(out)
	}
	if c, out := run(other, "--spec", spec); len(c.Standards) != 0 || len(c.Discarded) != 1 || !strings.Contains(out, "不是这次的 spec") {
		t.Fatal(out)
	}
	if c, out := run(spec); len(c.Standards) != 0 || len(c.Discarded) != 1 {
		t.Fatalf("without --spec the goal cannot be checked: %s", out)
	}
}

func TestCandidatesSubmitRefusesABadlyWordedCandidateAndSaysWhichOneAndWhatIsWrong(t *testing.T) {
	s := newSession(t)
	s.git = gitDiff(handlerDiff)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "layering.md"), "路由层不直接访问数据库，\n统一经过 service 层。")
	bad := strings.Replace(goodStandards(dir), `"now":"分层规则写明路由层不直接访问数据库；分析接口直接查了数据库。"`, `"now":"`+"`handler`"+` 里 import 了 db"`, 1)
	bad = strings.Replace(bad, `"recommend":"修，改动很小。"`, `"recommend":""`, 1)
	file := write(t, filepath.Join(dir, "cands.json"), bad)
	out, errs, code := s.run("pr", "candidates", "submit", file, "main", filepath.Join(dir, "evidence"), "1")
	if code != 2 {
		t.Fatal(code, errs)
	}
	contains(t, errs, "C1：「现状」里有代码层面的指称：反引号「`handler`」", "C1：「要你决定」没给建议")
	var res struct {
		Rewrite []struct {
			ID       string
			Problems []string
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res.Rewrite) != 1 || res.Rewrite[0].ID != "C1" {
		t.Fatal(err, out)
	}
}

func TestCandidatesSubmitRefusesAQuestionWithNoViewOneOptionOrNoRecommendationAndPrintsTheMenuForTheFirst(t *testing.T) {
	good := func(dir string) string { return goodStandards(dir) }
	noView := func(c string) string {
		return strings.Replace(c, `"example":"`+"```text\\n分析接口 → 直接查数据库\\n```"+`",`, "", 1)
	}
	oneOption := func(c string) string {
		return strings.Replace(c, `,{"do":"开 issue：这次不动","cost":"规则在这一处继续不成立","rollback":"能，随时可以改"}`, "", 1)
	}
	noRecommend := func(c string) string { return strings.Replace(c, `,"recommend":"修，改动很小。"`, "", 1) }
	for name, c := range map[string]struct {
		edit func(string) string
		want string
		menu bool
	}{
		"no view":      {noView, "问题里没有视图", true},
		"one option":   {oneOption, "至少要列两个选项", false},
		"no recommend": {noRecommend, "没给建议", false},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSession(t)
			s.git = gitDiff(handlerDiff)
			s.plugin = t.TempDir()
			write(t, filepath.Join(s.plugin, "skills", "productivity", "evidence", "SKILL.md"), menuSkill)
			dir := t.TempDir()
			write(t, filepath.Join(dir, "layering.md"), "路由层不直接访问数据库，\n统一经过 service 层。")
			base := good(dir)
			edited := c.edit(base)
			if edited == base {
				t.Fatal("the fixture was not changed")
			}
			file := write(t, filepath.Join(dir, "cands.json"), edited)
			_, errs, code := s.run("pr", "candidates", "submit", file, "main", filepath.Join(dir, "evidence"), "1")
			if code != 2 {
				t.Fatal(code, errs)
			}
			contains(t, errs, "C1：", c.want)
			if got := strings.Contains(errs, "| 一段逻辑 | 伪代码 |"); got != c.menu {
				t.Fatalf("the menu is printed only for a missing view (printed: %v):\n%s", got, errs)
			}
		})
	}
	// a figure is a view too
	s := newSession(t)
	s.git = gitDiff(handlerDiff)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "layering.md"), "路由层不直接访问数据库，\n统一经过 service 层。")
	write(t, filepath.Join(dir, "evidence", "r1-flow.png"), "x")
	withFigure := strings.Replace(good(dir), `"example":"`+"```text\\n分析接口 → 直接查数据库\\n```"+`",`, `"figure":"r1-flow.png",`, 1)
	file := write(t, filepath.Join(dir, "cands.json"), withFigure)
	if _, errs, code := s.run("pr", "candidates", "submit", file, "main", filepath.Join(dir, "evidence"), "1"); code != 0 {
		t.Fatal(code, errs)
	}
}

func TestCandidatesSubmitUsageAndInputErrorsExit1(t *testing.T) {
	s := newSession(t)
	s.git = gitDiff(handlerDiff)
	dir := t.TempDir()
	for _, args := range [][]string{
		{"pr", "candidates", "submit", "c.json", "main", dir},
		{"pr", "candidates", "submit", "c.json", "main", dir, "x"},
	} {
		_, errs, code := s.run(args...)
		if code != 1 || !strings.Contains(errs, "usage: dyna pr candidates submit") {
			t.Errorf("%v: %q %d", args, errs, code)
		}
	}
	_, errs, code := s.run("pr", "candidates", "submit", filepath.Join(dir, "none.json"), "main", dir, "1")
	if code != 1 || !strings.Contains(errs, "读不到候选文件") {
		t.Fatal(errs, code)
	}
	_, errs, code = s.run("pr", "candidates", "submit", write(t, filepath.Join(dir, "bad.json"), "not json"), "main", dir, "1")
	if code != 1 || !strings.Contains(errs, "读不懂") {
		t.Fatal(errs, code)
	}
	s.git = func([]string) (string, error) { return "", fmt.Errorf("fatal: bad revision 'nope...HEAD'") }
	_, errs, code = s.run("pr", "candidates", "submit", write(t, filepath.Join(dir, "ok.json"), "{}"), "nope", dir, "1")
	if code != 1 || !strings.Contains(errs, "bad revision") {
		t.Fatal(errs, code)
	}
}

// ---- pr diagnostics filter ----

func TestDiagnosticsFilterKeepsOnlyWhatSitsOnChangedLines(t *testing.T) {
	s := newSession(t)
	s.git = func(args []string) (string, error) {
		if !reflect.DeepEqual(args, []string{"diff", "-U0", "--no-color", "main...HEAD"}) {
			return "", fmt.Errorf("fake git: %v", args)
		}
		return "--- a/api/routes.py\n+++ b/api/routes.py\n@@ -0,0 +1,2 @@\n+import os\n+def handler(): pass\n", nil
	}
	s.in = "api/routes.py:1:1: F401 imported but unused\napi/routes.py:9:1: old debt\nFound 2 errors.\n"
	out, errs, code := s.run("pr", "diagnostics", "filter", "main")
	want := "{\n  \"onChanged\": [\n    \"api/routes.py:1:1: F401 imported but unused\"\n  ],\n  \"elsewhere\": 1,\n  \"unlocated\": 1\n}\n"
	if code != 0 || out != want {
		t.Fatalf("%q %q %d", out, errs, code)
	}
	_, errs, code = s.run("pr", "diagnostics", "filter")
	if code != 1 || !strings.Contains(errs, "usage:") {
		t.Fatal(errs, code)
	}
}

// ---- pr open / ready / view / merge ----

func TestOpenReadyViewAndMergeCallGhWithTheRepositoryNamedAndPrintWhatTheCallerNeeds(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	bodyFile := write(t, filepath.Join(dir, "body.md"), "Refs o/r#3")
	s.gh.pr["create"] = "https://github.com/o/r/pull/5\n"
	s.gh.pr["view"] = `{"number":5,"isDraft":false}` + "\n"
	last := func() string { return strings.Join(s.gh.calls[len(s.gh.calls)-1], " ") }

	out, errs, code := s.run("pr", "open", "o/r", "--base", "main", "--title", "重试不再多扣次数", "--body-file", bodyFile)
	if code != 0 || out != "https://github.com/o/r/pull/5\n" {
		t.Fatal(out, errs, code)
	}
	if last() != "pr create --repo o/r --base main --title 重试不再多扣次数 --body-file "+bodyFile+" --draft" {
		t.Fatal(last())
	}
	s.run("pr", "open", "o/r", "--base", "main", "--title", "t", "--body-file", bodyFile, "--head", "issue/3-x", "--ready")
	if last() != "pr create --repo o/r --base main --title t --body-file "+bodyFile+" --head issue/3-x" {
		t.Fatal(last())
	}
	_, errs, code = s.run("pr", "open", "o/r", "--base", "main")
	if code != 1 || !strings.Contains(errs, "usage: dyna pr open") {
		t.Fatal(errs, code)
	}
	_, errs, code = s.run("pr", "open", "o/r", "--base", "main", "--title", "t", "--body-file", filepath.Join(dir, "none.md"))
	if code != 1 || !strings.Contains(errs, "读不到正文文件") {
		t.Fatal(errs, code)
	}

	out, _, code = s.run("pr", "ready", "o/r", "5")
	if code != 0 || out != "PR #5 已转 ready\n" || last() != "pr ready 5 --repo o/r" {
		t.Fatal(out, last())
	}
	out, _, code = s.run("pr", "view", "o/r", "5")
	if code != 0 || out != `{"number":5,"isDraft":false}`+"\n" || !strings.HasPrefix(last(), "pr view 5 --repo o/r --json number,title,state,isDraft") {
		t.Fatal(out, last())
	}
	s.run("pr", "view", "o/r", "5", "--fields", "state,mergeCommit")
	if last() != "pr view 5 --repo o/r --json state,mergeCommit" {
		t.Fatal(last())
	}
	out, _, code = s.run("pr", "merge", "o/r", "5", "--method", "merge")
	if code != 0 || out != "PR #5 已合并（merge）\n" || last() != "pr merge 5 --repo o/r --merge" {
		t.Fatal(out, last())
	}
	s.run("pr", "merge", "o/r", "5", "--method", "squash")
	if last() != "pr merge 5 --repo o/r --squash" {
		t.Fatal(last())
	}
	n := len(s.gh.calls)
	_, errs, code = s.run("pr", "merge", "o/r", "5")
	if code != 1 || !strings.Contains(errs, "usage: dyna pr merge") || len(s.gh.calls) != n {
		t.Fatal("a merge without its method must not reach gh:", errs, code)
	}
	_, errs, code = s.run("pr", "merge", "o/r", "5", "--method", "fast-forward")
	if code != 1 || len(s.gh.calls) != n {
		t.Fatal(errs, code)
	}
}

func TestViewInfersRepoFromOriginAndValidatesArgs(t *testing.T) {
	s := newSession(t)
	s.gh.pr["view"] = `{"number":42}` + "\n"
	s.git = func(args []string) (string, error) {
		if strings.Join(args, " ") == "remote get-url origin" {
			return "git@github.com:foo/bar.git\n", nil
		}
		return "", fmt.Errorf("unexpected git args: %v", args)
	}
	out, errs, code := s.run("pr", "view", "42")
	if code != 0 || out != `{"number":42}`+"\n" {
		t.Fatalf("out=%q errs=%q code=%d", out, errs, code)
	}
	last := strings.Join(s.gh.calls[len(s.gh.calls)-1], " ")
	if !strings.HasPrefix(last, "pr view 42 --repo foo/bar --json ") {
		t.Fatalf("unexpected gh call: %s", last)
	}

	for _, validOrigin := range []string{
		"git@github.com:foo/bar.git\n",
		"git@GitHub.COM:foo/bar\n",
		"https://github.com/foo/bar.git\n",
		"https://GitHub.COM/foo/bar/\n",
		"https://token@github.com/foo/bar.git/\n",
		"https://github.com:443/foo/bar.git\n",
		"ssh://git@github.com/foo/bar.git\n",
		"ssh://git@GitHub.COM:22/foo/bar\n",
	} {
		s.git = func(args []string) (string, error) {
			if strings.Join(args, " ") == "remote get-url origin" {
				return validOrigin, nil
			}
			return "", fmt.Errorf("unexpected git args: %v", args)
		}
		out, errs, code := s.run("pr", "view", "42", "--fields", "state")
		if code != 0 || out != `{"number":42}`+"\n" {
			t.Fatalf("origin %q: out=%q errs=%q code=%d", validOrigin, out, errs, code)
		}
		last := strings.Join(s.gh.calls[len(s.gh.calls)-1], " ")
		if last != "pr view 42 --repo foo/bar --json state" {
			t.Fatalf("origin %q: unexpected gh call: %s", validOrigin, last)
		}
	}

	callsBefore := len(s.gh.calls)
	s.git = func(args []string) (string, error) {
		return "", fmt.Errorf("No such remote 'origin'")
	}
	_, errs, code = s.run("pr", "view", "42")
	if code != 1 || !strings.Contains(errs, "<owner/repo> <pr>") || len(s.gh.calls) != callsBefore {
		t.Fatalf("expected explicit repo hint without calling gh: code=%d errs=%q calls=%d", code, errs, len(s.gh.calls)-callsBefore)
	}

	for _, badOrigin := range []string{
		"not-a-remote-url\n",
		"https://gitlab.com/guohaonan-shy/harold-skills.git\n",
		"git@gitlab.com:foo/bar.git\n",
		"ssh://git@gitlab.com/foo/bar.git\n",
		"https://github.com.evil.com/foo/bar.git\n",
		"https://github.com@evil.com/foo/bar.git\n",
		"evil@gitlab.com@github.com:foo/bar.git\n",
		"https://github.com/group/sub/repo.git\n",
		"git@github.com:group/sub/repo.git\n",
		"ssh://git@github.com/group/sub/repo.git\n",
		"https://github.com/only-owner\n",
		"https://github.com/foo/bar/.git\n",
		"https://github.com/foo/.git\n",
		"https://github.com/foo/..\n",
		"https://github.com/./bar\n",
		"https://github.com/foo/bar?x=1\n",
		"https://github.com/foo/bar#frag\n",
		"https://github.com:8443/foo/bar.git\n",
		"http://github.com/foo/bar.git\n",
		"file:///Users/me/github.com/foo/bar\n",
		"/Users/me/github.com/foo/bar\n",
		"./foo/bar\n",
		"github.com/foo/bar\n",
	} {
		s.git = func(args []string) (string, error) {
			return badOrigin, nil
		}
		_, errs, code = s.run("pr", "view", "42")
		if code != 1 || !strings.Contains(errs, "<owner/repo> <pr>") || len(s.gh.calls) != callsBefore {
			t.Fatalf("origin %q: expected explicit repo hint without calling gh: code=%d errs=%q calls=%d", badOrigin, code, errs, len(s.gh.calls)-callsBefore)
		}
	}

	for _, bad := range [][]string{
		{"pr", "view"},
		{"pr", "view", "foo/bar"},
		{"pr", "view", "foo/bar", "notnum"},
		{"pr", "view", "badrepo", "42"},
		{"pr", "view", "foo/bar", "42", "extra"},
	} {
		_, errs, code = s.run(bad...)
		if code != 1 || !strings.Contains(errs, "usage: dyna pr view") || len(s.gh.calls) != callsBefore {
			t.Fatalf("args %v: expected usage error, got code=%d errs=%q", bad, code, errs)
		}
	}
}

func TestAFailedMergeSaysWhatGhSaidAndNamesTheNextCommand(t *testing.T) {
	s := newSession(t)
	s.gh.fail = map[string]string{"pr merge": "Pull request #5 is still a draft"}
	_, errs, code := s.run("pr", "merge", "o/r", "5", "--method", "merge")
	if code != 1 {
		t.Fatal(code)
	}
	contains(t, errs, "Pull request #5 is still a draft", "下一条：dyna pr view <owner/repo> <pr>")
}

// ---- the registry ----

func TestTheRegistryHasEveryPrCommandCalledBySessions(t *testing.T) {
	var out, errb bytes.Buffer
	if code := app.Run([]string{"registry", "--json"}, app.IO{Stdout: &out, Stderr: &errb}); code != 0 {
		t.Fatal(errb.String())
	}
	var reg registry.Registry
	if err := json.Unmarshal(out.Bytes(), &reg); err != nil {
		t.Fatal(err)
	}
	if reg.Version != version.Version {
		t.Fatal(reg.Version)
	}
	want := []string{"body get", "body set", "candidates submit", "checks", "diagnostics filter", "evidence cleanup", "evidence list", "evidence publish",
		"full-suite record", "full-suite show", "loop archive", "loop check", "loop next", "merge", "open", "ready", "skill-growth",
		"steward init", "steward record-round", "steward set-watch", "steward status", "steward stop", "view"}
	have := map[string]registry.Command{}
	for _, c := range reg.Commands {
		if c.Module == "pr" {
			have[strings.TrimPrefix(c.Command, "pr ")] = c
		}
	}
	for _, w := range want {
		c, ok := have[w]
		if !ok {
			t.Errorf("pr %s is not in the registry", w)
			continue
		}
		if c.Caller != registry.CallerSession || c.Summary == "" || len(c.Args) == 0 {
			t.Errorf("pr %s: %+v", w, c)
		}
	}
	if len(have) != len(want) {
		t.Errorf("pr has %d commands in the registry, expected %d", len(have), len(want))
	}
	// no command carries the name of an old script
	for name := range have {
		for _, old := range []string{"pr-body", "review-loop", "review-check", "changed-lines", "github-app"} {
			if strings.Contains(name, old) || strings.Contains(have[name].Summary, old+".mjs") {
				t.Errorf("pr %s still speaks of %s", name, old)
			}
		}
	}
	// the candidates check says who to run next only in its own message; merge and ready point at view
	if have["merge"].Next == "" || have["ready"].Next == "" {
		t.Error("merge and ready name a next command")
	}
	args := map[string]registry.Arg{}
	for _, a := range have["open"].Args {
		args[a.Name] = a
	}
	for _, f := range []string{"base", "title", "body-file", "head", "ready"} {
		if args[f].Kind != "flag" {
			t.Errorf("pr open lacks --%s", f)
		}
	}
	if args["owner/repo"].Kind != "positional" || !args["owner/repo"].Required {
		t.Errorf("%+v", args["owner/repo"])
	}
}

func TestEnglishBodyCLI(t *testing.T) {
	s := newSession(t)
	s.gh.body = "Refs o/r#3"
	samples := []struct{ name, title, content string }{
		{"problem", "Problem", "## pRoBlEm\n\nRetries are charged twice.\n\n```text\nretry -> charged twice\n```"},
		{"outline", "Outline", "Charge once."},
		{"evidence", "Evidence", "Before: charged twice.\nAfter: charged once.\n\n```text\n2 -> 1\n```"},
		{"risk", "Merge risk", "Gate: two-way\nImpact: retries"},
		{"your-todo", "Your to-do", "Say \"merge\"."},
	}
	for _, tc := range samples {
		file := write(t, filepath.Join(t.TempDir(), "section.md"), tc.content)
		if _, errs, code := s.run("pr", "body", "set", "o/r", "5", tc.name, file); code != 0 {
			t.Fatalf("%s: %s", tc.name, errs)
		}
		out, errs, code := s.run("pr", "body", "get", "o/r", "5", tc.name)
		want := tc.content
		if tc.name == "problem" {
			want = strings.SplitN(want, "\n\n", 2)[1]
		}
		if code != 0 || out != want+"\n" {
			t.Fatalf("get %s: %q %s", tc.name, out, errs)
		}
	}
	for _, tc := range samples {
		contains(t, s.gh.body, "## "+tc.title+"\n")
	}
	if strings.Count(s.gh.body, "## ") != 5 {
		t.Fatal(s.gh.body)
	}
	contains(t, s.gh.body, "Refs o/r#3")
	file := write(t, filepath.Join(t.TempDir(), "section.md"), "中文引用")
	if _, errs, code := s.run("pr", "body", "set", "o/r", "5", "outline", file, "--lang", "en"); code != 0 {
		t.Fatal(errs)
	}
	for _, tc := range samples {
		contains(t, s.gh.body, "## "+tc.title+"\n")
	}
	if _, errs, code := s.run("pr", "body", "set", "o/r", "5", "outline", file, "--lang", "zh"); code != 0 {
		t.Fatal(errs)
	}
	for _, title := range []string{"问题", "概要", "证据", "合并风险", "要你做的事"} {
		contains(t, s.gh.body, "## "+title+"\n")
	}
	calls := len(s.gh.calls)
	if _, errs, code := s.run("pr", "body", "set", "o/r", "5", "outline", file, "--lang", "fr"); code == 0 || !strings.Contains(errs, "lang") {
		t.Fatalf("%d %s", code, errs)
	}
	if len(s.gh.calls) != calls {
		t.Fatal("invalid language must fail before GitHub calls")
	}
}
