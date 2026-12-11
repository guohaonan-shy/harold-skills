/**
 * Tripwire — dreaming asks the human nothing: every row of the proposal table is carried out as its own suggested
 * disposition and committed to home; only a row that failed to execute, a part that did not commit, or a part that
 * did not run is pushed (spec dreaming-no-ask).
 *
 * Before (0.2.0-beta.7): `dyna dreaming table split` pulled a small table of rows out of the proposal table
 * and put it to the human. The scheduled task runs in a terminal that closes when the run ends, so nobody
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
const docsReconcile = ref('docs-reconcile.md');
const memory = ref('memory-tidy.md');
const perProject = ref('per-project.md');
const partial = ref('partial-runs.md');
const homeRules = read('skills', 'engineering', 'setup', 'references', 'home-rules.md');
const weekly = read('skills', 'engineering', 'setup', 'references', 'weekly-dreaming.md');
const readme = read('README.md');
const agents = readFileSync(join(repoRoot, 'AGENTS.md'), 'utf8');

const dreamingDocs = {
  'SKILL.md': skill,
  'proposal-table.md': proposal,
  'retro-candidates.md': retro,
  'docs-reconcile.md': docsReconcile,
  'memory-tidy.md': memory,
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
  assert.doesNotMatch(skill, /## 只跑一部分/, 'the partial-run branch is moved out of SKILL.md');
  assert.match(partial, /只跑记忆[^\n]*只出 `记忆` 一节/);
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

test('no row waits for approval: retro candidates run on their own suggestion', () => {
  assert.match(retro, /按每一行的建议处置执行，不等人批/);
  assert.doesNotMatch(retro, /只执行人批了的行/);
  assert.match(retro, /驳回[^\n]*候选文件里记着人说过驳回/);
});

test('a retro candidate whose issue could not be opened is a row that did not execute, not a part that did not run', () => {
  const open = retro.split('\n').find((l) => l.startsWith('- **`开 issue：…`**')) ?? '';
  assert.match(open, /开不成[^\n]*是没执行成的行[^\n]*状态不动[^\n]*没执行成的小表/);
  assert.doesNotMatch(open, /没跑成/);
});

test('a row that fails to execute is a row that did not execute in every dreaming doc, not a part that did not run', () => {
  assert.match(proposal, /没执行成的行\*\*：[^\n]*旧文对不上、开 issue 失败/);
  // "这一行不执行" / "不执行这一行" / "这一部分没跑成" for a single row: gone from every dreaming doc
  const docs = dreamingDocs;
  for (const [name, doc] of Object.entries(docs)) {
    for (const line of doc.split('\n')) {
      assert.doesNotMatch(line, /这一行不执行|不执行这一行|这一行也不执行/, `${name}: ${line.slice(0, 60)}`);
      assert.doesNotMatch(line, /这一部分没跑成/, `${name}: ${line.slice(0, 60)}`);
    }
  }
  // 没跑成 is for a whole part that did not run
  for (const [name, doc] of Object.entries(docs)) {
    for (const line of doc.split('\n').filter((l) => l.includes('没跑成'))) {
      assert.match(
        line,
        /[哪某]一部分没跑成|没提交成、没跑成|池目录[^\n]*没跑|没跑成的部分/,
        `${name}: 「没跑成」只留给整批没跑的部分：${line.slice(0, 80)}`,
      );
    }
  }
});

test('the cases without a unique recommendation have a default each', () => {
  // 报警: a backlog issue, spec untouched (also in the execution table above)
  assert.match(docsReconcile, /报警[^\n]*开[^\n]*issue|开[^\n]*issue[^\n]*报警/);
  // a document row that used to be 问人: the reconciler picks one; a spec whose issue was closed NOT_PLANNED defaults to 写 ADR 未采纳删 spec
  assert.match(docsReconcile, /NOT_PLANNED[^\n]*写 ADR 未采纳删 spec/);
  assert.match(docsReconcile, /拿不准的不出行/);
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
  assert.match(line, /出现在代码里，`报警`/);
  const rule = homeRules.split('\n').find((l) => l.includes('术语的起名、改名、定稿')) ?? '';
  assert.ok(rule, 'home-rules.md lost the 术语 line');
  assert.match(homeRules, /dreaming[^\n]*订正[^\n]*删[^\n]*词条/);
  assert.match(homeRules, /起名、改名、新增仍只由我/);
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
