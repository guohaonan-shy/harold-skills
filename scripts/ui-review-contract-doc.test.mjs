/**
 * Tripwire — the contract between idea-loop's pr-review and design-studio's ui-reviewer: the caller gives inputs and reads
 * `result.json`. Its shape and the four results are written in the agent's definition; pr-review's reference says what it
 * gives and how it converts what it gets. The two are in different plugins and neither may read the other's files, so
 * nothing else notices when one side renames a field.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(repoRoot, ...p), 'utf8');

const reviewer = read('design-studio', 'agents', 'ui-reviewer.md');
const caller = read('idea-loop', 'skills', 'engineering', 'pr-review', 'references', 'ui-walkthrough.md');
const merge = read('idea-loop', 'skills', 'engineering', 'pr-review', 'references', 'merge.md');
const round = read('idea-loop', 'skills', 'engineering', 'pr-review', 'references', 'run-a-round.md');

const RESULTS = ['pass', 'fail', 'incomplete', 'skipped'];

function shape() {
  const blocks = [...reviewer.matchAll(/```json\n([\s\S]*?)\n```/g)].map((m) => JSON.parse(m[1]));
  assert.equal(blocks.length, 1, 'ui-reviewer.md shows result.json once');
  return blocks[0];
}

function firstColumn(doc, heading) {
  const from = doc.indexOf(`\n## ${heading}`);
  assert.notEqual(from, -1, `no section ${heading}`);
  const next = doc.indexOf('\n## ', from + 1);
  return doc.slice(from, next === -1 ? undefined : next).split('\n').filter((l) => /^\| /.test(l)).slice(1).map((l) => l.split('|')[1].trim());
}

test('the definition gives the shape of result.json: its fields and the four results', () => {
  const s = shape();
  assert.deepEqual(Object.keys(s), ['mode', 'result', 'reason', 'reviewed', 'findings', 'advice', 'sweep', 'coverage', 'draft', 'files']);
  assert.deepEqual(Object.keys(s.findings[0]), ['kind', 'title', 'quote', 'now', 'impact', 'figure', 'options', 'recommend', 'locations']);
  assert.deepEqual(Object.keys(s.findings[0].options[0]), ['do', 'cost', 'rollback']);
  assert.deepEqual(Object.keys(s.coverage), ['walked', 'unreachable', 'human', 'notRun']);
  assert.deepEqual(s.result.split(' | '), RESULTS);
  for (const r of RESULTS) assert.match(reviewer, new RegExp(`^- \`${r}\`：`, 'm'), `what ${r} means is not written`);
});

test('pr-review converts every field of a finding, reads the coverage and the draft, and has a row for each of the four results', () => {
  const s = shape();
  // A finding's kind, and advice and sweep, come with the acceptance; the caller's side does not use them yet.
  const converted = Object.keys(s.findings[0]).filter((f) => f !== 'kind');
  for (const field of [...converted, 'no_screenshot', 'findings', 'coverage', 'draft', 'reason', 'result']) {
    assert.ok(caller.includes(`\`${field}\``), `ui-walkthrough.md does not say what to do with ${field}`);
  }
  for (const field of ['id', 'behavior', 'on_screen', 'decide']) assert.match(caller, new RegExp(`\`${field}\\b`), `the candidate's ${field} is not filled in`);
  assert.deepEqual(firstColumn(caller, '拿回什么').map((c) => c.replace(/`/g, '')), RESULTS);
  for (const r of RESULTS) assert.ok(merge.includes(`\`${r}\``), `merge.md has no branch for ${r}`);
});

test('what pr-review gives is what ui-reviewer asks for, under the same names', () => {
  const asked = firstColumn(reviewer, '输入');
  const given = firstColumn(caller, '给什么');
  assert.deepEqual(given.filter((g) => !asked.includes(g)), [], 'pr-review gives something ui-reviewer does not ask for');
  for (const must of ['模式', '设计名', '项目目录', '代码目录', '输出目录', '图的前缀', '端口', '怎么起服务的说明文件']) {
    assert.ok(asked.includes(must), `ui-reviewer does not ask for ${must}`);
    assert.ok(given.includes(must), `pr-review does not give ${must}`);
  }
});

test('a result that is missing, unreadable or unknown counts as incomplete, and the shape is not spelled out on the calling side', () => {
  assert.match(caller, /没有这个文件、解析不了、`result` 不是这四个[^\n]*`incomplete`/);
  assert.doesNotMatch(caller, /```json/);
  for (const doc of [caller, merge, round]) assert.doesNotMatch(doc, /ui-findings\.json|failed\.json|status: (?:incomplete|failed|skipped)/);
});

test('without design-studio the walkthrough is incomplete and the merge stops until the human says to merge without archiving', () => {
  assert.match(caller, /`design-studio:`/);
  assert.match(caller, /未完成：没装 design-studio/);
  assert.match(caller, /没覆盖到的/);
  assert.match(merge, /不归档也合/);
});

test('nothing in the merge flow is left for a weekly dreaming to archive', () => {
  assert.doesNotMatch(merge, /漏归档/);
  assert.equal(merge.split('再跑一次归档').length - 1, 2, 'both places say: tell the human, run the archive again');
});
