/**
 * Tripwire — the PR flow of the issue model (spec issue-model, ticket 04): from spec to merge, a PR is
 * opened when implementation starts (draft), one per repository the issue touches, and the issue is done
 * only when all of them are merged. A spec has no status of its own. One issue can change several repositories: one PR
 * in each, and the rule for in-review / done is written once, in issues.
 *
 * Before: to-spec flipped the spec through 草稿 / 审核中 / 正式, to-ticket flipped it to 实现中, implement
 * opened the PR at the very end, pr-review's deliver step flipped it to 完成. These checks pin the
 * sentences that carry the change, and that no skill or script this ticket touched still names an old
 * state or `spec-status`.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');
const skillDir = (...p) => join(root, 'skills', ...p);

function mdFiles(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) mdFiles(p, out);
    else if (p.endsWith('.md')) out.push(p);
  }
  return out;
}

/** From a heading line to the next heading of the same or higher level. */
function section(doc, heading) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.replace(/\s+$/, '') === heading);
  assert.ok(start >= 0, `no "${heading}"`);
  const level = heading.match(/^#+/)[0].length;
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => { const h = l.match(/^(#+)\s/); return h && h[1].length <= level; });
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

const OLD_STATES = ['待验证', '验证中', '审核中', '待设计', '设计中', '待实现', '实现中', '搁置'];
const SPEC_STATUS_WORDS = /`(草稿|正式|完成)`/;

const touchedDocs = [
  ...mdFiles(skillDir('engineering', 'to-spec')),
  ...mdFiles(skillDir('engineering', 'to-ticket')),
  ...mdFiles(skillDir('engineering', 'implement')),
  ...mdFiles(skillDir('engineering', 'pr')),
  ...mdFiles(skillDir('engineering', 'pr-review')),
];
// The command line's code those two scripts became (dyna/internal/pr, dyna/internal/dreaming), outside the plugin.
const touchedScripts = [join(root, '..', 'dyna', 'internal', 'dreaming', 'table.go'), join(root, '..', 'dyna', 'internal', 'pr', 'loop.go')];

test('no skill or script of this slice names an old state, a spec status or spec-status', () => {
  const hits = [];
  for (const f of [...touchedDocs, ...touchedScripts]) {
    const text = readFileSync(f, 'utf8');
    for (const old of OLD_STATES) if (new RegExp(`${old}(?!途)`).test(text)) hits.push(`${relative(root, f)}: ${old}`);
    if (/spec-status/.test(text)) hits.push(`${relative(root, f)}: spec-status`);
    if (SPEC_STATUS_WORDS.test(text)) hits.push(`${relative(root, f)}: ${text.match(SPEC_STATUS_WORDS)[0]}`);
  }
  assert.deepEqual(hits, []);
});

test('to-spec: no status in the frontmatter, no handoff / route / spec status flips; what waits for a human stays in the spec', () => {
  const md = read('skills/engineering/to-spec/SKILL.md');
  assert.doesNotMatch(md, /`status:/);
  assert.doesNotMatch(md, /\bhandoff\b|\broute\b/);
  assert.match(md, /type: spec/);
  assert.match(md, /`issues`/);
  assert.match(md, /需要 grill/);
  assert.match(md, /待定/);
  // the no-issue branch lives in its own reference, references/no-issue.md
  assert.match(md + read('skills/engineering/to-spec/references/no-issue.md'), /issues new/, 'a spec that covers no issue still gets an entry in the tracker');
  assert.doesNotMatch(md, /issues open|issue-verify/);
  const land = read('skills/engineering/to-spec/references/land-on-main.md');
  assert.doesNotMatch(land, /advance|reconcile/, 'labels are not attached by this step any more');
});

test('to-ticket: does not flip the spec; a ticket names its 仓库 only in a multi-repository project', () => {
  const md = read('skills/engineering/to-ticket/SKILL.md');
  assert.doesNotMatch(md, /\bset <docs>/);
  assert.match(md, /\*\*仓库\*\*一行只在多仓库项目写/);
});

test('pr: 「开 draft PR」 opens the one draft PR before the tickets are cut, Refs in the body', () => {
  const md = read('skills/engineering/pr/SKILL.md');
  const open = section(md, '## 开 draft PR');
  assert.match(open, /多仓库项目[^\n]*一个仓库的分支有第一个落地的提交时才开它的 PR，`<owner\/repo>` 取「仓库」表那一行[^\n]*每个都记进 `prs\.md`/, 'a multi-repository project opens one PR per repository');
  assert.match(open, /`<owner\/repo>` 取 `where` 输出的 `repo`/);
  assert.match(open, /dyna pr open <owner\/repo> --base/);
  assert.doesNotMatch(open, /gh pr create/);
  assert.match(open, /`Refs <owner>\/<repo>#<号>`/);
  assert.match(open, /\[<号>\]/);
  assert.match(open, /`Linear: <号>`/);
  assert.match(open, /prs\.md/);
});

test('issue-session 「实现」 runs cut the branch → draft PR → cut tickets → implement, in that order', () => {
  const md = read('skills/engineering/issue-session/SKILL.md');
  const impl = section(md, '## 实现');
  const pr = impl.indexOf('开 draft PR');
  const tickets = impl.indexOf('idea-loop:to-ticket');
  const implement = impl.indexOf('idea-loop:implement');
  assert.ok(pr >= 0 && pr < tickets && tickets < implement, 'draft PR, then to-ticket, then implement');
  assert.match(impl, /^1\. \*\*接分支，开 draft PR\*\*/m);
  assert.match(impl, /^2\. \*\*切工单\*\*/m);
  assert.match(impl, /^3\. \*\*做\*\*/m);
  assert.match(impl, /references\/branch-and-pr\.md/);
  assert.match(read('skills/engineering/issue-session/references/branch-and-pr.md'), /idea-loop:pr`，照它的「开 draft PR」/);
});

test('implement: before dispatching it checks the PRs are there (opening any that are missing), in-progress; ready flips to in-review', () => {
  const md = read('skills/engineering/implement/SKILL.md');
  // the branches behind pointers live in implement's own references
  const startOfRun = read('skills/engineering/implement/references/start-of-run.md');
  const stopRef = read('skills/engineering/implement/references/stop-and-resume.md');
  const landingRef = read('skills/engineering/implement/references/landing-branches.md');
  const open = section(md, '## 开工：先开 PR') + '\n' + startOfRun;
  assert.ok(md.indexOf('## 开工：先开 PR') < md.indexOf('## 派工'), 'the PR check comes before dispatching');
  assert.match(open, /「开 draft PR」/);
  // 开 draft PR 的命令、正文写法、Linear 前缀、一仓库一个只在 pr 里写一次，implement 只指过去
  assert.doesNotMatch(open, /gh pr create/);
  assert.doesNotMatch(open, /Refs <owner>/);
  assert.doesNotMatch(open, /Linear: <号>/);
  assert.doesNotMatch(open, /各一个/);
  assert.match(open, /issues set <docs> in-progress/);
  const ending = section(md, '## 没活了就停下') + '\n' + stopRef;
  assert.doesNotMatch(ending, /还没有 PR/, 'the PR is opened at the start, not at the end');
  assert.match(md + stopRef, /dyna pr ready <owner\/repo> <PR 号>/);
  assert.match(md + stopRef, /issues set <docs> in-review/);
  assert.match(md + landingRef, /idea-loop:issues[^\n]*开一个 issue/);
});

test('implement and implementer: a multi-repository ticket gets three inputs per repository and gives one commit per repository, one trailer', () => {
  const md = read('skills/engineering/implement/SKILL.md');
  assert.doesNotMatch(md, /## 多个仓库/, 'the multi-repository branch is a pointer, not a section of SKILL.md');
  assert.match(section(md, '## 派工'), /多仓库项目，这张改的每个仓库三样：嵌入 worktree 和仓库 `AGENTS\.md` 的绝对路径、起点 SHA；每个仓库各一个 commit、trailer 相同才算交齐，核对、落地读 \[references\/multi-repo\.md\]/);
  const multi = read('skills/engineering/implement/references/multi-repo.md');
  assert.match(multi, /子代理不自动注入仓库的规矩[^\n]*绝对路径/);
  assert.match(multi, /逐个快进那个嵌入 worktree/);
  assert.match(multi, /idea-loop:pr` 的「开 draft PR」在这个仓库开一个/);
  const agent = read('agents/implementer.md');
  assert.match(agent, /多仓库项目另有每个仓库三样：嵌入 worktree 和 `AGENTS\.md` 的绝对路径、起点 SHA；有就先读 `multi-repo-tickets\.md`/);
  assert.match(agent, /多仓库：每个要改的仓库各压一个 commit，trailer 相同/);
  const tickets = read('skills/engineering/implement/references/multi-repo-tickets.md');
  assert.match(tickets, /每个仓库压成一个 commit，trailer 一字不差相同/);
  assert.match(tickets, /没列的仓库一个提交也没有/);
});

test('multi-repository: the one-PR sentences of implement, pr and the Linear reference are scoped to a single repository or judged per repository', () => {
  const lineWith = (doc, needle) => doc.split('\n').find((l) => l.includes(needle)) ?? '';
  const implement = read('skills/engineering/implement/SKILL.md');
  assert.match(lineWith(section(implement, '## 前提'), '一个 PR'), /多仓库/, '「一份 spec 一条分支、一个 PR」 names the multi-repository case');
  assert.match(lineWith(section(implement, '## 开工：先开 PR'), 'PR 开齐'), /单仓库/, 'the PR check before dispatching is for a single repository');
  const startOfRun = read('skills/engineering/implement/references/start-of-run.md');
  assert.match(lineWith(startOfRun, '**PR 在**'), /多仓库项目[^\n]*multi-repo\.md/, 'a multi-repository run skips the PR check and is pointed at multi-repo.md');
  const open = section(read('skills/engineering/pr/SKILL.md'), '## 开 draft PR');
  assert.doesNotMatch(open, /prs\.md` 已在就是开过了/, 'prs.md existing does not mean the second repository has its PR');
  assert.match(open, /prs\.md` 里已有这个仓库的 PR 就是开过了/);
  const linear = read('skills/engineering/issues/references/linear.md');
  assert.doesNotMatch(linear, /一个 issue 一个会话、一个 PR/);
  assert.match(linear, /一个 issue 一个会话[^\n]*每个改到的仓库一个 PR/);
});

test('pr: one PR in each repository the issue changes; when it is in-review / done is written once, in issues', () => {
  const pr = read('skills/engineering/pr/SKILL.md');
  assert.match(pr, /一个 issue 在它改到的每个仓库一个 PR（单仓库项目就是一个 issue 一个 PR）/);
  assert.match(pr, /什么时候 in-review、done 照 `idea-loop:issues`/);
  assert.doesNotMatch(pr, /主 PR/);
  const issues = read('skills/engineering/issues/SKILL.md');
  assert.match(issues, /\*\*一个 issue 几个 PR\*\*[^\n]*全部 ready 才 in-review，全部合并才 done/);
  const review = read('skills/engineering/pr-review/SKILL.md');
  assert.match(review, /`idea-loop:issues`「一个 issue 几个 PR」/);
  for (const [name, text] of [['pr', pr], ['pr-review', review]]) assert.doesNotMatch(text, /全部 ready 才|全部合并才/, `${name} repeats the rule issues owns`);
  const report = read('skills/engineering/pr-review/references/review-report.md');
  assert.doesNotMatch(report, /几个仓库的 PR/);
  assert.match(report, /来自实现 · 第 N 次/);
});

test('pr-review: a round looks at the issue\'s PR; deliver does not flip a spec; merge merges it and ends with set done', () => {
  const skill = read('skills/engineering/pr-review/SKILL.md');
  assert.match(skill, /这个 issue 的 PR/);
  const deliver = read('skills/engineering/pr-review/references/deliver.md');
  assert.doesNotMatch(deliver, /spec-status|翻完成|docs\(spec\): <spec-slug> 完成/);
  assert.doesNotMatch(deliver, /删掉这个 PR 落地的工单文件/, 'the tickets are deleted after the code PR merged, not before the report');
  const merge = read('skills/engineering/pr-review/references/merge.md');
  assert.match(merge, /删掉这份 spec 的 `<项目目录>\/docs\/spec\/<spec-slug>\/tickets\/`/);
  assert.match(merge, /\*\*合并\*\*：`dyna pr merge <owner\/repo> <PR 号> --method/);
  assert.match(merge, /PR 合并后[^。\n]*set <docs> done/);
  assert.match(merge, /合并统一在[^。\n]*issue 会话/);
});

test('the closed set of 文档 dispositions drops the three that moved a spec between old statuses', () => {
  const src = readFileSync(join(root, '..', 'dyna', 'internal', 'dreaming', 'table.go'), 'utf8');
  for (const gone of ['标搁置', '去审核', '去设计']) assert.ok(!src.includes(gone), gone);
});
