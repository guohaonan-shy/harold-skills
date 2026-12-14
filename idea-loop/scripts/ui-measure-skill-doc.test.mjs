/**
 * Tripwire — the measuring conventions are written once, in `dyna ui measure --help` (dyna/internal/ui pins the words);
 * the ui-measure skill sends there and repeats none of them.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const skillDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'skills', 'engineering', 'ui-measure');
const files = ['SKILL.md', ...readdirSync(join(skillDir, 'references')).map((f) => join('references', f))];
const read = (rel) => readFileSync(join(skillDir, rel), 'utf8');

test('the skill sends to the command help for the four conventions, by the name of each section', () => {
  const line = read('SKILL.md').split('\n').find((l) => l.includes('`dyna ui measure --help`')) ?? '';
  for (const section of ['「三条环境约定」', '「默认容差」', '「矩阵怎么写」', '「两版画布对比」']) assert.ok(line.includes(section), section);
});

test('neither the skill nor its references repeat the conventions', () => {
  const conventions = { '三条环境约定': /data-anchor|document\.fonts\.ready/, '默认容差': /±1px|sRGB|3×3/, '矩阵怎么写': /"cells"|reducedMotion|shotAnchor/, '两版画布对比': /changeSet|declaredUnchanged/ };
  const bad = [];
  for (const rel of files) {
    for (const [name, words] of Object.entries(conventions)) {
      if (words.test(read(rel)) || read(rel).includes(`## ${name}`)) bad.push(`${rel}: ${name}`);
    }
  }
  assert.deepEqual(bad, []);
});
