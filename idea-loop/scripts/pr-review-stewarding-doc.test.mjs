/**
 * Doc contract for PR pre-merge stewarding in pr-review:
 * default mount on delivery, externalized routing/triage rules without hardcoded bot names,
 * and watch cancellation on merge cleanup.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = join(dirname(fileURLToPath(import.meta.url)), '..', 'skills', 'engineering', 'pr-review');
const read = (...p) => readFileSync(join(dir, ...p), 'utf8');

test('pr-review SKILL.md links to references/stewarding.md for stewarding wake-ups', () => {
  const skill = read('SKILL.md');
  assert.match(skill, /references\/stewarding\.md/);
});

test('stewarding.md covers four-way bot routing, prompt-injection guard, session fallback, triage, review tier, 2-round cap and no auto-merge', () => {
  const file = join(dir, 'references', 'stewarding.md');
  assert.ok(existsSync(file), 'references/stewarding.md is missing');
  const doc = readFileSync(file, 'utf8');
  assert.match(doc, /dyna pr steward init/);
  assert.match(doc, /dyna pr steward status/);
  assert.match(doc, /dyna pr steward set-watch/);
  assert.match(doc, /dyna pr steward record-round/);
  assert.match(doc, /dyna pr steward stop/);
  assert.match(doc, /dyna env get orca\.watch-pr\.bot/);
  assert.match(doc, /pr_merged/);
  assert.match(doc, /pr_closed/);
  assert.match(doc, /24h/);
  assert.match(doc, /仅作数据/);
  assert.match(doc, /不自动合并/);
  assert.match(doc, /给别的会话发消息/);
  assert.match(doc, /开一个 issue 会话/);
  assert.match(doc, /等 CI/);
  assert.match(doc, /跳过完整跨模型评审/);
  assert.match(doc, /轻档复核/);
  assert.match(doc, /escalated/);
  assert.match(doc, /dyna runtime show "盯 PR"/);
  assert.doesNotMatch(doc, /dyna runtime show 盯 PR/);
  const promptStart = doc.indexOf('```text');
  const promptEnd = doc.indexOf('```', promptStart + 7);
  assert.ok(promptStart !== -1 && promptEnd > promptStart, 'missing Bot routing prompt template');
  const prompt = doc.slice(promptStart, promptEnd);
  assert.match(prompt, /cd <PR worktree>/);
  const cdPos = prompt.indexOf('cd <PR worktree>');
  const stewardPos = prompt.indexOf('dyna pr steward set-watch');
  assert.ok(cdPos !== -1 && cdPos < stewardPos, 'Bot prompt must cd to <PR worktree> before running dyna pr steward');
  assert.match(prompt, /开一个 issue 会话[\s\S]*<原会话工作区>/, 'Bot prompt must keep <原会话工作区> for reopening closed session');
  assert.match(prompt, /3\.[^\n]*github\.ci_finished[^\n]*全绿[^\n]*无冲突[^\n]*无新评论[^\n]*不计入修复轮次/);
  // S3: multi-repo <PR worktree> separated from <原会话工作区> across mount, wake-up and cleanup.
  const mountSection = doc.slice(doc.indexOf('## 挂载（交审核报告前）'), doc.indexOf('## Bot 路由触发 prompt'));
  const wakeSection = doc.slice(doc.indexOf('## 原会话唤醒处置'), doc.indexOf('## 取消与清理（合并时）'));
  const cleanupSection = doc.slice(doc.indexOf('## 取消与清理（合并时）'));
  assert.match(mountSection, /cd <PR worktree>/, 'mount section must cd to <PR worktree>');
  assert.match(mountSection, /--workspace <原会话工作区>/, 'mount init must record <原会话工作区>');
  assert.match(wakeSection, /cd <PR worktree>/, 'wake-up section must cd to <PR worktree>');
  assert.match(cleanupSection, /cd <PR worktree>/, 'cleanup section must cd to <PR worktree>');
  // S4: cancel existing non-empty automationId before re-mounting on re-delivery.
  assert.match(mountSection, /init[\s\S]*automationId[\s\S]*取消监听[\s\S]*挂载监听[\s\S]*set-watch/, 're-delivery must cancel previous non-empty automationId before mounting new watch');
  assert.doesNotMatch(doc, /Harold 2nd Brain/);
  assert.doesNotMatch(doc, /orca automations/);
});

test('pr-review docs always quote multi-word capability name 盯 PR in dyna runtime show', () => {
  const files = [join(dir, 'SKILL.md'), ...readdirSync(join(dir, 'references')).filter((f) => f.endsWith('.md')).map((f) => join(dir, 'references', f))];
  for (const f of files) {
    const text = readFileSync(f, 'utf8');
    assert.doesNotMatch(text, /dyna runtime show 盯 PR/, `unquoted 盯 PR in ${f}`);
  }
  const stewardDoc = read('references', 'stewarding.md');
  const quotedMatches = stewardDoc.match(/dyna runtime show "盯 PR"/g) ?? [];
  assert.equal(quotedMatches.length, 2, 'expected both mount and cleanup lookups in stewarding.md to quote "盯 PR"');
});

test('deliver.md delegates PR stewarding mount to stewarding.md without duplicating command steps', () => {
  const deliver = read('references', 'deliver.md');
  assert.match(deliver, /stewarding\.md/);
  assert.match(deliver, /挂载（交审核报告前）/);
  assert.match(deliver, /prs\.md/);
  assert.doesNotMatch(deliver, /dyna pr steward init/);
  assert.doesNotMatch(deliver, /dyna pr steward set-watch/);
  assert.doesNotMatch(deliver, /dyna env get orca\.watch-pr\.bot/);
});

test('merge.md delegates PR watch cancellation to stewarding.md without duplicating command steps', () => {
  const merge = read('references', 'merge.md');
  const cleanup = merge.slice(merge.indexOf('## 合并后的清理'));
  assert.ok(cleanup.length > 0, 'missing 合并后的清理 section');
  assert.match(cleanup, /stewarding\.md/);
  assert.match(cleanup, /取消与清理（合并时）/);
  assert.match(cleanup, /prs\.md/);
  assert.doesNotMatch(cleanup, /dyna pr steward stop/);
  assert.doesNotMatch(cleanup, /previousAutomationId/);
  assert.doesNotMatch(cleanup, /「取消监听」/);
});
