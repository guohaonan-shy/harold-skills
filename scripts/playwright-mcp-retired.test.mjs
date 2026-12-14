/**
 * Guard — the agent's own browser is `playwright-cli`, so what dyna prints for it names no Playwright MCP tool.
 *
 * `dyna design archive sections` prints code the session runs with `playwright-cli run-code --filename`, and
 * `dyna design flow compose` prints how to take the shot when the project has no playwright. Their help, errors,
 * notes and the comments of the code they print are read by the agent, so an MCP tool name there sends it to a
 * browser it should not use.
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

const RETIRED = [/mcp__playwright/, /browser_run_code_unsafe/, /browser_evaluate/, /browser_navigate/, /Playwright MCP/i, /只能[^，。]*工作区/];

export function findRetiredBrowserNames(rootDir) {
  const hits = [];
  for (const { dir, pick } of SOURCES) {
    const abs = join(rootDir, dir);
    for (const name of readdirSync(abs).filter(pick).sort()) {
      const file = join(abs, name);
      readFileSync(file, 'utf8').split('\n').forEach((line, i) => {
        if (RETIRED.some((re) => re.test(line))) hits.push(`${relative(rootDir, file)}:${i + 1}: ${line.trim()}`);
      });
    }
  }
  return hits;
}

test('sections and flow-compose name no Playwright MCP tool in their help, errors, notes or printed code', () => {
  const hits = findRetiredBrowserNames(repoRoot);
  assert.deepEqual(hits, [], `these lines still send the agent to the Playwright MCP:\n${hits.join('\n')}`);
});
