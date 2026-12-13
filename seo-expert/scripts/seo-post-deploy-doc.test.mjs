/**
 * Pins the post-deploy live verification, local ledger recording, and consecutive rollback guard in seo-publish.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const read = (...p) => (existsSync(path(...p)) ? readFileSync(path(...p), 'utf8') : '');
const outcome = (text, name) => text.split(/\n(?=### 结局 )/).find((s) => s.includes(name)) ?? '';

const POST = read('skills', 'seo-publish', 'references', 'post-deploy.md');
const FORMAT = read('skills', 'seo-setup', 'references', 'seo-md.md');

test('post-deploy.md builds the merge commit and verifies live pages against it with --wait', () => {
  assert.ok(POST, 'post-deploy.md exists');
  assert.match(POST, /合并提交/);
  assert.match(POST, /dyna seo verify-live/);
  assert.match(POST, /--wait/);
  assert.match(POST, /每分钟/);
  assert.match(POST, /上线等待/);
  assert.match(POST, /title 与 description/);
  for (const item of ['可访问', 'noindex', 'X-Robots-Tag', 'sitemap\\.xml']) assert.match(POST, new RegExp(item), item);
});

test('outcome pass: writes local change ledger and adds keywords to rank tracker within weekly share', () => {
  const o = outcome(POST, '`pass`');
  assert.ok(o, 'pass outcome exists');
  assert.match(o, /dyna seo record add/);
  assert.match(o, /--status=pass/);
  assert.match(o, /changes\.jsonl/);
  assert.match(o, /排名追踪/);
  assert.match(o, /add_rank_tracking_keywords/);
  assert.match(o, /estimate_rank_tracker_cost/);
  assert.match(o, /dyna seo allocate/);
  assert.match(o, /week\.shares/);
  assert.match(o, /appendResearchLog/);
  assert.match(o, /份：排名追踪/);
});

test('outcome fail: checks consecutive rollback via local ledger, prepares verified rollback PR/branch for human merge confirmation, writes rollback record, stops for human on second failure', () => {
  const o = outcome(POST, '`fail`');
  assert.ok(o, 'fail outcome exists');
  assert.match(o, /dyna seo record rollback-check/);
  assert.match(o, /consecutiveRollback/);
  assert.match(o, /无论首次还是连续二次失败均须准备回滚/);
  assert.match(o, /不未经人确认直接合入主分支/);
  assert.match(o, /回滚 PR/);
  assert.match(o, /交给人确认合并与发布/);
  assert.doesNotMatch(o, /并合入主分支/);
  assert.match(o, /-m 1/);
  assert.match(o, /dyna seo record add[^\n]*--status=rollback/);
  assert.match(o, /停下报告人工/);
});

test('outcome not-live and non-zero exit: do not roll back and do not write ledger', () => {
  const notLive = outcome(POST, '`not-live`');
  assert.ok(notLive, 'not-live outcome exists');
  assert.match(notLive, /不回滚/);
  assert.match(notLive, /不写台账/);
  assert.match(notLive, /不开排名追踪/);
  const err = outcome(POST, '命令退出码非 0');
  assert.ok(err, 'error outcome exists');
  assert.match(err, /不回滚/);
});

test('SEO.md format: 上线等待 sits in 构建与检查, minutes, 30 when not written, read by dyna seo verify-live', () => {
  assert.match(FORMAT, /- 上线等待：\d+/);
  assert.match(FORMAT, /\| 构建与检查 \|[^\n]*上线等待[^\n]*默认 30[^\n]*dyna seo verify-live/);
});
