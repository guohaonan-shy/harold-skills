import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (p) => readFileSync(join(root, p), 'utf8');
const section = (md, title) => {
  const start = md.indexOf(`\n## ${title}`);
  assert.ok(start >= 0, `没有「${title}」一节`);
  const end = md.indexOf('\n## ', start + 1);
  return md.slice(start, end < 0 ? undefined : end);
};

test('issue-session 收尾：交接保留工作区，关单才收回资源与归档', () => {
  const close = section(read('skills/engineering/issue-session/SKILL.md'), '收尾');
  const remove = close.indexOf('dyna worktree remove');
  const archive = close.indexOf('「会话收尾」');
  assert.ok(remove >= 0, '收尾里要有 dyna worktree remove');
  assert.ok(archive > remove, '归档在收回资源之后');
  assert.match(close, /仅 done、canceled 才/);
  const wrap = read('skills/engineering/issue-session/references/wrap-up.md');
  const handoff = section(wrap, '交接停下');
  assert.match(handoff, /triage → todo、triage → in-design、in-design → todo/);
  assert.match(handoff, /交回 triage \/ in-design/);
  assert.match(handoff, /dyna git push/);
  assert.match(handoff, /dyna session set --workspace "\$PWD" --group todo --json/);
  assert.doesNotMatch(handoff, /dyna worktree remove|dyna session close|--end-self/);
  assert.match(handoff, /工作区、分支与当前进程留给后续阶段复用/);
  assert.match(section(wrap, '关单清理'), /dyna worktree remove/);
  assert.match(wrap, /hold.md[^\n]*`blocked`/);
});

test('issue-session 开场：开在 clone 里就自己建 worktree 并进去', () => {
  const open = section(read('skills/engineering/issue-session/SKILL.md'), '开场');
  assert.match(open, /dyna worktree add <号>-<slug> --repo <clone>/);
  assert.match(open, /「进自己的 worktree」/);
});

test('issue-dispatch 不再建 worktree，会话开在 clone 里', () => {
  const md = read('skills/engineering/issue-dispatch/SKILL.md');
  assert.doesNotMatch(md, /和建 worktree/);
  assert.match(md, /不建 worktree/);
});

test('能力模板的会话管理有「进自己的 worktree」，开会话传的是项目名，dyna 选 clone 还是 home', () => {
  const md = read('runtime/capabilities.md');
  assert.match(md, /- \*\*进自己的 worktree\*\*：传入：/);
  assert.match(md, /- \*\*开一个 issue 会话\*\*：传入：项目名（`dyna session open --project`[^）]*多仓库项目在 home 上[^）]*其余在项目的 clone 上）/);
});
