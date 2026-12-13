/**
 * Guard — plugins in this repository do not ship MCP server configs.
 *
 * External MCP services (OpenSEO, Mobbin) are configured by the runtime so every provider shares one connection
 * and users without a subscription are not prompted to log in; a plugin's own capabilities are exposed through
 * the `dyna` command line rather than wrapped in an MCP server.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

const MANIFEST_DIRS = ['.claude-plugin', '.antigravity-plugin', '.codex-plugin'];
const FORBIDDEN_FILES = ['.mcp.json', 'mcp_config.json'];

function pluginDirsOf(rootDir) {
  const dirs = [];
  for (const entry of readdirSync(rootDir, { withFileTypes: true })) {
    if (!entry.isDirectory() || entry.name.startsWith('.')) continue;
    const dir = join(rootDir, entry.name);
    if (MANIFEST_DIRS.some((m) => existsSync(join(dir, m, 'plugin.json')))) {
      dirs.push(entry.name);
    }
  }
  return dirs.sort();
}

export function findPluginMcpViolations(rootDir) {
  const violations = [];
  for (const plugin of pluginDirsOf(rootDir)) {
    const dir = join(rootDir, plugin);
    for (const file of FORBIDDEN_FILES) {
      if (existsSync(join(dir, file))) {
        violations.push(`${plugin}/${file}: plugins must not bundle MCP config files`);
      }
    }
    for (const manifestDir of MANIFEST_DIRS) {
      const manifestPath = join(dir, manifestDir, 'plugin.json');
      if (!existsSync(manifestPath)) continue;
      const manifest = JSON.parse(readFileSync(manifestPath, 'utf8'));
      if (Object.hasOwn(manifest, 'mcpServers')) {
        violations.push(`${plugin}/${manifestDir}/plugin.json: plugins must not declare mcpServers`);
      }
    }
  }
  return violations;
}

function withTempRoot(setup, run) {
  const root = mkdtempSync(join(tmpdir(), 'plugin-no-mcp-'));
  try {
    setup(root);
    run(root);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
}

function writeJson(filePath, value) {
  mkdirSync(dirname(filePath), { recursive: true });
  writeFileSync(filePath, `${JSON.stringify(value, null, 2)}\n`);
}

// ---------- rule fixtures ----------

test('a clean plugin directory without MCP config files or mcpServers passes', () => {
  withTempRoot(
    (root) => {
      for (const m of MANIFEST_DIRS) {
        writeJson(join(root, 'sample', m, 'plugin.json'), { name: 'sample', version: '0.1.0' });
      }
    },
    (root) => {
      assert.deepEqual(findPluginMcpViolations(root), []);
    },
  );
});

test('a plugin with .mcp.json or mcp_config.json is rejected', () => {
  for (const file of FORBIDDEN_FILES) {
    withTempRoot(
      (root) => {
        writeJson(join(root, 'sample', '.claude-plugin', 'plugin.json'), { name: 'sample', version: '0.1.0' });
        writeJson(join(root, 'sample', file), { mcpServers: {} });
      },
      (root) => {
        const v = findPluginMcpViolations(root);
        assert.equal(v.length, 1, file);
        assert.match(v[0], new RegExp(`sample/${file.replace('.', '\\.')}`));
      },
    );
  }
});

test('a plugin whose Claude, Antigravity or Codex manifest declares mcpServers is rejected', () => {
  for (const manifestDir of MANIFEST_DIRS) {
    withTempRoot(
      (root) => {
        writeJson(join(root, 'sample', manifestDir, 'plugin.json'), {
          name: 'sample',
          version: '0.1.0',
          mcpServers: './mcp_config.json',
        });
      },
      (root) => {
        const v = findPluginMcpViolations(root);
        assert.equal(v.length, 1, manifestDir);
        assert.match(v[0], new RegExp(`sample/${manifestDir.replace('.', '\\.')}/plugin\\.json.*mcpServers`));
      },
    );
  }
});

test('a non-plugin directory is ignored', () => {
  withTempRoot(
    (root) => {
      writeJson(join(root, 'not-a-plugin', '.mcp.json'), { mcpServers: {} });
    },
    (root) => {
      assert.deepEqual(findPluginMcpViolations(root), []);
    },
  );
});

// ---------- real repository ----------

test('no plugin in this repository ships MCP config files or declares mcpServers', () => {
  const plugins = pluginDirsOf(repoRoot);
  assert.ok(plugins.length >= 5, `expected at least 5 plugins, found ${plugins.join(', ')}`);
  assert.ok(plugins.includes('seo-expert'), `expected seo-expert in ${plugins.join(', ')}`);
  const violations = findPluginMcpViolations(repoRoot);
  assert.deepEqual(violations, [], `\n${violations.join('\n')}`);
});

test('idea-loop README no longer lists the removed dyna mcp module or design-studio MCP configs', () => {
  const readme = readFileSync(join(repoRoot, 'idea-loop', 'README.md'), 'utf8');
  assert.doesNotMatch(readme, /design-studio's,\s*with its MCP configs/i);
  assert.doesNotMatch(readme, /`mcp`\s*\([^)]*MCP server\)/i);
});
