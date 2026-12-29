/**
 * Tripwire — the `graphic-assets` skill in design-studio keeps a thin trunk with branch references,
 * follows the minimal 4-section DESIGN.md model, uses the `dyna design og` contract, and ships
 * built-in OG templates with no hardcoded color literals.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skillDir = join(pluginRoot, 'skills', 'graphic-assets');
const read = (...p) => readFileSync(join(skillDir, ...p), 'utf8');

const SKILL = read('SKILL.md');
const FRONT = SKILL.match(/^---\n([\s\S]*?)\n---\n/)[1];
const BODY = SKILL.replace(/^---\n[\s\S]*?\n---\n/, '');
const DESCRIPTION = FRONT.match(/^description: (.*)$/m)[1];

const OG = read('references', 'og.md');
const LAYOUTS = read('references', 'layouts.md');
const TEMPLATES = read('references', 'templates.md');
const COVER = read('references', 'cover.md');
const MOTION_HERO = read('references', 'motion-hero.md');
const DEFAULT_RECIPE = read('references', 'default-recipe.md');
const RENDER = read('references', 'render.md');
const HEADLINE = read('references', 'headline.md');
const ASSETS = join(skillDir, 'assets');

const onDiskLayouts = () =>
  readdirSync(ASSETS)
    .filter((f) => f.endsWith('.html') && !f.startsWith('_'))
    .map((f) => f.slice(0, -5))
    .sort();

test('SKILL.md is model-invocable, routes OG, cover/hero and motion-hero triggers only, and stays under 4500 chars', () => {
  assert.match(FRONT, /^name: graphic-assets$/m);
  assert.doesNotMatch(FRONT, /disable-model-invocation/);
  for (const trigger of ['做 OG', '分享卡', '重做 OG', '做封面', '重出封面', '出头图', '顶部大图', '动态 Hero', '动态循环视频', '营销页背景视频']) {
    assert.ok(DESCRIPTION.includes(trigger), `description lacks 「${trigger}」: ${DESCRIPTION}`);
  }
  assert.match(DESCRIPTION, /时用/);
  assert.ok(!/\d+\s*[×x]\s*\d+/.test(DESCRIPTION), `description names dimensions: ${DESCRIPTION}`);
  for (const forbidden of ['PNG', 'HTML', 'DESIGN.md', 'brief', '默认出图配方']) {
    assert.ok(!DESCRIPTION.includes(forbidden), `description mentions 「${forbidden}」`);
  }
  assert.ok([...BODY].length <= 4500, `SKILL.md body exceeded 4500 chars: ${[...BODY].length}`);
});

test('SKILL.md points at all branch references, invokes design-overall for reference lookup, and every linked reference exists', () => {
  for (const rel of ['references/og.md', 'references/cover.md', 'references/motion-hero.md']) {
    assert.ok(BODY.includes(rel), `SKILL.md missing pointer ${rel}`);
    assert.ok(existsSync(join(skillDir, rel)), `missing ${rel}`);
  }
  assert.doesNotMatch(BODY, /\.\.\/design-overall\/references\/reference-lookup\.md/);
  assert.match(BODY, /调 `design-studio:design-overall`（看「找参考」）/);
  assert.match(BODY, /graphic_asset/);
  for (const [docName, text, baseDir] of [
    ['SKILL.md', BODY, skillDir],
    ['references/og.md', OG, join(skillDir, 'references')],
    ['references/cover.md', COVER, join(skillDir, 'references')],
    ['references/motion-hero.md', MOTION_HERO, join(skillDir, 'references')],
    ['references/render.md', RENDER, join(skillDir, 'references')],
    ['references/headline.md', HEADLINE, join(skillDir, 'references')],
  ]) {
    for (const m of text.matchAll(/\]\(([^)]+\.(?:md|html))\)/g)) {
      const target = join(baseDir, m[1]);
      assert.ok(existsSync(target), `broken link in ${docName}: ${m[1]}`);
    }
  }
});

test('SKILL.md follows the minimal 4-section DESIGN.md model, keeps legacy fallback and visual approval pointer, and declares default fallback', () => {
  assert.match(BODY, /## 全局视觉原则/);
  assert.match(BODY, /## Never/);
  assert.match(BODY, /## 代码与资产真值指针/);
  assert.match(BODY, /先相对项目目录找，没有再相对代码仓库根找/);
  assert.match(BODY, /design-studio:design-modeling` 的「迁移」/);
  assert.match(BODY, /design-studio:design-modeling` 的「规则回流与视觉审批」/);
  assert.match(BODY, /并排渲染图/);
  assert.match(BODY, /项目没配出图配方，用的默认/);
  assert.doesNotMatch(BODY, /Components 章的 `og-card`/);
  assert.doesNotMatch(BODY, /Components 章的 `blog-cover`/);
  assert.doesNotMatch(BODY, /front matter 的色板和字体 token/);
});

test('graphic-assets only invokes dyna design og commands across all skill and reference docs', () => {
  const allDocs = [
    ['SKILL.md', SKILL],
    ['references/og.md', OG],
    ['references/layouts.md', LAYOUTS],
    ['references/templates.md', TEMPLATES],
    ['references/cover.md', COVER],
    ['references/motion-hero.md', MOTION_HERO],
    ['references/default-recipe.md', DEFAULT_RECIPE],
    ['references/render.md', RENDER],
    ['references/headline.md', HEADLINE],
  ];
  for (const [name, text] of allDocs) {
    for (const m of text.matchAll(/\bdyna\s+([a-z][a-z0-9-]*)(?:\s+([a-z][a-z0-9-]*))?/g)) {
      assert.equal(m[1], 'design', `${name} invokes non-design dyna module: ${m[0]}`);
      assert.equal(m[2], 'og', `${name} invokes non-og dyna design subcommand: ${m[0]}`);
    }
  }
});

test('OG branch uses dyna design og commands, separates human-present free exploration + sheet picking from unattended recommendation, and handles overflow/no-browser fallbacks', () => {
  for (const cmd of ['dyna design og layouts', 'dyna design og render', 'dyna design og sheet', 'dyna design og md5']) {
    assert.ok(OG.includes(cmd), `references/og.md lacks ${cmd}`);
  }
  assert.match(OG, /自由探索优先/);
  assert.match(OG, /2–3 个非模板自由版式/);
  assert.match(OG, /临时候选只留临时目录，不进仓库/);
  assert.match(OG, /design-studio:taste` 的「记」/);
  assert.match(OG, /现有模板兜底/);
  assert.match(OG, /AI 照推荐定：<风格与理由>/);
  assert.match(OG, /无头浏览器打开该 HTML/);
  assert.match(OG, /项目没配出图配方，用的默认/);
  assert.ok(OG.includes('`分享卡出图配方 | 默认出图配方 | 项目没配出图配方，用的默认`'));
  assert.match(OG, /\/tmp\/og\//);
});

test('built-in OG layouts match references/layouts.md, carry no hardcoded color literals, and reference dyna design og without repo source paths', () => {
  const layouts = onDiskLayouts();
  assert.deepEqual(layouts, ['block', 'poster', 'split']);
  const named = [...LAYOUTS.matchAll(/^\| `(\w+)` \|/gm)].map((m) => m[1]).sort();
  assert.deepEqual(named, layouts);
  assert.match(OG, /默认 `poster`/);

  const assetFiles = readdirSync(ASSETS).filter((f) => /\.(html|css|js)$/.test(f));
  const colorHits = [];
  for (const f of assetFiles) {
    readFileSync(join(ASSETS, f), 'utf8')
      .split('\n')
      .forEach((line, i) => {
        if (/#[0-9a-f]{3,8}\b|rgba?\(|hsla?\(/i.test(line)) {
          colorHits.push(`${f}:${i + 1}  ${line.trim().slice(0, 80)}`);
        }
      });
  }
  assert.deepEqual(colorHits, [], `hardcoded colors found:\n${colorHits.join('\n')}`);

  for (const [label, text] of [
    ['layouts.md', LAYOUTS],
    ['templates.md', TEMPLATES],
  ]) {
    assert.match(text, /`dyna design og`/, `${label} should reference dyna design og`);
    assert.doesNotMatch(text, /`dyna\/[\w./-]+\.go`/, `${label} must not hardcode repo Go source path`);
    assert.doesNotMatch(text, /\.\.\/scripts\//, `${label} must not escape plugin root`);
  }
});

test('cover branch preserves 1600x900 safe frame, candidate picking, three-tier rendering, crop check, md5 verification and fallback paths', () => {
  assert.match(COVER, /1600×900/);
  assert.match(COVER, /离四边至少 12%/);
  assert.match(COVER, /离顶 12%–67%/);
  assert.match(COVER, /中暗色调/);
  assert.match(COVER, /2–3 个候选主体/);
  assert.match(COVER, /项目模板/);
  assert.match(COVER, /外部生图工具/);
  assert.match(COVER, /内置 HTML 渲染/);
  assert.match(COVER, /crop-check\.html/);
  assert.match(COVER, /dyna design og md5/);
  assert.match(COVER, /\/tmp\/cover\//);
  assert.match(COVER, /顶部大图/);
  assert.match(COVER, /AI 照推荐定：<风格与理由>/);
  assert.ok(COVER.includes('`封面出图配方 | 默认出图配方 | 项目没配出图配方，用的默认`'));

  const coverTemplate = read('references', 'cover-template.html');
  for (const piece of ['id="motif"', 'id="grain"', 'canvas', 'color-mix', "get('logo')", "get('bg')", "get('headline')"]) {
    assert.ok(coverTemplate.includes(piece), `cover-template.html lacks ${piece}`);
  }
  assert.ok(existsSync(join(skillDir, 'references', 'crop-check.html')));
  assert.match(RENDER, /无头浏览器/);
});

test('motion-hero branch stays decoupled, checks credits, guards against near-static loops, and specifies delivery and reduced-motion fallbacks', () => {
  assert.match(MOTION_HERO, /TasteLabs 仅为可选外部参考源/);
  assert.match(MOTION_HERO, /higgsfield auth token/);
  assert.match(MOTION_HERO, /higgsfield generate cost/);
  assert.match(MOTION_HERO, /seedance_2_6_flash/);
  assert.match(MOTION_HERO, /veo3_1_lite/);
  assert.match(MOTION_HERO, /kling2_6/);
  assert.match(MOTION_HERO, /--start-image/);
  assert.match(MOTION_HERO, /--end-image/);
  assert.match(MOTION_HERO, /ffmpeg/);
  assert.match(MOTION_HERO, /0\.6–0\.8s/);
  assert.match(MOTION_HERO, /crossfade/);
  assert.match(MOTION_HERO, /1080p/);
  assert.match(MOTION_HERO, /720p/);
  assert.match(MOTION_HERO, /<video autoplay muted loop playsinline poster="\.\.\.">/);
  assert.match(MOTION_HERO, /prefers-reduced-motion/);
  assert.match(MOTION_HERO, /WebP/);
  assert.match(MOTION_HERO, /cover\.md/);
  assert.match(MOTION_HERO, /\/tmp\/motion-hero\//);
  assert.match(MOTION_HERO, /dyna design og md5/);
  assert.match(MOTION_HERO, /AI 照推荐定：<风格与理由>/);
});

test('plugin README lists graphic-assets and every numbered step in SKILL.md, og.md, cover.md and motion-hero.md has a completion condition', () => {
  const readme = readFileSync(join(pluginRoot, 'README.md'), 'utf8');
  assert.match(readme, /\| `graphic-assets` \|/);

  for (const [label, doc] of [
    ['SKILL.md', BODY],
    ['references/og.md', OG],
    ['references/cover.md', COVER],
    ['references/motion-hero.md', MOTION_HERO],
  ]) {
    const steps = doc.split(/^## /m).filter((s) => /^\d\. /.test(s));
    assert.ok(steps.length >= 4, `${label} expected numbered steps, got ${steps.length}`);
    for (const s of steps) {
      assert.match(s, /完成条件：/, `${label} step 「${s.split('\n')[0]}」 lacks completion condition`);
    }
  }
});
