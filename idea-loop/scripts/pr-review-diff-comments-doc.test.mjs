/**
 * Doc test — pr-review's Standards axis carries the diff-only code comment audit with its 5-item allowlist and
 * 4 violation categories, wired from codex-standards.md, while keeping pr-review/SKILL.md within 4500 chars.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = join(dirname(fileURLToPath(import.meta.url)), '..', 'skills', 'engineering', 'pr-review');
const skill = readFileSync(join(dir, 'SKILL.md'), 'utf8');
const standards = readFileSync(join(dir, 'references', 'review-standards.md'), 'utf8');
const codexStandards = readFileSync(join(dir, 'references', 'codex-standards.md'), 'utf8');

function section(text, title) {
  const lines = text.split('\n');
  const start = lines.findIndex((l) => l.trim() === `### ${title}`);
  assert.ok(start >= 0, `missing section ### ${title}`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => /^#{2,3} /.test(l));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

test('review-standards.md defines diff-only comment audit with 5 allowlist items and 4 violation categories', () => {
  const sec = section(standards, 'Diff 注释审计');
  assert.match(sec, /仅审本次 PR diff/);
  assert.match(sec, /不扫存量/);
  assert.match(sec, /5 条白名单/);
  assert.match(sec, /法律 \/ 协议头/);
  assert.match(sec, /外部依赖 \/ 平台 \/ 厂商 \/ 协议强加的反直觉行为/);
  assert.match(sec, /格式化指令及纯风格或误报的 lint 抑制/);
  assert.match(sec, /公开 API 契约文档注释/);
  assert.match(sec, /Issue \/ RFC 链接/);
  assert.match(sec, /4 类违规/);
  assert.match(sec, /复述代码的旁白/);
  assert.match(sec, /开发 \/ 评审过程小作文/);
  assert.match(sec, /遮盖真实正确性或安全问题的 lint \/ 类型抑制/);
  assert.match(sec, /`do not remove`/);
});

test('codex-standards.md points the Standards reviewer at Diff 注释审计', () => {
  assert.match(codexStandards, /Diff 注释审计/);
  assert.match(codexStandards, /rule\.file/);
});

test('pr-review SKILL.md stays within 4500 body chars', () => {
  const body = skill.replace(/^---\n[\s\S]*?\n---\n/, '');
  assert.ok([...body].length <= 4500, `pr-review SKILL.md body is ${[...body].length} chars (> 4500)`);
});
