/**
 * Pins where the general writing rules of `seo-writing` live now that a project's own blog skill no longer
 * carries them: the writing-details reference (`style.md`) and the SKILL.md step that points at it, the layered
 * way to write numbers (data-study), the comparison reference's single staleness period (2 months, read by the
 * page-optimizer agent instead of a number of its own), the per-type opening exceptions and the data-study
 * threshold, the brief's premise check / unanswered list / analysis-mode three questions, the pre-handoff
 * checks, the post-launch pointers, and the rule-change reference. A doc test: it sees that the sentence and
 * the pointer are there, not whether an agent follows them (the goal cases in evals/retro/cases do that).
 *
 * SEO_DOCS_ROOT points the test at another copy of the plugin (e.g. the text before the change), to see it
 * fail there first.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const readIf = (...p) => (existsSync(path(...p)) ? readFileSync(path(...p), 'utf8') : '');

const W = ['skills', 'seo', 'seo-writing'];
const SKILL_FILE = readIf(...W, 'SKILL.md');
const SKILL = SKILL_FILE.split(/^---\s*$/m).slice(2).join('---');
const ref = (name) => readIf(...W, 'references', `${name}.md`);
const STYLE = ref('style');
const DATA = ref('data-study');
const COMPARISON = ref('comparison');
const STORY = ref('story');
const BRIEF = ref('brief');
const CHECKS = ref('checks');
const PLATFORMS = ref('platforms');
const RULE_CHANGES = ref('rule-changes');
const PAGE_OPTIMIZER = readIf('agents', 'page-optimizer.md');

/** The body of `## <heading prefix>…` (up to the next `## ` heading), or '' when the heading is missing. */
function section(doc, headingStart) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${headingStart}`));
  if (start < 0) return '';
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

function markdownFiles(dir) {
  if (!existsSync(dir)) return [];
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) return name === 'evals' ? [] : markdownFiles(p);
    return name.endsWith('.md') ? [p] : [];
  });
}

test('SKILL.md: the main text stays within the length it had before this change (4489 characters, counted as AGENTS.md does)', () => {
  assert.ok(SKILL.length > 0, 'seo-writing/SKILL.md has a body');
  assert.ok(Array.from(SKILL).length <= 4489, `body is ${Array.from(SKILL).length} characters`);
});

test('SKILL.md step 4: points at the writing details to read before writing or polishing, and the completion condition names each group', () => {
  const step = section(SKILL, '4. 写');
  assert.match(step, /\[`references\/style\.md`\]\(references\/style\.md\)/);
  assert.match(step, /写和润色前读完/);
  assert.match(step, /完成条件：.*写作细则每一组都对过/);
  // the entries that moved are in the reference, not twice
  assert.doesNotMatch(step, /^- \*\*标题\*\*/m);
  assert.doesNotMatch(step, /^- \*\*FAQ\*\*/m);
  assert.doesNotMatch(step, /^- \*\*图\*\*/m);
});

test('SKILL.md step 4: the opening yields to a type reference that says otherwise; the data-study row names its threshold', () => {
  assert.match(section(SKILL, '4. 写'), /\*\*开头\*\*：[^\n]*类型参考另有说法的，以它为准/);
  assert.match(section(SKILL, '2. 定类型'), /\| 数据研究 \| 写明样本量、时间段、排除口径的统计；拆单个样本的归教程 \|/);
});

test('SKILL.md: 规则分两层 points at rule-changes.md, read only when the person changes writing rules or lint config', () => {
  const layers = section(SKILL, '规则分两层');
  assert.match(layers, /\[`references\/rule-changes\.md`\]\(references\/rule-changes\.md\)/);
  assert.match(layers, /改写作规则或 lint 配置/);
  assert.ok(RULE_CHANGES, 'rule-changes.md exists');
});

test('style.md: every group of step 4 has a place, and the project style file wins over the reference numbers', () => {
  for (const g of ['模式与篇幅', '标题', '段落与句子', '中文', '图', 'FAQ', '标记与数字排版', '润色旧稿']) {
    assert.ok(section(STYLE, g), `style.md has the group 「${g}」`);
  }
  assert.match(STYLE, /项目的文风文件另有说法时以项目为准/);
});

// 盘点行号 → a phrase that only that rule's text has, and the group it lands in
const ROWS = [
  ['2', '模式与篇幅', /分析 1500–2500 词，方法 2500–3500 词/],
  ['2 (drift)', '模式与篇幅', /这是两篇：拆开/],
  ['6', '段落与句子', /不嵌套三层/],
  ['7', '段落与句子', /先写通则，再给例子/],
  ['8', '段落与句子', /句子带主语/],
  ['9', '模式与篇幅', /分析的每一节用一条原则收束/],
  ['11', '中文', /单句不超过 25 字；一句里「的」不超过 3 个/],
  ['12', '段落与句子', /名词链[\s\S]*冒号或分号[\s\S]*名词短语[\s\S]*朗读/],
  ['14', '标题', /标准叫法[\s\S]*名词短语/],
  ['15', '标题', /不加品牌后缀；社交分享用的标题可以跟搜索标题不同/],
  ['16', '标题', /H1[^\n]*问题[^\n]*深度对称/],
  ['17', '段落与句子', /拖拽、点击还是键入/],
  ['18', '图', /替代了同样内容的表，就删掉那张表/],
  ['19', '图', /英文约 60 字符，中文约 25 字[\s\S]*只取自本文或图本身/],
  ['21', '图', /源文件一并改了，重新导出/],
  ['22', 'FAQ', /分析 3–5 条，方法 5–7 条/],
  ['23', '模式与篇幅', /非同质闸[^\n]*分析稿必须带自有数据/],
  ['29', '模式与篇幅', /轻型的实务贴[^\n]*600–1200 词/],
  ['31', '模式与篇幅', /权威第三方的标准作骨架/],
  ['32', '模式与篇幅', /二手榜单/],
  ['33', '标记与数字排版', /一种意图一种标记/],
  ['34', '标记与数字排版', /`<br>`/],
  ['71', '润色旧稿', /先以目标读者的眼光冷读一遍，列一张问题清单，再动结构/],
];
for (const [row, group, re] of ROWS) {
  test(`style.md: inventory row #${row} has its place under 「${group}」`, () => {
    assert.match(section(STYLE, group), re);
  });
}

test('style.md: the word counts and the FAQ counts are references for a project that has none', () => {
  assert.match(STYLE, /篇幅参考\*\*（项目没规定时）/);
  assert.match(STYLE, /条数参考（项目没规定时）/);
});

test('style.md: the numbers line points at data-study and does not copy the layering', () => {
  assert.match(section(STYLE, '标记与数字排版'), /\[`data-study\.md`\]\(data-study\.md\)「数字分层」/);
  assert.doesNotMatch(STYLE, /±2–3/);
});

test('data-study.md: numbers are layered; the old one-exact-number wording is gone and the sensitive-total rule stays and agrees', () => {
  assert.doesNotMatch(DATA, /不四舍五入/);
  assert.doesNotMatch(DATA, /要么写准确的数/);
  assert.doesNotMatch(DATA, /给出分子和分母/);
  const layer = section(DATA, '数字分层');
  assert.match(layer, /最多 1–2 个关键数字/);
  assert.match(layer, /分子分母放进图表、表格、图的 alt 和方法说明/);
  assert.match(layer, /10%–90% 之间的百分比取整/);
  assert.match(layer, /接近三分之一（31%）/);
  assert.match(layer, /±2–3 个百分点/);
  assert.match(layer, /48% 写「不到一半」，不写「一半」/);
  assert.match(layer, /不写「多数」「过半」/);
  assert.match(layer, /GB\/T 15835/);
  assert.match(DATA, /数字只来自查询或引用，不编造/);
  assert.match(section(DATA, '商业敏感的绝对量'), /不暴露分母的绝对值/);
  assert.match(layer, /商业敏感的绝对量/);
});

test('data-study.md and story.md: the opening may start with a scene or the finding, the thesis in the second paragraph', () => {
  assert.match(section(DATA, '反直觉的钩子'), /先写一段具体的场景，或直接写这个发现，第二段再亮论点/);
  assert.match(section(DATA, '反直觉的钩子'), /钩子必须锚在本文自己查出的那个数字上/);
  assert.match(section(STORY, '结构'), /先写一段具体的场景[^\n]*第二段亮出论点/);
});

test('comparison.md: one staleness period of 2 months, and no 90-day period for comparison articles anywhere in the plugin', () => {
  assert.match(COMPARISON, /超过 2 个月没重新核实的，当作未核实/);
  assert.doesNotMatch(COMPARISON, /90 天/);
  const hits = [];
  for (const file of markdownFiles(root)) {
    readFileSync(file, 'utf8').split('\n').forEach((line, i) => {
      if (/90 天/.test(line) && /核实|对比|超期|过期|stale-comparison/.test(line)) hits.push(`${file}:${i + 1}`);
    });
  }
  assert.deepEqual(hits, [], 'no comparison staleness period of 90 days is left');
});

test('page-optimizer: the stale-comparison scan reads the period from the comparison reference (through the seo-writing skill, named in full) and writes no number of its own', () => {
  const line = PAGE_OPTIMIZER.split('\n').find((l) => l.includes('stale-comparison')) ?? '';
  // an agent may not read another skill's references by path (skill-private-references.test.mjs), so it goes through the skill
  assert.match(line, /Skill 工具调 `idea-loop:seo-writing`[^）]*「对比与研究」/);
  // naming the skill in full means the agent reaches every runtime capability that skill mentions, so the definition says how to fetch them (session-inject-doc.test.mjs)
  assert.match(PAGE_OPTIMIZER, /dyna runtime show <能力>/);
  assert.doesNotMatch(line, /\d+\s*天/);
  // the outreach re-contact interval is another thing and stays
  assert.match(readIf('agents', 'backlink-analyst.md'), /超过 90 天/);
});

test('comparison.md: the rival-strengths paragraph, the one-line interest statement, the closing trade-off, and the three exemplar links', () => {
  const who = section(COMPARISON, '讲清各自适合谁');
  assert.match(who, /对方的强项和「谁该选他们」单设一段\*\*，具体到人群和场景/);
  assert.match(who, /开头一句话摊开利益关系\*\*/);
  assert.match(who, /不用「Disclosure:」那样的免责框/);
  assert.match(who, /「我们为什么没那样做」/);
  assert.match(who, /不可兼得的取舍/);
  const exemplars = section(COMPARISON, '范文');
  assert.match(exemplars, /\]\(https:\/\/posthog\.com\/compare\/posthog-vs-sentry\)/);
  assert.match(exemplars, /\]\(https:\/\/plausible\.io\/vs-google-analytics\)/);
  assert.match(exemplars, /\]\(https:\/\/vercel\.com\/blog\/the-best-workflow-engine-is-a-programming-language\)/);
});

test('brief.md: premise check and unanswered list sit in the completion conditions; analysis mode has its three questions', () => {
  const look = section(BRIEF, '3. 看前 10 名');
  assert.match(look, /\*\*前提核查\*\*/);
  assert.match(look, /完成条件：[^\n]*被推翻的断言逐条列出，没有写「无」/);
  const judge = section(BRIEF, '4. 判意图');
  assert.match(judge, /\*\*分析模式的三问\*\*/);
  assert.match(judge, /头条发现[\s\S]*前 10 名[\s\S]*并列主张/);
  assert.match(judge, /\*\*未答清单\*\*/);
  assert.match(judge, /完成条件：[^\n]*未答清单每条有答案，或写明查不到和原因/);
  assert.match(BRIEF, /#### 前提核查/);
  assert.match(BRIEF, /#### 未答清单/);
});

test('checks.md: before handing to a person — local preview, images in the real container, every language address 200, one handoff', () => {
  const sec = section(CHECKS, '交给人之前');
  assert.match(sec, /本地预览/);
  assert.match(sec, /真实宽度下看一遍/);
  assert.match(sec, /每个语言版本的地址逐个请求，都返回 200/);
  assert.match(sec, /终稿和图一次交给人/);
  assert.match(sec, /完成条件：/);
  assert.match(section(SKILL, '6. 检查，交回'), /完成条件：[^\n]*「交给人之前」/);
});

test('platforms.md: after launch, validate the schema live; AI citation and real reading are pointers to seo-scan and seo-geo', () => {
  const sec = section(PLATFORMS, '上线之后');
  assert.match(sec, /结构化数据测试/);
  assert.match(sec, /`seo-scan` 的效果报告/);
  assert.match(sec, /`seo-geo`/);
});

test('rule-changes.md: four gates in order — a real incident, the cheapest layer, replay over all published articles, a person agrees', () => {
  const heads = RULE_CHANGES.split('\n').filter((l) => /^## \d\./.test(l));
  assert.deepEqual(heads.map((h) => h.replace(/^## \d\. /, '')), ['归因到一次真实事故', '放进最便宜的一层', '对全部已发文章回放', '改标准要人点头']);
  assert.match(section(RULE_CHANGES, '2. 放进最便宜的一层'), /lint[^\n]*写成 lint 检查[^\n]*不写成文字/);
  assert.match(section(RULE_CHANGES, '3. 对全部已发文章回放'), /用旧规则和新规则各把全部已发文章过一遍/);
  assert.match(section(RULE_CHANGES, '4. 改标准要人点头'), /人点头之前不合入/);
});
