import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

// Guards the wording rule behind issue comments: public issue comments carry zero hidden markers
// (comment IDs are tracked in `<docs>/raw/issues/<n>.json`, outdated comments are deleted via `--supersede` / `clean`),
// and nothing posted on a PR is signed "posted by Claude". Historical markers survive only where dyna recognises them
// or where named as the legacy form (a line that says 旧).

const ROOT = fileURLToPath(new URL('..', import.meta.url));
// Historical markers are still defined in dyna so older comments remain recognised on read/clean/supersede.
const GO_STATE = fileURLToPath(new URL('../../dyna/internal/issues/state.go', import.meta.url));
const GO_STATE_SRC = readFileSync(GO_STATE, 'utf8');
const AI_MARKER = (GO_STATE_SRC.match(/const AIMarker = "([^"]+)"/) || [])[1];
const LEGACY_HTML_MARKER = (GO_STATE_SRC.match(/const legacyHTMLMarker = "([^"]+)"/) || [])[1];
test('dyna defines historical comment markers (const AIMarker and legacyHTMLMarker in dyna/internal/issues/state.go)', () => {
  assert.ok(AI_MARKER, 'dyna/internal/issues/state.go has no `const AIMarker = "…"`');
  assert.ok(LEGACY_HTML_MARKER, 'dyna/internal/issues/state.go has no `const legacyHTMLMarker = "…"`');
});
const OLD_PREFIX = '🤖 idea-loop：';
const SIGNATURE = '由 Claude 代发';
const AS_HUMAN = '以人的身份';

function files(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'evals' || name.startsWith('.')) continue;
    const p = join(dir, name);
    if (statSync(p).isDirectory()) files(p, out);
    else if (/\.(md|mjs|json)$/.test(name)) out.push(p);
  }
  return out;
}

const all = files(ROOT).map((p) => ({ rel: relative(ROOT, p), lines: readFileSync(p, 'utf8').split('\n') }));
const isTest = (rel) => rel.endsWith('.test.mjs');
const RECOGNISES_OLD = new Set(['scripts/comment-marker-doc.test.mjs']);

test('the old 「🤖 idea-loop：」 prefix is written only where it is recognised, or named as the old form (旧)', () => {
  const hits = [];
  for (const f of all) {
    if (RECOGNISES_OLD.has(f.rel)) continue;
    f.lines.forEach((l, i) => {
      if (l.includes(OLD_PREFIX) && !l.includes('旧')) hits.push(`${f.rel}:${i + 1}`);
    });
  }
  assert.deepEqual(hits, []);
});

test('the legacy HTML comment marker is written only where it is named as the old form (旧)', () => {
  const hits = [];
  for (const f of all) {
    if (RECOGNISES_OLD.has(f.rel)) continue;
    f.lines.forEach((l, i) => {
      if (l.includes(LEGACY_HTML_MARKER) && !l.includes('旧')) hits.push(`${f.rel}:${i + 1}`);
    });
  }
  assert.deepEqual(hits, []);
});

test('nothing in the plugin says a comment is posted on Claude\'s behalf or in a person\'s name', () => {
  const hits = [];
  for (const f of all) {
    if (isTest(f.rel)) continue;
    f.lines.forEach((l, i) => {
      if (l.includes(SIGNATURE) || l.includes(AS_HUMAN)) hits.push(`${f.rel}:${i + 1}`);
    });
  }
  assert.deepEqual(hits, []);
});

// The comment rule (zero body markers, comment IDs in `<docs>/raw/issues/<号>.json`, delete-old-post-new via `--supersede`,
// manual cleanup via `dyna issues clean`, internal triage/pause handoff in `<docs>/raw/issues/<号>.md`) lives once in `issues` 「评论」.
test('the comment rule is written once in issues 「评论」 (zero markers, --supersede, clean, raw/issues home notes) and no doc references dyna issues hide or active markers', () => {
  const issues = all.find((f) => f.rel === 'skills/engineering/issues/SKILL.md').lines.join('\n');
  const section = issues.slice(issues.indexOf('## 评论'), issues.indexOf('## blocked by'));
  assert.ok(!section.includes(AI_MARKER), 'issues 「评论」 must not instruct writing AIMarker into comment bodies');
  assert.match(section, /零隐藏标记/, 'issues 「评论」 must state zero hidden markers in public comments');
  assert.match(section, /dyna issues note/);
  assert.match(section, /<docs>\/raw\/issues\/<号>\.json/, 'issues 「评论」 must state comment ID tracking in home');
  assert.match(section, /<docs>\/raw\/issues\/<号>\.md/, 'issues 「评论」 must state private triage/pause notes in home');
  assert.match(section, /--supersede/, 'issues 「评论」 must point to --supersede');
  assert.match(section, /dyna issues clean/, 'issues 「评论」 must point to dyna issues clean');
  assert.doesNotMatch(section, /dyna issues hide/, 'issues 「评论」 must not mention removed dyna issues hide');
  assert.match(section, /dyna issues show/, 'issues 「评论」 must point state/branch/spec/PR reads to dyna issues show');

  const github = all.find((f) => f.rel === 'skills/engineering/issues/references/github.md').lines.join('\n');
  assert.ok(!github.includes(AI_MARKER), 'github.md must not instruct writing AIMarker');
  assert.doesNotMatch(github, /minimizeComment/, 'github.md must not state minimizeComment hiding');
  assert.match(github, /DELETE \/repos\/\{owner\}\/\{repo\}\/issues\/comments\/\{id\}/, 'github.md must state REST DELETE for --supersede / clean');

  const linear = all.find((f) => f.rel === 'skills/engineering/issues/references/linear.md').lines.join('\n');
  assert.ok(!linear.includes(AI_MARKER), 'linear.md must not instruct writing AIMarker');
  assert.doesNotMatch(linear, /commentResolve/, 'linear.md must not state commentResolve hiding');
  assert.match(linear, /commentDelete/, 'linear.md must state GraphQL commentDelete for --supersede / clean');

  for (const rel of ['skills/engineering/issue-session/SKILL.md', 'skills/engineering/issue-dispatch/references/morning-summary.md', 'skills/engineering/issue-session/references/draft-spec.md', 'agents/issue-triager.md']) {
    const text = all.find((f) => f.rel === rel).lines.join('\n');
    assert.match(text, /`idea-loop:issues` 的「评论」/, `${rel} must point at issues 「评论」`);
    assert.ok(!text.includes(AI_MARKER), `${rel} must not write the ${AI_MARKER} marker out`);
  }

  const hideHits = [];
  const markerHits = [];
  for (const f of all) {
    if (isTest(f.rel)) continue;
    f.lines.forEach((l, i) => {
      if (l.includes('dyna issues hide')) hideHits.push(`${f.rel}:${i + 1}`);
      if (l.includes(AI_MARKER) && !l.includes('旧')) markerHits.push(`${f.rel}:${i + 1}`);
    });
  }
  assert.deepEqual(hideHits, [], 'no plugin doc may reference removed dyna issues hide');
  assert.deepEqual(markerHits, [], 'no plugin doc may write AIMarker outside a legacy (旧) mention');
});

test('no script usage text or posting-identity note still says a prefix is added or that Claude hides behind the human', () => {
  const STALE = [/with the AI prefix/, /never appear as written by the human/, /never speaks as the human/, /saying up front that Claude posted/, /不会显得是人本人/, /以项目 bot 的身份发/];
  const hits = [];
  for (const f of all) {
    if (isTest(f.rel)) continue;
    f.lines.forEach((l, i) => {
      if (STALE.some((re) => re.test(l))) hits.push(`${f.rel}:${i + 1}`);
    });
  }
  assert.deepEqual(hits, []);
});

test('no test writes the comment marker out: they all take it from AIMarker in dyna', () => {
  const hits = [];
  for (const f of all) {
    if (!isTest(f.rel)) continue;
    f.lines.forEach((l, i) => {
      if (l.includes(AI_MARKER)) hits.push(`${f.rel}:${i + 1}`);
    });
  }
  assert.deepEqual(hits, []);
});
