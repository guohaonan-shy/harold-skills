/**
 * Tripwire — session management goes through dyna (spec multi-repo-orchestration, ticket 01): opening an issue
 * session, grouping it, counting sessions and closing up are `dyna session` commands, reached through the
 * capability 『会话管理』 of the runtime description. The console's own command line (`orca …`) is written once, in
 * dyna's Orca implementation; issue-dispatch and issue-session name the capability and never a console command.
 *
 * Before: the runtime description's 「会话管理」 was a list of `orca worktree …` / `orca agent …` commands for the
 * sessions to paste. The red case below is that text, and the same commands written into a skill.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const skillDir = (...p) => join(root, 'skills', ...p);

function mdFiles(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) mdFiles(p, out);
    else if (p.endsWith('.md')) out.push(p);
  }
  return out;
}

// A call of the console's command line: `orca` as a word that starts a command, followed by a subcommand.
const consoleCall = /(?:^|[\s`;&|(])orca\s+[a-z][\w-]*/gm;
const consoleCommands = (text) => [...text.matchAll(consoleCall)].map((m) => m[0].trim());

const skills = ['issue-dispatch', 'issue-session'];
const files = skills.flatMap((s) => mdFiles(skillDir('engineering', s)));

test('the check goes red on the old way: the runtime description\'s session management written as orca commands', () => {
  const oldSection = [
    '- **列会话**：`orca worktree list --json`，取 `result.worktrees`。',
    '- **开一个 issue 会话**：先读 Orca 当前默认 agent：`orca agent installed --json`，然后',
    '  `orca worktree create --repo path:<clone> --name <号>-<slug> --no-parent --agent <默认agent> --surface chat --prompt "<prompt>" --json`',
    '- **分组**：`orca worktree set --worktree path:"$PWD" --workspace-status <id> --json`',
  ].join('\n');
  assert.equal(consoleCommands(oldSection).length, 4);
  const session = readFileSync(skillDir('engineering', 'issue-session', 'SKILL.md'), 'utf8');
  const pasted = session.replace('用『会话管理』的「分组」', '跑 `orca worktree set --worktree path:"$PWD" --workspace-status in-progress --json`');
  assert.notEqual(pasted, session, 'the 归位 step still names 『会话管理』的「分组」');
  assert.equal(consoleCommands(pasted).length, 1);
  assert.deepEqual(consoleCommands('Orca 的看板（orca 是它的命令行）'), [], 'the console named in prose is not a command');
});

test('issue-dispatch and issue-session, SKILL.md and references, call no console command', () => {
  assert.ok(files.length >= 4, `found ${files.length} files`);
  for (const f of files) {
    assert.deepEqual(consoleCommands(readFileSync(f, 'utf8')), [], relative(root, f));
  }
});

test('they reach sessions through the capability 『会话管理』, whose how-to the runtime description gives', () => {
  const dispatch = readFileSync(skillDir('engineering', 'issue-dispatch', 'SKILL.md'), 'utf8');
  const session = readFileSync(skillDir('engineering', 'issue-session', 'SKILL.md'), 'utf8');
  assert.match(dispatch, /`dyna runtime show 会话管理`/);
  assert.match(session, /『会话管理』的「分组」/);
  assert.match(session, /『会话管理』的「会话收尾」/);
});

test('the capability template tells a description to write dyna session where dyna drives the console', () => {
  const caps = readFileSync(join(root, 'runtime', 'capabilities.md'), 'utf8');
  const tmpl = caps.slice(caps.indexOf('### 会话管理'), caps.indexOf('### 子代理'));
  assert.match(tmpl, /`dyna session`/);
  assert.match(tmpl, /`dyna runtime check`/);
});
