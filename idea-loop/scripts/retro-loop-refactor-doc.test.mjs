/**
 * Tripwire — refactored retro loop (#781):
 * 1. Conditional retro trigger in issue-session (only on human correction, clear rework, or tool/lookup friction).
 * 2. Binary retro destinations (明确要改 vs 丢弃), no 3-hit candidate pool in retro, dreaming, or dyna.
 * 3. Environment-first scan, second-offense prose escalation redline, and mandatory no-op/stale rule pruning section.
 * 4. Frozen heavy retro-replay expansion across retro, evals/retro, to-spec, and root AGENTS.md.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { dynaCommands } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = join(pluginRoot, '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const body = (md) => md.replace(/^---\n[\s\S]*?\n---\n/, '');

const issueSession = read('skills', 'engineering', 'issue-session', 'SKILL.md');
const wrapUp = read('skills', 'engineering', 'issue-session', 'references', 'wrap-up.md');
const retroSkill = read('skills', 'productivity', 'retro', 'SKILL.md');
const decisionRecord = read('skills', 'productivity', 'retro', 'references', 'decision-record.md');
const dreamingSkill = read('skills', 'productivity', 'dreaming', 'SKILL.md');
const proposalTable = read('skills', 'productivity', 'dreaming', 'references', 'proposal-table.md');
const partialRuns = read('skills', 'productivity', 'dreaming', 'references', 'partial-runs.md');
const evalReadme = read('evals', 'retro', 'README.md');
const agentDocs = read('skills', 'engineering', 'to-spec', 'references', 'agent-docs.md');
const rootAgents = readFileSync(join(repoRoot, 'AGENTS.md'), 'utf8');

test('issue-session wrap-up triggers retro only on human correction, clear rework, or tool/lookup friction; smooth sessions skip it', () => {
  for (const [name, text] of [['issue-session/SKILL.md', issueSession], ['wrap-up.md', wrapUp]]) {
    assert.match(text, /人纠正/, `${name} 缺触发条件：人纠正`);
    assert.match(text, /明显返工/, `${name} 缺触发条件：明显返工`);
    assert.match(text, /工具\/查找卡顿/, `${name} 缺触发条件：工具/查找卡顿`);
    assert.match(text, /顺畅会话[^。\n]*跳过/, `${name} 缺顺畅会话跳过 retro`);
  }
});

test('candidate pool is retired across retro, dreaming, evals, and dyna; retro uses binary destinations only', () => {
  assert.equal(existsSync(join(pluginRoot, 'skills', 'productivity', 'retro', 'references', 'candidate-pool.md')), false);
  assert.equal(existsSync(join(pluginRoot, 'skills', 'productivity', 'dreaming', 'references', 'retro-candidates.md')), false);
  assert.equal(existsSync(join(pluginRoot, 'evals', 'retro', 'cases', 'retro-pool-choice')), false);

  for (const [name, text] of [
    ['retro/SKILL.md', retroSkill],
    ['decision-record.md', decisionRecord],
    ['dreaming/SKILL.md', dreamingSkill],
    ['proposal-table.md', proposalTable],
    ['partial-runs.md', partialRuns],
  ]) {
    assert.doesNotMatch(text, /candidate-pool|retro-candidates|批·进候选池|retro pool|≥\s*3\s*次/, `${name} 仍含旧候选池引用`);
  }
  assert.doesNotMatch(proposalTable, /## retro 候选|\| `retro 候选` \|/);
  assert.doesNotMatch(dreamingSkill, /只跑 retro 候选/);

  assert.match(retroSkill, /明确要改/);
  assert.match(retroSkill, /立即可落的小环境改动/);
  assert.match(retroSkill, /直接开 issue/);
  assert.match(retroSkill, /丢弃（一句话理由）/);
  assert.match(decisionRecord, /明确要改/);
  assert.match(decisionRecord, /丢弃（<一句话理由>）/);

  const commands = dynaCommands();
  assert.equal(commands.has('retro pool count'), false, 'dyna retro pool count should be removed');
  assert.equal(commands.has('retro pool reopened'), false, 'dyna retro pool reopened should be removed');
});

test('retro enforces environment-first scan, second-offense prose escalation redline, and mandatory no-op pruning', () => {
  assert.match(retroSkill, /环境优先扫描/);
  for (const lever of ['漏接的 lint', '单一真相源', '导航指针', '只读观测通道']) {
    assert.ok(retroSkill.includes(lever), `retro/SKILL.md 缺环境杠杆：${lever}`);
  }
  assert.match(retroSkill, /第 2 次被违背/);
  assert.match(retroSkill, /禁止再提「改措辞」候选/);
  assert.match(retroSkill, /升格为机械检查或必经调用点/);
  assert.match(retroSkill, /删掉该无效散文/);
  assert.match(retroSkill, /### 可删 no-op \/ 过期规则/);
  assert.match(retroSkill, /不可省/);
  assert.match(decisionRecord, /散文二犯核对/);
  assert.match(decisionRecord, /## 可删 no-op \/ 过期规则/);
});

test('retro, evals/retro, to-spec, and root AGENTS.md freeze heavy retro-replay expansion and converge to core/guard + ablate', () => {
  assert.match(retroSkill, /冻结重型回放扩张/);
  assert.match(retroSkill, /core.*guard/);
  assert.match(retroSkill, /dyna eval ablate/);

  assert.match(evalReadme, /Freeze Heavy Replay Expansion/);
  assert.match(evalReadme, /`core` \/ `guard`/);
  assert.match(evalReadme, /`dyna eval ablate`|`--ablate`/);

  assert.match(agentDocs, /冻结重型回放扩张/);
  assert.match(agentDocs, /`core` \/ `guard`/);
  assert.match(agentDocs, /`dyna eval ablate`/);

  const evalSec = rootAgents.split(/^### /m).find((s) => s.startsWith('5. Eval 策略')) ?? '';
  assert.match(evalSec, /冻结重型回放扩张/);
  assert.match(evalSec, /`core`\/`guard`/);
  assert.match(evalSec, /`dyna eval ablate`/);
});

test('modified SKILL.md bodies stay within the 4500-character limit', () => {
  for (const [name, text] of [
    ['issue-session/SKILL.md', issueSession],
    ['retro/SKILL.md', retroSkill],
    ['dreaming/SKILL.md', dreamingSkill],
  ]) {
    const len = [...body(text)].length;
    assert.ok(len <= 4500, `${name} body is ${len} chars (> 4500)`);
  }
});
