/**
 * Tripwire — idea-loop's side of DESIGN.md's 「代码与资产真值指针」 and 「共用实现」 entries:
 * the implementer looks up tokens and shared implementations through DESIGN.md's 「代码与资产真值指针」
 * and reaches design-studio:design-modeling by skill name (never by references/ path).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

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

/** The official order kept in the historical design record docs/design-modeling.md. */
const ORDER = ['Overview', 'Colors', 'Typography', 'Layout', 'Elevation & Depth', 'Shapes', 'Motion', 'Voice & Content Strategy', 'Components', "Do's and Don'ts", 'Responsive Behavior', 'Known Gaps'];

function assertInOrder(text, names, where) {
  let at = -1;
  for (const n of names) {
    const i = text.indexOf(n, at + 1);
    assert.ok(i > at, `${where}: "${n}" is missing or out of order`);
    at = i;
  }
}

test('ui-tickets.md: token mapping locates real code tokens via DESIGN.md 「代码与资产真值指针」 and keeps candidate pointer', () => {
  assert.match(uiTickets, /代码与资产真值指针/);
  assert.match(uiTickets, /design-studio:design-modeling` 的「设计法候选的形态」/);
  assert.doesNotMatch(uiTickets, /Components 章的「共用实现」/);
});

test('ui-tickets.md: before building a UI, look up DESIGN.md 「代码与资产真值指针」 共用实现 entries; a hit uses the named implementation; beyond 可变 stops for the human', () => {
  const s = section(uiTickets, '建一块 UI 前查共用实现');
  assert.match(s, /DESIGN\.md/);
  assert.match(s, /代码与资产真值指针/);
  assert.match(s, /共用实现/);
  assert.match(s, /命中[^。\n]*用(那个|指定)的?实现|命中就用/, 'missing: a hit uses the named implementation');
  assert.match(s, /超出[^。\n]*可变[^。\n]*停下/, 'missing: beyond 可变 stops');
  assert.match(s, /加进「可变」还是另起/, 'missing: the human decides between widening 可变 and starting another');
});

test('ui-tickets.md: reaches the 共用实现 entries by calling the design-modeling skill, not by pointing at its references file', () => {
  const s = section(uiTickets, '建一块 UI 前查共用实现');
  assert.match(s, /调 `design-studio:design-modeling`/, 'missing: call the design-modeling skill');
  assert.doesNotMatch(s, /chapters\.md|sections\.md/, "another skill's references/ file must not be named");
});

test('docs/design-modeling.md lists the chapters in the official order', () => {
  const line = humanDoc.split('\n').find((l) => l.startsWith('- 正文 `##` 章节'));
  assert.ok(line, 'the 正文章节 line is gone');
  assertInOrder(line, ORDER, 'docs/design-modeling.md');
});

test('docs/design-modeling.md does not mark Motion as an extension', () => {
  assert.doesNotMatch(humanDoc, /Motion（扩展）/);
});
