/**
 * Tripwire — the freeze summary's fourth item is one name everywhere: the 「一行打磨摘要」 that issue-session
 * writes into the spec from design-studio's freeze.json (references/design-session.md). to-ticket copies it into a ticket's 「设计冻结」 field and the
 * implementer reads it back from there. The old two-skill flow called that item 「一行 ledger 摘要」 and described it as
 * the thing that stops a rejected option being implemented again; the ledger is gone, and the rejected options now live
 * in the intent file's 「已排除」 and 「人的决定」, so the implementer is pointed there.
 *
 * Spec uiux-refine-merge, ticket 06 (addendum). These checks read the text; they cannot see whether an executor follows it.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, 'skills', ...p), 'utf8');

const toTicket = read('engineering', 'to-ticket', 'SKILL.md');
const freezeField = read('engineering', 'to-ticket', 'references', 'freeze-field.md');
const designSession = read('engineering', 'issue-session', 'references', 'design-session.md');
const uiTickets = read('engineering', 'implement', 'references', 'ui-tickets.md');

test('the item is called 一行打磨摘要 in to-ticket (twice), the freeze-field reference and ui-tickets', () => {
  assert.equal((toTicket.match(/一行打磨摘要/g) || []).length, 2, 'to-ticket/SKILL.md: 条件一处、模板一处');
  assert.match(freezeField, /\*\*一行打磨摘要\*\*/, 'freeze-field.md');
  assert.match(uiTickets, /\*\*一行打磨摘要\*\*/, 'ui-tickets.md');
  assert.match(designSession, /\*\*一行打磨摘要\*\*/, 'design-session.md');
});

test('nobody still calls it a ledger summary', () => {
  for (const [where, text] of [['to-ticket', toTicket], ['freeze-field', freezeField], ['ui-tickets', uiTickets]]) {
    assert.doesNotMatch(text, /ledger/i, `${where}: 仍写 ledger`);
  }
});

test('ui-tickets points at the intent file\'s 「已排除」 and 「人的决定」 for what was rejected, not at a decision record', () => {
  assert.match(uiTickets, /intent\.md/, '缺：意图文件的路径');
  assert.match(uiTickets, /「已排除」/, '缺：已排除');
  assert.match(uiTickets, /「人的决定」/, '缺：人的决定');
  assert.doesNotMatch(uiTickets, /被否掉/, '仍写「被否掉」');
});

test('the freeze summary design-session.md writes has the five items, and the command that flips the issue takes it', () => {
  const summary = designSession.match(/```\n([\s\S]*?)```/)[1].replace(/^ {3}/gm, '');
  assert.deepEqual([...summary.matchAll(/^- \*\*(.+?)\*\*/gm)].map((m) => m[1]), ['画布指针', '矩阵', 'mismatch 阈值', '一行打磨摘要', '状态矩阵与数据契约变更']);
  const dir = mkdtempSync(join(tmpdir(), 'freeze-'));
  const flip = (decisions) => {
    const home = join(dir, 'home');
    const docs = join(home, 'projects', 'example-app', 'docs');
    mkdirSync(join(docs, 'spec', 'badge'), { recursive: true });
    writeFileSync(join(home, 'AGENTS.md'), '# 设备\n\n## 项目\n\nexample-app（一个例子）: ~/code/example-app. Clone from https://example.test/acme/example-app if missing.\n');
    writeFileSync(join(docs, 'spec', 'badge', 'badge.md'), `---\ntype: spec\ntags: [badge]\nsummary: 徽章\nissues: [7]\n---\n\n# 徽章\n\n## 方案\n\n### 前端交互\n\n点徽章 → 展开\n\n## 实现决策\n\n${decisions}`);
    return runDyna(['issues', 'check', docs, 'todo', '7', '--from=in-design'], { cwd: dir, env: { IDEA_LOOP_HOME: home, HOME: dir } });
  };
  try {
    const before = flip('先做徽章。\n');
    assert.notEqual(before.status, 0, 'a spec without the summary is refused');
    assert.match(before.stdout + before.stderr, /冻结摘要/);
    const after = flip(`先做徽章。\n\n${summary}`);
    assert.equal(after.status, 0, after.stdout + after.stderr);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
