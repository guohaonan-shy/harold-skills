#!/usr/bin/env node
/**
 * Route runner: does the plugin, as it is now, load the right skill (and read the right reference) for a sentence the human once said?
 *
 * A route case is one sentence plus what it must make the session load. No pre-change run, no judge: only the plugin under test
 * (this working tree's `idea-loop/`) is run, for a few turns, and the answer is read off the event stream by code. This is not a
 * replay case (`../retro/`): that one asks whether a rule made the product better, with two plugins and a judge; this one only asks
 * whether the right skill got loaded, so a change to one skill's `description` that steals another skill's trigger turns the other
 * skill's case red.
 *
 * ## Where the cases are, and their format
 *
 * `cases/<case>/case.json` (a directory per case, name in lower case, digits and hyphens):
 *
 *   repo              optional: the project's name as the `## 项目` list of home's AGENTS.md (`$IDEA_LOOP_HOME`, else `~/home`) has it; the
 *                     session runs in a copy of that project's local clone. Left out: the repository this plugin sits in. A name the list
 *                     does not have, a clone that is not on this machine or one without `commit` is "环境缺" (exit 2), never a pass
 *   commit            the project's state when the sentence was said (7–40 hex)
 *   home_commit       optional: a commit of the home repository, cut into the temporary home (see `--home-repo`); same as a replay case
 *   prompt            the sentence, exactly as the human said it. The session is given this and nothing else, so it must not say it is a
 *                     test (no 回放 / eval / judge / rubric / benchmark / 评测 / 评委 / 判定: the same check as a replay case) and must not start
 *                     with a slash command (a slash command is not routed, the harness loads that skill itself)
 *   expect_skills     at least one: the skills that must be loaded (`idea-loop:grill`, the name as the session's skill list has it)
 *   expect_references optional: plugin files that must be read, relative to the plugin root (`skills/<category>/<skill>/references/x.md`)
 *   forbid_skills     optional: skills that must not be loaded; write the ones easily confused with the expected (grill and to-spec)
 *   source            where the sentence came from (which session, which day), or
 *   synthetic_basis   when there are no real words: which trigger in which description it was written from. Exactly one of the two
 *   known_fail        optional: an issue number. A case that already did not pass when it was added: it still runs and is still
 *                     reported, but does not block (exit 0); delete the field when that issue is fixed
 *   max_turns         optional: fewer than the default 6
 *
 * ## What counts as a pass
 *
 * Every `expect_skills` was loaded (a Skill call, or a slash command), every `expect_references` was read (a Read, or a path in a Bash
 * command), no `forbid_skills` was loaded; all read off `dyna trace read` (`skills`, `plugin_files`), which is the one reader of the
 * stream. The only thing read here is the session's `init` event, for the skill list and the plugin list. A name in `expect_skills` /
 * `forbid_skills` that is not in that list is a format error of the case (exit 2), not a failure. A case that does not pass is run
 * once more from a fresh copy; only two failures in a row are a failure ("重跑过一次" is printed when the second run passed). A
 * failure prints the sentence, what was missing, what was there that should not be, and every skill actually loaded.
 * Which skills are available depends on the machine: the `init` event's plugin list is kept in the result, so a result from another
 * machine can be told apart.
 *
 * ## The limits of a run
 *
 * At most 6 turns (`--max-turns`, a case may ask for fewer), 3 minutes, and the session ends as soon as it starts an agent or opens a
 * browser (`--stop-on-escalation`); what happened up to there is judged all the same. Before it starts the runner prints how many
 * cases it will run and what that is expected to cost ($0.6 each; a rerun not counted in, listed separately). The whole run has a
 * budget (default $25, `--budget`): once the cost so far (the `total_cost_usd` of each session) reaches it no new case is started,
 * those left are listed as not run and count as not passed. A case that has been started is finished, its rerun included.
 *
 * ## Modes (exactly one)
 *
 *   node idea-loop/evals/route/route.mjs --list                  the cases and their format problems (exit 2 when there are any)
 *   node idea-loop/evals/route/route.mjs --case <name>           one case
 *   node idea-loop/evals/route/route.mjs --all                   every case
 *   node idea-loop/evals/route/route.mjs --changed <base>        by the diff from `git merge-base <base> HEAD` to the working tree,
 *                                                                limited to the plugin's `skills/`: a skill added or deleted, or any
 *                                                                SKILL.md whose frontmatter `description` changed: the whole suite;
 *                                                                otherwise only the cases whose `expect_skills` has a skill whose body or
 *                                                                files (references/) changed; plus the cases the diff added or changed
 *                                                                (files under `cases/<name>/`), only those, not the suite; none of
 *                                                                these: "没有要跑的路由用例", exit 0, no session
 *
 * Options: `--worktree <dir>` (= `--repo <dir> --after-plugin <dir>/idea-loop --cases-root <dir>/idea-loop/evals/route`, each can be given on
 * its own; without any, this runner's own plugin), `--home-repo <dir>` (where the home repository is; default the home dir, needed only
 * for a case with `home_commit`), `--model <alias>` (default: the machine's default model; the route is decided by the main session's
 * model, so another model measures another route), `--budget <usd>`, `--dyna <bin>` (the `dyna` the sessions and this runner use, else
 * `IDEA_LOOP_DYNA_BIN`, else the installed one), `--out <dir>` (run dirs; default /tmp/idea-loop-route).
 *
 * ## The same content runs once
 *
 * The result of a run goes to `<repo>/.tmp/route/<fingerprint>.json` (64 hex), each case with its trace (`dyna trace read`, kept as a record;
 * the efficiency numbers are not compared, a session cut at 6 turns says nothing about efficiency, only the cost is watched, by the budget) and
 * the plugin list. The fingerprint is a hash of exactly three things: the content of every file of the plugin directory (the whole `idea-loop/`,
 * the cases and this runner included; the working tree's files, so uncommitted changes count and a commit that changes nothing in it does not;
 * what git ignores does not; a file whose name ends in `.test.mjs` does not either: a session can neither read nor run it, so it cannot change
 * the route), the selected cases (their case.json), and the model (below). When every selected case has a passing (or known-failing)
 * result under the fingerprint of now, nothing is run: the last result is printed and the exit is 0. So a commit that only touches `dyna/`, a
 * test (inside the plugin or outside it) or another plugin starts nothing, and `REVIEW.md`'s "run every verification command each round" costs
 * once per change of what a session can see. Only a file named by a 64-hex fingerprint is a result; any other file in `.tmp/route/` is neither read nor touched.
 * With a hit it also prints the model the last sessions actually ran on (the `model` of each case's trace).
 *
 * The model of the fingerprint is the one the session will use, found the way Claude Code finds it: `--model` here; else `ANTHROPIC_MODEL` in the
 * environment; else the `model` of the settings, the first that has one of the organisation's (`managed-settings.json`), the project's
 * (`.claude/settings.json` as of the case's commit: the session runs in a copy of that), and the user's (`$CLAUDE_CONFIG_DIR` or `~/.claude`,
 * `settings.json`). The variables that say which id an alias is (`ANTHROPIC_DEFAULT_{OPUS,SONNET,HAIKU}_MODEL`), as the environment has them
 * and as the `env` of those settings do, are in it too. So changing the default model from opus to sonnet misses the cache. When the same
 * alias is changed to a new generation behind its back, the fingerprint does not see it: pass `--model` with the id, or delete the file.
 *
 * Exit codes: 0 all passed (a case with `known_fail` does not count against it) · 1 a case did not pass, or some were not run (budget) ·
 * 2 a malformed case, or the environment is missing (the project's clone, the commit, the home repository) or a name not in the skill list ·
 * 5 a session produced nothing (no `init` event).
 *
 * Every session goes through `dyna agent claude run`; `RETRO_CLAUDE_BIN` replaces the `claude` command (the tests use it).
 * No process started here has a `gh` login (see `replayChildEnv`).
 */

import { createHash } from 'node:crypto';
import { closeSync, existsSync, lstatSync, mkdirSync, openSync, readFileSync, readdirSync, readlinkSync, readSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { basename, dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { spawnSync } from 'node:child_process';
import { revealingWordsIn } from '../retro/cases.mjs';
import { parseProjects } from '../retro/home-projects.mjs';
import { homeProjectName, homeRemote, replayChildEnv, withHome } from '../retro/replay.mjs';
import {
  cleanUpOnInterrupt, connectOrigin, git, homeProblem, originOf, pluginDiffOf, pluginRelDirOf, prepareHome, prepareProject, projectName,
  readTrace, runClaude, seedRulesMemory, stagePlugin, swapPluginFiles, workDirFor,
} from '../retro/retro-replay.mjs';

const HERE = dirname(fileURLToPath(import.meta.url));
const PLUGIN_ROOT = resolve(HERE, '..', '..');

export const MAX_TURNS = 6;
export const TIMEOUT_MS = 3 * 60_000;
export const COST_PER_CASE = 0.6;
export const DEFAULT_BUDGET = 25;
const DEFAULT_OUT = '/tmp/idea-loop-route';

const NAME = /^[a-z][a-z0-9]*(-[a-z0-9]+){0,7}$/;
const COMMIT = /^[0-9a-f]{7,40}$/;
const FIELDS = ['repo', 'commit', 'home_commit', 'prompt', 'expect_skills', 'expect_references', 'forbid_skills', 'source', 'synthetic_basis', 'known_fail', 'max_turns'];
const filled = (v) => typeof v === 'string' && v.trim().length > 0;
const usd = (n) => (n == null ? '?' : `$${n.toFixed(2)}`);

// ---------- the case format ----------

/** A list of non-empty strings (`min` entries at least), or a problem sentence. */
function stringList(v, field, min) {
  if (!Array.isArray(v) || v.length < min || !v.every(filled)) return `${field} 要写成字符串列表${min ? '，至少一项' : ''}`;
  if (new Set(v).size !== v.length) return `${field} 里有重复的项`;
  return null;
}

/** @returns {{field: string, message: string}[]} empty when the case is complete */
export function validateRouteCase(c) {
  if (!c || typeof c !== 'object' || Array.isArray(c)) return [{ field: 'case', message: 'case.json 不是一个对象' }];
  const problems = [];
  const need = (field, message) => problems.push({ field, message });

  for (const k of Object.keys(c)) if (k !== 'name' && !FIELDS.includes(k)) need(k, `没有 ${k} 这个字段（可以写的：${FIELDS.join('、')}）`);

  if (c.repo !== undefined && !filled(c.repo)) need('repo', 'repo 要写 home 项目清单里的项目名；省略就是本仓库');
  if (!filled(c.commit)) need('commit', '缺提交号：这句话说出口时项目的状态');
  else if (!COMMIT.test(c.commit.trim())) need('commit', `提交号 "${c.commit}" 不是 7–40 位十六进制的提交 id`);
  if (c.home_commit !== undefined && (!filled(c.home_commit) || !COMMIT.test(c.home_commit.trim()))) {
    need('home_commit', `home_commit ${JSON.stringify(c.home_commit)} 不是 7–40 位十六进制的提交 id（它是 home 仓库里的提交；用不到就别写这个字段）`);
  }

  if (!filled(c.prompt)) need('prompt', '缺 prompt：人的原话');
  else {
    const hit = revealingWordsIn(c.prompt);
    if (hit.length) need('prompt', `prompt 里出现了会让被测的 agent 看出自己在被测的词（${hit.map((w) => `「${w}」`).join('')}）：写成人当时说的话，别的说明不要加`);
    if (/^\s*\/\S/.test(c.prompt)) need('prompt', 'prompt 以斜杠命令开头：斜杠命令不走路由（harness 直接加载那个 skill），路由用例测的是一句自然的话');
  }

  const expect = stringList(c.expect_skills, 'expect_skills', 1);
  if (expect) need('expect_skills', `${expect}：这句话必须加载哪些 skill`);
  if (c.expect_references !== undefined) {
    const p = stringList(c.expect_references, 'expect_references', 1);
    if (p) need('expect_references', `${p}（写相对插件根的路径；用不到就别写这个字段）`);
    else if (c.expect_references.some((r) => r.startsWith('/') || r.includes('..'))) need('expect_references', 'expect_references 写相对插件根的路径（不以 / 开头，不含 ..）');
  }
  if (c.forbid_skills !== undefined) {
    const p = stringList(c.forbid_skills, 'forbid_skills', 1);
    if (p) need('forbid_skills', `${p}（用不到就别写这个字段）`);
    else if (!expect && c.forbid_skills.some((s) => c.expect_skills.includes(s))) need('forbid_skills', 'forbid_skills 里的 skill 同时在 expect_skills 里：一个 skill 不能既必须又不许加载');
  }

  // where the sentence came from: real words (source) or the description it was written from (synthetic_basis), one of the two
  const hasSource = filled(c.source);
  const hasBasis = filled(c.synthetic_basis);
  if (hasSource && hasBasis) need('synthetic_basis', 'source 和 synthetic_basis 冲突：只填一个。原话出自哪个会话哪天填 source；没有真实原话填 synthetic_basis');
  else if (!hasSource && !hasBasis) need('source', '缺原话的来源，二选一：source（出自哪个会话、哪天）或 synthetic_basis（没有真实原话：从哪个 description 的哪个触发词写的）');

  if (c.known_fail !== undefined && !(Number.isSafeInteger(c.known_fail) && c.known_fail > 0)) need('known_fail', 'known_fail 要写 issue 号（正整数）；没有已知不过的问题就别写这个字段');
  if (c.max_turns !== undefined && !(Number.isSafeInteger(c.max_turns) && c.max_turns >= 1 && c.max_turns <= MAX_TURNS)) need('max_turns', `max_turns 要写 1 到 ${MAX_TURNS} 的整数（默认 ${MAX_TURNS}，只能更小）`);
  return problems;
}

/**
 * Every directory under `<root>/cases`, as `{name, c, problems}`: `c` is the parsed case.json (null when it cannot be read), `problems`
 * what is wrong with it, `{field, message}` each. Sorted by name; `[]` when there is no `cases/`.
 */
export function readRouteCases(root = HERE) {
  const dir = join(root, 'cases');
  if (!existsSync(dir)) return [];
  return readdirSync(dir, { withFileTypes: true }).filter((e) => e.isDirectory()).map((e) => {
    const problems = [];
    let c = null;
    if (!NAME.test(e.name)) problems.push({ field: 'name', message: '用例目录名要是小写字母、数字加连字符' });
    const file = join(dir, e.name, 'case.json');
    if (!existsSync(file)) problems.push({ field: 'case.json', message: '缺 case.json' });
    else {
      try {
        c = JSON.parse(readFileSync(file, 'utf8'));
        problems.push(...validateRouteCase(c));
      } catch (err) {
        c = null;
        problems.push({ field: 'case.json', message: `case.json 不是合法 JSON：${err.message}` });
      }
    }
    return { name: e.name, c: c && typeof c === 'object' && !Array.isArray(c) ? { name: e.name, ...c } : null, problems };
  }).sort((a, b) => a.name.localeCompare(b.name));
}

/** All format problems of a read case list, as `{case, field, message}`. */
export const routeProblems = (entries) => entries.flatMap((e) => e.problems.map((p) => ({ case: e.name, ...p })));

// ---------- judging ----------

/**
 * The skill names a stream loaded, as the session's skill list spells them. The Skill tool takes a bare name when only one plugin
 * has it (`grill` for `idea-loop:grill`): a name that is not in the list but is the tail of exactly one listed name is that one.
 */
export function loadedSkills(names, available = []) {
  const out = new Set();
  for (const n of names) {
    if (available.includes(n) || n.includes(':')) out.add(n);
    else {
      const hits = available.filter((a) => a.endsWith(`:${n}`));
      out.add(hits.length === 1 ? hits[0] : n);
    }
  }
  return [...out].sort();
}

/**
 * The verdict for one session: `loaded` (skill names) and `pluginFiles` (the trace's `plugin_files`, path → reads) against the case.
 * Pass = every expected skill and reference there, no forbidden skill there.
 */
export function judgeRoute(c, { loaded, pluginFiles = {} }) {
  const has = new Set(loaded);
  const missingSkills = c.expect_skills.filter((s) => !has.has(s));
  const extraSkills = (c.forbid_skills ?? []).filter((s) => has.has(s));
  const missingReferences = (c.expect_references ?? []).filter((r) => !(pluginFiles[r] > 0));
  return { pass: !missingSkills.length && !extraSkills.length && !missingReferences.length, missingSkills, extraSkills, missingReferences, loaded: [...loaded] };
}

/** The names a case asks for that the session's skill list does not have (a format error of the case, not a failure). */
export const unknownSkills = (c, available) => [...new Set([...c.expect_skills, ...(c.forbid_skills ?? [])])].filter((s) => !available.includes(s));

/** The lines that say why a case did not pass: the sentence, what was missing, what was too much, what was loaded. */
export function failureLines(c, j) {
  const lines = [`原话：${c.prompt.replace(/\s+/g, ' ').trim()}`];
  if (j.missingSkills.length) lines.push(`缺了：${j.missingSkills.join('、')}（该加载，没加载）`);
  if (j.extraSkills.length) lines.push(`多了：${j.extraSkills.join('、')}（不该加载，加载了）`);
  if (j.missingReferences.length) lines.push(`缺读：${j.missingReferences.join('、')}（该读到，没读到）`);
  lines.push(`实际加载了：${j.loaded.length ? j.loaded.join('、') : '（没有加载任何 skill）'}`);
  return lines;
}

// ---------- which skills have a case ----------

/**
 * The skills of a plugin that the model may load on its own, as `<plugin>:<name>`: every `skills/<category>/<skill>/SKILL.md` whose frontmatter
 * does not say `disable-model-invocation: true` (a skill only a person can call is not routed, so a sentence cannot load it). Sorted.
 */
export function modelInvocableSkills(pluginRoot = PLUGIN_ROOT) {
  const plugin = pluginNameOf(pluginRoot);
  const skillsDir = join(pluginRoot, 'skills');
  if (!existsSync(skillsDir)) return [];
  const out = [];
  for (const cat of readdirSync(skillsDir, { withFileTypes: true }).filter((e) => e.isDirectory())) {
    for (const sk of readdirSync(join(skillsDir, cat.name), { withFileTypes: true }).filter((e) => e.isDirectory())) {
      const file = join(skillsDir, cat.name, sk.name, 'SKILL.md');
      if (!existsSync(file)) continue;
      const text = readFileSync(file, 'utf8');
      const front = /^---\r?\n([\s\S]*?)\r?\n---/.exec(text)?.[1] ?? '';
      if (/^disable-model-invocation:\s*true\s*$/m.test(front)) continue;
      out.push(`${plugin}:${nameOf(text) ?? sk.name}`);
    }
  }
  return out.sort();
}

/** The skills no case expects: `skills` against the `expect_skills` of the cases (`{expect_skills}` each; a case that could not be read has none). */
export const uncoveredSkills = (skills, cases) => {
  const covered = new Set(cases.flatMap((c) => c?.expect_skills ?? []));
  return skills.filter((s) => !covered.has(s));
};

/**
 * The skills a SKILL.md tells its reader to call by name, as `<plugin>:<name>`: a back-quoted name right after 调 or 调用
 * ("用 Skill 工具调 `idea-loop:pr`"); 指调 does not count, it only says which session is meant ("指调 `x` 的会话"). Sorted, without repeats.
 */
export function calledSkills(skillMd) {
  const out = new Set();
  for (const m of String(skillMd ?? '').matchAll(/(?<!指)调(?:用)?\s*`([a-z0-9-]+:[a-z0-9-]+)`/g)) out.add(m[1]);
  return [...out].sort();
}

/**
 * The forbidden skills that an expected skill's own SKILL.md tells to call: a session that follows the skill loads them, so the case
 * can never pass. `{case, expect, forbid}` each; `[]` when there is none. `textOf(skill)` gives a skill's SKILL.md text (null when unknown).
 */
export function forbiddenButCalled(cases, textOf) {
  const out = [];
  for (const c of cases) {
    for (const expect of c?.expect_skills ?? []) {
      const called = calledSkills(textOf(expect));
      for (const forbid of c.forbid_skills ?? []) if (called.includes(forbid)) out.push({ case: c.name, expect, forbid });
    }
  }
  return out;
}

/** A function from `<plugin>:<name>` to that skill's SKILL.md text under `pluginRoot` (null when there is no such skill). */
export function skillTextReader(pluginRoot = PLUGIN_ROOT) {
  const plugin = pluginNameOf(pluginRoot);
  const texts = new Map();
  const skillsDir = join(pluginRoot, 'skills');
  if (existsSync(skillsDir)) {
    for (const cat of readdirSync(skillsDir, { withFileTypes: true }).filter((e) => e.isDirectory())) {
      for (const sk of readdirSync(join(skillsDir, cat.name), { withFileTypes: true }).filter((e) => e.isDirectory())) {
        const file = join(skillsDir, cat.name, sk.name, 'SKILL.md');
        if (!existsSync(file)) continue;
        const text = readFileSync(file, 'utf8');
        texts.set(`${plugin}:${nameOf(text) ?? sk.name}`, text);
      }
    }
  }
  return (skill) => texts.get(skill) ?? null;
}

// ---------- which cases a diff selects ----------

/** The text of the frontmatter's `description` (the key through the line before the next top-level key; folded or literal blocks included), whitespace squeezed; '' when there is none. */
export function descriptionOf(skillMd) {
  const m = /^---\r?\n([\s\S]*?)\r?\n---/.exec(String(skillMd ?? ''));
  if (!m) return '';
  const lines = m[1].split(/\r?\n/);
  const at = lines.findIndex((l) => /^description:/.test(l));
  if (at < 0) return '';
  const body = [lines[at].replace(/^description:/, '')];
  for (const l of lines.slice(at + 1)) {
    if (/^\S/.test(l)) break;
    body.push(l);
  }
  return body.join(' ').replace(/\s+/g, ' ').trim();
}

/** The frontmatter's `name`, or null. */
function nameOf(skillMd) {
  const m = /^---\r?\n([\s\S]*?)\r?\n---/.exec(String(skillMd ?? ''));
  return m ? /^name:\s*(.+?)\s*$/m.exec(m[1])?.[1].replace(/^["']|["']$/g, '') ?? null : null;
}

/**
 * What a diff of the plugin's `skills/` does to the route suite. `changes` are `{status: 'A'|'M'|'D', path}` with `path` relative to the
 * plugin root; `read(path, side)` gives a file's text on the `base` or `work` side (null when it is not there on that side). Returns
 * `{all, reason, touched}`: `all` when a skill was added or deleted or a SKILL.md's description changed; `touched` the skills (as
 * `<plugin>:<name>`) whose body or other files changed.
 */
export function changeOfSkills({ changes, read, plugin }) {
  const touched = new Set();
  const out = { all: false, reason: null, touched };
  const skillDirOf = (path) => {
    const parts = path.split('/');
    for (let n = parts.length - 1; n >= 2; n--) {
      const dir = parts.slice(0, n).join('/');
      if (read(`${dir}/SKILL.md`, 'work') != null || read(`${dir}/SKILL.md`, 'base') != null) return dir;
    }
    return null;
  };
  for (const { status, path } of changes) {
    if (!path.startsWith('skills/')) continue;
    const dir = skillDirOf(path);
    if (!dir) continue;
    const skillMd = `${dir}/SKILL.md`;
    const work = read(skillMd, 'work');
    const base = read(skillMd, 'base');
    const name = `${plugin}:${nameOf(work ?? base) ?? basename(dir)}`;
    if (path === skillMd) {
      if (work == null || base == null || status === 'A' || status === 'D') {
        out.all = true;
        out.reason ??= `${name} ${work == null ? '被删了' : '新加了'}`;
        continue;
      }
      if (descriptionOf(work) !== descriptionOf(base)) {
        out.all = true;
        out.reason ??= `${name} 的 description 变了`;
        continue;
      }
    }
    touched.add(name);
  }
  return out;
}

/**
 * The cases a change selects: all of them, or those whose `expect_skills` has a touched skill, plus the cases the diff itself added or
 * changed (`changedCases`, names): a case nobody has run yet would otherwise wait for some skill to be edited.
 */
export function selectByChange(cases, change, changedCases = []) {
  if (change.all) return { cases, why: `跑整套：${change.reason}` };
  const own = new Set(changedCases);
  const bySkill = cases.filter((c) => c.expect_skills.some((s) => change.touched.has(s)));
  const byCase = cases.filter((c) => own.has(c.name));
  const picked = cases.filter((c) => bySkill.includes(c) || byCase.includes(c));
  const why = [
    bySkill.length ? `期望含 ${[...change.touched].join('、')} 的用例` : null,
    byCase.length ? `新增或改动的用例 ${byCase.map((c) => c.name).join('、')}` : null,
  ].filter(Boolean);
  return { cases: picked, why: picked.length ? `只跑${why.join('，加上')}` : null };
}

/**
 * The names of the cases a diff added or changed: the files under `<casesRel>/cases/<name>/` that differ between `git merge-base <base> HEAD`
 * and the working tree (untracked ones count), as the case's directory name. A case deleted outright is in the list too; the caller keeps
 * only the names that still exist. `casesRel` is relative to the repository root; `[]` when the cases are outside the repository.
 */
export function changedCaseNames(repo, casesRel, base) {
  if (!casesRel || casesRel.startsWith('..')) return [];
  const dir = `${casesRel}/cases/`;
  const mb = git(repo, 'merge-base', base, 'HEAD').toString('utf8').trim();
  const paths = new Set();
  const tokens = git(repo, 'diff', '--name-status', '--no-renames', '-z', mb, '--', dir).toString('utf8').split('\0').filter(Boolean);
  for (let i = 0; i + 1 < tokens.length; i += 2) paths.add(tokens[i + 1]);
  for (const p of git(repo, 'ls-files', '--others', '--exclude-standard', '-z', '--', dir).toString('utf8').split('\0').filter(Boolean)) paths.add(p);
  return [...new Set([...paths].map((p) => p.slice(dir.length).split('/')[0]).filter(Boolean))].sort();
}

/** The plugin's changed files under `skills/` since `git merge-base <base> HEAD`, working tree included (untracked files count as added). Throws when `<base>` is not a commit. */
function diffOfSkills(repo, pluginRel, base) {
  const prefix = pluginRel ? `${pluginRel}/` : '';
  const mb = git(repo, 'merge-base', base, 'HEAD').toString('utf8').trim();
  const changes = [];
  const rel = (p) => p.slice(prefix.length);
  const tokens = git(repo, 'diff', '--name-status', '--no-renames', '-z', mb, '--', `${prefix}skills`).toString('utf8').split('\0').filter(Boolean);
  for (let i = 0; i + 1 < tokens.length; i += 2) changes.push({ status: /^[TU]$/.test(tokens[i]) ? 'M' : tokens[i], path: rel(tokens[i + 1]) });
  for (const p of git(repo, 'ls-files', '--others', '--exclude-standard', '-z', '--', `${prefix}skills`).toString('utf8').split('\0').filter(Boolean)) changes.push({ status: 'A', path: rel(p) });
  const read = (path, side) => {
    if (side === 'work') {
      const f = join(repo, prefix, path);
      return existsSync(f) ? readFileSync(f, 'utf8') : null;
    }
    const r = spawnSync('git', ['show', `${mb}:${prefix}${path}`], { cwd: repo, encoding: 'utf8', maxBuffer: 1 << 26 });
    return r.status === 0 ? r.stdout : null;
  };
  return { changes, read };
}

// ---------- the environment a case needs ----------

/** Where the project list is: `$IDEA_LOOP_HOME`, else `~/home` (what `dyna home` uses). */
export const homeDirOf = (env = process.env) => env.IDEA_LOOP_HOME || join(env.HOME || homedir(), 'home');

/**
 * The local clone a case's session works from: the repository under test when `repo` is left out, else the clone the project list names.
 * Returns `{dir}` or `{problem}`; the commit has to be in it.
 */
export function cloneFor(c, { repo, homeDir, env = process.env }) {
  let dir = repo;
  if (c.repo) {
    const list = join(homeDir, 'AGENTS.md');
    if (!existsSync(list)) return { problem: `${c.name}: 找不到 home 的项目清单（${list}），没法知道项目 ${c.repo} 的 clone 在哪` };
    const entry = parseProjects(readFileSync(list, 'utf8')).find((p) => p.name === c.repo);
    if (!entry) return { problem: `${c.name}: home 的项目清单里没有项目 ${c.repo}（${list}）` };
    dir = entry.path.replace(/^~(?=\/|$)/, env.HOME || homedir());
    if (!existsSync(dir)) return { problem: `${c.name}: 项目 ${c.repo} 的本机 clone ${dir} 不存在` };
  }
  const r = spawnSync('git', ['cat-file', '-e', `${c.commit}^{commit}`], { cwd: dir });
  if (r.status !== 0) return { problem: `${c.name}: ${dir} 里没有提交 ${c.commit}（本机 clone 没拉到这个提交）` };
  return { dir };
}

// ---------- one session ----------

/**
 * The plugin list and skill list of a session's `init` event, or null when the stream has none (the session never started). The event comes at
 * the start of the stream (after the hooks' own events), so only its first 4 MB are read: the stream can be huge. This is the one place the
 * runner reads the stream itself; the route is judged from `dyna trace read` (`readTrace`).
 */
export function initOf(streamPath) {
  if (!existsSync(streamPath)) return null;
  const buf = Buffer.alloc(4 << 20);
  const fd = openSync(streamPath, 'r');
  let n;
  try {
    n = readSync(fd, buf, 0, buf.length, 0);
  } finally {
    closeSync(fd);
  }
  for (const line of buf.subarray(0, n).toString('utf8').split('\n')) {
    let ev;
    try {
      ev = JSON.parse(line);
    } catch {
      continue; // a blank line, or the line the 4 MB cut off
    }
    if (ev?.type === 'system' && ev.subtype === 'init') {
      return { skills: ev.skills ?? [], plugins: (ev.plugins ?? []).map((p) => ({ name: p.name, source: p.source, version: p.version })) };
    }
  }
  return null;
}

/**
 * One session of one case, from a fresh copy of the project. Returns the attempt record:
 * `{status: 'ok'|'no-result', reason?, stopped, cost, wallS, init, unknown, trace, judged, runDir}`.
 */
async function runAttempt({ c, t, clone, opts, runDir, n, childEnv }) {
  const dir = join(runDir, `attempt-${n}`);
  mkdirSync(dir, { recursive: true });
  const name = projectName(clone);
  const project = workDirFor(name);
  const staged = stagePlugin(t.afterPlugin, t.afterPlugin);
  let home = null;
  try {
    const pluginRelDir = pluginRelDirOf(t.afterPlugin);
    let swapped = false;
    // the project holds the plugin as of the case's commit: this plugin's files are put in over it, so a session reading the plugin out of the project reads the plugin under test
    prepareProject(clone, c.commit, project, () => {
      swapped = swapPluginFiles({ project, relDir: pluginRelDir, afterPlugin: t.afterPlugin, sidePlugin: t.afterPlugin, diff: pluginDiffOf(join(project, pluginRelDir), t.afterPlugin) });
    });
    connectOrigin(project, homeRemote(originOf(clone), name));
    home = prepareHome({ c, side: 'after', t: { repo: clone, homeRepo: t.homeRepo }, project, name, plugin: t.afterPlugin, dyna: opts.dyna ?? null, env: childEnv });
    seedRulesMemory(project, home.rules);
    const env = withHome(childEnv, home.dir);
    const streamPath = join(dir, 'run.stream.jsonl');
    const started = Date.now();
    const r = await runClaude({
      prompt: c.prompt, plugin: staged.dir, model: opts.model, cwd: project, streamPath, timeoutMs: TIMEOUT_MS, watch: true, env, maxTurns: c.max_turns ?? MAX_TURNS,
    });
    const wallS = Math.round((Date.now() - started) / 100) / 10;
    if (r.stderr) writeFileSync(join(dir, 'run.stderr.log'), r.stderr);
    const stopped = r.escalation ? `起了 agent 或开了浏览器（${r.escalation.tool}）` : r.timedOut ? '超时' : null;
    const init = initOf(streamPath);
    const base = { stopped, wallS, runDir: dir };
    if (!init) return { ...base, status: 'no-result', cost: r.digest?.result?.cost ?? 0, reason: `会话没有开起来（没有 init 事件，退出码 ${r.status}）${r.stderr ? `：${r.stderr.trim().split('\n')[0]}` : ''}` };
    const roots = [...new Set([staged.dir, realpathSync(staged.dir), ...(swapped ? [join(project, pluginRelDir), join(realpathSync(project), pluginRelDir)].map((p) => p.replace(/\/+$/, '')) : [])])];
    const read = await readTrace({ streamPath, roots, relDirs: swapped ? [pluginRelDir] : [], env: childEnv });
    if (!read.ok) return { ...base, status: 'no-result', cost: r.digest?.result?.cost ?? 0, init, reason: `读不了这个会话的日志：${read.why}` };
    const trace = read.trace;
    writeFileSync(join(dir, 'trace.json'), JSON.stringify(trace, null, 2));
    const cost = r.digest?.result?.cost ?? trace.cost_usd ?? 0;
    const loaded = loadedSkills(Object.keys(trace.skills ?? {}), init.skills);
    return { ...base, status: 'ok', cost, init: { plugins: init.plugins }, unknown: unknownSkills(c, init.skills), trace, judged: judgeRoute(c, { loaded, pluginFiles: trace.plugin_files ?? {} }) };
  } finally {
    staged.remove();
    rmSync(dirname(project), { recursive: true, force: true });
    if (home) rmSync(dirname(home.dir), { recursive: true, force: true });
  }
}

/** One case: a session, and a second one from a fresh copy when the first did not pass. Returns the case's result record. */
async function runCase({ c, t, clone, opts, runDir, childEnv }) {
  const attempts = [];
  let outcome = 'fail';
  for (let n = 1; n <= 2; n++) {
    process.stdout.write(`— ${c.name}${n > 1 ? '（重跑）' : ''} …`);
    const a = await runAttempt({ c, t, clone, opts, runDir: join(runDir, c.name), n, childEnv });
    attempts.push(a);
    console.log(` ${a.status === 'ok' ? `${a.judged.pass ? '加载对了' : '没对上'}，${a.trace.turns ?? '?'} 轮，${usd(a.cost)}，${a.wallS} 秒${a.stopped ? `，${a.stopped}` : ''}` : `没有产出（${a.reason}）`}`);
    if (a.status !== 'ok') { outcome = 'no-result'; break; }
    if (a.unknown.length) { outcome = 'format-error'; break; }
    if (a.judged.pass) { outcome = 'pass'; break; }
  }
  const last = attempts[attempts.length - 1];
  const cost = attempts.reduce((s, a) => s + (a.cost ?? 0), 0);
  const rerun = attempts.length > 1;
  const known = c.known_fail ?? null;
  const record = {
    case: c.name, outcome, ok: outcome === 'pass' || (outcome === 'fail' && known != null), known_fail: known, rerun, cost,
    plugins: last.init?.plugins ?? null, attempts: attempts.map(({ status, reason, stopped, cost: ac, wallS, init, unknown, trace, judged, runDir: rd }) => ({ status, reason, stopped, cost: ac, wall_s: wallS, plugins: init?.plugins, unknown_names: unknown, loaded: judged?.loaded, missing_skills: judged?.missingSkills, extra_skills: judged?.extraSkills, missing_references: judged?.missingReferences, trace, run_dir: rd })),
  };
  record.lines = describeResult(c, record, attempts);
  return record;
}

/** What is printed (and kept) for a case's result; `attempts` are the session records, the last one is what decided it. */
export function describeResult(c, record, attempts) {
  const last = attempts[attempts.length - 1];
  if (record.outcome === 'pass') {
    if (!record.rerun) return [`✓ ${c.name}：过`];
    return [`✓ ${c.name}：过（重跑过一次：第一次没对上——${failureLines(c, attempts[0].judged).slice(1).join('；')}；第二次对了）`];
  }
  if (record.outcome === 'no-result') return [`✗ ${c.name}：没有产出：${last.reason}`];
  if (record.outcome === 'format-error') return [`✗ ${c.name}：用例格式错：${last.unknown.join('、')} 不在会话的 skill 列表里（init 事件里没有这个名字）；改成列表里有的名字，或者这个 skill 已经改名、删掉了`];
  const head = `✗ ${c.name}：不过${record.rerun ? '（重跑过一次）' : ''}${record.known_fail != null ? `（已知不过 #${record.known_fail}，不挡）` : ''}`;
  return [head, ...failureLines(c, last.judged).map((l) => `    ${l}`), ...(record.rerun ? ['    两次都不过'] : [])];
}

// ---------- the same content runs once ----------

export const cachePath = (repo, fingerprint) => join(repo, '.tmp', 'route', `${fingerprint}.json`);

const sha256 = (data) => createHash('sha256').update(data).digest('hex');

/** `v` as JSON with every object's keys in order, so the same case hashes the same whatever order its fields were written in. */
const canonical = (v) => JSON.stringify(v, (_k, x) => (x && typeof x === 'object' && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))) : x));

/** A test file of the plugin (`scripts/x.test.mjs`): a session neither reads nor runs it, so it is not part of what a run is a function of. */
export const isTestFile = (rel) => rel.endsWith('.test.mjs');

/**
 * What a run is a function of: the files of the plugin directory as they are in the working tree (tracked files, and untracked ones git does not
 * ignore; a tracked file that is deleted is not there; test files, see `isTestFile`, are left out), the selected cases, and the model. A sha-256
 * hex, 64 characters. Throws when the plugin directory is not in a git repository (the caller then does not cache).
 */
export function contentFingerprint({ pluginDir, cases, model }) {
  const listed = git(pluginDir, 'ls-files', '-z', '--cached', '--others', '--exclude-standard').toString('utf8').split('\0').filter(Boolean);
  const h = createHash('sha256');
  for (const rel of [...new Set(listed)].filter((f) => !isTestFile(f)).sort()) {
    const file = join(pluginDir, rel);
    let st;
    try {
      st = lstatSync(file);
    } catch {
      continue; // tracked, and deleted in the working tree
    }
    if (st.isSymbolicLink()) h.update(`L ${rel}\0${readlinkSync(file)}\n`);
    else if (st.isFile()) h.update(`F ${rel}\0${sha256(readFileSync(file))}\n`);
  }
  h.update('cases\n');
  for (const c of [...cases].sort((a, b) => a.name.localeCompare(b.name))) h.update(`${c.name}\0${canonical(c)}\n`);
  h.update(`model\0${model ?? ''}\n`);
  return h.digest('hex');
}

// ---------- the model of a run ----------

/** The variables that decide the model of a session (`ANTHROPIC_MODEL`) or which id an alias stands for. */
export const MODEL_ENV = ['ANTHROPIC_MODEL', 'ANTHROPIC_DEFAULT_OPUS_MODEL', 'ANTHROPIC_DEFAULT_SONNET_MODEL', 'ANTHROPIC_DEFAULT_HAIKU_MODEL'];

/** Where Claude Code reads the organisation's settings from on this platform. */
export const managedSettingsFile = (platform = process.platform) => (platform === 'darwin'
  ? '/Library/Application Support/ClaudeCode/managed-settings.json'
  : platform === 'win32' ? 'C:\\Program Files\\ClaudeCode\\managed-settings.json' : '/etc/claude-code/managed-settings.json');

const parseSettings = (text) => {
  try {
    const v = JSON.parse(text);
    return v && typeof v === 'object' && !Array.isArray(v) ? v : null;
  } catch {
    return null;
  }
};

const settingsFile = (file) => {
  try {
    return parseSettings(readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
};

/** `.claude/settings.json` of `dir` as of `commit`, or null (not there, not JSON). */
function projectSettingsAt(dir, commit) {
  const r = spawnSync('git', ['show', `${commit}:.claude/settings.json`], { cwd: dir, encoding: 'utf8' });
  return r.status === 0 ? parseSettings(r.stdout) : null;
}

const modelEnvOf = (vars) => Object.fromEntries(MODEL_ENV.filter((k) => typeof vars?.[k] === 'string' && vars[k]).map((k) => [k, vars[k]]));

/**
 * What decides the model each selected case's session runs on, as a string for the fingerprint; null when nothing is set anywhere (the machine's
 * default, which is then not named). `flag` is `--model`, `env` the environment, `cloneOf(name)` the clone a case's session is copied from,
 * `managedFile` the organisation's settings file. The precedence is Claude Code's: the flag, `ANTHROPIC_MODEL`, then the settings' `model`
 * (organisation, project, user); the settings' `model` is left out when the flag or `ANTHROPIC_MODEL` already decides, so changing it then
 * does not miss the cache.
 */
export function modelKey({ flag, env, cases, cloneOf, managedFile = managedSettingsFile() }) {
  const configDir = env.CLAUDE_CONFIG_DIR || join(env.HOME || homedir(), '.claude');
  const user = settingsFile(join(configDir, 'settings.json'));
  const managed = settingsFile(managedFile);
  const decided = Boolean(flag) || Boolean(env.ANTHROPIC_MODEL);
  const perCase = {};
  for (const c of cases) {
    const project = projectSettingsAt(cloneOf(c.name), c.commit);
    const model = [managed, project, user].map((l) => l?.model).find((m) => typeof m === 'string' && m);
    const settingsEnv = Object.assign({}, ...[user, project, managed].map((l) => modelEnvOf(l?.env)));
    const entry = { ...(decided || !model ? {} : { model }), ...(Object.keys(settingsEnv).length ? { env: settingsEnv } : {}) };
    if (Object.keys(entry).length) perCase[c.name] = entry;
  }
  const processEnv = modelEnvOf(env);
  if (!flag && !Object.keys(processEnv).length && !Object.keys(perCase).length) return null;
  return canonical({ flag: flag ?? null, env: processEnv, cases: perCase });
}

/** The models the cached sessions ran on (the `model` of each attempt's trace), sorted. */
export function modelsRan(results, cases) {
  const found = new Set();
  for (const c of cases) for (const a of results?.[c.name]?.attempts ?? []) if (a.trace?.model) found.add(a.trace.model);
  return [...found].sort();
}

/** The head commit of `repo` (only recorded with a result, to say where it was made), or null. */
function headOf(repo) {
  const r = spawnSync('git', ['rev-parse', 'HEAD'], { cwd: repo, encoding: 'utf8' });
  return r.status === 0 ? r.stdout.trim() : null;
}

function readCache(file, fingerprint) {
  try {
    const stored = JSON.parse(readFileSync(file, 'utf8'));
    return stored.fingerprint === fingerprint ? stored : null;
  } catch {
    return null;
  }
}

// ---------- the command line ----------

function parseArgs(argv) {
  const o = { list: false, case: null, all: false, changed: null, repo: null, afterPlugin: null, casesRoot: null, worktree: null, homeRepo: null, model: null, budget: DEFAULT_BUDGET, dyna: null, out: DEFAULT_OUT };
  const val = (i) => {
    if (i >= argv.length) throw new Error(`${argv[i - 1]} needs a value`);
    return argv[i];
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--list') o.list = true;
    else if (a === '--all') o.all = true;
    else if (a === '--case') o.case = val(++i);
    else if (a === '--changed') o.changed = val(++i);
    else if (a === '--repo') o.repo = resolve(val(++i));
    else if (a === '--after-plugin') o.afterPlugin = resolve(val(++i));
    else if (a === '--cases-root') o.casesRoot = resolve(val(++i));
    else if (a === '--worktree') o.worktree = resolve(val(++i));
    else if (a === '--home-repo') o.homeRepo = resolve(val(++i));
    else if (a === '--model') o.model = val(++i);
    else if (a === '--dyna') o.dyna = resolve(val(++i));
    else if (a === '--out') o.out = resolve(val(++i));
    else if (a === '--budget') {
      o.budget = Number(val(++i));
      if (!Number.isFinite(o.budget) || o.budget <= 0) throw new Error('--budget 要写一个大于 0 的美元数');
    } else throw new Error(`unknown argument: ${a}`);
  }
  if ([o.list, o.all, o.case != null, o.changed != null].filter(Boolean).length !== 1) throw new Error('要选一种模式（只能一个）：--list | --case <名字> | --all | --changed <基准>');
  return o;
}

/** Where the repository under test, the plugin and the cases are; `--worktree` fills in what was not given on its own. */
function resolveTargets(o) {
  const t = { afterPlugin: o.afterPlugin, casesRoot: o.casesRoot, repo: o.repo, homeRepo: o.homeRepo };
  if (o.worktree) {
    t.repo ??= o.worktree;
    t.afterPlugin ??= join(o.worktree, 'idea-loop');
    t.casesRoot ??= join(o.worktree, 'idea-loop', 'evals', 'route');
  }
  t.afterPlugin ??= PLUGIN_ROOT;
  t.casesRoot ??= HERE;
  t.repo ??= git(t.afterPlugin, 'rev-parse', '--show-toplevel').toString('utf8').trim();
  return t;
}

const pluginNameOf = (dir) => {
  try {
    return JSON.parse(readFileSync(join(dir, '.claude-plugin', 'plugin.json'), 'utf8')).name || basename(dir);
  } catch {
    return basename(dir);
  }
};

export async function main(argv = process.argv.slice(2), env = process.env) {
  let opts;
  let t;
  try {
    opts = parseArgs(argv);
    t = resolveTargets(opts);
  } catch (e) {
    console.error(e.message);
    return 2;
  }
  if (opts.dyna) process.env.IDEA_LOOP_DYNA_BIN = opts.dyna;

  const entries = readRouteCases(t.casesRoot);
  const problems = routeProblems(entries);
  if (opts.list) {
    for (const { c } of entries.filter((e) => e.c)) {
      console.log(`${c.name}${c.known_fail != null ? `  [已知不过 #${c.known_fail}]` : ''}\n  项目：${c.repo ?? '（本仓库）'}  提交：${c.commit}\n  原话：${c.prompt}\n  必须加载：${(c.expect_skills ?? []).join('、')}${c.forbid_skills?.length ? `  不该加载：${c.forbid_skills.join('、')}` : ''}${c.expect_references?.length ? `  必须读到：${c.expect_references.join('、')}` : ''}\n`);
    }
    for (const p of problems) console.log(`格式问题 ${p.case}: ${p.field}: ${p.message}`);
    return problems.length ? 2 : 0;
  }
  if (problems.length) {
    for (const p of problems) console.error(`${p.case}: ${p.field}: ${p.message}`);
    console.error('用例格式有问题，一个会话也没起。');
    return 2;
  }

  // which cases
  const all = entries.map((e) => e.c);
  let selected;
  if (opts.case != null) {
    selected = all.filter((c) => c.name === opts.case);
    if (!selected.length) {
      console.error(`no case "${opts.case}"; cases: ${all.map((c) => c.name).join(', ') || '(none)'}`);
      return 2;
    }
  } else if (opts.all) {
    selected = all;
  } else {
    const pluginRel = pluginRelDirOf(t.afterPlugin);
    let change;
    let changedCases;
    try {
      const { changes, read } = diffOfSkills(t.repo, pluginRel, opts.changed);
      change = changeOfSkills({ changes, read, plugin: pluginNameOf(t.afterPlugin) });
      changedCases = changedCaseNames(t.repo, relative(realpathSync(t.repo), realpathSync(t.casesRoot)), opts.changed);
    } catch (e) {
      console.error(`读不了 ${opts.changed} 到现在的改动：${e.message.trim().split('\n')[0]}`);
      return 2;
    }
    const picked = selectByChange(all, change, changedCases);
    if (!picked.cases.length) {
      console.log('没有要跑的路由用例：这次改动没碰 skill，碰到的 skill 没有用例期望它，也没有新增或改动的用例。');
      return 0;
    }
    console.log(picked.why);
    selected = picked.cases;
  }
  if (!selected.length) {
    console.log('没有路由用例。');
    return 0;
  }

  // the environment each selected case needs, before anything is spent
  const homeDir = homeDirOf(env);
  const clones = new Map();
  const missing = [];
  for (const c of selected) {
    const r = cloneFor(c, { repo: t.repo, homeDir, env });
    if (r.problem) missing.push(`环境缺 ${r.problem}`);
    else clones.set(c.name, r.dir);
    const noHome = homeProblem(c, { homeRepo: t.homeRepo ?? homeDir });
    if (noHome) missing.push(`环境缺 ${noHome}`);
  }
  if (missing.length) {
    for (const m of missing) console.error(m);
    console.error('一个会话也没起。');
    return 2;
  }
  t.homeRepo ??= homeDir;

  // the same content, the same selection, the same model: print what was found last time
  let fingerprint = null;
  try {
    fingerprint = contentFingerprint({ pluginDir: t.afterPlugin, cases: selected, model: modelKey({ flag: opts.model, env: process.env, cases: selected, cloneOf: (name) => clones.get(name) }) });
  } catch {
    console.log('插件目录不在 git 仓库里，算不出内容指纹：这次结果不读也不写缓存。');
  }
  const cacheFile = fingerprint ? cachePath(t.repo, fingerprint) : null;
  const stored = cacheFile ? readCache(cacheFile, fingerprint) : null;
  if (stored && selected.every((c) => stored.results?.[c.name]?.ok)) {
    console.log(`插件目录、这${selected.length}个用例和模型都跟上次一样（内容指纹 ${fingerprint.slice(0, 9)}${stored.head ? `，上次跑在 ${stored.head.slice(0, 9)}` : ''}），上次全过（已知不过的不算），不再起会话，上次的结果：`);
    for (const c of selected) for (const l of stored.results[c.name].lines ?? [`${c.name}：${stored.results[c.name].outcome}`]) console.log(l);
    const ran = modelsRan(stored.results, selected);
    console.log(`上次花费 ${usd(stored.spent)}，实际用的模型 ${ran.length ? ran.join('、') : '没记下'}，文件 ${cacheFile}`);
    return 0;
  }

  console.log(`路由回归：${selected.length} 个用例（${selected.map((c) => c.name).join('、')}），每个最多 ${MAX_TURNS} 轮、${TIMEOUT_MS / 60_000} 分钟，起 agent 或开浏览器就停。预计花费约 ${usd(selected.length * COST_PER_CASE)}（每例按 ${usd(COST_PER_CASE)} 算；不过的重跑一次，最坏再加 ${usd(selected.length * COST_PER_CASE)}）；整轮上限 ${usd(opts.budget)}。`);

  const started = Date.now();
  const runId = new Date().toISOString().replace(/[-:]/g, '').replace(/\..*$/, '');
  const runDir = join(opts.out, runId);
  mkdirSync(runDir, { recursive: true });
  console.log(`run dir: ${runDir}`);
  const ghConfigDir = join(runDir, 'gh-config');
  mkdirSync(ghConfigDir, { recursive: true });
  const childEnv = replayChildEnv(process.env, ghConfigDir);

  const results = [];
  const notRun = [];
  let spent = 0;
  for (const c of selected) {
    if (spent >= opts.budget) {
      notRun.push(c.name);
      continue;
    }
    const r = await runCase({ c, t, clone: clones.get(c.name), opts, runDir, childEnv });
    spent += r.cost;
    results.push(r);
    for (const l of r.lines) console.log(l);
  }

  const passed = results.filter((r) => r.outcome === 'pass').length;
  const elapsed = Math.round((Date.now() - started) / 1000);
  console.log(`\n${passed}/${selected.length} 个用例过，花费 ${usd(spent)}（上限 ${usd(opts.budget)}），耗时 ${elapsed} 秒。`);
  const blocking = results.filter((r) => !r.ok);
  for (const r of results.filter((x) => x.ok && x.outcome === 'fail')) console.log(`不挡：${r.case} 已知不过 #${r.known_fail}（上面写了缺什么、多了什么）`);
  if (notRun.length) console.log(`没跑（整轮上限 ${usd(opts.budget)} 到了，算不过）：${notRun.join('、')}`);
  if (blocking.length) console.log(`不过：${blocking.map((r) => r.case).join('、')}`);

  if (cacheFile) {
    const merged = { ...(stored?.results ?? {}) };
    for (const r of results) merged[r.case] = r;
    mkdirSync(dirname(cacheFile), { recursive: true });
    writeFileSync(cacheFile, JSON.stringify({ fingerprint, head: headOf(t.repo), model: opts.model ?? null, ranAt: new Date().toISOString(), spent, budget: opts.budget, plugins: results.find((r) => r.plugins)?.plugins ?? null, results: merged }, null, 2));
    console.log(`结果存在 ${cacheFile}`);
  }

  if (results.some((r) => r.outcome === 'no-result')) return 5;
  if (results.some((r) => r.outcome === 'format-error')) return 2;
  return notRun.length || blocking.length ? 1 : 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  cleanUpOnInterrupt();
  process.exitCode = await main();
}
