/**
 * The plugin's manifests, hooks and docs, for the three hosts that read them (Claude Code, Antigravity, Codex):
 * one version and one skills/ + agents/ for all, the two checks on written files, no bundled MCP servers.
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
    assert.equal(m.name, 'design-studio');
    assert.equal(m.version, claude.version);
    assert.equal(m.description, claude.description);
    assert.equal(m.mcpServers, undefined);
  }
  assert.deepEqual(claude.skills, ['./skills/']);
  assert.equal(codex.skills, './skills/');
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

test('the plugin ships no MCP config files', () => {
  assert.equal(existsSync(join(pluginRoot, '.mcp.json')), false);
  assert.equal(existsSync(join(pluginRoot, 'mcp_config.json')), false);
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
  for (const f of ['designer-master.md']) assert.doesNotMatch(read('agents', f), /Skill 工具|Agent 工具|\bsonnet\b|\bopus\b/, f);
});

test('the reference lookup calls Mobbin\'s tools by their short names and treats Mobbin as runtime-configured', () => {
  const lookup = read('skills', 'design-overall', 'references', 'reference-lookup.md');
  assert.doesNotMatch(lookup, /mcp__plugin_/);
  assert.doesNotMatch(lookup, /插件自带/);
  for (const t of ['search_screens', 'search_flows', 'search_sections']) assert.ok(lookup.includes(`\`${t}\``), t);
});

test('the reference lookup calls TasteLabs tools by their short names, keeps them out of other skills, and treats TasteLabs as runtime-configured', () => {
  const lookupRel = join('skills', 'design-overall', 'references', 'reference-lookup.md');
  const lookup = read(lookupRel);
  const tasteTools = ['search', 'get_search_result', 'get_webapp_flow_steps', 'get_deck_slides'];
  assert.match(lookup, /^## 库：TasteLabs$/m);
  assert.doesNotMatch(lookup, /mcp__plugin_/);
  assert.doesNotMatch(lookup, /插件自带/);
  for (const t of tasteTools) assert.ok(lookup.includes(`\`${t}\``), t);
  assert.match(lookup, /没有 TasteLabs 参考图：TasteLabs 没连上/);

  const leaked = [];
  for (const file of walkMarkdown(join(pluginRoot, 'skills'))) {
    if (file === lookupRel) continue;
    const text = read(file);
    for (const t of tasteTools) {
      if (text.includes(`\`${t}\``)) leaked.push(`${file}: \`${t}\``);
    }
  }
  assert.deepEqual(leaked, [], `TasteLabs tool names leaked outside reference-lookup.md:\n${leaked.join('\n')}`);

  const crossSkillRefLinks = [];
  for (const file of walkMarkdown(join(pluginRoot, 'skills'))) {
    if (file.startsWith(join('skills', 'design-overall') + '/')) continue;
    const text = read(file);
    if (/\.\.\/[^\s)]*reference-lookup\.md/.test(text)) crossSkillRefLinks.push(file);
  }
  assert.deepEqual(crossSkillRefLinks, [], `Other skills must invoke design-studio:design-overall instead of reading its private reference-lookup.md directly:\n${crossSkillRefLinks.join('\n')}`);
});

test('plugin docs carry no design-archive MCP tool names', () => {
  const mcpTool = /\bdesign_(?:page|state|journey|diff|refs|keyword|affected)\b|\bdesign_\*/;
  const hits = [];
  for (const file of walkMarkdown(pluginRoot)) {
    const lines = read(file).split('\n');
    lines.forEach((line, i) => {
      if (mcpTool.test(line)) hits.push(`${file}:${i + 1}  ${line.trim()}`);
    });
  }
  assert.deepEqual(hits, [], `\n${hits.join('\n')}`);
});
