/**
 * Tripwire — `verify` is the one place that says how to tell whether a claim is true (spec verify-skill, issue #576);
 * `evidence` only says how to show an answer, and the places that need a claim checked point at `verify`.
 * It reads the skill text: it catches a rule written in a second place, or a missing pointer. Whether an agent
 * follows it is what the replay cases are for.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');
const dir = join(root, 'skills', 'productivity', 'verify');
const raw = existsSync(join(dir, 'SKILL.md')) ? readFileSync(join(dir, 'SKILL.md'), 'utf8') : '';
const section = (name) => raw.split(`\n## ${name}\n`)[1]?.split('\n## ')[0] ?? '';

test('the model can call verify, it carries its licence, and its text names no source', () => {
  assert.match(raw, /^---\nname: verify\ndescription: .+\n---\n/);
  assert.doesNotMatch(raw, /disable-model-invocation/);
  const licence = readFileSync(join(dir, 'LICENSE'), 'utf8');
  assert.match(licence, /cursor\/plugins/);
  assert.match(licence, /MIT License/);
  assert.match(licence, /Copyright \(c\) 2026 Cursor/);
  assert.doesNotMatch(raw, /cursor|pstack|verify-this/i);
});

test('verify has six steps, three verdicts, seven kinds of claim with what does not count, and the four rules', () => {
  assert.equal(section('步骤').match(/^\d\. \*\*/gm)?.length, 6);
  assert.match(section('步骤'), /做到第 3 步就下结论/);
  assert.deepEqual([...section('结论').matchAll(/^- \*\*(.+?)\*\*/gm)].map((m) => m[1]), ['成立', '不成立', '判断不了']);
  const rows = section('场景表').split('\n').filter((l) => l.startsWith('|'));
  assert.match(rows[0], /怎么复现 \| 怎么证明修好 \| 不算数的/);
  assert.deepEqual(rows.slice(2).map((r) => r.split('|')[1].trim()), [
    '逻辑、接口、命令行',
    '界面',
    '线上发生过几次',
    'AI 偶尔出错',
    '性能、速度、省 token',
    '外部服务保证什么',
    '埋点与遥测上报',
  ]);
  const trackingRow = rows.find((r) => r.startsWith('| 埋点与遥测上报'));
  assert.ok(trackingRow, '场景表 has a 埋点与遥测上报 row');
  assert.match(trackingRow, /真实用户路径/);
  assert.match(trackingRow, /本机临时.*接收端|浏览器网络.*只读捕获/);
  assert.match(trackingRow, /隔离测试项目/);
  assert.match(trackingRow, /严禁使用生产 key/);
  assert.match(trackingRow, /读代码/);
  assert.match(trackingRow, /mock/);
  assert.match(trackingRow, /缺本地观察入口[^\n]*判断不了/);
  assert.match(section('场景表'), /故意造故障/);
  assert.match(section('场景表'), /只读捕获本地埋点上报/);
  assert.match(section('场景表'), /不伪造被测业务接口响应|把被测后端接口假装成功/);
  assert.equal(section('判真假的规矩').match(/^- \*\*/gm)?.length, 4);
  assert.match(raw, /推测，未核实/);
});

test('verify says how many times to rerun an occasional AI error and how to read the count', () => {
  const part = section('AI 偶尔出错：跑几遍、怎么判');
  for (const re of [/各 20 遍/, /0 次才算修好/, /没修好/, /5%/, /实际花费/]) assert.match(part, re);
});

test('evidence carries no reproduction rules, and its opening sends a true-or-false question to verify', () => {
  const evidence = read('skills', 'productivity', 'evidence', 'SKILL.md');
  const body = evidence.replace(/^---\n[\s\S]*?\n---\n/, '');
  assert.match(body.split('\n## ')[0], /调 `idea-loop:verify`/);
  for (const re of [/最新基准/, /同条件/, /复现才/, /没复现的/]) assert.doesNotMatch(body, re);
  assert.doesNotMatch(evidence.match(/^description: (.*)$/m)[1], /什么算证据/);
});

test('grill and the spec draft call verify instead of carrying their own method', () => {
  const part = read('skills', 'productivity', 'grill-with-everything', 'SKILL.md').split('## 推断要验证，留下证据')[1].split('\n## ')[0];
  assert.match(part, /调 `idea-loop:verify`/);
  assert.match(part, /「这个修法能修好」、选项代价里对用户行为的推测（[^）]*），也是推断/);
  assert.match(part, /决策落定之前做/);
  assert.doesNotMatch(part, /定方案前|候选的修法/);
  assert.match(part, /\.tmp\/grill\//);
  assert.match(part, /还是就以推断为准/);
  assert.match(part, /调 `idea-loop:evidence`，看它的「视图菜单」/);
  assert.doesNotMatch(read('skills', 'engineering', 'issue-session', 'references', 'draft-spec.md'), /手段表/);
});

test("nothing in the plugin points at evidence's removed section", () => {
  const walk = (d) => readdirSync(d).flatMap((n) => {
    if (['node_modules', '.git', 'evals', 'scripts'].includes(n)) return [];
    const p = join(d, n);
    return statSync(p).isDirectory() ? walk(p) : [p];
  });
  const hits = walk(root).filter((f) => f.endsWith('.md') && /证据是什么|什么算证据/.test(readFileSync(f, 'utf8'))).map((f) => relative(root, f));
  assert.deepEqual(hits, []);
});
