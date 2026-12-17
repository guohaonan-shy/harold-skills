/**
 * Doc test — spec drafting checks an unproven claim with verify before writing a decision on it, and a fallback in the plan
 * is written or dropped by what the upstream guarantees. This catches a sentence being dropped; whether a drafted spec
 * then quotes the upstream is what the replay case `spec-fallback-checks-upstream` asks.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const plugin = join(dirname(fileURLToPath(import.meta.url)), '..');
const root = join(plugin, 'skills', 'engineering', 'to-spec');
const skill = readFileSync(join(root, 'SKILL.md'), 'utf8');
const fallback = readFileSync(join(root, 'references', 'decisions.md'), 'utf8');

test('the 实现决策 section sends an unproven claim to verify and points fallback / retry / null-guard rules at references/decisions.md', () => {
  const decisions = skill.split('## 实现决策')[1].split('\n## ')[0];
  const line = decisions.split('\n').find((l) => l.includes('其余自己定'));
  assert.ok(line, '找不到「其余自己定」那一句');
  assert.match(line, /没证实的说法.*`idea-loop:verify`.*结论和证据/);
  assert.match(decisions, /兜底、降级、重试、空值保护.*\[`references\/decisions\.md`\]\(references\/decisions\.md\)/);
});

test('decisions.md is the single source of truth for upstream fallback verdicts', () => {
  assert.match(fallback, /兜底、降级、重试、空值保护先查上游文档（本机没见过它发生不算保证）/);
  assert.match(fallback, /`idea-loop:verify` 场景表的「外部服务保证什么」那一行/);
  assert.match(fallback, /\| 成立[^|]*\| 写这个兜底，引原文和出处 \|/);
  assert.match(fallback, /\| 不成立（上游任一份文档写明不会发生就是保证） \| 不写，不拿「分支便宜」「这一层没单独写」留着 \|/);
  assert.match(fallback, /\| 判断不了（上游没写） \| 照写并标「上游没写，按不保证处理」 \|/);
});

test('the plugin README to-spec row says the fallback checks the upstream guarantee first', () => {
  const row = readFileSync(join(plugin, 'README.md'), 'utf8').split('\n').find((l) => l.startsWith('| `/idea-loop:to-spec`'));
  assert.ok(row, 'README 里没有 to-spec 那一行');
  assert.match(row, /fallback[^|]*upstream's guarantee first/);
  assert.match(row, /上游没写，按不保证处理/);
});
