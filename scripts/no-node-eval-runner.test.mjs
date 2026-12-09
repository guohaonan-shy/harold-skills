/**
 * Guard — skill evals run through `dyna eval` (`replay`, `route`, `ablate`).
 *
 * The plugin's `skills/`, `agents/`, `README.md`, `evals/` annotations, and the repository `AGENTS.md` must not
 * reference `retro-replay.mjs`, `route.mjs`, or `dyna retro install`, and `idea-loop/evals/retro/` and
 * `idea-loop/evals/route/` must hold no `.mjs` runner scripts.
 *
 * EVAL_DOCS_PLUGIN_ROOT and ROOT_AGENTS_MD override the scanned paths.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const pluginRoot = process.env.EVAL_DOCS_PLUGIN_ROOT ?? join(repoRoot, 'idea-loop');
const agentsMd = process.env.ROOT_AGENTS_MD ?? join(repoRoot, 'AGENTS.md');

const BANNED = [
  { name: 'retro-replay.mjs', re: /retro-replay\.mjs/ },
  { name: 'route.mjs', re: /route\.mjs/ },
  { name: 'dyna retro install', re: /dyna retro install/ },
];

function walkMarkdown(dir) {
  if (!existsSync(dir)) return [];
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) return walkMarkdown(full);
    return name.endsWith('.md') ? [full] : [];
  });
}

function scanFiles(files, baseDir) {
  const hits = [];
  for (const full of files) {
    if (!existsSync(full)) continue;
    const rel = relative(baseDir, full);
    const lines = readFileSync(full, 'utf8').split('\n');
    lines.forEach((line, i) => {
      for (const { name, re } of BANNED) {
        if (re.test(line)) {
          hits.push(`${rel}:${i + 1} [${name}] ${line.trim().slice(0, 120)}`);
        }
      }
    });
  }
  return hits;
}

function walkAnnotations(evalsDir) {
  if (!existsSync(evalsDir)) return [];
  const out = [];
  for (const group of readdirSync(evalsDir)) {
    const casesDir = join(evalsDir, group, 'cases');
    if (!existsSync(casesDir) || !statSync(casesDir).isDirectory()) continue;
    for (const name of readdirSync(casesDir)) {
      const notes = join(casesDir, name, 'annotations.md');
      if (existsSync(notes)) out.push(notes);
    }
  }
  return out;
}

test('plugin skills/, agents/, README.md, evals annotations and repo AGENTS.md no longer mention retro-replay.mjs, route.mjs or dyna retro install', () => {
  const files = [
    ...walkMarkdown(join(pluginRoot, 'skills')),
    ...walkMarkdown(join(pluginRoot, 'agents')),
    join(pluginRoot, 'README.md'),
    join(pluginRoot, 'evals', 'retro', 'README.md'),
    ...walkAnnotations(join(pluginRoot, 'evals')),
    agentsMd,
  ];
  const hits = scanFiles(files, repoRoot);
  assert.deepEqual(hits, [], `仍存在旧 Node 执行器或 dyna retro install 引用：\n${hits.join('\n')}`);
});

test('idea-loop/evals/retro/ and idea-loop/evals/route/ hold no .mjs runner scripts', () => {
  const leftover = [];
  for (const sub of ['retro', 'route']) {
    const dir = join(pluginRoot, 'evals', sub);
    if (!existsSync(dir)) continue;
    for (const name of readdirSync(dir)) {
      if (name.endsWith('.mjs')) leftover.push(`idea-loop/evals/${sub}/${name}`);
    }
  }
  assert.deepEqual(leftover, [], `仍残留 Node 执行器脚本：\n${leftover.join('\n')}`);
});
