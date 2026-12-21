/**
 * Tripwire — the design entry is `design-overall` alone.
 *
 * A pointer at a design skill, agent or input that does not exist sends an agent nowhere, so no place an agent or a
 * person reads names one of those in RETIRED.
 *
 * Scanned: skills/, agents/ and the plugin README. Left out on purpose: scripts/ (test fixtures).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const SCANNED = ['skills', 'agents', 'README.md'];
// `uiux-imaginer` (the intent-grill agent) stays; only the skill `uiux-imagine` is retired
// `uiux-refine-merge` is the slug of the spec that made the merge, not the skill
const RETIRED = [
  /uiux-imagine\b/,
  /uiux-imaginer\b/,
  /ui-master\b/,
  /ui-reviewer\b/,
  /design-steward\b/,
  /uiux-research/,
  /uiux-refine(?!-merge)/,
  /direction-note/,
  /direction note/i,
  /交接画布/,
  /board\.html/,
  /按意图出/,
  /Imagine handoff/i,
  /`handoff\//,
  /design-change-sync/,
  /design-studio:designer(?!-master)\b/,
  /agents\/designer\.md/,
  /(?:由|给|起|交)\s*designer(?!-master)\b/,
  /\bdesigner\s*(?:出|改|做|交|的|与|和|不|只|在|已|会|把|从|照|守|写|按|定义|任务)/,
  /`designer`/,
];

function files(path) {
  if (!statSync(path).isDirectory()) return [path];
  return readdirSync(path).flatMap((name) => {
    const p = join(path, name);
    if (statSync(p).isDirectory()) return files(p);
    return /\.(md|mjs|json|ya?ml|html)$/.test(name) ? [p] : [];
  });
}

test('skills, agents and README no longer name uiux-imagine, uiux-research, uiux-refine, the direction note, 交接画布, board.html, 按意图出 or the Imagine handoff', () => {
  const hits = [];
  for (const entry of SCANNED) {
    for (const file of files(join(pluginRoot, entry))) {
      readFileSync(file, 'utf8').split('\n').forEach((line, i) => {
        const name = RETIRED.find((re) => re.test(line));
        if (name) hits.push(`${relative(pluginRoot, file)}:${i + 1}  ${name}  ${line.trim().slice(0, 100)}`);
      });
    }
  }
  assert.deepEqual(hits, [], `retired design-entry names still referenced:\n${hits.join('\n')}`);
});

test('the retired skills and agents are gone from the tree', () => {
  for (const path of [
    'skills/uiux-imagine',
    'skills/uiux-research',
    'skills/uiux-refine',
    'skills/design-change-sync',
    'agents/uiux-researcher.md',
    'agents/designer.md',
    'agents/ui-master.md',
    'agents/ui-reviewer.md',
    'agents/design-steward.md',
    'agents/uiux-imaginer.md',
  ]) {
    assert.throws(() => statSync(join(pluginRoot, path)), { code: 'ENOENT' }, `${path} still exists`);
  }
});

// The body of the design skill keeps 500 characters under the 4500 line
// (`AGENTS.md`, "标准 plugin 目录结构": the body is what follows the frontmatter, counted in UTF-8 characters), so the next
// branch added has room. The details of a phase live in that phase's reference, not in the entry.
const LIMIT = 4000;
const bodyLength = (file) => Array.from(readFileSync(join(pluginRoot, file), 'utf8').split(/^---$/m).slice(2).join('---')).length;

test('the design skill body stays within 4000 characters', () => {
  for (const file of ['skills/design-overall/SKILL.md']) {
    const n = bodyLength(file);
    assert.ok(n <= LIMIT, `${file} body is ${n} characters, over ${LIMIT}: move what only one phase uses into that phase's reference`);
  }
});

test('the design skill keeps a skeleton: key stages point at their references and stay concise', () => {
  const body = readFileSync(join(pluginRoot, 'skills/design-overall/SKILL.md'), 'utf8').split(/^---$/m).slice(2).join('---');
  for (const [heading, file] of [['重档：探索与参考板组装', 'phase-one.md'], ['交接与收尾', 'handoff.md'], ['实现后下限检查', 'light-track.md']]) {
    const at = body.search(new RegExp(`^## ${heading}`, 'm'));
    assert.ok(at >= 0, `no section ${heading}`);
    const rest = body.slice(at + 1);
    const section = rest.slice(0, Math.max(rest.indexOf('\n## '), 0) || rest.length);
    assert.ok(section.includes(`references/${file}`), `${heading} does not point at references/${file}`);
    assert.ok(section.length < 700, `${heading} is ${section.length} characters: the detail belongs in references/${file}`);
  }
  assert.doesNotMatch(body, /\| 不涨 \|/, 'the retired stop table is gone');
});
