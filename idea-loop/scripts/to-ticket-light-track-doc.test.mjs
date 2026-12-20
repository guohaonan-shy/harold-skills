/**
 * Tripwire — to-ticket accepts the lightweight 「设计定稿摘要」, copies its four items into the
 * ticket's 「设计参考」 field without pixel-comparison cells, and appends the designer-master
 * lower-bound check acceptance cell on the last UI ticket touching the same surface.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skill = readFileSync(process.env.TO_TICKET_SKILL || join(pluginRoot, 'skills', 'engineering', 'to-ticket', 'SKILL.md'), 'utf8');
const freezeField = readFileSync(process.env.TO_TICKET_FREEZE_FIELD || join(pluginRoot, 'skills', 'engineering', 'to-ticket', 'references', 'freeze-field.md'), 'utf8');

test('to-ticket accepts 设计定稿摘要 and uses 设计参考 in the template', () => {
  assert.match(skill, /设计定稿摘要/, 'SKILL.md eligibility check must accept 设计定稿摘要');
  assert.match(skill, /\*\*设计参考\*\*：不涉及 UI/, 'SKILL.md template must carry the 设计参考 field');
});

test('freeze-field.md copies the four items and appends the designer-master lower-bound check cell on the last UI ticket', () => {
  assert.match(freezeField, /设计定稿摘要/);
  for (const field of ['**档位**', '**参考指针**', '**拍板方向与关键决策**', '**状态与数据契约变更**']) {
    assert.ok(freezeField.includes(field), `freeze-field.md missing ${field}`);
  }
  assert.match(freezeField, /design-studio:designer-master 实现后下限检查/, 'missing acceptance cell for designer-master lower-bound check');
  assert.doesNotMatch(freezeField, /shotAnchor|主端打磨已停/, 'retired pixel-comparison / light-polish cells must be removed');
});
