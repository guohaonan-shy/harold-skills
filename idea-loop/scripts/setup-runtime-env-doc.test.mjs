/**
 * Tripwire — setup's two runtime steps: pick the device's default runtime, and either verify a plugin-bundled
 * description or generate this machine's description from the capability template (spec runtime-docs-in-plugin, #677).
 *
 * - SKILL.md 「home」: a pointer to references/runtime-env.md plus the completion condition naming the runtime; it
 *   stays a pointer (the steps are in the reference).
 * - references/runtime-env.md: no longer says the plugin carries no runtime descriptions; names the four places in
 *   the order dyna looks in them (project, home, user root, plugin), first match wins whole with no merging across
 *   places and no local override.
 * - step 1 lists descriptions across all four places with their markers, says what `dyna runtime name` finds, asks
 *   when needed, and writes `runtime/selected` (in home when the chosen description lives in the read-only plugin).
 * - step 2 splits clearly into two branches, each with its own completion condition:
 *   1. plugin already ships the description: do not generate from the template; verify `dyna runtime check` passes and
 *      prompt to remove any same-named shadowing copy in project, home, or user root.
 *   2. plugin does not ship it (or the human wants an unlisted runtime): inspect the current environment (tools,
 *      environment variables, command help), take documentation in all three forms (link, file, pasted text), ask
 *      where to put it, write from the capability template, get section approval, run `dyna runtime check <file>`,
 *      and commit or exclude.
 * - no file of setup names `handoff` or a specific runtime (the preflight table included): the list of runtimes is
 *   whatever the descriptions say, not a list written into setup.
 * - the README describes the four places, the plugin-bundled branch (verify `dyna runtime check` + shadowing notice),
 *   and mentions `runtime check` and `runtime record`, and no longer `handoff`, in the runtime row.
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

function subsection(text, title) {
  const m = text.match(new RegExp(`^### ${title}\\s*$([\\s\\S]*?)(?=^### |^## |$(?![\\s\\S]))`, 'm'));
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

test('runtime-env.md has the two steps, with completion conditions for step 1 and both branches of step 2', () => {
  const pick = section(ref, '1\\. 选运行环境');
  const step2 = section(ref, '2\\. 核对或生成运行环境说明');
  assert.ok(pick, 'no step 「1. 选运行环境」');
  assert.ok(step2, 'no step 「2. 核对或生成运行环境说明」');
  assert.match(pick, /^完成条件：/m);
  const bundled = subsection(step2, '插件已带说明');
  const custom = subsection(step2, '插件未带说明');
  assert.ok(bundled, 'no 「插件已带说明」 branch in step 2');
  assert.ok(custom, 'no 「插件未带说明」 branch in step 2');
  assert.match(bundled, /^完成条件：/m);
  assert.match(custom, /^完成条件：/m);
});

test('the four places are named in the order dyna looks in them, no longer saying the plugin carries none, and no local override', () => {
  assert.doesNotMatch(ref, /插件不带任何运行环境的说明/, 'stale claim that the plugin carries no runtime descriptions');
  const at = (re) => ref.search(re);
  const project = at(/项目：[^\n]*\.idea-loop\/runtime\/<名>\.md/);
  const home = at(/home：`~\/home\/runtime\/<名>\.md`/);
  const root = at(/用户根目录：`~\/\.idea-loop\/runtime\/<名>\.md`/);
  const plugin = at(/插件：`[^\n]*\/runtime\/<名>\.md`/);
  assert.ok(project >= 0 && home > project && root > home && plugin > root, 'project, then home, then user root, then plugin');
  assert.match(ref, /先找到的整份生效，各处之间不合并/);
  assert.match(ref, /推荐放这里/, 'home is the recommended place');
  assert.doesNotMatch(ref, /本机覆盖|按小节覆盖/);
});

test('step 1 lists the descriptions of all four places with their markers, says what is found now, asks, writes `runtime/selected` (in home when the description is in the plugin)', () => {
  const s = section(ref, '1\\. 选运行环境');
  assert.match(s, /读四处的 `runtime\/\*\.md`/);
  assert.match(s, /标记：/);
  assert.match(s, /dyna runtime name/);
  assert.match(s, /认不出/);
  assert.match(s, /有标记的[^\n]*自己认得出/);
  assert.match(s, /人选的只在[^\n]*兜底/);
  assert.match(s, /『向人提问』/);
  assert.match(s, /那份说明所在那一处的 `runtime\/selected`/);
  assert.match(s, /`~\/home\/runtime\/selected`/);
  assert.match(s, /dyna home commit [^\n]*selected/);
});

test('step 2 bundled branch does not generate from the template, verifies `dyna runtime check`, and prompts to remove shadowing copies', () => {
  const step2 = section(ref, '2\\. 核对或生成运行环境说明');
  const bundled = subsection(step2, '插件已带说明');
  assert.ok(bundled, 'no 「插件已带说明」 branch');
  assert.match(bundled, /不再照能力模板生成/);
  assert.match(bundled, /dyna runtime check/);
  assert.match(bundled, /同名[^\n]*盖住了插件版[^\n]*可以删除|盖住了插件版[^\n]*可以删除/);
  assert.match(bundled, /完成条件：[^\n]*dyna runtime check/);
});

test('step 2 custom branch runs when plugin has no description or human wants an unlisted one, looks at the current environment, reads docs, asks where to put it, writes from template, approves, checks, commits or excludes', () => {
  const step2 = section(ref, '2\\. 核对或生成运行环境说明');
  const s = subsection(step2, '插件未带说明');
  assert.ok(s, 'no 「插件未带说明」 branch');
  assert.match(s, /`dyna runtime name` 认不出/);
  assert.match(s, /会话里有哪些工具/);
  assert.match(s, /`env` 里有哪些环境变量/);
  assert.match(s, /`help`/);
  assert.match(s, /文档（链接、文件，或直接贴进来的正文）/);
  assert.match(s, /「能力模板」/);
  assert.doesNotMatch(s, /格式样例/, 'does not copy a format example from another runtime');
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

test('no file of setup mentions handoff or a specific runtime name', () => {
  for (const f of filesUnder(setupDir).filter((p) => p.endsWith('.md'))) {
    const t = readFileSync(f, 'utf8');
    assert.doesNotMatch(t, /handoff/i, `${f} mentions handoff`);
    assert.doesNotMatch(t, /\bmagi\b|claude-desktop|\borca\b/i, `${f} names a specific runtime`);
  }
});

test('the README describes four places, the plugin-bundled branch, runtime check and runtime record, and drops the stale "no descriptions" wording', () => {
  assert.match(readme, /`references\/runtime-env\.md`/);
  assert.doesNotMatch(readme, /the plugin carries none/i);
  assert.doesNotMatch(readme, /ships no description of any runtime/i);
  assert.match(readme, /four places/i);
  assert.match(readme, /`runtime\/selected` beside the description/);
  assert.match(readme, /shadows the plugin copy|shadowing copy/i);
  assert.match(readme, /`dyna runtime check` has to pass before it is committed/);
  assert.match(readme, /`dyna runtime check \[<file>\]` checks a description/);
  assert.match(readme, /`dyna runtime record`/);
});

test('the README\'s runtime row no longer mentions handoff', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `dyna runtime`'));
  assert.ok(row, 'no runtime row in the README');
  assert.doesNotMatch(row, /handoff/i);
});
