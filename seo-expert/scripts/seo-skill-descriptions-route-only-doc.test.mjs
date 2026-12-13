/**
 * Tripwire — every model-invocable seo-expert skill's description routes only.
 *
 * Convention (AGENTS.md 「SKILL.md 编写约定」 §1): a model-invocable skill's description says what it is plus a trigger
 * per branch; no flow, no artifact shape or destination.
 *
 * SEO_SKILLS_DIR points the test at another copy of skills/ (used to watch it fail on pre-change text).
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const skillsDir = process.env.SEO_SKILLS_DIR ?? join(pluginRoot, 'skills');

const ARTIFACT_WORDS = ['人在场时', '发现清单', '草稿箱', '表单', '报告', '打标'];

const slugs = readdirSync(skillsDir, { withFileTypes: true })
  .filter((e) => e.isDirectory() && existsSync(join(skillsDir, e.name, 'SKILL.md')))
  .map((e) => e.name)
  .sort();

test('at least seo-setup and seo-publish exist under skills/', () => {
  assert.ok(slugs.includes('seo-setup'), `missing seo-setup in ${slugs.join(', ')}`);
  assert.ok(slugs.includes('seo-publish'), `missing seo-publish in ${slugs.join(', ')}`);
});

for (const slug of slugs) {
  test(`${slug}: description has no flow or artifact, and keeps a trigger`, () => {
    const raw = readFileSync(join(skillsDir, slug, 'SKILL.md'), 'utf8');
    const front = raw.split(/^---\s*$/m)[1] ?? '';
    if (/^disable-model-invocation:\s*true\b/m.test(front)) return;
    const match = front.match(/^description:\s*(.*)$/m);
    assert.ok(match && match[1].trim(), `${slug} missing description`);
    const d = match[1].trim();
    for (const w of ARTIFACT_WORDS) assert.ok(!d.includes(w), `${slug} description mentions 「${w}」: ${d}`);
    assert.match(d, /时用/, `${slug} description has no trigger: ${d}`);
  });
}
