/**
 * Contract — `/idea-loop:no-prose` is a human-invoked-only stock prose audit and cleanup entry:
 * - human-only on both Claude Code (`disable-model-invocation: true`) and Codex (`agents/openai.yaml`)
 * - one-line human-readable description without model-routing trigger phrases
 * - default scope (repo root AGENTS.md/CLAUDE.md + home project rule files via `dyna home where`,
 *   degrading gracefully when home is not connected) and explicit path scope
 * - four-step closed loop: inventory & mechanical pre-check by single claim (3 classes),
 *   approval table before any edit, tiered execution with red-then-green & guardrail protection,
 *   early stop, and conditional pointer to `references/ablation.md` (on-demand ablation via
 *   `dyna eval ablate` with budget confirmation, or `idea-loop:writing-for-agents`)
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
const ablationRefPath = join(skillDir, 'references', 'ablation.md');
const openaiYamlPath = join(skillDir, 'agents', 'openai.yaml');

const readSkill = () => readFileSync(skillPath, 'utf8');
const readAblationRef = () => readFileSync(ablationRefPath, 'utf8');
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

test('no-prose defines claim-level 3-class inventory, approval gate, red-then-green, guardrails, and early stop', () => {
  const body = bodyOf(readSkill());

  assert.match(body, /字节数/);
  assert.match(body, /单条主张/);
  assert.match(body, /死散文/);
  assert.match(body, /可升格为新机械检查/);
  assert.match(body, /不可简化判断/);
  assert.match(body, /空操作/);
  assert.match(body, /主分支/);
  assert.match(body, /`idea-loop:issues`/);

  assert.match(
    body,
    /先在真实违规上验证失败（红）.*再验证通过（绿）.*最后才彻底删除旧散文/,
    '小检查须约束「先验红 → 再验绿 → 最后才彻底删除旧散文」的顺序',
  );

  assert.match(body, /早停/);
  assert.match(body, /无待消融.*幸存散文/, '早停须覆盖「无待消融幸存散文」条件');
  assert.match(
    body,
    /短文件.*不可编码.*硬护栏/,
    '早停须覆盖「仅审短文件且幸存条文均为不可编码的硬护栏」条件',
  );
  assert.match(body, /跳过第\s*4\s*步/, '满足早停条件时须跳过第 4 步');

  const noEditBeforeApproval = body.match(/未经人拍板不修改任何文件/g) ?? [];
  assert.equal(noEditBeforeApproval.length, 1, '「未经人拍板不修改任何文件」在 SKILL.md 中只保留一处权威位置');
  const noDeleteBeforeCheck = body.match(/真实机械检查生效前绝不先删运维、运行时或安全护栏散文/g) ?? [];
  assert.equal(
    noDeleteBeforeCheck.length,
    1,
    '「真实机械检查生效前绝不先删运维、运行时或安全护栏散文」在 SKILL.md 中只保留一处权威位置',
  );
});

test('no-prose offloads step 4 ablation to references/ablation.md with budget confirmation and no human-only cross-call', () => {
  const body = bodyOf(readSkill());
  assert.ok(existsSync(ablationRefPath), '缺少 skills/productivity/no-prose/references/ablation.md');
  assert.match(body, /\[references\/ablation\.md\]\(references\/ablation\.md\)/, '主文件须保留指向 references/ablation.md 的条件指针');
  assert.doesNotMatch(body, /`dyna eval ablate`/, '按需消融步骤应外置到 references/ablation.md，不内联在主文件');

  const ref = readAblationRef();
  assert.match(ref, /用例数/);
  assert.match(ref, /预计花费/);
  assert.match(ref, /上限/);
  assert.match(ref, /经人同意/);
  assert.match(ref, /`dyna eval ablate`/);
  assert.match(ref, /0 次读取|死文档信号/);
  assert.match(ref, /`idea-loop:writing-for-agents`/);
  assert.doesNotMatch(ref, /idea-loop:evolve/, '不得跨调仅人调用的 idea-loop:evolve');
  assert.doesNotMatch(body, /idea-loop:evolve/, '主文件不得跨调仅人调用的 idea-loop:evolve');
  assert.doesNotMatch(ref, /不造新评测引擎/, '普通业务仓消融步骤用正向动作表述，不写非护栏否定句');
});

test('no-prose reuses existing dyna commands and contains no inline gh/git commands', () => {
  const body = bodyOf(readSkill());
  const combined = existsSync(ablationRefPath) ? `${body}\n${readAblationRef()}` : body;

  assert.match(body, /`dyna home rules-map check`/);
  assert.match(body, /`dyna spec skill-lint`/);
  assert.match(body, /`dyna home commit`/);
  assert.match(combined, /`dyna eval ablate`/);
  assert.doesNotMatch(combined, /`(?:git|gh)\s+[^`]+`/, 'SKILL.md 与参考文件不写行内 git/gh 命令');
});
