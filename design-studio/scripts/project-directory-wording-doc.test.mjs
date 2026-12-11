/**
 * Tripwire — the design process files live in the project directory, and whoever starts a design agent hands it that
 * directory as an absolute path.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (p) => readFileSync(join(root, p), 'utf8');
const archiveDocs = readdirSync(join(root, 'skills', 'design-archive'), { recursive: true }).filter((f) => f.endsWith('.md')).map((f) => join('skills', 'design-archive', f));

// ui-master looks at a screenshot and reads no project file (its prompt carries the DESIGN.md baseline it needs)
test('every agent but ui-master takes the project directory from the prompt of its caller, and says what is under it', () => {
  const agents = readdirSync(join(root, 'agents')).sort();
  assert.deepEqual(agents, ['design-steward.md', 'designer.md', 'ui-master.md', 'ui-reviewer.md', 'uiux-imaginer.md']);
  for (const f of agents.filter((a) => a !== 'ui-master.md')) {
    const text = read(join('agents', f));
    assert.match(text, /读调用方在 prompt 里给的项目目录/, f);
    assert.match(text, /`<docs>`/, f);
    assert.match(text, /都在它下面/, f);
    // the design flow also runs without one (the current repository's root); the others stop
    assert.match(text, ['designer.md', 'uiux-imaginer.md'].includes(f) ? /没给就用当前仓库的根/ : /没有项目目录|缺项目目录/, f);
  }
});

test('the design process files are in the project directory, and the design scripts get the project directory as their root', () => {
  const kept = {
    'uiux-design': /`intent\.md`、`canvas\/` 都在 `<项目目录>\/docs\/design\/tmp\/<设计名>\/`/,
  };
  for (const [skill, files] of Object.entries(kept)) {
    const text = read(`skills/${skill}/SKILL.md`);
    assert.match(text, files, skill);
    assert.doesNotMatch(text, /worktree 根/, skill);
  }
  const archive = read('skills/design-archive/SKILL.md');
  assert.match(archive, /<项目目录>\/docs\/design\//);
  for (const f of archiveDocs) {
    assert.doesNotMatch(read(f), /<仓库根>|<集成 worktree> (?:state|page|diff|--delta)/, f);
  }
});

test('design-change-sync hands the designer the project directory as an absolute path, and the canvas path under it', () => {
  const text = read('skills/design-change-sync/SKILL.md');
  const list = text.split('## designer 做')[1].split('它做：')[0];
  assert.match(list, /\*\*项目目录\*\*的绝对路径/);
  assert.match(list, /项目目录下 `docs\/design\/tmp\/<设计名>\/canvas\/`/);
});
