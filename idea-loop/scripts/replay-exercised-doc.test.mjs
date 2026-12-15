/**
 * Doc test — what the replay documents say about the check "did the post-change run use the change" and about running
 * replays through `dyna eval`.
 *
 * The check itself (Read / Skill / Agent / sub-agent hits, n/a, not-exercised) is tested in `dyna/internal/eval/`;
 * this reads the documents around it and catches a sentence being dropped.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

// a Bash wildcard path that points at a changed file counts as a read
test('README says a Bash wildcard path that points at a changed file counts as reading it', () => {
  assert.match(read('README.md'), /its path relative to the project, or a wildcard path that points at it/);
});

test('README: the check, its outcome and the exit code are written down', () => {
  const readme = read('README.md');
  assert.match(readme, /checks that the post-change run used\s+the change/);
  assert.match(readme, /`not-exercised`/);
  assert.match(readme, /用例没测到改动/);
});

test('README: the runner lives inside dyna and needs an up-to-date dyna to run replays', () => {
  const readme = read('README.md');
  const sentence = readme.split('\n\n').find((p) => p.includes('The runner lives inside `dyna`'));
  assert.ok(sentence, 'the paragraph that says the runner lives inside dyna');
  assert.match(sentence, /dyna eval replay/);
  assert.match(sentence, /dyna self upgrade/);
  assert.match(sentence, /cannot run a replay at all/);
});

test('setup\'s runner step says dyna eval runs sessions and the Codex judge inside dyna, so dyna has to be installed', () => {
  const step = read('skills', 'engineering', 'setup', 'references', 'replay-runner.md');
  assert.match(step, /dyna eval --help/);
  assert.match(step, /`dyna eval` 起会话与请 Codex 当评委都在 `dyna` 内完成/);
  assert.doesNotMatch(step, /Codex 查找脚本/);
});

// the rule-ticket steps live in implement's references/rule-tickets.md; the implementer reads it behind a pointer.
test('implement\'s replay-result.md and the implementer\'s rule-tickets.md both treat 「用例没测到改动」 as not a pass', () => {
  assert.match(read('skills', 'engineering', 'implement', 'references', 'replay-result.md'), /用例没测到改动/);
  assert.match(read('skills', 'engineering', 'implement', 'references', 'rule-tickets.md'), /「用例没测到改动」[^。]*也不算过/);
});
