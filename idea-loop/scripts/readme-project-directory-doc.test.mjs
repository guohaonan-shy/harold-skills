// The plugin README describes the design handoff the way the skills do: design process files sit under the project directory
// (`<项目目录>/docs/design/tmp/<spec-slug>/`), not under "the worktree root".
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const readme = readFileSync(join(dirname(fileURLToPath(import.meta.url)), '..', 'README.md'), 'utf8');
const row = (cmd) => readme.split('\n').find((l) => l.startsWith(`| \`${cmd}\``)) ?? '';

test('README: design-overall keeps its files under the project directory, not the worktree root', () => {
  const refine = row('design-studio:design-overall');
  assert.ok(refine, 'a design-overall row');
  assert.match(refine, /under the project directory in home/);
  assert.match(refine, /<project directory>\/docs\/design\/tmp\/<spec-slug>\//);
  assert.doesNotMatch(refine, /worktree root|git rev-parse --show-toplevel/);
});

test('README: the pr-review design check names the project directory', () => {
  const review = row('/idea-loop:pr-review');
  assert.ok(review, 'a pr-review row');
  assert.match(review, /project directory's `docs\/design\/tmp\/<spec-slug>\/` holds design output/);
  assert.doesNotMatch(review, /the local `docs\/design\/tmp\/`/);
});
