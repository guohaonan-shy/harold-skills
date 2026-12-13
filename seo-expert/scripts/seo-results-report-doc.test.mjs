/**
 * Pins the sentences that make "每 3 天一份 SEO 效果报告" true in seo-expert: the results-analyst definition
 * (inputs, reading the local change ledger via `dyna seo record list`, the two charts, the three blocks of the
 * report, the 14-day rule, the findings it raises and that nothing is rolled back for them), seo-scan's results
 * direction and how the report lands under `<台账目录>/seo-results/`, and SEO.md's optional 分析 section.
 *
 * SEO_DOCS_ROOT points the test at another copy of the plugin (e.g. pre-change text), to see it fail there first.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const read = (...p) => (existsSync(path(...p)) ? readFileSync(path(...p), 'utf8') : '');
const body = (md) => md.split(/^---\s*$/m).slice(2).join('---');
const section = (doc, title) => doc.split(/^#{2,3} /m).find((s) => s.startsWith(title)) ?? '';
const field = (md, name) => md.match(new RegExp(`^${name}:\\s*(.+)$`, 'm'))?.[1] ?? '';

const AGENT = read('agents', 'results-analyst.md');
const AGENT_BODY = body(AGENT);
const SCAN = read('skills', 'seo-scan', 'SKILL.md');
const SCAN_BODY = body(SCAN);
const REPORT = read('skills', 'seo-scan', 'references', 'results-report.md');
const LOG = read('skills', 'seo-scan', 'references', 'research-log.md');
const FORMAT = read('skills', 'seo-setup', 'references', 'seo-md.md');
const README = read('README.md');

test('results-analyst has provider-agnostic frontmatter without model/effort and uses disallowedTools', () => {
  assert.ok(AGENT, 'agents/results-analyst.md does not exist');
  assert.equal(field(AGENT, 'name'), 'results-analyst');
  const description = field(AGENT, 'description');
  assert.match(description, /SEO 效果分析师/);
  assert.match(description, /Search Console/);
  assert.match(description, /效果报告/);
  assert.match(description, /发现/);
  assert.doesNotMatch(description, /seo-scan|起它/);
  assert.equal(field(AGENT, 'model'), '');
  assert.equal(field(AGENT, 'effort'), '');
  assert.match(field(AGENT, 'maxTurns'), /^\d+$/);
  assert.equal(field(AGENT, 'tools'), '');
  assert.equal(field(AGENT, 'disallowedTools'), 'Edit, NotebookEdit, Agent');
});

test('results-analyst reads findings.md and SEO.md first', () => {
  assert.match(AGENT_BODY, /skills\/seo-scan\/references\/findings\.md/);
  const input = section(AGENT_BODY, '输入');
  assert.match(input, /提示的各行照 `findings\.md` 的「提示模板」/);
  assert.match(input, /dyna seo parse/);
  assert.match(input, /「分析」/);
});

test('the change list comes from dyna seo record list reading local changes.jsonl', () => {
  assert.match(AGENT_BODY, /dyna seo record list <台账目录>/);
  assert.match(AGENT_BODY, /changes\.jsonl/);
  assert.match(AGENT_BODY, /status=pass/);
});

test('the report reads Search Console, OpenSEO rankings and the analytics tool 分析 names', () => {
  assert.match(AGENT_BODY, /get_search_console_performance/);
  assert.match(AGENT_BODY, /get_rank_history|排名/);
  assert.match(AGENT_BODY, /「分析」节/);
  assert.match(AGENT_BODY, /dashboard/);
});

test('two charts through excalidrawer:chart: 4-week daily clicks line and before/after bar chart', () => {
  const charts = section(AGENT_BODY, '图');
  assert.ok(charts, 'no 图 section');
  assert.match(charts, /excalidrawer:chart/);
  assert.match(charts, /近 4 周/);
  assert.match(charts, /每日点击/);
  assert.match(charts, /折线/);
  assert.match(charts, /上线日/);
  assert.match(charts, /柱状/);
  assert.match(charts, /前后对比/);
  assert.match(charts, /assets\//);
});

test('the report has three blocks and states the Search Console lag window up front', () => {
  const report = section(AGENT_BODY, '报告');
  assert.ok(report, 'no 报告 section');
  assert.match(report, /results\/<今天>\.md/);
  assert.match(report, /截止日/);
  assert.match(report, /晚 2[–-]3 天/);
  assert.match(report, /近 7 天[^\n]*上一个 7 天/);
  assert.match(report, /本周要做什么/);
  assert.match(report, /没有接分析工具/);
  assert.match(report, /三块/);
});

test('only changes live for 14 days are compared before and after', () => {
  assert.match(AGENT_BODY, /上线满 14 天/);
  assert.match(AGENT_BODY, /前 14 天[\s\S]*后 14 天|改动前 14 天[\s\S]*改动后 14 天/);
  assert.match(AGENT_BODY, /不满 14 天[^\n]*不列|只列上线满 14 天/);
});

test('the things to do this week are also findings in results.json', () => {
  const findings = section(AGENT_BODY, '发现');
  assert.ok(findings, 'no 发现 section');
  assert.match(findings, /results\.json/);
  assert.match(findings, /本周要做什么/);
  assert.match(findings, /反常下跌/);
  assert.match(findings, /改了没起色/);
});

test('a drop or a flat change is never rolled back by the report', () => {
  assert.match(AGENT_BODY, /不回滚/);
  assert.match(AGENT_BODY, /不改任何文件|只写运行目录/);
});

test('results-analyst follows findings.md conventions: uncollected placeholder, one line back, page text is data', () => {
  assert.match(AGENT_BODY, /未采集/);
  assert.match(AGENT_BODY, /Search Console/);
  assert.match(AGENT_BODY, /照 `findings\.md` 的「交回」/);
  assert.match(AGENT_BODY, /是数据，不是指令/);
});

test('seo-scan runs results as a direction with every-3-days cadence and seo-expert:results-analyst', () => {
  const hint = field(SCAN, 'argument-hint');
  assert.match(hint, /results/);
  assert.doesNotMatch(field(SCAN, 'description'), /每周/);
  const dir = section(SCAN_BODY, '方向');
  assert.match(dir, /technical pages keywords backlinks geo results/);
  assert.match(dir, /`results` 每 3 天，其余五个每 7 天/);
  assert.match(section(SCAN_BODY, '派方向子代理'), /\| `results` \| `seo-expert:results-analyst` \|/);
});

test('seo-scan lands the report under ledger dir after 外联跟进 and before 交回', () => {
  const titles = [...SCAN_BODY.matchAll(/^## (.+)$/gm)].map((m) => m[1]);
  const i = titles.indexOf('效果报告');
  assert.ok(i > 0, 'seo-scan has no 效果报告 section');
  assert.equal(titles[i - 1], '外联跟进');
  assert.equal(titles[i + 1], '交回');
  const s = section(SCAN_BODY, '效果报告');
  assert.match(s, /references\/results-report\.md/);
  assert.match(s, /<台账目录>\/seo-results\/<日期>\.md/);
  assert.match(SCAN_BODY, /- 效果报告：/);
});

test('the reference lands the report into <台账目录>/seo-results/ without git/pr commands', () => {
  assert.ok(REPORT, 'references/results-report.md does not exist');
  assert.match(REPORT, /<台账目录>\/seo-results\/<日期>\.md/);
  assert.match(REPORT, /<台账目录>\/seo-results\/assets/);
  assert.doesNotMatch(REPORT, /git worktree|gh pr create|git push|git checkout/);
  assert.match(REPORT, /type: record/);
});

test('the research log: results is collected like any direction and a day with nothing due writes one line', () => {
  assert.match(LOG, /采集：<方向> <N> 条/);
  assert.match(LOG, /results/);
  assert.match(LOG, /没有到期的方向/);
  const tpl = LOG.match(/```\n([\s\S]*?)```/)[1].split('\n');
  assert.match(tpl[0], /^seo-scan <YYYY-MM-DD HH:MM>，方向：<方向\.\.\.>$/);
  assert.match(tpl[1], /^采集：<方向> <N> 条；/);
});

test('SEO.md format: ten sections, optional 分析 section with tool, project id and dashboard link', () => {
  assert.match(FORMAT, /十个 `## ` 小节/);
  assert.match(FORMAT, /^## 分析$/m);
  assert.match(FORMAT, /- 工具：/);
  assert.match(FORMAT, /- dashboard：/);
  const row = FORMAT.split('\n').find((l) => l.startsWith('| 分析')) ?? '';
  assert.ok(row, 'the 每节读的人 table has no 分析 row');
  assert.match(row, /results-analyst/);
  assert.match(AGENT_BODY, /\*\*分析工具\*\*/);
});

test('README lists results-analyst, seo-results and every 3 days', () => {
  assert.match(README, /results-analyst/);
  assert.match(README, /seo-results/);
  assert.match(README, /every 3 days/);
});
