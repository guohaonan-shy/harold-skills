/**
 * Tripwire — issues on Linear are read and written through the Linear MCP, and the skills say so in one place.
 * `references/linear.md` names the MCP tools and `issues check --from`; setup asks which platform the issues are
 * on and has a Linear template; session, dispatch and triage point at linear.md instead of repeating tool
 * parameters; retro opens plugin issues through `issues new --repo`. Whether a session follows the wording is
 * left to the dogfood on a real Linear team.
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

test('linear.md names every MCP tool it relies on, with no connection prefix, and routes stages through dyna issues', () => {
  for (const tool of ['get_issue', 'list_issues', 'save_issue', 'save_comment', 'list_comments', 'list_issue_statuses', 'list_issue_labels', 'list_teams', 'get_team']) {
    assert.ok(linear.includes(`\`${tool}\``), `linear.md does not name ${tool}`);
  }
  assert.doesNotMatch(linear, /mcp__|[0-9a-f]{8}-[0-9a-f]{4}-/, 'tool names carry no prefix');
  assert.match(linear, /阶段由 `dyna issues` 按项目 `ISSUE_TRACKER\.md` 对照表读写/);
  assert.doesNotMatch(linear, /--from=|谁翻状态|不手翻 in-review、done/);
  assert.match(linear, /issues body/);
  assert.match(linear, /缺 Linear key/);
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
  // the connecting is a capability: the steps name the MCP address and the capabilities, the how is in the machine's own runtime description
  assert.match(steps, /https:\/\/mcp\.linear\.app\/mcp/);
  assert.match(steps, /『调用 MCP』/);
  assert.match(steps, /『装与设置』/);
  for (const tool of ['list_teams', 'list_issue_statuses', 'get_team', 'list_issue_labels']) assert.ok(steps.includes(tool), tool);
  assert.match(steps, /人确认再写/);
});

test('session and triage (skill and agent) each point at the issues skill\'s Linear way; dispatch uses dyna issues uniformly; none repeats tool parameters', () => {
  for (const [name, md] of [
    ['issue-session', eng('issue-session', 'SKILL.md')],
    ['issue-triage', eng('issue-triage', 'SKILL.md')],
    ['issue-triager', read('agents', 'issue-triager.md')],
  ]) {
    assert.match(md, /`idea-loop:issues` 的 Linear 做法/, `${name} does not point at the issues skill's Linear way`);
    assert.doesNotMatch(md, /references\/linear\.md/, `${name} reads another skill's private reference`);
    assert.doesNotMatch(md, /includeRelations|addLabels|removeLabels|orderBy/, `${name} repeats tool parameters`);
  }
  const dispatch = eng('issue-dispatch', 'SKILL.md');
  assert.doesNotMatch(dispatch, /`idea-loop:issues` 的 Linear 做法/);
  assert.match(dispatch, /Linear 项目跳过 `dyna issues labels`/);
  assert.match(eng('issue-session', 'SKILL.md'), /阶段照常用 `dyna issues`/);
});

test('retro opens plugin issues through issues new --repo, not gh issue create', () => {
  const md = read('skills', 'productivity', 'retro', 'SKILL.md');
  assert.match(md, /issues new … --repo=/);
  assert.doesNotMatch(md, /gh issue create -R/);
});

test('linear.md: newest first so the oldest takes the last page; duplicates flip canceled via dyna then set duplicateOf', () => {
  const md = read('skills', 'engineering', 'issues', 'references', 'linear.md');
  assert.match(md, /新的在前/);
  assert.match(md, /hasNextPage/);
  assert.match(md, /dyna issues set <docs> canceled <号> --comment=跟 <原号> 重复/);
  assert.match(md, /duplicateOf/);
  assert.match(eng('setup', 'references', 'issue-tracker-linear.md'), /duplicateOf/);
});

test('README says Linear is supported through the MCP', () => {
  const md = read('README.md');
  assert.match(md, /Linear MCP/);
  assert.match(md, /Issues on Linear/);
});
