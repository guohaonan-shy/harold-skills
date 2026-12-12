/**
 * Tripwire — the design process directory is located from the project directory (docs/spec/skills-read-home, ticket 06).
 *
 * `${CLAUDE_PROJECT_DIR}` in skill text becomes the main checkout in a worktree session, and is empty in a Bash
 * environment; neither is where the design files are. The behaviour is skill text, so this reads the text: it catches someone
 * putting the variable back. design-studio checks its own text the same way.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

function markdownUnder(dir) {
  const out = [];
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) out.push(...markdownUnder(p));
    else if (name.endsWith('.md')) out.push(p);
  }
  return out;
}

test('no skill or agent text builds a path from CLAUDE_PROJECT_DIR', () => {
  const hits = [];
  for (const top of ['skills', 'agents']) {
    for (const file of markdownUnder(join(pluginRoot, top))) {
      readFileSync(file, 'utf8').split('\n').forEach((line, i) => {
        if (line.includes('CLAUDE_PROJECT_DIR')) hits.push(`${relative(pluginRoot, file)}:${i + 1}`);
      });
    }
  }
  assert.deepEqual(hits, [], `CLAUDE_PROJECT_DIR is the main checkout in a worktree session and empty in Bash: ${hits.join(', ')}`);
});
