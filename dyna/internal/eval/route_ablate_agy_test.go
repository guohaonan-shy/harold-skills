package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakeRouteAgyScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const pIdx = args.indexOf('-p');
const prompt = pIdx >= 0 && pIdx + 1 < args.length ? args[pIdx + 1] : fs.readFileSync(0, 'utf8');
const cwd = process.cwd();
const pluginDir = path.join(cwd, '.agents', 'plugins', 'idea-loop');
const log = process.env.FAKE_AGY_LOG;
const n = fs.existsSync(log) ? fs.readFileSync(log, 'utf8').split('\n').filter(Boolean).length : 0;
fs.appendFileSync(log, 'agy-route\n');

const listRel = (dir, base = '') => {
  if (!fs.existsSync(dir)) return [];
  let out = [];
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const rel = base ? base + '/' + e.name : e.name;
    const full = path.join(dir, e.name);
    if (e.isDirectory()) out = out.concat(listRel(full, rel));
    else out.push(rel);
  }
  return out.sort();
};
const rulesDir = path.join(cwd, '.agents', 'rules');
const rules = {};
for (const rel of listRel(rulesDir)) {
  rules[rel] = fs.readFileSync(path.join(rulesDir, rel), 'utf8');
}
fs.appendFileSync(log + '.json', JSON.stringify({
  args,
  prompt,
  cwd,
  pluginFiles: listRel(pluginDir),
  rules,
}) + '\n');

const plans = JSON.parse(fs.readFileSync(process.env.FAKE_PLAN, 'utf8'));
const plan = plans[Math.min(n, plans.length - 1)];
let stepIdx = 0;
const emit = (o) => process.stdout.write(JSON.stringify({ conversation_id: 'agy-route-' + n, ...o }) + '\n');
if (plan.noInit) process.exit(1);
emit({ event: 'init', init: { cwd, model: 'gemini-3-pro', tools: ['read_file', 'run_command', 'invoke_subagent'], permission_mode: 'dangerously_skip_permissions' } });
if (plan.limit) {
  emit({ event: 'result', result: { status: 'ERROR', error: '429 quota exceeded for Antigravity', num_turns: 1, duration_seconds: 0.3 } });
  process.exitCode = 1;
} else {
  for (const r of plan.reads ?? []) {
    emit({
      event: 'step_update',
      step_update: {
        step_index: ++stepIdx,
        state: 'DONE',
        step_type: 'tool',
        tool_name: 'read_file',
        tool_info: { name: 'read_file', parameters: { Path: path.join(pluginDir, r) } },
      },
    });
  }
  emit({
    event: 'result',
    result: {
      status: 'SUCCESS',
      response: 'done',
      num_turns: 1,
      duration_seconds: 0.5,
      usage: { input_tokens: 40, output_tokens: 10 },
    },
  });
}
`

const fakeAblateAgyScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const pIdx = args.indexOf('-p');
const prompt = pIdx >= 0 && pIdx + 1 < args.length ? args[pIdx + 1] : fs.readFileSync(0, 'utf8');
const cwd = process.cwd();
const pluginDir = path.join(cwd, '.agents', 'plugins', 'idea-loop');
const isWorker = fs.existsSync(path.join(pluginDir, '.claude-plugin', 'plugin.json'));
fs.appendFileSync(process.env.FAKE_LOG, (isWorker ? 'agy-worker' : 'agy-judge') + '\n');

const listRel = (dir, base = '') => {
  if (!fs.existsSync(dir)) return [];
  let out = [];
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const rel = base ? base + '/' + e.name : e.name;
    const full = path.join(dir, e.name);
    if (e.isDirectory()) out = out.concat(listRel(full, rel));
    else out.push(rel);
  }
  return out.sort();
};

let stepIdx = 0;
const emit = (o) => process.stdout.write(JSON.stringify({ conversation_id: 'agy-ablate-1', ...o }) + '\n');
emit({ event: 'init', init: { cwd, model: 'gemini-3-pro', tools: ['read_file', 'run_command'], permission_mode: 'dangerously_skip_permissions' } });

if (isWorker) {
  const rulesDir = path.join(cwd, '.agents', 'rules');
  const rules = {};
  for (const rel of listRel(rulesDir)) {
    rules[rel] = fs.readFileSync(path.join(rulesDir, rel), 'utf8');
  }
  const targetRel = process.env.FAKE_TARGET_REL || 'skills/design/uiux-design/references/design/motion.md';
  const targetMarker = process.env.FAKE_TARGET_MARKER || '关键条款';
  const targetFile = path.join(pluginDir, targetRel);
  const hasTarget = fs.existsSync(targetFile) && fs.readFileSync(targetFile, 'utf8').includes(targetMarker);

  fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({
    kind: 'agy-worker',
    args,
    hasTarget,
    pluginFiles: listRel(pluginDir),
    rules,
  }) + '\n');

  if (process.env.FAKE_AGY_QUOTA === '1') {
    emit({ event: 'result', result: { status: 'ERROR', error: '429 quota exceeded for Antigravity', num_turns: 1, duration_seconds: 0.4 } });
    process.exitCode = 1;
  } else {
    if (hasTarget) {
      emit({
        event: 'step_update',
        step_update: {
          step_index: ++stepIdx,
          state: 'DONE',
          step_type: 'tool',
          tool_name: 'read_file',
          tool_info: { name: 'read_file', parameters: { Path: targetFile } },
        },
      });
    }
    emit({
      event: 'result',
      result: {
        status: 'SUCCESS',
        response: hasTarget ? 'HIGH_QUALITY' : 'LOW_QUALITY',
        num_turns: 1,
        duration_seconds: 0.8,
        usage: { input_tokens: 100, output_tokens: 30 },
      },
    });
  }
} else {
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const ans = (s) => (s.includes('LOW_QUALITY') ? '否' : '是');
  const said = JSON.stringify({ A: { answer: ans(a), cite: 'agy cite A' }, B: { answer: ans(b), cite: 'agy cite B' } });
  emit({ event: 'result', result: { status: 'SUCCESS', response: said, num_turns: 1, duration_seconds: 0.4, usage: { input_tokens: 50, output_tokens: 20 } } });
}
`

func cleanHarnessEnv(base []string) []string {
	var out []string
	for _, kv := range base {
		if strings.HasPrefix(kv, "RETRO_CLAUDE_BIN=") || strings.HasPrefix(kv, "RETRO_CODEX_BIN=") || strings.HasPrefix(kv, "RETRO_AGY_BIN=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func TestRouteAgyHarness(t *testing.T) {
	t.Parallel()

	t.Run("invalid --harness exits 2", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{})
		r := runRouteCLI(t, env, []string{"--case", "grill-a-plan", "--harness", "bogus"}, nil, nil)
		if r.code != ExitBadArgs {
			t.Fatalf("code=%d, want 2\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("--harness agy stages plugin & rules, recognizes skill & reference, and isolates cache from claude", func(t *testing.T) {
		t.Parallel()
		env := setupRouteE2E(t, routeE2ESetupOpts{
			cases: map[string]map[string]any{
				"grill-a-plan": {
					"expect_skills":     []string{"idea-loop:grill"},
					"expect_references": []string{"skills/productivity/grill/references/x.md"},
				},
			},
			plan: []routePlan{{
				Skills: []string{"idea-loop:grill"},
				Reads: []string{
					"skills/productivity/grill/SKILL.md",
					"skills/productivity/grill/references/x.md",
				},
			}},
		})
		// Add fixed home rules so SeedAgyRules produces home-rules.md.
		rulesPath := filepath.Join(env.repo, "idea-loop", filepath.FromSlash(RulesFile))
		if err := os.MkdirAll(filepath.Dir(rulesPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rulesPath, []byte("## 思考与决策\n\n思考\n\n## 沟通\n\n沟通\n\n## 证据\n\n证据\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "add rules")

		agyBin := filepath.Join(env.root, "fake-agy-route")
		if err := os.WriteFile(agyBin, []byte(fakeRouteAgyScript), 0o755); err != nil {
			t.Fatal(err)
		}
		agyLog := filepath.Join(env.root, "agy-calls.log")
		_ = os.WriteFile(agyLog, nil, 0o644)

		// 1. Run default claude first -> populates claude cache.
		rClaude := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if rClaude.code != ExitPass {
			t.Fatalf("claude route failed: code=%d\nstdout=%s\nstderr=%s", rClaude.code, rClaude.stdout, rClaude.stderr)
		}
		if routeSessionCount(t, env) != 1 {
			t.Fatalf("expected 1 claude session, got %d", routeSessionCount(t, env))
		}

		// 2. Run --harness antigravity (alias for agy) -> must NOT hit claude's cache, runs fake-agy.
		rAgy := runRouteCLI(t, env, []string{"--case", "grill-a-plan", "--harness", "antigravity"}, nil, map[string]string{
			"RETRO_AGY_BIN": agyBin,
			"FAKE_AGY_LOG":  agyLog,
		})
		if rAgy.code != ExitPass {
			t.Fatalf("agy route failed: code=%d\nstdout=%s\nstderr=%s", rAgy.code, rAgy.stdout, rAgy.stderr)
		}
		if !strings.Contains(rAgy.stdout, "被测：Antigravity（agy）") || !strings.Contains(rAgy.stdout, "✓ grill-a-plan：过") {
			t.Fatalf("unexpected agy route stdout:\n%s", rAgy.stdout)
		}
		agyLogBytes, _ := os.ReadFile(agyLog)
		if got := len(strings.Split(strings.TrimSpace(string(agyLogBytes)), "\n")); got != 1 {
			t.Fatalf("expected 1 agy session (cache miss vs claude), got %d", got)
		}
		// Verify staged plugin and rules from fake-agy probe log.
		probeBytes, err := os.ReadFile(agyLog + ".json")
		if err != nil {
			t.Fatalf("read agy probe log: %v", err)
		}
		var probe struct {
			PluginFiles []string          `json:"pluginFiles"`
			Rules       map[string]string `json:"rules"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(string(probeBytes))), &probe); err != nil {
			t.Fatalf("unmarshal agy probe log: %v", err)
		}
		for _, pf := range probe.PluginFiles {
			if strings.HasPrefix(pf, "evals/") {
				t.Fatalf("evals/ should be excluded from staged .agents/plugins: %q", pf)
			}
		}
		if !strings.Contains(probe.Rules["home-rules.md"], "trigger: always_on") {
			t.Fatalf("missing always_on home-rules.md in agy route: %+v", probe.Rules)
		}

		// Verify two distinct cache files exist (one claude, one agy) and agy cache records harness: "agy".
		cacheDir := filepath.Join(env.repo, ".tmp", "route")
		cacheEntries, err := os.ReadDir(cacheDir)
		if err != nil {
			t.Fatalf("read cache dir: %v", err)
		}
		if len(cacheEntries) != 2 {
			t.Fatalf("expected 2 isolated cache files (claude + agy), got %d", len(cacheEntries))
		}
		harnesses := map[string]bool{}
		for _, ce := range cacheEntries {
			b, _ := os.ReadFile(filepath.Join(cacheDir, ce.Name()))
			var cf RouteCacheFile
			if json.Unmarshal(b, &cf) == nil {
				harnesses[cf.Harness] = true
			}
		}
		if !harnesses[HarnessClaude] || !harnesses[HarnessAgy] {
			t.Fatalf("expected cache files for both claude and agy, got %+v", harnesses)
		}

		// 3. Re-run --harness agy -> must hit agy cache (no new fake-agy call).
		rAgyCached := runRouteCLI(t, env, []string{"--case", "grill-a-plan", "--harness", "agy"}, nil, map[string]string{
			"RETRO_AGY_BIN": agyBin,
			"FAKE_AGY_LOG":  agyLog,
		})
		if rAgyCached.code != ExitPass || !strings.Contains(rAgyCached.stdout, "不再起会话") {
			t.Fatalf("expected agy cache hit: code=%d stdout=%s stderr=%s", rAgyCached.code, rAgyCached.stdout, rAgyCached.stderr)
		}
		agyLogBytes2, _ := os.ReadFile(agyLog)
		if got := len(strings.Split(strings.TrimSpace(string(agyLogBytes2)), "\n")); got != 1 {
			t.Fatalf("expected still 1 agy session after cache hit, got %d", got)
		}
	})

	t.Run("claude 429 exits 5 with --harness agy hint; agy quota error exits 5 without hint", func(t *testing.T) {
		t.Parallel()
		envClaude := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{Limit: true}}})
		rClaude := runRouteCLI(t, envClaude, []string{"--case", "grill-a-plan"}, nil, nil)
		if rClaude.code != ExitNoResult || !strings.Contains(rClaude.stdout, "撞了用量上限") || !strings.Contains(rClaude.stdout, Claude429AgyHint) {
			t.Fatalf("claude 429 route: code=%d\nstdout=%s\nstderr=%s", rClaude.code, rClaude.stdout, rClaude.stderr)
		}

		envAgy := setupRouteE2E(t, routeE2ESetupOpts{plan: []routePlan{{Limit: true}}})
		agyBin := filepath.Join(envAgy.root, "fake-agy-route")
		if err := os.WriteFile(agyBin, []byte(fakeRouteAgyScript), 0o755); err != nil {
			t.Fatal(err)
		}
		agyLog := filepath.Join(envAgy.root, "agy-calls.log")
		_ = os.WriteFile(agyLog, nil, 0o644)
		rAgy := runRouteCLI(t, envAgy, []string{"--case", "grill-a-plan", "--harness", "agy"}, nil, map[string]string{
			"RETRO_AGY_BIN": agyBin,
			"FAKE_AGY_LOG":  agyLog,
		})
		if rAgy.code != ExitNoResult || !strings.Contains(rAgy.stdout, "撞了用量上限") || strings.Contains(rAgy.stdout, "--harness agy") {
			t.Fatalf("agy quota route: code=%d\nstdout=%s\nstderr=%s", rAgy.code, rAgy.stdout, rAgy.stderr)
		}
	})
}

func TestAblateAgyHarness(t *testing.T) {
	t.Parallel()

	t.Run("invalid --harness exits 2 for ablate and ablate --core", func(t *testing.T) {
		t.Parallel()
		env := setupAblationE2e(t, "small")
		r1 := runAblationCli(t, env, "ablate", []string{
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case", "--runs", "1", "--harness", "bogus",
		}, nil)
		if r1.code != ExitBadArgs {
			t.Fatalf("ablate invalid harness: code=%d stdout=%s stderr=%s", r1.code, r1.stdout, r1.stderr)
		}

		r2 := runAblationCli(t, env, "ablate", []string{
			"--core", "--model", "gemini-3-pro", "--harness", "bogus",
		}, nil)
		if r2.code != ExitBadArgs {
			t.Fatalf("ablate --core invalid harness: code=%d stdout=%s stderr=%s", r2.code, r2.stdout, r2.stderr)
		}
	})

	t.Run("ablate --harness agy stages full & ablated plugins, counts reads, writes harness, and follows judge fallback", func(t *testing.T) {
		t.Parallel()
		env := setupAblationE2e(t, "small")
		agyBin := filepath.Join(env.root, "fake-agy-ablate")
		if err := os.WriteFile(agyBin, []byte(fakeAblateAgyScript), 0o755); err != nil {
			t.Fatal(err)
		}

		// Case A: Codex available -> cross-family Codex judge.
		childEnv := cleanHarnessEnv(os.Environ())
		childEnv = setEnvVar(childEnv, "RETRO_AGY_BIN", agyBin)
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_BIN", env.codex)
		childEnv = setEnvVar(childEnv, "FAKE_LOG", env.log)
		childEnv = setEnvVar(childEnv, "TMPDIR", env.tmp)
		childEnv = setEnvVar(childEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
		outDir := filepath.Join(env.root, "out-codex")
		r := execDyna(t, childEnv, "eval", "ablate",
			"skills/design/uiux-design/references/design/motion.md",
			"--section", "关键条款",
			"--case", "demo-case",
			"--runs", "1",
			"--harness", "agy",
			"--cases-root", env.casesRoot,
			"--repo", env.repo,
			"--after-plugin", env.plugin,
			"--out", outDir,
			"--timeout-min", "1",
		)
		if r.code != ExitPass {
			t.Fatalf("ablate agy (codex judge): code=%d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
		if !strings.Contains(r.stdout, "被测：Antigravity（agy）") {
			t.Fatalf("stdout missing agy harness label:\n%s", r.stdout)
		}
		mDir := runDirRe.FindStringSubmatch(r.stdout)
		if mDir == nil {
			t.Fatalf("missing run dir in stdout:\n%s", r.stdout)
		}
		var res AblationResult
		b, err := os.ReadFile(filepath.Join(mDir[1], "ablation-result.json"))
		if err != nil {
			t.Fatalf("read ablation-result.json: %v", err)
		}
		if err := json.Unmarshal(b, &res); err != nil {
			t.Fatalf("unmarshal ablation-result.json: %v", err)
		}
		if res.Harness != HarnessAgy {
			t.Fatalf("ablation-result.json harness = %q, want agy", res.Harness)
		}
		if res.Judge != "codex" {
			t.Fatalf("ablation-result.json judge = %q, want codex", res.Judge)
		}
		if res.ReadAudit.TotalReads != 1 || res.ReadAudit.ZeroRead {
			t.Fatalf("expected 1 read of motion.md on baseline, got %+v", res.ReadAudit)
		}
		if len(res.CaseVerdicts) != 1 || res.CaseVerdicts[0].Kind != "useful" {
			t.Fatalf("expected useful verdict (with=yes, without=no), got %+v", res.CaseVerdicts)
		}
		reportBytes, _ := os.ReadFile(filepath.Join(mDir[1], "ablation-report.md"))
		if !strings.Contains(string(reportBytes), "**被测**：Antigravity（agy）") {
			t.Fatalf("ablation-report.md missing harness:\n%s", string(reportBytes))
		}

		// Case B: Codex unavailable, Claude available -> falls back to cross-family Claude judge.
		envCross := setupAblationE2e(t, "small")
		agyBinCross := filepath.Join(envCross.root, "fake-agy-ablate")
		if err := os.WriteFile(agyBinCross, []byte(fakeAblateAgyScript), 0o755); err != nil {
			t.Fatal(err)
		}
		crossEnv := cleanHarnessEnv(os.Environ())
		crossEnv = setEnvVar(crossEnv, "RETRO_AGY_BIN", agyBinCross)
		crossEnv = setEnvVar(crossEnv, "RETRO_CLAUDE_BIN", envCross.bin)
		crossEnv = setEnvVar(crossEnv, "FAKE_LOG", envCross.log)
		crossEnv = setEnvVar(crossEnv, "TMPDIR", envCross.tmp)
		crossEnv = setEnvVar(crossEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
		rCross := execDyna(t, crossEnv, "eval", "ablate",
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--runs", "1",
			"--harness", "agy",
			"--cases-root", envCross.casesRoot,
			"--repo", envCross.repo,
			"--after-plugin", envCross.plugin,
			"--out", filepath.Join(envCross.root, "out-cross"),
			"--timeout-min", "1",
		)
		if rCross.code != ExitPass {
			t.Fatalf("ablate agy (cross-family claude judge): code=%d\nstdout=%s\nstderr=%s", rCross.code, rCross.stdout, rCross.stderr)
		}
		mDirCross := runDirRe.FindStringSubmatch(rCross.stdout)
		if mDirCross == nil {
			t.Fatalf("missing run dir:\n%s", rCross.stdout)
		}
		var resCross AblationResult
		bCross, _ := os.ReadFile(filepath.Join(mDirCross[1], "ablation-result.json"))
		_ = json.Unmarshal(bCross, &resCross)
		if resCross.Judge != "claude" || resCross.Harness != HarnessAgy {
			t.Fatalf("cross-family result: judge=%q harness=%q", resCross.Judge, resCross.Harness)
		}

		// Case C: Neither Codex nor Claude available -> falls back to agy judge marked same-family.
		envSame := setupAblationE2e(t, "small")
		agyBinSame := filepath.Join(envSame.root, "fake-agy-ablate")
		if err := os.WriteFile(agyBinSame, []byte(fakeAblateAgyScript), 0o755); err != nil {
			t.Fatal(err)
		}
		sameEnv := cleanHarnessEnv(os.Environ())
		sameEnv = setEnvVar(sameEnv, "RETRO_AGY_BIN", agyBinSame)
		sameEnv = setEnvVar(sameEnv, "FAKE_LOG", envSame.log)
		sameEnv = setEnvVar(sameEnv, "TMPDIR", envSame.tmp)
		sameEnv = setEnvVar(sameEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
		rSame := execDyna(t, sameEnv, "eval", "ablate",
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--runs", "1",
			"--harness", "agy",
			"--cases-root", envSame.casesRoot,
			"--repo", envSame.repo,
			"--after-plugin", envSame.plugin,
			"--out", filepath.Join(envSame.root, "out-same"),
			"--timeout-min", "1",
		)
		if rSame.code != ExitPass {
			t.Fatalf("ablate agy (same-family judge): code=%d\nstdout=%s\nstderr=%s", rSame.code, rSame.stdout, rSame.stderr)
		}
		if !strings.Contains(rSame.stdout, "Antigravity（同家族）") {
			t.Fatalf("stdout missing same-family agy judge marker:\n%s", rSame.stdout)
		}
		mDirSame := runDirRe.FindStringSubmatch(rSame.stdout)
		if mDirSame == nil {
			t.Fatalf("missing run dir:\n%s", rSame.stdout)
		}
		var resSame AblationResult
		bSame, _ := os.ReadFile(filepath.Join(mDirSame[1], "ablation-result.json"))
		_ = json.Unmarshal(bSame, &resSame)
		if resSame.Judge != "agy" || resSame.Harness != HarnessAgy {
			t.Fatalf("same-family result: judge=%q harness=%q", resSame.Judge, resSame.Harness)
		}
	})

	t.Run("ablate claude 429 exits 5 with --harness agy hint; agy quota exits 5 without hint", func(t *testing.T) {
		t.Parallel()
		// Claude 429 in ablate --core (uses fakeCoreClaudeScript which supports "limit").
		cEnv := setupCoreE2e(t, map[string][]any{"c-limit": {coreMotion}})
		rClaude := cEnv.run(t, []string{"--core", "--model", "claude-next", "--runs", "1"}, map[string]string{
			"FAKE_CORE_PLAN": `{"c-limit":{"with":["limit"]}}`,
		})
		if rClaude.code != ExitNoResult || !strings.Contains(rClaude.stdout, "撞了用量上限") || !strings.Contains(rClaude.stdout, Claude429AgyHint) {
			t.Fatalf("ablate claude 429: code=%d\nstdout=%s\nstderr=%s", rClaude.code, rClaude.stdout, rClaude.stderr)
		}

		// Agy quota error in regular ablate.
		envAgy := setupAblationE2e(t, "small")
		agyBin := filepath.Join(envAgy.root, "fake-agy-ablate")
		if err := os.WriteFile(agyBin, []byte(fakeAblateAgyScript), 0o755); err != nil {
			t.Fatal(err)
		}
		agyEnv := cleanHarnessEnv(os.Environ())
		agyEnv = setEnvVar(agyEnv, "RETRO_AGY_BIN", agyBin)
		agyEnv = setEnvVar(agyEnv, "FAKE_LOG", envAgy.log)
		agyEnv = setEnvVar(agyEnv, "FAKE_AGY_QUOTA", "1")
		agyEnv = setEnvVar(agyEnv, "TMPDIR", envAgy.tmp)
		agyEnv = setEnvVar(agyEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
		rAgy := execDyna(t, agyEnv, "eval", "ablate",
			"skills/design/uiux-design/references/design/motion.md",
			"--case", "demo-case",
			"--runs", "1",
			"--harness", "agy",
			"--cases-root", envAgy.casesRoot,
			"--repo", envAgy.repo,
			"--after-plugin", envAgy.plugin,
			"--out", filepath.Join(envAgy.root, "out-quota"),
			"--timeout-min", "1",
		)
		if rAgy.code != ExitNoResult || !strings.Contains(rAgy.stderr, "撞了用量上限") || strings.Contains(rAgy.stderr, "--harness agy") {
			t.Fatalf("ablate agy quota: code=%d\nstdout=%s\nstderr=%s", rAgy.code, rAgy.stdout, rAgy.stderr)
		}
	})

	t.Run("ablate --core --harness antigravity runs with guards removed, records harness in core-result.json, report, and runs.jsonl", func(t *testing.T) {
		t.Parallel()
		cEnv := setupCoreE2e(t, map[string][]any{
			"c-useful": {map[string]any{"path": coreMotion, "section": "关键条款"}},
		})
		agyBin := filepath.Join(cEnv.root, "fake-agy-core")
		if err := os.WriteFile(agyBin, []byte(fakeAblateAgyScript), 0o755); err != nil {
			t.Fatal(err)
		}
		coreEnv := cleanHarnessEnv(os.Environ())
		coreEnv = setEnvVar(coreEnv, "HOME", cEnv.home)
		coreEnv = setEnvVar(coreEnv, "RETRO_AGY_BIN", agyBin)
		coreEnv = setEnvVar(coreEnv, "RETRO_CODEX_BIN", cEnv.codex)
		coreEnv = setEnvVar(coreEnv, "FAKE_LOG", cEnv.log)
		coreEnv = setEnvVar(coreEnv, "TMPDIR", cEnv.tmp)
		coreEnv = setEnvVar(coreEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
		r := execDyna(t, coreEnv, "eval", "ablate",
			"--core",
			"--model", "gemini-3-pro",
			"--runs", "1",
			"--harness", "antigravity",
			"--cases-root", cEnv.casesRoot,
			"--repo", cEnv.repo,
			"--after-plugin", cEnv.plugin,
			"--out", filepath.Join(cEnv.root, "out-core-agy"),
			"--timeout-min", "1",
		)
		if r.code != ExitPass {
			t.Fatalf("ablate --core --harness antigravity: code=%d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
		if !strings.Contains(r.stdout, "被测：Antigravity（agy）") {
			t.Fatalf("core stdout missing harness:\n%s", r.stdout)
		}
		mDir := runDirRe.FindStringSubmatch(r.stdout)
		if mDir == nil {
			t.Fatalf("missing run dir:\n%s", r.stdout)
		}
		var res CoreResult
		b, err := os.ReadFile(filepath.Join(mDir[1], "core-result.json"))
		if err != nil {
			t.Fatalf("read core-result.json: %v", err)
		}
		if err := json.Unmarshal(b, &res); err != nil {
			t.Fatalf("unmarshal core-result.json: %v", err)
		}
		if res.Harness != HarnessAgy {
			t.Fatalf("core-result.json harness = %q, want agy", res.Harness)
		}
		if len(res.Cases) != 1 || res.Cases[0].Kind != "useful" || res.Cases[0].ReadAudit.TotalReads != 1 {
			t.Fatalf("unexpected core case result: %+v", res.Cases)
		}
		reportBytes, _ := os.ReadFile(filepath.Join(mDir[1], "core-report.md"))
		if !strings.Contains(string(reportBytes), "**被测**：Antigravity（agy）") {
			t.Fatalf("core-report.md missing harness:\n%s", string(reportBytes))
		}
		lastRun, err := ReadLastEvolveRun(EvolveRunsPath(cEnv.home))
		if err != nil || lastRun == nil || lastRun.Harness != HarnessAgy {
			t.Fatalf("runs.jsonl last run harness = %+v, err = %v", lastRun, err)
		}
	})
}
