/**
 * Tripwire — the old review page stays retired. A design session shows the human the canvas file and talks in the
 * conversation; it no longer builds a page with `dyna design report` and keeps no files for it. A design skill, agent or
 * reference that names the command, its reference or one of its files would send a session back to a page that is gone.
 *
 * Reads every markdown file under the two plugins' `skills/` and `agents/`, and their README. The judge's files
 * (`critic.json`, `thoughts.md`, `scores.json`) stay: the stop check and the validation use them.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

/** What the old page was made of: the command, its reference, and the files only it read or wrote. */
export const RETIRED = [
  'design report',
  'artifact-page',
  'page-url',
  'seen.txt',
  'questions.json',
  'self-check.json',
  'dissatisfied.json',
  'page-scores.json',
];

function markdownUnder(dir) {
  if (!existsSync(dir)) return [];
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? markdownUnder(p) : name.endsWith('.md') ? [p] : [];
  });
}

/** Lines naming a retired piece, as `file:line: text`. Pure over the given texts. */
export function retiredLines(files) {
  const out = [];
  for (const { file, text } of files) {
    text.split('\n').forEach((line, i) => {
      for (const word of RETIRED) if (line.includes(word)) out.push(`${file}:${i + 1}: ${word} · ${line.trim()}`);
    });
  }
  return out;
}

const docs = ['design-studio', 'idea-loop'].flatMap((plugin) => [
  ...markdownUnder(join(root, plugin, 'skills')),
  ...markdownUnder(join(root, plugin, 'agents')),
  join(root, plugin, 'README.md'),
]);

test('no design skill, agent or README names the old review page, its command or its files', () => {
  const files = docs.filter(existsSync).map((f) => ({ file: relative(root, f), text: readFileSync(f, 'utf8') }));
  assert.ok(files.length > 20, `read only ${files.length} files: the plugin layout moved`);
  assert.deepEqual(retiredLines(files), []);
});

test('the reference of the old page is gone', () => {
  assert.ok(!existsSync(join(root, 'design-studio', 'skills', 'uiux-design', 'references', 'artifact-page.md')));
});

test('the check sees each retired piece in a line, and lets the judge files through', () => {
  for (const word of RETIRED) assert.equal(retiredLines([{ file: 'x.md', text: `a ${word} b` }]).length, 1, word);
  assert.deepEqual(retiredLines([{ file: 'x.md', text: 'critic.json、thoughts.md、scores.json、adapt-scores.json' }]), []);
});
