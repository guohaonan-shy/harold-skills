/**
 * Tripwire — the dispatcher hands out one kind of issue per period and opens the session itself.
 *
 * Dispatch is a stateless thin primitive: one round per call, triggered by an outside scheduled task or human/bot caller;
 * the skill creates no task. Explicit call parameters (states, `perRound`, `caps`, include/skip projects, night mode,
 * or standalone `早上汇总` / `对账`) take precedence; when omitted, `dyna home dispatch` supplies the device's default
 * period settings (`dispatch`, `perRound`, `caps`, `skip`). Sessions are opened directly; `早上汇总` can be invoked
 * directly or runs automatically on the first round after a `todo` period. This file pins the parameter contract,
 * fallback to `dyna home dispatch`, how a session is opened, the morning summary, and that the skill starts no
 * scheduled task; the per-state caps and the same-number rule are pinned in dispatch-one-per-device-doc.test.mjs.
 * What a runtime description says about dispatch is not pinned: the plugin ships no runtime description (setup generates
 * a machine's own). These tests read the text only: they catch ruled-out wording appearing and the rules going missing,
 * not whether a model follows them.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
// The comment marker is defined once, in dyna (the command that posts idea-loop's comments).
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const body = (md) => md.replace(/^---\n[\s\S]*?\n---\n/, '');

const dispatchFile = read('skills', 'engineering', 'issue-dispatch', 'SKILL.md');
const dispatch = body(dispatchFile);
const triage = read('skills', 'engineering', 'issue-triage', 'SKILL.md');
const session = read('skills', 'engineering', 'issue-session', 'SKILL.md');
const readme = read('README.md');

function walk(dir) {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? walk(p) : [p];
  });
}

const OLD = [
  ['出卡片', /出卡片|出一张会话卡片|出会话卡片/],
  ['还没点的卡片', /还没点的卡片|没点的.*卡片/],
  ['会话内循环', /会话内循环|常驻调度会话/],
  ['7 天到期', /7 天到期/],
  ['cap 10', /`cap`|\bcap\b（10）|`triageCap`|triageCap/],
  ['todo 先交', /todo 先(交|开)/],
  ['间隔参数', /issue-dispatch <间隔>|issue-dispatch 30m/],
];

test('the dispatch text has none of the old card / loop / two-cap wording', () => {
  for (const [name, re] of OLD) assert.ok(!re.test(dispatchFile), `issue-dispatch still says 「${name}」`);
});

test('nothing else in the plugin or the repo still says the dispatcher gives out cards', () => {
  const files = [
    ...walk(join(pluginRoot, 'skills')).filter((f) => f.endsWith('.md')),
    ...walk(join(pluginRoot, 'agents')),
    join(pluginRoot, 'README.md'),
    // the repo's ISSUE_TRACKER.md normally lives in the project directory in home, so a checkout may not have it
    join(pluginRoot, '..', 'ISSUE_TRACKER.md'),
  ].filter((f) => existsSync(f));
  const hits = files.filter((f) => /调度卡片|调度会给它出会话卡片|给每个 todo 的 issue 出一张会话卡片|dispatcher card|session card/.test(readFileSync(f, 'utf8')));
  assert.deepEqual(hits, [], 'no doc says the dispatcher gives out cards');
  assert.ok(!files.some((f) => readFileSync(f, 'utf8').includes('独立队列')), '「独立队列」 stays gone');
});

test('issue-dispatch declares parameter argument-hint and does not hardcode a 30-minute cadence', () => {
  const front = dispatchFile.split('\n---\n')[0];
  assert.match(front, /^argument-hint:/m, 'argument-hint lists explicit dispatch parameters');
  assert.match(front, /早上汇总/, 'argument-hint includes standalone 早上汇总');
  assert.match(front, /对账/, 'argument-hint includes standalone 对账');
  assert.doesNotMatch(dispatchFile, /每 30 分钟一轮/, 'cadence belongs to callers / external scheduled tasks, not the skill');
});

test('issue-dispatch: explicit parameters take precedence, missing parameters fall back to dyna home dispatch, and a gap or 对账 only reconciles', () => {
  assert.match(dispatch, /显式参数优先|显式传入/);
  assert.match(dispatch, /无参数|未传/);
  assert.match(dispatch, /`dyna home dispatch` 给出此刻的 `dispatch`（要派的状态列表，元素是 `triage`、`in-design`、`todo`；空档是 `null`）/);
  assert.match(dispatch, /`perRound`/);
  assert.match(dispatch, /`caps`/);
  assert.match(dispatch, /指定.*跳过项目|指定或跳过项目/);
  assert.match(dispatch, /对账/);
  const step = dispatch.split('\n').find((l) => /^4\.\s+\*\*按整台设备交出\*\*/.test(l));
  assert.ok(step, 'there is a step 「按整台设备交出」');
  assert.match(step, /`dispatch` 是 `null`（空档，或表里没覆盖的时间[^）]*）就不派，这一轮只做第 3 步的跳过和对账/);
  const candidates = dispatch.split('\n').find((l) => /\*\*取候选\*\*/.test(l));
  assert.match(candidates, /dyna issues candidates <docs> --state=<状态>/);
  assert.match(candidates, /去掉本项目的同号会话/, 'skip sessions that already exist before taking candidates');
});

test('issue-dispatch: todo period or explicit night mode writes 夜间模式 into the prompt; a failed hand-over waits for the next round', () => {
  assert.match(dispatch, /夜间模式/);
  assert.match(dispatch, /句尾加「夜间模式。」/);
  assert.match(dispatch, /交出失败的写进汇报，下一轮再试/);
  assert.match(dispatch, /人在调度会话里说话的那一轮也照下面做/);
});

test('issue-dispatch: the morning summary can be triggered directly via 早上汇总 or automatically after a todo period, pointing at its reference', () => {
  const step = dispatch.split('\n').find((l) => /^5\.\s+\*\*早上汇总\*\*/.test(l));
  assert.ok(step, 'there is a step 「早上汇总」');
  assert.match(step, /references\/morning-summary\.md/, 'the step points at the reference');
  assert.match(step, /显式传入 `早上汇总`|参数为 `早上汇总`/);
  assert.match(step, /上一轮[^。]*落在 `todo` 时段、此刻不在/, 'the step keeps automatic fallback when no explicit args');
  const ref = read('skills', 'engineering', 'issue-dispatch', 'references', 'morning-summary.md');
  for (const word of ['~/.idea-loop/dispatch/<仓库名>.json', '`period` 是 `todo`', 'PR 链接', 'review 结论', 'review loop 文件', '最近一轮', '夜间模式，人不在，按推荐', '最后活动时间', '`idea-loop:issues` 的「评论」', '『推送』']) {
    assert.ok(ref.includes(word), `the morning summary must mention ${word}`);
  }
  assert.match(ref, /开了几个、几个等审、几个卡住/);
});

test('issue-dispatch: the morning summary takes the session id from `sessionId` and still reads the old records\' `desktopSessionId`', () => {
  const ref = read('skills', 'engineering', 'issue-dispatch', 'references', 'morning-summary.md');
  assert.match(ref, /`sessionId`/, 'new records');
  assert.match(ref, /`desktopSessionId`/, 'old records');
  assert.match(ref, /两个字段名都认/);
});

test('issue-dispatch: the dispatcher only moves the sessions it opened', () => {
  assert.ok(!/你不移动、不收尾别的会话/.test(dispatch), 'the old 「不移动」 premise is gone');
  assert.match(dispatch, /只在开会话这一步移动它开出的会话/);
});

test('issue-dispatch does one round per call and starts no scheduled task', () => {
  assert.ok(!/dispatch-home|start-dispatch|起调度/.test(dispatchFile), 'no start of the dispatch, no dispatch-home');
  assert.match(dispatch, /只做一轮，照「每一轮」做/);
  assert.match(dispatch, /由外部定时任务/);
  assert.match(dispatch, /不建、不改任何定时任务/);
});

test('the triage row of issue-triage\'s table says the daytime dispatch opens the session itself for mine or P0/P1; issue-session says a triage session is opened by the human or the dispatcher', () => {
  const row = triage.split('\n').find((l) => /^\s*\|\s*triage \+ P1 \/ P2 \/ P3/.test(l));
  assert.ok(row, 'issue-triage has no 「triage + P1 / P2 / P3」 row');
  assert.match(row, /白天的调度只为指派给本人或 `P0 \/ P1` 自动开 triage 会话/);
  assert.match(session, /\|\s*triage 会话\s*\|\s*人或调度\s*\|/);
});

test('README describes thin parameter-first dispatch, fallback to dyna home dispatch, no 30-minute hardcoding, no card and no dispatch-home', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:issue-dispatch`'));
  assert.ok(row);
  assert.doesNotMatch(row, /no interval: it runs every 30 minutes/, 'README no longer hardcodes 30-minute cadence');
  assert.match(row, /explicit parameters|parameter/i);
  assert.match(row, /早上汇总/);
  assert.match(row, /对账/);
  assert.match(row, /morning summary/);
  assert.ok(!/dispatch-home/.test(row), 'the dispatch row no longer names dispatch-home');
  assert.ok(!/last 2 hours/.test(row), 'the 2-hour activity rule is gone');
});
