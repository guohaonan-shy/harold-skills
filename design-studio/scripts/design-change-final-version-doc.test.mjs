/**
 * Tripwire — a post-sign-off reference board update that is revised still hands back the final version `v<终>`,
 * not a numbered attempt, and leaves showing, committing and code changes to the caller.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const sync = read('skills', 'design-overall', 'references', 'design-change.md');

function section(doc, title) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

test('design-change: what it hands back and records is the final version v<终>, not a numbered attempt', () => {
  for (const title of ['交回调用方', '人定之后']) assert.doesNotMatch(section(sync, title), /v<N\+\d+>/, 'a specific attempt is pinned');
  assert.match(section(sync, '人定之后'), /`v<终>`/);
});

test('design-change: hands back four items, and leaves showing, committing and code to the caller', () => {
  const back = section(sync, '交回调用方');
  for (const item of ['改了哪几格', '最终版本', '人的原话', '改了的文件']) assert.match(back, new RegExp(`\\*\\*${item}\\*\\*`), item);
  assert.match(sync, /怎么摆给人、提交、代码怎么跟上，归调用方/);
  assert.doesNotMatch(sync, /`commit`|docs\(design\)|\[ \] 设计变更|验收标准末尾|派实现者/);
});

test('design-change: defines which version is final', () => {
  assert.match(sync, /\*\*终版\*\*写作 `v<终>`/);
});
