/**
 * Tripwire — parent integration branch mode across idea-loop docs:
 * group.md defines both direct-to-main (default) and integration-branch (exception) modes without the old
 * "parent issue has no branch/PR" prohibition; worktree / branch / pr / pr-review / dispatch / orca runtime
 * align on baseBranch and PR target branch instead of hardcoding the main branch.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

test('group.md removes old absolute prohibition and defines both direct-to-main and integration-branch modes', () => {
  const doc = read('skills', 'engineering', 'issues', 'references', 'group.md');
  assert.doesNotMatch(doc, /没有分支、PR/, '旧的「父 issue 没有分支、PR」绝对禁止表述应移除');
  assert.doesNotMatch(doc, /分支从主分支拉，PR 合主分支/, '旧的「分支从主分支拉，PR 合主分支」绝对限制应移除');
  assert.match(doc, /直合主分支（默认）/);
  assert.match(doc, /集成分支（例外）/);
  assert.match(doc, /中间态不可进主分支/);
  assert.match(doc, /翻\s*`?in-progress`?\s*之?前[^\n]*issue\/<父号>-<slug>/);
  assert.match(doc, /汇总\s*draft\s*PR/);
  assert.match(doc, /只写父\s*issue/);
  assert.match(doc, /跨组依赖挂父单/);
  assert.match(doc, /dyna issues block add/);
  assert.match(doc, /baseBranch/);
});

test('issue-session worktree/branch references and pr SKILL.md align on dyna issues show baseBranch', () => {
  const ownWorktree = read('skills', 'engineering', 'issue-session', 'references', 'own-worktree.md');
  const branchAndPr = read('skills', 'engineering', 'issue-session', 'references', 'branch-and-pr.md');
  const prSkill = read('skills', 'engineering', 'pr', 'SKILL.md');

  assert.doesNotMatch(ownWorktree, /--base <主分支>/, 'own-worktree.md 不应硬编码 <主分支>');
  assert.match(ownWorktree, /dyna issues show[^\n]*baseBranch/);

  assert.doesNotMatch(branchAndPr, /origin\/<主分支>/, 'branch-and-pr.md 不应硬编码 origin/<主分支>');
  assert.match(branchAndPr, /dyna issues show[^\n]*baseBranch/);

  assert.match(prSkill, /dyna issues show[^\n]*baseBranch/);
});

test('pr-review SKILL.md and merge.md sync PR target branch and allow done on parent integration branch merge', () => {
  const prReview = read('skills', 'engineering', 'pr-review', 'SKILL.md');
  const merge = read('skills', 'engineering', 'pr-review', 'references', 'merge.md');

  assert.doesNotMatch(prReview, /PR 先合入最新主分支/, 'pr-review 不应写死合入最新主分支');
  assert.match(prReview, /PR 先合入最新目标分支/);
  assert.match(prReview, /dyna git merge origin\/<PR 目标分支>/);

  assert.doesNotMatch(merge, /先合入最新主分支/, 'merge.md 不应引用旧的主分支表述');
  assert.match(merge, /先合入最新目标分支/);
  assert.match(merge, /父集成分支/);
});

test('issue-dispatch SKILL.md and runtime/orca.md align on baseBranch and dyna session open', () => {
  const dispatch = read('skills', 'engineering', 'issue-dispatch', 'SKILL.md');
  const orca = read('runtime', 'orca.md');

  assert.match(dispatch, /baseBranch/);
  assert.match(orca, /--base origin\/<baseBranch>/);
  assert.match(orca, /自动解析/);
});
