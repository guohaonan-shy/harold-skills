/**
 * Stage 1 provider-decoupling tripwires & Antigravity hooks.json end-to-end tests (#573):
 * - Antigravity manifests (`.antigravity-plugin/plugin.json`, `skills.json`, `mcp_config.json`, `hooks.json`) match
 *   the Claude Code manifests and stay on a single source of truth;
 * - All 15 `agents/*.md` carry provider-agnostic frontmatter (no `model:`, `effort:`, or `tools:` whitelists) and
 *   zero `${CLAUDE_PLUGIN_ROOT}` references;
 * - `agent-builder` teaches provider-agnostic frontmatter (no `model:`, `effort:`, `tools:`, hardcoded model names,
 *   or `skills:` preloading) and points execution config to runtime `## 子代理`;
 * - `dreaming/` and its agent (`adr-reconciler`) carry no Claude-only tool names
 *   (`Skill 工具`, `Agent 工具`, `${CLAUDE_PLUGIN_ROOT}`, hardcoded `sonnet` / `opus`);
 * - Antigravity `hooks.json` works end-to-end with camelCase JSON payloads (`SessionStart`, `PreToolUse`, `PostToolUse`).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { dynaBinary } from './dyna-test-bin.mjs';

const pluginRoot = process.env.STAGE1_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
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
  assert.equal(codexManifest.mcpServers, undefined);

  const skillsJson = JSON.parse(read('skills.json'));
  assert.deepEqual(
    skillsJson.entries.map((e) => e.path),
    ['skills/engineering', 'skills/productivity'],
  );

  for (const f of ['.mcp.json', 'mcp_config.json']) assert.ok(!existsSync(join(pluginRoot, f)), `${f}: the plugin starts no MCP server`);
});

test('all 5 agents have minimal provider-agnostic frontmatter and zero ${CLAUDE_PLUGIN_ROOT}', () => {
  const agentFiles = readdirSync(join(pluginRoot, 'agents')).filter((f) => f.endsWith('.md')).sort();
  assert.equal(agentFiles.length, 5);
  for (const f of agentFiles) {
    const doc = read('agents', f);
    const fm = frontmatter(doc);
    assert.match(fm, /^name:\s*\S+/m, `${f}: missing name`);
    assert.match(fm, /^description:\s*\S+/m, `${f}: missing description`);
    assert.doesNotMatch(fm, /^(model|effort|tools):/m, `${f}: frontmatter must not pin provider model/effort/tools`);
    assert.ok(!doc.includes('${CLAUDE_PLUGIN_ROOT}'), `${f}: must not contain \${CLAUDE_PLUGIN_ROOT}`);
  }
});

test('dreaming and its own agent use provider-neutral wording and delegate subagents to runtime 子代理', () => {
  const dreamingSkill = read('skills', 'productivity', 'dreaming', 'SKILL.md');
  assert.match(dreamingSkill, /dyna runtime show 子代理/);

  const refsDir = join(pluginRoot, 'skills', 'productivity', 'dreaming', 'references');
  const files = [
    ['skills/productivity/dreaming/SKILL.md', dreamingSkill],
    ...readdirSync(refsDir).filter((f) => f.endsWith('.md')).map((f) => [`skills/productivity/dreaming/references/${f}`, read('skills', 'productivity', 'dreaming', 'references', f)]),
    ['agents/adr-reconciler.md', read('agents', 'adr-reconciler.md')],
  ];
  for (const [label, text] of files) {
    assert.doesNotMatch(text, /Skill 工具|Agent 工具|\$\{CLAUDE_PLUGIN_ROOT\}|\bsonnet\b|\bopus\b/, `${label} still has provider-specific wording`);
  }
});

test('agent-builder teaches provider-agnostic frontmatter and points execution config to runtime 子代理', () => {
  const doc = read('skills', 'productivity', 'agent-builder', 'SKILL.md');
  const yamlBlock = doc.match(/```yaml\n([\s\S]*?)```/)?.[1] ?? '';
  assert.ok(yamlBlock, 'agent-builder has a yaml frontmatter template block');
  assert.match(yamlBlock, /^name:\s*\S+/m, 'template includes name');
  assert.match(yamlBlock, /^description:\s*\S+/m, 'template includes description');
  assert.match(yamlBlock, /^maxTurns:/m, 'template includes optional maxTurns');
  assert.match(yamlBlock, /^disallowedTools:/m, 'template includes optional disallowedTools');
  assert.doesNotMatch(yamlBlock, /^(model|effort|tools):/m, 'template must not pin model/effort/tools');

  assert.doesNotMatch(doc, /\b(haiku|sonnet|opus|fable)\b/i, 'must not hardcode provider model names');
  assert.doesNotMatch(doc, /`skills:`/, 'must not teach deprecated skills: preloading');
  assert.doesNotMatch(doc, /不用连接器的 agent[^\n]*`tools`/, 'must not teach tools whitelist for non-connector agents');
  assert.doesNotMatch(doc, /能用 `tools` 或 `disallowedTools`/, 'prune section must not teach tools whitelist');
  assert.match(doc, /dyna runtime show 子代理/, 'frontmatter guidance points to dyna runtime show 子代理');
  assert.match(doc, /## 子代理/, 'points to runtime ## 子代理 roster');

  const callerSec = doc.match(/^## 改调用方那一侧\s*$([\s\S]*?)(?=^## |(?![\s\S]))/m)?.[1] ?? '';
  assert.match(callerSec, /子代理[^\n]*选角表/, 'caller section reminds registering non-default config in runtime 子代理 roster');
});

test('Antigravity hooks.json executes SessionStart, PreToolUse, and PostToolUse with camelCase JSON wire contract', () => {
  const cfg = JSON.parse(read('hooks.json'));
  const hook = cfg['idea-loop'];
  assert.ok(hook, 'hooks.json must have top-level idea-loop key');
  assert.equal(hook.SessionStart.length, 3);
  assert.equal(hook.PreToolUse.length, 2);
  assert.equal(hook.PreToolUse[0].matcher, 'run_command');
  assert.equal(hook.PreToolUse[1].matcher, 'call_mcp_tool');
  assert.deepEqual(
    hook.PreToolUse[1].hooks.map((h) => h.command),
    ['./bin/dyna issues guard --hook'],
  );
  assert.equal(hook.PostToolUse[0].matcher, 'write_file|edit_file');
  assert.equal(hook.PostToolUse.length, 1);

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

    const mcpCommand = hook.PreToolUse[1].hooks[0].command;
    const mcpSaveIssue = runHook(mcpCommand, {
      conversationId: 'conv-1',
      hookEventName: 'PreToolUse',
      cwd: ws,
      toolCall: { id: 'tc-mcp-1', name: 'call_mcp_tool', args: { ServerName: 'linear-mock_linear', ToolName: 'save_issue' } },
    });
    assert.equal(mcpSaveIssue.status, 0, mcpSaveIssue.stderr);
    const mcpSaveIssueJson = JSON.parse(mcpSaveIssue.stdout);
    assert.equal(mcpSaveIssueJson.decision, 'deny');
    assert.match(mcpSaveIssueJson.reason, /dyna issues new/);

    const mcpSaveComment = runHook(mcpCommand, {
      conversationId: 'conv-1',
      hookEventName: 'PreToolUse',
      cwd: ws,
      toolCall: { id: 'tc-mcp-2', name: 'call_mcp_tool', args: { ServerName: 'linear', ToolName: 'save_comment' } },
    });
    assert.equal(mcpSaveComment.status, 0, mcpSaveComment.stderr);
    const mcpSaveCommentJson = JSON.parse(mcpSaveComment.stdout);
    assert.equal(mcpSaveCommentJson.decision, 'deny');
    assert.match(mcpSaveCommentJson.reason, /dyna issues note/);

    for (const args of [
      { ServerName: 'Linear', ToolName: 'get_issue' },
      { ServerName: 'supabase', ToolName: 'execute_sql' },
    ]) {
      const mcpAllow = runHook(mcpCommand, {
        conversationId: 'conv-1',
        hookEventName: 'PreToolUse',
        cwd: ws,
        toolCall: { id: 'tc-mcp-allow', name: 'call_mcp_tool', args },
      });
      assert.equal(mcpAllow.status, 0, mcpAllow.stderr);
      assert.deepEqual(JSON.parse(mcpAllow.stdout), { decision: 'allow' });
    }

    // 4. PostToolUse feedback returns exit 0 + {"overwriteResult":"..."} on broken spec
    const badSpec = join(ws, 'docs', 'spec', 'demo', 'demo.md');
    mkdirSync(dirname(badSpec), { recursive: true });
    writeFileSync(badSpec, '---\nissues: [1]\n---\n\n# demo\n\n## 问题陈述\n\nx\n');
    const postBad = runHook(hook.PostToolUse[0].hooks[2].command, {
      conversationId: 'conv-1',
      hookEventName: 'PostToolUse',
      cwd: ws,
      toolCall: { id: 'tc-3', name: 'write_file', args: { Path: badSpec } },
    });
    assert.equal(postBad.status, 0, postBad.stderr);
    const postBadJson = JSON.parse(postBad.stdout);
    assert.match(postBadJson.overwriteResult, /缺/);

    // 5. PostToolUse clean / out-of-scope returns exit 0 + {}
    const postClean = runHook(hook.PostToolUse[0].hooks[2].command, {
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
