/**
 * Pins the docs of SEO.md's keys in seo-setup — 「写作」's lint 配置 / 补充 lint / 第二评委 and the 「配图」 section.
 */
import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync as fsMkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseSeoMd } from './dyna-seo-parse.mjs';
import { runDyna } from './dyna-test-bin.mjs';

const tempDirs = [];
const mkdtempSync = (...args) => {
  const dir = fsMkdtempSync(...args);
  tempDirs.push(dir);
  return dir;
};
after(() => {
  for (const dir of tempDirs) rmSync(dir, { recursive: true, force: true });
});

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const read = (...p) => readFileSync(path(...p), 'utf8');

const FORMAT = read('skills', 'seo-setup', 'references', 'seo-md.md');
const SETUP = read('skills', 'seo-setup', 'SKILL.md');
const TEMPLATE = FORMAT.match(/```markdown([\s\S]*?)```/)[1];
const README = read('README.md');

const row = (name) => FORMAT.split('\n').find((l) => l.startsWith(`| ${name} |`)) ?? '';
const section = (doc, title) => {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
};

test('seo-md.md: ten sections, the template has 配图 right after 写作 with its six keys', () => {
  assert.match(FORMAT, /十个 `## ` 小节（「分析」可选）/);
  assert.doesNotMatch(FORMAT, /九个 `## ` 小节/);
  const at = (h) => TEMPLATE.indexOf(`\n## ${h}\n`);
  assert.ok(at('写作') > 0 && at('配图') > at('写作') && at('品牌') > at('配图'), '写作 → 配图 → 品牌');
  const images = section(TEMPLATE, '配图');
  for (const key of ['图片目录', '生图工具', '封面字段', 'OG 字段', 'DESIGN.md 路径', 'OG 版式目录']) assert.match(images, new RegExp(`^- ${key}：`, 'm'), key);
});

test('seo-md.md: the template of 写作 has the three writing-check keys', () => {
  const writing = section(TEMPLATE, '写作');
  for (const key of ['lint 配置', '补充 lint', '第二评委']) assert.match(writing, new RegExp(`^- ${key}：`, 'm'), key);
});

test('seo-md.md: the template parses to a value for every writing-check and image key, 无 included', () => {
  const s = parseSeoMd(TEMPLATE);
  for (const k of ['lintConfig', 'extraLint', 'secondJudge', 'imageDir', 'imageTool', 'coverField', 'ogField', 'designMd', 'ogAssets']) {
    assert.equal(s.confirmed[k], true, `the template writes ${k}`);
  }
  assert.ok(s.writing.lintConfig && s.writing.extraLint, 'the template shows a lint config and a supplementary lint');
  assert.ok(Object.values(s.images).every(Boolean), 'the template shows a value for every 配图 key');
});

test('seo-md.md: the 每节读的人 table says what the writing-check keys are and who reads them', () => {
  const r = row('写作');
  for (const key of ['lint 配置', '补充 lint', '第二评委']) assert.ok(r.includes(key), `${key} is in the 写作 row`);
  assert.match(r, /JSON/, 'lint 配置 is a JSON file');
  assert.match(r, /seo-writing/, 'seo-writing reads them');
});

test('seo-md.md: the 每节读的人 table has a 配图 row: the keys, the 内容路径 rule, and who reads them', () => {
  const r = row('配图');
  assert.ok(r, 'no 配图 row');
  for (const key of ['图片目录', '生图工具', '封面字段', 'OG 字段', 'DESIGN.md 路径', 'OG 版式目录']) assert.ok(r.includes(key), `${key} is in the 配图 row`);
  assert.match(r, /先相对项目目录找再相对代码仓库根找/);
  assert.match(r, /内容路径以内/);
  assert.match(r, /`dyna seo scope --image-dir`/);
  assert.match(r, /`seo-writing`（交回待出图参数供上层出图流程）/);
  assert.doesNotMatch(r, /`cover`|`og`/);
});

test('seo-md.md: each writing-check and image key is written once in the template', () => {
  for (const key of ['lint 配置', '补充 lint', '第二评委', '图片目录', '生图工具', '封面字段', 'OG 字段', 'DESIGN.md 路径', 'OG 版式目录']) {
    assert.equal(TEMPLATE.split(`\n- ${key}：`).length - 1, 1, key);
  }
});

test('seo-setup: the writing-check keys and 配图 are inferred, asked and checked through writing-images.md', () => {
  assert.ok(SETUP.includes('references/writing-images.md'), 'seo-setup points at writing-images.md');
  assert.ok(existsSync(path('skills', 'seo-setup', 'references', 'writing-images.md')), 'the reference exists');
  assert.ok(SETUP.includes('references/pick-project.md'), 'seo-setup points at pick-project.md');
  assert.ok(existsSync(path('skills', 'seo-setup', 'references', 'pick-project.md')), 'pick-project.md exists');
});

test('writing-images.md: a recommendation and a question per key, and the image-directory check before it is written', () => {
  const ref = read('skills', 'seo-setup', 'references', 'writing-images.md');
  for (const key of ['lint 配置', '补充 lint', '第二评委', '图片目录', '生图工具', '封面字段', 'OG 字段', 'DESIGN.md 路径', 'OG 版式目录']) {
    assert.ok(ref.includes(key), `${key} is covered`);
  }
  const check = section(ref, '图片目录写入前校验');
  assert.match(check, /dyna seo scope <项目目录>\/SEO\.md --image-dir=/);
  assert.match(check, /inScope/);
  assert.match(ref, /每轮最多三个问题/);
  assert.match(ref, /\| OG 版式目录 \|/);
});

test('seo-md.md & writing-images.md: 配图 config is passed through via 待出图参数, OG layout directory has a format, and no old blog-cover recipe remains', () => {
  const s = section(FORMAT, '配图配置的使用与 OG 版式目录');
  assert.ok(s, 'a section for 配图 config pass-through and OG layout directory');
  assert.match(s, /待出图参数/);
  assert.match(s, /OG 版式目录[^\n]*`_shared\.css`、`_shared\.js`/);
  assert.doesNotMatch(FORMAT, /blog-cover/);
  assert.doesNotMatch(s, /`cover`|`og`/);
  const ref = read('skills', 'seo-setup', 'references', 'writing-images.md');
  assert.doesNotMatch(ref, /blog-cover/);
});

test('README: the seo-setup row lists the writing-check keys and the 配图 section', () => {
  const line = README.split('\n').find((l) => l.startsWith('| `seo-setup` |')) ?? '';
  assert.match(line, /ten sections/);
  assert.match(line, /补充 lint/);
  assert.match(line, /配图/);
  assert.match(line, /image directory/);
});

function sectionOutsideFences(doc, title) {
  const out = [];
  let inSection = false;
  let fenced = false;
  for (const line of doc.split('\n')) {
    if (line.startsWith('```')) fenced = !fenced;
    if (!fenced && line.startsWith('## ')) {
      if (inSection) break;
      inSection = line === `## ${title}`;
      continue;
    }
    if (inSection) out.push(line);
  }
  return out.join('\n');
}
const WRITING_NOTES = sectionOutsideFences(FORMAT, '写作：lint 配置、范文与第二评委');

test('seo-md.md: the lint 配置 example is accepted by the real lint', () => {
  assert.ok(WRITING_NOTES, 'the section exists');
  const json = (WRITING_NOTES.match(/```json\n([\s\S]*?)```/) ?? [])[1] ?? '';
  const config = JSON.parse(json);
  assert.deepEqual(Object.keys(config.thresholds), ['maxSentencesPerParagraphByType']);
  assert.equal(config.fields.cta, 'cta.buttonHref');
  for (const rule of ['zh-corner-quote', 'cta-link', 'correction-phrasing']) assert.ok(WRITING_NOTES.includes(`\`${rule}\``), `${rule} is explained`);
  const dir = mkdtempSync(join(tmpdir(), 'seo-md-lint-config-'));
  writeFileSync(join(dir, 'a.en.md'), '---\ntitle: T\n---\n\nHello.\n');
  const cfgPath = join(dir, 'lint.json');
  for (const cfg of [config, { disableRules: ['zh-corner-quote', 'cta-link', 'correction-phrasing'] }]) {
    writeFileSync(cfgPath, JSON.stringify(cfg));
    const r = runDyna(['seo', 'writing', 'lint', `--config=${cfgPath}`, join(dir, 'a.en.md')]);
    assert.notEqual(r.status, 2, `lint accepts ${JSON.stringify(cfg)}: ${r.stderr}`);
  }
});
