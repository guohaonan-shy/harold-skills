package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakeAgyScript = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const pIdx = args.indexOf('-p');
const prompt = pIdx >= 0 && pIdx + 1 < args.length ? args[pIdx + 1] : fs.readFileSync(0, 'utf8');
const cwd = process.cwd();
const pluginDir = path.join(cwd, '.agents', 'plugins', 'idea-loop');
const isWorker = fs.existsSync(path.join(pluginDir, 'MARK'));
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
const rulesDir = path.join(cwd, '.agents', 'rules');
const rules = {};
for (const rel of listRel(rulesDir)) {
  rules[rel] = fs.readFileSync(path.join(rulesDir, rel), 'utf8');
}
fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({
  kind: isWorker ? 'agy-worker' : 'agy-judge',
  args,
  prompt,
  cwd,
  pluginFiles: listRel(pluginDir),
  rules,
}) + '\n');

let stepIdx = 0;
const emit = (o) => process.stdout.write(JSON.stringify({ conversation_id: 'agy-conv-1', ...o }) + '\n');
emit({ event: 'init', init: { cwd, model: 'gemini-3-pro', tools: ['read_file', 'run_command', 'invoke_subagent', 'open_browser_url'], permission_mode: 'dangerously_skip_permissions' } });

if (isWorker) {
  const mark = fs.readFileSync(path.join(pluginDir, 'MARK'), 'utf8');
  if (/^quota$/m.test(mark)) {
    emit({ event: 'result', result: { status: 'ERROR', error: '429 quota exceeded for Antigravity', num_turns: 1, duration_seconds: 0.4 } });
    process.exitCode = 1;
  } else if (/^agent$/m.test(mark)) {
    emit({ event: 'step_update', step_update: { step_index: ++stepIdx, state: 'RUNNING', step_type: 'tool', tool_name: 'invoke_subagent', tool_info: { name: 'invoke_subagent', parameters: { TypeName: 'research' } } } });
    setInterval(() => {}, 1000);
  } else if (/^browser$/m.test(mark)) {
    emit({ event: 'step_update', step_update: { step_index: ++stepIdx, state: 'RUNNING', step_type: 'tool', tool_name: 'open_browser_url', tool_info: { name: 'open_browser_url', parameters: { Url: 'https://example.invalid' } } } });
    setInterval(() => {}, 1000);
  } else {
    const m = /^(agent)?reply: (.*)$/m.exec(mark);
    const text = m ? m[2] : 'nothing';
    if (m && m[1]) {
      emit({ event: 'step_update', step_update: { step_index: ++stepIdx, state: 'DONE', step_type: 'tool', tool_name: 'invoke_subagent', tool_info: { name: 'invoke_subagent', parameters: { TypeName: 'research' } } } });
    }
    for (const u of mark.matchAll(/^read: (.*)$/gm)) {
      emit({ event: 'step_update', step_update: { step_index: ++stepIdx, state: 'DONE', step_type: 'tool', tool_name: 'read_file', tool_info: { name: 'read_file', parameters: { Path: path.join(pluginDir, u[1]) } } } });
    }
    fs.mkdirSync(path.join(cwd, 'docs'), { recursive: true });
    fs.writeFileSync(path.join(cwd, 'docs', 'out.md'), text);
    emit({
      event: 'result',
      result: {
        status: 'SUCCESS',
        response: text,
        num_turns: 2,
        duration_seconds: 1.5,
        usage: { input_tokens: 120, output_tokens: 45 },
      },
    });
  }
} else {
  const a = /产物 A[\s\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\s\S]*/.exec(prompt)?.[0] ?? '';
  const ans = (s) => (s.includes('FIXED') ? '是' : '否');
  const said = JSON.stringify({ A: { answer: ans(a), cite: 'agy cite A' }, B: { answer: ans(b), cite: 'agy cite B' } });
  emit({ event: 'result', result: { status: 'SUCCESS', response: said, num_turns: 1, duration_seconds: 0.5, usage: { input_tokens: 50, output_tokens: 20 } } });
}
`

func writeFakeAgy(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "fake-agy")
	if err := os.WriteFile(p, []byte(fakeAgyScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func runAgyE2E(t *testing.T, env e2eEnv, agyBin string, extraArgs []string, withCodex, withClaude bool) cliResult {
	t.Helper()
	childEnv := os.Environ()
	var filtered []string
	for _, kv := range childEnv {
		if strings.HasPrefix(kv, "RETRO_CLAUDE_BIN=") || strings.HasPrefix(kv, "RETRO_CODEX_BIN=") || strings.HasPrefix(kv, "RETRO_AGY_BIN=") {
			continue
		}
		filtered = append(filtered, kv)
	}
	childEnv = filtered
	childEnv = setEnvVar(childEnv, "RETRO_AGY_BIN", agyBin)
	childEnv = setEnvVar(childEnv, "FAKE_LOG", env.log)
	childEnv = setEnvVar(childEnv, "TMPDIR", env.tmp)
	childEnv = setEnvVar(childEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
	if withCodex {
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_BIN", env.codex)
	}
	if withClaude {
		childEnv = setEnvVar(childEnv, "RETRO_CLAUDE_BIN", env.bin)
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

func TestReplayAgyHarness(t *testing.T) {
	t.Parallel()

	t.Run("invalid --harness exits 2", func(t *testing.T) {
		t.Parallel()
		env := setupE2E(t, e2eSetupOpts{before: "reply: plain", after: "reply: FIXED"})
		agyBin := writeFakeAgy(t, env.root)
		r := runAgyE2E(t, env, agyBin, []string{"--harness", "bogus"}, true, false)
		if r.code != ExitBadArgs {
			t.Fatalf("code=%d, want 2\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
	})

	t.Run("--harness agy (and alias antigravity) stages plugin & rules, passes with exercised hit, and --settle preserves harness", func(t *testing.T) {
		t.Parallel()
		skillRel := "skills/engineering/some-skill/SKILL.md"
		env := setupE2E(t, e2eSetupOpts{
			before:    "reply: plain",
			after:     "reply: FIXED\nread: " + skillRel,
			caseExtra: map[string]any{"prompt": "把这件事摆给我"},
			repoFiles: map[string]string{
				".agents/plugins/idea-loop/OLD_STALE.md": "should be deleted\n",
				"docs/index.md":                          "# 知识库\n",
			},
			pluginFiles: map[string]map[string]string{
				"before": {
					".claude-plugin/plugin.json": `{"name":"idea-loop"}`,
					skillRel:                     "# before\n",
					"evals/retro/secret.txt":     "secret\n",
					RulesFile:                    "## 思考与决策\n\n旧思考\n\n## 沟通\n\n旧沟通\n\n## 证据\n\n旧证据\n",
				},
				"after": {
					".claude-plugin/plugin.json": `{"name":"idea-loop"}`,
					skillRel:                     "# after\n",
					"evals/retro/secret.txt":     "secret\n",
					RulesFile:                    "## 思考与决策\n\n新思考\n\n## 沟通\n\n新沟通\n\n## 证据\n\n新证据\n",
				},
			},
		})
		agyBin := writeFakeAgy(t, env.root)
		r := runAgyE2E(t, env, agyBin, []string{"--harness", "antigravity"}, true, false)
		if r.code != ExitPass {
			t.Fatalf("code=%d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
		res := readResultJSON(t, r.stdout)
		if res.Harness != HarnessAgy {
			t.Fatalf("result.harness = %q, want agy", res.Harness)
		}
		if res.Judge != "codex" || res.Outcome != "pass" {
			t.Fatalf("unexpected result: judge=%q outcome=%q", res.Judge, res.Outcome)
		}
		if res.Exercised == nil || res.Exercised.Status != "hit" || res.Exercised.Via != "read" || res.Exercised.Name != skillRel {
			t.Fatalf("unexpected exercised: %+v", res.Exercised)
		}
		if !strings.Contains(r.stdout, "被测：Antigravity（agy）") {
			t.Fatalf("stdout missing harness label:\n%s", r.stdout)
		}

		// Verify plugin staging and rules injection from fake-agy probe log.
		rawLog, err := os.ReadFile(env.log + ".json")
		if err != nil {
			t.Fatalf("read probe log: %v", err)
		}
		var agyRecs []struct {
			Kind        string            `json:"kind"`
			PluginFiles []string          `json:"pluginFiles"`
			Rules       map[string]string `json:"rules"`
		}
		for _, line := range strings.Split(strings.TrimSpace(string(rawLog)), "\n") {
			var rec struct {
				Kind        string            `json:"kind"`
				PluginFiles []string          `json:"pluginFiles"`
				Rules       map[string]string `json:"rules"`
			}
			if json.Unmarshal([]byte(line), &rec) == nil && rec.Kind == "agy-worker" {
				agyRecs = append(agyRecs, rec)
			}
		}
		if len(agyRecs) != 2 {
			t.Fatalf("expected 2 agy-worker calls, got %d", len(agyRecs))
		}
		for _, rec := range agyRecs {
			for _, pf := range rec.PluginFiles {
				if pf == "OLD_STALE.md" || strings.HasPrefix(pf, "evals/") {
					t.Fatalf("unexpected file in staged .agents/plugins/idea-loop: %q", pf)
				}
			}
			if !strings.Contains(rec.Rules["home-rules.md"], "trigger: always_on") {
				t.Fatalf("missing always_on home-rules.md: %+v", rec.Rules)
			}
		}

		// Verify artifact.md does not include .agents/plugins/ or .agents/rules/ as changed files.
		mDir := runDirRe.FindStringSubmatch(r.stdout)
		if mDir == nil {
			t.Fatalf("no run dir in stdout:\n%s", r.stdout)
		}
		runDir := mDir[1]
		afterArt, err := os.ReadFile(filepath.Join(runDir, "after", "artifact.md"))
		if err != nil {
			t.Fatalf("read after artifact: %v", err)
		}
		if strings.Contains(string(afterArt), ".agents/plugins") || strings.Contains(string(afterArt), ".agents/rules") {
			t.Fatalf("artifact.md polluted with .agents/ files:\n%s", string(afterArt))
		}

		// Verify --settle preserves harness field.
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
		if settled.Harness != HarnessAgy || !settled.Settled {
			t.Fatalf("settled result lost harness: harness=%q settled=%v", settled.Harness, settled.Settled)
		}
		if !strings.Contains(settleRes.stdout, "被测：Antigravity（agy）") {
			t.Fatalf("settle stdout missing harness label:\n%s", settleRes.stdout)
		}
	})

	t.Run("small case escalation under --harness agy aborts immediately, exits 3, and relabels large", func(t *testing.T) {
		t.Parallel()
		for _, kind := range []string{"agent", "browser"} {
			t.Run(kind, func(t *testing.T) {
				t.Parallel()
				env := setupE2E(t, e2eSetupOpts{
					before: kind,
					after:  "reply: FIXED",
					pluginFiles: map[string]map[string]string{
						"before": {".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
						"after":  {".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
					},
				})
				agyBin := writeFakeAgy(t, env.root)
				r := runAgyE2E(t, env, agyBin, []string{"--harness", "agy"}, true, false)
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

	t.Run("agy quota error exits 5; claude 429 exits 5 with --harness agy hint", func(t *testing.T) {
		t.Parallel()
		envAgy := setupE2E(t, e2eSetupOpts{
			before: "quota",
			after:  "reply: FIXED",
			pluginFiles: map[string]map[string]string{
				"before": {".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
				"after":  {".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
			},
		})
		agyBin := writeFakeAgy(t, envAgy.root)
		rAgy := runAgyE2E(t, envAgy, agyBin, []string{"--harness", "agy"}, true, false)
		if rAgy.code != ExitNoResult || !strings.Contains(rAgy.stderr, "撞了用量上限") || strings.Contains(rAgy.stderr, "--harness agy") {
			t.Fatalf("agy quota: code=%d stderr=%s", rAgy.code, rAgy.stderr)
		}

		envClaude := setupE2E(t, e2eSetupOpts{before: "limit", after: "reply: FIXED"})
		rClaude := runE2E(t, envClaude, nil, runE2EOpts{codex: "missing"})
		if rClaude.code != ExitNoResult || !strings.Contains(rClaude.stderr, "撞了用量上限") || !strings.Contains(rClaude.stderr, Claude429AgyHint) {
			t.Fatalf("claude 429: code=%d stderr=%s", rClaude.code, rClaude.stderr)
		}
	})

	t.Run("judge fallback when codex unavailable: prefers cross-family claude, else agy marked same-family", func(t *testing.T) {
		t.Parallel()
		// With RETRO_CLAUDE_BIN available: falls back to cross-family claude.
		envCross := setupE2E(t, e2eSetupOpts{
			before: "reply: plain",
			after:  "reply: FIXED",
			pluginFiles: map[string]map[string]string{
				"before": {".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
				"after":  {".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
			},
		})
		agyBin1 := writeFakeAgy(t, envCross.root)
		rCross := runAgyE2E(t, envCross, agyBin1, []string{"--harness", "agy"}, false, true)
		if rCross.code != ExitPass {
			t.Fatalf("cross fallback: code=%d\nstdout=%s\nstderr=%s", rCross.code, rCross.stdout, rCross.stderr)
		}
		resCross := readResultJSON(t, rCross.stdout)
		if resCross.Judge != "claude" || !strings.Contains(rCross.stdout, "评委：Claude") {
			t.Fatalf("cross fallback: judge=%q stdout=%s", resCross.Judge, rCross.stdout)
		}

		// With neither codex nor claude: falls back to agy and marks same-family.
		envSame := setupE2E(t, e2eSetupOpts{
			before: "reply: plain",
			after:  "reply: FIXED",
			pluginFiles: map[string]map[string]string{
				"before": {".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
				"after":  {".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
			},
		})
		agyBin2 := writeFakeAgy(t, envSame.root)
		rSame := runAgyE2E(t, envSame, agyBin2, []string{"--harness", "agy"}, false, false)
		if rSame.code != ExitPass {
			t.Fatalf("same-family fallback: code=%d\nstdout=%s\nstderr=%s", rSame.code, rSame.stdout, rSame.stderr)
		}
		resSame := readResultJSON(t, rSame.stdout)
		if resSame.Judge != "agy" || !strings.Contains(rSame.stdout, "评委：Antigravity（同家族）") {
			t.Fatalf("same-family fallback: judge=%q stdout=%s", resSame.Judge, rSame.stdout)
		}
	})

	t.Run("--run-large --harness agy records harness in review loop entry", func(t *testing.T) {
		t.Parallel()
		bigCase := map[string]map[string]any{"big-case": {"size": "large", "size_basis": "起插件 agent"}}
		e := setupRunLarge(t, runLargeSetupOpts{
			before:     "reply: plain",
			after:      "agentreply: FIXED",
			cases:      bigCase,
			afterFiles: map[string]string{".claude-plugin/plugin.json": `{"name":"idea-loop"}`},
		})
		agyBin := writeFakeAgy(t, e.root)
		childEnv := os.Environ()
		var filtered []string
		for _, kv := range childEnv {
			if strings.HasPrefix(kv, "RETRO_CLAUDE_BIN=") || strings.HasPrefix(kv, "RETRO_CODEX_BIN=") || strings.HasPrefix(kv, "RETRO_AGY_BIN=") {
				continue
			}
			filtered = append(filtered, kv)
		}
		childEnv = setEnvVar(filtered, "RETRO_AGY_BIN", agyBin)
		childEnv = setEnvVar(childEnv, "RETRO_CODEX_BIN", e.codex)
		childEnv = setEnvVar(childEnv, "FAKE_LOG", e.log)
		childEnv = setEnvVar(childEnv, "IDEA_LOOP_DYNA_BIN", testDynaBin(t))
		args := append([]string{"eval", "replay", "--case", "big-case", "--run-large", "--harness", "agy"}, runLargeBaseArgs(e, 12)...)
		r := execDyna(t, childEnv, args...)
		if r.code != ExitPass {
			t.Fatalf("code=%d\nstdout=%s\nstderr=%s", r.code, r.stdout, r.stderr)
		}
		entryBytes, err := os.ReadFile(ReviewLoopPath(e.wt, 12))
		if err != nil {
			t.Fatalf("read review loop: %v", err)
		}
		entry := string(entryBytes)
		if !strings.Contains(entry, "被测：Antigravity（agy）") || !strings.Contains(entry, "评委：Codex") {
			t.Fatalf("review loop entry missing harness/judge:\n%s", entry)
		}
	})
}
