/**
 * Guard — seo-expert and idea-loop stay strictly decoupled in both directions.
 *
 * The rules are in seo-expert-decoupled.mjs. This test lives at the repository root because it has to
 * spell the forbidden names of both plugins.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  foreignIdeaLoopNames,
  foreignIdeaLoopShortNames,
  foreignSeoNames,
  foreignSeoShortNames,
  ideaLoopSeoCoupledLines,
  seoCoupledLines,
  show,
} from './seo-expert-decoupled.mjs';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

// ---------- seo-expert side rules (1 to 5), each seen red ----------

const FOREIGN_IDEA = ['dreaming', 'issue-session', 'pr-review', 'issue-triager'];
const FOREIGN_IDEA_SHORT = ['pr', 'setup', 'grill', 'issues', 'verify', 'tdd', 'retro', 'implement', 'evidence'];
const MODULES = ['seo', 'writer', 'research', 'home', 'issues', 'runtime', 'plugin', 'worktree', 'pr', 'test', 'version'];
const seoRulesOf = (file, text) => seoCoupledLines({ file, text, foreign: FOREIGN_IDEA, shortForeign: FOREIGN_IDEA_SHORT, modules: MODULES }).map((v) => v.rule);

test('rule 1: idea-loop\'s name in any spelling is red inside seo-expert', () => {
  assert.deepEqual(seoCoupledLines({ file: 'a.md', text: 'x\n装了 Idea-Loop 再来\n', foreign: [], modules: [] }), [
    { file: 'a.md', line: 2, rule: 1, text: '装了 Idea-Loop 再来' },
  ]);
  assert.deepEqual(seoRulesOf('seo-expert/libexec/dyna', 'IDEA_LOOP_SEO_HOOK_DIR=x'), [1]);
  assert.deepEqual(seoRulesOf('a.md', 'an idea, a loop'), []);
});

test('rule 2: issue states are red inside seo-expert; ordinary status text is not', () => {
  for (const text of ['留在 in-design', 'status:todo', 'status:backlog', '`status:in-review`', 'status:canceled']) {
    assert.deepEqual(seoRulesOf('a.md', text), [2], text);
  }
  for (const text of ['status: ok', 'status: pass', 'built-in-design', 'status:donee']) {
    assert.deepEqual(seoRulesOf('a.md', text), [], text);
  }
});

test('rule 3: in markdown code and .json, seo-expert allows only dyna seo, dyna writer, and dyna research', () => {
  for (const text of ['`dyna home where`', '`dyna issues set x todo`', '`dyna runtime show 浏览器`', '```\ndyna plugin root\n```', '`dyna pr body`']) {
    assert.deepEqual(seoRulesOf('a.md', text), [3], text);
  }
  for (const text of ['`dyna seo check dist`', '`dyna seo workspace where`', '`dyna writer check a.md`', '`dyna research youtube search "q"`', '`dyna --help`', '`dyna`', '文字里说 dyna home 不算']) {
    assert.deepEqual(seoRulesOf('a.md', text), [], text);
  }
  for (const text of ['`dyna seo check; dyna home map`', '`dyna seo scope && dyna issues list`']) {
    assert.deepEqual(seoRulesOf('a.md', text), [3], text);
  }
  assert.deepEqual(seoRulesOf('hooks/hooks.json', '"command": "\\"${CLAUDE_PLUGIN_ROOT}/libexec/dyna\\" seo check --hook"'), []);
  assert.deepEqual(seoRulesOf('hooks/hooks.json', '"command": "\\"${CLAUDE_PLUGIN_ROOT}/libexec/dyna\\" home map --hook"'), [3]);
});

test('rule 3 in scripts: unauthorized dyna commands are red, launcher self/version and test dyna test are spared only where allowed', () => {
  const launcher = 'seo-expert/libexec/dyna';
  const launcherTest = 'seo-expert/scripts/dyna-launcher.test.mjs';
  for (const [file, text] of [
    [launcher, '"$1" version'],
    [launcher, '"$bin" self upgrade'],
    [launcherTest, "launch(root, home, ['version'])"],
    ['seo-expert/scripts/a.test.mjs', "runDyna(['test', 'exec'])"],
    ['seo-expert/scripts/dyna-test-bin.mjs', '// `dyna test exec`'],
    ['seo-expert/scripts/a.mjs', "runDyna(['seo', 'check'])"],
    ['seo-expert/scripts/a.mjs', "runDyna(['writer', 'lint'])"],
    ['seo-expert/scripts/a.mjs', "runDyna(['research', 'youtube', 'search'])"],
  ]) {
    assert.deepEqual(seoRulesOf(file, text), [], `${file}: ${text}`);
  }
  for (const [file, text] of [
    [launcher, 'exec "$bin" home map'],
    [launcher, '"$bin" self other'],
    [launcher, 'dyna test exec'],
    ['seo-expert/scripts/a.test.mjs', "runDyna(['home', 'where'])"],
    ['seo-expert/scripts/a.mjs', 'dyna self upgrade'],
    ['seo-expert/scripts/a.mjs', "runDyna(['issues', 'list'])"],
  ]) {
    assert.deepEqual(seoRulesOf(file, text), [3], `${file}: ${text}`);
  }
});

test('rule 4: idea-loop skill/agent names are red inside seo-expert (including short names in explicit skill context)', () => {
  for (const text of [
    '交给 issue-session',
    '走 `pr-review` 门禁',
    'dreaming 时',
    '由 issue-triager 分流',
    '调用 pr 技能',
    '调用 setup 技能',
    '跑 `grill` skill',
    '走 /issues 处理',
    '调 :verify 复核',
    '用 `tdd` 技能',
    '兄弟 skill retro',
    '调用 implement 技能',
    '调 evidence 技能',
  ]) {
    assert.deepEqual(seoRulesOf('a.md', text), [4], text);
  }
  for (const text of [
    'daydreaming',
    'my-pr-review',
    'open a PR',
    'initial setup guide',
    'verify the live URL',
    'https://example.com/setup',
    'references/principles.md',
    'without git/pr commands',
  ]) {
    assert.deepEqual(seoRulesOf('a.md', text), [], text);
  }
  assert.deepEqual(foreignIdeaLoopNames(['to-spec', 'pr', 'dreaming', 'seo-scan'], ['seo-scan']), ['to-spec', 'dreaming']);
  assert.deepEqual(foreignIdeaLoopShortNames(['to-spec', 'pr', 'setup', 'dreaming', 'seo-scan'], ['seo-scan']), ['pr', 'setup']);
});

test('rule 5: concrete Bot carrier wording is red inside seo-expert; search/AI crawlers are not', () => {
  for (const text of ['交给 SEO Engineer 跑', '配置 OpenClaw 定时跑', '接飞书机器人推送', '作为 bot 载体运行', '接入 Telegram bot']) {
    assert.deepEqual(seoRulesOf('a.md', text), [5], text);
  }
  for (const text of ['放行 GPTBot、ClaudeBot、PerplexityBot、Googlebot', 'robots.txt 规则', 'OAI-SearchBot 与 Bingbot']) {
    assert.deepEqual(seoRulesOf('a.md', text), [], text);
  }
});

// ---------- idea-loop side rules (6 to 9), each seen red ----------

const SEO_NAMES = ['seo-setup', 'seo-publish', 'seo-scan', 'seo-writing', 'technical-auditor', 'results-analyst', 'cover', 'og'];
const ideaRulesOf = (file, text) => ideaLoopSeoCoupledLines({ file, text, seoNames: SEO_NAMES, modules: MODULES }).map((v) => v.rule);

test('rule 6: seo-expert\'s name in any spelling is red inside idea-loop', () => {
  assert.deepEqual(ideaLoopSeoCoupledLines({ file: 'a.md', text: 'x\n调 seo-expert 做扫描\n', seoNames: [], modules: [] }), [
    { file: 'a.md', line: 2, rule: 6, text: '调 seo-expert 做扫描' },
  ]);
  assert.deepEqual(ideaRulesOf('idea-loop/scripts/a.mjs', 'SEO_EXPERT_HOME=x'), [6]);
});

test('rule 7: type:seo labels are red inside idea-loop', () => {
  for (const text of ['带 `type:seo/*` 标签', 'type:seo/pages', 'type:seo']) {
    assert.deepEqual(ideaRulesOf('a.md', text), [7], text);
  }
  assert.deepEqual(ideaRulesOf('a.md', 'type:bug 与 type:feat'), []);
});

test('rule 8: seo-expert skill/agent names are red inside idea-loop (including short names in explicit skill context); ordinary words like cover letter are not', () => {
  for (const text of [
    '调 `seo-writing`',
    '派 results-analyst 查',
    '先跑 seo-publish',
    '调 `idea-loop:cover`',
    '调 `idea-loop:og`',
    '调用 cover 技能',
    '调用 og 技能',
    '跑 /cover 出封面',
    '走 /og 出分享卡',
    '调 :cover',
    '调 :og',
    '兄弟 skill og',
  ]) {
    assert.deepEqual(ideaRulesOf('a.md', text), [8], text);
  }
  for (const text of [
    'cover letter',
    'cover all edge cases',
    'the coverage report',
    'blog post',
    'property="og:image"',
    '/images/cover.png',
    '/og.png',
  ]) {
    assert.deepEqual(ideaRulesOf('a.md', text), [], text);
  }
  assert.deepEqual(foreignSeoNames(['seo-scan', 'cover', 'og', 'geo-analyst'], []), ['seo-scan', 'geo-analyst']);
  assert.deepEqual(foreignSeoShortNames(['seo-scan', 'cover', 'og', 'geo-analyst'], []), ['cover', 'og']);
});

test('rule 9: dyna seo commands are red inside idea-loop', () => {
  for (const text of ['`dyna seo check dist`', '```\ndyna seo verify-live\n```']) {
    assert.deepEqual(ideaRulesOf('a.md', text), [9], text);
  }
  assert.deepEqual(ideaRulesOf('idea-loop/hooks/hooks.json', '"command": "\\"${CLAUDE_PLUGIN_ROOT}/bin/dyna\\" seo check --hook"'), [9]);
  assert.deepEqual(ideaRulesOf('idea-loop/scripts/a.mjs', "runDyna(['seo', 'scope'])"), [9]);
  assert.deepEqual(ideaRulesOf('a.md', '`dyna issues show 1`'), []);
});

// ---------- pre-split baseline seen red (when the pre-split commit is available) ----------

const git = (...args) => execFileSync('git', args, { cwd: repoRoot, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });

// The last main commit before the seo-expert split (first parent of merge e75f067a). The old
// idea-loop/skills/seo/ paths exist only up to this commit, so the baseline has to be a fixed commit, not a branch tip.
const PRE_SPLIT = 'e8a171b97ba7e8b97885328c74266b792cedd0ef';

test('pre-split baseline fails both directions of the guard', (t) => {
  try {
    git('rev-parse', '--verify', '--quiet', `${PRE_SPLIT}^{commit}`);
  } catch {
    t.skip(`pre-split commit ${PRE_SPLIT.slice(0, 8)} not available (shallow clone)`);
    return;
  }
  const oldSeoScan = git('show', `${PRE_SPLIT}:idea-loop/skills/seo/seo-scan/SKILL.md`);
  const oldSeoViolations = seoCoupledLines({ file: 'seo-expert/skills/seo-scan/SKILL.md', text: oldSeoScan, foreign: FOREIGN_IDEA, shortForeign: FOREIGN_IDEA_SHORT, modules: MODULES });
  assert.ok(oldSeoViolations.length > 0, 'pre-split seo-scan must trigger seo-expert coupling rules');

  const oldPrReview = git('show', `${PRE_SPLIT}:idea-loop/skills/engineering/pr-review/SKILL.md`);
  const oldIdeaViolations = ideaLoopSeoCoupledLines({ file: 'idea-loop/skills/engineering/pr-review/SKILL.md', text: oldPrReview, seoNames: SEO_NAMES, modules: MODULES });
  assert.ok(oldIdeaViolations.length > 0, 'pre-split pr-review must trigger idea-loop SEO coupling rules');
});

// ---------- the real plugins: 0 violations in both directions ----------

const walk = (dir) => readdirSync(dir).flatMap((n) => {
  const p = join(dir, n);
  return statSync(p).isDirectory() ? walk(p) : [p];
});
const isText = (file) => !readFileSync(file).includes(0);
const read = (file) => readFileSync(join(repoRoot, file), 'utf8');
const filesOf = (path) => {
  const full = join(repoRoot, path);
  if (!existsSync(full)) return [];
  return (statSync(full).isDirectory() ? walk(full) : [full]).filter(isText).map((f) => relative(repoRoot, f));
};

const namesOf = (plugin) => [
  ...filesOf(join(plugin, 'skills')).filter((f) => f.endsWith('/SKILL.md')).map((f) => f.split('/').at(-2)),
  ...(existsSync(join(repoRoot, plugin, 'agents')) ? readdirSync(join(repoRoot, plugin, 'agents')).map((n) => n.replace(/\.md$/, '')) : []),
];

const seoNames = namesOf('seo-expert');
const ideaLoopNames = namesOf('idea-loop');
const modules = [...new Set([...JSON.parse(read('dyna/registry/current.json')).commands.map((c) => c.command.split(' ')[0]), 'writer'])];

test('real seo-expert has 11 skills + 6 agents and 0 coupling violations (rules 1 to 5)', () => {
  assert.equal(seoNames.length, 17, `expected 11 skills + 6 agents, got ${seoNames.length}: ${seoNames.join(', ')}`);
  const foreign = foreignIdeaLoopNames(ideaLoopNames, seoNames);
  const shortForeign = foreignIdeaLoopShortNames(ideaLoopNames, seoNames);
  const violations = filesOf('seo-expert').flatMap((file) => seoCoupledLines({ file, text: read(file), foreign, shortForeign, modules }));
  assert.deepEqual(violations.map(show), [], `\n${violations.map(show).join('\n')}`);
});

test('real idea-loop has 0 SEO coupling violations (rules 6 to 9)', () => {
  const scanned = [
    'skills',
    'agents',
    'hooks',
    'hooks.json',
    'runtime',
    'scripts',
    'README.md',
    'AGENTS.md',
    '.claude-plugin',
    '.antigravity-plugin',
    '.codex-plugin',
    'skills.json',
  ].map((p) => join('idea-loop', p)).flatMap(filesOf);
  const violations = scanned.flatMap((file) => ideaLoopSeoCoupledLines({ file, text: read(file), seoNames, modules }));
  assert.deepEqual(violations.map(show), [], `\n${violations.map(show).join('\n')}`);
});
