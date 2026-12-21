/**
 * Tripwire — the design entry is `design-overall` alone.
 *
 * The design entry is `design-overall`; the intent file `design/tmp/<spec-slug>/intent.md` holds the design
 * direction and the canvas is the page the human looks at. The names listed in RETIRED
 * (`uiux-imagine`, `uiux-research`, `uiux-researcher`, `uiux-refine`, the direction note, the variant board and
 * handoff canvas) are retired. A pointer to a retired name sends an agent to a skill that does not exist, so no
 * place an agent or a person reads may name them.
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
// `uiux-refine-merge` is a spec slug, not the skill; `designer-master` is the unified design reviewer
const RETIRED = [/uiux-imagine\b/, /uiux-research/, /uiux-refine(?!-merge)/, /direction-note/, /direction note/i, /交接画布/, /board\.html/, /按意图出/, /Imagine handoff/i, /`handoff\//, /\bdesigner\b(?!-master)/, /design-change-sync/, /\bui-master\b/, /\bui-reviewer\b/, /\bdesign-steward\b/, /\buiux-imaginer\b/, /idea-loop:ui-measure\b/];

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
  for (const path of ['skills/design', 'skills/engineering/ui-measure', 'agents/uiux-researcher.md']) {
    assert.throws(() => statSync(join(pluginRoot, path)), { code: 'ENOENT' }, `${path} still exists`);
  }
});
