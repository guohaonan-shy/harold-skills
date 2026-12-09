/**
 * The route runner (idea-loop/evals/route/route.mjs): given what a session loaded, is the route right? Which cases does a diff select?
 *
 * The runner starts `claude -p` sessions (this plugin only, a few turns each). They cost money, so what it decides is a pure function
 * tested here, and the flow around them (the cases a diff picks, the rerun, the budget, the same content, the limits a session is given)
 * is tested end to end against a fake `claude` that loads the skills a plan says and prints them as stream-json.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { dynaBinary } from './dyna-test-bin.mjs';
import {
  MAX_TURNS, MODEL_ENV, changeOfSkills, changedCaseNames, descriptionOf, failureLines, judgeRoute, loadOrder, loadedSkills, managedSettingsFile, modelKey, modelsRan, readRouteCases, routeProblems, selectByChange, unknownSkills, validateRouteCase,
} from '../evals/route/route.mjs';

const ROUTE = join(dirname(fileURLToPath(import.meta.url)), '..', 'evals', 'route', 'route.mjs');

const goodCase = () => ({
  commit: 'a1b2c3d',
  prompt: '我有个想法，帮我拷问一下，把暗中的假设问出来',
  expect_skills: ['idea-loop:grill'],
  forbid_skills: ['idea-loop:to-spec'],
  synthetic_basis: 'grill 的 description：人要拷问自己的想法',
});

// ---------------------------------------------------------------------------------------------
// the case format
// ---------------------------------------------------------------------------------------------

test('a complete case has no problems; a case that names a project, a home commit, references and a smaller turn limit still has none', () => {
  assert.deepEqual(validateRouteCase(goodCase()), []);
  const c = { ...goodCase(), repo: 'tofelair', home_commit: 'abcdef1', expect_references: ['skills/productivity/grill/references/x.md'], known_fail: 12, max_turns: 3, synthetic_basis: undefined, source: '2026-12-01 的 grill 会话' };
  delete c.synthetic_basis;
  assert.deepEqual(validateRouteCase(c), []);
});

test('a prompt that starts with a slash command is a format error: a slash command is not routed', () => {
  for (const prompt of ['/idea-loop:grill 我的想法', '  /grill x']) {
    const p = validateRouteCase({ ...goodCase(), prompt });
    assert.equal(p.length, 1, prompt);
    assert.equal(p[0].field, 'prompt');
    assert.match(p[0].message, /斜杠命令/);
  }
  assert.deepEqual(validateRouteCase({ ...goodCase(), prompt: '看一下 /tmp/x 这个路径' }), [], 'a slash later in the sentence is fine');
});

test('a prompt with a word that tells the session it is a test is a format error, as for a replay case', () => {
  for (const word of ['回放', 'eval', 'judge', '评测']) {
    const p = validateRouteCase({ ...goodCase(), prompt: `这是一次 ${word}：帮我拷问` });
    assert.ok(p.some((x) => x.field === 'prompt' && x.message.includes(word)), word);
  }
});

test('expect_skills is required, a skill cannot be expected and forbidden, and the source is exactly one of source / synthetic_basis', () => {
  const { expect_skills, ...noExpect } = goodCase();
  assert.ok(validateRouteCase(noExpect).some((p) => p.field === 'expect_skills'));
  assert.ok(validateRouteCase({ ...goodCase(), expect_skills: [] }).some((p) => p.field === 'expect_skills'));
  assert.ok(validateRouteCase({ ...goodCase(), forbid_skills: ['idea-loop:grill'] }).some((p) => p.field === 'forbid_skills' && /同时在 expect_skills/.test(p.message)));
  assert.ok(validateRouteCase({ ...goodCase(), source: '某会话' }).some((p) => p.field === 'synthetic_basis' && /冲突/.test(p.message)));
  const { synthetic_basis, ...neither } = goodCase();
  assert.ok(validateRouteCase(neither).some((p) => p.field === 'source' && /二选一/.test(p.message)));
});

test('known_fail is an issue number, max_turns is 1 to 6, a bad commit and a misspelled field are named', () => {
  assert.ok(validateRouteCase({ ...goodCase(), known_fail: 'x' }).some((p) => p.field === 'known_fail'));
  assert.ok(validateRouteCase({ ...goodCase(), known_fail: 0 }).some((p) => p.field === 'known_fail'));
  assert.ok(validateRouteCase({ ...goodCase(), max_turns: MAX_TURNS + 1 }).some((p) => p.field === 'max_turns'));
  assert.ok(validateRouteCase({ ...goodCase(), commit: 'zzz' }).some((p) => p.field === 'commit'));
  assert.ok(validateRouteCase({ ...goodCase(), expect_skill: ['x'] }).some((p) => p.field === 'expect_skill' && /没有 expect_skill 这个字段/.test(p.message)));
  assert.ok(validateRouteCase({ ...goodCase(), expect_references: ['/abs/x.md'] }).some((p) => p.field === 'expect_references'));
});

// ---------------------------------------------------------------------------------------------
// judging
// ---------------------------------------------------------------------------------------------

test('a route passes when every expected skill and reference is there and no forbidden skill is', () => {
  const c = { ...goodCase(), expect_references: ['skills/productivity/grill/references/x.md'] };
  const ok = judgeRoute(c, { loaded: ['idea-loop:grill'], pluginFiles: { 'skills/productivity/grill/references/x.md': 1 } });
  assert.equal(ok.pass, true);
  const noRef = judgeRoute(c, { loaded: ['idea-loop:grill'], pluginFiles: {} });
  assert.equal(noRef.pass, false);
  assert.deepEqual(noRef.missingReferences, ['skills/productivity/grill/references/x.md']);
});

test('a failure says what was missing, what was too much and everything that was loaded, next to the sentence', () => {
  const j = judgeRoute(goodCase(), { loaded: ['idea-loop:to-spec', 'idea-loop:issues'] });
  assert.equal(j.pass, false);
  assert.deepEqual(j.missingSkills, ['idea-loop:grill']);
  assert.deepEqual(j.extraSkills, ['idea-loop:to-spec']);
  const text = failureLines(goodCase(), j).join('\n');
  assert.ok(text.includes(goodCase().prompt));
  assert.match(text, /缺了：idea-loop:grill/);
  assert.match(text, /多了：idea-loop:to-spec/);
  assert.match(text, /实际加载了：idea-loop:to-spec、idea-loop:issues/);
  assert.match(failureLines(goodCase(), judgeRoute(goodCase(), { loaded: [] })).join('\n'), /没有加载任何 skill/);
});

test('a forbidden skill counts only when it was loaded before the first expected one; with no expected one loaded, anywhere', () => {
  const judge = (order) => judgeRoute(goodCase(), { loaded: [...new Set(order)].sort(), order });
  const before = judge(['idea-loop:to-spec', 'idea-loop:grill']);
  assert.equal(before.pass, false);
  assert.deepEqual(before.extraSkills, ['idea-loop:to-spec']);
  assert.match(failureLines(goodCase(), before).join('\n'), /多了：idea-loop:to-spec（不该加载，在期望的 skill 之前加载了）/);
  assert.match(failureLines(goodCase(), before).join('\n'), /加载的先后：idea-loop:to-spec → idea-loop:grill/);

  const after = judge(['idea-loop:grill', 'idea-loop:to-spec', 'idea-loop:grill']);
  assert.equal(after.pass, true, 'the expected skill calling the forbidden one afterwards is no failure');
  assert.deepEqual(after.extraSkills, []);

  const none = judge(['idea-loop:issues', 'idea-loop:to-spec']);
  assert.equal(none.pass, false);
  assert.deepEqual(none.missingSkills, ['idea-loop:grill']);
  assert.deepEqual(none.extraSkills, ['idea-loop:to-spec']);
  assert.match(failureLines(goodCase(), none).join('\n'), /多了：idea-loop:to-spec（不该加载，加载了）/);

  const twoExpected = { ...goodCase(), expect_skills: ['idea-loop:grill', 'idea-loop:retro'] };
  const secondFirst = judgeRoute(twoExpected, { loaded: ['idea-loop:grill', 'idea-loop:retro', 'idea-loop:to-spec'], order: ['idea-loop:retro', 'idea-loop:to-spec', 'idea-loop:grill'] });
  assert.equal(secondFirst.pass, true, 'the first of any expected skill is the line, not the first one listed');
});

test('a bare skill name the session used is read as the one listed skill that ends with it; an ambiguous one stays as it is', () => {
  const available = ['idea-loop:grill', 'idea-loop:retro', 'other:retro'];
  assert.deepEqual(loadedSkills(['grill', 'idea-loop:retro'], available), ['idea-loop:grill', 'idea-loop:retro']);
  assert.deepEqual(loadedSkills(['retro'], available), ['retro']);
  assert.deepEqual(loadOrder(['retro', 'grill', 'idea-loop:retro', 'grill'], available), ['retro', 'idea-loop:grill', 'idea-loop:retro', 'idea-loop:grill']);
});

test('a name the case asks for that the skill list does not have is reported', () => {
  const c = { ...goodCase(), expect_skills: ['idea-loop:grill', 'idea-loop:nope'], forbid_skills: ['idea-loop:to-spec', 'idea-loop:gone'] };
  assert.deepEqual(unknownSkills(c, ['idea-loop:grill', 'idea-loop:to-spec']), ['idea-loop:nope', 'idea-loop:gone']);
});

// ---------------------------------------------------------------------------------------------
// which cases a diff selects
// ---------------------------------------------------------------------------------------------

const skillMd = (name, description, body = 'body') => `---\nname: ${name}\ndescription: ${description}\n---\n\n${body}\n`;

test('descriptionOf reads a one-line, a folded and a literal description, and squeezes the spaces', () => {
  assert.equal(descriptionOf(skillMd('a', '拷问式访谈  做 x')), '拷问式访谈 做 x');
  assert.equal(descriptionOf('---\nname: a\ndescription: >\n  第一行\n  第二行\nallowed-tools: Read\n---\nbody'), '> 第一行 第二行');
  assert.equal(descriptionOf('no frontmatter'), '');
});

/** A `read(path, side)` over two small trees. */
const trees = (base, work) => (path, side) => (side === 'base' ? base : work)[path] ?? null;

test('a skill whose reference changed is touched; the suite is not run whole', () => {
  const t = { 'skills/p/grill/SKILL.md': skillMd('grill', 'd'), 'skills/p/grill/references/x.md': 'a' };
  const out = changeOfSkills({ changes: [{ status: 'M', path: 'skills/p/grill/references/x.md' }], read: trees(t, { ...t, 'skills/p/grill/references/x.md': 'b' }), plugin: 'idea-loop' });
  assert.equal(out.all, false);
  assert.deepEqual([...out.touched], ['idea-loop:grill']);
});

test('a body-only change to a SKILL.md touches that skill; a description change runs the whole suite', () => {
  const base = { 'skills/p/grill/SKILL.md': skillMd('grill', 'd', 'old') };
  const body = changeOfSkills({ changes: [{ status: 'M', path: 'skills/p/grill/SKILL.md' }], read: trees(base, { 'skills/p/grill/SKILL.md': skillMd('grill', 'd', 'new') }), plugin: 'idea-loop' });
  assert.equal(body.all, false);
  assert.deepEqual([...body.touched], ['idea-loop:grill']);
  const desc = changeOfSkills({ changes: [{ status: 'M', path: 'skills/p/grill/SKILL.md' }], read: trees(base, { 'skills/p/grill/SKILL.md': skillMd('grill', 'd2', 'old') }), plugin: 'idea-loop' });
  assert.equal(desc.all, true);
  assert.match(desc.reason, /idea-loop:grill 的 description 变了/);
});

test('a skill added or deleted runs the whole suite; a file outside any skill touches nothing', () => {
  const added = changeOfSkills({ changes: [{ status: 'A', path: 'skills/p/new/SKILL.md' }], read: trees({}, { 'skills/p/new/SKILL.md': skillMd('new', 'd') }), plugin: 'idea-loop' });
  assert.equal(added.all, true);
  const deleted = changeOfSkills({ changes: [{ status: 'D', path: 'skills/p/old/SKILL.md' }], read: trees({ 'skills/p/old/SKILL.md': skillMd('old', 'd') }, {}), plugin: 'idea-loop' });
  assert.equal(deleted.all, true);
  const other = changeOfSkills({ changes: [{ status: 'M', path: 'skills/README.md' }, { status: 'M', path: 'agents/x.md' }], read: trees({}, {}), plugin: 'idea-loop' });
  assert.equal(other.all, false);
  assert.equal(other.touched.size, 0);
});

test('selectByChange: the whole suite, or the cases that expect a touched skill, or nothing', () => {
  const cases = [{ name: 'a', expect_skills: ['idea-loop:grill'] }, { name: 'b', expect_skills: ['idea-loop:retro', 'idea-loop:grill'] }, { name: 'c', expect_skills: ['idea-loop:retro'] }];
  assert.deepEqual(selectByChange(cases, { all: true, reason: 'x', touched: new Set() }).cases.map((c) => c.name), ['a', 'b', 'c']);
  assert.deepEqual(selectByChange(cases, { all: false, touched: new Set(['idea-loop:grill']) }).cases.map((c) => c.name), ['a', 'b']);
  assert.deepEqual(selectByChange(cases, { all: false, touched: new Set() }).cases, []);
});

test('selectByChange: the cases a diff added or changed are picked next to the cases of a touched skill, and the whole suite already holds them', () => {
  const cases = [{ name: 'a', expect_skills: ['idea-loop:grill'] }, { name: 'b', expect_skills: ['idea-loop:retro'] }, { name: 'c', expect_skills: ['idea-loop:to-spec'] }];
  const nothing = { all: false, touched: new Set() };
  assert.deepEqual(selectByChange(cases, nothing, ['c']).cases.map((c) => c.name), ['c'], 'a new case alone: only it');
  assert.match(selectByChange(cases, nothing, ['c']).why, /新增或改动的用例 c/);
  assert.deepEqual(selectByChange(cases, { all: false, touched: new Set(['idea-loop:grill']) }, ['c']).cases.map((c) => c.name), ['a', 'c'], 'a touched skill and a new case: both, in the suite\'s order');
  assert.deepEqual(selectByChange(cases, { all: false, touched: new Set(['idea-loop:retro']) }, ['b']).cases.map((c) => c.name), ['b'], 'the same case twice is one');
  assert.deepEqual(selectByChange(cases, { all: true, reason: 'x', touched: new Set() }, ['c']).cases.map((c) => c.name), ['a', 'b', 'c']);
  assert.deepEqual(selectByChange(cases, nothing, ['gone']).cases, [], 'a name that is no longer a case selects nothing');
  assert.deepEqual(selectByChange(cases, nothing).cases, [], 'the third argument is optional');
});

// ---------------------------------------------------------------------------------------------
// End to end with a fake `claude`.
//
// The fake plays one plan per session, in the order the sessions start (the last plan goes on repeating): FAKE_PLAN is a JSON file of
//   { skills: [..], reads: [plugin-relative paths], agent: bool (start an Agent, then hang), noInit: bool, cost: number }
// It prints the session's `init` event (the skill list is FAKE_SKILLS) and the tool calls of the plan as stream-json, and a result event.
// ---------------------------------------------------------------------------------------------

const FAKE = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
const log = process.env.FAKE_LOG;
const n = fs.existsSync(log) ? fs.readFileSync(log, 'utf8').split('\\n').filter(Boolean).length : 0;
fs.appendFileSync(log, 'session\\n');
fs.appendFileSync(log + '.json', JSON.stringify({ args, prompt, cwd: process.cwd(), files: fs.readdirSync(process.cwd()), pluginDir: pd, gh: process.env.GH_TOKEN ?? null }) + '\\n');
const plans = JSON.parse(fs.readFileSync(process.env.FAKE_PLAN, 'utf8'));
const plan = plans[Math.min(n, plans.length - 1)];
const emit = (o) => process.stdout.write(JSON.stringify(o) + '\\n');
if (plan.noInit) process.exit(1);
const skills = JSON.parse(process.env.FAKE_SKILLS);
emit({ type: 'system', subtype: 'init', session_id: 's' + n, cwd: process.cwd(), skills, plugins: [{ name: 'idea-loop', path: pd, source: 'idea-loop@inline', version: '0.0.0-test' }], model: 'fake' });
const call = (name, input) => emit({ type: 'assistant', parent_tool_use_id: null, message: { id: 'm' + Math.random(), model: process.env.FAKE_MODEL || 'claude-opus-5-5', usage: { input_tokens: 10, output_tokens: 5 }, content: [{ type: 'tool_use', id: 'u' + Math.random(), name, input }] } });
for (const s of plan.skills ?? []) call('Skill', { skill: s });
for (const r of plan.reads ?? []) call('Read', { file_path: path.join(pd, r) });
if (plan.agent) {
  call('Agent', { subagent_type: 'idea-loop:designer', prompt: 'x' });
  setInterval(() => {}, 1000);
} else {
  emit({ type: 'result', subtype: 'success', result: 'done', total_cost_usd: plan.cost ?? 0.25, num_turns: 1, duration_ms: 5, modelUsage: { fake: {} } });
}
`;

const SKILL_LIST = ['idea-loop:grill', 'idea-loop:to-spec', 'idea-loop:retro'];

const sh = (cwd, cmd, args) => spawnSync(cmd, args, { cwd, encoding: 'utf8' });
const g = (cwd, ...a) => sh(cwd, 'git', ['-c', 'user.name=t', '-c', 'user.email=t@example.invalid', ...a]);

/**
 * A repository with the plugin `idea-loop` (skills grill, to-spec, retro) at commit `base`, then the cases at HEAD. `cases` maps a case name to
 * what to override in `goodCase()` (a `repo` of another project needs `home`: the projects listed in home's AGENTS.md as `{name: path}`).
 */
function setup({ cases = { 'grill-a-plan': {} }, plan = [{ skills: ['idea-loop:grill'] }], home = {}, projectSettings = null } = {}) {
  const root = mkdtempSync(join(tmpdir(), 'route-e2e-'));
  const repo = join(root, 'repo');
  const put = (rel, text) => {
    mkdirSync(dirname(join(repo, rel)), { recursive: true });
    writeFileSync(join(repo, rel), text);
  };
  mkdirSync(repo);
  put('README.md', 'a project\n');
  if (projectSettings) put('.claude/settings.json', JSON.stringify(projectSettings));
  put('idea-loop/.claude-plugin/plugin.json', JSON.stringify({ name: 'idea-loop', version: '0.0.0' }));
  for (const s of ['grill', 'to-spec', 'retro']) put(`idea-loop/skills/productivity/${s}/SKILL.md`, skillMd(s, `${s} 的描述`));
  put('idea-loop/skills/productivity/grill/references/x.md', 'x\n');
  g(repo, 'init', '-q', '-b', 'main');
  g(repo, 'add', '-A');
  g(repo, 'commit', '-q', '-m', 'base');
  g(repo, 'tag', 'base');
  const commit = g(repo, 'rev-parse', 'HEAD').stdout.trim();
  for (const [name, over] of Object.entries(cases)) put(`idea-loop/evals/route/cases/${name}/case.json`, JSON.stringify({ ...goodCase(), commit, ...over }, null, 2));
  g(repo, 'add', '-A');
  g(repo, 'commit', '-q', '-m', 'cases');
  g(repo, 'tag', 'with-cases');
  const homeDir = join(root, 'home');
  mkdirSync(homeDir);
  writeFileSync(join(homeDir, 'AGENTS.md'), `# home\n\n## 项目\n\n${Object.entries(home).map(([n, p]) => `${n}（项目）: ${p}. Clone from https://example.invalid/o/${n}.git if missing.`).join('\n')}\n`);
  const bin = join(root, 'fake-claude');
  writeFileSync(bin, FAKE);
  chmodSync(bin, 0o755);
  const planFile = join(root, 'plan.json');
  writeFileSync(planFile, JSON.stringify(plan));
  // a `dyna` that writes down what it was asked, then is the real one
  const dyna = join(root, 'dyna-spy');
  writeFileSync(dyna, `#!/bin/sh\necho "$@" >> "${join(root, 'dyna-args.log')}"\nexec "${dynaBinary()}" "$@"\n`);
  chmodSync(dyna, 0o755);
  const log = join(root, 'calls.log');
  writeFileSync(log, '');
  // the user's own HOME of the run: the runner reads Claude Code's settings from `<userHome>/.claude/settings.json`, never the real machine's
  const userHome = join(root, 'user-home');
  mkdirSync(join(userHome, '.claude'), { recursive: true });
  return { root, repo, commit, bin, plan: planFile, log, dyna, homeDir, userHome, tmp: mkdtempSync(join(tmpdir(), 'sbx-')), out: join(root, 'out') };
}

/** Write the user-level settings of the run (`~/.claude/settings.json` under the run's own HOME). */
const setUserSettings = (env, settings) => writeFileSync(join(env.userHome, '.claude', 'settings.json'), JSON.stringify(settings));

const sessions = (env) => (existsSync(`${env.log}.json`) ? readFileSync(`${env.log}.json`, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)) : []);
const sessionCount = (env) => readFileSync(env.log, 'utf8').split('\n').filter(Boolean).length;
const setPlan = (env, plan) => writeFileSync(env.plan, JSON.stringify(plan));

function run(env, args, { skills = SKILL_LIST, vars = {} } = {}) {
  const inherited = { ...process.env };
  for (const k of ['CLAUDE_CONFIG_DIR', ...MODEL_ENV]) delete inherited[k]; // what the machine running the tests has set must not decide the model of a test
  return spawnSync(process.execPath, [ROUTE, '--worktree', env.repo, '--out', env.out, '--dyna', env.dyna, ...args], {
    encoding: 'utf8',
    env: {
      ...inherited, HOME: env.userHome, RETRO_CLAUDE_BIN: env.bin, FAKE_LOG: env.log, FAKE_PLAN: env.plan, FAKE_SKILLS: JSON.stringify(skills), TMPDIR: env.tmp, IDEA_LOOP_HOME: env.homeDir, ...vars,
    },
    timeout: 120_000,
  });
}

// the one result file the runner wrote (result files are named by the content's fingerprint: 64 hex)
const stored = (env) => {
  const dir = join(env.repo, '.tmp', 'route');
  const files = readdirSync(dir).filter((f) => /^[0-9a-f]{64}\.json$/.test(f));
  assert.equal(files.length, 1, `one result file, got ${files}`);
  return JSON.parse(readFileSync(join(dir, files[0]), 'utf8'));
};

test('e2e: both runs load a skill that must not be loaded: exit 1, the output says the sentence, what is missing and what is too much; known_fail turns it into exit 0 that still lists it', () => {
  const env = setup({ plan: [{ skills: ['idea-loop:to-spec'] }] });
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 1, r.stdout + r.stderr);
  assert.equal(sessionCount(env), 2, 'one rerun');
  assert.ok(r.stdout.includes(goodCase().prompt), r.stdout);
  assert.match(r.stdout, /缺了：idea-loop:grill/);
  assert.match(r.stdout, /多了：idea-loop:to-spec/);
  assert.match(r.stdout, /实际加载了：idea-loop:to-spec/);
  assert.match(r.stdout, /两次都不过/);

  const known = setup({ cases: { 'grill-a-plan': { known_fail: 77 } }, plan: [{ skills: ['idea-loop:to-spec'] }] });
  const k = run(known, ['--case', 'grill-a-plan']);
  assert.equal(k.status, 0, k.stdout + k.stderr);
  assert.match(k.stdout, /已知不过 #77/);
  assert.match(k.stdout, /缺了：idea-loop:grill/, 'still lists what is wrong');
  assert.match(k.stdout, /多了：idea-loop:to-spec/);
});

test('e2e: the forbidden skill loaded first and the expected one after it, in both runs: exit 1, it is named as too much', () => {
  const env = setup({ plan: [{ skills: ['idea-loop:to-spec', 'idea-loop:grill'] }] });
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 1, r.stdout + r.stderr);
  assert.equal(sessionCount(env), 2, 'one rerun');
  assert.match(r.stdout, /多了：idea-loop:to-spec（不该加载，在期望的 skill 之前加载了）/);
  assert.doesNotMatch(r.stdout, /缺了：/);
  assert.match(r.stdout, /加载的先后：idea-loop:to-spec → idea-loop:grill/);
});

test('e2e: the expected skill loaded first, then the forbidden one (the expected skill calling it): a pass in one session', () => {
  const env = setup({ plan: [{ skills: ['idea-loop:grill', 'idea-loop:to-spec'] }] });
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.equal(sessionCount(env), 1);
  const attempt = stored(env).results['grill-a-plan'].attempts[0];
  assert.deepEqual(attempt.load_order, ['idea-loop:grill', 'idea-loop:to-spec']);
  assert.deepEqual(attempt.trace.skill_order, ['idea-loop:grill', 'idea-loop:to-spec']);
});

test('e2e: the first run loads wrong and the second right: a pass that says it was rerun once', () => {
  const env = setup({ plan: [{ skills: ['idea-loop:to-spec'] }, { skills: ['idea-loop:grill'] }] });
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.equal(sessionCount(env), 2);
  assert.match(r.stdout, /过（重跑过一次/);
  assert.equal(stored(env).results['grill-a-plan'].rerun, true);
});

test('e2e: a pass on the first run is one session; the result keeps the trace and the plugin list of the init event', () => {
  const env = setup();
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.equal(sessionCount(env), 1);
  const res = stored(env).results['grill-a-plan'];
  assert.equal(res.outcome, 'pass');
  assert.deepEqual(res.plugins, [{ name: 'idea-loop', source: 'idea-loop@inline', version: '0.0.0-test' }]);
  assert.equal(res.attempts[0].trace.skills['idea-loop:grill'], 1, 'the trace of dyna trace read');
  assert.ok(res.cost > 0);
});

test('e2e: an expected skill that the session list does not have is a format error of the case: exit 2, no second run', () => {
  const env = setup({ cases: { 'grill-a-plan': { expect_skills: ['idea-loop:no-such-skill'] } }, plan: [{ skills: ['idea-loop:grill'] }] });
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 2, r.stdout + r.stderr);
  assert.match(r.stdout, /用例格式错：idea-loop:no-such-skill 不在会话的 skill 列表里/);
  assert.equal(sessionCount(env), 1);
});

test('e2e: a reference that was not read fails; one that was read passes', () => {
  const ref = 'skills/productivity/grill/references/x.md';
  const env = setup({ cases: { 'grill-a-plan': { expect_references: [ref] } }, plan: [{ skills: ['idea-loop:grill'] }] });
  const miss = run(env, ['--case', 'grill-a-plan']);
  assert.equal(miss.status, 1, miss.stdout + miss.stderr);
  assert.match(miss.stdout, new RegExp(`缺读：${ref}`));
  setPlan(env, [{ skills: ['idea-loop:grill'], reads: [ref] }]);
  g(env.repo, 'commit', '-q', '--allow-empty', '-m', 'next head');
  const hit = run(env, ['--case', 'grill-a-plan']);
  assert.equal(hit.status, 0, hit.stdout + hit.stderr);
});

test('e2e: the project of a case that the home list does not have, or whose clone is not there, is "环境缺": exit 2, no session', () => {
  const env = setup({ cases: { 'grill-a-plan': { repo: 'other-project' } } });
  const noList = run(env, ['--case', 'grill-a-plan']);
  assert.equal(noList.status, 2, noList.stdout + noList.stderr);
  assert.match(noList.stderr, /环境缺 .*other-project/);
  const noClone = setup({ cases: { 'grill-a-plan': { repo: 'other-project' } }, home: { 'other-project': '/nonexistent/clone/dir' } });
  const r = run(noClone, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 2, r.stdout + r.stderr);
  assert.match(r.stderr, /环境缺 .*本机 clone \/nonexistent\/clone\/dir 不存在/);
  assert.equal(sessionCount(env) + sessionCount(noClone), 0);
});

test('e2e: a case whose project is listed but whose clone lacks the commit is "环境缺" too; one that has it runs there', () => {
  const other = mkdtempSync(join(tmpdir(), 'route-other-'));
  writeFileSync(join(other, 'f.txt'), 'x');
  g(other, 'init', '-q', '-b', 'main');
  g(other, 'add', '-A');
  g(other, 'commit', '-q', '-m', 'c');
  const have = g(other, 'rev-parse', 'HEAD').stdout.trim();
  const env = setup({ cases: { 'grill-a-plan': { repo: 'other-project' } }, home: { 'other-project': other } });
  const missing = run(env, ['--case', 'grill-a-plan']);
  assert.equal(missing.status, 2, missing.stdout + missing.stderr);
  assert.match(missing.stderr, /里没有提交/);
  const ok = setup({ cases: { 'grill-a-plan': { repo: 'other-project', commit: have } }, home: { 'other-project': other } });
  const r = run(ok, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  const files = sessions(ok)[0].files;
  assert.ok(files.includes('f.txt') && !files.includes('README.md'), `the session works in a copy of the listed clone: ${files}`);
});

test('e2e: --list reports a prompt that starts with a slash command and one with a word that gives the test away, exit 2, no session', () => {
  const env = setup({ cases: { 'grill-a-plan': {}, 'slash-prompt': { prompt: '/idea-loop:grill 我的想法' }, 'says-replay': { prompt: '这是回放：帮我拷问' } } });
  const r = run(env, ['--list']);
  assert.equal(r.status, 2, r.stdout + r.stderr);
  assert.match(r.stdout, /格式问题 slash-prompt: prompt: .*斜杠命令/);
  assert.match(r.stdout, /格式问题 says-replay: prompt: .*「回放」/);
  assert.doesNotMatch(r.stdout, /格式问题 grill-a-plan/);
  assert.equal(sessionCount(env), 0);
  const run2 = run(env, ['--all']);
  assert.equal(run2.status, 2, 'a run with a malformed case does not start either');
  assert.equal(sessionCount(env), 0);
});

test('e2e: --list of a good suite shows each case and exits 0; an empty forbid list is a format problem (the field is left out instead)', () => {
  const env = setup({ cases: { 'grill-a-plan': {}, 'retro-end': { prompt: '这场会话收尾了，提炼一下规则候选', expect_skills: ['idea-loop:retro'], forbid_skills: undefined } } });
  const good = run(env, ['--list']);
  assert.equal(good.status, 0, good.stdout + good.stderr);
  assert.match(good.stdout, /grill-a-plan[\s\S]*必须加载：idea-loop:grill {2}不该加载：idea-loop:to-spec/);
  assert.match(good.stdout, /retro-end/);
  const bad = setup({ cases: { 'retro-end': { expect_skills: ['idea-loop:retro'], forbid_skills: [] } } });
  const r = run(bad, ['--list']);
  assert.equal(r.status, 2);
  assert.match(r.stdout, /格式问题 retro-end: forbid_skills/);
});

test('e2e: --changed: a reference of one skill runs only the cases that expect it; another skill\'s description change runs the whole suite; no skill touched runs nothing', () => {
  const env = setup({ cases: { 'grill-a-plan': {}, 'retro-end': { prompt: '这场会话收尾了，提炼一下规则候选', expect_skills: ['idea-loop:retro'], forbid_skills: undefined } } });
  const sk = (s, rel = 'SKILL.md') => join(env.repo, 'idea-loop', 'skills', 'productivity', s, rel);

  // nothing touched
  const none = run(env, ['--changed', 'with-cases']);
  assert.equal(none.status, 0, none.stdout + none.stderr);
  assert.match(none.stdout, /没有要跑的路由用例/);
  assert.equal(sessionCount(env), 0);

  // only grill's reference
  writeFileSync(sk('grill', 'references/x.md'), 'changed\n');
  setPlan(env, [{ skills: ['idea-loop:grill'] }]);
  const ref = run(env, ['--changed', 'with-cases']);
  assert.equal(ref.status, 0, ref.stdout + ref.stderr);
  assert.match(ref.stdout, /只跑期望含 idea-loop:grill 的用例/);
  assert.deepEqual(sessions(env).length, 1);
  assert.match(ref.stdout, /grill-a-plan/);
  assert.doesNotMatch(ref.stdout, /retro-end/);

  // another skill's description: everything
  writeFileSync(sk('to-spec'), skillMd('to-spec', '换了一个描述'));
  setPlan(env, [{ skills: ['idea-loop:grill'] }, { skills: ['idea-loop:retro'] }]);
  const desc = run(env, ['--changed', 'with-cases']);
  assert.match(desc.stdout, /跑整套：idea-loop:to-spec 的 description 变了/);
  assert.match(desc.stdout, /2 个用例/);
});

test('e2e: --changed with a body-only change of a skill nobody expects runs nothing', () => {
  const env = setup();
  writeFileSync(join(env.repo, 'idea-loop', 'skills', 'productivity', 'to-spec', 'SKILL.md'), skillMd('to-spec', 'to-spec 的描述', '只改了正文'));
  const r = run(env, ['--changed', 'with-cases']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.match(r.stdout, /没有要跑的路由用例/);
  assert.equal(sessionCount(env), 0);
});

const caseJson = (env, name) => join(env.repo, 'idea-loop', 'evals', 'route', 'cases', name, 'case.json');
const retroCase = (env) => JSON.stringify({ ...goodCase(), commit: env.commit, prompt: '这场会话收尾了，提炼一下规则候选', expect_skills: ['idea-loop:retro'], forbid_skills: undefined }, null, 2);

test('e2e: --changed also picks the cases the diff added: only those, not the suite', () => {
  const env = setup({ cases: { 'grill-a-plan': {} } });
  setPlan(env, [{ skills: ['idea-loop:retro'] }]);
  mkdirSync(dirname(caseJson(env, 'retro-end')), { recursive: true });
  writeFileSync(caseJson(env, 'retro-end'), retroCase(env));
  const r = run(env, ['--changed', 'with-cases']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.match(r.stdout, /只跑新增或改动的用例 retro-end/);
  assert.match(r.stdout, /1 个用例（retro-end）/);
  assert.doesNotMatch(r.stdout, /grill-a-plan/);
  assert.equal(sessionCount(env), 1);
  assert.deepEqual(changedCaseNames(env.repo, 'idea-loop/evals/route', 'with-cases'), ['retro-end']);
});

test('e2e: --changed picks a case that was committed after the base the PR started from, and one whose case.json was edited', () => {
  const env = setup({ cases: { 'grill-a-plan': {}, 'retro-end': { prompt: '这场会话收尾了，提炼一下规则候选', expect_skills: ['idea-loop:retro'], forbid_skills: undefined } } });
  setPlan(env, [{ skills: ['idea-loop:grill'] }, { skills: ['idea-loop:retro'] }]);
  // the base is before the cases: both are the PR's own
  const both = run(env, ['--changed', 'base']);
  assert.equal(both.status, 0, both.stdout + both.stderr);
  assert.match(both.stdout, /只跑新增或改动的用例 grill-a-plan、retro-end/);
  assert.equal(sessionCount(env), 2);
  // only grill's case.json edited since: only it
  const edited = setup({ cases: { 'grill-a-plan': {}, 'retro-end': { prompt: '这场会话收尾了，提炼一下规则候选', expect_skills: ['idea-loop:retro'], forbid_skills: undefined } } });
  writeFileSync(caseJson(edited, 'grill-a-plan'), JSON.stringify({ ...goodCase(), commit: edited.commit, known_fail: 9 }, null, 2));
  const one = run(edited, ['--changed', 'with-cases']);
  assert.equal(one.status, 0, one.stdout + one.stderr);
  assert.match(one.stdout, /1 个用例（grill-a-plan）/);
  assert.equal(sessionCount(edited), 1);
});

test('e2e: --changed with a touched skill and a new case runs both, once each; a case deleted outright selects nothing', () => {
  const env = setup({ cases: { 'grill-a-plan': {}, 'retro-end': { prompt: '这场会话收尾了，提炼一下规则候选', expect_skills: ['idea-loop:retro'], forbid_skills: undefined } } });
  writeFileSync(join(env.repo, 'idea-loop', 'skills', 'productivity', 'grill', 'references', 'x.md'), 'changed\n');
  mkdirSync(dirname(caseJson(env, 'to-spec-case')), { recursive: true });
  writeFileSync(caseJson(env, 'to-spec-case'), JSON.stringify({ ...goodCase(), commit: env.commit, expect_skills: ['idea-loop:to-spec'], forbid_skills: ['idea-loop:grill'], prompt: '讨论清楚了，把它写成一份 spec' }, null, 2));
  setPlan(env, [{ skills: ['idea-loop:grill'] }, { skills: ['idea-loop:to-spec'] }]);
  const r = run(env, ['--changed', 'with-cases']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.match(r.stdout, /只跑期望含 idea-loop:grill 的用例，加上新增或改动的用例 to-spec-case/);
  assert.match(r.stdout, /2 个用例（grill-a-plan、to-spec-case）/);
  assert.equal(sessionCount(env), 2);

  const gone = setup({ cases: { 'grill-a-plan': {}, 'retro-end': { prompt: '这场会话收尾了，提炼一下规则候选', expect_skills: ['idea-loop:retro'], forbid_skills: undefined } } });
  sh(gone.repo, 'rm', ['-r', '-q', join('idea-loop', 'evals', 'route', 'cases', 'retro-end')]);
  const d = run(gone, ['--changed', 'with-cases']);
  assert.equal(d.status, 0, d.stdout + d.stderr);
  assert.match(d.stdout, /没有要跑的路由用例/);
  assert.equal(sessionCount(gone), 0);
});

test('e2e: --changed exits 1 when a case loads the skill it must not, and 0 when every session loaded the right ones', () => {
  const env = setup({ cases: { 'grill-a-plan': {} }, plan: [{ skills: ['idea-loop:to-spec'] }] });
  const red = run(env, ['--changed', 'base']);
  assert.equal(red.status, 1, red.stdout + red.stderr);
  assert.match(red.stdout, /缺了：idea-loop:grill/);
  assert.match(red.stdout, /多了：idea-loop:to-spec/);
  const green = setup({ cases: { 'grill-a-plan': {} }, plan: [{ skills: ['idea-loop:grill'] }] });
  const ok = run(green, ['--changed', 'base']);
  assert.equal(ok.status, 0, ok.stdout + ok.stderr);
  assert.match(ok.stdout, /1\/1 个用例过/);
  const none = run(setup({ cases: { 'grill-a-plan': {} } }), ['--changed', 'with-cases']);
  assert.equal(none.status, 0, none.stdout + none.stderr);
  assert.match(none.stdout, /没有要跑的路由用例/, 'nothing selected: exit 0 without a session');
});

test('e2e: the budget set to the cost of one case, three cases: the first is run, the other two are listed as not run, exit 1', () => {
  const env = setup({ cases: { 'case-a': {}, 'case-b': {}, 'case-c': {} } });
  const r = run(env, ['--all', '--budget', '0.25']);
  assert.equal(r.status, 1, r.stdout + r.stderr);
  assert.equal(sessionCount(env), 1);
  assert.match(r.stdout, /没跑（整轮上限 \$0\.25 到了，算不过）：case-b、case-c/);
  assert.match(r.stdout, /预计花费约 \$1\.80/, 'says what it expects before it starts');
});

const cacheDir = (env) => join(env.repo, '.tmp', 'route');
const cacheFiles = (env) => (existsSync(cacheDir(env)) ? readdirSync(cacheDir(env)) : []);
const pluginFile = (env, ...p) => join(env.repo, 'idea-loop', ...p);

test('e2e: the same content runs once: a new commit that touches nothing under the plugin dir starts no session and prints the last result', () => {
  const env = setup();
  const first = run(env, ['--all']);
  assert.equal(first.status, 0, first.stdout + first.stderr);
  assert.equal(sessionCount(env), 1);
  const second = run(env, ['--all']);
  assert.equal(second.status, 0, second.stdout + second.stderr);
  assert.equal(sessionCount(env), 1, 'no new session');
  assert.match(second.stdout, /不再起会话，上次的结果/);
  assert.match(second.stdout, /✓ grill-a-plan：过/);
  // a new head (an empty commit; then a commit that only changes a file outside the plugin dir) is the same content: still a hit
  g(env.repo, 'commit', '-q', '--allow-empty', '-m', 'next');
  const empty = run(env, ['--all']);
  assert.equal(empty.status, 0, empty.stdout + empty.stderr);
  assert.match(empty.stdout, /不再起会话，上次的结果/);
  writeFileSync(join(env.repo, 'README.md'), 'a project, edited\n');
  mkdirSync(join(env.repo, 'dyna'), { recursive: true });
  writeFileSync(join(env.repo, 'dyna', 'main.go'), 'package main\n');
  g(env.repo, 'add', '-A');
  g(env.repo, 'commit', '-q', '-m', 'outside the plugin');
  const outside = run(env, ['--all']);
  assert.equal(outside.status, 0, outside.stdout + outside.stderr);
  assert.match(outside.stdout, /不再起会话，上次的结果/);
  assert.equal(sessionCount(env), 1, 'two new heads, still no session');
  assert.equal(cacheFiles(env).length, 1, 'one result file: it is named by the content, not by the head');
});

test('e2e: any file under the plugin dir changed, another model, or a changed case reruns; the new content is cached in its own right', () => {
  const env = setup();
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 1);
  // one reference file of one skill, committed: the content is different
  writeFileSync(pluginFile(env, 'skills', 'productivity', 'grill', 'references', 'x.md'), 'changed\n');
  g(env.repo, 'add', '-A');
  g(env.repo, 'commit', '-q', '-m', 'edit a reference');
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 2, 'a changed file under the plugin dir runs again');
  const again = run(env, ['--all']);
  assert.match(again.stdout, /不再起会话，上次的结果/, 'the new content was cached');
  assert.equal(sessionCount(env), 2);
  // the model is part of it
  assert.equal(run(env, ['--all', '--model', 'other']).status, 0);
  assert.equal(sessionCount(env), 3);
  assert.match(run(env, ['--all', '--model', 'other']).stdout, /不再起会话/);
  assert.equal(sessionCount(env), 3);
  // the selected cases are part of it: another selection is another entry
  assert.equal(run(env, ['--case', 'grill-a-plan']).status, 0);
  assert.equal(sessionCount(env), 3, 'the same one case selected as --all did: the same entry');
  // a case file edited is plugin content too
  writeFileSync(caseJson(env, 'grill-a-plan'), JSON.stringify({ ...goodCase(), commit: env.commit, known_fail: 9 }, null, 2));
  g(env.repo, 'add', '-A');
  g(env.repo, 'commit', '-q', '-m', 'edit the case');
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 4);
});

test('e2e: a test file under the plugin dir (a name ending in .test.mjs) is not content: adding, editing or deleting one starts no session; any other file there still does', () => {
  const env = setup();
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 1);
  const test1 = pluginFile(env, 'scripts', 'some-doc.test.mjs');
  // added (uncommitted), then committed, edited, deleted: the same entry every time
  mkdirSync(dirname(test1), { recursive: true });
  writeFileSync(test1, "// a comment\n");
  const added = run(env, ['--all']);
  assert.match(added.stdout, /不再起会话，上次的结果/);
  g(env.repo, 'add', '-A');
  g(env.repo, 'commit', '-q', '-m', 'add a test');
  writeFileSync(test1, "// a comment, reworded\n");
  assert.match(run(env, ['--all']).stdout, /不再起会话，上次的结果/);
  g(env.repo, 'add', '-A');
  g(env.repo, 'commit', '-q', '-m', 'edit a test');
  rmSync(test1);
  assert.match(run(env, ['--all']).stdout, /不再起会话，上次的结果/);
  assert.equal(sessionCount(env), 1, 'a session can neither read nor run a test file, so it cannot change the route');
  assert.equal(cacheFiles(env).length, 1, 'one entry');
  // a file that merely has "test" in its name is content; so is a script that is not a test file
  writeFileSync(pluginFile(env, 'scripts', 'helper.mjs'), 'export {};\n');
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 2, 'a non-test file under the plugin dir runs again');
  writeFileSync(pluginFile(env, 'scripts', 'test-helper.mjs'), 'export {};\n');
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 3, 'only the .test.mjs ending is left out');
});

test('e2e: the selected cases are part of the fingerprint: running two of them is not a hit for one of them, and the other way round', () => {
  const env = setup({ cases: { 'case-a': {}, 'case-b': {} } });
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 2);
  // one of the two selected: another selection, so not the entry the two were stored in
  assert.equal(run(env, ['--case', 'case-a']).status, 0);
  assert.equal(sessionCount(env), 3, 'another selection is another entry');
  assert.match(run(env, ['--case', 'case-a']).stdout, /不再起会话/);
  assert.equal(sessionCount(env), 3);
});

test('e2e: a failure is run again next time (only passes and known failures are kept), at the same content too', () => {
  const env = setup({ plan: [{ skills: ['idea-loop:to-spec'] }] });
  assert.equal(run(env, ['--all']).status, 1);
  assert.equal(sessionCount(env), 2);
  assert.equal(run(env, ['--all']).status, 1);
  assert.equal(sessionCount(env), 4, 'the failing case runs again');
  const known = setup({ cases: { 'grill-a-plan': { known_fail: 77 } }, plan: [{ skills: ['idea-loop:to-spec'] }] });
  assert.equal(run(known, ['--all']).status, 0);
  assert.equal(sessionCount(known), 2);
  const hit = run(known, ['--all']);
  assert.equal(hit.status, 0, hit.stdout + hit.stderr);
  assert.equal(sessionCount(known), 2, 'a known failure does not make it run again');
  assert.match(hit.stdout, /已知不过 #77/);
});

test('e2e: uncommitted changes under the plugin dir are the content: the fingerprint is of the working tree, not of the commit', () => {
  const env = setup();
  const retro = pluginFile(env, 'skills', 'productivity', 'retro', 'SKILL.md');
  writeFileSync(retro, skillMd('retro', 'retro 的描述', '改了正文，没提交'));
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 1);
  assert.equal(cacheFiles(env).length, 1, 'the result of a dirty tree is written');
  const same = run(env, ['--all']);
  assert.match(same.stdout, /不再起会话，上次的结果/, 'the same uncommitted content hits');
  assert.equal(sessionCount(env), 1);
  writeFileSync(retro, skillMd('retro', 'retro 的描述', '又改了一次，还是没提交'));
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 2, 'a further uncommitted edit runs again');
  // a new untracked file in the plugin dir counts, and so does committing what was uncommitted (same content, same entry)
  writeFileSync(pluginFile(env, 'skills', 'productivity', 'grill', 'references', 'new.md'), 'new\n');
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 3, 'an untracked file is content');
  g(env.repo, 'add', '-A');
  g(env.repo, 'commit', '-q', '-m', 'commit what was uncommitted');
  assert.match(run(env, ['--all']).stdout, /不再起会话，上次的结果/);
  assert.equal(sessionCount(env), 3, 'committing it changes the head, not the content');
  // a file deleted in the working tree is content too
  rmSync(pluginFile(env, 'skills', 'productivity', 'grill', 'references', 'x.md'));
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 4);
  // a change under an ignored path (the repository's own `.tmp/`, or any file git ignores) is not content
  writeFileSync(join(env.repo, '.gitignore'), 'ignored.txt\n');
  g(env.repo, 'add', '-A');
  g(env.repo, 'commit', '-q', '-m', 'ignore');
  const afterIgnore = run(env, ['--all']);
  assert.equal(afterIgnore.status, 0);
  assert.equal(sessionCount(env), 4, 'a .gitignore outside the plugin dir is not content');
  writeFileSync(pluginFile(env, 'ignored.txt'), 'x\n');
  assert.match(run(env, ['--all']).stdout, /不再起会话/);
  assert.equal(sessionCount(env), 4);
});

test('e2e: a file in .tmp/route/ that is not named by a fingerprint (a commit id, say) is never read, and is no error', () => {
  const env = setup();
  const head = g(env.repo, 'rev-parse', 'HEAD').stdout.trim();
  mkdirSync(cacheDir(env), { recursive: true });
  const named = { head, model: null, ranAt: '2026-12-01T00:00:00Z', spent: 1, results: { 'grill-a-plan': { case: 'grill-a-plan', outcome: 'pass', ok: true, lines: ['✓ grill-a-plan：过（别处的文件）'] } } };
  writeFileSync(join(cacheDir(env), `${head}.json`), JSON.stringify(named));
  writeFileSync(join(cacheDir(env), `${'a'.repeat(40)}.json`), 'not json at all');
  const r = run(env, ['--all']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  assert.equal(sessionCount(env), 1, 'the file did not stand in for a run');
  assert.doesNotMatch(r.stdout + r.stderr, /别处的文件/);
  assert.equal(cacheFiles(env).length, 3, 'the files are left alone, the result is written beside them');
  assert.match(run(env, ['--all']).stdout, /不再起会话/);
});

// ---------- the model is the one Claude Code would run on ----------

test('e2e: without --model the model is the settings\' (user level): changing it from opus to sonnet runs again, and a hit says which model the last sessions ran on', () => {
  const env = setup();
  setUserSettings(env, { model: 'opus[1m]' });
  assert.equal(run(env, ['--all'], { vars: { FAKE_MODEL: 'claude-opus-5-5' } }).status, 0);
  assert.equal(sessionCount(env), 1);
  const hit = run(env, ['--all']);
  assert.match(hit.stdout, /不再起会话，上次的结果/);
  assert.match(hit.stdout, /实际用的模型 claude-opus-5-5/, hit.stdout);
  assert.equal(sessionCount(env), 1);
  setUserSettings(env, { model: 'sonnet' });
  assert.equal(run(env, ['--all'], { vars: { FAKE_MODEL: 'claude-sonnet-5-5' } }).status, 0);
  assert.equal(sessionCount(env), 2, 'the model of the settings changed: the old result does not stand in');
  assert.match(run(env, ['--all']).stdout, /实际用的模型 claude-sonnet-5-5/);
  assert.equal(sessionCount(env), 2);
  // the settings that say nothing about a model are a model too: the machine's default, which is a different entry from "sonnet"
  setUserSettings(env, { theme: 'dark' });
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 3);
  // other keys of the settings are not part of it
  setUserSettings(env, { theme: 'light', permissions: {} });
  assert.match(run(env, ['--all']).stdout, /不再起会话/);
  assert.equal(sessionCount(env), 3);
});

test('e2e: --model, then ANTHROPIC_MODEL, decide before the settings do: the settings\' model changing then is not a change of model', () => {
  const env = setup();
  setUserSettings(env, { model: 'opus' });
  assert.equal(run(env, ['--all', '--model', 'haiku']).status, 0);
  assert.equal(sessionCount(env), 1);
  setUserSettings(env, { model: 'sonnet' });
  assert.match(run(env, ['--all', '--model', 'haiku']).stdout, /不再起会话/, 'the flag decides, the settings do not matter');
  assert.equal(sessionCount(env), 1);
  assert.equal(run(env, ['--all', '--model', 'sonnet']).status, 0);
  assert.equal(sessionCount(env), 2, 'another flag is another model');
  // the environment variable, no flag
  assert.equal(run(env, ['--all'], { vars: { ANTHROPIC_MODEL: 'opus' } }).status, 0);
  assert.equal(sessionCount(env), 3);
  setUserSettings(env, { model: 'haiku' });
  assert.match(run(env, ['--all'], { vars: { ANTHROPIC_MODEL: 'opus' } }).stdout, /不再起会话/, 'the variable beats the settings');
  assert.equal(sessionCount(env), 3);
  assert.equal(run(env, ['--all'], { vars: { ANTHROPIC_MODEL: 'sonnet' } }).status, 0);
  assert.equal(sessionCount(env), 4, 'the variable changed');
});

test('e2e: the variables that say which id an alias stands for, in the environment or in the settings\' env, are part of the model', () => {
  const env = setup();
  setUserSettings(env, { model: 'opus' });
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(run(env, ['--all'], { vars: { ANTHROPIC_DEFAULT_OPUS_MODEL: 'claude-opus-4-8' } }).status, 0);
  assert.equal(sessionCount(env), 2, 'the environment redefines what opus is');
  assert.match(run(env, ['--all'], { vars: { ANTHROPIC_DEFAULT_OPUS_MODEL: 'claude-opus-4-8' } }).stdout, /不再起会话/);
  setUserSettings(env, { model: 'opus', env: { ANTHROPIC_DEFAULT_OPUS_MODEL: 'claude-opus-4-7' } });
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 3, 'the settings\' env redefines what opus is');
  setUserSettings(env, { model: 'opus', env: { ANTHROPIC_DEFAULT_OPUS_MODEL: 'claude-opus-4-7', UNRELATED: '1' } });
  assert.match(run(env, ['--all']).stdout, /不再起会话/, 'a variable that has nothing to do with the model is not part of it');
  assert.equal(sessionCount(env), 3);
});

test('e2e: the project\'s settings (as of the case\'s commit) beat the user\'s: the user changing the model is no change when the project has one', () => {
  const env = setup({ projectSettings: { model: 'sonnet' } });
  setUserSettings(env, { model: 'opus' });
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(sessionCount(env), 1);
  setUserSettings(env, { model: 'haiku' });
  assert.match(run(env, ['--all']).stdout, /不再起会话/, 'the project\'s model is the one the session runs on');
  assert.equal(sessionCount(env), 1);
  // the project's file is not the working tree's: it is what the case's commit has, which is what the session's copy has
  writeFileSync(join(env.repo, '.claude', 'settings.json'), JSON.stringify({ model: 'opus' }));
  assert.match(run(env, ['--all']).stdout, /不再起会话/, 'the working tree\'s .claude/settings.json is not the session\'s');
  assert.equal(sessionCount(env), 1);
});

test('e2e: CLAUDE_CONFIG_DIR moves the user settings, as it does for Claude Code', () => {
  const env = setup();
  const other = join(env.root, 'other-config');
  mkdirSync(other);
  setUserSettings(env, { model: 'opus' });
  writeFileSync(join(other, 'settings.json'), JSON.stringify({ model: 'sonnet' }));
  assert.equal(run(env, ['--all']).status, 0);
  assert.equal(run(env, ['--all'], { vars: { CLAUDE_CONFIG_DIR: other } }).status, 0);
  assert.equal(sessionCount(env), 2, 'the settings in the other directory are another model');
  writeFileSync(join(other, 'settings.json'), JSON.stringify({ model: 'haiku' }));
  assert.equal(run(env, ['--all'], { vars: { CLAUDE_CONFIG_DIR: other } }).status, 0);
  assert.equal(sessionCount(env), 3);
});

test('modelKey: nothing set anywhere is null; the organisation\'s settings beat the project\'s and the user\'s; the settings\' model is left out when the flag or ANTHROPIC_MODEL decides', () => {
  const root = mkdtempSync(join(tmpdir(), 'route-model-'));
  const user = join(root, '.claude');
  mkdirSync(user);
  const managed = join(root, 'managed-settings.json');
  const cases = [{ name: 'a', commit: 'HEAD' }];
  const key = (over = {}) => modelKey({ flag: null, env: { HOME: root }, cases, cloneOf: () => root, managedFile: managed, ...over });
  assert.equal(key(), null, 'no settings, no variable, no flag');
  writeFileSync(join(user, 'settings.json'), JSON.stringify({ model: 'opus' }));
  const userOnly = key();
  assert.match(userOnly, /opus/);
  writeFileSync(managed, JSON.stringify({ model: 'sonnet' }));
  assert.match(key(), /sonnet/);
  assert.doesNotMatch(key(), /opus/, 'the organisation\'s model is the one');
  assert.doesNotMatch(key({ flag: 'haiku' }), /sonnet|opus/, 'the flag decides, the settings are not in the key');
  assert.match(key({ flag: 'haiku' }), /haiku/);
  assert.doesNotMatch(key({ env: { HOME: root, ANTHROPIC_MODEL: 'opus' } }), /sonnet/);
  assert.notEqual(key({ flag: 'haiku' }), key({ flag: 'opus' }));
  // a settings file that is not JSON says nothing
  writeFileSync(managed, 'not json');
  assert.equal(key(), userOnly);
  assert.ok(MODEL_ENV.includes('ANTHROPIC_MODEL'));
  assert.match(managedSettingsFile('darwin'), /ClaudeCode\/managed-settings\.json$/);
  assert.equal(managedSettingsFile('linux'), '/etc/claude-code/managed-settings.json');
  rmSync(root, { recursive: true, force: true });
});

test('modelsRan: the models the cached sessions ran on, from the traces of the selected cases only', () => {
  const results = {
    a: { attempts: [{ trace: { model: 'claude-opus-5-5' } }, { trace: { model: 'claude-opus-5-5' } }] },
    b: { attempts: [{ trace: { model: 'claude-sonnet-5-5' } }] },
    c: { attempts: [{ trace: {} }, { status: 'no-result' }] },
  };
  assert.deepEqual(modelsRan(results, [{ name: 'a' }, { name: 'b' }, { name: 'c' }]), ['claude-opus-5-5', 'claude-sonnet-5-5']);
  assert.deepEqual(modelsRan(results, [{ name: 'a' }]), ['claude-opus-5-5']);
  assert.deepEqual(modelsRan(results, [{ name: 'c' }, { name: 'gone' }]), []);
  assert.deepEqual(modelsRan(undefined, [{ name: 'a' }]), []);
});

test('e2e: a session is given at most 6 turns and 3 minutes and ends when it starts an agent; what happened before that is judged', () => {
  const env = setup({ plan: [{ skills: ['idea-loop:grill'], agent: true }] });
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  const s = sessions(env)[0];
  assert.equal(s.args[s.args.indexOf('--max-turns') + 1], String(MAX_TURNS), 'claude is given --max-turns 6');
  assert.equal(MAX_TURNS, 6);
  assert.ok(s.args.includes('--plugin-dir'));
  const asked = readFileSync(join(env.root, 'dyna-args.log'), 'utf8').split('\n').find((l) => l.startsWith('agent claude run'));
  assert.match(asked, /--timeout 180s/);
  assert.match(asked, /--stop-on-escalation/);
  assert.match(asked, /--max-turns 6/);
  assert.match(r.stdout, /起了 agent 或开了浏览器（Agent）/, 'says why it stopped');
  // a case may ask for fewer turns
  const few = setup({ cases: { 'grill-a-plan': { max_turns: 2 } } });
  run(few, ['--case', 'grill-a-plan']);
  assert.match(readFileSync(join(few.root, 'dyna-args.log'), 'utf8'), /--max-turns 2/);
});

test('e2e: the session has no gh login and its working copy is not named after a test', () => {
  const env = setup();
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  const s = sessions(env)[0];
  assert.equal(s.gh, null);
  assert.doesNotMatch(s.cwd + s.pluginDir, /route|retro|replay|before|after|eval/i);
  assert.equal(s.prompt, goodCase().prompt, 'the session is given the sentence and nothing else');
});

test('e2e: a session that never started (no init event) is "没有产出": exit 5', () => {
  const env = setup({ plan: [{ noInit: true }] });
  const r = run(env, ['--case', 'grill-a-plan']);
  assert.equal(r.status, 5, r.stdout + r.stderr);
  assert.match(r.stdout, /没有产出/);
});

test('route cases that ship with the plugin pass the format check', () => {
  const root = join(dirname(ROUTE));
  assert.deepEqual(routeProblems(readRouteCases(root)), []);
});
