/**
 * Tripwire — the design principles `uiux-design` reads before drawing describe one flow, say each AI tell in one
 * place, and keep the must-read pair short.
 *
 * Catches: the old static protocol (sign-off before pixels, the React port) coming back into `references/`; a tell
 * named in more than one file; `drawing.md` + `design/design-law.md` growing past 3500 words; laws-of-ux pointing at
 * the retired "expression framework" name. It cannot tell whether what gets drawn is as good as before; that is the
 * human comparison in the PR.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const refs = join(pluginRoot, 'skills', 'uiux-design', 'references');

function files(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? files(p) : name.endsWith('.md') ? [p] : [];
  });
}

const docs = files(refs).map((p) => ({ name: relative(refs, p), text: readFileSync(p, 'utf8') }));

/** Whitespace-separated tokens, the measure `wc -w` gives (the spec's 4215 / 3227 counts use it). */
const words = (text) => text.split(/\s+/).filter(Boolean).length;

test('no reference describes the old static protocol', () => {
  for (const phrase of ['static-protocol', 'signed off before', 'Port to React']) {
    const hits = docs.filter((d) => d.text.includes(phrase)).map((d) => d.name);
    assert.deepEqual(hits, [], `"${phrase}" is back in ${hits.join(', ')}`);
  }
});

test('every named AI tell lives only in design/slop.md', () => {
  const tells = [
    'marquee', 'radial-halo', 'dark-glow', 'gpt-thin-border-wide-shadow', 'repeating-stripes-gradient',
    'codex-grid-background', 'blinking-cursor', 'shape-assembled-illustration', 'image-hover-transform',
    'theater-slop-phrase', 'calm-editorial-serif-default', 'reference-averaging', 'pulsing-dot',
  ];
  for (const tell of tells) {
    const hits = docs.filter((d) => d.text.includes(tell)).map((d) => d.name);
    assert.deepEqual(hits, [join('design', 'slop.md')], `${tell} is named in: ${hits.join(', ') || 'nowhere'}`);
  }
});

test('the two must-reads (drawing.md + design/design-law.md) total at most 3500 words', () => {
  const total = ['drawing.md', join('design', 'design-law.md')]
    .map((n) => docs.find((d) => d.name === n))
    .reduce((sum, d) => sum + words(d.text), 0);
  assert.ok(total <= 3500, `the must-reads are ${total} words`);
});

test('laws-of-ux no longer points at "the expression framework (`design-law.md`)"', () => {
  const laws = docs.find((d) => d.name === join('design', 'laws-of-ux.md'));
  assert.ok(!laws.text.includes('the expression framework (`design-law.md`)'));
});

test('drawing.md says when to read each principle file', () => {
  const drawing = docs.find((d) => d.name === 'drawing.md').text;
  for (const name of ['design-law', 'slop', 'critique', 'copy', 'landing', 'motion', 'accessibility-baseline', 'laws-of-ux']) {
    assert.match(drawing, new RegExp(`\\]\\(design/${name}\\.md\\)`), `drawing.md has no pointer to design/${name}.md`);
  }
});
