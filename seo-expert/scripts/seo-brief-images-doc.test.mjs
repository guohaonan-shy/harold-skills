/**
 * Pins that the cover and the share card are made after the revision loop, from the final title and thesis,
 * and that the brief makes no images.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const read = (...p) => readFileSync(path(...p), 'utf8');
const body = (md) => md.split(/^---\s*$/m).slice(2).join('---');

const BRIEF = read('skills', 'seo-writing', 'references', 'brief.md');
const FIELDS = read('skills', 'seo-writing', 'references', 'article-fields.md');
const LOOP = read('skills', 'seo-writing', 'references', 'revision-loop.md');
const OG = body(read('skills', 'og', 'SKILL.md'));
const WRITING = body(read('skills', 'seo-writing', 'SKILL.md'));

function section(doc, title) {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
}

const STEP5 = section(WRITING, '5\\. 改稿循环[^\\n]*');
const IMAGES = STEP5.split('\n').find((l) => /seo-expert:cover/.test(l)) ?? '';

test('brief reference: no step makes images, and the step that writes the brief out follows the title and description step', () => {
  const heads = [...BRIEF.matchAll(/^## (\d+)\. (.+)$/gm)].map((m) => `${m[1]}. ${m[2]}`);
  const at = (re) => heads.findIndex((h) => re.test(h));
  assert.equal(at(/配图/), -1, `no 配图 step (headings: ${heads.join(' | ')})`);
  const titleStep = at(/内链、title、description/);
  const writeStep = at(/写进去/);
  assert.ok(titleStep >= 0 && writeStep >= 0);
  assert.equal(writeStep, titleStep + 1, 'the step that writes the brief out follows the title and description step');
});

test('brief reference: it calls neither cover nor og, its intro hands out no images, and the brief template has no 「配图」 section', () => {
  assert.doesNotMatch(BRIEF, /seo-expert:cover|seo-expert:og/);
  const intro = BRIEF.split('\n## ')[0];
  assert.match(intro, /brief 不出图/);
  assert.doesNotMatch(intro, /顺手出好|配图|候选图/);
  assert.match(intro, /第 4、6 步/, 'the intro points at the angle step and the write-out step by their current numbers');
  const tpl = BRIEF.match(/```markdown([\s\S]*?)```/)[1];
  assert.doesNotMatch(tpl, /#### 配图/);
  assert.doesNotMatch(tpl, /封面主体|OG 大标题|图的位置|图的来源/);
});

test('brief reference step 4: a human in the session is given the angle candidates to pick from, with no cover subject and no candidate images', () => {
  const s = section(BRIEF, '4\\. 判意图、类型、能补什么');
  const line = s.split('\n').find((l) => /^- \*\*人在场\*\*/.test(l));
  assert.ok(line, 'a 人在场 line in step 4');
  assert.match(line, /角度候选/);
  assert.match(line, /第 5 步/);
  assert.doesNotMatch(s, /封面|候选图|`seo-expert:cover`/);
});

test('seo-writing step 5: once the loop has ended (clean, or three rounds and no premise) it calls cover and og as skills, with the final title and thesis', () => {
  assert.ok(IMAGES, 'a line of step 5 calls seo-expert:cover');
  assert.match(IMAGES, /干净，或三轮到顶/);
  assert.match(IMAGES, /没有 `premise`/);
  assert.match(IMAGES, /调 `seo-expert:cover`、`seo-expert:og`/);
  assert.match(IMAGES, /标题和论点用终稿的/);
  const lines = STEP5.split('\n');
  assert.ok(lines.indexOf(IMAGES) > lines.findIndex((l) => /`premise`（改它要动论点/.test(l)), 'the images come after the premise paragraph, i.e. after the loop');
});

test('seo-writing step 5: the images go straight into the site\'s image directory and the frontmatter, and a human in the session sees the final draft and the images together', () => {
  assert.match(IMAGES, /图进站点图片目录、写 frontmatter/);
  assert.match(IMAGES, /人在场[^\n]*终稿和图一起摆给人/);
});

test('seo-writing: an existing brief that already has a 「配图」 section keeps its images (copied by article-fields.md, not drawn again at step 5)', () => {
  assert.match(IMAGES, /存量 brief 已有图的除外/);
  const line = section(WRITING, '4\\. 写').split('\n').find((l) => /^- \*\*封面和 OG 的字段\*\*/.test(l));
  assert.match(line, /存量 brief 的「配图」一节列了图的[^\n]*references\/article-fields\.md[^\n]*图不重出/);
});

test('seo-writing step 5: the completion condition names the images, and "re-draw when the title changed" is gone from step 5 and from the loop reference', () => {
  assert.match(STEP5.split('完成条件：')[1] ?? '', /图/);
  assert.doesNotMatch(STEP5, /出图跟着变/);
  assert.doesNotMatch(LOOP, /出图跟着变/);
  assert.doesNotMatch(LOOP, /seo-expert:cover|seo-expert:og|重出图/);
});

test('article-fields: 「封面和 OG 的字段」 points at step 5 for new articles and keeps the copy for an existing brief with images', () => {
  const w = section(WRITING, '4\\. 写');
  const line = w.split('\n').find((l) => /^- \*\*封面和 OG 的字段\*\*/.test(l));
  assert.ok(line, 'a 封面和 OG 的字段 bullet in step 4');
  assert.match(line, /references\/article-fields\.md/);
  assert.match(line, /第 5 步/);
  const field = section(FIELDS, '封面和 OG 的字段');
  assert.match(field, /第 5 步/);
  assert.match(field, /从存量 brief 指定的配图目录拷进 `SEO\.md`「配图」节的图片目录/);
  assert.match(field, /各语言版本[^\n]*frontmatter/);
  assert.match(field, /`SEO\.md`「配图」节的封面字段、OG 字段/);
  assert.match(field, /人在场[^\n]*问[^\n]*托管[^\n]*同站已有文章[^\n]*找不到就不写/, 'same fallback as cover / og');
  assert.doesNotMatch(field, /先出图/, 'an article without a 「配图」 section is not drawn for here: step 5 draws');
  const keys = read('skills', 'seo-setup', 'references', 'seo-md.md');
  for (const k of ['封面字段', 'OG 字段']) assert.ok(keys.includes(k), `${k} is a key in the SEO.md format doc`);
});

test('og no longer reads a headline from a brief section: the title comes from the caller or the article', () => {
  assert.doesNotMatch(OG, /brief「配图」/);
  assert.match(OG, /调用方给的标题/);
});

test('cover and og exist as skills the step can call', () => {
  for (const s of ['cover', 'og']) assert.ok(existsSync(path('skills', s, 'SKILL.md')), `${s}/SKILL.md exists`);
});
