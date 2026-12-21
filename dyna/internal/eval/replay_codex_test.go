package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakeCodexUnderTestScript = `#!/usr/bin/env node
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
  const statePath = path.join(codexHome, '.fake-marketplaces.json');
  const state = JSON.parse(fs.readFileSync(statePath, 'utf8'));
  const mktDir = state[mktName];
  const srcPlugin = path.join(mktDir, pluginName);
  const cacheDir = path.join(codexHome, 'plugins', 'cache', mktName, pluginName, '0.0.1');
  copyDir(srcPlugin, cacheDir);
  process.stderr.write('warning: refusing to create PATH helper alias in temporary directory\n');
  process.stdout.write(JSON.stringify({
    pluginId: spec,
    name: pluginName,
    marketplaceName: mktName,
    version: '0.0.1',
    installedPath: cacheDir,
  }) + '\n');
  process.exit(0);
}

// Judge mode: codex exec ... -o <out> ... - (no --json)
if (!args.includes('--json')) {
  const outIdx = args.indexOf('-o');
  const outPath = outIdx >= 0 ? args[outIdx + 1] : '';
  const lastArg = args[args.length - 1];
  const prompt = lastArg === '-' ? fs.readFileSync(0, 'utf8') : lastArg;
  if (process.env.FAKE_LOG) {
    fs.appendFileSync(process.env.FAKE_LOG, 'codex-judge\n');
  }
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const ans = (s) => (s.includes('FIXED') ? '是' : '否');
  const said = JSON.stringify({ A: { answer: ans(a), cite: 'codex same-family cite A' }, B: { answer: ans(b), cite: 'codex same-family cite B' } });
  if (outPath) fs.writeFileSync(outPath, said);
  process.stdout.write(said + '\n');
  process.exit(0);
}

// Under-test session mode: codex exec --json ...
const cwd = process.cwd();
const lastArg = args[args.length - 1];
const prompt = lastArg === '-' ? fs.readFileSync(0, 'utf8') : lastArg;
const cacheDir = path.join(codexHome, 'plugins', 'cache', 'eval-local', 'idea-loop', '0.0.1');
const agentsMdPath = path.join(codexHome, 'AGENTS.md');
const agentsMd = fs.existsSync(agentsMdPath) ? fs.readFileSync(agentsMdPath, 'utf8') : '';

if (process.env.FAKE_LOG) {
  fs.appendFileSync(process.env.FAKE_LOG, 'codex-worker\n');
  fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({
    kind: 'codex-worker',
    args,
    prompt,
    cwd,
    codexHome,
    agentsMd,
    pluginFiles: listRel(cacheDir),
    hostEnv: {
      ORCA_APP_VERSION: process.env.ORCA_APP_VERSION || '',
      ANTIGRAVITY_APP_DATA_DIR: process.env.ANTIGRAVITY_APP_DATA_DIR || '',
      CLAUDECODE: process.env.CLAUDECODE || '',
      CLAUDE_CODE_ENTRYPOINT: process.env.CLAUDE_CODE_ENTRYPOINT || '',
      CLAUDE_PID: process.env.CLAUDE_PID || '',
    },
  }) + '\n');
}

const emit = (o) => process.stdout.write(JSON.stringify(o) + '\n');
emit({ type: 'thread.started', thread_id: 'codex-thread-1' });
emit({ type: 'item.completed', item: { id: 'warn_1', type: 'error', message: '` + "`--dangerously-bypass-hook-trust`" + ` is enabled. Enabled hooks may run without review for this invocation.' } });
emit({ type: 'turn.started' });

const markPath = path.join(cacheDir, 'MARK');
const mark = fs.existsSync(markPath) ? fs.readFileSync(markPath, 'utf8') : '';

if (/^quota$/m.test(mark)) {
  emit({ type: 'turn.failed', error: { message: '429 rate limit exceeded for Codex' } });
  process.exitCode = 1;
} else if (/^agent$/m.test(mark)) {
  emit({ type: 'item.started', item: { id: 'esc_1', type: 'collab_tool_call', tool: 'spawn_agent', prompt: 'sub' } });
  setInterval(() => {}, 1000);
} else if (/^browser$/m.test(mark)) {
  emit({ type: 'item.started', item: { id: 'esc_2', type: 'command_execution', command: 'playwright-cli open https://example.invalid' } });
  setInterval(() => {}, 1000);
} else {
  const m = /^(agent)?reply: (.*)$/m.exec(mark);
  const text = m ? m[2] : 'nothing';
  if (m && m[1]) {
    emit({ type: 'item.completed', item: { id: 'sub_1', type: 'collab_tool_call', tool: 'spawn_agent', status: 'completed' } });
  }
  let idx = 0;
  for (const u of mark.matchAll(/^read: (.*)$/gm)) {
    const target = path.join(cacheDir, u[1]);
    emit({
      type: 'item.completed',
      item: {
        id: 'cmd_' + (++idx),
        type: 'command_execution',
        command: '/bin/zsh -lc "cat ' + target + '"',
        aggregated_output: 'content',
        exit_code: 0,
        status: 'completed',
      },
    });
  }
  fs.mkdirSync(path.join(cwd, 'docs'), { recursive: true });
  fs.writeFileSync(path.join(cwd, 'docs', 'out.md'), text);
  emit({ type: 'item.completed', item: { id: 'msg_1', type: 'agent_message', text } });
  emit({
    type: 'turn.completed',
    usage: { input_tokens: 150, cached_input_tokens: 20, output_tokens: 60 },
  });
}
`

func writeFakeCodexUnderTest(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "fake-codex-under-test")
	if err := os.WriteFile(p, []byte(fakeCodexUnderTestScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func cleanAllHarnessEnv(base []string) []string {
	var out []string
	for _, kv := range base {
		if strings.HasPrefix(kv, "RETRO_CLAUDE_BIN=") ||
			strings.HasPrefix(kv, "RETRO_CODEX_BIN=") ||
			strings.HasPrefix(kv, "RETRO_CODEX_UNDER_TEST_BIN=") ||
			strings.HasPrefix(kv, "RETRO_AGY_BIN=") ||
			strings.HasPrefix(kv, "CODEX_HOME=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func runCodexE2E(t *testing.T, env e2eEnv, codexUnderTestBin string, extraArgs []string, judgeClaude, judgeAgy string) cliResult {
	t.Helper()
	childEnv := cleanAllHarnessEnv(os.Environ())
	childEnv = setEnvVar(childEnv, "RETRO_CODEX_UNDER_TEST_BIN", codexUnderTestBin)
	childEnv = setEnvVar(childEnv, "FAKE_LOG", env.log)
	childEnv = setEnvVar(childEnv, "TMPDIR", env.tmp)
	childEnv = setEnvVar(childEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
	childEnv = setEnvVar(childEnv, "ORCA_APP_VERSION", "1.2.3")
	childEnv = setEnvVar(childEnv, "ANTIGRAVITY_APP_DATA_DIR", "/tmp/agy")
	childEnv = setEnvVar(childEnv, "CLAUDECODE", "1")
	childEnv = setEnvVar(childEnv, "CLAUDE_CODE_ENTRYPOINT", "cli")
	childEnv = setEnvVar(childEnv, "CLAUDE_PID", "99999")
	if judgeClaude != "" {
		childEnv = setEnvVar(childEnv, "RETRO_CLAUDE_BIN", judgeClaude)
	}
	if judgeAgy != "" {
		childEnv = setEnvVar(childEnv, "RETRO_AGY_BIN", judgeAgy)
	}
	args := []string{
		"eval", "replay",
		"--case", "demo-case",
		"--cases-root", env.casesRoot,
		"--repo", env.repo,
		"--before-plugin", filepath.Join(env.root, "before", "idea-loop"),
		"--after-plugin", filepath.Join(env.root, "after", "idea-loop"),
		"--out", filepath.Join(env.root, "out"),
		"--timeout-min", "1",
	}
	args = append(args, extraArgs...)
	res := execDyna(t, childEnv, args...)
	b, _ := os.ReadFile(env.log)
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" {
			res.calls = append(res.calls, l)
		}
	}
	return res
}

func TestReplayCodexHarness(t *testing.T) {
	t.Parallel()

	t.Run("--harness codex full loop: isolated CODEX_HOME, slash prompt rewrite, exercised hit, claude judge, and --settle", func(t *testing.T) {
		t.Parallel()
		refRel := "skills/engineering/some-skill/references/guide.md"
		origPrompt := "/idea-loop:some-skill 803\n检查一下这个改动"
		env := setupE2E(t, e2eSetupOpts{
			before:    "reply: plain",
			after:     "reply: FIXED\nread: " + refRel,
			caseExtra: map[string]any{"prompt": origPrompt},
			repoFiles: map[string]string{"docs/index.md": "# 知识库\n"},
			pluginFiles: map[string]map[string]string{
				"before": {
					".codex-plugin/plugin.json":  `{"name":"idea-loop","version":"0.0.1"}`,
					".claude-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`,
					refRel:                       "# before\n",
					"evals/retro/secret.txt":     "secret\n",
					RulesFile:                    "## 思考与决策\n\n旧思考\n\n## 沟通\n\n旧沟通\n\n## 证据\n\n旧证据\n",
				},
				"after": {
					".codex-plugin/plugin.json":  `{"name":"idea-loop","version":"0.0.1"}`,
					".claude-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`,
					refRel:                       "# after\n",
					"evals/retro/secret.txt":     "secret\n",
					RulesFile:                    "## 思考与决策\n\n新思考\n\n## 沟通\n\n新沟通\n\n## 证据\n\n新证据\n",
				},
			},
		})
		caseFile := filepath.Join(env.caseDir, "case.json")
		caseBeforeBytes, err := os.ReadFile(caseFile)
		if err != nil {
			t.Fatalf("read case.json: %v", err)
		}

		codexBin := writeFakeCodexUnderTest(t, env.root)
		r := runCodexE2E(t, env, codexBin, []string{"--harness", "codex"}, env.bin, "")
		if r.code != ExitPass {
			t.Fatalf("code=%d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
		res := readResultJSON(t, r.stdout)
		if res.Harness != HarnessCodex {
			t.Fatalf("result.harness = %q, want codex", res.Harness)
		}
		if res.Judge != "claude" || res.Outcome != "pass" {
			t.Fatalf("unexpected result: judge=%q outcome=%q", res.Judge, res.Outcome)
		}
		if res.Exercised == nil || res.Exercised.Status != "hit" || res.Exercised.Via != "read" || res.Exercised.Name != refRel {
			t.Fatalf("unexpected exercised: %+v", res.Exercised)
		}
		if !strings.Contains(r.stdout, "被测：Codex（codex）") || !strings.Contains(r.stdout, "评委：Claude") {
			t.Fatalf("stdout missing harness/judge labels:\n%s", r.stdout)
		}
		if !strings.Contains(r.stdout, "不占 Claude 额度") {
			t.Fatalf("stdout should show no-dollar cost for codex sides:\n%s", r.stdout)
		}

		// case.json source file must remain untouched.
		caseAfterBytes, _ := os.ReadFile(caseFile)
		if string(caseAfterBytes) != string(caseBeforeBytes) {
			t.Fatalf("case.json was modified:\nbefore=%s\nafter=%s", string(caseBeforeBytes), string(caseAfterBytes))
		}

		rawLog, err := os.ReadFile(env.log + ".json")
		if err != nil {
			t.Fatalf("read probe log: %v", err)
		}
		var recs []struct {
			Kind        string            `json:"kind"`
			Args        []string          `json:"args"`
			Prompt      string            `json:"prompt"`
			CodexHome   string            `json:"codexHome"`
			AgentsMd    string            `json:"agentsMd"`
			PluginFiles []string          `json:"pluginFiles"`
			HostEnv     map[string]string `json:"hostEnv"`
		}
		for _, line := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
			var rec struct {
				Kind        string            `json:"kind"`
				Args        []string          `json:"args"`
				Prompt      string            `json:"prompt"`
				CodexHome   string            `json:"codexHome"`
				AgentsMd    string            `json:"agentsMd"`
				PluginFiles []string          `json:"pluginFiles"`
				HostEnv     map[string]string `json:"hostEnv"`
			}
			if json.Unmarshal([]byte(line), &rec) == nil && rec.Kind == "codex-worker" {
				recs = append(recs, rec)
			}
		}
		if len(recs) != 2 {
			t.Fatalf("expected 2 codex-worker calls, got %d", len(recs))
		}
		if recs[0].CodexHome == "" || recs[1].CodexHome == "" || recs[0].CodexHome == recs[1].CodexHome {
			t.Fatalf("expected distinct isolated CODEX_HOME per side, got %q and %q", recs[0].CodexHome, recs[1].CodexHome)
		}
		for _, rec := range recs {
			hasBypassFlag := false
			for _, a := range rec.Args {
				if a == "--dangerously-bypass-hook-trust" {
					hasBypassFlag = true
				}
			}
			if !hasBypassFlag {
				t.Fatalf("missing --dangerously-bypass-hook-trust in args: %+v", rec.Args)
			}
			if strings.HasPrefix(strings.TrimSpace(rec.Prompt), "/") {
				t.Fatalf("leading slash prompt was not rewritten for codex: %q", rec.Prompt)
			}
			if !strings.Contains(rec.Prompt, "idea-loop:some-skill") || !strings.Contains(rec.Prompt, "803\n检查一下这个改动") {
				t.Fatalf("rewritten prompt lost skill or trailing args: %q", rec.Prompt)
			}
			if !strings.Contains(rec.AgentsMd, "思考与决策") {
				t.Fatalf("isolated CODEX_HOME/AGENTS.md missing home rules: %q", rec.AgentsMd)
			}
			for _, pf := range rec.PluginFiles {
				if strings.HasPrefix(pf, "evals/") {
					t.Fatalf("evals/ must be excluded from installed plugin: %q", pf)
				}
			}
			if rec.HostEnv["ORCA_APP_VERSION"] != "1.2.3" {
				t.Fatalf("codex-worker missing ORCA_APP_VERSION: %+v", rec.HostEnv)
			}
			for _, k := range []string{"ANTIGRAVITY_APP_DATA_DIR", "CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_PID"} {
				if rec.HostEnv[k] != "" {
					t.Fatalf("codex-worker leaked foreign host marker %s=%q", k, rec.HostEnv[k])
				}
			}
		}

		mDir := runDirRe.FindStringSubmatch(r.stdout)
		if mDir == nil {
			t.Fatalf("no run dir in stdout:\n%s", r.stdout)
		}
		runDir := mDir[1]
		afterArt, err := os.ReadFile(filepath.Join(runDir, "after", "artifact.md"))
		if err != nil {
			t.Fatalf("read after artifact: %v", err)
		}
		if strings.Contains(string(afterArt), "AGENTS.md") || strings.Contains(string(afterArt), ".claude/CLAUDE.md") {
			t.Fatalf("artifact.md polluted with rules files:\n%s", string(afterArt))
		}

		_ = os.WriteFile(filepath.Join(env.caseDir, "annotations.md"),
			[]byte("# demo\n- 推翻 "+res.RunID+" 改后=否 ｜ 人工复核\n"), 0o644)
		settleRes := execDyna(t, os.Environ(), "eval", "replay",
			"--settle", "demo-case", "--run", runDir, "--cases-root", env.casesRoot)
		if settleRes.code != ExitFail {
			t.Fatalf("settle code=%d, want 1\nstdout=%s\nstderr=%s", settleRes.code, settleRes.stdout, settleRes.stderr)
		}
		settledBytes, _ := os.ReadFile(filepath.Join(runDir, "result.json"))
		var settled ReplayResult
		if err := json.Unmarshal(settledBytes, &settled); err != nil {
			t.Fatalf("unmarshal settled result.json: %v", err)
		}
		if settled.Harness != HarnessCodex || !settled.Settled {
			t.Fatalf("settled result lost harness: harness=%q settled=%v", settled.Harness, settled.Settled)
		}
		if !strings.Contains(settleRes.stdout, "被测：Codex（codex）") {
			t.Fatalf("settle stdout missing harness label:\n%s", settleRes.stdout)
		}
	})

	t.Run("judge priority for --harness codex: agy when claude absent, codex same-family when both absent", func(t *testing.T) {
		t.Parallel()
		envAgy := setupE2E(t, e2eSetupOpts{
			before: "reply: plain",
			after:  "reply: FIXED",
			pluginFiles: map[string]map[string]string{
				"before": {".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
				"after":  {".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
			},
		})
		codexBin1 := writeFakeCodexUnderTest(t, envAgy.root)
		agyJudge := writeFakeAgy(t, envAgy.root)
		rAgy := runCodexE2E(t, envAgy, codexBin1, []string{"--harness", "codex"}, "", agyJudge)
		if rAgy.code != ExitPass {
			t.Fatalf("agy judge fallback: code=%d\nstdout=%s\nstderr=%s", rAgy.code, rAgy.stdout, rAgy.stderr)
		}
		resAgy := readResultJSON(t, rAgy.stdout)
		if resAgy.Judge != "agy" || !strings.Contains(rAgy.stdout, "评委：Antigravity") || strings.Contains(rAgy.stdout, "同家族") {
			t.Fatalf("agy judge fallback: judge=%q stdout=%s", resAgy.Judge, rAgy.stdout)
		}

		envSame := setupE2E(t, e2eSetupOpts{
			before: "reply: plain",
			after:  "reply: FIXED",
			pluginFiles: map[string]map[string]string{
				"before": {".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
				"after":  {".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
			},
		})
		codexBin2 := writeFakeCodexUnderTest(t, envSame.root)
		rSame := runCodexE2E(t, envSame, codexBin2, []string{"--harness", "codex"}, "", "")
		if rSame.code != ExitPass {
			t.Fatalf("same-family codex judge: code=%d\nstdout=%s\nstderr=%s", rSame.code, rSame.stdout, rSame.stderr)
		}
		resSame := readResultJSON(t, rSame.stdout)
		if resSame.Judge != "codex" || !strings.Contains(rSame.stdout, "评委：Codex（同家族）") {
			t.Fatalf("same-family codex judge: judge=%q stdout=%s", resSame.Judge, rSame.stdout)
		}
	})

	t.Run("small case escalation under --harness codex aborts immediately, exits 3, and relabels large", func(t *testing.T) {
		t.Parallel()
		for _, kind := range []string{"agent", "browser"} {
			t.Run(kind, func(t *testing.T) {
				t.Parallel()
				env := setupE2E(t, e2eSetupOpts{
					before: kind,
					after:  "reply: FIXED",
					pluginFiles: map[string]map[string]string{
						"before": {".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
						"after":  {".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
					},
				})
				codexBin := writeFakeCodexUnderTest(t, env.root)
				r := runCodexE2E(t, env, codexBin, []string{"--harness", "codex"}, env.bin, "")
				if r.code != ExitLarge {
					t.Fatalf("code=%d, want 3\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
				}
				b, _ := os.ReadFile(filepath.Join(env.caseDir, "case.json"))
				var cm map[string]any
				_ = json.Unmarshal(b, &cm)
				if cm["size"] != "large" {
					t.Fatalf("case.json size = %v, want large", cm["size"])
				}
			})
		}
	})

	t.Run("codex quota error exits 5 without claude-specific hint", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{
			before: "quota",
			after:  "reply: FIXED",
			pluginFiles: map[string]map[string]string{
				"before": {".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
				"after":  {".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
			},
		})
		codexBin := writeFakeCodexUnderTest(t, env.root)
		r := runCodexE2E(t, env, codexBin, []string{"--harness", "codex"}, env.bin, "")
		if r.code != ExitNoResult || !strings.Contains(r.stderr, "撞了用量上限") || strings.Contains(r.stderr, "--harness agy") {
			t.Fatalf("codex quota: code=%d stderr=%s", r.code, r.stderr)
		}
	})

	t.Run("--run-large --harness codex records harness and cross-family judge in review loop entry", func(t *testing.T) {
		t.Parallel()
		bigCase := map[string]map[string]any{"big-case": {"size": "large", "size_basis": "起插件 agent"}}
		e := setupRunLarge(t, runLargeSetupOpts{
			before:     "reply: plain",
			after:      "agentreply: FIXED",
			cases:      bigCase,
			afterFiles: map[string]string{".codex-plugin/plugin.json": `{"name":"idea-loop","version":"0.0.1"}`},
		})
		codexBin := writeFakeCodexUnderTest(t, e.root)
		childEnv := cleanAllHarnessEnv(os.Environ())
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_UNDER_TEST_BIN", codexBin)
		childEnv = setEnvVar(childEnv, "RETRO_CLAUDE_BIN", e.bin)
		childEnv = setEnvVar(childEnv, "FAKE_LOG", e.log)
		childEnv = setEnvVar(childEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
		args := append([]string{"eval", "replay", "--case", "big-case", "--run-large", "--harness", "codex"}, runLargeBaseArgs(e, 15)...)
		r := execDyna(t, childEnv, args...)
		if r.code != ExitPass {
			t.Fatalf("code=%d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
		entryBytes, err := os.ReadFile(ReviewLoopPath(e.wt, 15))
		if err != nil {
			t.Fatalf("read review loop: %v", err)
		}
		entry := string(entryBytes)
		if !strings.Contains(entry, "被测：Codex（codex）") || !strings.Contains(entry, "评委：Claude") {
			t.Fatalf("review loop entry missing harness/judge:\n%s", entry)
		}
	})
}
