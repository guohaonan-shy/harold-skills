/**
 * Tripwire — a name the human has not seen gets one line saying what it is and where, the first time it shows up in a
 * message to the human.
 *
 * Whether a model really does it is decided by the replay case `term-source-external-project`; this pins that the rule
 * lives in the fixed text's 「沟通」 (read every turn) with its hard test: only the glossary and words the human said in this
 * conversation count as known, words read in tool output / code / web / research do not; that `evidence` no longer
 * repeats it; and that `grill` checks each round's questions and options for such names before sending.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');
const rules = read('skills', 'engineering', 'setup', 'references', 'home-rules.md');

function section(name) {
  const start = rules.indexOf(`## ${name}\n`);
  assert.ok(start >= 0, `固定文案里找不到「${name}」一节`);
  const rest = rules.slice(start + 1);
  const end = rest.search(/\n## /);
  return end < 0 ? rest : rest.slice(0, end);
}

test('「沟通」 has the unfamiliar-name rule with its three-part test', () => {
  const talk = section('沟通');
  const start = talk.indexOf('- **叫法用我已经认识的**');
  assert.ok(start >= 0, '「沟通」里没有「叫法用我已经认识的」一条');
  const rest = talk.slice(start);
  const end = rest.search(/\n(?:\n|- )/);
  const b = end < 0 ? rest : rest.slice(0, end);
  assert.match(b, /GLOSSARY\.md/, '要素一：术语表');
  assert.match(b, /本场对话里亲口说过/, '要素二：人在本场对话亲口说过');
  assert.match(b, /工具输出、代码、网页或调研里读到的/, '要素三：工具、代码、调研里读到的');
  assert.match(b, /都算我没见过/, '读到的不算人见过');
  assert.match(b, /第一次出现处紧跟一句/, '首次出现处紧跟一句');
  assert.match(b, /外部项目或服务给链接，拿不到链接就写从哪读到的/, '外部项目或服务给链接或出处');
  assert.match(b, /名气多大/, '有名的也算没见过');
  assert.match(b, /路径/, '内部文件或机制给路径');
  assert.match(b, /发出前把消息里的叫法逐个核一遍/, '发出前逐个核');
  assert.match(b, /括号里、列举里顺带带出的也算/, '顺带列举的名字也算');
});

test('evidence no longer repeats the unfamiliar-name rule (the fixed text owns it)', () => {
  const body = read('skills', 'productivity', 'evidence', 'SKILL.md');
  assert.doesNotMatch(body, /叫法用读的人已经认识的/);
  assert.doesNotMatch(body, /第一次出现时说清它是什么、在哪/);
});

test('grill checks each round for unfamiliar names via the fixed text without repeating the three-part test', () => {
  const body = read('skills', 'productivity', 'grill-with-everything', 'SKILL.md');
  const round = body.slice(0, body.indexOf('\n## '));
  assert.match(round, /发出前/, '出题处有发出前核对');
  assert.match(round, /题干和选项里/);
  assert.match(round, /固定文案「沟通」/);
  assert.match(round, /调研带回的/);
  assert.doesNotMatch(round, /GLOSSARY\.md/);
  assert.doesNotMatch(round, /本场对话/);
  assert.doesNotMatch(round, /工具输出/);
});
