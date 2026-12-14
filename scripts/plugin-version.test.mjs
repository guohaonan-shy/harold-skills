/**
 * Guard — a development PR does not change any plugin's `version`.
 *
 * Plugin versions are raised by the daily release, once per day for each plugin that changed since the last
 * release; a PR that raised its own version would take a number the release is about to give out, and two PRs
 * would collide on it. This file lives at the repo root (not inside any plugin) because the rule is about how this
 * repo ships, and a test inside a plugin would ship to every project that installs it.
 *
 * Base ref defaults to `origin/main`; set PLUGIN_VERSION_BASE to compare against another ref. The versions are
 * compared at the fork point, so a release merged into the base after the branch forked is not this branch's change.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { execFileSync } from 'node:child_process';
import { findViolations, compareVersions } from './plugin-version.mjs';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

// ---------- pure function ----------

const RULE = /版本由每日发版升，开发 PR 不改/;

test('a plugin with changes and its version untouched is fine', () => {
  assert.deepEqual(
    findViolations({ baseVersions: { 'idea-loop': '0.2.0-beta.35', 'ai-eval': '0.0.4' }, currentVersions: { 'idea-loop': '0.2.0-beta.35', 'ai-eval': '0.0.4' } }),
    [],
  );
});

test('a raised version is red, naming the plugin, both versions and the rule', () => {
  const v = findViolations({ baseVersions: { 'idea-loop': '0.2.0-beta.35' }, currentVersions: { 'idea-loop': '0.2.0-beta.36' } });
  assert.equal(v.length, 1);
  assert.match(v[0], /idea-loop/);
  assert.match(v[0], /0\.2\.0-beta\.35/);
  assert.match(v[0], /0\.2\.0-beta\.36/);
  assert.match(v[0], RULE);
});

test('a lowered or unparsable version is red too', () => {
  assert.equal(findViolations({ baseVersions: { 'ai-eval': '0.0.4' }, currentVersions: { 'ai-eval': '0.0.3' } }).length, 1);
  assert.match(findViolations({ baseVersions: { 'ai-eval': '0.0.4' }, currentVersions: { 'ai-eval': 'next' } })[0], /next/);
});

test('two plugins, only one version changed: only that one is reported', () => {
  const v = findViolations({
    baseVersions: { 'idea-loop': '0.2.0-beta.35', 'content-creator': '0.0.3' },
    currentVersions: { 'idea-loop': '0.2.0-beta.35', 'content-creator': '0.0.4' },
  });
  assert.equal(v.length, 1);
  assert.match(v[0], /content-creator/);
  assert.doesNotMatch(v[0], /idea-loop/);
});

test('a plugin that does not exist on the base yet (new plugin) brings its own first version', () => {
  assert.deepEqual(findViolations({ baseVersions: { 'idea-loop': '0.2.0-beta.35' }, currentVersions: { 'idea-loop': '0.2.0-beta.35', 'new-plugin': '0.1.0' } }), []);
});

test('versions compare as three numeric segments, not as strings', () => {
  assert.equal(compareVersions('0.1.10', '0.1.9') > 0, true);
  assert.equal(compareVersions('0.2.0', '0.1.99') > 0, true);
  assert.equal(compareVersions('1.0.0', '0.99.99') > 0, true);
  assert.equal(compareVersions('0.1.14', '0.1.14'), 0);
});

test('a prerelease suffix sorts after the previous release and before its own release', () => {
  assert.equal(compareVersions('0.2.0-beta.1', '0.1.50') > 0, true);
  assert.equal(compareVersions('0.2.0', '0.2.0-beta.1') > 0, true);
  assert.equal(compareVersions('0.2.0-beta.2', '0.2.0-beta.1') > 0, true);
  assert.equal(compareVersions('0.2.0-beta.10', '0.2.0-beta.2') > 0, true);
  assert.equal(compareVersions('0.2.0-rc.1', '0.2.0-beta.9') > 0, true);
  assert.equal(compareVersions('0.2.0-beta.1', '0.2.0-beta.1'), 0);
});

// ---------- real repository state ----------

const git = (...args) =>
  execFileSync('git', args, { cwd: repoRoot, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });

test('no plugin version on this branch differs from the fork point', (t) => {
  const baseRef = process.env.PLUGIN_VERSION_BASE || 'origin/main';
  try {
    git('rev-parse', '--verify', '--quiet', `${baseRef}^{commit}`);
  } catch {
    t.skip(`base ref ${baseRef} does not exist (no fetch yet?); cannot tell what changed, so the check is skipped`);
    return;
  }
  const fork = git('merge-base', 'HEAD', baseRef).trim();

  const currentVersions = {};
  for (const name of readdirSync(repoRoot)) {
    const manifest = join(repoRoot, name, '.claude-plugin', 'plugin.json');
    if (existsSync(manifest)) currentVersions[name] = JSON.parse(readFileSync(manifest, 'utf8')).version;
  }
  const baseVersions = {};
  for (const name of Object.keys(currentVersions)) {
    try {
      baseVersions[name] = JSON.parse(git('show', `${fork}:${name}/.claude-plugin/plugin.json`)).version;
    } catch {
      // not there at the fork point: a new plugin
    }
  }

  const violations = findViolations({ baseVersions, currentVersions, baseRef });
  assert.deepEqual(violations, [], `\n${violations.join('\n')}`);
});

test('every plugin with multi-provider manifests keeps .claude-plugin, .antigravity-plugin, and .codex-plugin versions and names in sync', () => {
  const providerDirs = ['.antigravity-plugin', '.codex-plugin'];
  for (const name of readdirSync(repoRoot)) {
    const claudePath = join(repoRoot, name, '.claude-plugin', 'plugin.json');
    if (!existsSync(claudePath)) continue;
    const claude = JSON.parse(readFileSync(claudePath, 'utf8'));
    for (const dir of providerDirs) {
      const otherPath = join(repoRoot, name, dir, 'plugin.json');
      if (!existsSync(otherPath)) continue;
      const other = JSON.parse(readFileSync(otherPath, 'utf8'));
      assert.equal(other.name, claude.name, `${name}/${dir}/plugin.json name (${other.name}) != .claude-plugin/plugin.json (${claude.name})`);
      assert.equal(other.version, claude.version, `${name}/${dir}/plugin.json version (${other.version}) != .claude-plugin/plugin.json (${claude.version})`);
    }
  }
});

test('.agents/plugins/marketplace.json entries install from release, same source as the Claude marketplace, and point to existing Codex plugin manifests', () => {
  const mpPath = join(repoRoot, '.agents', 'plugins', 'marketplace.json');
  assert.ok(existsSync(mpPath), 'missing .agents/plugins/marketplace.json');
  const mp = JSON.parse(readFileSync(mpPath, 'utf8'));
  assert.ok(Array.isArray(mp.plugins) && mp.plugins.length > 0, 'marketplace.json has no plugins');
  const claudeMp = JSON.parse(readFileSync(join(repoRoot, '.claude-plugin', 'marketplace.json'), 'utf8'));
  for (const entry of mp.plugins) {
    const claudeEntry = claudeMp.plugins.find((p) => p.name === entry.name);
    assert.ok(claudeEntry, `${entry.name}: not in .claude-plugin/marketplace.json`);
    assert.deepEqual(entry.source, claudeEntry.source, `${entry.name}: source differs from .claude-plugin/marketplace.json`);
    assert.equal(entry.source.ref, 'release', `${entry.name}: must install from the release branch`);
    const pluginDir = join(repoRoot, entry.source.path);
    const codexManifest = join(pluginDir, '.codex-plugin', 'plugin.json');
    assert.ok(existsSync(codexManifest), `${entry.name}: missing ${codexManifest}`);
    const parsed = JSON.parse(readFileSync(codexManifest, 'utf8'));
    assert.equal(parsed.name, entry.name, `${entry.name}: manifest name mismatch`);
  }
});
