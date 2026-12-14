/**
 * Tripwire — how to lay out what a human reads lives in the `evidence` skill, and adding a rule starts with "is it a
 * special case of an existing one".
 *
 * These checks pin: evidence opens with the reader model, carries the shared writing rules (the unfamiliar-name rule now
 * lives in the fixed text's 「沟通」, see term-source-doc.test.mjs) and holds only its five
 * figure references; nothing in the plugin points at a 「交给人时」 section or a handing-to-human reference (dreaming's
 * own step names excepted); writing-for-agents says 「先归并」; retro's candidate format has a 「归并」 field, here and in
 * the places that repeat the format; the four pool candidates about writing for a human land on evidence; there is no
 * explain-mechanism replay case.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = join(pluginRoot, '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const bodyOf = (raw) => raw.replace(/^---\n[\s\S]*?\n---\n/, '');

function walk(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === '.git') continue;
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, out);
    else if (/\.(md|mjs|json)$/.test(name) && !/\.test\.mjs$/.test(name)) out.push(p);
  }
  return out;
}

test('nothing in the plugin points at the old 「交给人时」 section or the handing-to-human reference', () => {
  const hits = [];
  for (const file of walk(pluginRoot)) {
    // dreaming's own step names (「交给人时出候选卡」「交给人时出维护卡」) are not that section
    const text = readFileSync(file, 'utf8').replace(/交给人时出(候选|维护)卡/g, '');
    if (/交给人时|handing-to-human/.test(text)) hits.push(relative(pluginRoot, file));
  }
  assert.deepEqual(hits, [], `还指着旧的「交给人时」/ handing-to-human：${hits.join(', ')}`);
});

test('evidence holds only the five figure references (no handing-to-human) and its description no longer routes on how to write a question', () => {
  const dir = join(pluginRoot, 'skills', 'productivity', 'evidence');
  assert.deepEqual(readdirSync(join(dir, 'references')).sort(), ['chart.md', 'gif.md', 'screenshot.md', 'ui-flow.md', 'video.md']);
  const raw = read('skills', 'productivity', 'evidence', 'SKILL.md');
  const description = raw.match(/^description: (.*)$/m)[1];
  assert.doesNotMatch(description, /功课/);
  assert.doesNotMatch(bodyOf(raw), /^## 交给人时/m);
});

test('evidence opens with the reader model and carries the shared writing rules', () => {
  const raw = read('skills', 'productivity', 'evidence', 'SKILL.md');
  const body = bodyOf(raw).trimStart();
  const description = raw.match(/^description: (.*)$/m)[1];
  for (const w of ['证据', '截图', '流程图', '图表', '动图']) assert.match(description, new RegExp(w), `description 缺：${w}`);

  // the body opens with one line saying home's 「证据」 is the overall rule; then the reader model
  const firstBlock = body.split(/\n## /)[0];
  assert.match(firstBlock, /不清楚实现细节/, '正文开头要写读者模型');
  assert.match(firstBlock, /快速/, '读者模型要写读者要的是快速看懂、拿到证据、决定');

  assert.match(body, /最小/, '共用写法缺：最小一种视图');
  // 陌生叫法第一次出现说清，由固定文案「沟通」承接（term-source-doc.test.mjs 守），evidence 不再重复写
  assert.doesNotMatch(body, /叫法用读的人已经认识的/, 'evidence 不再重复陌生叫法那条');
});

test('writing-for-agents says to look for an existing principle before adding one', () => {
  const body = bodyOf(read('skills', 'productivity', 'writing-for-agents', 'SKILL.md'));
  assert.match(body, /先归并/);
  assert.match(body, /特例/);
  assert.match(body, /不加新条/);
});

test('retro\'s candidate format has a 归并 field, and so does everywhere that repeats the format', () => {
  const skill = read('skills', 'productivity', 'retro', 'SKILL.md');
  const block = skill.match(/```\n(### 候选[\s\S]*?)```/);
  assert.ok(block, 'retro/SKILL.md 里找不到候选格式的代码块');
  assert.match(block[1], /^- 归并：.*特例/m);
  assert.match(block[1], /没有写「无」/);
  // order: 新文 comes before 归并, 归并 before 同类
  assert.ok(block[1].indexOf('- 新文') < block[1].indexOf('- 归并') && block[1].indexOf('- 归并') < block[1].indexOf('- 同类'));

  for (const f of ['decision-record.md', 'candidate-pool.md']) {
    const text = read('skills', 'productivity', 'retro', 'references', f);
    assert.match(text, /^- 归并：/m, `${f} 的格式里没有「归并」一栏`);
  }
});

// the pool files live in this repository's own docs/ (a project directory in home once the repository is migrated)
const poolDir = join(repoRoot, 'docs', 'records', 'retro-candidates');
test('the four pool candidates that pointed at handing-to-human now point at evidence; other lines untouched', { skip: !existsSync(poolDir) && 'this repository has no docs/' }, () => {
  for (const f of [
    '2026-10-26-examples-from-real-material.md',
    '2026-10-26-goal-figures-for-human.md',
    '2026-10-31-handing-to-human-name-references.md',
    'retro-candidate-95.md',
  ]) {
    const text = readFileSync(join(poolDir, f), 'utf8');
    const landing = text.split('\n').find((l) => l.startsWith('- 落点：'));
    assert.ok(landing, `${f} 没有落点一行`);
    assert.match(landing, /evidence/, `${f} 的落点还没改到 evidence`);
    assert.doesNotMatch(landing, /handing-to-human|交给人时/, `${f} 的落点还指着旧位置`);
  }
});

test('the explain-mechanism replay case is removed (it could not tell plugin changes from the global CLAUDE.md)', () => {
  assert.equal(existsSync(join(repoRoot, 'idea-loop', 'evals', 'retro', 'cases', 'explain-mechanism')), false);
});
