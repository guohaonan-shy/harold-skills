/**
 * Tripwire — setup's 「模块」 asks design → evaluation (spec setup-modules, #420).
 *
 * - The 「模块」 section lists two parts in this order: design, evaluation, each named with the skill that decides
 *   whether it is asked (`design-studio:design-overall`, `ai-eval:eval-setup`) and a steps link that opens.
 * - Design's two pieces left the core: no Mobbin row in the preflight table, no "做不做 UI 设计" in the questions, no LFS
 *   line in 「写」; they live in `references/design.md`.
 * - Whether design archive assets go through Git LFS is judged by git (`git check-attr filter`, which counts the parent directories'
 *   `.gitattributes` too), in design.md step 1 only; the survey points there and does not read `<项目目录>/.gitattributes`.
 * - The evaluation steps say `EVAL.md` is at the code repository root and setup does not commit it.
 * - The five device / repo tasks sit in one 「定时任务」 section.
 * - The weekly design sweep `design-sweep-<仓库名>` is a row of that table, done once design is connected; its steps and the
 *   one prompt template live in `references/weekly-design-sweep.md`, and the template carries the three parameters the sweep
 *   stops without (project directory, code directory and base branch) plus how the dev server starts
 *   (spec design-studio-sweep-acceptance, 「prompt 带哪些参数」).
 *
 * SETUP_MODULES_DOCS_ROOT points the test at another copy of the plugin (the text before the change) to see it fail first.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = process.env.SETUP_MODULES_DOCS_ROOT ?? join(here, '..');
const dir = join(root, 'skills', 'engineering', 'setup');
const read = (...p) => readFileSync(join(dir, ...p), 'utf8');
const body = (doc) => doc.split(/^---\s*$/m).slice(2).join('---');
const section = (doc, name) => doc.match(new RegExp(`^## ${name}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'))?.[1] ?? '';

const SETUP = body(read('SKILL.md'));

test('「模块」 lists design, evaluation in that order, each with its skill and an opening steps link', () => {
  const m = section(SETUP, '模块');
  assert.ok(m, 'setup has a 「模块」 section');
  const parts = [
    ['**设计**', 'design-studio:design-overall', 'references/design.md'],
    ['**评测**', 'ai-eval:eval-setup', 'references/eval.md'],
  ];
  let last = -1;
  for (const [name, skill, link] of parts) {
    const at = m.indexOf(name);
    assert.ok(at > last, `${name} comes after the previous part`);
    last = at;
    const row = m.slice(at).split('\n')[0];
    assert.ok(row.includes(`\`${skill}\``), `${name} is asked by ${skill}`);
    assert.ok(row.includes(`(${link})`), `${name} points at ${link}`);
    assert.ok(existsSync(join(dir, link)), `${link} exists`);
  }
  assert.match(m, /skill 清单/, 'whether a part is asked is read from the session skill list');
  assert.match(m, /^完成条件：/m);
});

test('design left the core: no Mobbin preflight row, no UI question, no LFS line in 「写」', () => {
  assert.doesNotMatch(read('references', 'preflight-table.md'), /\| Mobbin/);
  assert.doesNotMatch(read('references', 'questions.md'), /做不做 UI 设计/);
  assert.doesNotMatch(section(SETUP, '写'), /LFS/);
  const design = read('references', 'design.md');
  assert.match(design, /Git LFS/);
  assert.match(design, /Mobbin/);
});

test('design.md step 1 asks git with `git check-attr filter`, not the project directory file alone', () => {
  const design = read('references', 'design.md');
  assert.match(design, /git check-attr filter/, 'the judgement is git check-attr filter');
  for (const f of ['a.png', 'a.gif', 'a.webm']) assert.ok(design.includes(`docs/design/prod/pages/x/assets/${f}`), `${f} is one of the sample paths`);
  assert.doesNotMatch(design, /\.gitattributes`[^\n。]*已有这几条就跳过/, 'skipping is not hung on the project directory file');
  assert.match(design, /按 git 的判定/, 'the completion condition follows what git says');
});

test('survey.md no longer reads the project directory .gitattributes and points the design part at design.md', () => {
  const survey = read('references', 'survey.md');
  assert.doesNotMatch(survey, /`<项目目录>\/\.gitattributes` 的 LFS 规则/, 'no LFS judgement from the project directory file');
  assert.doesNotMatch(survey.split('项目目录里读')[1] ?? '', /\.gitattributes/, 'the project directory reading list has no .gitattributes');
  const row = survey.split('\n').find((l) => l.includes('已接过的')) ?? '';
  assert.match(row, /design\.md/, 'the 已接过的 line points at design.md');
});

test('the evaluation steps say EVAL.md is at the code repository root and setup does not commit it', () => {
  const ev = read('references', 'eval.md');
  assert.match(ev, /`ai-eval:eval-setup`/);
  assert.match(ev, /`EVAL.md`[^\n]*代码仓库根/);
  assert.match(ev, /setup 不替人提交/);
});

test('the four tasks sit in one 「定时任务」 section', () => {
  const t = section(SETUP, '定时任务');
  for (const f of ['replay-runner.md', 'weekly-dreaming.md', 'weekly-triage.md', 'weekly-design-sweep.md']) assert.ok(t.includes(`references/${f}`), f);
  for (const old of ['规则回放 runner', '每周对账', '每周分拣', '调度']) assert.equal(section(SETUP, old), '', `no separate 「${old}」 section`);
});

test('the weekly design sweep is a row of 「定时任务」, done in the design part, its steps in weekly-design-sweep.md', () => {
  const row = section(SETUP, '定时任务').split('\n').find((l) => l.includes('design-sweep-<仓库名>')) ?? '';
  assert.ok(row, 'the 「定时任务」 table has a design-sweep-<仓库名> row');
  assert.ok(row.includes('`design-studio:sweep`'), 'the row names the skill the task starts');
  assert.ok(row.includes('(references/weekly-design-sweep.md)'), 'the row points at its steps');
  assert.match(row, /设计/, 'the row says it waits for the design part');
  assert.ok(existsSync(join(dir, 'references', 'weekly-design-sweep.md')), 'weekly-design-sweep.md exists');
  assert.match(read('references', 'design.md'), /\(weekly-design-sweep\.md\)/, 'the design part has the step that points at it');
});

test('the sweep prompt template carries the required parameters and the idea-loop side fills', () => {
  const ref = existsSync(join(dir, 'references', 'weekly-design-sweep.md')) ? read('references', 'weekly-design-sweep.md') : '';
  const tpl = section(ref, 'prompt 模板').match(/```\n([\s\S]*?)```/)?.[1] ?? '';
  assert.ok(tpl, 'weekly-design-sweep.md has a 「prompt 模板」 section with one fenced template');
  assert.match(tpl, /^\/design-studio:sweep/m, 'the template starts the sweep skill');
  for (const [what, re] of [['project directory', /^项目目录：/m], ['code directory', /^代码目录：/m], ['base branch', /基准分支：/], ['dev server', /^开发服务：/m]]) {
    assert.match(tpl, re, `the template carries the ${what}`);
  }
  for (const fill of ['`dyna home commit', '`idea-loop:issues`', '『推送』']) assert.ok(tpl.includes(fill), `the template fills ${fill}`);
  assert.doesNotMatch(ref, /`DESIGN\.md` 的建议记下/, 'weekly-design-sweep.md no longer mentions DESIGN.md advice');
  assert.doesNotMatch(tpl, /开 PR 的做法|`idea-loop:pr`/, 'the sweep prompt template no longer carries PR instructions');
  assert.match(ref, /`design-sweep-<仓库名>`/, 'the task id');
  assert.match(ref, /不装[^\n]*prompt/, 'a refusal still hands the prompt over');
});

test('wiki-conventions drops retired design/library/ and sweep advice wording', () => {
  const wiki = readFileSync(join(root, 'skills', 'productivity', 'wiki-conventions', 'SKILL.md'), 'utf8');
  assert.doesNotMatch(wiki, /design\/library\//, 'wiki-conventions still lists design/library/');
  const sweepRow = wiki.split('\n').find((l) => l.includes('design/sweep.json')) ?? '';
  assert.ok(sweepRow, 'wiki-conventions keeps design/sweep.json row');
  assert.doesNotMatch(sweepRow, /建议/, 'design/sweep.json row still mentions 建议');
});
