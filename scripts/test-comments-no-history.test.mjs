/**
 * Guard — a test's comments say what the test protects, not how it came to be. A comment that names the work
 * item it came from, retells the old behaviour before the change, or cites which review pass asked for it is
 * development history: it belongs in the commit message or the PR description (pr-review's review-standards,
 * "Diff 注释审计", violation 2). New tests are written by copying old ones, so one such comment left behind
 * turns into the next one.
 *
 * Every committed *.test.mjs is scanned, comment lines only (a line that starts with //, /* or * once the
 * leading blanks are gone). The patterns are in HISTORY below; a work-item number counts in English or in
 * Chinese. A bare issue number and a bare spec slug are not checked: they may be an issue link, or the name of
 * the document a test reads. This file names the patterns in its own comments and examples, so it leaves itself
 * out.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = fileURLToPath(import.meta.url);
const repoRoot = join(dirname(here), '..');
const self = relative(repoRoot, here);

const HISTORY = [/\bticket +\d/i, /\u5de5\u5355 *\d/, /\bbefore:/i, /\breview round +\d/i];
const isComment = (line) => /^\s*(\/\/|\/\*|\*)/.test(line);

function historyLines(file, text) {
  return text.split('\n').flatMap((line, i) => (isComment(line) && HISTORY.some((re) => re.test(line)) ? [`${file}:${i + 1}  ${line.trim()}`] : []));
}

test('each pattern in a comment line is red, with the file and the line', () => {
  const t = 'ti' + 'cket';
  assert.deepEqual(historyLines('a.test.mjs', `import x from 'y';\n// (spec x, ${t} 04)\n`), [`a.test.mjs:2  // (spec x, ${t} 04)`]);
  const zh = '\u5de5' + '\u5355';
  for (const line of [`/* ${t.toUpperCase()} 2 */`, `// The temporary home (${zh} 09): x`, `// (${zh}09)`, ' * Be' + 'fore: it did x', `   // Re${'view'} Round 3 of spec x`]) {
    assert.equal(historyLines('a.test.mjs', line).length, 1, line);
  }
});

test('the same words outside a comment, or without the number, are not checked', () => {
  const t = 'ti' + 'cket';
  const zh = '\u5de5' + '\u5355';
  for (const line of [`assert.match(text, /${t} 04/);`, `test('a name (#1 ${zh} 02)', () => {});`, `assert.match(text, /${zh} 02/);`, `test('a ${t} 2 name', () => {});`, `// the ${t} file is read`, '// see #707 and spec issue-model', '// re' + 'view round trips']) {
    assert.deepEqual(historyLines('a.test.mjs', line), [], line);
  }
});

test('no committed test carries development history in its comments', () => {
  const files = execFileSync('git', ['ls-files', '*.test.mjs'], { cwd: repoRoot, encoding: 'utf8' })
    .split('\n')
    .filter((f) => f && f !== self && existsSync(join(repoRoot, f)));
  assert.ok(files.length > 100, `expected the committed tests, got ${files.length}`);
  const hits = files.flatMap((f) => historyLines(f, readFileSync(join(repoRoot, f), 'utf8')));
  const count = new Set(hits.map((h) => h.split(':')[0])).size;
  assert.deepEqual(hits, [], `${count} test files carry development history in a comment; keep the rule the test guards, drop the rest:\n${hits.join('\n')}`);
});
