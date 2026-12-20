import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

test('杠杆 1：linear-setup.md 不再强推单选 label 组，改为默认推荐「<锚定原生状态> + 本地」', () => {
  const doc = read('skills', 'engineering', 'setup', 'references', 'linear-setup.md');
  assert.doesNotMatch(doc, /不要直接写[「『]不用[」』]/, 'linear-setup.md 仍含旧否定文案「不要直接写『不用』」');
  assert.doesNotMatch(doc, /只有团队连可用单选 label 组都没有且人不建时/, 'linear-setup.md 仍强推单选 label 组');
  assert.match(doc, /\+\s*本地/, 'linear-setup.md 缺少「+ 本地」正向引导');
  assert.match(doc, /Backlog\s*\+\s*本地/, 'linear-setup.md 缺少具体示例（如 Backlog + 本地）');
  assert.match(doc, /home/, 'linear-setup.md 缺少本地存在 home 里的说明');
});

test('杠杆 2：issue-tracker-linear.md 说明与表格默认推荐「<锚定原生状态> + 本地」', () => {
  const doc = read('skills', 'engineering', 'setup', 'references', 'issue-tracker-linear.md');
  assert.doesNotMatch(doc, /不要直接写[「『]不用[」』]/, 'issue-tracker-linear.md 不应含旧否定文案');
  assert.doesNotMatch(doc, /连可用 label 组都没有且不建时写/, 'issue-tracker-linear.md 仍强推单选 label 组');
  assert.match(doc, /<状态名>\s*\+\s*本地/, 'issue-tracker-linear.md 说明句缺少「<状态名> + 本地」');

  const triageLine = doc.split('\n').find((line) => line.startsWith('| triage |'));
  const inDesignLine = doc.split('\n').find((line) => line.startsWith('| in-design |'));
  assert.ok(triageLine, 'issue-tracker-linear.md 缺少 triage 行');
  assert.ok(inDesignLine, 'issue-tracker-linear.md 缺少 in-design 行');
  assert.match(triageLine, /\+\s*本地/, 'triage 行占位说明缺少「+ 本地」默认推荐');
  assert.match(inDesignLine, /\+\s*本地/, 'in-design 行占位说明缺少「+ 本地」默认推荐');
});

test('杠杆 3：issues/references/linear.md 在字段表定义「状态 + 本地」，注意事项简短引用不重复', () => {
  const doc = read('skills', 'engineering', 'issues', 'references', 'linear.md');
  const statusRow = doc.split('\n').find((line) => line.startsWith('| 状态 |'));
  assert.ok(statusRow, 'linear.md 字段表缺少「状态」行');
  assert.match(statusRow, /状态\s*\+\s*本地/, 'linear.md 字段表状态行缺少「状态 + 本地」');
  assert.match(statusRow, /<docs>\/raw\/issues\/<号>\.json/, 'linear.md 字段表状态行缺少本地存储路径说明');
  assert.match(statusRow, /同事不可见/, 'linear.md 字段表状态行缺少可见性说明');

  const notesIdx = doc.indexOf('## 要知道的几件事');
  assert.notEqual(notesIdx, -1, 'linear.md 缺少「## 要知道的几件事」');
  const notesSection = doc.slice(notesIdx);
  assert.match(notesSection, /状态\s*\+\s*本地/, 'linear.md「要知道的几件事」缺少「状态 + 本地」');
  assert.match(notesSection, /「字段」表/, 'linear.md「要知道的几件事」应简短引用「字段」表');
  assert.doesNotMatch(notesSection, /<docs>\/raw\/issues\/<号>\.json/, 'linear.md「要知道的几件事」不应重复本地存储路径说明');
  assert.doesNotMatch(notesSection, /同事不可见/, 'linear.md「要知道的几件事」不应重复可见性说明');
});
