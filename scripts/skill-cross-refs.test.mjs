/**
 * Guard — every inline `<plugin>:<skill>` (or agent) reference across all in-repo plugin
 * documents resolves to a real skill or agent of that plugin, and any immediately-following
 * section pointer (`的「…」` / `「…」`) exists in the target document.
 *
 * Lives under repository-root `scripts/` so it runs in CI and full test suites without
 * interrupting mid-edit workflows in write-file hooks.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, dirname, join, relative } from 'node:path';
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

function discoverPlugins(rootDir) {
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

function blankFencedCodeBlocks(markdown) {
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

function anchorsOfFile(filePath) {
  const text = blankFencedCodeBlocks(readFileSync(filePath, 'utf8'));
  const anchors = [];
  for (const m of text.matchAll(/^#{1,6}\s+(.+?)\s*#*$/gm)) {
    anchors.push(m[1].trim());
  }
  for (const m of text.matchAll(/^\s*(?:[-*+]|\d+[.)])?\s*\*\*([^*]+)\*\*/gm)) {
    anchors.push(m[1].trim());
  }
  return anchors;
}

function buildCatalog(rootDir, plugins) {
  const catalog = new Map();
  for (const plugin of plugins) {
    const pluginDir = join(rootDir, plugin);
    const entries = new Map();

    for (const file of walkFiles(join(pluginDir, 'skills')).filter((f) => basename(f) === 'SKILL.md')) {
      const skillDir = dirname(file);
      const slug = basename(skillDir);
      const mdFiles = walkFiles(skillDir).filter((f) => f.endsWith('.md'));
      entries.set(slug, { kind: 'skill', files: mdFiles, anchors: null });
    }

    const agentsDir = join(pluginDir, 'agents');
    if (existsSync(agentsDir)) {
      for (const name of readdirSync(agentsDir)) {
        if (!name.endsWith('.md') || name === 'README.md') continue;
        const full = join(agentsDir, name);
        if (!statSync(full).isFile()) continue;
        entries.set(name.replace(/\.md$/, ''), { kind: 'agent', files: [full], anchors: null });
      }
    }

    catalog.set(plugin, entries);
  }
  return catalog;
}

function getAnchors(entry) {
  if (!entry.anchors) {
    entry.anchors = entry.files.flatMap(anchorsOfFile);
  }
  return entry.anchors;
}

export function scanSkillCrossRefs(rootDir) {
  const plugins = discoverPlugins(rootDir);
  if (plugins.length === 0) return { violations: [], scannedFiles: 0, checkedRefs: 0, checkedSectionRefs: 0 };

  const catalog = buildCatalog(rootDir, plugins);
  const pluginPattern = plugins.map(escapeRegExp).join('|');
  const refRe = new RegExp(`(?<![a-z0-9-<])(${pluginPattern}):([a-z][a-z0-9-]*)(?![a-z0-9->])`, 'g');

  const violations = [];
  let scannedFiles = 0;
  let checkedRefs = 0;
  let checkedSectionRefs = 0;

  for (const plugin of plugins) {
    const pluginDir = join(rootDir, plugin);
    const docs = [
      ...walkFiles(join(pluginDir, 'skills')).filter((f) => f.endsWith('.md')),
      ...walkFiles(join(pluginDir, 'agents')).filter((f) => f.endsWith('.md')),
      ...walkFiles(join(pluginDir, 'references')).filter((f) => f.endsWith('.md')),
      ...walkFiles(join(pluginDir, 'runtime')).filter((f) => f.endsWith('.md')),
      ...(existsSync(join(pluginDir, 'README.md')) ? [join(pluginDir, 'README.md')] : []),
      ...(existsSync(join(pluginDir, 'AGENTS.md')) ? [join(pluginDir, 'AGENTS.md')] : []),
    ];

    for (const file of docs) {
      scannedFiles += 1;
      const text = blankFencedCodeBlocks(readFileSync(file, 'utf8'));
      const rel = relative(rootDir, file);

      for (const m of text.matchAll(refRe)) {
        const [, targetPlugin, targetName] = m;
        const line = text.slice(0, m.index).split('\n').length;
        checkedRefs += 1;

        const target = catalog.get(targetPlugin)?.get(targetName);
        if (!target) {
          violations.push(`${rel}:${line}: unknown ${targetPlugin}:${targetName}`);
          continue;
        }

        const tail = text.slice(m.index + m[0].length, m.index + m[0].length + 80);
        const secMatch = tail.match(/^`?\s*(?:的\s*)?「([^」]+)」/);
        if (secMatch) {
          const section = secMatch[1].trim();
          checkedSectionRefs += 1;
          const anchors = getAnchors(target);
          const found = anchors.some((a) => a === section || a.includes(section));
          if (!found) {
            violations.push(`${rel}:${line}: ${targetPlugin}:${targetName} has no section 「${section}」`);
          }
        }
      }
    }
  }

  return { violations, scannedFiles, checkedRefs, checkedSectionRefs };
}

// ---------- temp-dir helpers ----------

function withTempRepo(setup, run) {
  const root = mkdtempSync(join(tmpdir(), 'skill-cross-refs-'));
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

function seedCrossRefRepo(root) {
  writeText(join(root, 'alpha', '.claude-plugin', 'plugin.json'), '{"name":"alpha","version":"0.1.0"}\n');
  writeText(join(root, 'beta', '.claude-plugin', 'plugin.json'), '{"name":"beta","version":"0.1.0"}\n');
  writeText(
    join(root, 'alpha', 'skills', 'caller', 'SKILL.md'),
    [
      '---',
      'name: caller',
      'description: calls other skills',
      '---',
      '调 `alpha:target` 的「第一步」，再照 `beta:helper`「收尾检查」执行。',
      '也可看 `alpha:target` 的「加粗条目」，派给 `alpha:worker`。',
      '占位符不算：`alpha:<skill>`、`<plugin>:target`。',
      '```md',
      '代码块里的示例不算：`alpha:ghost-in-fence` 的「不存在」。',
      '```',
      '',
    ].join('\n'),
  );
  writeText(
    join(root, 'alpha', 'skills', 'target', 'SKILL.md'),
    ['---', 'name: target', 'description: target', '---', '## 第一步', '内容。', ''].join('\n'),
  );
  writeText(
    join(root, 'alpha', 'skills', 'target', 'references', 'detail.md'),
    ['# 细节', '- **加粗条目**：说明。', ''].join('\n'),
  );
  writeText(
    join(root, 'alpha', 'agents', 'worker.md'),
    ['---', 'name: worker', 'description: worker', '---', '## 交回', ''].join('\n'),
  );
  writeText(
    join(root, 'beta', 'skills', 'helper', 'SKILL.md'),
    ['---', 'name: helper', 'description: helper', '---', '## 收尾检查（详细）', ''].join('\n'),
  );
}

// ---------- temp-dir fixtures (positive & negative) ----------

test('valid cross-skill, cross-agent, section pointers, placeholders and fenced examples pass', () => {
  withTempRepo(
    (root) => seedCrossRefRepo(root),
    (root) => {
      const res = scanSkillCrossRefs(root);
      assert.deepEqual(res.violations, []);
      assert.equal(res.checkedRefs, 4);
      assert.equal(res.checkedSectionRefs, 3);
    },
  );
});

test('dangling <plugin>:<skill> reference is reported with file and line', () => {
  withTempRepo(
    (root) => {
      seedCrossRefRepo(root);
      writeText(
        join(root, 'alpha', 'skills', 'caller', 'SKILL.md'),
        '---\nname: caller\ndescription: c\n---\n调 `alpha:deleted-skill` 和 `beta:missing-agent`。\n',
      );
    },
    (root) => {
      const { violations } = scanSkillCrossRefs(root);
      assert.equal(violations.length, 2, violations.join('\n'));
      assert.match(violations[0], /alpha\/skills\/caller\/SKILL\.md:5: unknown alpha:deleted-skill/);
      assert.match(violations[1], /alpha\/skills\/caller\/SKILL\.md:5: unknown beta:missing-agent/);
    },
  );
});

test('dangling section pointer after an existing <plugin>:<skill> is reported', () => {
  withTempRepo(
    (root) => {
      seedCrossRefRepo(root);
      writeText(
        join(root, 'alpha', 'skills', 'caller', 'SKILL.md'),
        [
          '---',
          'name: caller',
          'description: c',
          '---',
          '照 `alpha:target` 的「已删掉的章节」做。',
          '再看 `alpha:worker`「没有这一节」。',
          '',
        ].join('\n'),
      );
    },
    (root) => {
      const { violations } = scanSkillCrossRefs(root);
      assert.equal(violations.length, 2, violations.join('\n'));
      assert.match(violations[0], /alpha\/skills\/caller\/SKILL\.md:5: alpha:target has no section 「已删掉的章节」/);
      assert.match(violations[1], /alpha\/skills\/caller\/SKILL\.md:6: alpha:worker has no section 「没有这一节」/);
    },
  );
});

test('dangling references in plugin references/, runtime/ and AGENTS.md are also reported', () => {
  withTempRepo(
    (root) => {
      seedCrossRefRepo(root);
      writeText(join(root, 'alpha', 'references', 'shared.md'), '调 `alpha:ghost-ref`。\n');
      writeText(join(root, 'alpha', 'runtime', 'orca.md'), '照 `alpha:target` 的「不存在的小节」做。\n');
      writeText(join(root, 'alpha', 'AGENTS.md'), '入口是 `beta:missing-peer`。\n');
    },
    (root) => {
      const { violations } = scanSkillCrossRefs(root);
      assert.equal(violations.length, 3, violations.join('\n'));
      assert.match(violations[0], /alpha\/references\/shared\.md:1: unknown alpha:ghost-ref/);
      assert.match(violations[1], /alpha\/runtime\/orca\.md:1: alpha:target has no section 「不存在的小节」/);
      assert.match(violations[2], /alpha\/AGENTS\.md:1: unknown beta:missing-peer/);
    },
  );
});

// ---------- real repository ----------

test('all in-repo plugin docs point only at existing <plugin>:<skill|agent> targets and existing sections', () => {
  const res = scanSkillCrossRefs(repoRoot);
  assert.ok(res.scannedFiles > 0, 'expected to scan plugin markdown files');
  assert.ok(res.checkedRefs > 0, 'expected to check cross-skill references');
  assert.ok(res.checkedSectionRefs > 0, 'expected to check section pointers');
  assert.deepEqual(res.violations, [], `\n${res.violations.join('\n')}`);
});
