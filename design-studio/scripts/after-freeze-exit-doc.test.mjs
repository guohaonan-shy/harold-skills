/**
 * Tripwire — what the session says after a design freeze depends on the kind of session, and every pointer it gives exists.
 *
 * Spec refine-judge-advisor, ticket 07. History: after refine froze and committed, the line told an issue session to
 * "move on to the implementation stage" (a section of issue-session that does not exist) and listed "call to-ticket
 * yourself" as an option; a triage session followed it and cut ten tickets while the issue stayed in triage. What stays:
 * after-freeze.md splits the line by session type (triage → issue-session's 「交给调度」, todo → 「实现」, outside an issue
 * session → the human decides), no skill points at a section that issue-session lacks, and to-ticket stops when it is
 * called inside an issue session whose issue is still in triage. The last two are idea-loop's side, tested there.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const afterFreeze = read('skills', 'uiux-design', 'references', 'after-freeze.md');

function* walk(dir) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) yield* walk(p);
    else if (/\.(md|mjs|json)$/.test(name)) yield p;
  }
}

test('after-freeze.md splits what it tells the human by session type', () => {
  const told = afterFreeze.slice(afterFreeze.indexOf('告诉人：设计已冻结'), afterFreeze.indexOf('## 三种情形'));
  assert.match(told, /triage 会话[\s\S]*交给调度[\s\S]*不切工单/, 'triage session → 「交给调度」, no tickets');
  assert.match(told, /todo 会话[\s\S]*「实现」[\s\S]*draft PR[\s\S]*再切工单/, 'todo session → 「实现」, draft PR before tickets');
  assert.match(told, /不在 issue 会话里[\s\S]*由人定/, 'outside an issue session the human decides');
});

test('after-freeze.md no longer offers "call to-ticket yourself"', () => {
  assert.ok(!/自己调\s*`?idea-loop:to-ticket/.test(afterFreeze));
  assert.ok(!/to-ticket/.test(afterFreeze.slice(0, afterFreeze.indexOf('## 三种情形'))), 'the after-freeze line does not hand the human to-ticket');
});

test('nothing in the plugin points at the issue-session section 「换阶段」, which does not exist', () => {
  for (const f of [...walk(join(pluginRoot, 'skills')), ...walk(join(pluginRoot, 'agents'))]) {
    assert.ok(!read(f.slice(pluginRoot.length + 1)).includes('换阶段'), `${f} mentions 「换阶段」`);
  }
});
