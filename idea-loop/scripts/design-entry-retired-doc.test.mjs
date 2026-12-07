/**
 * Tripwire — the design entry is `uiux-design` alone.
 *
 * `uiux-imagine` (variant board, direction note, handoff canvas), `uiux-research` and the `uiux-researcher`
 * agent were folded into one design skill: the intent file `design/tmp/<spec-slug>/intent.md` replaced the
 * direction note, the one Artifact page replaced the board. The merged skill was first called `uiux-refine` and
 * is now `uiux-design`. A pointer to a retired name sends an agent to a skill that does not exist, so no place
 * an agent or a person reads may still name them.
 *
 * Scanned: skills/, agents/, docs/, runtime/, the plugin README and the repository AGENTS.md. Left out on
 * purpose: evals/ (replay cases and samples are history taken from real sessions), scripts/ (test fixtures),
 * and the command line (its stored registry of past versions keeps the old command names).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const SCANNED = ['skills', 'agents', 'docs', 'runtime', 'README.md', '../AGENTS.md'];
// `uiux-imaginer` (the intent-grill agent) stays; only the skill `uiux-imagine` is retired
// `uiux-refine-merge` is the slug of the spec that made the merge, not the skill
// 按意图出 / direction note / Imagine handoff / `handoff/`: pre-merge task name and inputs the designer no longer has (#594)
const RETIRED = [/uiux-imagine\b/, /uiux-research/, /uiux-refine(?!-merge)/, /direction-note/, /direction note/i, /交接画布/, /board\.html/, /按意图出/, /Imagine handoff/i, /`handoff\//];

function files(path) {
  if (!statSync(path).isDirectory()) return [path];
  return readdirSync(path).flatMap((name) => {
    const p = join(path, name);
    if (statSync(p).isDirectory()) return files(p);
    return /\.(md|mjs|json|ya?ml|html)$/.test(name) ? [p] : [];
  });
}

test('skills, agents, docs, runtime, README and AGENTS.md no longer name uiux-imagine, uiux-research, uiux-refine, the direction note, 交接画布, board.html, 按意图出 or the Imagine handoff', () => {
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

test('the retired skills and agent are gone from the tree', () => {
  for (const path of ['skills/design/uiux-imagine', 'skills/design/uiux-research', 'skills/design/uiux-refine', 'agents/uiux-researcher.md']) {
    assert.throws(() => statSync(join(pluginRoot, path)), { code: 'ENOENT' }, `${path} still exists`);
  }
});

// The body of the design skill and of the designer definition each keep 500 characters under the 4500 line
// (`AGENTS.md`, "标准 plugin 目录结构": the body is what follows the frontmatter, counted in UTF-8 characters), so the next
// branch added to either has room. The details of a phase live in that phase's reference, not in the entry.
const LIMIT = 4000;
const bodyLength = (file) => Array.from(readFileSync(join(pluginRoot, file), 'utf8').split(/^---$/m).slice(2).join('---')).length;

test('the design skill body and the designer definition body each stay within 4000 characters', () => {
  for (const file of ['skills/design/uiux-design/SKILL.md', 'agents/designer.md']) {
    const n = bodyLength(file);
    assert.ok(n <= LIMIT, `${file} body is ${n} characters, over ${LIMIT}: move what only one phase uses into that phase's reference`);
  }
});

test('the design skill keeps a skeleton: each phase is one pointer and a done-condition, and the phase details sit in the phase references', () => {
  const body = readFileSync(join(pluginRoot, 'skills/design/uiux-design/SKILL.md'), 'utf8').split(/^---$/m).slice(2).join('---');
  for (const [phase, file] of [['阶段一', 'phase-one.md'], ['阶段二', 'phase-two.md'], ['阶段三', 'phase-three.md']]) {
    const at = body.search(new RegExp(`^## ${phase}`, 'm'));
    assert.ok(at >= 0, `no section ${phase}`);
    const rest = body.slice(at + 1);
    const section = rest.slice(0, Math.max(rest.indexOf('\n## '), 0) || rest.length);
    assert.ok(section.includes(`references/${file}`), `${phase} does not point at references/${file}`);
    assert.ok(section.length < 700, `${phase} is ${section.length} characters: the detail belongs in references/${file}`);
  }
  assert.doesNotMatch(body, /\| 不涨 \|/, 'the stop table belongs in phase-two.md');
});
