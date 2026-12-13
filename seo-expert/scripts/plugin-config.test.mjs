/**
 * The plugin's manifests, hooks and docs, for the three hosts that read them (Claude Code, Antigravity, Codex):
 * one name, version and description across all three, the PreToolUse and PostToolUse build checks, no bundled MCP servers.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const json = (...p) => JSON.parse(read(...p));
const walkMarkdown = (dir) => readdirSync(dir).flatMap((name) => {
  const full = join(dir, name);
  if (statSync(full).isDirectory()) return walkMarkdown(full);
  return name.endsWith('.md') ? [relative(pluginRoot, full)] : [];
});

test('the three manifests carry one name, version and description, and the same skills directory', () => {
  const [claude, antigravity, codex] = ['.claude-plugin', '.antigravity-plugin', '.codex-plugin'].map((d) => json(d, 'plugin.json'));
  for (const m of [claude, antigravity, codex]) {
    assert.equal(m.name, 'seo-expert');
    assert.equal(m.version, claude.version);
    assert.equal(m.description, claude.description);
    assert.equal(m.mcpServers, undefined);
  }
  assert.deepEqual(claude.skills, ['./skills/']);
  assert.equal(codex.skills, './skills/');
  assert.deepEqual(json('skills.json'), { entries: [{ path: 'skills' }] });
});

test('the hooks of both hosts run seo check --hook on PreToolUse and PostToolUse via libexec/dyna', () => {
  const commands = (entry, launcher) => entry.hooks.map((h) => (assert.equal(h.type, 'command'), assert.ok(h.command.startsWith(launcher), h.command), h.command.slice(launcher.length + 1)));
  const expected = ['seo check --hook'];

  const claude = json('hooks', 'hooks.json').hooks;
  assert.deepEqual(Object.keys(claude), ['PreToolUse', 'PostToolUse']);
  for (const event of ['PreToolUse', 'PostToolUse']) {
    assert.equal(claude[event][0].matcher, 'Bash');
    assert.deepEqual(claude[event].flatMap((e) => commands(e, '"${CLAUDE_PLUGIN_ROOT}/libexec/dyna"')), expected);
  }

  const antigravity = json('hooks.json')['seo-expert'];
  assert.deepEqual(Object.keys(antigravity), ['PreToolUse', 'PostToolUse']);
  for (const event of ['PreToolUse', 'PostToolUse']) {
    assert.equal(antigravity[event][0].matcher, 'run_command');
    assert.deepEqual(antigravity[event].flatMap((e) => commands(e, './libexec/dyna')), expected);
  }
});

test('the plugin ships no MCP config files', () => {
  assert.equal(existsSync(join(pluginRoot, '.mcp.json')), false);
  assert.equal(existsSync(join(pluginRoot, 'mcp_config.json')), false);
});

test('skills and references carry no host-specific plugin variables or mcp__plugin_ prefixes', () => {
  const hits = [];
  for (const file of walkMarkdown(join(pluginRoot, 'skills'))) {
    const lines = read(file).split('\n');
    lines.forEach((line, i) => {
      if (/\$\{CLAUDE_PLUGIN_ROOT\}|mcp__plugin_/.test(line)) {
        hits.push(`${file}:${i + 1}  ${line.trim()}`);
      }
    });
  }
  assert.deepEqual(hits, [], `\n${hits.join('\n')}`);
});

test('the plugin ships all 13 skills and 6 direction agents', () => {
  const skills = readdirSync(join(pluginRoot, 'skills'), { withFileTypes: true })
    .filter((d) => d.isDirectory() && existsSync(join(pluginRoot, 'skills', d.name, 'SKILL.md')))
    .map((d) => d.name)
    .sort();
  assert.deepEqual(skills, [
    'competitor-analysis', 'cover', 'keyword-clustering', 'keyword-research', 'og',
    'seo-audit', 'seo-coach', 'seo-geo', 'seo-outreach', 'seo-publish', 'seo-scan', 'seo-setup', 'seo-writing',
  ]);
  const agents = readdirSync(join(pluginRoot, 'agents'))
    .filter((f) => f.endsWith('.md'))
    .map((f) => f.slice(0, -3))
    .sort();
  assert.deepEqual(agents, [
    'backlink-analyst', 'geo-analyst', 'keyword-miner', 'page-optimizer', 'results-analyst', 'technical-auditor',
  ]);
});
