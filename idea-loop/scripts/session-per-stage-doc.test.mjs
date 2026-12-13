/**
 * Tripwire — session-per-stage (#575):
 * 1. `issue-session` SKILL no longer chains `set todo` into `set in-progress` when triage is 「不用」,
 *    and handles `show` returning `mismatch` by stopping and asking the human before `--repair`.
 * 2. The meaning of 「不用」 lives in one place (`issues` SKILL); no other skill, agent, or README
 *    repeats 「grill 与设计在 todo」.
 * 3. `issue-dispatch` uses `dyna issues` uniformly on GitHub and Linear (only skipping `labels` on Linear),
 *    and `issues/references/linear.md` no longer forbids expressing stage with labels or lists the old
 *    MCP dispatch candidate procedure.
 * 4. The old wording 「跳过 triage」 / 「triage：跳过」 is replaced by 「不用」 across skills, agents and templates.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

function walkMd(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) {
      if (['node_modules', 'evals', 'scripts'].includes(name)) continue;
      walkMd(p, out);
    } else if (name.endsWith('.md')) {
      out.push(p);
    }
  }
  return out;
}

test('杠杆 1：issue-session 不再含「set todo 再 set in-progress」，且开场包含 mismatch 停下问人与 --repair', () => {
  const session = read('skills', 'engineering', 'issue-session', 'SKILL.md');
  assert.doesNotMatch(session, /`set todo` 再 `set in-progress`/, 'issue-session 仍把评估和实现连在同一个会话里');
  assert.match(session, /mismatch/, 'issue-session 开场缺 mismatch 分支');
  assert.match(session, /--repair/, 'issue-session 开场 mismatch 分支缺 --repair');
});

test('杠杆 3：除 issues SKILL 外，idea-loop 的 skill、agent、README 都不再含「grill 与设计在 todo」', () => {
  const issuesSkillPath = join(pluginRoot, 'skills', 'engineering', 'issues', 'SKILL.md');
  const targets = [
    ...walkMd(join(pluginRoot, 'skills')),
    ...walkMd(join(pluginRoot, 'agents')),
    join(pluginRoot, 'README.md'),
  ].filter((p) => p !== issuesSkillPath);

  const hits = targets
    .filter((p) => /grill 与设计在 todo/.test(readFileSync(p, 'utf8')))
    .map((p) => relative(pluginRoot, p));
  assert.deepEqual(hits, [], `以下文件仍在复述「grill 与设计在 todo」：${hits.join(', ')}`);
});

test('杠杆 4：issue-dispatch 不再含 Linear MCP 分支，统一用 dyna issues candidates 且不带 GitHub 限定；linear.md 删掉旧规则', () => {
  const dispatch = read('skills', 'engineering', 'issue-dispatch', 'SKILL.md');
  assert.doesNotMatch(dispatch, /`idea-loop:issues` 的 Linear 做法/, 'issue-dispatch 仍留着 Linear MCP 做法');
  assert.match(dispatch, /dyna issues candidates <docs> --state=/, 'issue-dispatch 缺 dyna issues candidates <docs> --state=');
  assert.doesNotMatch(dispatch, /GitHub：`dyna issues candidates <docs> --state=/, 'issue-dispatch 仍把 dyna issues candidates 限定在 GitHub');

  const linear = read('skills', 'engineering', 'issues', 'references', 'linear.md');
  assert.doesNotMatch(linear, /不用 label 表达状态/, 'linear.md 仍写着「不用 label 表达状态」');
  assert.doesNotMatch(linear, /派发候选/, 'linear.md 仍留着「派发候选」');
});

test('杠杆 6：idea-loop 的 skill、agent、模板里不再出现「跳过 triage」「triage：跳过」', () => {
  const targets = [
    ...walkMd(join(pluginRoot, 'skills')),
    ...walkMd(join(pluginRoot, 'agents')),
  ];
  const hits = targets
    .filter((p) => /跳过 triage|triage：跳过/.test(readFileSync(p, 'utf8')))
    .map((p) => relative(pluginRoot, p));
  assert.deepEqual(hits, [], `以下文件仍含「跳过 triage」或「triage：跳过」：${hits.join(', ')}`);
});
