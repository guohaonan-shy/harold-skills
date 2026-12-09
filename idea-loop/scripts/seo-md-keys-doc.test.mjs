/**
 * Pins the docs of SEO.md's new keys — 「写作」's lint 配置 / 补充 lint / 第二评委 and the 「配图」 section
 * (图片目录 / 生图工具 / 封面字段 / OG 字段 / DESIGN.md 路径): the format file's template and 「每节读的人」
 * table carry them and say who reads them, the template parses to a value for every key (so a key the doc
 * names and the script does not read, or the other way round, goes red), and setup's SEO module asks for them and
 * checks the image directory against 内容路径 before it writes it.
 *
 * SEO_DOCS_ROOT points the test at another copy of the plugin (e.g. the text before the change), to see
 * it fail there first.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseSeoMd } from './dyna-seo-parse.mjs';
import { runDyna } from './dyna-test-bin.mjs';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const read = (...p) => readFileSync(path(...p), 'utf8');

const FORMAT = read('skills', 'engineering', 'setup', 'references', 'seo', 'seo-md.md');
const SETUP_FILE = read('skills', 'engineering', 'setup', 'references', 'seo', 'steps.md');
const SETUP = SETUP_FILE; // a reference file: no frontmatter to cut off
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

test('seo-md.md: the template of 写作 has the three new keys', () => {
  const writing = section(TEMPLATE, '写作');
  for (const key of ['lint 配置', '补充 lint', '第二评委']) assert.match(writing, new RegExp(`^- ${key}：`, 'm'), key);
});

test('seo-md.md: the template parses to a value for every new key, 无 included (the doc and the script read the same keys)', () => {
  const s = parseSeoMd(TEMPLATE);
  for (const k of ['lintConfig', 'extraLint', 'secondJudge', 'imageDir', 'imageTool', 'coverField', 'ogField', 'designMd', 'ogAssets']) {
    assert.equal(s.confirmed[k], true, `the template writes ${k}`);
  }
  assert.ok(s.writing.lintConfig && s.writing.extraLint, 'the template shows a lint config and a supplementary lint');
  assert.ok(Object.values(s.images).every(Boolean), 'the template shows a value for every 配图 key');
});

test('seo-md.md: the 每节读的人 table says what the new 写作 keys are and who reads them', () => {
  const r = row('写作');
  for (const key of ['lint 配置', '补充 lint', '第二评委']) assert.ok(r.includes(key), `${key} is in the 写作 row`);
  assert.match(r, /JSON/, 'lint 配置 is a JSON file');
  assert.match(r, /没写[^|]*默认/, 'lint 配置 not written: the defaults');
  assert.match(r, /seo-writing[^|]*改稿循环/, 'the writing loop reads them');
});

test('seo-md.md: the 每节读的人 table has a 配图 row: the keys, the 内容路径 rule, and who reads them', () => {
  const r = row('配图');
  assert.ok(r, 'no 配图 row');
  for (const key of ['图片目录', '生图工具', '封面字段', 'OG 字段', 'DESIGN.md 路径', 'OG 版式目录']) assert.ok(r.includes(key), `${key} is in the 配图 row`);
  assert.match(r, /先相对项目目录找，没有再相对代码仓库根找/, 'DESIGN.md and the layout directory are looked for in two places');
  assert.match(r, /内容路径以内/);
  assert.match(r, /`dyna seo scope --image-dir`/);
  assert.match(r, /封面[^|]*`cover`/);
  assert.match(r, /分享卡[^|]*`og`/);
  assert.match(r, /没有这一节[^|]*无[^|]*空/, 'a missing section, a missing key and 无 all read as empty');
});

test('seo-md.md: each new key is written once in the template, so none repeats an existing key name', () => {
  for (const key of ['lint 配置', '补充 lint', '第二评委', '图片目录', '生图工具', '封面字段', 'OG 字段', 'DESIGN.md 路径', 'OG 版式目录']) {
    assert.equal(TEMPLATE.split(`\n- ${key}：`).length - 1, 1, key);
  }
});

test('setup\'s SEO module: the writing-check keys and 配图 are inferred, asked and checked through writing-images.md', () => {
  assert.ok(SETUP.includes('(writing-images.md)'), 'steps.md points at the reference');
  assert.ok(existsSync(path('skills', 'engineering', 'setup', 'references', 'seo', 'writing-images.md')), 'the reference exists');
  assert.match(section(SETUP, '2\\. 读现状，备推荐值'), /写作的检查键、配图[^\n]*writing-images\.md/);
  assert.match(section(SETUP, '3\\. 逐节问人'), /写作的检查键、配图[^\n]*图片目录检查/);
  assert.match(section(SETUP, '4\\. 写 SEO.md'), /九节都在/);
});

test('writing-images.md: a recommendation and a question per key, and the image-directory check before it is written', () => {
  const ref = read('skills', 'engineering', 'setup', 'references', 'seo', 'writing-images.md');
  for (const key of ['lint 配置', '补充 lint', '第二评委', '图片目录', '生图工具', '封面字段', 'OG 字段', 'DESIGN.md 路径', 'OG 版式目录']) {
    assert.ok(ref.includes(key), `${key} is covered`);
  }
  const check = section(ref, '图片目录写入前的检查');
  assert.match(check, /dyna seo scope <项目目录>\/SEO\.md --image-dir=/);
  assert.match(check, /inScope/);
  assert.match(check, /不在[^\n]*不写[^\n]*告诉人/, 'outside the scope: not written, the human is told');
  assert.match(ref, /一次最多三个问题/);
});

test('seo-md.md: blog-cover is written in sets by the project\'s own type value (a template or a generated image each, one default set), and the OG layout directory has a format', () => {
  const s = section(FORMAT, '封面按类型分套，和 OG 版式目录');
  assert.ok(s, 'a section for the two');
  assert.match(s, /`blog-cover` 组件写在项目 `DESIGN\.md` 的 Components 章（不写进 `SEO\.md`）/);
  assert.match(s, /项目自己的值，不是通用类型/);
  assert.match(s, /出图方式（`模板` 带模板文件路径，或 `生图` 带提示词骨架）、底色、主体风格/);
  assert.match(s, /^- 默认：出图方式/m);
  assert.match(s, /^- 类型 `<类型值甲>`：出图方式 `模板`/m);
  assert.match(s, /挑不到用默认套/);
  assert.match(s, /\*\*OG 版式目录\*\*[^\n]*`_shared\.css`、`_shared\.js`/);
  const ref = read('skills', 'engineering', 'setup', 'references', 'seo', 'writing-images.md');
  assert.match(ref, /\| OG 版式目录 \|/);
  assert.match(ref, /封面按类型分套写在 `DESIGN\.md` 的 `blog-cover` 里，不在这里问/);
});

test('setup\'s SEO module: what moved out of the steps file is reachable by a pointer', () => {
  assert.ok(SETUP.includes('(pick-project.md)'));
  assert.ok(existsSync(path('skills', 'engineering', 'setup', 'references', 'seo', 'pick-project.md')));
});

test('README: the SEO module row lists the writing-check keys and the 配图 section', () => {
  const line = README.split('\n').find((l) => l.startsWith('| `/idea-loop:setup` (SEO module)')) ?? '';
  assert.match(line, /ten sections/);
  assert.match(line, /补充 lint/);
  assert.match(line, /配图/);
  assert.match(line, /image directory/);
});

/** The body of a `## ` heading up to the next `## ` heading that is not inside a code fence (an example may itself contain `## `). */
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
const WRITING_NOTES = sectionOutsideFences(FORMAT, '写作：lint 配置示例，和文风文件里的范文');

test('seo-md.md: the lint 配置 example is accepted by the real lint, and says how the three newer rules are configured and switched off', () => {
  assert.ok(WRITING_NOTES, 'the section exists');
  const json = (WRITING_NOTES.match(/```json\n([\s\S]*?)```/) ?? [])[1] ?? '';
  const config = JSON.parse(json);
  assert.deepEqual(Object.keys(config.thresholds), ['maxSentencesPerParagraphByType']);
  assert.equal(config.fields.cta, 'cta.buttonHref');
  for (const rule of ['zh-corner-quote', 'cta-link', 'correction-phrasing']) assert.ok(WRITING_NOTES.includes(`\`${rule}\``), `${rule} is explained`);
  assert.match(WRITING_NOTES, /`fields\.cta` 写了 CTA 链接的 frontmatter 字段名[^\n]*没写不跑/);
  assert.match(WRITING_NOTES, /把规则名列进 `disableRules`/);
  assert.match(WRITING_NOTES, /`wordlists\.correctionPhrases`/);
  assert.match(WRITING_NOTES, /`--seo-md`/);
  assert.match(WRITING_NOTES, /第二评委命令\*\*的参数：改稿循环依次传稿件文件路径、评分表路径、目标词、文章模式、语言、类型/);
  // the example is a config the command accepts (an unknown key or rule name is exit 2), and so is the full switch-off
  const dir = mkdtempSync(join(tmpdir(), 'seo-md-lint-config-'));
  writeFileSync(join(dir, 'a.en.md'), '---\ntitle: T\n---\n\nHello.\n');
  const cfgPath = join(dir, 'lint.json');
  for (const cfg of [config, { disableRules: ['zh-corner-quote', 'cta-link', 'correction-phrasing'] }]) {
    writeFileSync(cfgPath, JSON.stringify(cfg));
    const r = runDyna(['seo', 'writing', 'lint', `--config=${cfgPath}`, join(dir, 'a.en.md')]);
    assert.notEqual(r.status, 2, `lint accepts ${JSON.stringify(cfg)}: ${r.stderr}`);
  }
});

test('seo-md.md: the exemplar section of the voice file is written per general type, each exemplar with what to learn and a link', () => {
  const block = (WRITING_NOTES.match(/```markdown\n([\s\S]*?)```/) ?? [])[1] ?? '';
  assert.match(block, /^## 范文$/m);
  const types = [...block.matchAll(/^### (.+)$/gm)].map((m) => m[1]);
  assert.ok(types.length >= 2, 'more than one type is shown');
  for (const t of types) assert.ok(['对比与研究', '数据研究', '故事', '教程'].includes(t), `${t} is a general type`);
  for (const line of block.split('\n').filter((l) => l.startsWith('- '))) assert.match(line, /^- \[[^\]]+\]\(https?:\/\/[^)]+\)：学/, line);
  assert.match(WRITING_NOTES, /写作评委打这个类型的 `hook`、`thesis`、`voice_register`、`human_warmth` 时对照它/);
  assert.match(WRITING_NOTES, /某个类型没列，写作评委按评分表的线打/);
});
