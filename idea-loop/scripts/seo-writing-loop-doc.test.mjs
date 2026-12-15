/**
 * Pins what makes "seo-writing revises a draft until it is clean" true in the docs: the loop step in SKILL.md
 * (lint → cold-read judge → fix → back to lint, the stop condition, the three-round cap, the handback
 * fields), the judge's rubric reference (13 dimensions, local / premise, a score under 4 carries a finding,
 * anti-Goodhart, no per-category bars), where a `premise` goes, that cover / og are called after the loop and not again inside it, and that
 * the SEO.md keys the loop reads (lint 配置 / 补充 lint / 第二评委) exist in the format doc and the parser —
 * and that writing 无 for the last two skips them, not stops the loop. Also: the write-judge's input carries the type and the
 * `dyna seo writing map` output and not the project's failure-case file, the loop runs lint with `--seo-md` and `map`
 * before the judges, the second judge gets a sixth argument (the type), each auto-fixed `local` is handed back one by one,
 * and the rubric says scores are a trend, not a stop signal.
 *
 * SEO_DOCS_ROOT points the test at another copy of the plugin (e.g. the text before the change), to see it
 * fail there first.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseSeoMd } from './dyna-seo-parse.mjs';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const readIf = (...p) => (existsSync(path(...p)) ? readFileSync(path(...p), 'utf8') : '');

const WRITING_DIR = ['skills', 'seo', 'seo-writing'];
const SKILL_FILE = readIf(...WRITING_DIR, 'SKILL.md');
const SKILL = SKILL_FILE.split(/^---\s*$/m).slice(2).join('---');
const RUBRIC = readIf(...WRITING_DIR, 'references', 'judge-rubric.md');
const LOOP = readIf(...WRITING_DIR, 'references', 'revision-loop.md');
const COMPARISON = readIf(...WRITING_DIR, 'references', 'comparison.md');
const FORMAT = readIf('skills', 'engineering', 'setup', 'references', 'seo', 'seo-md.md');
const ISSUE_SESSION = readIf('skills', 'engineering', 'issue-session', 'SKILL.md');

/** The body of `## <heading prefix>…` (up to the next `## ` heading), or '' when the heading is missing. */
function section(doc, headingStart) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${headingStart}`));
  if (start < 0) return '';
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

const STEP = section(SKILL, '5. 改稿循环');
const HANDBACK = section(SKILL, '6. 检查，交回');

test('SKILL.md: a loop step sits between 写 and 检查，交回, for 按 brief 写 only', () => {
  assert.ok(STEP, 'a step 「5. 改稿循环」 exists');
  assert.ok(SKILL.indexOf('## 4. 写') < SKILL.indexOf('## 5. 改稿循环') && SKILL.indexOf('## 5. 改稿循环') < SKILL.indexOf('## 6. 检查，交回'));
  assert.match(SKILL, /^## 5\. 改稿循环（只有按 brief 写走这步）$/m);
});

test('SKILL.md: the step runs lint → judge → fix → back to lint, with the stop condition and the three-round cap', () => {
  assert.match(STEP, /每轮：跑 lint（通用写作 lint 带「写作」节的 `lintConfig`，再跑 `extraLint`）/);
  assert.match(STEP, /起写作评委子代理，按 \[`references\/judge-rubric\.md`\]\(references\/judge-rubric\.md\)/);
  assert.match(STEP, /配了 `secondJudge` 就一起打/);
  assert.match(STEP, /`local` 问题自己改，回到 lint/);
  assert.match(STEP, /lint 一条问题没有、写作评委没有 `local` 问题，就是干净，结束/);
  assert.match(STEP, /最多三轮，三轮后没干净的写进交回的「没干净的」/);
  assert.match(STEP, /托管时中间不停/);
});

test('SKILL.md: 无 or an empty extraLint / secondJudge skips that one, the loop runs as usual', () => {
  assert.match(STEP, /`extraLint`、`secondJudge` 写 `无` 或没写，这一样跳过，循环照常跑/);
  // the parser agrees: 无 and a missing key both read as no value, so the skip is decidable
  const s = parseSeoMd('## 写作\n- 补充 lint：无\n- 第二评委：无\n');
  assert.equal(s.writing.extraLint, null);
  assert.equal(s.writing.secondJudge, null);
  assert.equal(parseSeoMd('## 写作\n- 文风：`a.md`\n').writing.secondJudge, null);
  assert.match(LOOP, /值是 `null`（没写，或写了 `无`）就当没有：这一样跳过，循环照常跑/);
});

test('SKILL.md: a premise is not fixed by the writer, and goes back to triage through the issue session', () => {
  assert.match(STEP, /写作评委报出 `premise`（改它要动论点、章节或事实断言）：不自己改/);
  assert.match(STEP, /写作评委原话进交回的 `premise` 一节/);
  assert.match(STEP, /references\/revision-loop\.md` 的「`premise`」/);
  // the reference it points at carries the hand-off to triage; the phrase it points at is the one issue-session actually has
  assert.ok(ISSUE_SESSION.includes('起草中冒出了要人定的'), 'issue-session has the 「起草中冒出了要人定的」 clause');
  assert.match(ISSUE_SESSION, /issues set <docs> triage/);
  const p = LOOP.split('\n## ').find((b) => b.startsWith('`premise`')) ?? '';
  assert.match(p, /写作评委的原话/);
  assert.match(p, /已写的提交并 push/);
  assert.match(p, /把 issue 翻回 triage，评论写要人定什么、分支名，并放写作评委原话/);
  assert.match(p, /起草中冒出了要人定的/);
});

test('SKILL.md: cover and og are called once, after the loop, not again inside it (the images are made from the final title and thesis, so nothing goes stale)', () => {
  assert.match(STEP, /循环结束（干净，或三轮到顶，且没有 `premise`）后，调 `idea-loop:cover`、`idea-loop:og` 出图/);
  assert.doesNotMatch(STEP, /重出图|出图跟着变/);
  for (const slug of ['cover', 'og']) {
    assert.ok(existsSync(path('skills', 'seo', slug, 'SKILL.md')), `skill ${slug} exists`);
    assert.match(readIf('skills', 'seo', slug, 'SKILL.md'), new RegExp(`^name: ${slug}$`, 'm'));
  }
  assert.doesNotMatch(LOOP, /出图跟着变|idea-loop:cover|idea-loop:og/);
});

test('SKILL.md: the handback gains lint 结果, 写作评委轮次, 没干净的 (and premise), each defined in the loop reference', () => {
  for (const field of ['lint 结果', '写作评委轮次', '没干净的']) {
    assert.ok(HANDBACK.includes(field), `${field} is in the handback`);
    assert.match(LOOP.split('## 交回里多的四项')[1] ?? '', new RegExp(`\\*\\*${field}\\*\\*`), `${field} is defined in the loop reference`);
  }
  assert.ok(HANDBACK.includes('`premise`'));
});

test('SKILL.md: the files it points at exist', () => {
  assert.ok(SKILL.length > 0, 'SKILL.md body is empty');
  for (const f of ['judge-rubric.md', 'revision-loop.md', 'brief.md', 'article-fields.md']) assert.ok(existsSync(path(...WRITING_DIR, 'references', f)), f);
  assert.match(LOOP, /`dyna seo writing lint \[--config=<项目目录>\/<lintConfig>\]/);
  assert.doesNotMatch(LOOP, /\.mjs" |`S\//, 'the loop still runs a plugin script');
});

test('the keys the loop reads exist in the SEO.md format doc and in the parser', () => {
  const read = { lintConfig: 'lint 配置', extraLint: '补充 lint', secondJudge: '第二评委' };
  const template = (FORMAT.match(/```markdown([\s\S]*?)```/) ?? [])[1] ?? '';
  const parsed = parseSeoMd(template);
  const row = FORMAT.split('\n').find((l) => l.startsWith('| 写作 |')) ?? '';
  for (const [key, name] of Object.entries(read)) {
    assert.ok(STEP.includes(`\`${key}\``) || LOOP.includes(`\`${key}\``), `the loop uses ${key}`);
    assert.ok(FORMAT.includes(`- ${name}：`), `the format doc's template has 「${name}」`);
    assert.ok(row.includes(name), `the 每节读的人 row of 写作 has 「${name}」`);
    assert.equal(parsed.confirmed[key], true, `the parser reads ${key} from the template`);
  }
  assert.match(row, /`seo-writing`（改稿循环读 lint 配置、补充 lint、第二评委）/);
  // every `writing.<key>` the loop names is a key the parser returns
  for (const [, key] of (LOOP + STEP).matchAll(/`(lintConfig|extraLint|secondJudge|voice|failures|typeField|typeMap)`/g)) {
    assert.ok(key in parseSeoMd('').writing, `${key} is a key of writing`);
  }
});

test('judge-rubric.md: 13 dimensions, 11 general and two that follow the 文章模式 / 中文版, with local / premise', () => {
  assert.ok(RUBRIC, 'the rubric reference exists');
  const dims = ['hook', 'thesis', 'arc', 'step_granularity', 'specificity', 'voice_register', 'human_warmth', 'native_zh',
    'information_gain', 'quotable_units', 'visual_argument', 'visual_clarity', 'emphasis_economy'];
  for (const [i, d] of dims.entries()) assert.match(RUBRIC, new RegExp(`^${i + 1}\\. \\*\\*${d}\\*\\*`, 'm'), d);
  assert.match(RUBRIC, /\*\*voice_register\*\*（随文章模式变）/);
  assert.match(RUBRIC, /\*\*native_zh\*\*（只评中文版/);
  assert.match(RUBRIC, /- `local`：/);
  assert.match(RUBRIC, /- `premise`：/);
  assert.match(RUBRIC, /拿不准就标 `premise`/);
  assert.match(RUBRIC, /`scope` 向上继承/);
});

test('judge-rubric.md: a score under 4 carries a finding, anti-Goodhart, a cold reader', () => {
  assert.match(RUBRIC, /低于 4 分必须带至少一条 finding/);
  assert.match(RUBRIC, /## 防刷分（anti-Goodhart）/);
  assert.match(RUBRIC, /冷读者/);
  assert.match(RUBRIC, /不给写作评委 brief、不给作者的话/);
});

test('judge-rubric.md: per-category bars are the project\'s, pointed at from the writing section, not in the plugin', () => {
  assert.match(RUBRIC, /按类型调的分数线，以它为准/);
  assert.doesNotMatch(RUBRIC, /RESEARCH|DATA STUDY|PRODUCT GUIDE|STORY\b|TIPS\b|Per-category/);
});

/** The rubric's 「给写作评委的输入」 paragraph. */
const JUDGE_INPUT = section(RUBRIC, '给写作评委的输入');

test('judge-rubric.md: the write-judge\'s input carries the type and the map output, and the project\'s failure-case file is not in it', () => {
  assert.ok(JUDGE_INPUT, 'the input section exists');
  assert.match(JUDGE_INPUT, /类型（对比与研究 \/ 数据研究 \/ 故事 \/ 教程）/);
  assert.match(JUDGE_INPUT, /`dyna seo writing map` 对这一版稿件的输出文件路径/);
  assert.match(JUDGE_INPUT, /项目的文风文件路径/);
  assert.doesNotMatch(JUDGE_INPUT, /失败案例/);
  assert.doesNotMatch(RUBRIC, /失败案例/, 'the rubric never hands the failure cases to the write-judge');
  // the writer still reads them
  assert.match(SKILL_FILE, /`failures`（失败案例文件）/);
});

test('judge-rubric.md: the counts come from map, and emphasis_economy reads its format distribution', () => {
  assert.match(section(RUBRIC, '不评 lint 已经量过的'), /每节词数、站内链接数、格式分布由 `map` 的输出给，写作评委报这些数时照抄它/);
  assert.match(RUBRIC, /13\. \*\*emphasis_economy\*\*：先读 `map` 输出的 `format`/);
});

test('judge-rubric.md: 对照范文 — the project\'s exemplar per type is the ruler for hook / thesis / voice_register / human_warmth, with a fallback', () => {
  const s = section(RUBRIC, '对照范文');
  assert.ok(s, 'a section 「对照范文」 exists');
  for (const d of ['hook', 'thesis', 'voice_register', 'human_warmth']) assert.ok(s.includes(`\`${d}\``), d);
  assert.match(s, /文风文件给这篇的类型配了范文（每篇写着学什么、链接）/);
  assert.match(s, /finding 里点名差在哪/);
  assert.match(s, /这个类型没配范文，按下面维度的线打/);
});

test('judge-rubric.md: scores are a trend for the human; only findings decide whether the loop stops', () => {
  const s = section(RUBRIC, '分数怎么用');
  assert.ok(s, 'a section 「分数怎么用」 exists');
  assert.match(s, /分数只给人看趋势/);
  assert.match(s, /改稿循环停不停，只看有没有要改的 finding/);
  assert.match(s, /分数不求平均/);
  // the loop's 干净 does not read a score
  assert.match(LOOP, /分数不进这条判断/);
});

test('revision-loop.md: lint runs with --seo-md, and the plugin asks for a dyna that has it and map', () => {
  assert.match(LOOP, /dyna seo writing lint \[--config=<项目目录>\/<lintConfig>\] --seo-md=<项目目录>\/SEO\.md </);
  assert.match(LOOP, /`skipped` 列出取不到类型的文件和原因，不是问题，不影响退出码/);
  const lower = readIf('dyna-version').match(/>=(\d+)\.(\d+)\.(\d+)/);
  assert.ok(lower, 'dyna-version has a lower bound');
  const [maj, min, pat] = lower.slice(1).map(Number);
  assert.ok(maj > 0 || min > 0 || pat >= 36, `the lower bound ${lower[0]} is at least 0.0.36 (--seo-md and map)`);
});

/** A `### n. title` step of the loop reference, up to the next step or `## ` heading. */
const step = (title) => (LOOP.split(/^### /m).find((b) => b.startsWith(title)) ?? '').split(/^## /m)[0];

test('revision-loop.md: map runs for every language version before the judges start, and its output path goes to them', () => {
  const judge = step('2. 写作评委');
  assert.ok(judge, 'the judge step exists');
  assert.match(judge, /起写作评委前，对每个语言版本各跑一次 `dyna seo writing map \[--site=<域名>\] <该语言版本文件>`/);
  assert.match(judge, /输出写进 `\.tmp\/seo-writing\/<slug>\/map\.<语言>\.json`/);
  assert.ok(judge.indexOf('dyna seo writing map') < judge.indexOf('起一个**新的**子代理'), 'map comes before the judges are started');
  assert.match(judge, /`map` 输出给该语言版本那份的文件路径/);
  assert.match(judge, /类型的来源同 SKILL\.md 第 2 步/);
});

test('revision-loop.md: the second judge command takes a sixth argument, the type, after the original five', () => {
  const second = step('3. 第二评委');
  assert.match(second, /依次接上六个参数：稿件文件路径、评分表绝对路径、目标词、文章模式、语言、类型/);
  assert.doesNotMatch(second, /五个参数/);
});

test('revision-loop.md: every `local` the judge reported has its own handed-back entry (position, before, after), the counts are checked, and it is in the completion condition', () => {
  const tail = LOOP.split('## 交回里多的四项')[1] ?? '';
  assert.match(tail, /\*\*自动改了的 `local`\*\*：写作评委每报一条 `local`，这里就有一条，不合并、不省略/);
  assert.match(tail, /一处改动解决几条，几条各写一条，每条自带改前、改后：同一段原文几条共用，就在每条里各抄一遍，不分组共用一份，不写「同上」「见上」「原来是……」这类转述；删掉的写「（删除）」/);
  assert.match(tail, /`第 <轮> 轮 \| <写作评委或第二评委> \| <dimension> \| 位置：<引原文能找到的那一段> \| 改前：<原文> \| 改后：<原文>`/);
  assert.match(tail, /`写作评委共报 <a> 条 `local`，列出 <b> 条（自动改 <c>，没改掉 <d>）`/);
  assert.match(tail, /a 等于 b，c 加 d 等于 b/);
  assert.match(tail, /交回里说「改了几条」，几条取 c/);
  assert.match(tail, /分数只当趋势附上，不写平均/);
  assert.match(tail, /`自动改了一处 local：<位置> \| 子代理读稿 \| 改前：<原文>；改后：<原文>`/);
  const done = (tail.match(/^完成条件：.*$/m) ?? [''])[0];
  assert.match(done, /写作评委报的每条 `local` 各有一条自动改了的记录（位置、改前、改后），a 等于 b/);
  assert.match(done, /每条自动改了的 `local` 各有一行/);
  assert.match(STEP, /完成条件：[^\n]*每条 `local` 各有一条（位置、改前、改后）/);
});

test('comparison.md: counts of words and links per section come from `dyna seo writing map`, not from a guess', () => {
  assert.match(COMPARISON, /字数和链接数用 `dyna seo writing map <各语言版本文件>` 数/);
});

test('revision-loop.md: the caller turns the three handback items into verified rows, so they reach the PR description', () => {
  const tail = LOOP.split('## 交回里多的四项')[1] ?? '';
  // who does it, and why this column
  assert.match(tail, /调用方（执行方）把这四项写进它自己交回的 `verified`/);
  assert.match(tail, /这一栏进 PR 描述/);
  // lint 结果 and 写作评委轮次: one verified row each
  assert.match(tail, /lint 结果、写作评委轮次各写一行/);
  // 没干净的: one 没验成 row per item, handed to the human through the PR
  assert.match(tail, /没干净的逐条写成「没验成」行/);
  assert.match(tail, /\| 没验成：<为什么没改掉> \| 人（pr-review 照 PR 描述看）/);
  // the row shape and the route to the PR it relies on are the ones the implementer and implement docs actually have
  const handback = readIf('skills', 'engineering', 'implement', 'references', 'handback.md');
  assert.ok(handback.includes('<该验而没验成的> | 没验成：<为什么> | <谁补：后续工单 / PR 交付验收 / 人>'), 'implementer handback has the 没验成 row shape');
  assert.match(readIf('skills', 'engineering', 'implement', 'SKILL.md'), /\| `verified` \| PR 描述 \|/);
});

test('revision-loop.md: the completion condition reads the same for a dirty and an all-clean draft', () => {
  const tail = LOOP.split('## 交回里多的四项')[1] ?? '';
  const done = (tail.match(/^完成条件：.*$/m) ?? [''])[0];
  // the two rows that always exist
  assert.match(done, /lint 结果、写作评委轮次各有一行 `verified`/);
  // the 没验成 rows exist per unfinished item, and an all-clean draft has none
  assert.match(done, /没干净的每条各有一行「没验成」/);
  assert.match(done, /全干净时没有这类行/);
  // the old wording counted the third item as always having a verified row
  assert.doesNotMatch(done, /三项各有对应的/);
});
