#!/usr/bin/env node
/**
 * retro replay runner: did a rule change make the skill behave differently, on the input where it once went wrong?
 *
 * For one replay case (cases/<case>/case.json) it
 *   1. copies the project as it was at the case's commit into /tmp, twice (one copy per side);
 *   2. runs `claude -p` in each copy (through `dyna agent claude run`) with the case's prompt, once with the PRE-change plugin
 *      (the base branch's idea-loop/) and once with the POST-change plugin (this working tree's idea-loop/);
 *   3. starts a judge that reads both products (anonymised as A and B, in a random order each time) and answers the
 *      case's yes/no question, quoting where in the product it found the answer; only the judge is told
 *      where the skill hands the thing to the human (the case's `stop_at`). The judge is Codex (a different model family
 *      from the two runs): `dyna agent codex run`, read-only, with the prompt in a file. When no Codex is found the runner says
 *      so before it starts ("没找到 Codex，评委用 Claude") and judges with `claude -p` as before; a Codex judge that gives
 *      nothing also falls back to Claude. `result.json` records `judge` (`codex` / `claude`) and `afterIs` (the letter the
 *      post-change product had), which is how the answers are turned back into pre-change / post-change.
 *
 * Before a run starts, the files the change touched in the plugin are put into the project copy: every file that differs between
 * the pre-change and post-change plugin (added, edited or deleted, anywhere in the plugin dir except its top-level `evals/`, which holds the replay cases and eval material themselves) is replaced by the version of the side being run
 * (written when that side has it, removed when it does not), but only when the case's commit holds that plugin at the plugin's
 * relative dir in its repository (a `.claude-plugin/plugin.json` there with the post-change plugin's `name`; a plugin outside a git repo
 * is taken to sit at `<repo root>/<its dir name>`). Other plugin files and the rest of the project stay as the commit had them, and
 * this happens before the project's initial commit, so what the run wrote does not list the swapped files. Without it, a run that reads the
 * plugin's files straight out of the project would read the same old rule on both sides.
 *
 * Before the judge, the runner checks that the post-change run used the change: the change set is the files added or modified
 * under the plugin's `skills/` and `agents/` between the pre-change and the post-change plugin; the run used it when its event
 * stream (main session and sub-agents) reads one of them (a Read, or a Bash command naming its full path, its path relative to the project, or a wildcard path that points at it; the project's own copy of the plugin counts as a place the post-change plugin sits), calls a skill one of them
 * belongs to (Skill tool, or a prompt that starts with that skill's slash command), or starts an agent one of them defines (Agent
 * tool), or when one of them is a file the plugin's SessionStart hook injects (runtime, its reference: the session has
 * them from the start, nothing shows it; a read or call in the stream is reported first). Used: the judge's answer decides as before, and `result.json` records what was hit (`exercised`). Not used: the judge still
 * runs (its answers stay in the result for the human) but the outcome is `not-exercised` ("用例没测到改动"), exit 1, not a pass.
 * An empty change set (only scripts changed) is recorded as "不适用" and the judge decides.
 *
 * The input is only the human's words: the two runs get exactly the case's `prompt` (a case whose prompt says it is a
 * test is refused), and each runs in `<tmp dir>/<random>/<project name>`, a path with nothing about retro, replay, before
 * or after in it. The plugin it loads is copied to `<tmp dir>/<random>/<plugin dir name>` first (`--plugin-dir` points there,
 * so a skill's "Base directory" shows no such word either), without the plugin's top-level `evals/` (the cases and their
 * material), and the copy is deleted when the run is over. A case that declares other plugins (`plugins` in case.json) has each of
 * them copied the same way and loaded with its own `--plugin-dir`, each side its own version (see extraPluginsOf). What the runs leave behind (the project copy, event streams, products, results) is under the run dir,
 * where the agent does not look. No run is told where to stop: an agent that hands its work to the human ends its turn,
 * and the timeout is the backstop.
 * Pre-change "no" and post-change "yes" is a pass. Pre-change "yes" means the case never showed the
 * problem ("用例没抓住问题"), which is not a pass. A guard case (`guard: true` in case.json, see cases.mjs) is the other way round: it watches that
 * the change does not reach too far, so the pre-change answer is not asked to be "no" and the post-change "yes" alone is a pass.
 * A goal case (`goal_from` in case.json instead of `quote`) is judged the same way; its pre-change "yes" reads "不过：改前就做得到".
 * A human can overrule a judgement: see --settle.
 *
 * No process the runner starts (the two runs, the judge, Codex) has a `gh` login: they get this process's environment without any
 * variable whose name, split on `_` (any case), has a `GH` or `GITHUB` part and a `TOKEN` or `PAT` part (`GH_TOKEN`, `GITHUB_TOKEN`,
 * `GITHUB_PERSONAL_ACCESS_TOKEN`, `GH_PAT`, ...), and with `GH_CONFIG_DIR` pointing at an empty dir under the run dir. The project copy stands at the case's commit, but a `gh` read would still answer from the machine's login with
 * what happened after it (an issue closed since, a PR merged since); without a login every `gh` read fails. The environment is
 * made by `replayChildEnv` in replay.mjs; this process's own environment and the machine's login are untouched. Not stopped:
 * reading the public repository's web pages (WebFetch, `curl`).
 *
 * Why `claude -p` and not a sub-agent: a sub-agent loads the installed plugin, not the branch being checked;
 * `--plugin-dir` is what points a session at a branch.
 *
 *   node idea-loop/evals/retro/retro-replay.mjs --list
 *   node idea-loop/evals/retro/retro-replay.mjs --case <name> [--base main] [--repo <dir>] [--home-repo <dir>] [--before-dyna <bin>] [--after-dyna <bin>] [--out <dir>] [--model <alias>]
 *   node idea-loop/evals/retro/retro-replay.mjs --settle <name> --run <run dir>
 *
 * The knowledge base lives in idea-loop's home (`projects/<名字>/docs/`, IDEA_LOOP_HOME points at it), not in the code repository, and
 * the post-change plugin reads only home. So every session the runner starts is given its own temporary home (a git repo under the
 * temp dir, deleted with the run; a copy stays under the run dir as `<side>/home`) and IDEA_LOOP_HOME points at it. Nothing of this
 * machine's own home is reachable through it. Where the temporary home comes from depends on the case:
 *   - an old case (no `home_commit`; its commit is from before the knowledge base moved): the post-change run gets a home built out
 *     of that commit: its `docs/` and bootstrap files (DEVELOPMENT.md, REVIEW.md, …) copied into `projects/<名字>/`, the project list
 *     naming this project (remote: the case repository's `origin`; path: the project copy the run works in). A pre-change plugin from
 *     before 0.2.0 reads the same files from the code repository, so it gets an empty home; one that already reads them from home
 *     (`pluginReadsHome`) gets the same built home as the post-change run. The project copy has that `origin` too, with a push url that
 *     goes nowhere. The judge sees what the run wrote in the workspace and what it wrote or committed in its home.
 *   - a case with `home_commit` (see cases.mjs): both runs get a copy cut from that commit of the home repository, whose location is
 *     `--home-repo <dir>` (required for such a case; the runner refuses before starting a session when it is missing or lacks the
 *     commit). The list line for this project's repository is pointed at the project copy.
 * The conversion from a code repository's `docs/` to a home exists only here; no skill and no script has it.
 *
 * The fixed text (home's AGENTS.md sections 思考与决策 / 沟通 / 证据, which `/idea-loop:setup` writes with `dyna home config apply --only rules`)
 * goes the same way, per side: a side whose plugin has `skills/engineering/setup/references/home-rules.md` gets its home written by that
 * same command (run with that plugin, a throwaway HOME, the side's `dyna`), and the sections are also put in the project copy's
 * `.claude/CLAUDE.md` (committed in the starting state), because a replayed session cannot be given another `~/.claude/CLAUDE.md`,
 * which is where a real session reads home's AGENTS.md from. The pre-change plugin has no such file: its home has no such sections.
 * Everything else in this machine's `~/.claude/CLAUDE.md` still reaches both sides, as it did in the session the case comes from.
 * `--before-dyna <bin>` / `--after-dyna <bin>` set `IDEA_LOOP_DYNA_BIN` for that side's session (and, after, for the command above): a plugin
 * calls the command line it was written against (the pre-change plugin's SessionStart hook injects what that version's `dyna` injects).
 *
 * A case with `browser: true` (see cases.mjs) gets a browser in both sides' project copy, as part of the starting state: `.mcp.json` gets a
 * headless, isolated playwright server and `.claude/settings.json` gets `enableAllProjectMcpServers: true`, both merged into what the case's
 * commit already has there (see `seedBrowser`). Without the field neither file is touched.
 *
 * A case with `fixture` (see cases.mjs) gets the files of that folder of the case folder in both sides' project copy, at the same relative paths, as part
 * of the starting state too (see `seedFixture`). `home_fixture` is the same for the temporary home's project directory (`projects/<name>/`), see `prepareHome`.
 *
 * Where the plugin under test and the cases are: `--worktree <dir>` says "this worktree" and stands for
 * `--repo <dir> --after-plugin <dir>/idea-loop --cases-root <dir>/idea-loop/evals/retro`; each can still be given
 * on its own. Run from the plugin's own copy, with none of them given, it tests that copy. Run from the installed
 * copy (`~/.idea-loop/bin/`, see `dyna retro install`) it has no copy of its own to test and asks for one.
 *
 * Only small cases run by `--case`. A case marked large is not run: the runner says how the orchestrator runs it once the PR
 * is open (`--run-large --pr <N>`) and exits 3.
 * A case marked small whose run starts an agent or opens a browser is stopped on the spot, relabelled large
 * in its case.json, and also exits 3.
 *
 * Large cases, run on the spot after the PR is open (the orchestrator of idea-loop:implement does it, in the background, and waits for it to exit):
 *
 *   node ~/.idea-loop/bin/retro-replay.mjs --run-large --pr <N> --worktree <dir> (--case <name> | --cases a,b) [--base main] [--timeout-min 45]
 *
 * It runs the named cases (large or small) one after the other, at any hour; nothing is stopped for starting an agent or
 * opening a browser and no case.json is relabelled; `--timeout-min` defaults to 45 here (20 everywhere else). `--pr` is
 * required: the result is appended to that PR's review loop file (`<worktree>/.tmp/review-loop/<N>.md`) as one `规则回放`
 * entry (the directory is `--worktree`, else `--repo`, else the repository root of the current directory) and the output
 * says which file. It sends no session message and no notification: whoever started it reads its output and the file.
 * Exit codes: 0 all passed · 1 some did not · 2 no `--pr`, no case, or a case that does not exist or is
 * malformed (no session is started) · 4 / 5 when a judge or a session gave nothing (5 wins over 4, 4 over 1).
 *
 * Exit codes of the other modes: 0 pass · 1 not a pass (the change did not fix it / the case missed the problem / the run did not use the change) ·
 *             2 bad arguments or a malformed case · 3 a large case, left to `--run-large` · 4 judge gave no usable answer ·
 *             5 a session produced no result.
 *
 * Subtraction ablation mode (blind audit of reference docs or rule sections, without mutating the repo):
 *
 *   node idea-loop/evals/retro/retro-replay.mjs --ablate <path> [--ablate-section <heading>] (--case <name> | --cases a,b) [--runs 3] [--threshold 0.5] [--worktree <dir>] [--out <dir>]
 *
 * Copies the plugin into an isolated temp dir with `<path>` (a file or directory relative to the plugin) deleted, or with
 * `--ablate-section <heading>` stripped from that markdown file, leaving the working tree untouched. For each case it runs
 * `--runs` (default 3) independent paired trials comparing baseline A (full plugin) vs ablated B (target removed), audits
 * every baseline event stream for actual reads of the ablated file(s) (surfacing 0-read dead docs), has the blind judge
 * score both anonymous products 0-10 in a random order, applies the pre-registered `--threshold` (default 0.5: baseline
 * median must beat ablated median by at least the margin to keep, else prune candidate), and writes `ablation-result.json`
 * and `ablation-report.md` under `<out>/ablation/<runId>`. Exit codes: 0 completed (keep/prune) · 2 bad arguments, invalid
 * target/section, or malformed case · 4 judge gave no usable score · 5 a session produced no result.
 *
 * Every `claude -p` and `codex exec` this runner starts goes through `dyna agent claude run` / `dyna agent codex run`: they close stdin,
 * enforce the timeout, end the whole process tree when the session exits or runs out of time, and (claude) digest the event stream.
 * The command is `IDEA_LOOP_DYNA_BIN`, else `~/.idea-loop/bin/dyna`, else `dyna` on PATH.
 *
 * `RETRO_CLAUDE_BIN` replaces the `claude` command, `RETRO_CODEX_BIN` the `codex` command (a path that does
 * not exist means "no Codex"; with `RETRO_CLAUDE_BIN` set and this one not, the runner does not look for a real Codex either: a stand-in
 * `claude` means a test, and the stand-in judges), and `RETRO_JUDGE_ORDER` (`after-first` / `before-first`) fixes the A/B order: the tests use these.
 */

import { cpSync, existsSync, mkdirSync, readdirSync, readFileSync, readSync, openSync, closeSync, realpathSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { randomBytes, randomInt } from 'node:crypto';
import { homedir, tmpdir } from 'node:os';
import { basename, delimiter, dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { spawn, spawnSync } from 'node:child_process';
import { checkCasesDir, loadCases, revealingWordsIn, validateCase } from './cases.mjs';
import { appendReplayResults, describeExercised, reviewLoopPath, summarizeResults } from './queue.mjs';
import {
  DEFAULT_ABLATION_RUNS, DEFAULT_ABLATION_THRESHOLD, ablationVerdictsBySide, aggregateReadAudits, applyExercised, auditTranscriptReads,
  buildAblationJudgePrompt, buildArtifact, buildJudgePrompt, buildWorkerPrompt, codexJudgeOutcome, decideAblationVerdict, decideOutcome, estimateAblationCostUsd,
  estimateCostUsd, exercisedBy, fileBody, formatAblationReport, homeAgentsMd, homeCopyEntries, homeProjectName, homeRemote, homeSourceOf,
  normalizeAblationTarget, parseAblationVerdict, parseOverrides, parseVerdict, productsInOrder, projectMapMd, registerProject, relabelLarge,
  removeMarkdownSection, replayChildEnv, BROWSER_MCP_SERVER, RULES_FILE, RULES_MEMORY_FILE, rulesMemoryMd, sectionsOf, settleVerdicts,
  verdictsBySide, withDyna, withHome,
} from './replay.mjs';

const HERE = dirname(fileURLToPath(import.meta.url));
const PLUGIN_ROOT = resolve(HERE, '..', '..');
const DEFAULT_OUT = '/tmp/idea-loop-retro';
const CLAUDE = process.env.RETRO_CLAUDE_BIN || 'claude';
/** The model and effort the Codex judge runs with: the same the Codex processes of pr-review's round use. */
const CODEX_ARGS = ['--model', 'gpt-5.6-sol', '--effort', 'high'];

/** The `dyna` that starts the sessions: `IDEA_LOOP_DYNA_BIN`, else the installed one, else the one on PATH. */
function dynaBin() {
  if (process.env.IDEA_LOOP_DYNA_BIN) return process.env.IDEA_LOOP_DYNA_BIN;
  const installed = join(homedir(), '.idea-loop', 'bin', 'dyna');
  return existsSync(installed) ? installed : 'dyna';
}

/** An executable called `name` on PATH, or null. */
function onPath(name) {
  for (const dir of (process.env.PATH ?? '').split(delimiter)) {
    if (dir && existsSync(join(dir, name))) return join(dir, name);
  }
  return null;
}

/** Run `dyna <args>` to the end; resolves `{ status, stdout, stderr }` (status null when dyna could not be started). */
function runDyna(args, { cwd, env }) {
  return new Promise((resolvePromise) => {
    const child = spawn(dynaBin(), args, { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] });
    let stdout = '';
    let stderr = '';
    child.stdout.on('data', (d) => { stdout += d; });
    child.stderr.on('data', (d) => { stderr += d; });
    child.on('error', (e) => { stderr += String(e); });
    child.on('close', (status) => resolvePromise({ status, stdout, stderr }));
  });
}
/** The runtime the replayed sessions run in: they inherit this process's environment, so the hook detects it the same way (`dyna runtime name`). null for an unknown forced name. */
async function sessionRuntime() {
  const r = await runDyna(['runtime', 'name'], { env: process.env });
  return r.status === 0 && r.stdout.trim() ? r.stdout.trim() : null;
}

/** A session's timeout in minutes: 20 for a small case, 45 for `--run-large` (large cases take longer). */
const DEFAULT_TIMEOUT_MIN = 20;
const RUN_LARGE_TIMEOUT_MIN = 45;

export function parseArgs(argv) {
  const o = {
    list: false, case: null, settle: null, run: null, base: null, repo: null, out: DEFAULT_OUT, model: null, timeoutMin: null,
    casesRoot: null, beforePlugin: null, afterPlugin: null, worktree: null, runLarge: false, pr: null, cases: null, homeRepo: null,
    beforeDyna: null, afterDyna: null, ablate: null, ablateSection: null, runs: null, threshold: null, timeoutMinExplicit: false,
  };
  const val = (i) => {
    if (i >= argv.length) throw new Error(`${argv[i - 1]} needs a value`);
    return argv[i];
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--list') o.list = true;
    else if (a === '--case') o.case = val(++i);
    else if (a === '--settle') o.settle = val(++i);
    else if (a === '--run') o.run = resolve(val(++i));
    else if (a === '--base') o.base = val(++i);
    else if (a === '--repo') o.repo = resolve(val(++i));
    else if (a === '--out') o.out = resolve(val(++i));
    else if (a === '--model') o.model = val(++i);
    else if (a === '--timeout-min') {
      o.timeoutMin = Number(val(++i));
      o.timeoutMinExplicit = true;
    }
    else if (a === '--cases-root') o.casesRoot = resolve(val(++i));
    else if (a === '--before-plugin') o.beforePlugin = resolve(val(++i));
    else if (a === '--after-plugin') o.afterPlugin = resolve(val(++i));
    else if (a === '--worktree') o.worktree = resolve(val(++i));
    else if (a === '--run-large') o.runLarge = true;
    else if (a === '--pr') o.pr = Number(val(++i));
    else if (a === '--home-repo') o.homeRepo = resolve(val(++i));
    else if (a === '--before-dyna') o.beforeDyna = resolve(val(++i));
    else if (a === '--after-dyna') o.afterDyna = resolve(val(++i));
    else if (a === '--cases') o.cases = val(++i).split(',').map((x) => x.trim()).filter(Boolean);
    else if (a === '--ablate') o.ablate = val(++i);
    else if (a === '--ablate-section') o.ablateSection = val(++i);
    else if (a === '--runs') o.runs = Number(val(++i));
    else if (a === '--threshold') o.threshold = Number(val(++i));
    else throw new Error(`unknown argument: ${a}`);
  }
  o.timeoutMin ??= o.runLarge ? RUN_LARGE_TIMEOUT_MIN : DEFAULT_TIMEOUT_MIN;
  return o;
}

/**
 * Where the repo to copy the project from, the plugin under test and the cases are. `--worktree` fills in whatever was
 * not given on its own; with neither, the runner's own copy is the one under test, if it has one.
 */
function resolveTargets(o, { needPlugin = true, needCases = true } = {}) {
  const t = { repo: o.repo, afterPlugin: o.afterPlugin, casesRoot: o.casesRoot, homeRepo: o.homeRepo };
  if (o.worktree) {
    t.repo ??= o.worktree;
    t.afterPlugin ??= join(o.worktree, 'idea-loop');
    t.casesRoot ??= join(o.worktree, 'idea-loop', 'evals', 'retro');
  }
  if (!t.afterPlugin && needPlugin) {
    if (!existsSync(join(PLUGIN_ROOT, '.claude-plugin'))) throw new Error('这份 runner 是装在固定位置的拷贝，没有自己的插件可测：用 --worktree <dir>（或 --after-plugin 加 --cases-root）指明要测的那份');
    t.afterPlugin = PLUGIN_ROOT;
  }
  if (!t.casesRoot && needCases) {
    if (!existsSync(join(HERE, 'cases'))) throw new Error('这份 runner 旁边没有 cases/：用 --worktree <dir>（或 --cases-root）指明用例在哪');
    t.casesRoot = HERE;
  }
  return t;
}

function sh(cwd, cmd, args, input) {
  const r = spawnSync(cmd, args, { cwd, input, maxBuffer: 1 << 30 });
  if (r.status !== 0) throw new Error(`${cmd} ${args.join(' ')} failed: ${r.stderr?.toString()}`);
  return r.stdout;
}

const git = (cwd, ...args) => sh(cwd, 'git', ['-c', 'user.name=retro', '-c', 'user.email=retro@example.invalid', ...args]);

/** Unpack `git archive <treeish>` of `repo` into a fresh `dest`. */
function extractArchive(repo, treeish, dest) {
  rmSync(dest, { recursive: true, force: true });
  mkdirSync(dest, { recursive: true });
  sh(dest, 'tar', ['-x', '-C', dest], git(repo, 'archive', treeish));
}

/**
 * The project as it was at the case's commit, as its own git repo so the files the run adds can be listed. `beforeCommit` runs
 * on the unpacked files, before the initial commit: what it changes is part of the project's starting state, not something the
 * run wrote.
 */
function prepareProject(repo, commit, dest, beforeCommit) {
  extractArchive(repo, commit, dest);
  beforeCommit?.(dest);
  git(dest, 'init', '-q');
  git(dest, 'add', '-A');
  git(dest, 'commit', '-q', '-m', `project at ${commit}`);
}

/** A push to this goes nowhere: the project copy has the case repository's `origin` so home can tell which project it is, but a run must not be able to push to it. */
const NO_PUSH_URL = 'file:///nonexistent/no-push';

/** The remote of `repo` (its `origin`), or null. */
function originOf(repo) {
  const r = spawnSync('git', ['remote', 'get-url', 'origin'], { cwd: repo, encoding: 'utf8' });
  return r.status === 0 ? r.stdout.trim() : null;
}

/** Give the project copy an `origin` (what `dyna home` matches against home's project list) that cannot be pushed to. */
function connectOrigin(project, remote) {
  git(project, 'remote', 'add', 'origin', remote);
  git(project, 'remote', 'set-url', '--push', 'origin', NO_PUSH_URL);
}

/**
 * The home one side's session is given, as a git repo in a fresh temp dir with one commit (so what the run adds or commits to it
 * can be listed afterwards). `homeSourceOf` says where it comes from:
 *   'project-docs'  an old case: the case commit's `docs/` and bootstrap files go into `projects/<name>/`, the project list has this
 *                   project (remote: the case repository's `origin`, path: the project copy the run works in)
 *   'home-commit'   the case's `home_commit`, cut from the home repository `t.homeRepo`; the list line of this project's repository is
 *                   pointed at the project copy, nothing else is changed
 *   'empty'         nothing: no project is listed
 * On top of that, a side whose `plugin` carries the fixed text (RULES_FILE) has it written into the home's AGENTS.md (see
 * applyHomeRules) before the commit: the home of the pre-change plugin has no such sections, the post-change plugin's has them.
 * Returns `{ dir, source, base, rules }`; `base` is the commit it starts from (null for 'empty' without the fixed text), `rules` the
 * text of the sections written ('' when none).
 */
export function prepareHome({ c, side, t, project, name, plugin = null, dyna = null, env = process.env }) {
  const source = homeSourceOf(c, side, { readsHome: pluginReadsHome(plugin) });
  const dir = workDirFor('home');
  const withRules = Boolean(plugin) && existsSync(join(plugin, RULES_FILE));
  if (source === 'empty' && !withRules) return { dir, source, base: null, rules: '' };
  const key = homeProjectName(name);
  const entry = { name: key, path: project, remote: homeRemote(originOf(t.repo), name) };
  if (source === 'project-docs') {
    git(dir, 'init', '-q', '-b', 'main');
    const copied = homeCopyEntries(git(t.repo, 'ls-tree', '--name-only', c.commit).toString('utf8').split('\n').filter(Boolean));
    const projectDir = join(dir, 'projects', key);
    mkdirSync(projectDir, { recursive: true });
    if (copied.length) sh(projectDir, 'tar', ['-x', '-C', projectDir], git(t.repo, 'archive', c.commit, '--', ...copied));
    writeFileSync(join(dir, 'AGENTS.md'), homeAgentsMd(entry));
    writeFileSync(join(projectDir, 'AGENTS.md'), projectMapMd({ name: key, path: project, copied }));
  } else if (source === 'home-commit') {
    if (!t.homeRepo) throw new Error(`${c.name} 带 home_commit，要用 --home-repo <dir> 说明 home 仓库在哪`);
    extractArchive(t.homeRepo, c.home_commit, dir);
    const agents = join(dir, 'AGENTS.md');
    writeFileSync(agents, registerProject(existsSync(agents) ? readFileSync(agents, 'utf8') : '', entry));
    git(dir, 'init', '-q', '-b', 'main');
  } else {
    git(dir, 'init', '-q', '-b', 'main');
  }
  // a project in home always has its docs/ (`dyna home` finds the project directory by it: without it the session is not told where the project directory is and reads the real home's); a commit with no docs of its own still gets the folder
  if (source !== 'empty') {
    const docsDir = join(dir, 'projects', key, 'docs');
    if (!existsSync(docsDir)) {
      mkdirSync(docsDir, { recursive: true });
      writeFileSync(join(docsDir, '.gitkeep'), '');
    }
  }
  // a case whose input is a file the project keeps in home (e.g. DESIGN.md): put it in the project's directory, in the starting state of both sides
  if (c.home_fixture && source !== 'empty') {
    const projectDir = join(dir, 'projects', key);
    mkdirSync(projectDir, { recursive: true });
    seedFixture(projectDir, join(t.casesRoot, 'cases', c.name, c.home_fixture));
  }
  const rules = applyHomeRules({ home: dir, plugin, dyna, env });
  git(dir, 'add', '-A');
  git(dir, 'commit', '-q', '-m', 'home at the start of the run');
  return { dir, source, base: git(dir, 'rev-parse', 'HEAD').toString('utf8').trim(), rules };
}

/** Does this plugin read the knowledge base and project rules from home? The plugin of 0.2.0's line does, and says so by the SessionStart hook that tells a session where home is (`dyna home map --hook`); an older one reads them from the code repository. */
export function pluginReadsHome(plugin) {
  const hooks = plugin ? join(plugin, 'hooks', 'hooks.json') : null;
  return Boolean(hooks) && existsSync(hooks) && readFileSync(hooks, 'utf8').includes('home map');
}

/**
 * The fixed text, put into a temporary home the way setup puts it into a real one: `dyna home config apply --only rules`, run with
 * the side's plugin (its `home-rules.md` is the text), home pointed at `home`, and a throwaway HOME so the backup that command makes of
 * the user-level files lands in nothing of this machine's. A plugin that has no such file (the pre-change one) changes nothing and
 * gives ''. Returns the three sections as they stand in home's AGENTS.md afterwards.
 */
export function applyHomeRules({ home, plugin, dyna, env = process.env }) {
  if (!plugin || !existsSync(join(plugin, RULES_FILE))) return '';
  const agents = join(home, 'AGENTS.md');
  if (!existsSync(agents)) writeFileSync(agents, '# home\n');
  const scratch = workDirFor('config-home');
  try {
    // the command wants a plugin dir whose marketplace it can tell, though the item asked for does not use it: a stand-in with just the manifest and the text
    const root = join(scratch, 'plugins', 'cache', 'replay', 'idea-loop', '0');
    mkdirSync(join(root, '.claude-plugin'), { recursive: true });
    const manifest = join(plugin, '.claude-plugin', 'plugin.json');
    writeFileSync(join(root, '.claude-plugin', 'plugin.json'), existsSync(manifest) ? readFileSync(manifest) : '{"name":"idea-loop"}');
    mkdirSync(dirname(join(root, RULES_FILE)), { recursive: true });
    cpSync(join(plugin, RULES_FILE), join(root, RULES_FILE));
    const r = spawnSync(dyna ?? dynaBin(), ['home', 'config', 'apply', '--only', 'rules'], {
      env: { ...env, HOME: scratch, IDEA_LOOP_HOME: home, IDEA_LOOP_PLUGIN_ROOT: root }, encoding: 'utf8',
    });
    if (r.status !== 0) {
      throw new Error(`把固定文案写进临时 home 失败（dyna home config apply --only rules，要 0.0.9 或更新的 dyna；--after-dyna 或 IDEA_LOOP_DYNA_BIN 指向本地编的那份）：${(r.stderr || r.stdout || String(r.error)).trim()}`);
    }
  } finally {
    rmSync(dirname(scratch), { recursive: true, force: true });
  }
  return sectionsOf(readFileSync(agents, 'utf8'));
}

/**
 * Put the fixed text where the session reads it (see RULES_MEMORY_FILE) and commit it in the project copy, so it is part of the
 * starting state and not something the run wrote. Returns the new starting commit. Without text, nothing is written and the
 * commit stays what it was.
 */
export function seedRulesMemory(project, rules) {
  if (rules) {
    const file = join(project, RULES_MEMORY_FILE);
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, rulesMemoryMd(rules, existsSync(file) ? readFileSync(file, 'utf8') : ''));
    git(project, 'add', '-A');
    git(project, 'commit', '-q', '-m', 'the fixed text, where the session reads it');
  }
  return git(project, 'rev-parse', 'HEAD').toString('utf8').trim();
}

/** `dir`'s JSON file at `rel` as an object, or `{}` when there is none. A file that is not a JSON object is an error naming it: it is not overwritten. */
function readJsonObject(dir, rel) {
  const file = join(dir, rel);
  if (!existsSync(file)) return {};
  let parsed;
  try {
    parsed = JSON.parse(readFileSync(file, 'utf8'));
  } catch (e) {
    throw new Error(`${rel} 不是合法 JSON，没法把浏览器写进去（用例带 browser: true）：${e.message}`);
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error(`${rel} 不是一个 JSON 对象，没法把浏览器写进去（用例带 browser: true）`);
  return parsed;
}

/**
 * Give a project copy a browser (a case with `browser: true`): the headless isolated playwright server in `.mcp.json` and
 * `enableAllProjectMcpServers: true` in `.claude/settings.json`. Files the project already has are merged into, not replaced: other
 * servers, hooks and settings stay, and only the `playwright` entry and that one setting are set. Runs on the unpacked files before
 * the initial commit, so it is part of the starting state (the same for both sides), not something the run wrote.
 */
export function seedBrowser(project) {
  const mcp = readJsonObject(project, '.mcp.json');
  const settings = readJsonObject(project, join('.claude', 'settings.json'));
  const servers = mcp.mcpServers && typeof mcp.mcpServers === 'object' && !Array.isArray(mcp.mcpServers) ? mcp.mcpServers : {};
  writeFileSync(join(project, '.mcp.json'), `${JSON.stringify({ ...mcp, mcpServers: { ...servers, playwright: BROWSER_MCP_SERVER } }, null, 2)}\n`);
  mkdirSync(join(project, '.claude'), { recursive: true });
  writeFileSync(join(project, '.claude', 'settings.json'), `${JSON.stringify({ ...settings, enableAllProjectMcpServers: true }, null, 2)}\n`);
}

/**
 * Put a case's fixture files (`fixture` in case.json: a folder inside the case folder) into a project copy at the same relative paths,
 * over what the commit has. Runs before the initial commit, so it is part of the starting state, the same for both sides.
 */
export function seedFixture(project, fixtureDir) {
  if (!existsSync(fixtureDir) || !statSync(fixtureDir).isDirectory()) throw new Error(`夹具文件夹不存在：${fixtureDir}`);
  cpSync(fixtureDir, project, { recursive: true });
}

/** Why a case cannot start (it needs a home repository nobody pointed at, or one that does not have its commit), or null. */
export function homeProblem(c, t) {
  if (!c.home_commit) return null;
  if (!t.homeRepo) return `${c.name}: 带 home_commit，要用 --home-repo <dir> 说明 home 仓库在哪`;
  const r = spawnSync('git', ['cat-file', '-e', `${c.home_commit}^{commit}`], { cwd: t.homeRepo });
  return r.status === 0 ? null : `${c.name}: ${t.homeRepo} 里没有提交 ${c.home_commit}（home_commit）`;
}

/**
 * What the project a run works in is called: the repository's own name (its `origin` remote, else its directory), or `project`
 * when there is none or the name would tell the run it is a test.
 */
export function projectName(repo) {
  const candidates = [];
  const r = spawnSync('git', ['remote', 'get-url', 'origin'], { cwd: repo, encoding: 'utf8' });
  if (r.status === 0) candidates.push(r.stdout.trim().replace(/\/+$/, '').replace(/\.git$/, '').split(/[/:]/).pop());
  candidates.push(basename(repo));
  return candidates.find(isPlainName) ?? 'project';
}

/** A name that does not tell a run it is being tested (nothing about retro, replay, before, after, eval and the like in it). */
const isPlainName = (n) => /^[A-Za-z0-9][A-Za-z0-9._-]*$/.test(n ?? '') && !revealingWordsIn(n).length && !/retro|replay|before|after/i.test(n);

/**
 * The `<tmp dir>/<random>` dirs this process made. The `finally` blocks remove each one when its run is over; an
 * interrupt (Ctrl-C, a TERM from a timeout, the terminal closing) skips them, so these go on the way out instead.
 */
const madeTmp = new Set();
/** Run as the command (not imported by a test): on an interrupt, remove what this process made, then end as the signal would. */
function cleanUpOnInterrupt() {
  for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
    process.once(sig, () => {
      for (const d of madeTmp) rmSync(d, { recursive: true, force: true });
      process.exit(128 + ({ SIGHUP: 1, SIGINT: 2, SIGTERM: 15 })[sig]);
    });
  }
}

/** A fresh `<tmp dir>/<random>/<name>` for a run to work in; the random part keeps the two runs of a case apart. */
function workDirFor(name) {
  const dir = join(tmpdir(), randomBytes(8).toString('hex'), name);
  mkdirSync(dir, { recursive: true });
  madeTmp.add(dirname(dir));
  return dir;
}

/**
 * A copy of a plugin at `<tmp dir>/<random>/<plugin dir name>`, which is what a run is given as `--plugin-dir` and what a skill's
 * "Base directory" shows it. Both sides get the same dir name (the plugin's own, `project`-style fallback when it would give the
 * test away) under their own random dir, so nothing in the path says retro, replay, before, after or eval. The plugin's top-level
 * `evals/` is left out, as in `pluginDiffOf`: it holds the cases and their material, which a run must not be able to read; a deeper
 * dir named `evals` (a skill's own) is copied. `remove()` deletes the copy.
 */
function stagePlugin(src, afterPlugin) {
  const own = basename(afterPlugin);
  const dir = workDirFor(isPlainName(own) ? own : 'plugin');
  const topEvals = join(src, 'evals');
  cpSync(src, dir, { recursive: true, filter: (from) => from !== topEvals });
  return { dir, remove: () => rmSync(dirname(dir), { recursive: true, force: true }) };
}

/**
 * The other plugins a case declares (`plugins`), each as `{ name, before, after }`: the plugin dir each side's session loads next to
 * the plugin under test. Both are taken from beside that side's plugin, so they change sides together: `after` is
 * `<dir of afterPlugin>/<name>`; `before` is `<dir of beforePlugin>/<name>` when a pre-change plugin dir was given (`--before-plugin`),
 * else that same dir on `base` in afterPlugin's repository, unpacked under `dest`. The plugin under test itself is skipped (it is
 * loaded already). Throws, saying which plugin and where it was looked for, when a side does not have it (a dir without
 * `.claude-plugin/plugin.json`, or a tree `base` does not have): the caller refuses the case before any session starts.
 */
export function extraPluginsOf(c, { afterPlugin, beforePlugin = null, base = 'main', dest }) {
  const isPlugin = (dir) => existsSync(join(dir, '.claude-plugin', 'plugin.json'));
  return (c.plugins ?? []).filter((name) => name !== basename(afterPlugin)).map((name) => {
    const after = join(dirname(afterPlugin), name);
    if (!isPlugin(after)) throw new Error(`用例要装 ${name}，改后那份插件旁边没有：${after} 下没有 .claude-plugin/plugin.json`);
    if (beforePlugin) {
      const before = join(dirname(beforePlugin), name);
      if (!isPlugin(before)) throw new Error(`用例要装 ${name}，改前那份插件旁边没有：${before} 下没有 .claude-plugin/plugin.json（--before-plugin 给了改前插件，${name} 的改前那份要放在它旁边）`);
      return { name, before, after };
    }
    const parent = dirname(afterPlugin);
    const repo = git(parent, 'rev-parse', '--show-toplevel').toString('utf8').trim();
    const rel = `${git(parent, 'rev-parse', '--show-prefix').toString('utf8').trim()}${name}`;
    if (spawnSync('git', ['cat-file', '-e', `${base}:${rel}/.claude-plugin/plugin.json`], { cwd: repo }).status !== 0) {
      throw new Error(`用例要装 ${name}，--base ${base} 上没有它（${repo} 的 ${base}:${rel}/.claude-plugin/plugin.json）：换一个有它的 --base，或用 --before-plugin 指一份改前插件、把 ${name} 的改前那份放在它旁边`);
    }
    const before = join(dest, name);
    extractArchive(repo, `${base}:${rel}`, before);
    return { name, before, after };
  });
}

/**
 * What a run added or changed under `dir` (a git repo), as `{path, content}`: the files that differ from `base` (a commit; the work
 * tree against it, so what the run committed counts too) and the untracked ones. Deleted files, and files over 200 kB, are left out.
 */
function changedFiles(dir, base = 'HEAD') {
  const lines = (...args) => git(dir, ...args).toString('utf8').split('\0').filter(Boolean);
  const paths = new Set([
    ...lines('diff', '--name-only', '-z', '--diff-filter=AMTR', base),
    ...lines('ls-files', '--others', '--exclude-standard', '-z'),
  ]);
  const files = [];
  for (const path of [...paths].sort()) {
    const full = join(dir, path);
    if (!existsSync(full) || !statSync(full).isFile() || statSync(full).size > 200_000) continue;
    files.push({ path, content: fileBody(readFileSync(full)) });
  }
  return files;
}

/** Every file under `dir`, as paths relative to it with `/` (none when `dir` is not there); dot-files are skipped. */
function filesUnder(dir, prefix = '') {
  if (!existsSync(dir)) return [];
  const out = [];
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    if (e.name.startsWith('.')) continue;
    if (e.isDirectory()) out.push(...filesUnder(join(dir, e.name), `${prefix}${e.name}/`));
    else if (e.isFile()) out.push(`${prefix}${e.name}`);
  }
  return out.sort();
}

/**
 * Where the plugin sits in the repository it comes from, relative to that repo's root (`''` for a plugin at the root): what
 * `git rev-parse --show-prefix` says in the plugin dir. A plugin that is not in a git repo (a dir a test hands over) is taken
 * to sit at `<repo root>/<its own dir name>`.
 */
export function pluginRelDirOf(pluginDir) {
  try {
    return git(pluginDir, 'rev-parse', '--show-prefix').toString('utf8').trim().replace(/\/+$/, '');
  } catch {
    return basename(pluginDir);
  }
}

/** The `name` in a plugin dir's `.claude-plugin/plugin.json`, or null when there is none. */
function manifestNameOf(dir) {
  try {
    const name = JSON.parse(readFileSync(join(dir, '.claude-plugin', 'plugin.json'), 'utf8')).name;
    return typeof name === 'string' && name ? name : null;
  } catch {
    return null;
  }
}

/** Every file under `dir` (dot-files included, `.git` and `.DS_Store` not), as paths relative to it with `/`; none when `dir` is not there. */
function allFilesUnder(dir, prefix = '') {
  if (!existsSync(dir)) return [];
  const out = [];
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    if (e.name === '.git' || e.name === '.DS_Store') continue;
    if (e.isDirectory()) out.push(...allFilesUnder(join(dir, e.name), `${prefix}${e.name}/`));
    else if (e.isFile()) out.push(`${prefix}${e.name}`);
  }
  return out.sort();
}

/**
 * Every file that differs between the pre-change plugin dir and the post-change one (added, edited or deleted), anywhere in the plugin,
 * as sorted relative paths, except the plugin's top-level `evals/`: it holds the replay cases and eval material themselves, so a case
 * the change adds or edits must not show up in the project the run works in.
 */
export function pluginDiffOf(beforeDir, afterDir) {
  const rels = new Set([...allFilesUnder(beforeDir), ...allFilesUnder(afterDir)]);
  return [...rels].filter((rel) => !rel.startsWith('evals/')).filter((rel) => {
    const b = join(beforeDir, rel);
    const a = join(afterDir, rel);
    return !existsSync(b) || !existsSync(a) || !readFileSync(b).equals(readFileSync(a));
  }).sort();
}

/**
 * Put one side's version of the changed plugin files into the project the run works in. Only when the project (the case's commit)
 * holds this plugin at `relDir`: `.claude-plugin/plugin.json` there with the same `name` as the post-change plugin's; a project
 * without it (a case from another repository) is left as unpacked. Each file in `diff`: written from `sidePlugin` when that side has
 * it, removed from the project when it does not. Files not in `diff` and everything outside the plugin dir stay as the commit had
 * them. Returns whether it swapped.
 */
export function swapPluginFiles({ project, relDir, afterPlugin, sidePlugin, diff }) {
  const here = join(project, relDir);
  const name = manifestNameOf(afterPlugin);
  if (!name || manifestNameOf(here) !== name) return false;
  for (const rel of diff) {
    const from = join(sidePlugin, rel);
    const to = join(here, rel);
    if (existsSync(from)) {
      mkdirSync(dirname(to), { recursive: true });
      cpSync(from, to);
    } else {
      rmSync(to, { force: true });
    }
  }
  return true;
}

/** The name a plugin goes by in `<plugin>:<skill>`: its manifest's `name`, else `fallback`, else its directory's name. */
function pluginNameOf(dir, fallback) {
  try {
    const name = JSON.parse(readFileSync(join(dir, '.claude-plugin', 'plugin.json'), 'utf8')).name;
    if (typeof name === 'string' && name) return name;
  } catch {
    /* no manifest: named after its directory */
  }
  return fallback ?? basename(dir);
}

/**
 * What the change touched, for the exercised check: the files added or modified under `skills/`, `agents/` and `runtime/` (the
 * data the SessionStart hook injects) between the
 * pre-change plugin dir and the post-change one (a deleted file is not "used"), the skills those files belong to
 * (`<plugin>:<dir holding the nearest SKILL.md above the file>`) and the agents among them (`<plugin>:<file name without .md>`).
 * Sorted, so the result reads the same every time.
 */
export function changeSetOf(beforeDir, afterDir, pluginName) {
  const plugin = pluginNameOf(afterDir, pluginName);
  const files = ['skills', 'agents', 'runtime'].flatMap((top) => filesUnder(join(afterDir, top), `${top}/`)).filter((rel) => {
    const old = join(beforeDir, rel);
    return !existsSync(old) || !readFileSync(old).equals(readFileSync(join(afterDir, rel)));
  }).sort();
  const skills = new Set();
  const agents = new Set();
  for (const rel of files) {
    const parts = rel.split('/');
    if (parts[0] === 'agents' && parts.length === 2 && parts[1].endsWith('.md')) agents.add(`${plugin}:${parts[1].slice(0, -3)}`);
    if (parts[0] !== 'skills') continue;
    for (let n = parts.length - 1; n >= 2; n--) {
      if (existsSync(join(afterDir, ...parts.slice(0, n), 'SKILL.md'))) {
        skills.add(`${plugin}:${parts[n - 1]}`);
        break;
      }
    }
  }
  return { files, skills: [...skills].sort(), agents: [...agents].sort() };
}

/** The parsed events of a stream file, one at a time (the file can be huge: it holds screenshots, so it is read in chunks). */
function* eventsOf(path) {
  const fd = openSync(path, 'r');
  const chunk = Buffer.alloc(1 << 20);
  let pending = Buffer.alloc(0);
  const parse = (buf) => {
    try {
      return JSON.parse(buf.toString('utf8'));
    } catch {
      return null; // a blank line, or the last line cut off by a timeout
    }
  };
  try {
    for (;;) {
      const n = readSync(fd, chunk, 0, chunk.length, null);
      if (n === 0) break;
      pending = Buffer.concat([pending, chunk.subarray(0, n)]);
      let nl;
      while ((nl = pending.indexOf(10)) >= 0) {
        const ev = parse(pending.subarray(0, nl));
        pending = pending.subarray(nl + 1);
        if (ev) yield ev;
      }
    }
    if (pending.length) {
      const ev = parse(pending);
      if (ev) yield ev;
    }
  } finally {
    closeSync(fd);
  }
}

/** The facts about a session that produced no stream at all. */
const NO_DIGEST = { session: { tools: {}, referoCalls: 0 }, subagents: { tools: {}, referoCalls: 0 }, result: null };

/**
 * Run one `claude -p` to the end, through `dyna agent claude run`: the event stream is kept at `streamPath`, and the
 * command reads it as it comes. With `watch`, the first plugin-agent or browser tool call (an MCP browser tool, or Bash
 * running playwright-cli) in the stream ends the session at once and is returned as `escalation`. `plugin` (a plugin dir) also means the unattended run: permissions are skipped.
 * `extraPlugins` (plugin dirs, the case's `plugins`) are loaded after it, each with its own `--plugin-dir`.
 * Resolves `{ status, stderr, escalation, timedOut, digest }`: `status` is claude's own exit code, `digest` what the session did.
 */
async function runClaude({ prompt, plugin, extraPlugins = [], cwd, streamPath, timeoutMs, watch, env, model }) {
  const promptFile = `${streamPath}.prompt.md`;
  writeFileSync(promptFile, prompt);
  const args = ['agent', 'claude', 'run', '--json', '--bin', CLAUDE, '--prompt-file', promptFile, '--cwd', cwd, '--stream', streamPath,
    '--timeout', `${Math.max(1, Math.round(timeoutMs / 1000))}s`];
  if (plugin) args.push(...[plugin, ...extraPlugins].flatMap((dir) => ['--plugin-dir', dir]), '--skip-permissions');
  if (watch) args.push('--stop-on-escalation');
  if (model) args.push('--model', model);
  const r = await runDyna(args, { cwd, env });
  let summary = null;
  try {
    summary = JSON.parse(r.stdout);
  } catch {
    // dyna did not get as far as printing the summary: its own message says why
  }
  if (!summary) return { status: r.status, stderr: r.stderr, escalation: null, timedOut: false, digest: NO_DIGEST };
  return { status: summary.exitCode, stderr: summary.stderr, escalation: summary.escalation, timedOut: summary.timedOut, digest: summary.digest };
}

/**
 * The Codex command that can run the judge, or null. `RETRO_CODEX_BIN` replaces the search (the tests point it at
 * a fake, or at a path that does not exist); otherwise it is `codex` on PATH.
 */
export function locateCodex() {
  const override = process.env.RETRO_CODEX_BIN;
  if (override !== undefined) return override && existsSync(override) ? override : null;
  if (process.env.RETRO_CLAUDE_BIN) return null; // a stand-in claude means a test: it must not reach the real Codex
  return onPath('codex');
}

/** The letter ("A" or "B") the post-change product gets this time: random, unless `RETRO_JUDGE_ORDER` fixes it (the tests do). */
function pickAfterLetter() {
  const fixed = { 'after-first': 'A', 'before-first': 'B' }[process.env.RETRO_JUDGE_ORDER ?? ''];
  return fixed ?? (randomInt(2) === 0 ? 'A' : 'B');
}

/**
 * The judging session on Codex: `dyna agent codex run` with the prompt in a file (it is read-only by default; the runner never
 * asks for write access). Resolves `{text}` with the final message, or `{text: null, why}` when it could not start, exited
 * non-zero, timed out or printed nothing.
 */
async function runCodexJudge({ codex, promptFile, cwd, outPath, timeoutMs, env }) {
  const r = await runDyna(['agent', 'codex', 'run', '--bin', codex, ...CODEX_ARGS, '--prompt-file', promptFile, '--cwd', cwd, '--out', outPath,
    '--timeout', `${Math.max(1, Math.round(timeoutMs / 1000))}s`], { cwd, env });
  if (r.stderr) writeFileSync(`${outPath}.stderr.log`, r.stderr);
  const why = r.status === null ? `没法启动 dyna：${r.stderr.trim()}` : r.status === 124 ? '超时' : r.status !== 0 ? `退出码 ${r.status}` : !r.stdout.trim() ? '没有输出' : null;
  return why ? { text: null, why } : { text: r.stdout };
}

const usd = (n) => (n == null ? '?' : `$${n.toFixed(2)}`);

/**
 * Run one case's two sides and the judge, print what happened, and hand back `{code, result?, runDir, message?}`.
 * `runLarge`: `--run-large`. Nothing is stopped for starting an agent or opening a browser, so large cases run.
 */
async function executeReplay(opts, t, c, { runLarge = false } = {}) {
  const est = estimateCostUsd(1);
  const codex = locateCodex();
  console.log(`${c.name}: ${c.size === 'large' ? '大' : '小'}用例，当场跑。预计花费约 ${usd(est.low)}–${usd(est.high)}（改前、改后各一次 claude -p，加一次判定；空跑一次约 $0.3–0.5，完整跑一个 skill 约 $1.5；评委走 Codex 时判定不占 Claude 额度，估计仍按这个算）`);
  console.log(codex ? `评委：Codex（${codex}）` : '没找到 Codex，评委用 Claude');

  const runId = new Date().toISOString().replace(/[-:]/g, '').replace(/\..*$/, '');
  const runDir = join(opts.out, c.name, runId);
  rmSync(runDir, { recursive: true, force: true });
  mkdirSync(runDir, { recursive: true });
  console.log(`run dir: ${runDir}`);
  // the environment of every process started below: this one's, without a gh login (see the header)
  const ghConfigDir = join(runDir, 'gh-config');
  mkdirSync(ghConfigDir);
  const childEnv = replayChildEnv(process.env, ghConfigDir);

  const afterPlugin = t.afterPlugin;
  let beforePlugin = opts.beforePlugin;
  if (!beforePlugin) {
    const pluginRepo = git(afterPlugin, 'rev-parse', '--show-toplevel').toString('utf8').trim();
    const prefix = git(afterPlugin, 'rev-parse', '--show-prefix').toString('utf8').trim();
    beforePlugin = join(runDir, 'before-plugin');
    extractArchive(pluginRepo, `${opts.base ?? 'main'}:${prefix}`.replace(/:$/, ''), beforePlugin);
  }
  // the other plugins the case declares, each side's own version, from beside that side's plugin
  let extraPlugins;
  try {
    extraPlugins = extraPluginsOf(c, { afterPlugin, beforePlugin: opts.beforePlugin, base: opts.base ?? 'main', dest: join(runDir, 'before-plugins') });
  } catch (e) {
    console.error(e.message);
    return { code: 2, runDir, message: e.message };
  }
  if (extraPlugins.length) console.log(`另装：${extraPlugins.map((p) => p.name).join('、')}（改前用 ${opts.beforePlugin ? '--before-plugin 旁边' : `${opts.base ?? 'main'} 上`}的那份，改后用 ${dirname(afterPlugin)} 下的那份）`);

  const sides = [{ side: 'before', plugin: beforePlugin }, { side: 'after', plugin: afterPlugin }];
  const change = changeSetOf(beforePlugin, afterPlugin);
  // the project holds a copy of the plugin as of the case's commit; the files the change touched are put there in each side's own version
  const pluginDiff = pluginDiffOf(beforePlugin, afterPlugin);
  const pluginRelDir = pluginRelDirOf(afterPlugin);
  let exercised = null;
  const products = {};
  const costs = {};
  for (const s of sides) {
    const dir = join(runDir, s.side);
    const project = workDirFor(projectName(t.repo));
    const staged = stagePlugin(s.plugin, afterPlugin);
    const extras = [];
    let home = null;
    try {
      for (const p of extraPlugins) extras.push(stagePlugin(p[s.side], p.after));
      mkdirSync(dir, { recursive: true });
      let swapped = false;
      prepareProject(t.repo, c.commit, project, () => {
        swapped = swapPluginFiles({ project, relDir: pluginRelDir, afterPlugin, sidePlugin: s.plugin, diff: pluginDiff });
        if (c.browser) seedBrowser(project);
        if (c.fixture) seedFixture(project, join(t.casesRoot, 'cases', c.name, c.fixture));
      });
      const name = projectName(t.repo);
      connectOrigin(project, homeRemote(originOf(t.repo), name));
      // every session gets IDEA_LOOP_HOME: a populated home when the case needs one for this side, an empty one otherwise, so no home of this machine is reachable;
      // a side whose plugin has the fixed text gets it in that home, and (a session cannot be given another ~/.claude) in the project's own memory file
      const sideDyna = s.side === 'before' ? opts.beforeDyna : opts.afterDyna;
      home = prepareHome({ c, side: s.side, t, project, name, plugin: s.plugin, dyna: sideDyna ?? null, env: childEnv });
      const base = seedRulesMemory(project, home.rules);
      const sideEnv = withDyna(withHome(childEnv, home.dir), sideDyna);
      const streamPath = join(dir, 'run.stream.jsonl');
      process.stdout.write(`— ${s.side}: ${s.plugin} …`);
      const r = await runClaude({ prompt: buildWorkerPrompt(c), plugin: staged.dir, extraPlugins: extras.map((e) => e.dir), model: opts.model, cwd: project, streamPath, timeoutMs: opts.timeoutMin * 60_000, watch: !runLarge, env: sideEnv });
      // the run is over: what it left is kept under the run dir for a human to look at (the work dir itself goes in `finally`)
      const keepProject = () => {
        cpSync(project, join(dir, 'project'), { recursive: true });
        cpSync(home.dir, join(dir, 'home'), { recursive: true });
      };
      if (r.escalation) {
        keepProject();
        console.log(` 中止：${r.escalation.kind === 'agent' ? '起了 agent' : '开了浏览器'}（${r.escalation.tool}）`);
        const file = join(t.casesRoot, 'cases', c.name, 'case.json');
        writeFileSync(file, `${JSON.stringify(relabelLarge(c, r.escalation), null, 2)}\n`);
        writeFileSync(join(runDir, 'aborted.json'), JSON.stringify({ side: s.side, ...r.escalation }, null, 2));
        console.log(`大用例由编排者在 PR 开出后用 --run-large --pr <N> 跑：${c.name} 原标成小，跑到一半发现不是；已把 ${file} 改标成大。`);
        return { code: 3, runDir };
      }
      const digest = r.digest;
      if (r.stderr) writeFileSync(join(dir, 'run.stderr.log'), r.stderr);
      products[s.side] = digest.result ? buildArtifact({
        resultText: digest.result.text,
        files: changedFiles(project, base),
        ...(home.base ? { homeFiles: changedFiles(home.dir, home.base), homePath: home.dir } : {}),
      }) : null;
      keepProject();
      if (!digest.result) {
        const why = r.timedOut ? '超时' : `退出码 ${r.status}`;
        console.log(` 没有产出 result（${why}），见 ${dir}`);
        return { code: 5, runDir, message: `${s.side === 'before' ? '改前' : '改后'}那一遍没有产出 result（${why}），现场在 ${dir}` };
      }
      costs[s.side] = digest.result.cost;
      writeFileSync(join(dir, 'result.txt'), digest.result.text);
      writeFileSync(join(dir, 'digest.json'), JSON.stringify({ session: digest.session, subagents: digest.subagents, result: { ...digest.result, text: undefined } }, null, 2));
      writeFileSync(join(dir, 'artifact.md'), products[s.side]);
      console.log(` 完成，${usd(digest.result.cost)}`);
      if (s.side === 'after') {
        // before the judge: did this run use what the change touched? (the paths in its stream are the staged copy's)
        // the project's own copy of the plugin, when the changed files were swapped into it, is a place the post-change plugin sits too
        const inProject = swapped ? [join(project, pluginRelDir), join(realpathSync(project), pluginRelDir)].map((p) => p.replace(/\/+$/, '')) : [];
        const roots = [...new Set([staged.dir, realpathSync(staged.dir), ...inProject])];
        exercised = exercisedBy(eventsOf(streamPath), change, { roots, projectRelDirs: swapped ? [pluginRelDir] : [], prompt: buildWorkerPrompt(c), runtime: await sessionRuntime(),
          injected: home.rules ? [RULES_FILE] : [] }); // the fixed text sits in the session's memory from the start, like the SessionStart files
        console.log(`改动核对：${describeExercised(exercised)}`);
      }
    } finally {
      // the plugin copies and the work dir are only for the run: nothing of them stays in the temp dir
      staged.remove();
      for (const e of extras) e.remove();
      rmSync(dirname(project), { recursive: true, force: true });
      if (home) rmSync(dirname(home.dir), { recursive: true, force: true });
    }
  }

  const judgeDir = join(runDir, 'judge');
  mkdirSync(judgeDir, { recursive: true });
  // the products are lettered A and B in a random order, so the judge learns nothing from the position; `afterIs` turns the answers back
  const afterIs = pickAfterLetter();
  const { A, B } = productsInOrder(products, afterIs);
  const judgePrompt = buildJudgePrompt(c, A, B);
  let judge = codex ? 'codex' : 'claude';
  let judgeText = null;
  if (judge === 'codex') {
    const promptFile = join(judgeDir, 'prompt.md');
    writeFileSync(promptFile, judgePrompt);
    process.stdout.write('— 判定（Codex）…');
    const cx = await runCodexJudge({ codex, promptFile, cwd: judgeDir, outPath: join(judgeDir, 'codex.stdout.txt'), timeoutMs: opts.timeoutMin * 60_000, env: childEnv });
    const use = codexJudgeOutcome(cx, parseVerdict);
    if (use.use) {
      judgeText = use.text;
      console.log(' 完成（不占 Claude 额度）');
    } else {
      console.log(` Codex 没给出判定（${use.why}），评委退回 Claude`);
      judge = 'claude';
    }
  }
  if (judge === 'claude') {
    const jStream = join(judgeDir, 'run.stream.jsonl');
    process.stdout.write('— 判定 …');
    const j = await runClaude({ prompt: judgePrompt, model: opts.model, cwd: judgeDir, streamPath: jStream, timeoutMs: opts.timeoutMin * 60_000, watch: false, env: childEnv });
    const jDigest = j.digest;
    if (!jDigest.result) {
      console.log(` 没有产出 result（退出码 ${j.status}），见 ${judgeDir}`);
      return { code: 5, runDir, message: `判定会话没有产出 result（退出码 ${j.status}），现场在 ${judgeDir}` };
    }
    costs.judge = jDigest.result.cost;
    console.log(` 完成，${usd(jDigest.result.cost)}`);
    judgeText = jDigest.result.text;
  }
  writeFileSync(join(judgeDir, 'result.txt'), judgeText);

  const verdict = parseVerdict(judgeText);
  const verdicts = verdictsBySide(verdict, afterIs);
  const judged = { before: verdicts?.[0].answer, after: verdicts?.[1].answer };
  const decision = applyExercised(decideOutcome({ ...judged, guard: Boolean(c.guard), goal: Boolean(c.goal_from) }), exercised);
  const cost = Object.values(costs).reduce((a, b) => a + (b ?? 0), 0);
  const result = { case: c.name, runId, commit: c.commit, question: c.question, judge, afterIs, verdicts, judged, exercised, ...decision, guard: Boolean(c.guard), goal: Boolean(c.goal_from), costs, cost, settled: false };
  writeFileSync(join(runDir, 'result.json'), JSON.stringify(result, null, 2));
  return { code: report(result, runDir, c.name, t.casesRoot), result, runDir };
}


async function replay(opts, t) {
  const cases = loadCases(t.casesRoot);
  const c = cases.find((x) => x.name === opts.case);
  if (!c) {
    console.error(`no case "${opts.case}"; cases: ${cases.map((x) => x.name).join(', ') || '(none)'}`);
    return 2;
  }
  const problems = validateCase(c);
  if (problems.length) {
    for (const p of problems) console.error(`${c.name}: ${p.field}: ${p.message}`);
    return 2;
  }
  if (c.size === 'large') {
    console.log(`${c.name} 标成大（${c.size_basis}），这里不跑。大用例由编排者在 PR 开出后用 --run-large --pr <N> 跑。`);
    return 3;
  }
  const noHome = homeProblem(c, t);
  if (noHome) {
    console.error(noHome);
    return 2;
  }
  const repo = t.repo ?? git(process.cwd(), 'rev-parse', '--show-toplevel').toString('utf8').trim();
  return (await executeReplay(opts, { ...t, repo }, c)).code;
}

function report(result, runDir, name, casesRoot) {
  const label = { pass: '过', fail: '不过', 'case-missed': '用例没抓住问题', 'already-done': '不过：改前就做得到', inconclusive: '没有结论', 'not-exercised': '用例没测到改动' }[result.outcome];
  console.log(`\n${name}: ${label}（${result.outcome}）\n  ${result.reason}`);
  if (result.judge) console.log(`  评委：${result.judge === 'codex' ? 'Codex' : 'Claude'}`);
  if (result.exercised) console.log(`  改动核对：${describeExercised(result.exercised)}`);
  for (const v of result.verdicts ?? []) console.log(`  ${v.side === 'before' ? '改前' : '改后'}：${v.answer === 'yes' ? '是' : '否'}  出处：${v.cite}`);
  const judgeCost = result.judge === 'codex' ? 'Codex，不占 Claude 额度' : usd(result.costs.judge);
  console.log(`  实际花费：${usd(result.cost)}（改前 ${usd(result.costs.before)}，改后 ${usd(result.costs.after)}，判定 ${judgeCost}）`);
  console.log(`  产物：${runDir}/{before,after}/artifact.md`);
  console.log(`  不同意判定？在 ${join(casesRoot, 'cases', name, 'annotations.md')} 里记一行「- 推翻 ${result.runId} 改前=是|否 ｜ 理由」，再跑 --settle ${name} --run ${runDir}`);
  return { pass: 0, fail: 1, 'case-missed': 1, 'already-done': 1, 'not-exercised': 1, inconclusive: 4 }[result.outcome];
}

function settle(opts, t) {
  const file = join(opts.run, 'result.json');
  if (!existsSync(file)) {
    console.error(`no result.json in ${opts.run}`);
    return 2;
  }
  const result = JSON.parse(readFileSync(file, 'utf8'));
  const notes = join(t.casesRoot, 'cases', opts.settle, 'annotations.md');
  const overrides = existsSync(notes) ? parseOverrides(readFileSync(notes, 'utf8')) : {};
  const judged = settleVerdicts(result.judged, overrides, result.runId);
  const decision = applyExercised(decideOutcome({ ...judged, guard: Boolean(result.guard), goal: Boolean(result.goal) }), result.exercised);
  const next = { ...result, judged, ...decision, settled: Boolean(overrides[result.runId]), overridden: overrides[result.runId] ?? null };
  writeFileSync(file, JSON.stringify(next, null, 2));
  return report(next, opts.run, opts.settle, t.casesRoot);
}

// ---------- --run-large ----------

/**
 * One named case, run for `--run-large` (nothing is stopped for starting an agent or opening a browser). Always ends in a
 * result record, never throws.
 */
async function replayLarge(t, name, opts) {
  let c;
  try {
    c = loadCases(t.casesRoot).find((x) => x.name === name);
  } catch (e) {
    return { case: name, outcome: 'bad-case', reason: `读不了用例：${e.message}` };
  }
  if (!c) return { case: name, outcome: 'bad-case', reason: `${t.casesRoot}/cases/ 下没有用例 ${name}` };
  const problems = validateCase(c);
  if (problems.length) return { case: name, outcome: 'bad-case', reason: `用例格式不对：${problems.map((p) => `${p.field}: ${p.message}`).join('；')}` };
  try {
    const r = await executeReplay(opts, t, c, { runLarge: true });
    if (r.result) {
      return { case: name, outcome: r.result.outcome, reason: r.result.reason, judge: r.result.judge, exercised: r.result.exercised, verdicts: r.result.verdicts ?? undefined, cost: r.result.cost, runDir: r.runDir };
    }
    return { case: name, outcome: 'no-result', reason: r.message ?? '没有产出结果', runDir: r.runDir };
  } catch (e) {
    return { case: name, outcome: 'no-result', reason: `跑的时候出错：${e.message}` };
  }
}

/** Append one `规则回放` entry for a PR to its review loop file, creating the file when it is not there yet. Returns the entry's round. */
function writeReplayEntry({ worktree, pr, ranAt, results }) {
  const loopFile = reviewLoopPath(worktree, pr);
  const { text, round } = appendReplayResults(existsSync(loopFile) ? readFileSync(loopFile, 'utf8') : '', { pr, ranAt, results });
  mkdirSync(dirname(loopFile), { recursive: true });
  writeFileSync(loopFile, text);
  return round;
}

/**
 * `--run-large`: the named cases (large or small) run one after the other, at any hour; the result goes into the PR's review
 * loop file as one `规则回放` entry. Nothing is sent anywhere: the session that called the runner reads this output and the file.
 */
async function runLarge(opts, t) {
  const bad = (m) => {
    console.error(m);
    return 2;
  };
  if (!Number.isSafeInteger(opts.pr) || opts.pr < 1) return bad('--run-large 必带 --pr <PR 号>：结果要写进这个 PR 的 review loop 文件，没有 PR 号写不进去');
  const names = [...new Set([...(opts.case ? [opts.case] : []), ...(opts.cases ?? [])])];
  if (!names.length) return bad('--run-large 要用 --case <名字> 或 --cases a,b 说明跑哪些用例');
  let known;
  let repo = t.repo;
  try {
    known = new Map(loadCases(t.casesRoot).map((c) => [c.name, c]));
    repo ??= git(process.cwd(), 'rev-parse', '--show-toplevel').toString('utf8').trim();
  } catch (e) {
    return bad(e.message);
  }
  // every case is checked before any session starts
  const found = [];
  for (const name of names) {
    const c = known.get(name);
    if (!c) return bad(`no case "${name}"; cases: ${[...known.keys()].join(', ') || '(none)'}`);
    const problems = validateCase(c);
    if (problems.length) return bad(problems.map((p) => `${name}: ${p.field}: ${p.message}`).join('\n'));
    const noHome = homeProblem(c, t);
    if (noHome) return bad(noHome);
    found.push(c);
  }
  const worktree = opts.worktree ?? opts.repo ?? repo;
  const est = estimateCostUsd(names.length);
  console.log(`--run-large：${names.length} 个用例（${names.join('、')}），大的也跑，起 agent、开浏览器都不中止。每个用例改前、改后、判定各一个会话，每个会话超时 ${opts.timeoutMin} 分钟，一个用例最长约 3×${opts.timeoutMin} 分钟；预计花费约 ${usd(est.low)}–${usd(est.high)}（起 agent 的会比这高；评委走 Codex 时判定不占 Claude 额度，估计仍按这个算）。`);

  const results = [];
  for (const c of found) results.push(await replayLarge({ ...t, repo }, c.name, { ...opts, base: opts.base ?? 'main' }));

  const loopFile = reviewLoopPath(worktree, opts.pr);
  let round;
  try {
    round = writeReplayEntry({ worktree, pr: opts.pr, ranAt: new Date(), results });
  } catch (e) {
    console.error(`结果没能写进 ${loopFile}：${e.message}`);
    return 1;
  }
  console.log(`\n结果写进 ${loopFile}（规则回放第 ${round} 次）`);
  const s = summarizeResults(results);
  console.log(`${s.passed}/${s.total} 个用例过，花费 ${usd(s.cost)}`);
  if (s.allPassed) return 0;
  if (results.some((r) => r.outcome === 'no-result')) return 5;
  if (results.some((r) => r.outcome === 'inconclusive')) return 4;
  return 1;
}

// ---------- --ablate (subtraction ablation mode) ----------

/**
 * Create an isolated copy of `baselinePlugin` at `dest` with the ablation target removed (file, directory, or markdown section).
 * Never mutates `baselinePlugin`. Supports `<relPath>#<heading>` shorthand when `section` is not given and the literal path does not exist.
 */
export function prepareAblatedPlugin({ baselinePlugin, target, section = null, dest }) {
  if (!baselinePlugin || !existsSync(baselinePlugin)) throw new Error(`插件目录不存在：${baselinePlugin}`);
  if (section !== null && section !== undefined && !String(section).trim()) throw new Error('--ablate-section 需要非空的 Markdown 章节标题');
  const relDir = pluginRelDirOf(baselinePlugin);
  let rawPath = String(target ?? '').trim();
  let effectiveSection = section !== null && section !== undefined ? String(section).trim() : null;
  if (!effectiveSection && rawPath.includes('#')) {
    const idx = rawPath.indexOf('#');
    let literalExists = false;
    try {
      const asLiteral = normalizeAblationTarget(rawPath, relDir);
      literalExists = existsSync(join(baselinePlugin, asLiteral));
    } catch {
      literalExists = false;
    }
    if (!literalExists) {
      effectiveSection = rawPath.slice(idx + 1).trim();
      rawPath = rawPath.slice(0, idx).trim();
      if (!effectiveSection) throw new Error(`--ablate 的 # 后需要非空的章节标题：${target}`);
    }
  }
  const normalizedTarget = normalizeAblationTarget(rawPath, relDir);
  const srcTarget = join(baselinePlugin, normalizedTarget);
  if (!existsSync(srcTarget)) throw new Error(`消融目标不存在：${normalizedTarget}（插件目录：${baselinePlugin}）`);
  const baselineReal = realpathSync(baselinePlugin);
  const targetReal = realpathSync(srcTarget);
  if (targetReal !== baselineReal && !targetReal.startsWith(`${baselineReal}/`)) {
    throw new Error(`消融目标不能超出插件目录：${normalizedTarget}`);
  }
  const st = statSync(srcTarget);
  if (st.isDirectory()) {
    if (effectiveSection) throw new Error(`--ablate-section 只能用于单个文件，不能用于目录：${normalizedTarget}`);
    const targetFiles = allFilesUnder(srcTarget, `${normalizedTarget}/`).filter((f) => !f.startsWith('evals/') && !f.startsWith('.claude-plugin/'));
    if (!targetFiles.length) throw new Error(`消融目标目录里没有文件：${normalizedTarget}`);
    const removedBytes = targetFiles.reduce((sum, f) => sum + statSync(join(baselinePlugin, f)).size, 0);
    rmSync(dest, { recursive: true, force: true });
    mkdirSync(dest, { recursive: true });
    cpSync(baselinePlugin, dest, { recursive: true });
    rmSync(join(dest, normalizedTarget), { recursive: true, force: true });
    return { dir: dest, kind: 'directory', target: normalizedTarget, section: null, targetFiles, removedBytes };
  }
  if (!st.isFile()) throw new Error(`消融目标必须是文件或目录：${normalizedTarget}`);
  rmSync(dest, { recursive: true, force: true });
  mkdirSync(dest, { recursive: true });
  cpSync(baselinePlugin, dest, { recursive: true });
  const dstTarget = join(dest, normalizedTarget);
  if (effectiveSection) {
    const original = readFileSync(dstTarget, 'utf8');
    const stripped = removeMarkdownSection(original, effectiveSection);
    if (!stripped.removed) {
      rmSync(dest, { recursive: true, force: true });
      throw new Error(`在 ${normalizedTarget} 中找不到标题为「${effectiveSection}」的 Markdown 章节`);
    }
    writeFileSync(dstTarget, stripped.content);
    const removedBytes = Buffer.byteLength(original, 'utf8') - Buffer.byteLength(stripped.content, 'utf8');
    return {
      dir: dest, kind: 'section', target: normalizedTarget, section: stripped.matchedHeading,
      targetFiles: [normalizedTarget], removedBytes, removedChars: stripped.removedChars,
    };
  }
  const removedBytes = st.size;
  rmSync(dstTarget, { force: true });
  return { dir: dest, kind: 'file', target: normalizedTarget, section: null, targetFiles: [normalizedTarget], removedBytes };
}

/** Which anonymous letter the ablated product gets for a trial: random, unless RETRO_JUDGE_ORDER fixes it. */
function pickAblatedLetter() {
  const fixed = { 'ablated-first': 'A', 'after-first': 'A', 'baseline-first': 'B', 'before-first': 'B' }[process.env.RETRO_JUDGE_ORDER ?? ''];
  return fixed ?? (randomInt(2) === 0 ? 'A' : 'B');
}

/** Run one paired trial (baseline A vs ablated B + blind judge + baseline transcript read audit). */
async function executeAblationTrial(opts, t, c, { ablated, pluginDiff, pluginRelDir, trialIndex, trialDir, codex, childEnv, timeoutMin, extraPlugins = [] }) {
  mkdirSync(trialDir, { recursive: true });
  const sides = [
    { side: 'baseline', plugin: t.afterPlugin },
    { side: 'ablated', plugin: ablated.dir },
  ];
  const products = {};
  const costs = {};
  let baselineReads = null;
  for (const s of sides) {
    const dir = join(trialDir, s.side);
    const project = workDirFor(projectName(t.repo));
    const staged = stagePlugin(s.plugin, t.afterPlugin);
    const extras = [];
    let home = null;
    try {
      // the case's other plugins: the same (post-change) copy on both sides, only the plugin under test is ablated
      for (const p of extraPlugins) extras.push(stagePlugin(p.after, p.after));
      mkdirSync(dir, { recursive: true });
      let swapped = false;
      prepareProject(t.repo, c.commit, project, () => {
        swapped = swapPluginFiles({ project, relDir: pluginRelDir, afterPlugin: t.afterPlugin, sidePlugin: s.plugin, diff: pluginDiff });
        if (c.browser) seedBrowser(project);
      });
      const name = projectName(t.repo);
      connectOrigin(project, homeRemote(originOf(t.repo), name));
      const sideDyna = opts.afterDyna;
      home = prepareHome({ c, side: 'after', t, project, name, plugin: s.plugin, dyna: sideDyna ?? null, env: childEnv });
      const base = seedRulesMemory(project, home.rules);
      const sideEnv = withDyna(withHome(childEnv, home.dir), sideDyna);
      const streamPath = join(dir, 'run.stream.jsonl');
      process.stdout.write(`  [第 ${trialIndex} 次] ${s.side} …`);
      const r = await runClaude({
        prompt: buildWorkerPrompt(c), plugin: staged.dir, extraPlugins: extras.map((e) => e.dir), model: opts.model, cwd: project,
        streamPath, timeoutMs: timeoutMin * 60_000, watch: false, env: sideEnv,
      });
      const keepProject = () => {
        cpSync(project, join(dir, 'project'), { recursive: true });
        cpSync(home.dir, join(dir, 'home'), { recursive: true });
      };
      const digest = r.digest;
      if (r.stderr) writeFileSync(join(dir, 'run.stderr.log'), r.stderr);
      products[s.side] = digest.result ? buildArtifact({
        resultText: digest.result.text,
        files: changedFiles(project, base),
        ...(home.base ? { homeFiles: changedFiles(home.dir, home.base), homePath: home.dir } : {}),
      }) : null;
      keepProject();
      if (!digest.result) {
        const why = r.timedOut ? '超时' : `退出码 ${r.status}`;
        console.log(` 没有产出 result（${why}），见 ${dir}`);
        return { code: 5, message: `第 ${trialIndex} 次 ${s.side} 没有产出 result（${why}），现场在 ${dir}`, trialDir };
      }
      costs[s.side] = digest.result.cost;
      writeFileSync(join(dir, 'result.txt'), digest.result.text);
      writeFileSync(join(dir, 'digest.json'), JSON.stringify({ session: digest.session, subagents: digest.subagents, result: { ...digest.result, text: undefined } }, null, 2));
      writeFileSync(join(dir, 'artifact.md'), products[s.side]);
      if (s.side === 'baseline') {
        const inProject = swapped ? [join(project, pluginRelDir), join(realpathSync(project), pluginRelDir)].map((p) => p.replace(/\/+$/, '')) : [];
        const roots = [...new Set([staged.dir, realpathSync(staged.dir), ...inProject])];
        baselineReads = auditTranscriptReads(eventsOf(streamPath), ablated.targetFiles, { roots, projectRelDirs: swapped ? [pluginRelDir] : [] });
        writeFileSync(join(dir, 'read-audit.json'), JSON.stringify(baselineReads, null, 2));
        console.log(` 完成，${usd(digest.result.cost)}，读取目标 ${baselineReads.totalReads} 次`);
      } else {
        console.log(` 完成，${usd(digest.result.cost)}`);
      }
    } finally {
      staged.remove();
      for (const e of extras) e.remove();
      rmSync(dirname(project), { recursive: true, force: true });
      if (home) rmSync(dirname(home.dir), { recursive: true, force: true });
    }
  }

  const judgeDir = join(trialDir, 'judge');
  mkdirSync(judgeDir, { recursive: true });
  const ablatedIs = pickAblatedLetter();
  const { A, B } = ablatedIs === 'A'
    ? { A: products.ablated, B: products.baseline }
    : { A: products.baseline, B: products.ablated };
  const judgePrompt = buildAblationJudgePrompt(c, A, B);
  let judge = codex ? 'codex' : 'claude';
  let judgeText = null;
  if (judge === 'codex') {
    const promptFile = join(judgeDir, 'prompt.md');
    writeFileSync(promptFile, judgePrompt);
    process.stdout.write(`  [第 ${trialIndex} 次] 盲测评分（Codex）…`);
    const cx = await runCodexJudge({ codex, promptFile, cwd: judgeDir, outPath: join(judgeDir, 'codex.stdout.txt'), timeoutMs: timeoutMin * 60_000, env: childEnv });
    const use = codexJudgeOutcome(cx, parseAblationVerdict);
    if (use.use) {
      judgeText = use.text;
      console.log(' 完成（不占 Claude 额度）');
    } else {
      console.log(` Codex 没给出判定（${use.why}），评委退回 Claude`);
      judge = 'claude';
    }
  }
  if (judge === 'claude') {
    const jStream = join(judgeDir, 'run.stream.jsonl');
    process.stdout.write(`  [第 ${trialIndex} 次] 盲测评分 …`);
    const j = await runClaude({ prompt: judgePrompt, model: opts.model, cwd: judgeDir, streamPath: jStream, timeoutMs: timeoutMin * 60_000, watch: false, env: childEnv });
    const jDigest = j.digest;
    if (!jDigest.result) {
      console.log(` 没有产出 result（退出码 ${j.status}），见 ${judgeDir}`);
      return { code: 5, message: `第 ${trialIndex} 次判定会话没有产出 result（退出码 ${j.status}），现场在 ${judgeDir}`, trialDir };
    }
    costs.judge = jDigest.result.cost;
    console.log(` 完成，${usd(jDigest.result.cost)}`);
    judgeText = jDigest.result.text;
  }
  writeFileSync(join(judgeDir, 'result.txt'), judgeText);

  const verdict = parseAblationVerdict(judgeText);
  const verdicts = ablationVerdictsBySide(verdict, ablatedIs);
  const cost = Object.values(costs).reduce((a, b) => a + (b ?? 0), 0);
  const trial = {
    case: c.name, trial: trialIndex, commit: c.commit, ablatedIs, judge, verdicts, baselineReads, costs, cost, trialDir,
  };
  writeFileSync(join(trialDir, 'trial-result.json'), JSON.stringify(trial, null, 2));
  return { code: verdicts ? 0 : 4, trial };
}

/** Run subtraction ablation mode across N independent copies per case without mutating the repo. */
async function runAblation(opts, t) {
  const bad = (m) => {
    console.error(m);
    return 2;
  };
  const runsPerCase = opts.runs ?? DEFAULT_ABLATION_RUNS;
  if (!Number.isSafeInteger(runsPerCase) || runsPerCase < 1) return bad(`--runs 必须是大于等于 1 的整数（现在是 ${opts.runs}）`);
  const threshold = opts.threshold ?? DEFAULT_ABLATION_THRESHOLD;
  if (typeof threshold !== 'number' || !Number.isFinite(threshold) || threshold < 0) return bad(`--threshold 必须是大于等于 0 的数字（现在是 ${opts.threshold}）`);
  if (opts.ablateSection !== null && !String(opts.ablateSection).trim()) return bad('--ablate-section 需要非空的 Markdown 章节标题');
  const names = [...new Set([...(opts.case ? [opts.case] : []), ...(opts.cases ?? [])])];
  if (!names.length) return bad('--ablate 需要用 --case <名字> 或 --cases a,b 指定要跑的用例');

  let known;
  let repo = t.repo;
  try {
    known = new Map(loadCases(t.casesRoot).map((c) => [c.name, c]));
    repo ??= git(process.cwd(), 'rev-parse', '--show-toplevel').toString('utf8').trim();
  } catch (e) {
    return bad(e.message);
  }
  const found = [];
  for (const name of names) {
    const c = known.get(name);
    if (!c) return bad(`no case "${name}"; cases: ${[...known.keys()].join(', ') || '(none)'}`);
    const problems = validateCase(c);
    if (problems.length) return bad(problems.map((p) => `${name}: ${p.field}: ${p.message}`).join('\n'));
    const noHome = homeProblem(c, t);
    if (noHome) return bad(noHome);
    let extraPlugins;
    try {
      extraPlugins = extraPluginsOf(c, { afterPlugin: t.afterPlugin, beforePlugin: t.afterPlugin });
    } catch (e) {
      return bad(e.message);
    }
    found.push({ ...c, extraPlugins });
  }

  const ablatedWorkDir = workDirFor('ablated-plugin');
  let ablated;
  try {
    ablated = prepareAblatedPlugin({ baselinePlugin: t.afterPlugin, target: opts.ablate, section: opts.ablateSection, dest: ablatedWorkDir });
  } catch (e) {
    rmSync(dirname(ablatedWorkDir), { recursive: true, force: true });
    return bad(e.message);
  }

  try {
    const timeoutMin = opts.timeoutMinExplicit ? opts.timeoutMin : (found.some((c) => c.size === 'large') ? RUN_LARGE_TIMEOUT_MIN : DEFAULT_TIMEOUT_MIN);
    const est = estimateAblationCostUsd(found.length, runsPerCase);
    const codex = locateCodex();
    console.log(`--ablate 减法消融：目标 ${ablated.target}${ablated.section ? `（章节 ${ablated.section}）` : ''}（${ablated.kind}，共 ${ablated.targetFiles.length} 个文件，移出 ${ablated.removedBytes} 字节）`);
    console.log(`用例：${names.join('、')} · 每用例 ${runsPerCase} 次独立对照 · 预注册淘汰线 ${threshold} · 预计花费约 ${usd(est.low)}–${usd(est.high)}`);
    console.log(codex ? `评委：Codex（${codex}）` : '没找到 Codex，评委用 Claude');

    const runId = new Date().toISOString().replace(/[-:]/g, '').replace(/\..*$/, '');
    const runDir = join(opts.out, 'ablation', runId);
    rmSync(runDir, { recursive: true, force: true });
    mkdirSync(runDir, { recursive: true });
    console.log(`run dir: ${runDir}`);
    const ghConfigDir = join(runDir, 'gh-config');
    mkdirSync(ghConfigDir);
    const childEnv = replayChildEnv(process.env, ghConfigDir);

    const pluginDiff = pluginDiffOf(t.afterPlugin, ablated.dir);
    const pluginRelDir = pluginRelDirOf(t.afterPlugin);
    const targetCtx = { ...t, repo };

    const trials = [];
    const baselineScores = [];
    const ablatedScores = [];
    const baselineAudits = [];
    let anyInconclusive = false;
    let totalCost = 0;

    for (const c of found) {
      console.log(`\n用例 ${c.name}（${runsPerCase} 次独立副本）：`);
      for (let k = 1; k <= runsPerCase; k++) {
        const trialDir = join(runDir, 'trials', c.name, `run-${k}`);
        const res = await executeAblationTrial(opts, targetCtx, c, {
          ablated, pluginDiff, pluginRelDir, trialIndex: k, trialDir, codex, childEnv, timeoutMin, extraPlugins: c.extraPlugins,
        });
        if (res.code === 5) {
          console.error(res.message);
          return 5;
        }
        trials.push(res.trial);
        totalCost += res.trial.cost ?? 0;
        if (res.trial.baselineReads) baselineAudits.push(res.trial.baselineReads);
        if (res.trial.verdicts) {
          baselineScores.push(res.trial.verdicts.baseline.score);
          ablatedScores.push(res.trial.verdicts.ablated.score);
        } else {
          anyInconclusive = true;
        }
      }
    }

    const readAudit = aggregateReadAudits(baselineAudits, ablated.targetFiles);
    const decision = anyInconclusive
      ? {
        ...decideAblationVerdict({ baselineScores, ablatedScores, threshold, readAudit }),
        recommendation: 'inconclusive',
        label: '没有结论',
        reason: '部分或全部盲测副本未产出有效 0–10 分数，无法按预注册淘汰线裁决',
      }
      : decideAblationVerdict({ baselineScores, ablatedScores, threshold, readAudit });
    const cost = Math.round(totalCost * 100) / 100;
    const judgesUsed = [...new Set(trials.map((x) => x.judge).filter(Boolean))];
    const judge = judgesUsed.length === 1 ? judgesUsed[0] : (judgesUsed.length > 1 ? 'mixed' : (codex ? 'codex' : 'claude'));
    const result = {
      mode: 'ablation',
      runId,
      runDir,
      target: ablated.target,
      kind: ablated.kind,
      section: ablated.section,
      targetFiles: ablated.targetFiles,
      removedBytes: ablated.removedBytes,
      cases: names,
      runsPerCase,
      threshold,
      judge,
      ...decision,
      readAudit,
      trials,
      cost,
    };
    const reportMd = formatAblationReport(result);
    writeFileSync(join(runDir, 'ablation-result.json'), JSON.stringify(result, null, 2));
    writeFileSync(join(runDir, 'ablation-report.md'), reportMd);
    console.log(`\n${reportMd}`);
    return decision.recommendation === 'inconclusive' ? 4 : 0;
  } finally {
    rmSync(dirname(ablatedWorkDir), { recursive: true, force: true });
  }
}

export async function main(argv = process.argv.slice(2)) {
  let opts;
  let t;
  try {
    opts = parseArgs(argv);
    t = resolveTargets(opts, { needPlugin: Boolean(opts.case) || opts.runLarge || Boolean(opts.ablate) });
  } catch (e) {
    console.error(e.message);
    return 2;
  }
  if (opts.ablate && (opts.list || opts.settle || opts.runLarge)) {
    console.error('--ablate 不跟 --list、--settle、--run-large 一起用');
    return 2;
  }
  if (!opts.ablate && (opts.ablateSection !== null || opts.runs !== null || opts.threshold !== null)) {
    console.error('--ablate-section、--runs、--threshold 只能和 --ablate 一起用');
    return 2;
  }
  if (opts.runLarge && (opts.settle || opts.list)) {
    console.error('--run-large 不跟 --list、--settle 一起用');
    return 2;
  }
  if (opts.list) {
    for (const c of loadCases(t.casesRoot)) console.log(`${c.name}  [${c.size}]\n  ${c.prompt}\n  题：${c.question}\n`);
    const bad = checkCasesDir(t.casesRoot);
    for (const p of bad) console.log(`格式问题 ${p.case}: ${p.field}: ${p.message}`);
    return 0;
  }
  if (opts.ablate) return runAblation(opts, t);
  if (opts.runLarge) return runLarge(opts, t);
  if (opts.settle) return settle(opts, t);
  if (opts.case) return replay(opts, t);
  console.error('usage: retro-replay.mjs --list | --case <name> | --settle <name> --run <dir> | --run-large --pr <N> (--case <name> | --cases a,b) | --ablate <path> [--ablate-section <heading>] (--case <name> | --cases a,b) [--runs 3] [--threshold 0.5]');
  return 2;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  cleanUpOnInterrupt();
  process.exitCode = await main();
}
