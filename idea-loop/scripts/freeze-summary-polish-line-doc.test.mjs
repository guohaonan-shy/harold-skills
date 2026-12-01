/**
 * Tripwire — the freeze summary's fourth item is one name everywhere: the 「一行打磨摘要」 that uiux-design's freeze
 * writes into the spec (references/freeze.md). to-ticket copies it into a ticket's 「设计冻结」 field and the
 * implementer reads it back from there. The old two-skill flow called that item 「一行 ledger 摘要」 and described it as
 * the thing that stops a rejected option being implemented again; the ledger is gone, and the rejected options now live
 * in the intent file's 「已排除」 and 「人的决定」, so the implementer is pointed there.
 *
 * Spec uiux-refine-merge, ticket 06 (addendum). These checks read the text; they cannot see whether an executor follows it.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, 'skills', ...p), 'utf8');

const toTicket = read('engineering', 'to-ticket', 'SKILL.md');
const freezeField = read('engineering', 'to-ticket', 'references', 'freeze-field.md');
const uiTickets = read('engineering', 'implement', 'references', 'ui-tickets.md');
const freeze = read('design', 'uiux-design', 'references', 'freeze.md');

test('the item is called 一行打磨摘要 in the freeze, to-ticket (twice), the freeze-field reference and ui-tickets', () => {
  assert.match(freeze, /\*\*一行打磨摘要\*\*/, 'freeze.md');
  assert.equal((toTicket.match(/一行打磨摘要/g) || []).length, 2, 'to-ticket/SKILL.md: 条件一处、模板一处');
  assert.match(freezeField, /\*\*一行打磨摘要\*\*/, 'freeze-field.md');
  assert.match(uiTickets, /\*\*一行打磨摘要\*\*/, 'ui-tickets.md');
});

test('nobody still calls it a ledger summary', () => {
  for (const [where, text] of [['to-ticket', toTicket], ['freeze-field', freezeField], ['ui-tickets', uiTickets]]) {
    assert.doesNotMatch(text, /ledger/i, `${where}: 仍写 ledger`);
  }
});

test('ui-tickets points at the intent file\'s 「已排除」 and 「人的决定」 for what was rejected, not at a decision record', () => {
  assert.match(uiTickets, /intent\.md/, '缺：意图文件的路径');
  assert.match(uiTickets, /「已排除」/, '缺：已排除');
  assert.match(uiTickets, /「人的决定」/, '缺：人的决定');
  assert.doesNotMatch(uiTickets, /被否掉/, '仍写「被否掉」');
});
