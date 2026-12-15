/**
 * Tripwire — the implementer's definition picks skills from the ticket, treats the spec as readable
 * background, and reads the target repo's written standards before it writes.
 *
 * A ticket is built with the same writing rules the review's Standards axis judges it by. These checks pin the
 * sentences that say so: no skill is a must-call (the stop-or-go line points at the user rules and the review
 * standards), skills are picked by the
 * ticket's content; the spec's scope is "the ticket decides"; "开工前" points at CODING_STANDARDS.md and
 * what it links to, worded the same way review-standards.md words it.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

function section(doc, title) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `implementer.md has no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

const doc = read('agents', 'implementer.md');
const opening = doc.slice(0, doc.indexOf('\n## '));
const standardsRule = read('skills', 'engineering', 'pr-review', 'references', 'review-standards.md');

test('no skill is a must-call at start-up; skills are picked from the ticket; stopping follows the user rules and the review standards', () => {
  assert.doesNotMatch(opening, /开工先用 Skill 工具调/, '开头不该有必调的 skill：全部看工单挑');
  const stopLine = opening.split('\n').find((l) => l.includes('停不停下'));
  assert.ok(stopLine, '开头缺「停不停下、依据够不够」那一句');
  assert.match(stopLine, /~\/home\/AGENTS\.md/, '停不停下要指向会话已加载的用户规则');
  assert.match(opening, /看工单|按工单|工单的内容/, '开头缺「怎么挑」：skill 看工单内容自己挑');
});

test('the pick sentence gives examples, including a skill-doc ticket following the linked writing rules', () => {
  const pick = opening.split('\n').find((l) => /看工单|按工单|工单的内容/.test(l));
  assert.ok(pick, '找不到「怎么挑」那一段');
  assert.match(pick, /idea-loop:tdd/, '例子缺：按 TDD 实现代码的工单调 tdd');
  assert.match(pick, /idea-loop:wiki-conventions/, '例子缺：往 .tmp/ 放东西前调 wiki-conventions');
  assert.match(pick, /CODING_STANDARDS\.md/, '例子缺：改 skill、agent 定义、AGENTS.md 的工单照 CODING_STANDARDS.md 链接到的写法');
  assert.match(pick, /不是清单|只是例子|例子/, '要说明这些是例子，不是清单');
});

test('every skill example in the pick sentence is written as "调 `<插件>:<名字>`"', () => {
  const pick = opening.split('\n').find((l) => /看工单|按工单|工单的内容/.test(l));
  assert.ok(pick, '找不到「怎么挑」那一段');
  const names = [...pick.matchAll(/`(idea-loop:[a-z-]+)`/g)].map((m) => m[1]);
  assert.ok(names.length >= 2, '例子里的 skill 名找不到');
  for (const name of names) {
    assert.ok(
      pick.includes(`调 \`${name}\``),
      `例子里的 ${name} 要写成「调 \`${name}\`」（writing-for-agents 的 SKILL-MECHANICS.md：要 agent 当场用上另一个 skill 的写法）`,
    );
  }
});

test('the spec is readable background and the ticket sets the scope', () => {
  const inputs = section(doc, '输入');
  assert.doesNotMatch(doc, /只读它的「测试决策」/, '不再规定 spec 只读测试决策');
  assert.doesNotMatch(doc, /别的部分不读/, '不再规定 spec 别的部分不读');
  const specLine = inputs.split('\n').find((l) => l.includes('spec 路径'));
  assert.ok(specLine, '「输入」里缺 spec 路径那一条');
  assert.match(specLine, /任何一节/, 'spec 任何一节都可以读');
  assert.match(specLine, /范围以工单为准/, '做什么的范围以工单为准');
});

test('开工前 reads the target repo\'s written standards, the same way the review reads them', () => {
  const before = section(doc, '开工前');
  for (const name of ['CODING_STANDARDS.md', 'REVIEW.md', 'AGENTS.md', 'CLAUDE.md']) {
    assert.ok(before.includes(name), `「开工前」缺 ${name}`);
  }
  assert.match(before, /它们链接到的文档/, '「开工前」要读它们链接到的文档');
  assert.match(before, /`@` 导入不会自动展开，被引用的文件要显式去读/, '「开工前」缺 @ 导入要显式去读那句');
  assert.match(before, /skill 目录/, '链接指到一个 skill 目录时，照着读或调那个 skill');
  // the wording is the review's: if review-standards.md changes its reading rule, this one has to follow
  for (const phrase of ['它们链接到的文档', '`@` 导入不会自动展开，被引用的文件要显式去读']) {
    assert.ok(standardsRule.includes(phrase), `review-standards.md 不再写「${phrase}」：实现和 review 读的不是同一套规范了，两边一起改`);
  }
});

test('开工前 has the executor pick the CODING_STANDARDS.md link that governs the files this ticket changes, and read or call it before writing', () => {
  const before = section(doc, '开工前');
  const step = before.split('\n').find((l) => l.includes('CODING_STANDARDS.md'));
  assert.ok(step, '「开工前」缺读 CODING_STANDARDS.md 那一步');
  assert.match(step, /「链接」/, '要点名 CODING_STANDARDS.md 的「链接」一节');
  assert.match(step, /管这张工单所改[^。；\n]*(文件|类型)/, '要在「链接」里找出管这张工单所改文件类型的那一条');
  assert.match(step, /writing-for-agents/, '要举例：改 skill、agent 定义 → writing-for-agents');
  assert.match(step, /读完或调完再动手|读完或调完.{0,6}再/, '要读完或调完那一条再动手');
});

test('开工前 step 3 points at the Diff comment audit of review-standards.md for the comments the ticket adds or changes', () => {
  const before = section(doc, '开工前');
  const step = before.split('\n').find((l) => l.includes('CODING_STANDARDS.md'));
  assert.ok(step, '「开工前」缺读 CODING_STANDARDS.md 那一步');
  assert.match(step, /pr-review `review-standards\.md`「Diff 注释审计」/, '写法规范那一步要指向 pr-review 的 review-standards.md「Diff 注释审计」');
  assert.match(step, /新增或改动的注释/, '说明管的是新增或改动的注释');
  assert.match(step, /操作者底线/, '完整路径在操作者底线那一页，指过去');
  assert.ok(standardsRule.includes('Diff 注释审计'), 'review-standards.md 不再有「Diff 注释审计」：两边一起改');
});

test('the hand-back asks verified to carry one line naming the written standards the executor read', () => {
  assert.match(section(doc, '交回'), /handback\.md/, '「交回」要指向 handback.md');
  const handback = read('skills', 'engineering', 'implement', 'references', 'handback.md');
  const format = handback.slice(handback.indexOf('verified:'));
  const verifiedBlock = format.slice(0, format.indexOf('found:'));
  assert.match(verifiedBlock, /读了哪几份写法规范|读了的写法规范/, '`verified` 要有一行写读了哪几份写法规范');
});

test('README describes the implementer as reading the standards, not as calling a fixed trio', () => {
  const readme = read('README.md');
  const row = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:implement`'));
  assert.ok(row, 'README 缺 implement 那一行');
  assert.match(row, /CODING_STANDARDS\.md/, 'README 的 implement 行要说 implementer 开工前读 CODING_STANDARDS.md');
  assert.doesNotMatch(row, /always calls/, 'README 还写着 implementer 开工必调某个 skill');
});
