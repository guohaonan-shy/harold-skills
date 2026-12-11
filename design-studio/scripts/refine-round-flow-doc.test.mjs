/**
 * Tripwire — spec uiux-refine-merge, tickets 04 and 08: `uiux-design` is the one design entry. It runs in two phases, the intent
 * grill (the human is there, each round waits) and the polishing loop (nobody waits, the score and the judge's direction
 * opinion stop it), and the human only ever sees one page.
 *
 * The behaviour is skill and agent text, so this reads the text. It catches the old machinery coming back (the ledger,
 * the human answering every round by number, the change set, going back to `uiux-imagine`) and the new pieces going
 * missing (the two sections, the four stop conditions and the three ways back, the one page and no local address for
 * the human, the intent file as the designer's and imaginer's single source). It cannot see whether an executor follows
 * them: the goal cases `refine-merge-*` do.
 *
 * Ticket 08 split the entry into a skeleton (`SKILL.md`: roles, start, which phase, each phase's done-condition, the
 * sign-off, after the freeze) and one reference per phase. The sentences that used to sit in the skill body sit in the
 * reference of their phase now (`phase-one.md`, `phase-two.md` with the stop table, `phase-three.md`); these checks read them
 * there, and the skeleton is checked to hold none of them.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const refineDir = join(pluginRoot, 'skills', 'uiux-design');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const ref = (name) => read('skills', 'uiux-design', 'references', name);
const frontOf = (text) => text.split(/^---$/m)[1];
const bodyOf = (text) => text.split(/^---$/m).slice(2).join('---');
const sectionOf = (text, title) => {
  const at = text.indexOf(`\n## ${title}`);
  assert.ok(at >= 0, `no "## ${title}" section`);
  const rest = text.slice(at + 1);
  const next = rest.indexOf('\n## ', 3);
  return next < 0 ? rest : rest.slice(0, next);
};

const skill = read('skills', 'uiux-design', 'SKILL.md');
const body = bodyOf(skill);
const designer = read('agents', 'designer.md');
const imaginer = read('agents', 'uiux-imaginer.md');
const sync = read('skills', 'design-change-sync', 'SKILL.md');

function markdownUnder(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? markdownUnder(p) : name.endsWith('.md') ? [p] : [];
  });
}
const refineFiles = markdownUnder(refineDir);
const refineText = refineFiles.map((f) => readFileSync(f, 'utf8')).join('\n');

test('uiux-design can be called by the model, and its description only routes', () => {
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

test('阶段一: every round waits for the human, who ends the grill; the light/dark default follows the site', () => {
  const text = sectionOf(body, '阶段一：意图 grill');
  assert.match(text, /phase-one\.md/, 'the skeleton points at the reference of the phase');
  assert.match(text, /人说 grill 结束/);
  assert.match(text, /不替人宣布意图定了/);
  const one = ref('phase-one.md');
  assert.match(one, /人在场，每轮等人/);
  for (const step of ['imaginer 的任务「查参考、提问」', 'designer 的任务「出原型」', '发页', '人回']) assert.match(one, new RegExp(`\\*\\*${step}\\*\\*`), `no step 「${step}」`);
  assert.match(one, /同一版里上下并排 2–3 个变种[^。]*不加切换条/);
  assert.match(one, /明暗默认锁站点那一档/);
  assert.match(one, /intent-file\.md[^\n]*「明暗和整体色调」/, 'the light/dark rule is a pointer to its one home');
  assert.doesNotMatch(one, /默认跟站点现有一档/, 'the rule is written in intent-file.md only');
  assert.doesNotMatch(text, /默认跟站点现有一档|锁站点/, "the skeleton does not carry the rule");
  assert.match(one, /语言[^。]*第一批意图/);
  assert.match(ref('intent-file.md'), /排除的意图写进「已排除」/);
});

test('阶段二: the four stop conditions are checkable, the check is written in the phase reference and is not a command', () => {
  const skeleton = sectionOf(body, '阶段二：自动打磨');
  assert.match(skeleton, /phase-two\.md/, 'the skeleton points at the reference of the phase');
  assert.match(skeleton, /不来找人/);
  const text = ref('phase-two.md');
  assert.match(text, /判停写在这里，不做成命令/);
  assert.match(text, /\| 方向 \|[^\n]*`direction` 不空[^\n]*立刻停[^\n]*designer 不自己改方向/);
  assert.match(text, /\| 分数 \|[^\n]*≥ 8[^\n]*提议签字/);
  assert.match(text, /\| 不涨 \|[^\n]*连续两轮[^\n]*没有超过[^\n]*最高分[^\n]*标出最高分那一版/);
  assert.match(text, /\| 轮数 \|[^\n]*第 8 轮评完[^\n]*标出最高分那一版/);
  assert.match(text, /6 → 7 → 7 → 6，第 4 轮停/);
  assert.match(text, /dyna design critic round/);
  assert.match(text, /不来找人/);
  assert.match(text, /整数 1–10/);
  assert.doesNotMatch(body, /\| 不涨 \|/, 'the stop table is in phase-two.md only');
});

test('阶段二: after it stops the human can sign, restart from a version, or raise a new intent question', () => {
  const text = sectionOf(body, '阶段二：自动打磨');
  assert.match(text, /\*\*签字\*\*/);
  assert.match(text, /\*\*「从 v<k> 重来，改 X」\*\*/);
  assert.match(text, /\*\*新的意图问题\*\*[^\n]*回阶段一，只对那一块/);
  const two = ref('phase-two.md');
  assert.match(two, /\*\*「从 v<k> 重来，改 X」\*\*：[^\n]*底是 `v<k>`[^\n]*`v<k>\.html` 复制出下一个版号/);
  assert.match(two, /\*\*新的意图问题\*\*：回阶段一，只对那一块/);
  assert.match(designer, /\*\*重来\*\*：任务写明底是 `v<k>`/);
  assert.match(ref('phase-one.md'), /## 回到阶段一/);
});

test('the signature freezes, and the unresolved direction opinions are listed before it', () => {
  assert.match(body, /没有「通过」「瓶颈」/);
  assert.match(body, /人仍签才冻结/);
  assert.match(body, /评委判过 `direction`、意图文件里没有对应条目或「人的决定」/);
});

test('the human sees one page and is never handed a local server address', () => {
  assert.match(body, /人全程只看一页审阅页：链接不变、每轮更新/);
  assert.match(body, /本地服务器只给 designer、评委截图和两版比对用，地址不给人/);
  assert.ok(existsSync(join(refineDir, 'references', 'artifact-page.md')));
  const page = ref('artifact-page.md');
  assert.match(page, /同一个链接更新，不新建/);
  assert.match(page, /不起本地服务器、不给本地地址/);
  assert.match(page, /会话里能发布网页的工具/);
  for (const file of refineFiles) {
    readFileSync(file, 'utf8').split('\n').forEach((line, i) => {
      if (/地址/.test(line) && /(给|告诉|发给)人/.test(line)) {
        assert.match(line, /不给人|不给本地地址|不给|不起/, `${relative(pluginRoot, file)}:${i + 1} hands an address to the human: ${line.trim()}`);
      }
    });
  }
});

test('no ledger, no every-round answer by number, no change set, nothing that sends the human to another design skill', () => {
  assert.ok(!existsSync(join(refineDir, 'references', 'ledger-and-report.md')));
  for (const file of [...refineFiles, join(pluginRoot, 'agents', 'designer.md'), join(pluginRoot, 'agents', 'uiux-imaginer.md')]) {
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

test('the references: the one page, the intent file, each phase, and the restart from the intent file and the versions', () => {
  for (const name of ['artifact-page.md', 'intent-file.md', 'phase-one.md', 'phase-two.md', 'resume.md', 'freeze.md', 'after-freeze.md', 'reference-lookup.md']) {
    assert.ok(existsSync(join(refineDir, 'references', name)), `no references/${name}`);
  }
  const resume = ref('resume.md');
  assert.match(resume, /^# 中断与恢复/);
  assert.match(resume, /恢复点是意图文件和画布的各个版本/);
  assert.match(ref('after-freeze.md'), /意图文件和画布各版本就是恢复点/);
  assert.match(ref('freeze.md'), /`intent.md` 和 `canvas\/` 其余全部保留/);
  assert.doesNotMatch(refineText, /canvas\/work\/ledger/);
});

test('the intent file reference: its example passes `dyna design intent check`, and says who writes which section', () => {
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
  assert.match(text, /\| 人的决定 \| 你（编排者） \|/);
  assert.match(text, /\| 意图条目、已排除、还没定的分叉 \| imaginer \|/);
});

test('the imaginer is the intent grill role: references from the design library, then ask what the human likes and rules out', () => {
  assert.match(frontOf(imaginer), /^description: .*把设计意图问清楚/m);
  const text = bodyOf(imaginer);
  assert.match(text, /每条意图都追溯到人说过的话/);
  assert.match(text, /intent-file\.md[^\n]*「明暗和整体色调」/, 'points at the one home of the light/dark rule');
  assert.doesNotMatch(text, /默认跟站点现有一档/, 'the rule is written in intent-file.md only');
  assert.match(text, /\*\*查参考、提问\*\*/);
  assert.match(text, /\*\*更新意图\*\*/);
  assert.match(text, /人排除的删掉并把排除的意图记进「已排除」，连续一轮没再被人提起的参考点删掉/);
  assert.match(text, /「人的决定」那一节不归你写/);
  assert.match(text, /reference-lookup\.md/);
  assert.doesNotMatch(text, /随机串|种子|变种板|rounds\.md/, 'the divergent-variants machinery is back');
  assert.doesNotMatch(text, /search_screens|search_flows|search_sections/, 'the lookup lives in the reference, not in the agent');
});

test('the design-library lookup lives in one reference, shaped so another library can be added', () => {
  const text = ref('reference-lookup.md');
  assert.match(text, /## 先认产物，再选库/);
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
  assert.deepEqual(elsewhere.filter((f) => f.includes('uiux-design') || f.includes('uiux-imaginer')), []);
});

test('light/dark: the rule is written once, in the intent file, with where each role puts the question', () => {
  const text = sectionOf(ref('intent-file.md'), '明暗和整体色调');
  assert.match(text, /默认跟站点现有一档/);
  assert.match(text, /想出相反的，先作为一道问题交给人/);
  for (const place of ['questions.json', '要人判的取舍', '这一轮要人定的']) assert.ok(text.includes(place), place);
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

test('the designer: the intent file is the only truth, every change answers an intent entry or a judge opinion, stuck instead of picking', () => {
  const text = bodyOf(designer);
  assert.match(text, /意图文件的路径（格式见 `intent-file\.md`）：唯一的真值/);
  assert.match(text, /参考点你只读文字，不开截图/);
  assert.match(text, /\*\*对应逐条核对\*\*/);
  assert.match(text, /每处改动都对得上一条意图条目或评委意见/);
  assert.match(text, /交「卡住」/);
  assert.match(text, /不自行取舍/);
  assert.match(text, /`direction` 意见不归你/);
  assert.match(text, /## 交付前自检/);
  assert.match(text, /哪里可以没有/);
  assert.match(text, /AI tells/);
  assert.match(text, /intent-file\.md[^\n]*「明暗和整体色调」/, 'points at the one home of the light/dark rule');
  assert.doesNotMatch(text, /默认跟站点现有一档/, 'the rule is written in intent-file.md only');
  assert.match(text, /同一版里上下并排出 2–3 个变种[^\n]*不加切换条/);
  assert.doesNotMatch(text, /\*\*清 AI tells\*\*|\*\*减法\*\*/);
  assert.doesNotMatch(frontOf(designer), /清 AI tells|减法/);
});

test('self-check changes are written in a self-check note, which the session hands to the page command', () => {
  assert.match(designer, /自检说明：/);
  assert.match(designer, /为什么改/);
  assert.match(ref('phase-two.md'), /`self-check\.json`/);
  assert.match(ref('artifact-page.md'), /--self-check/);
  assert.match(ref('phase-two.md'), /没有自检改动就写 `\[\]`/);
});

test('design-change-sync: the judge gives opinions, the human decides; no stop table', () => {
  assert.match(sync, /评委给意见，人定/);
  assert.doesNotMatch(sync, /停止判定|瓶颈|`通过`/);
  assert.match(sync, /--context/);
});

// Primary end first, other sizes after the sign-off (ticket 07): phase one and two work on one viewport only, and a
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

test('the phase-three reference: adapt from the signed version, only reflow and fold, the judge compares with the primary, the primary is never changed by the designer', () => {
  const text = ref('phase-three.md');
  assert.match(text, /只许重排、折叠、收起次要内容，内容、层级、token 不改/);
  assert.match(text, /跟主端一致、在本端可用/);
  assert.match(text, /designer 不自己改主端/);
  assert.match(text, /部分冻结后重开/);
  assert.match(text, /验收矩阵只有主端一个视口的[^\n]*跳过/);
});

test('阶段一、二 work on the primary end only: where it comes from, what the designer ships, what the judge and the page get', () => {
  assert.match(body, /阶段一、二只出主端/);
  const one = ref('phase-one.md');
  assert.match(one, /「主端视口」/);
  assert.match(one, /问人一次/);
  assert.match(one, /design-modeling/);
  assert.match(ref('phase-two.md'), /评委只收主端截图/);
  assert.match(designer, /每版只出主端/);
  assert.match(designer, /签字前检查[^\n]*主端那几格/);
  assert.doesNotMatch(designer, /补齐验收矩阵里的状态/);
  assert.match(designer, /phase-three\.md[^\n]*designer 做什么/, 'the designer definition points at the adapt details');
  assert.match(ref('phase-three.md'), /\*\*适配\*\*/);
  const page = ref('artifact-page.md');
  assert.match(page, /阶段一、二只传主端一个 `--viewport`/);
  assert.match(page, /阶段三起传全部/);
});

test('阶段三 runs the pre-sign-off checks on the other viewports before the page goes out; the primary cells are not rerun', () => {
  const text = ref('phase-three.md');
  const after = text.slice(text.indexOf('## 停下以后'));
  assert.ok(after.includes('签字前检查'), 'the check belongs to the stop section, before the page goes to the human');
  assert.ok(after.indexOf('签字前检查') < after.indexOf('dyna design report'), 'the check comes before the page is sent');
  assert.match(after, /签字前检查[^\n]*其余视口/);
  assert.match(after, /主端那几格已在阶段二过[^\n]*不重跑/);
  assert.match(after, /lint P0[^\n]*critique[^\n]*对比度[^\n]*DESIGN\.md drift[^\n]*矩阵格/);
  assert.match(text, /完成条件[^\n]*其余[^\n]*签字前检查/);
  assert.match(sectionOf(body, [...body.matchAll(/^## (.*)$/gm)].map((m) => m[1]).find((t) => t.startsWith('阶段三'))), /完成条件[^\n]*签字前检查/);
  const doer = text.slice(text.indexOf('## designer 做什么'), text.indexOf('## 每一轮'));
  assert.match(doer, /签字前检查[^\n]*适配后[^\n]*其余视口/);
  assert.match(doer, /适配后[^\n]*主端那几格已过[^\n]*不重跑/);
});

test('阶段三 sends the page a merged score file, so every version in the history has a score; the highest-score version still counts the primary only', () => {
  const three = ref('phase-three.md');
  const page = ref('artifact-page.md');
  // the page command reads one --scores file; the adapt versions are not in scores.json, so phase three builds a merged one
  assert.match(three, /page-scores\.json/);
  assert.match(three, /page-scores\.json[^\n]*scores\.json[^\n]*adapt-scores\.json|scores\.json[^\n]*adapt-scores\.json[^\n]*page-scores\.json/);
  assert.match(three, /每一版都有分数/);
  assert.match(three, /最高分那一版[^\n]*只按 `scores\.json`/);
  assert.match(page, /阶段三[^\n]*--scores[^\n]*page-scores\.json/);
  assert.match(page, /阶段二[^\n]*--scores[^\n]*scores\.json/);
});

test('the judge scores a phase-three viewport by "consistent with the primary, usable on this size"; the scale is unchanged', () => {
  assert.match(judge, /跟主端一致、在本端可用/);
  assert.match(judge, /1–10/);
});

// Review round 4 of spec uiux-refine-merge (S1, C1, C3, C4): the restart table picks one phase, and the places that use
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

test('阶段三 says what the page score file merges, not the command that merges it', () => {
  const three = ref('phase-three.md');
  assert.doesNotMatch(three, /jq /, 'phase-three.md: the merge command is back');
  assert.match(three, /page-scores\.json[^\n]*版号不重叠/, 'phase-three.md: the merge rule (versions do not overlap) stays');
});

// Review round 5 of spec uiux-refine-merge (S1, S2): phase three counts its own stop sequence and picks the judge opinion
// by why it stopped.
test('阶段三 counts its stop sequence from this adaptation\'s first version; scores left by an earlier adaptation do not count', () => {
  const three = ref('phase-three.md');
  const step = three.split('\n').find((l) => l.startsWith('4. **记分、判停**'));
  assert.ok(step, 'phase-three.md: the score-and-stop step is there');
  assert.match(step, /序列[^\n]*`adapt-scores\.json`[^\n]*`run\.txt`[^\n]*`adapt`[^\n]*那一版及以后/, 'the sequence starts at the adapt version in run.txt');
  assert.match(step, /上一次适配[^\n]*不算/, 'an earlier adaptation\'s scores are left out');
  assert.match(step, /重新签字[^\n]*重新数/, 'after the human changes the primary and signs again, the rounds are counted afresh');
});

test('阶段三 stopped by a direction opinion: the page carries the opinion from the viewport that judged it; otherwise the lowest score', () => {
  const three = ref('phase-three.md');
  const send = three.slice(three.indexOf('再发页：'));
  assert.match(send, /方向[^\n]*判了 `direction` 的那个视口的 `critic\.json`/, 'a direction stop takes the opinion of the viewport that judged it');
  assert.match(send, /几个视口都判了[^\n]*(都带上|逐个列出)/, 'several viewports judged a direction: all of them are brought along');
  assert.match(send, /这一轮要人定的/, 'the ones --judge cannot take go in words, in 「这一轮要人定的」');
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
