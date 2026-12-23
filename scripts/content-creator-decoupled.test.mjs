/**
 * Guard — content-creator stays decoupled from other plugins and external private repos,
 * restricts dyna invocations to `dyna writer`, and keeps the co-write and xhs-check skills
 * and their reference documents structurally complete.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { accessSync, constants, existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { dynaMentions } from './dyna-scan.mjs';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

const FOREIGN_PLUGIN_NAMES = /\b(?:idea[-_]loop|seo[-_]expert|design[-_]studio)\b/i;
const PRIVATE_REPO_REFS = /~\/projects\/content-creation|content-creation\/|\bcodex\s+exec\b|~\/home(?:\/|(?![\w-]))/i;
const LAUNCHER = /(?:^|\/)(?:libexec\/dyna|dyna-launcher\.test\.mjs)$/;
const TEST_FILE = /(?:\.test|(?:^|\/)dyna-test-bin)\.mjs$/;
const ARG_LIST = /\.(?:[cm]?js|py|swift)$/;
const WORDS = String.raw`[ \t]+["']?([a-z][a-z0-9-]*)["']?(?:[ \t]+["']?([a-z][a-z0-9-]*))?`;
const BY_NAME = new RegExp(String.raw`(?<![\w-])dyna\\?["']?(?=${WORDS})`, 'g');
const BY_VARIABLE = new RegExp(String.raw`(?:\$\w+|\$\{\w+\}|\$\([^()]*\))["']?(?=${WORDS})`, 'g');
const ARGUMENT_LIST = /(?<![\w)\]])\[\s*(?:(?:'dyna'|"dyna")\s*,\s*)?(?:'([a-z][a-z0-9-]*)'|"([a-z][a-z0-9-]*)")(?:\s*,\s*(?:'([a-z][a-z0-9-]*)'|"([a-z][a-z0-9-]*)"))?/g;

const named = (names) => new RegExp(`(?<![\\w-])(?:${names.join('|')})(?![\\w-])`, 'g');

function isAllowedWriterCommand([module]) {
  if (!/^[a-z]/.test(module ?? '')) return true;
  return module === 'writer';
}

function isSparedInScript(file, [module, command]) {
  if (LAUNCHER.test(file) && (module === 'version' || (module === 'self' && /^(?:install|upgrade)$/.test(command ?? '')))) return true;
  return TEST_FILE.test(file) && module === 'test';
}

function scriptCalls(file, text, modules) {
  const matches = [BY_NAME, ARG_LIST.test(file) ? ARGUMENT_LIST : BY_VARIABLE].flatMap((re) => [...text.matchAll(re)]);
  return matches
    .map((m) => ({ line: text.slice(0, m.index).split('\n').length, words: m.slice(1).filter(Boolean) }))
    .filter(({ words: [module] }) => module === 'self' || modules.includes(module));
}

const SCRIPT_FILE = /\.[cm]?js$|\.sh$|\.py$|\.swift$|(?:^|\/)libexec\/dyna$/;

function contentCreatorViolations({ file, text, foreignSkills = [], modules = [] }) {
  const out = [];
  const foreignName = foreignSkills.length ? named(foreignSkills) : null;
  text.split('\n').forEach((line, i) => {
    const add = (rule) => out.push({ file, line: i + 1, rule, text: line.trim().slice(0, 120) });
    if (FOREIGN_PLUGIN_NAMES.test(line)) add('foreign-plugin');
    if (PRIVATE_REPO_REFS.test(line)) add('private-repo');
    if (foreignName && foreignName.test(line)) {
      foreignName.lastIndex = 0;
      add('foreign-skill');
    }
  });
  if (file.endsWith('.md') || file.endsWith('.json')) {
    for (const { line, words } of dynaMentions(file, text)) {
      if (!isAllowedWriterCommand(words)) {
        out.push({ file, line, rule: 'dyna-whitelist', text: `dyna ${words.join(' ')}` });
      }
    }
  } else if (SCRIPT_FILE.test(file)) {
    for (const { line, words } of scriptCalls(file, text, modules)) {
      if (!isAllowedWriterCommand(words) && !isSparedInScript(file, words)) {
        out.push({ file, line, rule: 'dyna-whitelist', text: `dyna ${words.join(' ')}` });
      }
    }
  }
  return out;
}

const show = (v) => `${v.file}:${v.line} [${v.rule}] ${v.text}`;

// ---------- rule unit tests ----------

test('coupling rules reject other plugin names, foreign skills, private repo paths and non-writer dyna calls', () => {
  const modules = ['writer', 'seo', 'home', 'issues', 'design', 'test', 'version'];
  const check = (file, text) => contentCreatorViolations({ file, text, foreignSkills: ['pr-review', 'seo-writing', 'design-overall'], modules }).map((v) => v.rule);

  assert.deepEqual(check('a.md', '调 idea-loop 或 seo-expert 或 design-studio'), ['foreign-plugin']);
  assert.deepEqual(check('a.md', '参考 ~/projects/content-creation/notes/draft.md'), ['private-repo']);
  assert.deepEqual(check('a.md', '运行 codex exec 审稿'), ['private-repo']);
  assert.deepEqual(check('a.md', '读 ~/home/AGENTS.md'), ['private-repo']);
  assert.deepEqual(check('a.md', '交给 pr-review 处理'), ['foreign-skill']);
  assert.deepEqual(check('a.md', '`dyna home map`'), ['dyna-whitelist']);
  assert.deepEqual(check('a.md', '`dyna seo check dist`'), ['dyna-whitelist']);
  assert.deepEqual(check('content-creator/libexec/dyna', '"$bin" home map'), ['dyna-whitelist']);
  assert.deepEqual(check('content-creator/skills/xhs-check/scripts/a.py', "subprocess.run(['dyna', 'home', 'map'])"), ['dyna-whitelist']);
  assert.deepEqual(check('content-creator/skills/xhs-check/scripts/a.py', "cmd = 'dyna issues show'"), ['dyna-whitelist']);
  assert.deepEqual(check('content-creator/skills/xhs-check/scripts/a.swift', 'process.arguments = ["dyna", "issues", "show"]'), ['dyna-whitelist']);
  assert.deepEqual(check('content-creator/skills/xhs-check/scripts/a.swift', 'let cmd = "dyna home map"'), ['dyna-whitelist']);

  assert.deepEqual(check('a.md', '`dyna writer lint --profile=essay article.md`'), []);
  assert.deepEqual(check('a.md', '`dyna writer map article.md`'), []);
  assert.deepEqual(check('content-creator/skills/xhs-check/scripts/a.py', "subprocess.run(['dyna', 'writer', 'lint'])"), []);
  assert.deepEqual(check('content-creator/skills/xhs-check/scripts/a.swift', 'process.arguments = ["dyna", "writer", "map"]'), []);
  assert.deepEqual(check('content-creator/libexec/dyna', '"$bin" self upgrade'), []);
  assert.deepEqual(check('content-creator/libexec/dyna', '"$1" version'), []);
});

// ---------- real content-creator plugin guards ----------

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
const hyphenatedNamesOf = (plugin) => {
  const names = [
    ...filesOf(join(plugin, 'skills')).filter((f) => f.endsWith('/SKILL.md')).map((f) => f.split('/').at(-2)),
    ...(existsSync(join(repoRoot, plugin, 'agents')) ? readdirSync(join(repoRoot, plugin, 'agents')).map((n) => n.replace(/\.md$/, '')) : []),
  ];
  return names.filter((n) => n.includes('-') || n === 'dreaming');
};

const ownNames = new Set(hyphenatedNamesOf('content-creator'));
const foreignSkills = ['idea-loop', 'seo-expert', 'design-studio']
  .flatMap(hyphenatedNamesOf)
  .filter((n) => !ownNames.has(n));
const modules = [...new Set([...JSON.parse(read('dyna/registry/current.json')).commands.map((c) => c.command.split(' ')[0]), 'writer'])];

test('content-creator has executable libexec/dyna, no hooks/ or agents/, and 0 coupling or dyna whitelist violations', () => {
  const launcherPath = join(repoRoot, 'content-creator', 'libexec', 'dyna');
  assert.ok(existsSync(launcherPath), 'missing content-creator/libexec/dyna');
  accessSync(launcherPath, constants.X_OK);
  assert.equal(existsSync(join(repoRoot, 'content-creator', 'hooks')), false, 'content-creator must not ship hooks/');
  assert.equal(existsSync(join(repoRoot, 'content-creator', 'agents')), false, 'content-creator must not ship agents/');

  const violations = filesOf('content-creator').flatMap((file) =>
    contentCreatorViolations({ file, text: read(file), foreignSkills, modules }),
  );
  assert.deepEqual(violations.map(show), [], `\n${violations.map(show).join('\n')}`);
});

// ---------- co-write skill and reference contract ----------

const CO_WRITE_DIR = 'content-creator/skills/co-write';
const REFS = [
  'references/interview.md',
  'references/grill-and-rewrite.md',
  'references/review-and-reader.md',
  'references/medium.md',
  'references/workspace-config.md',
];

test('co-write SKILL.md routes all three modes, holds shared guardrails, and links all five references', () => {
  const skillPath = join(repoRoot, CO_WRITE_DIR, 'SKILL.md');
  assert.ok(existsSync(skillPath), `missing ${CO_WRITE_DIR}/SKILL.md`);
  const text = readFileSync(skillPath, 'utf8');

  for (const token of ['interview', 'rewrite', 'review', '[TK:', 'Provenance note']) {
    assert.ok(text.includes(token), `SKILL.md must mention ${token}`);
  }
  assert.match(text, /口述|访谈/);
  assert.match(text, /改写/);
  assert.match(text, /审稿/);
  assert.match(text, /不编造|编造/);
  assert.match(text, /原声|原话/);

  for (const ref of REFS) {
    assert.ok(existsSync(join(repoRoot, CO_WRITE_DIR, ref)), `missing ${CO_WRITE_DIR}/${ref}`);
    assert.ok(text.includes(ref), `SKILL.md must link to ${ref}`);
  }
});

test('references/interview.md enforces interview-first guardrail, [TK: ...] placeholders, and 3-field Provenance note', () => {
  const text = read(`${CO_WRITE_DIR}/references/interview.md`);
  assert.match(text, /禁止.*起草|不起草|起草.*前/);
  assert.match(text, /\[TK:\s*[^\]]+\]/);
  for (const field of ['Author material', 'Model contribution', 'Open items']) {
    assert.ok(text.includes(field), `interview.md must define Provenance note field: ${field}`);
  }
});

test('references/grill-and-rewrite.md defines the 7-step status enum, 12 Grill checklist items, and resume/voice rules', () => {
  const text = read(`${CO_WRITE_DIR}/references/grill-and-rewrite.md`);
  for (const status of ['claim', 'grill', 'skeleton', 'sections', 'polish', 'check', 'locked']) {
    assert.match(text, new RegExp(`\`${status}\``), `grill-and-rewrite.md must define status \`${status}\``);
  }
  for (let i = 1; i <= 12; i += 1) {
    assert.match(text, new RegExp(`(?:^|\\n)\\s*${i}\\.\\s+`), `grill-and-rewrite.md must include Grill checklist item ${i}`);
  }
  assert.match(text, /status/);
  assert.match(text, /手改/);
  assert.match(text, /口语冗余/);
});

test('references/review-and-reader.md covers dyna writer profiles, 4-tier verdicts, hard gate, craft check, and 2-stage reader with fallback', () => {
  const text = read(`${CO_WRITE_DIR}/references/review-and-reader.md`);
  for (const token of [
    'dyna writer lint',
    '--profile=essay',
    '--profile=social',
    'dyna writer map',
    'Flatten test',
    'Relation test',
    'keep',
    'revise',
    'ask-author',
    'cut',
    'Hard gate',
    'Put craft back',
    'rough',
    'think',
    'slow',
    'skipped',
    'quit',
    'offputting',
  ]) {
    assert.ok(text.includes(token), `review-and-reader.md must include ${token}`);
  }
  assert.match(text, /跳过/);
  assert.match(text, /两阶段|第一阶段|先.*标题/);
  assert.match(text, /自检|降级|未隔离/);
});

test('references/medium.md covers all four mediums and references/workspace-config.md covers editorial discovery and zero-config fallback', () => {
  const medium = read(`${CO_WRITE_DIR}/references/medium.md`);
  for (const token of ['Newsletter', '小红书图文', '小红书口播', 'X', '--profile=essay', '--profile=social', 'Optimize for', 'Preserve', 'Avoid']) {
    assert.ok(medium.includes(token), `medium.md must include ${token}`);
  }

  const config = read(`${CO_WRITE_DIR}/references/workspace-config.md`);
  for (const token of ['editorial/', '.claude/editorial/']) {
    assert.ok(config.includes(token), `workspace-config.md must include ${token}`);
  }
  assert.match(config, /样本/);
  assert.match(config, /零配置|降级/);
  assert.match(config, /审稿脚本|覆盖/);
});

// ---------- xhs-check skill and reference contract ----------

const XHS_CHECK_DIR = 'content-creator/skills/xhs-check';
const XHS_REFS = [
  'references/principles.md',
  'references/semantic-review-rubric.md',
  'references/report-template.md',
  'references/post-publish.md',
  'references/preflight-result.schema.json',
  'references/publication-event.schema.json',
];
const UPSTREAM_PR_GUIDANCE = /脱敏提\s*PR|提\s*PR\s*给|向原仓.*PR|给原仓.*PR|提交\s*PR\s*到|gh\s+pr\s+create/i;

test('xhs-check SKILL.md covers carousel and video preflight, uv execution, data dir isolation, boundaries, and links all references', () => {
  const skillPath = join(repoRoot, XHS_CHECK_DIR, 'SKILL.md');
  assert.ok(existsSync(skillPath), `missing ${XHS_CHECK_DIR}/SKILL.md`);
  const text = readFileSync(skillPath, 'utf8');

  for (const token of [
    '--images',
    '--video',
    'uv run --script',
    '--commercial-mode',
    'organic',
    'pugongying',
    'unreported',
    '~/.content-creator/xhs-check',
    'XHS_CHECK_HOME',
    'ops_skipped_for_derived',
    'followers_only',
    'low_exposure',
    '成片原声',
  ]) {
    assert.ok(text.includes(token), `xhs-check SKILL.md must mention ${token}`);
  }
  assert.match(text, /不做.*写稿/);
  assert.match(text, /剪片|剪辑/);
  assert.match(text, /封面/);
  assert.match(text, /发布/);
  assert.doesNotMatch(text, /\bpython3\s+(?:\$\{?SKILL_DIR\}?|<SKILL_DIR>|scripts\/)/);
  assert.doesNotMatch(text, UPSTREAM_PR_GUIDANCE);

  for (const ref of XHS_REFS) {
    assert.ok(existsSync(join(repoRoot, XHS_CHECK_DIR, ref)), `missing ${XHS_CHECK_DIR}/${ref}`);
    assert.ok(text.includes(ref), `xhs-check SKILL.md must link to ${ref}`);
  }
});

test('xhs-check principles and semantic rubric enforce anti-oversensitivity, commercial modes, and confidence caps', () => {
  const principles = read(`${XHS_CHECK_DIR}/references/principles.md`);
  const rubric = read(`${XHS_CHECK_DIR}/references/semantic-review-rubric.md`);

  for (const doc of [principles, rubric]) {
    for (const token of ['85%', '50%']) {
      assert.ok(doc.includes(token), `principles/rubric must specify confidence cap ${token}`);
    }
    assert.match(doc, /反过度敏感|过度敏感/);
    assert.match(doc, /白名单|falsified_whitelist/);
  }
  for (const mode of ['organic', 'pugongying', 'unreported']) {
    assert.ok(rubric.includes(mode), `semantic-review-rubric.md must cover commercial mode ${mode}`);
  }
  for (const token of ['followers_only', 'low_exposure', 'WL-MODEL-NAMES', 'WL-DEV-URLS']) {
    assert.ok(rubric.includes(token), `semantic-review-rubric.md must mention ${token}`);
  }
  assert.match(rubric, /三轴/);
  assert.match(rubric, /AI 竞品|CW-XHS-AI-COMPETITOR-UNREPORTED/);
  assert.match(rubric, /第三方 AI|CW-XHS-SCREEN-AI-VENDOR-UNREPORTED/);
});

test('xhs-check report template covers carousel and video locations and post-publish omits upstream PR prompts', () => {
  const template = read(`${XHS_CHECK_DIR}/references/report-template.md`);
  assert.match(template, /图\s*\d+|图\s*N/);
  assert.match(template, /时间码|MM:SS|00:/);
  assert.match(template, /85%/);
  assert.match(template, /50%/);

  const postPublish = read(`${XHS_CHECK_DIR}/references/post-publish.md`);
  for (const token of ['diagnose_throttle.py', 'record_outcome.py', 'uv run --script', 'recalibrate']) {
    assert.ok(postPublish.includes(token), `post-publish.md must include ${token}`);
  }
  assert.match(postPublish, /静默限流/);
  assert.match(postPublish, /3.*独立|独立.*3/);
  assert.doesNotMatch(postPublish, /\bpython3\s+(?:\$\{?SKILL_DIR\}?|<SKILL_DIR>|scripts\/)/);
  assert.doesNotMatch(postPublish, UPSTREAM_PR_GUIDANCE);
});

test('xhs-check JSON schemas are valid and match rules.json evidence levels', () => {
  const rules = JSON.parse(read(`${XHS_CHECK_DIR}/rules/rules.json`));
  const preflightSchema = JSON.parse(read(`${XHS_CHECK_DIR}/references/preflight-result.schema.json`));
  const eventSchema = JSON.parse(read(`${XHS_CHECK_DIR}/references/publication-event.schema.json`));

  assert.ok(preflightSchema.properties.schema_version.enum.includes('0.3.0'));
  assert.ok(eventSchema.properties.schema_version.enum.includes('0.3.0'));
  const schemaLevels = new Set(preflightSchema.$defs.finding.properties.evidence_level.enum);
  for (const level of Object.keys(rules.evidence_levels)) {
    assert.ok(schemaLevels.has(level), `preflight-result.schema.json missing evidence_level: ${level}`);
  }
});
