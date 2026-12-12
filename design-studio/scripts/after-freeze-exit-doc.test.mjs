/**
 * Tripwire — where a freeze ends: the result is checked, then handed to the caller as freeze.json. What the caller does
 * with it (its requirements file, the commit, the next step) is the caller's, so these files do not say it.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const skill = read('skills', 'uiux-design', 'SKILL.md');
const freeze = read('skills', 'uiux-design', 'references', 'freeze.md');
const afterFreeze = read('skills', 'uiux-design', 'references', 'after-freeze.md');

test('after a freeze the session checks, hands freeze.json back, and leaves the commit to the caller', () => {
  const back = afterFreeze.slice(afterFreeze.indexOf('## 交回'), afterFreeze.indexOf('## 几种情形'));
  assert.match(back, /`canvas\/freeze\.json` 的绝对路径/);
  assert.match(back, /改了哪些文件/);
  assert.match(back, /留在工作区/);
  assert.match(skill, /## 冻结之后[\s\S]*`canvas\/freeze\.json` 交回调用方；需求文件和提交都归调用方/);
});

test('the freeze does not write the requirements file, commit, or split what comes next by kind of session', () => {
  for (const [where, text] of Object.entries({ skill, freeze, afterFreeze })) {
    assert.doesNotMatch(text, /`commit`|实现决策|冻结摘要|会话类型|翻(任何)?状态/, where);
  }
  assert.match(freeze, /不提交，不改需求文件/);
});

test('no requirements file and no project directory still leads to a freeze; what the caller gives is used', () => {
  const start = skill.slice(0, skill.indexOf('## 开工前'));
  assert.match(start, /调用方给了就用它的/);
  assert.match(start, /\*\*项目目录\*\*：没给就用当前仓库的根/);
  assert.match(start, /\*\*需求文件\*\*[^\n]*没给，人的原话就是需求/);
  for (const agent of ['designer.md', 'uiux-imaginer.md']) {
    const text = read('agents', agent);
    assert.match(text, /没给就用当前仓库的根/, agent);
    assert.match(text, /没给参考目录就停下，交回写明缺参考目录/, agent);
  }
});

test('freeze.json: the fields of the result, and what a partial freeze writes', () => {
  const json = JSON.parse(freeze.match(/```json\n([\s\S]*?)```/)[1]);
  assert.deepEqual(Object.keys(json), ['result', 'reason', 'canvas', 'matrix', 'tolerance', 'polish', 'contract', 'interactions', 'files']);
  assert.equal(json.result, 'pass');
  assert.deepEqual(Object.keys(json.interactions[0]), ['scene', 'figure', 'note']);
  assert.match(freeze, /部分冻结写 `incomplete`，`reason` 写/);
  const part = freeze.slice(freeze.indexOf('\n## 部分冻结\n'), freeze.indexOf('\n## 部分冻结后重开'));
  assert.match(part, /`freeze\.json`：`result` 写 `incomplete`/);
  assert.match(freeze, /减弱动效[^\n]*`"reducedMotion": true`/, 'reduced motion is one of the dimensions of a cell');
});
