/**
 * Tripwire — DESIGN.md's 「代码与资产真值指针」 holds 「共用实现」 entries (with the 5 fields),
 * `sections.md` defines the 4 minimal sections, `reconcile.md` checks dead pointers / missing checks /
 * exemption counts without `@google/design.md` or `design-steward`, `new.md` does not register shared
 * implementations up front, and `feedback.md` writes shared-implementation candidates in the entry shape.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const modelingDir = ['skills', 'design-modeling'];
const skill = read(...modelingDir, 'SKILL.md');
const sections = read(...modelingDir, 'references', 'sections.md');
const reconcile = read(...modelingDir, 'references', 'reconcile.md');
const newRef = read(...modelingDir, 'references', 'new.md');
const feedback = read(...modelingDir, 'references', 'feedback.md');

/** Text of a `## <title>` (or `### `) section, up to the next heading of the same or higher level. */
function section(doc, title, level = 2) {
  const mark = '#'.repeat(level);
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`${mark} ${title}`));
  assert.ok(start >= 0, `no "${mark} ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => /^#{1,6} /.test(l) && l.match(/^#+/)[0].length <= level);
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

const FOUR_SECTIONS = ['审美标杆', '全局视觉原则', 'Never', '代码与资产真值指针'];

// --- sections.md: 4 fixed sections & 共用实现 entry ---------------------------------------------------------------

test('sections.md headings match the 4 minimal sections in order', () => {
  const heads = sections.split('\n').filter((l) => l.startsWith('## ')).map((l) => l.slice(3).trim());
  assert.deepEqual(heads, FOUR_SECTIONS, 'sections.md heading order');
});

test('sections.md 代码与资产真值指针: has a 共用实现 entry with the @ pointer and the four other fields', () => {
  const c = section(sections, '代码与资产真值指针');
  assert.match(c, /共用实现/, '代码与资产真值指针 has no 共用实现 entry');
  assert.match(c, /`@<路径>`|`@[^`\s]+`/, 'no @ pointer');
  for (const field of ['用在', '可变', '不许自画', '检查']) {
    assert.match(c, new RegExp(field), `entry field missing: ${field}`);
  }
});

test('sections.md 代码与资产真值指针: whole-page shared views enter as this entry; does not recopy looks; excludes 首页 hero', () => {
  const c = section(sections, '代码与资产真值指针');
  assert.match(c, /整页[^。\n]*(失败|404|空状态)/, 'whole-page shared views (失败 / 404 / 空状态) are not named');
  assert.match(c, /不重抄外观/, 'missing: the entry does not recopy the look recipe');
  assert.match(c, /首页 hero/, 'ordinary page-level structure (首页 hero) must still be excluded');
});

test('sections.md 代码与资产真值指针: pointer resolution rules and project-owned check', () => {
  const c = section(sections, '代码与资产真值指针');
  assert.match(c, /从代码仓库根目录解析/, 'missing: the path resolves from the code repository root');
  assert.match(c, /不以 `\/` 开头/, 'missing: no leading slash');
  assert.match(c, /不出代码仓库/, 'missing: does not leave the code repository');
  assert.match(c, /名单外自己画就红/, 'missing: the check goes red when drawn outside the list');
  assert.match(c, /违规还在的提交上[^。\n]*红/, 'missing: see it red on a commit where the violation is still present');
  assert.match(c, /豁免清单[^。\n]*只减不增/, 'missing: the exemption list only shrinks');
  assert.match(c, /不提供扫描脚本/, 'missing: the plugin ships no scan script');
});

test('sections.md 代码与资产真值指针: who registers — human judges must-unify; fresh DESIGN.md does not register; missing check uses 待补 + issue', () => {
  const c = section(sections, '代码与资产真值指针');
  const who = c.split('\n').find((l) => l.includes('谁来登记'));
  assert.ok(who, 'no 谁来登记 line');
  assert.match(who, /必须统一/);
  assert.match(who, /不主动登记/);
  assert.match(who, /待补/);
  assert.match(who, /共用实现缺检查/);
  assert.doesNotMatch(who, /已有项目测试/);
});

test('sections.md: the example entry uses generic names', () => {
  const c = section(sections, '代码与资产真值指针');
  assert.match(c, /整页加载失败视图/);
});

// --- Reconcile: shared-implementation checks + minimal lint -------------------------------------------------------

test('reconcile.md: checks 共用实现 dead pointer, missing check, exemption count vs baseline commit, and dyna design md lint', () => {
  assert.match(reconcile, /共用实现/);
  assert.match(reconcile, /`@`[^。\n]*(不在|失效)|(不在|失效)[^。\n]*`@`/);
  assert.match(reconcile, /共用实现缺检查/);
  assert.match(reconcile, /豁免清单/);
  assert.match(reconcile, /人给了基准提交/);
  assert.match(reconcile, /只报当前条数/);
  assert.match(reconcile, /变多/);
  assert.match(reconcile, /变少或持平只报不提|持平[^。\n]*只报不提/);
  assert.match(reconcile, /dyna design md lint/);
  assert.doesNotMatch(reconcile, /@google\/design\.md/);
  assert.doesNotMatch(reconcile, /design-steward/);
});

// --- new.md & feedback.md & SKILL.md ------------------------------------------------------------------------------

test('new.md writes the 4 sections without frontmatter tokens and does not register shared implementations up front', () => {
  assert.match(newRef, /sections\.md/);
  assert.match(newRef, /不主动登记共用实现/);
  assert.doesNotMatch(newRef, /@google\/design\.md|chapters\.md|front matter/i);
});

test('feedback.md writes a 共用实现 item in the entry shape and drafts 「共用实现缺检查」 when no check exists', () => {
  assert.match(feedback, /共用实现/);
  assert.match(feedback, /sections\.md/);
  assert.match(feedback, /共用实现缺检查/);
  assert.match(feedback, /名单外自己画就红/);
});

test('SKILL.md 「四节结构」 lists the 4 sections in order', () => {
  const s = section(skill, '四节结构');
  let at = -1;
  for (const name of FOUR_SECTIONS) {
    const i = s.indexOf(`## ${name}`, at + 1);
    assert.ok(i > at, `SKILL.md 「四节结构」 misses or misorders "## ${name}"`);
    at = i;
  }
});
