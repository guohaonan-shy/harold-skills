/**
 * Contract — `/idea-loop:no-prose` is a human-invoked-only stock prose audit and cleanup entry:
 * - human-only on both Claude Code (`disable-model-invocation: true`) and Codex (`agents/openai.yaml`)
 * - one-line human-readable description without model-routing trigger phrases
 * - default scope (repo root AGENTS.md/CLAUDE.md + home project rule files via `dyna home where`,
 *   degrading gracefully when home is not connected) and explicit path scope
 * - four-step closed loop: inventory & mechanical pre-check by single claim (3 classes),
 *   approval table before any edit, tiered execution with red-then-green & guardrail protection,
 *   on-demand ablation (`dyna eval ablate` or `writing-for-agents` no-op audit) with early stop
 * - reuses existing `dyna` commands and writes no inline `gh` / `git` commands
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skillDir = join(pluginRoot, 'skills', 'productivity', 'no-prose');
const skillPath = join(skillDir, 'SKILL.md');
const openaiYamlPath = join(skillDir, 'agents', 'openai.yaml');

const readSkill = () => readFileSync(skillPath, 'utf8');
const frontmatterOf = (raw) => raw.match(/^---\n([\s\S]*?)\n---\n/)?.[1] ?? '';
const bodyOf = (raw) => raw.replace(/^---\n[\s\S]*?\n---\n/, '');

test('no-prose is human-invoked only on both Claude Code and Codex with a one-line human description', () => {
  assert.ok(existsSync(skillPath), '缺少 skills/productivity/no-prose/SKILL.md');
  assert.ok(existsSync(openaiYamlPath), '缺少 skills/productivity/no-prose/agents/openai.yaml');

  const raw = readSkill();
  const fm = frontmatterOf(raw);
  assert.match(fm, /^name:\s*no-prose$/m);
  assert.match(fm, /^disable-model-invocation:\s*true$/m);

  const desc = fm.match(/^description:\s*(.+)$/m)?.[1]?.trim() ?? '';
  assert.ok(desc.length > 0 && desc.length <= 80, `description 应为一行简短摘要，实际：${desc}`);
  assert.doesNotMatch(desc, /时用|触发/, '仅人调用 skill 的 description 不写面向模型的触发词');

  const yaml = readFileSync(openaiYamlPath, 'utf8');
  assert.match(yaml, /^policy:\s*\n\s+allow_implicit_invocation:\s*false\s*$/m);
});

test('no-prose covers default scope with graceful home fallback and explicit path scope', () => {
  const body = bodyOf(readSkill());

  assert.match(body, /AGENTS\.md/);
  assert.match(body, /CLAUDE\.md/);
  assert.match(body, /`dyna home where`/);
  assert.match(body, /RULES_MAP\.md/);
  assert.match(body, /REVIEW\.md/);
  assert.match(body, /CODING_STANDARDS\.md/);
  assert.match(body, /未接入 home|降级/);
  assert.match(body, /指定范围|传入.*路径|带路径/);
});

test('no-prose defines claim-level 3-class inventory, approval gate, red-then-green, guardrails, ablation, and early stop', () => {
  const body = bodyOf(readSkill());

  assert.match(body, /字节数/);
  assert.match(body, /单条主张/);
  assert.match(body, /死散文/);
  assert.match(body, /可升格为新机械检查/);
  assert.match(body, /不可简化判断/);
  assert.match(body, /空操作/);
  assert.match(body, /未经.*拍板不修改|拍板前不修改/);
  assert.match(body, /主分支/);
  assert.match(body, /先.*红.*绿|先在真实违规上验证失败（红），再验证通过（绿）/);
  assert.match(body, /绝不先删/);
  assert.match(body, /早停/);
  assert.match(body, /0 次读取|死文档信号/);
  assert.match(body, /`idea-loop:issues`/);
  assert.match(body, /`idea-loop:writing-for-agents`/);
});

test('no-prose reuses existing dyna commands and contains no inline gh/git commands', () => {
  const body = bodyOf(readSkill());

  assert.match(body, /`dyna home rules-map check`/);
  assert.match(body, /`dyna spec skill-lint`/);
  assert.match(body, /`dyna home commit`/);
  assert.match(body, /`dyna eval ablate`/);
  assert.doesNotMatch(body, /`(?:git|gh)\s+[^`]+`/, 'SKILL.md 不写行内 git/gh 命令');
});
