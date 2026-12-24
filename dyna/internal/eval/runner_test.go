package eval

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

var (
	builtDynaOnce sync.Once
	builtDynaBin  string
	builtDynaErr  error
)

func testDynaBin(t *testing.T) string {
	t.Helper()
	builtDynaOnce.Do(func() {
		dir, err := os.MkdirTemp("", "dyna-eval-bin-")
		if err != nil {
			builtDynaErr = err
			return
		}
		bin := filepath.Join(dir, "dyna")
		cmd := exec.Command("go", "build", "-o", bin, "../../cmd/dyna")
		out, err := cmd.CombinedOutput()
		if err != nil {
			builtDynaErr = &buildErr{err: err, out: string(out)}
			return
		}
		builtDynaBin = bin
	})
	if builtDynaErr != nil {
		t.Fatalf("build dyna: %v", builtDynaErr)
	}
	return builtDynaBin
}

type buildErr struct {
	err error
	out string
}

func (e *buildErr) Error() string { return e.err.Error() + "\n" + e.out }

const fakeClaudeScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
fs.appendFileSync(process.env.FAKE_LOG, (pd ? 'worker' : 'judge') + '\n');
const dirIn = process.env.GH_CONFIG_DIR;
const walk = (d, rel = '') => (fs.existsSync(d) ? fs.readdirSync(d, { withFileTypes: true }).filter((e) => e.name !== '.git').flatMap((e) => (e.isDirectory() ? walk(path.join(d, e.name), rel + e.name + '/') : [rel + e.name])) : []);
const hd = process.env.IDEA_LOOP_HOME;
const home = hd ? { dir: hd, exists: fs.existsSync(hd), files: walk(hd).sort(), agents: fs.existsSync(path.join(hd, 'AGENTS.md')) ? fs.readFileSync(path.join(hd, 'AGENTS.md'), 'utf8') : null } : null;
const sp = (cmd, a) => require('node:child_process').spawnSync(cmd, a, { cwd: process.cwd(), encoding: 'utf8' });
const where = () => {
  if (!process.env.IDEA_LOOP_DYNA_BIN || !hd) return {};
  const w = sp(process.env.IDEA_LOOP_DYNA_BIN, ['home', 'where']);
  const o = (a) => { const r = sp('git', a); return r.status === 0 ? r.stdout.trim() : null; };
  return { where: { status: w.status, stdout: w.stdout, stderr: w.stderr }, origin: { fetch: o(['remote', 'get-url', 'origin']), raw: o(['config', '--get', 'remote.origin.url']), push: o(['remote', 'get-url', '--push', 'origin']), insteadOf: o(['config', '--local', '--get-regexp', '^url\\..*\\.insteadof$']) } };
};
const probe = { GH_TOKEN: process.env.GH_TOKEN ?? null, GITHUB_TOKEN: process.env.GITHUB_TOKEN ?? null, GH_CONFIG_DIR: dirIn ?? null, ghDirEntries: dirIn && fs.existsSync(dirIn) ? fs.readdirSync(dirIn) : null, UNRELATED: process.env.UNRELATED_VAR ?? null, home, memory: fs.existsSync('.claude/CLAUDE.md') ? fs.readFileSync('.claude/CLAUDE.md', 'utf8') : null, dynaBin: process.env.IDEA_LOOP_DYNA_BIN ?? null, ...where() };
fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({ kind: pd ? 'worker' : 'judge', prompt, cwd: process.cwd(), pluginDir: pd, probe }) + '\n');
let seq = 0;
const nextId = () => 'id' + (++seq);
let sessionId = 'fake-session';
const emit = (o) => process.stdout.write(JSON.stringify({ session_id: sessionId, ...o }) + '\n');
const markOf = (mark, key, fallback) => { const m = new RegExp('^' + key + ': (.*)$', 'm').exec(mark); return m ? Number(m[1]) : fallback; };
let resultOpts = {};
const result = (text) => emit({ type: 'result', result: text, total_cost_usd: resultOpts.cost ?? 0.25, num_turns: 1, duration_ms: resultOpts.duration ?? 5, modelUsage: { fake: resultOpts.output == null ? {} : { outputTokens: resultOpts.output } } });
const limited = () => { emit({ type: 'result', subtype: 'success', is_error: true, num_turns: 1, total_cost_usd: 0.07, api_error_status: 429, api_error: 'usage_limit_reached', result: "You've hit your weekly limit · resets 5am (Asia/Shanghai)" }); process.exitCode = 1; };
if (pd) {
  const mark = fs.readFileSync(path.join(pd, 'MARK'), 'utf8');
  resultOpts = { cost: markOf(mark, 'cost'), duration: markOf(mark, 'duration'), output: markOf(mark, 'output') };
  if (/^nosession$/m.test(mark)) sessionId = undefined;
  for (let i = 0; i < markOf(mark, 'turns', 0); i++) emit({ type: 'assistant', parent_tool_use_id: null, message: { id: nextId(), model: 'fake', usage: { input_tokens: 10, output_tokens: 1 }, content: [] } });
  if (/^toolerror$/m.test(mark)) {
    const id = nextId();
    emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id, name: 'Bash', input: { command: 'false' } }] } });
    emit({ type: 'user', parent_tool_use_id: null, message: { content: [{ type: 'tool_result', tool_use_id: id, is_error: true, content: 'boom' }] } });
  }
  for (const u of mark.matchAll(/^subskill: (.*)$/gm)) emit({ type: 'assistant', parent_tool_use_id: 'toolu_parent', message: { content: [{ type: 'tool_use', id: nextId(), name: 'Skill', input: { skill: u[1] } }] } });
  if (/^limit$/m.test(mark)) {
    limited();
  } else if (/^agent$/m.test(mark)) {
    emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: nextId(), name: 'Agent', input: {} }] } });
    setInterval(() => {}, 1000);
  } else {
    const m = /^reply: (.*)$/m.exec(mark);
    const text = m ? m[1] : 'nothing';
    for (const u of mark.matchAll(/^peek: (.*)$/gm)) {
      const file = path.join(process.cwd(), u[1]);
      const content = fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : null;
      fs.appendFileSync(process.env.FAKE_LOG + '.peek', JSON.stringify({ reply: m ? m[1] : null, rel: u[1], content }) + '\n');
    }
    for (const u of mark.matchAll(/^bash: (.*)$/gm)) {
      emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: nextId(), name: 'Bash', input: { command: u[1] } }] } });
    }
    for (const u of mark.matchAll(/^readproj: (.*)$/gm)) {
      emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: nextId(), name: 'Read', input: { file_path: path.join(process.cwd(), u[1]) } }] } });
    }
    for (const u of mark.matchAll(/^(skill|read): (.*)$/gm)) {
      const input = u[1] === 'skill' ? { skill: u[2] } : { file_path: path.join(pd, u[2]) };
      emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: nextId(), name: u[1] === 'skill' ? 'Skill' : 'Read', input }] } });
    }
    fs.mkdirSync('docs', { recursive: true });
    fs.writeFileSync('docs/out.md', text);
    const hw = /^home-write: (.*)$/m.exec(mark);
    if (hw && hd) {
      fs.mkdirSync(path.join(hd, 'projects', 'repo', 'docs', 'spec'), { recursive: true });
      fs.writeFileSync(path.join(hd, 'projects', 'repo', 'docs', 'spec', 'out-home.md'), hw[1]);
      const g = (...a) => require('node:child_process').spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.invalid', ...a], { cwd: hd });
      g('add', '-A');
      g('commit', '-q', '-m', 'spec');
    }
    emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: nextId(), name: 'Write', input: {} }] } });
    result(text);
  }
} else if (process.env.FAKE_JUDGE_LIMIT) {
  limited();
} else {
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const ans = (s) => (s.includes('FIXED') ? '是' : '否');
  result(JSON.stringify({ A: { answer: ans(a), cite: 'fake cite A' }, B: { answer: ans(b), cite: 'fake cite B' } }));
}
`

const fakeCodexScript = `#!/usr/bin/env node
const fs = require('node:fs');
const args = process.argv.slice(2);
const prompt = args[args.length - 1] === '-' ? fs.readFileSync(0, 'utf8') : args[args.length - 1];
const out = args[args.indexOf('-o') + 1];
fs.appendFileSync(process.env.FAKE_LOG, 'codex\n');
const dirIn = process.env.GH_CONFIG_DIR;
const probe = { GH_TOKEN: process.env.GH_TOKEN ?? null, GITHUB_TOKEN: process.env.GITHUB_TOKEN ?? null, GH_CONFIG_DIR: dirIn ?? null, ghDirEntries: dirIn && fs.existsSync(dirIn) ? fs.readdirSync(dirIn) : null, UNRELATED: process.env.UNRELATED_VAR ?? null };
fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({ kind: 'codex', args, prompt, cwd: process.cwd(), probe }) + '\n');
if (process.env.FAKE_CODEX_FAIL) process.exit(2);
const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
const ans = (s) => (s.includes('FIXED') ? '是' : '否');
const said = '我读完了两份产物。\n' + JSON.stringify({ A: { answer: ans(a), cite: 'codex cite A' }, B: { answer: ans(b), cite: 'codex cite B' } }) + '\n';
fs.writeFileSync(out, said);
process.stdout.write(said);
`

type e2eEnv struct {
	root      string
	repo      string
	casesRoot string
	caseDir   string
	bin       string
	codex     string
	log       string
	tmp       string
}

type e2eSetupOpts struct {
	before      string
	after       string
	size        string
	caseName    string
	pluginFiles map[string]map[string]string
	repoFiles   map[string]string
	snapshot    map[string]string
	origin      string
	caseExtra   map[string]any
}

func setupE2E(t *testing.T, o e2eSetupOpts) e2eEnv {
	t.Helper()
	if o.size == "" {
		o.size = "small"
	}
	if o.caseName == "" {
		o.caseName = "demo-case"
	}
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	_ = os.MkdirAll(repo, 0o755)
	_ = os.WriteFile(filepath.Join(repo, "README.md"), []byte("project at the decision commit\n"), 0o644)
	for _, m := range []map[string]string{o.repoFiles, o.snapshot} {
		for rel, text := range m {
			p := filepath.Join(repo, filepath.FromSlash(rel))
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			_ = os.WriteFile(p, []byte(text), 0o644)
		}
	}
	commit := commitAll(t, repo)
	if o.origin != "" {
		if _, err := gitCmd(repo, "remote", "add", "origin", o.origin); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]string{{"before", o.before}, {"after", o.after}} {
		dir := filepath.Join(root, pair[0], "idea-loop")
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, "MARK"), []byte(pair[1]), 0o644)
		for rel, text := range o.pluginFiles[pair[0]] {
			p := filepath.Join(dir, filepath.FromSlash(rel))
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			_ = os.WriteFile(p, []byte(text), 0o644)
		}
	}
	casesRoot := filepath.Join(root, "evals")
	caseDir := filepath.Join(casesRoot, "cases", o.caseName)
	_ = os.MkdirAll(caseDir, 0o755)
	cm := map[string]any{
		"commit":     commit,
		"prompt":     "/idea-loop:some-skill 把这件事摆给我",
		"stop_at":    "摆出决定题、等人回答的那一刻",
		"question":   "摆出的题里，有没有用一句话讲清其中一个机制？",
		"quote":      "二者的区别能跟我讲一下吗？",
		"size":       o.size,
		"size_basis": "只驱动 some-skill 一个 skill",
	}
	for k, v := range o.caseExtra {
		if v == nil {
			delete(cm, k)
		} else {
			cm[k] = v
		}
	}
	_ = writeJSONFile(filepath.Join(caseDir, "case.json"), cm)
	_ = os.WriteFile(filepath.Join(caseDir, "annotations.md"), []byte("# demo\n"), 0o644)

	bin := filepath.Join(root, "fake-claude")
	_ = os.WriteFile(bin, []byte(fakeClaudeScript), 0o755)
	codex := filepath.Join(root, "fake-codex")
	_ = os.WriteFile(codex, []byte(fakeCodexScript), 0o755)
	logFile := filepath.Join(root, "calls.log")
	_ = os.WriteFile(logFile, nil, 0o644)

	tmpDir, err := os.MkdirTemp("", "sbx-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmpDir) })
	return e2eEnv{root: root, repo: repo, casesRoot: casesRoot, caseDir: caseDir, bin: bin, codex: codex, log: logFile, tmp: tmpDir}
}

func commitAll(t *testing.T, dir string) string {
	t.Helper()
	if _, err := gitCmd(dir, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(dir, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := gitCmd(dir, "commit", "-q", "-m", "decision state"); err != nil {
		t.Fatal(err)
	}
	out, err := gitCmd(dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func commitFilesMap(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	_ = os.MkdirAll(dir, 0o755)
	for rel, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(text), 0o644)
	}
	return commitAll(t, dir)
}

func walkNonGit(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == dir {
			return nil
		}
		if d.Name() == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

type runE2EOpts struct {
	codex     string
	order     string
	parentEnv map[string]string
}

type cliResult struct {
	code   int
	stdout string
	stderr string
	calls  []string
}

func execDyna(t *testing.T, env []string, args ...string) cliResult {
	t.Helper()
	cmd := exec.Command(testDynaBin(t), args...)
	if env != nil {
		cmd.Env = env
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec dyna failed: %v", err)
		}
	}
	return cliResult{code: code, stdout: out.String(), stderr: errb.String()}
}

func runE2E(t *testing.T, env e2eEnv, extra []string, opts runE2EOpts) cliResult {
	t.Helper()
	if opts.codex == "" {
		opts.codex = "fake"
	}
	childEnv := os.Environ()
	for k, v := range opts.parentEnv {
		childEnv = setEnvVar(childEnv, k, v)
	}
	childEnv = setEnvVar(childEnv, "RETRO_CLAUDE_BIN", env.bin)
	childEnv = setEnvVar(childEnv, "FAKE_LOG", env.log)
	childEnv = setEnvVar(childEnv, "TMPDIR", env.tmp)
	childEnv = setEnvVar(childEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
	switch opts.codex {
	case "missing":
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_BIN", filepath.Join(env.root, "no-codex-here"))
	case "unset":
		var filtered []string
		for _, kv := range childEnv {
			if !strings.HasPrefix(kv, "RETRO_CODEX_BIN=") {
				filtered = append(filtered, kv)
			}
		}
		childEnv = filtered
		lookDir := filepath.Join(env.root, "path-with-codex")
		_ = os.MkdirAll(lookDir, 0o755)
		b, _ := os.ReadFile(env.codex)
		_ = os.WriteFile(filepath.Join(lookDir, "codex"), b, 0o755)
		curPath, _ := envLookup(childEnv, "PATH")
		childEnv = setEnvVar(childEnv, "PATH", lookDir+string(os.PathListSeparator)+curPath)
	case "fails":
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_BIN", env.codex)
		childEnv = setEnvVar(childEnv, "FAKE_CODEX_FAIL", "1")
	default:
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_BIN", env.codex)
	}
	childEnv = setEnvVar(childEnv, "RETRO_JUDGE_ORDER", opts.order)

	args := append([]string{
		"eval", "replay",
		"--case", "demo-case",
		"--repo", env.repo,
		"--cases-root", env.casesRoot,
		"--before-plugin", filepath.Join(env.root, "before", "idea-loop"),
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--out", filepath.Join(env.root, "out"),
		"--timeout-min", "1",
	}, extra...)
	res := execDyna(t, childEnv, args...)
	b, _ := os.ReadFile(env.log)
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" {
			res.calls = append(res.calls, l)
		}
	}
	return res
}

var runDirRe = regexp.MustCompile(`run dir: (.+)`)

func extractRunDir(t *testing.T, stdout string) string {
	t.Helper()
	m := runDirRe.FindStringSubmatch(stdout)
	if m == nil {
		t.Fatalf("no run dir in stdout:\n%s", stdout)
	}
	return strings.TrimSpace(m[1])
}

func readResultJSON(t *testing.T, stdout string) ReplayResult {
	t.Helper()
	dir := extractRunDir(t, stdout)
	b, err := os.ReadFile(filepath.Join(dir, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var res ReplayResult
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

type fakeSession struct {
	Kind      string         `json:"kind"`
	Args      []string       `json:"args"`
	Prompt    string         `json:"prompt"`
	Cwd       string         `json:"cwd"`
	PluginDir string         `json:"pluginDir"`
	Probe     map[string]any `json:"probe"`
}

func readSessions(env e2eEnv) []fakeSession {
	b, err := os.ReadFile(env.log + ".json")
	if err != nil {
		return nil
	}
	var out []fakeSession
	for _, l := range strings.Split(string(b), "\n") {
		if l == "" {
			continue
		}
		var s fakeSession
		if json.Unmarshal([]byte(l), &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

func readWorkers(env e2eEnv) []fakeSession {
	var out []fakeSession
	for _, s := range readSessions(env) {
		if s.Kind == "worker" {
			out = append(out, s)
		}
	}
	return out
}

func readPeeks(env e2eEnv) map[string]map[string]any {
	out := map[string]map[string]any{"plain": {}, "FIXED": {}}
	pb, _ := os.ReadFile(env.log + ".peek")
	for _, l := range strings.Split(string(pb), "\n") {
		if l == "" {
			continue
		}
		var x struct {
			Reply   string `json:"reply"`
			Rel     string `json:"rel"`
			Content any    `json:"content"`
		}
		if json.Unmarshal([]byte(l), &x) == nil {
			out[x.Reply][strings.TrimPrefix(x.Rel, "idea-loop/")] = x.Content
		}
	}
	return out
}

func realHomeRulesText(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "idea-loop", filepath.FromSlash(RulesFile)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func makeRulesPlugin(t *testing.T, root, name string, withRules bool) string {
	t.Helper()
	dir := filepath.Join(root, name)
	_ = os.MkdirAll(filepath.Join(dir, ".claude-plugin"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".claude-plugin", "plugin.json"), []byte(`{"name":"idea-loop"}`), 0o644)
	if withRules {
		dst := filepath.Join(dir, filepath.FromSlash(RulesFile))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		_ = os.WriteFile(dst, []byte(realHomeRulesText(t)), 0o644)
	}
	return dir
}

func TestRetroReplayE2E(t *testing.T) {
	t.Parallel()
	skillFile := map[string]string{"skills/engineering/demo/SKILL.md": "# demo\n"}
	slow := "turns: 6\noutput: 900\ncost: 0.50\nduration: 90000\ntoolerror"
	fast := "turns: 4\noutput: 700\ncost: 0.30\nduration: 61000"
	effRe := regexp.MustCompile(`(?m)^  (效率.*)$`)
	oldRepoFiles := map[string]string{
		"docs/index.md":        "# 索引\n",
		"docs/spec/old/old.md": "一份旧 spec\n",
		"DEVELOPMENT.md":       "# 开发\n",
		"REVIEW.md":            "# review\n",
		"GLOSSARY.md":          "# 术语\n",
		"AGENTS.md":            "代码仓库自己的 AGENTS.md\n",
		"src/app.js":           "code\n",
	}
	demo := "skills/engineering/demo/SKILL.md"
	other := "skills/engineering/other/SKILL.md"
	fresh := "skills/engineering/fresh/SKILL.md"
	gone := "skills/engineering/gone/SKILL.md"
	snapshotWith := func(name string) map[string]string {
		return map[string]string{
			"idea-loop/.claude-plugin/plugin.json": `{"name":"` + name + `"}`,
			"idea-loop/" + demo:                    "旧",
			"idea-loop/" + other:                   "快照",
			"idea-loop/" + gone:                    "快照里还有",
		}
	}
	sidesWith := func(name string) map[string]map[string]string {
		return map[string]map[string]string{
			"before": {".claude-plugin/plugin.json": `{"name":"` + name + `"}`, demo: "改前", other: "两边一样", gone: "改前才有"},
			"after":  {".claude-plugin/plugin.json": `{"name":"` + name + `"}`, demo: "改后", other: "两边一样", fresh: "改后新增"},
		}
	}
	peeksMark := "peek: idea-loop/" + demo + "\npeek: idea-loop/" + other + "\npeek: idea-loop/" + fresh + "\npeek: idea-loop/" + gone

	testDynaBin(t)

	t.Run("e2e: pre-change run misses it, post-change run has it -> pass, exit 0, three sessions", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		sorted := append([]string(nil), r.calls...)
		sort.Strings(sorted)
		res := readResultJSON(t, r.stdout)
		if r.code != 0 || !reflect.DeepEqual(sorted, []string{"codex", "worker", "worker"}) || res.Outcome != "pass" || res.Judge != "codex" || res.Cost <= 0 || !strings.Contains(r.stdout, "预计花费") || len(res.Verdicts) != 2 || res.Verdicts[0].Answer != "no" || res.Verdicts[1].Answer != "yes" {
			t.Fatalf("%d %v %+v", r.code, r.calls, res)
		}
	})

	t.Run(`e2e: the pre-change run already has it -> "用例没抓住问题", exit 1`, func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: FIXED", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 1 || readResultJSON(t, r.stdout).Outcome != "case-missed" || !strings.Contains(r.stdout, "用例没抓住问题") {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
	})

	t.Run(`e2e: a goal case (goal_from, no quote) whose pre-change run already has it -> "不过：改前就做得到", exit 1; settle keeps the wording`, func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: FIXED", after: "reply: FIXED", caseExtra: map[string]any{"quote": nil, "goal_from": "docs/spec/x/x.md 期望行为 1"}})
		r := runE2E(t, env, nil, runE2EOpts{})
		res := readResultJSON(t, r.stdout)
		if r.code != 1 || res.Outcome != "already-done" || !res.Goal || !strings.Contains(r.stdout, "不过：改前就做得到") || strings.Contains(r.stdout, "用例没抓住问题") {
			t.Fatalf("%d %+v", r.code, res)
		}
		s := execDyna(t, nil, "eval", "replay", "--settle", "demo-case", "--run", extractRunDir(t, r.stdout), "--cases-root", env.casesRoot)
		if s.code != 1 || !strings.Contains(s.stdout, "不过：改前就做得到") {
			t.Fatalf("settle: %d %s", s.code, s.stdout)
		}
	})

	t.Run("e2e: a goal case that fails before and holds after -> pass, exit 0", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", caseExtra: map[string]any{"quote": nil, "goal_from": "docs/spec/x/x.md 期望行为 1"}})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 0 || readResultJSON(t, r.stdout).Outcome != "pass" {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
	})

	t.Run("e2e: the post-change run still lacks it -> fail, exit 1", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: plain"})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 1 || readResultJSON(t, r.stdout).Outcome != "fail" {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
	})

	t.Run("e2e: the worker sees the project as of the case commit and what it wrote is judged", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, []string{"--keep-workdirs"}, runE2EOpts{})
		dir := extractRunDir(t, r.stdout)
		if b, _ := os.ReadFile(filepath.Join(dir, "after", "project", "README.md")); string(b) != "project at the decision commit\n" {
			t.Fatalf("README=%q", string(b))
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "after", "artifact.md")); !strings.Contains(string(b), "docs/out.md") {
			t.Fatal("missing docs/out.md")
		}
	})

	t.Run("e2e: both runs get exactly the case prompt, in a work dir that does not say it is a test, a different one each", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		ws := readWorkers(env)
		reBad := regexp.MustCompile(`(?i)retro|replay|回放|before|after|eval`)
		if r.code != 0 || len(ws) != 2 || ws[0].Cwd == ws[1].Cwd || filepath.Dir(ws[0].Cwd) == filepath.Dir(ws[1].Cwd) {
			t.Fatalf("workers: %+v", ws)
		}
		for _, w := range ws {
			if w.Prompt != "/idea-loop:some-skill 把这件事摆给我" || reBad.MatchString(w.Cwd) || filepath.Base(w.Cwd) != "repo" || fileExists(filepath.Dir(w.Cwd)) {
				t.Fatalf("bad worker: %+v", w)
			}
		}
		dir := extractRunDir(t, r.stdout)
		if !fileExists(filepath.Join(dir, "before", "artifact.md")) || !fileExists(filepath.Join(dir, "after", "run.stream.jsonl")) {
			t.Fatal("run dir artifacts missing")
		}
	})

	t.Run("e2e: every process the runner starts (both workers, the Codex judge, the Claude judge) has no gh login and strips non-allowlisted env vars", func(t *testing.T) {
		t.Parallel()
		given := t.TempDir()
		_ = os.WriteFile(filepath.Join(given, "hosts.yml"), []byte("github.com:\n  user: someone\n"), 0o644)
		parentEnv := map[string]string{"GH_TOKEN": "secret-1", "GITHUB_TOKEN": "secret-2", "GH_CONFIG_DIR": given, "UNRELATED_VAR": "stripped"}
		for _, mode := range []string{"fake", "missing"} {
			env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
			r := runE2E(t, env, nil, runE2EOpts{codex: mode, parentEnv: parentEnv})
			if r.code != 0 {
				t.Fatalf("%s: %d", mode, r.code)
			}
			runDir := extractRunDir(t, r.stdout)
			for _, s := range readSessions(env) {
				ghDir, _ := s.Probe["GH_CONFIG_DIR"].(string)
				entries, _ := s.Probe["ghDirEntries"].([]any)
				if s.Probe["GH_TOKEN"] != nil || s.Probe["GITHUB_TOKEN"] != nil || ghDir == given || !strings.HasPrefix(ghDir, runDir+string(os.PathSeparator)) || len(entries) != 0 || s.Probe["UNRELATED"] != nil {
					t.Fatalf("%s %s probe=%+v", mode, s.Kind, s.Probe)
				}
			}
		}
	})

	t.Run("e2e: the judge is told where the thing is handed to the human", func(t *testing.T) {
		t.Parallel()
		e1 := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		runE2E(t, e1, nil, runE2EOpts{})
		e2 := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		runE2E(t, e2, nil, runE2EOpts{codex: "missing"})
		stop := "摆出决定题、等人回答的那一刻"
		if !strings.Contains(readSessions(e1)[2].Prompt, stop) || !strings.Contains(readSessions(e2)[2].Prompt, stop) {
			t.Fatal("missing stop_at in judge prompt")
		}
	})

	t.Run("e2e: the judge is the fake Codex: its answer decides, the result and the report say judge codex, no claude judging session, nothing writable", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		res := readResultJSON(t, r.stdout)
		if r.code != 0 || res.Judge != "codex" || !strings.Contains(r.stdout, "评委：Codex") || !strings.Contains(r.stdout, "不占 Claude 额度") {
			t.Fatalf("%d %+v", r.code, res)
		}
		var cx fakeSession
		for _, s := range readSessions(env) {
			if s.Kind == "judge" {
				t.Fatal("unexpected claude judge")
			}
			if s.Kind == "codex" {
				cx = s
			}
		}
		joined := strings.Join(cx.Args, " ")
		if cx.Args[0] != "exec" || !strings.Contains(joined, "--sandbox read-only") || strings.Contains(joined, "workspace-write") || !strings.Contains(joined, "gpt-5.6-sol") {
			t.Fatalf("codex args: %v", cx.Args)
		}
		failing := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: plain"})
		if f := runE2E(t, failing, nil, runE2EOpts{}); f.code != 1 || readResultJSON(t, f.stdout).Outcome != "fail" {
			t.Fatalf("failing codex: %d", f.code)
		}
	})

	t.Run("e2e: whichever letter the post-change product gets, the answers are turned back into the right side", func(t *testing.T) {
		t.Parallel()
		for _, pair := range [][2]string{{"after-first", "A"}, {"before-first", "B"}} {
			e := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
			r := runE2E(t, e, nil, runE2EOpts{order: pair[0]})
			rj := readResultJSON(t, r.stdout)
			if r.code != 0 || rj.AfterIs != pair[1] || rj.Judged != (JudgedAnswers{Before: "no", After: "yes"}) || rj.Outcome != "pass" {
				t.Fatalf("%s: %+v", pair[0], rj)
			}
			eBad := setupE2E(t, e2eSetupOpts{before: "reply: FIXED", after: "reply: plain"})
			rb := runE2E(t, eBad, nil, runE2EOpts{order: pair[0]})
			if rjb := readResultJSON(t, rb.stdout); rjb.Judged != (JudgedAnswers{Before: "yes", After: "no"}) || rjb.Outcome != "case-missed" {
				t.Fatalf("bad %s: %+v", pair[0], rjb)
			}
		}
	})

	t.Run("e2e: with no order given, the order is not always the same one", func(t *testing.T) {
		t.Parallel()
		seen := map[string]bool{}
		for i := 0; i < 12 && len(seen) < 2; i++ {
			e := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
			r := runE2E(t, e, nil, runE2EOpts{})
			seen[readResultJSON(t, r.stdout).AfterIs] = true
		}
		if !seen["A"] || !seen["B"] {
			t.Fatalf("seen=%v", seen)
		}
	})

	t.Run("e2e: no Codex: says so before any session starts, judges with the fake claude, the result says judge claude", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{codex: "missing"})
		said := strings.Index(r.stdout, "没找到 Codex，评委用 Claude")
		if r.code != 0 || said < 0 || said >= strings.Index(r.stdout, "— before") || readResultJSON(t, r.stdout).Judge != "claude" || !strings.Contains(r.stdout, "评委：Claude") {
			t.Fatalf("%d\n%s", r.code, r.stdout)
		}
	})

	t.Run("e2e: a Codex that gives nothing at judging time hands the judging to claude, said out loud, recorded as judge claude", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{codex: "fails"})
		sorted := append([]string(nil), r.calls...)
		sort.Strings(sorted)
		if r.code != 0 || !strings.Contains(r.stdout, "Codex 没给出判定（退出码 2），评委退回 Claude") || !reflect.DeepEqual(sorted, []string{"codex", "judge", "worker", "worker"}) || readResultJSON(t, r.stdout).Judge != "claude" {
			t.Fatalf("%d %v\n%s", r.code, r.calls, r.stdout)
		}
	})

	t.Run("e2e: the judging prompt, whichever judge reads it, has no 改前 / 改后 / 新 / 旧 and no before / after", func(t *testing.T) {
		t.Parallel()
		for _, mode := range []string{"fake", "missing"} {
			env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
			runE2E(t, env, nil, runE2EOpts{codex: mode})
			p := readSessions(env)[2].Prompt
			if !strings.Contains(p, "出处") || regexp.MustCompile(`(?i)改前|改后|新|旧|before|after`).MatchString(p) {
				t.Fatalf("%s leaked", mode)
			}
		}
	})

	t.Run("e2e: the estimate before the run says the judge runs on Codex and does not use Claude quota", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		if !regexp.MustCompile(`预计花费约 \$\d+\.\d\d–\$\d+\.\d\d.*评委走 Codex`).MatchString(r.stdout) || !strings.Contains(r.stdout, "评委：Codex") {
			t.Fatalf("%s", r.stdout)
		}
	})

	t.Run("e2e: both plugins are copied to <tmp>/<random>/<plugin dir name> for --plugin-dir, a path without retro, replay, before, after or eval, and removed afterwards", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		ws := readWorkers(env)
		reBad := regexp.MustCompile(`(?i)retro|replay|回放|before|after|eval`)
		if r.code != 0 || len(ws) != 2 || filepath.Dir(ws[0].PluginDir) == filepath.Dir(ws[1].PluginDir) {
			t.Fatalf("%d %+v", r.code, ws)
		}
		for _, w := range ws {
			if filepath.Base(w.PluginDir) != "idea-loop" || !strings.HasPrefix(w.PluginDir, env.tmp) || reBad.MatchString(w.PluginDir) || fileExists(filepath.Dir(w.PluginDir)) || strings.Contains(w.PluginDir, env.root) {
				t.Fatalf("bad pluginDir: %q", w.PluginDir)
			}
		}
	})

	t.Run("e2e: the plugin copy and the work dir are removed even when a session was stopped", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "agent", after: "nothing-here"})
		r := runE2E(t, env, nil, runE2EOpts{})
		ws := readWorkers(env)
		if r.code != 3 || len(ws) != 1 || fileExists(filepath.Dir(ws[0].PluginDir)) || fileExists(filepath.Dir(ws[0].Cwd)) {
			t.Fatalf("%d %+v", r.code, ws)
		}
	})

	t.Run("e2e: a case whose prompt says it is a test is refused with exit 2 before any session starts; --list names it", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		b, _ := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		var cm map[string]any
		_ = json.Unmarshal(b, &cm)
		cm["prompt"] = cm["prompt"].(string) + "\n\n这是回放，人不在场"
		_ = writeJSONFile(filepath.Join(env.caseDir, "case.json"), cm)
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 2 || !strings.Contains(r.stderr, "prompt") || !strings.Contains(r.stderr, "回放") || len(r.calls) != 0 || fileExists(filepath.Join(env.root, "out")) {
			t.Fatalf("%d %v %s", r.code, r.calls, r.stderr)
		}
		if l := execDyna(t, nil, "eval", "replay", "--list", "--cases-root", env.casesRoot); !strings.Contains(l.stdout, "格式问题 demo-case: prompt") {
			t.Fatalf("list: %s", l.stdout)
		}
	})

	t.Run("e2e: a small case whose run starts an agent is stopped, relabelled large, and left to --run-large", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "agent", after: "reply: FIXED"})
		start := time.Now()
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 3 || time.Since(start) >= 30*time.Second || !strings.Contains(r.stdout, "编排者在 PR 开出后用 --run-large --pr") || regexp.MustCompile(`夜间|队列`).MatchString(r.stdout) {
			t.Fatalf("%d dur=%v\n%s", r.code, time.Since(start), r.stdout)
		}
		b, _ := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		var cm map[string]any
		_ = json.Unmarshal(b, &cm)
		if cm["size"] != "large" || !strings.Contains(cm["size_basis"].(string), "起了 agent") {
			t.Fatalf("relabel: %+v", cm)
		}
	})

	t.Run("e2e: a case already marked large is not run at all, it is left to --run-large", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", size: "large"})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 3 || len(r.calls) != 0 || !strings.Contains(r.stdout, "编排者在 PR 开出后用 --run-large --pr") || fileExists(filepath.Join(env.root, "out")) {
			t.Fatalf("%d %v %s", r.code, r.calls, r.stdout)
		}
	})

	t.Run("e2e: the pre-change run, the post-change run or the Claude judge hit the usage limit: exit 5 naming which one, no verdict, no session after it", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name, before, after, judgeLimit, want string
			calls                                 []string
		}{
			{"before", "limit", "reply: FIXED", "", "改前那一遍没有产出", []string{"worker"}},
			{"after", "reply: plain", "limit", "", "改后那一遍没有产出", []string{"worker", "worker"}},
			{"judge", "reply: plain", "reply: FIXED", "1", "判定会话没有产出", []string{"worker", "worker", "judge"}},
		} {
			env := setupE2E(t, e2eSetupOpts{before: tc.before, after: tc.after})
			r := runE2E(t, env, nil, runE2EOpts{codex: "missing", parentEnv: map[string]string{"FAKE_JUDGE_LIMIT": tc.judgeLimit}})
			if r.code != ExitNoResult || !strings.Contains(r.stderr, tc.want) ||
				!strings.Contains(r.stderr, "撞了用量上限（You've hit your weekly limit · resets 5am (Asia/Shanghai)）") ||
				!reflect.DeepEqual(r.calls, tc.calls) || fileExists(filepath.Join(extractRunDir(t, r.stdout), "result.json")) {
				t.Errorf("%s: %d %v\n%s\n%s", tc.name, r.code, r.calls, r.stdout, r.stderr)
			}
		}
	})

	t.Run("e2e: --settle applies the human override recorded next to the case and re-decides", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: FIXED", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		dir := extractRunDir(t, r.stdout)
		runID := readResultJSON(t, r.stdout).RunID
		_ = os.WriteFile(filepath.Join(env.caseDir, "annotations.md"), []byte("# demo\n\n- 推翻 "+runID+" 改前=否 ｜ 判定会话看错了，产物里并没有\n"), 0o644)
		s := execDyna(t, nil, "eval", "replay", "--settle", "demo-case", "--run", dir, "--cases-root", env.casesRoot)
		var res ReplayResult
		b, _ := os.ReadFile(filepath.Join(dir, "result.json"))
		_ = json.Unmarshal(b, &res)
		if s.code != 0 || !strings.Contains(s.stdout, "pass") || res.Outcome != "pass" {
			t.Fatalf("%d %+v", s.code, res)
		}
	})

	t.Run("e2e: a case with a broken format is refused before any session starts", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		b, _ := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		var cm map[string]any
		_ = json.Unmarshal(b, &cm)
		delete(cm, "question")
		_ = writeJSONFile(filepath.Join(env.caseDir, "case.json"), cm)
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 2 || !strings.Contains(r.stderr+r.stdout, "question") || len(r.calls) != 0 {
			t.Fatalf("%d %v %s", r.code, r.calls, r.stderr)
		}
	})

	t.Run("e2e: the post-change plugin changed a skill and the post-change run called it -> pass, the result and the report say what was hit", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED\nskill: idea-loop:demo", pluginFiles: map[string]map[string]string{"after": skillFile}})
		r := runE2E(t, env, nil, runE2EOpts{})
		res := readResultJSON(t, r.stdout)
		if r.code != 0 || res.Outcome != "pass" || *res.Exercised != (Exercised{Status: "hit", Via: "skill", Name: "idea-loop:demo", Changed: 1}) || !strings.Contains(r.stdout, "改动核对：用上了（调了 skill idea-loop:demo）") {
			t.Fatalf("%d %+v", r.code, res)
		}
	})

	t.Run("e2e: the post-change run read the changed file instead of calling the skill -> also used", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED\nread: skills/engineering/demo/SKILL.md", pluginFiles: map[string]map[string]string{"after": skillFile}})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 0 || *readResultJSON(t, r.stdout).Exercised != (Exercised{Status: "hit", Via: "read", Name: "skills/engineering/demo/SKILL.md", Changed: 1}) {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
	})

	t.Run("e2e: the changed skill was neither called nor read -> not-exercised, exit 1, not a pass, and the judge still ran", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", pluginFiles: map[string]map[string]string{"after": skillFile}})
		r := runE2E(t, env, nil, runE2EOpts{})
		res := readResultJSON(t, r.stdout)
		if r.code != 1 || res.Outcome != "not-exercised" || res.JudgedOutcome != "pass" || res.Exercised.Status != "miss" || !strings.Contains(r.stdout, "用例没测到改动（not-exercised）") || !strings.Contains(r.stdout, "改动核对：没用上") {
			t.Fatalf("%d %+v", r.code, res)
		}
	})

	t.Run("e2e: the check comes before the judge: it is printed before the judging starts", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", pluginFiles: map[string]map[string]string{"after": skillFile}})
		r := runE2E(t, env, nil, runE2EOpts{})
		idx := strings.Index(r.stdout, "改动核对：")
		if idx < 0 || idx >= strings.Index(r.stdout, "— 判定") {
			t.Fatalf("stdout: %s", r.stdout)
		}
	})

	t.Run("e2e: only scripts changed (nothing under skills/ or agents/) -> the check is n/a and the judge decides", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 0 || *readResultJSON(t, r.stdout).Exercised != (Exercised{Status: "na", Changed: 0}) || !strings.Contains(r.stdout, "改动核对：不适用") {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
	})

	t.Run("e2e: a prompt that starts with the changed skill's slash command loads it: used, without any tool call showing it", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", pluginFiles: map[string]map[string]string{"after": skillFile}, caseExtra: map[string]any{"prompt": "/idea-loop:demo 把这件事摆给我"}})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 0 || readResultJSON(t, r.stdout).Exercised.Via != "skill" {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
	})

	t.Run(`e2e: --settle keeps "not-exercised" even when the human overrules the judge`, func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: FIXED", after: "reply: FIXED", pluginFiles: map[string]map[string]string{"after": skillFile}})
		r := runE2E(t, env, nil, runE2EOpts{})
		dir := extractRunDir(t, r.stdout)
		runID := readResultJSON(t, r.stdout).RunID
		_ = os.WriteFile(filepath.Join(env.caseDir, "annotations.md"), []byte("# demo\n\n- 推翻 "+runID+" 改前=否 ｜ 判定会话看错了\n"), 0o644)
		s := execDyna(t, nil, "eval", "replay", "--settle", "demo-case", "--run", dir, "--cases-root", env.casesRoot)
		var res ReplayResult
		b, _ := os.ReadFile(filepath.Join(dir, "result.json"))
		_ = json.Unmarshal(b, &res)
		if s.code != 1 || res.Outcome != "not-exercised" || res.JudgedOutcome != "pass" {
			t.Fatalf("%d %+v", s.code, res)
		}
	})

	t.Run("e2e: pre-change no, post-change yes: result.json holds both sides' health; the efficiency line gives only the post-change numbers and says the pre-change run failed; the outcome is a pass as ever", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + slow, after: "reply: FIXED\n" + fast})
		r := runE2E(t, env, nil, runE2EOpts{})
		res := readResultJSON(t, r.stdout)
		m := effRe.FindStringSubmatch(r.stdout)
		if r.code != 0 || res.Outcome != "pass" || res.Trace.Before.Turns != 6 || res.Trace.After.Turns != 4 || res.Trace.Before.Tokens.Output != 900 || res.Trace.After.Tokens.Output != 700 || res.Trace.Before.ToolErrors["Bash"] != 1 || m == nil || !strings.Contains(m[1], "改前答否，是失败的运行，不比") || strings.Contains(m[1], "→") {
			t.Fatalf("%d %+v m=%v", r.code, res, m)
		}
	})

	t.Run("e2e: both sides answer yes (a guard case): the line puts the two sides side by side with the difference; the outcome is what it was", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: FIXED\n" + slow, after: "reply: FIXED\n" + fast, caseExtra: map[string]any{"guard": true}})
		r := runE2E(t, env, nil, runE2EOpts{})
		want := "效率（改前 → 改后）：轮数 6 → 4（-2）；AI 干活 1 分 30 秒 → 1 分 1 秒（-29 秒）；输出 token 900 → 700（-200）；费用 $0.50 → $0.30（-$0.20）；工具报错合计 1 → 0（-1）；dyna 报错合计 0 → 0（不变）；绕路合计 0 → 0（不变）"
		if r.code != 0 || readResultJSON(t, r.stdout).Outcome != "pass" || effRe.FindStringSubmatch(r.stdout)[1] != want {
			t.Fatalf("%d %s", r.code, r.stdout)
		}
	})

	t.Run("e2e: post-change no: the line marks the post-change run as a failed run and compares nothing; the exit code is what it was (1)", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + slow, after: "reply: plain\n" + fast})
		r := runE2E(t, env, nil, runE2EOpts{})
		m := effRe.FindStringSubmatch(r.stdout)
		if r.code != 1 || readResultJSON(t, r.stdout).Outcome != "fail" || m == nil || !strings.Contains(m[1], "改后答否，是失败的运行，不比；改后（失败的运行）：轮数 4；") || strings.Contains(m[1], "→") {
			t.Fatalf("%d m=%v", r.code, m)
		}
	})

	t.Run("e2e: --settle keeps the health in result.json as it was, and the line follows the settled answers", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: FIXED\n" + slow, after: "reply: FIXED\n" + fast, caseExtra: map[string]any{"guard": true}})
		r := runE2E(t, env, nil, runE2EOpts{})
		dir := extractRunDir(t, r.stdout)
		first := readResultJSON(t, r.stdout)
		_ = os.WriteFile(filepath.Join(env.caseDir, "annotations.md"), []byte("# demo\n\n- 推翻 "+first.RunID+" 改前=否 ｜ 判定会话看错了\n"), 0o644)
		s := execDyna(t, nil, "eval", "replay", "--settle", "demo-case", "--run", dir, "--cases-root", env.casesRoot)
		var settled ReplayResult
		b, _ := os.ReadFile(filepath.Join(dir, "result.json"))
		_ = json.Unmarshal(b, &settled)
		if s.code != 0 || !reflect.DeepEqual(settled.Trace, first.Trace) || !strings.Contains(effRe.FindStringSubmatch(s.stdout)[1], "改前答否，是失败的运行，不比") {
			t.Fatalf("%d %s", s.code, s.stdout)
		}
	})

	t.Run("e2e: a run whose stream the command line cannot read is not a result: exit 5, and it says so", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\nnosession", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 5 || !strings.Contains(r.stdout+r.stderr, "体检") {
			t.Fatalf("%d %s %s", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("e2e: the check reads the health of the post-change run: a skill loaded in a sub-agent counts as used", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED\nsubskill: idea-loop:demo", pluginFiles: map[string]map[string]string{"after": skillFile}})
		r := runE2E(t, env, nil, runE2EOpts{})
		res := readResultJSON(t, r.stdout)
		if r.code != 0 || *res.Exercised != (Exercised{Status: "hit", Via: "skill", Name: "idea-loop:demo", Changed: 1}) || res.Trace.After.Subagents.Skills["idea-loop:demo"] != 1 {
			t.Fatalf("%d %+v", r.code, res)
		}
	})

	t.Run("e2e: a stand-in claude without RETRO_CODEX_BIN: the runner does not go looking for the real Codex, the stand-in judges", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, nil, runE2EOpts{codex: "unset"})
		sorted := append([]string(nil), r.calls...)
		sort.Strings(sorted)
		if r.code != 0 || !reflect.DeepEqual(sorted, []string{"judge", "worker", "worker"}) || readResultJSON(t, r.stdout).Judge != "claude" || !strings.Contains(r.stdout, "没找到 Codex，评委用 Claude") {
			t.Fatalf("%d %v", r.code, r.calls)
		}
	})

	t.Run("prepareHome of an old case: the commit's docs/ and bootstrap files are in projects/<name>/, the list has the project, and where (01) finds it from the project and from a worktree of it", func(t *testing.T) {
		t.Parallel()
		root, _ := filepath.EvalSymlinks(t.TempDir())
		repo := filepath.Join(root, "code")
		commit := commitFilesMap(t, repo, oldRepoFiles)
		_, _ = gitCmd(repo, "remote", "add", "origin", "git@github.com:acme/Demo-App.git")
		_ = os.MkdirAll(filepath.Join(repo, "docs", "later"), 0o755)
		_ = os.WriteFile(filepath.Join(repo, "docs", "later", "x.md"), []byte("after\n"), 0o644)
		_, _ = gitCmd(repo, "add", "-A")
		_, _ = gitCmd(repo, "commit", "-q", "-m", "later")
		project := filepath.Join(root, "run", "Demo-App")
		commitFilesMap(t, project, oldRepoFiles)
		_, _ = gitCmd(project, "remote", "add", "origin", "git@github.com:acme/Demo-App.git")

		h, err := PrepareHome(PrepareHomeOptions{Case: Case{Name: "c", Commit: commit}, Side: "after", Repo: repo, Project: project, Name: ProjectName(repo)})
		if err != nil {
			t.Fatal(err)
		}
		defer RemoveWorkDir(h.Dir)
		files := walkNonGit(h.Dir)
		for _, f := range []string{"AGENTS.md", "projects/demo-app/AGENTS.md", "projects/demo-app/docs/index.md", "projects/demo-app/docs/spec/old/old.md", "projects/demo-app/DEVELOPMENT.md", "projects/demo-app/REVIEW.md", "projects/demo-app/GLOSSARY.md"} {
			if !strings.Contains(strings.Join(files, "\n"), f) {
				t.Errorf("missing %s", f)
			}
		}
		found := home.Locate(project, envFuncOf([]string{"HOME=" + root, "IDEA_LOOP_HOME=" + h.Dir}), "")
		wt := filepath.Join(root, "run", "wt")
		_, _ = gitCmd(project, "worktree", "add", "-q", wt, "-b", "side")
		foundWT := home.Locate(wt, envFuncOf([]string{"HOME=" + root, "IDEA_LOOP_HOME=" + h.Dir}), "")
		if !found.OK || found.ProjectDir != filepath.Join(h.Dir, "projects", "demo-app") || foundWT.ProjectDir != found.ProjectDir {
			t.Fatalf("locate: %+v %+v", found, foundWT)
		}
		empty, err := PrepareHome(PrepareHomeOptions{Case: Case{Name: "c", Commit: commit}, Side: "before", Repo: repo, Project: project, Name: ProjectName(repo)})
		if err != nil {
			t.Fatal(err)
		}
		defer RemoveWorkDir(empty.Dir)
		if empty.Base != "" || len(walkNonGit(empty.Dir)) != 0 || home.Locate(project, envFuncOf([]string{"HOME=" + root, "IDEA_LOOP_HOME=" + empty.Dir}), "").OK {
			t.Fatal("empty home mismatch")
		}
	})

	t.Run("prepareHome of a case with home_commit: both sides are cut from that commit of the home repository, each its own copy, the project's line pointed at the run's checkout", func(t *testing.T) {
		t.Parallel()
		root, _ := filepath.EvalSymlinks(t.TempDir())
		homeRepo := filepath.Join(root, "machine-home")
		hc := commitFilesMap(t, homeRepo, map[string]string{
			"AGENTS.md":                   "# home\n\n## 项目\n\napp（真实）: ~/projects/app. Clone from git@github.com:acme/app.git if missing.\n",
			"projects/app/AGENTS.md":      "地图\n",
			"projects/app/docs/spec/s.md": "a spec in home\n",
		})
		_ = os.WriteFile(filepath.Join(homeRepo, "projects", "app", "docs", "newer.md"), []byte("newer\n"), 0o644)
		_, _ = gitCmd(homeRepo, "add", "-A")
		_, _ = gitCmd(homeRepo, "commit", "-q", "-m", "newer")
		repo := filepath.Join(root, "code")
		commit := commitFilesMap(t, repo, map[string]string{"src/app.js": "code\n"})
		_, _ = gitCmd(repo, "remote", "add", "origin", "https://github.com/acme/app")
		project := filepath.Join(root, "run", "app")
		commitFilesMap(t, project, map[string]string{"src/app.js": "code\n"})
		_, _ = gitCmd(project, "remote", "add", "origin", "https://github.com/acme/app")
		c := Case{Name: "c", Commit: commit, HomeCommit: hc}
		h1, err := PrepareHome(PrepareHomeOptions{Case: c, Side: "before", Repo: repo, HomeRepo: homeRepo, Project: project, Name: "app"})
		if err != nil {
			t.Fatal(err)
		}
		defer RemoveWorkDir(h1.Dir)
		h2, err := PrepareHome(PrepareHomeOptions{Case: c, Side: "after", Repo: repo, HomeRepo: homeRepo, Project: project, Name: "app"})
		if err != nil {
			t.Fatal(err)
		}
		defer RemoveWorkDir(h2.Dir)
		if h1.Dir == h2.Dir || h1.Source != "home-commit" || !reflect.DeepEqual(walkNonGit(h1.Dir), []string{"AGENTS.md", "projects/app/AGENTS.md", "projects/app/docs/spec/s.md"}) {
			t.Fatalf("homes mismatch")
		}
		if HomeProblem(c, homeRepo) != "" || !strings.Contains(HomeProblem(c, ""), "--home-repo") || !strings.Contains(HomeProblem(Case{Name: "c", Commit: commit, HomeCommit: "deadbee"}, homeRepo), "没有提交 deadbee") || HomeProblem(Case{Name: "c", Commit: commit}, "") != "" {
			t.Fatal("HomeProblem mismatch")
		}
	})

	t.Run("e2e old case: only the post-change run is given a home with the commit's docs/ in it, the pre-change run an empty one; where finds the project from the run's checkout; the checkout's origin cannot be pushed to", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", origin: "git@github.com:acme/Demo.git", repoFiles: map[string]string{"docs/index.md": "# 知识库\n", "DEVELOPMENT.md": "# 开发\n", "src/a.js": "x\n"}})
		r := runE2E(t, env, nil, runE2EOpts{})
		ws := readWorkers(env)
		beforeHome := ws[0].Probe["home"].(map[string]any)
		afterHome := ws[1].Probe["home"].(map[string]any)
		afterOrigin := ws[1].Probe["origin"].(map[string]any)
		dir := extractRunDir(t, r.stdout)
		insteadOf, _ := afterOrigin["insteadOf"].(string)
		bareURL := strings.TrimSuffix(strings.TrimPrefix(strings.Fields(insteadOf)[0], "url."), ".insteadof")
		barePath := strings.TrimPrefix(bareURL, "file://")
		if r.code != 0 || len(beforeHome["files"].([]any)) != 0 || ws[0].Probe["where"].(map[string]any)["status"].(float64) != 1 || ws[1].Probe["where"].(map[string]any)["status"].(float64) != 0 || afterOrigin["fetch"] != "git@github.com:acme/Demo.git" || afterOrigin["raw"] != "git@github.com:acme/Demo.git" || !strings.HasPrefix(bareURL, "file://") || afterOrigin["push"] != noPushURL || fileExists(barePath) || fileExists(afterHome["dir"].(string)) || !fileExists(filepath.Join(dir, "after", "home", "projects", "demo", "docs", "index.md")) {
			t.Fatalf("old case probe mismatch: code=%d origin=%+v where0=%+v where1=%+v", r.code, afterOrigin, ws[0].Probe["where"], ws[1].Probe["where"])
		}
	})

	t.Run("e2e old case: what the post-change run writes in its home, and commits there, reaches the judge; the case passes on it alone", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: plain\nhome-write: FIXED the spec", repoFiles: map[string]string{"docs/index.md": "# 知识库\n"}})
		r := runE2E(t, env, nil, runE2EOpts{})
		dir := extractRunDir(t, r.stdout)
		artA, _ := os.ReadFile(filepath.Join(dir, "after", "artifact.md"))
		artB, _ := os.ReadFile(filepath.Join(dir, "before", "artifact.md"))
		if r.code != 0 || !strings.Contains(string(artA), "### projects/repo/docs/spec/out-home.md\n\nFIXED the spec") || strings.Contains(string(artB), "## home") || readResultJSON(t, r.stdout).Outcome != "pass" {
			t.Fatalf("%d", r.code)
		}
	})

	t.Run("e2e case with home_commit: both runs get a home cut from it (their own copies, same content), --home-repo says where the home repository is, the list line points at the run's checkout", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", origin: "https://github.com/acme/repo.git"})
		homeRepo := filepath.Join(env.root, "machine-home")
		hc := commitFilesMap(t, homeRepo, map[string]string{
			"AGENTS.md":                    "# home\n\n## 项目\n\nrepo（真实）: ~/projects/elsewhere. Clone from git@github.com:acme/repo.git if missing.\n",
			"projects/repo/AGENTS.md":      "地图\n",
			"projects/repo/docs/spec/s.md": "a spec in home\n",
		})
		cb, _ := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		var cm map[string]any
		_ = json.Unmarshal(cb, &cm)
		cm["home_commit"] = hc
		_ = writeJSONFile(filepath.Join(env.caseDir, "case.json"), cm)
		r := runE2E(t, env, []string{"--home-repo", homeRepo}, runE2EOpts{})
		ws := readWorkers(env)
		if r.code != 0 || ws[0].Probe["home"].(map[string]any)["dir"] == ws[1].Probe["home"].(map[string]any)["dir"] || strings.Contains(ws[0].Probe["home"].(map[string]any)["agents"].(string), "elsewhere") {
			t.Fatalf("%d", r.code)
		}
		if orig, _ := os.ReadFile(filepath.Join(homeRepo, "AGENTS.md")); !strings.Contains(string(orig), "elsewhere") {
			t.Fatal("homeRepo mutated")
		}
	})

	t.Run("e2e case with home_commit but no --home-repo: refused before any session starts, and so is a home repository that lacks the commit", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		homeRepo := filepath.Join(env.root, "machine-home")
		commitFilesMap(t, homeRepo, map[string]string{"AGENTS.md": "# home\n"})
		cb, _ := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
		var cm map[string]any
		_ = json.Unmarshal(cb, &cm)
		cm["home_commit"] = "deadbee"
		_ = writeJSONFile(filepath.Join(env.caseDir, "case.json"), cm)
		if r := runE2E(t, env, nil, runE2EOpts{}); r.code != 2 || !strings.Contains(r.stderr, "--home-repo") {
			t.Fatalf("no home-repo: %d %s", r.code, r.stderr)
		}
		if r := runE2E(t, env, []string{"--home-repo", homeRepo}, runE2EOpts{}); r.code != 2 || !strings.Contains(r.stderr, "没有提交 deadbee") || len(r.calls) != 0 {
			t.Fatalf("missing commit: %d %s", r.code, r.stderr)
		}
	})

	t.Run("e2e: the changed plugin files in the project are each side's own version; untouched plugin files stay as the commit had them; new files appear, deleted ones go", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + peeksMark, after: "reply: FIXED\nskill: idea-loop:demo\n" + peeksMark, snapshot: snapshotWith("idea-loop"), pluginFiles: sidesWith("idea-loop")})
		r := runE2E(t, env, nil, runE2EOpts{})
		seen := readPeeks(env)
		if r.code != 0 || seen["plain"][demo] != "改前" || seen["plain"][other] != "快照" || seen["plain"][fresh] != nil || seen["plain"][gone] != "改前才有" || seen["FIXED"][demo] != "改后" || seen["FIXED"][other] != "快照" || seen["FIXED"][fresh] != "改后新增" || seen["FIXED"][gone] != nil {
			t.Fatalf("%d %+v", r.code, seen)
		}
	})

	t.Run("e2e: the swapped-in plugin files are not in what the run wrote: neither product lists them", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + peeksMark, after: "reply: FIXED\nskill: idea-loop:demo\n" + peeksMark, snapshot: snapshotWith("idea-loop"), pluginFiles: sidesWith("idea-loop")})
		r := runE2E(t, env, nil, runE2EOpts{})
		dir := extractRunDir(t, r.stdout)
		for _, side := range []string{"before", "after"} {
			art, _ := os.ReadFile(filepath.Join(dir, side, "artifact.md"))
			if !strings.Contains(string(art), "docs/out.md") || strings.Contains(string(art), "idea-loop/") {
				t.Fatalf("%s artifact leaked plugin file", side)
			}
		}
	})

	t.Run("e2e: the case commit has no copy of the plugin (a case from another repository): both projects are the commit as unpacked, no plugin file appears", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + peeksMark, after: "reply: FIXED\nskill: idea-loop:demo\n" + peeksMark, pluginFiles: sidesWith("idea-loop")})
		r := runE2E(t, env, []string{"--keep-workdirs"}, runE2EOpts{})
		seen := readPeeks(env)
		dir := extractRunDir(t, r.stdout)
		for _, k := range []string{"plain", "FIXED"} {
			if seen[k][demo] != nil || seen[k][other] != nil || seen[k][fresh] != nil || seen[k][gone] != nil {
				t.Fatalf("%s: %+v", k, seen[k])
			}
		}
		if r.code != 0 || fileExists(filepath.Join(dir, "before", "project", "idea-loop")) || fileExists(filepath.Join(dir, "after", "project", "idea-loop")) {
			t.Fatal("unexpected idea-loop dir")
		}
	})

	t.Run("e2e: the plugin dir in the commit is another plugin (a different manifest name): nothing is swapped, it is unpacked as it was", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + peeksMark, after: "reply: FIXED\nskill: idea-loop:demo\n" + peeksMark, snapshot: snapshotWith("some-other-plugin"), pluginFiles: sidesWith("idea-loop")})
		runE2E(t, env, nil, runE2EOpts{})
		seen := readPeeks(env)
		for _, k := range []string{"plain", "FIXED"} {
			if seen[k][demo] != "旧" || seen[k][other] != "快照" || seen[k][fresh] != nil || seen[k][gone] != "快照里还有" {
				t.Fatalf("%s: %+v", k, seen[k])
			}
		}
	})

	t.Run("e2e: files under the plugin's evals/ are never swapped in, even when the two sides differ: the post-change run does not see a case the change added, and both keep the snapshot's evals/; files outside evals/ are still swapped", func(t *testing.T) {
		t.Parallel()
		newCase := "evals/retro/cases/new-case/case.json"
		oldCase := "evals/retro/cases/old-case/case.json"
		sides := sidesWith("idea-loop")
		sides["before"][oldCase] = "改前的用例"
		sides["after"][oldCase] = "改后的用例"
		sides["after"][newCase] = "改后新增的用例"
		snap := snapshotWith("idea-loop")
		snap["idea-loop/"+oldCase] = "快照里的用例"
		pMark := "peek: idea-loop/" + demo + "\npeek: idea-loop/" + newCase + "\npeek: idea-loop/" + oldCase
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + pMark, after: "reply: FIXED\nskill: idea-loop:demo\n" + pMark, snapshot: snap, pluginFiles: sides})
		r := runE2E(t, env, nil, runE2EOpts{})
		seen := readPeeks(env)
		if r.code != 0 || seen["plain"][demo] != "改前" || seen["plain"][newCase] != nil || seen["plain"][oldCase] != "快照里的用例" || seen["FIXED"][demo] != "改后" || seen["FIXED"][newCase] != nil || seen["FIXED"][oldCase] != "快照里的用例" {
			t.Fatalf("%d %+v", r.code, seen)
		}
	})

	t.Run("e2e: the post-change run reads a changed file in the project by a Bash path relative to the project, or by a Read of its absolute path: used, not not-exercised", func(t *testing.T) {
		t.Parallel()
		for _, reading := range []string{"bash: cat idea-loop/" + demo, "bash: cd /somewhere && cat ./idea-loop/" + demo + " | head", "readproj: idea-loop/" + demo} {
			env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED\n" + reading, snapshot: snapshotWith("idea-loop"), pluginFiles: sidesWith("idea-loop")})
			r := runE2E(t, env, nil, runE2EOpts{})
			res := readResultJSON(t, r.stdout)
			if r.code != 0 || res.Exercised.Status != "hit" || res.Exercised.Via != "read" || res.Outcome != "pass" {
				t.Fatalf("%s: %d %+v", reading, r.code, res)
			}
		}
	})

	t.Run("e2e: the same read when nothing was swapped into the project (the commit has no such plugin) does not count: the project holds no post-change version", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED\nbash: cat idea-loop/" + demo, pluginFiles: sidesWith("idea-loop")})
		r := runE2E(t, env, nil, runE2EOpts{})
		if r.code != 1 || readResultJSON(t, r.stdout).Outcome != "not-exercised" {
			t.Fatalf("%d", r.code)
		}
	})

	t.Run("applyHomeRules and prepareHome: a plugin that has the fixed text gets the three sections in its home (written by dyna, committed in the starting state); one that has not gets a home without them; nothing lands in this machine's ~/.claude", func(t *testing.T) {
		t.Parallel()
		root, _ := filepath.EvalSymlinks(t.TempDir())
		repo := filepath.Join(root, "code")
		commit := commitFilesMap(t, repo, oldRepoFiles)
		project := filepath.Join(root, "run", "Demo-App")
		commitFilesMap(t, project, oldRepoFiles)
		oldPlugin := makeRulesPlugin(t, root, "old", false)
		newPlugin := makeRulesPlugin(t, root, "new", true)
		machineHome := filepath.Join(root, "machine-home")
		_ = os.MkdirAll(machineHome, 0o755)
		env := setEnvVar(os.Environ(), "HOME", machineHome)
		dyna := testDynaBin(t)

		after, err := PrepareHome(PrepareHomeOptions{Case: Case{Name: "c", Commit: commit}, Side: "after", Repo: repo, Project: project, Name: ProjectName(repo), Plugin: newPlugin, DynaBin: dyna, Env: env})
		if err != nil {
			t.Fatal(err)
		}
		defer RemoveWorkDir(after.Dir)
		agents, _ := os.ReadFile(filepath.Join(after.Dir, "AGENTS.md"))
		for _, sec := range RuleSections {
			if !strings.Contains(string(agents), "## "+sec) {
				t.Errorf("missing ## %s", sec)
			}
		}
		if entries, _ := os.ReadDir(machineHome); len(entries) != 0 || after.Rules != SectionsOf(string(agents), nil) || !strings.Contains(after.Rules, "三句话的框架") {
			t.Fatal("rules/machineHome check failed")
		}
		before, err := PrepareHome(PrepareHomeOptions{Case: Case{Name: "c", Commit: commit}, Side: "before", Repo: repo, Project: project, Name: ProjectName(repo), Plugin: oldPlugin, DynaBin: dyna, Env: env})
		if err != nil {
			t.Fatal(err)
		}
		defer RemoveWorkDir(before.Dir)
		if before.Base != "" || before.Rules != "" || len(walkNonGit(before.Dir)) != 0 {
			t.Fatal("old plugin before should be empty")
		}
		emptyWithRules, err := PrepareHome(PrepareHomeOptions{Case: Case{Name: "c", Commit: commit}, Side: "before", Repo: repo, Project: project, Name: ProjectName(repo), Plugin: newPlugin, DynaBin: dyna, Env: env})
		if err != nil {
			t.Fatal(err)
		}
		defer RemoveWorkDir(emptyWithRules.Dir)
		if emptyWithRules.Base == "" {
			t.Fatal("emptyWithRules should commit")
		}
	})

	t.Run("applyHomeRules: a dyna that cannot write the text is an error that says what to point the runner at, not a silent home without the rules", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		homeDir := filepath.Join(root, "home")
		_ = os.MkdirAll(homeDir, 0o755)
		bad := filepath.Join(root, "bad-dyna")
		_ = os.WriteFile(bad, []byte("#!/bin/sh\necho unknown command >&2\nexit 2\n"), 0o755)
		if _, err := ApplyHomeRules(homeDir, makeRulesPlugin(t, root, "new", true), bad, nil, ""); err == nil || !strings.Contains(err.Error(), "--after-dyna") || !strings.Contains(err.Error(), "unknown command") {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("seedRulesMemory: the sections go in the project's .claude/CLAUDE.md as part of the starting commit (after what the commit already had there); no text, nothing changes", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		project := filepath.Join(root, "p")
		first := commitFilesMap(t, project, map[string]string{"README.md": "x\n", ".claude/CLAUDE.md": "项目自己的记忆\n"})
		if got, err := SeedRulesMemory(project, ""); err != nil || got != first {
			t.Fatalf("empty: %s %v", got, err)
		}
		base, err := SeedRulesMemory(project, "## 沟通\n\n三句话")
		if err != nil || base == first {
			t.Fatalf("seeded: %s %v", base, err)
		}
		if b, _ := os.ReadFile(filepath.Join(project, filepath.FromSlash(RulesMemoryFile))); string(b) != "项目自己的记忆\n\n## 沟通\n\n三句话\n" {
			t.Fatalf("CLAUDE.md=%q", string(b))
		}
	})

	t.Run("e2e: the post-change plugin has the fixed text: its run has it in its home and in the project's .claude/CLAUDE.md, the pre-change run neither; each side runs with its own dyna; the check counts it as used; the artifact does not credit the run with it", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", pluginFiles: map[string]map[string]string{"after": {RulesFile: realHomeRulesText(t)}}, repoFiles: map[string]string{"docs/index.md": "# 知识库\n"}})
		beforeDyna := filepath.Join(env.root, "dyna-before")
		_ = copyFile(testDynaBin(t), beforeDyna, 0o755)
		afterDyna := testDynaBin(t)
		r := runE2E(t, env, []string{"--before-dyna", beforeDyna, "--after-dyna", afterDyna}, runE2EOpts{})
		ws := readWorkers(env)
		res := readResultJSON(t, r.stdout)
		art, _ := os.ReadFile(filepath.Join(extractRunDir(t, r.stdout), "after", "artifact.md"))
		beforeBin, _ := ws[0].Probe["dynaBin"].(string)
		afterBin, _ := ws[1].Probe["dynaBin"].(string)
		stagedSuffix := filepath.Join("bin", "dyna")
		if r.code != 0 || ws[0].Probe["memory"] != nil || ws[1].Probe["memory"] == nil || !strings.HasSuffix(beforeBin, stagedSuffix) || !strings.HasSuffix(afterBin, stagedSuffix) || beforeBin == afterBin || *res.Exercised != (Exercised{Status: "hit", Via: "injected", Name: RulesFile, Changed: 1}) || regexp.MustCompile(`\.claude/CLAUDE\.md|### AGENTS\.md|## 思考与决策`).Match(art) {
			t.Fatalf("%d beforeBin=%q afterBin=%q %+v", r.code, beforeBin, afterBin, res)
		}
	})

	t.Run("e2e: neither plugin has the fixed text (a case about something else): no memory file, homes as before, and no dyna is forced on the sessions", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED", repoFiles: map[string]string{"docs/index.md": "# 知识库\n"}})
		r := runE2E(t, env, nil, runE2EOpts{})
		ws := readWorkers(env)
		if r.code != 0 || ws[0].Probe["memory"] != nil || ws[1].Probe["memory"] != nil || ws[0].Probe["dynaBin"] != testDynaBin(t) || strings.Contains(ws[1].Probe["home"].(map[string]any)["agents"].(string), "## 沟通") {
			t.Fatalf("%d", r.code)
		}
	})

	t.Run(`e2e: a guard case passes on the post-change "yes" although the pre-change run said "yes" too, and the result says it was a guard`, func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: FIXED", after: "reply: FIXED", caseExtra: map[string]any{"guard": true}})
		r := runE2E(t, env, nil, runE2EOpts{})
		res := readResultJSON(t, r.stdout)
		if r.code != 0 || res.Outcome != "pass" || !res.Guard || !strings.Contains(res.Reason, "守边界") {
			t.Fatalf("%d %+v", r.code, res)
		}
	})

	t.Run("e2e old case: a pre-change plugin from 0.2.0's line (it reads home) is given the commit's docs/ in its home, like the post-change one; only the fixed text tells the two homes apart", func(t *testing.T) {
		t.Parallel()
		hooks := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"dyna home map --hook"}]}]}}`
		env := setupE2E(t, e2eSetupOpts{
			before: "reply: plain", after: "reply: FIXED",
			pluginFiles: map[string]map[string]string{"before": {"hooks/hooks.json": hooks}, "after": {"hooks/hooks.json": hooks, RulesFile: realHomeRulesText(t)}},
			repoFiles:   map[string]string{"docs/index.md": "# 知识库\n"},
		})
		r := runE2E(t, env, nil, runE2EOpts{})
		ws := readWorkers(env)
		bAgents := ws[0].Probe["home"].(map[string]any)["agents"].(string)
		aAgents := ws[1].Probe["home"].(map[string]any)["agents"].(string)
		if r.code != 0 || strings.Contains(bAgents, "## 沟通") || !strings.Contains(aAgents, "## 沟通") {
			t.Fatalf("%d", r.code)
		}
	})

	t.Run("prepareHome of a case with home_fixture: its files are in the home project's directory next to what the commit had, in the starting commit, for both sides", func(t *testing.T) {
		t.Parallel()
		root, _ := filepath.EvalSymlinks(t.TempDir())
		repo := filepath.Join(root, "code")
		commit := commitFilesMap(t, repo, oldRepoFiles)
		_, _ = gitCmd(repo, "remote", "add", "origin", "git@github.com:acme/Demo-App.git")
		project := filepath.Join(root, "run", "Demo-App")
		commitFilesMap(t, project, oldRepoFiles)
		_, _ = gitCmd(project, "remote", "add", "origin", "git@github.com:acme/Demo-App.git")
		casesRoot := filepath.Join(root, "evals")
		_ = os.MkdirAll(filepath.Join(casesRoot, "cases", "c", "home_fixture"), 0o755)
		_ = os.WriteFile(filepath.Join(casesRoot, "cases", "c", "home_fixture", "DESIGN.md"), []byte("## 组件\n- 按钮样式：`primary`\n"), 0o644)
		plugin := filepath.Join(root, "plugin")
		_ = os.MkdirAll(filepath.Join(plugin, "hooks"), 0o755)
		_ = os.WriteFile(filepath.Join(plugin, "hooks", "hooks.json"), []byte(`{"hooks":{"SessionStart":[{"command":"dyna home map --hook"}]}}`), 0o644)
		for _, side := range []string{"before", "after"} {
			h, err := PrepareHome(PrepareHomeOptions{Case: Case{Name: "c", Commit: commit, HomeFixture: "home_fixture"}, Side: side, Repo: repo, CasesRoot: casesRoot, Project: project, Name: ProjectName(repo), Plugin: plugin})
			if err != nil {
				t.Fatal(err)
			}
			defer RemoveWorkDir(h.Dir)
			if b, _ := os.ReadFile(filepath.Join(h.Dir, "projects", "demo-app", "DESIGN.md")); string(b) != "## 组件\n- 按钮样式：`primary`\n" {
				t.Fatalf("%s DESIGN.md mismatch", side)
			}
		}
	})

	t.Run("prepareHome: the project directory in home has a docs/ folder even when the commit had no docs (home finds the project directory by it), for both sides, with and without home_fixture", func(t *testing.T) {
		t.Parallel()
		root, _ := filepath.EvalSymlinks(t.TempDir())
		noDocs := map[string]string{"DEVELOPMENT.md": "# 开发\n", "src/app.js": "code\n"}
		repo := filepath.Join(root, "code")
		commit := commitFilesMap(t, repo, noDocs)
		_, _ = gitCmd(repo, "remote", "add", "origin", "git@github.com:acme/Demo-App.git")
		project := filepath.Join(root, "run", "Demo-App")
		commitFilesMap(t, project, noDocs)
		_, _ = gitCmd(project, "remote", "add", "origin", "git@github.com:acme/Demo-App.git")
		casesRoot := filepath.Join(root, "evals")
		_ = os.MkdirAll(filepath.Join(casesRoot, "cases", "c", "home_fixture"), 0o755)
		_ = os.WriteFile(filepath.Join(casesRoot, "cases", "c", "home_fixture", "DESIGN.md"), []byte("## 颜色\n"), 0o644)
		plugin := filepath.Join(root, "plugin")
		_ = os.MkdirAll(filepath.Join(plugin, "hooks"), 0o755)
		_ = os.WriteFile(filepath.Join(plugin, "hooks", "hooks.json"), []byte(`{"hooks":{"SessionStart":[{"command":"dyna home map --hook"}]}}`), 0o644)
		for _, hfx := range []string{"", "home_fixture"} {
			for _, side := range []string{"before", "after"} {
				h, err := PrepareHome(PrepareHomeOptions{Case: Case{Name: "c", Commit: commit, HomeFixture: hfx}, Side: side, Repo: repo, CasesRoot: casesRoot, Project: project, Name: ProjectName(repo), Plugin: plugin})
				if err != nil {
					t.Fatal(err)
				}
				defer RemoveWorkDir(h.Dir)
				if st, err := os.Stat(filepath.Join(h.Dir, "projects", "demo-app", "docs")); err != nil || !st.IsDir() {
					t.Fatalf("%s hfx=%q docs missing", side, hfx)
				}
			}
		}
	})

	t.Run("e2e: a fixture case: both runs find the fixture file in the project at its relative path (part of the starting state, not something the run wrote)", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain\npeek: docs/reference/voice.md", after: "reply: FIXED\npeek: docs/reference/voice.md", caseExtra: map[string]any{"fixture": "fixture"}})
		_ = os.MkdirAll(filepath.Join(env.caseDir, "fixture", "docs", "reference"), 0o755)
		_ = os.WriteFile(filepath.Join(env.caseDir, "fixture", "docs", "reference", "voice.md"), []byte("## exemplars\n"), 0o644)
		r := runE2E(t, env, nil, runE2EOpts{})
		pb, _ := os.ReadFile(env.log + ".peek")
		dir := extractRunDir(t, r.stdout)
		artA, _ := os.ReadFile(filepath.Join(dir, "after", "artifact.md"))
		if r.code != 0 || strings.Count(string(pb), "## exemplars") != 2 || strings.Contains(string(artA), "voice.md") {
			t.Fatalf("%d", r.code)
		}
	})

	t.Run("e2e: a browser case: both runs start with the two files in the project (merged into what the commit had, part of the starting state, not something the run wrote); a case without the field gets neither", func(t *testing.T) {
		t.Parallel()
		peekAll := "peek: .mcp.json\npeek: .claude/settings.json"
		settingsAtCommit := `{"hooks":{"Stop":[]}}`
		withBr := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + peekAll, after: "reply: FIXED\n" + peekAll, repoFiles: map[string]string{".claude/settings.json": settingsAtCommit}, caseExtra: map[string]any{"browser": true}})
		r := runE2E(t, withBr, nil, runE2EOpts{})
		pb, _ := os.ReadFile(withBr.log + ".peek")
		dir := extractRunDir(t, r.stdout)
		artA, _ := os.ReadFile(filepath.Join(dir, "after", "artifact.md"))
		if r.code != 0 || strings.Count(string(pb), "enableAllProjectMcpServers") != 2 || strings.Count(string(pb), "@playwright/mcp") != 2 || regexp.MustCompile(`\.mcp\.json|settings\.json`).Match(artA) {
			t.Fatalf("withBrowser failed: %d", r.code)
		}
		plain := setupE2E(t, e2eSetupOpts{before: "reply: plain\n" + peekAll, after: "reply: FIXED\n" + peekAll, repoFiles: map[string]string{".claude/settings.json": settingsAtCommit}})
		r2 := runE2E(t, plain, nil, runE2EOpts{})
		pb2, _ := os.ReadFile(plain.log + ".peek")
		if r2.code != 0 || strings.Contains(string(pb2), "@playwright/mcp") || strings.Contains(string(pb2), "enableAllProjectMcpServers") {
			t.Fatalf("without browser failed: %d", r2.code)
		}
	})
}

func parseReplayTestArgs(args []string) (ReplayOptions, error) {
	cmd := replayCommand(Deps{})
	if err := cmd.ParseFlags(args); err != nil {
		return ReplayOptions{}, err
	}
	if err := cmd.Args(cmd, cmd.Flags().Args()); err != nil {
		return ReplayOptions{}, err
	}
	return parseReplayOptions(cmd)
}

func TestReplayTimeoutMin(t *testing.T) {
	t.Parallel()

	t.Run("accepts fractional and integer minutes and converts to duration", func(t *testing.T) {
		o, err := parseReplayTestArgs([]string{"--case", "demo-case", "--timeout-min", "0.5"})
		if err != nil {
			t.Fatalf("fractional --timeout-min rejected: %v", err)
		}
		if o.TimeoutMin != 0.5 || !o.TimeoutMinExplicit {
			t.Fatalf("got TimeoutMin=%v explicit=%v", o.TimeoutMin, o.TimeoutMinExplicit)
		}
		if got := timeoutMinDuration(o.TimeoutMin); got != 30*time.Second {
			t.Fatalf("timeoutMinDuration(0.5) = %v, want 30s", got)
		}

		oInt, err := parseReplayTestArgs([]string{"--case", "demo-case", "--timeout-min", "7"})
		if err != nil {
			t.Fatalf("integer --timeout-min rejected: %v", err)
		}
		if oInt.TimeoutMin != 7 || !oInt.TimeoutMinExplicit {
			t.Fatalf("got TimeoutMin=%v explicit=%v", oInt.TimeoutMin, oInt.TimeoutMinExplicit)
		}
		if got := timeoutMinDuration(oInt.TimeoutMin); got != 7*time.Minute {
			t.Fatalf("timeoutMinDuration(7) = %v, want 7m", got)
		}

		if got := timeoutMinDuration(1.5); got != 90*time.Second {
			t.Fatalf("timeoutMinDuration(1.5) = %v, want 90s", got)
		}
	})

	t.Run("e2e: fractional --timeout-min 0.5 succeeds and non-positive or non-finite values exit 2", func(t *testing.T) {
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		r := runE2E(t, env, []string{"--timeout-min", "0.5"}, runE2EOpts{})
		if r.code != 0 {
			t.Fatalf("expected exit 0 for --timeout-min 0.5, got %d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}

		for _, bad := range []string{"0", "-0.5", "NaN", "Inf", "abc"} {
			rBad := runE2E(t, env, []string{"--timeout-min", bad}, runE2EOpts{})
			if rBad.code != ExitBadArgs {
				t.Errorf("--timeout-min %s: code=%d want %d (stderr=%q)", bad, rBad.code, ExitBadArgs, rBad.stderr)
			}
		}
	})
}
