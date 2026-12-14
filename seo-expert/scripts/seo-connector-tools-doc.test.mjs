/**
 * Pins the connector-tool conventions for seo-expert: all six direction agents use `disallowedTools` instead of a
 * `tools:` whitelist so renamed connectors still work; no agent or skill spells a plugin-named connector tool;
 * seo-scan pre-approves the four `mcp__openseo__*` full names, recognizes OpenSEO by short names `whoami` +
 * `get_project_context`, and stops in four cases with no superseded branch; the plugin declares no MCP server.
 *
 * SEO_DOCS_ROOT points the test at another copy of the plugin (e.g. pre-change text), to see it fail there first.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => (existsSync(join(root, ...p)) ? readFileSync(join(root, ...p), 'utf8') : '');
const body = (doc) => doc.split(/^---\s*$/m).slice(2).join('---');
const frontmatter = (doc) => doc.split(/^---\s*$/m)[1] ?? '';
const field = (doc, name) => frontmatter(doc).match(new RegExp(`^${name}:\\s*(.*)$`, 'm'))?.[1]?.trim();

function walk(dir) {
  const abs = join(root, dir);
  if (!existsSync(abs)) return [];
  return readdirSync(abs).flatMap((name) => {
    const p = join(abs, name);
    return statSync(p).isDirectory() ? walk(relative(root, p)) : [relative(root, p)];
  });
}

function section(doc, title) {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
}

const CONNECTOR_AGENTS = ['technical-auditor', 'page-optimizer', 'keyword-miner', 'backlink-analyst', 'geo-analyst', 'results-analyst'];

const SCAN_DOC = read('skills', 'seo-scan', 'SKILL.md');
const SCAN = body(SCAN_DOC);
const README = read('README.md');

test('the six connector agents have no tools: line and disallow Edit, NotebookEdit and Agent', () => {
  for (const name of CONNECTOR_AGENTS) {
    const doc = read('agents', `${name}.md`);
    assert.ok(doc, `${name}: agents/${name}.md exists`);
    assert.equal(field(doc, 'tools'), undefined, `${name}: no tools: whitelist`);
    assert.equal(field(doc, 'disallowedTools'), 'Edit, NotebookEdit, Agent', `${name}: disallowedTools`);
  }
});

test('no agent whitelists a plugin-named connector tool, and no agent body spells a plugin-named tool', () => {
  const agents = walk('agents').filter((f) => f.endsWith('.md'));
  assert.ok(agents.length >= 6, 'found the six direction agent definitions');
  for (const f of agents) {
    const doc = read(f);
    assert.doesNotMatch(field(doc, 'tools') ?? '', /mcp__plugin_/, `${f}: tools line`);
    assert.doesNotMatch(body(doc), /mcp__plugin_/, `${f}: body`);
  }
});

test('no skill spells a plugin-named connector tool; seo-scan pre-approves the four mcp__openseo__ full names', () => {
  for (const f of walk('skills').filter((x) => x.endsWith('.md'))) {
    assert.doesNotMatch(read(f), /mcp__plugin_/, f);
  }
  const allowed = field(SCAN_DOC, 'allowed-tools') ?? '';
  for (const t of ['whoami', 'get_project_context', 'update_project_context', 'find_serp_competitors']) {
    assert.ok(allowed.split(/,\s*/).includes(`mcp__openseo__${t}`), `allowed-tools has mcp__openseo__${t}`);
  }
  assert.doesNotMatch(allowed, /mcp__plugin_/, 'allowed-tools has no plugin-named OpenSEO tool');
  assert.equal(allowed.match(/mcp__openseo__/g)?.length, 4, 'exactly the four');
});

test('the plugin declares no MCP server, openseo included', () => {
  for (const f of ['.mcp.json', 'mcp_config.json']) assert.ok(!existsSync(join(root, f)), f);
});

test('seo-scan 开场: 认 OpenSEO sits before the project context and judges by the short names', () => {
  assert.match(section(SCAN, '开场'), /references\/opening\.md/);
  const open = read('skills', 'seo-scan', 'references', 'opening.md');
  const at = open.search(/认 OpenSEO/);
  assert.ok(at >= 0, 'no 认 OpenSEO step in 开场');
  assert.ok(open.search(/get_project_context`（`projectId`）/) > at, '认 OpenSEO comes before reading the project context');
  const step = open.slice(at, open.search(/\n4\. /) > at ? open.search(/\n4\. /) : undefined);
  assert.match(step, /同时带 `whoami` 和 `get_project_context`/);
  assert.match(step, /往下/);
  assert.match(step, /一个都没有/);
  assert.match(step, /不派子代理/);
  assert.match(step, /stops\.md/);
});

test('seo-scan has no 被顶替 branch anywhere, and stops in four cases (three at the opening)', () => {
  for (const f of walk(join('skills', 'seo-scan')).filter((x) => x.endsWith('.md'))) {
    assert.doesNotMatch(read(f), /顶替/, f);
  }
  assert.match(SCAN, /只有四种情形停下：开场的三种/);
  assert.ok(!/只有五种情形停下/.test(SCAN));
});

test('seo-scan: the OpenSEO stop shape says OpenSEO is not connected and points at the HTTP MCP endpoint', () => {
  const stopsDoc = read('skills', 'seo-scan', 'references', 'stops.md');
  const stops = SCAN + stopsDoc;
  assert.match(stops, /停下：OpenSEO 没连上/);
  assert.match(stopsDoc, /https:\/\/app\.openseo\.so\/mcp/);
  assert.doesNotMatch(stops, /插件自带/);
});

test('README: seo-scan mentions whoami and get_project_context, and agents use disallowedTools', () => {
  const scanRow = README.split('\n').find((l) => l.startsWith('| `seo-scan` |')) ?? '';
  assert.ok(scanRow, 'seo-scan row exists in README');
  assert.match(scanRow, /`whoami` and `get_project_context`/);
  assert.match(README, /`disallowedTools`/);
});
