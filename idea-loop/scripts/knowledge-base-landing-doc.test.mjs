// The knowledge base lives in the project directory (home); every change to it is committed to home's main
// with `dyna home commit`, which stages only the files it is given (docs/spec/skills-read-home, ticket 04).
// Code PRs and issue branches carry code only. The rule is written once, in wiki-conventions「知识库落地」;
// the places that used to land a stage on a work branch, or open a docs-only PR, point at it instead.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

function files(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) files(p, out);
    else if (p.endsWith('.md')) out.push(p);
  }
  return out;
}
const docs = [...files(join(root, 'skills')), ...files(join(root, 'agents')), join(root, 'README.md')];

test('no skill, agent or README lands knowledge-base changes on a work branch or opens a docs-only PR', () => {
  const banned = [
    /git add -f/,
    /跟代码(在)?同一个 ?PR/,
    /跟代码一个 PR/,
    /同一个 PR 里合进主分支/,
    /(?<!不)(单独)?开\*{0,2}(spec|设计) PR/,
    /经设计 PR/,
    /提交在(这个)?(需求的)?工作分支上/,
    /只改 ?`?docs\/?`? 的 PR/,
    /只改知识库的 PR/,
    /docs-only (spec )?PR/i,
    /a design PR/,
    /the design PR/,
    /through a docs-only/i,
  ];
  const hits = [];
  for (const f of docs) {
    const text = readFileSync(f, 'utf8');
    for (const re of banned) if (re.test(text)) hits.push(`${relative(root, f)}: ${re}`);
  }
  assert.deepEqual(hits, []);
});

test('the places that used to land a stage on its own point at wiki-conventions「知识库落地」', () => {
  for (const f of [
    'skills/engineering/to-spec/references/land-on-main.md',
    'skills/engineering/issue-session/references/draft-spec.md',
    'skills/engineering/issue-session/SKILL.md',
    'skills/engineering/issue-session/references/design-session.md',
    'skills/engineering/pr-review/references/design-change.md',
    'skills/engineering/pr-review/SKILL.md',
    'skills/productivity/retro/SKILL.md',
  ]) assert.match(read(f), /知识库落地/, `${f} does not point at 知识库落地`);
});

test('wiki-conventions「知识库落地」: commit straight to home, only the listed files, a failed push does not block', () => {
  const md = read('skills/productivity/wiki-conventions/SKILL.md');
  const at = md.indexOf('## 知识库落地');
  const rule = md.slice(at, md.indexOf('\n## ', at + 5));
  assert.match(rule, /dyna home commit/);
  assert.match(rule, /只提交列出的文件/);
  assert.match(rule, /home 没推上去/);
  assert.match(rule, /流程照走/);
  for (const artifact of ['spec', 'raw', '工单', '冻结的设计', '设计档案', 'dreaming', '「不做」记录', 'retro', '效果报告']) assert.ok(rule.includes(artifact), artifact);
  assert.match(rule, /代码 PR 合并成功后才跑归档命令/);
  assert.match(rule, /`delta\/`/);
  assert.match(rule, /回退那次提交/);
  assert.doesNotMatch(rule, /git revert/, 'the rule states the outcome, not the command');
  assert.match(rule, /代码 PR 里只有代码/);
});

test('wiki-conventions「知识库落地」: a multi-repository project lands on the issue branch, dyna merges it into main on close; one-repository projects still commit to main', () => {
  // docs/spec/multi-repo-orchestration, ticket 05: the rule says which branch, the merge itself sits behind the pointer
  const md = read('skills/productivity/wiki-conventions/SKILL.md');
  const at = md.indexOf('## 知识库落地');
  const rule = md.slice(at, md.indexOf('\n## ', at + 5));
  assert.match(rule, /提交到 home 的 main/);
  assert.match(rule, /多仓库项目落在 issue 分支上[^\n]*关闭时 dyna 合进 main/);
  assert.match(rule, /完成条件[^\n]*多仓库项目：issue 分支上/);
  assert.match(md, /\*\*主会话开在 home 的 worktree 里\*\*[^\n]*合进 main[^\n]*\[references\/home-worktree\.md\]/);
  const ref = read('skills/productivity/wiki-conventions/references/home-worktree.md');
  assert.match(ref, /done 或 canceled[^\n]*合进 home 的主分支并推送/);
  assert.match(ref, /docs\/spec\/index\.md/);
  assert.match(ref, /没合进/);
  assert.match(ref, /--keep-branch/);
});

test('a Linear multi-repository issue closed without dyna issues set: who runs dyna home merge-issue, at which step; a conflict stop is rerun with it', () => {
  // docs/spec/multi-repo-orchestration, ticket 05 review round 1 S2: Linear's integration or MCP closes the issue
  const linear = read('skills/engineering/issues/references/linear.md');
  assert.match(linear, /多仓库项目[^\n]*dyna home merge-issue <号>/);
  assert.match(linear, /pr-review[^\n]*合并[^\n]*Done[^\n]*merge-issue|merge-issue[^\n]*pr-review[^\n]*合并/);
  assert.match(linear, /save_issue[^\n]*(Canceled|canceled)[^\n]*merge-issue|merge-issue[^\n]*save_issue/);
  const ref = read('skills/productivity/wiki-conventions/references/home-worktree.md');
  assert.match(ref, /Linear[^\n]*dyna home merge-issue/);
  assert.match(ref, /解完冲突[^\n]*重跑[^\n]*merge-issue|merge-issue[^\n]*重跑/);
});

test('an issue session cuts no branch for triage: the spec goes to home, the branch comes with the first code', () => {
  // 「接分支，开 draft PR」的做法在 issue-session 的参考里，SKILL.md 只留一行指针
  const session = read('skills/engineering/issue-session/SKILL.md') + read('skills/engineering/issue-session/references/branch-and-pr.md');
  assert.match(session, /triage 会话不切分支/);
  assert.match(session, /branch: null/);
  assert.match(session, /spec 已提交到 home <提交号>/);
  assert.match(session, /从 `origin\/<主分支>` 新建/, 'a branch that exists nowhere is cut from the base branch');
  assert.match(session, /第一次要写代码/);
  assert.doesNotMatch(session, /spec、设计、工单和代码都提交在这一条分支上/);
  assert.doesNotMatch(session, /git push -u origin issue\/<号>-<slug>`，`issues set <docs> todo/);
});

test('pr-review merge archives after the code PR merged, then deletes the tickets, both committed to home', () => {
  const merge = read('skills/engineering/pr-review/references/merge.md');
  const deliver = read('skills/engineering/pr-review/references/deliver.md');
  assert.match(merge, /代码 PR 合并成功之后才动/);
  assert.match(merge, /## 合并后归档并删工单/);
  assert.match(merge, /dyna design archive write/);
  assert.match(merge, /dyna home commit/);
  assert.match(merge, /tickets\//);
  assert.doesNotMatch(deliver, /先推删工单的 docs 提交/);
});

test('the PR description refers to the spec by title, path in home and a summary, without a link', () => {
  const skill = read('skills/engineering/pr/SKILL.md');
  assert.match(skill, /spec、工单只写标题、home 里的路径和一句摘要，不放链接/);
  const d = read('skills/engineering/pr/references/description.md');
  assert.doesNotMatch(d, /\[<spec 标题>\]\(<链接>\)/);
});

test('dreaming, retro and the SEO results report commit straight to home', () => {
  for (const f of [
    'skills/productivity/dreaming/SKILL.md',
    'skills/productivity/retro/SKILL.md',
    'skills/seo/seo-scan/references/results-report.md',
  ]) assert.match(read(f), /commit/, `${f} does not commit to home`);
  assert.doesNotMatch(read('skills/seo/seo-scan/references/results-report.md'), /worktree add|gh pr create/);
});

test('setup builds docs/ in the project directory and commits it to home; there is no question about keeping the knowledge base elsewhere', () => {
  const q = read('skills/engineering/setup/references/questions.md');
  assert.doesNotMatch(q, /要不要知识库/);
  const setup = read('skills/engineering/setup/SKILL.md');
  assert.match(setup, /`<docs>` 骨架：/);
  assert.match(setup, /dyna home commit/);
  assert.doesNotMatch(setup, /知识库选了仓库外/);
});
