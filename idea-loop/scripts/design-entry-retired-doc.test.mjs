/**
 * Tripwire — the design entry is `uiux-design` alone.
 *
 * `uiux-imagine` (variant board, direction note, handoff canvas), `uiux-research` and the `uiux-researcher`
 * agent were folded into one design skill: the intent file `design/tmp/<spec-slug>/intent.md` replaced the
 * direction note, the one Artifact page replaced the board. The merged skill was first called `uiux-refine` and
 * is now `uiux-design`. A pointer to a retired name sends an agent to a skill that does not exist, so no place
 * an agent or a person reads may still name them.
 *
 * design-studio, which has that skill, checks its own text the same way.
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
  for (const path of ['skills/design', 'agents/uiux-researcher.md']) {
    assert.throws(() => statSync(join(pluginRoot, path)), { code: 'ENOENT' }, `${path} still exists`);
  }
});
