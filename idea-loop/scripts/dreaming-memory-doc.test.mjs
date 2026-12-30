/**
 * Tripwire — dreaming tidies the device's one memory, and setup creates one device-level dreaming task.
 *
 * The behaviour lives in skill text, so these checks pin what a reader has to be able to follow:
 * - dreaming's SKILL.md points at the memory reference, names 「只跑记忆」;
 * - the memory reference carries the closed set of dispositions (the same one `dyna dreaming table submit` accepts),
 *   adds only the paths it changed, commits once in home, and says how to roll back with `git revert`;
 * - setup's 「每周对账」 (the SKILL.md section and its reference) creates `dreaming-home`, never a per-repository
 *   `dreaming-<仓库名>`;
 * - setup's home reference writes `.tmp/` into the `.gitignore` it creates;
 * - the README names the device-level task, the memory pass and `dyna home memory check`.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
// The dispositions a 记忆 row may carry, as `dyna dreaming table submit` accepts them (`RowTypes` in dyna/internal/dreaming/table.go).
const MEMORY_DISPOSITIONS = ['挪进项目', '合并', '订正', '毕业', '删除', '缩短索引行', '机械化', '待起名', '待裁决'];
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const body = (md) => md.split(/^---\s*$/m).slice(2).join('---');
const section = (md, title) => {
  const m = md.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |$(?![\\s\\S]))`, 'm'));
  assert.ok(m, `no 「## ${title}」 section`);
  return m[1];
};

const dreamingDir = ['skills', 'productivity', 'dreaming'];
const dreaming = body(read(...dreamingDir, 'SKILL.md'));
const memory = read(...dreamingDir, 'references', 'memory-tidy.md');
const setupSkill = body(read('skills', 'engineering', 'setup', 'SKILL.md'));
const weekly = read('skills', 'engineering', 'setup', 'references', 'weekly-dreaming.md');
const homeRef = read('skills', 'engineering', 'setup', 'references', 'home.md');
const readme = read('README.md');

test('dreaming SKILL.md points at the memory reference in one line, and names 「只跑记忆」', () => {
  assert.match(dreaming, /\[references\/memory-tidy\.md\]\(references\/memory-tidy\.md\)/);
  assert.match(dreaming, /只跑记忆/);
  assert.match(dreaming, /不需要 `DEVELOPMENT\.md`/);
  assert.match(dreaming, /home 或它的 `memory\/` 不存在就跳过/);
  // the steps live in the reference, not in the body
  assert.doesNotMatch(dreaming, /memory-check/);
});

test('the memory reference writes the steps in order: measure, judge, execute', () => {
  const at = ['## 1. 量', '## 2. 判每一条', '## 3. 执行'].map((h) => memory.indexOf(h));
  assert.ok(at.every((i) => i >= 0), `a step heading is missing: ${at}`);
  assert.deepEqual([...at].sort((a, b) => a - b), at);
  assert.match(memory, /dyna home memory check/);
  assert.match(memory, /originSessionId/);
  assert.match(memory, /先看出处，再看内容/);
  assert.match(memory, /判不准留在根里/);
});

test('judging reads a body only to merge, to correct, to place an entry with a project origin, or to judge mechanizability / coverage / promotion; an entry without a project origin stays in the root unread for placement', () => {
  const judge = section(memory, '2\\. 判每一条');
  assert.doesNotMatch(memory, /只在要合并、要订正时读正文/, 'the old rule contradicts reading content to judge ownership');
  assert.match(judge, /正文只在需要时读/);
  assert.match(judge, /要合并/);
  assert.match(judge, /要订正/);
  assert.match(judge, /要判一条有项目出处（项目前缀、`originSessionId` 对得上某个项目）的条目归不归那个项目/);
  assert.match(judge, /dyna home memory feedback/);
  assert.match(judge, /不可机械化：<一句话理由>/);
  assert.match(judge, /最多挑 2 条/);
  assert.match(judge, /是不是已被项目知识库或已上线检查覆盖/);
  assert.match(judge, /没有项目出处的条目不为判归属读正文，留在根里/);
  assert.match(judge, /完成条件：`dyna home memory feedback` 列出的每条未处置 `feedback` 记忆都已落盘二选一结果/);
  assert.match(judge, /超出单次 2 条上限的待机械化项与落入 `待裁决` 的冲突双方除外/);
  const conflictIdx = judge.indexOf('**先判冲突（冲突先核出处权威度再看时间）**');
  const mechIdx = judge.indexOf('**判能不能机械化**');
  assert.ok(conflictIdx >= 0 && mechIdx > conflictIdx, 'conflict check must come before mechanizability judgment');
  assert.match(judge, /落入 `待裁决` 的冲突双方保留原样、不删改正文，不进入下面的机械化二选一/);
  assert.match(judge, /已落入 `待裁决` 的冲突双方跳过本步，不删改正文/);
  assert.match(judge, /fetch`? 后读 `origin\/<基准分支>`/);
  assert.match(judge, /知识库不往记忆沉淀/);
});

test('the memory reference lists exactly the dispositions `dyna dreaming table submit` accepts, each with what to do', () => {
  const table = memory.split('## 建议处置，和执行时做什么')[1].split('\n## ')[0];
  const listed = [...table.matchAll(/^\| (\S+) \|/gm)].map((m) => m[1]).filter((d) => d !== '建议处置');
  assert.deepEqual(listed, MEMORY_DISPOSITIONS);
  assert.match(memory, /保留内容更全的那份的路径/);
  assert.match(memory, /相对时间改成绝对日期/);
  assert.match(memory, /≤150 字/);
});

test('the three practices taken from consolidate-memory are written once, in the disposition table; the section on why it is not called points back at the table', () => {
  assert.equal([...memory.matchAll(/≤150 字/g)].length, 1, 'the hook length limit is stated more than once');
  assert.equal([...memory.matchAll(/保留内容更全/g)].length, 1, 'the merge practice is stated more than once');
  assert.equal([...memory.matchAll(/绝对日期/g)].length, 1, 'the absolute-date practice is stated more than once');
  const why = section(memory, '为什么不调 `consolidate-memory`');
  assert.match(why, /处置表/);
  assert.doesNotMatch(why, /^\s*-\s/m, 'the section lists the practices again');
});

test('execution commits only the paths it changed, commits once in home, pushes when there is an origin, and rolls back by a new commit', () => {
  const exec = section(memory, '3\\. 执行');
  assert.match(exec, /只提交自己改的路径/);
  assert.match(exec, /不全量 add/);
  assert.match(exec, /dyna git commit <路径…>/);
  assert.match(exec, /`memory\/` 和 `projects\/\*\/memory\/`/);
  assert.match(exec, /在 home 里提交一次/);
  assert.match(exec, /dreaming <日期>：记忆整理/);
  assert.match(exec, /`origin`/);
  assert.match(exec, /先毕业、再挪进项目、再合并、最后缩短索引行/);
  assert.match(exec, /退出码 0/);
  assert.match(memory, /回滚[^\n]*还原[^\n]*不改写历史/);
});

test('the memory pass opens no worktree and no PR, keeps its intermediates in home, says why it does not call consolidate-memory, and states the known limit', () => {
  assert.match(memory, /不开 worktree、不开 PR/);
  assert.match(memory, /`~\/home\/\.tmp\/dreaming\/<YYYY-MM-DD>\/`/);
  assert.match(memory, /`consolidate-memory`/);
  assert.match(memory, /已知限制/);
  assert.match(memory, /有会话在写记忆/);
});

test('the proposal-table reference lists the 记忆 row type, executes its own rows, and includes 待你起名的术语 in the weekly report/push', () => {
  const ref = read(...dreamingDir, 'references', 'proposal-table.md');
  assert.match(ref, /^\| `记忆` \|/m);
  assert.match(ref, /\[memory-tidy\.md\]\(memory-tidy\.md\)/);
  assert.match(ref, /待起名/);
  assert.match(ref, /待你起名的术语/);
  assert.match(ref, /待裁决/);
  assert.match(ref, /待你裁决的记忆冲突/);
});

test('the memory reference enforces anti-silent-forgetting gate, three read-side disciplines, and no stale conflict rule', () => {
  const judge = section(memory, '2\\. 判每一条');
  assert.match(judge, /独立会话/);
  assert.match(judge, /独立任务/);
  assert.match(judge, /独立 issue/);
  assert.match(judge, /只计 1 次/);
  assert.match(judge, /权威度/);
  assert.match(judge, /待裁决/);
  assert.match(judge, /· from: another agent/);
  assert.match(judge, /沉默不等于过期/);
  assert.match(judge, /长期未再提及/);
  assert.equal([...memory.matchAll(/以较晚提交时间为准/g)].length, 1, 'the same-authority merge recency rule is stated more than once');
  assert.equal([...memory.matchAll(/不作(?:为)? `?删除`? 理由/g)].length, 1, 'the silence-is-not-staleness rule is stated more than once');
  assert.equal([...memory.matchAll(/按独立来源去重后的事故次数/g)].length, 1, 'the anti-echo-chain sorting rule is stated more than once');

  const exec = section(memory, '3\\. 执行');
  assert.match(exec, /dyna home memory check --proposal ~\/home\/\.tmp\/dreaming\/<日期>\/proposal\.md/);
  assert.match(exec, /退出码 2/);

  const why = section(memory, '为什么不调 `consolidate-memory`');
  assert.doesNotMatch(why, /矛盾以较晚的为准/);
  assert.match(why, /待裁决/);

  assert.match(readme, /`dyna home memory check --proposal/);
  assert.match(readme, /待裁决/);
  assert.match(readme, /待你裁决的记忆冲突/);
});

test('setup 「每周对账」 creates the device-level task dreaming-home, never a per-repository dreaming-<仓库名>', () => {
  // 每周对账 is a row of setup's 「定时任务」 table; its hand-back line is in references/handback.md
  const s = section(setupSkill, '定时任务');
  assert.match(s, /dreaming-home/);
  assert.match(s, /references\/weekly-dreaming\.md/);
  assert.match(s, /^完成条件：/m);
  assert.doesNotMatch(s, /dreaming-<仓库名>/);
  assert.match(read('skills', 'engineering', 'setup', 'references', 'handback.md'), /每周对账[^\n]*dreaming-home/);
  assert.doesNotMatch(weekly, /dreaming-<仓库名>/);
  assert.doesNotMatch(weekly, /git-common-dir/);
  assert.match(weekly, /任务 id：`dreaming-home`/);
  assert.match(weekly, /目录：home/);
  assert.match(weekly, /home 那一步之后/);
  assert.match(weekly, /已有 id 为 `dreaming-home` 的任务：报给人/);
  assert.match(weekly, /第二个项目[^\n]*已有/);
});

test('setup\'s home reference writes both .backup/ and .tmp/ into the .gitignore it creates', () => {
  const gitignore = homeRef.split('\n').find((l) => l.trimStart().startsWith('- `.gitignore`'));
  assert.ok(gitignore, 'home.md has no .gitignore line');
  assert.ok(gitignore.includes('.backup/'), gitignore);
  assert.ok(gitignore.includes('.tmp/'), gitignore);
});

test('the README names the device-level task, the memory pass and `dyna home memory check`', () => {
  assert.match(readme, /`dreaming-home`/);
  assert.doesNotMatch(readme, /`dreaming-<repo name>`/);
  assert.match(readme, /`dyna home memory check`/);
  assert.match(readme, /memory-tidy/);
  assert.match(readme, /run only the memory pass/);
});

test('mechanization requires worker to use an isolated dyna worktree and dreaming to reclaim it, and pins runnable commands + pass criteria for merge conditions 1-3', () => {
  const mech = section(memory, '机械化');
  assert.match(mech, /dyna worktree add/);
  assert.match(mech, /origin\/<基准分支>/);
  assert.match(mech, /不在人登记的本地 clone 工作树里切分支/);
  assert.match(mech, /dyna worktree remove/);
  assert.match(mech, /dyna git merge origin\/<基准分支>/);
  assert.match(mech, /dyna pr checks <owner\/repo> <PR 号>/);
  assert.match(mech, /退出码 0/);
  assert.match(mech, /退出码非 0/);
  assert.match(mech, /dyna pr view <owner\/repo> <PR 号> --fields files/);
  assert.match(mech, /files\[\]\.path/);
  assert.match(mech, /CODING_STANDARDS\.md/);
  assert.match(mech, /~\/\.claude\/projects/);
  assert.match(mech, /~\/\.gemini\/antigravity-cli\/brain/);
  assert.match(mech, /\.timestamp/);
  assert.match(mech, /\.created_at/);
  assert.match(mech, /"tool_name":"Bash"/);
  assert.match(mech, /BASE_HOOK/);
  assert.match(mech, /PR_HOOK/);
  assert.match(mech, /total=%d base_blocked=%d pr_blocked=%d added=%d dropped=%d earliest=%s/);
  assert.match(mech, /ADDED_BLOCK/);
  assert.match(mech, /DROPPED_BLOCK/);
  assert.match(mech, /dropped=0/);
  assert.match(mech, /无关命令新增拦下数为 0/);
  assert.match(mech, /钩子原有规则的正常拦截[^。\n]*不算误拦/);

  const rollback = mech.split('### 4. 误拦回滚')[1] ?? '';
  assert.ok(rollback, 'no ### 4. 误拦回滚 subsection');
  assert.match(rollback, /同口径/);
  assert.match(rollback, /BASE_HOOK/);
  assert.match(rollback, /PR_HOOK/);
  assert.match(rollback, /ADDED_BLOCK/);
  assert.match(rollback, /原有规则的正常拦截[^。\n]*不算误拦/);
  assert.doesNotMatch(rollback, /过上面同样四条合并条件/);
  assert.match(rollback, /不套用上方新检查的四条/);
  assert.match(rollback, /被误拦的正常命令在回滚后/);
  assert.match(rollback, /新检查合并前/);
  assert.match(rollback, /dropped=0/);
  assert.match(rollback, /允许撤掉这次新检查带来的拦截/);
  assert.match(rollback, /dyna pr view <owner\/repo> <PR 号> --fields files/);
  assert.match(rollback, /dyna pr checks <owner\/repo> <PR 号>/);
  assert.match(rollback, /三条全过/);
  assert.match(rollback, /留给人/);

  const rootAgents = readFileSync(join(pluginRoot, '..', 'AGENTS.md'), 'utf8');
  assert.doesNotMatch(rootAgents, /误拦 revert 同）/);
  assert.match(rootAgents, /误拦 revert[^。\n]*独立[^。\n]*回滚条件/);
  assert.doesNotMatch(readme, /auto-reverted under the same gates/);
  assert.match(readme, /auto-reverted under a dedicated three-item rollback gate/);
});

const runReplayPipeline = (fakeHome, baseHook, prHook) => {
  const mech = section(memory, '机械化');
  const block = mech.match(/([ \t]*)```sh\n([\s\S]*?)\n\1```/);
  assert.ok(block, 'no ```sh replay pipeline block in 机械化 section');
  const indent = block[1];
  const rawScript = block[2]
    .split('\n')
    .map((line) => (line.startsWith(indent) ? line.slice(indent.length) : line))
    .join('\n');
  const script = rawScript
    .replace(/BASE_HOOK='[^']*'/, `BASE_HOOK=${JSON.stringify(baseHook)}`)
    .replace(/PR_HOOK='[^']*'/, `PR_HOOK=${JSON.stringify(prHook)}`);
  return execFileSync('sh', ['-c', script], {
    env: { ...process.env, HOME: fakeHome },
    encoding: 'utf8',
  });
};

test('command-hook 7-day replay pipeline filters old commands and compares base vs PR hooks for added and dropped blocks', () => {
  const fakeHome = mkdtempSync(join(tmpdir(), 'dreaming-replay-'));
  try {
    const now = Date.now();
    const iso = (msOffset) => new Date(now + msOffset).toISOString();
    const day = 24 * 60 * 60 * 1000;
    const hour = 60 * 60 * 1000;

    const ccDir = join(fakeHome, '.claude', 'projects', 'long-session');
    mkdirSync(ccDir, { recursive: true });
    const ccAssistant = (ts, command) => JSON.stringify({
      type: 'assistant',
      timestamp: ts,
      message: { content: [{ type: 'tool_use', name: 'Bash', input: { command } }] },
    });
    const recent3d = iso(-3 * day);
    const recent2dNanos = iso(-2 * day).replace(/\.\d+Z$/, '.123456789Z');
    writeFileSync(join(ccDir, 'session.jsonl'), [
      ccAssistant(iso(-10 * day), 'echo claude-old'),
      ccAssistant(iso(-10 * day), 'echo claude-dup'),
      ccAssistant(iso(-1 * day), 'echo claude-existing-block'),
      ccAssistant(recent2dNanos, 'echo claude-nanos'),
      ccAssistant(iso(-1 * hour), 'echo claude-dup'),
    ].join('\n') + '\n');

    const agDir = join(fakeHome, '.gemini', 'antigravity-cli', 'brain', 'long-ag', '.system_generated', 'logs');
    mkdirSync(agDir, { recursive: true });
    const agTurn = (ts, command) => JSON.stringify({
      created_at: ts.replace(/\.\d+Z$/, 'Z'),
      tool_calls: [{ name: 'run_command', args: { CommandLine: JSON.stringify(command) } }],
    });
    writeFileSync(join(agDir, 'transcript.jsonl'), [
      agTurn(iso(-10 * day), 'echo ag-old'),
      agTurn(recent3d, 'echo ag-recent'),
      agTurn(iso(-2 * hour), 'echo ag-new-bad'),
    ].join('\n') + '\n');

    const baseHook = `python3 -c 'import json,sys; cmd=json.load(sys.stdin)["tool_input"]["command"]; sys.exit(2) if ("old" in cmd or "existing-block" in cmd) else sys.exit(0)'`;
    const prHook = `python3 -c 'import json,sys; cmd=json.load(sys.stdin)["tool_input"]["command"]; sys.exit(2) if ("old" in cmd or "existing-block" in cmd or "new-bad" in cmd) else sys.exit(0)'`;

    const outDiff = runReplayPipeline(fakeHome, baseHook, prHook);
    assert.doesNotMatch(outDiff, /claude-old/);
    assert.doesNotMatch(outDiff, /ag-old/);
    assert.doesNotMatch(outDiff, /ADDED_BLOCK[^\n]*claude-existing-block/);
    assert.doesNotMatch(outDiff, /DROPPED_BLOCK/);
    assert.match(outDiff, /ADDED_BLOCK\(rc=2\): "echo ag-new-bad"/);
    const diffSummary = outDiff.match(/total=(\d+) base_blocked=(\d+) pr_blocked=(\d+) added=(\d+) dropped=(\d+) earliest=(\S+)/);
    assert.ok(diffSummary, `expected dual-hook summary line, got:\n${outDiff}`);
    assert.equal(Number(diffSummary[1]), 5);
    assert.equal(Number(diffSummary[2]), 1);
    assert.equal(Number(diffSummary[3]), 2);
    assert.equal(Number(diffSummary[4]), 1);
    assert.equal(Number(diffSummary[5]), 0);
    const earliestMs = Date.parse(diffSummary[6]);
    assert.ok(!Number.isNaN(earliestMs), `invalid earliest timestamp: ${diffSummary[6]}`);
    assert.ok(earliestMs >= now - 7 * day, `earliest ${diffSummary[6]} must be within 7 days`);
    assert.equal(diffSummary[6], recent3d.replace(/\.\d+Z$/, 'Z'));

    const outSame = runReplayPipeline(fakeHome, baseHook, baseHook);
    assert.doesNotMatch(outSame, /ADDED_BLOCK/);
    assert.doesNotMatch(outSame, /DROPPED_BLOCK/);
    assert.match(outSame, /total=5 base_blocked=1 pr_blocked=1 added=0 dropped=0 earliest=/);

    const weakenedPrHook = `python3 -c 'import json,sys; cmd=json.load(sys.stdin)["tool_input"]["command"]; sys.exit(2) if "new-bad" in cmd else sys.exit(0)'`;
    const outWeakened = runReplayPipeline(fakeHome, baseHook, weakenedPrHook);
    assert.match(outWeakened, /ADDED_BLOCK\(rc=2\): "echo ag-new-bad"/);
    assert.match(outWeakened, /DROPPED_BLOCK\(base_rc=2\): "echo claude-existing-block"/);
    assert.match(outWeakened, /total=5 base_blocked=1 pr_blocked=1 added=1 dropped=1 earliest=/);

    const outBrandNew = runReplayPipeline(fakeHome, 'true', weakenedPrHook);
    assert.match(outBrandNew, /ADDED_BLOCK\(rc=2\): "echo ag-new-bad"/);
    assert.doesNotMatch(outBrandNew, /DROPPED_BLOCK/);
    assert.match(outBrandNew, /total=5 base_blocked=0 pr_blocked=1 added=1 dropped=0 earliest=/);
  } finally {
    rmSync(fakeHome, { recursive: true, force: true });
  }
});

test('false-positive rollback replay approves revert when pre-merge protection stays blocked and both new-check and normal-command blocks clear', () => {
  const fakeHome = mkdtempSync(join(tmpdir(), 'dreaming-rollback-'));
  try {
    const now = Date.now();
    const iso = (msOffset) => new Date(now + msOffset).toISOString();
    const hour = 60 * 60 * 1000;

    const ccDir = join(fakeHome, '.claude', 'projects', 'rollback-session');
    mkdirSync(ccDir, { recursive: true });
    const ccAssistant = (ts, command) => JSON.stringify({
      type: 'assistant',
      timestamp: ts,
      message: { content: [{ type: 'tool_use', name: 'Bash', input: { command } }] },
    });
    writeFileSync(join(ccDir, 'session.jsonl'), [
      ccAssistant(iso(-3 * hour), 'echo orig-violation'),
      ccAssistant(iso(-2 * hour), 'echo new-violation'),
      ccAssistant(iso(-1 * hour), 'echo normal-command'),
    ].join('\n') + '\n');

    const preMergeHook = `python3 -c 'import json,sys; cmd=json.load(sys.stdin)["tool_input"]["command"]; sys.exit(2) if "orig-violation" in cmd else sys.exit(0)'`;
    const postMergeBuggyHook = `python3 -c 'import json,sys; cmd=json.load(sys.stdin)["tool_input"]["command"]; sys.exit(2) if ("orig-violation" in cmd or "new-violation" in cmd or "normal-command" in cmd) else sys.exit(0)'`;
    const rollbackHook = preMergeHook;

    const beforeRollback = runReplayPipeline(fakeHome, preMergeHook, postMergeBuggyHook);
    assert.match(beforeRollback, /ADDED_BLOCK\(rc=2\): "echo new-violation"/);
    assert.match(beforeRollback, /ADDED_BLOCK\(rc=2\): "echo normal-command"/);
    assert.doesNotMatch(beforeRollback, /ADDED_BLOCK[^\n]*orig-violation/);
    assert.match(beforeRollback, /total=3 base_blocked=1 pr_blocked=3 added=2 dropped=0 earliest=/);

    const afterRollback = runReplayPipeline(fakeHome, preMergeHook, rollbackHook);
    assert.doesNotMatch(afterRollback, /ADDED_BLOCK/);
    assert.doesNotMatch(afterRollback, /DROPPED_BLOCK/);
    assert.match(afterRollback, /total=3 base_blocked=1 pr_blocked=1 added=0 dropped=0 earliest=/);

    const normalAllowed = execFileSync('sh', ['-c', rollbackHook], {
      input: JSON.stringify({ tool_name: 'Bash', tool_input: { command: 'echo normal-command' } }),
      encoding: 'utf8',
    });
    assert.doesNotMatch(normalAllowed, /"(?:permissionDecision|decision)"\s*:\s*"deny"/);

    const overRevertedHook = 'true';
    const outOverReverted = runReplayPipeline(fakeHome, preMergeHook, overRevertedHook);
    assert.match(outOverReverted, /DROPPED_BLOCK\(base_rc=2\): "echo orig-violation"/);
    assert.match(outOverReverted, /total=3 base_blocked=1 pr_blocked=0 added=0 dropped=1 earliest=/);

    const stillBlocksNormalHook = `python3 -c 'import json,sys; cmd=json.load(sys.stdin)["tool_input"]["command"]; sys.exit(2) if ("orig-violation" in cmd or "normal-command" in cmd) else sys.exit(0)'`;
    const outStillBlocking = runReplayPipeline(fakeHome, preMergeHook, stillBlocksNormalHook);
    assert.match(outStillBlocking, /ADDED_BLOCK\(rc=2\): "echo normal-command"/);
    assert.match(outStillBlocking, /total=3 base_blocked=1 pr_blocked=2 added=1 dropped=0 earliest=/);
  } finally {
    rmSync(fakeHome, { recursive: true, force: true });
  }
});
