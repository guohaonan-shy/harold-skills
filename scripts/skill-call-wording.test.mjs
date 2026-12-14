/**
 * The wording 「调 `idea-loop:<name>`」 is agreed in writing-for-agents, SKILL-MECHANICS 「引用另一个 skill」:
 * 「按 … 执行」 does not tell the agent to load the skill.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

const oneLineBlock = /^\s*(?:#{1,6}\s|\||```|---)/;
const blockStart = /^\s*(?:$|[-*+]\s|\d+[.)]\s)/;

function blocks(markdown) {
  const out = [];
  let prev = '';
  markdown.split('\n').forEach((raw, i) => {
    const line = raw.replace(/^\s*>[\s>]*/, '');
    if (i === 0 || oneLineBlock.test(prev) || oneLineBlock.test(line) || blockStart.test(line)) out.push({ line: i + 1, text: line });
    else out.at(-1).text += `\n${line}`;
    prev = line;
  });
  return out;
}

function hits(markdown) {
  return blocks(markdown).flatMap((block) => {
    // Asides go first: they carry their own 「；」 and would cut the sentence before its 执行.
    // Blanked, not cut, so that offsets still point into block.text.
    let bare = block.text;
    for (let prev; prev !== bare; ) {
      prev = bare;
      bare = bare.replace(/（[^（）]*）/g, (aside) => ' '.repeat(aside.length));
    }
    return [...bare.matchAll(/[^。；！？]+/g)]
      // 执行方 / 执行段 / 执行者 are nouns, not the instruction.
      .filter(([s]) => /[按照]\s*`(?:idea-loop|design-studio|seo-expert):[^`]+`.*执\s*行(?!\s*[方段者])/s.test(s))
      .map(({ 0: s, index }) => {
        const start = index + s.length - s.trimStart().length;
        return {
          line: block.line + block.text.slice(0, start).split('\n').length - 1,
          text: block.text.slice(start, index + s.length).replace(/\s*\n\s*/g, ' '),
        };
      });
  });
}

test('no skill or agent definition says 「按 `idea-loop:<name>` … 执行」 instead of 「调」', () => {
  const found = [];
  let scanned = 0;
  for (const dir of ['idea-loop', 'design-studio', 'seo-expert'].flatMap((p) => [join(p, 'skills'), join(p, 'agents')])) {
    for (const name of readdirSync(join(repoRoot, dir), { recursive: true })) {
      if (!name.endsWith('.md')) continue;
      scanned += 1;
      const markdown = readFileSync(join(repoRoot, dir, name), 'utf8');
      for (const { line, text } of hits(markdown)) found.push(`${join(dir, name)}:${line}  ${text}`);
    }
  }
  assert.ok(scanned > 0, 'nothing scanned');
  assert.deepEqual(found, [], `write 「调 \`idea-loop:<name>\`」 instead:\n${found.join('\n')}`);
});

test('the wording that asks for a skill without saying to load it is reported', () => {
  for (const line of [
    '按 `design-studio:design-archive` 执行，看它的「图的实体」。',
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

test('a sentence wrapped inside a paragraph is reported at the line it starts on', () => {
  for (const [text, line] of [
    ['先按 `idea-loop:a` 和\n`idea-loop:b` 执行。', 1],
    ['# 标题\n\n前一句。\n这步按\n`idea-loop:a` 执行。', 4],
    ['前一句；按 `idea-loop:a`（目录；\n术语表）执\n行。', 1],
    ['- 一项\n- 按 `idea-loop:a`\n  执行。', 2],
    ['> 前一句。\n> 按 `idea-loop:a`\n> 执行。', 2],
  ]) assert.deepEqual(hits(text).map((h) => h.line), [line], text);
});

test('separate paragraphs, list items, headings and table rows are not one sentence', () => {
  for (const text of [
    '照 `idea-loop:a` 的「某节」\n\n执行下一步。',
    '> 照 `idea-loop:a` 的「某节」\n>\n> 执行下一步。',
    '- 照 `idea-loop:a` 的「某节」\n- 执行下一步',
    '1. 照 `idea-loop:a` 的「某节」\n2. 执行下一步',
    '## 照 `idea-loop:a` 的「某节」\n执行下一步。',
    '| 照 `idea-loop:a` 的「某节」 |\n| 执行下一步 |',
    '按 `idea-loop:dreaming` 的执\n行段交出去。',
  ]) assert.deepEqual(hits(text), [], text);
});
