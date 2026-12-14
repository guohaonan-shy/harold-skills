/**
 * Tripwire — what a session does with a frozen design: issue-session's design-session.md turns design-studio's freeze.json
 * into the spec's freeze summary, commits, and goes on by the kind of session it is. Every place it points at in
 * issue-session exists, no skill points at the section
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
const designSession = read('skills', 'engineering', 'issue-session', 'references', 'design-session.md');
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

test('design-session.md splits what comes after the commit by session, and hands nobody to-ticket', () => {
  const after = designSession.slice(designSession.indexOf('## 提交之后，按会话走'));
  assert.match(after, /设计会话[^\n]*「设计会话」/);
  assert.match(after, /triage 会话[^\n]*「交给调度」[^\n]*不切工单/);
  assert.match(after, /todo 会话[^\n]*「实现」[^\n]*draft PR[^\n]*再切工单/);
  assert.match(after, /不在 issue 会话里[^\n]*由人定/);
  assert.doesNotMatch(designSession, /to-ticket/);
});

test('without design-studio a design session stops and the issue stays in in-design; only the human skips the design', () => {
  const none = designSession.slice(designSession.indexOf('## 没装 design-studio'), designSession.indexOf('## 给什么'));
  assert.match(none, /停下[^\n]*装法[^\n]*留在 in-design/);
  assert.match(none, /人说跳过设计才往下[^\n]*`--skip-design`/);
});

test('a design that is not wholly frozen writes nothing into the spec and flips nothing', () => {
  assert.match(designSession, /`result` 不是 `pass`、文件不在或解析不了，都是还没冻结：spec 不动、不翻状态/);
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
