/**
 * How a replay's result is written into the PR's review loop file (idea-loop/evals/retro/queue.mjs): what one entry says,
 * how its round is counted, and that it is settled only when nothing is waiting for the human.
 *
 * The runner's whole flow against a fake `claude` is in retro-run-large.test.mjs; this file is pure functions, and
 * reads the entries it wrote back the way the review flow does, through `dyna pr loop`.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { appendReplayResults, buildReplayEntry, describeExercised, efficiencyLine, reviewLoopPath, summarizeResults } from '../evals/retro/queue.mjs';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { runDyna } from './dyna-test-bin.mjs';

/** The review loop file `text` as `dyna pr loop` reads it. */
const loopFile = (text) => {
  const file = join(mkdtempSync(join(tmpdir(), 'retro-queue-')), '12.md');
  writeFileSync(file, text);
  return file;
};
const loopCheck = (text) => {
  const r = runDyna(['pr', 'loop', 'check', loopFile(text)]);
  assert.equal(r.status, 0, r.stdout + r.stderr);
  return JSON.parse(r.stdout);
};
const parseLoop = (text) => loopCheck(text).entries;
const unsettled = (text) => loopCheck(text).unsettled;
const nextRound = (text, kind) => Number(runDyna(['pr', 'loop', 'next', loopFile(text), kind]).stdout.trim());

const at = (h, m = 0, day = 23) => new Date(2026, 9, day, h, m, 0);

const pass = (c) => ({ case: c, outcome: 'pass', reason: '过：改前答「否」（问题复现），改后答「是」', verdicts: [{ side: 'before', answer: 'no', cite: '没有讲机制' }, { side: 'after', answer: 'yes', cite: '第 2 段讲了' }], cost: 1.2, runDir: '/tmp/idea-loop-retro/c/20261023T010700' });
const fail = (c) => ({ case: c, outcome: 'fail', reason: '不过：改后的插件跑出来仍然答「否」，规则改动没有让问题消失', verdicts: [{ side: 'before', answer: 'no', cite: 'x' }, { side: 'after', answer: 'no', cite: 'y' }], cost: 1.4, runDir: '/tmp/idea-loop-retro/d/20261023T010900' });
const ENTRY_INPUT = (results) => ({ pr: 12, ranAt: at(1, 7), results });

test('summary counts: all passed only when every case passed', () => {
  assert.deepEqual(summarizeResults([pass('a'), pass('b')]), { total: 2, passed: 2, notPassed: 0, allPassed: true, cost: 2.4 });
  const s = summarizeResults([pass('a'), fail('b')]);
  assert.deepEqual([s.total, s.passed, s.notPassed, s.allPassed], [2, 1, 1, false]);
  assert.equal(summarizeResults([]).allPassed, false, 'nothing run is not "all passed"');
});

test('a goal case that was already done before the change is listed as "不过：改前就做得到", not as a missed case, and the entry stays unsettled', () => {
  const done = { case: 'g', outcome: 'already-done', reason: '不过：改前就做得到：改前的插件跑出来已经答「是」', verdicts: [{ side: 'before', answer: 'yes', cite: 'x' }, { side: 'after', answer: 'yes', cite: 'y' }], cost: 1.1 };
  const text = buildReplayEntry({ round: 1, ...ENTRY_INPUT([done]) });
  assert.match(text, /`g`：不过：改前就做得到/);
  assert.doesNotMatch(text, /用例没抓住问题|already-done/);
  assert.deepEqual(unsettled(text), [{ kind: 'replay', round: 1 }]);
});

test('a goal case that was already done offers "this rule was never needed, take it out" in place of "the change missed its goal"; a quote case keeps the original three options', () => {
  const done = { case: 'g', outcome: 'already-done', reason: '不过：改前就做得到：改前的插件跑出来已经答「是」', verdicts: [{ side: 'before', answer: 'yes', cite: 'x' }, { side: 'after', answer: 'yes', cite: 'y' }], cost: 1.1 };
  const only = buildReplayEntry({ round: 1, ...ENTRY_INPUT([done]) });
  assert.match(only, /- A：判定对，这段规则本来不用加 —— 撤掉这段规则改动/);
  assert.match(only, /- B：判定错了 —— 在用例旁的 `annotations\.md` 里推翻，再跑 `--settle`/);
  assert.match(only, /- C：.*换一个改前做不到的用例/);
  assert.doesNotMatch(only, /规则改动没达到目的/, 'the "change missed its goal" option does not apply to a case that was already done');
  // a quote case that did not pass: the options are the ones it always had
  const quote = buildReplayEntry({ round: 1, ...ENTRY_INPUT([fail('b')]) });
  assert.match(quote, /- A：判定对，规则改动没达到目的/);
  assert.doesNotMatch(quote, /本来不用加/);
  // both kinds in one entry: each case gets the options that fit it, and the entry stays unsettled
  const both = buildReplayEntry({ round: 1, ...ENTRY_INPUT([done, fail('b')]) });
  assert.match(both, /关于 `g`[^\n]*\n(- [^\n]*\n)*- A：判定对，这段规则本来不用加/);
  assert.match(both, /关于 `b`[^\n]*\n- A：判定对，规则改动没达到目的/);
  assert.deepEqual(unsettled(both), [{ kind: 'replay', round: 1 }]);
});

test('when everything passes, the entry is a replay record that says what was done, so it is settled', () => {
  const text = buildReplayEntry({ round: 1, ...ENTRY_INPUT([pass('a'), pass('b')]) });
  const [e] = parseLoop(text);
  assert.deepEqual([e.kind, e.round, e.settled], ['replay', 1, true]);
  assert.match(text, /2 个用例，2 个过/);
});

test('when a case does not pass, the entry hands the result to the human and stays unsettled until acted on', () => {
  const text = buildReplayEntry({ round: 2, ...ENTRY_INPUT([pass('a'), fail('b')]) });
  const [e] = parseLoop(text);
  assert.deepEqual([e.kind, e.round, e.settled], ['replay', 2, false]);
  assert.match(text, /\*\*要你决定\*\*/);
  assert.match(text, /b/);
  assert.match(text, /仍然答「否」/);
  assert.deepEqual(unsettled(text), [{ kind: 'replay', round: 2 }]);
  // once the human rules and it has been acted on, it is settled like any other entry
  const [done] = parseLoop(`${text}\n### 你的批示（2026-10-23 09:30）\n> 再改一次规则\n\n### 做了什么\n- 改了（提交链接）\n`);
  assert.equal(done.settled, true);
});

test('an entry says the replay was run on the spot, and never mentions a night or a queue', () => {
  const ok = buildReplayEntry({ round: 1, ...ENTRY_INPUT([pass('a')]) });
  assert.match(ok, /当场跑完，2026-10-23 01:07 出结果/);
  assert.doesNotMatch(ok, /夜间|队列/);
  const notOk = buildReplayEntry({ round: 2, ...ENTRY_INPUT([fail('b')]) });
  assert.doesNotMatch(notOk, /夜间|队列/);
  assert.match(notOk, /不会自动重跑/);
  assert.deepEqual(parseLoop(notOk).map((e) => [e.kind, e.settled]), [['replay', false]], 'still unsettled until the human rules');
});

test('every case is listed with the judge\'s answer on each side, the quote it found, and where the products are', () => {
  const text = buildReplayEntry({ round: 1, ...ENTRY_INPUT([pass('a')]) });
  assert.match(text, /`a`/);
  assert.match(text, /改前：否/);
  assert.match(text, /没有讲机制/);
  assert.match(text, /改后：是/);
  assert.match(text, /第 2 段讲了/);
  assert.match(text, /20261023T010700/);
  assert.match(text, /annotations\.md/, 'says where to overrule a judgement');
});

test('each case says who judged it: Codex, or Claude when no Codex was found', () => {
  const viaCodex = buildReplayEntry({ round: 1, ...ENTRY_INPUT([{ ...pass('a'), judge: 'codex' }]) });
  assert.match(viaCodex, /评委：Codex/);
  const viaClaude = buildReplayEntry({ round: 1, ...ENTRY_INPUT([{ ...pass('a'), judge: 'claude' }]) });
  assert.match(viaClaude, /评委：Claude/);
  assert.doesNotMatch(buildReplayEntry({ round: 1, ...ENTRY_INPUT([pass('a')]) }), /评委：/, 'a result with no judge recorded says nothing about one');
});

test('a case that produced no result, or could not be run, is a result too: not passed, with the reason', () => {
  const none = { case: 'c', outcome: 'no-result', reason: '改后那一遍没有产出 result（超时）' };
  const bad = { case: 'e', outcome: 'bad-case', reason: '用例 e 不存在' };
  const text = buildReplayEntry({ round: 1, ...ENTRY_INPUT([none, bad]) });
  assert.equal(parseLoop(text)[0].settled, false);
  assert.match(text, /超时/);
  assert.match(text, /不存在/);
});

test('appending to a loop file that has entries leaves them as they were and numbers the replay by replay count only', () => {
  const existing = `# PR #12 的 review loop

<!-- idea-loop-entry {"kind":"pause","round":1} -->
## 第 1 次停下 · 落地 3 张
…

### 你的批示（2026-10-13 09:10）
> 选 A

### 做了什么
- 做了

<!-- idea-loop-entry {"kind":"review","round":1} -->
## Review 第 1 轮
…
`;
  const before = parseLoop(existing);
  const { text, round } = appendReplayResults(existing, ENTRY_INPUT([pass('a')]));
  assert.equal(round, 1);
  assert.ok(text.startsWith(existing), 'the old text is untouched, the new entry only follows it');
  const after = parseLoop(text);
  assert.deepEqual(after.slice(0, 2), before);
  assert.deepEqual(after.map((x) => [x.kind, x.round]), [['pause', 1], ['review', 1], ['replay', 1]]);
  assert.equal(nextRound(text, 'review'), 2, 'review rounds are not renumbered by a replay');
  assert.equal(nextRound(text, 'replay'), 2);
  // a second replay's result is round 2
  assert.equal(appendReplayResults(text, ENTRY_INPUT([fail('a')])).round, 2);
});

test('appending to no file at all starts one with the usual title', () => {
  const { text } = appendReplayResults('', ENTRY_INPUT([pass('a')]));
  assert.match(text, /^# PR #12 的 review loop\n/);
  assert.deepEqual(parseLoop(text).map((x) => x.kind), ['replay']);
});

test('the review loop file of a PR is .tmp/review-loop/<PR>.md under the worktree', () => {
  assert.equal(reviewLoopPath('/work/proj-impl', 12), '/work/proj-impl/.tmp/review-loop/12.md');
});

test('a case the run did not exercise is listed as "用例没测到改动", with the check line, and the entry stays unsettled with three ways to handle it', () => {
  const missed = { ...pass('a'), outcome: 'not-exercised', reason: '用例没测到改动：改后那一遍没有读过、调过、起过这次改动涉及的任何 skill、agent 定义或参考文件', exercised: { status: 'miss', changed: 2 } };
  const text = buildReplayEntry({ round: 1, ...ENTRY_INPUT([missed]) });
  assert.match(text, /`a`：用例没测到改动/);
  assert.match(text, /改动核对：没用上（改动了 2 个/);
  const [e] = parseLoop(text);
  assert.equal(e.settled, false);
  assert.match(text, /- A：[\s\S]*- B：[\s\S]*- C：/);
  assert.equal(summarizeResults([missed]).passed, 0, 'not a pass');
});

test('the check line says which file, skill or agent was hit, or that it does not apply', () => {
  assert.equal(describeExercised({ status: 'hit', via: 'skill', name: 'idea-loop:demo', changed: 1 }), '用上了（调了 skill idea-loop:demo）');
  assert.equal(describeExercised({ status: 'hit', via: 'read', name: 'skills/a/SKILL.md', changed: 1 }), '用上了（读了 skills/a/SKILL.md）');
  assert.equal(describeExercised({ status: 'hit', via: 'agent', name: 'idea-loop:helper', changed: 1 }), '用上了（起了 agent idea-loop:helper）');
  assert.equal(describeExercised({ status: 'hit', via: 'injected', name: 'runtime/capabilities.md', changed: 1 }), '用上了（开场注入了 runtime/capabilities.md）');
  assert.match(describeExercised({ status: 'na', changed: 0 }), /^不适用/);
  assert.equal(describeExercised(undefined), null);
  const text = buildReplayEntry({ round: 1, ...ENTRY_INPUT([pass('a')]) });
  assert.doesNotMatch(text, /改动核对/, 'a result with no check recorded says nothing about one');
});

// Spec skill-eval-health-loop, ticket 02 (#611): the efficiency line under a case. Only a run that answered "yes" is compared.

/** The part of `dyna trace read --json` the line reads. */
const health = (o = {}) => ({
  turns: 10, agent_ms: 80_000, tokens: { output: 3_000 }, output_tokens_from: 'result', cost_usd: 0.5,
  tool_errors: { Bash: 2, Read: 1 }, dyna: { errors: { 'issues set': 1, 'pr loop': 1 } }, bypass: { 'git push': 2 }, ...o,
});
const better = health({ turns: 7, agent_ms: 55_000, tokens: { output: 2_100 }, cost_usd: 0.4, tool_errors: {}, dyna: { errors: {} }, bypass: {} });

test('efficiencyLine: both sides answered yes -> the two sides side by side with the difference, all seven numbers', () => {
  const line = efficiencyLine({ trace: { before: health(), after: better }, judged: { before: 'yes', after: 'yes' } });
  assert.equal(line, '效率（改前 → 改后）：轮数 10 → 7（-3）；AI 干活 1 分 20 秒 → 55 秒（-25 秒）；输出 token 3,000 → 2,100（-900）；费用 $0.50 → $0.40（-$0.10）；工具报错合计 3 → 0（-3）；dyna 报错合计 2 → 0（-2）；绕路合计 2 → 0（-2）');
});

test('efficiencyLine: a run that got dearer shows a plus; an unchanged number says so', () => {
  const line = efficiencyLine({ trace: { before: better, after: health({ turns: 7 }) }, judged: { before: 'yes', after: 'yes' } });
  assert.match(line, /轮数 7 → 7（不变）/);
  assert.match(line, /AI 干活 55 秒 → 1 分 20 秒（\+25 秒）/);
  assert.match(line, /费用 \$0\.40 → \$0\.50（\+\$0\.10）/);
  assert.match(line, /工具报错合计 0 → 3（\+3）/);
});

test('efficiencyLine: the pre-change run answered no -> only the post-change numbers, and it says the pre-change run failed and is not compared', () => {
  const line = efficiencyLine({ trace: { before: health(), after: better }, judged: { before: 'no', after: 'yes' } });
  assert.match(line, /^效率：改前答否，是失败的运行，不比；改后：轮数 7；AI 干活 55 秒；输出 token 2,100；费用 \$0\.40；工具报错合计 0；dyna 报错合计 0；绕路合计 0$/);
  assert.doesNotMatch(line, /→|（[-+]/);
});

test('efficiencyLine: the post-change run answered no -> its numbers are marked as a failed run and nothing is compared, whatever the pre-change answer', () => {
  for (const before of ['yes', 'no']) {
    const line = efficiencyLine({ trace: { before: health(), after: better }, judged: { before, after: 'no' } });
    assert.match(line, /^效率：改后答否，是失败的运行，不比；改后（失败的运行）：轮数 7；/, before);
    assert.doesNotMatch(line, /→|（[-+]/, before);
  }
});

test('efficiencyLine: no health recorded (a result from before this existed), or no answer from the judge -> no line', () => {
  assert.equal(efficiencyLine({ trace: undefined, judged: { before: 'yes', after: 'yes' } }), null);
  assert.equal(efficiencyLine({ trace: { before: health() }, judged: { before: 'yes', after: 'yes' } }), null);
  assert.equal(efficiencyLine({ trace: { before: health(), after: better }, judged: { before: undefined, after: undefined } }), null);
  assert.equal(efficiencyLine({ trace: { before: health(), after: better }, judged: { before: 'yes', after: undefined } }), null);
});

test('efficiencyLine: a cost the log cannot price shows as ?, and an output count cut short (no summary) says it is too small', () => {
  const line = efficiencyLine({ trace: { before: health(), after: health({ cost_usd: null, output_tokens_from: 'replies', tokens: { output: 40 } }) }, judged: { before: 'yes', after: 'yes' } });
  assert.match(line, /费用 \$0\.50 → \?；/, 'no difference to a number that is missing');
  assert.match(line, /输出 token 3,000 → 40（偏小，没有汇总）；/, 'and none to one that is too small');
});

test('the entry under a case carries the efficiency line when the result has the health and the judged answers; a result without them is as before', () => {
  const traced = { ...pass('a'), trace: { before: health(), after: better }, judged: { before: 'no', after: 'yes' } };
  const text = buildReplayEntry({ round: 1, ...ENTRY_INPUT([traced]) });
  assert.match(text, /^  - 效率：改前答否，是失败的运行，不比；改后：轮数 7；/m);
  assert.doesNotMatch(text, /效率：效率/);
  assert.deepEqual(unsettled(text), [], 'the line does not change whether the entry is settled');
  assert.match(buildReplayEntry({ round: 1, ...ENTRY_INPUT([{ ...traced, judged: { before: 'yes', after: 'yes' } }]) }), /^  - 效率（改前 → 改后）：轮数 10 → 7（-3）/m);
  assert.doesNotMatch(buildReplayEntry({ round: 1, ...ENTRY_INPUT([pass('a')]) }), /效率/);
});
