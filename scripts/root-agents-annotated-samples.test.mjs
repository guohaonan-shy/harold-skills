/**
 * Guard — the repo's AGENTS.md carries the deliberate exception for annotated samples. It lives at the repo root (not in the
 * plugin) because the file it reads is the repo's own and does not ship with the plugin. Individual sample directories are
 * checked by idea-loop/scripts/evidence-samples.test.mjs, to-spec-samples.test.mjs and pr-samples.test.mjs.
 *
 * ROOT_AGENTS_MD points the test at another copy of the file (e.g. the text before the change).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const file = process.env.ROOT_AGENTS_MD ?? join(dirname(fileURLToPath(import.meta.url)), '..', 'AGENTS.md');
const agents = readFileSync(file, 'utf8');

function annotatedSamplesSection(doc) {
  const start = doc.indexOf('**有意例外：`idea-loop` 的「标注样本」');
  assert.ok(start > 0, 'AGENTS.md has no 标注样本 exception');
  const end = doc.indexOf('\n## ', start);
  return doc.slice(start, end < 0 ? undefined : end);
}

test('AGENTS.md has the deliberate exception for annotated samples, naming its runner, flags and the three groups', () => {
  const section = annotatedSamplesSection(agents);
  assert.match(section, /标注样本/);
  assert.match(section, /idea-loop\/evals\/<skill>\/cases\//);
  assert.match(section, /retro-replay\.mjs/);
  assert.match(section, /--cases-root/);
  assert.match(section, /annotations\.md/);
  assert.match(section, /不打分/);
  assert.match(section, /evidence/);
  assert.match(section, /to-spec/);
  assert.match(section, /#451/);
  assert.match(section, /#452/);
});

test('the exception notes that cross-repo pr samples need --repo pointed at the target project', () => {
  const section = annotatedSamplesSection(agents);
  assert.match(section, /`pr`/);
  assert.match(section, /--repo/);
});
