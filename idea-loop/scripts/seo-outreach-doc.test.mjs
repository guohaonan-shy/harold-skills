/**
 * Doc test — seo-outreach goes from "drafts only, never calls a mail or form tool" to six branches:
 * put the draft in the human's mailbox (the main file), send, send through a contact form, follow up, directory submission and
 * finding candidate sites (the last five are reference files the main file's routing table points at). Building a draft or filling
 * a form is allowed; sending and submitting wait for the human. The skill's own text names capabilities,
 * never tools (runtime-tripwire guards that); this test pins the rules a reader of the skill must find.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = process.env.OUTREACH_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const SKILL = read('skills', 'seo', 'seo-outreach', 'SKILL.md');
const SCAN = read('skills', 'seo', 'seo-scan', 'SKILL.md');
const ref = (name) => read('skills', 'seo', 'seo-outreach', 'references', name);
const body = (md) => md.split(/^---\s*$/m).slice(2).join('---');
const section = (md, title) => {
  const parts = body(md).split(/^## /m).slice(1);
  const hit = parts.find((s) => s.startsWith(title));
  assert.ok(hit, `no "## ${title}" section`);
  return hit;
};

test('description routes: carries the 发外联邮件 trigger, one line, no steps or file formats', () => {
  const description = SKILL.match(/^description: (.+)$/m)[1];
  assert.match(description, /发外联邮件/);
  assert.ok(description.length < 200, `${description.length} characters`);
  assert.doesNotMatch(description, /docs\/|PR|草稿 id|线程 id|跟进表/);
});

test('the opening says building drafts and filling forms is allowed, and sending and submitting wait for the human', () => {
  const text = body(SKILL);
  assert.match(text, /发出和提交只在人说之后/);
  assert.match(text, /不注册账号、不输入密码/);
  assert.doesNotMatch(text, /任何邮件、表单、私信工具都不调/);
  assert.doesNotMatch(text, /没有任何工具会替你发出/);
  assert.doesNotMatch(text, /邮件需要你自己发/);
});

test('six branches: the mailbox one is a section of the skill, the other five are reference files the routing table points at', () => {
  section(SKILL, '放进草稿箱');
  for (const f of ['prospecting.md', 'send.md', 'send-form.md', 'follow-up.md', 'directory-submission.md']) {
    assert.ok(ref(f).length > 0, f);
    assert.ok(body(SKILL).includes(`references/${f}`), `the routing table points at ${f}`);
  }
});

test('放进草稿箱: finds a mail MCP with draft, send and thread search; pushes the count; falls back to docs/', () => {
  const s = section(SKILL, '放进草稿箱');
  assert.match(s, /『调用 MCP』/);
  assert.match(s, /建草稿[、，]发送[、，]搜索线程/);
  assert.match(s, /N 封外联邮件在草稿箱/);
  assert.match(s, /『推送』/);
  assert.match(s, /没有邮件 MCP[\s\S]*docs\//);
  assert.match(s, /草稿在 <路径>/);
});

test('放进草稿箱: reads each built draft back (by draft id, or by searching recipient and subject when the tool does not know the id), points an inconsistent url to the redirected-links reference, and the done-condition requires the read-back', () => {
  const s = section(SKILL, '放进草稿箱');
  assert.match(s, /读回/);
  assert.match(s, /href/);
  assert.match(s, /草稿 id[^\n]*按 id 读/);
  assert.match(s, /收件人和主题[^\n]*搜/);
  assert.match(s, /不一致[^\n]*references\/redirected-links\.md/);
  assert.match(s, /完成条件：[^\n]*读回过/);
});

test('redirected-links reference: retypes wrapped urls through 人的浏览器, tells the human in the first sentence when it cannot, and the main file keeps only the pointer', () => {
  const s = ref('redirected-links.md');
  assert.match(s, /跳转地址/);
  assert.match(s, /google\.com\/url\?q=/);
  assert.match(s, /『人的浏览器』[\s\S]*重新打入原始网址/);
  assert.match(s, /整页刷新后再读回/);
  assert.match(s, /第一句告诉人/);
  assert.match(s, /推送/);
  assert.match(s, /开头一行/);
  assert.match(s, /完成条件/);
  const main = section(SKILL, '放进草稿箱');
  assert.doesNotMatch(main, /google\.com\/url/);
  assert.doesNotMatch(main, /重新打入原始网址/);
});

test('交付: a link that stayed wrapped is the first thing the human hears', () => {
  const s = section(SKILL, '交付');
  assert.match(s, /第一句先说它/);
});

test('发送: reads the mailbox draft back before sending (searching when the id is unknown) and checks urls, points to the redirected-links reference for the fix, parks unfixable ones as 链接被包成跳转, reads the sent one back, sends by draft id or sends anew and clears the draft', () => {
  const s = ref('send.md');
  assert.match(s, /读回/);
  assert.match(s, /网址/);
  assert.match(s, /收件人和主题[^\n]*搜/);
  assert.match(s, /redirected-links\.md/);
  assert.doesNotMatch(s, /放进草稿箱」第 4 步/);
  assert.match(s, /待发送，原因写「链接被包成跳转」/);
  assert.match(s, /读回已发送那一封/);
  assert.match(s, /按草稿 id 发/);
  assert.match(s, /读回的收件人、主题、正文/);
  assert.match(s, /按主题/);
});

test('发送: after sending anew it deletes the leftover draft by draft id; when the tool cannot, it first checks whether a newer version of the mail MCP can, and step 5 tells the human that finding with the drafts to delete', () => {
  const s = ref('send.md');
  const steps = s.split('\n').filter((l) => /^\s*(- 发出|[1-9]\. )/.test(l));
  const sendOut = steps.find((l) => /- 发出/.test(l));
  assert.ok(sendOut, 'no 发出 bullet');
  assert.match(sendOut, /发完按草稿 id 删掉那封草稿/);
  assert.match(sendOut, /删不掉[^\n]*先查[^\n]*邮件 MCP 的新版[^\n]*能不能删/);
  assert.match(sendOut, /发布说明或源码/);
  assert.match(sendOut, /结论[^\n]*按主题/);
  assert.doesNotMatch(sendOut, /有删草稿的工具就删/);
  assert.doesNotMatch(s, /workspace-mcp|\b\d+\.\d+\.\d+\b/);
  const tell = steps.find((l) => /^5\. /.test(l));
  assert.match(tell, /没删掉的草稿[^\n]*按主题[^\n]*新版[^\n]*结论|没删掉的草稿[^\n]*结论/);
});

test('SKILL.md body stays within the 4500-character line', () => {
  const n = [...body(SKILL).replace(/^\n/, '')].length;
  assert.ok(n <= 4500, `${n} characters`);
});

test('发送: starts only from the human saying 发外联邮件, reads 待发送 rows with a draft id, flips to 已发送 and commits the tracker to home', () => {
  const s = ref('send.md');
  assert.match(s, /发外联邮件/);
  assert.match(s, /待发送/);
  assert.match(s, /草稿 id/);
  assert.match(s, /已发送/);
  assert.match(s, /`commit` 到 home/);
  assert.match(s, /没有邮件 MCP/);
});

test('联系表单: the main file records 联系表单 <网址> as a contact, drafts get 表单怎么填, no mailbox draft for rows without an email, the column takes three values', () => {
  const text = body(SKILL);
  assert.match(section(SKILL, '查联系方式'), /联系表单 <表单网址>/);
  assert.match(section(SKILL, '写草稿'), /表单怎么填/);
  assert.match(section(SKILL, '放进草稿箱'), /联系表单[\s\S]*未找到[\s\S]*不建/);
  assert.match(section(SKILL, '写跟进表'), /联系表单 <网址>/);
  assert.match(text, /发外联邮件[^\n]*send-form\.md|send-form\.md[^\n]*发外联邮件/);
  assert.match(text, /用浏览器填表单/);
  assert.match(ref('send.md'), /send-form\.md/);
  assert.match(ref('follow-up.md'), /联系表单/);
});

test('发送联系表单: fills in 人的浏览器 (basics from directory-submission), asks return email, signature and who clicks, tells the human the message the page shows when it did not go through and leaves the row at 待发送, records 已发送 only on success with the text actually sent', () => {
  const s = ref('send-form.md');
  assert.match(s, /『人的浏览器』/);
  assert.match(s, /directory-submission\.md/);
  assert.match(s, /『向人提问』/);
  assert.match(s, /回信邮箱/);
  assert.match(s, /署名/);
  assert.match(s, /谁点送信/);
  assert.match(s, /表单怎么填/);
  assert.match(s, /页面[^\n]*提示[^\n]*原样告诉人/);
  assert.match(s, /留在待发送/);
  assert.doesNotMatch(s, /反垃圾|纯文字|reCAPTCHA|Turnstile|hCaptcha|被判垃圾/);
  assert.match(s, /成功才/);
  assert.match(s, /已发送/);
  assert.match(s, /实际发出的版本/);
  assert.match(s, /`commit` 到 home/);
  assert.match(s, /没有『人的浏览器』[\s\S]*表单网址[\s\S]*草稿/);
  assert.match(s, /完成条件/);
});

test('发送联系表单: every numbered step ends with its own 完成条件, step 4 writes the status as a fixed value plus a note that says how it was actually sent, step 5 ends with its condition', () => {
  const s = ref('send-form.md');
  const steps = s.split('\n').filter((l) => /^[1-9]\. /.test(l));
  assert.equal(steps.length, 5);
  for (const l of steps) assert.match(l, /完成条件：/, `step without a completion condition: ${l.slice(0, 30)}`);
  assert.match(steps[0], /完成条件：[^\n]*回信邮箱[^\n]*署名[^\n]*谁点送信/);
  assert.match(steps[2], /完成条件：[^\n]*判了发出没有[^\n]*原样告诉人/);
  assert.match(steps[3], /已发送（走联系表单）/);
  assert.doesNotMatch(steps[3], /纯文字/);
  assert.match(steps[3], /实际怎么发出的/);
  assert.match(steps[3], /待发送（<原因>）/);
  assert.match(steps[4], /完成条件：[^\n]*发出的个数[^\n]*没发出的每一行/);
});

test('跟进表状态: the main file lets a value be followed by a parenthesised note', () => {
  assert.match(section(SKILL, '写跟进表'), /取值写在开头[\s\S]*括号[\s\S]*实际怎么发出的[\s\S]*已发送（走联系表单）[\s\S]*待发送（<原因>）/);
  assert.doesNotMatch(section(SKILL, '写跟进表'), /纯文字/);
});

test('跟进: reads threads of 已发送 rows, 已回复 plus a push on a reply, a follow-up draft after 7 days, into the mailbox', () => {
  const s = ref('follow-up.md');
  assert.match(s, /已发送/);
  assert.match(s, /线程/);
  assert.match(s, /已回复/);
  assert.match(s, /『推送』/);
  assert.match(s, /7 天/);
  assert.match(s, /追发/);
  assert.match(s, /草稿箱/);
  assert.match(s, /没有邮件 MCP/);
});

test('跟进: step 1 takes every 已发送 row (contact form and directory rows included); rows without a 线程 id are searched by the 站点 domain from the day before 更新于, an auto-receipt is not a reply, nothing found means no change and no follow-up draft, the other-domain limit is written, and the done-condition no longer asks for every thread read', () => {
  const s = ref('follow-up.md');
  const step1 = s.split('\n').find((l) => /^1\. /.test(l));
  assert.match(step1, /所有[^\n]*已发送/);
  assert.match(step1, /已发送（走联系表单）/);
  assert.doesNotMatch(step1, /线程 id」不空|线程 id 不空/);
  assert.doesNotMatch(s, /不在内/);
  assert.match(s, /没有线程 id 的[^\n]*「站点」列的域名[^\n]*搜/);
  assert.match(s, /「更新于」前一天/);
  assert.match(s, /自动[^\n]*回执[^\n]*不算回信/);
  assert.match(s, /搜不到[^\n]*不动[^\n]*不追发/);
  assert.match(s, /已知限制[^\n]*别的域名/);
  const done = s.split('\n').find((l) => l.startsWith('完成条件'));
  assert.doesNotMatch(done, /都读过线程/);
  assert.match(done, /按自己的读法查过/);
});

test('目录提交: fills through 人的浏览器, stops at login, human check and the submit button, clicks only after 提交, falls back to docs/', () => {
  const s = ref('directory-submission.md');
  assert.match(s, /『人的浏览器』/);
  assert.match(s, /截图/);
  assert.match(s, /登录页/);
  assert.match(s, /人机验证/);
  assert.match(s, /提交按钮/);
  assert.match(s, /人说「提交」/);
  assert.match(s, /不注册账号、不输入密码/);
  assert.match(s, /没有『人的浏览器』[\s\S]*docs\//);
  assert.match(s, /目录提交页已填好等你点/);
});

test('the tracker format has the 草稿 id and 线程 id columns, with the three columns backlink-analyst reads kept', () => {
  const header = body(SKILL).split('\n').find((l) => l.startsWith('| 站点 |'));
  assert.ok(header, 'no tracker header');
  const columns = header.split('|').map((c) => c.trim()).filter(Boolean);
  assert.deepEqual(columns, ['站点', '联系方式', '来源网址', '角度', '草稿', '草稿 id', '线程 id', '状态', '更新于']);
  const analyst = read('agents', 'backlink-analyst.md');
  for (const c of ['域名', '状态', '更新于']) assert.ok(analyst.includes(c), c);
  assert.match(body(SKILL), /待发送、已发送、已回复、已拿到链接、被拒、无回应/);
});

test('seo-scan calls the follow-up branch of seo-outreach', () => {
  const s = section(SCAN, '外联跟进');
  assert.match(s, /idea-loop:seo-outreach/);
  assert.match(s, /跟进/);
});
