/**
 * Tripwire — implement's and pr-review's 「设计变更」 delegate to design-studio's design-overall (「定稿后再改」), which says which version
 * of the canvas counts. idea-loop does the rest: shows the human, commits, and appends the cell to the ticket, whose
 * wording is written once, in pr-review's 「回工单」. Light track bypasses this entry and marks picked.json instead.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

// implement's 「设计变更」 section is a pointer; the paragraph itself lives in its own reference
const implement = read('skills', 'engineering', 'implement', 'SKILL.md');
const implementDesignChange = read('skills', 'engineering', 'implement', 'references', 'design-change.md');
const prReview = read('skills', 'engineering', 'pr-review', 'SKILL.md');
const prReviewDesignChange = read('skills', 'engineering', 'pr-review', 'references', 'design-change.md');

function section(doc, title) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

for (const [name, doc] of [['implement', implement], ['pr-review', prReview]]) {
  test(`${name}: the design-change section points at design-overall (定稿后再改) and does not restate the cell`, () => {
    const text = section(doc, '设计变更') + '\n' + (name === 'implement' ? implementDesignChange : prReviewDesignChange);
    assert.match(text, /design-studio:design-overall/, `${name} does not call design-overall`);
    assert.match(text, /定稿后再改/, `${name} does not name 定稿后再改`);
    assert.match(text, /picked\.json/, `${name} does not state the light-track picked.json path`);
    assert.doesNotMatch(text, /v<N\+\d+>/, 'the section pins a specific attempt');
    assert.doesNotMatch(text, /canvas\/v</, 'the cell text lives only in 回工单');
    assert.match(text, /没装 design-studio/, 'what happens without design-studio');
    assert.match(text, /「回工单」/);
  });
}

test('the cell a design change appends to its ticket is written in one place, pr-review\'s 「回工单」, with the final version', () => {
  const cell = /- \[ \] 设计变更（<日期>）/g;
  const back = prReview.slice(prReview.indexOf('### 回工单'), prReview.indexOf('## 设计变更'));
  assert.match(back, /`- \[ \] 设计变更（<日期>）：<格> 照 canvas\/v<定稿>\.html 做，比对命令对这一版`/);
  assert.equal([prReview, implement, prReviewDesignChange, implementDesignChange].join('\n').match(cell).length, 1);
});

test('pr-review\'s design change shows the human, then commits what design-overall handed back, then the code', () => {
  const steps = ['**没装 design-studio**', '**委托**', '**摆给人**', '**提交**', '**代码跟上**'].map((s) => prReviewDesignChange.indexOf(s));
  assert.ok(steps.every((at, i) => at > (steps[i - 1] ?? -1)), `steps out of order: ${steps}`);
  assert.match(prReviewDesignChange, /「知识库落地」[^\n]*`commit` 到 home/);
});
