/**
 * Tripwire — the `og` skill (OG share cards) in seo-expert says what the code and the project's files actually provide.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseSeoMd } from './dyna-seo-parse.mjs';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const read = (...p) => readFileSync(path(...p), 'utf8');

const SKILL = read('skills', 'og', 'SKILL.md');
const LAYOUTS = read('skills', 'og', 'references', 'layouts.md');
const TEMPLATES = read('skills', 'og', 'references', 'templates.md');
const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..', '..');
const ASSETS = path('skills', 'og', 'assets');
const onDisk = () => readdirSync(ASSETS).filter((f) => f.endsWith('.html') && !f.startsWith('_')).map((f) => f.slice(0, -5)).sort();

test('description routes only: a trigger for each branch, no flow or artifact', () => {
  const d = SKILL.match(/^description: (.*)$/m)[1];
  for (const trigger of ['做 OG', '分享卡', '重做 OG']) assert.ok(d.includes(trigger), `description lacks 「${trigger}」: ${d}`);
  assert.match(d, /时用/);
  assert.ok(!/\d+\s*[×x]\s*\d+/.test(d), `description states the output size, which is an artifact format: ${d}`);
  for (const w of ['人在场时', '发现清单', '草稿箱', '表单', '报告', 'PNG', 'HTML', 'DESIGN.md']) assert.ok(!d.includes(w), `description mentions 「${w}」`);
  assert.ok(!/^disable-model-invocation:/m.test(SKILL), 'the model has to be able to call it: seo-writing does');
  assert.match(SKILL, /^name: og$/m);
});

test('the SEO.md keys it reads are keys the parser returns, and the skill uses their names', () => {
  const parsed = parseSeoMd('## 配图\n- 图片目录：`a/`\n- OG 字段：`ogImage`\n- DESIGN.md 路径：`DESIGN.md`\n- OG 版式目录：`design/og`\n');
  for (const k of ['dir', 'ogField', 'designMd', 'ogAssets']) {
    assert.ok(k in parsed.images, `dyna seo parse has no images.${k}`);
    assert.ok(SKILL.includes(k), `SKILL.md does not name images.${k}`);
  }
});

test('DESIGN.md is looked for in the project directory first and then at the code repository root; both present → the project directory\'s, said in the handback', () => {
  const step1 = SKILL.split('## 2.')[0];
  const line = step1.split('\n').find((l) => /^- 找 DESIGN\.md/.test(l));
  assert.ok(line, 'a 找 DESIGN.md line in step 1');
  assert.match(line, /先相对项目目录找，没有再相对代码仓库根找/);
  assert.match(line, /两边都有，用项目目录那份，交回写一句/);
  assert.match(line, /`images\.designMd` 指定的路径，没指定就是 `DESIGN\.md`/);
  assert.match(SKILL.split('## 6.')[1] ?? '', /DESIGN\.md 两处都有时用了哪份/);
});

test('the project\'s OG layout directory (images.ogAssets) is found the same two ways and passed as --assets to layouts and render; without it the plugin\'s own layouts are used', () => {
  const step1 = SKILL.split('## 2.')[0];
  const line = step1.split('\n').find((l) => /^- 版式目录/.test(l));
  assert.ok(line, 'a 版式目录 line in step 1');
  assert.match(line, /`images\.ogAssets`/);
  assert.match(line, /先相对项目目录、再相对代码仓库根找/);
  assert.match(line, /第 3、4 步都带 `--assets <这个目录>`/);
  assert.match(line, /没值[^\n]*插件自带的版式，不带 `--assets`/);
  assert.match(SKILL.split('## 3.')[1].split('## 4.')[0], /dyna seo og layouts` 列出版式（有项目的版式目录就带 `--assets <目录>`）/);
  assert.match(SKILL.split('## 4.')[1].split('## 5.')[0], /dyna seo og render <params\.json>[^\n]*\[--assets <版式目录>\]/);
  assert.match(TEMPLATES, /## 项目自己的版式目录/);
});

test('og takes the title from the caller or the article, and the description no longer says a brief asks for images', () => {
  assert.match(SKILL.split('## 2.')[1].split('## 3.')[0], /调用方给的标题/);
  assert.doesNotMatch(SKILL.match(/^description: (.*)$/m)[1], /brief/);
});

test('every command the skill names is a dyna seo command, and the reference files it points at exist', () => {
  for (const command of ['dyna seo workspace show', 'dyna seo parse', 'dyna seo og layouts', 'dyna seo og render', 'dyna seo og md5']) {
    assert.ok(SKILL.includes(command), `SKILL.md does not name ${command}`);
  }
  assert.ok(!/\.mjs\b|`S\//.test(SKILL), 'SKILL.md still names a plugin script');
  for (const ref of ['references/layouts.md', 'references/templates.md']) {
    assert.ok(SKILL.includes(ref), `SKILL.md does not point at ${ref}`);
    assert.ok(existsSync(path('skills', 'og', ref)), `${ref} is missing`);
  }
  assert.match(SKILL, /dyna seo og md5/, 'the cache check is a step');
});

test('the layouts the docs name are the templates on disk (2 to 3), and the default is one of them', () => {
  const layouts = onDisk();
  assert.ok(layouts.length >= 2 && layouts.length <= 3, layouts.join(','));
  const named = [...LAYOUTS.matchAll(/^\| `(\w+)` \|/gm)].map((m) => m[1]).sort();
  assert.deepEqual(named, layouts, 'references/layouts.md table vs assets/*.html');
  const def = SKILL.match(/没指定用 `(\w+)`/);
  assert.ok(def, 'SKILL.md does not name the default layout');
  assert.ok(layouts.includes(def[1]), `default ${def[1]} is not a layout`);
});

test('a project with no OG recipe is told so, and a missing image directory or field is looked up from the other articles of the site, and when it cannot be found the PNG waits in /tmp/og', () => {
  assert.match(SKILL, /项目没配出图配方，用的默认/);
  assert.match(SKILL, /托管时看同站已有文章里图片引用的目录/);
  assert.match(SKILL, /\/tmp\/og\//);
  assert.match(SKILL, /人在场就问/);
});

test('the templates carry no color literals: every color comes in as a token', () => {
  const files = readdirSync(ASSETS).filter((f) => /\.(html|css|js)$/.test(f));
  const hits = [];
  for (const f of files) {
    readFileSync(join(ASSETS, f), 'utf8').split('\n').forEach((line, i) => {
      if (/#[0-9a-f]{3,8}\b|rgba?\(|hsla?\(/i.test(line)) hits.push(`${f}:${i + 1}  ${line.trim().slice(0, 80)}`);
    });
  }
  assert.deepEqual(hits, []);
});

test('the plugin README lists og', () => {
  assert.match(read('README.md'), /\| `og` \|/);
});

test('the layout notes keep no copy of the default title sizes, and point at the command that holds them', () => {
  assert.ok(!/字号（最大/.test(LAYOUTS), 'layouts.md has a title-size column');
  assert.ok(!/\d+\s*→\s*\d+/.test(LAYOUTS), 'layouts.md lists a title-size range');
  assert.match(LAYOUTS, /dyna seo og/);
});

test('the file and variable the docs name for the default title sizes exist in the code as a variable declaration', () => {
  for (const [label, text] of [['layouts.md', LAYOUTS], ['templates.md', TEMPLATES]]) {
    const m = text.match(/`(dyna\/[\w./-]+\.go)` 的变量 `(\w+)`/);
    assert.ok(m, `${label} does not point at a Go file and variable`);
    const [, file, name] = m;
    const code = join(repoRoot, file);
    assert.ok(existsSync(code), `${label} names ${file}, which is not in the repo`);
    assert.match(readFileSync(code, 'utf8'), new RegExp(`^var ${name}\\b`, 'm'), `${label} names the variable ${name}, which ${file} does not declare (\`var ${name}\`)`);
  }
});

test('with no browser available, the skill falls back to the runtime headless browser generically', () => {
  assert.match(SKILL, /无头浏览器打开 HTML/);
});

test('a default recipe is also a verified row the caller writes', () => {
  const tail = SKILL.split('## 6.')[1] ?? '';
  assert.match(tail, /调用方[^\n]*`verified`/);
  assert.ok(tail.includes('`分享卡出图配方 | 默认出图配方 | 项目没配出图配方，用的默认`'), 'the row shape');
});
