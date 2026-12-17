/**
 * Tripwire — `design-overall` is the one design entry. It runs in two phases, the intent
 * grill (the human is there, each round waits) and the polishing loop (nobody waits, the score and the judge's direction
 * opinion stop it), and whenever it stops for the human it shows the blocks to look at and the decisions in the conversation,
 * with the canvas file for the whole view: no page is published and no server is started.
 *
 * The behaviour is skill and agent text, so this reads the text. It catches what it must not say (the ledger,
 * the human answering every round by number, the change set, going back to `uiux-imagine`) and what it must say going
 * missing (the two sections, the four stop conditions and the three ways back, showing the human in the conversation, the intent file as the designer's and imaginer's single source). It cannot see whether an executor follows
 * them: the goal cases `refine-merge-*` do.
 *
 * The entry is a skeleton (`SKILL.md`: roles, start, which phase, each phase's done-condition, the sign-off, after the
 * freeze) and one reference per phase (`phase-one.md`, `phase-two.md` with the stop table, `phase-three.md`); the
 * sentences of a phase are read in its reference, and the skeleton is checked to hold none of them.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const refineDir = join(pluginRoot, 'skills', 'design-overall');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const ref = (name) => read('skills', 'design-overall', 'references', name);
const frontOf = (text) => text.split(/^---$/m)[1];
const bodyOf = (text) => text.split(/^---$/m).slice(2).join('---');
const sectionOf = (text, title) => {
  const at = text.indexOf(`\n## ${title}`);
  assert.ok(at >= 0, `no "## ${title}" section`);
  const rest = text.slice(at + 1);
  const next = rest.indexOf('\n## ', 3);
  return next < 0 ? rest : rest.slice(0, next);
};

const skill = read('skills', 'design-overall', 'SKILL.md');
const body = bodyOf(skill);
const drawing = ref('drawing.md');
const imaginer = read('agents', 'uiux-imaginer.md');
const sync = ref('design-change.md');

function markdownUnder(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? markdownUnder(p) : name.endsWith('.md') ? [p] : [];
  });
}
const refineFiles = markdownUnder(refineDir);
const refineText = refineFiles.map((f) => readFileSync(f, 'utf8')).join('\n');

test('design-overall can be called by the model, and its description only routes', () => {
  const front = frontOf(skill);
  assert.doesNotMatch(front, /disable-model-invocation/);
  const description = front.match(/^description: (.*)$/m)[1];
  assert.match(description, /设计一块界面/);
  assert.match(description, /从意图/);
  assert.ok(description.length < 60, `the description is a routing line, not a flow: ${description}`);
});

test('the body has an 阶段一 and an 阶段二 section, and the sign-off after them', () => {
  const titles = [...body.matchAll(/^## (.*)$/gm)].map((m) => m[1]);
  const one = titles.findIndex((t) => t.startsWith('阶段一'));
  const two = titles.findIndex((t) => t.startsWith('阶段二'));
  assert.ok(one >= 0 && two > one, `sections: ${titles.join(' / ')}`);
  assert.ok(titles.indexOf('签字') > two);
});

test('阶段一: every round waits for the human, points at taste without copying its five steps; the light/dark default follows the site', () => {
  const text = sectionOf(body, '阶段一：意图 grill');
  assert.match(text, /phase-one\.md/, 'the skeleton points at the reference of the phase');
  assert.match(text, /design-studio:taste/, 'phase one points at design-studio:taste');
  assert.match(text, /人说 grill 结束/);
  assert.match(text, /不替人宣布意图定了/);
  const one = ref('phase-one.md');
  assert.match(one, /人在场，每轮等人/);
  assert.match(one, /调 `design-studio:taste`/, 'phase-one.md points at design-studio:taste');
  assert.doesNotMatch(one, /### 1\. 拆|### 2\. 第一轮|### 3\. 猜|### 4\. 逼近|### 5\. 记|五步逼近式提问/, 'phase-one.md does not copy the five steps from taste');
  assert.doesNotMatch(one, /imaginer 的任务「查参考、提问」|任务「更新意图」/, 'old imaginer-asks / updates-intent steps are gone');
  assert.match(one, /个人品味|TASTE\.md/);
  assert.match(one, /## Taste/);
  assert.match(one, /否掉过/);
  for (const step of ['对话内嵌 Prototype 与合入正式画布', '给人看']) assert.match(one, new RegExp(`\\*\\*${step}\\*\\*`), `no step 「${step}」`);
  assert.match(one, /对话内嵌可交互 Prototype[^\n]*DESIGN\.md/);
  assert.match(one, /明暗默认锁站点那一档/);
  assert.match(one, /intent-file\.md[^\n]*「明暗和整体色调」/, 'the light/dark rule is a pointer to its one home');
  assert.doesNotMatch(one, /默认跟站点现有一档/, 'the rule is written in intent-file.md only');
  assert.doesNotMatch(text, /默认跟站点现有一档|锁站点/, "the skeleton does not carry the rule");
  assert.match(one, /语言[^。]*第一批意图/);
  assert.match(ref('intent-file.md'), /排除的意图写进「已排除」/);
});

test('阶段二: the five stop conditions are checkable, the check is written in the phase reference and is not a command', () => {
  const skeleton = sectionOf(body, '阶段二：自动打磨');
  assert.match(skeleton, /phase-two\.md/, 'the skeleton points at the reference of the phase');
  assert.match(skeleton, /不来找人/);
  const text = ref('phase-two.md');
  assert.match(text, /判停写在这里，不做成命令/);
  assert.match(text, /\| 方向 \|[^\n]*`direction` 不空[^\n]*立刻停[^\n]*会话不自己改方向/);
  assert.match(text, /\| 冲突 \|[^\n]*连续两轮[^\n]*决定题/);
  assert.match(text, /\| 分数 \|[^\n]*≥ 8[^\n]*提议签字/);
  assert.match(text, /\| 不涨 \|[^\n]*连续两轮[^\n]*没有超过[^\n]*最高分[^\n]*标出最高分那一版/);
  assert.match(text, /\| 轮数 \|[^\n]*第 8 轮评完[^\n]*标出最高分那一版/);
  assert.match(text, /6 → 7 → 7 → 6，第 4 轮停/);
  assert.match(text, /dyna design critic round/);
  assert.match(text, /不来找人/);
  assert.match(text, /整数 1–10/);
  assert.doesNotMatch(body, /\| 不涨 \|/, 'the stop table is in phase-two.md only');
});

test('阶段二: after it stops the human can sign, pick versions, restart from a version, or raise a new intent question', () => {
  const text = sectionOf(body, '阶段二：自动打磨');
  assert.match(text, /\*\*签字\*\*/);
  assert.match(text, /\*\*挑版本\*\*/);
  assert.match(text, /\*\*「从 v<k> 重来，改 X」\*\*/);
  assert.match(text, /\*\*新的意图问题\*\*[^\n]*回阶段一，只对那一块/);
  const two = ref('phase-two.md');
  assert.match(two, /\*\*挑版本\*\*：[^\n]*按块拼/);
  assert.match(two, /\*\*「从 v<k> 重来，改 X」\*\*：[^\n]*`v<k>\.html` 复制出下一个版号/);
  assert.match(two, /\*\*新的意图问题\*\*：回阶段一，只对那一块/);
  assert.match(drawing, /\*\*重来\*\*：[^\n]*`v<k>`/);
  assert.match(ref('phase-one.md'), /## 回到阶段一/);
});

test('the signature freezes, and the unresolved direction opinions are listed before it', () => {
  assert.match(body, /没有「通过」「瓶颈」/);
  assert.match(body, /人仍签才冻结/);
  assert.match(body, /评委判过 `direction`、意图文件里没有对应条目或「人的决定」/);
});

test('the human is shown the blocks and the decisions in the conversation; no page, no server', () => {
  const show = sectionOf(body, '给人看');
  assert.match(show, /对话里说，不发页面、不起服务器/);
  assert.match(show, /可交互 Prototype 嵌进对话/, 'local details and comparisons use inline interactive prototypes');
  assert.match(show, /DESIGN\.md[^\n]*已有组件/, 'inline prototypes must obey DESIGN.md and existing components');
  assert.match(show, /灰色箭头[^\n]*data-flow-to/, 'formal canvas connects frames with grey Flow arrows');
  assert.match(show, /只保留这一个正式画布标签页/, 'browser keeps only the single formal canvas tab');
  assert.match(show, /旧画布或显示不了的界面，跳过/);
  assert.match(show, /`file:\/\/` 打开最新一版画布文件/);
  assert.match(show, /要人定的写成一道题/);
  assert.match(show, /候选参考（图放在问题旁）/);
  assert.match(show, /意图文件人问才给/);
  assert.ok(!existsSync(join(refineDir, 'references', 'artifact-page.md')));
  assert.match(sectionOf(body, '起步'), /dyna design canvas init/);
  for (const file of [...refineFiles, join(pluginRoot, 'agents', 'uiux-imaginer.md')]) {
    const text = readFileSync(file, 'utf8');
    const where = relative(pluginRoot, file);
    assert.doesNotMatch(text, /127\.0\.0\.1|localhost|静态服务器|预览服务器|预览地址/, `${where}: the canvas is opened from file://, there is no server`);
  }
});

test('no ledger, no every-round answer by number, no change set, nothing that sends the human to another design skill', () => {
  assert.ok(!existsSync(join(refineDir, 'references', 'ledger-and-report.md')));
  for (const file of [...refineFiles, join(pluginRoot, 'agents', 'uiux-imaginer.md')]) {
    const text = readFileSync(file, 'utf8').replace(/没有「通过」「瓶颈」/g, '');
    const where = relative(pluginRoot, file);
    assert.doesNotMatch(text, /ledger/i, `${where}: the ledger is back`);
    assert.doesNotMatch(text, /changeset\.json|改动集/, `${where}: the change set is back`);
    assert.doesNotMatch(text, /uiux-imagine(?!r)|uiux-research|方向说明|交接画布|board\.html|direction-note|调研员/, `${where}: still names the old design skills or their files`);
    assert.doesNotMatch(text, /9 分|瓶颈|停止判定/, `${where}: the old stop table is back`);
    assert.doesNotMatch(text, /人保留|碰到人选定项|冲突项/, `${where}: the pin or conflict-table machinery is back`);
    assert.doesNotMatch(text, /按编号回|每一条都要人回应过/, `${where}: the human answering every opinion by number is back`);
  }
});

test('the references: the canvas, the intent file, each phase, and the restart from the intent file and the versions', () => {
  for (const name of ['canvas.md', 'intent-file.md', 'drawing.md', 'light-track.md', 'design-change.md', 'phase-one.md', 'phase-two.md', 'resume.md', 'freeze.md', 'after-freeze.md', 'reference-lookup.md']) {
    assert.ok(existsSync(join(refineDir, 'references', name)), `no references/${name}`);
  }
  const resume = ref('resume.md');
  assert.match(resume, /^# 中断与恢复/);
  assert.match(resume, /恢复点是意图文件和画布的各个版本/);
  assert.match(ref('after-freeze.md'), /意图文件和画布各版本就是恢复点/);
  assert.match(ref('freeze.md'), /`intent.md` 和 `canvas\/` 其余全部保留/);
  assert.doesNotMatch(refineText, /canvas\/work\/ledger/);
});

test('the intent file reference: its example passes `dyna design intent check`, only the session writes it, and excluded/allowlist formats are documented', () => {
  const text = ref('intent-file.md');
  const example = text.match(/```markdown\n([\s\S]*?)```/)[1];
  const dir = mkdtempSync(join(tmpdir(), 'intent-doc-'));
  try {
    const file = join(dir, 'intent.md');
    writeFileSync(file, example);
    const r = runDyna(['design', 'intent', 'check', file]);
    assert.equal(r.status, 0, `${r.stdout}${r.stderr}`);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
  const who = sectionOf(text, '谁写哪一节');
  const rows = who.split('\n').filter((l) => l.startsWith('|')).slice(2);
  assert.ok(rows.length >= 2, 'who-writes table has rows');
  for (const row of rows) {
    assert.doesNotMatch(row, /imaginer/, `imaginer no longer writes intent.md: ${row}`);
    assert.match(row, /你（设计会话）/, `only the design session writes intent.md: ${row}`);
  }
  for (const dest of ['只这一页', '项目', '个人', '候选']) assert.ok(text.includes(dest), `missing excluded destination: ${dest}`);
  assert.match(text, /放行 <规则 id>/, 'documents allowlist decision format');
});

test('the imaginer is narrowed to finding references, measuring, and extracting pieces: no questions, no intent file, no DESIGN.md draft, no browser ban', () => {
  assert.match(frontOf(imaginer), /^description: .*拆/m);
  const text = bodyOf(imaginer);
  assert.match(text, /intent-file\.md[^\n]*「明暗和整体色调」/, 'points at the one home of the light/dark rule');
  assert.doesNotMatch(text, /默认跟站点现有一档/, 'the rule is written in intent-file.md only');
  assert.doesNotMatch(text, /\*\*更新意图\*\*/, 'imaginer no longer updates intent.md');
  assert.doesNotMatch(text, /\*\*查参考、提问\*\*|再把问题写进交回的消息/, 'imaginer no longer writes questions');
  assert.doesNotMatch(text, /请编排者代办|起草 `DESIGN\.md`/, 'imaginer no longer drafts DESIGN.md');
  assert.doesNotMatch(text, /不起浏览器/, 'imaginer is allowed to run reference measurement tools');
  assert.match(text, /reference-lookup\.md/);
  assert.match(text, /taste\//, 'extracts pieces into taste/ directory');
  assert.match(text, /design-studio:taste[^\n]*「2\. 第一轮」/, 'points at design-studio:taste section 2 for blind-test candidate count and labels');
  assert.doesNotMatch(text, /3–5 个|2–3 个|第 N 题 A \/ B \/ C/, 'blind-test candidate count and label rules live in design-studio:taste only');
  assert.doesNotMatch(text, /随机串|种子|变种板|rounds\.md/, 'the divergent-variants machinery is back');
  assert.doesNotMatch(text, /search_screens|search_flows|search_sections/, 'the lookup lives in the reference, not in the agent');
});

test('the reference lookup puts peers before Mobbin, allows multiple sources and visual extraction, and points to taste/', () => {
  const text = ref('reference-lookup.md');
  assert.match(text, /友商/);
  assert.match(text, /没看到：<哪家、卡在哪>/);
  assert.match(text, /taste\//, 'pieces directory taste/ is documented');
  assert.doesNotMatch(text, /不起浏览器/, 'browser ban removed from reference-lookup.md');
  assert.doesNotMatch(text, /一轮只有一个来源/, 'single-source-per-round ban removed from reference-lookup.md');
  assert.match(text, /\*\*来源如实\*\*/);
  assert.match(text, /真实产品的同类产物/);
  assert.match(text, /## 库：Mobbin/);
  for (const tool of ['search_screens', 'search_flows', 'search_sections']) assert.ok(text.includes(tool), tool);
  assert.match(text, /Mobbin 没连上/);
  assert.match(text, /## 接新库/);
  const elsewhere = [...markdownUnder(join(pluginRoot, 'agents')), ...markdownUnder(join(pluginRoot, 'skills'))]
    .filter((f) => !f.includes('uiux-research') && !f.endsWith('reference-lookup.md'))
    .filter((f) => /search_screens/.test(readFileSync(f, 'utf8')))
    .map((f) => relative(pluginRoot, f));
  assert.deepEqual(elsewhere.filter((f) => f.includes('design-overall') || f.includes('uiux-imaginer')), []);
});

test('light/dark: the rule is written once, in the intent file, with where each role puts the question', () => {
  const text = sectionOf(ref('intent-file.md'), '明暗和整体色调');
  assert.match(text, /默认跟站点现有一档/);
  assert.match(text, /想出相反的，先作为一道问题交给人/);
  for (const place of ['要人判的取舍', '这一轮要人定的']) assert.ok(text.includes(place), place);
  const copies = [...markdownUnder(join(pluginRoot, 'agents')), ...markdownUnder(join(pluginRoot, 'skills'))]
    .filter((f) => !f.endsWith('intent-file.md') && /默认跟站点现有一档/.test(readFileSync(f, 'utf8')))
    .map((f) => relative(pluginRoot, f));
  assert.deepEqual(copies, [], 'the light/dark rule is copied somewhere other than intent-file.md');
});

test('references for products the library does not hold: what to get and when it is done, no fetch command; the imaginer is not tied to one either', () => {
  const lookup = ref('reference-lookup.md');
  const at = lookup.indexOf('库不收的产物');
  assert.ok(at >= 0);
  const bullet = lookup.slice(at, lookup.indexOf('\n\n', at));
  assert.doesNotMatch(bullet, /curl|-fsSL|WebSearch/, `a command is written into the rule: ${bullet}`);
  assert.match(bullet, /真实产品的同类产物/);
  assert.match(bullet, /canvas\/assets\/refs\//);
  assert.match(bullet, /看过[^。]*确认|确认[^。]*看过/);
  assert.doesNotMatch(imaginer, /`curl`/, 'the imaginer boundary names a command');
});

test('drawing reference: the intent file is the only truth, every change answers an intent entry or a judge opinion, no copying from reference images', () => {
  assert.match(drawing, /意图文件是唯一真值/);
  assert.match(drawing, /照意图文字画，不照参考图画/);
  assert.match(drawing, /\*\*对应逐条核对\*\*/);
  assert.match(drawing, /每处改动都对得上一条意图条目或评委意见/);
  assert.match(drawing, /不自行取舍/);
  assert.match(drawing, /`direction` 意见不自己改/);
  assert.match(drawing, /## 交付前自检/);
  assert.match(drawing, /哪里可以没有/);
  assert.match(drawing, /AI tells/);
  assert.match(drawing, /intent-file\.md[^\n]*「明暗和整体色调」/, 'points at the one home of the light/dark rule');
  assert.doesNotMatch(drawing, /默认跟站点现有一档/, 'the rule is written in intent-file.md only');
  assert.match(drawing, /对话内嵌可交互 Prototype[^\n]*DESIGN\.md[^\n]*已有组件/);
  assert.match(drawing, /data-flow-to/);
  assert.doesNotMatch(drawing, /\*\*清 AI tells\*\*|\*\*减法\*\*/);
});

test('self-check changes are written in a self-check note, which the session puts beside the change when it stops', () => {
  assert.match(drawing, /自检说明/);
  assert.match(drawing, /为什么改/);
  assert.match(drawing, /停下时列进「变了什么」/);
  assert.match(sectionOf(ref('phase-two.md'), '停下以后'), /「自检说明」里的理由/);
});

test('design-change reference: the judge gives opinions, the human decides; no stop table', () => {
  assert.match(sync, /评委给意见，人定/);
  assert.doesNotMatch(sync, /停止判定|瓶颈|`通过`/);
  assert.match(sync, /--context/);
});

// Primary end first, other sizes after the sign-off: phase one and two work on one viewport only, and a
// phase three adapts the signed version to the rest, so the sizes stop pulling one design in two directions.
const judge = read('agents', 'ui-master.md');

test('阶段三 comes after the sign-off, and its done-condition is written: the primary shots unchanged, every other viewport judged, the human has seen all frames', () => {
  const titles = [...body.matchAll(/^## (.*)$/gm)].map((m) => m[1]);
  const three = titles.findIndex((t) => t.startsWith('阶段三'));
  assert.ok(three > titles.indexOf('签字'), `sections: ${titles.join(' / ')}`);
  const text = sectionOf(body, titles[three]);
  assert.match(text, /完成条件[^\n]*主端截图与签字时一致/);
  assert.match(text, /完成条件[^\n]*其余[^\n]*视口[^\n]*评过/);
  assert.match(text, /完成条件[^\n]*人看完/);
  assert.match(text, /不改主端就适配不了/);
  assert.match(text, /phase-three\.md/);
  assert.match(sectionOf(body, '签字'), /进阶段三/);
  assert.match(sectionOf(body, '签字'), /只看主端/);
  assert.ok(existsSync(join(refineDir, 'references', 'phase-three.md')));
});

test('the phase-three reference: adapt from the signed version, only reflow and fold, the judge compares with the primary, the primary is never changed by the session', () => {
  const text = ref('phase-three.md');
  assert.match(text, /只许重排、折叠、收起次要内容，内容、层级、token 不改/);
  assert.match(text, /跟主端一致、在本端可用/);
  assert.match(text, /会话不自己改主端/);
  assert.match(text, /部分冻结后重开/);
  assert.match(text, /验收矩阵只有主端一个视口的[^\n]*跳过/);
});

test('阶段一、二 work on the primary end only: where it comes from, what the session draws, what the judge gets', () => {
  assert.match(body, /阶段一、二只出主端/);
  const one = ref('phase-one.md');
  assert.match(one, /「主端视口」/);
  assert.match(one, /问人一次/);
  assert.match(one, /design-modeling/);
  assert.match(ref('phase-two.md'), /评委只收主端截图/);
  assert.match(drawing, /主端视口下验收矩阵里每个状态画一块/);
  assert.match(drawing, /签字前检查[\s\S]*主端那几格/);
  assert.doesNotMatch(drawing, /补齐验收矩阵里的状态/);
  assert.match(ref('phase-three.md'), /\*\*适配\*\*/);
  assert.match(ref('phase-three.md'), /要看的是全部视口的块/);
});

test('阶段三 runs the pre-sign-off checks on the other viewports before the page goes out; the primary cells are not rerun', () => {
  const text = ref('phase-three.md');
  const after = text.slice(text.indexOf('## 停下以后'));
  assert.ok(after.includes('签字前检查'), 'the check belongs to the stop section, before the page goes to the human');
  assert.ok(after.indexOf('签字前检查') < after.indexOf('检查全过后给人看'), 'the check comes before the human is shown');
  assert.match(after, /签字前检查[^\n]*其余视口/);
  assert.match(after, /主端那几格已在阶段二过[^\n]*不重跑/);
  assert.match(after, /lint P0[^\n]*对比度[^\n]*DESIGN\.md drift[^\n]*矩阵格/);
  assert.match(text, /完成条件[^\n]*其余[^\n]*签字前检查/);
  assert.match(sectionOf(body, [...body.matchAll(/^## (.*)$/gm)].map((m) => m[1]).find((t) => t.startsWith('阶段三'))), /完成条件[^\n]*签字前检查/);
  const doer = text.slice(text.indexOf('## 适配怎么做'), text.indexOf('## 每一轮'));
  assert.match(doer, /适配后的签字前检查[^\n]*其余视口/);
  assert.match(doer, /主端那几格已在阶段二过[^\n]*不重跑/);
});

test('阶段三 shows every version with its score; the highest-score version still counts the primary only', () => {
  const three = ref('phase-three.md');
  assert.match(three, /主端各版取 `scores\.json`、适配各版取 `adapt-scores\.json`（版号不重叠）/);
  assert.match(three, /最高分那一版[^\n]*只按 `scores\.json`/);
});

test('the judge scores a phase-three viewport by "consistent with the primary, usable on this size"; the scale is unchanged', () => {
  assert.match(judge, /跟主端一致、在本端可用/);
  assert.match(judge, /1–10/);
});

// The restart table picks one phase, and the places that use
// another skill say so in the plugin's wording.
test('restart: the phase-three marker is looked at first and the first hit stops, so an interrupted phase three (latest adapt version has only an adapt score) goes back to phase three', () => {
  const resume = ref('resume.md');
  const from = resume.indexOf('## 判断回到哪一步');
  const part = resume.slice(from, resume.indexOf('\n## ', from + 3));
  assert.match(part, /命中即停/, 'resume.md: the table must say the first hit stops');
  assert.match(part, /适配分数/, 'resume.md: must say why the phase-three marker goes first (adapt scores are not in scores.json)');
  const rows = part.split('\n').filter((l) => l.startsWith('|')).slice(2);
  assert.match(rows[0], /^\| `run\.txt` 有 `adapt:` 一行 \|/, 'the first row of the table is the phase-three marker');
  assert.match(rows[0], /阶段三/);
  const where = body.match(/\*\*现在在哪一段\*\*[^\n]*/)[0];
  assert.match(where, /命中即停/, 'SKILL.md: 「现在在哪一段」 must say the first hit stops');
  assert.ok(where.includes('`adapt:`') && where.indexOf('`adapt:`') < where.indexOf('`scores.json`'), 'SKILL.md: the phase-three marker comes before scores.json');
  // going back to phase two from phase three must not leave the marker behind, or the next restart lands in phase three again
  assert.match(ref('phase-two.md'), /run\.txt[^\n]*不留 `adapt:`/, 'phase-two.md: entering phase two rewrites run.txt without the adapt: line');
});

test('阶段三 says where each score comes from, not a command that merges them', () => {
  assert.doesNotMatch(ref('phase-three.md'), /jq /, 'phase-three.md: a merge command is back');
});

// Phase three counts its own stop sequence and picks the judge opinion
// by why it stopped.
test('阶段三 counts its stop sequence from this adaptation\'s first version; scores left by an earlier adaptation do not count', () => {
  const three = ref('phase-three.md');
  const step = three.split('\n').find((l) => l.startsWith('4. **记分、判停**'));
  assert.ok(step, 'phase-three.md: the score-and-stop step is there');
  assert.match(step, /序列[^\n]*`adapt-scores\.json`[^\n]*`run\.txt`[^\n]*`adapt`[^\n]*那一版及以后/, 'the sequence starts at the adapt version in run.txt');
  assert.match(step, /上一次适配[^\n]*不算/, 'an earlier adaptation\'s scores are left out');
  assert.match(step, /重新签字[^\n]*重新数/, 'after the human changes the primary and signs again, the rounds are counted afresh');
});

test('阶段三 stopped by a direction opinion: the conversation carries the opinion from the viewport that judged it; otherwise the lowest score', () => {
  const three = ref('phase-three.md');
  const send = three.slice(three.indexOf('检查全过后给人看'));
  assert.match(send, /方向[^\n]*判了 `direction` 的那个视口的 `critic\.json`/, 'a direction stop takes the opinion of the viewport that judged it');
  assert.match(send, /几个视口都判了[^\n]*(都带上|逐个列出)/, 'several viewports judged a direction: all of them are brought along');
  assert.match(send, /这一轮要人定的/, 'each viewport that judged a direction is a question of its own');
  assert.match(send, /不是方向[^\n]*分数最低/, 'not a direction stop: the lowest-score viewport as before');
});

test('where the session uses another skill on the spot, it says 调 `design-studio:<名字>` and names the section', () => {
  const needs = [
    ['phase-one.md', 'design-studio:design-modeling', '「新建」'],
  ];
  for (const [file, skillName, section] of needs) {
    const text = ref(file);
    const hits = [...text.matchAll(new RegExp(skillName.replace(/[:.-]/g, '\\$&'), 'g'))];
    assert.ok(hits.length > 0, `${file}: no ${skillName}`);
    for (const m of hits) {
      assert.match(text.slice(Math.max(0, m.index - 8), m.index), /调 `$/, `${file}: ${skillName} is not introduced by 「调」`);
      assert.ok(text.slice(m.index, m.index + 60).includes(section), `${file}: ${skillName} does not name ${section} right after it`);
    }
  }
  assert.match(ref('phase-two.md'), /看 `dyna ui measure --help` 的「两版画布对比」/, 'how to write the two-version matrix is in the command help');
});

// Spec design-studio-canvas (#650): the canvas is a zoomable file, one block per page, end and state; the session shows the
// human the blocks in the conversation, and the version the human last saw is the one before this stretch of polishing.
test('阶段二 stops: what changed is measured against the version before this stretch of polishing, both sides opened from file://', () => {
  const stop = sectionOf(ref('phase-two.md'), '停下以后');
  assert.match(stop, /`run\.txt` 有 `base` 取 `base`，没有取 `first` 的前一版/);
  assert.match(stop, /中间各版人没看过/);
  assert.match(stop, /`file:\/\/` 地址/);
  assert.match(stop, /照 `SKILL\.md` 的「给人看」/);
  assert.match(stop, /整块新增的也算/);
});

test('the canvas reference: one block per page, end and state, labelled; opened from file://; the old canvas in a section of its own at the end', () => {
  const canvas = ref('canvas.md');
  for (const attr of ['data-name', 'data-page', 'data-device', 'data-state', 'data-w']) assert.ok(canvas.includes(attr), attr);
  assert.match(canvas, /`\?solo=<块 id>`/);
  assert.match(canvas, /dyna design canvas init/);
  assert.match(canvas, /由 lint 当场拦/, 'the window-reading styles are the lint\'s list, the reference gives the reason');
  assert.doesNotMatch(canvas, /prefers-color-scheme|position: fixed|`vh`/, 'the list of window-reading styles is the lint\'s, not copied here');
  const titles = [...canvas.matchAll(/^## (.*)$/gm)].map((m) => m[1]);
  assert.equal(titles.at(-1), '旧画布', `the old canvas is the last section: ${titles.join(' / ')}`);
  assert.match(sectionOf(canvas, '旧画布'), /没有 `canvas\.js`/);
  assert.match(sectionOf(canvas, '旧画布'), /`\?state=<名字>`/);
  assert.doesNotMatch(canvas.slice(0, canvas.indexOf('## 旧画布')), /\?state=/, 'the state URL of the old canvas lives in its own section');
});

test('阶段三 adds the other ends as blocks on the same canvas and leaves the primary blocks as they are', () => {
  assert.match(ref('phase-three.md'), /在同一张画布上给每个要适配的视口、每个状态各加一块[^\n]*主端的块一字不动/);
});

test('drawing reference ships per block and points at canvas.md', () => {
  assert.match(drawing, /照 \[canvas\.md\]\(canvas\.md\)：一块是一个页面在一端的一个状态，交付和截图都按块/);
  assert.match(drawing, /这一版每一块单独打开截的图/);
});

test('phase two passes taste as the fifth critic material, phase three excludes it, and freeze/abandon route excluded items', () => {
  const two = ref('phase-two.md');
  assert.match(two, /TASTE\.md[^\n]*## Taste/);
  assert.match(two, /第五样/);
  const three = ref('phase-three.md');
  assert.match(three, /品味[^\n]*不给/);
  const freeze = ref('freeze.md');
  assert.match(freeze, /taste\//);
  assert.match(freeze, /TASTE\.md[^\n]*files|个人品味文件[^\n]*files/);
  const after = ref('after-freeze.md');
  assert.match(after, /清点「已排除」/);
  assert.match(after, /最多 5 条/);
  assert.match(after, /已点头/);
  assert.match(after, /需求放弃/);
});

test('the motion seek handle reaches the animations inside the blocks\' Shadow DOM; motion blocks get their script from taste.setup', () => {
  const motion = ref('design/motion.md');
  assert.match(motion, /shadowRoot\.getAnimations\(\)/);
  assert.match(motion, /taste\.setup/);
  assert.match(motion, /static versions carry no autoplaying script/);
});
