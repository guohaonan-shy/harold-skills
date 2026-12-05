/**
 * Tripwire — beyond the two lines that need the human, the agent first tries to get the thing done itself, and when it does
 * hand a task over, it hands over the step the human can follow (spec self-try-before-handoff, issue #581, ticket 01).
 *
 * Before (0.2.0-beta.13): home's 「思考与决策」 had 「只由我做」, 「停下问我」 and 「其余你自己定」 (who decides), none of them said
 * whether a thing outside the two lines is done by the agent first; 「沟通」's 「要对方什么」 stopped at 「对卡点问题的判断、权限或资源」.
 *
 * Whether a model really goes and tries is decided by the replay case `self-try-before-handoff`; this pins that the fixed text
 * has the item, names the two lines, sits between 「停下问我」 and 「其余你自己定」, says a 卡点 is one that was tried (method + step it
 * stuck on) and that tasks listed as options for the human count as handed over too, that 「要对方什么」 asks for a step to follow,
 * and that 「证据」's 「查不到」 is a verdict after trying other ways (not the first search coming back empty) and says what was tried.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const rules = readFileSync(join(root, 'skills', 'engineering', 'setup', 'references', 'home-rules.md'), 'utf8');

/** One section of the fixed text, from its `## ` heading up to the next one. */
function section(name) {
  const start = rules.indexOf(`## ${name}\n`);
  assert.ok(start >= 0, `固定文案里找不到「${name}」一节`);
  const rest = rules.slice(start + 1);
  const end = rest.search(/\n## /);
  return end < 0 ? rest : rest.slice(0, end);
}

/** A top-level bullet with its indented sub-bullets (up to the next top-level bullet or blank line). */
function bullet(text, head) {
  const start = text.indexOf(head);
  assert.ok(start >= 0, `找不到：${head}`);
  const rest = text.slice(start);
  const end = rest.search(/\n(?:\n|- )/);
  return end < 0 ? rest : rest.slice(0, end);
}

test('「思考与决策」has 「底线之外先自己试」: names both lines, sits after 「停下问我」 and before 「其余你自己定」', () => {
  const think = section('思考与决策');
  const stop = think.indexOf('- **停下问我**');
  const self = think.indexOf('- **底线之外先自己试**');
  const decide = think.indexOf('- **其余你自己定**');
  assert.ok(self >= 0, '「思考与决策」里没有「底线之外先自己试」一条');
  assert.ok(stop >= 0 && decide >= 0);
  assert.ok(stop < self && self < decide, '要排在「停下问我」之后、「其余你自己定」之前');
  const b = bullet(think, '- **底线之外先自己试**');
  assert.match(b, /「只由我做」/);
  assert.match(b, /「停下问我」/);
  assert.match(b, /卡点/, '试到卡点才来问');
  assert.match(b, /卡点是试出来的/, '卡点要是试出来的');
  assert.match(b, /用了什么方法/);
  assert.match(b, /卡在哪一步/);
  assert.match(b, /「进不去」「做不到」要有这一步的结果撑着/, '没试过的进不去、做不到不算卡点');
  assert.match(b, /选项里要我去做的事，也算交给我，同样先自己试/, '摆给人的选项里让人去做的事也算交给人');
  assert.match(b, /登录态的浏览器/, '例子里有带人登录态的浏览器');
});

test('「沟通」「要对方什么」asks for a step the human can follow when the human is to act', () => {
  const b = bullet(section('沟通'), '- **要对方什么**');
  assert.match(b, /要对方动手的，给能照着做的那一步/);
  assert.match(b, /入口叫什么、在哪/);
});

test('「证据」: 查不到 comes after switching methods, and says what was tried', () => {
  const b = bullet(section('证据'), '- 关于现状的话带出处和数字');
  assert.doesNotMatch(b, /查不到就说查不到/, '旧句把网页上查不到当终点，要删');
  assert.match(b, /查不到时先换办法再查/, '查不到先换办法再查');
  assert.match(b, /亲自去操作一遍、量一遍/, '换办法的例子：亲自操作、量');
  assert.match(b, /都试过还查不到，才说查不到，并写清试过哪些/, '都试过才说查不到，写清试过哪些');
});
