/**
 * Tripwire — the lightweight 「设计定稿摘要」 has four fixed fields everywhere: issue-session writes them
 * into the spec, to-ticket copies them into a ticket's 「设计参考」 field, and ui-tickets reads them back
 * along with intent.md's 「已排除」 and 「人的决定」. The command that flips the issue out of in-design
 * accepts the exact summary template written by design-session.md.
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

test('the four lightweight design summary fields align across design-session, to-ticket and ui-tickets', () => {
  for (const field of ['档位', '参考指针', '拍板方向与关键决策', '状态与数据契约变更']) {
    assert.ok(designSession.includes(`**${field}**`), `design-session.md missing ${field}`);
    assert.ok(toTicket.includes(field), `to-ticket/SKILL.md missing ${field}`);
    assert.ok(freezeField.includes(`**${field}**`), `freeze-field.md missing ${field}`);
  }
  assert.match(uiTickets, /设计参考/);
  assert.match(uiTickets, /拍板方向与关键决策/);
  assert.match(uiTickets, /状态与数据契约变更/);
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

test('the design summary design-session.md writes has the four items, and the command that flips the issue takes it', () => {
  const summary = designSession.match(/```\n([\s\S]*?)```/)[1].replace(/^ {3}/gm, '');
  assert.deepEqual([...summary.matchAll(/^- \*\*(.+?)\*\*/gm)].map((m) => m[1]), ['档位', '参考指针', '拍板方向与关键决策', '状态与数据契约变更']);
  const dir = mkdtempSync(join(tmpdir(), 'design-final-'));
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
    assert.match(before.stdout + before.stderr, /设计定稿摘要/);
    const after = flip(`先做徽章。\n\n${summary}`);
    assert.equal(after.status, 0, after.stdout + after.stderr);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
