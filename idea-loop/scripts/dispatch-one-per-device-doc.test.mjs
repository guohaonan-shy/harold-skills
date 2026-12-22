/**
 * Tripwire — one dispatch per device.
 *
 * Every call does one round and nothing else: an outside scheduled task calls it, and the skill creates or changes
 * no scheduled task and stays read-only. `dyna env` (`~/home/env.json`) holds the settings
 * (`dyna home dispatch`), `dyna home projects` lists the projects; the number to open is
 * min(per round, the state's cap − the sessions open in that state), across all projects, one candidate
 * table; a same-numbered session only blocks the project whose repo name it carries.
 * The per-project task, the `dispatch-home` task and its start-up reference files, the period table in
 * `ISSUE_TRACKER.md`, the 2-hour activity window and blocking by any repo name's session are the wording these
 * tests keep out. What a runtime description says about dispatch is not pinned: the plugin ships no runtime
 * description (setup generates a machine's own). These tests read the text only: they catch that wording appearing
 * and the rules going missing, not whether a model follows them.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const body = (md) => md.replace(/^---\n[\s\S]*?\n---\n/, '');
const section = (md, from) => md.slice(md.indexOf(from), md.indexOf('\n## ', md.indexOf(from)) < 0 ? undefined : md.indexOf('\n## ', md.indexOf(from)));

const dir = ['skills', 'engineering', 'issue-dispatch'];
const dispatchFile = read(...dir, 'SKILL.md');
const dispatch = body(dispatchFile);
const morning = read(...dir, 'references', 'morning-summary.md');
const setupSkill = read('skills', 'engineering', 'setup', 'SKILL.md');
const handback = read('skills', 'engineering', 'setup', 'references', 'handback.md');
const migrate = read('skills', 'engineering', 'setup', 'references', 'migrate.md');
const tracker = read('skills', 'engineering', 'setup', 'references', 'issue-tracker.md');
const trackerLinear = read('skills', 'engineering', 'setup', 'references', 'issue-tracker-linear.md');
const readme = read('README.md');

const places = {
  'issue-dispatch SKILL.md': dispatchFile,
  'issue-dispatch morning-summary.md': morning,
  'setup 调度 (SKILL.md)': section(setupSkill, '## 调度'),
  'setup migrate.md': migrate,
  'issue-tracker.md': tracker,
  'issue-tracker-linear.md': trackerLinear,
};

function walk(d) {
  return readdirSync(d).flatMap((f) => {
    const p = join(d, f);
    return statSync(p).isDirectory() ? walk(p) : [p];
  });
}

test('none of the dispatch text still has the per-project task, the main-checkout premise, the project cap table or the 2-hour rule', () => {
  const OLD = [
    ['工作目录是主 checkout', /工作目录是主 checkout/],
    ['issue 跟踪说明的「调度」表', /issue 跟踪说明的「调度」表|`ISSUE_TRACKER.md`「调度」表|「调度」表/],
    ['最近 2 小时有活动', /最近 2 小时有活动|最近 2 小时内|2 小时没活动/],
    ['每小时', /每小时/],
    ['issues queues 的 limit', /issues queues <docs>.{0,20}`limit`|`limit`（上限）/],
  ];
  for (const [where, text] of Object.entries(places)) {
    for (const [name, re] of OLD) assert.ok(!re.test(text), `${where} still says 「${name}」`);
  }
});

test('dispatch-<仓库名> only appears as the old task to disable', () => {
  for (const [where, text] of Object.entries(places)) {
    const lines = text.split('\n').filter((l) => l.includes('dispatch-<仓库名>'));
    for (const l of lines) assert.match(l, /停用/, `${where}: 「dispatch-<仓库名>」 outside the disable sentence: ${l.slice(0, 80)}`);
  }
});

test('the two issue-tracker templates have no 调度 section', () => {
  assert.ok(!/^## 调度/m.test(tracker), 'issue-tracker.md has no 调度 section');
  assert.ok(!/^## 调度/m.test(trackerLinear), 'issue-tracker-linear.md has no 调度 section');
});

test('issue-dispatch: reads explicit parameters first and falls back to dyna home dispatch, in home, wholly read-only, one round per call and no scheduled task of its own', () => {
  for (const word of ['`dyna home dispatch`', '`dyna home projects`', '`env.json`', '你开在 home（`~/home`）里，完全只读']) {
    assert.ok(dispatchFile.includes(word), `issue-dispatch must mention ${word}`);
  }
  for (const word of ['dispatch-home', '7,37 * * * *', 'start-dispatch', '起调度', 'DISPATCH.md', '每 30 分钟一轮']) {
    assert.ok(!dispatchFile.includes(word), `issue-dispatch no longer mentions ${word}`);
  }
  assert.ok(!/迁旧配置|`dyna env set` 写入|删节后的 `ISSUE_TRACKER\.md`/.test(dispatch), 'no write exception in the premises');
  assert.match(dispatch, /每次被调起[^。]*只做一轮/);
  assert.match(dispatch, /不建、不改任何定时任务/);
  assert.match(dispatch, /只快进更新（拉不下来就跳过这个项目），不建 worktree/); // #450: the session makes its own
  assert.match(dispatch, /不切分支、不改文件/);
  assert.match(dispatch, /策略与触发|调用方/);
});

test('issue-dispatch: how many to open is min(per round, the state\'s cap − open in that state); no cap means per round; ≤ 0 opens none', () => {
  const step = dispatch.split('\n').find((l) => /^4\.\s+\*\*按整台设备交出\*\*/.test(l));
  assert.ok(step, 'step 「按整台设备交出」');
  assert.match(step, /这一轮能开几个 = min\(`perRound`, 这一状态的上限 − 这一状态开着的个数\)/);
  assert.match(step, /上限是 `null`（不设）就是 `perRound`/);
  assert.match(step, /≤ 0 不开/);
});

test('issue-dispatch: candidates of all projects are one table in the current order; a project that cannot run is skipped and named in the report', () => {
  const step = dispatch.split('\n').find((l) => /^4\.\s+\*\*按整台设备交出\*\*/.test(l));
  assert.match(step, /所有项目的候选合成一张表/);
  assert.match(step, /指派给本人的在前，P0 → P1 → P2 → P3 → 没有优先级/);
  assert.match(step, /在这一状态停留久的在前/);
  const skip = dispatch.split('\n').find((l) => /\*\*跑不了的跳过\*\*/.test(l));
  assert.ok(skip, 'a step 「跑不了的跳过」');
  for (const word of ['`inHome` 是 `false`', '`cloneDir` 不存在', '不在默认分支', '只快进更新不成', '记一行（项目名、原因）进汇报']) {
    assert.ok(skip.includes(word), `the skip step must mention ${word}`);
  }
  assert.match(dispatch, /跑不了而跳过的和原因/, 'the report names the skipped projects');
  assert.match(dispatch, /名字在 `skip` 里的不碰/);
});

test('issue-dispatch: sessions are counted per state across the device; a same-numbered session only counts for the repo name it carries', () => {
  const step = dispatch.split('\n').find((l) => /^2\.\s+\*\*数开着的会话\*\*/.test(l));
  assert.ok(step, 'step 「数开着的会话」');
  assert.match(step, /标题是「<仓库名>#<号> …」/);
  assert.match(step, /任何仓库名都算，整台设备一个数/);
  assert.match(step, /按仓库名分开记，\*\*同号只认本项目仓库名\*\*/);
  assert.match(dispatch, /references\/workspace-handoff.md[^\n]*按目标阶段去重/);
  const handoff = read(...dir, 'references', 'workspace-handoff.md');
  assert.match(handoff, /按目标阶段去重[^\n]*`dyna runtime show 会话管理`[^\n]*「怎么交出 issue」/);
  const orca = read('runtime', 'orca.md');
  assert.match(orca, /派 `todo` 只跳过 `in-progress` \/ `in-review` \/ `blocked`/);
  assert.match(orca, /派 `in-design` 只跳过 `in-design`，派 `triage` 只跳过 `triage`/);
  assert.doesNotMatch(handoff, /`(?:todo|in-design|triage)` (?:只)?跳过/);
  for (const runtime of ['orca-antigravity', 'orca-codex']) {
    const md = read('runtime', `${runtime}.md`);
    for (const label of ['怎么数开着的会话', '怎么交出 issue']) {
      assert.ok(md.split('\n').includes(`- **${label}**：同 \`orca\`。`), `${runtime} inherits ${label}`);
    }
  }
  assert.match(handoff, /统一用 `dyna session open`/);
  assert.match(step, /`todo`、`in-review`、`blocked`、`done` 分组[^\n]*不占位/);
});

test('issue-dispatch: one report and one push of totals; the morning summary reads the last success of the enabled task that calls issue-dispatch and is split by project', () => {
  assert.match(dispatch, /汇报合成一份/);
  assert.match(dispatch, /只发一句合计/);
  const step = dispatch.split('\n').find((l) => /^5\.\s+\*\*早上汇总\*\*/.test(l));
  assert.ok(step, 'step 「早上汇总」');
  assert.match(step, /『定时任务』列出已有任务/);
  assert.match(step, /已启用且 prompt 调起 `idea-loop:issue-dispatch` 的那一条上次成功运行的时刻/);
  assert.match(step, /列表拿不到、没有这样的任务或有多条无法唯一判定，取此刻前 30 分钟/);
  assert.match(morning, /按项目分节/);
  assert.match(morning, /`dyna home dispatch --at=<上一轮的时刻>` 的 `period.start`/);
  assert.ok(!/issues queues/.test(morning), 'the morning summary no longer asks queues for the period');
});

test('the start-up references are gone: issue-dispatch has no start-dispatch.md, setup has no dispatch.md', () => {
  assert.ok(!existsSync(join(pluginRoot, ...dir, 'references', 'start-dispatch.md')), 'issue-dispatch references/start-dispatch.md is deleted');
  assert.ok(!existsSync(join(pluginRoot, 'skills', 'engineering', 'setup', 'references', 'dispatch.md')), 'setup references/dispatch.md is deleted');
});

test('nothing the plugin ships names dispatch-home or start-dispatch', () => {
  const files = [
    ...walk(join(pluginRoot, 'skills')),
    ...walk(join(pluginRoot, 'agents')),
    ...walk(join(pluginRoot, 'runtime')),
    join(pluginRoot, 'README.md'),
  ].filter((f) => /\.(md|json|mjs)$/.test(f));
  const hits = files.filter((f) => /dispatch-home|start-dispatch/.test(readFileSync(f, 'utf8')));
  assert.deepEqual(hits, [], 'no shipped file names dispatch-home or start-dispatch');
});

test('the dispatch session\'s model and effort: the skill front matter pins neither; nothing says the skill pins one', () => {
  const front = dispatchFile.split('\n---\n')[0];
  assert.ok(!/^model:/m.test(front), 'issue-dispatch front matter has no model:');
  assert.ok(!/^effort:/m.test(front), 'issue-dispatch front matter has no effort:');
  for (const [where, text] of Object.entries(places)) {
    assert.ok(!/skill 开头(钉了|的 `model:`)/.test(text) && !/开头钉了 Sonnet/.test(text), `${where} still says the skill pins the model`);
  }
  assert.ok(!/pins Sonnet/.test(readme), 'README no longer says the skill pins Sonnet');
  assert.match(readme.split('\n').find((l) => l.startsWith('| `/idea-loop:issue-dispatch`')), /does not pin a model or effort/);
});

test('the default dispatch settings: README quotes the defaults', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:issue-dispatch`'));
  assert.match(row, /`todo` 1 a round/);
  assert.match(row, /`in-design`/, 'README names the design sessions the dispatch hands out');
  assert.ok(!/3 a round, triage capped/.test(row), 'README no longer quotes the single 3-a-round default');
});

test('setup: no dispatch row in 定时任务, no dispatch item in the hand-back; migrate disables a leftover dispatch-<仓库名> with the old dreaming task', () => {
  const tasks = section(setupSkill, '## 定时任务');
  assert.ok(tasks.includes('`dreaming-home`') && tasks.includes('`triage-<仓库名>`'), 'the other rows stay');
  assert.ok(!/dispatch-home|issue-dispatch|references\/dispatch\.md/.test(setupSkill), 'setup has no dispatch row');
  assert.ok(!/dispatch-home|调度/.test(handback), 'the hand-back has no dispatch item');
  const line = migrate.split('\n').find((l) => l.includes('`dreaming-<仓库名>`') && l.includes('停用'));
  assert.ok(line, 'migrate disables the old dreaming task');
  assert.match(line, /一并停用可能残留的 `dispatch-<仓库名>`/);
  assert.ok(!/dispatch-home|调度自己停/.test(migrate), 'migrate no longer points at the start of the dispatch');
});

test('README: the dispatch row says one round per call from an outside scheduled task, explicit parameters with dyna home dispatch fallback; neither row names dispatch-home', () => {
  const row = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:issue-dispatch`'));
  for (const word of ['`dyna env`', '`~/home/env.json`', '`dyna home dispatch`', '`dyna home projects`', 'min(', 'one round', 'outside scheduled task', '早上汇总', '对账']) assert.ok(row.includes(word), `README dispatch row must mention ${word}`);
  for (const word of ['7,37 * * * *', 'dispatch-<repo name>', 'every 30 minutes']) assert.ok(!row.includes(word), `README dispatch row no longer mentions ${word}`);
  assert.ok(!readme.includes('DISPATCH.md'), 'README no longer mentions DISPATCH.md');
  assert.ok(!/dispatch-home|start-dispatch/.test(readme), 'README names neither dispatch-home nor start-dispatch');
  const setup = readme.split('\n').find((l) => l.startsWith('| `/idea-loop:setup` | Setup'));
  assert.ok(!/references\/dispatch\.md/.test(setup), 'the setup row no longer points at setup\'s dispatch steps');
  assert.ok(!/hourly `dispatch-/.test(setup), 'the setup row no longer creates an hourly per-project task');
});

test('the plugin asks for the dyna that has home projects and home dispatch', () => {
  const range = read('dyna-version');
  assert.match(range, />=0\.0\.([6-9]|\d{2,}) </);
});

test('S2: 仓库名 is the part of `owner/repo` after the slash, used for the title, the same-number test and --repo', () => {
  const premise = dispatch.split('\n').find((l) => /^- 项目取自 `dyna home projects`/.test(l));
  assert.ok(premise, 'the projects line');
  assert.match(premise, /`repo` 是 `owner\/repo`，取斜杠后那段当 `<仓库名>`/);
  assert.ok(!/不含 owner/.test(dispatch), 'the old claim that repo has no owner is gone');
  assert.match(premise, /会话标题/);
  assert.match(premise, /`--repo`/);
});

test('C1: the dispatch skill states the fast-forward constraint as an effect, not a command line', () => {
  assert.ok(!/pull --ff-only/.test(dispatch), 'no pull command in the skill body');
  assert.match(dispatch, /只快进更新/);
});

test('in-design: the dispatch reads several states from one row, counts four states, and hands in-design out first', () => {
  assert.match(dispatch, /`dispatch`（.{0,40}`in-design`.{0,40}）/, 'step 1 reads dispatch as a list that can hold in-design');
  const count = dispatch.split('\n').find((l) => /^2\.\s+\*\*数开着的会话\*\*/.test(l));
  assert.match(count, /triage、in-design、in-progress 各开着几个/);
  const hand = dispatch.split('\n').find((l) => /^4\.\s+\*\*按整台设备交出\*\*/.test(l));
  assert.match(hand, /每个状态各按自己的上限算/, 'each state has its own cap');
  assert.match(hand, /先派 `in-design`/, 'in-design goes first');
  assert.ok(!/一轮只派一种/.test(dispatch), 'the old one-kind-a-round line is gone');
});

test('in-design: the session handed out gets the same prompt as an issue session; the runtime capabilities count it', () => {
  assert.match(dispatch, /todo、in-design 和 triage 一样/);
  const caps = read('runtime', 'capabilities.md');
  assert.match(caps, /triage、in-design、in-progress 各开着几个/);
  assert.match(caps, /时段（`triage`、`in-design` 或 `todo`）/);
});
