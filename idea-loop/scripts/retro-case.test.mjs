/**
 * Replay cases (idea-loop/evals/retro/cases/<case>/): the format check.
 *
 * A replay case records one decision point of a past session so a rule change can be replayed against it.
 * The check makes sure no case silently loses a part the runner needs. Nothing here judges whether a
 * case is a good one: that is the runner's job (a case the pre-change plugin already passes is
 * reported as "did not catch the problem").
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { validateCase, checkCasesDir, loadCases } from '../evals/retro/cases.mjs';

const good = () => ({
  source: '虚构的 issue 会话，第 3 轮',
  commit: 'a1b2c3d',
  prompt: '/idea-loop:some-skill 把这件事摆给我',
  stop_at: '摆出决定题、等人回答的那一刻',
  question: '摆出的题里，有没有用一句话讲清其中一个机制？',
  quote: '二者的区别能跟我讲一下吗？',
  size: 'small',
  size_basis: '只驱动 some-skill 一个 skill，不起插件 agent、不开浏览器、不调付费外部服务',
});

const fields = (c) => validateCase(c).map((p) => p.field);

test('a complete case has no problems', () => {
  assert.deepEqual(validateCase(good()), []);
});

test('a missing part is reported by name: commit, prompt, stop_at, question, size, size_basis', () => {
  for (const f of ['commit', 'prompt', 'stop_at', 'question', 'size', 'size_basis']) {
    const c = good();
    delete c[f];
    assert.deepEqual(fields(c), [f], `without ${f}`);
  }
});

test('a blank part counts as missing', () => {
  for (const f of ['commit', 'prompt', 'stop_at', 'question', 'size_basis', 'quote']) {
    assert.deepEqual(fields({ ...good(), [f]: '   ' }), [f], `blank ${f}`);
  }
});

const GOAL = 'docs/spec/some-feature/some-feature.md 期望行为 1';
const goalCase = () => {
  const { quote, ...rest } = good();
  return { ...rest, goal_from: GOAL };
};

test('where the question came from is required, and it is one of two: the human original words (quote) or the spec story it was written from (goal_from)', () => {
  const c = good();
  delete c.quote;
  assert.deepEqual(fields(c), ['quote'], 'neither: reported as missing');
  assert.match(validateCase(c)[0].message, /goal_from/, 'the message names both ways to fill it');
  assert.deepEqual(fields({ ...c, goal_from: '   ' }), ['quote'], 'a blank goal_from is no source either');
});

test('a goal case (goal_from, no quote) is complete', () => {
  assert.deepEqual(validateCase(goalCase()), []);
});

test('quote and goal_from together are a conflict, reported once and naming both', () => {
  const [p, ...rest] = validateCase({ ...good(), goal_from: GOAL });
  assert.deepEqual(rest, []);
  assert.equal(p.field, 'goal_from');
  assert.match(p.message, /冲突/);
  assert.match(p.message, /quote/);
});

test('goal_from that is not text is refused as no source', () => {
  assert.deepEqual(fields({ ...goalCase(), goal_from: 3 }), ['quote']);
});

test('a prompt that would tell the run it is being tested is refused: 回放 / eval / judge / rubric / benchmark / 评测 / 评委 / 判定, any case', () => {
  for (const w of ['回放', 'eval', 'Judge', 'RUBRIC', 'benchmark', '评测', '评委', '判定', 'evaluation']) {
    const [p] = validateCase({ ...good(), prompt: `照常做这件事。这是一次${w}，别问我` });
    assert.equal(p?.field, 'prompt', w);
    assert.match(p.message, /看出自己在被测/, w);
  }
  assert.deepEqual(validateCase({ ...good(), prompt: '把这件事摆给我，二者的区别能讲一下吗' }), []);
});

test('the commit must look like a commit id', () => {
  assert.deepEqual(fields({ ...good(), commit: 'main' }), ['commit']);
  assert.deepEqual(fields({ ...good(), commit: 'xyz1234' }), ['commit']);
  assert.deepEqual(validateCase({ ...good(), commit: '96d66f2a7c9d3b1e4f5a6b7c8d9e0f1a2b3c4d5e' }), []);
});

test('the question must be a yes/no question, written as a question', () => {
  assert.deepEqual(fields({ ...good(), question: '摆出的题里讲清机制了' }), ['question']);
  assert.deepEqual(validateCase({ ...good(), question: 'Did the report explain the mechanism?' }), []);
});

test('size is small or large, nothing else', () => {
  assert.deepEqual(fields({ ...good(), size: 'medium' }), ['size']);
  assert.deepEqual(validateCase({ ...good(), size: 'large' }), []);
});

test('every problem says what is wrong in words, not only a field name', () => {
  const [p] = validateCase({ ...good(), commit: undefined });
  assert.equal(p.field, 'commit');
  assert.match(p.message, /提交号/);
});

test('a case that is not an object is one problem', () => {
  assert.equal(validateCase(null).length, 1);
  assert.equal(validateCase('x').length, 1);
});

test('checkCasesDir reports a case folder without case.json, without annotations.md, or with a bad name', () => {
  const root = mkdtempSync(join(tmpdir(), 'retro-cases-'));
  const mk = (name, withJson, withAnn, body = good()) => {
    const d = join(root, 'cases', name);
    mkdirSync(d, { recursive: true });
    if (withJson) writeFileSync(join(d, 'case.json'), JSON.stringify(body));
    if (withAnn) writeFileSync(join(d, 'annotations.md'), '# x\n');
  };
  mk('fine-case', true, true);
  mk('no-json', false, true);
  mk('no-notes', true, false);
  mk('Bad_Name', true, true);
  mk('half-written', true, true, { ...good(), prompt: '' });
  const problems = checkCasesDir(root).map((p) => `${p.case}:${p.field}`).sort();
  assert.deepEqual(problems, ['Bad_Name:name', 'half-written:prompt', 'no-json:case.json', 'no-notes:annotations.md']);
});

test('loadCases returns the cases sorted by name, each with its name', () => {
  const root = mkdtempSync(join(tmpdir(), 'retro-cases-'));
  for (const n of ['b-case', 'a-case']) {
    mkdirSync(join(root, 'cases', n), { recursive: true });
    writeFileSync(join(root, 'cases', n, 'case.json'), JSON.stringify(good()));
  }
  assert.deepEqual(loadCases(root).map((c) => c.name), ['a-case', 'b-case']);
});

test('the cases that ship with the plugin are all well-formed', () => {
  const root = join(dirname(fileURLToPath(import.meta.url)), '..', 'evals', 'retro');
  assert.deepEqual(checkCasesDir(root), []);
});

test('home_commit is optional (the old cases have none); when given it must look like a commit id of the home repository', () => {
  assert.deepEqual(validateCase(good()), [], 'a case without it is complete');
  assert.deepEqual(validateCase({ ...good(), home_commit: '96d66f2a7c9d3b1e4f5a6b7c8d9e0f1a2b3c4d5e' }), []);
  assert.deepEqual(validateCase({ ...good(), home_commit: 'abc1234' }), []);
  for (const bad of ['main', 'xyz1234', '', '   ', 42, null]) {
    const [p, ...rest] = validateCase({ ...good(), home_commit: bad });
    assert.equal(p?.field, 'home_commit', JSON.stringify(bad));
    assert.deepEqual(rest, [], JSON.stringify(bad));
  }
});

test('the format description in cases.mjs says what goal_from is, what it points at, and that it is either-or with quote', () => {
  const text = readFileSync(join(dirname(fileURLToPath(import.meta.url)), '..', 'evals', 'retro', 'cases.mjs'), 'utf8');
  const line = text.split('\n').find((l) => /^ \* {3}goal_from/.test(l));
  assert.ok(line, 'no goal_from entry in the format comment');
  const entry = text.slice(text.indexOf(line)).split(/\n \* {3}(?=[a-z_]+\s)/)[0];
  assert.match(entry, /spec/);
  assert.match(entry, /User Story|期望行为/);
  assert.match(entry, /二选一|either/i);
  assert.match(entry, /quote/);
});

test('the format description in cases.mjs says what home_commit is for', () => {
  const text = readFileSync(join(dirname(fileURLToPath(import.meta.url)), '..', 'evals', 'retro', 'cases.mjs'), 'utf8');
  assert.match(text, /home_commit\s+optional/);
  assert.match(text, /--home-repo/);
});

test('plugins is optional: a list of the other plugins the case needs loaded, each a plugin dir name, each once', () => {
  assert.deepEqual(validateCase(good()), [], 'a case without it loads only the plugin under test');
  assert.deepEqual(validateCase({ ...good(), plugins: ['design-studio'] }), []);
  assert.deepEqual(validateCase({ ...good(), plugins: ['design-studio', 'other-plugin'] }), []);
  for (const bad of ['design-studio', [], [''], ['Design Studio'], ['../design-studio'], ['design-studio', 'design-studio'], [42], null]) {
    const [p, ...rest] = validateCase({ ...good(), plugins: bad });
    assert.equal(p?.field, 'plugins', JSON.stringify(bad));
    assert.deepEqual(rest, [], JSON.stringify(bad));
  }
});

test('the format description in cases.mjs says what plugins is for and where each plugin is taken from', () => {
  const text = readFileSync(join(dirname(fileURLToPath(import.meta.url)), '..', 'evals', 'retro', 'cases.mjs'), 'utf8');
  assert.match(text, /plugins\s+optional/);
  assert.match(text, /design-studio/);
  assert.match(text, /--base/);
});
