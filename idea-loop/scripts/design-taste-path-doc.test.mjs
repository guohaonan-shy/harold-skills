/**
 * Tripwire — idea-loop passes the personal taste file path (`TASTE.md` at home root) into design-studio when
 * delegating design, commits it with `freeze.json`'s `files` when approved, and documents `TASTE.md` in the
 * shared device-map template.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

function section(text, title) {
  const m = text.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |$(?![\\s\\S]))`, 'm'));
  return m ? m[1] : null;
}

function fenced(text, title) {
  const at = text.search(new RegExp(`^## ${title}\\s*$`, 'm'));
  assert.ok(at >= 0, `no 「${title}」 section`);
  const m = text.slice(at).match(/```markdown\n([\s\S]*?)\n```/);
  assert.ok(m, `「${title}」 has no fenced markdown block`);
  return m[1];
}

const designSession = read('skills', 'engineering', 'issue-session', 'references', 'design-session.md');
const homeMaps = read('skills', 'productivity', 'wiki-conventions', 'references', 'home-maps.md');

test('design-session.md passes home root TASTE.md path into design-studio', () => {
  const give = section(designSession, '给什么');
  assert.ok(give, 'design-session.md has no 「给什么」 section');
  assert.match(give, /TASTE\.md/, '「给什么」 must pass the personal TASTE.md path');
  assert.match(give, /home 根目录|<home>\/TASTE\.md/, '「给什么」 must locate TASTE.md at home root');
});

test('design-session.md commits approved TASTE.md changes with freeze.json files to home', () => {
  const writeSpec = section(designSession, '写进 spec');
  assert.ok(writeSpec, 'design-session.md has no 「写进 spec」 section');
  assert.match(writeSpec, /freeze\.json[^\n]*`files`[^\n]*TASTE\.md/, 'commit step must include TASTE.md via freeze.json files');
});

test('home-maps.md device map template documents TASTE.md at home root', () => {
  const template = fenced(homeMaps, '设备地图模板');
  const line = template.split('\n').find((l) => l.startsWith('- `TASTE.md`'));
  assert.ok(line, 'device map template has no `- `TASTE.md`` line');
  assert.match(line, /品味/, 'the TASTE.md line must explain what it holds');
  assert.ok([...template].length <= 2000, `device map template is ${[...template].length} characters`);
});
