/**
 * Tripwire — the acceptance (walkthrough and archive modes) points at another capability by name plus
 * section title, never by a file path into its references. The reviewer's definition hands the acceptance
 * to the check-acceptance skill, whose 按模式收尾 step routes each mode to its body in design-archive.
 *
 * A path breaks the day its folder moves, a name does not. The archive step reuses the
 * screenshot method that lives under design-archive; a path like `references/shooting.md` breaks the day
 * that folder moves, while "design-studio:design-archive 的「拍档案截图」" does not.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const doc = readFileSync(join(pluginRoot, 'agents', 'designer-master.md'), 'utf8');
const acceptance = readFileSync(join(pluginRoot, 'skills', 'check-acceptance', 'SKILL.md'), 'utf8');
// The archive mode's body lives in design-archive's review-archive reference (#246).
const archiveDoc = readFileSync(join(pluginRoot, 'skills', 'design-archive', 'references', 'review-archive.md'), 'utf8');

function section(title, text = doc) {
  const lines = text.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `designer-master.md has no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).map((l, i) => ({ n: start + 2 + i, text: l }));
}

test('the acceptance does not point at a references/ file path of another capability', () => {
  // check-acceptance's own references are linked relatively ([…](references/x.md)); those move with the skill.
  const ownLink = /\[[^\]]*\]\(references\/[\w.-]+\.md\)/g;
  const hits = [...section('验收'), ...section('步骤', acceptance)]
    .filter(({ text }) => /references\/[\w.-]+\.md/.test(text.replace(ownLink, '')))
    .map(({ text }) => text.trim().slice(0, 100));
  assert.deepEqual(hits, [], `the acceptance names a file path; point at the capability and section title instead:\n${hits.join('\n')}`);
});

test('archive mode points at its body in design-archive by name and section', () => {
  const text = section('步骤', acceptance).map((l) => l.text).join('\n');
  assert.match(text, /design-studio:design-archive[^\n]*「UI 审查的归档模式」/);
});

test('archive mode still names the screenshot method it relies on', () => {
  const text = archiveDoc;
  assert.match(text, /design-studio:design-archive[^\n]*「拍档案截图」/);
  assert.match(text, /design-studio:design-archive[^\n]*「长页面的入口状态」/);
});

test('walkthrough mode points at its body in design-archive by name and section; the shape of the result is in the definition only', () => {
  const text = section('步骤', acceptance).map((l) => l.text).join('\n');
  assert.match(text, /design-studio:design-archive[^\n]*「UI 审查的每轮走查模式」/);
  assert.doesNotMatch(text, /design-archive\/references\//, 'a section title, not a path into the references');
  assert.match(doc, /"coverage"/);
  for (const f of ['review-walkthrough', 'review-archive', 'review-no-canvas']) {
    const ref = readFileSync(join(pluginRoot, 'skills', 'design-archive', 'references', `${f}.md`), 'utf8');
    assert.doesNotMatch(ref, /"coverage"|ui-findings\.json|failed\.json/, f);
  }
});

test('the acceptance sends a need without a frozen canvas to its own branch by name and section', () => {
  const text = section('步骤', acceptance).map((l) => l.text).join('\n');
  assert.match(text, /design-studio:design-archive[^\n]*「UI 审查：没有冻结画布的需求」/);
});

test('a need without a reference board sends the light track to check-acceptance\'s light reference instead of saying it again', () => {
  const noCanvas = readFileSync(join(pluginRoot, 'skills', 'design-archive', 'references', 'review-no-canvas.md'), 'utf8');
  assert.match(noCanvas, /design-studio:check-acceptance[^\n]*「没有整页参考板时读」/);
  for (const said of ['shotAnchor', 'humanChanged', '只比对挑中的块']) {
    assert.doesNotMatch(noCanvas, new RegExp(said), `the light track's ${said} is said again here; it lives in check-acceptance's light reference`);
  }
});

test('light-track acceptance: checks only changed parts without pixel diff, and handles legacy picked.json humanChanged gracefully', () => {
  const light = readFileSync(join(pluginRoot, 'skills', 'check-acceptance', 'references', 'light-track.md'), 'utf8');
  assert.match(light, /只核本次改动目标，不做整页或逐格像素比对/);
  assert.match(light, /humanChanged: true/);
  assert.doesNotMatch(light, /dyna ui measure|shotAnchor/);
});

test('archive mode uses settled summary, intent, and lightweight reference board instead of frozen canvas diff or canvas matrix default cell', () => {
  assert.match(archiveDoc, /拍板摘要/);
  assert.match(archiveDoc, /轻量参考板/);
  assert.match(archiveDoc, /违背硬红线或明显偏离拍板方向/);
  assert.doesNotMatch(archiveDoc, /最终画布[^\n]*是设计的唯一真相|冻结画布比对|画布矩阵的默认格/);
});
