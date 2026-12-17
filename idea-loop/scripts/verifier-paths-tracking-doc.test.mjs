import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const readRef = (envName, ...parts) => readFileSync(process.env[envName] || join(root, ...parts), 'utf8');

const verifier = readRef('VERIFIER_DOC', 'agents', 'verifier.md');
const verifierPathsTracking = readRef(
  'VERIFIER_PATHS_TRACKING_DOC',
  'skills',
  'engineering',
  'pr-review',
  'references',
  'verifier-paths-tracking.md'
);
const globalVerify = readRef('GLOBAL_VERIFY_DOC', 'skills', 'engineering', 'pr-review', 'references', 'global-verify.md');
const prReviewSkill = readRef('PR_REVIEW_SKILL', 'skills', 'engineering', 'pr-review', 'SKILL.md');
const deliver = readRef('DELIVER_DOC', 'skills', 'engineering', 'pr-review', 'references', 'deliver.md');
const reviewLoop = readRef('REVIEW_LOOP_DOC', 'skills', 'engineering', 'pr-review', 'references', 'review-loop.md');

test('verifier.md accepts optional spec-slug, keeps review isolation, and delegates on-demand branches via pointer', () => {
  assert.match(verifier, /spec-slug/);
  assert.match(verifier, /docs\/design\/prod\//);
  assert.match(verifier, /OBSERVABILITY\.md/);
  assert.match(verifier, /不读 review loop/);
  assert.match(verifier, /skills\/engineering\/pr-review\/references\/verifier-paths-tracking\.md/);
  assert.doesNotMatch(verifier, /dyna design archive query/);
  assert.doesNotMatch(verifier, /不设条数上限/);
});

test('verifier-paths-tracking.md defines full affected-journey regression with --delta on affected, journey, and state queries', () => {
  assert.match(verifierPathsTracking, /dyna design archive query <项目目录> affected <基准分支> --code-root <当前 worktree>[\s\S]*?--delta <spec-slug>/);
  assert.match(verifierPathsTracking, /dyna design archive query <项目目录> journey <id>[^\n]*--delta <spec-slug>/);
  assert.match(verifierPathsTracking, /dyna design archive query <项目目录> state <id>[^\n]*--delta <spec-slug>/);
  assert.match(verifierPathsTracking, /不抽样|全量/);
  assert.match(verifierPathsTracking, /不设条数上限/);
  assert.match(verifierPathsTracking, /孤立/);
  assert.match(verifierPathsTracking, /8 分钟/);
  assert.match(verifierPathsTracking, /基准分支/);
  assert.match(verifierPathsTracking, /跳过并注明原因/);
});

test('verifier-paths-tracking.md delegates tracking capture rules to idea-loop:verify without duplicating channel/key details', () => {
  assert.match(verifierPathsTracking, /埋点与遥测/);
  assert.match(verifierPathsTracking, /调 `idea-loop:verify` 场景表「埋点与遥测上报」行/);
  assert.doesNotMatch(verifierPathsTracking, /严禁使用生产 key/);
  assert.doesNotMatch(verifierPathsTracking, /本机临时 HTTP 接收端/);
  assert.match(verifierPathsTracking, /漏报/);
  assert.match(verifierPathsTracking, /事件名不符/);
  assert.match(verifierPathsTracking, /必带属性缺失/);
  assert.match(verifierPathsTracking, /缺本地观察入口/);
  assert.match(verifierPathsTracking, /判断不了/);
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
  const affectedRow = globalVerify.split('\n').find((l) => l.startsWith('| 受影响既有用户路径'));
  assert.ok(affectedRow, 'global-verify.md has an affected-journeys row');
  assert.match(affectedRow, /\[verifier-paths-tracking\.md\]\(verifier-paths-tracking\.md\)/);
  assert.doesNotMatch(affectedRow, /不设条数上限|孤立状态|对照基准分支/);
  const trackingRow = globalVerify.split('\n').find((l) => l.startsWith('| 埋点与遥测'));
  assert.ok(trackingRow, 'global-verify.md has a tracking row');
  assert.match(trackingRow, /\[verifier-paths-tracking\.md\]\(verifier-paths-tracking\.md\)/);
  assert.match(trackingRow, /严禁使用生产 key/);
  assert.doesNotMatch(trackingRow, /优先与对应用户路径同趟执行/);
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
