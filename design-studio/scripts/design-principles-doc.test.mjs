/**
 * Tripwire — the design principles `uiux-design` reads before drawing describe one flow, say each AI tell in one
 * place, keep the must-read pair short, and drop the retired Open Design textbook files.
 *
 * Catches: the old static protocol (sign-off before pixels, the React port) coming back into `references/`; a tell
 * named in more than one file; `drawing.md` + `design/design-law.md` growing past 2000 words; retired textbook
 * references (`laws-of-ux`, `accessibility-baseline`, `critique`) coming back; or `drawing.md` losing a pointer to
 * any of the 5 live principle files.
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
    'theater-slop-phrase', 'calm-editorial-serif-default', 'reference-averaging', 'pulsing-dot', 'bounce-easing',
  ];
  for (const tell of tells) {
    const hits = docs.filter((d) => d.text.includes(tell)).map((d) => d.name);
    assert.deepEqual(hits, [join('design', 'slop.md')], `${tell} is named in: ${hits.join(', ') || 'nowhere'}`);
  }
});

test('the two must-reads (drawing.md + design/design-law.md) total at most 2000 words', () => {
  const total = ['drawing.md', join('design', 'design-law.md')]
    .map((n) => docs.find((d) => d.name === n))
    .reduce((sum, d) => sum + words(d.text), 0);
  assert.ok(total <= 2000, `the must-reads are ${total} words`);
});

test('retired textbook principle files are gone and unreferenced', () => {
  for (const retired of ['laws-of-ux.md', 'accessibility-baseline.md', 'critique.md']) {
    const filePath = join('design', retired);
    assert.equal(docs.find((d) => d.name === filePath), undefined, `${filePath} should be deleted`);
    const linkHits = docs.filter((d) => d.text.includes(`](design/${retired})`) || d.text.includes(`](${retired})`)).map((d) => d.name);
    assert.deepEqual(linkHits, [], `${retired} is still linked from ${linkHits.join(', ')}`);
  }
});

test('drawing.md says when to read each principle file', () => {
  const drawing = docs.find((d) => d.name === 'drawing.md').text;
  for (const name of ['design-law', 'slop', 'copy', 'landing', 'motion']) {
    assert.match(drawing, new RegExp(`\\]\\(design/${name}\\.md\\)`), `drawing.md has no pointer to design/${name}.md`);
  }
});
