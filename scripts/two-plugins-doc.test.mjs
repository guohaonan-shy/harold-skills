/**
 * Tripwire — wording that idea-loop and design-studio must agree on. The checks sit here because a plugin's own
 * `scripts/` reads only that plugin.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(repoRoot, ...p), 'utf8');

const filesIn = (dir, ext) =>
  readdirSync(join(repoRoot, dir), { recursive: true }).filter((n) => ext.test(n)).map((n) => join(repoRoot, dir, n));

test('两个插件里指 evidence 形态的地方用现在的名字：「UI 流程图」「截图标注」，不再写「UI flow」「UI 页面标注」（#438 工单 02，review 第 2 轮 S1）', () => {
  const files = ['idea-loop/skills', 'design-studio/skills'].flatMap((d) => filesIn(d, /(?<!\.test)\.(md|mjs|json)$/));
  const hits = files.filter((f) => /UI flow|UI 页面标注/.test(readFileSync(f, 'utf8'))).map((f) => relative(repoRoot, f));
  assert.deepEqual(hits, [], `还写着旧形态名：${hits.join(', ')}`);
  const freeze = read('design-studio', 'skills', 'uiux-design', 'references', 'freeze.md');
  assert.match(freeze, /「UI 流程图」/);
  assert.match(freeze, /「截图标注」/);
});

test('no dreaming document names an agent or a skill of design-studio', () => {
  const agents = readdirSync(join(repoRoot, 'design-studio', 'agents')).map((f) => f.replace(/\.md$/, ''));
  assert.equal(agents.length, 4);
  const named = new RegExp(`design-studio|${agents.join('|')}`);
  const hits = filesIn('idea-loop/skills/productivity/dreaming', /\.md$/).flatMap((f) =>
    readFileSync(f, 'utf8').split('\n').flatMap((l, i) => (named.test(l) ? [`${relative(repoRoot, f)}:${i + 1}  ${l.slice(0, 80)}`] : [])));
  assert.deepEqual(hits, []);
});

test('uiux-design names no old issue state or spec status of idea-loop\'s, and asks whether the requirement still waits for a human', () => {
  const old = /(?:待验证|验证中|审核中|待设计|设计中|待实现|实现中|搁置)(?!途)|spec-status|`(?:草稿|正式|完成)`/;
  const hits = filesIn('design-studio/skills/uiux-design', /\.md$/).flatMap((f) => {
    const found = readFileSync(f, 'utf8').match(old);
    return found ? [`${relative(repoRoot, f)}: ${found[0]}`] : [];
  });
  assert.deepEqual(hits, []);
  assert.match(read('design-studio', 'skills', 'uiux-design', 'SKILL.md'), /需求文件里有还等人定的，先摆给人定|需求未定项先摆给人/);
});
