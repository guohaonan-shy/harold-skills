/**
 * Tripwire — dreaming keeps the knowledge base only (spec design-studio-split): it starts one agent, starts no dev server,
 * opens no browser, and has no row for a design. Reconciling the design archive and DESIGN.md is design-studio's.
 *
 * Reads dreaming's SKILL.md and references. Reading `DESIGN.md` to see whether a memory is already written there stays (it is memory work),
 * and so does re-pointing an archive's link at the new ADR when a spec is deleted. It cannot see whether a run follows the text.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const dir = join(pluginRoot, 'skills', 'productivity', 'dreaming');
const studio = join(pluginRoot, '..', 'design-studio', 'agents');
const docs = { 'SKILL.md': readFileSync(join(dir, 'SKILL.md'), 'utf8') };
for (const f of readdirSync(join(dir, 'references'))) docs[f] = readFileSync(join(dir, 'references', f), 'utf8');
const weekly = readFileSync(join(pluginRoot, 'skills', 'engineering', 'setup', 'references', 'weekly-dreaming.md'), 'utf8');

const linesWith = (re) => Object.entries(docs).flatMap(([name, text]) => text.split('\n').flatMap((l, i) => (re.test(l) ? [`${name}:${i + 1}  ${l.slice(0, 80)}`] : [])));

test('no dreaming document names an agent or a skill of design-studio', () => {
  const agents = readdirSync(studio).map((f) => f.replace(/\.md$/, ''));
  assert.equal(agents.length, 5);
  assert.deepEqual(linesWith(new RegExp(`design-studio|${agents.join('|')}`)), []);
});

test('no dreaming document takes a browser, a port or a dev server', () => {
  assert.deepEqual(linesWith(/浏览器|端口|开发服务|开发环境/), []);
});

test('no dreaming document runs an archive command or has a design row', () => {
  assert.deepEqual(linesWith(/dyna design |档案对象|档案状态|初扫|漏归档|暂缓设计|DESIGN\.md 条目|`候选`|`缺陷`|转设计法候选|对账范围|单条蒸馏|只跑设计档案/), []);
});

test('SKILL.md starts adr-reconciler and nothing else; its description says nothing of design', () => {
  assert.deepEqual([...new Set(docs['SKILL.md'].match(/idea-loop:[a-z-]+er\b/g))], ['idea-loop:adr-reconciler']);
  const description = docs['SKILL.md'].match(/^description: (.*)$/m)[1];
  assert.doesNotMatch(description, /设计|DESIGN/);
});

test('what stays: a memory already in DESIGN.md is deleted, and an archive link to a deleted spec is re-pointed at the ADR', () => {
  assert.match(docs['memory-tidy.md'], /已写在项目知识库（`DESIGN\.md`/);
  assert.match(docs['proposal-table.md'], /设计档案里[^\n]*`\[\[<spec-slug>\]\]` 改指新 ADR/);
});

test('whether the last proposal table is unprocessed is judged in the proposal-table reference', () => {
  assert.match(docs['proposal-table.md'], /上一次（<日期>）的提议表还没处理/);
  assert.match(docs['proposal-table.md'], /dyna dreaming table submit --json` 的 `empty` 是 `false`/);
  assert.match(docs['proposal-table.md'], /两张表不合并/);
});

test('the weekly task\'s setup text promises no screenshots and no baseline', () => {
  assert.doesNotMatch(weekly, /截图|全量|基准点|对账范围/);
});
