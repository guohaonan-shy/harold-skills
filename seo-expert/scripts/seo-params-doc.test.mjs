/**
 * Pins the sentences that make "seo 要用的项目信息：推测 -> 人确认 -> 写入 -> 只读写着的" true in the docs:
 * the convention and direction table in seo-md.md, seo-scan's 缺口关卡, seo-setup writing `无`, and the two
 * brand-term judges reading `无` as no brand terms.
 *
 * SEO_DOCS_ROOT points the test at another copy of the plugin (e.g. pre-change text), to see it fail there first.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

const SCAN = read('skills', 'seo-scan', 'SKILL.md');
const SETUP = read('skills', 'seo-setup', 'SKILL.md');
const OUTREACH = read('skills', 'seo-outreach', 'SKILL.md');
const FORMAT = read('skills', 'seo-setup', 'references', 'seo-md.md');
const CLUSTERING = read('skills', 'keyword-clustering', 'SKILL.md');
const PROJECT_CONTEXT = read('skills', 'seo-setup', 'references', 'project-context.md');
const STOPS = read('skills', 'seo-scan', 'references', 'stops.md');
const GATE = read('skills', 'seo-scan', 'references', 'gap-gate.md');
const FINDINGS = read('skills', 'seo-scan', 'references', 'findings.md');
const PAGE_OPTIMIZER = read('agents', 'page-optimizer.md');

function section(doc, title) {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
}

const frontmatterField = (doc, name) => doc.match(new RegExp(`^${name}:\\s*(.*)$`, 'm'))?.[1] ?? '';

test('seo-md.md: the direction-info table has a row per direction with its stores', () => {
  const c = section(FORMAT, '项目信息来源[^\\n]*');
  assert.match(c, /\| technical \| 业务概述 `business_overview` \| OpenSEO 项目上下文 \|/);
  assert.match(c, /\| pages \| 竞品；品牌词 \| `SEO\.md` \|/);
  assert.match(c, /\| keywords \| 业务概述、当前目标 `current_goal` \| OpenSEO 项目上下文 \|/);
  assert.match(c, /\| backlinks \| 定位 `positioning`；竞品 \| 定位在 OpenSEO 项目上下文，竞品在 `SEO\.md` \|/);
  assert.match(c, /\| geo \| 无新增 \| — \|/);
});

test('seo-md.md: 「无」 is in the format notes and on the 品牌 row, "missing" is defined', () => {
  const notes = FORMAT.slice(0, FORMAT.indexOf('```markdown'));
  assert.match(notes, /写 `无`：`- 品牌词：无`/);
  assert.match(notes, /整节留空写 `- 无`/);
  const brandRow = FORMAT.split('\n').find((l) => l.startsWith('| 品牌 |'));
  assert.match(brandRow, /无或留空/);
  assert.match(section(FORMAT, '项目信息来源[^\\n]*'), /写了 `无` 不算缺/);
});

test('seo-scan: the gate sits after 方向 and before 预算', () => {
  const at = (h) => SCAN.indexOf(`\n## ${h}\n`);
  assert.ok(at('方向') > 0 && at('缺口关卡') > at('方向') && at('预算') > at('缺口关卡'));
});

test('seo-scan: the gate notifies, lists guesses with their source, stops without dispatching, then writes and goes on', () => {
  const head = section(SCAN, '缺口关卡');
  assert.match(head, /dyna seo gaps/);
  assert.match(head, /references\/gap-gate\.md/, 'the gate section points at its reference');
  const g = GATE;
  assert.match(g, /find_serp_competitors/);
  assert.match(g, /allow` 大于 0，就不推/, 'competitors are only inferred when the budget lets it');
  assert.match(g, /推送/);
  assert.match(g, /推测值、出处/);
  assert.match(g, /一次最多三个问题/);
  assert.match(g, /不派任何方向子代理/);
  assert.match(g, /用 Edit 改 `<SEO\.md>`/);
  assert.match(g, /人说留空的写 `无`/);
  assert.match(g, /update_project_context/);
  assert.match(g, /从「预算」往下跑/);
});

test('seo-scan: after the human answers, the project context is fetched again before the gaps are rechecked', () => {
  const g = GATE;
  const answered = g.slice(g.indexOf('人回复后'));
  const refetch = answered.search(/重新调 `get_project_context`[^\n]*覆盖[^\n]*context\.json/);
  const recheck = answered.search(/重跑第 2 步/);
  assert.ok(refetch >= 0, 'the opening copy of context.json would still show the filled field as empty');
  assert.ok(recheck > refetch, 'the recheck runs on the fresh copy');
});

test('seo-scan: credits the gate spent count toward the run, and 预算 reads the balance again', () => {
  const g = GATE;
  assert.match(g, /find_serp_competitors[^\n]*调完再调一次[^\n]*`whoami`/, 'the gate reads the balance after the paid call');
  const b = section(SCAN, '预算');
  assert.match(b, /重新读/, '预算 reads creditsRemaining itself');
  assert.ok(!/用关卡那次读到的/.test(b), 'the gate reading is stale once it has spent');
  assert.match(b, /--spent/);
  assert.match(b, /开始余额[^\n]*第一次/, 'the run-start balance is the first reading, gate included');
});

test('seo-scan: does not point at seo-setup private references', () => {
  const g = section(SCAN, '缺口关卡') + GATE;
  assert.ok(!/seo-md\.md/.test(SCAN + GATE), 'seo-md.md is seo-setup own reference');
  assert.ok(!/格式定义/.test(g));
});

test('seo-outreach: reads SEO.md through dyna seo parse, not through seo-setup private references', () => {
  assert.ok(!/seo-md\.md/.test(OUTREACH), 'seo-outreach: seo-md.md is seo-setup own reference');
  assert.ok(!/格式见/.test(OUTREACH), 'seo-outreach: a format pointer is left over');
  assert.match(OUTREACH, /dyna seo parse/, 'seo-outreach: reads SEO.md through the parse command');
});

test('seo-scan: four stop cases, a stop-and-wait return shape, and SEO.md changes reported', () => {
  assert.match(SCAN, /只有四种情形停下/);
  assert.match(STOPS, /停下等确认：/);
  assert.match(SCAN, /- SEO\.md：这次改了/);
});

test('seo-scan: allowed-tools has what the gate uses without Claude-only tool names', () => {
  const tools = frontmatterField(SCAN, 'allowed-tools');
  for (const t of ['Edit', 'Bash(dyna seo:*)', 'mcp__openseo__find_serp_competitors']) {
    assert.ok(tools.includes(t), `allowed-tools lacks ${t}`);
  }
  assert.ok(!tools.includes('Agent') && !tools.includes('PushNotification'), 'allowed-tools omits Claude-only Agent / PushNotification');
  assert.ok(!tools.includes('mcp__plugin_'), 'allowed-tools names no plugin-named OpenSEO tool');
});

test('seo-setup: writes 无 for blank answers', () => {
  assert.match(section(SETUP, '5\\. 写 `SEO\\.md` 并校验'), /人确认不要的键写 `无`/);
});

test('page-optimizer and keyword-clustering: 无 reads as no brand terms', () => {
  for (const [name, doc] of [['page-optimizer', PAGE_OPTIMIZER], ['keyword-clustering', CLUSTERING]]) {
    assert.match(doc, /没写品牌词，或写的是 `无`（人确认过没有）：不排除/, name);
  }
});

test('findings.md: assumptions also carries a missing project fact and the part left uncollected', () => {
  assert.match(FINDINGS, /缺的项目信息不推断着用，写清缺什么、哪部分因此没做/);
});

test('seo-scan: the gate writes 无 into the project-context section when the human says it is not needed', () => {
  const g = GATE;
  assert.match(g, /项目上下文的项[^\n]*update_project_context[^\n]*人说不需要的[^\n]*写 `无`/);
  assert.match(g, /不需要/, 'the question tells the human they may say 不需要');
});

test('project-context.md: a section that is not needed is written as 无', () => {
  assert.match(PROJECT_CONTEXT, /人确认不需要的节整节写 `无`/);
});
