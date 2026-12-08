/**
 * Every skill the model can load on its own has a route case (idea-loop/evals/route/cases/), and every case is well formed.
 *
 * Costs nothing: it reads the skills' frontmatter and the case files, starts no session. A new skill without a case turns this red and says
 * which one, so a skill cannot be added without saying what sentence must load it. The cases' own
 * runs (which are paid) are `route.mjs --changed <base>` in REVIEW.md.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { calledSkills, forbiddenButCalled, modelInvocableSkills, readRouteCases, routeProblems, skillTextReader, uncoveredSkills } from '../evals/route/route.mjs';

const PLUGIN = join(dirname(fileURLToPath(import.meta.url)), '..');
const entries = readRouteCases(join(PLUGIN, 'evals', 'route'));
const cases = entries.map((e) => e.c).filter(Boolean);

test('every skill the model can load on its own is expected by at least one route case', () => {
  const missing = uncoveredSkills(modelInvocableSkills(PLUGIN), cases);
  assert.deepEqual(missing, [], `这些 skill 没有路由用例（在 idea-loop/evals/route/cases/ 下加一个，expect_skills 写它）：\n${missing.join('\n')}`);
});

test('the list of model-invocable skills leaves out the ones only a person can call', () => {
  const skills = modelInvocableSkills(PLUGIN);
  assert.ok(skills.includes('idea-loop:grill'), 'grill can be loaded by the model');
  for (const only of ['idea-loop:setup', 'idea-loop:agent-builder']) assert.ok(!skills.includes(only), `${only} sets disable-model-invocation`);
});

test('removing the only case of a skill makes the check name that skill', () => {
  const skills = ['idea-loop:a', 'idea-loop:b'];
  const two = [{ expect_skills: ['idea-loop:a'] }, { expect_skills: ['idea-loop:b', 'idea-loop:a'] }];
  assert.deepEqual(uncoveredSkills(skills, two), []);
  assert.deepEqual(uncoveredSkills(skills, [two[0]]), ['idea-loop:b']);
  assert.deepEqual(uncoveredSkills(skills, [two[0], null]), ['idea-loop:b'], 'a case that could not be read covers nothing');
  assert.deepEqual(uncoveredSkills(skills, []), skills);
});

test('a case does not forbid a skill that the expected skill\'s own SKILL.md tells to call', () => {
  const bad = forbiddenButCalled(cases, skillTextReader(PLUGIN));
  assert.deepEqual(bad, [], `这些用例的不该加载里有期望 skill 正文里要求调的 skill（照正文走的会话一定会加载它，用例永远过不了；把它从 forbid_skills 里拿掉）：\n${bad.map((b) => `${b.case}：${b.expect} 的 SKILL.md 要调 ${b.forbid}`).join('\n')}`);
});

test('forbiddenButCalled names the case, the expected skill and the forbidden skill it calls; calledSkills reads the ways a SKILL.md says to call one', () => {
  const text = { 'p:a': '开工先用 Skill 工具调 `p:b`。照 `p:c` 的写法。遇到红再调用 `p:d`，不是 `p:e`。表里「X」指调 `p:g` 的会话。', 'p:f': '没有要调的' };
  assert.deepEqual(calledSkills(text['p:a']), ['p:b', 'p:d']);
  const cs = [
    { name: 'one', expect_skills: ['p:a'], forbid_skills: ['p:b', 'p:c'] },
    { name: 'two', expect_skills: ['p:f'], forbid_skills: ['p:b'] },
    { name: 'three', expect_skills: ['p:a', 'p:f'], forbid_skills: ['p:d'] },
    { name: 'four', expect_skills: ['p:a'] },
    null,
  ];
  assert.deepEqual(forbiddenButCalled(cs, (s) => text[s] ?? null), [
    { case: 'one', expect: 'p:a', forbid: 'p:b' },
    { case: 'three', expect: 'p:a', forbid: 'p:d' },
  ]);
});

test('every route case has the right format, and the skills and references it names exist in the plugin', () => {
  assert.deepEqual(routeProblems(entries), []);
  const known = new Set(modelInvocableSkills(PLUGIN));
  const bad = [];
  for (const c of cases) {
    for (const s of [...c.expect_skills, ...(c.forbid_skills ?? [])]) if (s.startsWith('idea-loop:') && !known.has(s)) bad.push(`${c.name}: ${s} 不是这个插件里模型可调的 skill`);
    for (const r of c.expect_references ?? []) if (!existsSync(join(PLUGIN, r))) bad.push(`${c.name}: ${r} 在插件里不存在`);
  }
  assert.deepEqual(bad, []);
});
