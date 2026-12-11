/**
 * Tripwire — dreaming asks the human nothing: every row of the proposal table is carried out as its own suggested
 * disposition and committed to home; only a row that failed to execute, a part that did not commit, or a part that
 * did not run is pushed (spec dreaming-no-ask).
 *
 * Before (0.2.0-beta.7): `dyna dreaming table split` pulled a small table of rows out of the proposal table
 * (DESIGN.md 条目, 文档 rows marked 报警 / 问人, GLOSSARY.md, shelved designs to delete, 记忆 rows marked 问人, every
 * 候选 row) and put it to the human. The scheduled task runs in a terminal that closes when the run ends, so nobody
 * received the human's answer: 45 rows were never executed. What stays: the full table is never shown, the
 * executed part is committed to home after the checks (no PR), the push has three cases, a run can be rolled back
 * with a revert commit.
 *
 * The closed set of dispositions is the command's own (dyna/internal/dreaming/table.go, Go tests); this file reads
 * the documents.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = join(pluginRoot, '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const body = (md) => md.split(/^---\s*$/m).slice(2).join('---');
const dir = ['skills', 'productivity', 'dreaming'];
const ref = (name) => read(...dir, 'references', name);
const section = (md, heading) => md.split(`\n## ${heading}`)[1]?.split('\n## ')[0] ?? '';

const skillFull = read(...dir, 'SKILL.md');
const skill = body(skillFull);
const proposal = ref('proposal-table.md');
const retro = ref('retro-candidates.md');
const archiveReconcile = ref('archive-reconcile.md');
const initialScan = ref('initial-scan.md');
const missed = ref('missed-archive.md');
const pending = ref('pending-designs.md');
const docsReconcile = ref('docs-reconcile.md');
const designMd = ref('design-md-reconcile.md');
const distill = ref('candidate-distillation.md');
const memory = ref('memory-tidy.md');
const reviewPage = ref('review-page.md');
const incremental = ref('incremental-scope.md');
const perProject = ref('per-project.md');
const partial = ref('partial-runs.md');
const write = read('..', 'design-studio', 'skills', 'design-modeling', 'references', 'write.md');
const modelingReconcile = read('..', 'design-studio', 'skills', 'design-modeling', 'references', 'reconcile.md');
const modelingNew = read('..', 'design-studio', 'skills', 'design-modeling', 'references', 'new.md');
const homeRules = read('skills', 'engineering', 'setup', 'references', 'home-rules.md');
const homeMaps = read('skills', 'productivity', 'wiki-conventions', 'references', 'home-maps.md');
const weekly = read('skills', 'engineering', 'setup', 'references', 'weekly-dreaming.md');
const readme = read('README.md');
const agents = readFileSync(join(repoRoot, 'AGENTS.md'), 'utf8');

const dreamingDocs = {
  'SKILL.md': skill,
  'proposal-table.md': proposal,
  'retro-candidates.md': retro,
  'missed-archive.md': missed,
  'pending-designs.md': pending,
  'docs-reconcile.md': docsReconcile,
  'design-md-reconcile.md': designMd,
  'candidate-distillation.md': distill,
  'memory-tidy.md': memory,
  'review-page.md': reviewPage,
  'incremental-scope.md': incremental,
  'per-project.md': perProject,
  'partial-runs.md': partial,
  'weekly-dreaming.md': weekly,
};

// The closed set is the command's own: no disposition in it asks the human.
const tableGo = readFileSync(join(repoRoot, 'dyna', 'internal', 'dreaming', 'table.go'), 'utf8');
const rowTypesBlock = tableGo.slice(tableGo.indexOf('var RowTypes = []RowType{'), tableGo.indexOf('\n}\n', tableGo.indexOf('var RowTypes')));

test('dreaming: description routes only', () => {
  const description = skillFull.match(/^description: (.*)$/m)[1];
  assert.ok(!description.includes('人批过才执行'), description);
});

test('dreaming: the opening says every row is executed as its own suggested disposition, no row is put to the human', () => {
  const opening = skill.split('\n').find((l) => l.includes('这个 skill 拿每份文档的自我陈述')) ?? '';
  assert.match(opening, /每一行都按[^\n]*建议处置[^\n]*执行/);
  assert.doesNotMatch(skill, /行按风险分两类|会判错或删了找不回的/);
  assert.doesNotMatch(skill, /`记忆` 的 `问人` 行|要删的暂缓设计、/);
});

test('dreaming: no document of dreaming still names the split, the asked part or a human who answers rows', () => {
  for (const [name, text] of Object.entries(dreamingDocs)) {
    for (const [re, what] of [
      [/table split/, '`table split`'],
      [/问人那份/, '「问人那份」'],
      [/问人的小表|问人的行|问人的行和自动的行/, '问人的行'],
      [/逐条问人/, '「逐条问人」'],
      [/人批了/, '「人批了」'],
      [/小表等人逐行批/, '「小表等人逐行批」'],
    ]) {
      if (name === 'partial-runs.md' || name === 'candidate-distillation.md') continue; // checked below: the one-rule distillation still waits for the human present
      assert.doesNotMatch(text, re, `${name} still says ${what}`);
    }
    assert.doesNotMatch(text, /交人裁决/, `${name} still has the 交人裁决 disposition`);
    assert.doesNotMatch(text, /rm -r/, `${name} still deletes with rm -r`);
  }
});

test('dreaming: the closed set holds no disposition that asks the human, and the docs list none', () => {
  assert.doesNotMatch(rowTypesBlock, /"问人"|"交人裁决"/);
  for (const [name, text] of Object.entries(dreamingDocs)) {
    assert.doesNotMatch(text, /`问人`|· 问人|问人 ·|「问人」/, `${name} lists 问人 as a disposition`);
    assert.doesNotMatch(text, /由人判/, `${name} leaves a judgment to the human`);
  }
});

test('dreaming: the full table is not shown, and there is no split step', () => {
  assert.match(skill, /完整表[^\n]*不摆给人/);
  assert.doesNotMatch(skill, /拆表/);
  assert.doesNotMatch(proposal, /## 问人的行和自动的行/);
});

test('dreaming: the reconcile step completes when every row is executed or recorded as not executed, and the commit is in home', () => {
  assert.match(skill, /每一行都执行了或记为没执行成[^\n]*提交已进 home/);
  assert.match(skill, /没执行成的行/);
});

test('the partial-run branch lives in its own reference behind one pointer', () => {
  assert.match(skill, /\[references\/partial-runs\.md\]\(references\/partial-runs\.md\)/);
  assert.doesNotMatch(skill, /## 只跑一部分|单条蒸馏/, 'the partial-run branch is moved out of SKILL.md');
  assert.match(partial, /只跑记忆[^\n]*只出 `记忆` 一节/);
  assert.match(partial, /## 单条蒸馏[\s\S]*candidate-distillation\.md/);
});

test('the proposal reference: the execution section runs once on every row, has a 报警 row and no approval step', () => {
  const exec = proposal.split('\n## 执行段')[1].split('\n## 收尾')[0];
  assert.doesNotMatch(exec, /做两次|自动那份|问人那份|批了/);
  assert.match(exec, /\| `文档` \|/);
  const alarm = exec.split('\n').find((l) => l.startsWith('| `文档` 的「报警」')) ?? '';
  assert.match(alarm, /开成 backlog issue/);
  assert.match(alarm, /两边各是什么|两边/);
  assert.match(alarm, /spec 不动/);
  assert.match(exec, /没执行成/);
  assert.match(exec, /撤掉|撤回/);
});

test('the proposal reference: a row that did not execute is shown to the human; the other rows never are', () => {
  const where = section(proposal, '放哪、谁看');
  assert.match(where, /没执行成的行/);
  assert.doesNotMatch(where, /人在会话里对小表逐行回/);
  assert.match(where, /完整表不摆给人/);
});

test('the executed rows are committed to home on generic checks, with no project command in the plugin', () => {
  const merge = proposal.split('4. **提交前检查**')[1].split('5. 最后报告')[0];
  assert.match(merge, /REVIEW\.md` 的验证命令/);
  assert.match(merge, /dyna spec check/);
  assert.match(merge, /删除后查死链/);
  assert.match(merge, /dyna design archive check/);
  assert.doesNotMatch(merge, /CI|gh pr/, 'no PR, so nothing to wait for or merge');
  assert.match(merge, /不提交，改动留在工作区/);
  assert.match(merge, /home 没推上去/);
  assert.doesNotMatch(merge, /node --test/);
});

test('three push cases, rollback, when the tmp directory goes and idempotence are written down once, in the proposal reference\'s 收尾; SKILL.md points there', () => {
  assert.match(skill, /\[references\/proposal-table\.md\]\(references\/proposal-table\.md\) 的「收尾」/);
  const end = proposal.split('\n## 收尾')[1];
  assert.ok(end, 'proposal-table.md has no 收尾 section');
  assert.match(end, /推送只有三种情况[^\n]*有行没执行成[^\n]*没提交成[^\n]*没跑成/);
  assert.doesNotMatch(end, /有问人的行/);
  assert.match(end, /这次无事[^\n]*也不发/);
  // the rollback is a result constraint (revert by a new commit, no history rewrite), not a pinned command
  assert.match(end, /\*\*回滚\*\*[^\n]*还原[^\n]*不改写历史/);
  assert.match(end, /中间物何时删[^\n]*提交[^\n]*有行没执行成的留着/);
  assert.match(end, /上一次（<日期>）的提议表还没处理/);
  assert.match(end, /幂等[^\n]*提议表应为空/);
  assert.doesNotMatch(skill, /推送只有三种情况|中间物何时删|git revert/, 'the moved paragraphs are not repeated in SKILL.md');
});

test('the commit report says how many rows each project committed and the commit id', () => {
  assert.match(proposal, /每个项目提交了几行[^\n]*提交号/);
});

test('no row waits for approval: retro candidates and missed archive run on their own suggestion', () => {
  assert.match(retro, /按每一行的建议处置执行，不等人批/);
  assert.doesNotMatch(retro, /只执行人批了的行/);
  assert.match(retro, /驳回[^\n]*候选文件里记着人说过驳回/);
  assert.doesNotMatch(missed, /摆给人看/);
  assert.doesNotMatch(missed, /人通过后/);
});

test('a retro candidate whose issue could not be opened is a row that did not execute, not a part that did not run', () => {
  const open = retro.split('\n').find((l) => l.startsWith('- **`开 issue：…`**')) ?? '';
  assert.match(open, /开不成[^\n]*是没执行成的行[^\n]*状态不动[^\n]*没执行成的小表/);
  assert.doesNotMatch(open, /没跑成/);
});

test('a row that fails to execute is a row that did not execute in every dreaming doc, not a part that did not run', () => {
  // missed archive: reviewer cannot verify / unfinished / archive command refuses
  const missedExec = missed.split('## 执行段')[1];
  const step3 = missedExec.split('\n').find((l) => l.startsWith('3. 核不过')) ?? '';
  const step4 = missedExec.split('\n').find((l) => l.startsWith('4. 通过')) ?? '';
  assert.match(step3, /这一行没执行成[^\n]*proposal-table\.md[^\n]*「没执行成的行」/);
  assert.match(step4, /也是没执行成的行[^\n]*同样处理/);
  // archive reconcile: removed object whose references cannot be changed / archive command refuses
  const archExec = archiveReconcile.split('## 执行段')[1].split('## 边界')[0];
  assert.match(archExec, /看不出该改指向谁[^\n]*没执行成[^\n]*proposal-table\.md[^\n]*「没执行成的行」/);
  assert.match(archExec, /命令拒绝（退出码 1）[^\n]*没执行成的行/);
  assert.match(proposal, /没执行成的行\*\*：[^\n]*ui-reviewer 核不过、归档命令拒绝、删档案对象时引用改不了/);
  assert.match(distill, /没执行成的候选（记为没执行成的行[^\n]*「没执行成的行」/);
  // "这一行不执行" / "不执行这一行" / "这一部分没跑成" for a single row: gone from every dreaming doc
  const docs = { ...dreamingDocs, 'archive-reconcile.md': archiveReconcile, 'initial-scan.md': initialScan };
  for (const [name, doc] of Object.entries(docs)) {
    for (const line of doc.split('\n')) {
      assert.doesNotMatch(line, /这一行不执行|不执行这一行|这一行也不执行/, `${name}: ${line.slice(0, 60)}`);
      assert.doesNotMatch(line, /这一部分没跑成/, `${name}: ${line.slice(0, 60)}`);
    }
  }
  // 没跑成 is for a whole batch that did not run: realtime wave incomplete, environment cannot start
  for (const [name, doc] of Object.entries(docs)) {
    for (const line of doc.split('\n').filter((l) => l.includes('没跑成'))) {
      assert.match(
        line,
        /实时波|环境起不来|没跑成的批|某一波|[哪某]一部分没跑成|没提交成、没跑成|池目录[^\n]*没跑|没跑成的部分/,
        `${name}: 「没跑成」只留给整批没跑的部分：${line.slice(0, 80)}`,
      );
    }
  }
});

test('shelved designs are moved to home\'s .backup/dreaming/, never removed', () => {
  const exec = pending.split('## 执行段')[1];
  assert.match(exec, /\.backup\/dreaming\/<日期>\/<名字>\/pending\/<名>\//);
  assert.match(exec, /挪回/);
  assert.doesNotMatch(pending, /rm -r|交给人|问人/);
  assert.match(homeMaps, /`\.backup\/`[^\n]*setup 改配置前、dreaming 挪走暂缓设计时的备份/);
  assert.doesNotMatch(homeMaps, /`\.backup\/`[^\n]*setup 改用户级配置前的备份/);
});

test('the cases without a unique recommendation have a default each', () => {
  // 报警: a backlog issue, spec untouched (also in the execution table above)
  assert.match(docsReconcile, /报警[^\n]*开[^\n]*issue|开[^\n]*issue[^\n]*报警/);
  // a document row that used to be 问人: the reconciler picks one; a spec whose issue was closed NOT_PLANNED defaults to 写 ADR 未采纳删 spec
  assert.match(docsReconcile, /NOT_PLANNED[^\n]*写 ADR 未采纳删 spec/);
  assert.match(docsReconcile, /拿不准的不出行/);
  // DESIGN.md law vs code: DESIGN.md untouched, one 缺陷 row; broken @ pointer: 改法 or 删除; lint warning: pick one
  assert.match(designMd, /法对代码错[^\n]*开 issue/);
  assert.match(designMd, /找得到改名后的文件[^\n]*改法[^\n]*找不到[^\n]*删除/);
  assert.match(designMd, /改 token[^\n]*补 `omitted` 说明[^\n]*挑一个/);
  // memory: two opposite rules are merged, the later-written one wins
  assert.match(memory, /合并[^\n]*较晚写下/);
  assert.doesNotMatch(memory, /## 4\. 问人/);
});

test('GLOSSARY.md: dreaming corrects a definition or deletes a dead term by itself; naming stays with the human', () => {
  const line = docsReconcile.split('\n').find((l) => l.startsWith('| `GLOSSARY.md`')) ?? '';
  assert.match(line, /订正定义|订正/);
  assert.match(line, /删词条|删除/);
  assert.doesNotMatch(docsReconcile, /逐条问人/);
  assert.match(line, /idea-loop:grill/);
  assert.match(line, /开 `缺陷` issue|缺陷/);
  const rule = homeRules.split('\n').find((l) => l.includes('术语的起名、改名、定稿')) ?? '';
  assert.ok(rule, 'home-rules.md lost the 术语 line');
  assert.match(homeRules, /dreaming[^\n]*订正[^\n]*删[^\n]*词条/);
  assert.match(homeRules, /起名、改名、新增仍只由我/);
});

test('DESIGN.md: dreaming writes it from the old/new text in the table, no confirmation, and a lint-red row is not committed', () => {
  assert.match(write, /dreaming`? 的执行段[^\n]*不等人确认/);
  assert.match(write, /旧新并排就是起草/);
  assert.doesNotMatch(designMd, /人批了|(?<!不)等人确认|人确认措辞/);
  assert.match(designMd.split('## 执行段')[1], /不等人确认/);
  assert.doesNotMatch(distill.split('\n## 单条蒸馏')[0], /人批了|(?<!不)等人确认|人确认措辞/);
  assert.match(distill.split('## 执行段')[1].split('## 单条蒸馏')[0], /不等人确认/);
  assert.match(designMd, /lint[^\n]*(撤|不算执行成)/);
  assert.match(distill, /lint[^\n]*(撤|不算执行成)/);
  // the one-rule distillation (human present) still waits for the human
  assert.match(distill, /## 单条蒸馏[\s\S]*等人确认/);
});

test('the review page covers only the 候选 and DESIGN.md 条目 rows that were not executed', () => {
  assert.match(reviewPage, /没执行成的[^\n]*`候选`[^\n]*`DESIGN\.md 条目`|没执行成/);
  assert.doesNotMatch(reviewPage, /人批了才|人在会话里按卡回「采纳/);
});

test('weekly setup text, the plugin README and the root AGENTS.md no longer say dreaming asks about some rows', () => {
  for (const [name, text] of [['weekly-dreaming.md', weekly], ['README.md', readme], ['AGENTS.md', agents]]) {
    assert.doesNotMatch(text, /问人那几类|小表等人逐行批|问人的行人没回|Rows are split by risk|go to the human; every other row|ask-or-auto/, `${name} still says dreaming asks`);
  }
  assert.doesNotMatch(readme, /Two passes with the human between them/);
  assert.doesNotMatch(readme, /nothing is executed until the human approves the proposal table/);
  assert.doesNotMatch(readme, /one table for the human to approve row by row/);
  assert.doesNotMatch(readme, /`dyna dreaming table split`|a `记忆` row marked `问人`/);
  const dreamingRow = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:dreaming`')) ?? '';
  assert.match(dreamingRow, /every row is executed|Every row is executed/);
  const sentence = agents.match(/`dreaming` 也可被模型调用[^\n]*?[。]|`dreaming` 也可被模型调：[^\n]*/)?.[0] ?? '';
  assert.match(sentence, /每一行[^\n]*自己执行/);
});

test('design-modeling\'s own reconcile and new methods: inside dreaming no finding is left to a human; with the human present the human still decides', () => {
  for (const [name, text] of [['reconcile.md', modelingReconcile], ['new.md', modelingNew]]) {
    assert.doesNotMatch(text, /交人裁决/, `design-modeling ${name} still hands a finding to a human as a disposition`);
    assert.match(text, /idea-loop:dreaming[^\n]*(默认处置|不摆给人|人不在场)|(默认处置|不摆给人|人不在场)[^\n]*idea-loop:dreaming/, `design-modeling ${name} has no dreaming exception`);
    // a cross-skill pointer names the skill and the section, not the other skill's reference file
    assert.match(text, /idea-loop:dreaming[^\n]*『流程：提议段，之后执行』/, `design-modeling ${name} does not point at dreaming's section with the default dispositions`);
    assert.doesNotMatch(text, /design-md-reconcile\.md/, `design-modeling ${name} names dreaming's reference file instead of its skill and section`);
    assert.match(text, /人在场[^\n]*(照旧|仍)[^\n]*由人定/, `design-modeling ${name} lost the human-present branch`);
  }
  // the two reconcile rows that used to say 交人裁决: broken @ pointer (改指针 / 删条目), official lint warning (改 token / 补 omitted)
  const shared = modelingReconcile.split('\n').find((l) => l.startsWith('| **共用实现**')) ?? '';
  assert.match(shared, /改指针[^\n|]*删条目/);
  assert.match(shared, /找得到改名后的文件[^\n|]*改指针[^\n|]*找不到[^\n|]*删条目/);
  const lint = modelingReconcile.split('\n').find((l) => l.includes('官方 `lint` 的 warning**')) ?? '';
  assert.match(lint, /改 token[^\n]*补 `omitted` 说明[^\n]*挑一个/);
  // new.md: values that do not agree are not written into the law inside dreaming, they stay an open question in the proposal's evidence
  const inconsistent = modelingNew.split('\n').find((l) => l.startsWith('- **不一致的**')) ?? '';
  assert.match(inconsistent, /开放问题/);
  assert.match(inconsistent, /不入法[^\n]*证据/);
});
