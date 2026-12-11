/**
 * The plugin's manifests, hooks and MCP servers, for the three hosts that read them (Claude Code, Antigravity, Codex):
 * one version and one skills/ + agents/ for all, the two checks on written files, the two MCP servers.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const json = (...p) => JSON.parse(read(...p));

test('the three manifests carry one name, version and description, and the same skills directory', () => {
  const [claude, antigravity, codex] = ['.claude-plugin', '.antigravity-plugin', '.codex-plugin'].map((d) => json(d, 'plugin.json'));
  for (const m of [claude, antigravity, codex]) {
    assert.equal(m.name, 'design-studio');
    assert.equal(m.version, claude.version);
    assert.equal(m.description, claude.description);
  }
  assert.deepEqual(claude.skills, ['./skills/']);
  assert.equal(codex.skills, './skills/');
  assert.equal(codex.mcpServers, './mcp_config.json');
  assert.deepEqual(json('skills.json'), { entries: [{ path: 'skills' }] });
});

test('the hooks of both hosts are the canvas check and the DESIGN.md check, after a write', () => {
  const commands = (entry, launcher) => entry.hooks.map((h) => (assert.equal(h.type, 'command'), assert.ok(h.command.startsWith(launcher), h.command), h.command.slice(launcher.length + 1)));
  const expected = ['design lint --hook', 'design md lint --hook'];
  const claude = json('hooks', 'hooks.json').hooks;
  assert.deepEqual(Object.keys(claude), ['PostToolUse']);
  assert.equal(claude.PostToolUse[0].matcher, 'Write|Edit');
  assert.deepEqual(claude.PostToolUse.flatMap((e) => commands(e, '"${CLAUDE_PLUGIN_ROOT}/libexec/dyna"')), expected);
  const antigravity = json('hooks.json')['design-studio'];
  assert.deepEqual(Object.keys(antigravity), ['PostToolUse']);
  assert.equal(antigravity.PostToolUse[0].matcher, 'write_file|edit_file');
  assert.deepEqual(antigravity.PostToolUse.flatMap((e) => commands(e, './libexec/dyna')), expected);
});

test('the MCP servers are the design archive and Mobbin, for each host', () => {
  assert.deepEqual(json('.mcp.json').mcpServers, {
    'design-archive': { command: '${CLAUDE_PLUGIN_ROOT}/libexec/dyna', args: ['mcp', 'design-archive'] },
    mobbin: { type: 'http', url: 'https://api.mobbin.com/mcp' },
  });
  assert.deepEqual(json('mcp_config.json').mcpServers, {
    'design-archive': { command: './libexec/dyna', args: ['mcp', 'design-archive'] },
    mobbin: { url: 'https://api.mobbin.com/mcp' },
  });
});

test('every agent has a name and a description, and pins no model, effort or tools and no host\'s variable', () => {
  for (const f of readdirSync(join(pluginRoot, 'agents'))) {
    const doc = read('agents', f);
    const front = doc.split(/^---\s*$/m)[1] ?? '';
    assert.match(front, /^name:\s*\S+/m, f);
    assert.match(front, /^description:\s*\S+/m, f);
    assert.doesNotMatch(front, /^(model|effort|tools):/m, f);
    assert.doesNotMatch(doc, /\$\{CLAUDE_PLUGIN_ROOT\}|mcp__plugin_/, f);
  }
  for (const f of ['design-steward.md', 'ui-reviewer.md']) assert.doesNotMatch(read('agents', f), /Skill 工具|Agent 工具|\bsonnet\b|\bopus\b/, f);
});

test('the reference lookup calls Mobbin\'s tools by their short names', () => {
  const lookup = read('skills', 'uiux-design', 'references', 'reference-lookup.md');
  assert.doesNotMatch(lookup, /mcp__plugin_/);
  for (const t of ['search_screens', 'search_flows', 'search_sections']) assert.ok(lookup.includes(`\`${t}\``), t);
});
