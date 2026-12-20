/**
 * Pins that seo-expert/README.md documents the four-step blog workflow, the writing/image skills,
 * the writing lint command, and the SEO.md / DESIGN.md configuration keys.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const readIf = (...p) => (existsSync(join(root, ...p)) ? readFileSync(join(root, ...p), 'utf8') : '');

const README = readIf('README.md');

function section(doc, hashes, headingStart) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`${hashes} ${headingStart}`));
  if (start < 0) return '';
  const rest = lines.slice(start + 1);
  const level = hashes.length;
  const end = rest.findIndex((l) => {
    const m = /^(#{1,6}) /.exec(l);
    return m && m[1].length <= level;
  });
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

const BLOG = section(README, '##', 'The blog workflow');

test('seo-expert/README.md has a blog workflow section with the four steps (the images come after the revision loop)', () => {
  assert.ok(BLOG, 'a "## The blog workflow" section exists');
  assert.match(BLOG, /four steps/);
  assert.match(BLOG, /\*\*Brief\*\*[\s\S]*makes no images/);
  assert.match(BLOG, /\*\*Draft, then a revision loop\*\*[\s\S]*`dyna writer lint`/);
  assert.match(BLOG, /\*\*Images, after the loop\*\*[\s\S]*`seo-expert:cover`[\s\S]*`seo-expert:og`[\s\S]*final title and thesis/);
  assert.match(BLOG, /\*\*Publish\*\*[\s\S]*`dyna seo check`/);
  const order = ['**Brief**', '**Draft, then a revision loop**', '**Images, after the loop**', '**Publish**'].map((h) => BLOG.indexOf(h));
  assert.deepEqual(order, [...order].sort((a, b) => a - b), 'in that order');
  assert.ok(order.every((i) => i >= 0));
  assert.doesNotMatch(BLOG, /re-runs `cover`/);
});

test("the README says a `premise` or `ask-author` stops the loop and blocks image generation", () => {
  assert.match(BLOG, /`premise` or `ask-author` finding stops the loop/);
  assert.match(BLOG, /writing judge's own words/);
  assert.match(BLOG, /without `premise` or `ask-author`/);
});

test('the README names what a project writes: the 写作 and 配图 keys of SEO.md and the two DESIGN.md components', () => {
  for (const k of ['lint 配置', '补充 lint', '第二评委', '`SEO.md` 「配图」', '`blog-cover`', '`og-card`', 'DESIGN.md']) {
    assert.ok(BLOG.includes(k), `README blog section names ${k}`);
  }
  assert.match(BLOG, /skills\/seo-setup\/references\/seo-md\.md/);
});

test('the skills table lists seo-writing, cover, and og, and the writing lint under seo-writing', () => {
  assert.match(README, /\| `seo-writing` \|[^\n]*`dyna writer lint`/);
  assert.match(README, /\| `cover` \|/);
  assert.match(README, /\| `og` \|/);
});

test('every skill and SEO.md key the blog section names exists', () => {
  for (const f of [
    ['skills', 'seo-writing', 'SKILL.md'],
    ['skills', 'cover', 'SKILL.md'],
    ['skills', 'og', 'SKILL.md'],
    ['skills', 'seo-publish', 'SKILL.md'],
    ['skills', 'seo-setup', 'references', 'seo-md.md'],
  ]) {
    assert.ok(existsSync(join(root, ...f)), `${f.join('/')} exists`);
  }
  const format = readIf('skills', 'seo-setup', 'references', 'seo-md.md');
  for (const k of ['lint 配置', '补充 lint', '第二评委', '## 配图']) assert.ok(format.includes(k), `the format file has ${k}`);
});
