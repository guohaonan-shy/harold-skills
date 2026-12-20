/**
 * Contract — every plugin is written the way each harness it ships to actually reads it.
 *
 * QUIRKS below is the table of known harness quirks, one row per quirk: which harness, what the quirk is, where it
 * was seen first-hand, and the check. `scan(repoRoot)` finds every plugin directory (one holding a
 * `.claude-plugin`, `.antigravity-plugin` or `.codex-plugin` manifest; no plugin name is written down here), runs
 * each row's check over it and returns "file:line  harness/quirk  original line  -> how to fix" for every hit.
 *
 * Not in the table yet: Claude Code and Gemini sharing one plugin path (issue #665). The bug is open and its fix
 * is not decided, so there is nothing to assert; once it is fixed, its PR adds a row here.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const MANIFEST_DIRS = ['.claude-plugin', '.antigravity-plugin', '.codex-plugin'];
const ANTIGRAVITY_MODELS = ['inherit', 'flash', 'pro', 'flash_lite'];
const ANTIGRAVITY_DISPLAY_NAME = /^(Gemini (Neon|Carbon|Helium|Hydrogen) \((Low|Medium|High|XHigh)\)|Orchestrator \((Neon|Carbon)\))$/;
const ANTIGRAVITY_DYNAMIC_PLACEHOLDER = /^<nativeModel>$/;

function isAllowedAntigravityModel(value) {
  return ANTIGRAVITY_MODELS.includes(value) || ANTIGRAVITY_DISPLAY_NAME.test(value) || ANTIGRAVITY_DYNAMIC_PLACEHOLDER.test(value);
}

function pluginDirsOf(root) {
  return readdirSync(root, { withFileTypes: true })
    .filter((e) => e.isDirectory() && !e.name.startsWith('.'))
    .filter((e) => MANIFEST_DIRS.some((m) => existsSync(join(root, e.name, m, 'plugin.json'))))
    .map((e) => e.name)
    .sort();
}

function walk(dir, keep) {
  if (!existsSync(dir)) return [];
  return readdirSync(dir).sort().flatMap((name) => {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) return walk(p, keep);
    return keep(name) ? [p] : [];
  });
}

// No YAML library (the repository has no dependencies), so both markers are read line by line; a trailing
// `# ...` is a YAML comment and must not change what the marker says.
const withoutYamlComment = (line) => line.replace(/\s+#.*$/, '');

/** Where SKILL.md marks the skill human-only on Claude Code; only the frontmatter counts, not a mention in the body. */
function frontmatterTrueLine(text, key) {
  const lines = text.split('\n');
  if (!/^---\s*$/.test(lines[0] ?? '')) return -1;
  for (let i = 1; i < lines.length; i++) {
    if (/^---\s*$/.test(lines[i])) return -1;
    if (new RegExp(`^${key}:\\s*true\\s*$`).test(withoutYamlComment(lines[i]))) return i;
  }
  return -1;
}

/**
 * Where openai.yaml makes the skill human-only on Codex. Codex reads the switch only as a direct child of `policy:`
 * and only as the boolean `false`: a quoted "false" is a string, and a deeper key belongs to some other object.
 */
function implicitInvocationOffLine(text) {
  const lines = text.split('\n');
  let inPolicy = false;
  let childIndent = null;
  for (let i = 0; i < lines.length; i++) {
    if (/^\s*#/.test(lines[i])) continue;
    const line = withoutYamlComment(lines[i]);
    if (!line.trim()) continue;
    const indent = line.match(/^ */)[0].length;
    if (indent === 0) {
      inPolicy = /^policy:\s*$/.test(line);
      childIndent = null;
      continue;
    }
    if (!inPolicy) continue;
    childIndent ??= indent;
    if (indent === childIndent && /^\s+allow_implicit_invocation:\s*false\s*$/.test(line)) return i;
  }
  return -1;
}

function codexInvocationPolicy(root, plugin) {
  const dir = join(root, plugin);
  if (!existsSync(join(dir, '.codex-plugin', 'plugin.json'))) return [];
  const hits = [];
  const skillDirs = new Set([
    ...walk(join(dir, 'skills'), (n) => n === 'SKILL.md').map(dirname),
    ...walk(join(dir, 'skills'), (n) => n === 'openai.yaml').map((p) => dirname(dirname(p))),
  ]);
  for (const skillDir of [...skillDirs].sort()) {
    const skillPath = join(skillDir, 'SKILL.md');
    const yamlPath = join(skillDir, 'agents', 'openai.yaml');
    const skill = existsSync(skillPath) ? readFileSync(skillPath, 'utf8') : '';
    const yaml = existsSync(yamlPath) ? readFileSync(yamlPath, 'utf8') : '';
    const humanOnly = frontmatterTrueLine(skill, 'disable-model-invocation');
    const implicitOff = yaml ? implicitInvocationOffLine(yaml) : -1;
    if (humanOnly >= 0 && implicitOff < 0) {
      hits.push({
        file: relative(root, skillPath), line: humanOnly, text: skill.split('\n')[humanOnly],
        fix: `Codex ignores this field: add ${relative(root, yamlPath)} setting policy.allow_implicit_invocation: false`,
      });
    } else if (humanOnly < 0 && implicitOff >= 0) {
      hits.push({
        file: relative(root, yamlPath), line: implicitOff, text: yaml.split('\n')[implicitOff],
        fix: `the skill is human-only on Codex but not on Claude Code: add "disable-model-invocation: true" to ${relative(root, skillPath)}'s frontmatter, or drop this policy`,
      });
    }
  }
  return hits;
}

function antigravitySubagentModel(root, plugin) {
  const hits = [];
  for (const sub of ['skills', 'agents', 'runtime']) {
    for (const file of walk(join(root, plugin, sub), (n) => n.endsWith('.md'))) {
      readFileSync(file, 'utf8').split('\n').forEach((text, line) => {
        if (!/Model:/.test(text)) return;
        const bad = [...text.matchAll(/Model:\s*"([^"]*)"/g)].map((m) => m[1]).filter((v) => !isAllowedAntigravityModel(v));
        if (bad.length) {
          hits.push({ file: relative(root, file), line, text, fix: `"${bad.join('", "')}" is not an allowed Antigravity Model value: use ${ANTIGRAVITY_MODELS.join(' / ')}, an official display name, or <nativeModel>` });
        } else if (/effort/i.test(text)) {
          hits.push({ file: relative(root, file), line, text, fix: 'invoke_subagent takes no effort: drop it from the Model: line' });
        }
      });
    }
  }
  return hits;
}

const QUIRKS = [
  {
    harness: 'Codex',
    quirk: 'invocation policy',
    what: 'Codex does not read disable-model-invocation; it reads policy.allow_implicit_invocation in the skill\'s agents/openai.yaml',
    source: 'issue #720; codex-cli 0.175.0 binary has no parser for disable-model-invocation; Codex\'s own ~/.codex/skills/.system/review-agent/agents/openai.yaml writes policy: allow_implicit_invocation: false',
    check: codexInvocationPolicy,
  },
  {
    harness: 'Antigravity',
    quirk: 'subagent model tier',
    what: 'invoke_subagent\'s Model takes only inherit / flash / pro / flash_lite, an official Gemini display name, or <nativeModel>, and no effort',
    source: 'issue #720 & #822; agy invoke_subagent rejects raw slugs (e.g. gemini-3.1-pro) and accepts aliases or display names mapped by dyna agent tier resolve',
    check: antigravitySubagentModel,
  },
];

/** Every quirk violation in every plugin under `root`, as "file:line  harness/quirk  line  -> fix". */
export function scan(root) {
  const out = [];
  for (const plugin of pluginDirsOf(root)) {
    for (const q of QUIRKS) {
      for (const h of q.check(root, plugin)) {
        out.push(`${h.file}:${h.line + 1}  ${q.harness}/${q.quirk}  ${h.text.trim().slice(0, 120)}  -> ${h.fix}`);
      }
    }
  }
  return out;
}

function fixture(files) {
  const root = mkdtempSync(join(tmpdir(), 'harness-quirk-'));
  for (const [rel, text] of Object.entries(files)) {
    mkdirSync(dirname(join(root, rel)), { recursive: true });
    writeFileSync(join(root, rel), text);
  }
  return root;
}

const manifest = '{"name":"sample","version":"0.1.0"}\n';
const humanOnlySkill = '---\nname: setup\ndescription: x\ndisable-model-invocation: true\n---\n\nbody\n';
const plainSkill = '---\nname: setup\ndescription: x\n---\n\nbody\n';
const policyOff = 'interface:\n  display_name: "Setup"\npolicy:\n  allow_implicit_invocation: false\n';

function withFixture(files, run) {
  const root = fixture(files);
  try { run(root); } finally { rmSync(root, { recursive: true, force: true }); }
}

// ---------- Codex: invocation policy ----------

test('Codex: a human-only skill without agents/openai.yaml is one violation pointing at its SKILL.md', () => {
  withFixture({
    'sample/.claude-plugin/plugin.json': manifest,
    'sample/.codex-plugin/plugin.json': manifest,
    'sample/skills/engineering/setup/SKILL.md': humanOnlySkill,
  }, (root) => {
    const hits = scan(root);
    assert.equal(hits.length, 1, hits.join('\n'));
    assert.match(hits[0], /^sample\/skills\/engineering\/setup\/SKILL\.md:4  Codex\/invocation policy  disable-model-invocation: true  -> .*sample\/skills\/engineering\/setup\/agents\/openai\.yaml/);
  });
});

test('Codex: a human-only skill whose openai.yaml turns implicit invocation off passes', () => {
  withFixture({
    'sample/.codex-plugin/plugin.json': manifest,
    'sample/skills/engineering/setup/SKILL.md': humanOnlySkill,
    'sample/skills/engineering/setup/agents/openai.yaml': policyOff,
  }, (root) => assert.deepEqual(scan(root), []));
});

test('Codex: openai.yaml turning implicit invocation off for a skill not marked human-only is one violation on the yaml', () => {
  withFixture({
    'sample/.codex-plugin/plugin.json': manifest,
    'sample/skills/engineering/setup/SKILL.md': plainSkill,
    'sample/skills/engineering/setup/agents/openai.yaml': policyOff,
  }, (root) => {
    const hits = scan(root);
    assert.equal(hits.length, 1, hits.join('\n'));
    assert.match(hits[0], /^sample\/skills\/engineering\/setup\/agents\/openai\.yaml:4  Codex\/invocation policy  allow_implicit_invocation: false  -> .*disable-model-invocation: true/);
  });
});

test('Codex: openai.yaml with allow_implicit_invocation outside the policy block, or set true, does not count', () => {
  withFixture({
    'sample/.codex-plugin/plugin.json': manifest,
    'sample/skills/a/SKILL.md': humanOnlySkill,
    'sample/skills/a/agents/openai.yaml': 'interface:\n  allow_implicit_invocation: false\n',
    'sample/skills/b/SKILL.md': humanOnlySkill,
    'sample/skills/b/agents/openai.yaml': 'policy:\n  allow_implicit_invocation: true\n',
  }, (root) => assert.equal(scan(root).length, 2));
});

test('Codex: a trailing YAML comment on either marker reads the same as without one', () => {
  const commentedSkill = humanOnlySkill.replace('disable-model-invocation: true', 'disable-model-invocation: true # 只给人调');
  const commentedPolicy = policyOff.replace('allow_implicit_invocation: false', 'allow_implicit_invocation: false # 只给人调');
  withFixture({
    'sample/.codex-plugin/plugin.json': manifest,
    'sample/skills/paired/SKILL.md': commentedSkill,
    'sample/skills/paired/agents/openai.yaml': commentedPolicy,
    'sample/skills/skill-only/SKILL.md': commentedSkill,
    'sample/skills/yaml-only/SKILL.md': plainSkill,
    'sample/skills/yaml-only/agents/openai.yaml': commentedPolicy,
  }, (root) => {
    const hits = scan(root);
    assert.equal(hits.length, 2, hits.join('\n'));
    assert.match(hits[0], /^sample\/skills\/skill-only\/SKILL\.md:4  Codex\/invocation policy  disable-model-invocation: true # 只给人调  -> /);
    assert.match(hits[1], /^sample\/skills\/yaml-only\/agents\/openai\.yaml:4  Codex\/invocation policy  allow_implicit_invocation: false # 只给人调  -> /);
  });
});

test('Codex: a whole-line comment or a blank line inside the policy block does not end it', () => {
  withFixture({
    'sample/.codex-plugin/plugin.json': manifest,
    'sample/skills/comment/SKILL.md': humanOnlySkill,
    'sample/skills/comment/agents/openai.yaml': 'policy:\n# 只给人调用\n  allow_implicit_invocation: false\n',
    'sample/skills/blank/SKILL.md': humanOnlySkill,
    'sample/skills/blank/agents/openai.yaml': 'policy:\n\n  allow_implicit_invocation: false\n',
  }, (root) => assert.deepEqual(scan(root), []));
});

test('Codex: a quoted "false", or the switch nested one level deeper under policy, does not count', () => {
  withFixture({
    'sample/.codex-plugin/plugin.json': manifest,
    'sample/skills/double/SKILL.md': humanOnlySkill,
    'sample/skills/double/agents/openai.yaml': 'policy:\n  allow_implicit_invocation: "false"\n',
    'sample/skills/single/SKILL.md': humanOnlySkill,
    'sample/skills/single/agents/openai.yaml': "policy:\n  allow_implicit_invocation: 'false'\n",
    'sample/skills/nested/SKILL.md': humanOnlySkill,
    'sample/skills/nested/agents/openai.yaml': 'policy:\n  other:\n    allow_implicit_invocation: false\n',
  }, (root) => {
    const hits = scan(root);
    assert.equal(hits.length, 3, hits.join('\n'));
    for (const h of hits) assert.match(h, /SKILL\.md:4  Codex\/invocation policy  disable-model-invocation: true  -> /);
  });
});

test('Codex: a plugin without a Codex manifest is not checked by the Codex row', () => {
  withFixture({
    'sample/.claude-plugin/plugin.json': manifest,
    'sample/skills/engineering/setup/SKILL.md': humanOnlySkill,
    'other/.claude-plugin/plugin.json': manifest,
    'other/skills/x/SKILL.md': plainSkill,
    'other/skills/x/agents/openai.yaml': policyOff,
  }, (root) => assert.deepEqual(scan(root), []));
});

// ---------- Antigravity: subagent model tier ----------

test('Antigravity: a concrete model name and an effort on a Model: line are two violations', () => {
  withFixture({
    'sample/.antigravity-plugin/plugin.json': manifest,
    'sample/runtime/demo.md': '| a | `Model: "gemini-3.1-pro"`，`Workspace: "inherit"` |\n| b | `Model: "flash"`，`effort: "high"` |\n',
  }, (root) => {
    const hits = scan(root);
    assert.equal(hits.length, 2, hits.join('\n'));
    assert.match(hits[0], /^sample\/runtime\/demo\.md:1  Antigravity\/subagent model tier  .*gemini-3\.1-pro.*-> .*inherit \/ flash \/ pro \/ flash_lite/);
    assert.match(hits[1], /^sample\/runtime\/demo\.md:2  Antigravity\/subagent model tier  .*effort.*-> .*drop it/);
  });
});

test('Antigravity: the four tiers, official display names, and <nativeModel> without effort pass, in skills/, agents/ and runtime/', () => {
  withFixture({
    'sample/.claude-plugin/plugin.json': manifest,
    'sample/runtime/demo.md': '`Model: "inherit"`\n`Model: "flash"`\n`Model: "Gemini Helium (High)"`\n`Model: "Orchestrator (Neon)"`\n`Model: "<nativeModel>"`\n',
    'sample/skills/x/SKILL.md': '`Model: "pro"`\n',
    'sample/agents/y.md': '`Model: "flash_lite"`\n',
  }, (root) => assert.deepEqual(scan(root), []));
});

test('Antigravity: raw agy slugs and effort alongside display names or <nativeModel> are still violations', () => {
  withFixture({
    'sample/.antigravity-plugin/plugin.json': manifest,
    'sample/runtime/demo.md': '`Model: "gemini-helium-high"`\n`Model: "Gemini Helium (High)"`, `effort: "high"`\n`Model: "<nativeModel>"`, `effort: "medium"`\n',
  }, (root) => {
    const hits = scan(root);
    assert.equal(hits.length, 3, hits.join('\n'));
    assert.match(hits[0], /gemini-helium-high/);
    assert.match(hits[1], /drop it from the Model: line/);
    assert.match(hits[2], /drop it from the Model: line/);
  });
});

test('Antigravity: skills/ and agents/ are scanned too, other directories are not', () => {
  withFixture({
    'sample/.claude-plugin/plugin.json': manifest,
    'sample/skills/x/references/r.md': '`Model: "gpt-5"`\n',
    'sample/agents/y.md': '`Model: "opus"`\n',
    'sample/evals/z.md': '`Model: "opus"`\n',
  }, (root) => assert.equal(scan(root).length, 2));
});

// ---------- real repository ----------

test('no plugin in this repository violates a known harness quirk', () => {
  assert.ok(pluginDirsOf(repoRoot).includes('idea-loop'));
  const hits = scan(repoRoot);
  assert.deepEqual(hits, [], `\n${hits.join('\n')}`);
});

function copyOfPlugin(plugin) {
  const root = mkdtempSync(join(tmpdir(), 'harness-quirk-real-'));
  for (const sub of [...MANIFEST_DIRS, 'skills', 'agents', 'runtime']) {
    if (existsSync(join(repoRoot, plugin, sub))) cpSync(join(repoRoot, plugin, sub), join(root, plugin, sub), { recursive: true });
  }
  return root;
}

test('the mistakes this guards against go red on a copy of the real plugin', () => {
  const root = copyOfPlugin('idea-loop');
  try {
    assert.deepEqual(scan(root), []);
    rmSync(join(root, 'idea-loop', 'skills', 'engineering', 'setup', 'agents', 'openai.yaml'));
    const runtime = join(root, 'idea-loop', 'runtime', 'orca-antigravity.md');
    const text = readFileSync(runtime, 'utf8');
    const edited = text.replace(/(\| `issue-triager` \|[^\n]*?`TypeName: "self"`)/, '$1，`Model: "gemini-3.1-pro"`');
    assert.notEqual(edited, text, 'issue-triager row with TypeName: "self" not found in orca-antigravity.md');
    writeFileSync(runtime, edited);
    const hits = scan(root);
    assert.equal(hits.length, 2, hits.join('\n'));
    assert.match(hits[0], /^idea-loop\/skills\/engineering\/setup\/SKILL\.md:\d+  Codex\/invocation policy/);
    assert.match(hits[1], /^idea-loop\/runtime\/orca-antigravity\.md:\d+  Antigravity\/subagent model tier  .*issue-triager/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
