/**
 * Tripwire — pr-review global verification covers affected user journeys from design-archive and
 * local tracking/telemetry verification without bloating pr-review/SKILL.md past 4500 chars.
 * Env overrides allow verifying that checks fail on pre-change text.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const readRef = (envName, ...parts) => readFileSync(process.env[envName] || join(root, ...parts), 'utf8');

const verifier = readRef('VERIFIER_DOC', 'agents', 'verifier.md');
const globalVerify = readRef('GLOBAL_VERIFY_DOC', 'skills', 'engineering', 'pr-review', 'references', 'global-verify.md');
const prReviewSkill = readRef('PR_REVIEW_SKILL', 'skills', 'engineering', 'pr-review', 'SKILL.md');
const deliver = readRef('DELIVER_DOC', 'skills', 'engineering', 'pr-review', 'references', 'deliver.md');
const reviewLoop = readRef('REVIEW_LOOP_DOC', 'skills', 'engineering', 'pr-review', 'references', 'review-loop.md');

test('verifier.md accepts optional spec-slug, reads design-archive and OBSERVABILITY.md on demand, and keeps review isolation', () => {
  assert.match(verifier, /spec-slug/);
  assert.match(verifier, /docs\/design\/prod\//);
  assert.match(verifier, /OBSERVABILITY\.md/);
  assert.match(verifier, /不读 review loop/);
});

test('verifier.md defines full affected-journey regression with isolated states, 8-minute cap, base comparison on failure, and skip reasons', () => {
  assert.match(verifier, /dyna design archive query/);
  assert.match(verifier, /affected/);
  assert.match(verifier, /--delta/);
  assert.match(verifier, /不抽样|全量/);
  assert.match(verifier, /不设条数上限/);
  assert.match(verifier, /孤立/);
  assert.match(verifier, /8 分钟/);
  assert.match(verifier, /基准分支/);
  assert.match(verifier, /跳过并注明原因/);
});

test('verifier.md defines local tracking/telemetry verification with on-demand trigger, no prod key, fail verdicts, and missing-entry handling', () => {
  assert.match(verifier, /埋点与遥测/);
  assert.match(verifier, /严禁使用生产 key/);
  assert.match(verifier, /漏报/);
  assert.match(verifier, /事件名不符/);
  assert.match(verifier, /必带属性缺失/);
  assert.match(verifier, /缺本地观察入口/);
  assert.match(verifier, /判断不了/);
});

test('verifier.md verdict table carries 来源 column and metadata records skip reasons', () => {
  const header = verifier.split('\n').find((l) => l.startsWith('| 来源 |') || l.includes('| 来源 |'));
  assert.ok(header, 'verifier.md verdict table must have a 来源 column');
  assert.match(verifier, /受影响路径/);
  assert.match(verifier, /埋点与遥测/);
  assert.match(verifier, /跳过/);
});

test('global-verify.md covers inputs, 8-minute cap, no prod key, hand-back checks, review blocking, and small-fix re-verification', () => {
  assert.match(globalVerify, /spec-slug/);
  assert.match(globalVerify, /受影响路径/);
  assert.match(globalVerify, /埋点与遥测/);
  assert.match(globalVerify, /8 分钟/);
  assert.match(globalVerify, /不占两轴评审/);
  assert.match(globalVerify, /严禁使用生产 key/);
  assert.match(globalVerify, /原始记录|捕获/);
  assert.match(globalVerify, /不起跨模型评审/);
  assert.match(globalVerify, /回工单/);
  const smallFixRow = globalVerify.split('\n').find((l) => l.startsWith('| 小修'));
  assert.ok(smallFixRow, 'global-verify.md has a 小修 row');
  assert.match(smallFixRow, /受影响路径/);
  assert.match(smallFixRow, /埋点/);
});

test('pr-review SKILL.md global-verify pointer names affected paths and tracking within 4500 chars', () => {
  const body = prReviewSkill.replace(/^---\n[\s\S]*?\n---\n/, '');
  assert.ok([...body].length <= 4500, `pr-review SKILL.md body exceeds 4500 chars: ${[...body].length}`);
  const gvSection = body.split('\n## 全局验证\n')[1]?.split('\n## ')[0] ?? '';
  assert.match(gvSection, /受影响路径/);
  assert.match(gvSection, /埋点/);
});

test('deliver.md summarizes affected paths and tracking verification; review-loop.md verify table carries 来源 column', () => {
  assert.match(deliver, /受影响路径/);
  assert.match(deliver, /埋点/);
  const loopVerifyHeader = reviewLoop.split('\n').find((l) => l.includes('verify 场景表行'));
  assert.ok(loopVerifyHeader, 'review-loop.md has verify table header');
  assert.match(loopVerifyHeader, /来源/);
});
