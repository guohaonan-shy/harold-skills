/**
 * Tripwire — a ticket that stopped (`blocked` / `failed`) keeps its worktree and branch, and once the human has
 * decided a fresh implementer picks up that half-finished branch; a ticket that already landed is redone by a fresh one too.
 *
 * A fresh context leaves the last round's wrong assumptions behind; the half-finished branch keeps its work. These
 * checks pin the sentences that say so: the pending ledger records the worktree and branch (no agent id); 「卡住一张」
 * keeps them for the next implementer; 「重派」 starts a new one with the half-finished branch and the decision
 * pointer; landed tickets are redone by a fresh implementer; the implementer's definition points at 「接着做」, which
 * aligns first and squashes the half-finished branch in; the README says the same. Which send-backs still go to the
 * original implementer (mechanical ones only) is pinned in implement-fix-round-doc.test.mjs.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const implement = read('skills', 'engineering', 'implement', 'SKILL.md');
// 「人回复后」 lives in the reference behind implement's 「没活了就停下」 pointer
const stopRef = read('skills', 'engineering', 'implement', 'references', 'stop-and-resume.md');
const implementer = read('agents', 'implementer.md');
const stopDefer = read('skills', 'engineering', 'implement', 'references', 'stop-and-defer.md');
const readme = read('README.md');

/** From a marker line's start to the next `## ` heading (or the end). */
function from(doc, marker, label) {
  const start = doc.indexOf(marker);
  assert.ok(start >= 0, `${label} has no "${marker}"`);
  const rest = doc.slice(start);
  const end = rest.indexOf('\n## ');
  return end < 0 ? rest : rest.slice(0, end);
}

test('the pending ledger records the half-finished worktree and branch, not an agent id', () => {
  const line = implement.split('\n').find((l) => l.includes('pending.md') && l.startsWith('- **等决定**'));
  assert.ok(line, '账本缺「等决定」那一条');
  assert.match(line, /半成品的 worktree 和分支/, '「等决定」每条要记半成品的 worktree 和分支');
  assert.doesNotMatch(line, /agent id/, '「等决定」不再记原执行方的 agent id');
});

test('a stopped ticket keeps its worktree and branch for the next, freshly started implementer', () => {
  const stuck = from(implement, '## 卡住一张，别的接着做', 'implement/SKILL.md');
  assert.match(stuck, /\*\*worktree 和分支留着\*\*/, '「卡住一张」要把 worktree 和分支留着');
  assert.match(stuck, /新起的执行方接着用/, '留着是给新起的执行方接着用');
  assert.doesNotMatch(stuck, /agent id/, '「卡住一张」不再把 agent id 记进 pending');
});

test('重派 after a decision starts a new implementer with the half-finished branch and the decision pointer', () => {
  const after = from(stopRef, '**人回复后**', 'implement/references/stop-and-resume.md');
  assert.doesNotMatch(after, /叫回|叫不回/, '「重派」不再先叫回原执行方');
  assert.match(after, /一律[^。\n]*新起/, '「重派」一律新起');
  assert.match(after, /半成品分支/, '新起时带上半成品分支');
  assert.match(after, /人的决定已写进工单[^。\n]*提交/, '指针：决定已写进工单 <路径>，提交 <SHA>');
  assert.match(after, /集成分支此刻的最新提交|集成分支最新提交/, '起点取集成分支最新提交');
});

test('a landed ticket is still redone by a new implementer', () => {
  const after = from(stopRef, '**人回复后**', 'implement/references/stop-and-resume.md');
  assert.match(after, /已经落地的工单[^。\n]*新起/, '「重派」缺：已经落地的工单同样新起');
  assert.match(after, /人验反馈/, '要点名人验反馈属于落地后的返工');
});

test('the opening says every dispatch is a fresh context', () => {
  const opening = from(implement, '## 前提', 'implement/SKILL.md');
  assert.match(opening, /每次派出执行方都是新上下文/, '「前提」要写每次派出执行方都是新上下文');
  assert.doesNotMatch(opening, /叫回/, '「前提」不再提卡住后叫回原执行方');
});

test('the implementer\'s definition points at 「接着做」, which aligns first and squashes the half-finished branch in', () => {
  const start = implementer.indexOf('## 输入');
  const end = implementer.indexOf('\n## ', start + 1);
  const inputs = implementer.slice(start, end);
  const pointer = inputs.split('\n').find((l) => l.includes('stop-and-defer.md'));
  assert.ok(pointer, '「输入」缺指向 stop-and-defer.md 的那一条');
  assert.match(pointer, /「接着做」/, '指针要点名「接着做」');
  assert.match(pointer, /半成品分支/, '指针要写明什么时候去读：带着半成品分支');
  assert.match(pointer, /不是第一次做/, '指针要写明什么时候去读：这张工单不是第一次做');
  const again = from(stopDefer, '## 接着做', 'stop-and-defer.md');
  const half = again.split('\n').find((l) => l.includes('半成品分支') && l.includes('git merge --squash'));
  assert.ok(half, '「接着做」缺半成品分支那一条');
  assert.ok(half.indexOf('先对齐起点') < half.indexOf('git merge --squash'), '先对齐起点，再 squash 合进半成品');
  const line = again.split('\n').find((l) => l.includes('不是第一次做'));
  assert.ok(line, '「接着做」缺「这张工单不是第一次做」那一条');
  assert.match(line, /已勾的格重跑/, '已勾的格重跑当初的测试');
});

test('README describes the redispatch the same way', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:implement`'));
  assert.ok(row, 'README 缺 implement 那一行');
  assert.match(row, /every redispatch[^;|]*fresh implementer/, 'README 的 implement 行要说每次重派都新起');
  assert.match(row, /half-finished branch/, 'README 要说新起时带上半成品分支');
  assert.match(row, /landed ticket is redone/, 'README 要说已落地的工单返工也新起');
});
