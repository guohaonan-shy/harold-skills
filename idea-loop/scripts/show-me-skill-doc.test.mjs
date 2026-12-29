/**
 * Contract — `/idea-loop:show-me` is a human-invoked-only clarification and visualization entry:
 * - human-only on both Claude Code (`disable-model-invocation: true`) and Codex (`agents/openai.yaml`)
 * - one-line human-readable description without model-routing trigger phrases
 * - three steps: locate without asking first (ask only in an empty session with no args), read-only fact check,
 *   and delegate visualization to `idea-loop:evidence` while aligning to `GLOSSARY.md` when present
 * - single source of truth: never copies `evidence`'s view menu or `excalidrawer` entry table
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skillDir = join(pluginRoot, 'skills', 'productivity', 'show-me');
const skillPath = join(skillDir, 'SKILL.md');
const openaiYamlPath = join(skillDir, 'agents', 'openai.yaml');

const readSkill = () => readFileSync(skillPath, 'utf8');
const frontmatterOf = (raw) => raw.match(/^---\n([\s\S]*?)\n---\n/)?.[1] ?? '';
const bodyOf = (raw) => raw.replace(/^---\n[\s\S]*?\n---\n/, '');

test('show-me is human-invoked only on both Claude Code and Codex with a one-line human description', () => {
  assert.ok(existsSync(skillPath), '缺少 skills/productivity/show-me/SKILL.md');
  assert.ok(existsSync(openaiYamlPath), '缺少 skills/productivity/show-me/agents/openai.yaml');

  const raw = readSkill();
  const fm = frontmatterOf(raw);
  assert.match(fm, /^name:\s*show-me$/m);
  assert.match(fm, /^disable-model-invocation:\s*true$/m);

  const desc = fm.match(/^description:\s*(.+)$/m)?.[1]?.trim() ?? '';
  assert.ok(desc.length > 0 && desc.length <= 80, `description 应为一行简短摘要，实际：${desc}`);
  assert.doesNotMatch(desc, /时用|触发/, '仅人调用 skill 的 description 不写面向模型的触发词');
  assert.doesNotMatch(desc, /全程只读/, 'description 不应再把含仓外临时媒体的行为写成「全程只读」');
  assert.match(desc, /不改代码仓库/, 'description 应明确写「不改代码仓库」');

  const yaml = readFileSync(openaiYamlPath, 'utf8');
  assert.match(yaml, /^policy:\s*\n\s+allow_implicit_invocation:\s*false\s*$/m);
});

test('show-me covers locating without asking first, read-only verification, glossary alignment, and calling evidence', () => {
  const body = bodyOf(readSkill());

  assert.match(body, /不先反问/);
  assert.match(body, /空白会话/);
  assert.match(body, /只读/);
  assert.match(body, /代码仓库[^\n]*不修改|不修改代码仓库/);
  assert.match(body, /例外/);
  assert.match(body, /代码仓外/);
  assert.equal((body.match(/代码仓外/g) ?? []).length, 1, '媒体视图仓外临时写入例外只在一处权威定义');
  assert.match(body, /发文件给人/);
  assert.match(body, /`idea-loop:evidence`/);
  assert.match(body, /「视图菜单」/);
  assert.match(body, /GLOSSARY\.md/);
  assert.match(body, /跳过|不报错/);
});

test('show-me does not duplicate evidence view menu or excalidrawer entry tables', () => {
  const body = bodyOf(readSkill());

  assert.doesNotMatch(body, /excalidrawer:/, 'show-me 不重复抄写 excalidrawer 入口表');
  assert.doesNotMatch(body, /references\/[\w.-]+\.md/, 'show-me 不直接指向 evidence 的内部参考文件');
  assert.doesNotMatch(body, /\|\s*要讲清的是什么\s*\|/, 'show-me 不重复抄写 evidence 的视图菜单表');
});
