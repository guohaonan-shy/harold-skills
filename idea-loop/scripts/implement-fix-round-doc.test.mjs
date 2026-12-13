/**
 * Tripwire — implement 修复轮按错因分流：重派一律新起执行方，只有核对 `landed` 时的机械收尾退回才续聊原执行方。
 *
 * 续聊会把上一轮的错误假设和沉没成本带进修复轮。这些检查钉住说这件事的句子：stop-and-resume.md 的「重派」
 * 默认新起、带上半成品分支和决定 / 退回摘要，不再「先叫回原执行方 / 叫不回就新起」；pending 不记 agent id；
 * SKILL.md 与 landing-branches.md 把「机械收尾 / ff 不了 → 发后续消息退回」和「逻辑 / 存量补修 → 新起」分开写；
 * 执行方的「接着做」以新起接手半成品分支为主路径，机械退回只补机械项；README 同步。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const ref = (name) => read('skills', 'engineering', 'implement', 'references', name);

const implement = read('skills', 'engineering', 'implement', 'SKILL.md');
const stopResume = ref('stop-and-resume.md');
const landing = ref('landing-branches.md');
const stopDefer = ref('stop-and-defer.md');
const readme = read('README.md');

/** The text under a `## ` heading up to the next `## ` heading. */
function section(doc, title, label) {
  const lines = doc.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `${label} 缺「## ${title}」`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

/** From a bold marker to the next bold paragraph marker at line start (or the end). */
function paragraph(doc, marker, label) {
  const start = doc.indexOf(marker);
  assert.ok(start >= 0, `${label} 缺「${marker}」`);
  const rest = doc.slice(start + marker.length);
  const end = rest.search(/\n\*\*[^*\n]+\*\*/);
  return marker + (end < 0 ? rest : rest.slice(0, end));
}

test('「重派」默认新起执行方，带上半成品分支和决定 / 退回摘要', () => {
  const redo = paragraph(stopResume, '**重派**', 'stop-and-resume.md');
  assert.match(redo, /一律[^。\n]*新起/, '「重派」要写明一律新起执行方');
  assert.match(redo, /半成品分支/, '新起时要带上半成品分支');
  assert.match(redo, /摘要/, '新起时要带上人的决定或上一轮失败 / 退回的摘要');
  assert.match(redo, /集成分支[^。\n]*最新提交/, '起点取集成分支最新提交');
  assert.match(redo, /已落地|已经落地/, '已落地工单的返工也照旧新起');
});

test('不再「先叫回原执行方 / 叫不回就新起」，pending 不记 agent id', () => {
  for (const [doc, label] of [[stopResume, 'stop-and-resume.md'], [implement, 'implement/SKILL.md'], [stopDefer, 'stop-and-defer.md']]) {
    assert.doesNotMatch(doc, /叫回|叫不回/, `${label} 还有「叫回 / 叫不回」原执行方的说法`);
  }
  assert.doesNotMatch(stopResume, /agent id/, 'stop-and-resume.md 还靠 agent id 找回原执行方');
  const pending = implement.split('\n').find((l) => l.startsWith('- **等决定**'));
  assert.ok(pending, '账本缺「等决定」那一条');
  assert.doesNotMatch(pending, /agent id/, '「等决定」不再记原执行方的 agent id');
  assert.match(pending, /worktree 和分支/, '「等决定」仍记半成品的 worktree 和分支');
  assert.doesNotMatch(section(implement, '卡住一张，别的接着做', 'implement/SKILL.md'), /agent id/, '「卡住一张」不再把 agent id 记进 pending');
});

test('SKILL.md 的「核对与落地」把机械收尾 / ff 退回续聊和逻辑 / 存量补修新起分开写', () => {
  const check = section(implement, '核对与落地', 'implement/SKILL.md');
  const mech = check.split('\n').find((l) => /机械收尾/.test(l) && /给子代理发后续消息/.test(l));
  assert.ok(mech, '缺「机械收尾 → 给子代理发后续消息退回原执行方」那一句');
  for (const item of ['漏勾', 'commit 数', 'Ticket:', '证据目录', 'skill-edit', 'ff 不了']) {
    assert.ok(mech.includes(item), `机械收尾那一句缺「${item}」`);
  }
  assert.match(mech, /第二次还不过按 `failed`/, '机械退回第二次还不过按 failed');
  const logic = check.split('\n').find((l) => /存量/.test(l) && /by_existing_practice/.test(l) && /新起/.test(l));
  assert.ok(logic, '缺「逻辑 / 存量补修 → 照重派新起」那一句');
  assert.doesNotMatch(logic, /给子代理发后续消息/, '逻辑 / 存量补修那一句不续聊');
});

test('landing-branches.md：ff 不了续聊原执行方，by_existing_practice 缺实例与存量本次修新起', () => {
  const ff = section(landing, 'ff 不了', 'landing-branches.md');
  assert.match(ff, /给子代理发后续消息/, 'ff 不了要写明按后续消息退回原执行方');
  const practice = section(landing, '交回的 `by_existing_practice`', 'landing-branches.md');
  assert.match(practice, /新起/, 'by_existing_practice 缺实例要新起执行方');
  assert.doesNotMatch(practice, /退回执行方|发后续消息/, 'by_existing_practice 缺实例不再退回原执行方');
  const legacy = section(landing, '不影响本次改动的存量问题', 'landing-branches.md');
  assert.match(legacy, /新起/, '判成本次修的存量要新起执行方修');
  assert.doesNotMatch(legacy, /退回同一个执行方/, '存量补修不再退回同一个执行方');
});

test('执行方的「接着做」：新起接手半成品分支是主路径，机械退回不重对齐起点、合入最新提交、补齐机械项', () => {
  const again = section(stopDefer, '接着做', 'stop-and-defer.md');
  const half = again.split('\n').find((l) => l.includes('半成品分支') && l.includes('git merge --squash'));
  assert.ok(half, '「接着做」缺新起接手半成品分支那条');
  assert.match(half, /新起/, '半成品分支那条要写明你是新起的');
  assert.match(half, /先对齐起点/, '新起接手半成品要先对齐起点');
  const mech = again.split('\n').find((l) => l.includes('后续消息'));
  assert.ok(mech, '「接着做」缺被发后续消息退回那条');
  assert.match(mech, /机械/, '被发后续消息退回只在机械收尾时发生');
  assert.match(mech, /不用再对齐起点/, '机械退回不重对齐起点');
  assert.match(mech, /集成分支的最新提交合进来/, '机械退回先合入集成分支最新提交');
});

test('README 的 implement 行写的是默认新起、机械退回才续聊', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:implement`'));
  assert.ok(row, 'README 缺 implement 那一行');
  assert.doesNotMatch(row, /calls that same implementer back|records each stopped ticket's implementer agent id/, 'README 还写着叫回原 implementer / pending 记 agent id');
  assert.match(row, /mechanical/i, 'README 要说只有机械收尾退回才续聊');
  assert.match(row, /fresh/i, 'README 要说重派默认新起');
});
