/**
 * Pins that seo-writing's brief branch settles the angle by recommendation when unattended
 * (「AI 照推荐定」) while a human asking directly still decides it, and that seo-setup points at its references.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const path = (...p) => join(root, ...p);
const read = (...p) => readFileSync(path(...p), 'utf8');

const BRIEF = read('skills', 'seo-writing', 'references', 'brief.md');
const SETUP = read('skills', 'seo-setup', 'SKILL.md');

function section(doc, title) {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
}

test('brief reference step 4: unattended drafting settles the angle by recommendation; a human asking for a brief decides it', () => {
  const s = section(BRIEF, '4\\. 判意图、类型、能补什么');
  const line = s.split('\n').find((l) => l.startsWith('- **角度候选**'));
  assert.ok(line, 'the 角度候选 line is there');
  assert.match(line, /无人值守（托管）起草时角度照推荐定/);
  assert.match(line, /AI 照推荐定/, 'the basis is written as 「AI 照推荐定」');
  assert.match(line, /人直接要[^\n]*照旧留给人定/, 'a human asking directly keeps deciding');
});

test('brief reference step 6: unattended drafting settles the angle by recommendation, human asking directly decides', () => {
  const s = section(BRIEF, '6\\. 写进去');
  assert.match(s, /无人值守（托管）起草时角度照推荐定/);
  assert.match(s, /AI 照推荐定/);
  assert.match(s, /人直接要的 brief 照旧由人定/);
});

test('brief reference: the intro and the template heading do not say the angle is always left to the human', () => {
  const intro = BRIEF.split('\n## ')[0];
  assert.doesNotMatch(intro, /它不替人定选题角度和论点：给出候选和推荐，由人在 grill 里定。/);
  assert.match(intro, /无人值守（托管）起草时照推荐定/);
  assert.ok(!/#### 角度候选（需要人定）/.test(BRIEF), 'the template heading no longer says 需要人定 unconditionally');
});

test('seo-setup: ai-visibility reference is reachable by a pointer and carries the tracker tools', () => {
  assert.ok(SETUP.includes('references/ai-visibility.md'), 'seo-setup points at ai-visibility.md');
  assert.ok(existsSync(path('skills', 'seo-setup', 'references', 'ai-visibility.md')), 'references/ai-visibility.md exists');
  const tracker = read('skills', 'seo-setup', 'references', 'ai-visibility.md');
  for (const t of ['get_ai_visibility_tracker', 'estimate_ai_visibility_cost', 'save_ai_visibility_tracker', 'set_ai_visibility_schedule', 'appendResearchLog']) {
    assert.ok(tracker.includes(t), `ai-visibility.md keeps ${t}`);
  }
});
