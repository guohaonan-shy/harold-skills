/**
 * Tripwire — implement and pr-review keep one sentence each about a design change and point at design-studio's
 * design-change-sync, which says which version of the canvas counts; neither pins a version or restates its cell.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

// implement's 「设计变更」 section is a pointer; the paragraph itself lives in its own reference
const implement = read('skills', 'engineering', 'implement', 'SKILL.md');
const implementDesignChange = read('skills', 'engineering', 'implement', 'references', 'design-change.md');
const prReview = read('skills', 'engineering', 'pr-review', 'SKILL.md');
const prReviewDesignChange = read('skills', 'engineering', 'pr-review', 'references', 'design-change.md');

function section(doc, title) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

// implement and pr-review keep one sentence each and point at the single source for the cell text; the paragraph
// itself lives in each skill's own references/design-change.md.
for (const [name, doc] of [['implement', implement], ['pr-review', prReview]]) {
  test(`${name}: the design-change section points at design-change-sync and does not restate the cell`, () => {
    const text = section(doc, '设计变更') + '\n' + (name === 'implement' ? implementDesignChange : prReviewDesignChange);
    assert.match(text, /design-studio:design-change-sync/, `${name} does not call design-change-sync`);
    assert.doesNotMatch(text, /v<N\+\d+>/, 'the section pins a specific attempt');
    assert.doesNotMatch(text, /canvas\/v<终>\.html/, 'the cell text lives only in design-change-sync');
  });
}
