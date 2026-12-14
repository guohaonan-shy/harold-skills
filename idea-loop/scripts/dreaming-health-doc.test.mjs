/**
 * Tripwire — the weekly device-level health check of dreaming (spec skill-eval-health-loop, #613).
 *
 * SKILL.md carries one step that points at references/health-check.md, after the per-project reconcile and before
 * the wrap-up, and computes nothing itself: thresholds, table columns and the judgement live in `dyna trace health`.
 * The reference names the command, where the table goes, the check, what each of the four dispositions does, the
 * snapshot commit and when to push. The closed set itself is the command's own (dyna/internal/dreaming/table.go,
 * Go tests).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const dir = join(pluginRoot, 'skills', 'productivity', 'dreaming');
const read = (...p) => readFileSync(join(...p), 'utf8');
const skill = read(dir, 'SKILL.md').split(/^---\s*$/m).slice(2).join('---');
const healthPath = join(dir, 'references', 'health-check.md');
const health = existsSync(healthPath) ? read(healthPath) : '';
const proposal = read(dir, 'references', 'proposal-table.md');
const partial = read(dir, 'references', 'partial-runs.md');
const readme = read(pluginRoot, 'README.md');

test('SKILL.md: a step after the per-project reconcile and before the wrap-up points at references/health-check.md', () => {
  const pointer = '[references/health-check.md](references/health-check.md)';
  const at = skill.indexOf(pointer);
  assert.ok(at > 0, 'SKILL.md does not point at references/health-check.md');
  assert.ok(at > skill.indexOf('## 逐个对账项目'), 'the health step comes after the per-project reconcile begins');
  assert.ok(at < skill.indexOf('## 流程'), 'the health step sits in the device-level steps, before the flow and its wrap-up');
  assert.match(skill.split('\n').find((l) => l.includes(pointer)), /dyna trace health/);
});

test('SKILL.md computes no health metric: no threshold, column or judgement inlined', () => {
  for (const re of [/中位数/, /报错率/, /红线/, /n ≥/, /\d+ ?%/, /\$\d/, /proposal_rows/, /should_push/, /零读取/, /主力模型/]) {
    assert.doesNotMatch(skill, re, `SKILL.md inlines ${re}`);
  }
});

test('health-check.md: command, table file, the check, the four dispositions, snapshot commit, push condition', () => {
  assert.ok(health, 'references/health-check.md is missing');
  assert.match(health, /dyna trace health --snapshot [^\n]*health-weekly\.jsonl --write --json/);
  assert.match(health, /\.tmp\/dreaming\/<YYYY-MM-DD>\/health-proposal\.md/);
  assert.match(health, /proposal_rows/);
  assert.match(health, /dyna dreaming table submit/);
  for (const d of ['开 issue：健康度', '提名消融', '提醒换代', '仅记录']) {
    assert.match(health, new RegExp(`\\| \`${d}\` \\|`), `no execution row for ${d}`);
  }
  assert.match(health, /减法消融候选/);
  assert.match(health, /换代对照提醒/);
  assert.match(health, /dyna home commit/);
  assert.match(health, /should_push/);
});

test('health-check.md: never deletes a file, never runs a paid ablation, a model-upgrade reminder opens no issue', () => {
  const row = (d) => health.split('\n').find((l) => l.startsWith(`| \`${d}\` |`)) ?? '';
  assert.match(row('提名消融'), /不删文件/);
  assert.match(row('提名消融'), /不跑/);
  assert.match(row('提名消融'), /汇总[^\n]*一条/);
  assert.match(row('提醒换代'), /不开 issue/);
  assert.match(row('开 issue：健康度'), /查重/);
});

test('proposal-table.md: the sample carries a 健康度 section and the wrap-up says when should_push adds a summary', () => {
  const sample = proposal.match(/```markdown\n(# 提议表[\s\S]*?)\n```/)[1];
  assert.match(sample, /\n## 健康度\n/);
  const end = proposal.split('\n## 收尾')[1] ?? '';
  assert.match(end, /should_push/);
});

test('partial-runs.md: 只跑健康度 runs only the health check and outputs only the 健康度 section', () => {
  const line = partial.split('\n').find((l) => l.startsWith('| 只跑健康度')) ?? '';
  assert.match(line, /health-check\.md/);
  assert.match(line, /只出 `健康度` 一节/);
});

test('the plugin README names dyna trace health and the health check of dreaming', () => {
  assert.match(readme, /dyna trace health/);
  assert.match(readme, /只跑健康度/);
});

test('health-check.md: 开 issue：健康度 rows open one issue per kind, under a fixed title, and comment on an open one', () => {
  const row = health.split('\n').find((l) => l.startsWith('| `开 issue：健康度` |')) ?? '';
  assert.match(row, /每类一条/);
  assert.doesNotMatch(row, /同一对象/, 'deduping per 对象 opens an issue for every flagged command, project and metric');
  for (const prefix of ['dyna 子命令', '手写', '项目']) {
    const kind = health.split('\n').find((l) => l.startsWith(`| \`${prefix}\` |`)) ?? '';
    assert.match(kind, /\| `健康度：[^`]+` \|/, `no fixed issue title for rows whose 对象 begins ${prefix}`);
  }
  assert.match(health, /dyna issues note/, 'an open issue of the same kind gets a comment, not a second issue');
});

test('health-check.md: the zero-read summary issue has a fixed title, not the row 对象 that carries a count', () => {
  const row = health.split('\n').find((l) => l.startsWith('| `提名消融` |')) ?? '';
  assert.match(row, /`健康度：[^`]+`/);
});
