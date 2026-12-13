/**
 * Guard — the repo's AGENTS.md documents `seo-expert` as an independent plugin with bidirectional
 * zero coupling against `idea-loop`, lists its `hooks/`, `agents/` and `libexec/` launcher, and no
 * longer carries the retired `idea-loop` SEO auto-merge exception.
 *
 * ROOT_AGENTS_MD points the test at another copy of the file (e.g. the text before the change).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const file = process.env.ROOT_AGENTS_MD ?? join(dirname(fileURLToPath(import.meta.url)), '..', 'AGENTS.md');
const doc = readFileSync(file, 'utf8');
const item1 = doc.split('\n').find((l) => /^\s*1\. \*\*调用方式按出口定\*\*/.test(l)) ?? '';
const item3 = doc.split('\n').find((l) => /^\s*3\. \*\*专属扩展与插件不带 MCP\*\*/.test(l)) ?? '';

test('AGENTS.md documents seo-expert as an independent plugin with bidirectional decoupling guard', () => {
  assert.match(doc, /`seo-expert`[^。\n]*双向零耦合/);
  assert.match(doc, /scripts\/seo-expert-decoupled\.test\.mjs/);
});

test('AGENTS.md item 1 no longer carries the retired idea-loop SEO auto-merge exception', () => {
  assert.ok(item1, 'item 1 of the idea-loop exceptions is there');
  assert.doesNotMatch(item1, /`seo-scan`/);
  assert.doesNotMatch(item1, /SEO 自动合并/);
  assert.doesNotMatch(item1, /`type:seo\/\*`/);
  assert.match(item1, /dreaming 机械化 PR 自动合并/);
});

test('AGENTS.md item 3 includes seo-expert in exclusive extensions and libexec launcher', () => {
  assert.ok(item3, 'item 3 of the idea-loop exceptions is there');
  assert.match(item3, /`seo-expert`[^。]*`hooks\/`[^。]*`agents\/`/);
  assert.match(item3, /`seo-expert`[^。]*`libexec\/`/);
});
