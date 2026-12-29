/**
 * Tripwire — the plugin's `runtime/` directory holds:
 *   - `capabilities.md`: the closed set of capabilities with fallbacks and the capability template;
 *   - bundled runtime descriptions (files with a `标记：` line, e.g. `orca.md`, `orca-antigravity.md`);
 *   - marker-less detail references pointed to by bundled descriptions (`fake-mic.md`, `playwright-cli.md`);
 *   - `worker-contract.md`: the operator baselines every sub-agent's kickoff points at on its first line (no marker).
 *
 * Every bundled runtime description is checked by `dyna runtime check` (with inheritance resolved),
 * must keep its SessionStart `inject reference` output under the 10,000-char hook limit, and must
 * stay free of device-specific names, personal paths, project rules, or stale MCP ownership.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const dir = join(pluginRoot, 'runtime');
const read = (name) => readFileSync(join(dir, name), 'utf8');
const capabilitiesMd = read('capabilities.md');

const CAPABILITIES = ['定时任务', '会话内循环', '会话管理', '子代理', '浏览器', '交互浏览器', '向人提问', '发布审阅页', '推送', '发文件给人', '调用 MCP', '装与设置', '盯 PR'];

/** The capability names in the first column of the table under 「能力清单」. */
export function capabilitiesOf(text) {
  const start = text.indexOf('## 能力清单');
  assert.ok(start >= 0, 'no 能力清单 section');
  const rest = text.slice(start + 1);
  const end = rest.search(/\n## /);
  const section = rest.slice(0, end < 0 ? undefined : end);
  return section.split('\n').filter((l) => l.startsWith('|')).slice(2).map((l) => l.split('|')[1].trim());
}

/** The `##` section names of a runtime's data. */
export const sectionsOf = (text) => [...text.matchAll(/^## (.+)$/gm)].map((m) => m[1].trim());

/** What a runtime's data lacks (missing) or adds (extra) compared with the capability list. */
export function diff(capabilities, sections) {
  return {
    missing: capabilities.filter((c) => !sections.includes(c)),
    extra: sections.filter((s) => !capabilities.includes(s)),
  };
}

test('the capability list is the closed set of thirteen', () => {
  assert.deepEqual(capabilitiesOf(capabilitiesMd), CAPABILITIES);
});

/** The text of one `##` section of a runtime's data. */
const sectionText = (text, name) => {
  const start = text.indexOf(`\n## ${name}\n`);
  assert.ok(start >= 0, `no ${name} section`);
  const rest = text.slice(start + 1);
  const end = rest.slice(3).search(/\n## /);
  return end < 0 ? rest : rest.slice(0, end + 3);
};

test('交互浏览器: the table row is the browser the agent shares with the human, carrying their login, and the fallback is the shared one', () => {
  const row = capabilitiesMd.split('\n').find((l) => l.startsWith('| 交互浏览器 |'));
  assert.ok(row, 'no 交互浏览器 row');
  assert.match(row, /人面前/);
  assert.match(row, /登录态/);
  assert.match(row, /用完关闭自用页/);
  assert.match(row, /\| 退路[^|]*\|$/);
});

test('capabilities.md states the fallback with its two exceptions and asking in the conversation, and nothing about the removed skill', () => {
  const fallback = capabilitiesMd.slice(capabilitiesMd.indexOf('## 退路'));
  assert.match(fallback, /未做：运行环境/);
  assert.match(fallback, /例外一[\s\S]*issue-dispatch[\s\S]*停下/);
  assert.match(fallback, /例外二[\s\S]*分组/);
  assert.match(fallback, /向人提问[\s\S]*对话里问/);
  for (const gone of ['## 怎么用', '## 检测规则', '## 加一种运行环境', 'runtime-detect.mjs', 'idea-loop:runtime']) assert.ok(!capabilitiesMd.includes(gone), gone);
});

const HOOK_OUTPUT_LIMIT = 10000;

test('the runtime directory holds capabilities.md, bundled Orca descriptions, the marker-less mic reference and the operator baselines', () => {
  assert.deepEqual(readdirSync(dir).sort(), ['capabilities.md', 'fake-mic.md', 'orca-antigravity.md', 'orca-codex.md', 'orca.md', 'playwright-cli.md', 'worker-contract.md']);
  assert.doesNotMatch(read('worker-contract.md'), /^标记：/m, 'the operator baselines are not a runtime description');

  const orca = read('orca.md');
  const agy = read('orca-antigravity.md');
  const codex = read('orca-codex.md');
  const mic = read('fake-mic.md');
  const cli = read('playwright-cli.md');

  assert.match(orca, /^标记：`ORCA_APP_VERSION`/m);
  assert.doesNotMatch(orca, /\bdesigner\b(?!-master)/, 'orca.md must not reference retired designer');
  assert.doesNotMatch(agy, /\bdesigner\b(?!-master)/, 'orca-antigravity.md must not reference retired designer');
  assert.doesNotMatch(codex, /\bdesigner\b(?!-master)/, 'orca-codex.md must not reference retired designer');
  assert.match(orca, /看板状态[\s\S]*status-7[\s\S]*dyna env set orca\.status\.in-design/);
  assert.match(agy, /^标记：`ORCA_APP_VERSION` \+ `ANTIGRAVITY_APP_DATA_DIR`/m);
  assert.match(agy, /^基于：orca$/m);
  assert.match(codex, /^标记：`ORCA_APP_VERSION` \+ `CODEX_THREAD_ID`/m);
  assert.match(codex, /^基于：orca$/m);
  assert.doesNotMatch(mic, /^标记：/m, 'detail reference must not carry a marker line');
  assert.doesNotMatch(cli, /^标记：/m, 'detail reference must not carry a marker line');

  for (const [name, text] of [['orca.md', orca], ['orca-antigravity.md', agy], ['orca-codex.md', codex], ['fake-mic.md', mic], ['playwright-cli.md', cli]]) {
    for (const forbidden of ['vm-harold-1', 'fish-agent', '/home/harold', '~/home/runtime/', 'github-issue-triage', 'idea-loop 插件自带']) {
      assert.ok(!text.includes(forbidden), `${name} must not contain ${forbidden}`);
    }
  }
});

test('bundled Orca descriptions pass `dyna runtime check`, resolve in an empty home, and stay under the hook output limit', () => {
  const root = mkdtempSync(join(tmpdir(), 'runtime-bundled-'));
  try {
    const home = join(root, 'home');
    const work = join(root, 'work');
    mkdirSync(home, { recursive: true });
    mkdirSync(work, { recursive: true });
    const baseEnv = { IDEA_LOOP_PLUGIN_ROOT: pluginRoot, IDEA_LOOP_HOME: home, HOME: root };

    const stale = read('orca.md').replace(/\n## 子代理\n[\s\S]*?(?=\n## )/, '\n');
    const stalePath = join(root, 'stale-orca.md');
    writeFileSync(stalePath, stale);
    const red = runDyna(['runtime', 'check', stalePath], { env: baseEnv, cwd: work });
    assert.notEqual(red.status, 0);
    assert.match(red.stdout + red.stderr, /子代理/);

    const noClose = read('orca.md').replace(/^- \*\*关页面\*\*.*\n/m, '');
    const noClosePath = join(root, 'no-close-orca.md');
    writeFileSync(noClosePath, noClose);
    const redNoClose = runDyna(['runtime', 'check', noClosePath], { env: baseEnv, cwd: work });
    assert.notEqual(redNoClose.status, 0);
    assert.match(redNoClose.stdout + redNoClose.stderr, /交互浏览器/);
    assert.match(redNoClose.stdout + redNoClose.stderr, /关页面/);

    for (const file of ['orca.md', 'orca-antigravity.md', 'orca-codex.md']) {
      const ok = runDyna(['runtime', 'check', join(dir, file)], { env: baseEnv, cwd: work });
      assert.equal(ok.status, 0, `${file}: ${ok.stdout}${ok.stderr}`);
    }
    const auto = runDyna(['runtime', 'check'], { env: baseEnv, cwd: work });
    assert.equal(auto.status, 0, auto.stdout + auto.stderr);
    assert.match(auto.stdout, /orca/);
    assert.match(auto.stdout, /orca-antigravity/);
    assert.match(auto.stdout, /orca-codex/);

    const orcaEnv = { ...baseEnv, ORCA_APP_VERSION: '1.4.300' };
    const orcaName = runDyna(['runtime', 'name'], { env: orcaEnv, cwd: work });
    assert.equal(orcaName.status, 0, orcaName.stderr);
    assert.equal(orcaName.stdout.trim(), 'orca');
    const orcaSub = runDyna(['runtime', 'show', '子代理'], { env: orcaEnv, cwd: work });
    assert.equal(orcaSub.status, 0, orcaSub.stderr);
    assert.match(orcaSub.stdout, /Claude（原生 `Agent`）/);
    const orcaInject = runDyna(['runtime', 'inject', 'reference'], { env: orcaEnv, cwd: work });
    assert.equal(orcaInject.status, 0, orcaInject.stderr);
    assert.ok(orcaInject.stdout.length > 0 && orcaInject.stdout.length < HOOK_OUTPUT_LIMIT, `orca inject length ${orcaInject.stdout.length}`);
    assert.ok(!orcaInject.stdout.includes('${CLAUDE_PLUGIN_ROOT}'), 'plugin root placeholder must be expanded');

    const agyEnv = { ...orcaEnv, ANTIGRAVITY_APP_DATA_DIR: join(root, 'agy') };
    const agyName = runDyna(['runtime', 'name'], { env: agyEnv, cwd: work });
    assert.equal(agyName.status, 0, agyName.stderr);
    assert.equal(agyName.stdout.trim(), 'orca-antigravity');
    const agyAsk = runDyna(['runtime', 'show', '向人提问'], { env: agyEnv, cwd: work });
    assert.equal(agyAsk.status, 0, agyAsk.stderr);
    assert.match(agyAsk.stdout, /ask_question/);
    const agyCron = runDyna(['runtime', 'show', '定时任务'], { env: agyEnv, cwd: work });
    assert.equal(agyCron.status, 0, agyCron.stderr);
    assert.match(agyCron.stdout, /orca automations/);
    const agySetup = runDyna(['runtime', 'show', '装与设置'], { env: agyEnv, cwd: work });
    assert.equal(agySetup.status, 0, agySetup.stderr);
    assert.match(agySetup.stdout, /把目录加成 Orca 的项目[\s\S]*orca repo add/);
    assert.match(agySetup.stdout, /看板状态[\s\S]*dyna env set orca\.status\.in-design/);
    const agyInject = runDyna(['runtime', 'inject', 'reference'], { env: agyEnv, cwd: work });
    assert.equal(agyInject.status, 0, agyInject.stderr);
    assert.ok(agyInject.stdout.length > 0 && agyInject.stdout.length < HOOK_OUTPUT_LIMIT, `orca-antigravity inject length ${agyInject.stdout.length}`);
    assert.match(agyInject.stdout, /把目录加成 Orca 的项目[\s\S]*orca repo add/);
    assert.match(agyInject.stdout, /看板状态[\s\S]*dyna env set orca\.status\.in-design/);

    const codexEnv = { ...orcaEnv, CODEX_THREAD_ID: 'thr_test' };
    const codexName = runDyna(['runtime', 'name'], { env: codexEnv, cwd: work });
    assert.equal(codexName.status, 0, codexName.stderr);
    assert.equal(codexName.stdout.trim(), 'orca-codex');
    const codexSub = runDyna(['runtime', 'show', '子代理'], { env: codexEnv, cwd: work });
    assert.equal(codexSub.status, 0, codexSub.stderr);
    assert.match(codexSub.stdout, /spawn_agent/);
    const codexCron = runDyna(['runtime', 'show', '定时任务'], { env: codexEnv, cwd: work });
    assert.equal(codexCron.status, 0, codexCron.stderr);
    assert.match(codexCron.stdout, /orca automations/);
    const codexInject = runDyna(['runtime', 'inject', 'reference'], { env: codexEnv, cwd: work });
    assert.equal(codexInject.status, 0, codexInject.stderr);
    assert.ok(codexInject.stdout.length > 0 && codexInject.stdout.length < HOOK_OUTPUT_LIMIT, `orca-codex inject length ${codexInject.stdout.length}`);
    assert.ok(!codexInject.stdout.includes('${CLAUDE_PLUGIN_ROOT}'), 'plugin root placeholder must be expanded');
    for (const [label, injected] of [['orca', orcaInject.stdout], ['orca-antigravity', agyInject.stdout], ['orca-codex', codexInject.stdout]]) {
      assert.match(injected, /orca goto --url <地址> --page <id>/, `${label}: inject reference missing orca goto reuse`);
      assert.match(injected, /orca wait --text "<文字>" --page <id> --json/, `${label}: inject reference missing orca wait --page <id>`);
      assert.match(injected, /orca full-screenshot --page <id>/, `${label}: inject reference missing orca full-screenshot --page <id>`);
      assert.match(injected, /orca tab close --page <id>/, `${label}: inject reference missing orca tab close`);
      assert.match(injected, /browserPageId/, `${label}: inject reference missing browserPageId`);
      assert.match(injected, /展示页/, `${label}: inject reference missing 展示页 distinction`);
      assert.match(injected, /自用页/, `${label}: inject reference missing 自用页 distinction`);
      assert.match(injected, /留给人自己关/, `${label}: inject reference missing keep-for-human rule`);
      assert.match(injected, /不按 `--index`/, `${label}: inject reference missing --index ban`);
      assert.match(injected, /## 盯 PR[\s\S]*挂载监听[\s\S]*取消监听/, `${label}: inject reference missing 盯 PR`);
    }
    for (const [label, extra] of [['orca', {}], ['orca-antigravity', { ANTIGRAVITY_APP_DATA_DIR: join(root, 'agy') }], ['orca-codex', { CODEX_THREAD_ID: 'thr_test' }]]) {
      const watch = runDyna(['runtime', 'show', '盯 PR'], { env: { ...orcaEnv, ...extra }, cwd: work });
      assert.equal(watch.status, 0, `${label}: ${watch.stderr}`);
      assert.match(watch.stdout, /挂载监听[\s\S]*orca\.watch-pr\.bot[\s\S]*orca automations watch-pr[\s\S]*--once[\s\S]*24h/, `${label}: 盯 PR missing mount guidance`);
      assert.match(watch.stdout, /取消监听[\s\S]*orca automations remove/, `${label}: 盯 PR missing cancel guidance`);
      assert.doesNotMatch(watch.stdout, /Harold 2nd Brain/, `${label}: 盯 PR must not hardcode personal bot name`);
      const fence = watch.stdout.match(/```sh\n([\s\S]*?)\n```/);
      assert.ok(fence, `${label}: 盯 PR missing sh code block for 挂载监听`);
      const cmd = fence[1];
      assert.match(cmd, /orca automations watch-pr[\s\S]*--prompt "\$\(cat <<'EOF'\n[\s\S]*\nEOF\n\)"/, `${label}: 盯 PR --prompt must use single-quoted literal heredoc`);
      assert.doesNotMatch(watch.stdout, /--prompt "<prompt>"/, `${label}: 盯 PR must not wrap prompt in plain double quotes`);
      let shell = 'zsh';
      let syntax = spawnSync(shell, ['-n'], { input: cmd, encoding: 'utf8' });
      if (syntax.error?.code === 'ENOENT') {
        shell = 'sh';
        syntax = spawnSync(shell, ['-n'], { input: cmd, encoding: 'utf8' });
      }
      assert.equal(syntax.status, 0, `${label}: 盯 PR sh snippet failed ${shell} -n: ${syntax.stderr}`);
      const literalPrompt = '检查 `echo MUST_NOT_RUN` 与 $(echo MUST_NOT_RUN)';
      const probeScript = `orca() { printf '%s\\n' "$@"; }\n${cmd.replace('<prompt>', literalPrompt)}`;
      const probe = spawnSync(shell, [], { input: probeScript, encoding: 'utf8' });
      assert.equal(probe.status, 0, `${label}: 盯 PR literal heredoc probe failed in ${shell}: ${probe.stderr}`);
      assert.ok(probe.stdout.includes(literalPrompt), `${label}: 盯 PR heredoc did not preserve backticks literally:\n${probe.stdout}`);
    }
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

// The template is the one place that says what a description has to answer for each
// capability; `dyna runtime check` reads it, and the two shipped descriptions pass it.
test('the capability template has one ### per capability, in the list\'s order, and every item says what goes in, what comes back and what if not', () => {
  const start = capabilitiesMd.indexOf('\n## 能力模板\n');
  assert.ok(start >= 0, 'no 能力模板 section');
  assert.ok(start > capabilitiesMd.indexOf('\n## 退路\n'), 'the template follows the fallbacks, which stay as they were');
  const section = capabilitiesMd.slice(start + 1);
  const subs = [...section.matchAll(/^### (.+)$/gm)].map((m) => m[1].trim());
  assert.deepEqual(subs, CAPABILITIES);
  const items = section.split('\n').filter((l) => /^- \*\*/.test(l));
  assert.ok(items.length >= CAPABILITIES.length, 'every capability has at least one item');
  for (const line of items) for (const part of ['传入：', '拿回：', '做不到时：']) assert.ok(line.includes(part), `${line} has no ${part}`);
});

test('the example item of the spec is in the template: 会话管理 → 开一个 issue 会话', () => {
  const line = capabilitiesMd.split('\n').find((l) => l.startsWith('- **开一个 issue 会话**'));
  assert.ok(line, 'no 开一个 issue 会话 item');
  for (const word of ['worktree', '标题「<仓库名>#<号> <标题>」', '分组名', 'prompt', '会话 id', '例外一']) assert.ok(line.includes(word), word);
});

test('capability template 交互浏览器 distinguishes display vs self-use tabs, reuses by root domain, and requires 关页面', () => {
  const start = capabilitiesMd.indexOf('\n### 交互浏览器\n');
  assert.ok(start >= 0, 'no ### 交互浏览器 section');
  const rest = capabilitiesMd.slice(start + 1);
  const end = rest.search(/\n### /);
  const section = rest.slice(0, end < 0 ? undefined : end);
  assert.match(section, /- \*\*把一页摆给人看\*\*[^\n]*单独新开[^\n]*不与自用页混用[^\n]*留给人自己关/);
  assert.match(section, /- \*\*开页面\*\*[^\n]*按根域名[^\n]*原地跳转复用[^\n]*不动人已有的标签页/);
  assert.match(section, /- \*\*关页面\*\*[^\n]*传入：[^\n]*顺序查多站看完一站即关[^\n]*不动人自己开的页签与摆给人看的页签/);
});

/** A description made only of the template's own shape: a marker line and every capability answered 「没有」. */
const bareDescription = (capabilities) => `# sample\n\n标记：没有\n\n${capabilities.map((c) => `## ${c}\n\n没有\n`).join('\n')}`;

test('`dyna runtime check` passes a description that answers every capability in the list, and goes red when one is missing or one is added', () => {
  const home = mkdtempSync(join(tmpdir(), 'runtime-data-doc-'));
  const env = { IDEA_LOOP_PLUGIN_ROOT: pluginRoot, IDEA_LOOP_HOME: home, HOME: home };
  const check = (capabilities, name) => {
    const file = join(home, `${name}.md`);
    writeFileSync(file, bareDescription(capabilities));
    return runDyna(['runtime', 'check', file], { env, cwd: home });
  };
  const ok = check(CAPABILITIES, 'complete');
  assert.equal(ok.status, 0, ok.stdout + ok.stderr);
  const missing = check(CAPABILITIES.slice(1), 'missing');
  assert.notEqual(missing.status, 0);
  assert.match(missing.stdout + missing.stderr, /定时任务/);
  const extra = check([...CAPABILITIES, '新能力'], 'extra');
  assert.notEqual(extra.status, 0);
  assert.match(extra.stdout + extra.stderr, /新能力/);
});

test('the section diff goes red when a capability is missing or one is added', () => {
  const sections = sectionsOf(bareDescription(CAPABILITIES));
  assert.deepEqual(sections, CAPABILITIES);
  assert.deepEqual(diff(CAPABILITIES, sections.slice(1)).missing, ['定时任务']);
  assert.deepEqual(diff(CAPABILITIES, [...sections, '新能力']).extra, ['新能力']);
  const cut = capabilitiesMd.replace(/^\| 推送 \|.*\n/m, '');
  assert.notDeepEqual(capabilitiesOf(cut), CAPABILITIES);
});

test('capabilities.md names no removed skill, script or command', () => {
  for (const gone of ['runtime handoff', 'idea-loop:runtime', 'idea-loop:browser', 'SKILL.md', '.mjs', '${CLAUDE_PLUGIN_ROOT}/scripts']) assert.ok(!capabilitiesMd.includes(gone), gone);
});

test('every bundled description\'s 「浏览器」 points at runtime/playwright-cli.md with no mcp__playwright, and 「交互浏览器」 opens the page in front of the human', () => {
  const root = mkdtempSync(join(tmpdir(), 'runtime-browser-pointer-'));
  try {
    const env = { IDEA_LOOP_PLUGIN_ROOT: pluginRoot, IDEA_LOOP_HOME: join(root, 'home'), HOME: root, ORCA_APP_VERSION: '1.4.300' };
    mkdirSync(env.IDEA_LOOP_HOME, { recursive: true });
    for (const [name, extra] of [['orca', {}], ['orca-antigravity', { ANTIGRAVITY_APP_DATA_DIR: join(root, 'agy') }], ['orca-codex', { CODEX_THREAD_ID: 'thr_test' }]]) {
      const browser = runDyna(['runtime', 'show', '浏览器'], { env: { ...env, ...extra }, cwd: root });
      assert.equal(browser.status, 0, `${name}: ${browser.stderr}`);
      assert.match(browser.stdout, /\*\*全部做法\*\*[^\n]*runtime\/playwright-cli\.md/, `${name}: 「浏览器」 does not point at runtime/playwright-cli.md`);
      assert.doesNotMatch(browser.stdout, /mcp__playwright/, `${name}: 「浏览器」 still names a Playwright MCP tool`);
      const shared = runDyna(['runtime', 'show', '交互浏览器'], { env: { ...env, ...extra }, cwd: root });
      assert.equal(shared.status, 0, `${name}: ${shared.stderr}`);
      assert.match(shared.stdout, /把一页摆给人看[^\n]*单独新开[^\n]*orca tab create/, `${name}: 「交互浏览器」 lacks showing a page with orca tab create`);
      assert.match(shared.stdout, /开页面[^\n]*按根域名[^\n]*orca goto --url <地址> --page <id>/, `${name}: 「交互浏览器」 lacks root-domain reuse with orca goto`);
      assert.match(shared.stdout, /读页面[^\n]*orca wait --text "<文字>" --page <id> --json/, `${name}: 「交互浏览器」 lacks orca wait --page <id>`);
      assert.match(shared.stdout, /截图[^\n]*orca full-screenshot --page <id>/, `${name}: 「交互浏览器」 lacks orca full-screenshot --page <id>`);
      assert.match(shared.stdout, /关页面[^\n]*orca tab close --page <id>/, `${name}: 「交互浏览器」 lacks closing with orca tab close --page`);
      assert.match(shared.stdout, /留给人自己关/, `${name}: 「交互浏览器」 lacks keeping display/human tabs open`);
    }
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('playwright-cli.md says it holds in every runtime and covers every part of the agent\'s own browser', () => {
  const cli = read('playwright-cli.md');
  assert.match(cli, /跟运行环境无关/);
  for (const word of ['npm i -g @playwright/cli', 'playwright-cli --version', '-s=', 'run-code --filename', 'route', 'state-load', '要登录：', 'playwright-cli show', 'state-save', '.tmp/auth/', 'fake-mic.md']) {
    assert.ok(cli.includes(word), `playwright-cli.md lacks ${word}`);
  }
  assert.doesNotMatch(cli, /mcp__playwright|npx -y @playwright\/cli/);
});

test('all bundled runtimes declare subagent roles by t1-t4 tier with no hardcoded vendor model names and dispatch via dyna agent tier resolve / spawn', () => {
  const expectedTiers = [
    ['explorer', 't1'],
    ['issue-triager', 't1'],
    ['implementer', 't2'],
    ['memory-mechanizer', 't2'],
    ['adr-reconciler', 't3'],
    ['verifier', 't3'],
    ['designer-master', 't4'],
  ];
  for (const file of ['orca.md', 'orca-antigravity.md', 'orca-codex.md']) {
    const sub = sectionText(read(file), '子代理');
    assert.doesNotMatch(sub, /\b(haiku|sonnet|opus|fable)\b/i, `${file} 「子代理」 must not hardcode vendor model names`);
    assert.doesNotMatch(sub, /Model:\s*"(flash|inherit|pro|flash_lite)"/, `${file} 「子代理」 must not hardcode Antigravity Model aliases`);
    assert.doesNotMatch(sub, /\b(design-steward|ui-reviewer|ui-master|uiux-imaginer)\b/, `${file} 「子代理」 must not list retired design agents`);
    const tableRows = sub.split('\n').filter((l) => l.startsWith('|')).slice(2);
    for (const [role, tier] of expectedTiers) {
      const row = tableRows.find((l) => l.includes(`\`${role}\``));
      assert.ok(row, `${file}: missing roster row for ${role}`);
      assert.match(row, new RegExp(`\\|\\s*\`${tier}\`\\s*\\|`), `${file}: ${role} must map to tier ${tier}`);
    }
    const readOnlyRow = tableRows.find((l) => /只读小任务/.test(l));
    assert.ok(readOnlyRow, `${file}: missing row for pure read-only small tasks`);
    assert.match(readOnlyRow, /\|\s*`t1`\s*\|/, `${file}: pure read-only small tasks must map to tier t1`);

    const dispatch = sub.split('\n').find((l) => l.startsWith('- **派一个子代理**'));
    assert.ok(dispatch, `${file}: missing 派一个子代理 item`);
    assert.match(dispatch, /dyna agent tier resolve/, `${file}: 派一个子代理 must resolve tier via dyna agent tier resolve`);
    assert.match(dispatch, /dyna agent spawn/, `${file}: 派一个子代理 must dispatch spawn via dyna agent spawn`);
    assert.doesNotMatch(dispatch, /orca orchestration worker-start/, `${file}: 派一个子代理 must not hand-assemble orca orchestration worker-start`);
  }
});

test('orca-antigravity 「子代理」 routes write/command roles through TypeName "self" and loads agents/<role>.md in the kickoff', () => {
  const root = mkdtempSync(join(tmpdir(), 'runtime-agy-subagent-'));
  try {
    const home = join(root, 'home');
    mkdirSync(home, { recursive: true });
    const env = {
      IDEA_LOOP_PLUGIN_ROOT: pluginRoot,
      IDEA_LOOP_HOME: home,
      HOME: root,
      ORCA_APP_VERSION: '1.4.300',
      ANTIGRAVITY_APP_DATA_DIR: join(root, 'agy'),
    };
    const res = runDyna(['runtime', 'show', '子代理'], { env, cwd: root });
    assert.equal(res.status, 0, res.stderr);
    const sub = res.stdout;

    assert.match(sub, /默认[^\n]*(只读|无写文件)[^\n]*`TypeName: "self"`/, 'overview states why write/command roles use TypeName: "self"');

    const tableRows = sub.split('\n').filter((l) => l.startsWith('|')).slice(2);
    const rowFor = (role) => tableRows.find((l) => l.includes(`\`${role}\``));

    const selfRoles = [
      ['explorer', 't1'],
      ['issue-triager', 't1'],
      ['implementer', 't2'],
      ['memory-mechanizer', 't2'],
      ['adr-reconciler', 't3'],
      ['verifier', 't3'],
      ['designer-master', 't4'],
    ];
    for (const [role, tier] of selfRoles) {
      const row = rowFor(role);
      assert.ok(row, `missing roster row for ${role}`);
      assert.match(row, new RegExp(`\\|\\s*\`${tier}\`\\s*\\|`), `${role} row must declare tier ${tier}`);
      assert.match(row, /`TypeName: "self"`/, `${role} row must use TypeName: "self"`);
      assert.match(row, /`Workspace: "inherit"`/, `${role} row must keep Workspace: "inherit"`);
    }

    const dmRow = rowFor('designer-master');
    assert.ok(dmRow, 'missing roster row for designer-master');
    assert.match(dmRow, /跨模型|跨 provider/, 'designer-master row must state cross-model independent reviewer principle');
    assert.doesNotMatch(sub, /\b(design-steward|ui-reviewer|ui-master|uiux-imaginer)\b/, 'retired design agents must not remain in orca-antigravity');

    const researchRow = tableRows.find((l) => l.includes('`TypeName: "research"`'));
    assert.ok(researchRow, 'missing roster row for pure read-only research tasks');
    assert.match(researchRow, /\|\s*`t1`\s*\|/, 'pure read-only research row must declare tier t1');
    assert.ok(!researchRow.includes('`explorer`'), 'pure read-only research row must be separate from explorer');

    const dispatch = sub.split('\n').find((l) => l.startsWith('- **派一个子代理**'));
    assert.ok(dispatch, 'missing 派一个子代理 item');
    assert.match(dispatch, /`TypeName: "self"`[^\n]*`[^`\n]*agents\/<角色>\.md`/, 'dispatch item requires reading agents/<角色>.md when using self');
    assert.match(dispatch, /无独立定义文件|memory-mechanizer/, 'dispatch item notes roles without a standalone agent definition file');
    assert.match(dispatch, /`Model: "<nativeModel>"`/, 'dispatch item passes nativeModel from dyna agent tier resolve');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
