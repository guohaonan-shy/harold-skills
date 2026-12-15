/**
 * Tripwire — the UI acceptance before a merge is one stop: the check-acceptance skill defines its three words once
 * (拦 / 建议 / 没做完) next to the table that sorts every kind of finding into them, and leaves `result` to the
 * command; the UI reviewer's definition has the acceptance task and points at the skill instead of writing the
 * walkthrough and archive flows a second time; and no review reference goes back to the retired proposal table.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const skill = read('skills', 'check-acceptance', 'SKILL.md');
const reviewer = read('agents', 'ui-reviewer.md');

function frontmatter(text) {
  const m = text.match(/^---\n([\s\S]*?)\n---\n/);
  assert.ok(m, 'no frontmatter');
  return { head: m[1], body: text.slice(m[0].length) };
}

function section(text, title) {
  const lines = text.split('\n');
  const start = lines.findIndex((l) => l.startsWith(`## ${title}`));
  assert.ok(start >= 0, `no "## ${title}" section`);
  const rest = lines.slice(start + 1);
  const end = rest.findIndex((l) => l.startsWith('## '));
  return rest.slice(0, end < 0 ? undefined : end).join('\n');
}

test('the description only routes: what it is and when to use it, no steps, no command', () => {
  const { head } = frontmatter(skill);
  const description = head.match(/^description: (.*)$/m)[1];
  assert.match(description, /验收/);
  assert.match(description, /时用/);
  assert.doesNotMatch(description, /dyna|result\.json|ui-master|第 \d 步/);
});

test('the body defines each of the three words once, in bold, beside the table that sorts the findings', () => {
  const { body } = frontmatter(skill);
  const words = section(body, '三个词');
  for (const w of ['拦', '建议', '没做完']) {
    const defs = body.match(new RegExp(`^- \\*\\*${w}\\*\\*：`, 'gm')) || [];
    assert.equal(defs.length, 1, `「${w}」 is defined ${defs.length} times; once, as "- **${w}**：…"`);
    assert.match(words, new RegExp(`^- \\*\\*${w}\\*\\*：`, 'm'), `「${w}」 is not defined in 三个词`);
  }
  for (const kind of ['走不通', '跟定稿对不上', '归档没过']) {
    assert.match(words, new RegExp(`\\| 拦：${kind} \\|`), `the table has no row sorting into 拦：${kind}`);
  }
  assert.match(words, /\| 建议 \|/);
  assert.match(words, /\| 没做完 \|/);
});

test('the result is computed by the command at the end of the steps, never filled by the agent', () => {
  const { body } = frontmatter(skill);
  const steps = section(body, '步骤');
  const last = steps.trim().split('\n').filter((l) => /^\d+\. /.test(l)).pop();
  assert.match(last, /dyna design acceptance result /, 'the last step does not run the command that computes result');
  assert.match(body, /`result` 不填/);
  assert.doesNotMatch(body, /`result` 写 `(pass|fail|incomplete|skipped)`/, 'the skill tells the agent to fill result');
});

test('taste advice never blocks: the critic\'s opinions and its failure both go to advice, not notRun', () => {
  const { body } = frontmatter(skill);
  assert.match(body, /design-studio:ui-master/);
  assert.match(body, /这次没看成审美[^\n]*不进 `notRun`/);
  assert.match(body, /分数不写进结果/);
});

test('the reviewer has the acceptance task: calls the skill, starts the critic itself, hands back only the verdict and the path', () => {
  const task = section(reviewer, '验收');
  assert.match(task, /调 `design-studio:check-acceptance`/);
  assert.match(task, /自己起 `design-studio:ui-master`/);
  assert.match(task, /只有一句结论和 `result\.json` 的路径/);
  for (const old of ['每轮走查模式', '归档模式']) {
    assert.doesNotMatch(reviewer, new RegExp(`^## ${old}`, 'm'), `the definition still writes the ${old} flow; it lives in check-acceptance`);
  }
  for (const step of ['拿清单', '对画面', '漏掉的']) {
    assert.doesNotMatch(reviewer, new RegExp(`^\\d+\\. \\*\\*${step}`, 'm'), `step 「${step}」 is written in the definition and in the skill`);
  }
});

test('the reviewer\'s result shape carries the three new fields of an acceptance', () => {
  assert.match(reviewer, /"kind": "走不通 \| 跟定稿对不上 \| 归档没过/);
  assert.match(reviewer, /"advice":/);
  assert.match(reviewer, /"sweep":/);
});

test('the sweep line is filled by the result command from the sweep record, not by the reviewer', () => {
  const step = skill.split('\n').find((l) => /\*\*定结论\*\*/.test(l)) ?? '';
  assert.match(step, /`sweep`[^。]*由命令[^。]*清扫记录/, 'the conclusion step does not say the command fills `sweep` from the sweep record');
  assert.doesNotMatch(skill, /`sweep` 写 `null`/, 'the reviewer is still told to write `sweep` itself');
  assert.doesNotMatch(reviewer, /`advice`、`sweep` 只在验收里写/, 'the definition still has the reviewer write `sweep`');
});

test('no review reference goes back to the retired proposal table (the old reconciler\'s name is red everywhere in this plugin by the decoupling test at the repository root)', () => {
  const refs = readdirSync(join(pluginRoot, 'skills', 'design-archive', 'references')).filter((f) => f.startsWith('review-'));
  const docs = [['agents/ui-reviewer.md', reviewer], ['skills/check-acceptance/SKILL.md', skill], ...refs.map((f) => [`references/${f}`, read('skills', 'design-archive', 'references', f)])];
  const hits = docs.flatMap(([name, text]) => text.split('\n').map((l, i) => [name, i + 1, l]).filter(([, , l]) => /提议表/.test(l)));
  assert.deepEqual(hits.map(([n, i, l]) => `${n}:${i} ${l.trim().slice(0, 80)}`), []);
});

test('the light track is one pointer in the body, read only when there is no frozen page', () => {
  const { body } = frontmatter(skill);
  const pointers = body.split('\n').filter((l) => /references\/light-track\.md/.test(l));
  assert.equal(pointers.length, 1, 'the body points at the light reference once');
  assert.match(pointers[0], /没有整页定稿时读/);
  assert.doesNotMatch(body, /轻档验收还没有做法/, 'the light track still reports 没做完 for having no method');
  for (const said of ['shotAnchor', 'humanChanged', ' refs ']) {
    assert.doesNotMatch(body, new RegExp(said), `the light track's ${said.trim()} is written in the body; it belongs in the reference`);
  }
});

test('light reference: only the picked parts can be 跟定稿对不上, a part that cannot be found is 没做完 in notRun', () => {
  const light = read('skills', 'check-acceptance', 'references', 'light-track.md');
  assert.match(light, /零件以外[^\n]*不进 `findings`/);
  assert.match(light, /`kind` 写 `跟定稿对不上`。这是轻档 `findings` 里唯一会出现的「跟定稿对不上」/);
  assert.match(light, /\*\*零件在页面里认不出来\*\*[^\n]*`coverage\.notRun`[^\n]*不进 `findings`/);
  assert.match(light, /query <项目目录> refs/);
  assert.match(light, /电脑宽和手机宽各看一遍/);
  assert.match(light, /另一端不比/);
});
