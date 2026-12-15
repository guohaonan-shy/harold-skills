/**
 * Tripwire — on Linear, every issue read and write goes through `dyna issues`, the same commands as on GitHub.
 * The plugin's skills, agent definitions and README name no Linear connector tool and no "use the Linear MCP" way;
 * `linear.md` keeps only what a session cannot find by running `--help` (what each field is on Linear, the priority
 * numbers, the key). A duplicate is one `set canceled --duplicate-of` command, written in the issues skill's state table.
 * The PreToolUse guard stops a connector write at run time; this keeps the documents from telling a session to try one.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

function walkMd(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walkMd(p, out);
    else if (name.endsWith('.md')) out.push(p);
  }
  return out;
}

const TOOLS = ['save_issue', 'list_issues', 'get_issue', 'list_teams', 'save_comment', 'list_issue_statuses', 'list_issue_labels', 'get_team', 'list_comments'];
const PHRASES = ['Linear MCP', 'Linear 的 MCP', '用 MCP 开'];
// "Linear 用 MCP", "Linear 上用 MCP 打": a clause sending a Linear write to a connector, whatever words sit between.
const LINEAR_USES_MCP = /Linear[^。；，\n]{0,10}用\s*MCP/;

test('skills, agent definitions and the README name no Linear connector tool and no "use the Linear MCP" way', () => {
  const files = [...walkMd(join(root, 'skills')), ...walkMd(join(root, 'agents')), join(root, 'README.md')];
  const hits = [];
  for (const f of files) {
    const rel = relative(root, f).split('\\').join('/');
    readFileSync(f, 'utf8').split('\n').forEach((line, i) => {
      for (const tool of TOOLS) if (new RegExp(`\\b${tool}\\b`).test(line)) hits.push(`${rel}:${i + 1}: ${tool}`);
      for (const phrase of PHRASES) if (line.includes(phrase)) hits.push(`${rel}:${i + 1}: ${phrase}`);
      if (LINEAR_USES_MCP.test(line)) hits.push(`${rel}:${i + 1}: ${line.match(LINEAR_USES_MCP)[0]}`);
    });
  }
  assert.deepEqual(hits, []);
});

test('a duplicate is one command: linear.md no longer writes duplicateOf, the issues skill writes --duplicate-of', () => {
  assert.doesNotMatch(read('skills', 'engineering', 'issues', 'references', 'linear.md'), /duplicateOf/);
  assert.match(read('skills', 'engineering', 'issues', 'SKILL.md'), /\| canceled \|[^\n]*--duplicate-of/);
});
