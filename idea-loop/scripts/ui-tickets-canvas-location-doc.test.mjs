/**
 * Tripwire — ui-tickets.md says one thing about where the reference canvas / prototype snapshot is.
 * It is committed to home, under <项目目录>/docs/design/tmp/, not on the code branch: neither it nor
 * `delta/` is in the implementer's worktree, and both are read and written through the tmp absolute
 * path the dispatcher hands over.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const doc = readFileSync(join(pluginRoot, 'skills', 'engineering', 'implement', 'references', 'ui-tickets.md'), 'utf8');

function section(title) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

test('no sentence says the canvas is in the implementer\'s worktree (it lives in home since 0.2.0)', () => {
  const hits = doc.split('\n').filter((l) => /worktree 里就有|你的 worktree 里也有/.test(l));
  assert.deepEqual(hits, [], `仍说执行方 worktree 里有画布: ${hits.join(' | ')}`);
});

test('「设计档案与最小差异」 says design outputs are committed to home, with delta/ and the rest of tmp/, and not on the code branch', () => {
  const s = section('设计档案与最小差异');
  assert.match(s, /<项目目录>\/docs\/design\/tmp\/<spec-slug>\//, '缺：tmp 绝对路径在项目目录下');
  assert.match(s, /已 `commit` 到 home/, '缺：设计定稿时已提交到 home');
  assert.match(s, /`delta\/`[^。]*也都在这里/, '缺：delta/ 和参考板在同一处');
  assert.match(s, /不在代码分支上[^。]*worktree 里读不到/, '缺：执行方 worktree 里读不到');
});

test('「设计档案与最小差异」 keeps reference canvas and delta read/written through the tmp absolute path', () => {
  const s = section('设计档案与最小差异');
  assert.match(s, /参考板和最小差异都用[^。]*绝对路径读写/, '缺：参考板和最小差异都用绝对路径读写');
});

test('「输入」 says the same: design outputs in home, not in the worktree, read through the tmp absolute path', () => {
  const s = section('输入');
  const line = s.split('\n').find((l) => l.includes('**档位与参考指针**'));
  assert.ok(line, '「输入」没有档位与参考指针那一条');
  assert.match(line, /在 home 里/, '「输入」要说设计过程产物在 home 里');
  assert.match(line, /worktree 读不到/, '「输入」要说执行方 worktree 读不到');
  assert.match(line, /tmp 绝对路径/, '要指明读写用 tmp 绝对路径');
  assert.match(line, /设计档案与最小差异/, '要指向「设计档案与最小差异」');
});
