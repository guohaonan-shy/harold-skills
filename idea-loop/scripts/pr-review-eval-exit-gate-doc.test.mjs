/**
 * Tripwire — PR global verification, independent verifier, night mode, delivery and merge
 * enforce the eval exit gate for LLM behaviour and AI workflow changes.
 *
 * Covers:
 * - global-verify.md: AI behaviour runs both fix-proof and regression suites on base vs PR head,
 *   flags significant regression without starting cross-model review (stopping even at night),
 *   marks missing-case gaps as 「没退化无证据」 instead of inventing cases, and logs actual spend.
 * - verifier.md: bilateral runs of both frozen suites, no ad-hoc case invention, significant
 *   regression details and actual spend in hand-back.
 * - night-mode.md: explicit exception stopping for human on 「指标显著退步」.
 * - deliver.md & merge.md: eval exit conclusion and spend in evidence, post-merge baseline reminder
 *   when the project uses ai-eval and touched live AI config.
 */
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

test('global-verify.md extends AI behaviour to bilateral fix-proof and regression evals, missing-case handling, and spend logging', () => {
  const aiRow = globalVerify.split('\n').find((l) => l.startsWith('| AI 行为'));
  assert.ok(aiRow, 'global-verify.md has an AI 行为 row');
  assert.match(aiRow, /工具行为/);
  assert.match(aiRow, /workflow 升级/);
  assert.match(aiRow, /证明修好/);
  assert.match(aiRow, /证明没退化/);
  assert.match(aiRow, /eval-run/);
  assert.match(aiRow, /eval-replay/);
  assert.match(aiRow, /没退化无证据/);
  assert.match(globalVerify, /模型调用次数/);
  assert.match(globalVerify, /判官会话数/);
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
  assert.match(verifier, /eval-run/);
  assert.match(verifier, /eval-replay/);
  assert.match(verifier, /临场编/);
  assert.match(verifier, /没退化无证据/);
  assert.match(verifier, /显著退步/);
  assert.match(verifier, /95% 区间或 p 值/);
  assert.match(verifier, /模型调用次数/);
  assert.match(verifier, /判官会话数/);
});

test('night-mode.md explicitly stops for human on significant regression instead of settling by recommendation', () => {
  assert.match(nightMode, /指标显著退步/);
  assert.match(nightMode, /不按推荐自判/);
  assert.match(nightMode, /只在这五类事上停/);
});

test('deliver.md includes eval exit conclusion, actual spend, and post-merge eval-baseline checkbox', () => {
  assert.match(deliver, /评测准出/);
  assert.match(deliver, /实际花费/);
  assert.match(deliver, /ai-eval:eval-baseline/);
  assert.match(deliver, /升基线/);
});

test('merge.md reminds the human to run ai-eval:eval-baseline after full rollout when live AI config changed', () => {
  assert.match(merge, /ai-eval:eval-baseline/);
  assert.match(merge, /升基线/);
});
