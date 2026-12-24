/**
 * Tripwire — a feature or improvement issue follows its own playbook before posing questions (spec feature-playbook,
 * issue #668), and options in home's fixed text require verified real examples or an explicit 「假设」 mark.
 *
 * This reads the text: it catches a missing section, done condition, pointer, or exact sentence in setup's fixed text.
 * Whether an agent follows the rules is what the replay and goal cases are for.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => (existsSync(join(root, ...p)) ? readFileSync(join(root, ...p), 'utf8') : '');
const session = (...p) => read('skills', 'engineering', 'issue-session', ...p);
const playbook = session('references', 'feature-playbook.md');
const section = (text, name) => text.split(`\n## ${name}\n`)[1]?.split('\n## ')[0] ?? '';
const body = (md) => md.replace(/^---\n[\s\S]*?\n---\n/, '');

test('feature playbook covers recognition rules, five steps with step-1 done condition, and todo/night scope', () => {
  assert.ok(playbook, 'issue-session/references/feature-playbook.md exists');
  for (const name of ['怎么认', '步骤', 'todo 与夜间模式']) assert.ok(section(playbook, name), `has 「${name}」`);

  const recog = section(playbook, '怎么认');
  assert.match(recog, /从零做一个功能，或改进现有功能、交互/);
  assert.match(recog, /bug-playbook\.md/);
  assert.match(recog, /父 issue 不走/);
  assert.match(recog, /不为了查而查/);
  assert.match(recog, /工具、skill[^\n]*「用户」[^\n]*「友商」/);

  const stepsBlock = section(playbook, '步骤');
  const stepsLead = stepsBlock.split(/\n(?=1\. \*\*)/)[0] ?? '';
  assert.match(stepsLead, /triage 会话和 triage 为「不用」项目里从 backlog 接手的评估会话走 1 到 5/);
  assert.match(stepsLead, /todo 与夜间模式/);
  assert.doesNotMatch(
    stepsLead,
    /自己起草|第 1 步|第 5 步/,
    'steps lead points to 「todo 与夜间模式」 instead of duplicating the todo/night step scope',
  );
  const stepBlocks = stepsBlock.split(/\n(?=\d\. \*\*)/).filter((b) => /^\d\. \*\*/.test(b.trim()));
  assert.equal(stepBlocks.length, 5);
  for (const b of stepBlocks) assert.match(b, /完成条件/, b.slice(0, 20));
  assert.match(stepsBlock, /人点名的产品[^\n]*直接竞品[^\n]*跨领域同类功能产品/);
  assert.match(stepsBlock, /核心结构[^\n]*微交互与视觉/);
  assert.match(stepsBlock, /两段式查法/);
  assert.match(stepsBlock, /『交互浏览器』[^\n]*『浏览器』/);
  assert.match(stepsBlock, /真实用户路径/);
  assert.match(stepsBlock, /不自行注册[^\n]*不付费[^\n]*不绕过验证码/);
  assert.match(stepsBlock, /未登录/);
  assert.match(stepsBlock, /完成条件[^\n]*人点名产品[^\n]*核心功能分叉[^\n]*真实产品设计依据[^\n]*照项目里的[^\n]*没找到或受限/);
  assert.match(stepsBlock, /待澄清问题与潜在坑/);
  assert.match(stepsBlock, /不硬凑外部出处/);
  assert.match(stepsBlock, /已有同样做法的不查/);
  assert.match(stepsBlock, /不启动外部调研与浏览器访问/);
  assert.match(stepsBlock, /覆盖 issue 原文[^\n]*核心功能分叉/);
  assert.match(stepsBlock, /不要在调研前[^\n]*砍掉[^\n]*跳过[^\n]*调研/);
  assert.match(stepsBlock, /发第一轮题前必须先实际调用『交互浏览器』或『浏览器』/);
  const hardGate2 = stepsBlock.split('\n').find((l) => l.trimStart().startsWith('- **硬门禁 2')) ?? '';
  assert.ok(hardGate2, 'has 「硬门禁 2」 clause');
  assert.match(hardGate2, /用『交互浏览器』实访时照它的「开页面」复用自用页签，看完按「关页面」关掉（需人接手登录的页面除外）/);
  assert.doesNotMatch(
    hardGate2,
    /按根域名|每站最多开\s*1\s*个/,
    'hard gate 2 points to interactive browser 「开页面」 instead of duplicating the per-root-domain tab limit',
  );
  assert.match(stepsBlock, /延迟加载/);
  assert.match(stepsBlock, /仅靠网页搜索[^\n]*不算完成第 1 步/);
  assert.match(stepsBlock, /实访记录[^\n]*<docs>\/raw\//);
  assert.match(stepsBlock, /第一轮回复[^\n]*显式单列[^\n]*待澄清问题与潜在坑/);
  assert.match(stepsBlock, /各家一样/);
  assert.match(stepsBlock, /没找到：<搜了什么>/);
  assert.match(stepsBlock, /idea-loop:grill-with-everything[^\n]*「原型」/);
  assert.match(stepsBlock, /对话内嵌可交互 HTML 原型/);
  assert.match(stepsBlock, /DESIGN\.md/);
  assert.match(stepsBlock, /「已按规则处理」的四类/);
  assert.match(stepsBlock, /raw/);

  const todoNight = section(playbook, 'todo 与夜间模式');
  assert.match(todoNight, /第 1 步和第 5 步/);
  assert.match(todoNight, /hand-back\.md/);
  assert.match(todoNight, /night-mode\.md/);
  assert.doesNotMatch(
    todoNight,
    /先查友商|已有同样做法|落进 raw|raw 链接|两段式|登录态|HTML 原型/,
    'todo/night section points to steps 1 & 5 without repeating their details',
  );
});

test('issue-session points at feature-playbook alongside bug-playbook on both triage and todo routes', () => {
  const md = body(session('SKILL.md'));
  const triage = section(md, 'triage 会话');
  const todo = section(md, 'todo 会话');
  assert.equal(triage.match(/references\/feature-playbook\.md/g)?.length, 1);
  assert.equal(todo.match(/references\/feature-playbook\.md/g)?.length, 1);
  assert.match(triage, /功能与改进/);
  assert.match(todo, /功能与改进/);
});

test('draft-spec 「先跟人谈清」 step 1 and night-mode point at feature-playbook', () => {
  const draft = session('references', 'draft-spec.md');
  const talk = section(draft, '先跟人谈清（triage 会话）');
  const step1 = talk.split('\n').find((l) => l.startsWith('1. ')) ?? '';
  assert.match(step1, /feature-playbook\.md/);
  assert.match(step1, /功能或改进/);
  assert.match(step1, /第 1 步/);
  assert.doesNotMatch(step1, /友商|已有同样做法/, 'draft-spec step 1 points to feature-playbook step 1 without repeating its details');

  const night = session('references', 'night-mode.md');
  const nightFeatureLine = night.split('\n').find((l) => l.includes('feature-playbook.md')) ?? '';
  assert.match(nightFeatureLine, /feature-playbook\.md[^\n]*第 1 步[^\n]*第 5 步/);
  assert.doesNotMatch(nightFeatureLine, /友商|已有同样做法|落进 raw|参考出处|raw 链接/, 'night-mode points to feature-playbook steps 1 & 5 without repeating their details');
});

test('setup home-rules.md has the exact standalone example verification rule', () => {
  const rules = read('skills', 'engineering', 'setup', 'references', 'home-rules.md');
  const comm = section(rules, '沟通');
  const expectedOption =
    '  - **选项**（至少两个）：差在我能感到的地方；每个配一个真实例子（走一遍会看到什么）、代价、能否撤回。';
  const expectedExample =
    '  - **例子**：整道题（「问题」和「选项」）里举的每个例子，都必须从打开原文核过的项目材料里取并写明哪一条（如具体 issue 号）；没有现成材料、只能假设时，必须显式写「假设：…」。不要编造未标「假设」的例子或只凭标题引用未核过的 issue（反例：「日志搜到 5 条」「修好『报告页错位』这类 bug」）。';
  assert.ok(comm.includes(expectedOption), 'setup home-rules.md 「沟通」 keeps concise 「选项」 line');
  assert.ok(comm.includes(expectedExample), 'setup home-rules.md 「沟通」 missing exact standalone 「例子」 rule');
});

test('grill-with-everything carries the prototype playbook (LOGIC + UI, inline in chat, DESIGN.md aligned, throwaway)', () => {
  const grill = read('skills', 'productivity', 'grill-with-everything', 'SKILL.md');
  const proto = read('skills', 'productivity', 'grill-with-everything', 'references', 'prototype.md');
  assert.match(grill, /references\/prototype\.md/);
  assert.match(proto, /LOGIC/);
  assert.match(proto, /UI/);
  assert.match(proto, /嵌在对话里/);
  assert.match(proto, /DESIGN\.md[^\n]*已有组件/);
  assert.match(proto, /用完即弃/);
});

test('README mentions feature-playbook and the verified/assumed option example rule', () => {
  const readme = read('README.md');
  assert.match(readme, /references\/feature-playbook\.md/);
  assert.match(readme, /human-named products/);
  assert.match(readme, /inline interactive HTML prototype/);
  assert.match(readme, /假设/);
});
