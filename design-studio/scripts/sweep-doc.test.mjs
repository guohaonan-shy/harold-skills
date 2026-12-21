/**
 * Tripwire — the design-library sweep owns the archive's one exception, and stays a 4-step read-only anti-drift sync.
 *
 * The sweep writes `prod/` without a person looking at drafts first; every other writer needs a person's yes. That
 * exception is written once, in design-archive's SKILL.md, and names the sweep. The sweep only reconciles the design
 * archive; rule proposals (DESIGN.md / TASTE.md), component canvases (`docs/design/library/`), and code PRs
 * (`dyna design sweep pr`) stay outside its scope.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const archiveRefs = ['reconcile.md', 'review-reconcile.md'].map((f) => [f, read('skills', 'design-archive', 'references', f)]);

// The other loop's knowledge-base pass is guarded by name at the repository root (design-studio-decoupled, rule 4).
test('the reconcile references name no proposal table, no scheduler, no waiting for a nod, no disposition for a person to approve', () => {
  for (const [f, text] of archiveRefs) {
    for (const bad of [/提议表/, /逐条点头|人点过头|摆完就停/, /批 \/ 不批/, /建议处置/, /定时任务/]) {
      assert.doesNotMatch(text, bad, `${f} still says ${bad}`);
    }
  }
});

test('the reconcile references say the sweep calls them', () => {
  for (const [f, text] of archiveRefs) assert.match(text, /清扫/, `${f} does not name the sweep as its caller`);
  const recon = read('skills', 'design-archive', 'references', 'reconcile.md');
  assert.match(recon, /能解释差别的提交/);
  assert.match(recon, /按产品坏了报/);
});

test('the archive exception is the sweep\'s, written once in design-archive\'s SKILL.md', () => {
  const skill = read('skills', 'design-archive', 'SKILL.md');
  const line = skill.split('\n').find((l) => l.includes('`prod/` 只由归档命令写'));
  assert.ok(line, 'SKILL.md lost the line that says prod/ is written only by the archive command');
  assert.match(line, /清扫/, 'the exception does not name the sweep');
  assert.match(line, /人批过/, 'the rule itself (a person approves first) is gone');
});

test('the sweep skill is a 4-step read-only sync and routes on its trigger words only', () => {
  const p = join(pluginRoot, 'skills', 'sweep', 'SKILL.md');
  assert.ok(existsSync(p), 'skills/sweep/SKILL.md is missing');
  const text = readFileSync(p, 'utf8');
  const description = text.match(/^description:\s*(.*)$/m)?.[1] ?? '';
  assert.match(description, /设计库清扫/);
  assert.match(description, /打扫设计库/);
  assert.ok(description.length <= 80, `the description routes only, keep it short: ${description}`);
  assert.match(text, /design-studio:design-archive[^\n]*「对账设计档案」/, 'the archive-filling step points at the reconcile reference by name and section');
  for (const cmd of ['dyna design sweep start', 'dyna design sweep finish']) assert.ok(text.includes(cmd), `the skill does not run ${cmd}`);
  const steps = text.match(/^### \d+\./gm) ?? [];
  assert.equal(steps.length, 4, `expected 4 steps, got ${steps.length}`);
  const done = text.match(/完成条件/g) ?? [];
  assert.ok(done.length >= 4, 'every step ends in a completion condition');
});

test('the sweep skill and README drop retired advice proposals, component canvas, and auto-PR', () => {
  const skill = read('skills', 'sweep', 'SKILL.md');
  const readme = read('README.md');
  for (const retired of [
    /design-steward/,
    /design-modeling/,
    /TASTE\.md/,
    /dyna design sweep advice/,
    /dyna design sweep pr/,
    /component-canvas/,
    /pick-one/,
    /docs\/design\/library/,
    /组件画布/,
    /开 PR 的做法/,
    /等合并的 PR/,
    /没定的建议/,
    /人回了建议/,
  ]) {
    assert.doesNotMatch(skill, retired, `skills/sweep/SKILL.md still mentions retired ${retired}`);
  }
  for (const retired of [
    /dyna design sweep pr/,
    /dyna design sweep advice/,
    /component-canvas/,
    /pick-one/,
    /docs\/design\/library/,
    /开 PR 的做法/,
    /open and declined advice/,
    /component canvas/i,
  ]) {
    assert.doesNotMatch(readme, retired, `design-studio/README.md still mentions retired ${retired}`);
  }
  for (const f of ['component-canvas.md', 'pick-one.md']) {
    assert.ok(!existsSync(join(pluginRoot, 'skills', 'sweep', 'references', f)), `retired reference ${f} still exists`);
  }
});
