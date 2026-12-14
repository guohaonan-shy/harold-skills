import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

const prReviewSkill = read('skills', 'engineering', 'pr-review', 'SKILL.md');
const globalVerify = read('skills', 'engineering', 'pr-review', 'references', 'global-verify.md');
const verifier = read('agents', 'verifier.md');
const nightMode = read('skills', 'engineering', 'issue-session', 'references', 'night-mode.md');
const deliver = read('skills', 'engineering', 'pr-review', 'references', 'deliver.md');
const merge = read('skills', 'engineering', 'pr-review', 'references', 'merge.md');

test('global-verify.md points AI behaviour to verifier as single source of truth, routes missing-case gaps, and logs spend', () => {
  const aiRow = globalVerify.split('\n').find((l) => l.startsWith('| AI 行为'));
  assert.ok(aiRow, 'global-verify.md has an AI 行为 row');
  assert.match(aiRow, /工具行为/);
  assert.match(aiRow, /workflow 升级/);
  assert.match(aiRow, /idea-loop:verifier/);
  assert.doesNotMatch(aiRow, /eval-run|eval-replay|临场编/);
  assert.match(globalVerify, /没退化无证据/);
  assert.match(globalVerify, /耗时与实际花费（口径见 `idea-loop:verifier` 交回）/);
  assert.doesNotMatch(globalVerify, /模型调用次数|判官会话数|约多少钱/);
});

test('global-verify.md and pr-review SKILL.md block cross-model review on significant regression and stop for human even at night', () => {
  assert.match(globalVerify, /显著退步/);
  assert.match(globalVerify, /95% 区间整个在 0 以下/);
  assert.match(globalVerify, /p\s*<\s*0\.05/);
  assert.match(globalVerify, /不起跨模型评审/);
  assert.match(globalVerify, /接受权衡/);
  assert.match(globalVerify, /夜间模式[^\n]*一律停下/);
  assert.match(prReviewSkill, /显著退步/);
});

test('verifier.md requires bilateral frozen evals, forbids ad-hoc case creation, and reports regression data and spend', () => {
  assert.match(verifier, /证明修好/);
  assert.match(verifier, /证明没退化/);
  assert.match(verifier, /调 `ai-eval:eval-run` \/ `ai-eval:eval-replay`/);
  assert.match(verifier, /临场编/);
  assert.match(verifier, /没退化无证据/);
  assert.match(verifier, /显著退步/);
  assert.match(verifier, /95% 区间或 p 值/);
  assert.match(verifier, /模型调用次数/);
  assert.match(verifier, /判官会话数/);
  assert.match(verifier, /约多少钱/);
});

test('night-mode.md explicitly stops for human on significant regression instead of settling by recommendation', () => {
  assert.match(nightMode, /指标显著退步/);
  assert.match(nightMode, /不按推荐自判/);
  assert.match(nightMode, /只在这五类事上停/);
});

test('deliver.md includes eval exit conclusion, actual spend, and post-merge eval-baseline checkbox', () => {
  assert.match(deliver, /评测准出/);
  assert.match(deliver, /实际花费/);
  assert.doesNotMatch(deliver, /模型调用次数|判官会话数|约多少钱/);
  assert.match(deliver, /ai-eval:eval-baseline/);
  assert.match(deliver, /升基线/);
});

test('merge.md reminds the human to run ai-eval:eval-baseline after full rollout when live AI config changed', () => {
  assert.match(merge, /ai-eval:eval-baseline/);
  assert.match(merge, /升基线/);
});
