/**
 * Tripwire — the contract between idea-loop's pr-review and design-studio's designer-master: the caller gives inputs and reads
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

const reviewer = read('design-studio', 'agents', 'designer-master.md');
const caller = read('idea-loop', 'skills', 'engineering', 'pr-review', 'references', 'ui-walkthrough.md');
const merge = read('idea-loop', 'skills', 'engineering', 'pr-review', 'references', 'merge.md');
const round = read('idea-loop', 'skills', 'engineering', 'pr-review', 'references', 'run-a-round.md');
const acceptance = read('design-studio', 'skills', 'check-acceptance', 'SKILL.md');

const RESULTS = ['pass', 'fail', 'incomplete', 'skipped'];

function shape() {
  const blocks = [...reviewer.matchAll(/```json\n([\s\S]*?)\n```/g)].map((m) => JSON.parse(m[1]));
  const resultBlocks = blocks.filter((b) => 'result' in b && 'findings' in b);
  assert.equal(resultBlocks.length, 1, 'designer-master.md shows result.json once');
  return resultBlocks[0];
}

function firstColumn(doc, heading) {
  const from = doc.indexOf(`\n## ${heading}`);
  assert.notEqual(from, -1, `no section ${heading}`);
  const next = doc.indexOf('\n## ', from + 1);
  return doc.slice(from, next === -1 ? undefined : next).split('\n').filter((l) => /^\| /.test(l)).slice(1).map((l) => l.split('|')[1].trim());
}

test('the definition gives the shape of result.json: its fields, updated kinds, and the four results', () => {
  const s = shape();
  assert.deepEqual(Object.keys(s), ['mode', 'result', 'reason', 'reviewed', 'findings', 'advice', 'sweep', 'coverage', 'draft', 'files']);
  assert.deepEqual(Object.keys(s.findings[0]), ['kind', 'title', 'quote', 'now', 'impact', 'figure', 'options', 'recommend', 'locations']);
  assert.deepEqual(Object.keys(s.findings[0].options[0]), ['do', 'cost', 'rollback']);
  assert.deepEqual(Object.keys(s.coverage), ['walked', 'unreachable', 'human', 'notRun']);
  assert.deepEqual(s.result.split(' | '), RESULTS);
  assert.match(s.findings[0].kind, /违背硬红线或明显偏离拍板方向/);
  assert.doesNotMatch(s.findings[0].kind, /跟定稿对不上/);
  for (const r of RESULTS) assert.ok(reviewer.includes(`\`${r}\``), `what ${r} means is not written`);
});

test('pr-review converts every field of a finding, says where advice, sweep and the coverage go, and has a row for each of the four results', () => {
  const s = shape();
  for (const field of [...Object.keys(s.findings[0]), 'no_screenshot', 'findings', 'advice', 'sweep', 'coverage', 'draft', 'reason', 'result']) {
    assert.ok(caller.includes(`\`${field}\``), `ui-walkthrough.md does not say what to do with ${field}`);
  }
  for (const field of ['id', 'behavior', 'on_screen', 'decide']) assert.match(caller, new RegExp(`\`${field}\\b`), `the candidate's ${field} is not filled in`);
  assert.match(caller, /design-studio:designer-master/);
  assert.match(caller, /违背硬红线或明显偏离拍板方向/);
  assert.doesNotMatch(caller, /ui-reviewer|跟定稿对不上/);
  assert.deepEqual(firstColumn(caller, '拿回什么').map((c) => c.replace(/`/g, '')), RESULTS);
  for (const r of RESULTS) assert.ok(merge.includes(`\`${r}\``), `merge.md has no branch for ${r}`);
});

test('what pr-review gives is what designer-master asks for, under the same names', () => {
  // The acceptance asks for three more than the agent's own table (tier, last round's result, where screenshots go).
  const asked = [...firstColumn(reviewer, '输入'), ...firstColumn(acceptance, '输入')];
  const given = firstColumn(caller, '给什么');
  assert.deepEqual(given.filter((g) => !asked.some((a) => a.startsWith(g))), [], 'pr-review gives something designer-master does not ask for');
  for (const must of ['档位', '上一轮的结果文件']) assert.ok(given.includes(must), `pr-review does not give ${must}`);
  for (const must of ['模式', '设计名', '项目目录', '代码目录', '输出目录', '图的前缀', '端口', '怎么起服务的说明文件']) {
    assert.ok(asked.includes(must), `designer-master does not ask for ${must}`);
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

test('nothing in the merge flow is left for a weekly dreaming to archive; what nobody catches the weekly design sweep fills in', () => {
  assert.doesNotMatch(merge, /漏归档/);
  assert.doesNotMatch(merge, /dreaming[^\n]{0,40}(?:补|档案)/);
  assert.match(merge, /每周设计清扫/);
  assert.equal(merge.split('再跑一次归档').length - 1, 2, 'both places say: tell the human, run the archive again');
});
