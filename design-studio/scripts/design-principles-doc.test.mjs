/**
 * Tripwire — the design principles `design-overall` reads before drawing describe one flow, say each AI tell in one
 * place, keep the five-level precedence in `design-law.md` only, keep the must-read pair short, and drop the retired
 * Open Design textbook files.
 *
 * Catches: the old static protocol (sign-off before pixels, the React port) coming back into `references/`; a tell
 * named in more than one file; `taste-file.md` repeating the five-level precedence list or dropping its pointer to
 * `design-law.md` or conflict handling; `drawing.md` + `design/design-law.md` growing past 2000 words; retired
 * textbook references (`laws-of-ux`, `accessibility-baseline`, `critique`) coming back; or `drawing.md` losing a
 * pointer to any of the 5 live principle files.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const refs = join(pluginRoot, 'skills', 'design-overall', 'references');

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

test('the five-level precedence lives only in design/design-law.md; taste-file.md points at it and keeps conflict handling', () => {
  const designLaw = docs.find((d) => d.name === join('design', 'design-law.md')).text;
  assert.match(designLaw, /^## Whose word wins$/m, 'design-law.md must hold the Whose word wins section');
  const whoseStart = designLaw.indexOf('## Whose word wins');
  const whoseEnd = designLaw.indexOf('\n## ', whoseStart + 1);
  const whoseSection = whoseEnd < 0 ? designLaw.slice(whoseStart) : designLaw.slice(whoseStart, whoseEnd);
  for (const level of ['1.', '2.', '3.', '4.', '5.']) {
    assert.ok(whoseSection.includes(`\n${level} `), `design-law.md Whose word wins is missing level ${level}`);
  }

  const tasteFile = readFileSync(join(pluginRoot, 'skills', 'taste', 'references', 'taste-file.md'), 'utf8');
  const precStart = tasteFile.indexOf('## 听谁的优先级');
  assert.ok(precStart >= 0, 'taste-file.md must keep the ## 听谁的优先级 section');
  const precEnd = tasteFile.indexOf('\n## ', precStart + 1);
  const precSection = precEnd < 0 ? tasteFile.slice(precStart) : tasteFile.slice(precStart, precEnd);

  assert.match(
    precSection,
    /\]\(\.\.\/\.\.\/design-overall\/references\/design\/design-law\.md\)/,
    'taste-file.md must link to ../../design-overall/references/design/design-law.md',
  );
  assert.match(precSection, /Whose word wins/, 'taste-file.md must point to the Whose word wins section');
  for (const repeated of ['无障碍底线', '人这次说的', '插件通用设计原则']) {
    assert.ok(!precSection.includes(repeated), `taste-file.md repeats precedence item: ${repeated}`);
  }
  assert.doesNotMatch(precSection, /^\d+\.\s/m, 'taste-file.md must not repeat a numbered precedence list');
  assert.match(precSection, /\*\*冲突处理\*\*[^\n]*并排摆给人/, 'taste-file.md must keep its conflict handling rule');

  const tasteSkill = readFileSync(join(pluginRoot, 'skills', 'taste', 'SKILL.md'), 'utf8');
  assert.match(
    tasteSkill,
    /\[`references\/taste-file\.md`\]\(references\/taste-file\.md\)（[^）]*冲突处理[^）]*）/,
    'taste/SKILL.md pointer summary for taste-file.md must mention 冲突处理',
  );
  assert.doesNotMatch(
    tasteSkill,
    /\[`references\/taste-file\.md`\]\(references\/taste-file\.md\)（[^）]*优先级顺序[^）]*）/,
    'taste/SKILL.md pointer summary for taste-file.md must not say 优先级顺序',
  );
});
