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

// fakeCoreClaudeScript plays the worker and the Claude judge for `--core` runs. The worker finds its case from
// "CASE:<name>" in the prompt and its side from the plugin it was given: "with" when every marker in
// FAKE_CORE_MARKERS is still in the plugin, "without" when none is, "old" when --model is FAKE_OLD_MODEL. It answers
// from FAKE_CORE_PLAN ({case: {with: [...], without: [...], old: "yes"|"no"|"fail"|"judgefail"|"limit"|"judgelimit"}}), the
// n-th call of a side taking the n-th answer (the last one repeats); "judgefail" makes the judge of that product exit
// with no result; "limit" and "judgelimit" end the worker's and the judge's session on the usage limit. It logs what it saw to FAKE_LOG.peek.
const fakeCoreClaudeScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
const model = args.includes('--model') ? args[args.indexOf('--model') + 1] : '';
fs.appendFileSync(process.env.FAKE_LOG, (pd ? 'worker' : 'judge') + '\n');
const emit = (o) => process.stdout.write(JSON.stringify({ session_id: 'fake-session', ...o }) + '\n');
const done = (text) => emit({ type: 'result', result: text, total_cost_usd: 0.1, num_turns: 1, duration_ms: 2, modelUsage: { fake: {} } });
const limited = () => { emit({ type: 'result', subtype: 'success', is_error: true, num_turns: 1, total_cost_usd: 0.07, api_error_status: 429, api_error: 'usage_limit_reached', result: "You've hit your weekly limit · resets 5am (Asia/Shanghai)" }); process.exitCode = 1; };

if (pd) {
  const name = (/CASE:([a-z0-9-]+)/.exec(prompt) || [])[1];
  const markers = JSON.parse(process.env.FAKE_CORE_MARKERS || '[]');
  const present = markers.map((m) => {
    const f = path.join(pd, m.path);
    return fs.existsSync(f) && fs.readFileSync(f, 'utf8').includes(m.marker);
  });
  let side = present.every(Boolean) ? 'with' : present.some(Boolean) ? 'partial' : 'without';
  if (model && model === process.env.FAKE_OLD_MODEL) side = 'old';
  const peekFile = process.env.FAKE_LOG + '.peek';
  const prior = fs.existsSync(peekFile) ? fs.readFileSync(peekFile, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)).filter((p) => p.name === name && p.side === side).length : 0;
  fs.appendFileSync(peekFile, JSON.stringify({ name, side, model, present }) + '\n');
  const plan = (JSON.parse(process.env.FAKE_CORE_PLAN || '{}')[name]) || {};
  let answer = plan[side] ?? 'yes';
  if (Array.isArray(answer)) answer = answer[Math.min(prior, answer.length - 1)];
  if (answer === 'fail') process.exit(1);
  if (answer === 'limit') limited();
  else done(answer === 'judgelimit' ? 'HIGH_QUALITY JUDGE_LIMIT' : answer === 'no' ? 'LOW_QUALITY' : answer === 'judgefail' ? 'HIGH_QUALITY JUDGE_FAIL' : 'HIGH_QUALITY');
} else {
  if (prompt.includes('JUDGE_FAIL')) process.exit(1);
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const answer = (s) => (s.includes('LOW_QUALITY') ? '否' : '是');
  if (prompt.includes('JUDGE_LIMIT')) limited();
  else done(JSON.stringify({ A: { answer: answer(a), cite: 'A' }, B: { answer: answer(b), cite: 'B' } }));
}
`

const (
	coreMotion   = "skills/design/uiux-design/references/design/motion.md"
	coreCritique = "skills/design/uiux-design/references/design/critique.md"
)

type coreE2eEnv struct {
	ablationE2eEnv
	home string
}

func setupCoreE2e(t *testing.T, cases map[string][]any) coreE2eEnv {
	t.Helper()
	env := setupAblationE2e(t, "small")
	if err := os.WriteFile(env.bin, []byte(fakeCoreClaudeScript), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
	if err != nil {
		t.Fatal(err)
	}
	var base map[string]any
	if err := json.Unmarshal(raw, &base); err != nil {
		t.Fatal(err)
	}
	for name, guards := range cases {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		m["prompt"] = "CASE:" + name + " 给结果页顶部加一个徽章组件"
		m["core"] = true
		if guards != nil {
			m["guards"] = guards
		}
		dir := filepath.Join(env.casesRoot, "cases", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writeJSONFile(filepath.Join(dir, "case.json"), m); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "annotations.md"), []byte("# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := filepath.Join(env.root, "home")
	if err := os.MkdirAll(h, 0o755); err != nil {
		t.Fatal(err)
	}
	return coreE2eEnv{ablationE2eEnv: env, home: h}
}

func (e coreE2eEnv) run(t *testing.T, args []string, extra map[string]string) ablationCliResult {
	t.Helper()
	all := map[string]string{
		"HOME":              e.home,
		"FAKE_CORE_MARKERS": `[{"path":"` + coreMotion + `","marker":"关键条款"},{"path":"` + coreCritique + `","marker":"视觉评审"}]`,
	}
	for k, v := range extra {
		all[k] = v
	}
	return runAblationCli(t, e.ablationE2eEnv, "ablate", args, all)
}

func (e coreE2eEnv) runsFile() string {
	return EvolveRunsPath(e.home)
}

func readCoreResult(t *testing.T, stdout string) CoreResult {
	t.Helper()
	m := regexp.MustCompile(`run dir: (.+)`).FindStringSubmatch(stdout)
	if m == nil {
		t.Fatalf("missing run dir in stdout:\n%s", stdout)
	}
	b, err := os.ReadFile(filepath.Join(strings.TrimSpace(m[1]), "core-result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var res CoreResult
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

type corePeek struct {
	Name    string `json:"name"`
	Side    string `json:"side"`
	Model   string `json:"model"`
	Present []bool `json:"present"`
}

func readCorePeeks(t *testing.T, env coreE2eEnv) []corePeek {
	t.Helper()
	b, err := os.ReadFile(env.log + ".peek")
	if err != nil {
		return nil
	}
	var out []corePeek
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var p corePeek
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func bothGuards() []any {
	return []any{map[string]any{"path": coreMotion, "section": "关键条款"}, coreCritique}
}

func TestCoreGuards(t *testing.T) {
	_, plugin := makeAblatePluginFixture(t)
	if err := os.WriteFile(filepath.Join(plugin, "skills", "multi.md"), []byte("# Multi\n\n## 甲\n\n甲规则：  先做 A。\n\n## 乙\n\n乙规则。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugin, "skills", "whole.md"), []byte("# Whole\n\n整份规则的第一句。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("a core case with no guards, a guard path not in the plugin, or a section the file lacks is a problem", func(t *testing.T) {
		if ps := GuardProblems(plugin, Case{Name: "x", Core: true}); len(ps) != 1 || !strings.Contains(ps[0], "guards") {
			t.Fatalf("no guards: %v", ps)
		}
		ps := GuardProblems(plugin, Case{Guards: []Guard{{Path: "skills/nope.md"}, {Path: "skills/multi.md", Section: "丙"}, {Path: "skills/multi.md", Section: "甲"}}})
		if len(ps) != 2 || !strings.Contains(ps[0], "skills/nope.md") || !strings.Contains(ps[1], "丙") {
			t.Fatalf("problems: %v", ps)
		}
		if ps := GuardProblems(plugin, Case{Guards: []Guard{{Path: "skills/whole.md"}, {Path: "skills/multi.md", Section: "## 乙"}}}); len(ps) != 0 {
			t.Fatalf("valid guards flagged: %v", ps)
		}
	})

	t.Run("the without copy takes out every guard of the case and leaves the plugin and the other sections alone", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "idea-loop")
		got, err := PrepareGuardsRemovedPlugin(plugin, []Guard{{Path: "skills/multi.md", Section: "甲"}, {Path: "skills/whole.md"}}, dest)
		if err != nil {
			t.Fatal(err)
		}
		multi, _ := os.ReadFile(filepath.Join(dest, "skills", "multi.md"))
		if strings.Contains(string(multi), "甲规则") || !strings.Contains(string(multi), "乙规则") {
			t.Fatalf("section removal wrong:\n%s", multi)
		}
		if fileExists(filepath.Join(dest, "skills", "whole.md")) {
			t.Fatal("whole.md should be gone")
		}
		if !fileExists(filepath.Join(plugin, "skills", "whole.md")) {
			t.Fatal("source plugin touched")
		}
		want := []RemovedRule{
			{Path: "skills/multi.md", Section: "甲", Excerpt: "甲规则： 先做 A。"},
			{Path: "skills/whole.md", Excerpt: "整份规则的第一句。"},
		}
		if !reflect.DeepEqual(got.Removed, want) || !reflect.DeepEqual(got.TargetFiles, []string{"skills/multi.md", "skills/whole.md"}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("the estimate is cases x 2 sides x runs at the median and the p90 of one side", func(t *testing.T) {
		if got := EstimateCoreCostUsd(3, 3); got != (CostRange{Low: 15.3, High: 35.64}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("the runs record appends one line per run and the last line is what --last-run reads", func(t *testing.T) {
		path := EvolveRunsPath(t.TempDir())
		if last, err := ReadLastEvolveRun(path); err != nil || last != nil {
			t.Fatalf("missing file: %v %v", last, err)
		}
		if got := FormatLastEvolveRun(nil); !strings.Contains(got, "还没跑过") {
			t.Fatal(got)
		}
		for _, m := range []string{"model-a", "model-b"} {
			if err := AppendEvolveRun(path, EvolveRun{Date: "2026-12-10", Model: m, PluginVersion: "1.0.0", Cases: []EvolveRunCase{{Case: "c", Kind: "useful"}}}); err != nil {
				t.Fatal(err)
			}
		}
		last, err := ReadLastEvolveRun(path)
		if err != nil || last == nil || last.Model != "model-b" {
			t.Fatalf("last: %+v %v", last, err)
		}
		if got := FormatLastEvolveRun(last); !strings.Contains(got, "model-b") || !strings.Contains(got, "2026-12-10") {
			t.Fatal(got)
		}
	})
}

func TestCoreCasesCoverage(t *testing.T) {
	plugin := filepath.Join("..", "..", "..", "idea-loop")
	root := filepath.Join(plugin, "evals", "retro")
	if _, err := os.Stat(filepath.Join(root, "cases")); err != nil {
		t.Skip("idea-loop plugin not present at relative path")
	}
	cases, err := LoadCases(root)
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	for _, c := range cases {
		if !c.Core {
			continue
		}
		for _, p := range GuardProblems(plugin, c) {
			bad = append(bad, c.Name+": "+p)
		}
	}
	if len(bad) != 0 {
		t.Fatalf("core: true 的用例都要有 guards，且 guards 指的文件和小节在插件里存在：\n%s", strings.Join(bad, "\n"))
	}
}

func TestCoreE2E(t *testing.T) {
	t.Run("with the cap set to one case's cost, only the first of three core cases runs and the other two are listed as not run", func(t *testing.T) {
		env := setupCoreE2e(t, map[string][]any{"alpha": bothGuards(), "beta": bothGuards(), "gamma": bothGuards()})
		r := env.run(t, []string{"--core", "--model", "new-m", "--runs", "1", "--budget", "0.2"}, nil)
		if r.code != 0 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		for _, want := range []string{"3 个用例", "各 1 次", "共 6 次会话", "$5.10–$11.88", "整轮上限：$0.20"} {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("pre-run summary missing %q:\n%s", want, r.stdout)
			}
		}
		res := readCoreResult(t, r.stdout)
		if len(res.Cases) != 1 || res.Cases[0].Case != "alpha" || !reflect.DeepEqual(res.NotRun, []string{"beta", "gamma"}) {
			t.Fatalf("cases=%+v notRun=%v", res.Cases, res.NotRun)
		}
		if !strings.Contains(r.stdout, "没跑（超预算，上限 $0.20）：beta、gamma") {
			t.Fatalf("report should list the cases not run:\n%s", r.stdout)
		}
		workers := 0
		for _, c := range r.calls {
			if c == "worker" {
				workers++
			}
		}
		if workers != 2 {
			t.Fatalf("workers=%d", workers)
		}
	})

	t.Run("the without side lacks every guard of a case with two guards, the with side has both, and an internalized case lands in the removable table", func(t *testing.T) {
		env := setupCoreE2e(t, map[string][]any{"alpha": bothGuards()})
		r := env.run(t, []string{"--core", "--model", "new-m", "--runs", "1"}, nil)
		if r.code != 0 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		peeks := readCorePeeks(t, env)
		var with, without []bool
		for _, p := range peeks {
			switch p.Side {
			case "with":
				with = p.Present
			case "without":
				without = p.Present
			default:
				t.Fatalf("unexpected side %q (only some guards removed?): %+v", p.Side, p)
			}
		}
		if !reflect.DeepEqual(with, []bool{true, true}) || !reflect.DeepEqual(without, []bool{false, false}) {
			t.Fatalf("with=%v without=%v", with, without)
		}
		res := readCoreResult(t, r.stdout)
		if len(res.Cases) != 1 || res.Cases[0].Kind != "internalized" || len(res.Cases[0].Guards) != 2 {
			t.Fatalf("cases: %+v", res.Cases)
		}
		if !strings.Contains(r.stdout, "| `alpha` | `"+coreMotion+" § 关键条款` | 动效必须克制。 | 1/1 | 1/1 |") ||
			!strings.Contains(r.stdout, "|  | `"+coreCritique+"` | 视觉评审标准。 |  |  |") {
			t.Fatalf("removable table missing rows:\n%s", r.stdout)
		}
	})

	t.Run("a core case without guards, or with a guard the plugin does not have, exits 2 naming it before any session", func(t *testing.T) {
		for name, guards := range map[string][]any{
			"no-guards":   nil,
			"bad-path":    {"skills/does-not-exist.md"},
			"bad-section": {map[string]any{"path": coreMotion, "section": "没有这节"}},
		} {
			env := setupCoreE2e(t, map[string][]any{"fine": bothGuards(), name: guards})
			r := env.run(t, []string{"--core", "--model", "new-m"}, nil)
			if r.code != 2 || !strings.Contains(r.stderr, name+": guards:") || strings.Contains(r.stderr, "fine:") || len(r.calls) != 0 {
				t.Errorf("%s: code=%d stderr=%q calls=%v", name, r.code, r.stderr, r.calls)
			}
		}
	})

	t.Run("--core with a plugin path, --case or --cases, or without --model exits 2", func(t *testing.T) {
		env := setupCoreE2e(t, map[string][]any{"alpha": bothGuards()})
		for _, args := range [][]string{
			{"--core", "--model", "m", coreMotion},
			{"--core", "--model", "m", "--case", "alpha"},
			{"--core", "--model", "m", "--cases", "alpha"},
			{"--core"},
			{"--last-run", "--core"},
		} {
			r := env.run(t, args, nil)
			if r.code != 2 || len(r.calls) != 0 {
				t.Errorf("%v: code=%d stderr=%q", args, r.code, r.stderr)
			}
		}
	})

	t.Run("a finished run appends one line to runs.jsonl with date, model, plugin version and each case's counts and kind, and --last-run reads it", func(t *testing.T) {
		env := setupCoreE2e(t, map[string][]any{"alpha": bothGuards(), "beta": bothGuards()})
		none := env.run(t, []string{"--last-run"}, nil)
		if none.code != 0 || !strings.Contains(none.stdout, "还没跑过") {
			t.Fatalf("no record: code=%d stdout=%q stderr=%q", none.code, none.stdout, none.stderr)
		}
		r := env.run(t, []string{"--core", "--model", "new-m", "--runs", "1"}, map[string]string{
			"FAKE_CORE_PLAN": `{"beta":{"without":"no"}}`,
		})
		if r.code != 0 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		b, err := os.ReadFile(env.runsFile())
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(b)), "\n")
		if len(lines) != 1 {
			t.Fatalf("lines: %q", lines)
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
			t.Fatal(err)
		}
		keys := []string{}
		for k := range rec {
			keys = append(keys, k)
		}
		if len(keys) != 4 || rec["model"] != "new-m" || !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(rec["date"].(string)) {
			t.Fatalf("record: %s", lines[0])
		}
		var typed EvolveRun
		_ = json.Unmarshal([]byte(lines[0]), &typed)
		want := []EvolveRunCase{
			{Case: "alpha", With: AblationSideCount{Yes: 1, Valid: 1}, Without: AblationSideCount{Yes: 1, Valid: 1}, Kind: "internalized"},
			{Case: "beta", With: AblationSideCount{Yes: 1, Valid: 1}, Without: AblationSideCount{Yes: 0, Valid: 1}, Kind: "useful"},
		}
		if !reflect.DeepEqual(typed.Cases, want) {
			t.Fatalf("cases: %+v", typed.Cases)
		}
		last := env.run(t, []string{"--last-run"}, nil)
		if last.code != 0 || !strings.Contains(last.stdout, "模型 new-m") || !strings.Contains(last.stdout, typed.Date) {
			t.Fatalf("last run: code=%d stdout=%q", last.code, last.stdout)
		}
	})

	t.Run("a session with no result skips that case: the others are classified, the run still writes its result and record, and exits 5", func(t *testing.T) {
		env := setupCoreE2e(t, map[string][]any{"alpha": bothGuards(), "beta": bothGuards(), "gamma": bothGuards()})
		r := env.run(t, []string{"--core", "--model", "new-m", "--runs", "3"}, map[string]string{
			"FAKE_CORE_PLAN": `{"beta":{"without":["yes","fail","yes"]},"gamma":{"without":"no"}}`,
		})
		if r.code != ExitNoResult {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		res := readCoreResult(t, r.stdout)
		if len(res.Cases) != 2 || res.Cases[0].Case != "alpha" || res.Cases[0].Kind != "internalized" || res.Cases[1].Case != "gamma" || res.Cases[1].Kind != "useful" {
			t.Fatalf("cases: %+v", res.Cases)
		}
		if len(res.NoResult) != 1 || res.NoResult[0].Case != "beta" || res.NoResult[0].Run != 2 || res.NoResult[0].Side != "不带" {
			t.Fatalf("noResult: %+v", res.NoResult)
		}
		if !strings.Contains(r.stdout, "没跑成（会话无产出）：beta（第 2 次「不带」") {
			t.Fatalf("report should list the case with no result:\n%s", r.stdout)
		}
		b, err := os.ReadFile(env.runsFile())
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(b)), "\n")
		if len(lines) != 1 {
			t.Fatalf("lines: %q", lines)
		}
		var rec struct {
			Cases []map[string]any `json:"cases"`
		}
		if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
			t.Fatal(err)
		}
		if len(rec.Cases) != 3 || rec.Cases[1]["case"] != "beta" || rec.Cases[1]["kind"] != "no-result" {
			t.Fatalf("record: %s", lines[0])
		}
		if _, ok := rec.Cases[1]["with"]; ok {
			t.Fatalf("a case with no result records no counts: %s", lines[0])
		}
		if _, ok := rec.Cases[1]["without"]; ok {
			t.Fatalf("a case with no result records no counts: %s", lines[0])
		}
	})

	t.Run("a session or a judge that hit the usage limit: its case is 没跑成, the next one runs, what it cost counts as spent", func(t *testing.T) {
		for _, tc := range []struct {
			answer, side string
			cost         float64
		}{
			{"limit", "不带", 0.1 + 0.07 + 0.3},
			{"judgelimit", "判官", 0.1 + 0.1 + 0.07 + 0.3},
		} {
			env := setupCoreE2e(t, map[string][]any{"alpha": bothGuards(), "beta": bothGuards()})
			r := env.run(t, []string{"--core", "--model", "new-m", "--runs", "1"}, map[string]string{
				"RETRO_CODEX_BIN": "",
				"FAKE_CORE_PLAN":  `{"alpha":{"without":"` + tc.answer + `"}}`,
			})
			if r.code != ExitNoResult {
				t.Fatalf("%s: code=%d\nstdout:\n%s\nstderr:\n%s", tc.answer, r.code, r.stdout, r.stderr)
			}
			res := readCoreResult(t, r.stdout)
			if len(res.Cases) != 1 || res.Cases[0].Case != "beta" || len(res.NoResult) != 1 || res.NoResult[0].Case != "alpha" ||
				res.NoResult[0].Side != tc.side || !strings.Contains(res.NoResult[0].Message, "撞了用量上限") || res.Cost != round2(tc.cost) {
				t.Errorf("%s: cases=%+v noResult=%+v cost=%v", tc.answer, res.Cases, res.NoResult, res.Cost)
			}
		}
	})

	t.Run("a regression candidate is rerun once on the previous run's model: confirmed, old model also fails, or unconfirmed", func(t *testing.T) {
		for _, tc := range []struct {
			name, prevModel, old, wantConfirm, wantReason string
			wantOldCalls                                  int
		}{
			{"confirmed", "old-m", "yes", ConfirmConfirmed, "", 1},
			{"old model also no", "old-m", "no", ConfirmOldModelNo, "", 1},
			{"no previous record", "", "yes", ConfirmUnconfirmed, "没有上一次", 0},
			{"old model cannot run", "old-m", "fail", ConfirmUnconfirmed, "旧模型跑不起来", 1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				env := setupCoreE2e(t, map[string][]any{"alpha": bothGuards()})
				if tc.prevModel != "" {
					if err := AppendEvolveRun(env.runsFile(), EvolveRun{Date: "2026-06-01", Model: tc.prevModel, PluginVersion: "0.1.0"}); err != nil {
						t.Fatal(err)
					}
				}
				r := env.run(t, []string{"--core", "--model", "new-m", "--runs", "3"}, map[string]string{
					"FAKE_OLD_MODEL": "old-m",
					"FAKE_CORE_PLAN": `{"alpha":{"with":["yes","no","yes"],"old":"` + tc.old + `"}}`,
				})
				if r.code != 0 {
					t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
				}
				res := readCoreResult(t, r.stdout)
				c := res.Cases[0]
				if c.Kind != "regression" || c.Baseline != (AblationSideCount{Yes: 2, Valid: 3}) || c.Confirm != tc.wantConfirm || !strings.Contains(c.ConfirmReason, tc.wantReason) {
					t.Fatalf("case: %+v", c)
				}
				oldCalls := 0
				for _, p := range readCorePeeks(t, env) {
					if p.Side == "old" {
						oldCalls++
						if !reflect.DeepEqual(p.Present, []bool{true, true}) {
							t.Errorf("old model ran without the full plugin: %+v", p)
						}
					}
				}
				if oldCalls != tc.wantOldCalls {
					t.Fatalf("old-model calls=%d want %d", oldCalls, tc.wantOldCalls)
				}
				if !strings.Contains(r.stdout, "| `alpha` | 2/3 | "+tc.wantConfirm) {
					t.Fatalf("regression table missing:\n%s", r.stdout)
				}
			})
		}
	})

	t.Run("a confirm rerun with no judge result still costs its session; past the cap the next is not rerun", func(t *testing.T) {
		env := setupCoreE2e(t, map[string][]any{"alpha": bothGuards(), "beta": bothGuards()})
		if err := AppendEvolveRun(env.runsFile(), EvolveRun{Date: "2026-06-01", Model: "old-m", PluginVersion: "0.1.0"}); err != nil {
			t.Fatal(err)
		}
		r := env.run(t, []string{"--core", "--model", "new-m", "--runs", "3", "--budget", "1.85"}, map[string]string{
			"FAKE_OLD_MODEL":  "old-m",
			"RETRO_CODEX_BIN": "",
			"FAKE_CORE_PLAN":  `{"alpha":{"with":["yes","no","yes"],"old":"judgefail"},"beta":{"with":["yes","no","yes"],"old":"yes"}}`,
		})
		if r.code != 0 {
			t.Fatalf("code=%d\nstdout:\n%s\nstderr:\n%s", r.code, r.stdout, r.stderr)
		}
		res := readCoreResult(t, r.stdout)
		if len(res.Cases) != 2 {
			t.Fatalf("cases: %+v", res.Cases)
		}
		alpha, beta := res.Cases[0], res.Cases[1]
		if alpha.Confirm != ConfirmUnconfirmed || !strings.Contains(alpha.ConfirmReason, "判官") || alpha.Cost != 1.0 {
			t.Fatalf("alpha: %+v", alpha)
		}
		if beta.Confirm != ConfirmUnconfirmed || !strings.Contains(beta.ConfirmReason, "整轮上限") || beta.Cost != 0.9 {
			t.Fatalf("beta: %+v", beta)
		}
		if res.Cost != 1.9 {
			t.Fatalf("run cost=%v want 1.9", res.Cost)
		}
	})
}
