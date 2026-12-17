/**
 * Tripwire — issue value gate (fail-closed 3-way split), problem-first framing for "open a new issue" options,
 * scope-question trigger during triage "how far to go" discussions, and continuous child-issue grilling in parent triage.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');
const ENG = ['skills', 'engineering'];

function section(text, heading) {
  const marker = `${heading}\n`;
  const start = text.indexOf(marker);
  assert.ok(start >= 0, `找不到小节：${heading}`);
  const level = heading.match(/^#+/)[0];
  const rest = text.slice(start + marker.length);
  const re = new RegExp(`\\n#{1,${level.length}} `);
  const end = rest.search(re);
  return end < 0 ? rest : rest.slice(0, end);
}

test('home-rules.md: 「要我定的事写成一道题」 requires value gate and problem-first framing for 「另开 issue」 options, and example aligns with 3-way split', () => {
  const rules = read(...ENG, 'setup', 'references', 'home-rules.md');
  const comm = section(rules, '## 沟通');
  const start = comm.indexOf('- **要我定的事写成一道题**');
  assert.ok(start >= 0);
  const rest = comm.slice(start);
  const end = rest.search(/\n(?:\n|- )/);
  const block = end < 0 ? rest : rest.slice(0, end);

  assert.match(block, /另开 issue[^\n]*价值门槛/);
  assert.match(block, /真实痛点/);
  assert.match(block, /说不出[^\n]*不列成选项/);

  const decidedLine = block.split('\n').find((l) => l.startsWith('  - **替我定掉、交给我的**'));
  assert.ok(decidedLine);
  assert.doesNotMatch(decidedLine, /规则是不影响本次改动的存量另开 issue/, '旧二分法示例应更新为三分法');
  assert.match(decidedLine, /已复现/);
  assert.match(decidedLine, /持续/);
});

test('open-issue.md: defines fail-closed value gate with three admission criteria and drop path for low-pain items', () => {
  const doc = read(...ENG, 'issues', 'references', 'open-issue.md');
  assert.match(doc, /先过价值门槛（默认不开）/);
  assert.match(doc, /已复现的真实 bug/);
  assert.match(doc, /丢数据|越权|阻塞主路径/);
  assert.match(doc, /持续付代价|真实摩擦/);
  assert.match(doc, /人亲口要求开/);
  assert.match(doc, /直接放弃不记/);
  assert.match(doc, /已知限制/);
});

test('review-standards.md: scope-question recommendation uses 3-way split via issues value gate, not old 2-way split', () => {
  const doc = read(...ENG, 'pr-review', 'references', 'review-standards.md');
  const basis = section(doc, '## 依据：只认四种');
  const scopeLine = basis.split('\n').find((l) => l.includes('范围题'));
  assert.ok(scopeLine, '找不到范围题一行');
  assert.doesNotMatch(scopeLine, /不挡就另开 issue/, '旧二分法「不挡就另开 issue」应移除');
  assert.match(scopeLine, /`idea-loop:issues`[^\n]*价值门槛/);
  assert.match(scopeLine, /直接放弃不记/);
});

test('issue-session/SKILL.md: 「边界」 gates discovered issues by value gate while keeping pointer to 「开一个 issue」', () => {
  const doc = read(...ENG, 'issue-session', 'SKILL.md');
  const boundary = section(doc, '## 边界');
  assert.match(boundary, /价值门槛/);
  assert.match(boundary, /`idea-loop:issues`[^\n]{0,12}「开一个 issue」/);
  assert.match(boundary, /直接放弃不记/);
});

test('draft-spec.md: 「先跟人谈清」 step 1 triggers scope-question when 「解决到哪一步」 pushes part of the solution to another issue', () => {
  const doc = read(...ENG, 'issue-session', 'references', 'draft-spec.md');
  const talk = section(doc, '## 先跟人谈清（triage 会话）');
  const step1 = talk.split('\n').find((l) => l.startsWith('1. '));
  assert.ok(step1, '找不到第 1 步');
  assert.match(step1, /解决到哪一步/);
  assert.match(step1, /推到另一个 issue/);
  assert.match(step1, /范围题/);
  assert.match(step1, /scope-question\.md/);
  assert.match(step1, /不拿改动大小当理由/);
  assert.match(step1, /价值门槛/);
  assert.match(step1, /真实痛点/);
});

test('landing-branches.md: non-blocking existing issues go through value gate instead of auto-opening', () => {
  const doc = read(...ENG, 'implement', 'references', 'landing-branches.md');
  const existing = section(doc, '## 不影响本次改动的存量问题');
  assert.doesNotMatch(existing, /不影响本次改动的存量问题自动开 issue/, '旧的自动开 issue 二分法应移除');
  assert.match(existing, /`idea-loop:issues`[^\n]*价值门槛/);
  assert.match(existing, /`idea-loop:issues`[^\n]{0,12}「开一个 issue」/);
  assert.match(existing, /直接放弃不记/);
});

test('group.md: parent triage defaults to grilling unresolved child issues immediately in dependency order', () => {
  const doc = read(...ENG, 'issues', 'references', 'group.md');
  const parent = section(doc, '### 父 issue 的 triage 会话');
  const step2 = parent.split('\n').find((l) => l.startsWith('2. '));
  const step4 = parent.split('\n').find((l) => l.startsWith('4. '));
  assert.ok(step2 && step4, '找不到第 2 步或第 4 步');
  assert.match(step2, /默认立刻在本会话按依赖顺序逐个继续 grill 尚未说清的子 issue/);
  assert.match(step2, /只有人明确暂缓/);
  assert.match(step2, /不主动提议/);
  assert.doesNotMatch(step4, /还要人讨论的留在 triage/, '第 4 步旧表述应收窄');
  assert.match(step4, /人明确暂缓/);
});
