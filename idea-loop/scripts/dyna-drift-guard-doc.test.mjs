import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const issueSession = readFileSync(join(pluginRoot, 'skills', 'engineering', 'issue-session', 'SKILL.md'), 'utf8');

test('issue-session 边界含 dyna 拒绝防绕路正向护栏与重开会话提示', () => {
  const start = issueSession.indexOf('## 边界');
  assert.ok(start >= 0, 'issue-session 缺少「## 边界」节');
  const boundaries = issueSession.slice(start);
  assert.match(boundaries, /`dyna issues` 拒绝[^\n]*(?:冲突|不一致)/, '边界需写明 dyna issues 拒绝与当前会话流程冲突的情形');
  assert.match(boundaries, /以 `dyna` 报错为准执行/, '边界需以正向动作要求以 dyna 报错为准执行');
  assert.match(boundaries, /不(?:自行)?编造绕路选项/, '边界需禁止编造绕路选项');
  assert.match(boundaries, /停下[^\n]*重开会话/, '边界需写明无法继续时停下提示人重开会话');
});
