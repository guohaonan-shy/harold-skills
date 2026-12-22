import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

const prReviewSkill = read('skills', 'engineering', 'pr-review', 'SKILL.md');
const globalVerify = read('skills', 'engineering', 'pr-review', 'references', 'global-verify.md');
const verifier = read('agents', 'verifier.md');
const readReportVerification = () => read('skills', 'engineering', 'pr-review', 'references', 'verifier-eval-report.md');
const nightMode = read('skills', 'engineering', 'issue-session', 'references', 'night-mode.md');
const deliver = read('skills', 'engineering', 'pr-review', 'references', 'deliver.md');
const merge = read('skills', 'engineering', 'pr-review', 'references', 'merge.md');

test('verification inputs include project REVIEW.md while preserving independent review isolation', () => {
  for (const doc of [verifier, globalVerify]) {
    const isolation = doc.split('**输入隔离**：')[1]?.split('\n')[0] ?? '';
    assert.match(isolation, /<项目目录>\/REVIEW\.md/);
    assert.match(isolation, /review loop 文件、前几轮.*汇报或评审意见/);
  }
});

test('AI eval defaults to bilateral runs unless REVIEW.md explicitly assigns implement report verification', () => {
  assert.match(verifier, /未声明或说法含糊[\s\S]*?基准分支与 PR head 两边[\s\S]*?证明修好[\s\S]*?证明没退化/);
  assert.match(verifier, /仅当[\s\S]*?REVIEW\.md[\s\S]*?明文声明[\s\S]*?implement[\s\S]*?准出[\s\S]*?不在 review 阶段重跑离线评测[\s\S]*?仅核验报告/);
  assert.match(verifier, /不重跑离线模型评测/);
});

test('verifier loads report-only rules on demand without duplicating them in its body', () => {
  const branch = verifier.split('**报告核验路径**')[1]?.split('\n\n')[0] ?? '';
  assert.match(branch, /仅当[\s\S]*?明文声明[\s\S]*?先读取[\s\S]*?skills\/engineering\/pr-review\/references\/verifier-eval-report\.md[\s\S]*?执行/);
  assert.doesNotMatch(verifier, /4 条通用防伪底线|真实评测报告产物|报告提交到当前 HEAD|既有评测断言、scorer|报告核验结论|报告缺失、报告后|核验命令输出、diff 检查结果与报告摘要落盘|报告核验件的改前\/改后列|报告核验路径区分本轮/);
});

test('report verification checks readable artifacts, report-to-head AI drift, eval standard drift, and project diagnostics', () => {
  const report = readReportVerification();
  assert.match(report, /真实评测报告产物与报告提交号存在且可读/);
  assert.match(report, /报告提交到当前 HEAD[\s\S]*?提示词、AI 配置或相关流水线代码/);
  assert.match(report, /基准分支到当前 HEAD[\s\S]*?既有评测断言、scorer、样本集或判官 rubric[\s\S]*?批准[\s\S]*?新能力/);
  assert.match(report, /逐条执行[\s\S]*?REVIEW\.md[\s\S]*?任务覆盖[\s\S]*?必过[\s\S]*?回归指标[\s\S]*?跳过[\s\S]*?端到端诊断/);
  assert.match(report, /核验命令输出、diff 检查结果与报告摘要落盘/);
  assert.match(report, /端到端诊断同样保留原始记录/);
  assert.match(report, /元数据注明报告提交号/);
  assert.match(report, /改前\/改后列引用报告中的基准\/分支结果[\s\S]*?原始记录列填本轮核验输出、diff 与端到端诊断记录/);
  assert.match(report, /区分本轮核验耗时\/花费与报告所记实测花费/);
});

test('report verification maps incomplete proof to failure and keeps regression and missing-sample verdicts distinct', () => {
  const report = readReportVerification();
  const mapping = report.split('**报告核验结论**')[1] ?? '';
  assert.match(mapping, /报告缺失[\s\S]*?报告后又改 AI 代码[\s\S]*?任务覆盖不全[\s\S]*?夹带改既有评测标准[\s\S]*?修好或必过指标未达标[\s\S]*?跳过要件不全[\s\S]*?不成立[\s\S]*?阻断跨模型评审[\s\S]*?implement[\s\S]*?重跑评测并更新报告/);
  assert.match(mapping, /修好已过[\s\S]*?未获人放行[\s\S]*?显著退步[\s\S]*?阻断评审[\s\S]*?夜间[\s\S]*?停下/);
  assert.match(mapping, /如实注明缺覆盖路径样本且补不出来[\s\S]*?没退化无证据[\s\S]*?判断不了[\s\S]*?要你决定/);
  assert.match(mapping, /全部核验项通过[\s\S]*?成立[\s\S]*?报告核验通过/);
  assert.match(report, /报告提交号与实测花费/);
});

test('orchestrator accepts report verification records without duplicating verifier safeguards', () => {
  assert.match(globalVerify, /报告核验路径[\s\S]*?报告核验输出、diff 检查结果与端到端诊断原始记录[\s\S]*?不再要求[\s\S]*?两边离线评测跑分原始记录/);
  const aiRow = globalVerify.split('\n').find((l) => l.startsWith('| AI 行为'));
  assert.match(aiRow, /双路径/);
  assert.doesNotMatch(globalVerify, /真实评测报告产物|既有评测断言、scorer|报告缺失、报告后/);
});

test('AI code fixes require fresh report verification even when classified as small fixes', () => {
  const reverify = globalVerify.split('## head 变更后的重验分档')[1] ?? '';
  assert.match(reverify, /提示词、工具行为、发给模型的上下文或请求、AI 流水线配置/);
  assert.match(reverify, /不可沿用旧轮次[\s\S]*?重新核验最新报告/);
});

test('review evidence attributes report-based eval conclusions and spend to verified implement reports', () => {
  assert.match(deliver, /报告核验路径[\s\S]*?经独立验证者核验通过[\s\S]*?implement[\s\S]*?评测报告[\s\S]*?结论与实际花费/);
  assert.match(deliver, /`implement` 评测报告（经 review 核验通过）/);
});

test('global-verify.md points AI behaviour to verifier as single source of truth, routes missing-case gaps, and logs spend', () => {
  const aiRow = globalVerify.split('\n').find((l) => l.startsWith('| AI 行为'));
  assert.ok(aiRow, 'global-verify.md has an AI 行为 row');
  assert.match(aiRow, /工具行为/);
  assert.match(aiRow, /workflow 升级/);
  assert.match(aiRow, /idea-loop:verifier/);
  assert.doesNotMatch(aiRow, /eval-run|eval-replay|临场编/);
  assert.match(globalVerify, /没退化无证据/);
  assert.match(globalVerify, /耗时与实际花费（口径见 `idea-loop:verifier` 交回）/);
  assert.doesNotMatch(globalVerify, /模型调用次数|判官会话数|约多少钱/);
});

test('global-verify.md and pr-review SKILL.md block cross-model review on significant regression and stop for human even at night', () => {
  assert.match(globalVerify, /显著退步/);
  assert.match(globalVerify, /95% 区间整个在 0 以下/);
  assert.match(globalVerify, /p\s*<\s*0\.05/);
  assert.match(globalVerify, /不起跨模型评审/);
  assert.match(globalVerify, /接受权衡/);
  assert.match(globalVerify, /夜间模式[^\n]*一律停下/);
  assert.match(prReviewSkill, /显著退步/);
});

test('verifier.md requires bilateral frozen evals, forbids ad-hoc case creation, and reports regression data and spend', () => {
  assert.match(verifier, /证明修好/);
  assert.match(verifier, /证明没退化/);
  assert.match(verifier, /调 `ai-eval:eval-run` \/ `ai-eval:eval-replay`/);
  assert.match(verifier, /临场编/);
  assert.match(verifier, /没退化无证据/);
  assert.match(verifier, /显著退步/);
  assert.match(verifier, /95% 区间或 p 值/);
  assert.match(verifier, /模型调用次数/);
  assert.match(verifier, /判官会话数/);
  assert.match(verifier, /约多少钱/);
});

test('night-mode.md explicitly stops for human on significant regression instead of settling by recommendation', () => {
  assert.match(nightMode, /指标显著退步/);
  assert.match(nightMode, /不按推荐自判/);
  assert.match(nightMode, /只在这五类事上停/);
});

test('deliver.md includes eval exit conclusion, actual spend, and post-merge eval-baseline checkbox', () => {
  assert.match(deliver, /评测准出/);
  assert.match(deliver, /实际花费/);
  assert.doesNotMatch(deliver, /模型调用次数|判官会话数|约多少钱/);
  assert.match(deliver, /ai-eval:eval-baseline/);
  assert.match(deliver, /升基线/);
});

test('merge.md reminds the human to run ai-eval:eval-baseline after full rollout when live AI config changed', () => {
  assert.match(merge, /ai-eval:eval-baseline/);
  assert.match(merge, /升基线/);
});
