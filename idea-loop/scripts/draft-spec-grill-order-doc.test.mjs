/**
 * Pins draft-spec after the triage session started talking before writing: the reference describes only the paths a
 * session still walks. 「跟人定要 grill 的」 no longer has the old "write the spec, then push and wait for the human"
 * paragraph; the three ways a triage talk ends (write or fix the spec's marks, not doing it, set aside) sit in step 4
 * of 「先跟人谈清」; 「功能级的标『需要 grill』」 says who marks (the todo session) and who does not (the triage session).
 *
 * DRAFT_SPEC_DOCS_ROOT points the test at another copy of the plugin (e.g. the text before the change), to see it fail
 * there first.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.DRAFT_SPEC_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const DRAFT_SPEC = readFileSync(join(root, 'skills', 'engineering', 'issue-session', 'references', 'draft-spec.md'), 'utf8');

/** The body of `## <title>` (up to the next `## ` heading), or '' when the heading is missing. */
function section(doc, title) {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
}

test('「跟人定要 grill 的」 has no "push, wait for the human, then settle each mark" paragraph any more', () => {
  const s = section(DRAFT_SPEC, '跟人定要 grill 的');
  assert.ok(s.length > 0, 'the section is still there');
  assert.doesNotMatch(s, /其余的 issue/);
  assert.doesNotMatch(s, /停下等人/);
  assert.doesNotMatch(s, /都定完了/);
});

test('「跟人定要 grill 的」: a spec with 「前端交互」 is talked through with the human in 「先跟人谈清」', () => {
  const s = section(DRAFT_SPEC, '跟人定要 grill 的');
  assert.match(s, /有「前端交互」小节[^\n]*triage 会话[^\n]*「先跟人谈清」/);
});

/** Step 4 of 「先跟人谈清」: from `4. ` to the end of the section. */
function step4() {
  const s = section(DRAFT_SPEC, '先跟人谈清（triage 会话）');
  const i = s.search(/^4\. /m);
  return i >= 0 ? s.slice(i) : '';
}

test('「先跟人谈清」 step 4: talked through → to-spec; an existing spec turns 「待定」 into decisions and drops the 「需要 grill」 line', () => {
  const s = step4();
  assert.match(s, /idea-loop:to-spec/);
  assert.match(s, /「待定」[^\n]*人的原话[^\n]*删掉「待定」/);
  assert.match(s, /删掉「需要 grill」那一行/);
  assert.match(s, /User Stories 和测试决策一起改/);
});

test('「先跟人谈清」 step 4: not doing it → canceled with the human\'s words and the out-of-scope record, then 收尾', () => {
  const s = step4();
  assert.match(s, /人决定不做[^\n]*`dyna issues set <docs> canceled <号> --comment=<人的原话>`/);
  assert.match(s, /<docs>\/records\/out-of-scope\/<slug>\.md/);
  assert.match(s, /`commit` 到 home/);
  assert.match(s, /删掉这份 spec 的目录[^\n]*「收尾」/);
});

test('「先跟人谈清」 step 4: set aside → the session\'s 「先放着」; no jump to 「跟人定要 grill 的」', () => {
  const s = step4();
  assert.match(s, /人说先放着[^\n]*「先放着」/);
  assert.doesNotMatch(s, /照「跟人定要 grill 的」/);
});

test('「功能级的标『需要 grill』」 says the todo session marks and the triage session does not', () => {
  const s = section(DRAFT_SPEC, '功能级的标「需要 grill」');
  assert.ok(s.length > 0, 'the section is still there');
  assert.match(s, /todo 会话起草时标/);
  assert.match(s, /triage 会话[^\n]*不标/);
});
