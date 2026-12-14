/**
 * Tripwire — a project keeps its observability profile in `<项目目录>/OBSERVABILITY.md`, and `idea-loop:observability`
 * is the one place that says how to read it, query live data and keep dashboards in step (spec observability-foundation-recall,
 * issue #761). It reads the skill text: it catches a missing file, section, guard or pointer, a connector written by its
 * full prefixed name, a project name, and a body over its length line. Whether an agent follows the pointers is what the
 * goal cases `observability-dashboard-readonly-guard`, `verify-recall-observability` and `to-spec-observability-plan` are for.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = join(pluginRoot, '..');
const read = (...p) => (existsSync(join(pluginRoot, ...p)) ? readFileSync(join(pluginRoot, ...p), 'utf8') : '');
const bodyOf = (raw) => raw.replace(/^---\n[\s\S]*?\n---\n/, '');
const SKILL = ['skills', 'productivity', 'observability'];
const skillPath = join(...SKILL, 'SKILL.md');
const profilePath = join(...SKILL, 'references', 'observability-md.md');
const dashboardsPath = join(...SKILL, 'references', 'dashboards.md');
const CALL = '调 `idea-loop:observability`';
// a pointer that only fires when the project has the profile, and says what happens when it does not
const SKIP = /(没有|无)[^。\n]*跳过/;

test('the skill and its two references exist; the model can call it; the body stays under 4500 characters', () => {
  for (const p of [skillPath, profilePath, dashboardsPath]) assert.ok(existsSync(join(pluginRoot, p)), `${p} is missing`);
  const raw = read(skillPath);
  assert.match(raw, /^---\nname: observability\ndescription: .+\n---\n/);
  assert.doesNotMatch(raw, /disable-model-invocation/);
  assert.match(raw.match(/^description: (.+)$/m)[1], /OBSERVABILITY\.md/);
  assert.ok([...bodyOf(raw)].length <= 4500, `observability body is ${[...bodyOf(raw)].length} characters`);
});

test('the profile reference defines the four sections, the local observation entry and both kinds of metric', () => {
  const md = read(profilePath);
  const h2 = [...md.matchAll(/^## (.+)$/gm)].map((m) => m[1]);
  for (const name of ['数据源与连接器', '核心指标与健康口径', '埋点与遥测清单', '可视化看板']) {
    assert.ok(h2.some((h) => h.includes(name)), `section 「${name}」 is missing from observability-md.md`);
  }
  assert.match(md, /本地验证观察入口/);
  assert.match(md, /生产[^。\n]*写 key/);
  assert.match(md, /稳定性/);
  assert.match(md, /增长/);
  for (const re of [/拉新/, /日活/, /留存/, /付费/, /错误率/]) assert.match(md, re);
});

test('reading is autonomous and read-only; writing a dashboard waits for an explicit ask or a confirmed spec; read-only falls back to drafts', () => {
  const body = bodyOf(read(skillPath));
  assert.match(body, /references\/observability-md\.md/);
  assert.match(body, /references\/dashboards\.md/);
  assert.match(body, /不问人/);
  assert.match(body, /采集是通的/);
  assert.match(body, /`idea-loop:verify`/);
  assert.match(body, /查不到/);
  assert.match(body, /人明确要求[^。\n]*已确认[^。\n]*spec/);
  const dash = read(dashboardsPath);
  assert.match(dash, /只读/);
  assert.match(dash, /配置草稿/);
  assert.match(dash, /查询语句/);
  assert.match(dash, /PromQL|LogQL|HogQL|SQL/);
  assert.match(dash, /操作步骤/);
  assert.match(dash, /不写成已上线|没有写进线上|不说已写入|不当成已写入/);
  assert.match(dash, /「可视化看板」/);
  assert.match(dash, /人手写的口径与备注/);
});

test('connectors are named by their short tool names and called through the runtime, with no prefixed names and no project in the text', () => {
  const all = [skillPath, profilePath, dashboardsPath].map((p) => read(p)).join('\n');
  assert.match(all, /工具短名/);
  assert.match(all, /调用 MCP/);
  assert.doesNotMatch(all, /mcp__/);
  for (const re of [/toeflair|tofelair|\btoefl\b/i, /harold/i, /备考|错题|听力/]) assert.doesNotMatch(all, re);
});

test('wiki-conventions lists OBSERVABILITY.md among the project files and points at the skill; its body stays at 4400 or under', () => {
  const raw = read('skills', 'productivity', 'wiki-conventions', 'SKILL.md');
  const projectDir = raw.split('\n### 项目目录\n')[1]?.split('\n### ')[0] ?? '';
  assert.match(projectDir, /OBSERVABILITY\.md/);
  assert.match(projectDir, /`idea-loop:observability`/);
  assert.ok([...bodyOf(raw)].length <= 4400, `wiki-conventions body is ${[...bodyOf(raw)].length} characters`);
});

test('verify sends the 线上发生过几次 row and the guess about user behaviour to the skill when the profile is there', () => {
  const raw = read('skills', 'productivity', 'verify', 'SKILL.md');
  const row = raw.split('\n').find((l) => l.startsWith('| 线上发生过几次 |')) ?? '';
  const how = row.split('|')[2] ?? '';
  for (const part of [how, raw.split('\n').find((l) => l.startsWith('选项代价里对用户行为的推测')) ?? '']) {
    assert.match(part, /OBSERVABILITY\.md/);
    assert.ok(part.includes(CALL), `missing ${CALL}: ${part}`);
    assert.match(part, SKIP);
  }
});

test('issue-triager\'s 线上数据 line in step 4 calls the skill when the profile is there', () => {
  const raw = read('agents', 'issue-triager.md');
  const line = raw.split('\n').find((l) => /^\s+- 线上数据/.test(l)) ?? '';
  assert.match(line, /OBSERVABILITY\.md/);
  assert.ok(line.includes(CALL));
  assert.match(line, SKIP);
});

test('to-spec reads the profile in step 3 and 方案 asks for the tracking changes in one line, still with 前端交互 as its only sub-section; body at 4400 or under', () => {
  const raw = read('skills', 'engineering', 'to-spec', 'SKILL.md');
  const body = bodyOf(raw);
  const step3 = body.match(/^3\. \*\*探代码并谈 seam\*\*[\s\S]*?(?=^4\. \*\*)/m)?.[0] ?? '';
  assert.match(step3, /OBSERVABILITY\.md/);
  assert.ok(step3.includes(CALL));
  assert.match(step3, SKIP);
  // the no-profile rule sits where the profile is read, so no section of the spec mentions it, not only 方案
  assert.match(step3, /没有[^。\n]*各节[^。\n]*都不提/);
  const template = body.match(/<spec-template>([\s\S]*?)<\/spec-template>/)?.[1] ?? '';
  const plan = template.split('\n## 方案\n')[1]?.split('\n## ')[0] ?? '';
  const before = plan.split(/^### /m)[0];
  const line = before.split('\n').find((l) => l.includes('OBSERVABILITY.md')) ?? '';
  assert.match(line, /埋点、日志、指标与看板/);
  assert.match(line, /不涉及/);
  assert.match(line, SKIP);
  assert.deepEqual([...plan.matchAll(/`### ([^`]+)`/g)].map((m) => m[1]), ['前端交互']);
  assert.doesNotMatch(plan, /^### (?!前端交互)/m);
  assert.ok([...body].length <= 4400, `to-spec body is ${[...body].length} characters`);
});

test('draft-spec reads the profile among its inputs and its self-check asks 方案 to account for the tracking changes', () => {
  const md = read('skills', 'engineering', 'issue-session', 'references', 'draft-spec.md');
  const input = md.split('\n## 输入\n')[1]?.split('\n## ')[0] ?? '';
  assert.match(input, /OBSERVABILITY\.md/);
  assert.ok(input.includes(CALL));
  assert.match(input, SKIP);
  const check = md.split('\n## 自己校验\n')[1]?.split('\n## ')[0] ?? '';
  const item = check.split('\n').find((l) => l.includes('OBSERVABILITY.md')) ?? '';
  assert.match(item, /「方案」/);
  assert.match(item, /埋点/);
  assert.match(item, /不涉及/);
  assert.match(item, SKIP);
});

test('dyna spec skill-lint is clean on every file this change touches', () => {
  const files = [
    skillPath, profilePath, dashboardsPath,
    join('skills', 'productivity', 'wiki-conventions', 'SKILL.md'),
    join('skills', 'productivity', 'wiki-conventions', 'references', 'tmp-layout.md'),
    join('skills', 'productivity', 'verify', 'SKILL.md'),
    join('agents', 'issue-triager.md'),
    join('skills', 'engineering', 'to-spec', 'SKILL.md'),
    join('skills', 'engineering', 'issue-session', 'references', 'draft-spec.md'),
  ].map((p) => join('idea-loop', p));
  for (const f of files) assert.ok(existsSync(join(repoRoot, f)), `${f} is missing`);
  const r = runDyna(['spec', 'skill-lint', ...files], { cwd: repoRoot });
  assert.equal(r.status, 0, `${r.stdout}${r.stderr}`);
});
