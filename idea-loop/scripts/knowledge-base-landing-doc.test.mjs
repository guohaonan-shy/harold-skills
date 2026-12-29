// The knowledge base lives in the project directory (home); every change to it is committed to home's main
// with `dyna home commit`, which stages only the files it is given.
// Code PRs and issue branches carry code only. The rule is written once, in wiki-conventions「知识库落地」;
// the places that land a stage's output point at it instead of committing to a work branch or opening a docs-only PR.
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
    'skills/engineering/issue-session/references/own-worktree.md',
    'skills/engineering/issue-session/references/design-session.md',
    'skills/engineering/pr-review/references/design-change.md',
    'skills/engineering/pr-review/SKILL.md',
    'skills/productivity/retro/SKILL.md',
    'skills/engineering/issue-session/references/hold.md',
    'skills/engineering/issue-session/references/night-mode.md',
    'agents/issue-triager.md',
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
  for (const artifact of ['spec', 'raw', '工单', '定稿的设计产物', '设计档案', 'dreaming', '「不做」记录', 'retro']) assert.ok(rule.includes(artifact), artifact);
  assert.match(rule, /代码 PR 合并成功后才跑归档命令/);
  assert.match(rule, /`delta\/`/);
  assert.match(rule, /回退那次提交/);
  assert.doesNotMatch(rule, /git revert/, 'the rule states the outcome, not the command');
  assert.match(rule, /代码 PR 里只有代码/);
});

test('wiki-conventions「知识库落地」: a multi-repository project lands on the issue branch, dyna merges it into main on close; one-repository projects still commit to main', () => {
  // the rule says which branch; the merge itself sits behind the pointer
  const md = read('skills/productivity/wiki-conventions/SKILL.md');
  const at = md.indexOf('## 知识库落地');
  const rule = md.slice(at, md.indexOf('\n## ', at + 5));
  assert.match(rule, /提交到 home 的 main/);
  assert.match(rule, /多仓库项目落在 issue 分支上[^\n]*关闭时 dyna 合进 main/);
  assert.match(rule, /完成条件[^\n]*多仓库项目：issue 分支上/);
  assert.match(md, /\*\*主会话开在 home 的 worktree 里\*\*[^\n]*合进 main[^\n]*\[references\/home-worktree\.md\]/);
  const ref = read('skills/productivity/wiki-conventions/references/home-worktree.md');
  assert.match(ref, /done 或 canceled[^\n]*合进 home 的主分支并推送/);
  assert.match(ref, /各层自动生成的 `index\.md` 冲突由它重新生成/);
  assert.match(ref, /未解决冲突标记/);
  assert.match(ref, /dyna home merge-issue --help/);
  for (const layer of ['spec', 'adr', 'raw', 'domain', 'reference', 'records']) {
    assert.ok(!ref.includes(`\`${layer}\``), `home-worktree.md should point at dyna home merge-issue --help instead of listing layer ${layer}`);
  }
  assert.match(ref, /没合进/);
  assert.match(ref, /--keep-branch/);
});

test('a multi-repository issue closed by the platform without dyna issues set: merge.md and home-worktree.md run dyna home merge-issue, and a conflict stop is rerun with it', () => {
  const merge = read('skills/engineering/pr-review/references/merge.md');
  assert.match(merge, /已经是 done[^\n]*多仓库项目[^\n]*dyna home merge-issue <号>/);
  const ref = read('skills/productivity/wiki-conventions/references/home-worktree.md');
  assert.match(ref, /不是经这两条命令关的[^\n]*dyna home merge-issue <号>/);
  assert.doesNotMatch(ref, /Linear/);
  assert.match(ref, /解完冲突[^\n]*重跑[^\n]*merge-issue|merge-issue[^\n]*重跑/);
});

test('an issue session reuses an attached branch from triage and fast-forwards a base-only branch before coding', () => {
  const session = read('skills/engineering/issue-session/SKILL.md') + read('skills/engineering/issue-session/references/branch-and-pr.md');
  assert.match(session, /全程复用工作区与 `issue\/<号>-<slug>` 分支/);
  const own = read('skills/engineering/issue-session/references/own-worktree.md');
  assert.doesNotMatch(own, /--detach/);
  assert.match(own, /所有阶段统一加 `--branch <分支>`/);
  assert.match(session, /相对 `origin\/<基准分支>` 无新提交时，只快进对齐到最新基准分支/);
  assert.match(session, /有未合入提交时不强改历史/);
  assert.match(session, /避免基于过旧基准实现，也保留已有提交/);
  assert.doesNotMatch(session, /`git (?:rev-list|merge)\b/);
  assert.match(session, /branch: null/);
  assert.match(session, /spec 已提交到 home/);
  assert.match(session, /从 `origin\/<基准分支>` 新建[^\n]*`baseBranch`[^\n]*主分支/, 'a branch that exists nowhere is cut from the base branch');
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

test('dreaming and retro commit straight to home', () => {
  for (const f of [
    'skills/productivity/dreaming/SKILL.md',
    'skills/productivity/retro/SKILL.md',
  ]) assert.match(read(f), /commit/, `${f} does not commit to home`);
});

test('setup builds docs/ in the project directory and commits it to home; there is no question about keeping the knowledge base elsewhere', () => {
  const q = read('skills/engineering/setup/references/questions.md');
  assert.doesNotMatch(q, /要不要知识库/);
  const setup = read('skills/engineering/setup/SKILL.md');
  assert.match(setup, /`<docs>` 骨架：/);
  assert.match(setup, /dyna home commit/);
  assert.doesNotMatch(setup, /知识库选了仓库外/);
});
