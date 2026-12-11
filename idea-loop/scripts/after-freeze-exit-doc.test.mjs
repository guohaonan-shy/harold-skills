/**
 * Tripwire — idea-loop's side of what the session says after a design freeze (the words themselves are design-studio's
 * after-freeze.md, tested there): every place it points at in issue-session exists, no skill points at the section
 * 「换阶段」, which does not, and to-ticket stops when it is called inside an issue session whose issue is still in triage.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const issueSession = read('skills', 'engineering', 'issue-session', 'SKILL.md');
const toTicket = read('skills', 'engineering', 'to-ticket', 'SKILL.md');

function* walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) yield* walk(p);
    else if (/\.(md|mjs|json)$/.test(name)) yield p;
  }
}

test('issue-session has the places the design freeze sends a session to', () => {
  assert.ok(/^## 实现$/m.test(issueSession), 'the section 「实现」');
  assert.ok(/^## triage 会话$/m.test(issueSession), 'the section 「triage 会话」');
  assert.ok(/\*\*交给调度\*\*/.test(issueSession), 'the step 「交给调度」');
});

test('nothing in the plugin points at the issue-session section 「换阶段」, which does not exist', () => {
  assert.ok(!/^## .*换阶段/m.test(issueSession));
  for (const f of [...walk(join(pluginRoot, 'skills')), ...walk(join(pluginRoot, 'agents'))]) {
    assert.ok(!readFileSync(f, 'utf8').includes('换阶段'), `${f} mentions 「换阶段」`);
  }
});

test('to-ticket stops in an issue session whose issue is still in triage, and does not check when called directly', () => {
  assert.match(toTicket, /在 issue 会话里[\s\S]{0,120}issue-session[\s\S]{0,200}issues show/);
  assert.match(toTicket, /还在 triage 就停下，指回 `idea-loop:issue-session` 的「triage 会话」第 3 步「交给调度」/);
  assert.match(toTicket, /不看 label/);
  assert.match(toTicket, /人直接调本 skill、不在 issue 会话里时，不核状态/);
});
