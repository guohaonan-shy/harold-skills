/**
 * Tripwire — issues on Linear are read and written through the same `dyna issues` commands as on GitHub, and the
 * skills say so in one place. `references/linear.md` keeps only what each field is on Linear, the priority numbers
 * and the key; setup asks which platform the issues are on, checks the key and reads the team through `labels`, and
 * has a Linear template; the session points at linear.md instead of repeating it; retro opens plugin issues through
 * `issues new --repo`. The connector tools are kept out by linear-no-connector-doc.test.mjs.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');
const eng = (...p) => read('skills', 'engineering', ...p);
const linear = eng('issues', 'references', 'linear.md');

test('linear.md points at the issues skill\'s 命令 section and --help for operations instead of listing them, and routes stages through dyna issues', () => {
  const ops = linear.split(/^## 每个操作$/m)[1].split(/^## /m)[0].trim();
  assert.equal(ops, '操作都是 GitHub 项目上的同名 `dyna issues` 命令，用法看 `issues` 的「命令」节与 `--help`。');
  assert.match(eng('issues', 'SKILL.md'), /^## 命令$[\s\S]*dyna issues --help/m, 'the issues skill\'s 命令 section catches the pointer');
  assert.doesNotMatch(linear, /mcp__|[0-9a-f]{8}-[0-9a-f]{4}-/, 'tool names carry no prefix');
  assert.match(linear, /阶段由它按项目 `ISSUE_TRACKER\.md` 对照表读写/);
  assert.doesNotMatch(linear, /--from=|谁翻状态|不手翻 in-review、done/);
  assert.match(linear, /缺 Linear key/);
  assert.match(linear, /LINEAR_API_KEY/);
  assert.match(linear, /dyna issues login --linear/);
  for (const row of ['P0 | 1', 'P1 | 2', 'P2 | 3', 'P3 | 4']) assert.ok(linear.includes(row), `priority map ${row}`);
  assert.match(linear, /ISSUE_TRACKER\.md/);
});

test('issues SKILL: stages go through dyna issues on both platforms; the old 「脚本还不接」 is gone', () => {
  const md = eng('issues', 'SKILL.md');
  const opening = md.split(/^## /m)[0];
  assert.match(opening, /阶段只走 `dyna issues`/);
  assert.doesNotMatch(opening, /Linear 用 MCP/);
  assert.doesNotMatch(md, /脚本还不接/);
  assert.doesNotMatch(linear, /脚本还不接/);
});

test('setup asks which platform the issues are on, surveys it, and has a Linear template and branch', () => {
  const questions = eng('setup', 'references', 'questions.md');
  assert.match(questions, /issue 在哪个平台/);
  assert.match(questions, /Linear/);
  assert.match(eng('setup', 'references', 'survey.md'), /issue 在哪个平台/);
  const tpl = eng('setup', 'references', 'issue-tracker-linear.md');
  assert.match(tpl.match(/^# (.+)$/m)[1], /linear/i, 'the template names Linear in its first heading (what `dyna issues` reads as the platform)');
  assert.match(tpl, /^\| 阶段 \| 写成 \| 也认作 \|/m, 'the template uses the new stage map table columns');
  assert.match(tpl, /^triage：用 \/ 不用$/m);
  assert.doesNotMatch(tpl, /^## 仓库$/m);
  assert.match(tpl, /^## 分类 label$/m);
  assert.match(tpl, /Linear: <号>/);
  assert.match(tpl, /Urgent/);
  const md = eng('setup', 'SKILL.md');
  assert.match(md, /issue-tracker-linear\.md/);
  assert.match(md, /linear-setup\.md/);
  assert.match(md, /Linear 项目\*\*[^\n]*不建 GitHub label/, 'a Linear project builds no GitHub labels');
  assert.match(md, /issue-tracker\.md\]/, 'the file table still lists the GitHub template');
  const steps = eng('setup', 'references', 'linear-setup.md');
  // the key is the human's: dyna lists the teams once it is there, and reads the team (Parent auto-close included) with no question
  assert.match(steps, /dyna issues labels <docs> --linear`，列出团队就算接上/);
  assert.match(steps, /dyna issues login --linear/);
  assert.match(steps, /LINEAR_API_KEY/);
  assert.match(steps, /key 不经过会话/);
  assert.match(steps, /dyna issues labels <docs> --linear --team=<KEY>/);
  assert.match(steps, /autoCloseParentIssues/);
  assert.match(steps, /`null`[^\n]*没开/);
  assert.doesNotMatch(steps, /『向人提问』|https:\/\/mcp\.linear\.app|『调用 MCP』/);
  assert.match(steps, /人确认再写/);
  for (const f of ['questions.md', 'survey.md']) assert.match(eng('setup', 'references', f), /LINEAR_API_KEY/, f);
});

test('the session points at the issues skill\'s Linear way; triage (skill and agent) only say the key format; dispatch uses dyna issues uniformly; none repeats tool parameters', () => {
  assert.match(eng('issue-session', 'SKILL.md'), /`idea-loop:issues` 的 Linear 做法/, 'issue-session does not point at the issues skill\'s Linear way');
  for (const [name, md] of [
    ['issue-session', eng('issue-session', 'SKILL.md')],
    ['issue-triage', eng('issue-triage', 'SKILL.md')],
    ['issue-triager', read('agents', 'issue-triager.md')],
  ]) {
    assert.doesNotMatch(md, /references\/linear\.md/, `${name} reads another skill's private reference`);
    assert.doesNotMatch(md, /includeRelations|addLabels|removeLabels|orderBy/, `${name} repeats tool parameters`);
  }
  const dispatch = eng('issue-dispatch', 'SKILL.md');
  assert.doesNotMatch(dispatch, /`idea-loop:issues` 的 Linear 做法/);
  assert.match(dispatch, /Linear 项目跳过 `dyna issues labels`/);
  assert.match(eng('issue-session', 'SKILL.md'), /读写 issue（含阶段）与 GitHub 项目同一套 `dyna issues` 命令/);
});

test('retro opens plugin issues through issues new --repo, not gh issue create', () => {
  const md = read('skills', 'productivity', 'retro', 'SKILL.md');
  assert.match(md, /issues new … --repo=/);
  assert.doesNotMatch(md, /gh issue create -R/);
});

test('duplicates are one command, set canceled --duplicate-of, in linear.md, the issues skill and the Linear template', () => {
  assert.match(linear, /set canceled --duplicate-of/);
  assert.match(eng('issues', 'SKILL.md'), /\| canceled \|[^\n]*--duplicate-of=<原号>/);
  assert.match(eng('setup', 'references', 'issue-tracker-linear.md'), /set canceled <号> --duplicate-of=<原号>/);
});

test('README says Linear is supported through dyna issues and a personal key', () => {
  const md = read('README.md');
  assert.match(md, /Issues on Linear/);
  assert.match(md, /LINEAR_API_KEY/);
  assert.match(md, /dyna issues login --linear/);
});
