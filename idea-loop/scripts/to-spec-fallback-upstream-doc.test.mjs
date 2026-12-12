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

test('the 实现决策 basis sentence sends an unproven claim to verify and says to check the upstream for a fallback, and points at references/decisions.md', () => {
  const decisions = skill.split('## 实现决策')[1].split('\n## ')[0];
  const line = decisions.split('\n').find((l) => l.includes('其余的自己定'));
  assert.ok(line, '找不到「其余的自己定」那一句');
  assert.match(line, /没证实的说法.*`idea-loop:verify`.*结论和证据/);
  assert.match(line, /兜底、降级、重试、空值保护.*查上游文档.*本机没见过它发生不算保证.*上游任一份文档写明不会发生就是保证，不写.*「上游没写，按不保证处理」/);
  assert.match(decisions, /\[`references\/decisions\.md`\]\(references\/decisions\.md\)/);
});

test('decisions.md: a fallback the upstream says happens is written with the quote; the guaranteed-not and upstream-silent verdicts point at the SKILL.md sentence', () => {
  assert.match(fallback, /`idea-loop:verify` 场景表的「外部服务保证什么」那一行/);
  assert.match(fallback, /\| 成立[^|]*\| 写这个兜底，引原文和出处 \|/);
  assert.match(fallback, /\| 不成立[^|]*判断不了[^|]*\| 照正文「实现决策」那句写 \|/);
  for (const said of [/上游没写，按不保证处理/, /本机没见过/, /不写/, /这种情况真?会发生/, /空值保护/, /写在那条决定里/]) {
    assert.doesNotMatch(fallback, said, 'what the SKILL.md 实现决策 sentence already says lives only there');
  }
});

test('the plugin README to-spec row says the fallback checks the upstream guarantee first', () => {
  const row = readFileSync(join(plugin, 'README.md'), 'utf8').split('\n').find((l) => l.startsWith('| `/idea-loop:to-spec`'));
  assert.ok(row, 'README 里没有 to-spec 那一行');
  assert.match(row, /fallback[^|]*upstream's guarantee first/);
  assert.match(row, /上游没写，按不保证处理/);
});
