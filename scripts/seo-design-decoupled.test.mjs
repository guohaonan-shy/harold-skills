/**
 * Guard — seo-expert and design-studio stay strictly decoupled in both directions.
 *
 * The rules are in seo-design-decoupled.mjs. This test lives at the repository root because it has to
 * spell the forbidden names of both plugins.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  designToSeoCoupledLines,
  foreignHyphenatedNames,
  foreignShortNames,
  seoToDesignCoupledLines,
  show,
} from './seo-design-decoupled.mjs';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

const DESIGN_NAMES = [
  'check-acceptance',
  'design-archive',
  'design-modeling',
  'design-overall',
  'graphic-assets',
  'polish-details',
  'sweep',
  'taste',
  'design-steward',
  'ui-master',
  'ui-reviewer',
  'uiux-imaginer',
];
const SEO_NAMES = [
  'competitor-analysis',
  'keyword-clustering',
  'keyword-research',
  'seo-audit',
  'seo-coach',
  'seo-geo',
  'seo-outreach',
  'seo-publish',
  'seo-scan',
  'seo-setup',
  'seo-writing',
  'backlink-analyst',
  'geo-analyst',
  'keyword-miner',
  'page-optimizer',
  'results-analyst',
  'technical-auditor',
];
const MODULES = ['design', 'ui', 'seo', 'writer', 'test', 'version'];

const seoRulesOf = (file, text, designNames = DESIGN_NAMES) =>
  seoToDesignCoupledLines({ file, text, designNames, modules: MODULES }).map((v) => v.rule);
const designRulesOf = (file, text, seoNames = SEO_NAMES) =>
  designToSeoCoupledLines({ file, text, seoNames, modules: MODULES }).map((v) => v.rule);

test('rule 1: design-studio plugin name and DESIGN_STUDIO_* env vars are red in seo-expert; generic DESIGN.md is allowed', () => {
  assert.deepEqual(
    seoToDesignCoupledLines({ file: 'a.md', text: 'x\n调 Design-Studio 出图\n', designNames: [], modules: [] }),
    [{ file: 'a.md', line: 2, rule: 1, text: '调 Design-Studio 出图' }],
  );
  for (const text of [
    '安装 design-studio 插件',
    'DESIGN_STUDIO_PLUGIN_ROOT=/tmp/ds',
    'DESIGN_STUDIO_DYNA_BIN=./dyna',
    'design_studio_assets',
  ]) {
    assert.deepEqual(seoRulesOf('seo-expert/a.md', text), [1], text);
  }
  for (const text of [
    '- DESIGN.md 路径：`apps/site/DESIGN.md`',
    '先查项目目录 `<项目目录>/DESIGN.md`',
    'good visual design in a studio setting',
  ]) {
    assert.deepEqual(seoRulesOf('seo-expert/a.md', text), [], text);
  }
});

test('rule 2: design-studio skill/agent names are red in seo-expert (short names only in explicit invocation context)', () => {
  for (const text of [
    '调 `graphic-assets` 出封面',
    '交给 design-modeling 处理',
    '由 ui-reviewer 验收',
    '派 design-steward 对账',
    '调用 taste 技能',
    '调用 taste 记录偏好',
    '调 sweep 清扫设计库',
    '跑 sweep 清扫',
    '交给 taste 处理',
    '用 `taste` 记录偏好',
    '跑 `sweep` skill',
    '走 /taste 提炼',
    '调 :sweep 清扫',
    'invoke taste to record preferences',
    'run sweep to clean the design library',
    'call sweep to clean up',
    'use `taste` to record preferences',
  ]) {
    assert.deepEqual(seoRulesOf('seo-expert/a.md', text), [2], text);
  }
  for (const text of [
    'my-graphic-assets',
    'good taste in writing',
    'clean sweep',
    'use taste wisely',
    'run a sweep across pages',
    'sweep across the whole site',
    'a broad sweep of keywords',
    '微调 taste 语气',
    'https://example.com/taste',
  ]) {
    assert.deepEqual(seoRulesOf('seo-expert/a.md', text), [], text);
  }
  assert.deepEqual(foreignHyphenatedNames(['graphic-assets', 'taste', 'sweep'], []), ['graphic-assets']);
  assert.deepEqual(foreignShortNames(['graphic-assets', 'taste', 'sweep'], []), ['taste', 'sweep']);
});

test('rule 3: dyna design and dyna ui commands are red in seo-expert markdown, .json, and scripts', () => {
  for (const text of [
    '`dyna design og render params.json out.png`',
    '`dyna design og sheet out.png a=1.png`',
    '```\ndyna design og layouts\n```',
    '`dyna ui measure a b`',
    '`dyna seo parse SEO.md && dyna design og md5 out.png`',
  ]) {
    assert.deepEqual(seoRulesOf('seo-expert/a.md', text), [3], text);
  }
  for (const text of [
    '`dyna seo parse SEO.md`',
    '`dyna seo scope --image-dir public/images`',
    '`dyna writer check post.md`',
    '散文里提到 dyna design 不算代码块',
  ]) {
    assert.deepEqual(seoRulesOf('seo-expert/a.md', text), [], text);
  }
  assert.deepEqual(
    seoRulesOf('seo-expert/hooks/hooks.json', '"command": "\\"${CLAUDE_PLUGIN_ROOT}/libexec/dyna\\" design og layouts"'),
    [3],
  );
  assert.deepEqual(
    seoRulesOf('seo-expert/hooks/hooks.json', '"command": "\\"${CLAUDE_PLUGIN_ROOT}/libexec/dyna\\" seo check --hook"'),
    [],
  );
  for (const text of [
    "runDyna(['design', 'og', 'layouts'])",
    "spawnSync(bin, ['ui', 'measure'])",
    "execSync('dyna design og md5 a.png')",
  ]) {
    assert.deepEqual(seoRulesOf('seo-expert/scripts/a.mjs', text), [3], text);
  }
  assert.deepEqual(seoRulesOf('seo-expert/libexec/dyna', '"$bin" design og layouts'), [3]);
  assert.deepEqual(seoRulesOf('seo-expert/scripts/a.mjs', "runDyna(['seo', 'parse'])"), []);
});

test('rule 4: seo-expert plugin name and SEO_EXPERT_* env vars are red in design-studio', () => {
  assert.deepEqual(
    designToSeoCoupledLines({ file: 'a.md', text: 'x\n装了 SEO-Expert 后\n', seoNames: [], modules: [] }),
    [{ file: 'a.md', line: 2, rule: 4, text: '装了 SEO-Expert 后' }],
  );
  for (const text of [
    '来自 seo-expert 插件',
    'SEO_EXPERT_PLUGIN_ROOT=/tmp/seo',
    'SEO_EXPERT_DYNA_BIN=./dyna',
    'seo_expert_config',
  ]) {
    assert.deepEqual(designRulesOf('design-studio/a.md', text), [4], text);
  }
  assert.deepEqual(designRulesOf('design-studio/a.md', 'an expert on search traffic'), []);
});

test('rule 5: SEO.md reference is red in design-studio; ordinary markdown filenames are not', () => {
  for (const text of [
    '读取 `<项目目录>/SEO.md` 的配图节',
    '没有 `SEO.md` 时退回默认',
    'parse seo.md for images',
  ]) {
    assert.deepEqual(designRulesOf('design-studio/a.md', text), [5], text);
  }
  for (const text of [
    '读取 `DESIGN.md` 与 `TASTE.md`',
    'NOTSEO.md',
    'SEO.md-backup',
  ]) {
    assert.deepEqual(designRulesOf('design-studio/a.md', text), [], text);
  }
});

test('rule 6: seo-expert skill/agent names are red in design-studio (including short names in explicit invocation context)', () => {
  for (const text of [
    '由 `seo-writing` 调用',
    '先跑 seo-setup 配置',
    '交给 seo-publish 校验',
    '派 technical-auditor 审计',
    '由 results-analyst 汇总',
  ]) {
    assert.deepEqual(designRulesOf('design-studio/a.md', text), [6], text);
  }
  for (const text of ['调用 og 技能', '调用 og 生成分享卡', '调 cover 出封面', 'invoke og to render card']) {
    assert.deepEqual(designRulesOf('design-studio/a.md', text, ['og', 'cover']), [6], text);
  }
  assert.deepEqual(designRulesOf('design-studio/a.md', 'my-seo-writing'), []);
  for (const text of ['cover image and og card', 'use cover wisely', '用 cover 图']) {
    assert.deepEqual(designRulesOf('design-studio/a.md', text, ['og', 'cover']), [], text);
  }
});

test('rule 7: dyna seo and dyna writer commands are red in design-studio markdown, .json, and scripts', () => {
  for (const text of [
    '`dyna seo workspace show`',
    '`dyna seo parse SEO.md`',
    '```\ndyna seo og render params.json out.png\n```',
    '`dyna writer check draft.md`',
  ]) {
    assert.ok(designRulesOf('design-studio/a.md', text).includes(7), text);
  }
  for (const text of [
    '`dyna design og layouts`',
    '`dyna design og render params.json out.png`',
    '`dyna design og sheet out.png a=1.png`',
    '`dyna design og md5 out.png`',
    '`dyna ui measure a b`',
    '散文里说 dyna seo 不算代码块',
  ]) {
    assert.deepEqual(designRulesOf('design-studio/a.md', text), [], text);
  }
  assert.deepEqual(
    designRulesOf('design-studio/hooks/hooks.json', '"command": "\\"${CLAUDE_PLUGIN_ROOT}/libexec/dyna\\" seo check"'),
    [7],
  );
  for (const text of [
    "runDyna(['seo', 'og', 'layouts'])",
    "spawnSync(bin, ['writer', 'lint'])",
    "execSync('dyna seo parse a.md')",
  ]) {
    assert.deepEqual(designRulesOf('design-studio/scripts/a.mjs', text), [7], text);
  }
  assert.deepEqual(designRulesOf('design-studio/libexec/dyna', '"$bin" seo og render'), [7]);
  assert.deepEqual(designRulesOf('design-studio/scripts/a.mjs', "runDyna(['design', 'og', 'layouts'])"), []);
});

test('pre-migration coupling snippets trigger red in both directions', () => {
  const coupledSeoWriting = '循环结束后，调 `design-studio:graphic-assets` 出图并跑 `dyna design og md5 out.png`。';
  assert.deepEqual(seoRulesOf('seo-expert/skills/seo-writing/SKILL.md', coupledSeoWriting), [1, 2, 3]);

  const legacyOg = [
    '项目目录经 `dyna seo workspace show` 取得。',
    '读取 `SEO.md`「配图」节并运行 `dyna seo og layouts`。',
  ].join('\n');
  assert.deepEqual(designRulesOf('design-studio/skills/graphic-assets/SKILL.md', legacyOg), [7, 5, 7]);

  const legacyCover = [
    '调用方给（`seo-writing` 第 5 步在改稿循环之后调它）。',
    '`dyna seo parse <项目目录>/SEO.md`，取输出 `images`。',
  ].join('\n');
  assert.deepEqual(designRulesOf('design-studio/skills/graphic-assets/SKILL.md', legacyCover), [6, 5, 7]);
});

const git = (...args) => execFileSync('git', args, { cwd: repoRoot, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
const PRE_MIGRATION = '364df49f1398ef919180e555d8cbba226f7af706';

test('pre-migration git baseline fails both directions of the guard', (t) => {
  try {
    git('rev-parse', '--verify', '--quiet', `${PRE_MIGRATION}^{commit}`);
  } catch {
    t.skip(`pre-migration commit ${PRE_MIGRATION.slice(0, 8)} not available (shallow clone)`);
    return;
  }

  const oldSeoWriting = git('show', `${PRE_MIGRATION}:seo-expert/skills/seo-writing/SKILL.md`);
  const oldSeoViolations = seoToDesignCoupledLines({
    file: 'seo-expert/skills/seo-writing/SKILL.md',
    text: oldSeoWriting,
    designNames: [...DESIGN_NAMES, 'cover', 'og'],
    modules: MODULES,
  });
  assert.ok(oldSeoViolations.some((v) => v.rule === 2), 'pre-migration seo-writing must trigger rule 2 on cover/og invocation');

  const oldOg = git('show', `${PRE_MIGRATION}:seo-expert/skills/og/SKILL.md`);
  const oldOgViolations = designToSeoCoupledLines({
    file: 'design-studio/skills/graphic-assets/SKILL.md',
    text: oldOg,
    seoNames: SEO_NAMES,
    modules: MODULES,
  });
  assert.ok(oldOgViolations.some((v) => v.rule === 5), 'pre-migration og must trigger rule 5 (SEO.md)');
  assert.ok(oldOgViolations.some((v) => v.rule === 7), 'pre-migration og must trigger rule 7 (dyna seo)');

  const oldCover = git('show', `${PRE_MIGRATION}:seo-expert/skills/cover/SKILL.md`);
  const oldCoverViolations = designToSeoCoupledLines({
    file: 'design-studio/skills/graphic-assets/SKILL.md',
    text: oldCover,
    seoNames: SEO_NAMES,
    modules: MODULES,
  });
  assert.ok(oldCoverViolations.some((v) => v.rule === 5), 'pre-migration cover must trigger rule 5 (SEO.md)');
  assert.ok(oldCoverViolations.some((v) => v.rule === 6), 'pre-migration cover must trigger rule 6 (seo-writing)');
  assert.ok(oldCoverViolations.some((v) => v.rule === 7), 'pre-migration cover must trigger rule 7 (dyna seo)');
});

const walk = (dir) => readdirSync(dir).flatMap((n) => {
  const p = join(dir, n);
  return statSync(p).isDirectory() ? walk(p) : [p];
});
const isText = (file) => !readFileSync(file).includes(0);
const read = (file) => readFileSync(join(repoRoot, file), 'utf8');
const filesOf = (path) => {
  const full = join(repoRoot, path);
  if (!existsSync(full)) return [];
  return (statSync(full).isDirectory() ? walk(full) : [full]).filter(isText).map((f) => relative(repoRoot, f));
};

const namesOf = (plugin) => [
  ...filesOf(join(plugin, 'skills')).filter((f) => f.endsWith('/SKILL.md')).map((f) => f.split('/').at(-2)),
  ...(existsSync(join(repoRoot, plugin, 'agents')) ? readdirSync(join(repoRoot, plugin, 'agents')).map((n) => n.replace(/\.md$/, '')) : []),
];

const realDesignNames = namesOf('design-studio');
const realSeoNames = namesOf('seo-expert');
const realModules = [...new Set([...JSON.parse(read('dyna/registry/current.json')).commands.map((c) => c.command.split(' ')[0]), 'writer'])];

test('real seo-expert has 0 coupling violations toward design-studio (rules 1 to 3)', () => {
  assert.equal(realDesignNames.length, 12, `expected 8 skills + 4 agents in design-studio, got ${realDesignNames.length}`);
  const violations = filesOf('seo-expert').flatMap((file) =>
    seoToDesignCoupledLines({ file, text: read(file), designNames: realDesignNames, ownNames: realSeoNames, modules: realModules }),
  );
  assert.deepEqual(violations.map(show), [], `\n${violations.map(show).join('\n')}`);
});

test('real design-studio has 0 coupling violations toward seo-expert (rules 4 to 7)', () => {
  assert.equal(realSeoNames.length, 17, `expected 11 skills + 6 agents in seo-expert, got ${realSeoNames.length}`);
  const violations = filesOf('design-studio').flatMap((file) =>
    designToSeoCoupledLines({ file, text: read(file), seoNames: realSeoNames, ownNames: realDesignNames, modules: realModules }),
  );
  assert.deepEqual(violations.map(show), [], `\n${violations.map(show).join('\n')}`);
});
