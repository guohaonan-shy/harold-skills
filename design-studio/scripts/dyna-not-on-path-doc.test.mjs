/**
 * What a session does when `dyna` is not on its PATH (this plugin alone, on a machine without the command line): written
 * once, in design-archive's 「找不到 dyna」; the other skills that run `dyna` point there.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skills = join(pluginRoot, 'skills');
const read = (file) => readFileSync(join(skills, file), 'utf8');
const files = readdirSync(skills, { recursive: true }).filter((f) => f.endsWith('.md'));
const POINTER = '`design-studio:design-archive` 的「找不到 dyna」';

test('the launcher that comes with the plugin is named in one place, as an absolute path from the skill\'s own directory', () => {
  assert.deepEqual(files.filter((f) => read(f).includes('libexec/dyna')), ['design-archive/SKILL.md']);
  const section = read('design-archive/SKILL.md').split('\n## 找不到 dyna\n')[1]?.split('\n## ')[0];
  assert.ok(section, 'no section');
  assert.match(section, /往上两层/);
  assert.match(section, /绝对路径/);
  assert.ok(existsSync(join(skills, 'design-archive', '..', '..', 'libexec', 'dyna')));
});

test('every other skill that runs dyna points there', () => {
  const others = [...new Set(files.filter((f) => /`dyna |^dyna /m.test(read(f))).map((f) => f.split('/')[0]))].filter((s) => s !== 'design-archive');
  assert.ok(others.length > 0);
  for (const s of others) assert.ok(read(`${s}/SKILL.md`).includes(POINTER), s);
});
