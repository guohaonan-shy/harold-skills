/**
 * Tripwire — a design change that the judge sends back and the designer redoes still commits the
 * version the judge passed, not the first one the designer produced.
 *
 * design-change-sync numbers the first attempt v<N+1>, the redo v<N+2>; writing "v<N+1>" into what it hands back
 * or records would pin the rejected one. Those places name the final version, v<终>. It hands back five things and
 * stops there: showing them to the human, committing and dispatching the code are the caller's.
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

test('design-change-sync: what it hands back and records is the final version, not a numbered attempt', () => {
  for (const title of ['评委给意见，人定', '人定之后']) assert.doesNotMatch(section(sync, title), /v<N\+\d+>/, 'a specific attempt is pinned');
  assert.match(section(sync, '人定之后'), /「画布版本」写 `v<终>`/);
});

test('design-change-sync: hands back five things, and leaves showing, committing and the code to the caller', () => {
  const back = section(sync, '评委给意见，人定');
  for (const item of ['改了哪几格', '最终版本', '人的原话', '评委意见', '改了的文件']) assert.match(back, new RegExp(`\\*\\*${item}\\*\\*`), item);
  assert.match(sync, /怎么摆给人、提交、代码怎么跟上，归调用方/);
  assert.doesNotMatch(sync, /`commit`|docs\(design\)|\[ \] 设计变更|验收标准末尾|派实现者/);
});

test('design-change-sync: defines which version is final', () => {
  assert.match(sync, /v<终>[^\n]*(通过|评委)/);
});
