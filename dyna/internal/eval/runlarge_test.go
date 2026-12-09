package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/pr"
)

const runLargeFakeClaude = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
fs.appendFileSync(process.env.FAKE_LOG, (pd ? 'worker' : 'judge') + '\n');
const emit = (o) => process.stdout.write(JSON.stringify({ session_id: 'fake-session', ...o }) + '\n');
const markOf = (mark, key, fallback) => { const m = new RegExp('^' + key + ': (.*)$', 'm').exec(mark); return m ? Number(m[1]) : fallback; };
let opts = {};
const result = (text) => emit({ type: 'result', result: text, total_cost_usd: opts.cost ?? 0.25, num_turns: 1, duration_ms: opts.duration ?? 5, modelUsage: { fake: opts.output == null ? {} : { outputTokens: opts.output } } });
if (pd) {
  const mark = fs.readFileSync(path.join(pd, 'MARK'), 'utf8');
  opts = { cost: markOf(mark, 'cost'), duration: markOf(mark, 'duration'), output: markOf(mark, 'output') };
  for (let i = 0; i < markOf(mark, 'turns', 0); i++) emit({ type: 'assistant', parent_tool_use_id: null, message: { id: 'r' + i, model: 'fake', usage: { input_tokens: 10, output_tokens: 1 }, content: [] } });
  const m = /^(agent)?reply: (.*)$/m.exec(mark);
  const text = m ? m[2] : 'nothing';
  for (const u of mark.matchAll(/^skill: (.*)$/gm)) emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: 'u' + u.index, name: 'Skill', input: { skill: u[1] } }] } });
  if (m && m[1]) emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: 't0', name: 'Agent', input: {} }] } });
  fs.mkdirSync('docs', { recursive: true });
  fs.writeFileSync('docs/out.md', text);
  result(text);
} else {
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const ans = (s) => (s.includes('FIXED') ? '是' : '否');
  result(JSON.stringify({ A: { answer: ans(a), cite: 'fake cite A' }, B: { answer: ans(b), cite: 'fake cite B' } }));
}
`

const runLargeFakeCodex = `#!/usr/bin/env node
const fs = require('node:fs');
const args = process.argv.slice(2);
const prompt = args[args.length - 1] === '-' ? fs.readFileSync(0, 'utf8') : args[args.length - 1];
fs.appendFileSync(process.env.FAKE_LOG, 'judge\n');
const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
const ans = (s) => (s.includes('FIXED') ? '是' : '否');
const said = JSON.stringify({ A: { answer: ans(a), cite: 'fake cite A' }, B: { answer: ans(b), cite: 'fake cite B' } }) + '\n';
fs.writeFileSync(args[args.indexOf('-o') + 1], said);
process.stdout.write(said);
`

type runLargeEnv struct {
	root  string
	wt    string
	bin   string
	codex string
	log   string
	out   string
}

type runLargeSetupOpts struct {
	before     string
	after      string
	cases      map[string]map[string]any
	afterFiles map[string]string
}

func setupRunLarge(t *testing.T, o runLargeSetupOpts) runLargeEnv {
	t.Helper()
	if o.before == "" {
		o.before = "reply: plain"
	}
	if o.after == "" {
		o.after = "reply: FIXED"
	}
	if o.cases == nil {
		o.cases = map[string]map[string]any{"demo-case": {}}
	}
	root := t.TempDir()
	wt := filepath.Join(root, "wt")
	_ = os.MkdirAll(filepath.Join(wt, "idea-loop"), 0o755)
	_ = os.WriteFile(filepath.Join(wt, "README.md"), []byte("project at the decision commit\n"), 0o644)
	_ = os.WriteFile(filepath.Join(wt, "idea-loop", "MARK"), []byte(o.before), 0o644)
	commit := commitAll(t, wt)
	if _, err := gitCmd(wt, "branch", "base-point"); err != nil {
		t.Fatal(err)
	}
	for name, over := range o.cases {
		dir := filepath.Join(wt, "idea-loop", "evals", "retro", "cases", name)
		_ = os.MkdirAll(dir, 0o755)
		cm := map[string]any{
			"commit":     commit,
			"prompt":     "/idea-loop:some-skill 把这件事摆给我",
			"stop_at":    "摆出决定题、等人回答的那一刻",
			"question":   "摆出的题里，有没有用一句话讲清其中一个机制？",
			"quote":      "二者的区别能跟我讲一下吗？",
			"size":       "small",
			"size_basis": "只驱动 some-skill 一个 skill",
		}
		for k, v := range over {
			cm[k] = v
		}
		_ = writeJSONFile(filepath.Join(dir, "case.json"), cm)
		_ = os.WriteFile(filepath.Join(dir, "annotations.md"), []byte("# case\n"), 0o644)
	}
	_ = os.WriteFile(filepath.Join(wt, "idea-loop", "MARK"), []byte(o.after), 0o644)
	for rel, text := range o.afterFiles {
		p := filepath.Join(wt, "idea-loop", filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(text), 0o644)
	}
	_, _ = gitCmd(wt, "add", "-A")
	_, _ = gitCmd(wt, "commit", "-q", "-m", "the rule change")

	bin := filepath.Join(root, "fake-claude")
	_ = os.WriteFile(bin, []byte(runLargeFakeClaude), 0o755)
	codex := filepath.Join(root, "fake-codex")
	_ = os.WriteFile(codex, []byte(runLargeFakeCodex), 0o755)
	logFile := filepath.Join(root, "calls.log")
	_ = os.WriteFile(logFile, nil, 0o644)
	return runLargeEnv{root: root, wt: wt, bin: bin, codex: codex, log: logFile, out: filepath.Join(root, "out")}
}

func runLargeCLI(t *testing.T, env runLargeEnv, withCodex bool, extraArgs ...string) cliResult {
	t.Helper()
	childEnv := os.Environ()
	childEnv = setEnvVar(childEnv, "RETRO_CLAUDE_BIN", env.bin)
	childEnv = setEnvVar(childEnv, "FAKE_LOG", env.log)
	childEnv = setEnvVar(childEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
	if withCodex {
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_BIN", env.codex)
	} else {
		var filtered []string
		for _, kv := range childEnv {
			if !strings.HasPrefix(kv, "RETRO_CODEX_BIN=") {
				filtered = append(filtered, kv)
			}
		}
		childEnv = filtered
	}
	args := append([]string{"eval", "replay"}, extraArgs...)
	res := execDyna(t, childEnv, args...)
	b, _ := os.ReadFile(env.log)
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" {
			res.calls = append(res.calls, l)
		}
	}
	return res
}

func runLargeBaseArgs(env runLargeEnv, prNum int, extra ...string) []string {
	args := []string{"--worktree", env.wt, "--base", "base-point", "--out", env.out, "--timeout-min", "1"}
	if prNum > 0 {
		args = append(args, "--pr", strconv.Itoa(prNum))
	}
	return append(args, extra...)
}

func TestRetroRunLarge(t *testing.T) {
	t.Parallel()
	bigCase := map[string]map[string]any{"big-case": {"size": "large", "size_basis": "起插件 agent"}}
	demoSkill := map[string]string{"skills/engineering/demo/SKILL.md": "# demo\n"}

	t.Run("--run-large runs a large case in the daytime: three sessions, exit 0, a settled replay entry, no push, no result line", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{after: "agentreply: FIXED", cases: bigCase})
		r := runLargeCLI(t, e, true, append([]string{"--case", "big-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if r.code != 0 {
			t.Fatalf("%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		sorted := append([]string(nil), r.calls...)
		sort.Strings(sorted)
		if !reflect.DeepEqual(sorted, []string{"judge", "worker", "worker"}) {
			t.Fatalf("calls: %v", r.calls)
		}
		entryBytes, _ := os.ReadFile(ReviewLoopPath(e.wt, 12))
		entry := string(entryBytes)
		entries, err := pr.ParseLoop(entry)
		if err != nil || len(entries) != 1 || entries[0].Kind != "replay" || entries[0].Round != 1 || !entries[0].Settled || len(pr.Unsettled(entries)) != 0 {
			t.Fatalf("loop check: err=%v entries=%+v", err, entries)
		}
		if !strings.Contains(entry, "big-case") || !strings.Contains(entry, "当场跑完") || !strings.Contains(entry, "评委：Codex") || regexp.MustCompile(`夜间|队列`).MatchString(entry) {
			t.Fatalf("entry: %s", entry)
		}
		if !strings.Contains(r.stdout, ReviewLoopPath(e.wt, 12)) || regexp.MustCompile(`回放结果|推送`).MatchString(r.stdout) {
			t.Fatalf("stdout: %s", r.stdout)
		}
	})

	t.Run("--run-large with --cases a,b runs both and writes one entry for the PR", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{cases: map[string]map[string]any{"demo-case": {}, "other-case": {}}})
		r := runLargeCLI(t, e, true, append([]string{"--cases", "demo-case,other-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if r.code != 0 || len(r.calls) != 6 {
			t.Fatalf("%d calls=%d\n%s", r.code, len(r.calls), r.stdout)
		}
		eb, _ := os.ReadFile(ReviewLoopPath(e.wt, 12))
		if !strings.Contains(string(eb), "`demo-case`：过") || !strings.Contains(string(eb), "`other-case`：过") {
			t.Fatalf("entry: %s", string(eb))
		}
	})

	t.Run("results go after what the review loop file already holds, which is left as it was", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{})
		loopFile := ReviewLoopPath(e.wt, 12)
		_ = os.MkdirAll(filepath.Dir(loopFile), 0o755)
		existing := "# PR #12 的 review loop\n\n<!-- idea-loop-entry {\"kind\":\"pause\",\"round\":1} -->\n## 第 1 次停下 · 落地 1 张\n…\n"
		_ = os.WriteFile(loopFile, []byte(existing), 0o644)
		r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if r.code != 0 {
			t.Fatalf("%d", r.code)
		}
		eb, _ := os.ReadFile(loopFile)
		if !strings.HasPrefix(string(eb), strings.TrimRight(existing, "\n")) {
			t.Fatalf("existing overwritten")
		}
		ent, _ := pr.ParseLoop(string(eb))
		if len(ent) != 2 || ent[0].Kind != "pause" || ent[1].Kind != "replay" {
			t.Fatalf("ent: %+v", ent)
		}
	})

	t.Run("--run-large where the change did not fix it: exit 1, the entry is left unsettled for the human", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{after: "reply: plain"})
		r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if r.code != 1 {
			t.Fatalf("expected 1, got %d", r.code)
		}
		eb, _ := os.ReadFile(ReviewLoopPath(e.wt, 12))
		ent, _ := pr.ParseLoop(string(eb))
		if len(pr.Unsettled(ent)) != 1 || !strings.Contains(string(eb), "仍然答「否」") || regexp.MustCompile(`夜间|队列`).MatchString(string(eb)) {
			t.Fatalf("entry: %s", string(eb))
		}
	})

	t.Run("--run-large: no --pr, no case name, a case that is missing or malformed: exit 2 before any session starts", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{})
		if r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 0)...)...); r.code != 2 || !strings.Contains(r.stderr, "--pr") {
			t.Fatalf("no --pr: %d %s", r.code, r.stderr)
		}
		if r := runLargeCLI(t, e, true, append([]string{"--run-large"}, runLargeBaseArgs(e, 12)...)...); r.code != 2 {
			t.Fatalf("no case: %d", r.code)
		}
		if r := runLargeCLI(t, e, true, append([]string{"--cases", "demo-case,nope-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...); r.code != 2 || !strings.Contains(r.stderr, "nope-case") {
			t.Fatalf("missing case: %d %s", r.code, r.stderr)
		}
		cFile := filepath.Join(e.wt, "idea-loop", "evals", "retro", "cases", "demo-case", "case.json")
		cb, _ := os.ReadFile(cFile)
		var cm map[string]any
		_ = json.Unmarshal(cb, &cm)
		delete(cm, "question")
		_ = writeJSONFile(cFile, cm)
		if r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...); r.code != 2 || !strings.Contains(r.stderr, "question") || len(r.calls) != 0 {
			t.Fatalf("malformed: %d %s %v", r.code, r.stderr, r.calls)
		}
		if fileExists(ReviewLoopPath(e.wt, 12)) {
			t.Fatal("review loop file should not exist")
		}
	})

	t.Run("a large case without --run-large exits 3, starts nothing, and says the orchestrator runs it with --run-large --pr once the PR is open", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{cases: bigCase})
		r := runLargeCLI(t, e, true, "--case", "big-case", "--worktree", e.wt, "--base", "base-point", "--out", e.out)
		if r.code != 3 || len(r.calls) != 0 || !strings.Contains(r.stdout, "编排者在 PR 开出后用 --run-large --pr") || regexp.MustCompile(`夜间|队列`).MatchString(r.stdout) {
			t.Fatalf("%d calls=%v stdout=%s", r.code, r.calls, r.stdout)
		}
	})

	t.Run("--run-large runs a small case that starts an agent to the end: not stopped, not relabelled", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{after: "agentreply: FIXED"})
		r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if r.code != 0 || len(r.calls) != 3 {
			t.Fatalf("%d %v", r.code, r.calls)
		}
		cb, _ := os.ReadFile(filepath.Join(e.wt, "idea-loop", "evals", "retro", "cases", "demo-case", "case.json"))
		var cm map[string]any
		_ = json.Unmarshal(cb, &cm)
		if cm["size"] != "small" || cm["size_basis"] != "只驱动 some-skill 一个 skill" {
			t.Fatalf("relabelled unexpectedly: %+v", cm)
		}
	})

	t.Run("--run-large times out after 45 minutes unless --timeout-min says otherwise; the plain --case keeps 20", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{})
		base := []string{"--case", "demo-case", "--worktree", e.wt, "--base", "base-point", "--out", e.out}
		if r := runLargeCLI(t, e, true, append(append([]string(nil), base...), "--run-large", "--pr", "12")...); !strings.Contains(r.stdout, "超时 45 分钟") {
			t.Fatalf("default 45: %s", r.stdout)
		}
		if r := runLargeCLI(t, e, true, append(append([]string(nil), base...), "--run-large", "--pr", "12", "--timeout-min", "7")...); !strings.Contains(r.stdout, "超时 7 分钟") {
			t.Fatalf("explicit 7: %s", r.stdout)
		}
		if r := runLargeCLI(t, e, true, append(append([]string(nil), base...), "--run-large", "--pr", "12", "--timeout-min", "0.5")...); r.code != 0 || !strings.Contains(r.stdout, "超时 0.5 分钟") || !strings.Contains(r.stdout, "3×0.5 分钟") {
			t.Fatalf("explicit 0.5: code=%d stdout=%s stderr=%s", r.code, r.stdout, r.stderr)
		}
		if r := runLargeCLI(t, e, true, base...); strings.Contains(r.stdout, "超时 45 分钟") {
			t.Fatalf("plain case should not mention 45: %s", r.stdout)
		}
	})

	t.Run("--run-large says up front how many cases, how long at most and what it expects to spend", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{cases: map[string]map[string]any{"demo-case": {}, "other-case": {}}})
		r := runLargeCLI(t, e, true, append([]string{"--cases", "demo-case,other-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if !strings.Contains(r.stdout, "2 个用例") || !regexp.MustCompile(`预计花费约 \$\d+\.\d\d–\$\d+\.\d\d`).MatchString(r.stdout) {
			t.Fatalf("stdout: %s", r.stdout)
		}
	})

	t.Run("--run-large takes the review loop file's worktree from --repo when --worktree is not given", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{})
		r := runLargeCLI(t, e, true,
			"--case", "demo-case", "--run-large", "--pr", "12",
			"--repo", e.wt, "--after-plugin", filepath.Join(e.wt, "idea-loop"),
			"--cases-root", filepath.Join(e.wt, "idea-loop", "evals", "retro"),
			"--base", "base-point", "--out", e.out, "--timeout-min", "1")
		if r.code != 0 || !fileExists(ReviewLoopPath(e.wt, 12)) {
			t.Fatalf("%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("--queue, --enqueue, --notify and the options that went with them are unknown arguments: exit 2, no session, nothing written", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{})
		for _, badArgs := range [][]string{
			{"--queue"}, {"--enqueue", "--pr", "12", "--cases", "demo-case"}, {"--notify", "x"},
			{"--now", "2026-10-23T01:07:00"}, {"--queue-dir", "/tmp/x"}, {"--session", "local_x"}, {"--slug", "owner/proj"},
			append([]string{"--case", "demo-case", "--run-large", "--queue"}, runLargeBaseArgs(e, 12)...),
		} {
			if r := runLargeCLI(t, e, true, badArgs...); r.code != 2 || !regexp.MustCompile(`(?i)unknown flag|unknown argument`).MatchString(r.stderr) {
				t.Errorf("%v: code=%d stderr=%s", badArgs, r.code, r.stderr)
			}
		}
		if b, _ := os.ReadFile(e.log); len(b) != 0 || fileExists(ReviewLoopPath(e.wt, 12)) {
			t.Fatal("unknown args must start no sessions or write loop file")
		}
	})

	t.Run("single-case use from the fixed path: --worktree stands for repo, plugin and cases root together", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{})
		r := runLargeCLI(t, e, true, "--case", "demo-case", "--worktree", e.wt, "--base", "base-point", "--out", e.out, "--timeout-min", "1")
		if r.code != 0 || !strings.Contains(r.stdout, "过") {
			t.Fatalf("%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("--run-large: the rule change touched a skill and the run called it -> pass, and the entry says what was hit", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{after: "reply: FIXED\nskill: idea-loop:demo", afterFiles: demoSkill})
		if r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...); r.code != 0 {
			t.Fatalf("%d\n%s", r.code, r.stdout)
		}
		eb, _ := os.ReadFile(ReviewLoopPath(e.wt, 12))
		ent, _ := pr.ParseLoop(string(eb))
		if !strings.Contains(string(eb), "改动核对：用上了（调了 skill idea-loop:demo）") || len(pr.Unsettled(ent)) != 0 {
			t.Fatalf("entry: %s", string(eb))
		}
	})

	t.Run(`--run-large: the run did not use the changed skill -> "用例没测到改动", exit 1, listed like any case that did not pass, three ways to handle it`, func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{after: "reply: FIXED", afterFiles: demoSkill})
		r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if r.code != 1 || !strings.Contains(r.stdout, "0/1 个用例过") {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
		eb, _ := os.ReadFile(ReviewLoopPath(e.wt, 12))
		entry := string(eb)
		ent, _ := pr.ParseLoop(entry)
		if !strings.Contains(entry, "`demo-case`：用例没测到改动") || !strings.Contains(entry, "改动核对：没用上") || !strings.Contains(entry, "评委：Codex") || !strings.Contains(entry, "改前：否") || !strings.Contains(entry, "**要你决定**：`demo-case` 没过") || !regexp.MustCompile(`- A：[\s\S]*- B：[\s\S]*- C：`).MatchString(entry) || len(pr.Unsettled(ent)) != 1 {
			t.Fatalf("entry: %s", entry)
		}
	})

	t.Run("--run-large: a change that touched only scripts is n/a for the check and the judge decides", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{})
		r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if r.code != 0 {
			t.Fatalf("%d\n%s", r.code, r.stdout)
		}
		if b, _ := os.ReadFile(ReviewLoopPath(e.wt, 12)); !strings.Contains(string(b), "改动核对：不适用") {
			t.Fatalf("entry: %s", string(b))
		}
	})

	t.Run("a stand-in claude without RETRO_CODEX_BIN never reaches a Codex: the stand-in judges, --run-large too", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{})
		r := runLargeCLI(t, e, false, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...)
		if r.code != 0 || !strings.Contains(r.stdout, "没找到 Codex，评委用 Claude") {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
		if b, _ := os.ReadFile(ReviewLoopPath(e.wt, 12)); !strings.Contains(string(b), "评委：Claude") {
			t.Fatalf("entry: %s", string(b))
		}
	})

	t.Run("--run-large: the entry has the efficiency line: pre-change no -> only the post-change numbers and the note that the pre-change run failed", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{before: "reply: plain\nturns: 6\ncost: 0.50", after: "reply: FIXED\nturns: 4\ncost: 0.30\nduration: 61000\noutput: 700"})
		if r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...); r.code != 0 {
			t.Fatalf("%d", r.code)
		}
		eb, _ := os.ReadFile(ReviewLoopPath(e.wt, 12))
		ent, _ := pr.ParseLoop(string(eb))
		if !strings.Contains(string(eb), "  - 效率：改前答否，是失败的运行，不比；改后：轮数 4；AI 干活 1 分 1 秒；输出 token 700；费用 $0.30；") || len(pr.Unsettled(ent)) != 0 {
			t.Fatalf("entry: %s", string(eb))
		}
	})

	t.Run("--run-large: both sides yes (a guard case): the entry has the two sides side by side with the difference", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{before: "reply: FIXED\nturns: 6\ncost: 0.50", after: "reply: FIXED\nturns: 4\ncost: 0.30", cases: map[string]map[string]any{"guard-case": {"guard": true}}})
		if r := runLargeCLI(t, e, true, append([]string{"--case", "guard-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...); r.code != 0 {
			t.Fatalf("%d", r.code)
		}
		if b, _ := os.ReadFile(ReviewLoopPath(e.wt, 12)); !regexp.MustCompile(`(?m)^  - 效率（改前 → 改后）：轮数 6 → 4（-2）；.*费用 \$0\.50 → \$0\.30（-\$0\.20）`).MatchString(string(b)) {
			t.Fatalf("entry: %s", string(b))
		}
	})

	t.Run("--run-large: the post-change run answered no: the entry marks its numbers as a failed run, and the exit code is 1 as before", func(t *testing.T) {
		t.Parallel()
		e := setupRunLarge(t, runLargeSetupOpts{after: "reply: plain\nturns: 4"})
		if r := runLargeCLI(t, e, true, append([]string{"--case", "demo-case", "--run-large"}, runLargeBaseArgs(e, 12)...)...); r.code != 1 {
			t.Fatalf("expected exit 1, got %d", r.code)
		}
		if b, _ := os.ReadFile(ReviewLoopPath(e.wt, 12)); !strings.Contains(string(b), "  - 效率：改后答否，是失败的运行，不比；改后（失败的运行）：轮数 4；") {
			t.Fatalf("entry: %s", string(b))
		}
	})
}
