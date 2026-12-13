import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (rel) => readFileSync(join(root, rel), 'utf8');
const skill = (name) => read(`skills/${name}/SKILL.md`);

function markdownFiles(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) return markdownFiles(p);
    return name.endsWith('.md') ? [p] : [];
  });
}

const PRE_RUN_COST_GATES = [
  /报规模[，,、 ]*等[人你]?同意/,
  /先对人说[，, ]*等同意/,
  /对人说规模[、,， ]*等同意/,
  /把人的原话带进 `--approved`/,
  /原话进 `--approved`/,
  /要先问的额度[，, ]*等人同意/,
  /没同意之前不起任何判官/,
  /同样先报规模/,
  /真实运行前要先向人说明规模/,
  /人决定花钱/,
  /花钱的命令.*先报规模/,
];

test('no skill, reference, or README pauses for pre-run cost approval', () => {
  const targets = [...markdownFiles(join(root, 'skills')), join(root, 'README.md')];
  const hits = [];
  for (const file of targets) {
    readFileSync(file, 'utf8').split('\n').forEach((line, i) => {
      const matched = PRE_RUN_COST_GATES.find((re) => re.test(line));
      if (matched) hits.push(`${relative(root, file)}:${i + 1}  ${matched}  ${line.trim()}`);
    });
  }
  assert.deepEqual(hits, [], `found pre-run cost approval gates:\n${hits.join('\n')}`);
});

test('reporting-rules.md is the single source of truth for post-run cost reporting, and skills point at it without restating breakdown', () => {
  const ref = read('references/reporting-rules.md');
  assert.match(ref, /## 跑完报实际花费/);
  assert.match(ref, /跑前不设费用同意卡点/);
  assert.match(ref, /模型调用次数、判官会话数、约多少钱/);

  const skillsWithPointer = [
    'eval-run',
    'eval-baseline',
    'eval-judge',
    'eval-metrics-review',
    'eval-replay',
    'eval-setup',
  ];
  for (const name of skillsWithPointer) {
    const text = skill(name);
    assert.match(text, /实际花费/, `${name} must require reporting 实际花费`);
    assert.match(text, /reporting-rules\.md.*跑完报实际花费/, `${name} must point at reporting-rules.md「跑完报实际花费」`);
    assert.doesNotMatch(text, /模型调用次数/, `${name} must not restate 模型调用次数; point at reporting-rules.md instead`);
    assert.doesNotMatch(text, /判官会话数/, `${name} must not restate 判官会话数; point at reporting-rules.md instead`);
    assert.doesNotMatch(text, /约多少钱/, `${name} must not restate 约多少钱; point at reporting-rules.md instead`);
  }
  assert.doesNotMatch(
    skill('eval-run'),
    /## 不绕过的规矩[\s\S]*实际花费/,
    'eval-run must not duplicate the post-run cost rule in 不绕过的规矩',
  );
  assert.match(skill('eval-samples'), /实际花费/, 'eval-samples must note post-run 实际花费 for baseline reruns');
  assert.match(
    read('skills/eval-run/references/diagnose-and-report.md'),
    /实际花费/,
    'diagnose-and-report.md must include 实际花费 when rerunning baseline samples',
  );
});

test('non-cost human approvals remain intact across ai-eval', () => {
  const evalRun = skill('eval-run');
  assert.match(evalRun, /样本、期望、scorer 的改动先摆给人，同意才改/);
  assert.match(evalRun, /人答复前不改样本、期望、scorer/);
  assert.match(evalRun, /偶然波动只由人的原话放行/);

  const diagnose = read('skills/eval-run/references/diagnose-and-report.md');
  assert.match(diagnose, /偶然波动.*人的原话放行.*--released/);

  const evalBaseline = skill('eval-baseline');
  assert.match(evalBaseline, /触发逐条交人/);
  assert.match(evalBaseline, /预判只作参考，改期望、改断言都等人勾完/);

  const evalMetrics = skill('eval-metrics-review');
  assert.match(evalMetrics, /人批了才改 scorer/);
  assert.match(evalMetrics, /人批准之前，scorer 和断言代码保持原样/);

  const evalSamples = skill('eval-samples');
  assert.match(evalSamples, /样本和期望只在人同意之后才进/);
  assert.match(evalSamples, /### 4\. 先问人/);
  assert.match(evalSamples, /人确认后加 `--write`/);
  assert.match(evalSamples, /人同意才收/);
});

test('README removes pre-run cost approval wording', () => {
  const readme = read('README.md');
  assert.doesNotMatch(readme, /先报规模等你同意/);
  assert.match(readme, /实际花费/);
});
