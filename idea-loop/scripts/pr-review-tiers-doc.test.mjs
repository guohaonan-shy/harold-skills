/**
 * Tripwire — pr-review picks a tier (light / heavy) every round and says so.
 *
 * run-a-round.md has the tier rules (the human's word first, then two light rounds with fixes, UI walkthrough,
 * first round by the whole diff, later rounds by the fix) and the light tier's command (`light` prompt,
 * `--effort medium --timeout 10m`) next to the heavy one; review-report.md opens a review report with the tier
 * and one reason; review-loop.md says what the entry marker's `tier` field is. Env overrides
 * (PR_REVIEW_ROUND_REF, PR_REVIEW_REPORT_REF, PR_REVIEW_LOOP_REF) let the checks run against the old text.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const refs = join(dirname(fileURLToPath(import.meta.url)), '..', 'skills', 'engineering', 'pr-review', 'references');
const read = (envName, name) => readFileSync(process.env[envName] || join(refs, name), 'utf8');
const runARound = read('PR_REVIEW_ROUND_REF', 'run-a-round.md');
const report = read('PR_REVIEW_REPORT_REF', 'review-report.md');
const loop = read('PR_REVIEW_LOOP_REF', 'review-loop.md');

/** The text under a heading up to the next heading of the same or a higher level. */
function section(doc, title) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => /^#{1,6} /.test(l) && l.replace(/^#+ /, '').startsWith(title));
  assert.ok(start >= 0, `no heading starting "${title}"`);
  const level = lines[start].match(/^#+/)[0].length;
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => {
    const m = l.match(/^(#+) /);
    return m && m[1].length <= level;
  });
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

test('run-a-round.md picks the tier in order: the human first, then two light rounds with fixes, UI, round 1 by the whole diff, later rounds by the fix', () => {
  const rules = section(runARound, '判档');
  const order = ['走重档', '"tier":"light"', '设计产物', '第 1 轮', '第 2 轮起'].map((w) => rules.indexOf(w));
  assert.ok(order.every((i) => i >= 0), `a tier rule is missing: ${JSON.stringify(order)}`);
  assert.deepEqual([...order].sort((a, b) => a - b), order, 'the tier rules are out of order');
  assert.match(rules, /优先级最高/);
  assert.match(rules, /拿不准一律重档/);
  assert.match(rules, /排除清单/);
  assert.match(rules, /夜间模式/);
});

test('run-a-round.md has the light tier command next to the heavy one', () => {
  const light = section(runARound, '轻档');
  assert.match(light, /dyna agent review prompt light /);
  assert.match(light, /dyna agent review run --exclude-provider self --effort medium --timeout 10m /);
  assert.match(light, /"spec": \[\.\.\.\], "standards": \[\.\.\.\]/);
  const heavy = section(runARound, '重档');
  assert.equal(heavy.split('--effort high').length - 1, 2, 'the heavy tier still runs two high-effort processes');
});

test('review-report.md opens a review report with the tier and one reason for it', () => {
  assert.match(report, /\| 开头一句 \|[^\n]*档位[^\n]*判档理由/);
  assert.match(report, /\*\*档位\*\*[^\n]*<轻档 \/ 重档>[^\n]*判档理由/);
});

test('review-loop.md says what the marker\'s tier field is: light or heavy, unset means heavy', () => {
  assert.match(loop, /idea-loop-entry \{"kind":"review","round":1,"tier":"light"\}/);
  assert.match(loop, /`tier`[^\n]*`"light"`[^\n]*`"heavy"`[^\n]*没写的旧条目算重档/);
});
