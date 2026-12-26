/**
 * Guard — the repo's AGENTS.md keeps its route regression trigger summary aligned with
 * `SelectByChange` (new or changed route cases also run) and carries no dead pointer to
 * nonexistent `conventions.md` files.
 *
 * ROOT_AGENTS_MD points the test at another copy of the file.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const file = process.env.ROOT_AGENTS_MD ?? join(dirname(fileURLToPath(import.meta.url)), '..', 'AGENTS.md');
const doc = readFileSync(file, 'utf8');

function routeRegressionLine(text) {
  const line = text.split('\n').find((l) => l.includes('dyna eval route --changed'));
  assert.ok(line, 'AGENTS.md has no dyna eval route --changed line');
  return line;
}

test('AGENTS.md carries no dead conventions.md pointers', () => {
  assert.doesNotMatch(doc, /conventions\.md/);
});

test('AGENTS.md route regression summary notes that added or changed route cases also run', () => {
  const line = routeRegressionLine(doc);
  assert.match(line, /新增或改动的(?:路由)?用例/);
  assert.match(line, /未命中 skill 与用例改动时零花费退出 0|均未命中时零花费退出 0/);
  assert.doesNotMatch(line, /没碰 skill 零花费退出 0/);
  assert.match(line, /dyna eval route --help/);
});
