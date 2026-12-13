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
import { badPointers, coupledLines, foreignNames, show } from './design-studio-decoupled.mjs';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

// ---------- the rules, each seen red ----------

const FOREIGN = ['dreaming', 'issue-session', 'ui-measure'];
const MODULES = ['design', 'ui', 'mcp', 'home', 'issues', 'runtime', 'test', 'version'];
const rulesOf = (file, text) => coupledLines({ file, text, foreign: FOREIGN, modules: MODULES }).map((v) => v.rule);

test('rule 1: idea-loop\'s name or home path in any spelling is red, with the file and the line', () => {
  assert.deepEqual(coupledLines({ file: 'a.md', text: 'x\n装了 Idea-Loop 再来\n', foreign: [], modules: [] }), [{ file: 'a.md', line: 2, rule: 1, text: '装了 Idea-Loop 再来' }]);
  assert.deepEqual(rulesOf('libexec/dyna', 'IDEA_LOOP_HOME=x'), [1]);
  for (const text of ['读 ~/home/TASTE.md', '默认放 `~/home`', '路径是 ~/home/projects/app']) assert.deepEqual(rulesOf('a.md', text), [1], text);
  for (const text of ['an idea, a loop', '~/homebrew/bin', '~/home-dir/x']) assert.deepEqual(rulesOf('a.md', text), [], text);
});

test('rule 2: an issue state is red; `status:` followed by anything else is not', () => {
  for (const text of ['留在 in-design', 'status:todo', '`status:in-review`']) assert.deepEqual(rulesOf('a.md', text), [2], text);
  for (const text of ['status: ok', 'status: done', 'built-in-design', 'status:donee']) assert.deepEqual(rulesOf('a.md', text), [], text);
});

test('rule 3: in markdown code and in .json, only the design and ui commands and the archive\'s MCP server', () => {
  for (const text of ['`dyna issues set x todo`', '`dyna runtime show 浏览器`', '```\ndyna plugin root\n```', '`dyna serve start`', '`dyna mcp other`']) assert.deepEqual(rulesOf('a.md', text), [3], text);
  for (const text of ['`dyna design lint x`', '`dyna ui lock a`', '`dyna --help`', '`dyna`', '`dyna mcp design-archive`', '文字里说 dyna issues 不算']) assert.deepEqual(rulesOf('a.md', text), [], text);
  for (const text of ['`dyna design lint; dyna home map`', '`dyna design lint && dyna home map`', '```\ndyna design lint | dyna home map\n```']) assert.deepEqual(rulesOf('a.md', text), [3], text);
  assert.deepEqual(rulesOf('hooks/hooks.json', '"command": "dyna design lint --hook && dyna home map"'), [3]);
  const server = (args) => JSON.stringify({ mcpServers: { x: { command: './libexec/dyna', args } } }, null, 2);
  assert.deepEqual(rulesOf('.mcp.json', server(['mcp', 'design-archive'])), []);
  assert.deepEqual(rulesOf('.mcp.json', server(['home', 'map'])), [3]);
  assert.deepEqual(rulesOf('hooks/hooks.json', '"command": "\\"${CLAUDE_PLUGIN_ROOT}/libexec/dyna\\" home map --hook"'), [3]);
});

test('rule 3 in a script: a call of another command is red, whether written as a command line, through a variable or as an argument list', () => {
  const launcher = 'design-studio/libexec/dyna';
  for (const text of ['dyna issues set x todo', '"$HOME/.local/bin/dyna" home map', 'exec "$bin" home map', '"$(find_dyna)" runtime show', '"${BIN}" mcp other', '"$bin" self upgrade; dyna issues', 'if dyna home where; then :; fi']) {
    assert.deepEqual(rulesOf(launcher, text), [3], text);
  }
  for (const text of ['exec "$(find_dyna)" "$@"', '"$bin" design lint x', '"$bin" mcp design-archive', 'say "$bin 说不出自己的版本"']) assert.deepEqual(rulesOf(launcher, text), [], text);

  const script = 'design-studio/scripts/x.mjs';
  for (const text of ["spawnSync('dyna', ['issues', 'set'])", "runDyna(['home', 'map'])", "execSync('dyna home where')", "run(bin, ['mcp', 'other'])"]) assert.deepEqual(rulesOf(script, text), [3], text);
  for (const text of ["run(['design', 'lint'])", "run(['mcp', 'design-archive'])", "pages['home']", "test('the dyna on PATH goes first')"]) assert.deepEqual(rulesOf(script, text), [], text);
  assert.deepEqual(coupledLines({ file: script, text: "const a = 1;\nspawnSync(bin, [\n  'home',\n  'map',\n]);\n", foreign: [], modules: MODULES }), [{ file: script, line: 2, rule: 3, text: 'dyna home map' }]);
  assert.deepEqual(rulesOf('design-studio/scripts/x.test.mjs', "runDyna(['home', 'map'])"), [3], 'a test is a script');
});

test('rule 3 spares the launcher\'s install and upgrade of itself, and a test\'s `dyna test`, and only there', () => {
  const launcher = 'design-studio/libexec/dyna';
  const launcherTest = 'design-studio/scripts/dyna-launcher.test.mjs';
  for (const [file, text] of [
    [launcher, '"$1" version'],
    [launcher, '"$bin" self upgrade'],
    [launcherTest, "launch(root, home, ['version'])"],
    ['design-studio/scripts/a.test.mjs', "runDyna(['test', 'skill-doc'])"],
    ['design-studio/scripts/dyna-test-bin.mjs', '// `dyna test exec`'],
  ]) assert.deepEqual(rulesOf(file, text), [], `${file}: ${text}`);
  for (const [file, text] of [
    [launcher, '"$bin" self other'],
    [launcher, 'dyna test exec'],
    ['design-studio/scripts/a.test.mjs', "runDyna(['version'])"],
    ['design-studio/scripts/a.mjs', 'dyna self upgrade'],
    ['design-studio/scripts/a.mjs', "runDyna(['test', 'skill-doc'])"],
  ]) assert.deepEqual(rulesOf(file, text), [3], `${file}: ${text}`);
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

// ---------- the real plugins ----------

const walk = (dir) => readdirSync(dir).flatMap((n) => {
  const p = join(dir, n);
  return statSync(p).isDirectory() ? walk(p) : [p];
});
const isText = (file) => !readFileSync(file).includes(0);
const read = (file) => readFileSync(join(repoRoot, file), 'utf8');
const filesOf = (path) => (statSync(join(repoRoot, path)).isDirectory() ? walk(join(repoRoot, path)) : [join(repoRoot, path)]).filter(isText).map((f) => relative(repoRoot, f));

const namesOf = (plugin) => [
  ...filesOf(join(plugin, 'skills')).filter((f) => f.endsWith('/SKILL.md')).map((f) => f.split('/').at(-2)),
  ...(existsSync(join(repoRoot, plugin, 'agents')) ? readdirSync(join(repoRoot, plugin, 'agents')).map((n) => n.replace(/\.md$/, '')) : []),
];
const studio = namesOf('design-studio');
const modules = [...new Set(JSON.parse(read('dyna/registry/current.json')).commands.map((c) => c.command.split(' ')[0]))];

test('design-studio names nothing of idea-loop (rules 1 to 4)', () => {
  const foreign = foreignNames(namesOf('idea-loop'), studio);
  const violations = filesOf('design-studio').flatMap((file) => coupledLines({ file, text: read(file), foreign, modules }));
  assert.deepEqual(violations.map(show), [], `\n${violations.map(show).join('\n')}`);
});

test('idea-loop points only at skills and agents design-studio has, and no longer under their old names (rule 5)', () => {
  assert.equal(studio.length, 10, 'five skills and five agents');
  const scanned = ['skills', 'agents', 'runtime', 'README.md', 'AGENTS.md'].map((p) => join('idea-loop', p)).flatMap(filesOf);
  const bad = scanned.flatMap((file) => badPointers({ file, text: read(file), names: studio }));
  assert.deepEqual(bad.map(show), [], `\n${bad.map(show).join('\n')}`);
});
