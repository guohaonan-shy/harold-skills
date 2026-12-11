/**
 * Guard — design-studio and idea-loop stay apart: design-studio works without idea-loop, so it does not name it, its
 * issue states, its commands or its skills; idea-loop's pointers at design-studio name skills and agents that exist.
 * The rules are in design-studio-decoupled.mjs. The test is at the repository root because it has to spell the names
 * that rule 1 forbids inside design-studio.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { badPointers, coupledLines, foreignNames, show, withoutExempt } from './design-studio-decoupled.mjs';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

/**
 * Files moved out of idea-loop whose text is not decoupled yet: rules 1 to 4 leave them out. A file that no longer
 * violates anything is red until it is taken off; when the list is empty, it and `withoutExempt` go.
 */
const NOT_DECOUPLED_YET = [
  // ui-reviewer and the design archive
  'design-studio/agents/ui-reviewer.md',
  'design-studio/scripts/design-archive-sections-doc.test.mjs',
  'design-studio/scripts/ui-reviewer-archive-doc.test.mjs',
  'design-studio/skills/design-archive/SKILL.md',
  'design-studio/skills/design-archive/references/archive-script.md',
  'design-studio/skills/design-archive/references/review-archive.md',
  'design-studio/skills/design-archive/references/review-reconcile.md',
  'design-studio/skills/design-archive/references/review-walkthrough.md',
  'design-studio/skills/design-archive/references/shooting.md',
  'design-studio/skills/design-archive/references/writing.md',
  // the design flow: uiux-design, design-change-sync and their agents
  'design-studio/agents/designer.md',
  'design-studio/scripts/after-freeze-exit-doc.test.mjs',
  'design-studio/scripts/design-tmp-worktree-root-doc.test.mjs',
  'design-studio/scripts/refine-round-flow-doc.test.mjs',
  'design-studio/skills/design-change-sync/SKILL.md',
  'design-studio/skills/uiux-design/SKILL.md',
  'design-studio/skills/uiux-design/references/after-freeze.md',
  'design-studio/skills/uiux-design/references/artifact-page.md',
  'design-studio/skills/uiux-design/references/canvas.md',
  'design-studio/skills/uiux-design/references/design/design-law.md',
  'design-studio/skills/uiux-design/references/design/motion.md',
  'design-studio/skills/uiux-design/references/design/static-protocol.md',
  'design-studio/skills/uiux-design/references/freeze.md',
  'design-studio/skills/uiux-design/references/phase-two.md',
  'design-studio/skills/uiux-design/references/resume.md',
  // DESIGN.md: design-modeling and design-steward
  'design-studio/agents/design-steward.md',
  'design-studio/scripts/design-modeling-slim-doc.test.mjs',
  'design-studio/scripts/design-shared-implementations-doc.test.mjs',
  'design-studio/skills/design-modeling/SKILL.md',
  'design-studio/skills/design-modeling/references/distill.md',
  'design-studio/skills/design-modeling/references/new.md',
  'design-studio/skills/design-modeling/references/reconcile.md',
  'design-studio/skills/design-modeling/references/write.md',
];

// ---------- the rules, each seen red ----------

const FOREIGN = ['dreaming', 'issue-session', 'ui-measure'];
const rulesOf = (file, text) => coupledLines({ file, text, foreign: FOREIGN }).map((v) => v.rule);

test('rule 1: idea-loop\'s name in any spelling is red, with the file and the line', () => {
  assert.deepEqual(coupledLines({ file: 'a.md', text: 'x\n装了 Idea-Loop 再来\n', foreign: [] }), [{ file: 'a.md', line: 2, rule: 1, text: '装了 Idea-Loop 再来' }]);
  assert.deepEqual(rulesOf('libexec/dyna', 'IDEA_LOOP_HOME=x'), [1]);
  assert.deepEqual(rulesOf('a.md', 'an idea, a loop'), []);
});

test('rule 2: an issue state is red; `status:` followed by anything else is not', () => {
  for (const text of ['留在 in-design', 'status:todo', '`status:in-review`']) assert.deepEqual(rulesOf('a.md', text), [2], text);
  for (const text of ['status: ok', 'status: done', 'built-in-design', 'status:donee']) assert.deepEqual(rulesOf('a.md', text), [], text);
});

test('rule 3: in markdown code and in .json, only the design and ui commands and the archive\'s MCP server', () => {
  for (const text of ['`dyna issues set x todo`', '`dyna runtime show 浏览器`', '```\ndyna plugin root\n```', '`dyna serve start`', '`dyna mcp other`']) assert.deepEqual(rulesOf('a.md', text), [3], text);
  for (const text of ['`dyna design lint x`', '`dyna ui lock a`', '`dyna --help`', '`dyna`', '`dyna mcp design-archive`', '文字里说 dyna issues 不算']) assert.deepEqual(rulesOf('a.md', text), [], text);
  const server = (args) => JSON.stringify({ mcpServers: { x: { command: './libexec/dyna', args } } }, null, 2);
  assert.deepEqual(rulesOf('.mcp.json', server(['mcp', 'design-archive'])), []);
  assert.deepEqual(rulesOf('.mcp.json', server(['home', 'map'])), [3]);
  assert.deepEqual(rulesOf('hooks/hooks.json', '"command": "\\"${CLAUDE_PLUGIN_ROOT}/libexec/dyna\\" home map --hook"'), [3]);
  assert.deepEqual(rulesOf('libexec/dyna', '"$bin" self upgrade; dyna issues'), [], 'the launcher is not read');
});

test('rule 4: the name of one of idea-loop\'s skills is red, a longer name that contains it is not', () => {
  for (const text of ['交给 issue-session', '`ui-measure` 的矩阵', 'dreaming 时']) assert.deepEqual(rulesOf('a.md', text), [4], text);
  for (const text of ['my-ui-measure', 'ui-measured', 'daydreaming']) assert.deepEqual(rulesOf('a.md', text), [], text);
});

test('rule 4\'s names: the hyphenated ones and dreaming, less design-studio\'s own', () => {
  assert.deepEqual(foreignNames(['to-spec', 'pr', 'dreaming', 'evidence', 'design-archive'], ['design-archive']), ['to-spec', 'dreaming']);
});

test('rule 5: a pointer at something design-studio does not have, and a moved name under its old plugin, are red', () => {
  const names = ['uiux-design', 'designer'];
  const of = (text) => badPointers({ file: 'a.md', text, names }).map((v) => v.text);
  assert.deepEqual(of('调 `design-studio:uiux-refine`'), ['design-studio:uiux-refine']);
  assert.deepEqual(of('起 `idea-loop:designer`'), ['idea-loop:designer']);
  assert.deepEqual(of('`design-studio:designer`、`idea-loop:design-x`、`design-studio:<名>`'), []);
});

test('a listed file is left out, and a listed file that violates nothing is stale', () => {
  const v = (file) => ({ file, line: 1, rule: 1, text: '' });
  assert.deepEqual(withoutExempt([v('a'), v('b')], ['a', 'c']), { left: [v('b')], stale: ['c'] });
});

// ---------- the real plugins ----------

const walk = (dir) => readdirSync(dir).flatMap((n) => {
  const p = join(dir, n);
  return statSync(p).isDirectory() ? walk(p) : [p];
});
const isText = (file) => !readFileSync(file).includes(0);
const read = (file) => readFileSync(join(repoRoot, file), 'utf8');
const filesOf = (path) => (statSync(join(repoRoot, path)).isDirectory() ? walk(join(repoRoot, path)) : [join(repoRoot, path)]).filter(isText).map((f) => relative(repoRoot, f));

/** The skills (a directory with a SKILL.md) and agents of a plugin. */
const namesOf = (plugin) => [
  ...filesOf(join(plugin, 'skills')).filter((f) => f.endsWith('/SKILL.md')).map((f) => f.split('/').at(-2)),
  ...(existsSync(join(repoRoot, plugin, 'agents')) ? readdirSync(join(repoRoot, plugin, 'agents')).map((n) => n.replace(/\.md$/, '')) : []),
];
const studio = namesOf('design-studio');

test('design-studio names nothing of idea-loop (rules 1 to 4)', () => {
  const foreign = foreignNames(namesOf('idea-loop'), studio);
  const violations = filesOf('design-studio').flatMap((file) => coupledLines({ file, text: read(file), foreign }));
  const { left, stale } = withoutExempt(violations, NOT_DECOUPLED_YET);
  assert.deepEqual(left.map(show), [], `\n${left.map(show).join('\n')}`);
  assert.deepEqual(stale, [], `这些文件已经断开了，从 NOT_DECOUPLED_YET 里移掉：\n${stale.join('\n')}`);
});

test('idea-loop points only at skills and agents design-studio has, and no longer under their old names (rule 5)', () => {
  assert.equal(studio.length, 9, 'four skills and five agents');
  const scanned = ['skills', 'agents', 'runtime', 'README.md', 'AGENTS.md'].map((p) => join('idea-loop', p)).flatMap(filesOf);
  const bad = scanned.flatMap((file) => badPointers({ file, text: read(file), names: studio }));
  assert.deepEqual(bad.map(show), [], `\n${bad.map(show).join('\n')}`);
});
