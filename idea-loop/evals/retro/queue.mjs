/**
 * How a replay's result is written into the PR's review loop file, as pure functions. The runner (retro-replay.mjs,
 * `--run-large`) does the file and process work; what the entry says is decided here, so it can be tested without a disk
 * or `claude -p`.
 *
 * The result goes into `<worktree>/.tmp/review-loop/<pr>.md` as one `replay` entry.
 *
 * (The file keeps the name it had when the replays of large cases waited in a night queue; nothing here queues anything.)
 *
 * This module imports nothing from the plugin's other scripts: setup copies it to a fixed place under
 * `~/.idea-loop/bin/` together with the runner, and it must work from there.
 */

import { join } from 'node:path';

const pad = (n) => String(n).padStart(2, '0');
export const clock = (d) => `${pad(d.getHours())}:${pad(d.getMinutes())}`;

export const reviewLoopPath = (worktree, pr) => join(worktree, '.tmp', 'review-loop', `${pr}.md`);

/** How many cases passed, and whether the result needs the human. */
export function summarizeResults(results) {
  const passed = results.filter((r) => r.outcome === 'pass').length;
  const cost = results.reduce((a, r) => a + (r.cost ?? 0), 0);
  return { total: results.length, passed, notPassed: results.length - passed, allPassed: results.length > 0 && passed === results.length, cost: Math.round(cost * 100) / 100 };
}

const LABEL = { pass: '过', fail: '不过', 'case-missed': '用例没抓住问题', 'already-done': '不过：改前就做得到', inconclusive: '没有结论', 'not-exercised': '用例没测到改动', 'no-result': '没跑出结果', 'bad-case': '用例有问题，没能跑' };
const YESNO = { yes: '是', no: '否' };
const usd = (n) => (n == null ? '?' : `$${n.toFixed(2)}`);

const JUDGE = { codex: 'Codex', claude: 'Claude' };

/** What the check "did the post-change run use the change" found, as one line (null for a result written before the check existed). */
export function describeExercised(ex) {
  if (!ex) return null;
  if (ex.status === 'na') return '不适用（这次只改了脚本，skills/、agents/ 下没有改动的文件）';
  if (ex.status === 'miss') return `没用上（改动了 ${ex.changed} 个 skill、agent 或参考文件，改后那一遍没读过它们，也没调到所属的 skill、没起对应的 agent）`;
  const what = { read: '读了', skill: '调了 skill', agent: '起了 agent', injected: '开场注入了' }[ex.via] ?? ex.via;
  return `用上了（${what} ${ex.name}）`;
}

// ---------- the efficiency line ----------
//
// Each side's health (`dyna trace read --json` of its run, kept in the result as `trace.before` / `trace.after`) gives seven numbers. A run
// that did not give the right answer is a failed run, and a failed run's numbers are not the cost of doing the job (it may have stopped early,
// or given up), so two sides are put side by side only when both answered "yes". It informs; it never decides pass / fail or the exit code.

const sumOf = (m) => Object.values(m ?? {}).reduce((a, n) => a + (Number(n) || 0), 0);
const int = (n) => (n == null ? '?' : Math.round(n).toLocaleString('en-US'));
const duration = (ms) => {
  if (ms == null) return '?';
  const s = Math.round(ms / 1000);
  return s >= 60 ? `${Math.floor(s / 60)} 分 ${s % 60} 秒` : `${s} 秒`;
};
const money = (n) => (n == null ? '?' : `$${Math.abs(n).toFixed(2)}`);

/** The seven numbers of one side's health: what each is called, how to read it off the health, how to write it, and how to write a difference. */
const EFFICIENCY = [
  { name: '轮数', of: (t) => t.turns, show: int, diff: (d) => int(Math.abs(d)) },
  { name: 'AI 干活', of: (t) => t.agent_ms, show: duration, diff: (d) => duration(Math.abs(d)) },
  { name: '输出 token', of: (t) => t.tokens?.output, show: int, diff: (d) => int(Math.abs(d)), note: (t) => (t.output_tokens_from === 'replies' ? '（偏小，没有汇总）' : '') },
  { name: '费用', of: (t) => t.cost_usd, show: money, diff: (d) => money(d) },
  { name: '工具报错合计', of: (t) => sumOf(t.tool_errors), show: int, diff: (d) => int(Math.abs(d)) },
  { name: 'dyna 报错合计', of: (t) => sumOf(t.dyna?.errors), show: int, diff: (d) => int(Math.abs(d)) },
  { name: '绕路合计', of: (t) => sumOf(t.bypass), show: int, diff: (d) => int(Math.abs(d)) },
];
const signed = (d, text) => (d === 0 || Math.abs(d) < 0.005 ? '不变' : `${d > 0 ? '+' : '-'}${text(d)}`);

/**
 * The line under a case that says what each run cost to get there. `trace` is `{before, after}` (the health of each side), `judged` the
 * answers `{before, after}` (`'yes'` / `'no'`, after any human override). Both "yes": the two sides and the difference. Pre-change "no":
 * the post-change numbers alone, with the note that the pre-change run failed. Post-change "no": its numbers, marked as a failed run, and
 * nothing compared. null when a side's health or an answer is missing (a result from before this existed, a judge that gave no answer).
 */
export function efficiencyLine({ trace, judged } = {}) {
  const { before, after } = trace ?? {};
  if (!before || !after || !judged?.before || !judged?.after) return null;
  const alone = (side) => EFFICIENCY.map((f) => `${f.name} ${f.show(f.of(side))}${f.note?.(side) ?? ''}`).join('；');
  if (judged.after !== 'yes') return `效率：改后答否，是失败的运行，不比；改后（失败的运行）：${alone(after)}`;
  if (judged.before !== 'yes') return `效率：改前答否，是失败的运行，不比；改后：${alone(after)}`;
  const parts = EFFICIENCY.map((f) => {
    const [b, a] = [f.of(before), f.of(after)];
    // a number that is missing, or that a note says is too small, is not subtracted
    const notes = [f.note?.(before) ?? '', f.note?.(after) ?? ''];
    const change = b == null || a == null || notes.some(Boolean) ? '' : `（${signed(a - b, f.diff)}）`;
    return `${f.name} ${f.show(b)}${notes[0]} → ${f.show(a)}${notes[1]}${change}`;
  });
  return `效率（改前 → 改后）：${parts.join('；')}`;
}

function describeCase(r) {
  const lines = [`- \`${r.case}\`：${LABEL[r.outcome] ?? r.outcome}`, `  - ${r.reason}`];
  if (r.judge) lines.push(`  - 评委：${JUDGE[r.judge] ?? r.judge}`);
  if (r.exercised) lines.push(`  - 改动核对：${describeExercised(r.exercised)}`);
  const efficiency = efficiencyLine(r);
  if (efficiency) lines.push(`  - ${efficiency}`);
  for (const v of r.verdicts ?? []) lines.push(`  - ${v.side === 'before' ? '改前' : '改后'}：${YESNO[v.answer] ?? v.answer}　出处：${v.cite}`);
  if (r.runDir) lines.push(`  - 产物（改前、改后各一份）：\`${r.runDir}/{before,after}/artifact.md\`；花费 ${usd(r.cost)}`);
  lines.push(`  - 不同意判定？在用例旁的 \`annotations.md\` 里记「- 推翻 <run-id> 改前=是|否 ｜ 理由」，再跑 \`--settle ${r.case} --run <run 目录>\``);
  return lines;
}

/**
 * One review-loop entry for the replay of one PR. A replay entry is a record the runner wrote:
 * when every case passed it says so under 做了什么 (nothing is waiting for the human); otherwise it carries a
 * 要你决定 and no 做了什么, so `dyna pr loop check` lists it until the human has ruled and it was acted on.
 */
export function buildReplayEntry({ round, ranAt, results }) {
  const s = summarizeResults(results);
  const when = `${ranAt.getFullYear()}-${pad(ranAt.getMonth() + 1)}-${pad(ranAt.getDate())} ${clock(ranAt)}`;
  const head = `## 规则回放 第 ${round} 次 · ${s.total} 个用例，${s.passed} 个过${s.notPassed ? `，${s.notPassed} 个没过` : ''}`;
  const lines = [
    `<!-- idea-loop-entry ${JSON.stringify({ kind: 'replay', round })} -->`, head, '',
    `当场跑完，${when} 出结果，花费 ${usd(s.cost)}。评委答的是「改前否、改后是」才算过。`, '',
  ];
  for (const r of results) lines.push(...describeCase(r));
  lines.push('');
  if (s.allPassed) {
    lines.push('### 做了什么', '- 全部用例都过，没有要处理的。');
  } else {
    const notPassed = results.filter((r) => r.outcome !== 'pass');
    const names = (rs) => rs.map((r) => `\`${r.case}\``).join('、');
    // A goal case that was already done before the change cannot be "the change missed its goal": the human's choice there
    // is a different case, or taking the rule out. Every other case keeps the options it always had.
    const done = notPassed.filter((r) => r.outcome === 'already-done');
    const rest = notPassed.filter((r) => r.outcome !== 'already-done');
    const scope = (rs, what) => (done.length && rest.length ? [`关于 ${names(rs)}（${what}）：`] : []);
    lines.push(`**要你决定**：${names(notPassed)} 没过，不会自动重跑。`);
    if (rest.length) {
      lines.push(
        ...scope(rest, '没过的其余用例'),
        '- A：判定对，规则改动没达到目的（含「用例没测到改动」：改动没被触发到）—— 回到规则，接着改，再跑一次回放。',
        '- B：判定错了 —— 在用例旁的 `annotations.md` 里推翻，再跑 `--settle`。',
        '- C：用例本身有问题（没抓住问题、没测到改动、写不清）—— 先修用例再跑。',
      );
    }
    if (done.length) {
      lines.push(
        ...scope(done, '目标用例，改前就做得到'),
        '- A：判定对，这段规则本来不用加 —— 撤掉这段规则改动，不再跑回放。',
        '- B：判定错了 —— 在用例旁的 `annotations.md` 里推翻，再跑 `--settle`。',
        '- C：规则要留，但这个用例分不出改前改后 —— 换一个改前做不到的用例再跑。',
      );
    }
  }
  return `${lines.join('\n')}\n`;
}

/** The round a new replay entry gets: replay entries are numbered among themselves, review rounds are untouched. */
function nextReplayRound(text) {
  let max = 0;
  for (const m of String(text).matchAll(/^<!-- idea-loop-entry (\{.*?\}) -->$/gm)) {
    try {
      const rec = JSON.parse(m[1]);
      if (rec.kind === 'replay' && Number.isSafeInteger(rec.round)) max = Math.max(max, rec.round);
    } catch {
      /* a malformed marker is `dyna pr loop`'s to report, not ours */
    }
  }
  return max + 1;
}

/** The loop file's new text: everything that was there, then this replay as one more entry. */
export function appendReplayResults(loopText, { pr, ranAt, results }) {
  const round = nextReplayRound(loopText);
  const base = loopText && loopText.trim() ? `${loopText.replace(/\s*$/, '')}\n\n` : `# PR #${pr} 的 review loop\n\n`;
  return { text: base + buildReplayEntry({ round, ranAt, results }), round };
}
