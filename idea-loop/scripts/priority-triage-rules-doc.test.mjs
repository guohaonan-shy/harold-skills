/**
 * Tripwire — four-tier priority (P0/P1/P2/P3), daytime triage filtering, and narrowed triage / in-design gates.
 *
 * Spec priority-triage-rules (issue #640), ticket 02. Before: priority only had P0/P1/P2 (Linear Low collapsed into
 * no priority), issue-triager had no criteria for P1/P2/P3 and routed every UI or non-single-obvious-fix issue to
 * triage, daytime triage dispatch handed out unassigned P2 / unprioritized issues, and to-spec added `### 前端交互`
 * for any UI interaction.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');

const triager = read('agents', 'issue-triager.md');
const triage = read('skills', 'engineering', 'issue-triage', 'SKILL.md');
const seoRouting = read('skills', 'seo', 'seo-scan', 'references', 'routing.md');
const dispatch = read('skills', 'engineering', 'issue-dispatch', 'SKILL.md');
const issues = read('skills', 'engineering', 'issues', 'SKILL.md');
const githubRef = read('skills', 'engineering', 'issues', 'references', 'github.md');
const linearRef = read('skills', 'engineering', 'issues', 'references', 'linear.md');
const openIssueRef = read('skills', 'engineering', 'issues', 'references', 'open-issue.md');
const trackerGh = read('skills', 'engineering', 'setup', 'references', 'issue-tracker.md');
const trackerLin = read('skills', 'engineering', 'setup', 'references', 'issue-tracker-linear.md');
const trackerWrite = read('skills', 'engineering', 'setup', 'references', 'tracker-write.md');
const setupQuestions = read('skills', 'engineering', 'setup', 'references', 'questions.md');
const toSpec = read('skills', 'engineering', 'to-spec', 'SKILL.md');
const session = read('skills', 'engineering', 'issue-session', 'SKILL.md');
const draftSpec = read('skills', 'engineering', 'issue-session', 'references', 'draft-spec.md');
const handBack = read('skills', 'engineering', 'issue-session', 'references', 'hand-back.md');
const nightMode = read('skills', 'engineering', 'issue-session', 'references', 'night-mode.md');

test('issue-triager reads 本期焦点, defines P1/P2/P3, outputs P1|P2|P3|null, and narrows triage vs todo', () => {
  assert.match(triager, /ISSUE_TRACKER\.md.*本期焦点|本期焦点.*ISSUE_TRACKER\.md/);
  assert.match(triager, /"priority": "P1\|P2\|P3\|null"/);
  for (const token of ['P1', 'P2', 'P3', 'DESIGN.md', 'GLOSSARY.md', '可逆', '精细 UI 设计', '改页面布局', '用户路径', '只由我做']) {
    assert.ok(triager.includes(token), `issue-triager.md missing「${token}」`);
  }
  assert.doesNotMatch(triager, /修法只有一种显然的做法，不碰 UI、不加新能力/);
});

test('issue-triage and seo-scan routing accept P1/P2/P3 and reflect daytime triage priority filtering', () => {
  assert.match(triage, /P1 \/ P2 \/ P3|P1\|P2\|P3/);
  assert.match(triage, /指派给本人.*P0.*P1|P0 \/ P1/);
  assert.match(seoRouting, /P1.*P2.*P3/);
});

test('issue-dispatch orders P0→P1→P2→P3→none and filters daytime triage to mine or P0/P1 while keeping in-design and todo unfiltered', () => {
  assert.match(dispatch, /P0 → P1 → P2 → P3 → 没有优先级/);
  assert.match(dispatch, /triage[^\n]*指派给本人[^\n]*P0 \/ P1|triage[^\n]*P0 \/ P1/);
  assert.match(dispatch, /in-design[^\n]*todo[^\n]*不过滤|不过滤[^\n]*P2 \/ P3/);
});

test('issues skill and platform references cover four-tier P0/P1/P2/P3, Linear P3=4/none=0, and triage filtering', () => {
  assert.match(issues, /P0 \/ P1 \/ P2 \/ P3/);
  assert.match(issues, /priority:P3|priority:P0`–`P3|priority:P0.*P3/);
  assert.match(githubRef, /priority:P3/);
  assert.match(githubRef, /triage[^\n]*P0 \/ P1|指派给本人/);
  assert.match(openIssueRef, /--priority=<P0\|P1\|P2\|P3>/);
  assert.match(linearRef, /\|\s*P3\s*\|\s*4（Low）\s*\|/);
  assert.match(linearRef, /\|\s*没有\s*\|\s*0（No priority）\s*\|/);
  assert.doesNotMatch(linearRef, /0（No priority）和 4（Low）/);
  assert.match(linearRef, /P0 → P1 → P2 → P3 → 没有/);
  assert.match(linearRef, /triage[^\n]*P0 \/ P1|priority[^\n]*1 或 2/);
});

test('setup templates include four-tier priority, triage filter summary, ## 本期焦点, priority:P3, and focus question', () => {
  for (const [name, text] of [['issue-tracker.md', trackerGh], ['issue-tracker-linear.md', trackerLin]]) {
    assert.match(text, /^## 本期焦点$/m, `${name} missing ## 本期焦点`);
    assert.match(text, /P0 → P1 → P2 → P3 → 无优先级|P0 → P1 → P2 → P3 → 没有优先级/, `${name} missing 4-tier sort order`);
    for (const p of ['**P0**', '**P1**', '**P2**', '**P3**']) {
      assert.ok(text.includes(p), `${name} missing ${p}`);
    }
    assert.match(text, /triage[^\n]*P0.*P1/, `${name} missing daytime triage filter`);
  }
  assert.match(trackerGh, /priority:P3/);
  assert.match(trackerLin, /P3\s*=\s*Low/);
  assert.doesNotMatch(trackerLin, /No priority 与 Low 都按「没有」排/);
  assert.match(trackerWrite, /priority:P3/);
  assert.match(setupQuestions, /本期焦点/);
});

test('to-spec narrows ### 前端交互 to layout/flow/new-page/DESIGN.md-gap changes and issue-session aligns wording', () => {
  assert.match(toSpec, /改页面布局/);
  assert.match(toSpec, /改用户路径/);
  assert.match(toSpec, /新增页面/);
  assert.match(toSpec, /DESIGN\.md/);
  assert.match(toSpec, /改前.*改后截图/);
  for (const [name, text] of [['issue-session', session], ['draft-spec', draftSpec], ['hand-back', handBack], ['night-mode', nightMode]]) {
    assert.match(text, /前端交互|精细 UI 设计/, `${name} not aligned with narrowed UI design gate`);
  }
});
