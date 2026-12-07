/**
 * Pins the sentences that make "the cover and the share card are made after the revision loop, from the final title and
 * thesis, and the brief makes no images" true in the docs (spec blog-publisher-rules-to-plugin, ticket 05; before it,
 * spec split-blog-publisher ticket 06 had the brief's 「配图」 step make them): seo-writing's brief reference has no
 * image step and no 「配图」 section; step 5 of seo-writing calls `cover` and `og` once the loop has ended (clean, or
 * three rounds and no `premise`) with the final title and thesis, the images go straight into the site's image directory
 * and the frontmatter, a human in the session sees the final draft and the images together; the loop reference has no
 * 「出图跟着变」 section any more; the article-fields reference points at that step and keeps the copy for an existing
 * brief that already has images; draft-spec says the brief makes no images and only an existing spec has `assets/`.
 *
 * SEO_DOCS_ROOT points the test at another copy of the plugin (e.g. the text before the change), to see it fail
 * there first.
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

const BRIEF = read('skills', 'seo', 'seo-writing', 'references', 'brief.md');
const FIELDS = read('skills', 'seo', 'seo-writing', 'references', 'article-fields.md');
const LOOP = read('skills', 'seo', 'seo-writing', 'references', 'revision-loop.md');
const OG = body(read('skills', 'seo', 'og', 'SKILL.md'));
const WRITING = body(read('skills', 'seo', 'seo-writing', 'SKILL.md'));
const DRAFT_SPEC = read('skills', 'engineering', 'issue-session', 'references', 'draft-spec.md');

/** The body of `## <title>` (up to the next `## ` heading), or '' when the heading is missing. */
function section(doc, title) {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
}

const STEP5 = section(WRITING, '5\\. 改稿循环[^\\n]*');
/** The sentence of step 5 that makes the images: it starts at the end of the loop. */
const IMAGES = STEP5.split('\n').find((l) => /idea-loop:cover/.test(l)) ?? '';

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
  assert.doesNotMatch(BRIEF, /idea-loop:cover|idea-loop:og/);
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
  assert.doesNotMatch(s, /封面|候选图|`idea-loop:cover`/);
});

test('seo-writing step 5: once the loop has ended (clean, or three rounds and no premise) it calls cover and og as skills, with the final title and thesis', () => {
  assert.ok(IMAGES, 'a line of step 5 calls idea-loop:cover');
  assert.match(IMAGES, /干净，或三轮到顶/);
  assert.match(IMAGES, /没有 `premise`/);
  assert.match(IMAGES, /用 Skill 工具调 `idea-loop:cover`、`idea-loop:og`/);
  assert.match(IMAGES, /标题和论点用终稿的/);
  const lines = STEP5.split('\n');
  assert.ok(lines.indexOf(IMAGES) > lines.findIndex((l) => /`premise`（改它要动论点/.test(l)), 'the images come after the premise paragraph, i.e. after the loop');
});

test('seo-writing step 5: the images go straight into the site\'s image directory and the frontmatter, and a human in the session sees the final draft and the images together', () => {
  assert.match(IMAGES, /图直接进站点图片目录、写各语言版本的 frontmatter/);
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
  assert.doesNotMatch(LOOP, /idea-loop:cover|idea-loop:og|重出图/);
});

test('article-fields: 「封面和 OG 的字段」 points at step 5 for new articles and keeps the copy for an existing brief with images', () => {
  const w = section(WRITING, '4\\. 写');
  const line = w.split('\n').find((l) => /^- \*\*封面和 OG 的字段\*\*/.test(l));
  assert.ok(line, 'a 封面和 OG 的字段 bullet in step 4');
  assert.match(line, /references\/article-fields\.md/);
  assert.match(line, /第 5 步/);
  const field = section(FIELDS, '封面和 OG 的字段');
  assert.match(field, /第 5 步/);
  assert.match(field, /从 `<项目目录>\/docs\/spec\/<spec-slug>\/assets\/` 拷进 SEO\.md「配图」节的图片目录/);
  assert.match(field, /各语言版本[^\n]*frontmatter/);
  assert.match(field, /SEO\.md「配图」节的封面字段、OG 字段/);
  assert.match(field, /人在场[^\n]*问[^\n]*托管[^\n]*同站已有文章[^\n]*找不到就不写/, 'same fallback as cover / og');
  assert.doesNotMatch(field, /先出图/, 'an article without a 「配图」 section is not drawn for here: step 5 draws');
  const keys = read('skills', 'engineering', 'setup', 'references', 'seo', 'seo-md.md');
  for (const k of ['封面字段', 'OG 字段']) assert.ok(keys.includes(k), `${k} is a key in the SEO.md format doc`);
});

test('og no longer reads a headline from a brief section: the title comes from the caller or the article', () => {
  assert.doesNotMatch(OG, /brief「配图」/);
  assert.match(OG, /调用方给的标题/);
});

// 0.2.0: the spec lands in home and a triage session opens no branch. The brief makes no images any more; a spec that
// was drafted earlier may still have assets/, which go to home with it and into the site with the article.
test('draft-spec: the brief makes no images; only a spec that already has assets/ commits them, to home with the spec', () => {
  const check = DRAFT_SPEC.split('\n').find((l) => /改动只在该在的地方/.test(l));
  assert.ok(check, 'the check line exists');
  assert.match(check, /brief 不再出图/);
  assert.match(check, /spec\/<slug>\/assets\//, 'the check still allows the images an existing spec already has');
  assert.doesNotMatch(check, /出了配图/);
  const commit = section(DRAFT_SPEC, '提交');
  assert.match(commit, /已有 `assets\/` 的存量 spec/);
  assert.match(commit, /assets\/[^。]*随 spec 一起提交到 home/, 'the commit step takes them to home with the spec');
  assert.match(commit, /不为它开 `issue\/<号>-<slug>` 分支/, 'a triage session opens no branch for them');
  assert.match(commit, /拷进站点的图片目录/, 'the todo session copies them into the image directory');
  assert.doesNotMatch(commit, /出了配图/);
});

test('draft-spec: the one question a human in the session is asked is the angle, not the angle and a cover subject', () => {
  const line = DRAFT_SPEC.split('\n').find((l) => /唯一的例外是/.test(l));
  assert.ok(line, 'the exception line exists');
  assert.match(line, /brief 分支的角度/);
  assert.doesNotMatch(line, /封面主体|合成一问/);
});

test('cover and og exist as skills the step can call', () => {
  for (const s of ['cover', 'og']) assert.ok(existsSync(path('skills', 'seo', s, 'SKILL.md')), `${s}/SKILL.md exists`);
});
