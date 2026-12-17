/**
 * Tripwire — a bug is reproduced before a spec is written (spec bug-playbook, issue #658). The playbook is a
 * reference of issue-session; what is not a reproduction (reading the code, an injected fault) is defined in
 * `verify`'s 「不算数的」 column, and the places that let an unreproduced bug through (the draft's 「复现过」, the
 * triager, PR review's check of candidates, opening an issue) point at it. The playbook keeps its own line because
 * with only a pointer the session does not go and read verify. The mechanical half (does the evidence comment hold a
 * command and its output) is `dyna issues repro`. It reads the text: it catches a missing pointer or criterion.
 * Whether an agent follows it is what the replay cases are for.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => (existsSync(join(root, ...p)) ? readFileSync(join(root, ...p), 'utf8') : '');
const session = (...p) => read('skills', 'engineering', 'issue-session', ...p);
const playbook = session('references', 'bug-playbook.md');
const section = (text, name) => text.split(`\n## ${name}\n`)[1]?.split('\n## ')[0] ?? '';
const body = (md) => md.replace(/^---\n[\s\S]*?\n---\n/, '');

test('the playbook says how to tell a bug, seven steps each with a done condition, the disposition table, the three questions and the night', () => {
  assert.ok(playbook, 'issue-session/references/bug-playbook.md exists');
  for (const name of ['怎么认 bug', '步骤', '复现之后的处置', '只问三种', '夜里']) assert.ok(section(playbook, name), `has 「${name}」`);
  const steps = section(playbook, '步骤').split('\n').filter((l) => /^\d\. \*\*/.test(l));
  assert.equal(steps.length, 7);
  for (const s of steps) assert.match(s, /完成条件/, s.slice(0, 20));
  const rows = section(playbook, '复现之后的处置').split('\n').filter((l) => l.startsWith('|')).slice(2);
  assert.equal(rows.length, 6);
  assert.match(section(playbook, '复现之后的处置'), /付款、丢数据、越权/);
  assert.equal(section(playbook, '只问三种').match(/^\d\. /gm)?.length, 3);
  assert.match(section(playbook, '夜里'), /night-mode\.md/);
  assert.match(section(playbook, '夜里'), /第 3 种照旧不替人定/);
  assert.match(playbook, /idea-loop:verify/);
  assert.doesNotMatch(playbook, /cursor|pstack|benny/i, 'the source is named in the LICENSE, not in the text');
  const licence = session('references', 'LICENSE');
  assert.match(licence, /cursor\/plugins/);
  assert.match(licence, /commit [0-9a-f]{7}/);
  assert.match(licence, /MIT License/);
});

test('issue-session points at the playbook once on the triage route and once on the todo route', () => {
  const md = body(session('SKILL.md'));
  const triage = section(md, 'triage 会话');
  const todo = section(md, 'todo 会话');
  assert.equal(triage.match(/references\/bug-playbook\.md/g)?.length, 1);
  assert.equal(todo.match(/references\/bug-playbook\.md/g)?.length, 1);
  assert.match(playbook, /triage 会话里没有「待定」的，spec 提交后直接翻 todo/);
});

test('the draft\'s 「复现过」 refuses a comment that says 「未做」 or 「读代码核对」 and names the command', () => {
  const item = session('references', 'draft-spec.md').split('\n').find((l) => l.startsWith('3. **复现过**'));
  assert.match(item, /「未做」/);
  assert.match(item, /「读代码核对」/);
  assert.match(item, /不算/);
  assert.match(item, /dyna issues repro <docs> <号>/);
});

test('settling with the human and handing back: a bug stops or goes back only for the three questions', () => {
  const draft = session('references', 'draft-spec.md');
  assert.match(section(draft, '跟人定要 grill 的'), /\*\*bug\*\*[^\n]*只问三种/);
  assert.match(session('references', 'hand-back.md'), /bug 只有[^\n]*「只问三种」/);
});

test('night mode points at the playbook\'s disposition table and still does not decide the third question', () => {
  const night = session('references', 'night-mode.md');
  assert.match(night, /bug-playbook\.md[^\n]*「复现之后的处置」/);
  assert.match(night, /第 3 种[^\n]*不替人定/);
});

test('the triager: only 「不算数的」 evidence is not a reproduction, no 「属实」 without one, the triage note is checked before committing, bugs routed by the table', () => {
  const md = read('agents', 'issue-triager.md');
  const step4 = md.split('\n4. **复现**')[1]?.split('\n5. ')[0] ?? '';
  assert.match(step4, /「不算数的」/);
  assert.match(step4, /不写「属实」/);
  assert.match(step4, /dyna issues repro --file <docs>\/raw\/issues\/<号>\.md/);
  assert.match(md, /\*\*bug\*\*[^\n]*三种题都不沾的建议 todo，沾一种就建议 triage/);
  assert.match(md, /\*\*bug 复现不出\*\*/);
  assert.match(md, /付款、丢数据、越权/);
});

test('PR review drops a candidate that only shows up with an injected fault and opens no issue for it, payment / data loss / privilege excepted', () => {
  const ref = (f) => read('skills', 'engineering', 'pr-review', 'references', f);
  for (const f of ['review-standards.md', 'run-a-round.md']) {
    assert.match(ref(f), /不(为它)?开 issue/, f);
    assert.match(ref(f), /付款、丢数据、越权/, f);
  }
});

test('opening an issue: a bug is reproduced first, one that will not reproduce is a known limitation, one the human asks for is opened', () => {
  const md = read('skills', 'engineering', 'issues', 'references', 'open-issue.md');
  assert.match(md, /\*\*bug 先复现\*\*[^\n]*idea-loop:verify/);
  assert.match(md, /复现不出的不开[^\n]*已知限制/);
  assert.match(md, /人要求开的照开/);
});

test('what is not a reproduction is defined in verify; the places that judge a repro, the playbook aside, point at its 「不算数的」 column', () => {
  const verify = read('skills', 'productivity', 'verify', 'SKILL.md');
  assert.match(verify, /故意造故障包括[^\n]*假件[^\n]*现成的这种测试也算/);
  assert.match(playbook, /造故障[^\n]*仓库里现成的这种测试也一样/);
  const pointing = {
    draft: session('references', 'draft-spec.md'),
    triagerStep4: read('agents', 'issue-triager.md').split('\n4. **复现**')[1]?.split('\n5. ')[0] ?? '',
    standards: read('skills', 'engineering', 'pr-review', 'references', 'review-standards.md'),
    openIssue: read('skills', 'engineering', 'issues', 'references', 'open-issue.md'),
    runARoundBehaviour: read('skills', 'engineering', 'pr-review', 'references', 'run-a-round.md').split('\n').find((l) => l.includes('**行为问题**')) ?? '',
  };
  for (const [name, md] of Object.entries(pointing)) {
    assert.match(md, /「不算数的」/, name);
    assert.doesNotMatch(md, /造故障|只读代码|返回空|假件/, name);
  }
});

test('the triager\'s bug routing lists the same six situations as the playbook\'s disposition table', () => {
  const cases = {
    reproduced: /复现到了/,
    wrongCheck: /评测的检查写错了/,
    loggedZero: /代码 bug，日志采得到[^|]*结果 0 次/,
    noLogs: /代码 bug，没有日志可查/,
    aiRerun: /AI 出错，用当时的输入重跑几乎不再错/,
    mustFix: /付款、丢数据、越权/,
  };
  const firstCells = (text) => text.split('\n').filter((l) => l.startsWith('|')).slice(2).map((l) => l.split('|')[1]);
  const triager = read('agents', 'issue-triager.md');
  const routed = triager.split('\n').find((l) => l.startsWith('**bug**（')) ?? '';
  const unreproduced = firstCells(triager.split('\n**bug 复现不出**')[1]?.split('\n**')[0] ?? '');
  const sides = {
    playbook: firstCells(section(playbook, '复现之后的处置')),
    triager: [...routed.split('。').filter((s) => Object.values(cases).some((re) => re.test(s))), ...unreproduced],
  };
  for (const [side, rows] of Object.entries(sides)) {
    assert.equal(rows.length, Object.keys(cases).length, `${side} lists ${Object.keys(cases).length} situations`);
    for (const [name, re] of Object.entries(cases)) assert.equal(rows.filter((r) => re.test(r)).length, 1, `${side}: ${name}`);
  }
});
