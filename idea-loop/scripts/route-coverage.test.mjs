/**
 * Every skill the model can load on its own has a route case (idea-loop/evals/route/cases/), and every case is well formed.
 *
 * Costs nothing: it reads the skills' frontmatter and the case files, starts no session. A new skill without a case turns this red and says
 * which one, so a skill cannot be added without saying what sentence must load it (spec skill-eval-health-loop, #611). The cases' own
 * runs (which are paid) are `route.mjs --changed <base>` in REVIEW.md.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { modelInvocableSkills, readRouteCases, routeProblems, uncoveredSkills } from '../evals/route/route.mjs';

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
