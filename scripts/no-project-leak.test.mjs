/**
 * Tripwire — the skills and references of idea-loop, design-studio and seo-expert stay project-agnostic.
 *
 * idea-loop was generalized out of one real product, and its references kept quoting that
 * product's decisions as if they were law (its accent color, its retired identity, its motion
 * whitelist). A product's visual language belongs in that product's own DESIGN.md, written through
 * the single write path in design-studio's design-modeling; the skills' references hold only principles that would survive a change of product.
 *
 * This test greps everything in idea-loop and in design-studio that an agent or a person reads — skills/, agents/,
 * docs/, README.md and the plugin AGENTS.md — for the known tells of the source project. It is a
 * tripwire, not a classifier: it catches the names we know, and a new example drawn from a real
 * project should be rewritten on a generic product before it lands. Two places are left out on
 * purpose: evals/ (replay cases are taken from real sessions) and scripts/ (test fixtures are test
 * data, not rules an agent reads). The command line's `_test.go` files are left out for the same reason: a fixture
 * that is the real answer of a tool (OpenSEO's keyword metrics, say) keeps the real words it came with.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const IDEA_LOOP = ['skills', 'agents', 'docs', 'README.md', 'AGENTS.md', 'bin', 'dyna-version', 'runtime'].map((p) => join('idea-loop', p));
const DESIGN_STUDIO = ['skills', 'agents', 'README.md', 'libexec', 'dyna-version'].map((p) => join('design-studio', p));
const SEO_EXPERT = ['skills', 'agents', 'README.md', 'libexec', 'dyna-version'].map((p) => join('seo-expert', p));
// the command line lives next to the plugins and ships with the same promise: nothing of a real project
const SCANNED = [...IDEA_LOOP, ...DESIGN_STUDIO, ...SEO_EXPERT, 'dyna'];

const TELLS = [
  /toeflair|tofelair|\btoefl\b/i,
  /备考|错题|练习次数|听力/,
  /electric blue/i,
  /#137fec|#0f6fd1/i,
  /retired-ink|tamed-aceternity/i,
  /\breal (product )?project\b/i,
  /\bthat project('s)?\b/i,
  /IntroTrialCTA|HomePage\.astro|btn-brand-inverse/,
];

function files(path) {
  if (!statSync(path).isDirectory()) return [path];
  return readdirSync(path).flatMap((name) => {
    const p = join(path, name);
    if (statSync(p).isDirectory()) return name === 'dist' ? [] : files(p);
    if (name.endsWith('_test.go')) return [];
    return /\.(md|mjs|json|go|ya?ml|html)$|^dyna$/.test(name) ? [p] : [];
  });
}

test('skills, agents, docs, README, AGENTS.md and the command line carry no project-specific names or examples', () => {
  const hits = [];
  for (const entry of SCANNED) {
    for (const file of files(join(repoRoot, entry))) {
      readFileSync(file, 'utf8').split('\n').forEach((line, i) => {
        const tell = TELLS.find((re) => re.test(line));
        if (tell) hits.push(`${relative(repoRoot, file)}:${i + 1}  ${tell}  ${line.trim().slice(0, 100)}`);
      });
    }
  }
  assert.deepEqual(hits, [], `project-specific content leaked into a plugin or the command line:\n${hits.join('\n')}`);
});

// home's fixed text is written into every user's home verbatim, so it is held to the same promise by name: the scan above
// must reach the file (it lives under skills/), and it carries no issue or PR number of the project it was drawn from.
const HOME_RULES = 'idea-loop/skills/engineering/setup/references/home-rules.md';

test('the fixed text dyna writes into home is among the scanned files and names no project, issue or PR', () => {
  const scanned = SCANNED.flatMap((entry) => files(join(repoRoot, entry))).map((f) => relative(repoRoot, f));
  assert.ok(scanned.includes(HOME_RULES), `${HOME_RULES} is not under a scanned path`);
  const text = readFileSync(join(repoRoot, HOME_RULES), 'utf8');
  assert.doesNotMatch(text, /#\d{2,}|\b(issue|PR)\s*#?\d+/i, 'an issue or PR number in the fixed text');
});
