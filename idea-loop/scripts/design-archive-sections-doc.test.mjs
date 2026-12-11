/**
 * Tripwire — idea-loop's side of shooting the design archive (the sections commands and the shooting reference are
 * design-studio's, tested there): dreaming's whole-site scan shoots through the same commands and carries the same exception, and
 * ui-measure says its environment conventions are not for the archive.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const scan = read('skills', 'productivity', 'dreaming', 'references', 'initial-scan.md');

test('dreaming\'s whole-site scan shoots through the `screen` and `cover` subcommands, with no no-animation style of its own', () => {
  assert.match(scan, /dyna design archive sections\s+screen\b/);
  assert.match(scan, /dyna design archive sections\s+cover\b/);
  assert.doesNotMatch(scan, /animation:\s*none/);
  assert.doesNotMatch(scan, /照\s*`idea-loop:ui-measure`\s*的「三条环境约定」/);
  const step7 = scan.split('\n').find((line) => line.startsWith('7. **只拍精简矩阵**')) ?? '';
  assert.ok(step7.includes('比主视口高、不分段的状态'));
});

test('ui-measure says its three environment conventions are for the UI implementation loop, and that the design archive\'s shots do not use them', () => {
  const text = read('skills', 'engineering', 'ui-measure', 'SKILL.md');
  assert.match(text, /设计档案的拍图不用/);
});

test('dreaming initial-scan.md: the sentence that points at the modelling trade-offs carries the same exception', () => {
  const text = scan;
  const line = text.split('\n').find((l) => l.includes('取舍照档案的「建模的取舍」'));
  assert.ok(line, 'the sentence is there');
  assert.match(line, /滚动驱动的段的步骤不算重复项/);
});

// The rule itself (only a pin at least half the viewport wide and half of it tall counts) lives in the command line now and is
// pinned by its own tests (dyna/internal/design/sections); the README no longer describes the sections command line by line.
test('README: no narrower pinned column is described as making a section scroll-driven', () => {
  const text = read('README.md');
  assert.doesNotMatch(text, /pinned column smaller than a screen/);
});
