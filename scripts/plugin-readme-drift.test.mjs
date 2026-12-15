/**
 * Guard — every in-repo plugin's README.md stays in sync with its `skills/` and `agents/`
 * directory tree, and multi-provider plugin manifests (Claude / Antigravity / Codex) agree
 * on plugin names.
 *
 * Lives under repository-root `scripts/` so it runs in CI and full test suites without
 * interrupting mid-edit workflows in write-file hooks.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const MANIFEST_DIRS = ['.claude-plugin', '.antigravity-plugin', '.codex-plugin'];

function escapeRegExp(s) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function walkFiles(dir) {
  if (!existsSync(dir)) return [];
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walkFiles(p));
    else if (entry.isFile()) out.push(p);
  }
  return out;
}

export function discoverPlugins(rootDir) {
  const plugins = [];
  for (const entry of readdirSync(rootDir, { withFileTypes: true })) {
    if (!entry.isDirectory() || entry.name.startsWith('.')) continue;
    const dir = join(rootDir, entry.name);
    if (MANIFEST_DIRS.some((m) => existsSync(join(dir, m, 'plugin.json')))) {
      plugins.push(entry.name);
    }
  }
  return plugins.sort();
}

function stripFencedCodeBlocks(markdown) {
  const lines = markdown.split('\n');
  let inFence = false;
  return lines
    .map((line) => {
      if (/^\s*```/.test(line)) {
        inFence = !inFence;
        return '';
      }
      return inFence ? '' : line;
    })
    .join('\n');
}

function actualEntriesOf(pluginDir) {
  const skills = new Set(
    walkFiles(join(pluginDir, 'skills'))
      .filter((f) => basename(f) === 'SKILL.md')
      .map((f) => basename(dirname(f))),
  );
  const agents = new Set(
    (existsSync(join(pluginDir, 'agents')) ? readdirSync(join(pluginDir, 'agents')) : [])
      .filter((f) => f.endsWith('.md') && f !== 'README.md')
      .filter((f) => statSync(join(pluginDir, 'agents', f)).isFile())
      .map((f) => f.replace(/\.md$/, '')),
  );
  return { skills, agents };
}

function hasWholeToken(text, token) {
  return new RegExp(`(?<![a-z0-9-])${escapeRegExp(token)}(?![a-z0-9-])`).test(text);
}

/**
 * Extract table rows' first cells under headings matching `headingRe` (stops at the next `## ` heading).
 */
function firstColumnCellsUnder(markdown, headingRe) {
  const lines = stripFencedCodeBlocks(markdown).split('\n');
  const cells = [];
  let inSection = false;
  let sawTableHeader = false;
  for (const line of lines) {
    const h = line.match(/^##\s+(.+?)\s*$/);
    if (h) {
      inSection = headingRe.test(h[1]);
      sawTableHeader = false;
      continue;
    }
    if (!inSection) continue;
    if (/^\s*\|/.test(line)) {
      if (/^\s*\|\s*[-:]+/.test(line)) {
        sawTableHeader = true;
        continue;
      }
      if (!sawTableHeader) continue;
      const parts = line.split('|').slice(1);
      if (parts.length > 0) cells.push(parts[0].trim());
    } else if (sawTableHeader && line.trim() !== '') {
      sawTableHeader = false;
    }
  }
  return cells;
}

function staleEntriesFromReadme(plugin, readme, skills, agents, allPlugins) {
  const violations = [];
  const seen = new Set();
  const push = (msg) => {
    if (!seen.has(msg)) {
      seen.add(msg);
      violations.push(msg);
    }
  };
  const otherPlugins = new Set(allPlugins.filter((p) => p !== plugin));

  // 1. Skills table first column
  for (const cell of firstColumnCellsUnder(readme, /^(?:Skills|The skill)$/i)) {
    // Backticked tokens inside the first column
    const tokens = [
      ...[...cell.matchAll(/`([^`]+)`/g)].map((m) => m[1].trim()),
      ...[...cell.matchAll(/\*\*([^*]+)\*\*/g)].map((m) => m[1].trim()),
    ];
    for (const raw of tokens) {
      const cleaned = raw.replace(/^\//, '');
      const prefixed = cleaned.match(/^([a-z][a-z0-9-]*):([a-z][a-z0-9-]*)$/);
      if (prefixed) {
        const [, pl, slug] = prefixed;
        if (pl === plugin && !skills.has(slug)) {
          push(`${plugin}/README.md: stale skill "${slug}" in Skills table`);
        }
        continue;
      }
      // Bare slug like `uiux-design` or `thumbnail-gen` (skip phrases with spaces or other plugins)
      if (/^[a-z][a-z0-9-]*$/.test(cleaned) && !otherPlugins.has(cleaned) && !skills.has(cleaned)) {
        push(`${plugin}/README.md: stale skill "${cleaned}" in Skills table`);
      }
    }
  }

  // 2. Agents table first column
  for (const cell of firstColumnCellsUnder(readme, /^Agents$/i)) {
    const tokens = [
      ...[...cell.matchAll(/`([^`]+)`/g)].map((m) => m[1].trim()),
      ...[...cell.matchAll(/\*\*([^*]+)\*\*/g)].map((m) => m[1].trim()),
    ];
    for (const raw of tokens) {
      const cleaned = raw.replace(/^\//, '');
      const prefixed = cleaned.match(/^([a-z][a-z0-9-]*):([a-z][a-z0-9-]*)$/);
      if (prefixed) {
        const [, pl, name] = prefixed;
        if (pl === plugin && !agents.has(name)) {
          push(`${plugin}/README.md: stale agent "${name}" in Agents table`);
        }
        continue;
      }
      if (/^[a-z][a-z0-9-]*$/.test(cleaned) && !agents.has(cleaned)) {
        push(`${plugin}/README.md: stale agent "${cleaned}" in Agents table`);
      }
    }
  }

  // 3. Explicit `<plugin>:<name>` references outside fenced code blocks
  const prose = stripFencedCodeBlocks(readme);
  const selfRefRe = new RegExp(`(?<![a-z0-9-<])${escapeRegExp(plugin)}:([a-z][a-z0-9-]*)(?![a-z0-9->])`, 'g');
  for (const m of prose.matchAll(selfRefRe)) {
    const name = m[1];
    if (!skills.has(name) && !agents.has(name)) {
      push(`${plugin}/README.md: stale reference "${plugin}:${name}"`);
    }
  }

  // 4. Explicit `skills/.../<slug>/SKILL.md`, `agents/<name>.md`, and ASCII tree entries
  for (const m of readme.matchAll(/(?:^|[\s(`])skills\/(?:[a-z0-9-]+\/)?([a-z][a-z0-9-]*)\/SKILL\.md\b/gm)) {
    if (!skills.has(m[1])) {
      push(`${plugin}/README.md: stale skill path "${m[1]}/SKILL.md"`);
    }
  }
  for (const m of readme.matchAll(/(?:^|[\s(`])agents\/([a-z][a-z0-9-]*)\.md\b/gm)) {
    if (!agents.has(m[1])) {
      push(`${plugin}/README.md: stale agent path "agents/${m[1]}.md"`);
    }
  }

  // Track ASCII directory tree context (agents/ and skills/) inside Architecture-style blocks
  let treeScope = null;
  let scopeIndent = -1;
  for (const line of readme.split('\n')) {
    const branch = line.match(/^([│\s]*)(?:├──|└──)\s+(.+?)(?:\s+#.*)?$/);
    if (!branch) {
      if (/^\s*```/.test(line) || /^#/.test(line)) {
        treeScope = null;
        scopeIndent = -1;
      }
      continue;
    }
    const indent = branch[1].length;
    const item = branch[2].trim();
    if (indent <= scopeIndent) {
      treeScope = null;
      scopeIndent = -1;
    }
    if (item === 'agents/') {
      treeScope = 'agents';
      scopeIndent = indent;
      continue;
    }
    if (item === 'skills/') {
      treeScope = 'skills';
      scopeIndent = indent;
      continue;
    }
    if (treeScope === 'agents') {
      for (const m of item.matchAll(/\b([a-z][a-z0-9-]*)\.md\b/g)) {
        if (!agents.has(m[1])) {
          push(`${plugin}/README.md: stale agent "${m[1]}.md" in directory tree`);
        }
      }
    } else if (treeScope === 'skills') {
      for (const m of item.matchAll(/\b([a-z][a-z0-9-]*)\/SKILL\.md\b/g)) {
        if (!skills.has(m[1])) {
          push(`${plugin}/README.md: stale skill "${m[1]}/SKILL.md" in directory tree`);
        }
      }
    }
  }

  return violations;
}

export function findPluginReadmeAndManifestViolations(rootDir) {
  const violations = [];
  const plugins = discoverPlugins(rootDir);
  const manifestNamesByPlugin = new Map();

  for (const plugin of plugins) {
    const pluginDir = join(rootDir, plugin);

    // 1. Multi-provider manifest plugin name consistency
    const present = [];
    for (const mDir of MANIFEST_DIRS) {
      const mPath = join(pluginDir, mDir, 'plugin.json');
      if (!existsSync(mPath)) continue;
      const parsed = JSON.parse(readFileSync(mPath, 'utf8'));
      present.push({ mDir, name: parsed.name });
      if (typeof parsed.name !== 'string' || parsed.name.trim() === '') {
        violations.push(`${plugin}/${mDir}/plugin.json: missing or empty plugin name`);
      } else if (parsed.name !== plugin) {
        violations.push(`${plugin}/${mDir}/plugin.json: name "${parsed.name}" does not match directory "${plugin}"`);
      }
    }
    if (present.length > 1) {
      const first = present[0];
      for (const other of present.slice(1)) {
        if (other.name !== first.name) {
          violations.push(
            `${plugin}/${other.mDir}/plugin.json: name "${other.name}" disagrees with ${first.mDir}/plugin.json ("${first.name}")`,
          );
        }
      }
    }
    if (present.length > 0 && typeof present[0].name === 'string') {
      manifestNamesByPlugin.set(plugin, present[0].name);
    }

    // 2. README.md coverage and stale-entry check
    const readmePath = join(pluginDir, 'README.md');
    if (!existsSync(readmePath)) {
      violations.push(`${plugin}/README.md: missing plugin README.md`);
      continue;
    }
    const readme = readFileSync(readmePath, 'utf8');
    const { skills, agents } = actualEntriesOf(pluginDir);

    for (const slug of [...skills].sort()) {
      if (!hasWholeToken(readme, slug)) {
        violations.push(`${plugin}/README.md: missing skill "${slug}"`);
      }
    }
    for (const agent of [...agents].sort()) {
      if (!hasWholeToken(readme, agent)) {
        violations.push(`${plugin}/README.md: missing agent "${agent}"`);
      }
    }
    violations.push(...staleEntriesFromReadme(plugin, readme, skills, agents, plugins));
  }

  // 3. Marketplace plugin name consistency (Claude & Codex)
  const claudeMpPath = join(rootDir, '.claude-plugin', 'marketplace.json');
  const codexMpPath = join(rootDir, '.agents', 'plugins', 'marketplace.json');
  const claudeMp = existsSync(claudeMpPath) ? JSON.parse(readFileSync(claudeMpPath, 'utf8')) : null;
  const codexMp = existsSync(codexMpPath) ? JSON.parse(readFileSync(codexMpPath, 'utf8')) : null;

  for (const [label, mp] of [
    ['.claude-plugin/marketplace.json', claudeMp],
    ['.agents/plugins/marketplace.json', codexMp],
  ]) {
    if (!mp || !Array.isArray(mp.plugins)) continue;
    for (const entry of mp.plugins) {
      if (entry?.source?.source !== 'git-subdir' || !entry?.source?.path) continue;
      const dirName = entry.source.path;
      const manifestName = manifestNamesByPlugin.get(dirName);
      if (manifestName && entry.name !== manifestName) {
        violations.push(`${label}: entry "${entry.name}" disagrees with ${dirName} manifest name "${manifestName}"`);
      }
    }
  }
  if (claudeMp && codexMp && Array.isArray(claudeMp.plugins) && Array.isArray(codexMp.plugins)) {
    const claudeNames = new Set(claudeMp.plugins.map((p) => p.name));
    for (const entry of codexMp.plugins) {
      if (!claudeNames.has(entry.name)) {
        violations.push(`.agents/plugins/marketplace.json: plugin "${entry.name}" not found in .claude-plugin/marketplace.json`);
      }
    }
  }

  return violations;
}

// ---------- temp-dir helpers ----------

function withTempRepo(setup, run) {
  const root = mkdtempSync(join(tmpdir(), 'plugin-readme-drift-'));
  try {
    setup(root);
    run(root);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
}

function writeText(filePath, text) {
  mkdirSync(dirname(filePath), { recursive: true });
  writeFileSync(filePath, text);
}

function writeJson(filePath, value) {
  writeText(filePath, `${JSON.stringify(value, null, 2)}\n`);
}

function seedCleanPlugin(root, name = 'sample') {
  for (const m of MANIFEST_DIRS) {
    writeJson(join(root, name, m, 'plugin.json'), { name, version: '0.1.0' });
  }
  writeJson(join(root, '.claude-plugin', 'marketplace.json'), {
    name: 'test-mp',
    plugins: [{ name, source: { source: 'git-subdir', path: name, ref: 'release' } }],
  });
  writeJson(join(root, '.agents', 'plugins', 'marketplace.json'), {
    name: 'test-mp',
    plugins: [{ name, source: { source: 'git-subdir', path: name, ref: 'release' } }],
  });
  writeText(join(root, name, 'skills', 'alpha', 'SKILL.md'), '---\nname: alpha\ndescription: a\n---\n');
  writeText(join(root, name, 'skills', 'beta', 'SKILL.md'), '---\nname: beta\ndescription: b\n---\n');
  writeText(join(root, name, 'agents', 'worker.md'), '---\nname: worker\ndescription: w\n---\n');
  writeText(
    join(root, name, 'README.md'),
    [
      `# ${name}`,
      '',
      '## Skills',
      '',
      '| Skill | What |',
      '|---|---|',
      `| \`${name}:alpha\` | Alpha |`,
      '| `beta` | Beta |',
      '',
      '## Agents',
      '',
      '| Agent | Role |',
      '|---|---|',
      '| `worker` | Worker |',
      '',
      '## Architecture',
      '',
      '```',
      `${name}/`,
      '├── agents/',
      '│   └── worker.md',
      '└── skills/',
      '    ├── alpha/SKILL.md',
      '    └── beta/SKILL.md',
      '```',
      '',
    ].join('\n'),
  );
}

// ---------- temp-dir fixtures (positive & negative) ----------

test('clean plugin with matching README and multi-provider manifests passes', () => {
  withTempRepo(
    (root) => seedCleanPlugin(root),
    (root) => {
      assert.deepEqual(findPluginReadmeAndManifestViolations(root), []);
    },
  );
});

test('missing skill or agent in README.md is reported', () => {
  withTempRepo(
    (root) => {
      seedCleanPlugin(root);
      writeText(join(root, 'sample', 'skills', 'gamma', 'SKILL.md'), '---\nname: gamma\ndescription: g\n---\n');
      writeText(join(root, 'sample', 'agents', 'scout.md'), '---\nname: scout\ndescription: s\n---\n');
    },
    (root) => {
      const v = findPluginReadmeAndManifestViolations(root);
      assert.ok(v.some((m) => /missing skill "gamma"/.test(m)), v.join('\n'));
      assert.ok(v.some((m) => /missing agent "scout"/.test(m)), v.join('\n'));
    },
  );
});

test('stale deleted skill or agent left in README.md is reported', () => {
  withTempRepo(
    (root) => {
      seedCleanPlugin(root);
      rmSync(join(root, 'sample', 'skills', 'beta'), { recursive: true, force: true });
      rmSync(join(root, 'sample', 'agents', 'worker.md'));
    },
    (root) => {
      const v = findPluginReadmeAndManifestViolations(root);
      assert.ok(v.some((m) => /stale skill "beta"/.test(m)), v.join('\n'));
      assert.ok(v.some((m) => /stale agent "worker"/.test(m)), v.join('\n'));
    },
  );
});

test('multi-provider manifest name mismatch (Claude / Antigravity / Codex / marketplace) is reported', () => {
  withTempRepo(
    (root) => {
      seedCleanPlugin(root);
      writeJson(join(root, 'sample', '.antigravity-plugin', 'plugin.json'), { name: 'sample-agy', version: '0.1.0' });
      writeJson(join(root, 'sample', '.codex-plugin', 'plugin.json'), { name: 'sample-codex', version: '0.1.0' });
      writeJson(join(root, '.agents', 'plugins', 'marketplace.json'), {
        name: 'test-mp',
        plugins: [{ name: 'sample-mp-drift', source: { source: 'git-subdir', path: 'sample', ref: 'release' } }],
      });
    },
    (root) => {
      const v = findPluginReadmeAndManifestViolations(root);
      assert.ok(v.some((m) => /\.antigravity-plugin\/plugin\.json.*sample-agy/.test(m)), v.join('\n'));
      assert.ok(v.some((m) => /\.codex-plugin\/plugin\.json.*sample-codex/.test(m)), v.join('\n'));
      assert.ok(v.some((m) => /\.agents\/plugins\/marketplace\.json.*sample-mp-drift/.test(m)), v.join('\n'));
    },
  );
});

// ---------- real repository ----------

test('all plugins in this repository keep README.md in sync with skills/ and agents/ and agree across multi-provider manifests', () => {
  const plugins = discoverPlugins(repoRoot);
  assert.ok(plugins.length >= 4, `expected at least 4 plugins, found ${plugins.join(', ')}`);
  const violations = findPluginReadmeAndManifestViolations(repoRoot);
  assert.deepEqual(violations, [], `\n${violations.join('\n')}`);
});
