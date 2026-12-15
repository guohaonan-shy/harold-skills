package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const fakeRouteClaudeScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
const log = process.env.FAKE_LOG;
const n = fs.existsSync(log) ? fs.readFileSync(log, 'utf8').split('\n').filter(Boolean).length : 0;
fs.appendFileSync(log, 'session\n');
fs.appendFileSync(log + '.json', JSON.stringify({ args, prompt, cwd: process.cwd(), files: fs.readdirSync(process.cwd()), pluginDir: pd, gh: process.env.GH_TOKEN ?? null }) + '\n');
const plans = JSON.parse(fs.readFileSync(process.env.FAKE_PLAN, 'utf8'));
const plan = plans[Math.min(n, plans.length - 1)];
const emit = (o) => process.stdout.write(JSON.stringify(o) + '\n');
if (plan.noInit) process.exit(1);
const skills = JSON.parse(process.env.FAKE_SKILLS);
emit({ type: 'system', subtype: 'init', session_id: 's' + n, cwd: process.cwd(), skills, plugins: [{ name: 'idea-loop', path: pd, source: 'idea-loop@inline', version: '0.0.0-test' }], model: 'fake' });
const call = (name, input) => emit({ type: 'assistant', parent_tool_use_id: null, message: { id: 'm' + Math.random(), model: process.env.FAKE_MODEL || 'claude-opus-5-5', usage: { input_tokens: 10, output_tokens: 5 }, content: [{ type: 'tool_use', id: 'u' + Math.random(), name, input }] } });
for (const s of plan.skills ?? []) call('Skill', { skill: s });
for (const r of plan.reads ?? []) call('Read', { file_path: path.join(pd, r) });
const limited = () => { emit({ type: 'result', subtype: 'success', is_error: true, num_turns: 1, total_cost_usd: 0.07, api_error_status: 429, api_error: 'usage_limit_reached', result: "You've hit your weekly limit · resets 5am (Asia/Shanghai)" }); process.exitCode = 1; };
if (plan.limit) {
  limited();
} else if (plan.agent) {
  call('Agent', { subagent_type: 'idea-loop:designer', prompt: 'x' });
  setInterval(() => {}, 1000);
} else {
  emit({ type: 'result', subtype: 'success', result: 'done', total_cost_usd: plan.cost ?? 0.25, num_turns: 1, duration_ms: 5, modelUsage: { fake: {} } });
}
`

var defaultRouteSkillList = []string{"idea-loop:grill", "idea-loop:to-spec", "idea-loop:retro"}

type routePlan struct {
	Skills []string `json:"skills,omitempty"`
	Reads  []string `json:"reads,omitempty"`
	Agent  bool     `json:"agent,omitempty"`
	NoInit bool     `json:"noInit,omitempty"`
	Limit  bool     `json:"limit,omitempty"`
	Cost   *float64 `json:"cost,omitempty"`
}

type routeE2ESetupOpts struct {
	cases           map[string]map[string]any
	plan            []routePlan
	home            map[string]string
	projectSettings map[string]any
}

type routeE2EEnv struct {
	root     string
	repo     string
	commit   string
	bin      string
	plan     string
	log      string
	homeDir  string
	userHome string
	tmp      string
	out      string
}

type fakeRouteSession struct {
	Args      []string `json:"args"`
	Prompt    string   `json:"prompt"`
	Cwd       string   `json:"cwd"`
	Files     []string `json:"files"`
	PluginDir string   `json:"pluginDir"`
	GH        *string  `json:"gh"`
}

func setupRouteE2E(t *testing.T, o routeE2ESetupOpts) routeE2EEnv {
	t.Helper()
	if o.cases == nil {
		o.cases = map[string]map[string]any{"grill-a-plan": {}}
	}
	if o.plan == nil {
		o.plan = []routePlan{{Skills: []string{"idea-loop:grill"}}}
	}
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	put := func(rel, text string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(repo, 0o755)
	put("README.md", "a project\n")
	if o.projectSettings != nil {
		b, _ := json.Marshal(o.projectSettings)
		put(".claude/settings.json", string(b))
	}
	put("idea-loop/.claude-plugin/plugin.json", `{"name":"idea-loop","version":"0.0.0"}`)
	for _, s := range []string{"grill", "to-spec", "retro"} {
		put("idea-loop/skills/productivity/"+s+"/SKILL.md", skillMdText(s, s+" 的描述", ""))
	}
	put("idea-loop/skills/productivity/grill/references/x.md", "x\n")
	mustGit(t, repo, "init", "-q", "-b", "main")
	mustGit(t, repo, "add", "-A")
	mustGit(t, repo, "commit", "-q", "-m", "base")
	mustGit(t, repo, "tag", "base")
	commit := strings.TrimSpace(string(mustGit(t, repo, "rev-parse", "HEAD")))

	for name, over := range o.cases {
		cm := goodRouteCaseMap()
		cm["commit"] = commit
		for k, v := range over {
			if v == nil {
				delete(cm, k)
			} else {
				cm[k] = v
			}
		}
		b, _ := json.MarshalIndent(cm, "", "  ")
		put("idea-loop/evals/route/cases/"+name+"/case.json", string(b))
	}
	mustGit(t, repo, "add", "-A")
	mustGit(t, repo, "commit", "-q", "-m", "cases")
	mustGit(t, repo, "tag", "with-cases")

	homeDir := filepath.Join(root, "home")
	_ = os.MkdirAll(homeDir, 0o755)
	var lines []string
	for n, p := range o.home {
		lines = append(lines, n+"（项目）: "+p+". Clone from https://example.invalid/o/"+n+".git if missing.")
	}
	_ = os.WriteFile(filepath.Join(homeDir, "AGENTS.md"), []byte("# home\n\n## 项目\n\n"+strings.Join(lines, "\n")+"\n"), 0o644)

	bin := filepath.Join(root, "fake-claude")
	_ = os.WriteFile(bin, []byte(fakeRouteClaudeScript), 0o755)
	planFile := filepath.Join(root, "plan.json")
	_ = writeJSONFile(planFile, o.plan)
	logFile := filepath.Join(root, "calls.log")
	_ = os.WriteFile(logFile, nil, 0o644)

	userHome := filepath.Join(root, "user-home")
	_ = os.MkdirAll(filepath.Join(userHome, ".claude"), 0o755)

	tmpDir, err := os.MkdirTemp("", "sbx-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmpDir) })

	return routeE2EEnv{
		root:     root,
		repo:     repo,
		commit:   commit,
		bin:      bin,
		plan:     planFile,
		log:      logFile,
		homeDir:  homeDir,
		userHome: userHome,
		tmp:      tmpDir,
		out:      filepath.Join(root, "out"),
	}
}

func mustGit(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	out, err := gitCmd(dir, args...)
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return out
}

func setRouteUserSettings(t *testing.T, env routeE2EEnv, settings map[string]any) {
	t.Helper()
	if err := writeJSONFile(filepath.Join(env.userHome, ".claude", "settings.json"), settings); err != nil {
		t.Fatal(err)
	}
}

func setRoutePlan(t *testing.T, env routeE2EEnv, plans []routePlan) {
	t.Helper()
	if err := writeJSONFile(env.plan, plans); err != nil {
		t.Fatal(err)
	}
}

func routeSessions(t *testing.T, env routeE2EEnv) []fakeRouteSession {
	t.Helper()
	b, err := os.ReadFile(env.log + ".json")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []fakeRouteSession
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var s fakeRouteSession
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func routeSessionCount(t *testing.T, env routeE2EEnv) int {
	t.Helper()
	b, err := os.ReadFile(env.log)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}

func runRouteCLI(t *testing.T, env routeE2EEnv, args []string, skills []string, vars map[string]string) cliResult {
	t.Helper()
	if skills == nil {
		skills = defaultRouteSkillList
	}
	skillsJSON, _ := json.Marshal(skills)
	strip := map[string]bool{"CLAUDE_CONFIG_DIR": true}
	for _, k := range ModelEnvVars {
		strip[k] = true
	}
	var childEnv []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || strip[k] {
			continue
		}
		childEnv = append(childEnv, kv)
	}
	childEnv = setEnvVar(childEnv, "HOME", env.userHome)
	childEnv = setEnvVar(childEnv, "RETRO_CLAUDE_BIN", env.bin)
	childEnv = setEnvVar(childEnv, "FAKE_LOG", env.log)
	childEnv = setEnvVar(childEnv, "FAKE_PLAN", env.plan)
	childEnv = setEnvVar(childEnv, "FAKE_SKILLS", string(skillsJSON))
	childEnv = setEnvVar(childEnv, "TMPDIR", env.tmp)
	childEnv = setEnvVar(childEnv, "IDEA_LOOP_HOME", env.homeDir)
	for k, v := range vars {
		childEnv = setEnvVar(childEnv, k, v)
	}
	fullArgs := append([]string{"eval", "route", "--worktree", env.repo, "--out", env.out, "--dyna", testDynaBin(t)}, args...)
	return execDyna(t, childEnv, fullArgs...)
}

var hex64JsonRe = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)

func storedRouteCache(t *testing.T, env routeE2EEnv) RouteCacheFile {
	t.Helper()
	dir := filepath.Join(env.repo, ".tmp", "route")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range entries {
		if hex64JsonRe.MatchString(e.Name()) {
			files = append(files, e.Name())
		}
	}
	if len(files) != 1 {
		t.Fatalf("want 1 result file, got %v", files)
	}
	b, err := os.ReadFile(filepath.Join(dir, files[0]))
	if err != nil {
		t.Fatal(err)
	}
	var doc RouteCacheFile
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func routeCacheFiles(env routeE2EEnv) []string {
	entries, err := os.ReadDir(filepath.Join(env.repo, ".tmp", "route"))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func routePluginFile(env routeE2EEnv, parts ...string) string {
	return filepath.Join(append([]string{env.repo, "idea-loop"}, parts...)...)
}

func routeCaseJSONPath(env routeE2EEnv, name string) string {
	return filepath.Join(env.repo, "idea-loop", "evals", "route", "cases", name, "case.json")
}

func writeRouteCaseJSON(t *testing.T, path string, m map[string]any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONFile(path, m); err != nil {
		t.Fatal(err)
	}
}

func retroRouteCaseMap(commit string) map[string]any {
	cm := goodRouteCaseMap()
	cm["commit"] = commit
	cm["prompt"] = "这场会话收尾了，提炼一下规则候选"
	cm["expect_skills"] = []any{"idea-loop:retro"}
	delete(cm, "forbid_skills")
	return cm
}

func TestRouteE2E(t *testing.T) {
	_ = testDynaBin(t)
	t.Run("e2e: both runs load a skill that must not be loaded: exit 1, the output says the sentence, what is missing and what is too much; known_fail turns it into exit 0 that still lists it", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{Skills: []string{"idea-loop:to-spec"}}}})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 1 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		if got := routeSessionCount(t, env); got != 2 {
			t.Fatalf("want 2 sessions (one rerun), got %d", got)
		}
		for _, want := range []string{goodRouteCase().Prompt, "缺了：idea-loop:grill", "多了：idea-loop:to-spec", "实际加载了：idea-loop:to-spec", "两次都不过"} {
			if !strings.Contains(r.stdout, want) {
				t.Fatalf("missing %q in stdout:\n%s", want, r.stdout)
			}
		}

		known := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {"known_fail": float64(77)}},
			plan:  []routePlan{{Skills: []string{"idea-loop:to-spec"}}},
		})
		k := runRouteCLI(t, known, []string{"--case", "grill-a-plan"}, nil, nil)
		if k.code != 0 {
			t.Fatalf("known_fail code=%d\nstdout:\n%s\nstderr:\n%s", k.code, k.stdout, k.stderr)
		}
		for _, want := range []string{"已知不过 #77", "缺了：idea-loop:grill", "多了：idea-loop:to-spec"} {
			if !strings.Contains(k.stdout, want) {
				t.Fatalf("missing %q in stdout:\n%s", want, k.stdout)
			}
		}
	})

	t.Run("e2e: the forbidden skill loaded first and the expected one after it, in both runs: exit 1, it is named as too much", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{Skills: []string{"idea-loop:to-spec", "idea-loop:grill"}}}})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 1 {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		if got := routeSessionCount(t, env); got != 2 {
			t.Fatalf("want 2 sessions, got %d", got)
		}
		if !strings.Contains(r.stdout, "多了：idea-loop:to-spec（不该加载，在期望的 skill 之前加载了）") ||
			strings.Contains(r.stdout, "缺了：") ||
			!strings.Contains(r.stdout, "加载的先后：idea-loop:to-spec → idea-loop:grill") {
			t.Fatalf("unexpected stdout:\n%s", r.stdout)
		}
	})

	t.Run("e2e: the expected skill loaded first, then the forbidden one (the expected skill calling it): a pass in one session", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{Skills: []string{"idea-loop:grill", "idea-loop:to-spec"}}}})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 0 {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		if got := routeSessionCount(t, env); got != 1 {
			t.Fatalf("want 1 session, got %d", got)
		}
		attempt := storedRouteCache(t, env).Results["grill-a-plan"].Attempts[0]
		wantOrder := []string{"idea-loop:grill", "idea-loop:to-spec"}
		if attempt.LoadOrder == nil || !reflect.DeepEqual(*attempt.LoadOrder, wantOrder) {
			t.Fatalf("load_order=%v, want %v", attempt.LoadOrder, wantOrder)
		}
		if attempt.Trace == nil || !reflect.DeepEqual(attempt.Trace.SkillOrder, wantOrder) {
			t.Fatalf("trace.skill_order=%v, want %v", attempt.Trace, wantOrder)
		}
	})

	t.Run("e2e: the first run loads wrong and the second right: a pass that says it was rerun once", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{Skills: []string{"idea-loop:to-spec"}}, {Skills: []string{"idea-loop:grill"}}}})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 0 {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		if got := routeSessionCount(t, env); got != 2 {
			t.Fatalf("want 2 sessions, got %d", got)
		}
		if !strings.Contains(r.stdout, "过（重跑过一次") {
			t.Fatalf("missing rerun notice:\n%s", r.stdout)
		}
		if !storedRouteCache(t, env).Results["grill-a-plan"].Rerun {
			t.Fatal("stored rerun should be true")
		}
	})

	t.Run("e2e: a pass on the first run is one session; the result keeps the trace and the plugin list of the init event", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 0 {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		if got := routeSessionCount(t, env); got != 1 {
			t.Fatalf("want 1 session, got %d", got)
		}
		res := storedRouteCache(t, env).Results["grill-a-plan"]
		if res.Outcome != "pass" {
			t.Fatalf("outcome=%q", res.Outcome)
		}
		wantPlugins := []RoutePlugin{{Name: "idea-loop", Source: "idea-loop@inline", Version: "0.0.0-test"}}
		if !reflect.DeepEqual(res.Plugins, wantPlugins) {
			t.Fatalf("plugins=%+v, want %+v", res.Plugins, wantPlugins)
		}
		if res.Attempts[0].Trace == nil || res.Attempts[0].Trace.Skills["idea-loop:grill"] != 1 {
			t.Fatalf("trace skills=%+v", res.Attempts[0].Trace)
		}
		if res.Cost <= 0 {
			t.Fatalf("cost=%v", res.Cost)
		}
	})

	t.Run("e2e: an expected skill that the session list does not have is a format error of the case: exit 2, no second run", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {"expect_skills": []any{"idea-loop:no-such-skill"}}},
			plan:  []routePlan{{Skills: []string{"idea-loop:grill"}}},
		})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 2 {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		if !strings.Contains(r.stdout, "用例格式错：idea-loop:no-such-skill 不在会话的 skill 列表里") {
			t.Fatalf("stdout:\n%s", r.stdout)
		}
		if got := routeSessionCount(t, env); got != 1 {
			t.Fatalf("want 1 session, got %d", got)
		}
	})

	t.Run("e2e: a reference that was not read fails; one that was read passes", func(t *testing.T) {
		t.Parallel()
		ref := "skills/productivity/grill/references/x.md"
		env := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {"expect_references": []any{ref}}},
			plan:  []routePlan{{Skills: []string{"idea-loop:grill"}}},
		})
		miss := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if miss.code != 1 || !strings.Contains(miss.stdout, "缺读："+ref) {
			t.Fatalf("miss: code=%d\n%s\n%s", miss.code, miss.stdout, miss.stderr)
		}
		setRoutePlan(t, env, []routePlan{{Skills: []string{"idea-loop:grill"}, Reads: []string{ref}}})
		mustGit(t, env.repo, "commit", "-q", "--allow-empty", "-m", "next head")
		hit := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if hit.code != 0 {
			t.Fatalf("hit: code=%d\n%s\n%s", hit.code, hit.stdout, hit.stderr)
		}
	})

	t.Run(`e2e: the project of a case that the home list does not have, or whose clone is not there, is "环境缺": exit 2, no session`, func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{"grill-a-plan": {"repo": "other-project"}}})
		noList := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if noList.code != 2 || !regexp.MustCompile(`环境缺 .*other-project`).MatchString(noList.stderr) {
			t.Fatalf("noList: code=%d\nstdout:\n%s\nstderr:\n%s", noList.code, noList.stdout, noList.stderr)
		}
		noClone := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {"repo": "other-project"}},
			home:  map[string]string{"other-project": "/nonexistent/clone/dir"},
		})
		r := runRouteCLI(t, noClone, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 2 || !regexp.MustCompile(`环境缺 .*本机 clone /nonexistent/clone/dir 不存在`).MatchString(r.stderr) {
			t.Fatalf("noClone: code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		if routeSessionCount(t, env)+routeSessionCount(t, noClone) != 0 {
			t.Fatal("expected 0 sessions")
		}
	})

	t.Run(`e2e: a case whose project is listed but whose clone lacks the commit is "环境缺" too; one that has it runs there`, func(t *testing.T) {
		t.Parallel()
		other := t.TempDir()
		_ = os.WriteFile(filepath.Join(other, "f.txt"), []byte("x"), 0o644)
		mustGit(t, other, "init", "-q", "-b", "main")
		mustGit(t, other, "add", "-A")
		mustGit(t, other, "commit", "-q", "-m", "c")
		have := strings.TrimSpace(string(mustGit(t, other, "rev-parse", "HEAD")))

		env := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {"repo": "other-project"}},
			home:  map[string]string{"other-project": other},
		})
		missing := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if missing.code != 2 || !strings.Contains(missing.stderr, "里没有提交") {
			t.Fatalf("missing: code=%d\n%s\n%s", missing.code, missing.stdout, missing.stderr)
		}
		ok := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {"repo": "other-project", "commit": have}},
			home:  map[string]string{"other-project": other},
		})
		r := runRouteCLI(t, ok, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 0 {
			t.Fatalf("ok: code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		files := routeSessions(t, ok)[0].Files
		hasF, hasReadme := false, false
		for _, f := range files {
			if f == "f.txt" {
				hasF = true
			}
			if f == "README.md" {
				hasReadme = true
			}
		}
		if !hasF || hasReadme {
			t.Fatalf("session worked in wrong clone: %v", files)
		}
	})

	t.Run("e2e: --list reports a prompt that starts with a slash command and one with a word that gives the test away, exit 2, no session", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{
			"grill-a-plan": {},
			"slash-prompt": {"prompt": "/idea-loop:grill 我的想法"},
			"says-replay":  {"prompt": "这是回放：帮我拷问"},
		}})
		r := runRouteCLI(t, env, []string{"--list"}, nil, nil)
		if r.code != 2 {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		if !regexp.MustCompile(`格式问题 slash-prompt: prompt: .*斜杠命令`).MatchString(r.stdout) ||
			!regexp.MustCompile(`格式问题 says-replay: prompt: .*「回放」`).MatchString(r.stdout) ||
			strings.Contains(r.stdout, "格式问题 grill-a-plan") {
			t.Fatalf("unexpected stdout:\n%s", r.stdout)
		}
		if routeSessionCount(t, env) != 0 {
			t.Fatal("expected 0 sessions")
		}
		run2 := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if run2.code != 2 || routeSessionCount(t, env) != 0 {
			t.Fatalf("--all should exit 2 with 0 sessions, got code=%d sessions=%d", run2.code, routeSessionCount(t, env))
		}
	})

	t.Run("e2e: --list of a good suite shows each case and exits 0; an empty forbid list is a format problem (the field is left out instead)", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{
			"grill-a-plan": {},
			"retro-end":    {"prompt": "这场会话收尾了，提炼一下规则候选", "expect_skills": []any{"idea-loop:retro"}, "forbid_skills": nil},
		}})
		good := runRouteCLI(t, env, []string{"--list"}, nil, nil)
		if good.code != 0 ||
			!regexp.MustCompile(`grill-a-plan[\s\S]*必须加载：idea-loop:grill {2}不该加载：idea-loop:to-spec`).MatchString(good.stdout) ||
			!strings.Contains(good.stdout, "retro-end") {
			t.Fatalf("good: code=%d\n%s\n%s", good.code, good.stdout, good.stderr)
		}
		bad := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{
			"retro-end": {"expect_skills": []any{"idea-loop:retro"}, "forbid_skills": []any{}},
		}})
		r := runRouteCLI(t, bad, []string{"--list"}, nil, nil)
		if r.code != 2 || !strings.Contains(r.stdout, "格式问题 retro-end: forbid_skills") {
			t.Fatalf("bad: code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("e2e: --changed: a reference of one skill runs only the cases that expect it; another skill's description change runs the whole suite; no skill touched runs nothing", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{
			"grill-a-plan": {},
			"retro-end":    {"prompt": "这场会话收尾了，提炼一下规则候选", "expect_skills": []any{"idea-loop:retro"}, "forbid_skills": nil},
		}})
		sk := func(s, rel string) string {
			if rel == "" {
				rel = "SKILL.md"
			}
			return filepath.Join(env.repo, "idea-loop", "skills", "productivity", s, filepath.FromSlash(rel))
		}
		none := runRouteCLI(t, env, []string{"--changed", "with-cases"}, nil, nil)
		if none.code != 0 || !strings.Contains(none.stdout, "没有要跑的路由用例") || routeSessionCount(t, env) != 0 {
			t.Fatalf("none: code=%d sessions=%d\n%s", none.code, routeSessionCount(t, env), none.stdout)
		}

		_ = os.WriteFile(sk("grill", "references/x.md"), []byte("changed\n"), 0o644)
		setRoutePlan(t, env, []routePlan{{Skills: []string{"idea-loop:grill"}}})
		ref := runRouteCLI(t, env, []string{"--changed", "with-cases"}, nil, nil)
		if ref.code != 0 || !strings.Contains(ref.stdout, "只跑期望含 idea-loop:grill 的用例") || len(routeSessions(t, env)) != 1 ||
			!strings.Contains(ref.stdout, "grill-a-plan") || strings.Contains(ref.stdout, "retro-end") {
			t.Fatalf("ref: code=%d\n%s\n%s", ref.code, ref.stdout, ref.stderr)
		}

		_ = os.WriteFile(sk("to-spec", ""), []byte(skillMdText("to-spec", "换了一个描述", "")), 0o644)
		setRoutePlan(t, env, []routePlan{{Skills: []string{"idea-loop:grill"}}, {Skills: []string{"idea-loop:retro"}}})
		desc := runRouteCLI(t, env, []string{"--changed", "with-cases"}, nil, nil)
		if !strings.Contains(desc.stdout, "跑整套：idea-loop:to-spec 的 description 变了") || !strings.Contains(desc.stdout, "2 个用例") {
			t.Fatalf("desc: code=%d\n%s\n%s", desc.code, desc.stdout, desc.stderr)
		}
	})

	t.Run("e2e: --changed with a body-only change of a skill nobody expects runs nothing", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		_ = os.WriteFile(filepath.Join(env.repo, "idea-loop", "skills", "productivity", "to-spec", "SKILL.md"), []byte(skillMdText("to-spec", "to-spec 的描述", "只改了正文")), 0o644)
		r := runRouteCLI(t, env, []string{"--changed", "with-cases"}, nil, nil)
		if r.code != 0 || !strings.Contains(r.stdout, "没有要跑的路由用例") || routeSessionCount(t, env) != 0 {
			t.Fatalf("code=%d sessions=%d\n%s", r.code, routeSessionCount(t, env), r.stdout)
		}
	})

	t.Run("e2e: --changed also picks the cases the diff added: only those, not the suite", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{"grill-a-plan": {}}})
		setRoutePlan(t, env, []routePlan{{Skills: []string{"idea-loop:retro"}}})
		writeRouteCaseJSON(t, routeCaseJSONPath(env, "retro-end"), retroRouteCaseMap(env.commit))
		r := runRouteCLI(t, env, []string{"--changed", "with-cases"}, nil, nil)
		if r.code != 0 || !strings.Contains(r.stdout, "只跑新增或改动的用例 retro-end") || !strings.Contains(r.stdout, "1 个用例（retro-end）") ||
			strings.Contains(r.stdout, "grill-a-plan") || routeSessionCount(t, env) != 1 {
			t.Fatalf("code=%d sessions=%d\n%s\n%s", r.code, routeSessionCount(t, env), r.stdout, r.stderr)
		}
		changed, err := ChangedCaseNames(env.repo, "idea-loop/evals/route", "with-cases")
		if err != nil || !reflect.DeepEqual(changed, []string{"retro-end"}) {
			t.Fatalf("ChangedCaseNames: %v, %v", changed, err)
		}
	})

	t.Run("e2e: --changed picks a case that was committed after the base the PR started from, and one whose case.json was edited", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{
			"grill-a-plan": {},
			"retro-end":    {"prompt": "这场会话收尾了，提炼一下规则候选", "expect_skills": []any{"idea-loop:retro"}, "forbid_skills": nil},
		}})
		setRoutePlan(t, env, []routePlan{{Skills: []string{"idea-loop:grill"}}, {Skills: []string{"idea-loop:retro"}}})
		both := runRouteCLI(t, env, []string{"--changed", "base"}, nil, nil)
		if both.code != 0 || !strings.Contains(both.stdout, "只跑新增或改动的用例 grill-a-plan、retro-end") || routeSessionCount(t, env) != 2 {
			t.Fatalf("both: code=%d sessions=%d\n%s\n%s", both.code, routeSessionCount(t, env), both.stdout, both.stderr)
		}

		edited := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{
			"grill-a-plan": {},
			"retro-end":    {"prompt": "这场会话收尾了，提炼一下规则候选", "expect_skills": []any{"idea-loop:retro"}, "forbid_skills": nil},
		}})
		cm := goodRouteCaseMap()
		cm["commit"] = edited.commit
		cm["known_fail"] = float64(9)
		writeRouteCaseJSON(t, routeCaseJSONPath(edited, "grill-a-plan"), cm)
		one := runRouteCLI(t, edited, []string{"--changed", "with-cases"}, nil, nil)
		if one.code != 0 || !strings.Contains(one.stdout, "1 个用例（grill-a-plan）") || routeSessionCount(t, edited) != 1 {
			t.Fatalf("one: code=%d sessions=%d\n%s\n%s", one.code, routeSessionCount(t, edited), one.stdout, one.stderr)
		}
	})

	t.Run("e2e: --changed with a touched skill and a new case runs both, once each; a case deleted outright selects nothing", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{
			"grill-a-plan": {},
			"retro-end":    {"prompt": "这场会话收尾了，提炼一下规则候选", "expect_skills": []any{"idea-loop:retro"}, "forbid_skills": nil},
		}})
		_ = os.WriteFile(filepath.Join(env.repo, "idea-loop", "skills", "productivity", "grill", "references", "x.md"), []byte("changed\n"), 0o644)
		cm := goodRouteCaseMap()
		cm["commit"] = env.commit
		cm["expect_skills"] = []any{"idea-loop:to-spec"}
		cm["forbid_skills"] = []any{"idea-loop:grill"}
		cm["prompt"] = "讨论清楚了，把它写成一份 spec"
		writeRouteCaseJSON(t, routeCaseJSONPath(env, "to-spec-case"), cm)
		setRoutePlan(t, env, []routePlan{{Skills: []string{"idea-loop:grill"}}, {Skills: []string{"idea-loop:to-spec"}}})
		r := runRouteCLI(t, env, []string{"--changed", "with-cases"}, nil, nil)
		if r.code != 0 ||
			!strings.Contains(r.stdout, "只跑期望含 idea-loop:grill 的用例，加上新增或改动的用例 to-spec-case") ||
			!strings.Contains(r.stdout, "2 个用例（grill-a-plan、to-spec-case）") ||
			routeSessionCount(t, env) != 2 {
			t.Fatalf("code=%d sessions=%d\n%s\n%s", r.code, routeSessionCount(t, env), r.stdout, r.stderr)
		}

		gone := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{
			"grill-a-plan": {},
			"retro-end":    {"prompt": "这场会话收尾了，提炼一下规则候选", "expect_skills": []any{"idea-loop:retro"}, "forbid_skills": nil},
		}})
		_ = os.RemoveAll(filepath.Join(gone.repo, "idea-loop", "evals", "route", "cases", "retro-end"))
		d := runRouteCLI(t, gone, []string{"--changed", "with-cases"}, nil, nil)
		if d.code != 0 || !strings.Contains(d.stdout, "没有要跑的路由用例") || routeSessionCount(t, gone) != 0 {
			t.Fatalf("gone: code=%d sessions=%d\n%s", d.code, routeSessionCount(t, gone), d.stdout)
		}
	})

	t.Run("e2e: --changed exits 1 when a case loads the skill it must not, and 0 when every session loaded the right ones", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {}},
			plan:  []routePlan{{Skills: []string{"idea-loop:to-spec"}}},
		})
		red := runRouteCLI(t, env, []string{"--changed", "base"}, nil, nil)
		if red.code != 1 || !strings.Contains(red.stdout, "缺了：idea-loop:grill") || !strings.Contains(red.stdout, "多了：idea-loop:to-spec") {
			t.Fatalf("red: code=%d\n%s\n%s", red.code, red.stdout, red.stderr)
		}
		green := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {}},
			plan:  []routePlan{{Skills: []string{"idea-loop:grill"}}},
		})
		ok := runRouteCLI(t, green, []string{"--changed", "base"}, nil, nil)
		if ok.code != 0 || !strings.Contains(ok.stdout, "1/1 个用例过") {
			t.Fatalf("ok: code=%d\n%s\n%s", ok.code, ok.stdout, ok.stderr)
		}
		none := runRouteCLI(t, setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{"grill-a-plan": {}}}), []string{"--changed", "with-cases"}, nil, nil)
		if none.code != 0 || !strings.Contains(none.stdout, "没有要跑的路由用例") {
			t.Fatalf("none: code=%d\n%s", none.code, none.stdout)
		}
	})

	t.Run("e2e: the budget set to the cost of one case, three cases: the first is run, the other two are listed as not run, exit 1", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{"case-a": {}, "case-b": {}, "case-c": {}}})
		r := runRouteCLI(t, env, []string{"--all", "--budget", "0.25"}, nil, nil)
		if r.code != 1 || routeSessionCount(t, env) != 1 ||
			!strings.Contains(r.stdout, "没跑（整轮上限 $0.25 到了，算不过）：case-b、case-c") ||
			!strings.Contains(r.stdout, "预计花费约 $1.80") {
			t.Fatalf("code=%d sessions=%d\n%s\n%s", r.code, routeSessionCount(t, env), r.stdout, r.stderr)
		}
	})

	t.Run("e2e: the same content runs once: a new commit that touches nothing under the plugin dir starts no session and prints the last result", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		first := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if first.code != 0 || routeSessionCount(t, env) != 1 {
			t.Fatalf("first: code=%d sessions=%d\n%s\n%s", first.code, routeSessionCount(t, env), first.stdout, first.stderr)
		}
		second := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if second.code != 0 || routeSessionCount(t, env) != 1 ||
			!strings.Contains(second.stdout, "不再起会话，上次的结果") || !strings.Contains(second.stdout, "✓ grill-a-plan：过") {
			t.Fatalf("second: code=%d sessions=%d\n%s", second.code, routeSessionCount(t, env), second.stdout)
		}
		mustGit(t, env.repo, "commit", "-q", "--allow-empty", "-m", "next")
		empty := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if empty.code != 0 || !strings.Contains(empty.stdout, "不再起会话，上次的结果") {
			t.Fatalf("empty: code=%d\n%s", empty.code, empty.stdout)
		}
		_ = os.WriteFile(filepath.Join(env.repo, "README.md"), []byte("a project, edited\n"), 0o644)
		_ = os.MkdirAll(filepath.Join(env.repo, "dyna"), 0o755)
		_ = os.WriteFile(filepath.Join(env.repo, "dyna", "main.go"), []byte("package main\n"), 0o644)
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "outside the plugin")
		outside := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if outside.code != 0 || !strings.Contains(outside.stdout, "不再起会话，上次的结果") ||
			routeSessionCount(t, env) != 1 || len(routeCacheFiles(env)) != 1 {
			t.Fatalf("outside: code=%d sessions=%d files=%v\n%s", outside.code, routeSessionCount(t, env), routeCacheFiles(env), outside.stdout)
		}
	})

	t.Run("e2e: any file under the plugin dir changed, another model, or a changed case reruns; the new content is cached in its own right", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 1 {
			t.Fatal("initial run failed")
		}
		_ = os.WriteFile(routePluginFile(env, "skills", "productivity", "grill", "references", "x.md"), []byte("changed\n"), 0o644)
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "edit a reference")
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 2 {
			t.Fatalf("after ref edit: sessions=%d", routeSessionCount(t, env))
		}
		again := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if !strings.Contains(again.stdout, "不再起会话，上次的结果") || routeSessionCount(t, env) != 2 {
			t.Fatalf("cached after ref edit: sessions=%d\n%s", routeSessionCount(t, env), again.stdout)
		}
		if runRouteCLI(t, env, []string{"--all", "--model", "other"}, nil, nil).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatalf("other model: sessions=%d", routeSessionCount(t, env))
		}
		if !strings.Contains(runRouteCLI(t, env, []string{"--all", "--model", "other"}, nil, nil).stdout, "不再起会话") || routeSessionCount(t, env) != 3 {
			t.Fatalf("other model cached: sessions=%d", routeSessionCount(t, env))
		}
		if runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatalf("same one case as --all: sessions=%d", routeSessionCount(t, env))
		}
		cm := goodRouteCaseMap()
		cm["commit"] = env.commit
		cm["known_fail"] = float64(9)
		writeRouteCaseJSON(t, routeCaseJSONPath(env, "grill-a-plan"), cm)
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "edit the case")
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 4 {
			t.Fatalf("after case edit: sessions=%d", routeSessionCount(t, env))
		}
	})

	t.Run("e2e: a test file under the plugin dir (a name ending in .test.mjs) is not content: adding, editing or deleting one starts no session; any other file there still does", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 1 {
			t.Fatal("initial run failed")
		}
		test1 := routePluginFile(env, "scripts", "some-doc.test.mjs")
		_ = os.MkdirAll(filepath.Dir(test1), 0o755)
		_ = os.WriteFile(test1, []byte("// a comment\n"), 0o644)
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话，上次的结果") {
			t.Fatal("adding .test.mjs should hit cache")
		}
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "add a test")
		_ = os.WriteFile(test1, []byte("// a comment, reworded\n"), 0o644)
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话，上次的结果") {
			t.Fatal("editing .test.mjs should hit cache")
		}
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "edit a test")
		_ = os.Remove(test1)
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话，上次的结果") {
			t.Fatal("deleting .test.mjs should hit cache")
		}
		if routeSessionCount(t, env) != 1 || len(routeCacheFiles(env)) != 1 {
			t.Fatalf("sessions=%d files=%v", routeSessionCount(t, env), routeCacheFiles(env))
		}
		_ = os.WriteFile(routePluginFile(env, "scripts", "helper.mjs"), []byte("export {};\n"), 0o644)
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 2 {
			t.Fatalf("non-test file should rerun: sessions=%d", routeSessionCount(t, env))
		}
		_ = os.WriteFile(routePluginFile(env, "scripts", "test-helper.mjs"), []byte("export {};\n"), 0o644)
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatalf("only .test.mjs ending is excluded: sessions=%d", routeSessionCount(t, env))
		}
	})

	t.Run("e2e: the selected cases are part of the fingerprint: running two of them is not a hit for one of them, and the other way round", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{"case-a": {}, "case-b": {}}})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 2 {
			t.Fatal("--all failed")
		}
		if runRouteCLI(t, env, []string{"--case", "case-a"}, nil, nil).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatalf("single case should miss cache: sessions=%d", routeSessionCount(t, env))
		}
		if !strings.Contains(runRouteCLI(t, env, []string{"--case", "case-a"}, nil, nil).stdout, "不再起会话") || routeSessionCount(t, env) != 3 {
			t.Fatalf("second single case should hit cache: sessions=%d", routeSessionCount(t, env))
		}
	})

	t.Run("e2e: a failure is run again next time (only passes and known failures are kept), at the same content too", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{Skills: []string{"idea-loop:to-spec"}}}})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 1 || routeSessionCount(t, env) != 2 {
			t.Fatal("first fail")
		}
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 1 || routeSessionCount(t, env) != 4 {
			t.Fatalf("failing case must rerun: sessions=%d", routeSessionCount(t, env))
		}
		known := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"grill-a-plan": {"known_fail": float64(77)}},
			plan:  []routePlan{{Skills: []string{"idea-loop:to-spec"}}},
		})
		if runRouteCLI(t, known, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, known) != 2 {
			t.Fatal("known fail first run")
		}
		hit := runRouteCLI(t, known, []string{"--all"}, nil, nil)
		if hit.code != 0 || routeSessionCount(t, known) != 2 || !strings.Contains(hit.stdout, "已知不过 #77") {
			t.Fatalf("known fail cache hit failed: code=%d sessions=%d\n%s", hit.code, routeSessionCount(t, known), hit.stdout)
		}
	})

	t.Run("e2e: uncommitted changes under the plugin dir are the content: the fingerprint is of the working tree, not of the commit", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		retro := routePluginFile(env, "skills", "productivity", "retro", "SKILL.md")
		_ = os.WriteFile(retro, []byte(skillMdText("retro", "retro 的描述", "改了正文，没提交")), 0o644)
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 1 || len(routeCacheFiles(env)) != 1 {
			t.Fatal("dirty tree run failed")
		}
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话，上次的结果") || routeSessionCount(t, env) != 1 {
			t.Fatal("same dirty tree should hit cache")
		}
		_ = os.WriteFile(retro, []byte(skillMdText("retro", "retro 的描述", "又改了一次，还是没提交")), 0o644)
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 2 {
			t.Fatal("further uncommitted edit should rerun")
		}
		_ = os.WriteFile(routePluginFile(env, "skills", "productivity", "grill", "references", "new.md"), []byte("new\n"), 0o644)
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatal("untracked file should rerun")
		}
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "commit what was uncommitted")
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话，上次的结果") || routeSessionCount(t, env) != 3 {
			t.Fatal("committing should not change content fingerprint")
		}
		_ = os.Remove(routePluginFile(env, "skills", "productivity", "grill", "references", "x.md"))
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 4 {
			t.Fatal("deleting file should rerun")
		}
		_ = os.WriteFile(filepath.Join(env.repo, ".gitignore"), []byte("ignored.txt\n"), 0o644)
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "ignore")
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 4 {
			t.Fatal(".gitignore outside plugin should hit cache")
		}
		_ = os.WriteFile(routePluginFile(env, "ignored.txt"), []byte("x\n"), 0o644)
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话") || routeSessionCount(t, env) != 4 {
			t.Fatal("ignored file should not invalidate cache")
		}
	})

	t.Run("e2e: a file in .tmp/route/ that is not named by a fingerprint (a commit id, say) is never read, and is no error", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		head := strings.TrimSpace(string(mustGit(t, env.repo, "rev-parse", "HEAD")))
		cdir := filepath.Join(env.repo, ".tmp", "route")
		_ = os.MkdirAll(cdir, 0o755)
		_ = writeJSONFile(filepath.Join(cdir, head+".json"), map[string]any{
			"head": head, "model": nil, "ranAt": "2026-12-01T00:00:00Z", "spent": 1,
			"results": map[string]any{"grill-a-plan": map[string]any{"case": "grill-a-plan", "outcome": "pass", "ok": true, "lines": []string{"✓ grill-a-plan：过（别处的文件）"}}},
		})
		_ = os.WriteFile(filepath.Join(cdir, strings.Repeat("a", 40)+".json"), []byte("not json at all"), 0o644)
		r := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if r.code != 0 || routeSessionCount(t, env) != 1 || strings.Contains(r.stdout+r.stderr, "别处的文件") || len(routeCacheFiles(env)) != 3 {
			t.Fatalf("code=%d sessions=%d files=%v\n%s\n%s", r.code, routeSessionCount(t, env), routeCacheFiles(env), r.stdout, r.stderr)
		}
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话") {
			t.Fatal("second run should hit new cache")
		}
	})

	t.Run("e2e: without --model the model is the settings' (user level): changing it from opus to sonnet runs again, and a hit says which model the last sessions ran on", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		setRouteUserSettings(t, env, map[string]any{"model": "opus[1m]"})
		if runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"FAKE_MODEL": "claude-opus-5-5"}).code != 0 || routeSessionCount(t, env) != 1 {
			t.Fatal("first opus run failed")
		}
		hit := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if !strings.Contains(hit.stdout, "不再起会话，上次的结果") || !strings.Contains(hit.stdout, "实际用的模型 claude-opus-5-5") || routeSessionCount(t, env) != 1 {
			t.Fatalf("hit failed:\n%s", hit.stdout)
		}
		setRouteUserSettings(t, env, map[string]any{"model": "sonnet"})
		if runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"FAKE_MODEL": "claude-sonnet-5-5"}).code != 0 || routeSessionCount(t, env) != 2 {
			t.Fatalf("sonnet run failed: sessions=%d", routeSessionCount(t, env))
		}
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "实际用的模型 claude-sonnet-5-5") || routeSessionCount(t, env) != 2 {
			t.Fatal("sonnet cache hit failed")
		}
		setRouteUserSettings(t, env, map[string]any{"theme": "dark"})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatalf("default model run failed: sessions=%d", routeSessionCount(t, env))
		}
		setRouteUserSettings(t, env, map[string]any{"theme": "light", "permissions": map[string]any{}})
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话") || routeSessionCount(t, env) != 3 {
			t.Fatal("unrelated settings change should hit cache")
		}
	})

	t.Run("e2e: --model, then ANTHROPIC_MODEL, decide before the settings do: the settings' model changing then is not a change of model", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		setRouteUserSettings(t, env, map[string]any{"model": "opus"})
		if runRouteCLI(t, env, []string{"--all", "--model", "haiku"}, nil, nil).code != 0 || routeSessionCount(t, env) != 1 {
			t.Fatal("haiku flag run failed")
		}
		setRouteUserSettings(t, env, map[string]any{"model": "sonnet"})
		if !strings.Contains(runRouteCLI(t, env, []string{"--all", "--model", "haiku"}, nil, nil).stdout, "不再起会话") || routeSessionCount(t, env) != 1 {
			t.Fatal("settings change ignored when --model given")
		}
		if runRouteCLI(t, env, []string{"--all", "--model", "sonnet"}, nil, nil).code != 0 || routeSessionCount(t, env) != 2 {
			t.Fatal("different --model should rerun")
		}
		if runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"ANTHROPIC_MODEL": "opus"}).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatal("ANTHROPIC_MODEL run failed")
		}
		setRouteUserSettings(t, env, map[string]any{"model": "haiku"})
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"ANTHROPIC_MODEL": "opus"}).stdout, "不再起会话") || routeSessionCount(t, env) != 3 {
			t.Fatal("ANTHROPIC_MODEL beats settings")
		}
		if runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"ANTHROPIC_MODEL": "sonnet"}).code != 0 || routeSessionCount(t, env) != 4 {
			t.Fatal("changed ANTHROPIC_MODEL should rerun")
		}
	})

	t.Run("e2e: the variables that say which id an alias stands for, in the environment or in the settings' env, are part of the model", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		setRouteUserSettings(t, env, map[string]any{"model": "opus"})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 {
			t.Fatal("initial failed")
		}
		if runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"ANTHROPIC_DEFAULT_OPUS_MODEL": "claude-opus-4-8"}).code != 0 || routeSessionCount(t, env) != 2 {
			t.Fatal("env alias override should rerun")
		}
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"ANTHROPIC_DEFAULT_OPUS_MODEL": "claude-opus-4-8"}).stdout, "不再起会话") {
			t.Fatal("env alias override should hit cache")
		}
		setRouteUserSettings(t, env, map[string]any{"model": "opus", "env": map[string]any{"ANTHROPIC_DEFAULT_OPUS_MODEL": "claude-opus-4-7"}})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatal("settings env alias override should rerun")
		}
		setRouteUserSettings(t, env, map[string]any{"model": "opus", "env": map[string]any{"ANTHROPIC_DEFAULT_OPUS_MODEL": "claude-opus-4-7", "UNRELATED": "1"}})
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话") || routeSessionCount(t, env) != 3 {
			t.Fatal("unrelated settings env var should hit cache")
		}
	})

	t.Run("e2e: the project's settings (as of the case's commit) beat the user's: the user changing the model is no change when the project has one", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{projectSettings: map[string]any{"model": "sonnet"}})
		setRouteUserSettings(t, env, map[string]any{"model": "opus"})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 || routeSessionCount(t, env) != 1 {
			t.Fatal("initial failed")
		}
		setRouteUserSettings(t, env, map[string]any{"model": "haiku"})
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话") || routeSessionCount(t, env) != 1 {
			t.Fatal("project settings beat user settings")
		}
		_ = writeJSONFile(filepath.Join(env.repo, ".claude", "settings.json"), map[string]any{"model": "opus"})
		if !strings.Contains(runRouteCLI(t, env, []string{"--all"}, nil, nil).stdout, "不再起会话") || routeSessionCount(t, env) != 1 {
			t.Fatal("working tree .claude/settings.json is not the commit's")
		}
	})

	t.Run("e2e: CLAUDE_CONFIG_DIR moves the user settings, as it does for Claude Code", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		other := filepath.Join(env.root, "other-config")
		_ = os.MkdirAll(other, 0o755)
		setRouteUserSettings(t, env, map[string]any{"model": "opus"})
		_ = writeJSONFile(filepath.Join(other, "settings.json"), map[string]any{"model": "sonnet"})
		if runRouteCLI(t, env, []string{"--all"}, nil, nil).code != 0 {
			t.Fatal("initial failed")
		}
		if runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"CLAUDE_CONFIG_DIR": other}).code != 0 || routeSessionCount(t, env) != 2 {
			t.Fatal("CLAUDE_CONFIG_DIR should rerun")
		}
		_ = writeJSONFile(filepath.Join(other, "settings.json"), map[string]any{"model": "haiku"})
		if runRouteCLI(t, env, []string{"--all"}, nil, map[string]string{"CLAUDE_CONFIG_DIR": other}).code != 0 || routeSessionCount(t, env) != 3 {
			t.Fatal("edited CLAUDE_CONFIG_DIR settings should rerun")
		}
	})

	t.Run("e2e: a session is given at most 6 turns and 3 minutes and ends when it starts an agent; what happened before that is judged", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{Skills: []string{"idea-loop:grill"}, Agent: true}}})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 0 {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		s := routeSessions(t, env)[0]
		argAfter := func(args []string, flag string) string {
			for i := 0; i+1 < len(args); i++ {
				if args[i] == flag {
					return args[i+1]
				}
			}
			return ""
		}
		if got := argAfter(s.Args, "--max-turns"); got != "6" {
			t.Fatalf("claude --max-turns=%q, want 6 (args=%v)", got, s.Args)
		}
		if RouteMaxTurns != 6 || RouteTimeoutSec != 180 {
			t.Fatalf("limits changed: maxTurns=%d timeoutSec=%d", RouteMaxTurns, RouteTimeoutSec)
		}
		if argAfter(s.Args, "--plugin-dir") == "" {
			t.Fatalf("missing --plugin-dir in %v", s.Args)
		}
		if !strings.Contains(r.stdout, "起了 agent 或开了浏览器（Agent）") {
			t.Fatalf("missing escalation stop reason:\n%s", r.stdout)
		}

		few := setupRouteE2E(t, routeE2ESetupOpts{cases: map[string]map[string]any{"grill-a-plan": {"max_turns": float64(2)}}})
		if runRouteCLI(t, few, []string{"--case", "grill-a-plan"}, nil, nil).code != 0 {
			t.Fatal("max_turns=2 run failed")
		}
		if got := argAfter(routeSessions(t, few)[0].Args, "--max-turns"); got != "2" {
			t.Fatalf("claude --max-turns=%q, want 2", got)
		}
	})

	t.Run("e2e: the session has no gh login and its working copy is not named after a test", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, map[string]string{"GH_TOKEN": "ghp_secret"})
		if r.code != 0 {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
		s := routeSessions(t, env)[0]
		if s.GH != nil {
			t.Fatalf("expected GH_TOKEN stripped, got %q", *s.GH)
		}
		if regexp.MustCompile(`(?i)route|retro|replay|before|after|eval`).MatchString(s.Cwd + s.PluginDir) {
			t.Fatalf("revealing path: cwd=%q pluginDir=%q", s.Cwd, s.PluginDir)
		}
		if s.Prompt != goodRouteCase().Prompt {
			t.Fatalf("prompt=%q, want %q", s.Prompt, goodRouteCase().Prompt)
		}
	})

	t.Run(`e2e: a session that hit the usage limit, right away or after loading the right skill, is "没有产出": exit 5, no second run, not listed as 不过`, func(t *testing.T) {
		t.Parallel()
		for _, p := range []routePlan{{Limit: true}, {Limit: true, Skills: []string{"idea-loop:grill"}}} {
			env := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{p}})
			r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
			if r.code != 5 || routeSessionCount(t, env) != 1 ||
				!strings.Contains(r.stdout, "✗ grill-a-plan：没有产出：撞了用量上限（You've hit your weekly limit · resets 5am (Asia/Shanghai)）") ||
				!strings.Contains(r.stdout, "\n没有产出：grill-a-plan\n") || strings.Contains(r.stdout, "不过：") {
				t.Errorf("%+v: code=%d sessions=%d\n%s\n%s", p, r.code, routeSessionCount(t, env), r.stdout, r.stderr)
			}
		}
	})

	t.Run("e2e: a case with no result and a case that loads wrong are summed up on their own lines", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{"case-a": {}, "case-b": {}},
			plan:  []routePlan{{Limit: true}, {Skills: []string{"idea-loop:to-spec"}}},
		})
		r := runRouteCLI(t, env, []string{"--all"}, nil, nil)
		if r.code != 5 || routeSessionCount(t, env) != 3 || !strings.Contains(r.stdout, "\n没有产出：case-a\n") || !strings.Contains(r.stdout, "\n不过：case-b\n") {
			t.Fatalf("code=%d sessions=%d\n%s\n%s", r.code, routeSessionCount(t, env), r.stdout, r.stderr)
		}
	})

	t.Run(`e2e: a session that never started (no init event) is "没有产出": exit 5`, func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{NoInit: true}}})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if r.code != 5 || !strings.Contains(r.stdout, "没有产出") {
			t.Fatalf("code=%d\n%s\n%s", r.code, r.stdout, r.stderr)
		}
	})
}
