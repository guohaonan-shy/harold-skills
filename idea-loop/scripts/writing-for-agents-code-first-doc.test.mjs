/**
 * Tripwire — writing-for-agents says, before anything else in 「剪枝」: what code can do or judge becomes a command
 * or a check, and only what needs judgement stays prose. retro and to-spec point at that rule instead of restating it.
 *
 * Spec code-over-prose, ticket 01 (issue #672). Before: the seven sections and the checklist only taught how to write
 * prose well; a step like 「没复现不写属实」 was left for the agent to remember although a command could check it.
 * Whether a session following the rule does hand the step to a check is what the replay case `writing-code-over-prose` asks.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const skills = join(dirname(fileURLToPath(import.meta.url)), '..', 'skills');
const read = (...p) => readFileSync(join(skills, ...p), 'utf8');
const body = read('productivity', 'writing-for-agents', 'SKILL.md').replace(/^---\n[\s\S]*?\n---\n/, '');

test('剪枝: the first rule splits code from prose, right before 「先归并」', () => {
  const bullets = body.split(/^## 剪枝\n/m)[1].split('\n').filter((l) => l.startsWith('- '));
  const [rule, next] = bullets;
  assert.match(rule, /先分/);
  assert.match(rule, /每一步、每条规则、每个完成条件[^；]*代码做得了、判得出[^；]*做成命令或检查/);
  assert.match(rule, /文字只留一行「跑哪个」/);
  assert.match(rule, /还没有的命令写明查什么/);
  assert.match(rule, /查原始产物在不在，不查自报的结论/);
  assert.match(rule, /要判断的才写文字/);
  assert.match(rule, /拆开/);
  assert.match(rule, /最小的检查/);
  assert.match(rule, /已有命令能扩先扩/);
  assert.match(rule, /产品[^。]*提示词同样/);
  assert.match(rule, /完成条件：每条文字都说得出代码为什么判不了/);
  assert.match(next, /先归并/);
});

test('步骤与完成条件: what a command can check in a completion condition goes to it, by the 「剪枝」 rule', () => {
  assert.match(body, /最强的完成条件[^。]*代码查得出的那半写成「跑哪个」（照「剪枝」）/);
});

test('the body stays within 4500 characters', () => {
  assert.ok([...body].length <= 4500, `正文 ${[...body].length} 字`);
});

test('什么时候拆: splitting by order points at 「步骤与完成条件」', () => {
  const line = body.split('\n').find((l) => l.startsWith('- **按顺序拆**'));
  assert.match(line ?? '', /照「步骤与完成条件」/);
});

test('retro and to-spec point at 「剪枝」 instead of saying how to split', () => {
  const step = read('productivity', 'retro', 'SKILL.md').split('\n').find((l) => l.startsWith('**第一步，能不能机械判定**'));
  assert.match(step ?? '', /调 `idea-loop:writing-for-agents`[^。；]*「剪枝」/);
  assert.doesNotMatch(step, /能由脚本、lint/);
  const check = read('engineering', 'to-spec', 'references', 'agent-docs.md').split('\n').find((l) => l.startsWith('- **检查**'));
  assert.match(check ?? '', /`writing-for-agents`[^。；]*「剪枝」/);
  assert.doesNotMatch(check, /能机械判定/);
});
