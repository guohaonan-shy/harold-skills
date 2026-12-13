/**
 * Tripwire — to-ticket accepts a light-track summary in place of a freeze summary, copies its three lines
 * into the ticket's 「设计冻结」 field, and appends the two polish acceptance cells to the last UI ticket
 * touching the same surface.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skill = readFileSync(process.env.TO_TICKET_SKILL || join(pluginRoot, 'skills', 'engineering', 'to-ticket', 'SKILL.md'), 'utf8');
const freezeField = readFileSync(process.env.TO_TICKET_FREEZE_FIELD || join(pluginRoot, 'skills', 'engineering', 'to-ticket', 'references', 'freeze-field.md'), 'utf8');

test('to-ticket accepts a light-track summary and includes a light-track option in the template', () => {
  assert.match(skill, /轻档摘要/, 'SKILL.md eligibility check must accept 轻档摘要');
  assert.match(skill, /轻档（<画布> · <选定的块> · <人的原话>）/, 'SKILL.md template must carry the light-track field option');
});

test('freeze-field.md copies the three light-track lines and appends the two polish acceptance cells on the last UI ticket', () => {
  assert.match(freezeField, /轻档摘要/);
  for (const field of ['**画布**', '**选定的块**', '**人的原话**']) {
    assert.ok(freezeField.includes(field), `freeze-field.md missing ${field}`);
  }
  assert.match(freezeField, /主端打磨已停/, 'missing acceptance cell: 主端打磨已停');
  assert.match(freezeField, /各屏宽已适配并看过/, 'missing acceptance cell: 各屏宽已适配并看过');
});
