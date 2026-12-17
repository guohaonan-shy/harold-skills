/**
 * The daily release plan: from what changed since the last release and the current versions, what to release.
 * Pure, so every case is a constructed input; the workflow (.github/workflows/release.yml) only carries out the plan.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { failureAlert, isEmpty, nextVersion, planRelease, releaseAssets } from './dyna-release-plan.mjs';

const IDEA_LOOP = ['idea-loop/.claude-plugin/plugin.json', 'idea-loop/.antigravity-plugin/plugin.json', 'idea-loop/.codex-plugin/plugin.json'];
const published = (version) => ({ draft: false, assets: releaseAssets(version) });
const manifest = (fields) => JSON.stringify({ name: 'idea-loop', version: '0.2.0-beta.35', ...fields }, null, 2);
const NOW = {
  dynaVersion: '0.0.45',
  lastDynaTag: '0.0.42',
  lastDynaRelease: published('0.0.42'),
  ranges: { 'idea-loop': '>=0.0.42 <1.0.0' },
  plugins: {
    'idea-loop': { version: '0.2.0-beta.35', manifests: IDEA_LOOP },
    'content-creator': { version: '0.0.3', manifests: ['content-creator/.claude-plugin/plugin.json'] },
    'ai-eval': { version: '0.0.4', manifests: ['ai-eval/.claude-plugin/plugin.json'] },
  },
};

test('only an idea-loop skill changed: idea-loop goes to the next beta in all three manifests, no dyna, floor untouched', () => {
  const plan = planRelease({ ...NOW, dynaChanges: ['idea-loop/skills/engineering/tdd/SKILL.md'], pluginChanges: ['idea-loop/skills/engineering/tdd/SKILL.md'] });
  assert.equal(plan.dyna, null);
  assert.deepEqual(plan.floors, []);
  assert.deepEqual(plan.plugins, [{ plugin: 'idea-loop', from: '0.2.0-beta.35', to: '0.2.0-beta.36', manifests: IDEA_LOOP }]);
});

test('dyna and idea-loop both changed: dyna goes up a patch past the last tag, the floor moves to it, idea-loop goes up', () => {
  const both = ['dyna/internal/issues/cmd.go', 'idea-loop/skills/engineering/issues/SKILL.md'];
  const plan = planRelease({ ...NOW, dynaChanges: both, pluginChanges: both });
  assert.deepEqual(plan.dyna, { from: '0.0.45', to: '0.0.46', publish: true, published: null });
  assert.deepEqual(plan.floors, [{ plugin: 'idea-loop', from: '>=0.0.42 <1.0.0', to: '>=0.0.46 <1.0.0' }]);
  assert.deepEqual(plan.plugins.map((p) => [p.plugin, p.to]), [['idea-loop', '0.2.0-beta.36']]);
});

const STUDIO = ['design-studio/.claude-plugin/plugin.json', 'design-studio/.antigravity-plugin/plugin.json', 'design-studio/.codex-plugin/plugin.json'];
const SEO = ['seo-expert/.claude-plugin/plugin.json', 'seo-expert/.antigravity-plugin/plugin.json', 'seo-expert/.codex-plugin/plugin.json'];
const TWO_RANGES = {
  ...NOW,
  ranges: { 'idea-loop': '>=0.0.42 <1.0.0', 'design-studio': '>=0.0.44 <0.9.0', 'seo-expert': '>=0.0.44 <1.0.0' },
  plugins: {
    ...NOW.plugins,
    'design-studio': { version: '0.0.1', manifests: STUDIO },
    'seo-expert': { version: '0.0.1', manifests: SEO },
  },
};

test('dyna and three plugins with a floor changed: each floor moves to the new dyna once, its own ceiling kept', () => {
  const all = ['dyna/go.mod', 'idea-loop/README.md', 'design-studio/skills/design-overall/SKILL.md', 'seo-expert/skills/seo-scan/SKILL.md', 'ai-eval/README.md'];
  const plan = planRelease({ ...TWO_RANGES, dynaChanges: all, pluginChanges: all });
  assert.deepEqual(plan.floors, [
    { plugin: 'idea-loop', from: '>=0.0.42 <1.0.0', to: '>=0.0.46 <1.0.0' },
    { plugin: 'design-studio', from: '>=0.0.44 <0.9.0', to: '>=0.0.46 <0.9.0' },
    { plugin: 'seo-expert', from: '>=0.0.44 <1.0.0', to: '>=0.0.46 <1.0.0' },
  ]);
  assert.deepEqual(plan.plugins.map((p) => [p.plugin, p.to]), [['idea-loop', '0.2.0-beta.36'], ['ai-eval', '0.0.5'], ['design-studio', '0.0.2'], ['seo-expert', '0.0.2']]);
});

test('dyna and only the second plugin changed: only its floor moves', () => {
  const both = ['dyna/go.mod', 'design-studio/README.md'];
  const plan = planRelease({ ...TWO_RANGES, dynaChanges: both, pluginChanges: both });
  assert.deepEqual(plan.floors.map((f) => f.plugin), ['design-studio']);
});

test('a release crossing the second plugin\'s ceiling stops, naming that plugin\'s file', () => {
  const both = ['dyna/go.mod', 'design-studio/README.md'];
  assert.throws(() => planRelease({ ...TWO_RANGES, bump: 'major', dynaChanges: both, pluginChanges: both }), /design-studio\/dyna-version.*上限 <0\.9\.0/);
});

test('only dyna changed: dyna is released, the floor stays, no plugin moves', () => {
  const plan = planRelease({ ...NOW, dynaChanges: ['dyna/internal/pr/checks.go'], pluginChanges: ['dyna/internal/pr/checks.go'] });
  assert.deepEqual(plan.dyna, { from: '0.0.45', to: '0.0.46', publish: true, published: null });
  assert.deepEqual(plan.floors, []);
  assert.deepEqual(plan.plugins, []);
});

test('only Go tests changed under dyna/: dyna is not released', () => {
  const plan = planRelease({ ...NOW, dynaChanges: ['dyna/internal/pr/checks_test.go'], pluginChanges: ['dyna/internal/pr/checks_test.go'] });
  assert.equal(plan.dyna, null);
  assert.equal(isEmpty(plan), true);
});

test('nothing changed: the plan is empty', () => {
  assert.equal(isEmpty(planRelease({ ...NOW, dynaChanges: [], pluginChanges: [] })), true);
});

test('only the files the last release commit wrote differ: the plan is empty', () => {
  const releaseCommit = [
    'dyna/internal/version/version.go',
    'dyna/registry/current.json',
    'dyna/registry/0.0.45.json',
    'idea-loop/dyna-version',
    'design-studio/dyna-version',
    'seo-expert/dyna-version',
    ...IDEA_LOOP,
    'content-creator/.claude-plugin/plugin.json',
  ];
  const versionOnly = { before: manifest({}), after: manifest({ version: '0.2.0-beta.36' }) };
  const manifests = Object.fromEntries([...IDEA_LOOP, 'content-creator/.claude-plugin/plugin.json'].map((f) => [f, versionOnly]));
  const plan = planRelease({ ...NOW, dynaChanges: releaseCommit, pluginChanges: releaseCommit, manifests });
  assert.deepEqual(plan, { dyna: null, floors: [], plugins: [] });
});

test('a manifest whose only difference is its version: the plugin is not released', () => {
  const file = IDEA_LOOP[0];
  const manifests = { [file]: { before: manifest({ version: '0.2.0-beta.34' }), after: manifest({}) } };
  assert.equal(isEmpty(planRelease({ ...NOW, dynaChanges: [file], pluginChanges: [file], manifests })), true);
});

test('a manifest field other than the version changed: the plugin is released', () => {
  const file = IDEA_LOOP[0];
  const manifests = { [file]: { before: manifest({ keywords: ['seo', 'spec'] }), after: manifest({ keywords: ['spec'] }) } };
  const plan = planRelease({ ...NOW, dynaChanges: [file], pluginChanges: [file], manifests });
  assert.deepEqual(plan.plugins.map((p) => [p.plugin, p.to]), [['idea-loop', '0.2.0-beta.36']]);
});

test('a manual run asking for minor: dyna goes up a minor, plugins still take their default step', () => {
  const both = ['dyna/cmd/dyna/main.go', 'ai-eval/skills/eval-run/SKILL.md'];
  const plan = planRelease({ ...NOW, bump: 'minor', dynaChanges: both, pluginChanges: both });
  assert.deepEqual(plan.dyna, { from: '0.0.45', to: '0.1.0', publish: true, published: null });
  assert.deepEqual(plan.plugins.map((p) => [p.plugin, p.to]), [['ai-eval', '0.0.5']]);
});

test('a manual run asking for major: dyna goes to the next major', () => {
  assert.equal(nextVersion('0.0.45', 'major'), '1.0.0');
});

test('a plugin on a prerelease goes to the next prerelease number, a plain version to the next patch', () => {
  assert.equal(nextVersion('0.2.0-beta.35'), '0.2.0-beta.36');
  assert.equal(nextVersion('0.2.0-beta.9'), '0.2.0-beta.10');
  assert.equal(nextVersion('0.0.3'), '0.0.4');
});

// The run after one whose Release went out but whose push to main failed: main still says 0.0.46, dyna-v0.0.47 is public.
const PUSH_FAILED = { ...NOW, dynaVersion: '0.0.46', lastDynaTag: '0.0.47', lastDynaRelease: published('0.0.47'), ranges: { 'idea-loop': '>=0.0.46 <1.0.0' } };

test('rerun after the push failed, idea-loop changed: main catches up to the published dyna without releasing it again, the floor moves to it, idea-loop goes up', () => {
  const skill = ['idea-loop/skills/engineering/issues/SKILL.md'];
  const plan = planRelease({ ...PUSH_FAILED, dynaChanges: skill, pluginChanges: skill });
  assert.deepEqual(plan.dyna, { from: '0.0.46', to: '0.0.47', publish: false, published: '0.0.47' });
  assert.deepEqual(plan.floors, [{ plugin: 'idea-loop', from: '>=0.0.46 <1.0.0', to: '>=0.0.47 <1.0.0' }]);
  assert.deepEqual(plan.plugins.map((p) => [p.plugin, p.to]), [['idea-loop', '0.2.0-beta.36']]);
});

test('rerun after the push failed, nothing else changed: main still catches up, nothing is published, the floor stays', () => {
  const plan = planRelease({ ...PUSH_FAILED, dynaChanges: ['dyna/registry/0.0.47.json', 'dyna/internal/version/version.go'], pluginChanges: [] });
  assert.deepEqual(plan.dyna, { from: '0.0.46', to: '0.0.47', publish: false, published: '0.0.47' });
  assert.deepEqual(plan.floors, []);
  assert.equal(isEmpty(plan), false);
});

test('rerun after the push failed with a new dyna change too: the next version goes out past the published one, the floor moves to the new one', () => {
  const both = ['dyna/go.mod', 'idea-loop/README.md'];
  const plan = planRelease({ ...PUSH_FAILED, dynaChanges: both, pluginChanges: both });
  assert.deepEqual(plan.dyna, { from: '0.0.46', to: '0.0.48', publish: true, published: '0.0.47' });
  assert.deepEqual(plan.floors, [{ plugin: 'idea-loop', from: '>=0.0.46 <1.0.0', to: '>=0.0.48 <1.0.0' }]);
});

test('the day after a release whose packages never went up (tag pushed, Release a draft without packages): stops, no plugin moves', () => {
  const second = { ...NOW, lastDynaTag: '0.0.46', lastDynaRelease: { draft: true, assets: [] } };
  const changes = ['idea-loop/skills/engineering/tdd/SKILL.md'];
  assert.throws(() => planRelease({ ...second, dynaChanges: changes, pluginChanges: changes }), /dyna-v0\.0\.46 没发完.*草稿.*dyna_0\.0\.46_linux_arm64\.tar\.gz/s);
});

test('the last tag has no Release at all, or a public one missing a package: stops', () => {
  const changes = ['idea-loop/README.md'];
  assert.throws(() => planRelease({ ...NOW, lastDynaRelease: null, dynaChanges: changes, pluginChanges: changes }), /dyna-v0\.0\.42 没发完.*没有 Release/s);
  const partial = { draft: false, assets: releaseAssets('0.0.42').filter((a) => !a.includes('checksums')) };
  assert.throws(() => planRelease({ ...NOW, lastDynaRelease: partial, dynaChanges: changes, pluginChanges: changes }), /dyna_0\.0\.42_checksums\.txt/);
});

test('no dyna tag yet: nothing to check', () => {
  const plan = planRelease({ ...NOW, lastDynaTag: null, lastDynaRelease: null, dynaChanges: ['dyna/go.mod'], pluginChanges: [] });
  assert.deepEqual(plan.dyna, { from: '0.0.45', to: '0.0.46', publish: true, published: null });
});

test('a release that would cross the ceiling of the range stops instead of writing a range that excludes itself', () => {
  const both = ['dyna/cmd/dyna/main.go', 'idea-loop/README.md'];
  assert.throws(() => planRelease({ ...NOW, bump: 'major', dynaChanges: both, pluginChanges: both }), /上限 <1\.0\.0/);
});

// ---------- failure alert ----------

const RUN = 'https://github.com/guohaonan-shy/harold-skills/actions/runs/123';

test('a failed step opens an issue titled with the day and the step, its body carries the run link, in triage', () => {
  const a = failureAlert({ date: '2026-12-11', step: '发 Release', runUrl: RUN, open: [{ number: 7, title: '每日发版失败：2026-12-10 发 Release' }] });
  assert.equal(a.title, '每日发版失败：2026-12-11 发 Release');
  assert.equal(a.comment, null);
  assert.deepEqual(a.labels, ['status:triage']);
  assert.ok(a.body.includes(RUN));
  for (const h of ['## 背景', '## 问题', '## 证据', '## 影响范围', '## 从哪发现']) assert.ok(a.body.includes(h), h);
});

test('the same title already open: comment on it instead of opening another', () => {
  const a = failureAlert({ date: '2026-12-11', step: '发 Release', runUrl: RUN, open: [{ number: 9, title: '每日发版失败：2026-12-11 发 Release' }] });
  assert.equal(a.comment, 9);
  assert.ok(a.body.includes(RUN));
});

test('an unknown bump is refused', () => {
  assert.throws(() => planRelease({ ...NOW, bump: 'huge', dynaChanges: ['dyna/go.mod'], pluginChanges: [] }), /patch \/ minor \/ major/);
});
