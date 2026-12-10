/**
 * Tripwire — a doc that needs another skill right now says 「调 `idea-loop:<name>`」 (writing-for-agents,
 * SKILL-MECHANICS 「引用另一个 skill」), never 「按 `idea-loop:<name>` … 执行」, which does not say to load it.
 * Scans skills/ and agents/; a hit prints file:line and the sentence.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

/** Sentences of one line that name a skill after 按/照 and then say 执行. */
function hits(line) {
  // Asides go first: they carry their own 「；」 and would cut the sentence before its 执行.
  let text = line;
  for (let prev; prev !== text; ) {
    prev = text;
    text = text.replace(/（[^（）]*）/g, '');
  }
  return text
    .split(/[。；！？]/)
    // 执行方 / 执行段 / 执行者 are nouns, not the instruction.
    .filter((s) => /[按照]\s*`idea-loop:[^`]+`.*执行(?![方段者])/.test(s));
}

test('no skill or agent definition says 「按 `idea-loop:<name>` … 执行」 instead of 「调」', () => {
  const found = [];
  let scanned = 0;
  for (const dir of ['skills', 'agents']) {
    for (const name of readdirSync(join(pluginRoot, dir), { recursive: true })) {
      if (!name.endsWith('.md')) continue;
      scanned += 1;
      readFileSync(join(pluginRoot, dir, name), 'utf8').split('\n').forEach((line, i) => {
        for (const s of hits(line)) found.push(`${join(dir, name)}:${i + 1}  ${s.trim()}`);
      });
    }
  }
  assert.ok(scanned > 0, 'nothing scanned');
  assert.deepEqual(found, [], `write 「调 \`idea-loop:<name>\`」 instead:\n${found.join('\n')}`);
});

test('the wording that asks for a skill without saying to load it is reported', () => {
  for (const line of [
    '按 `idea-loop:design-archive` 执行，看它的「图的实体」。',
    '照 `idea-loop:evidence` 执行。',
    '按 `idea-loop:pr`、`idea-loop:issues` 执行。',
    '先按 `idea-loop:a`（目录；术语表）和 `idea-loop:b`（状态（见表）；了结与否）执行。',
  ]) assert.equal(hits(line).length, 1, line);
});

test('nouns, pointers at one section, and the agreed wording are not reported', () => {
  for (const line of [
    '照 `idea-loop:wiki-conventions` 的「知识库落地」提交，执行方读不到它。',
    '按 `idea-loop:dreaming` 的执行段，交给执行者。',
    '照 `idea-loop:evidence` 的「视图菜单」挑一种。',
    '照 `idea-loop:issues` 的「开一个 issue」开。之后执行命令。',
    '按建议处置执行，改动照 `idea-loop:wiki-conventions` 的「知识库落地」提交。',
    '先调 `idea-loop:wiki-conventions`，再执行第一步。',
  ]) assert.deepEqual(hits(line), [], line);
});
