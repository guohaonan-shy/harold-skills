/**
 * Stage 1 provider-decoupling tripwires & Antigravity hooks.json end-to-end tests (#573):
 * - Antigravity manifests (`.antigravity-plugin/plugin.json`, `skills.json`, `mcp_config.json`, `hooks.json`) match
 *   the Claude Code manifests and stay on a single source of truth;
 * - All 15 `agents/*.md` carry provider-agnostic frontmatter (no `model:`, `effort:`, or `tools:` whitelists) and
 *   zero `${CLAUDE_PLUGIN_ROOT}` references;
 * - `dreaming/` and its 3 agents (`adr-reconciler`, `design-steward`, `ui-reviewer`) carry no Claude-only tool names
 *   (`Skill 工具`, `Agent 工具`, `${CLAUDE_PLUGIN_ROOT}`, hardcoded `sonnet` / `opus`);
 * - Antigravity `hooks.json` works end-to-end with camelCase JSON payloads (`SessionStart`, `PreToolUse`, `PostToolUse`).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { dynaBinary } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const frontmatter = (doc) => doc.split(/^---\s*$/m)[1] ?? '';
const tmp = (what) => realpathSync(mkdtempSync(join(tmpdir(), `stage1-${what}-`)));

test('Antigravity and Codex manifests match Claude manifests and share one skills/ + agents/ source of truth', () => {
  const claudeManifest = JSON.parse(read('.claude-plugin', 'plugin.json'));
  const agyManifest = JSON.parse(read('.antigravity-plugin', 'plugin.json'));
  const codexManifest = JSON.parse(read('.codex-plugin', 'plugin.json'));
  assert.equal(agyManifest.name, claudeManifest.name);
  assert.equal(agyManifest.version, claudeManifest.version);
  assert.equal(codexManifest.name, claudeManifest.name);
  assert.equal(codexManifest.version, claudeManifest.version);
  assert.equal(codexManifest.skills, './skills/');
  assert.equal(codexManifest.mcpServers, './mcp_config.json');

  const skillsJson = JSON.parse(read('skills.json'));
  assert.deepEqual(
    skillsJson.entries.map((e) => e.path),
    ['skills/engineering', 'skills/design', 'skills/productivity', 'skills/seo'],
  );

  const claudeMcp = JSON.parse(read('.mcp.json')).mcpServers;
  const agyMcp = JSON.parse(read('mcp_config.json')).mcpServers;
  assert.deepEqual(Object.keys(agyMcp), Object.keys(claudeMcp));
  assert.deepEqual(agyMcp['design-archive'], { command: './bin/dyna', args: ['mcp', 'design-archive'] });
  assert.deepEqual(agyMcp.mobbin, { url: 'https://api.mobbin.com/mcp' });
});

test('all 15 agents have minimal provider-agnostic frontmatter and zero ${CLAUDE_PLUGIN_ROOT}', () => {
  const agentFiles = readdirSync(join(pluginRoot, 'agents')).filter((f) => f.endsWith('.md')).sort();
  assert.equal(agentFiles.length, 15);
  for (const f of agentFiles) {
    const doc = read('agents', f);
    const fm = frontmatter(doc);
    assert.match(fm, /^name:\s*\S+/m, `${f}: missing name`);
    assert.match(fm, /^description:\s*\S+/m, `${f}: missing description`);
    assert.doesNotMatch(fm, /^(model|effort|tools):/m, `${f}: frontmatter must not pin provider model/effort/tools`);
    assert.ok(!doc.includes('${CLAUDE_PLUGIN_ROOT}'), `${f}: must not contain \${CLAUDE_PLUGIN_ROOT}`);
  }
});

test('dreaming and its 3 agents use provider-neutral wording and delegate subagents to runtime 子代理', () => {
  const dreamingSkill = read('skills', 'productivity', 'dreaming', 'SKILL.md');
  assert.match(dreamingSkill, /dyna runtime show 子代理/);

  const refsDir = join(pluginRoot, 'skills', 'productivity', 'dreaming', 'references');
  const files = [
    ['skills/productivity/dreaming/SKILL.md', dreamingSkill],
    ...readdirSync(refsDir).filter((f) => f.endsWith('.md')).map((f) => [`skills/productivity/dreaming/references/${f}`, read('skills', 'productivity', 'dreaming', 'references', f)]),
    ['agents/adr-reconciler.md', read('agents', 'adr-reconciler.md')],
    ['agents/design-steward.md', read('agents', 'design-steward.md')],
    ['agents/ui-reviewer.md', read('agents', 'ui-reviewer.md')],
  ];
  for (const [label, text] of files) {
    assert.doesNotMatch(text, /Skill 工具|Agent 工具|\$\{CLAUDE_PLUGIN_ROOT\}|\bsonnet\b|\bopus\b/, `${label} still has provider-specific wording`);
  }
});

test('Antigravity hooks.json executes SessionStart, PreToolUse, and PostToolUse with camelCase JSON wire contract', () => {
  const cfg = JSON.parse(read('hooks.json'));
  const hook = cfg['idea-loop'];
  assert.ok(hook, 'hooks.json must have top-level idea-loop key');
  assert.equal(hook.SessionStart.length, 3);
  assert.equal(hook.PreToolUse[0].matcher, 'run_command');
  assert.equal(hook.PostToolUse[0].matcher, 'write_file|edit_file');
  assert.equal(hook.PostToolUse[1].matcher, 'run_command');

  const bin = dynaBinary();
  const root = tmp('world');
  const home = join(root, 'home');
  const ws = join(root, 'ws');
  mkdirSync(join(home, 'runtime'), { recursive: true });
  mkdirSync(ws, { recursive: true });
  writeFileSync(join(home, 'runtime', 'sample.md'), '# sample\n\n标记：`SAMPLE_AGY`\n\n## 推送\n\nsample push\n');

  const runHook = (command, payload, extraEnv = {}) =>
    spawnSync('sh', ['-c', command], {
      cwd: pluginRoot, // Antigravity executes plugin hooks with cwd = plugin root
      input: JSON.stringify(payload),
      encoding: 'utf8',
      env: {
        PATH: process.env.PATH,
        HOME: root,
        IDEA_LOOP_HOME: home,
        IDEA_LOOP_DYNA_BIN: bin,
        SAMPLE_AGY: '1',
        ...extraEnv,
      },
    });

  try {
    // 1. SessionStart returns {"injectSteps":[{"systemMessage":{"systemMessage":"..."}}]}
    const ss = runHook(hook.SessionStart[0].command, {
      conversationId: 'conv-1',
      hookEventName: 'SessionStart',
      cwd: ws,
    });
    assert.equal(ss.status, 0, ss.stderr);
    const ssJson = JSON.parse(ss.stdout);
    assert.match(ssJson.injectSteps[0].systemMessage.systemMessage, /当前运行环境：sample/);

    // 2. PreToolUse deny returns exit 0 + {"decision":"deny","reason":"..."}
    const preDeny = runHook(hook.PreToolUse[0].hooks[1].command, {
      conversationId: 'conv-1',
      hookEventName: 'PreToolUse',
      cwd: ws,
      toolCall: { id: 'tc-1', name: 'run_command', args: { CommandLine: 'git worktree remove ../x' } },
    });
    assert.equal(preDeny.status, 0, preDeny.stderr);
    const preDenyJson = JSON.parse(preDeny.stdout);
    assert.equal(preDenyJson.decision, 'deny');
    assert.match(preDenyJson.reason, /dyna worktree remove/);

    // 3. PreToolUse allow returns exit 0 + {"decision":"allow"}
    const preAllow = runHook(hook.PreToolUse[0].hooks[1].command, {
      conversationId: 'conv-1',
      hookEventName: 'PreToolUse',
      cwd: ws,
      toolCall: { id: 'tc-2', name: 'run_command', args: { CommandLine: 'git worktree list' } },
    });
    assert.equal(preAllow.status, 0, preAllow.stderr);
    assert.deepEqual(JSON.parse(preAllow.stdout), { decision: 'allow' });

    // 4. PostToolUse feedback returns exit 0 + {"overwriteResult":"..."} on broken spec
    const badSpec = join(ws, 'docs', 'spec', 'demo', 'demo.md');
    mkdirSync(dirname(badSpec), { recursive: true });
    writeFileSync(badSpec, '---\nissues: [1]\n---\n\n# demo\n\n## 问题陈述\n\nx\n');
    const postBad = runHook(hook.PostToolUse[0].hooks[4].command, {
      conversationId: 'conv-1',
      hookEventName: 'PostToolUse',
      cwd: ws,
      toolCall: { id: 'tc-3', name: 'write_file', args: { Path: badSpec } },
    });
    assert.equal(postBad.status, 0, postBad.stderr);
    const postBadJson = JSON.parse(postBad.stdout);
    assert.match(postBadJson.overwriteResult, /缺/);

    // 5. PostToolUse clean / out-of-scope returns exit 0 + {}
    const postClean = runHook(hook.PostToolUse[0].hooks[4].command, {
      conversationId: 'conv-1',
      hookEventName: 'PostToolUse',
      cwd: ws,
      toolCall: { id: 'tc-4', name: 'write_file', args: { Path: join(ws, 'README.md') } },
    });
    assert.equal(postClean.status, 0, postClean.stderr);
    assert.deepEqual(JSON.parse(postClean.stdout), {});
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
