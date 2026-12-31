import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const refineDir = join(pluginRoot, 'skills', 'design-overall');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const ref = (name) => read('skills', 'design-overall', 'references', name);
const frontOf = (text) => text.split(/^---$/m)[1];
const bodyOf = (text) => text.split(/^---$/m).slice(2).join('---');
const sectionOf = (text, title) => {
  const at = text.indexOf(`\n## ${title}`);
  assert.ok(at >= 0, `no "## ${title}" section`);
  const rest = text.slice(at + 1);
  const next = rest.indexOf('\n## ', 3);
  return next < 0 ? rest : rest.slice(0, next);
};

const skill = read('skills', 'design-overall', 'SKILL.md');
const body = bodyOf(skill);
const drawing = ref('drawing.md');
const sync = ref('design-change.md');

function markdownUnder(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name);
    return statSync(p).isDirectory() ? markdownUnder(p) : name.endsWith('.md') ? [p] : [];
  });
}
const refineFiles = markdownUnder(refineDir);

test('design-overall can be called by the model, and its description only routes', () => {
  const front = frontOf(skill);
  assert.doesNotMatch(front, /disable-model-invocation/);
  const description = front.match(/^description: (.*)$/m)[1];
  assert.match(description, /设计一块界面/);
  assert.match(description, /Prototype|参考板/);
  assert.ok(description.length < 60, `the description is a routing line, not a flow: ${description}`);
});

test('the body has the Design Harness sections and no retired phase-two/phase-three/freeze sections', () => {
  const titles = [...body.matchAll(/^## (.*)$/gm)].map((m) => m[1]);
  for (const needed of ['判档与分路', '开工前', '起步', '给人看', '重档：探索与参考板组装', '交接与收尾', '实现后下限检查', '找参考']) {
    assert.ok(titles.includes(needed), `missing section ${needed}; got: ${titles.join(' / ')}`);
  }
  assert.match(sectionOf(body, '找参考'), /references\/reference-lookup\.md/);
  for (const retired of ['阶段二：自动打磨', '阶段三：多端适配', '签字', '冻结之后']) {
    assert.ok(!titles.includes(retired), `retired section ${retired} is back`);
  }
});

test('retired phase-two, phase-three, freeze, and after-freeze references are deleted; live references exist', () => {
  for (const gone of ['phase-two.md', 'phase-three.md', 'freeze.md', 'after-freeze.md']) {
    assert.ok(!existsSync(join(refineDir, 'references', gone)), `retired references/${gone} still exists`);
  }
  for (const kept of ['canvas.md', 'intent-file.md', 'drawing.md', 'light-track.md', 'floor-check.md', 'design-change.md', 'phase-one.md', 'resume.md', 'handoff.md', 'reference-lookup.md', 'asset-stage.md']) {
    assert.ok(existsSync(join(refineDir, 'references', kept)), `missing references/${kept}`);
  }
});

test('heavy track explores via inline Prototypes and assembles lightweight Figma reference board; light/dark rule lives in intent-file.md only', () => {
  const text = sectionOf(body, '重档：探索与参考板组装');
  assert.match(text, /phase-one\.md/);
  assert.match(text, /design-studio:taste/);
  assert.match(text, /不替人拍板/);
  const one = ref('phase-one.md');
  assert.match(one, /人在场，每轮等人/);
  assert.match(one, /调 `design-studio:taste`/);
  assert.match(one, /对话内嵌 Prototype 挑方向/);
  assert.match(one, /2–3 个拉开差距的可交互 HTML Prototype 变种/);
  assert.match(one, /组装轻量 Figma 参考板/);
  assert.match(one, /明暗默认锁站点那一档/);
  assert.match(one, /intent-file\.md[^\n]*「明暗和整体色调」/);
  assert.doesNotMatch(one, /默认跟站点现有一档/);
  assert.doesNotMatch(one, /自动打磨|评委打分|阶段二|uiux-imaginer/);
  assert.match(one, /调 `design-studio:design-modeling`（看「新建」）/);
});

test('post-implementation floor check uses designer-master for 1–2 rounds with Follows / Fixes / Doubt routing and no scores', () => {
  const sec = sectionOf(body, '实现后下限检查');
  assert.match(sec, /design-studio:designer-master/);
  assert.match(sec, /1–2 轮/);
  assert.match(sec, /Follows/);
  assert.match(sec, /Fixes/);
  assert.match(sec, /Doubt/);
  const light = ref('light-track.md');
  assert.match(light, /## 二、实现后下限检查/);
  assert.match(light, /design-studio:designer-master/);
  assert.match(light, /不打 1–10 分/);
  assert.match(light, /`Follows`/);
  assert.match(light, /`Fixes`/);
  assert.match(light, /`Doubt`/);
  assert.match(light, /2–3 个对话内嵌可交互 Prototype 变种/);
  assert.doesNotMatch(light, /ui-master|dyna design critic|scores\.json|shotAnchor|第 4 轮评完/);
});

test('the human is shown inline Prototypes and the single formal reference board tab via file://; no server', () => {
  const show = sectionOf(body, '给人看');
  assert.match(show, /对话里说，不发页面、不起服务器/);
  assert.match(show, /可交互 Prototype 嵌进对话/);
  assert.match(show, /DESIGN\.md[^\n]*已有组件/);
  assert.match(show, /灰色箭头[^\n]*data-flow-to/);
  assert.match(show, /只保留这一个正式参考板标签页/);
  assert.match(show, /`file:\/\/` 打开最新一版参考板/);
  assert.match(sectionOf(body, '起步'), /dyna design canvas init/);
  for (const file of refineFiles) {
    const text = readFileSync(file, 'utf8');
    const where = relative(pluginRoot, file);
    assert.doesNotMatch(text, /127\.0\.0\.1|localhost|静态服务器|预览服务器|预览地址/, `${where}: opened from file://, no server`);
  }
});

test('no retired 8-round scoring, critic CLI, freeze.json, freeze record, or old agent references remain anywhere in design-overall', () => {
  for (const file of refineFiles) {
    const text = readFileSync(file, 'utf8');
    const where = relative(pluginRoot, file);
    assert.doesNotMatch(text, /ui-master|ui-reviewer|design-steward|uiux-imaginer|dyna design critic|dyna ui measure|freeze\.json|freeze record|adapt-scores\.json|scores\.json|第 8 轮/, `${where}: retired harness machinery is back`);
  }
});

test('the intent file reference example passes `dyna design intent check` and keeps light/dark rule in one place', () => {
  const text = ref('intent-file.md');
  const example = text.match(/```markdown\n([\s\S]*?)```/)[1];
  const dir = mkdtempSync(join(tmpdir(), 'intent-doc-'));
  try {
    const file = join(dir, 'intent.md');
    writeFileSync(file, example);
    const r = runDyna(['design', 'intent', 'check', file]);
    assert.equal(r.status, 0, `${r.stdout}${r.stderr}`);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
  const copies = [...markdownUnder(join(pluginRoot, 'agents')), ...markdownUnder(join(pluginRoot, 'skills'))]
    .filter((f) => !f.endsWith('intent-file.md') && /默认跟站点现有一档/.test(readFileSync(f, 'utf8')))
    .map((f) => relative(pluginRoot, f));
  assert.deepEqual(copies, [], 'the light/dark rule is copied somewhere other than intent-file.md');
});

test('reference-lookup puts peers before Mobbin, uses Mobbin tool short names, and is run by the design session', () => {
  const text = ref('reference-lookup.md');
  assert.match(text, /设计会话按需找参考/);
  assert.match(text, /友商/);
  assert.match(text, /没看到：<哪家、卡在哪>/);
  assert.match(text, /taste\//);
  assert.match(text, /\*\*来源如实\*\*/);
  assert.match(text, /## 库：Mobbin/);
  for (const tool of ['search_screens', 'search_flows', 'search_sections']) assert.ok(text.includes(tool), tool);
  assert.match(text, /Mobbin 没连上/);
  assert.match(text, /## 接新库/);
});

test('reference-lookup includes TasteLabs shelves, short tool names, cost boundaries, local download, and fallback', () => {
  const text = ref('reference-lookup.md');
  assert.match(text, /Mobbin \+ TasteLabs/);
  assert.match(text, /## 库：TasteLabs/);
  const sec = sectionOf(text, '库：TasteLabs');
  for (const shelf of ['website', 'webapp_flow', 'slides', 'graphic_asset']) {
    assert.ok(sec.includes(`\`${shelf}\``), `missing shelf ${shelf}`);
  }
  for (const tool of ['search', 'get_search_result', 'get_webapp_flow_steps', 'get_deck_slides']) {
    assert.ok(sec.includes(`\`${tool}\``), `missing tool ${tool}`);
  }
  assert.match(sec, /extract_website/);
  assert.match(sec, /verify_brand_adherence/);
  assert.match(sec, /taste-director|brand-adherence/);
  assert.match(sec, /session_id/);
  assert.match(sec, /filters\.layout/);
  assert.match(sec, /跨货架/);
  assert.match(sec, /canvas\/assets\/refs\//);
  assert.match(sec, /没有 TasteLabs 参考图：TasteLabs 没连上/);
  assert.doesNotMatch(text, /mcp__plugin_|插件自带/);
});

test('canvas reference defines lightweight Figma reference board and keeps 旧画布 at the end', () => {
  const canvas = ref('canvas.md');
  assert.match(canvas, /轻量 Figma 参考板/);
  for (const attr of ['data-name', 'data-page', 'data-device', 'data-state', 'data-w', 'data-desc', 'data-flow-to']) {
    assert.ok(canvas.includes(attr), attr);
  }
  assert.match(canvas, /`\?solo=<块 id>`/);
  assert.match(canvas, /dyna design canvas init/);
  const titles = [...canvas.matchAll(/^## (.*)$/gm)].map((m) => m[1]);
  assert.equal(titles.at(-1), '旧画布', `the old canvas is the last section: ${titles.join(' / ')}`);
});

test('drawing reference keeps intent-as-truth, self-check, and Prototype + reference board flow', () => {
  assert.match(drawing, /意图文件是唯一真值/);
  assert.match(drawing, /照意图文字画，不照参考图画/);
  assert.match(drawing, /## 交付前自检/);
  assert.match(drawing, /哪里可以没有/);
  assert.match(drawing, /AI tells/);
  assert.match(drawing, /对话内嵌可交互 Prototype[^\n]*DESIGN\.md[^\n]*已有组件/);
  assert.match(drawing, /data-flow-to/);
});

test('drawing reference uses block-level canvas read/write for iteration and requires canvas inspect before handover', () => {
  const assemble = sectionOf(drawing, '出原型与组装参考板');
  assert.match(assemble, /dyna design canvas list/);
  assert.match(assemble, /dyna design canvas read/);
  assert.match(assemble, /dyna design canvas write --out v<N\+1>\.html/);
  const selfCheck = sectionOf(drawing, '交付前自检');
  assert.match(selfCheck, /dyna design canvas inspect/);
  assert.match(selfCheck, /错误级诊断清零/);
});

test('canvas reference points to list/read/write/inspect under 版本 without repeating help flag tables', () => {
  const versions = sectionOf(ref('canvas.md'), '版本');
  assert.match(versions, /dyna design canvas list/);
  for (const name of ['read', 'write', 'inspect']) {
    assert.ok(versions.includes(name), `版本 section missing ${name}`);
  }
  assert.doesNotMatch(versions, /--with-head|--no-lint|--append|--delete|--width|--height/);
});

test('design-change defaults to direct code edit + decision record and updates reference board only when needed', () => {
  assert.match(sync, /直接按人的原话改代码/);
  assert.match(sync, /仅在需要保持重档轻量 Figma 参考板同步时/);
  assert.doesNotMatch(sync, /ui-master|critic\.json|评委分|freeze\.json/);
});

test('motion blocks still expose Shadow DOM seek handle and taste.setup', () => {
  const motion = ref('design/motion.md');
  assert.match(motion, /shadowRoot\.getAnimations\(\)/);
  assert.match(motion, /taste\.setup/);
  assert.match(motion, /static versions carry no autoplaying script/);
});
