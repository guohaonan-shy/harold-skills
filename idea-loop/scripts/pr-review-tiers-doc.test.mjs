/**
 * Tripwire — pr-review picks a tier (light / heavy) every round and says so.
 *
 * run-a-round.md has the tier rules (the human's word first, then two light rounds with fixes, UI walkthrough,
 * first round by the whole diff, later rounds by the fix) and the light tier's command (`light` prompt,
 * `--tier t2 --exclude-provider self --timeout 10m`) next to the heavy one (`--tier t3 --exclude-provider self`,
 * without hardcoded `--effort`); review-report.md opens a review report with the tier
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

test('run-a-round.md has the light tier command next to the heavy one, aligned with dyna agent review run --tier', () => {
  const light = section(runARound, '轻档');
  assert.match(light, /dyna agent review prompt light /);
  assert.match(light, /dyna agent review run --tier t2 --exclude-provider self --timeout 10m /);
  assert.doesNotMatch(light, /dyna agent review run [^\n]*--effort\b/, 'light command template must not hardcode --effort');
  assert.match(light, /"spec": \[\.\.\.\], "standards": \[\.\.\.\]/);
  const heavy = section(runARound, '重档');
  const heavyCmds = heavy.match(/dyna agent review run --tier t3 --exclude-provider self /g) ?? [];
  assert.equal(heavyCmds.length, 2, 'the heavy tier runs two --tier t3 processes');
  assert.doesNotMatch(heavy, /dyna agent review run [^\n]*--effort\b/, 'heavy command templates must not hardcode --effort');

  const registryPath = join(refs, '..', '..', '..', '..', '..', 'dyna', 'registry', 'current.json');
  const registry = JSON.parse(readFileSync(registryPath, 'utf8'));
  const reviewRun = registry.commands.find((c) => c.command === 'agent review run');
  assert.ok(reviewRun, 'dyna registry must include agent review run');
  assert.ok(reviewRun.args.some((a) => a.kind === 'flag' && a.name === 'tier'), 'agent review run must expose --tier');
});

test('review-report.md opens a review report with the tier and one reason for it', () => {
  assert.match(report, /\| 开头一句 \|[^\n]*档位[^\n]*判档理由/);
  assert.match(report, /\*\*档位\*\*[^\n]*<轻档 \/ 重档>[^\n]*判档理由/);
});

test('review-loop.md says what the marker\'s tier field is: light or heavy, unset means heavy', () => {
  assert.match(loop, /idea-loop-entry \{"kind":"review","round":1,"tier":"light"\}/);
  assert.match(loop, /`tier`[^\n]*`"light"`[^\n]*`"heavy"`[^\n]*没写的旧条目算重档/);
});

test('review-standards.md and the README describe both tiers: heavy isolates the axes, light runs one process Spec then Standards, both report apart', () => {
  const standards = read('PR_REVIEW_STANDARDS_REF', 'review-standards.md');
  const opening = standards.split('\n## ')[0];
  assert.match(opening, /重档[^\n]*两个[^\n]*进程[^\n]*彼此看不到/);
  assert.match(opening, /轻档[^\n]*一个进程[^\n]*先审 Spec 再审 Standards/);
  assert.match(opening, /分开汇报/);
  const readme = readFileSync(process.env.IDEA_LOOP_README_REF || join(refs, '..', '..', '..', '..', 'README.md'), 'utf8');
  const axes = readme.slice(readme.indexOf('**Two axes, reported apart**'), readme.indexOf('**What the agents settle themselves'));
  assert.match(axes, /heavy tier[^.]*own question/);
  assert.match(axes, /light tier[^.]*one process[^.]*Spec[^.]*then[^.]*Standards/);
});
