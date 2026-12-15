package spec_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
)

// runWith runs the command tree with stdin and the environment given, the way a hook is called.
func runWith(t *testing.T, stdin string, env map[string]string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	code = app.Run(args, app.IO{
		Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb,
		Env: func(k string) string { return env[k] },
	})
	return out.String(), errb.String(), code
}

// event is the PostToolUse event of a Write to path.
func event(path string) string {
	b, _ := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse", "tool_name": "Write",
		"tool_input": map[string]any{"file_path": path},
	})
	return string(b)
}

// skillText is a SKILL.md whose body is n characters long.
func skillText(n int) string {
	return skillTextNamed("x", n)
}

func skillTextNamed(name string, n int) string {
	return "---\nname: " + name + "\ndescription: " + name + "\n---\n" + strings.Repeat("字", n)
}

// workspace is a plugin named idea-loop and one named other, side by side, and a home that holds a project.
type workspace struct {
	root, ideaLoop, other, home string
}

// realDir is a temporary directory with its symbolic links resolved (macOS puts /var behind /private/var).
func realDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func newWorkspace(t *testing.T) workspace {
	t.Helper()
	root := realDir(t)
	w := workspace{root: root, ideaLoop: filepath.Join(root, "idea-loop"), other: filepath.Join(root, "other"), home: filepath.Join(root, "home")}
	writeFile(t, filepath.Join(w.ideaLoop, ".claude-plugin", "plugin.json"), `{"name":"idea-loop"}`)
	writeFile(t, filepath.Join(w.other, ".claude-plugin", "plugin.json"), `{"name":"other"}`)
	writeFile(t, filepath.Join(w.home, "AGENTS.md"), "# home\n")
	return w
}

func (w workspace) env() map[string]string { return map[string]string{"IDEA_LOOP_HOME": w.home} }

func (w workspace) hook(t *testing.T, path string) (string, int) {
	t.Helper()
	out, errs, code := runWith(t, event(path), w.env(), "spec", "skill-lint", "--hook")
	if out != "" {
		t.Fatalf("a hook prints nothing on stdout: %q", out)
	}
	if code == 0 && errs != "" {
		t.Fatalf("a clean or out-of-scope file is silent: %q", errs)
	}
	return errs, code
}

func TestHookReportsABodyOver4500AndStaysSilentAt4500(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.ideaLoop, "skills", "productivity", "x", "SKILL.md")
	writeFile(t, f, skillText(4501))
	errs, code := w.hook(t, f)
	if code != 2 {
		t.Fatalf("exit %d, %q", code, errs)
	}
	for _, want := range []string{f, "4501", "线 4500", "idea-loop:writing-for-agents"} {
		if !strings.Contains(errs, want) {
			t.Errorf("the report has no %q: %q", want, errs)
		}
	}
	if strings.Contains(errs, "references") {
		t.Errorf("the report names no way to shorten the file: %q", errs)
	}
	writeFile(t, f, skillText(4500))
	if errs, code := w.hook(t, f); code != 0 || errs != "" {
		t.Fatalf("4500 characters are on the line: %d %q", code, errs)
	}
}

func TestTheBodyCountSkipsTheFrontmatter(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.ideaLoop, "skills", "x", "SKILL.md")
	writeFile(t, f, "---\nname: x\ndescription: "+strings.Repeat("长", 3000)+"\n---\n"+strings.Repeat("字", 4500))
	if errs, code := w.hook(t, f); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestHookCoversTheProjectsInHomeAndAgentDefinitionsAndNothingElse(t *testing.T) {
	w := newWorkspace(t)
	inHome := filepath.Join(w.home, "projects", "demo", "skills", "x", "SKILL.md")
	writeFile(t, inHome, skillText(4501))
	if errs, code := w.hook(t, inHome); code != 2 || !strings.Contains(errs, "4501") {
		t.Fatalf("a skill in a project in home: %d %q", code, errs)
	}
	outside := filepath.Join(w.root, "elsewhere", ".claude", "skills", "x", "SKILL.md")
	writeFile(t, outside, skillText(4501))
	if errs, code := w.hook(t, outside); code != 0 || errs != "" {
		t.Fatalf("a skill outside home with no plugin root above it: %d %q", code, errs)
	}
	agent := filepath.Join(w.ideaLoop, "agents", "a.md")
	writeFile(t, agent, skillTextNamed("a", 4501))
	if errs, code := w.hook(t, agent); code != 2 || !strings.Contains(errs, agent) {
		t.Fatalf("an agent definition of a plugin: %d %q", code, errs)
	}
	homeAgent := filepath.Join(w.home, "projects", "demo", ".claude", "agents", "a.md")
	writeFile(t, homeAgent, skillTextNamed("a", 4501))
	if errs, code := w.hook(t, homeAgent); code != 2 {
		t.Fatalf("an agent definition in home: %d %q", code, errs)
	}
	for _, f := range []string{
		filepath.Join(w.ideaLoop, "skills", "x", "references", "long.md"),
		filepath.Join(w.ideaLoop, "README.md"),
		filepath.Join(w.ideaLoop, "CLAUDE.md"),
		filepath.Join(w.ideaLoop, "agents", "sub", "deep.md"),
	} {
		writeFile(t, f, skillText(9000))
		if errs, code := w.hook(t, f); code != 0 || errs != "" {
			t.Errorf("%s is not a skill, agent definition or AGENTS.md, and a reference has no length line: %d %q", f, code, errs)
		}
	}
}

func TestHookStaysSilentForAnEventItCannotUse(t *testing.T) {
	w := newWorkspace(t)
	for _, in := range []string{"", "not json", `{"tool_input":{}}`, `{"tool_input":{"file_path":7}}`, event(filepath.Join(w.ideaLoop, "skills", "gone", "SKILL.md"))} {
		out, errs, code := runWith(t, in, w.env(), "spec", "skill-lint", "--hook")
		if out != "" || errs != "" || code != 0 {
			t.Errorf("%q: %q %q %d", in, out, errs, code)
		}
	}
}

func TestHookOutsideThePluginsVersionRangeIsOneLineAndExitZero(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.ideaLoop, "skills", "x", "SKILL.md")
	writeFile(t, f, skillText(9000))
	env := w.env()
	env["IDEA_LOOP_CLI_RANGE"] = ">=9.0.0"
	out, errs, code := runWith(t, event(f), env, "spec", "skill-lint", "--hook")
	if out != "" || code != 0 || strings.Count(strings.TrimSpace(errs), "\n") != 0 || errs == "" {
		t.Fatalf("%q %q %d", out, errs, code)
	}
}

const ghLine = "先看 `gh issue view 1 --comments` 的输出\n"

func tripwireSkill(body string) string {
	return tripwireSkillNamed("x", body)
}

func tripwireSkillNamed(name, body string) string {
	return "---\nname: " + name + "\ndescription: " + name + "\nallowed-tools: Bash(gh issue:*), Bash(git status:*)\n---\n" + body
}

func TestHookReportsAnInlineHostCommandInAnIdeaLoopFileWithFileAndLine(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.ideaLoop, "skills", "x", "SKILL.md")
	writeFile(t, f, tripwireSkill("# x\n\n"+ghLine))
	errs, code := w.hook(t, f)
	if code != 2 {
		t.Fatalf("%d %q", code, errs)
	}
	// the file's own line: 5 lines of frontmatter, then "# x", a blank line, the command
	for _, want := range []string{f + ":8 ", "写了行内命令 gh issue view 1 --comments", "idea-loop:writing-for-agents", "「坑」"} {
		if !strings.Contains(errs, want) {
			t.Errorf("the report has no %q: %q", want, errs)
		}
	}
	gitLine := filepath.Join(w.ideaLoop, "agents", "a.md")
	writeFile(t, gitLine, tripwireSkillNamed("a", "用 `git checkout -B x` 切\n"))
	if errs, code := w.hook(t, gitLine); code != 2 || !strings.Contains(errs, "git checkout -B x") {
		t.Fatalf("a git command in an agent definition: %d %q", code, errs)
	}
}

// the two lines the dispatch skill really had (git show 489c5278:idea-loop/skills/engineering/issue-dispatch/SKILL.md,
// lines 18 and 29): the command name is followed by an option and its value before the subcommand
func TestAnOptionBeforeTheSubcommandDoesNotHideAnInlineHostCommand(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.ideaLoop, "skills", "x", "SKILL.md")
	for _, c := range []struct{ line, want string }{
		{"对各项目的本地 clone 只做 `git -C <cloneDir> pull --ff-only` 和建 worktree\n", "git -C <cloneDir> pull --ff-only"},
		{"clone 不在默认分支、`git -C <clone> pull --ff-only` 失败：记一行\n", "git -C <clone> pull --ff-only"},
		{"看 `gh --repo <仓库> issue view 1` 的输出\n", "gh --repo <仓库> issue view 1"},
		{"看 `gh -R owner/repo pr list` 的输出\n", "gh -R owner/repo pr list"},
		{"看 `git --no-pager log -1` 的输出\n", "git --no-pager log -1"},
		{"看 `git -c core.quotepath=off diff` 的输出\n", "git -c core.quotepath=off diff"},
	} {
		writeFile(t, f, tripwireSkill(c.line))
		errs, code := w.hook(t, f)
		if code != 2 || !strings.Contains(errs, "写了行内命令 "+c.want) {
			t.Errorf("%q: %d %q", c.line, code, errs)
		}
	}
	// the pit mark and the adapter layer still let it through
	writeFile(t, f, tripwireSkill("坑：`git -C <clone> pull --ff-only` 会卡\n"))
	if errs, code := w.hook(t, f); code != 0 {
		t.Fatalf("a marked line: %d %q", code, errs)
	}
}

// options with no subcommand after them are not a command
func TestOptionsAloneAfterTheCommandNameAreNotAnInlineCommand(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.ideaLoop, "skills", "x", "SKILL.md")
	writeFile(t, f, tripwireSkill("`git --version`、`gh --help`、`git -C <目录>`、`git -c`、`gh -R <仓库>` 都不是命令\n"))
	if errs, code := w.hook(t, f); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestAPitMarkOnTheSameLineLetsTheCommandThrough(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.ideaLoop, "skills", "x", "SKILL.md")
	writeFile(t, f, tripwireSkill("坑：`gh issue view 1 --comments` 会截断\n"))
	if errs, code := w.hook(t, f); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	writeFile(t, f, tripwireSkill("坑：上一行\n`gh issue view 1 --comments`\n"))
	if errs, code := w.hook(t, f); code != 2 {
		t.Fatalf("the mark has to be on the same line: %d %q", code, errs)
	}
}

func TestOnlyInlineCodeThatStartsAsAHostCommandIsAnInlineCommand(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.ideaLoop, "skills", "x", "SKILL.md")
	body := strings.Join([]string{
		"`dyna issues show 1`，不扫",
		"提到 gh 和 git 这两个词，不扫",
		"`gh`、`git` 单独写，不扫",
		"`.github/gh-notes.md` 和 `digit status` 不是命令",
		"```",
		"gh pr view 1",
		"`git status`",
		"```",
	}, "\n") + "\n"
	writeFile(t, f, "---\nname: x\ndescription: 用 `gh pr view` 之类\n---\n"+body)
	if errs, code := w.hook(t, f); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestTheTripwireIsOnlyForTheIdeaLoopPlugin(t *testing.T) {
	w := newWorkspace(t)
	f := filepath.Join(w.other, "skills", "x", "SKILL.md")
	writeFile(t, f, tripwireSkill("# x\n\n"+ghLine))
	if errs, code := w.hook(t, f); code != 0 || errs != "" {
		t.Fatalf("another plugin: %d %q", code, errs)
	}
	inHome := filepath.Join(w.home, "projects", "demo", "skills", "x", "SKILL.md")
	writeFile(t, inHome, tripwireSkill(ghLine))
	if errs, code := w.hook(t, inHome); code != 0 || errs != "" {
		t.Fatalf("a project's own skill: %d %q", code, errs)
	}
	// the line still counts for another plugin
	writeFile(t, f, skillText(4501))
	if _, code := w.hook(t, f); code != 2 {
		t.Fatalf("exit %d", code)
	}
}

func TestAnAdapterLayerFileMayNameHostCommands(t *testing.T) {
	w := newWorkspace(t)
	for _, rel := range []string{
		"skills/engineering/issues/references/github.md",
		"skills/engineering/setup/references/issue-tracker.md",
		"skills/engineering/setup/references/preflight-table.md",
		"skills/engineering/setup/references/development.md",
	} {
		f := filepath.Join(w.ideaLoop, filepath.FromSlash(rel))
		writeFile(t, f, ghLine)
		if errs, code := w.hook(t, f); code != 0 || errs != "" {
			t.Errorf("%s: %d %q", rel, code, errs)
		}
	}
}

func TestFilesGivenOnTheCommandLineAreAllListedAndTheExitIsOne(t *testing.T) {
	w := newWorkspace(t)
	long := filepath.Join(w.ideaLoop, "skills", "a", "SKILL.md")
	cmdline := filepath.Join(w.ideaLoop, "skills", "b", "SKILL.md")
	clean := filepath.Join(w.ideaLoop, "skills", "c", "SKILL.md")
	other := filepath.Join(w.root, "elsewhere", "skills", "d", "SKILL.md")
	writeFile(t, long, skillTextNamed("a", 4600))
	writeFile(t, cmdline, tripwireSkillNamed("b", ghLine))
	writeFile(t, clean, skillTextNamed("c", 10))
	writeFile(t, other, skillTextNamed("d", 9000))
	out, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", long, cmdline, clean, other)
	if code != 1 || errs != "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	for _, want := range []string{long + " 主体 4600 字，线 4500", cmdline + ":6 写了行内命令 gh issue view 1 --comments"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in %q", want, out)
		}
	}
	if strings.Contains(out, other) || strings.Contains(out, clean) {
		t.Errorf("only the files with a problem are listed: %q", out)
	}
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", clean, other)
	if code != 0 || errs != "" || !strings.HasPrefix(out, "ok: 查了 1 份") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if _, errs, code := runWith(t, "", w.env(), "spec", "skill-lint"); code != 1 || !strings.Contains(errs, "用法") {
		t.Fatalf("%d %q", code, errs)
	}
	if _, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", filepath.Join(w.ideaLoop, "skills", "gone", "SKILL.md")); code != 1 || !strings.Contains(errs, "读不到") {
		t.Fatalf("a file that is asked for and cannot be read is an error: %d %q", code, errs)
	}
}

func TestChangedChecksOnlyTheInScopeFilesTheBranchChangedAndKeptAndAllOfTheirProblems(t *testing.T) {
	dir, _ := repo(t) // main, then issue/x with idea-loop/skills/a/SKILL.md added
	writeFile(t, filepath.Join(dir, "idea-loop", ".claude-plugin", "plugin.json"), `{"name":"idea-loop"}`)
	writeFile(t, filepath.Join(dir, "idea-loop", "skills", "stale", "SKILL.md"), skillText(4800))
	writeFile(t, filepath.Join(dir, "idea-loop", "skills", "gone", "SKILL.md"), skillText(4800))
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base work")
	git(t, dir, "branch", "-f", "base", "HEAD")
	// on the branch: one over the line (changed), one over the line already and not touched, one removed,
	// a reference file over the line, and a clean one
	writeFile(t, filepath.Join(dir, "idea-loop", "skills", "a", "SKILL.md"), skillTextNamed("a", 4501)+"\n`gh pr list`\n")
	writeFile(t, filepath.Join(dir, "idea-loop", "skills", "a", "references", "x.md"), skillText(9000))
	writeFile(t, filepath.Join(dir, "idea-loop", "skills", "fresh", "SKILL.md"), skillTextNamed("fresh", 30))
	git(t, dir, "rm", "-q", "-r", "idea-loop/skills/gone")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "branch work")
	t.Chdir(dir)

	out, errs, code := runWith(t, "", nil, "spec", "skill-lint", "--changed", "base")
	if code != 1 || errs != "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if !strings.Contains(out, "idea-loop/skills/a/SKILL.md 主体 4515 字，线 4500") || !strings.Contains(out, "idea-loop/skills/a/SKILL.md:6 写了行内命令 gh pr list") {
		t.Errorf("both problems of the changed file are listed: %q", out)
	}
	for _, not := range []string{"stale", "gone", "fresh", "x.md"} {
		if strings.Contains(out, not) {
			t.Errorf("%s is not reported: %q", not, out)
		}
	}

	writeFile(t, filepath.Join(dir, "idea-loop", "skills", "a", "SKILL.md"), skillTextNamed("a", 100))
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "shorten")
	out, errs, code = runWith(t, "", nil, "spec", "skill-lint", "--changed", "base")
	if code != 0 || errs != "" || !strings.HasPrefix(out, "ok: 查了 4 份") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if _, errs, code := runWith(t, "", nil, "spec", "skill-lint", "--changed", "no-such-ref"); code == 0 || errs == "" {
		t.Fatalf("an unknown ref is an error: %d %q", code, errs)
	}
}

func TestTheRegistryHasSkillLintAsAHookCommand(t *testing.T) {
	out, errs, code := run(t, "registry", "--json")
	if code != 0 {
		t.Fatal(errs)
	}
	var reg struct {
		Commands []struct {
			Command, Caller string
			Args            []struct{ Name, Kind string }
		}
	}
	if err := json.Unmarshal([]byte(out), &reg); err != nil {
		t.Fatal(err)
	}
	for _, c := range reg.Commands {
		if c.Command != "spec skill-lint" {
			continue
		}
		var names []string
		for _, a := range c.Args {
			names = append(names, a.Kind+":"+a.Name)
		}
		if c.Caller != "session" || strings.Join(names, ",") != "positional:file,flag:changed,flag:hook" {
			t.Fatalf("%+v", c)
		}
		return
	}
	t.Fatal("spec skill-lint is not in the registry")
}

func TestAgentsByteBudgetWarnsOver6KBAndFailsOver8KB(t *testing.T) {
	w := newWorkspace(t)
	rootAgents := filepath.Join(w.root, "AGENTS.md")
	subAgents := filepath.Join(w.root, "services", "api", "AGENTS.md")

	// at 6 KB boundary: clean
	writeFile(t, rootAgents, strings.Repeat("a", 6*1024))
	out, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", rootAgents)
	if code != 0 || errs != "" || !strings.HasPrefix(out, "ok: 查了 1 份") || strings.Contains(out, "警告") {
		t.Fatalf("at 6 KB: %d %q %q", code, out, errs)
	}
	if herr, hcode := w.hook(t, rootAgents); hcode != 0 || herr != "" {
		t.Fatalf("hook at 6 KB: %d %q", hcode, herr)
	}

	// between 6 KB and 8 KB: warns on CLI (exit 0), silent in hook
	writeFile(t, rootAgents, strings.Repeat("a", 6*1024+1))
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", rootAgents)
	if code != 0 || errs != "" {
		t.Fatalf("over 6 KB warn: %d %q %q", code, out, errs)
	}
	for _, want := range []string{"警告:", rootAgents, "6145 字节", "1 条警告"} {
		if !strings.Contains(out, want) {
			t.Errorf("warn output lacks %q: %q", want, out)
		}
	}
	if herr, hcode := w.hook(t, rootAgents); hcode != 0 || herr != "" {
		t.Fatalf("hook stays silent on warn: %d %q", hcode, herr)
	}

	// at 8 KB boundary: still warning, not error
	writeFile(t, rootAgents, strings.Repeat("a", 8*1024))
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", rootAgents)
	if code != 0 || errs != "" || !strings.Contains(out, "8192 字节") {
		t.Fatalf("at 8 KB: %d %q %q", code, out, errs)
	}

	// over 8 KB in both root and subdirectory outside any plugin or home: fails CLI (exit 1) and hook (exit 2)
	writeFile(t, rootAgents, strings.Repeat("a", 8*1024+1))
	writeFile(t, subAgents, strings.Repeat("中", 3000)) // 9000 UTF-8 bytes
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", rootAgents, subAgents)
	if code != 1 || errs != "" {
		t.Fatalf("over 8 KB: %d %q %q", code, out, errs)
	}
	for _, want := range []string{rootAgents, "8193 字节", subAgents, "9000 字节", "8192 字节"} {
		if !strings.Contains(out, want) {
			t.Errorf("fail output lacks %q: %q", want, out)
		}
	}
	if herr, hcode := w.hook(t, subAgents); hcode != 2 || !strings.Contains(herr, subAgents) || !strings.Contains(herr, "9000 字节") {
		t.Fatalf("hook over 8 KB: %d %q", hcode, herr)
	}
}

func TestMarkdownRelativeLinksAreValidatedInSkillAndAgentsFiles(t *testing.T) {
	w := newWorkspace(t)
	skillDir := filepath.Join(w.ideaLoop, "skills", "x")
	skillMD := filepath.Join(skillDir, "SKILL.md")
	writeFile(t, filepath.Join(skillDir, "references", "ok.md"), "# ok\n")
	writeFile(t, filepath.Join(skillDir, "references", "with space.md"), "# space\n")
	writeFile(t, filepath.Join(skillDir, "img.png"), "png")
	writeFile(t, filepath.Join(w.root, "docs", "guide.md"), "# guide\n")

	validSkill := strings.Join([]string{
		"---",
		"name: x",
		"description: valid links",
		"---",
		"Inline [ok](references/ok.md) and [`backticked`](references/ok.md#section \"title\").",
		"Dot [dot](./references/ok.md?v=1) and dir [dir](references/).",
		"Encoded [sp](references/with%20space.md) and angle [sp2](<references/with space.md>).",
		"Nested [![img](img.png)](references/ok.md).",
		"Skipped: [web](https://example.com/404) [mail](mailto:a@b.com) [anchor](#local) [abs](/app/foo) [home](~/home/x.md) [proto](//cdn.example.com/a) [tpl](references/<name>.md) [var](${SKILL_DIR}/x.py).",
		"Inline code `[nope](references/missing.md)` is ignored.",
		"```md",
		"[fenced](references/missing-in-fence.md)",
		"```",
		"~~~",
		"[tilde](references/missing-in-tilde.md)",
		"~~~",
		"[ref-ok]: references/ok.md",
	}, "\n") + "\n"
	writeFile(t, skillMD, validSkill)
	out, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", skillMD)
	if code != 0 || errs != "" || !strings.HasPrefix(out, "ok: 查了 1 份") {
		t.Fatalf("valid skill links failed: %d %q %q", code, out, errs)
	}

	// broken links in SKILL.md (check 1-based file line numbers past 4-line frontmatter)
	brokenSkill := strings.Join([]string{
		"---",
		"name: x",
		"description: broken links",
		"---",
		"Line 5 [`bad`](references/missing.md#top).",
		"Line 6 ![img](missing.png) and [ok](references/ok.md).",
		"[ref-bad]: ../nope.md",
	}, "\n") + "\n"
	writeFile(t, skillMD, brokenSkill)
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", skillMD)
	if code != 1 || errs != "" {
		t.Fatalf("broken skill links: %d %q %q", code, out, errs)
	}
	for _, want := range []string{
		skillMD + ":5 断链 references/missing.md#top",
		skillMD + ":6 断链 missing.png",
		skillMD + ":7 断链 ../nope.md",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, "references/ok.md") {
		t.Errorf("valid link reported: %q", out)
	}
	if herr, hcode := w.hook(t, skillMD); hcode != 2 || !strings.Contains(herr, "references/missing.md#top") {
		t.Fatalf("hook broken skill link: %d %q", hcode, herr)
	}

	// broken and valid links in AGENTS.md
	agentsMD := filepath.Join(w.root, "AGENTS.md")
	writeFile(t, agentsMD, "# Root\n\nSee [guide](docs/guide.md) and [gone](docs/missing.md).\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", agentsMD)
	if code != 1 || errs != "" || !strings.Contains(out, agentsMD+":3 断链 docs/missing.md") || strings.Contains(out, "docs/guide.md") {
		t.Fatalf("agents broken link: %d %q %q", code, out, errs)
	}
	if herr, hcode := w.hook(t, agentsMD); hcode != 2 || !strings.Contains(herr, agentsMD+":3 断链 docs/missing.md") {
		t.Fatalf("hook agents broken link: %d %q", hcode, herr)
	}
}

func TestChangedChecksRootAndSubdirAgentsBudgetAndBrokenLinks(t *testing.T) {
	dir, _ := repo(t)
	writeFile(t, filepath.Join(dir, "stale", "AGENTS.md"), strings.Repeat("x", 9000))
	writeFile(t, filepath.Join(dir, "gone", "AGENTS.md"), strings.Repeat("x", 9000))
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base agents")
	git(t, dir, "branch", "-f", "base", "HEAD")

	writeFile(t, filepath.Join(dir, "AGENTS.md"), "# Root\n\nSee [missing](docs/nope.md).\n")
	writeFile(t, filepath.Join(dir, "sub", "AGENTS.md"), strings.Repeat("b", 8*1024+10))
	git(t, dir, "rm", "-q", "-r", "gone")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "change agents")
	t.Chdir(dir)

	out, errs, code := runWith(t, "", nil, "spec", "skill-lint", "--changed", "base")
	if code != 1 || errs != "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	for _, want := range []string{"AGENTS.md:3 断链 docs/nope.md", "sub/AGENTS.md 体积 8202 字节"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	for _, not := range []string{"stale", "gone"} {
		if strings.Contains(out, not) {
			t.Errorf("%s should not be reported: %q", not, out)
		}
	}
}

func TestFrontmatterValidationForSkillsAndAgents(t *testing.T) {
	w := newWorkspace(t)

	// Missing frontmatter
	noFM := filepath.Join(w.ideaLoop, "skills", "nofm", "SKILL.md")
	writeFile(t, noFM, "# No frontmatter\n")
	out, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", noFM)
	if code != 1 || errs != "" || !strings.Contains(out, "frontmatter") {
		t.Fatalf("missing frontmatter: %d %q %q", code, out, errs)
	}
	if herr, hcode := w.hook(t, noFM); hcode != 2 || !strings.Contains(herr, "frontmatter") {
		t.Fatalf("hook missing frontmatter: %d %q", hcode, herr)
	}

	// Invalid YAML frontmatter
	badYAML := filepath.Join(w.ideaLoop, "skills", "badyaml", "SKILL.md")
	writeFile(t, badYAML, "---\nname: [unclosed\n---\nbody\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", badYAML)
	if code != 1 || errs != "" || !strings.Contains(out, "YAML") {
		t.Fatalf("invalid yaml: %d %q %q", code, out, errs)
	}

	// Non-mapping YAML frontmatter
	listYAML := filepath.Join(w.ideaLoop, "skills", "listyaml", "SKILL.md")
	writeFile(t, listYAML, "---\n- a\n- b\n---\nbody\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", listYAML)
	if code != 1 || errs != "" || !strings.Contains(out, "YAML") {
		t.Fatalf("non-mapping yaml: %d %q %q", code, out, errs)
	}

	// Empty name and description
	emptyFields := filepath.Join(w.ideaLoop, "skills", "empty", "SKILL.md")
	writeFile(t, emptyFields, "---\nname: \"\"\ndescription: \"  \"\n---\nbody\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", emptyFields)
	if code != 1 || errs != "" || !strings.Contains(out, "name") || !strings.Contains(out, "description") {
		t.Fatalf("empty name/description: %d %q %q", code, out, errs)
	}

	// Name mismatch for SKILL.md and agents/*.md
	mismatchSkill := filepath.Join(w.ideaLoop, "skills", "real-dir", "SKILL.md")
	writeFile(t, mismatchSkill, "---\nname: wrong-name\ndescription: ok\n---\nbody\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", mismatchSkill)
	if code != 1 || errs != "" || !strings.Contains(out, "wrong-name") || !strings.Contains(out, "real-dir") {
		t.Fatalf("skill name mismatch: %d %q %q", code, out, errs)
	}

	mismatchAgent := filepath.Join(w.ideaLoop, "agents", "helper.md")
	writeFile(t, mismatchAgent, "---\nname: other-agent\ndescription: ok\n---\nbody\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", mismatchAgent)
	if code != 1 || errs != "" || !strings.Contains(out, "other-agent") || !strings.Contains(out, "helper") {
		t.Fatalf("agent name mismatch: %d %q %q", code, out, errs)
	}

	// Plugin-internal agent with forbidden fields model / effort / tools
	forbiddenAgent := filepath.Join(w.ideaLoop, "agents", "worker.md")
	writeFile(t, forbiddenAgent, "---\nname: worker\ndescription: ok\nmodel: sonnet\neffort: high\ntools: Read, Write\n---\nbody\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", forbiddenAgent)
	if code != 1 || errs != "" {
		t.Fatalf("plugin agent forbidden fields: %d %q %q", code, out, errs)
	}
	for _, field := range []string{"model", "effort", "tools"} {
		if !strings.Contains(out, field) {
			t.Errorf("missing forbidden field %q in %q", field, out)
		}
	}
	if herr, hcode := w.hook(t, forbiddenAgent); hcode != 2 || !strings.Contains(herr, "model") {
		t.Fatalf("hook plugin agent forbidden fields: %d %q", hcode, herr)
	}

	// User agent under ~/home (outside any plugin root) IS allowed to set model / effort / tools
	homeAgent := filepath.Join(w.home, "projects", "demo", ".claude", "agents", "custom.md")
	writeFile(t, homeAgent, "---\nname: custom\ndescription: ok\nmodel: sonnet\neffort: medium\ntools: Read\n---\nbody\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", homeAgent)
	if code != 0 || errs != "" || !strings.HasPrefix(out, "ok: 查了 1 份") {
		t.Fatalf("home agent should allow model/effort/tools: %d %q %q", code, out, errs)
	}
	if herr, hcode := w.hook(t, homeAgent); hcode != 0 || herr != "" {
		t.Fatalf("hook home agent should allow model/effort/tools: %d %q", hcode, herr)
	}
}

func TestMarkdownLinksCoverAgentsAndReferencesAndCatchPluginEscapeAndFileURI(t *testing.T) {
	w := newWorkspace(t)
	outside := filepath.Join(w.root, "outside.md")
	writeFile(t, outside, "# outside\n")
	writeFile(t, filepath.Join(w.root, "docs", "guide.md"), "# guide\n")

	skillDir := filepath.Join(w.ideaLoop, "skills", "x")
	refDir := filepath.Join(skillDir, "references")
	refFile := filepath.Join(refDir, "guide.md")
	nestedRef := filepath.Join(refDir, "sub", "nested.md")
	writeFile(t, filepath.Join(refDir, "ok.md"), "# ok\n")

	// Reference file: long (>4500 chars), has inline `gh pr list`, no frontmatter, valid relative link -> clean!
	writeFile(t, refFile, "# Guide\n\nSee [ok](ok.md) and `gh pr list`.\n"+strings.Repeat("字", 5000)+"\n")
	out, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", refFile)
	if code != 0 || errs != "" || !strings.HasPrefix(out, "ok: 查了 1 份") {
		t.Fatalf("clean reference file should pass without char/command/frontmatter errors: %d %q %q", code, out, errs)
	}
	if herr, hcode := w.hook(t, refFile); hcode != 0 || herr != "" {
		t.Fatalf("hook clean reference file: %d %q", hcode, herr)
	}

	// Broken link in agent definition
	agentFile := filepath.Join(w.ideaLoop, "agents", "worker.md")
	writeFile(t, agentFile, "---\nname: worker\ndescription: worker\n---\nSee [missing](../skills/x/nope.md).\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", agentFile)
	if code != 1 || errs != "" || !strings.Contains(out, agentFile+":5 断链 ../skills/x/nope.md") {
		t.Fatalf("agent broken link: %d %q %q", code, out, errs)
	}
	if herr, hcode := w.hook(t, agentFile); hcode != 2 || !strings.Contains(herr, "断链") {
		t.Fatalf("hook agent broken link: %d %q", hcode, herr)
	}

	// Broken link, plugin root escape, symlink escape, and file: link in nested reference file
	symlinkEscape := filepath.Join(refDir, "sub", "escape-link.md")
	if err := os.MkdirAll(filepath.Dir(symlinkEscape), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, symlinkEscape); err != nil {
		t.Fatal(err)
	}
	writeFile(t, nestedRef, strings.Join([]string{
		"# Nested",
		"Broken [gone](missing.md).",
		"Escape [out](../../../../../outside.md).",
		"Symlink [sym](escape-link.md).",
		"FileURI [f](file:///etc/hosts).",
		"Valid [ok](../ok.md).",
	}, "\n")+"\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", nestedRef)
	if code != 1 || errs != "" {
		t.Fatalf("nested ref errors: %d %q %q", code, out, errs)
	}
	for _, want := range []string{
		nestedRef + ":2 断链 missing.md",
		nestedRef + ":3 链接越出插件根目录 ../../../../../outside.md",
		nestedRef + ":4 链接越出插件根目录 escape-link.md",
		nestedRef + ":5 禁止使用 file: 链接 file:///etc/hosts",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(out, "../ok.md") {
		t.Errorf("valid relative link reported: %q", out)
	}
	if herr, hcode := w.hook(t, nestedRef); hcode != 2 || !strings.Contains(herr, "链接越出插件根目录") || !strings.Contains(herr, "file:") {
		t.Fatalf("hook nested ref: %d %q", hcode, herr)
	}

	// Repo root AGENTS.md: valid relative link passes, file: link fails
	agentsMD := filepath.Join(w.root, "AGENTS.md")
	writeFile(t, agentsMD, "# Root\n\nSee [guide](docs/guide.md) and [local](file:///tmp/a.md).\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", agentsMD)
	if code != 1 || errs != "" || !strings.Contains(out, agentsMD+":3 禁止使用 file: 链接 file:///tmp/a.md") || strings.Contains(out, "docs/guide.md") {
		t.Fatalf("root AGENTS.md file: link: %d %q %q", code, out, errs)
	}
	if herr, hcode := w.hook(t, agentsMD); hcode != 2 || !strings.Contains(herr, "file:///tmp/a.md") {
		t.Fatalf("hook root AGENTS.md file: link: %d %q", hcode, herr)
	}
}

func TestChangedChecksReferenceFileLinksWithoutCharOrCommandLimits(t *testing.T) {
	dir, _ := repo(t)
	writeFile(t, filepath.Join(dir, "idea-loop", ".claude-plugin", "plugin.json"), `{"name":"idea-loop"}`)
	writeFile(t, filepath.Join(dir, "outside.md"), "# outside\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base plugin")
	git(t, dir, "branch", "-f", "base", "HEAD")

	ref := filepath.Join(dir, "idea-loop", "skills", "a", "references", "doc.md")
	writeFile(t, ref, "# Doc\n\n[bad](nope.md) and [out](../../../../outside.md) and `gh pr list`\n"+strings.Repeat("字", 5000)+"\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "add ref")
	t.Chdir(dir)

	out, errs, code := runWith(t, "", nil, "spec", "skill-lint", "--changed", "base")
	if code != 1 || errs != "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	for _, want := range []string{
		"idea-loop/skills/a/references/doc.md:3 断链 nope.md",
		"idea-loop/skills/a/references/doc.md:3 链接越出插件根目录 ../../../../outside.md",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	for _, not := range []string{"主体", "行内命令", "frontmatter"} {
		if strings.Contains(out, not) {
			t.Errorf("reference file should not report %q: %q", not, out)
		}
	}
}

func TestBacktickRelativePathEscapingPluginRoot(t *testing.T) {
	w := newWorkspace(t)
	// Mark w.root as a git repository root so repo-root relative paths resolve against it.
	writeFile(t, filepath.Join(w.root, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(w.root, "dyna", "internal", "seo", "og", "og.go"), "package og\n")
	writeFile(t, filepath.Join(w.root, "scripts", "no-project-leak.test.mjs"), "// test\n")
	writeFile(t, filepath.Join(w.root, "docs", "guide.md"), "# guide\n")
	writeFile(t, filepath.Join(w.root, ".tmp", "scratch.txt"), "tmp\n")
	writeFile(t, filepath.Join(w.root, ".github", "workflows", "ci.yml"), "name: ci\n")
	writeFile(t, filepath.Join(w.root, "README.md"), "# repo\n")

	refDir := filepath.Join(w.ideaLoop, "skills", "og", "references")
	writeFile(t, filepath.Join(refDir, "ok.md"), "# ok\n")
	refFile := filepath.Join(refDir, "layouts.md")

	// Positive cases: repo-root concrete file and explicit upward ../ escape
	writeFile(t, refFile, strings.Join([]string{
		"# Layouts",
		"范围写在 `dyna/internal/seo/og/og.go` 的变量 `titleSize`。",
		"显式向上逃逸 `../../../../docs/guide.md` 与 `../scripts/no-project-leak.test.mjs`。",
		"合法插件内路径 `ok.md`、`references/ok.md`。",
		"豁免的通用目录 `.tmp/`、`docs/`、`scripts/`、`.github/workflows/`、`dyna/`。",
		"豁免的裸文件名 `README.md` 与不存在的路径 `foo/bar/nonexistent.go`。",
		"```",
		"代码块内 `dyna/internal/seo/og/og.go` 和 `../../../../docs/guide.md` 不报",
		"```",
		"~~~",
		"波浪代码块内 `dyna/internal/seo/og/og.go` 不报",
		"~~~",
	}, "\n")+"\n")

	out, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", refFile)
	if code != 1 || errs != "" {
		t.Fatalf("backtick escape: %d %q %q", code, out, errs)
	}
	for _, want := range []string{
		refFile + ":2 反引号路径越出插件根目录 dyna/internal/seo/og/og.go",
		refFile + ":3 反引号路径越出插件根目录 ../../../../docs/guide.md",
		refFile + ":3 反引号路径越出插件根目录 ../scripts/no-project-leak.test.mjs",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	for _, not := range []string{"ok.md", ".tmp/", ".github/workflows/", "README.md", "nonexistent.go", ":4 ", ":5 ", ":6 ", ":8 ", ":11 "} {
		if strings.Contains(out, not) {
			t.Errorf("unexpected %q in %q", not, out)
		}
	}
	if herr, hcode := w.hook(t, refFile); hcode != 2 || !strings.Contains(herr, "dyna/internal/seo/og/og.go") {
		t.Fatalf("hook backtick escape: %d %q", hcode, herr)
	}

	// Same check applies to SKILL.md and agents/*.md inside plugin
	skillMD := filepath.Join(w.ideaLoop, "skills", "og", "SKILL.md")
	writeFile(t, skillMD, "---\nname: og\ndescription: og\n---\n看 `dyna/internal/seo/og/og.go`。\n")
	if herr, hcode := w.hook(t, skillMD); hcode != 2 || !strings.Contains(herr, "dyna/internal/seo/og/og.go") {
		t.Fatalf("hook SKILL.md backtick escape: %d %q", hcode, herr)
	}

	agentMD := filepath.Join(w.ideaLoop, "agents", "worker.md")
	writeFile(t, agentMD, "---\nname: worker\ndescription: worker\n---\n看 `dyna/internal/seo/og/og.go`。\n")
	if herr, hcode := w.hook(t, agentMD); hcode != 2 || !strings.Contains(herr, "dyna/internal/seo/og/og.go") {
		t.Fatalf("hook agent backtick escape: %d %q", hcode, herr)
	}

	// Maintenance doc (root AGENTS.md) is exempt from plugin-root backtick escape check
	agentsMD := filepath.Join(w.root, "AGENTS.md")
	writeFile(t, agentsMD, "# Root\n\nSee `dyna/internal/seo/og/og.go`.\n")
	out, errs, code = runWith(t, "", w.env(), "spec", "skill-lint", agentsMD)
	if code != 0 || errs != "" {
		t.Fatalf("root AGENTS.md should not trigger backtick plugin escape: %d %q %q", code, out, errs)
	}
}

func TestReferenceFilesAreCheckedForBrokenLinksAndNothingElse(t *testing.T) {
	w := newWorkspace(t)
	refDir := filepath.Join(w.ideaLoop, "skills", "x", "references")
	writeFile(t, filepath.Join(refDir, "ok.md"), "# ok\n")
	ref := filepath.Join(refDir, "a.md")
	long := strings.Repeat("字", 9000) + "\n先跑 `gh pr list`\n"
	writeFile(t, ref, long+"[ok](ok.md) [sibling skill](../../x/SKILL.md) [tpl](sub/<文件>.md) [home](../projects/<名字>/memory/MEMORY.md)\n")
	writeFile(t, filepath.Join(w.ideaLoop, "skills", "x", "SKILL.md"), skillText(10))
	if out, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", ref); code != 0 || errs != "" || out != "ok: 查了 1 份文件\n" {
		t.Fatalf("a long reference with a host command and good links or placeholders is clean: %d %q %q", code, out, errs)
	}

	writeFile(t, ref, long+"[gone](renamed.md)\n")
	out, errs, code := runWith(t, "", w.env(), "spec", "skill-lint", ref)
	if code != 1 || errs != "" || !strings.Contains(out, ref+":3 断链 renamed.md（目标不存在）") {
		t.Fatalf("a broken link in a skill reference: %d %q %q", code, out, errs)
	}
	if herr, hcode := w.hook(t, ref); hcode != 2 || !strings.Contains(herr, "renamed.md") {
		t.Fatalf("the hook reports it too: %d %q", hcode, herr)
	}

	for _, f := range []string{
		filepath.Join(w.ideaLoop, "references", "conventions.md"),
		filepath.Join(w.ideaLoop, "skills", "x", "SKILL-MECHANICS.md"),
		filepath.Join(w.ideaLoop, "skills", "x", "references", "deep", "b.md"),
		filepath.Join(w.ideaLoop, "agents", "a.md"),
		filepath.Join(w.home, "projects", "demo", "skills", "x", "references", "c.md"),
	} {
		writeFile(t, f, "[gone](nope.md)\n")
		if out, _, code := runWith(t, "", w.env(), "spec", "skill-lint", f); code != 1 || !strings.Contains(out, "断链 nope.md") {
			t.Errorf("%s: %d %q", f, code, out)
		}
	}
	for _, f := range []string{
		filepath.Join(w.ideaLoop, "docs", "references", "d.md"),
		filepath.Join(w.home, "projects", "demo", "docs", "references", "e.md"),
		filepath.Join(w.root, "elsewhere", "skills", "x", "references", "f.md"),
	} {
		writeFile(t, f, "[gone](nope.md)\n")
		if out, _, code := runWith(t, "", w.env(), "spec", "skill-lint", f); code != 0 || out != "ok: 查了 0 份文件\n" {
			t.Errorf("%s is out of scope: %d %q", f, code, out)
		}
	}
}

func TestChangedLooksAtTheLinksOfTheWholeTreeOnlyWhenTheBranchRemovesOrMovesAFile(t *testing.T) {
	dir, _ := repo(t)
	refs := filepath.Join("idea-loop", "skills", "a", "references")
	writeFile(t, filepath.Join(dir, "idea-loop", ".claude-plugin", "plugin.json"), `{"name":"idea-loop"}`)
	writeFile(t, filepath.Join(dir, refs, "target.md"), "# target\n")
	writeFile(t, filepath.Join(dir, refs, "pointer.md"), "see [target](target.md)\n")
	writeFile(t, filepath.Join(dir, "idea-loop", "skills", "stale", "SKILL.md"), skillText(4800))
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base work")
	git(t, dir, "branch", "-f", "base", "HEAD")
	t.Chdir(dir)

	writeFile(t, filepath.Join(dir, refs, "new.md"), "# new\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "add")
	if out, errs, code := runWith(t, "", nil, "spec", "skill-lint", "--changed", "base"); code != 0 || errs != "" || out != "ok: 查了 1 份文件\n" {
		t.Fatalf("%d %q %q", code, out, errs)
	}

	git(t, dir, "mv", filepath.Join(refs, "target.md"), filepath.Join(refs, "moved.md"))
	git(t, dir, "commit", "-q", "-m", "move")
	out, errs, code := runWith(t, "", nil, "spec", "skill-lint", "--changed", "base")
	if code != 1 || errs != "" || !strings.Contains(out, filepath.ToSlash(filepath.Join(refs, "pointer.md"))+":1 断链 target.md") {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if strings.Contains(out, "stale") {
		t.Errorf("an untouched file is looked at for its links only: %q", out)
	}

	writeFile(t, filepath.Join(dir, refs, "pointer.md"), "see [target](moved.md)\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "fix pointer")
	if out, errs, code := runWith(t, "", nil, "spec", "skill-lint", "--changed", "base"); code != 0 || errs != "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
}
