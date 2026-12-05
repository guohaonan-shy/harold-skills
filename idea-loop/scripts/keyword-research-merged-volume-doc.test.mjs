/**
 * Tripwire — keyword-research checks the metrics it is about to quote for a merged search volume.
 *
 * Spec seo-merged-volume-check, ticket 01. Google Ads gives synonyms one shared search volume, and
 * `get_keyword_metrics` returns that number for every word of the group by default. `dyna seo merged-volume` finds
 * the groups; step 2 of keyword-research ("发现与指标") has to run it on the metrics answer, re-ask only the words in a
 * group with clickstream data, and say how the numbers are written. The rule lives in that one place: the miner's
 * definition and the unattended reference point at nothing new. The command itself is tested in dyna/ (`go test`).
 *
 * SEO_SKILLS_DIR points the test at another copy of skills/seo (used to watch it fail on the text before the change).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const seoDir = process.env.SEO_SKILLS_DIR ?? join(pluginRoot, 'skills', 'seo');
const skill = readFileSync(join(seoDir, 'keyword-research', 'SKILL.md'), 'utf8');

// The text of workflow step 2, from its number to the next step's.
function step2(doc) {
  const start = doc.indexOf('2. **发现与指标**');
  assert.ok(start >= 0, 'no step 2 「发现与指标」');
  const end = doc.indexOf('3. **筛选与排序**', start);
  assert.ok(end > start, 'no step 3 after step 2');
  return doc.slice(start, end);
}

test('step 2 runs `dyna seo merged-volume` on the saved metrics answer', () => {
  assert.match(step2(skill), /`dyna seo merged-volume /);
});

test('step 2 re-asks only the words of a reported group, with clickstream data', () => {
  const s = step2(skill);
  assert.match(s, /`includeClickstreamData: true`/);
  assert.match(s, /只对组里的词/);
});

test('step 2 says where the raw number goes: Notes when a human is there, evidence.values when unattended', () => {
  const s = step2(skill);
  assert.match(s, /合并统计/);
  assert.match(s, /Notes/);
  assert.match(s, /evidence\.values/);
});

test('step 2 says what to write when the numbers stay the same after the re-ask', () => {
  assert.match(step2(skill), /合并统计，未能拆分/);
});

test('the completion condition of step 2 counts the merged words split or noted', () => {
  assert.match(step2(skill), /完成条件：[^\n]*疑似合并的已拆分或注明/);
});

test('the rule is written once: the miner definition and the unattended reference do not repeat it', () => {
  const miner = readFileSync(join(pluginRoot, 'agents', 'keyword-miner.md'), 'utf8');
  const unattended = readFileSync(join(seoDir, 'keyword-research', 'references', 'unattended.md'), 'utf8');
  for (const [name, text] of [['keyword-miner.md', miner], ['unattended.md', unattended]]) {
    assert.doesNotMatch(text, /merged-volume|includeClickstreamData/, `${name} repeats the rule`);
  }
});
