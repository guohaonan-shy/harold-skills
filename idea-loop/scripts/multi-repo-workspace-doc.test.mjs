// A multi-repository project's issue session works in a worktree of
// home, with the code repositories embedded in it. The one-repository path of issue-session and wiki-conventions
// stays as it was; the multi-repository steps sit behind one pointer each, and the commands they name exist.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { dynaCommands } from './dyna-test-bin.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

test('issue-session points a multi-repository project at references/multi-repo.md, which covers 开场, 实现 and 收尾', () => {
  const md = read('skills/engineering/issue-session/SKILL.md');
  assert.match(md, /\*\*多仓库项目\*\*（`ISSUE_TRACKER\.md` 有「仓库」表）[^\n]*\[references\/multi-repo\.md\]/);
  const ref = read('skills/engineering/issue-session/references/multi-repo.md');
  for (const h of ['## 开场', '## 实现', '## 收尾']) assert.ok(ref.includes(h), h);
  assert.match(ref, /dyna worktree embed <项目目录>\/docs\/spec\/<slug>\/<slug>\.md/);
  assert.match(ref, /dyna worktree remove <工作区> --repo <home>/);
  assert.match(ref, /子代理[^\n]*prompt 里给出它要改的每个仓库 `AGENTS\.md` 的绝对路径/, 'a subagent is handed each repository AGENTS.md');
  assert.match(ref, /`\.mcp\.json`、`\.claude\/` 不加载/);
  assert.match(ref, /项目目录、提交落点、记忆位置\*\*：照 `idea-loop:wiki-conventions` 的 home worktree 参考/, 'the shared rules are pointed at, not restated');
  assert.doesNotMatch(ref, /记忆照旧写|`dyna home commit` 提交落在/, 'project directory, commit target and memory are written once, in wiki-conventions');
  assert.match(ref, /triage、设计会话读「仓库」表里各仓库的本地 clone，只读，不建仓库 worktree/);
});

test('wiki-conventions「项目目录」names the worktree of home, with the details behind references/home-worktree.md', () => {
  const md = read('skills/productivity/wiki-conventions/SKILL.md');
  const sec = md.slice(md.indexOf('### 项目目录'), md.indexOf('### frontmatter'));
  assert.match(sec, /\*\*主会话开在 home 的 worktree 里\*\*[^\n]*\[references\/home-worktree\.md\]/);
  const ref = read('skills/productivity/wiki-conventions/references/home-worktree.md');
  assert.match(ref, /`dyna home commit`[^\n]*issue 分支/);
  assert.match(ref, /\*\*记忆\*\*写 home 本身/);
});

test('the commands the multi-repository steps name are ones dyna has', () => {
  const commands = dynaCommands();
  for (const c of ['worktree embed', 'worktree remove', 'session open', 'home where', 'home commit']) assert.ok(commands.has(c), c);
});
