package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakeRouteCodexScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const codexHome = process.env.CODEX_HOME || '';

const copyDir = (src, dst) => {
  fs.mkdirSync(dst, { recursive: true });
  for (const e of fs.readdirSync(src, { withFileTypes: true })) {
    const s = path.join(src, e.name);
    const d = path.join(dst, e.name);
    if (e.isDirectory()) copyDir(s, d);
    else fs.copyFileSync(s, d);
  }
};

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

if (args[0] === 'plugin' && args[1] === 'marketplace' && args[2] === 'add') {
  const mktDir = args[3];
  const manifest = JSON.parse(fs.readFileSync(path.join(mktDir, '.agents', 'plugins', 'marketplace.json'), 'utf8'));
  const statePath = path.join(codexHome, '.fake-marketplaces.json');
  const state = fs.existsSync(statePath) ? JSON.parse(fs.readFileSync(statePath, 'utf8')) : {};
  state[manifest.name] = mktDir;
  fs.mkdirSync(codexHome, { recursive: true });
  fs.writeFileSync(statePath, JSON.stringify(state));
  process.stdout.write(JSON.stringify({ marketplaceName: manifest.name, installedRoot: mktDir, alreadyAdded: false }) + '\n');
  process.exit(0);
}

if (args[0] === 'plugin' && args[1] === 'add') {
  const spec = args[2];
  const [pluginName, mktName] = spec.split('@');
  const state = JSON.parse(fs.readFileSync(path.join(codexHome, '.fake-marketplaces.json'), 'utf8'));
  const srcPlugin = path.join(state[mktName], pluginName);
  const cacheDir = path.join(codexHome, 'plugins', 'cache', mktName, pluginName, '0.0.1');
  copyDir(srcPlugin, cacheDir);
  process.stdout.write(JSON.stringify({ pluginId: spec, name: pluginName, marketplaceName: mktName, version: '0.0.1', installedPath: cacheDir }) + '\n');
  process.exit(0);
}

const log = process.env.FAKE_CODEX_LOG;
const n = fs.existsSync(log) ? fs.readFileSync(log, 'utf8').split('\n').filter(Boolean).length : 0;
fs.appendFileSync(log, 'codex-route\n');

const cacheDir = path.join(codexHome, 'plugins', 'cache', 'eval-local', 'idea-loop', '0.0.1');
const agentsMd = fs.existsSync(path.join(codexHome, 'AGENTS.md')) ? fs.readFileSync(path.join(codexHome, 'AGENTS.md'), 'utf8') : '';
fs.appendFileSync(log + '.json', JSON.stringify({
  args,
  codexHome,
  agentsMd,
  pluginFiles: listRel(cacheDir),
}) + '\n');

const plans = JSON.parse(fs.readFileSync(process.env.FAKE_PLAN, 'utf8'));
const plan = plans[Math.min(n, plans.length - 1)];
const emit = (o) => process.stdout.write(JSON.stringify(o) + '\n');
emit({ type: 'thread.started', thread_id: 'codex-route-' + n });
emit({ type: 'turn.started' });

if (plan.limit) {
  emit({ type: 'turn.failed', error: { message: '429 usage limit reached' } });
  process.exitCode = 1;
} else {
  let idx = 0;
  for (const r of plan.reads ?? []) {
    emit({
      type: 'item.completed',
      item: {
        id: 'cmd_' + (++idx),
        type: 'command_execution',
        command: '/bin/zsh -lc "cat ' + path.join(cacheDir, r) + '"',
        aggregated_output: 'content',
        exit_code: 0,
        status: 'completed',
      },
    });
  }
  emit({ type: 'item.completed', item: { id: 'msg_1', type: 'agent_message', text: 'done' } });
  emit({ type: 'turn.completed', usage: { input_tokens: 40, output_tokens: 12 } });
}
`

const fakeAblateCodexUnderTestScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const codexHome = process.env.CODEX_HOME || '';

const copyDir = (src, dst) => {
  fs.mkdirSync(dst, { recursive: true });
  for (const e of fs.readdirSync(src, { withFileTypes: true })) {
    const s = path.join(src, e.name);
    const d = path.join(dst, e.name);
    if (e.isDirectory()) copyDir(s, d);
    else fs.copyFileSync(s, d);
  }
};

if (args[0] === 'plugin' && args[1] === 'marketplace' && args[2] === 'add') {
  const mktDir = args[3];
  const manifest = JSON.parse(fs.readFileSync(path.join(mktDir, '.agents', 'plugins', 'marketplace.json'), 'utf8'));
  const statePath = path.join(codexHome, '.fake-marketplaces.json');
  const state = fs.existsSync(statePath) ? JSON.parse(fs.readFileSync(statePath, 'utf8')) : {};
  state[manifest.name] = mktDir;
  fs.mkdirSync(codexHome, { recursive: true });
  fs.writeFileSync(statePath, JSON.stringify(state));
  process.stdout.write(JSON.stringify({ marketplaceName: manifest.name, installedRoot: mktDir, alreadyAdded: false }) + '\n');
  process.exit(0);
}

if (args[0] === 'plugin' && args[1] === 'add') {
  const spec = args[2];
  const [pluginName, mktName] = spec.split('@');
  const state = JSON.parse(fs.readFileSync(path.join(codexHome, '.fake-marketplaces.json'), 'utf8'));
  const srcPlugin = path.join(state[mktName], pluginName);
  const cacheDir = path.join(codexHome, 'plugins', 'cache', mktName, pluginName, '0.0.1');
  copyDir(srcPlugin, cacheDir);
  process.stdout.write(JSON.stringify({ pluginId: spec, name: pluginName, marketplaceName: mktName, version: '0.0.1', installedPath: cacheDir }) + '\n');
  process.exit(0);
}

const cacheDir = path.join(codexHome, 'plugins', 'cache', 'eval-local', 'idea-loop', '0.0.1');
const targetRel = process.env.FAKE_TARGET_REL || 'skills/design/uiux-design/references/design/motion.md';
const targetMarker = process.env.FAKE_TARGET_MARKER || '关键条款';
const targetFile = path.join(cacheDir, targetRel);
const hasTarget = fs.existsSync(targetFile) && fs.readFileSync(targetFile, 'utf8').includes(targetMarker);

const emit = (o) => process.stdout.write(JSON.stringify(o) + '\n');
emit({ type: 'thread.started', thread_id: 'codex-ablate-1' });
emit({ type: 'turn.started' });

if (hasTarget) {
  emit({
    type: 'item.completed',
    item: {
      id: 'cmd_1',
      type: 'command_execution',
      command: '/bin/zsh -lc "cat ' + targetFile + '"',
      aggregated_output: targetMarker,
      exit_code: 0,
      status: 'completed',
    },
  });
}
emit({ type: 'item.completed', item: { id: 'msg_1', type: 'agent_message', text: hasTarget ? 'HIGH_QUALITY' : 'LOW_QUALITY' } });
emit({ type: 'turn.completed', usage: { input_tokens: 90, output_tokens: 25 } });
`

func TestRouteCodexHarness(t *testing.T) {
	t.Parallel()

	t.Run("--harness codex recognizes skill & reference from command_execution and isolates cache", func(t *testing.T) {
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
		rulesPath := filepath.Join(env.repo, "idea-loop", filepath.FromSlash(RulesFile))
		if err := os.MkdirAll(filepath.Dir(rulesPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rulesPath, []byte("## 思考与决策\n\n思考\n\n## 沟通\n\n沟通\n\n## 证据\n\n证据\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, env.repo, "add", "-A")
		mustGit(t, env.repo, "commit", "-q", "-m", "add rules")

		codexBin := filepath.Join(env.root, "fake-codex-route")
		if err := os.WriteFile(codexBin, []byte(fakeRouteCodexScript), 0o755); err != nil {
			t.Fatal(err)
		}
		codexLog := filepath.Join(env.root, "codex-calls.log")
		_ = os.WriteFile(codexLog, nil, 0o644)

		rClaude := runRouteCLI(t, env, []string{"--case", "grill-a-plan"}, nil, nil)
		if rClaude.code != ExitPass {
			t.Fatalf("claude route failed: code=%d\nstdout=%s\nstderr=%s", rClaude.code, rClaude.stdout, rClaude.stderr)
		}

		rCodex := runRouteCLI(t, env, []string{"--case", "grill-a-plan", "--harness", "codex"}, nil, map[string]string{
			"RETRO_CODEX_UNDER_TEST_BIN": codexBin,
			"FAKE_CODEX_LOG":             codexLog,
		})
		if rCodex.code != ExitPass {
			t.Fatalf("codex route failed: code=%d\nstdout=%s\nstderr=%s", rCodex.code, rCodex.stdout, rCodex.stderr)
		}
		if !strings.Contains(rCodex.stdout, "被测：Codex（codex）") || !strings.Contains(rCodex.stdout, "✓ grill-a-plan：过") {
			t.Fatalf("unexpected codex route stdout:\n%s", rCodex.stdout)
		}

		cacheDir := filepath.Join(env.repo, ".tmp", "route")
		cacheEntries, err := os.ReadDir(cacheDir)
		if err != nil {
			t.Fatalf("read cache dir: %v", err)
		}
		harnesses := map[string]bool{}
		for _, ce := range cacheEntries {
			b, _ := os.ReadFile(filepath.Join(cacheDir, ce.Name()))
			var cf RouteCacheFile
			if json.Unmarshal(b, &cf) == nil {
				harnesses[cf.Harness] = true
			}
		}
		if !harnesses[HarnessClaude] || !harnesses[HarnessCodex] {
			t.Fatalf("expected isolated cache files for claude and codex, got %+v", harnesses)
		}

		rCodexCached := runRouteCLI(t, env, []string{"--case", "grill-a-plan", "--harness", "codex"}, nil, map[string]string{
			"RETRO_CODEX_UNDER_TEST_BIN": codexBin,
			"FAKE_CODEX_LOG":             codexLog,
		})
		if rCodexCached.code != ExitPass || !strings.Contains(rCodexCached.stdout, "不再起会话") {
			t.Fatalf("expected codex cache hit: code=%d stdout=%s stderr=%s", rCodexCached.code, rCodexCached.stdout, rCodexCached.stderr)
		}
		logBytes, _ := os.ReadFile(codexLog)
		if got := len(strings.Split(strings.TrimSpace(string(logBytes)), "\n")); got != 1 {
			t.Fatalf("expected 1 codex route session after cache hit, got %d", got)
		}
	})
}

func TestAblateCodexHarness(t *testing.T) {
	t.Parallel()

	t.Run("ablate --harness codex installs plugin, audits reads, picks cross-family claude judge, and records harness", func(t *testing.T) {
		t.Parallel()
		env := setupAblationE2e(t, "small")
		codexBin := filepath.Join(env.root, "fake-codex-ablate")
		if err := os.WriteFile(codexBin, []byte(fakeAblateCodexUnderTestScript), 0o755); err != nil {
			t.Fatal(err)
		}
		childEnv := cleanAllHarnessEnv(os.Environ())
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_UNDER_TEST_BIN", codexBin)
		childEnv = setEnvVar(childEnv, "RETRO_CLAUDE_BIN", env.bin)
		childEnv = setEnvVar(childEnv, "FAKE_LOG", env.log)
		childEnv = setEnvVar(childEnv, "TMPDIR", env.tmp)
		childEnv = setEnvVar(childEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
		outDir := filepath.Join(env.root, "out-codex")

		r := execDyna(t, childEnv, "eval", "ablate",
			"skills/design/uiux-design/references/design/motion.md",
			"--section", "关键条款",
			"--case", "demo-case",
			"--runs", "1",
			"--harness", "codex",
			"--cases-root", env.casesRoot,
			"--repo", env.repo,
			"--after-plugin", env.plugin,
			"--out", outDir,
			"--timeout-min", "1",
		)
		if r.code != ExitPass {
			t.Fatalf("ablate codex: code=%d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
		if !strings.Contains(r.stdout, "被测：Codex（codex）") {
			t.Fatalf("stdout missing codex harness label:\n%s", r.stdout)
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
		if res.Harness != HarnessCodex || res.Judge != "claude" {
			t.Fatalf("unexpected ablation result: harness=%q judge=%q", res.Harness, res.Judge)
		}
		if res.ReadAudit.TotalReads != 1 || res.ReadAudit.ZeroRead {
			t.Fatalf("expected 1 read of motion.md on baseline, got %+v", res.ReadAudit)
		}
		if len(res.CaseVerdicts) != 1 || res.CaseVerdicts[0].Kind != "useful" {
			t.Fatalf("expected useful verdict, got %+v", res.CaseVerdicts)
		}
		reportBytes, _ := os.ReadFile(filepath.Join(mDir[1], "ablation-report.md"))
		if !strings.Contains(string(reportBytes), "**被测**：Codex（codex）") {
			t.Fatalf("ablation-report.md missing harness:\n%s", string(reportBytes))
		}
	})

	t.Run("ablate --core --harness codex records harness in core-result.json, report, and runs.jsonl", func(t *testing.T) {
		t.Parallel()
		cEnv := setupCoreE2e(t, map[string][]any{
			"c-useful": {map[string]any{"path": coreMotion, "section": "关键条款"}},
		})
		codexBin := filepath.Join(cEnv.root, "fake-codex-core")
		if err := os.WriteFile(codexBin, []byte(fakeAblateCodexUnderTestScript), 0o755); err != nil {
			t.Fatal(err)
		}
		coreEnv := cleanAllHarnessEnv(os.Environ())
		coreEnv = setEnvVar(coreEnv, "HOME", cEnv.home)
		coreEnv = setEnvVar(coreEnv, "RETRO_CODEX_UNDER_TEST_BIN", codexBin)
		coreEnv = setEnvVar(coreEnv, "RETRO_CLAUDE_BIN", cEnv.bin)
		coreEnv = setEnvVar(coreEnv, "FAKE_LOG", cEnv.log)
		coreEnv = setEnvVar(coreEnv, "TMPDIR", cEnv.tmp)
		coreEnv = setEnvVar(coreEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))

		r := execDyna(t, coreEnv, "eval", "ablate",
			"--core",
			"--model", "gpt-5.4",
			"--runs", "1",
			"--harness", "codex",
			"--cases-root", cEnv.casesRoot,
			"--repo", cEnv.repo,
			"--after-plugin", cEnv.plugin,
			"--out", filepath.Join(cEnv.root, "out-core-codex"),
			"--timeout-min", "1",
		)
		if r.code != ExitPass {
			t.Fatalf("ablate --core --harness codex: code=%d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
		if !strings.Contains(r.stdout, "被测：Codex（codex）") {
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
		if res.Harness != HarnessCodex {
			t.Fatalf("core-result.json harness = %q, want codex", res.Harness)
		}
		if len(res.Cases) != 1 || res.Cases[0].Kind != "useful" || res.Cases[0].ReadAudit.TotalReads != 1 {
			t.Fatalf("unexpected core case result: %+v", res.Cases)
		}
		reportBytes, _ := os.ReadFile(filepath.Join(mDir[1], "core-report.md"))
		if !strings.Contains(string(reportBytes), "**被测**：Codex（codex）") {
			t.Fatalf("core-report.md missing harness:\n%s", string(reportBytes))
		}
		lastRun, err := ReadLastEvolveRun(EvolveRunsPath(cEnv.home))
		if err != nil || lastRun == nil || lastRun.Harness != HarnessCodex {
			t.Fatalf("runs.jsonl last run harness = %+v, err = %v", lastRun, err)
		}
	})
}
