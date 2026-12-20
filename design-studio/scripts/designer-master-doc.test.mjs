import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const text = readFileSync(join(pluginRoot, 'agents', 'designer-master.md'), 'utf8');
const floorCheck = readFileSync(join(pluginRoot, 'skills', 'design-overall', 'references', 'floor-check.md'), 'utf8');
const [, frontmatter, body] = text.split(/^---$/m);

test('designer-master is the sole agent in design-studio', () => {
  const agents = readdirSync(join(pluginRoot, 'agents')).sort();
  assert.deepEqual(agents, ['designer-master.md']);
});

test('the description names the job and delivery only, stays concise, and pins no model/effort/tools', () => {
  const description = frontmatter.match(/^description: (.*)$/m)[1];
  assert.match(description, /设计审查者/);
  assert.match(description, /三路分流|验收|对账/);
  assert.ok(description.length < 60, `description grew: ${description}`);
  assert.doesNotMatch(description, /fable|JSON|critic-score|1–10|轮/);
  assert.doesNotMatch(frontmatter, /^(model|effort|tools):/m);
});

test('covers all four modes and never nests another subagent', () => {
  for (const mode of ['下限检查', '每轮走查', '归档', '对账']) {
    assert.ok(body.includes(mode), `missing mode: ${mode}`);
  }
  assert.match(body, /不嵌套起子代理/);
  assert.doesNotMatch(body, /ui-master|ui-reviewer|design-steward|uiux-imaginer/);
});

test('designer-master routes floor check to floor-check.md on demand instead of inlining rubric and JSON schema', () => {
  const floorSection = body.slice(body.indexOf('## 下限检查'), body.indexOf('## 共用的步骤'));
  assert.match(floorSection, /模式为「下限检查」时/);
  assert.match(floorSection, /floor-check\.md/);
  assert.doesNotMatch(body, /"verdict": "Follows \| Fixes \| Doubt"/);
  assert.doesNotMatch(body, /\*\*哪里可以没有\*\*|\*\*AI tells\*\*/);
});

test('floor-check.md is the single source of truth for rubric, no 1–10 scoring, pure JSON schema, and Follows / Fixes / Doubt routing', () => {
  assert.match(floorCheck, /不给 1–10 分|不含任何分数字段/);
  assert.doesNotMatch(floorCheck, /"score"/);
  assert.match(floorCheck, /"verdict": "Follows \| Fixes \| Doubt"/);
  assert.match(floorCheck, /"route": "Fixes \| Doubt"/);
  for (const field of ['"items"', '"state"', '"where"', '"detail"', '"why"', '"suggestion"', '"note"']) {
    assert.ok(floorCheck.includes(field), `floor check JSON lacks ${field}`);
  }
  assert.match(floorCheck, /\*\*哪里可以没有\*\*/);
  assert.match(floorCheck, /\*\*AI tells\*\*/);
  assert.match(floorCheck, /定格帧截图/);
  assert.match(floorCheck, /内嵌可交互 Prototype 变种交人定夺/);
});

test('acceptance and reconcile output keeps the 10-field result.json shape and updated findings[].kind closed set', () => {
  const handback = body.slice(body.indexOf('## 交回'));
  for (const field of ['"mode"', '"result"', '"reason"', '"reviewed"', '"findings"', '"advice"', '"sweep"', '"coverage"', '"draft"', '"files"']) {
    assert.ok(handback.includes(field), `result.json lacks ${field}`);
  }
  assert.match(handback, /"kind": "走不通 \| 违背硬红线或明显偏离拍板方向 \| 归档没过/);
  assert.doesNotMatch(handback, /跟定稿对不上/);
});
