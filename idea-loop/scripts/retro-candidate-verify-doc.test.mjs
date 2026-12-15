/**
 * Tripwire — a retro candidate says how its change will be shown to have fixed the original problem.
 *
 * The human sees how the change will be verified at the moment they decide on the candidate, not only when
 * the change is implemented. These checks pin: a 「验证」 field in retro's candidate format (between 归并 and
 * 推荐去处), the 做完的条件 counting eight items and checking that field, and the same field in decision-record.md.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const retroDir = join(pluginRoot, 'skills', 'productivity', 'retro');
const skill = readFileSync(join(retroDir, 'SKILL.md'), 'utf8');
const record = readFileSync(join(retroDir, 'references', 'decision-record.md'), 'utf8');

const block = skill.match(/```\n(### 候选[\s\S]*?)```/);

test('retro\'s candidate block has a 验证 field between 归并 and 推荐去处', () => {
  assert.ok(block, 'retro/SKILL.md 里找不到候选格式的代码块');
  const b = block[1];
  assert.match(b, /^- 验证：/m, '候选格式里没有「验证」一栏');
  assert.ok(
    b.indexOf('- 归并') < b.indexOf('- 验证') && b.indexOf('- 验证') < b.indexOf('- 推荐去处'),
    '「验证」应在「归并」之后、「推荐去处」之前',
  );
});

test('the 验证 field covers checks, core/guard, ablate, no-op behavior, and 判不了, and freezes heavy replay expansion', () => {
  assert.ok(block, 'no candidate block');
  const line = block[1].split('\n').find((l) => l.startsWith('- 验证：'));
  assert.ok(line, 'no 验证 line');
  assert.match(line, /检查/);
  assert.match(line, /core\/guard/);
  assert.match(line, /ablate/);
  assert.match(line, /判不了/);
  const para = skill.slice(skill.indexOf('```', skill.indexOf(block[1]) + block[1].length)).split('\n').find((l) => l.startsWith('「验证」按性质选'));
  assert.ok(para, '候选格式后面没有「验证」按性质选 那一段');
  assert.match(para, /先在历史错误上看它红/);
  assert.match(para, /--ablate/);
  assert.match(para, /冻结重型 `retro-replay` 扩张/);
  assert.match(para, /core.*guard/);
  assert.match(para, /判不了」和卡在哪/);
});

test('the 做完的条件 of the candidate section counts eight items and checks the 验证 field and no-op section', () => {
  const section = skill.split(/^## /m).find((s) => s.startsWith('3. 候选的形状'));
  assert.ok(section, 'no section 3');
  const done = section.split('\n').find((l) => l.startsWith('做完的条件'));
  assert.ok(done, 'section 3 has no 做完的条件');
  assert.match(done, /八项/);
  assert.match(done, /提交存在/);
  assert.match(done, /是\/否题源自「原话」/);
  assert.match(done, /可删 no-op \/ 过期规则/);
});

test('decision-record.md carries the 验证 field in its candidate block', () => {
  assert.match(record, /^- 验证：/m, 'decision-record.md 的候选块里没有「验证」');
});
