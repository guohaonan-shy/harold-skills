/**
 * Tripwire — setup's two runtime steps: pick the device's default runtime, and generate this machine's description
 * from the capability template (the plugin carries none; spec dyna-app-layer-cleanup).
 *
 * - SKILL.md 「home」: a pointer to references/runtime-env.md plus the completion condition naming the runtime; it
 *   stays a pointer (the steps are in the reference).
 * - references/runtime-env.md: the two steps, each ending in a completion condition made of what can be checked
 *   (the name saved via `dyna env set runtime`; `dyna runtime check` passing, then committed or excluded).
 * - the three places a description can live (project, home, user root) are named in the order dyna looks in them, with
 *   no plugin copy to read and no local override.
 * - step 2 runs when no description is found (or the human wants an environment that is not listed), looks at the
 *   current environment itself (tools, environment variables, a command's help), takes the human's documentation in
 *   all three forms the repository's AGENTS.md asks for (a link, a file, or text the human pastes in), asks where to
 *   put the file, and keeps a project's `.idea-loop/` out of git.
 * - no file of setup names `handoff` or a runtime of the plugin's own (the preflight table included): the list of
 *   runtimes is whatever the descriptions say, not a list written into setup.
 * - the README says how a runtime is added (one more description, no dyna change), and mentions `runtime check`
 *   and `runtime record`, and no longer `handoff`, in the runtime row.
 *
 * `SETUP_DOCS_ROOT` points the test at another copy of skills/engineering/setup, `README_PATH` at another README
 * (the text before the change), to see that these checks fail on it.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const setupDir = process.env.SETUP_DOCS_ROOT || join(pluginRoot, 'skills', 'engineering', 'setup');
const readIn = (...p) => readFileSync(join(setupDir, ...p), 'utf8');
const readme = readFileSync(process.env.README_PATH || join(pluginRoot, 'README.md'), 'utf8');
const skill = readIn('SKILL.md');
const body = skill.split(/^---\s*$/m).slice(2).join('---');
const ref = (() => { try { return readIn('references', 'runtime-env.md'); } catch { return ''; } })();

function section(text, title) {
  const m = text.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |$(?![\\s\\S]))`, 'm'));
  return m ? m[1] : null;
}

function filesUnder(dir) {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? filesUnder(p) : [p];
  });
}

test('SKILL.md 「home」 points at runtime-env.md and its completion condition names the runtime, still a pointer', () => {
  const s = section(body, 'home');
  assert.ok(s, 'SKILL.md body has no 「home」 section');
  assert.ok(s.includes('references/runtime-env.md'), '「home」 does not point at references/runtime-env.md');
  assert.match(s, /完成条件：[^\n]*运行环境选过或人拒绝/);
  assert.ok([...s].length < 400, `「home」 section is ${[...s].length} characters: it is growing past a pointer`);
});

test('the SKILL.md body stays within the 4500-character line', () => {
  assert.ok([...body].length <= 4500, `body is ${[...body].length} characters`);
});

test('runtime-env.md has the two steps, each with a completion condition', () => {
  const pick = section(ref, '1\\. 选运行环境');
  const gen = section(ref, '2\\. 照模板生成这台机器的说明');
  assert.ok(pick, 'no step 「1. 选运行环境」');
  assert.ok(gen, 'no step 「2. 照模板生成这台机器的说明」');
  assert.match(pick, /^完成条件：/m);
  assert.match(gen, /^完成条件：/m);
});

test('the three places are named in the order dyna looks in them, and nothing reads the plugin for a description or talks of a local override', () => {
  const at = (re) => ref.search(re);
  const project = at(/项目：[^\n]*\.idea-loop\/runtime\/<名>\.md/);
  const home = at(/home：`~\/home\/runtime\/<名>\.md`/);
  const root = at(/用户根目录：`~\/\.idea-loop\/runtime\/<名>\.md`/);
  assert.ok(project >= 0 && home > project && root > home, 'project, then home, then the user root');
  assert.match(ref, /先找到的整份生效，三处之间不合并/);
  assert.match(ref, /推荐放这里/, 'home is the recommended place');
  assert.doesNotMatch(ref, /本机覆盖|按小节覆盖/);
  assert.doesNotMatch(ref, /\$\{CLAUDE_PLUGIN_ROOT\}\/runtime\/\*|runtime\/\*\.md` 和/, 'step 1 does not read the plugin for descriptions');
});

test('step 1 lists the descriptions of all three places with their markers, says what is found now, asks, and writes the pick via `dyna env set runtime`', () => {
  const s = section(ref, '1\\. 选运行环境');
  assert.match(s, /读三处的 `runtime\/\*\.md`/);
  assert.match(s, /标记：/);
  assert.match(s, /dyna runtime name/);
  assert.match(s, /认不出/);
  assert.match(s, /有标记的环境[^\n]*自己认得出/);
  assert.match(s, /人选的只在[^\n]*兜底/);
  assert.match(s, /『向人提问』/);
  assert.match(s, /dyna env set runtime <名>/);
  assert.doesNotMatch(ref, /\bselected\b/, 'runtime-env.md no longer mentions selected');
});

test('step 2 runs when no description is found, looks at the current environment, reads the human\'s documentation, asks where to put it, writes per capability from the template, has each section approved, checks, commits or excludes', () => {
  const s = section(ref, '2\\. 照模板生成这台机器的说明');
  assert.match(s, /`dyna runtime name` 认不出时做/);
  assert.match(s, /会话里有哪些工具/);
  assert.match(s, /`env` 里有哪些环境变量/);
  assert.match(s, /`help`/);
  assert.match(s, /文档（链接、文件，或直接贴进来的正文）/);
  assert.match(s, /「能力模板」/);
  assert.doesNotMatch(s, /格式样例/, 'the plugin has no description to take the format from');
  assert.match(s, /项目、home、用户根目录，推荐 home/);
  assert.match(s, /标记行/);
  assert.match(s, /标记：没有/);
  assert.match(s, /「没有」/);
  assert.match(s, /逐节摆给人批/);
  assert.match(s, /dyna runtime check <文件>/);
  assert.match(s, /dyna home commit [^\n]*<名>\.md/);
  assert.match(s, /`\.idea-loop\/` 加进这个项目 `\.git\/info\/exclude`/);
  assert.match(s, /完成条件：[^\n]*dyna runtime check[^\n]*提交或排除/);
});

test('no file of setup mentions handoff or a runtime of the plugin\'s own', () => {
  for (const f of filesUnder(setupDir).filter((p) => p.endsWith('.md'))) {
    const t = readFileSync(f, 'utf8');
    assert.doesNotMatch(t, /handoff/i, `${f} mentions handoff`);
    assert.doesNotMatch(t, /\bmagi\b|claude-desktop/, `${f} names a runtime of the plugin's own`);
  }
});

test('the README says how setup picks and adds a runtime, and mentions runtime check and runtime record', () => {
  assert.match(readme, /`references\/runtime-env\.md`/);
  assert.match(readme, /`dyna env set runtime`/);
  assert.doesNotMatch(readme, /runtime\/selected/);
  assert.match(readme, /`dyna runtime check` has to pass before it is committed/);
  assert.match(readme, /`dyna runtime check \[<file>\]` checks a description/);
  assert.match(readme, /`dyna runtime record`/);
});

test('the README\'s runtime row no longer mentions handoff', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `dyna runtime`'));
  assert.ok(row, 'no runtime row in the README');
  assert.doesNotMatch(row, /handoff/i);
});
