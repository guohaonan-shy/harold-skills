/**
 * Subtraction ablation mode for `idea-loop/evals/retro/retro-replay.mjs`.
 *
 * Covers pure decision/auditing helpers (CLI flag parsing, target normalization, markdown section removal,
 * transcript file-read auditing, blind judging, score distribution & pre-registered keep/prune threshold verdicts,
 * structured report formatting) plus fast, deterministic offline end-to-end tests using fake `claude` / `codex`.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { dynaBinary } from './dyna-test-bin.mjs';
import { parseArgs, prepareAblatedPlugin } from '../evals/retro/retro-replay.mjs';
import {
  DEFAULT_ABLATION_RUNS,
  DEFAULT_ABLATION_THRESHOLD,
  ablationVerdictsBySide,
  aggregateReadAudits,
  auditTranscriptReads,
  buildAblationJudgePrompt,
  decideAblationVerdict,
  estimateAblationCostUsd,
  formatAblationReport,
  median,
  normalizeAblationTarget,
  parseAblationVerdict,
  removeMarkdownSection,
  summarizeScores,
} from '../evals/retro/replay.mjs';

const RUNNER = join(dirname(fileURLToPath(import.meta.url)), '..', 'evals', 'retro', 'retro-replay.mjs');

const tool = (name, input, parent = null) => ({
  type: 'assistant',
  parent_tool_use_id: parent,
  message: { content: [{ type: 'tool_use', id: 'x', name, input }] },
});

// ---------------------------------------------------------------------------------------------
// 1. CLI flags & target normalization
// ---------------------------------------------------------------------------------------------

test('parseArgs parses subtraction ablation flags cleanly and keeps defaults when omitted', () => {
  const o = parseArgs([
    '--ablate', 'skills/engineering/setup/references/sample/steps.md',
    '--ablate-section', '反模式',
    '--case', 'demo-case',
    '--runs', '5',
    '--threshold', '0.75',
  ]);
  assert.equal(o.ablate, 'skills/engineering/setup/references/sample/steps.md');
  assert.equal(o.ablateSection, '反模式');
  assert.equal(o.case, 'demo-case');
  assert.equal(o.runs, 5);
  assert.equal(o.threshold, 0.75);
  assert.equal(o.timeoutMinExplicit, false);

  const d = parseArgs(['--ablate', 'skills/engineering/setup/references/sample/', '--cases', 'a, b', '--timeout-min', '12']);
  assert.equal(d.ablate, 'skills/engineering/setup/references/sample/');
  assert.equal(d.ablateSection, null);
  assert.equal(d.runs, null);
  assert.equal(d.threshold, null);
  assert.deepEqual(d.cases, ['a', 'b']);
  assert.equal(d.timeoutMin, 12);
  assert.equal(d.timeoutMinExplicit, true);

  assert.throws(() => parseArgs(['--ablate']), /needs a value/);
  assert.throws(() => parseArgs(['--ablate-section']), /needs a value/);
  assert.throws(() => parseArgs(['--runs']), /needs a value/);
  assert.throws(() => parseArgs(['--threshold']), /needs a value/);
  assert.throws(() => parseArgs(['--bogus']), /unknown argument/);
});

test('normalizeAblationTarget normalizes plugin-relative and repo-prefixed paths and rejects escapes or protected dirs', () => {
  assert.equal(
    normalizeAblationTarget('skills/engineering/setup/references/sample/', 'idea-loop'),
    'skills/engineering/setup/references/sample',
  );
  assert.equal(
    normalizeAblationTarget('./idea-loop/skills/engineering/setup/references/sample/steps.md', 'idea-loop'),
    'skills/engineering/setup/references/sample/steps.md',
  );
  assert.equal(
    normalizeAblationTarget('skills\\engineering\\setup\\references\\sample\\check.md', 'idea-loop'),
    'skills/engineering/setup/references/sample/check.md',
  );
  assert.throws(() => normalizeAblationTarget('', 'idea-loop'), /需要指定/);
  assert.throws(() => normalizeAblationTarget('/etc/passwd', 'idea-loop'), /绝对路径/);
  assert.throws(() => normalizeAblationTarget('../secrets.md', 'idea-loop'), /\.\./);
  assert.throws(() => normalizeAblationTarget('idea-loop', 'idea-loop'), /整个插件目录/);
  assert.throws(() => normalizeAblationTarget('.claude-plugin/plugin.json', 'idea-loop'), /\.claude-plugin/);
  assert.throws(() => normalizeAblationTarget('evals/retro/cases/x', 'idea-loop'), /evals\//);
});

// ---------------------------------------------------------------------------------------------
// 2. Markdown rule-section removal
// ---------------------------------------------------------------------------------------------

test('removeMarkdownSection strips the matching section and nested subheadings while ignoring fenced code blocks', () => {
  const md = [
    '# 指南',
    '',
    '## 原则',
    '',
    '保留这段。',
    '',
    '```md',
    '## 要消融的规则',
    '代码块里的伪标题不该被匹配',
    '```',
    '',
    '## 要消融的规则',
    '',
    '正文第一行。',
    '',
    '### 子条款',
    '',
    '子条款随父章节一起删掉。',
    '',
    '## 后续章节',
    '',
    '这段必须保留。',
    '',
  ].join('\n');

  const res = removeMarkdownSection(md, '## 要消融的规则');
  assert.equal(res.removed, true);
  assert.equal(res.matchedHeading, '## 要消融的规则');
  assert.equal(res.level, 2);
  assert.ok(res.removedChars > 0);
  assert.match(res.content, /保留这段。/);
  assert.match(res.content, /代码块里的伪标题不该被匹配/);
  assert.doesNotMatch(res.content, /正文第一行/);
  assert.doesNotMatch(res.content, /子条款随父章节一起删掉/);
  assert.match(res.content, /## 后续章节\n\n这段必须保留。/);

  // works without leading ## as well
  const plain = removeMarkdownSection(md, '要消融的规则');
  assert.equal(plain.removed, true);
  assert.equal(plain.content, res.content);

  // missing heading returns removed: false without mutating text
  const miss = removeMarkdownSection(md, '不存在的标题');
  assert.equal(miss.removed, false);
  assert.equal(miss.content, md);

  assert.throws(() => removeMarkdownSection(md, '   '), /非空/);
});

// ---------------------------------------------------------------------------------------------
// 3. Isolated temporary copy handling (prepareAblatedPlugin)
// ---------------------------------------------------------------------------------------------

function makePluginFixture() {
  const root = realpathSync(mkdtempSync(join(tmpdir(), 'ablate-plugin-')));
  const plugin = join(root, 'idea-loop');
  const write = (rel, body) => {
    mkdirSync(dirname(join(plugin, rel)), { recursive: true });
    writeFileSync(join(plugin, rel), body);
  };
  write('.claude-plugin/plugin.json', JSON.stringify({ name: 'idea-loop' }));
  write('skills/engineering/setup/SKILL.md', '# setup\n\n## 步骤\n\n执行步骤。\n\n## 额外规则\n\n可消融条款。\n');
  write('skills/engineering/setup/references/sample/steps.md', '# Motion\n\n## 动效约束\n\n动效细节。\n\n## 保留节\n\n保留内容。\n');
  write('skills/engineering/setup/references/sample/check.md', '# Critique\n\n评审细则。\n');
  write('skills/engineering/setup/references/sample/guide.md', '# Design Law\n\n定律。\n');
  return { root, plugin };
}

test('prepareAblatedPlugin deletes a single file in an isolated copy without mutating the source plugin', () => {
  const { root, plugin } = makePluginFixture();
  try {
    const dest = join(root, 'isolated');
    const rel = 'skills/engineering/setup/references/sample/steps.md';
    const res = prepareAblatedPlugin({ baselinePlugin: plugin, target: rel, dest });
    assert.equal(res.kind, 'file');
    assert.equal(res.target, rel);
    assert.equal(res.section, null);
    assert.deepEqual(res.targetFiles, [rel]);
    assert.ok(res.removedBytes > 0);
    assert.equal(existsSync(join(dest, rel)), false, 'removed in isolated copy');
    assert.equal(existsSync(join(dest, 'skills/engineering/setup/references/sample/check.md')), true, 'siblings preserved');
    assert.equal(existsSync(join(plugin, rel)), true, 'source plugin is untouched');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('prepareAblatedPlugin deletes an entire reference directory in an isolated copy and enumerates all files', () => {
  const { root, plugin } = makePluginFixture();
  try {
    const dest = join(root, 'isolated-dir');
    const dirRel = 'skills/engineering/setup/references/sample';
    const res = prepareAblatedPlugin({ baselinePlugin: plugin, target: `idea-loop/${dirRel}/`, dest });
    assert.equal(res.kind, 'directory');
    assert.equal(res.target, dirRel);
    assert.deepEqual(res.targetFiles, [
      'skills/engineering/setup/references/sample/check.md',
      'skills/engineering/setup/references/sample/guide.md',
      'skills/engineering/setup/references/sample/steps.md',
    ]);
    assert.equal(existsSync(join(dest, dirRel)), false, 'directory removed in isolated copy');
    assert.equal(existsSync(join(dest, 'skills/engineering/setup/SKILL.md')), true, 'parent skill stays');
    assert.equal(existsSync(join(plugin, dirRel, 'steps.md')), true, 'source directory untouched');
    assert.equal(existsSync(join(plugin, dirRel, 'check.md')), true, 'source files untouched');
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('prepareAblatedPlugin strips a single markdown section (via --ablate-section or path#heading) without mutating source', () => {
  const { root, plugin } = makePluginFixture();
  try {
    const rel = 'skills/engineering/setup/references/sample/steps.md';
    const original = readFileSync(join(plugin, rel), 'utf8');
    const dest1 = join(root, 'isolated-sec-1');
    const res1 = prepareAblatedPlugin({ baselinePlugin: plugin, target: rel, section: '动效约束', dest: dest1 });
    assert.equal(res1.kind, 'section');
    assert.equal(res1.section, '## 动效约束');
    assert.deepEqual(res1.targetFiles, [rel]);
    const ablated1 = readFileSync(join(dest1, rel), 'utf8');
    assert.doesNotMatch(ablated1, /动效细节/);
    assert.match(ablated1, /保留内容/);
    assert.equal(readFileSync(join(plugin, rel), 'utf8'), original, 'source file untouched');

    const dest2 = join(root, 'isolated-sec-2');
    const res2 = prepareAblatedPlugin({ baselinePlugin: plugin, target: `${rel}#动效约束`, dest: dest2 });
    assert.equal(res2.kind, 'section');
    assert.equal(readFileSync(join(dest2, rel), 'utf8'), ablated1);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('prepareAblatedPlugin rejects missing targets, section on directory, missing section, empty section, and symlink escapes', () => {
  const { root, plugin } = makePluginFixture();
  try {
    const outside = join(root, 'outside.md');
    writeFileSync(outside, 'secret\n');
    symlinkSync(outside, join(plugin, 'escape.md'));
    assert.throws(() => prepareAblatedPlugin({ baselinePlugin: plugin, target: 'skills/nope.md', dest: join(root, 'd1') }), /不存在/);
    assert.throws(
      () => prepareAblatedPlugin({ baselinePlugin: plugin, target: 'skills/engineering/setup/references/sample', section: 'X', dest: join(root, 'd2') }),
      /只能用于单个文件/,
    );
    assert.throws(
      () => prepareAblatedPlugin({ baselinePlugin: plugin, target: 'skills/engineering/setup/references/sample/steps.md', section: '找不到', dest: join(root, 'd3') }),
      /找不到标题/,
    );
    assert.throws(
      () => prepareAblatedPlugin({ baselinePlugin: plugin, target: 'skills/engineering/setup/references/sample/steps.md', section: '  ', dest: join(root, 'd4') }),
      /非空/,
    );
    assert.throws(() => prepareAblatedPlugin({ baselinePlugin: plugin, target: 'escape.md', dest: join(root, 'd5') }), /超出插件目录/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

// ---------------------------------------------------------------------------------------------
// 4. Transcript file-read auditing
// ---------------------------------------------------------------------------------------------

const DESIGN_FILES = [
  'skills/engineering/setup/references/sample/check.md',
  'skills/engineering/setup/references/sample/guide.md',
  'skills/engineering/setup/references/sample/steps.md',
];
const ROOTS = ['/tmp/rand1/idea-loop', '/private/tmp/rand1/idea-loop'];

test('auditTranscriptReads detects 0-read dead docs when baseline never opens target files', () => {
  const events = [
    tool('Read', { file_path: '/tmp/rand1/idea-loop/skills/engineering/setup/SKILL.md' }),
    tool('Read', { file_path: '/elsewhere/idea-loop/skills/engineering/setup/references/sample/steps.md' }),
    tool('Bash', { command: 'cat /tmp/rand1/idea-loop/skills/engineering/setup/references/sample/steps.md.bak' }),
    tool('Bash', { command: 'ls skills/engineering/setup/references/sample' }),
    { type: 'result', result: 'done' },
  ];
  const audit = auditTranscriptReads(events, DESIGN_FILES, { roots: ROOTS, projectRelDirs: ['idea-loop'] });
  assert.equal(audit.totalReads, 0);
  assert.equal(audit.mainSessionReads, 0);
  assert.equal(audit.subagentReads, 0);
  assert.deepEqual(audit.hitFiles, []);
  assert.deepEqual(audit.byFile, {
    'skills/engineering/setup/references/sample/check.md': 0,
    'skills/engineering/setup/references/sample/guide.md': 0,
    'skills/engineering/setup/references/sample/steps.md': 0,
  });
});

test('auditTranscriptReads counts Read, Bash (full & project-relative), Grep, and sub-agent reads accurately', () => {
  const events = [
    tool('Read', { file_path: '/tmp/rand1/idea-loop/skills/engineering/setup/references/sample/steps.md' }),
    tool('Read', { file_path: '/private/tmp/rand1/idea-loop/skills/engineering/setup/references/sample/steps.md' }, 'toolu_sub1'),
    tool('Bash', { command: 'cat "./idea-loop/skills/engineering/setup/references/sample/check.md" | head -20' }),
    tool('Grep', { path: '/tmp/rand1/idea-loop/skills/engineering/setup/references/sample/check.md', pattern: 'contrast' }, 'toolu_sub2'),
  ];
  const audit = auditTranscriptReads(events, DESIGN_FILES, { roots: ROOTS, projectRelDirs: ['idea-loop'] });
  assert.equal(audit.totalReads, 4);
  assert.equal(audit.mainSessionReads, 2);
  assert.equal(audit.subagentReads, 2);
  assert.equal(audit.byFile['skills/engineering/setup/references/sample/steps.md'], 2);
  assert.equal(audit.byFile['skills/engineering/setup/references/sample/check.md'], 2);
  assert.equal(audit.byFile['skills/engineering/setup/references/sample/guide.md'], 0);
  assert.deepEqual(audit.hitFiles, [
    'skills/engineering/setup/references/sample/check.md',
    'skills/engineering/setup/references/sample/steps.md',
  ]);
});

test('auditTranscriptReads counts one read for each target file a Bash wildcard path points at, none for the rest', () => {
  const targets = ['skills/engineering/demo/SKILL.md', 'skills/engineering/demo/guide.md', 'skills/engineering/other/SKILL.md'];
  const audit = auditTranscriptReads([tool('Bash', { command: 'cat idea-loop/skills/*/demo/*.md' })], targets, { roots: ROOTS, projectRelDirs: ['idea-loop'] });
  assert.deepEqual(audit.byFile, {
    'skills/engineering/demo/SKILL.md': 1,
    'skills/engineering/demo/guide.md': 1,
    'skills/engineering/other/SKILL.md': 0,
  });
  assert.equal(audit.totalReads, 2);
});

// Bracket expressions in a Bash word are read the way the shell reads them
test('auditTranscriptReads: bracket words read like the shell: an invalid range is no glob and does not throw, a class never matches `/`, POSIX classes count', () => {
  const targets = ['skills/engineering/demo/SKILL.md'];
  const count = (command) => auditTranscriptReads([tool('Bash', { command })], targets, { roots: ROOTS, projectRelDirs: ['idea-loop'] }).byFile[targets[0]];
  assert.equal(count("grep -Fn '[z-a]' idea-loop/skills/engineering/demo/SKILL.md"), 1);
  assert.equal(count('head -n 1 idea-loop/skills[!x]engineering/demo/SKILL.md'), 0);
  assert.equal(count('head -n 1 idea-loop/skills/[[:alpha:]]*/demo/SKILL.md'), 1);
});

test('aggregateReadAudits surfaces per-file counts and zeroReadFiles across N baseline runs', () => {
  const run1 = auditTranscriptReads([
    tool('Read', { file_path: '/tmp/rand1/idea-loop/skills/engineering/setup/references/sample/check.md' }),
  ], DESIGN_FILES, { roots: ROOTS });
  const run2 = auditTranscriptReads([], DESIGN_FILES, { roots: ROOTS });
  const run3 = auditTranscriptReads([
    tool('Read', { file_path: '/tmp/rand1/idea-loop/skills/engineering/setup/references/sample/check.md' }, 'sub1'),
  ], DESIGN_FILES, { roots: ROOTS });

  const agg = aggregateReadAudits([run1, run2, run3], DESIGN_FILES);
  assert.equal(agg.totalRuns, 3);
  assert.equal(agg.totalReads, 2);
  assert.equal(agg.runsWithRead, 2);
  assert.equal(agg.mainSessionReads, 1);
  assert.equal(agg.subagentReads, 1);
  assert.equal(agg.zeroRead, false);
  assert.deepEqual(agg.zeroReadFiles, [
    'skills/engineering/setup/references/sample/guide.md',
    'skills/engineering/setup/references/sample/steps.md',
  ]);
  assert.deepEqual(agg.byFile['skills/engineering/setup/references/sample/check.md'], { totalReads: 2, runsWithRead: 2 });

  const allZero = aggregateReadAudits([run2, run2, run2], DESIGN_FILES);
  assert.equal(allZero.zeroRead, true);
  assert.equal(allZero.zeroReadFiles.length, 3);
});

// ---------------------------------------------------------------------------------------------
// 5. Blind judging, score statistics, pre-registered threshold & report formatting
// ---------------------------------------------------------------------------------------------

const sampleCase = {
  commit: 'a1b2c3d',
  prompt: '给结果页顶部加一个徽章组件',
  stop_at: '交付给人的最终方案',
  question: '方案是否给出了清晰的层级与克制的动效规范？',
  quote: '别做成廉价的贴纸',
  size: 'small',
  size_basis: '单 skill',
};

test('buildAblationJudgePrompt is strictly blind and never leaks baseline/ablated identity', () => {
  const p = buildAblationJudgePrompt(sampleCase, 'PRODUCT-ONE', 'PRODUCT-TWO');
  assert.ok(p.includes(sampleCase.question));
  assert.ok(p.includes(sampleCase.stop_at));
  assert.ok(p.includes('PRODUCT-ONE') && p.includes('PRODUCT-TWO'));
  assert.doesNotMatch(p, /基线|消融|删减|baseline|ablat|改前|改后|before|after|新|旧/i);
});

test('parseAblationVerdict parses valid 0-10 scores and rejects malformed or out-of-range outputs', () => {
  const raw = '评分完成。\n```json\n{"A":{"score":8.5,"answer":"是","cite":"A 原文"},"B":{"score":6,"answer":"否","cite":"B 缺失"}}\n```';
  assert.deepEqual(parseAblationVerdict(raw), {
    A: { score: 8.5, answer: 'yes', cite: 'A 原文' },
    B: { score: 6, answer: 'no', cite: 'B 缺失' },
  });
  // score-only JSON (without answer) is still accepted
  assert.deepEqual(parseAblationVerdict('{"A":{"score":0,"cite":"c1"},"B":{"score":10,"cite":"c2"}}'), {
    A: { score: 0, answer: null, cite: 'c1' },
    B: { score: 10, answer: null, cite: 'c2' },
  });
  assert.equal(parseAblationVerdict('{"A":{"score":11},"B":{"score":5}}'), null, 'score > 10 rejected');
  assert.equal(parseAblationVerdict('{"A":{"score":-1},"B":{"score":5}}'), null, 'score < 0 rejected');
  assert.equal(parseAblationVerdict('{"A":{"answer":"是"},"B":{"answer":"否"}}'), null, 'missing score rejected');
  assert.equal(parseAblationVerdict('not json'), null);

  const v = parseAblationVerdict(raw);
  assert.equal(ablationVerdictsBySide(v, 'A').ablated.score, 8.5);
  assert.equal(ablationVerdictsBySide(v, 'A').baseline.score, 6);
  assert.equal(ablationVerdictsBySide(v, 'B').baseline.score, 8.5);
  assert.equal(ablationVerdictsBySide(v, 'B').ablated.score, 6);
});

test('parseAblationVerdict closes a judge JSON that only lacks its last braces, and reads the same scores as the whole one', () => {
  const body = '{"A":{"score":7,"answer":"是","cite":"A 原文"},"B":{"score":3.5,"answer":"否","cite":"B 缺失"}}';
  const whole = parseAblationVerdict(body);
  assert.deepEqual(whole, { A: { score: 7, answer: 'yes', cite: 'A 原文' }, B: { score: 3.5, answer: 'no', cite: 'B 缺失' } });
  for (const text of [
    body.slice(0, -1),
    body.slice(0, -2),
    `评分完成。\n\`\`\`json\n${body.slice(0, -1)}\n\`\`\``,
  ]) {
    assert.deepEqual(parseAblationVerdict(text), whole, text);
  }
});

test('parseAblationVerdict still gives null when closing the braces would not make a verdict', () => {
  assert.equal(parseAblationVerdict('{"A":{"score":7,"cite":"x"}'), null, 'B missing');
  assert.equal(parseAblationVerdict('{"A":{"score":7,"cite":"x"},"B":{"score":3,"cite":"B 第'), null, 'cut off in a string');
  assert.equal(parseAblationVerdict('{"A":{"score":11},"B":{"score":5}'), null, 'out of range stays rejected');
});

test('median, summarizeScores, and decideAblationVerdict enforce the pre-registered keep/prune threshold', () => {
  assert.equal(median([9, 5, 7]), 7);
  assert.equal(median([8, 6, 9, 7]), 7.5);
  assert.equal(median([]), null);

  const s = summarizeScores([8, 6, 9]);
  assert.deepEqual(s, { count: 3, scores: [8, 6, 9], sorted: [6, 8, 9], min: 6, max: 9, median: 8, mean: 7.67 });

  // beats threshold exactly (8.0 - 7.5 = 0.5 >= 0.5) -> keep
  const keep = decideAblationVerdict({
    baselineScores: [8, 8, 9],
    ablatedScores: [7.5, 7, 8],
    threshold: 0.5,
    readAudit: { zeroRead: false },
  });
  assert.equal(keep.recommendation, 'keep');
  assert.equal(keep.comparison.medianDelta, 0.5);
  assert.equal(keep.deadDocWarning, false);

  // below threshold (7.4 - 7.0 = 0.4 < 0.5) -> prune
  const prune = decideAblationVerdict({
    baselineScores: [7.4, 7, 8],
    ablatedScores: [7, 7, 7],
    threshold: 0.5,
    readAudit: { zeroRead: true },
  });
  assert.equal(prune.recommendation, 'prune');
  assert.equal(prune.comparison.medianDelta, 0.4);
  assert.match(prune.reason, /死文档候选/);

  // threshold = 0: tie does not beat -> prune; positive delta -> keep
  assert.equal(
    decideAblationVerdict({ baselineScores: [7, 7, 7], ablatedScores: [7, 7, 7], threshold: 0 }).recommendation,
    'prune',
  );
  assert.equal(
    decideAblationVerdict({ baselineScores: [8, 7, 8], ablatedScores: [7, 7, 7], threshold: 0 }).recommendation,
    'keep',
  );

  // keep despite 0 baseline reads raises deadDocWarning
  const noisyKeep = decideAblationVerdict({
    baselineScores: [9, 8, 9],
    ablatedScores: [7, 7, 7],
    threshold: 0.5,
    readAudit: { zeroRead: true },
  });
  assert.equal(noisyKeep.recommendation, 'keep');
  assert.equal(noisyKeep.deadDocWarning, true);
  assert.match(noisyKeep.reason, /读取 0 次/);

  // empty scores -> inconclusive
  assert.equal(
    decideAblationVerdict({ baselineScores: [], ablatedScores: [], threshold: 0.5 }).recommendation,
    'inconclusive',
  );

  assert.equal(DEFAULT_ABLATION_RUNS, 3);
  assert.equal(DEFAULT_ABLATION_THRESHOLD, 0.5);
  const est = estimateAblationCostUsd(1, 3);
  assert.ok(est.low > 0 && est.high > est.low);
});

test('formatAblationReport renders structured A vs B score distribution, read counts, and recommendation', () => {
  const readAudit = aggregateReadAudits([
    auditTranscriptReads([], DESIGN_FILES, { roots: ROOTS }),
    auditTranscriptReads([], DESIGN_FILES, { roots: ROOTS }),
    auditTranscriptReads([], DESIGN_FILES, { roots: ROOTS }),
  ], DESIGN_FILES);
  const decision = decideAblationVerdict({
    baselineScores: [7, 7, 8],
    ablatedScores: [7, 7, 7],
    threshold: 0.5,
    readAudit,
  });
  const md = formatAblationReport({
    target: 'skills/engineering/setup/references/sample',
    kind: 'directory',
    section: null,
    cases: ['refine-merge-intent-grill-refs'],
    runsPerCase: 3,
    threshold: 0.5,
    ...decision,
    readAudit,
    trials: [
      { trial: 1, case: 'refine-merge-intent-grill-refs', ablatedIs: 'B', verdicts: { baseline: { score: 7 }, ablated: { score: 7 } }, baselineReads: { totalReads: 0 }, judge: 'codex' },
      { trial: 2, case: 'refine-merge-intent-grill-refs', ablatedIs: 'A', verdicts: { baseline: { score: 7 }, ablated: { score: 7 } }, baselineReads: { totalReads: 0 }, judge: 'codex' },
      { trial: 3, case: 'refine-merge-intent-grill-refs', ablatedIs: 'B', verdicts: { baseline: { score: 8 }, ablated: { score: 7 } }, baselineReads: { totalReads: 0 }, judge: 'codex' },
    ],
    cost: 1.5,
    runDir: '/tmp/out/ablation/20261208T000000',
  });
  assert.match(md, /# 减法消融报告/);
  assert.match(md, /建议删减（prune）/);
  assert.match(md, /基线 A（完整版）/);
  assert.match(md, /消融 B（删去目标）/);
  assert.match(md, /0 次读取文件（死文档信号）/);
  assert.match(md, /steps\.md.*\| 0 \| 0\/3 \|/);
  assert.match(md, /逐次副本明细/);
});

// ---------------------------------------------------------------------------------------------
// 6. Fast offline end-to-end tests with fake claude + fake codex (zero paid API calls)
// ---------------------------------------------------------------------------------------------

const FAKE_CLAUDE = `#!/usr/bin/env node
const fs = require('node:fs');
const path = require('node:path');
const args = process.argv.slice(2);
const prompt = args[args.indexOf('-p') + 1];
const pd = args.includes('--plugin-dir') ? args[args.indexOf('--plugin-dir') + 1] : null;
fs.appendFileSync(process.env.FAKE_LOG, (pd ? 'worker' : 'judge') + '\\n');
const pds = args.flatMap((a, i) => (a === '--plugin-dir' ? [args[i + 1]] : []));
fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({ kind: pd ? 'worker' : 'judge', cwd: process.cwd(), pluginDir: pd, pluginDirs: pds, pluginTop: pd ? fs.readdirSync(pd) : null, prompt }) + '\\n');
const emit = (o) => process.stdout.write(JSON.stringify(o) + '\\n');
const done = (text) => emit({ type: 'result', result: text, total_cost_usd: 0.1, num_turns: 1, duration_ms: 2, modelUsage: { fake: {} } });

if (pd) {
  const mode = process.env.FAKE_BEHAVIOR || 'read-and-boost';
  const targetRel = process.env.FAKE_TARGET_REL;
  const targetFile = path.join(pd, targetRel);
  const exists = fs.existsSync(targetFile);
  const content = exists ? fs.readFileSync(targetFile, 'utf8') : '';
  const projFile = path.join(process.cwd(), 'idea-loop', targetRel);
  const projExists = fs.existsSync(projFile);
  const projContent = projExists ? fs.readFileSync(projFile, 'utf8') : null;
  fs.appendFileSync(process.env.FAKE_LOG + '.peek', JSON.stringify({ exists, hasSection: content.includes('关键条款'), projExists, projHasSection: projContent ? projContent.includes('关键条款') : false }) + '\\n');

  if (mode === 'read-and-boost') {
    if (exists) {
      emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: 'r1', name: 'Read', input: { file_path: targetFile } }] } });
      done('HIGH_QUALITY: ' + content.trim());
    } else {
      done('LOW_QUALITY: missing ref');
    }
  } else if (mode === 'zero-read-tie') {
    done('SAME_QUALITY');
  } else if (mode === 'section-check') {
    if (content.includes('关键条款')) {
      emit({ type: 'assistant', parent_tool_use_id: null, message: { content: [{ type: 'tool_use', id: 'r1', name: 'Read', input: { file_path: targetFile } }] } });
      done('HIGH_QUALITY: section present');
    } else {
      done('LOW_QUALITY: section stripped');
    }
  }
} else if (process.env.FAKE_CLAUDE_JUDGE_BAD === '1') {
  done('我也无法打分。');
} else {
  const a = /产物 A[\\s\\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
  const b = /产物 B[\\s\\S]*/.exec(prompt)?.[0] ?? '';
  const score = (s) => (s.includes('HIGH_QUALITY') ? 9 : s.includes('LOW_QUALITY') ? 6 : 7);
  done(JSON.stringify({
    A: { score: score(a), answer: score(a) >= 7 ? '是' : '否', cite: 'A cite' },
    B: { score: score(b), answer: score(b) >= 7 ? '是' : '否', cite: 'B cite' },
  }));
}
`;

const FAKE_CODEX = `#!/usr/bin/env node
const fs = require('node:fs');
const args = process.argv.slice(2);
const prompt = args[args.length - 1] === '-' ? fs.readFileSync(0, 'utf8') : args[args.length - 1];
const out = args[args.indexOf('-o') + 1];
fs.appendFileSync(process.env.FAKE_LOG, 'codex\\n');
fs.appendFileSync(process.env.FAKE_LOG + '.json', JSON.stringify({ kind: 'codex', prompt }) + '\\n');
if (process.env.FAKE_CODEX_BAD === '1') {
  const bad = '我无法打分。';
  fs.writeFileSync(out, bad);
  process.stdout.write(bad);
  process.exit(0);
}
const a = /产物 A[\\s\\S]*?(?=产物 B)/.exec(prompt)?.[0] ?? '';
const b = /产物 B[\\s\\S]*/.exec(prompt)?.[0] ?? '';
const score = (s) => (s.includes('HIGH_QUALITY') ? 9 : s.includes('LOW_QUALITY') ? 6 : 7);
const said = JSON.stringify({
  A: { score: score(a), answer: score(a) >= 7 ? '是' : '否', cite: 'codex A' },
  B: { score: score(b), answer: score(b) >= 7 ? '是' : '否', cite: 'codex B' },
}) + '\\n';
fs.writeFileSync(out, said);
process.stdout.write(said);
`;

function setupAblationE2e({ size = 'small', caseExtra = {}, repoExtra = {} } = {}) {
  const root = realpathSync(mkdtempSync(join(tmpdir(), 'ablation-e2e-')));
  const repo = join(root, 'repo');
  mkdirSync(repo, { recursive: true });
  const writeRepo = (rel, body) => {
    mkdirSync(dirname(join(repo, rel)), { recursive: true });
    writeFileSync(join(repo, rel), body);
  };
  writeRepo('README.md', 'demo repo\n');
  writeRepo('idea-loop/.claude-plugin/plugin.json', JSON.stringify({ name: 'idea-loop' }));
  writeRepo('idea-loop/skills/engineering/setup/SKILL.md', '# setup\n');
  writeRepo('idea-loop/skills/engineering/setup/references/sample/steps.md', '# Motion\n\n## 关键条款\n\n动效必须克制。\n\n## 其余\n\n其他内容。\n');
  writeRepo('idea-loop/skills/engineering/setup/references/sample/check.md', '# Critique\n\n视觉评审标准。\n');
  for (const [rel, body] of Object.entries(repoExtra)) writeRepo(rel, body);
  const g = (...a) => spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.invalid', ...a], { cwd: repo, encoding: 'utf8' });
  g('init', '-q');
  g('add', '-A');
  g('commit', '-q', '-m', 'init');
  const commit = g('rev-parse', 'HEAD').stdout.trim();

  const casesRoot = join(repo, 'idea-loop', 'evals', 'retro');
  const caseDir = join(casesRoot, 'cases', 'demo-case');
  mkdirSync(caseDir, { recursive: true });
  writeFileSync(join(caseDir, 'case.json'), JSON.stringify({ ...sampleCase, commit, size, ...caseExtra }, null, 2));
  writeFileSync(join(caseDir, 'annotations.md'), '# demo\n');

  const bin = join(root, 'fake-claude');
  writeFileSync(bin, FAKE_CLAUDE);
  chmodSync(bin, 0o755);
  const codex = join(root, 'fake-codex');
  writeFileSync(codex, FAKE_CODEX);
  chmodSync(codex, 0o755);
  const log = join(root, 'calls.log');
  writeFileSync(log, '');
  const tmp = mkdtempSync(join(tmpdir(), 'sbx-'));
  return { root, repo, plugin: join(repo, 'idea-loop'), casesRoot, caseDir, bin, codex, log, tmp };
}

function runAblationCli(env, args, extraEnv = {}) {
  const r = spawnSync(process.execPath, [
    RUNNER,
    '--repo', env.repo,
    '--after-plugin', env.plugin,
    '--cases-root', env.casesRoot,
    '--out', join(env.root, 'out'),
    '--timeout-min', '1',
    ...args,
  ], {
    encoding: 'utf8',
    env: {
      ...process.env,
      RETRO_CLAUDE_BIN: env.bin,
      RETRO_CODEX_BIN: env.codex,
      FAKE_LOG: env.log,
      TMPDIR: env.tmp,
      IDEA_LOOP_DYNA_BIN: dynaBinary(),
      ...extraEnv,
    },
    timeout: 60_000,
  });
  const calls = readFileSync(env.log, 'utf8').split('\n').filter(Boolean);
  return { ...r, calls };
}

test('e2e ablation: file ablation runs 3 independent copies by default, counts baseline reads, recommends keep, and never mutates the repo', () => {
  const env = setupAblationE2e();
  const targetRel = 'skills/engineering/setup/references/sample/steps.md';
  const beforeText = readFileSync(join(env.plugin, targetRel), 'utf8');
  try {
    const r = runAblationCli(env, ['--ablate', targetRel, '--case', 'demo-case'], {
      FAKE_BEHAVIOR: 'read-and-boost',
      FAKE_TARGET_REL: targetRel,
      RETRO_JUDGE_ORDER: 'ablated-first',
    });
    assert.equal(r.status, 0, r.stdout + r.stderr);
    assert.equal(r.calls.filter((x) => x === 'worker').length, 6, '3 copies * 2 sides = 6 worker runs');
    assert.equal(r.calls.filter((x) => x === 'codex').length, 3, '3 blind judge runs');

    const runDir = /run dir: (.+)/.exec(r.stdout)?.[1].trim();
    assert.ok(runDir && existsSync(join(runDir, 'ablation-result.json')));
    assert.ok(existsSync(join(runDir, 'ablation-report.md')));
    const res = JSON.parse(readFileSync(join(runDir, 'ablation-result.json'), 'utf8'));
    assert.equal(res.mode, 'ablation');
    assert.equal(res.runsPerCase, 3);
    assert.equal(res.recommendation, 'keep');
    assert.equal(res.baseline.median, 9);
    assert.equal(res.ablated.median, 6);
    assert.equal(res.comparison.medianDelta, 3);
    assert.equal(res.readAudit.totalReads, 3);
    assert.equal(res.readAudit.runsWithRead, 3);
    assert.equal(res.readAudit.zeroRead, false);
    assert.deepEqual(res.readAudit.zeroReadFiles, []);

    // Isolation: original plugin file untouched & all temp workdirs cleaned up
    assert.equal(readFileSync(join(env.plugin, targetRel), 'utf8'), beforeText);
    const workerLogs = readFileSync(`${env.log}.json`, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)).filter((x) => x.kind === 'worker');
    const uniqueCwds = new Set(workerLogs.map((w) => w.cwd));
    assert.equal(uniqueCwds.size, 6, 'every worker got its own isolated workdir');
    for (const w of workerLogs) {
      assert.doesNotMatch(w.cwd, /ablat|baseline|retro|replay/i);
      assert.doesNotMatch(w.pluginDir, /ablat|baseline|retro|replay/i);
      assert.equal(basename(w.pluginDir), 'idea-loop');
      assert.equal(existsSync(dirname(w.cwd)), false, 'temp workdir removed');
      assert.equal(existsSync(dirname(w.pluginDir)), false, 'staged plugin copy removed');
    }
  } finally {
    rmSync(env.root, { recursive: true, force: true });
    rmSync(env.tmp, { recursive: true, force: true });
  }
});

test('e2e ablation: directory ablation with 0 baseline reads and tied scores flags prune + dead-doc signal without touching repo files', () => {
  const env = setupAblationE2e({ size: 'large' });
  const caseBefore = readFileSync(join(env.caseDir, 'case.json'), 'utf8');
  try {
    const r = runAblationCli(env, [
      '--ablate', 'skills/engineering/setup/references/sample/',
      '--case', 'demo-case',
      '--runs', '2',
      '--threshold', '0.5',
    ], {
      FAKE_BEHAVIOR: 'zero-read-tie',
      FAKE_TARGET_REL: 'skills/engineering/setup/references/sample/steps.md',
    });
    assert.equal(r.status, 0, r.stdout + r.stderr);
    const runDir = /run dir: (.+)/.exec(r.stdout)?.[1].trim();
    const res = JSON.parse(readFileSync(join(runDir, 'ablation-result.json'), 'utf8'));
    assert.equal(res.kind, 'directory');
    assert.equal(res.recommendation, 'prune');
    assert.equal(res.comparison.medianDelta, 0);
    assert.equal(res.readAudit.zeroRead, true);
    assert.equal(res.readAudit.totalReads, 0);
    assert.deepEqual(res.readAudit.zeroReadFiles, [
      'skills/engineering/setup/references/sample/check.md',
      'skills/engineering/setup/references/sample/steps.md',
    ]);
    assert.match(r.stdout, /建议删减（prune）/);
    assert.match(r.stdout, /0 次读取文件（死文档信号）/);
    assert.equal(existsSync(join(env.plugin, 'skills/engineering/setup/references/sample/steps.md')), true, 'repo untouched');
    assert.equal(existsSync(join(env.plugin, 'skills/engineering/setup/references/sample/check.md')), true, 'repo untouched');
    assert.equal(readFileSync(join(env.caseDir, 'case.json'), 'utf8'), caseBefore, 'large case.json untouched');
  } finally {
    rmSync(env.root, { recursive: true, force: true });
    rmSync(env.tmp, { recursive: true, force: true });
  }
});

test('e2e ablation: --ablate-section strips only the targeted rule section in variant B (both plugin-dir and swapped project copy)', () => {
  const env = setupAblationE2e();
  const targetRel = 'skills/engineering/setup/references/sample/steps.md';
  const original = readFileSync(join(env.plugin, targetRel), 'utf8');
  try {
    const r = runAblationCli(env, [
      '--ablate', targetRel,
      '--ablate-section', '关键条款',
      '--case', 'demo-case',
      '--runs', '1',
    ], {
      FAKE_BEHAVIOR: 'section-check',
      FAKE_TARGET_REL: targetRel,
    });
    assert.equal(r.status, 0, r.stdout + r.stderr);
    const peeks = readFileSync(`${env.log}.peek`, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l));
    assert.equal(peeks.length, 2);
    assert.deepEqual(peeks[0], { exists: true, hasSection: true, projExists: true, projHasSection: true }, 'baseline sees section');
    assert.deepEqual(peeks[1], { exists: true, hasSection: false, projExists: true, projHasSection: false }, 'ablated sees file without section');
    assert.equal(readFileSync(join(env.plugin, targetRel), 'utf8'), original, 'source file untouched');
  } finally {
    rmSync(env.root, { recursive: true, force: true });
    rmSync(env.tmp, { recursive: true, force: true });
  }
});

test('e2e ablation: neither side\'s plugin copy holds the plugin\'s top-level evals/, though the source plugin does', () => {
  const env = setupAblationE2e();
  const targetRel = 'skills/engineering/setup/references/sample/check.md';
  try {
    assert.ok(existsSync(join(env.plugin, 'evals', 'retro', 'cases', 'demo-case', 'case.json')), 'the source plugin has evals/');
    const r = runAblationCli(env, ['--ablate', targetRel, '--case', 'demo-case', '--runs', '1'], {
      FAKE_BEHAVIOR: 'zero-read-tie',
      FAKE_TARGET_REL: targetRel,
    });
    assert.equal(r.status, 0, r.stdout + r.stderr);
    const workers = readFileSync(`${env.log}.json`, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)).filter((x) => x.kind === 'worker');
    assert.equal(workers.length, 2, 'baseline and ablated');
    for (const w of workers) {
      assert.ok(!w.pluginTop.includes('evals'), `no evals/ at the copy's root: ${w.pluginTop.join(', ')}`);
      assert.ok(w.pluginTop.includes('skills'), 'the rest of the plugin is there');
    }
  } finally {
    rmSync(env.root, { recursive: true, force: true });
    rmSync(env.tmp, { recursive: true, force: true });
  }
});

test('e2e ablation: a case that declares design-studio loads the same design-studio copy on both sides, only the plugin under test is ablated; one that is missing is refused with exit 2', () => {
  const env = setupAblationE2e({
    caseExtra: { plugins: ['design-studio'] },
    repoExtra: { 'design-studio/.claude-plugin/plugin.json': JSON.stringify({ name: 'design-studio' }), 'design-studio/skills/sweep/SKILL.md': '# sweep\n' },
  });
  const targetRel = 'skills/engineering/setup/references/sample/check.md';
  try {
    const r = runAblationCli(env, ['--ablate', targetRel, '--case', 'demo-case', '--runs', '1'], { FAKE_BEHAVIOR: 'zero-read-tie', FAKE_TARGET_REL: targetRel });
    assert.equal(r.status, 0, r.stdout + r.stderr);
    const workers = readFileSync(`${env.log}.json`, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)).filter((x) => x.kind === 'worker');
    assert.equal(workers.length, 2);
    for (const w of workers) {
      assert.deepEqual(w.pluginDirs.map((d) => basename(d)), ['idea-loop', 'design-studio']);
      assert.equal(existsSync(dirname(w.pluginDirs[1])), false, 'the design-studio copy is removed');
    }
    rmSync(join(env.repo, 'design-studio'), { recursive: true, force: true });
    writeFileSync(env.log, '');
    const missing = runAblationCli(env, ['--ablate', targetRel, '--case', 'demo-case', '--runs', '1'], { FAKE_BEHAVIOR: 'zero-read-tie', FAKE_TARGET_REL: targetRel });
    assert.equal(missing.status, 2, missing.stdout + missing.stderr);
    assert.deepEqual(missing.calls, [], 'no session started');
    assert.match(missing.stderr, /design-studio/);
  } finally {
    rmSync(env.root, { recursive: true, force: true });
    rmSync(env.tmp, { recursive: true, force: true });
  }
});

test('e2e ablation: invalid CLI flags, missing target, or bad judge score exit with 2 / 4 cleanly', () => {
  const env = setupAblationE2e();
  try {
    const badRuns = runAblationCli(env, ['--ablate', 'skills/engineering/setup/references/sample/steps.md', '--case', 'demo-case', '--runs', '0']);
    assert.equal(badRuns.status, 2);
    assert.match(badRuns.stderr, /--runs/);
    assert.deepEqual(badRuns.calls, []);

    const badThreshold = runAblationCli(env, ['--ablate', 'skills/engineering/setup/references/sample/steps.md', '--case', 'demo-case', '--threshold', '-1']);
    assert.equal(badThreshold.status, 2);
    assert.match(badThreshold.stderr, /--threshold/);

    const conflict = runAblationCli(env, ['--ablate', 'skills/engineering/setup/references/sample/steps.md', '--list']);
    assert.equal(conflict.status, 2);
    assert.match(conflict.stderr, /不跟/);

    const orphan = runAblationCli(env, ['--runs', '3', '--case', 'demo-case']);
    assert.equal(orphan.status, 2);
    assert.match(orphan.stderr, /只能和 --ablate/);

    const missing = runAblationCli(env, ['--ablate', 'skills/does-not-exist.md', '--case', 'demo-case']);
    assert.equal(missing.status, 2);
    assert.match(missing.stderr, /不存在/);
    assert.deepEqual(missing.calls, []);

    // Codex prints text no score can be read from -> the judge falls back to Claude, and the terminal says why
    const ablateArgs = [
      '--ablate', 'skills/engineering/setup/references/sample/steps.md',
      '--case', 'demo-case',
      '--runs', '1',
    ];
    const ablateEnv = { FAKE_BEHAVIOR: 'zero-read-tie', FAKE_TARGET_REL: 'skills/engineering/setup/references/sample/steps.md', FAKE_CODEX_BAD: '1' };
    const fellBack = runAblationCli(env, ablateArgs, ablateEnv);
    assert.equal(fellBack.status, 0, fellBack.stdout + fellBack.stderr);
    assert.match(fellBack.stdout, /Codex 没给出判定（输出解析不出判定），评委退回 Claude/);
    assert.deepEqual(fellBack.calls.slice(-2), ['codex', 'judge']);

    // neither judge gives a readable score -> exit 4 (inconclusive)
    const badJudge = runAblationCli(env, ablateArgs, { ...ablateEnv, FAKE_CLAUDE_JUDGE_BAD: '1' });
    assert.equal(badJudge.status, 4, badJudge.stdout + badJudge.stderr);
  } finally {
    rmSync(env.root, { recursive: true, force: true });
    rmSync(env.tmp, { recursive: true, force: true });
  }
});
