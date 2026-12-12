/**
 * Tripwire — the dispatcher hands out one kind of issue per period and opens the session itself.
 *
 * Dispatch is a scheduled task, one per device (`dispatch-home`, every 30 minutes, working directory home);
 * `dyna home dispatch` says what this time of day is for (`dispatch`, `perRound`, `caps`); sessions are opened
 * directly; the first round after the night writes a summary; the setup prints the allow rule the unattended move
 * needs. This file pins how a session is opened, the morning summary, the allow rule, the period and free-slot
 * wording of the round, and the scheduled task's id, schedule and directory; the per-state caps and the same-number
 * rule are pinned in dispatch-one-per-device-doc.test.mjs. What a runtime description says about dispatch is not
 * pinned: the plugin ships no runtime description (setup generates a machine's own). These tests read the text
 * only: they catch the retired wording coming back and the rules going missing, not whether a model follows them.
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
const setupDispatch = read('skills', 'engineering', 'setup', 'references', 'dispatch.md');
const setup = read('skills', 'engineering', 'setup', 'SKILL.md');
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
  const places = { 'issue-dispatch': dispatchFile, 'setup dispatch.md': setupDispatch };
  for (const [where, text] of Object.entries(places)) {
    for (const [name, re] of OLD) assert.ok(!re.test(text), `${where} still says 「${name}」`);
  }
});

test('nothing else in the plugin or the repo still says the dispatcher gives out cards', () => {
  const files = [
    ...walk(join(pluginRoot, 'skills')).filter((f) => f.endsWith('.md')),
    ...walk(join(pluginRoot, 'agents')),
    join(pluginRoot, 'README.md'),
    // the repo's own ISSUE_TRACKER.md, only while it is still in the repo (it moved to its project directory in home)
    join(pluginRoot, '..', 'ISSUE_TRACKER.md'),
  ].filter((f) => existsSync(f));
  const hits = files.filter((f) => /调度卡片|调度会给它出会话卡片|给每个 todo 的 issue 出一张会话卡片|dispatcher card|session card/.test(readFileSync(f, 'utf8')));
  assert.deepEqual(hits, [], 'no doc says the dispatcher gives out cards');
  assert.ok(!files.some((f) => readFileSync(f, 'utf8').includes('独立队列')), '「独立队列」 stays gone');
});

test('issue-dispatch takes no interval', () => {
  assert.ok(!/argument-hint/.test(dispatchFile.split('\n---\n')[0]), 'no interval argument');
  assert.match(dispatchFile.split('\n---\n')[0], /每 30 分钟一轮/);
});

test('issue-dispatch: a round reads dyna home dispatch for the period, and the period hands out its own kind; a gap only reconciles', () => {
  assert.match(dispatch, /`dyna home dispatch` 给出此刻的 `dispatch`（要派的状态列表，元素是 `triage`、`in-design`、`todo`；空档是 `null`）/);
  assert.match(dispatch, /`perRound`/);
  assert.match(dispatch, /`caps`/);
  const step = dispatch.split('\n').find((l) => /^4\.\s+\*\*按整台设备交出\*\*/.test(l));
  assert.ok(step, 'there is a step 「按整台设备交出」');
  assert.match(step, /`dispatch` 是 `null`（空档，或表里没覆盖的时间）就不派，这一轮只做第 3 步的跳过和对账/);
  const candidates = dispatch.split('\n').find((l) => /\*\*取候选\*\*/.test(l));
  assert.match(candidates, /dyna issues candidates <docs> --state=<状态>/);
  assert.match(candidates, /去掉本项目的同号会话/, 'skip sessions that already exist before taking candidates');
});

test('issue-dispatch: a todo period writes 夜间模式 into the prompt; a failed hand-over waits for the next round', () => {
  assert.match(dispatch, /派 `todo` 的时段，句尾加「夜间模式。」/);
  assert.match(dispatch, /交出失败的写进汇报，下一轮再试/);
  assert.match(dispatch, /人在调度会话里说话的那一轮也照下面做/);
});

test('issue-dispatch: the morning summary is a step that points at its reference; the reference reads the record file, one line per issue, and pushes one sentence', () => {
  const step = dispatch.split('\n').find((l) => /^5\.\s+\*\*早上汇总\*\*/.test(l));
  assert.ok(step, 'there is a step 「早上汇总」');
  assert.match(step, /references\/morning-summary\.md/, 'the step points at the reference');
  assert.match(step, /上一轮[^。]*落在 `todo` 时段、此刻不在/, 'the step says when it applies');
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

test('setup prints the allow rules the unattended move needs, as part of 装与设置', () => {
  assert.match(setupDispatch, /装与设置/);
  assert.match(setupDispatch, /允许规则/);
  assert.match(setup, /要人自己加的允许规则/);
});

test('setup\'s dispatch steps check for the device\'s one task, create it every 30 minutes and ask no interval', () => {
  assert.match(setupDispatch, /每 30 分钟/);
  assert.ok(!/间隔/.test(setupDispatch), 'no interval question');
  assert.match(setupDispatch, /dispatch-home/);
});

test('the triage row of issue-triage\'s table says the daytime dispatch opens the session itself for mine or P0/P1; issue-session says a triage session is opened by the human or the dispatcher', () => {
  const row = triage.split('\n').find((l) => /^\s*\|\s*triage \+ P1 \/ P2 \/ P3/.test(l));
  assert.ok(row, 'issue-triage has no 「triage + P1 / P2 / P3」 row');
  assert.match(row, /白天的调度只为指派给本人或 `P0 \/ P1` 自动开 triage 会话/);
  assert.match(session, /\|\s*triage 会话\s*\|\s*人或调度\s*\|/);
});

test('README names the 30-minute rounds and no card', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:issue-dispatch`'));
  assert.ok(row);
  assert.match(row, /no interval: it runs every 30 minutes/);
  assert.match(row, /morning summary/);
  assert.match(row, /dispatch-home/);
  assert.ok(!/last 2 hours/.test(row), 'the 2-hour activity rule is gone');
});
