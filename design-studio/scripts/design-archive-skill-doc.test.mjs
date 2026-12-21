/**
 * Tripwire — everyone who points at one of its sections points at
 * one that exists. The checks are the command line's own (`dyna test skill-doc`), shared with other skills.
 *
 * Other skills and agents call the skill by name plus a section title (design-studio:design-archive 的「X」, written without backticks here so this note is not itself scanned),
 *    never by file path. Every title quoted that way must be a heading of the SKILL.md or of one of its
 *    `references/` files.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skillDir = join(pluginRoot, 'skills', 'design-archive');

// One call: exit 1 when a quoted section does not exist;
// --min-pointers makes a wrong skill name (a check of nothing) red too.
const check = () => runDyna(['test', 'skill-doc', skillDir, '--plugin', pluginRoot, '--min-pointers', '1']);


test('every section of design-archive that a skill or agent quotes exists as a heading of its SKILL.md or references/', () => {
  const r = check();
  assert.equal(r.status, 0, `these design-archive sections do not exist (renamed or moved?), or none are quoted:\n${r.stdout}${r.stderr}`);
});

test('the 按需读 table routes each ui-reviewer branch to a reference that exists, and the walkthrough and no-canvas branches are not in the agent definition', () => {
  const skill = readFileSync(join(skillDir, 'SKILL.md'), 'utf8');
  for (const f of ['review-walkthrough.md', 'review-no-canvas.md', 'review-archive.md', 'review-reconcile.md']) {
    assert.ok(skill.includes(`references/${f}`), `SKILL.md does not route to references/${f}`);
    assert.ok(existsSync(join(skillDir, 'references', f)), `references/${f} is missing`);
  }
  const walkthrough = readFileSync(join(skillDir, 'references', 'review-walkthrough.md'), 'utf8');
  assert.match(walkthrough, /每条发现怎么写/);
  assert.doesNotMatch(walkthrough, /"coverage"/, 'the shape of result.json is in the agent definition only');
});

test('design-archive is slimmed to User Flow + shared components + key states, without required 设计法候选 or retired DESIGN.md / ui-reviewer refs', () => {
  const readRef = (name) => readFileSync(join(skillDir, 'references', name), 'utf8');
  const skill = readFileSync(join(skillDir, 'SKILL.md'), 'utf8');
  assert.match(skill, /用户路径图谱 \+ 共用组件清单 \+ 关键状态图/);
  assert.doesNotMatch(skill, /准入分层表/);
  assert.doesNotMatch(skill, /DESIGN\.md`? 的 Components 章/);

  for (const name of ['writing.md', 'initial-scan.md', 'review-archive.md']) {
    const text = readRef(name);
    assert.doesNotMatch(text, /设计法候选/, `${name} should not require or mention 设计法候选`);
  }
  assert.doesNotMatch(readRef('writing.md'), /DESIGN\.md`? 基础件/);

  const reconcile = readRef('reconcile.md');
  assert.doesNotMatch(reconcile, /\breviewer\b/);
  assert.match(reconcile, /能解释差别的提交找不到，就不替换档案/);
  assert.match(reconcile, /分不清「档案过期」和「产品坏了」，按产品坏了报/);
});
