/**
 * Tripwire — dreaming governance upgrade (#621):
 * 1. Project memory governance (`projects/<name>/memory/MEMORY.md` <= 80 lines / 12 KB, graduation/deletion, root dedup).
 * 2. Per-project `dyna spec skill-lint` read-only audit (never edits business repo code/AGENTS.md; opens deduplicated backlog issue).
 * 3. Read-only home `AGENTS.md` skill-lint + `~/.agents/skills/` and untracked `.agents/skills/` noise reminder (never auto-deletes).
 * 4. `docs-reconcile` mechanized-rule condensation and zero-cost static `#618` `retro-replay --ablate` nomination (never runs paid replays).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const body = (md) => md.split(/^---\s*$/m).slice(2).join('---');
const dreamingDir = ['skills', 'productivity', 'dreaming'];

const skill = body(read(...dreamingDir, 'SKILL.md'));
const memory = read(...dreamingDir, 'references', 'memory-tidy.md');
const perProject = read(...dreamingDir, 'references', 'per-project.md');
const docsReconcile = read(...dreamingDir, 'references', 'docs-reconcile.md');
const proposalTable = read(...dreamingDir, 'references', 'proposal-table.md');
const readme = read('README.md');

test('memory-tidy governs project memory indexes (<= 80 lines / 12 KB, graduated/, retired cleanup) and root memory dedup', () => {
  assert.doesNotMatch(memory, /不设行数、字节上限/);
  assert.match(memory, /≤ 80 行 \/ 12 KB/);
  assert.match(memory, /projects\/<名字>\/memory\/MEMORY\.md/);
  assert.match(memory, /\(已退役\)/);
  assert.match(memory, /projects\/<名字>\/memory\/graduated\//);
  assert.match(memory, /已沉淀进 `~\/home\/AGENTS\.md`/);
  assert.match(memory, /已装插件/);
});

test('blanket AGENTS.md exemption is replaced with read-only per-project skill-lint that opens deduplicated issues without editing business repos', () => {
  for (const [name, text] of [['SKILL.md', skill], ['docs-reconcile.md', docsReconcile]]) {
    assert.doesNotMatch(text, /`CLAUDE\.md` 与 `AGENTS\.md` 不在范围内/, `${name} still carries blanket exemption`);
    assert.match(text, /绝不直接改业务仓库|绝不直接修改业务仓库/, `${name} must forbid direct edits to business repos`);
    assert.match(text, /dyna spec skill-lint/, `${name} must reference dyna spec skill-lint`);
  }
  assert.match(perProject, /dyna spec skill-lint/);
  assert.match(perProject, /6 KB 告警 \/ 8 KB 上限/);
  assert.match(perProject, /4500 字/);
  assert.match(perProject, /查重/);
  assert.match(perProject, /backlog issue/);
  assert.match(perProject, /绝不直接修改业务代码仓库的 `AGENTS\.md`/);
});

test('read-only home hygiene & skill-noise audit checks home AGENTS.md and reminds without auto-deleting skills', () => {
  assert.match(skill, /只读[^\n]*home 体检与 skill 噪音巡检[^\n]*不自动删文件/);
  assert.match(perProject, /## home 体检与噪音巡检（只读）/);
  assert.match(perProject, /~\/home\/AGENTS\.md/);
  assert.match(perProject, /~\/home\/projects\/\*\/AGENTS\.md/);
  assert.match(perProject, /~\/\.agents\/skills\//);
  assert.match(perProject, /<cloneDir>\/\.agents\/skills\//);
  assert.match(perProject, /待清理噪音提示/);
  assert.match(perProject, /绝不自动删除/);
});

test('docs-reconcile supports mechanized-rule condensation and zero-cost static #618 ablation nominations without running paid replays', () => {
  assert.match(docsReconcile, /已机械化规则可收拢/);
  assert.match(docsReconcile, /CI \/ lint \/ AST/);
  assert.match(docsReconcile, /收拢为一行检查命令或测试文件引用/);
  assert.match(docsReconcile, /> 50 KB/);
  assert.match(docsReconcile, /> 15 KB/);
  assert.match(docsReconcile, /提名消融/);
  assert.match(docsReconcile, /retro-replay\.mjs --ablate/);
  assert.match(docsReconcile, /绝不在每周 dreaming 里直接跑付费的 `retro-replay` 消融回放/);
  assert.match(docsReconcile, /dreaming 不清代码注释，存量注释怎么清见 \[review-standards\.md\]\(\.\.\/\.\.\/\.\.\/engineering\/pr-review\/references\/review-standards\.md\)「Diff 注释审计」/);
});

test('proposal-table includes 提名消融 in 文档 closed set and documents execution for skill-lint 报警 and 提名消融', () => {
  const docRow = proposalTable.split('\n').find((l) => l.startsWith('| `文档` |')) ?? '';
  assert.match(docRow, /提名消融/);
  assert.match(proposalTable, /\| `文档` 的「提名消融」 \|[^\n]*retro-replay\.mjs --ablate[^\n]*绝不在每周 dreaming 里直接跑付费消融回放/);
  assert.match(proposalTable, /\| `文档` 的「报警」 \|[^\n]*dyna spec skill-lint[^\n]*绝不直接改业务仓库代码或 `AGENTS\.md`/);
  assert.match(proposalTable, /待清理噪音提示/);
  assert.match(proposalTable, /减法消融候选/);
});

test('README documents the dreaming governance upgrades', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:dreaming`')) ?? '';
  assert.match(row, /≤ 80 lines \/ 12 KB/);
  assert.match(row, /dyna spec skill-lint/);
  assert.match(row, /~\/\.agents\/skills\//);
  assert.match(row, /提名消融/);
  assert.match(row, /retro-replay\.mjs --ablate/);
});
