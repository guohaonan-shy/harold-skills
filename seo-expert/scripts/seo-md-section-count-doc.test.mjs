/**
 * Pins that no seo-expert skill hard-codes how many sections SEO.md has.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const read = (...p) => readFileSync(path(...p), 'utf8');

const NUM = '[一二三四五六七八九十零两\\d]+';

const seoSkills = readdirSync(path('skills'), { withFileTypes: true })
  .filter((d) => d.isDirectory() && existsSync(path('skills', d.name, 'SKILL.md')))
  .map((d) => d.name);

test('no seo-expert skill states a section count right after reading SEO.md', () => {
  const offenders = [];
  for (const name of seoSkills) {
    const body = read('skills', name, 'SKILL.md');
    const m = body.match(new RegExp(`读出${NUM}\\s*(个\\s*)?(小)?节`));
    if (m) offenders.push(`${name}: ${m[0]}`);
  }
  assert.deepEqual(offenders, [], 'say "读出各节", not a number: the format file owns the section list');
});

test('the six skills that read SEO.md with `dyna seo parse` still do so, and say 读出各节', () => {
  const readers = ['keyword-clustering', 'keyword-research', 'competitor-analysis', 'seo-outreach/references/prospecting.md', 'seo-audit', 'seo-coach'];
  for (const name of readers) {
    const body = name.endsWith('.md') ? read('skills', ...name.split('/')) : read('skills', name, 'SKILL.md');
    assert.match(body, /`dyna seo parse <SEO\.md>` 读出各节/, name);
  }
});
