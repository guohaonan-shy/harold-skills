/**
 * Pins that the brief makes no images, seo-writing step 5 calls no image skill, step 6 hands back
 * structured 待出图参数 for upstream image generation, and existing briefs with images stay compatible.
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
const WRITING = body(read('skills', 'seo-writing', 'SKILL.md'));

function section(doc, title) {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
}

const STEP5 = section(WRITING, '5\\. 改稿循环[^\\n]*');
const STEP6 = section(WRITING, '6\\. 检查，交回[^\\n]*');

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

test('seo-writing step 5: does not call any image skill or generate images, and hands off via step 6', () => {
  assert.match(STEP5, /不调用任何出图技能/);
  assert.match(STEP5, /不生成新文图片/);
  assert.match(STEP5, /第 6 步交回待出图参数/);
  assert.doesNotMatch(STEP5, /seo-expert:cover|seo-expert:og|重出图|出图跟着变/);
  assert.doesNotMatch(LOOP, /出图跟着变|seo-expert:cover|seo-expert:og|重出图/);
});

test('seo-writing step 6 & article-fields: hands back structured 待出图参数 (article metadata + 6 SEO.md 配图 keys) when按 brief 写 without premise/ask-author or existing brief images', () => {
  assert.match(STEP6, /无 `premise` \/ `ask-author` 且非存量 brief 已有图时/);
  assert.match(STEP6, /references\/article-fields\.md`「待出图参数」/);
  assert.doesNotMatch(STEP6, /`cover` 和 `og`/);
  const params = section(FIELDS, '待出图参数');
  assert.ok(params, 'article-fields.md defines 「待出图参数」');
  for (const item of ['各语言终稿路径', '`title`', '`slug`', '一句话核心论点', '`description`', '语言列表', '文章类型原值', '`writing.typeField`']) {
    assert.ok(params.includes(item), `待出图参数 names ${item}`);
  }
  for (const key of ['dir', 'tool', 'coverField', 'ogField', 'designMd', 'ogAssets']) {
    assert.ok(params.includes(`\`${key}\``), `待出图参数 includes ${key}`);
  }
  assert.match(params, /缺项标空/);
});

test('article-fields: 「封面和 OG 的字段」 points at step 6 待出图参数 for new articles and keeps the copy for an existing brief with images', () => {
  const w = section(WRITING, '4\\. 写');
  const line = w.split('\n').find((l) => /^- \*\*封面和 OG 的字段\*\*/.test(l));
  assert.ok(line, 'a 封面和 OG 的字段 bullet in step 4');
  assert.match(line, /references\/article-fields\.md/);
  assert.match(line, /第 6 步交回待出图参数/);
  assert.doesNotMatch(line, /新文的图第 5 步出/);
  const field = section(FIELDS, '封面和 OG 的字段');
  assert.match(field, /第 6 步/);
  assert.match(field, /待出图参数/);
  assert.doesNotMatch(field, /`cover`|`og`/);
  assert.match(field, /从存量 brief 指定的配图目录拷进 `SEO\.md`「配图」节的图片目录/);
  assert.match(field, /各语言版本[^\n]*frontmatter/);
  assert.match(field, /`SEO\.md`「配图」节的封面字段、OG 字段/);
  assert.match(field, /人在场[^\n]*问[^\n]*托管[^\n]*同站已有文章[^\n]*找不到就不写/);
  assert.doesNotMatch(field, /先出图/);
  const keys = read('skills', 'seo-setup', 'references', 'seo-md.md');
  for (const k of ['封面字段', 'OG 字段']) assert.ok(keys.includes(k), `${k} is a key in the SEO.md format doc`);
});

test('cover and og are removed from seo-expert', () => {
  for (const s of ['cover', 'og']) assert.equal(existsSync(path('skills', s)), false, `skills/${s} is removed`);
});
