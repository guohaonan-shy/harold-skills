/**
 * Tripwire — where design-overall ends: after sign-off, the session triages excluded items, hands back a
 * lightweight design summary and reference pointers, and leaves editing requirements and committing to the caller.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const skill = read('skills', 'design-overall', 'SKILL.md');
const handoff = read('skills', 'design-overall', 'references', 'handoff.md');

test('after sign-off the session triages excluded items, hands back the lightweight summary, and leaves commit to caller', () => {
  assert.match(handoff, /## 清点「已排除」/);
  assert.match(handoff, /最多 5 条/);
  assert.match(handoff, /已点头/);
  const back = handoff.slice(handoff.indexOf('## 轻量化设计定稿摘要'), handoff.indexOf('## 几种情形'));
  for (const field of ['档位', '参考指针', '拍板方向与关键决策', '状态与数据契约变更', '改了的文件']) {
    assert.match(back, new RegExp(`\\*\\*${field}\\*\\*`), `missing handoff field: ${field}`);
  }
  assert.match(back, /不改需求文件，不提交/);
  assert.match(skill, /## 交接与收尾[\s\S]*轻量化「设计定稿摘要」与参考指针；需求文件和提交都归调用方/);
});

test('handoff does not commit or branch on caller session types', () => {
  for (const [where, text] of Object.entries({ skill, handoff })) {
    assert.doesNotMatch(text, /`commit`|实现决策|冻结摘要|会话类型|翻(任何)?状态/, where);
  }
});

test('no requirements file and no project directory still works; what the caller gives is used', () => {
  const start = skill.slice(0, skill.indexOf('## 开工前'));
  assert.match(start, /调用方给了就用它的/);
  assert.match(start, /\*\*项目目录\*\*：没给就用当前仓库的根/);
  assert.match(start, /\*\*需求文件\*\*[^\n]*没给，人的原话就是需求/);
});
