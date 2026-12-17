/**
 * Tripwire — a shelved design: 「这块界面先不做」 moves the working directory to docs/design/pending/ as it is, and the
 * start of design-overall finds it again, asks, and resumes from a copy. The rule is written in this skill.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = join(dirname(fileURLToPath(import.meta.url)), '..', 'skills', 'design-overall');
const read = (...p) => readFileSync(join(dir, ...p), 'utf8');

test('先不做: moved as it is, never over an existing one, not committed, and the caller is told where and why', () => {
  const line = read('references', 'after-freeze.md').split('\n').find((l) => l.startsWith('**这块界面先不做**'));
  assert.ok(line, 'after-freeze.md has no 「这块界面先不做」');
  assert.match(line, /原样挪到 `docs\/design\/pending\/<设计名>\/`/);
  assert.match(line, /目标已存在就停下问人，不覆盖/);
  assert.match(line, /不提交/);
  assert.match(line, /交回挪到了哪、人说的那句暂缓理由/);
  assert.match(read('SKILL.md'), /\| 「这块界面先不做」 \|/);
});

test('before starting: looks in pending/, asks the human, and resumes from a copy that leaves the shelved one', () => {
  const skill = read('SKILL.md');
  const opening = skill.slice(skill.indexOf('## 开工前'), skill.indexOf('## 起步'));
  assert.match(opening, /`<项目目录>\/docs\/design\/pending\/`[^\n]*问人要不要接着做/);
  assert.match(opening, /resume\.md[^\n]*「从暂缓的设计接着做」/);
  const resume = read('references', 'resume.md');
  assert.match(resume, /## 从暂缓的设计接着做\n\n[^\n]*复制回 `docs\/design\/tmp\/<设计名>\/`（`pending\/` 那份留着）/);
});
