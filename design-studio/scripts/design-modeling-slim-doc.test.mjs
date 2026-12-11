/**
 * Tripwire — `design-studio:design-modeling`'s SKILL.md stays slim; the write path that only a run that
 * really writes `DESIGN.md` walks lives behind a pointer in `references/write.md`.
 *
 * The body was 5485 characters when 「一次写入怎么走」 moved out (the length line is `dyna spec skill-lint`'s).
 * Runs that only write a design-law candidate or judge admission do not walk 「一次写入怎么走」, so it moved whole into
 * references/write.md; the title stayed because design-steward and uiux-design cite it by name. This test
 * catches the title or the pointer disappearing, the steps being written twice, and the
 * reference losing a step. It cannot tell whether an agent reads the reference when it should.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skillDir = join(pluginRoot, 'skills', 'design-modeling');
const skill = readFileSync(join(skillDir, 'SKILL.md'), 'utf8');

/** What AGENTS.md's measure counts: everything after the closing `---` line of the frontmatter. */
function body(doc) {
  const lines = doc.split('\n');
  let seen = 0;
  const rest = [];
  for (const line of lines) {
    if (seen >= 2) rest.push(line);
    if (line === '---') seen++;
  }
  return rest.join('\n');
}

function section(doc, title) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

test('「设计法候选的形态」 keeps its title and points at references/candidate.md, where the format lives', () => {
  const text = section(skill, '设计法候选的形态');
  assert.match(text, /references\/candidate\.md/);
  assert.doesNotMatch(text, /并进：/, 'the format block moved to the reference');
  const ref = readFileSync(join(skillDir, 'references', 'candidate.md'), 'utf8');
  for (const k of ['并进：', '为什么：', '证据：']) assert.ok(ref.includes(k), `candidate.md lost ${k}`);
});

test('「一次写入怎么走」 keeps its title and is a one-sentence pointer to references/write.md that opens with the condition', () => {
  const text = section(skill, '一次写入怎么走').trim();
  assert.match(text, /references\/write\.md/, 'the section does not point at references/write.md');
  assert.match(text, /^真的写 `DESIGN\.md`/, 'the pointer should open with the condition for reading it');
  assert.ok(!text.includes('\n') && [...text].length <= 160, 'the section is one sentence; the steps live in the reference');
  assert.ok(existsSync(join(skillDir, 'references', 'write.md')), 'references/write.md is missing');
});

test('the steps are in the reference: find the file, backup, wait for the human, lint, diff', () => {
  const ref = readFileSync(join(skillDir, 'references', 'write.md'), 'utf8');
  assert.match(ref, /<项目目录>\/DESIGN\.md/, 'the find-the-file step is gone');
  assert.match(ref, /\/tmp\/design-md\/before\.md/, 'the backup step is gone');
  assert.match(ref, /停下等人确认/, 'the wait-for-the-human step is gone');
  assert.match(ref, /dyna design md lint/, 'the lint step is gone');
  assert.match(ref, /dyna design md diff/, 'the diff step is gone');
});

test('the steps are written once: SKILL.md does not keep a copy', () => {
  const b = body(skill);
  assert.doesNotMatch(b, /\/tmp\/design-md\/before\.md/);
  assert.doesNotMatch(b, /dyna design md (lint|diff)/);
});

/** Review round 1 (ticket 01): the body opens straight on 「是什么」; 「结构」 holds the two-row table and two ### subsections. */
test('the body opens on 「是什么」 with nothing in front of it', () => {
  const first = body(skill).split('\n').find((l) => l.trim() !== '');
  assert.equal(first, '## 是什么', `the body should open on "## 是什么", it opens on: ${first}`);
});

test('「是什么」 keeps its three bullets and no longer carries the front matter / body sentence', () => {
  const text = section(skill, '是什么');
  const bullets = text.split('\n').filter((l) => l.startsWith('- '));
  assert.equal(bullets.length, 3, '「是什么」 should keep its three bullets');
  assert.doesNotMatch(text, /由 YAML front matter/);
});

test('「结构」 opens with a two-row table (front matter / 正文: what it holds, who reads it)', () => {
  const rows = section(skill, '结构').split('\n').filter((l) => l.trim() !== '');
  assert.match(rows[0], /^\|.*装什么.*给谁读.*\|$/, 'the table header should name what each part holds and who reads it');
  assert.match(rows[1], /^\|[-| ]+\|$/);
  assert.match(rows[2], /^\| *front matter/i);
  assert.match(rows[3], /^\| *正文/);
  assert.ok(!rows[4].startsWith('|'), 'the table has exactly two rows');
});

test('「结构」 splits into ### Front matter and ### 正文; there is no separate ## Front matter section', () => {
  const lines = skill.split('\n');
  assert.ok(!lines.some((l) => l.startsWith('## Front matter')), 'Front matter must not be its own ## section');
  const h2 = lines.findIndex((l) => l.startsWith('## 结构'));
  const h3 = lines.map((l, i) => [l, i]).filter(([l, i]) => i > h2 && l.startsWith('### '));
  assert.deepEqual(h3.slice(0, 2).map(([l]) => l), ['### Front matter', '### 正文']);
  assert.ok(h3[0][1] < lines.findIndex((l) => l.startsWith('## 五条写法规则')), 'both subsections sit inside 「结构」');
  const fm = section(skill, '结构').split('### 正文')[0];
  assert.match(fm, /凡是影响渲染的属性，必须在 front matter 的 token 里有/, 'the Front matter text moved in whole');
});

test('under ### 正文: the chapter table stays, the omitted: line and the "前八章" line are gone', () => {
  const text = section(skill, '结构');
  assert.match(text, /\| Overview \|/);
  assert.match(text, /\| Known Gaps（扩展） \|/);
  assert.doesNotMatch(text, /omitted:` 声明/);
  assert.doesNotMatch(text, /前八章来自 Google 规范/);
});

test('the chapter table follows the official order: Motion, Voice & Content Strategy, Components, Do\'s and Don\'ts, then the two extensions', () => {
  const names = section(skill, '结构').split('\n').filter((l) => /^\| [A-Z]/.test(l)).map((l) => l.split('|')[1].trim());
  assert.deepEqual(names, ['Overview', 'Colors', 'Typography', 'Layout', 'Elevation & Depth', 'Shapes', 'Motion', 'Voice & Content Strategy', 'Components', "Do's and Don'ts", 'Responsive Behavior（扩展）', 'Known Gaps（扩展）']);
});

test('one way in: nothing is written before the human agrees, and no caller is an exception', () => {
  const read = (f) => readFileSync(join(skillDir, 'references', f), 'utf8');
  assert.doesNotMatch(read('write.md'), /除外|例外|不等人确认/);
  assert.match(read('reconcile.md'), /每一条都等人定/);
  assert.match(read('new.md'), /\*\*不一致的\*\*[^\n]*由人定/);
  assert.match(section(skill, '对账'), /design-studio:design-steward[^\n]*人逐条点头之后[^\n]*落笔/);
});

test('candidates come from the archive and the freeze record, never from a project\'s memory', () => {
  const distill = readFileSync(join(skillDir, 'references', 'distill.md'), 'utf8');
  const from = section(distill, '候选从哪找');
  assert.equal(from.split('\n').filter((l) => l.startsWith('| **')).length, 3);
  const steward = readFileSync(join(pluginRoot, 'agents', 'design-steward.md'), 'utf8');
  for (const t of [distill, steward]) assert.doesNotMatch(t, /记忆/);
});

test('the cards a human decides on: a candidate\'s in distill.md, a repair\'s in reconcile.md, the page they sit on in write.md', () => {
  const read = (f) => readFileSync(join(skillDir, 'references', f), 'utf8');
  for (const k of ['规则原文', '为什么在这一层', '你的选择']) assert.ok(section(read('distill.md'), '候选卡').includes(k), k);
  for (const k of ['改了什么', '依据', '你的选择']) assert.ok(section(read('reconcile.md'), '维护卡').includes(k), k);
  assert.match(section(read('write.md'), '审核页'), /\[distill\.md\]\(distill\.md\)[^\n]*\[reconcile\.md\]\(reconcile\.md\)/);
});

test('every reference SKILL.md points at exists', () => {
  const pointed = [...skill.matchAll(/references\/([\w.-]+\.md)/g)].map((m) => m[1]);
  assert.ok(pointed.length > 0, 'SKILL.md points at no reference');
  for (const f of pointed) assert.ok(existsSync(join(skillDir, 'references', f)), `SKILL.md names references/${f}, which is not there`);
});

test('a brand\'s outward-facing image recipes go in the Components chapter, and are called 出图配方', () => {
  assert.match(skill, /博客封面、OG 卡这类品牌对外图的出图配方算 Components 章的组件/);
  assert.doesNotMatch(skill, /冷读评委|封面配方|OG 配方|分享卡配方/);
});
