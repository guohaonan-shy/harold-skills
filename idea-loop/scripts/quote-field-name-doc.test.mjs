// The human's own words are called 原话 everywhere a design flow records them (intent entries, quote fields,
// retro candidates), so the person sees one word across the reports. 原文 names something else (a quoted
// text, a rule's original wording), never the human's words.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

function walk(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, out);
    else if (p.endsWith('.md')) out.push(p);
  }
  return out;
}

test('no agent or skill file calls the human\'s words 原文', () => {
  const bad = [];
  for (const f of [...walk(join(root, 'agents')), ...walk(join(root, 'skills'))]) {
    const text = readFileSync(f, 'utf8');
    for (const m of text.matchAll(/人的原文|人原文|批示原文|人对草稿的批示原文/g)) bad.push(`${relative(root, f)}: ${m[0]}`);
  }
  assert.deepEqual(bad, []);
});
