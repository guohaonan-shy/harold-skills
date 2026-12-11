/**
 * Tripwire — the freeze summary's fourth item is called 「一行打磨摘要」 in the freeze reference; whoever reads the frozen design
 * finds it by that name.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const freeze = read('skills', 'uiux-design', 'references', 'freeze.md');

test('the freeze reference calls the item 一行打磨摘要', () => {
  assert.match(freeze, /\*\*一行打磨摘要\*\*/);
});

test('the freeze record lists reduced motion among the dimensions of a matrix cell', () => {
  const line = freeze.split('\n').find((l) => l.startsWith('- **矩阵**'));
  assert.ok(line, 'no 矩阵 line in the freeze summary');
  assert.match(line, /减弱动效/);
});
