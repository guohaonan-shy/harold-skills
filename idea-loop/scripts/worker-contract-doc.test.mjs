/**
 * Tripwire — one page of operator baselines (`runtime/worker-contract.md`) reaches every sub-agent at every depth.
 *
 * Temporary and nested sub-agents never see the role definitions, so a baseline written only there misses them.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const PAGE = join(pluginRoot, 'runtime', 'worker-contract.md');

const FIRST_LINE = /(第一行|首行)[^\n]*`<插件根目录>\/runtime\/worker-contract\.md`/;

function section(doc, heading) {
  const level = heading.match(/^#+/)[0].length;
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.trim() === heading);
  assert.ok(start >= 0, `no "${heading}" heading`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => new RegExp(`^#{1,${level}} `).test(l));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

test('the baseline page exists, is called 操作者底线 and keeps its body to 15 lines', () => {
  assert.ok(existsSync(PAGE), 'runtime/worker-contract.md is missing');
  const page = read('runtime', 'worker-contract.md');
  const [title, ...rest] = page.split('\n');
  assert.match(title, /^# 操作者底线/, 'the title is 操作者底线');
  assert.doesNotMatch(page, /契约/, 'GLOSSARY lists 契约 as _Avoid_');
  assert.doesNotMatch(page, /^标记：/m, 'the page is not a runtime description: no marker line');
  const body = rest.filter((l) => l.trim() !== '');
  assert.ok(body.length <= 15, `body has ${body.length} lines, limit 15`);
});

test('the baseline page carries the six clauses', () => {
  const page = read('runtime', 'worker-contract.md');
  assert.match(page, /操作者（人）/, '1: works for the operator');
  assert.match(page, /kickoff 明文覆盖/, '1: yields only to an explicit kickoff override');
  assert.match(page, FIRST_LINE, '2: a further kickoff puts the page on its first line');
  assert.match(page, /`research`[^\n]*`self`/, '2: temporary research / self agents count too');
  assert.match(page, /不向人发问/, '3: never asks the human');
  assert.match(page, /blocked/, '3: a missing decision goes back as blocked');
  assert.match(page, /不擅加[^\n]*门禁/, '4: no gates beyond the done-criteria');
  assert.match(page, /范围外/, '4: no code outside the scope');
  assert.match(page, /存量[^\n]*一行/, '4: pre-existing problems get one line, they do not block');
  assert.match(page, /亲手跑过/, '5: only what was run and seen');
  const audit = page.split('\n').find((l) => l.includes('Diff 注释审计'));
  assert.ok(audit, '6: the Diff comment audit clause');
  assert.match(audit, /改代码/, '6: the clause applies when the task changes code');
  assert.match(audit, /skills\/engineering\/pr-review\/references\/review-standards\.md/, '6: it points at review-standards.md');
  assert.ok(read('skills', 'engineering', 'pr-review', 'references', 'review-standards.md').includes('Diff 注释审计'),
    'review-standards.md no longer has a Diff 注释审计 section');
});

test('the capability template and all bundled runtimes put the page on the kickoff\'s first line', () => {
  const template = section(read('runtime', 'capabilities.md'), '### 子代理');
  const item = template.split('\n').find((l) => l.startsWith('- **派一个子代理**'));
  assert.ok(item, 'the template has no 派一个子代理 item');
  assert.match(item, FIRST_LINE);
  for (const name of ['orca.md', 'orca-antigravity.md', 'orca-codex.md']) {
    const sub = section(read('runtime', name), '## 子代理');
    const dispatch = sub.split('\n').find((l) => l.startsWith('- **派一个子代理**'));
    assert.ok(dispatch, `${name} has no 派一个子代理 item`);
    assert.match(dispatch, FIRST_LINE, `${name}: 派一个子代理 puts the page on the first line`);
  }
});

test('every idea-loop orchestrator that starts a sub-agent puts the page on the kickoff\'s first line', () => {
  const sites = [
    ['skills', 'engineering', 'implement', 'SKILL.md'],
    ['skills', 'engineering', 'implement', 'references', 'start-of-run.md'],
    ['skills', 'engineering', 'pr-review', 'references', 'global-verify.md'],
    ['skills', 'engineering', 'pr-review', 'references', 'ui-walkthrough.md'],
    ['skills', 'productivity', 'dreaming', 'SKILL.md'],
    ['skills', 'productivity', 'dreaming', 'references', 'memory-tidy.md'],
    ['skills', 'engineering', 'issue-triage', 'SKILL.md'],
    ['agents', 'adr-reconciler.md'],
  ];
  const missing = sites.filter((p) => !FIRST_LINE.test(read(...p))).map((p) => p.join('/'));
  assert.deepEqual(missing, [], 'these dispatch sites do not put worker-contract.md on the first line');
});

test('every cross-model review template of pr-review opens with the read-the-page line', () => {
  for (const axis of ['spec', 'standards', 'light']) {
    const [first] = read('skills', 'engineering', 'pr-review', 'references', `codex-${axis}.md`).split('\n');
    assert.equal(first, '先读 `<插件根目录>/runtime/worker-contract.md`', `codex-${axis}.md`);
  }
});

test('both statements of the pr-review read exception name the baseline page', () => {
  const statements = {
    'AGENTS.md': read('AGENTS.md').split('\n').find((l) => l.includes('例外一处')),
    'SKILL-MECHANICS.md': read('skills', 'productivity', 'writing-for-agents', 'SKILL-MECHANICS.md')
      .split('\n').find((l) => l.includes('review-standards.md') && l.includes('例外')),
  };
  for (const [file, line] of Object.entries(statements)) {
    assert.ok(line, `${file} has no pr-review read exception`);
    for (const reader of ['`issue-session`', '`pr`', '`implement`', '`runtime/worker-contract.md`']) {
      assert.ok(line.includes(reader), `${file}: the exception lists ${reader}`);
    }
  }
});

test('no idea-loop agent definition restates the generic "不跟人对话" line', () => {
  const agents = readdirSync(join(pluginRoot, 'agents')).filter((f) => f.endsWith('.md'));
  assert.equal(agents.length, 5);
  const hits = agents.filter((f) => read('agents', f).includes('不跟人对话'));
  assert.deepEqual(hits, [], 'the baseline page says it once for every sub-agent');
});

test('README says what the baseline page is', () => {
  assert.match(read('README.md'), /runtime\/worker-contract\.md/);
});
