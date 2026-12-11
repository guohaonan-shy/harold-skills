/**
 * Tripwire — idea-loop's side of DESIGN.md's 「共用实现」 entries (what the entries are and how DESIGN.md is written is
 * design-studio's design-modeling, tested there): the implementer checks them before building a UI, dreaming's
 * reconcile checks them, and the kept history note lists the chapters in the official order.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const dreamingReconcile = read('skills', 'productivity', 'dreaming', 'references', 'design-md-reconcile.md');
const uiTickets = read('skills', 'engineering', 'implement', 'references', 'ui-tickets.md');
const humanDoc = read('docs', 'design-modeling.md');

/** Text of a `## <title>` (or `### `) section, up to the next heading of the same or higher level. */
function section(doc, title, level = 2) {
  const mark = '#'.repeat(level);
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`${mark} ${title}`));
  assert.ok(start >= 0, `no "${mark} ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => /^#{1,6} /.test(l) && l.match(/^#+/)[0].length <= level);
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

/** The official order, then the two extensions the plugin adds after it. */
const ORDER = ['Overview', 'Colors', 'Typography', 'Layout', 'Elevation & Depth', 'Shapes', 'Motion', 'Voice & Content Strategy', 'Components', "Do's and Don'ts", 'Responsive Behavior', 'Known Gaps'];

function assertInOrder(text, names, where) {
  let at = -1;
  for (const n of names) {
    const i = text.indexOf(n, at + 1);
    assert.ok(i > at, `${where}: "${n}" is missing or out of order`);
    at = i;
  }
}

test('ui-tickets.md: before building a UI, look up DESIGN.md 共用实现 entries; a hit uses the named implementation; beyond 可变 stops for the human', () => {
  const s = section(uiTickets, '建一块 UI 前查共用实现');
  assert.match(s, /DESIGN\.md/);
  assert.match(s, /共用实现/);
  assert.match(s, /命中[^。\n]*用(那个|指定)的?实现|命中就用/, 'missing: a hit uses the named implementation');
  assert.match(s, /超出[^。\n]*可变[^。\n]*停下/, 'missing: beyond 可变 stops');
  assert.match(s, /加进「可变」还是另起/, 'missing: the human decides between widening 可变 and starting another');
});

test('ui-tickets.md: reaches the 共用实现 entries by calling the design-modeling skill, not by pointing at its references file', () => {
  const s = section(uiTickets, '建一块 UI 前查共用实现');
  assert.match(s, /调 `design-studio:design-modeling`/, 'missing: call the design-modeling skill');
  assert.doesNotMatch(s, /chapters\.md/, "another skill's references/ file must not be named");
});

test(`design-md-reconcile.md: has a 共用实现 kind with dead pointer, missing check, exemption count vs last time`, () => {
  assert.match(dreamingReconcile, /共用实现/, 'no 共用实现 kind');
  assert.match(dreamingReconcile, /`@`[^。\n]*(不在|失效)|(不在|失效)[^。\n]*`@`/, 'missing: dead @ pointer');
  assert.match(dreamingReconcile, /共用实现缺检查/, 'missing: the issue 「共用实现缺检查」');
  assert.match(dreamingReconcile, /豁免清单/, 'missing: exemption list');
  assert.match(dreamingReconcile, /基准提交/, 'missing: compared with the exemption list at the baseline commit of the last scheduled run');
  assert.match(dreamingReconcile, /只报当前条数/, 'missing: with no baseline commit only the current count is reported');
  assert.doesNotMatch(dreamingReconcile, /提议表比|上一次 dreaming 的提议表/, 'the last proposal table is deleted after handling, so it cannot be the comparison source');
  assert.match(dreamingReconcile, /变多/, 'missing: more exemptions than last time is raised');
  assert.match(dreamingReconcile, /变少或持平只报不提|持平[^。\n]*只报不提/, 'missing: fewer or equal is only reported');
});

test('dreaming design-md-reconcile.md: a dead pointer is a 「DESIGN.md 条目」 row for the human; a missing check or more exemptions drafts a 缺陷 issue', () => {
  assert.match(dreamingReconcile, /DESIGN\.md 条目/);
  assert.match(dreamingReconcile, /改指针|删条目/, 'missing: the human chooses between re-pointing and deleting the entry');
  assert.match(dreamingReconcile, /缺陷/, 'missing: the 缺陷 section drafts the issue');
});

test('docs/design-modeling.md lists the chapters in the official order', () => {
  const line = humanDoc.split('\n').find((l) => l.startsWith('- 正文 `##` 章节'));
  assert.ok(line, 'the 正文章节 line is gone');
  assertInOrder(line, ORDER, 'docs/design-modeling.md');
});

test('docs/design-modeling.md does not mark Motion as an extension', () => {
  assert.doesNotMatch(humanDoc, /Motion（扩展）/);
});
