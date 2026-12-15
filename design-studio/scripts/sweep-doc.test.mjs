/**
 * Tripwire — the design-library sweep owns the archive's one exception, and the reconcile references are the sweep's.
 *
 * The sweep writes `prod/` without a person looking at drafts first; every other writer needs a person's yes. That
 * exception is written once, in design-archive's SKILL.md, and names the sweep. The reconcile reference and the
 * reconcile mode of the UI review are called by the sweep: no scheduler, no proposal table, no "lay it out and wait for a
 * nod" step, no closed set of dispositions for a person to approve. design-steward hands advice (old text, new text, why,
 * a figure), not rows to execute.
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

test('design-steward hands advice only: old text, new text, why, a figure; no disposition, no rows to execute', () => {
  const steward = read('agents', 'design-steward.md');
  assert.doesNotMatch(steward, /一个处置|rows\.md|别的做法/);
  for (const w of ['旧文', '新文', '为什么']) assert.match(steward, new RegExp(w));
  assert.match(steward, /图/);
});

test('the sweep skill exists, routes on its trigger words only, and points at the review references by name', () => {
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
  assert.equal(steps.length, 6, 'six steps');
  const done = text.match(/完成条件/g) ?? [];
  assert.ok(done.length >= 6, 'every step ends in a completion condition');
});

test('picking one PR: the skill asks the repository through dyna design sweep pr and keeps the rules in its reference', () => {
  const skill = read('skills', 'sweep', 'SKILL.md');
  assert.ok(skill.includes('dyna design sweep pr'), 'the skill does not run dyna design sweep pr');
  assert.match(skill, /\(references\/pick-one\.md\)/, 'the skill does not point at the pick-one reference');
  assert.match(skill, /等合并的 PR（链接和等了几天/, 'the report section for the waiting PR does not ask for the link and the days');
  const ref = read('skills', 'sweep', 'references', 'pick-one.md');
  for (const w of ['有开着的', '有没开的分支', '可以挑', '查不了']) assert.ok(ref.includes(w), `the reference lacks the case ${w}`);
  for (const w of ['明显拉低质感', '重复造', '过期的', '只差一点', '各占一半', 'closed']) assert.ok(ref.includes(w), `the reference lacks ${w}`);
  assert.match(ref, /<!-- design-sweep-key: <键> -->/, 'the machine-read marker line is not given verbatim');
  const selfCheck = ref.split('## 3.')[1]?.split('## 4.')[0] ?? '';
  for (const w of ['测试', '进得去', '同一视口']) assert.ok(selfCheck.includes(w), `the self-check lacks ${w}`);
});

test('the component canvas: the skill points at its reference, and the reference says what goes on it, how it changes, what it is drawn from', () => {
  const skill = read('skills', 'sweep', 'SKILL.md');
  assert.doesNotMatch(skill, /本版未做/, 'the component canvas is still marked as not in this version');
  assert.match(skill, /\(references\/component-canvas\.md\)/, 'the skill does not point at the component-canvas reference');
  assert.match(skill, /改了哪几块/, 'the report does not list which blocks changed');
  assert.match(skill, /对不上没写/, 'the report does not list the blocks that did not match and were not written');
  const ref = read('skills', 'sweep', 'references', 'component-canvas.md');
  assert.ok(ref.includes('docs/design/library/'), 'the reference does not say where the canvas lives');
  for (const w of ['DESIGN.md', '两个以上页面', '只有一页']) assert.ok(ref.includes(w), `what goes on it: lacks ${w}`);
  for (const cmd of ['dyna design canvas init', 'dyna design archive query', 'lint hook']) assert.ok(ref.includes(cmd), `the reference does not run ${cmd}`);
  assert.match(ref, /`matched`/, 'code-changed components are not taken from affected\'s matched');
  assert.match(ref, /删掉/, 'blocks nobody uses any more are not removed');
  assert.match(ref, /data-state/, 'the reference does not say blocks carry no design labels');
  assert.match(ref, /截图/, 'the drawn block is not checked against a real screenshot');
});
