/**
 * Tripwire — every section of design-studio's skills that idea-loop quotes by name (design-studio:<skill> 的「X」, written
 * without backticks here so this note is not itself scanned) exists. The check is the command line's own (`dyna test skill-doc`).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

for (const skill of ['design-archive', 'design-modeling']) {
  test(`every section of ${skill} that a skill or agent quotes exists as a heading of its SKILL.md or references/`, () => {
    const skillDir = join(pluginRoot, '..', 'design-studio', 'skills', skill);
    const r = runDyna(['test', 'skill-doc', skillDir, '--plugin', pluginRoot, '--min-pointers', '1']);
    assert.equal(r.status, 0, `these ${skill} sections do not exist (renamed or moved?), or none are quoted:\n${r.stdout}${r.stderr}`);
  });
}
