/**
 * Pins that seo-expert/README.md documents the decoupled blog workflow (brief → writing & revision loop
 * handing back 待出图参数 → upstream images → publish gate), the writing lint command, and the SEO.md keys.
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

test('seo-expert/README.md has a decoupled blog workflow section with upstream image handoff', () => {
  assert.ok(BLOG, 'a "## The blog workflow" section exists');
  assert.match(BLOG, /\*\*Brief\*\*[\s\S]*makes no images/);
  assert.match(BLOG, /\*\*Draft, revision loop, and pending-image handback\*\*[\s\S]*`dyna writer lint`[\s\S]*`待出图参数`/);
  assert.match(BLOG, /\*\*Upstream images\*\*/);
  assert.match(BLOG, /\*\*Publish\*\*[\s\S]*`dyna seo check`/);
  const order = ['**Brief**', '**Draft, revision loop, and pending-image handback**', '**Upstream images**', '**Publish**'].map((h) => BLOG.indexOf(h));
  assert.deepEqual(order, [...order].sort((a, b) => a - b), 'in that order');
  assert.ok(order.every((i) => i >= 0));
  assert.doesNotMatch(BLOG, /seo-expert:cover|seo-expert:og|blog-cover|og-card|re-runs `cover`/);
});

test("the README says a `premise` or `ask-author` stops the loop and blocks pending-image handback", () => {
  assert.match(BLOG, /`premise` or `ask-author` finding stops the loop/);
  assert.match(BLOG, /writing judge's own words/);
  assert.match(BLOG, /without `premise` or `ask-author`/);
});

test('the README names what a project writes: the 写作 and 配图 keys of SEO.md without old DESIGN.md component recipes', () => {
  for (const k of ['lint 配置', '补充 lint', '第二评委', '`SEO.md` 「配图」', 'DESIGN.md']) {
    assert.ok(BLOG.includes(k), `README blog section names ${k}`);
  }
  assert.doesNotMatch(BLOG, /`blog-cover`|`og-card`/);
  assert.match(BLOG, /skills\/seo-setup\/references\/seo-md\.md/);
});

test('the skills table lists seo-writing with writing lint, and no longer lists cover or og', () => {
  assert.match(README, /\| `seo-writing` \|[^\n]*`dyna writer lint`/);
  assert.doesNotMatch(README, /\| `cover` \|/);
  assert.doesNotMatch(README, /\| `og` \|/);
});

test('every skill and SEO.md key the blog section names exists, and cover/og are removed', () => {
  for (const f of [
    ['skills', 'seo-writing', 'SKILL.md'],
    ['skills', 'seo-publish', 'SKILL.md'],
    ['skills', 'seo-setup', 'references', 'seo-md.md'],
  ]) {
    assert.ok(existsSync(join(root, ...f)), `${f.join('/')} exists`);
  }
  for (const removed of ['cover', 'og']) {
    assert.equal(existsSync(join(root, 'skills', removed)), false, `skills/${removed} is removed`);
  }
  const format = readIf('skills', 'seo-setup', 'references', 'seo-md.md');
  for (const k of ['lint 配置', '补充 lint', '第二评委', '## 配图']) assert.ok(format.includes(k), `the format file has ${k}`);
});
