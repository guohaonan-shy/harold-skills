/**
 * Tripwire — the plugin's flows stay runtime-agnostic.
 *
 * idea-loop's skills and agents write capabilities (scheduled task, browser, asking the human …);
 * how a capability is done in one runtime lives only in that machine's own runtime description (project, home or
 * ~/.idea-loop/, written by setup; outside skills/ and agents/, so it is never scanned). This test scans skills/ and agents/ for runtime-specific writing (tool names, CLI
 * commands, settings paths — the list is in docs/adr/0026-runtime.md, "tripwire 的名单") and
 * reports every hit as "file:line  rule  original line". Scanning stays aligned with
 * no-project-leak.test.mjs (skills/ and agents/ are in both; scripts/ and evals/ are out of both).
 *
 * Exactly one thing is let through, and why: `allowed-tools:` / `tools:` lines inside a file's frontmatter —
 * those declare which tools a skill or agent may call; a tool declared but absent in some runtime is harmless,
 * and the declaration is not a flow an agent follows. The same words in the body are still hits.
 */
import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync as fsMkdtempSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const tempDirs = [];
const mkdtempSync = (...args) => {
  const dir = fsMkdtempSync(...args);
  tempDirs.push(dir);
  return dir;
};
after(() => {
  for (const dir of tempDirs) rmSync(dir, { recursive: true, force: true });
});

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const SCANNED = ['skills', 'agents'];

const RULES = [
  ['scheduled-task tool', /create_scheduled_task|list_scheduled_tasks|list_task_runs|update_scheduled_task/],
  ['session-management tool', /mcp__ccd_session_mgmt|start_session|list_sections|create_section/],
  ['in-session loop tool', /CronCreate|CronList|CronDelete/],
  ['browser tool', /mcp__playwright__|mcp__Claude_Browser__/],
  ['asking tool', /AskUserQuestion/],
  ['review-page tool', /Artifact/],
  ['push tool', /PushNotification/],
  ['magi command', /magi /],
  ['mcp install command', /claude mcp add/],
  ['settings path', /~\/\.claude\/settings/],
  ['desktop app wording', /桌面 ?app/],
  // Stage 2 (#573): provider-coupled hardcoding locked out across all 34 skills and 15 agents.
  ['plugin root env var', /\$\{?CLAUDE_PLUGIN_ROOT\}?|CLAUDE_PLUGIN_ROOT/],
  ['skill tool wording', /Skill 工具/],
  ['agent tool wording', /Agent 工具/],
  ['subagent message tool', /\bSendMessage\b/],
  ['hardcoded review model', /gpt-5\.6-sol/],
  ['hardcoded claude agent flag', /--agent claude/],
  ['claude user rules path', /~\/\.claude\/CLAUDE\.md/],
];

// Documented rule-level exceptions where a setup doc legitimately describes a provider-specific compatibility path.
const EXCEPTIONS = new Map([
  // setup/references/home.md documents `dyna home config apply --only claude-md` symlinking ~/.claude/CLAUDE.md -> ~/home/AGENTS.md.
  ['skills/engineering/setup/references/home.md', new Set(['claude user rules path'])],
]);

function files(path) {
  if (!statSync(path).isDirectory()) return [path];
  return readdirSync(path).flatMap((name) => {
    const p = join(path, name);
    if (statSync(p).isDirectory()) return files(p);
    return name.endsWith('.md') ? [p] : [];
  });
}

/** Scan `root` (a plugin root) and return "file:line  rule  line" for every hit. */
function scan(root) {
  const hits = [];
  for (const entry of SCANNED) {
    let list;
    try { list = files(join(root, entry)); } catch { continue; }
    for (const file of list) {
      const rel = relative(root, file);
      const allowed = EXCEPTIONS.get(rel);
      let inFront = false;
      readFileSync(file, 'utf8').split('\n').forEach((line, i) => {
        if (/^---\s*$/.test(line)) {
          if (i === 0) inFront = true;
          else if (inFront) inFront = false;
          return;
        }
        if (inFront && /^(allowed-tools|tools):/.test(line)) return;
        for (const [name, re] of RULES) {
          if (allowed?.has(name)) continue;
          if (re.test(line)) {
            hits.push(`${rel}:${i + 1}  ${name}  ${line.trim().slice(0, 100)}`);
            break;
          }
        }
      });
    }
  }
  return hits;
}

function fixture() {
  const root = mkdtempSync(join(tmpdir(), 'runtime-tripwire-'));
  const put = (rel, text) => {
    mkdirSync(dirname(join(root, rel)), { recursive: true });
    writeFileSync(join(root, rel), text);
  };
  put('skills/engineering/hardcoded/SKILL.md',
    '---\nname: hardcoded\nallowed-tools: AskUserQuestion, mcp__playwright__browser_click\n---\n\n先问人。\n用 create_scheduled_task 建任务。\n用 Skill 工具调别的 skill，再用 Agent 工具起子代理，用 SendMessage 发消息。\n读 ${CLAUDE_PLUGIN_ROOT}/foo.md，跑 --model gpt-5.6-sol --agent claude，读 ~/.claude/CLAUDE.md。\n');
  put('agents/worker.md', '---\nname: worker\ntools: PushNotification\n---\n\n跑 `magi cron list`。\n');
  return root;
}

test('fixture with hard-coded tool names goes red: every body hit is reported with file:line, rule and the line', () => {
  const hits = scan(fixture());
  assert.deepEqual(hits, [
    'skills/engineering/hardcoded/SKILL.md:7  scheduled-task tool  用 create_scheduled_task 建任务。',
    'skills/engineering/hardcoded/SKILL.md:8  skill tool wording  用 Skill 工具调别的 skill，再用 Agent 工具起子代理，用 SendMessage 发消息。',
    'skills/engineering/hardcoded/SKILL.md:9  plugin root env var  读 ${CLAUDE_PLUGIN_ROOT}/foo.md，跑 --model gpt-5.6-sol --agent claude，读 ~/.claude/CLAUDE.md。',
    'agents/worker.md:6  magi command  跑 `magi cron list`。',
  ]);
});

test('provider-hardcoding rules fire individually on Agent 工具, SendMessage, gpt-5.6-sol, --agent claude, and ~/.claude/CLAUDE.md', () => {
  const root = mkdtempSync(join(tmpdir(), 'runtime-tripwire-provider-'));
  mkdirSync(join(root, 'skills', 'engineering', 'demo'), { recursive: true });
  writeFileSync(
    join(root, 'skills', 'engineering', 'demo', 'SKILL.md'),
    [
      '---',
      'name: demo',
      '---',
      '用 Agent 工具起它。',
      '用 SendMessage 叫回它。',
      '跑 dyna agent codex run --model gpt-5.6-sol。',
      '开会话带 --agent claude。',
      '读 ~/.claude/CLAUDE.md。',
    ].join('\n'),
  );
  const hits = scan(root);
  assert.deepEqual(hits.map((h) => h.split('  ')[1]), [
    'agent tool wording',
    'subagent message tool',
    'hardcoded review model',
    'hardcoded claude agent flag',
    'claude user rules path',
  ]);
});

test('the same words in frontmatter tool declarations are let through; in a body they are not', () => {
  const root = fixture();
  assert.ok(!scan(root).some((h) => /:(3|4):/.test(h)), 'frontmatter allowed-tools / tools lines are exempt');
});

test('skills/ and agents/ write capability names, not runtime-specific tools', () => {
  const hits = scan(pluginRoot);
  assert.deepEqual(hits, [], `runtime-specific writing outside the runtime data:\n${hits.join('\n')}`);
});
