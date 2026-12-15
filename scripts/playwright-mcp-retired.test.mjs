/**
 * Guard — the agent's own browser is `playwright-cli`, one named session per task, so nothing the agent reads names
 * a Playwright MCP tool or the browser lock parallel sessions used to take turns on.
 *
 * `dyna design archive sections` prints code the session runs with `playwright-cli run-code --filename`, and
 * `dyna design flow compose` prints how to take the shot when the project has no playwright. Their help, errors,
 * notes and the comments of the code they print are read by the agent, so an MCP tool name there sends it to a
 * browser it should not use. The same goes for every Markdown file of idea-loop, design-studio and seo-expert.
 * `evals/` is left out: its cases and annotations quote past sessions as they ran.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

const SOURCES = [
  { dir: 'dyna/internal/design/sections', pick: (n) => n.endsWith('.go') && !n.endsWith('_test.go') },
  { dir: 'dyna/internal/design/sections/js', pick: (n) => n.endsWith('.js') },
  { dir: 'dyna/internal/design/flow', pick: (n) => n.endsWith('.go') && !n.endsWith('_test.go') },
];

const RETIRED_IN_DOCS = [/dyna ui lock/, /browser\.lock/, /mcp__playwright/, /browser_run_code_unsafe/];
const RETIRED = [...RETIRED_IN_DOCS, /browser_evaluate/, /browser_navigate/, /Playwright MCP/i, /只能[^，。]*工作区/];
const DOC_DIRS = ['idea-loop', 'design-studio', 'seo-expert'];

const hitsIn = (rootDir, file, patterns) =>
  readFileSync(file, 'utf8').split('\n').flatMap((line, i) =>
    patterns.some((re) => re.test(line)) ? [`${relative(rootDir, file)}:${i + 1}: ${line.trim()}`] : []);

export function findRetiredBrowserNames(rootDir) {
  const hits = [];
  for (const { dir, pick } of SOURCES) {
    const abs = join(rootDir, dir);
    for (const name of readdirSync(abs).filter(pick).sort()) hits.push(...hitsIn(rootDir, join(abs, name), RETIRED));
  }
  return hits;
}

export function findRetiredBrowserNamesInDocs(rootDir) {
  const hits = [];
  const walk = (dir) => {
    for (const e of readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
      const abs = join(dir, e.name);
      if (e.isDirectory()) {
        if (e.name !== 'evals' && e.name !== 'node_modules') walk(abs);
      } else if (e.name.endsWith('.md')) hits.push(...hitsIn(rootDir, abs, RETIRED_IN_DOCS));
    }
  };
  for (const d of DOC_DIRS) walk(join(rootDir, d));
  return hits;
}

test('sections and flow-compose name no Playwright MCP tool in their help, errors, notes or printed code', () => {
  const hits = findRetiredBrowserNames(repoRoot);
  assert.deepEqual(hits, [], `these lines still send the agent to the Playwright MCP:\n${hits.join('\n')}`);
});

test('no Markdown in idea-loop, design-studio or seo-expert names the browser lock or a Playwright MCP tool', () => {
  const hits = findRetiredBrowserNamesInDocs(repoRoot);
  assert.deepEqual(hits, [], `these lines still send the agent to the browser lock or the Playwright MCP:\n${hits.join('\n')}`);
});
