/**
 * Tripwire — shelved designs live in the project directory's docs/design/pending/<spec-slug>/ (0.2.0: the
 * knowledge base is in the project directory in home, one per device, so there is no main checkout to pick).
 *
 * Spec refine-judge-advisor, ticket 08. The behaviour is skill text, so this reads the text: it
 * catches the row of wiki-conventions' directory map or the dreaming reconcile row being dropped. How a design
 * is shelved and found again is design-studio's, tested there; the pointer in the spec is issue-session's.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const wiki = read('skills', 'productivity', 'wiki-conventions', 'SKILL.md');

// wiki-conventions keeps one row per directory in its 目录 table (docs/spec/wiki-conventions-slim), so the
// shelved-design convention is the design/pending/ row, and the local ignore is the 本地忽略 subsection.
const pendingRow = wiki.split('\n').find((l) => l.startsWith('| `design/pending/` |')) ?? '';

test('wiki-conventions: the 目录 table has a design/pending/ row: what is in it, local only, and who owns the rule', () => {
  assert.ok(pendingRow, 'the 目录 table has no design/pending/ row');
  assert.match(pendingRow, /只在本地、从不提交/);
  assert.match(pendingRow, /怎么挪来、怎么接回在 `design-studio:uiux-design`/);
  assert.doesNotMatch(pendingRow, /复制回|不覆盖/, 'the rule itself is in uiux-design');
});

test('wiki-conventions: the local ignore covers docs/design/pending/ too', () => {
  const at = wiki.indexOf('### 本地忽略');
  assert.ok(at >= 0, 'the 本地忽略 subsection is missing');
  assert.match(wiki.slice(at, at + 600), /docs\/design\/pending\//);
});

test('issue-session: a shelved design leaves a pointer and the human\'s reason in the spec', () => {
  const line = read('skills', 'engineering', 'issue-session', 'references', 'design-session.md').split('\n').find((l) => l.includes('先不做'));
  assert.match(line, /spec 里写一句[^\n]*指针[^\n]*理由[^\n]*不列 `pending\/`/);
});

test('dreaming lists every pending design with whether its spec is settled, and proposes deleting the settled ones', () => {
  const ref = read('skills', 'productivity', 'dreaming', 'references', 'pending-designs.md');
  assert.match(ref, /项目目录/);
  assert.doesNotMatch(ref, /主 checkout|git worktree list/);
  assert.match(ref, /暂缓设计/);
  assert.match(ref, /了结/);
  assert.match(ref, /删除/);
  const skill = read('skills', 'productivity', 'dreaming', 'SKILL.md');
  assert.match(skill, /pending-designs\.md/);
  const table = read('skills', 'productivity', 'dreaming', 'references', 'proposal-table.md');
  assert.match(table, /`暂缓设计`/);
});
