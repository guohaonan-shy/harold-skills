/**
 * Tripwire — the old issue model must not come back (spec issue-model, ticket 05).
 *
 * Before: a spec carried its own `status` (草稿 … 完成) written by `spec-status.mjs`, an issue carried one of
 * eight Chinese `status:*` labels, and a cloud scheduled task ("整合") hung issues that touched the same place
 * under a root issue. Now an issue's status is the only state (backlog / triage / in-design / todo /
 * in-progress / in-review / done / canceled), a spec is a document read by `dyna spec`, and nothing groups issues.
 *
 * 1. Every text file of the plugin is scanned: no `spec-status`, none of the eight old state names, no
 *    "整合" / consolidation, and the consolidation prompt file is gone. Exempt: `*.test.mjs` (they assert
 *    the absence) and the `prompt` field of a retro replay case (it records what a human typed back then).
 * 2. setup no longer installs the consolidation task, and asks whether the team uses triage.
 * 3. dreaming / adr-reconciler judge "spec is done" by its issues being closed, not by a spec status.
 * 4. wiki-conventions has no `status` at all (only ADRs carry one, described where they are written).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative, basename } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

// The eight states of an issue now (`States` in dyna/internal/issues/state.go); 设计中 became in-design.
const STATES = ['backlog', 'triage', 'in-design', 'todo', 'in-progress', 'in-review', 'done', 'canceled'];
const OLD_STATES = ['待验证', '验证中', '审核中', '待设计', '设计中', '待实现', '实现中', '搁置'];
// Ordinary words that merely contain a state name.
const NOT_A_STATE = ['实现中途', '无，待验证', '风险与待验证'];

const SKIP_DIRS = new Set(['node_modules', '.git']);
const TEXT = /\.(md|mjs|js|json|ya?ml|txt|html|sh|excalidraw|svg)$/;

function files(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (SKIP_DIRS.has(name)) continue;
    const p = join(dir, name);
    if (statSync(p).isDirectory()) files(p, out);
    else if (TEXT.test(name)) out.push(p);
  }
  return out;
}

/** The text of a file to scan; undefined when the file is exempt. */
function scanned(f) {
  const rel = relative(pluginRoot, f).split('\\').join('/');
  if (f.endsWith('.test.mjs')) return undefined;
  const text = readFileSync(f, 'utf8');
  if (/^evals\/retro\/cases\/[^/]+\/case\.json$/.test(rel)) {
    const { prompt, ...rest } = JSON.parse(text); // the prompt is what a human typed back then
    return JSON.stringify(rest);
  }
  return text;
}

const all = files(pluginRoot)
  .map((f) => ({ f, rel: relative(pluginRoot, f), text: scanned(f) }))
  .filter((x) => x.text !== undefined);

const hits = (re) => all.filter((x) => re.test(x.text)).map((x) => x.rel);

test('no file of the plugin mentions spec-status', () => {
  assert.deepEqual(hits(/spec-status/), []);
  assert.ok(!existsSync(join(pluginRoot, 'scripts', 'spec-status.mjs')));
  assert.ok(!existsSync(join(pluginRoot, 'skills', 'engineering', 'spec-status')));
});

test('no file of the plugin names one of the eight old states', () => {
  const found = [];
  for (const x of all) {
    let t = x.text;
    for (const w of NOT_A_STATE) t = t.split(w).join('');
    for (const old of OLD_STATES) if (t.includes(old)) found.push(`${x.rel}: ${old}`);
  }
  assert.deepEqual(found, []);
});

test('the issues skill and both platform references carry all eight states and the one the old 设计中 became', () => {
  const dir = ['skills', 'engineering', 'issues'];
  const md = read(...dir, 'SKILL.md');
  for (const s of STATES) assert.match(md, new RegExp(`\\| ${s} \\|`), `the issues skill has no row for ${s}`);
  assert.match(read(...dir, 'references', 'github.md'), /`status:in-design`/);
  assert.match(read(...dir, 'references', 'linear.md'), /in-design/);
  assert.match(read('skills', 'engineering', 'setup', 'references', 'issue-tracker.md'), /\| in-design \| `status:in-design` \|/);
  assert.match(read('skills', 'engineering', 'setup', 'references', 'issue-tracker-linear.md'), /\| in-design \|/);
});

test('no file of the plugin groups issues any more (整合 / consolidation) and the prompt file is gone', () => {
  // `consolidate-memory` is the desktop's memory skill that dreaming's memory pass says it does not call, not issue grouping
  assert.deepEqual(hits(/整合|[Cc]onsolidat(?!e-memory)/), []);
  assert.deepEqual(files(pluginRoot).filter((f) => /consolidation-prompt/.test(basename(f))), []);
});

// ---------- setup ----------

const setupDir = join(pluginRoot, 'skills', 'engineering', 'setup');
const skill = readFileSync(join(setupDir, 'SKILL.md'), 'utf8');
const body = skill.split(/^---\s*$/m).slice(2).join('---');

test('every references/ link in setup SKILL.md exists', () => {
  const links = [...skill.matchAll(/\]\((references\/[^)#]+)\)/g)].map((m) => m[1]);
  assert.ok(links.length > 0);
  for (const l of links) assert.ok(existsSync(join(setupDir, l)), `${l} is linked but missing`);
});

test('setup installs no cloud scheduled task', () => {
  assert.doesNotMatch(skill, /RemoteTrigger|7 \*\/6 \* \* \*|apps\/claude\/installations/);
});

test('setup asks whether the team uses triage and writes the answer into ISSUE_TRACKER.md', () => {
  const questions = readFileSync(join(setupDir, 'references', 'questions.md'), 'utf8');
  assert.match(questions, /triage/, 'questions.md has no triage question');
  assert.match(questions, /跳过/, 'the question says what skipping means');
  assert.match(body, /triage/, 'SKILL.md 写 does not say where the answer goes');
  assert.match(body, /ISSUE_TRACKER\.md/);
  const tpl = readFileSync(join(setupDir, 'references', 'issue-tracker.md'), 'utf8');
  assert.match(tpl, /^triage：用 \/ 跳过$/m, 'the template line the answer replaces');
});

test('setup reads specs through `dyna spec check` and migrates old labels through `dyna issues migrate`', () => {
  const survey = readFileSync(join(setupDir, 'references', 'survey.md'), 'utf8');
  assert.match(survey, /dyna spec check <docs>/);
  const tracker = readFileSync(join(setupDir, 'references', 'tracker-write.md'), 'utf8');
  assert.match(body, /tracker-write\.md/);
  assert.match(tracker, /dyna issues migrate <docs>/);
  assert.match(tracker, /--apply/);
});

// ---------- dreaming / adr-reconciler ----------

test('dreaming and adr-reconciler judge a spec done by its issues being closed', () => {
  const dir = join('skills', 'productivity', 'dreaming', 'references');
  const reconcile = read(dir, 'docs-reconcile.md');
  const missed = read(dir, 'missed-archive.md');
  const agent = read('agents', 'adr-reconciler.md');
  assert.match(reconcile, /issues:/, 'docs-reconcile.md reads the issues a spec lists');
  assert.match(reconcile, /全(都)?关/);
  assert.doesNotMatch(reconcile, /frontmatter[^\n]*`?status`?|spec 的 `?status`?/);
  assert.match(missed, /issues:/);
  assert.match(missed, /全(都)?关/);
  assert.doesNotMatch(missed, /`status`/);
  assert.match(agent, /idea-loop:issues|dyna spec/);
});

// ---------- wiki-conventions ----------

test('wiki-conventions has no status at all; a spec is judged by its issues (dreaming says so)', () => {
  const md = read('skills', 'productivity', 'wiki-conventions', 'SKILL.md').split(/^---\s*$/m).slice(2).join('---');
  assert.doesNotMatch(md, /status/, 'the wiki-conventions body mentions status again');
  assert.match(md, /issues:/);
  assert.match(md, /dyna spec/);
  // ADR is the only type with a status; its two values live where ADRs are written.
  const adr = read('skills', 'productivity', 'dreaming', 'references', 'adr.md');
  assert.match(adr, /只有 ADR 带/);
  assert.match(adr, /生效/);
  assert.match(adr, /已被取代（→ ADR-NNNN）/);
  assert.match(adr, /按小节取代/);
  const reconcile = read('skills', 'productivity', 'dreaming', 'references', 'docs-reconcile.md');
  assert.match(reconcile, /spec 自己没有状态/);
});
