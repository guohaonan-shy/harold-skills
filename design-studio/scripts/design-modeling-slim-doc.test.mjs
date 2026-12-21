import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { runDyna } from './dyna-test-bin.mjs';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skillDir = join(pluginRoot, 'skills', 'design-modeling');
const skill = readFileSync(join(skillDir, 'SKILL.md'), 'utf8');
const refPath = (name) => join(skillDir, 'references', name);
const readRef = (name) => readFileSync(refPath(name), 'utf8');

/** What AGENTS.md's measure counts: everything after the closing `---` line of the frontmatter. */
function body(doc) {
  const lines = doc.split('\n');
  let seen = 0;
  const rest = [];
  for (const line of lines) {
    if (seen >= 2) rest.push(line);
    if (line === '---') seen++;
  }
  return rest.join('\n');
}

function section(doc, title) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

const SIX_REFS = ['sections.md', 'write.md', 'new.md', 'feedback.md', 'migrate.md', 'reconcile.md'];
const REMOVED_REFS = ['chapters.md', 'distill.md', 'candidate.md'];

test('SKILL.md stays well under 4500 chars and opens on 「是什么」', () => {
  const b = body(skill);
  assert.ok([...b].length <= 4500, `SKILL.md body exceeded 4500 chars: ${[...b].length}`);
  const first = b.split('\n').find((l) => l.trim() !== '');
  assert.equal(first, '## 是什么', `the body should open on "## 是什么", it opens on: ${first}`);
});

test('SKILL.md defines the 4 fixed sections and 2000-char limit, with no frontmatter token mirror or design-steward', () => {
  const s = section(skill, '四节结构');
  for (const h of ['## 审美标杆', '## 全局视觉原则', '## Never', '## 代码与资产真值指针']) {
    assert.ok(s.includes(h), `「四节结构」 misses ${h}`);
  }
  assert.match(s, /2000/);
  assert.match(s, /references\/sections\.md/);
  assert.doesNotMatch(skill, /@google\/design\.md/);
  assert.doesNotMatch(skill, /design-steward/);
  assert.doesNotMatch(skill, /凡是影响渲染的属性，必须在 front matter 的 token 里有/);
});

test('SKILL.md keeps cross-skill headings and pointers: 准入分层表, 一次写入怎么走, 新建, 迁移, 对账, 设计法候选的形态', () => {
  const writeSec = section(skill, '一次写入怎么走').trim();
  assert.match(writeSec, /references\/write\.md/);
  assert.match(writeSec, /^真的写 `DESIGN\.md`/);
  assert.ok(!writeSec.includes('\n') && [...writeSec].length <= 160);

  assert.match(section(skill, '新建'), /references\/new\.md/);
  assert.match(section(skill, '迁移'), /references\/migrate\.md/);
  assert.match(section(skill, '对账'), /references\/reconcile\.md/);

  const candSec = section(skill, '设计法候选的形态');
  assert.match(candSec, /references\/feedback\.md/);
  assert.doesNotMatch(candSec, /references\/candidate\.md/);

  const layerSec = section(skill, '准入分层表');
  const rows = layerSec.split('\n').filter((l) => /^\| /.test(l) && !l.startsWith('| 层 ') && !l.startsWith('|---'));
  const layers = rows.map((l) => l.split('|')[1].trim());
  assert.ok(layers.indexOf('个人品味') >= 0 && layers.indexOf('通用设计原则') >= 0);
  assert.ok(layers.indexOf('个人品味') < layers.indexOf('通用设计原则'));
  assert.match(layerSec, /换一个产品、换一个人都成立/);
  assert.match(layerSec, /出图配方/);
  assert.doesNotMatch(skill, /冷读评委|封面配方|OG 配方|分享卡配方/);
});

test('SKILL.md 「规则回流与视觉审批」 states triggers, 1-3 limit, edit-before-append, and the 3 visual approval elements', () => {
  const fb = section(skill, '规则回流与视觉审批');
  assert.match(fb, /关键反馈/);
  assert.match(fb, /落地复盘/);
  assert.match(fb, /1–3|1-3/);
  assert.match(fb, /整改.*优先/);
  assert.match(fb, /并排渲染/);
  assert.match(fb, /Why|为什么/);
  assert.match(fb, /只这一页/);
  assert.match(fb, /全站/);
  assert.match(fb, /references\/feedback\.md/);
});

test('all 6 references exist, SKILL.md links have no broken refs, and old 3 references are removed', () => {
  for (const f of SIX_REFS) {
    assert.ok(existsSync(refPath(f)), `missing reference: references/${f}`);
  }
  for (const f of REMOVED_REFS) {
    assert.equal(existsSync(refPath(f)), false, `old reference should be deleted: references/${f}`);
  }
  const localRefs = [...skill.matchAll(/\]\((references\/[\w.-]+\.md)\)/g)].map((m) => m[1]);
  assert.ok(localRefs.length >= 6, `expected SKILL.md to point at all 6 references, got: ${localRefs.join(', ')}`);
  const allLinks = [...skill.matchAll(/\]\(([^)#]+\.md)\)/g)].map((m) => m[1]);
  for (const rel of allLinks) {
    assert.ok(existsSync(join(skillDir, rel)), `broken reference link in SKILL.md: ${rel}`);
  }
  assert.ok(!allLinks.includes('../design-overall/references/reference-lookup.md'), 'SKILL.md must not directly read another skill\'s private references/reference-lookup.md');
  assert.match(skill, /调 `design-studio:design-overall`（看「找参考」）/);
});

test('feedback.md covers 1-3 limit, edit-before-append, visual approval 3 elements, and candidate format', () => {
  const fb = readRef('feedback.md');
  assert.match(fb, /关键反馈/);
  assert.match(fb, /落地复盘/);
  assert.match(fb, /1–3|1-3/);
  assert.match(fb, /整改.*优先/);
  assert.match(fb, /并排渲染|改前.*改后|正例.*反例/);
  assert.match(fb, /Why|为什么/);
  assert.match(fb, /只这一页/);
  assert.match(fb, /全站/);
  assert.match(fb, /驳回/);
  for (const k of ['并进：', '为什么：', '证据：']) {
    assert.ok(fb.includes(k), `feedback.md lost candidate field ${k}`);
  }
  assert.doesNotMatch(fb, /@google\/design\.md|design-steward/);
});

test('migrate.md covers backup, stripping token mirror, compressing to 4 sections <=2000, stray-rule triage, and dyna design md lint', () => {
  const mig = readRef('migrate.md');
  assert.match(mig, /\/tmp\/design-md\/before\.md/);
  assert.match(mig, /剥离|移除/);
  assert.match(mig, /frontmatter|front matter/i);
  assert.match(mig, /2000/);
  assert.match(mig, /游离规则/);
  assert.match(mig, /并排/);
  assert.match(mig, /dyna design md lint/);
  assert.doesNotMatch(mig, /@google\/design\.md|design-steward/);
});

test('write.md, new.md, reconcile.md, sections.md have no @google/design.md, no frontmatter token requirement, and no design-steward', () => {
  for (const f of ['write.md', 'new.md', 'reconcile.md', 'sections.md']) {
    const text = readRef(f);
    assert.doesNotMatch(text, /@google\/design\.md/, `${f} still mentions @google/design.md`);
    assert.doesNotMatch(text, /design-steward/, `${f} still mentions design-steward`);
    assert.doesNotMatch(text, /front matter.*token|写入 front matter/i, `${f} still requires frontmatter tokens`);
  }
  const write = readRef('write.md');
  assert.match(write, /<项目目录>\/DESIGN\.md/);
  assert.match(write, /\/tmp\/design-md\/before\.md/);
  assert.match(write, /停下等人确认/);
  assert.match(write, /dyna design md lint/);
  assert.match(write, /dyna design md diff/);
  assert.doesNotMatch(write, /除外|例外|不等人确认/);
});

test('a compliant 4-section DESIGN.md passes dyna design md lint (0 errors) and diff (no regression)', () => {
  const beforeMd = `## 审美标杆

- Minimal workspace：克制灰阶界面与单一主强调色，只取克制层级。
- Editorial tool：清晰排版节奏与高信噪比留白，不抄营销页装饰。

## 全局视觉原则

- 主端视口：桌面 1440。
- 单屏只保留一个视觉焦点，次级操作降噪，因为多焦点会稀释主任务路径。
- 界面与对外出图配方保持同一克制气质，正文对比度不低于 4.5:1。

## Never

- 不在同一标题内混用两种对比强烈的展示字体，因为会破坏整体一致性。
- 不给次级卡片叠加装饰性大投影，因为层次靠底色与边界区分。

## 代码与资产真值指针

- 样式 token：\`@src/styles/tokens.css\`
- 平面资产版式与色板：\`@assets/brand/\`
`;

  const afterMd = `${beforeMd}- 整页加载失败视图 → \`@src/components/FailureView.tsx\`
  - 用在：任何一页的数据整页加载失败
  - 可变：插图、标题与说明文案
  - 不许自画：版式、按钮样式、重试动作
  - 检查：\`failure-view-source.test.ts\`
`;

  const dir = mkdtempSync(join(tmpdir(), 'design-md-minimal-'));
  try {
    const beforePath = join(dir, 'before.md');
    const afterPath = join(dir, 'DESIGN.md');
    writeFileSync(beforePath, beforeMd, 'utf8');
    writeFileSync(afterPath, afterMd, 'utf8');

    const lint = runDyna(['design', 'md', 'lint', afterPath]);
    assert.equal(lint.status, 0, `lint failed (${lint.status}): ${lint.stdout}\n${lint.stderr}`);
    const lintReport = JSON.parse(lint.stdout);
    assert.equal(lintReport.summary.errors, 0, `expected 0 lint errors, got: ${lint.stdout}`);

    const diff = runDyna(['design', 'md', 'diff', beforePath, afterPath]);
    assert.equal(diff.status, 0, `diff failed (${diff.status}): ${diff.stdout}\n${diff.stderr}`);
    const diffReport = JSON.parse(diff.stdout);
    assert.equal(diffReport.regression, false, `expected no regression, got: ${diff.stdout}`);
    assert.equal(diffReport.findings.added.length, 0);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('taste skill and taste-file.md drop retired DESIGN.md token and ## Taste references', () => {
  const tasteSkill = readFileSync(join(pluginRoot, 'skills', 'taste', 'SKILL.md'), 'utf8');
  const tasteFile = readFileSync(join(pluginRoot, 'skills', 'taste', 'references', 'taste-file.md'), 'utf8');

  for (const [name, doc] of [['taste/SKILL.md', tasteSkill], ['taste/references/taste-file.md', tasteFile]]) {
    assert.doesNotMatch(doc, /## Taste/, `${name} still references retired ## Taste section`);
    assert.doesNotMatch(doc, /DESIGN\.md`?\s*品味节/, `${name} still references retired DESIGN.md 品味节`);
    assert.doesNotMatch(doc, /DESIGN\.md`?\s*token/i, `${name} still assigns values to DESIGN.md token`);
    for (const heading of ['## 审美标杆', '## 全局视觉原则', '## Never']) {
      assert.ok(doc.includes(heading), `${name} must reference minimal DESIGN.md section ${heading}`);
    }
  }
  assert.match(tasteFile, /真实代码与资产/, 'taste-file.md must assign concrete values to 真实代码与资产');
});
