/**
 * Guard — a development PR does not touch dyna's version, the archived command snapshots or a plugin's floor.
 *
 * Versions are raised by the daily release, not by the PR that changes the code: dyna's version in version.go,
 * `dyna/registry/<version>.json` (written only when a version is released) and the range in each plugin's `dyna-version`
 * all stay as they were at the fork point. Same shape as plugin-version.test.mjs; base ref defaults to `origin/main`,
 * DYNA_VERSION_BASE picks another.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { execFileSync } from 'node:child_process';
import { VERSION_FILE, findViolations, isArchivedSnapshot, isDynaChange, rangeFile, versionIn } from './dyna-version.mjs';
import { readRange } from './dyna-scan.mjs';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const RANGE_FILE = 'idea-loop/dyna-version';
const OTHER_RANGE_FILE = 'design-studio/dyna-version';
const RANGES = { [RANGE_FILE]: '>=0.0.42 <1.0.0', [OTHER_RANGE_FILE]: '>=0.0.44 <1.0.0' };
const SAME = { baseVersion: '0.0.45', currentVersion: '0.0.45', baseRanges: RANGES, currentRanges: RANGES };
const RULE = /版本由每日发版升，开发 PR 不改/;

// ---------- pure function ----------

test('dyna code and the current snapshot changed, no version touched: fine', () => {
  assert.deepEqual(findViolations({ ...SAME, changedFiles: ['dyna/internal/issues/cmd.go', 'dyna/registry/current.json', 'dyna/.goreleaser.yaml'] }), []);
});

test('a raised dyna version is red, naming the file, both versions and the rule', () => {
  const v = findViolations({ ...SAME, changedFiles: [VERSION_FILE], currentVersion: '0.0.46' });
  assert.equal(v.length, 1);
  assert.match(v[0], /internal\/version\/version\.go/);
  assert.match(v[0], /0\.0\.45/);
  assert.match(v[0], /0\.0\.46/);
  assert.match(v[0], RULE);
});

test('a lowered dyna version is red too', () => {
  assert.equal(findViolations({ ...SAME, changedFiles: [VERSION_FILE], currentVersion: '0.0.44' }).length, 1);
});

test('only a comment in version.go changed: the version is the same, so fine', () => {
  assert.deepEqual(findViolations({ ...SAME, changedFiles: [VERSION_FILE] }), []);
});

test('a version.go that cannot be read is reported instead of silently passing', () => {
  const v = findViolations({ ...SAME, changedFiles: [VERSION_FILE], currentVersion: null });
  assert.equal(v.length, 1);
  assert.match(v[0], /读不出/);
});

test('an archived snapshot added, changed or removed is red, naming each file and the rule', () => {
  const v = findViolations({ ...SAME, changedFiles: ['dyna/registry/0.0.46.json', 'dyna/registry/0.0.12.json'] });
  assert.equal(v.length, 1);
  assert.match(v[0], /dyna\/registry\/0\.0\.46\.json/);
  assert.match(v[0], /dyna\/registry\/0\.0\.12\.json/);
  assert.match(v[0], /current\.json/);
  assert.match(v[0], RULE);
});

test('only <x.y.z>.json under dyna/registry/ is an archived snapshot', () => {
  assert.equal(isArchivedSnapshot('dyna/registry/0.0.45.json'), true);
  assert.equal(isArchivedSnapshot('dyna/registry/current.json'), false);
  assert.equal(isArchivedSnapshot('dyna/registry/sub/0.0.1.json'), false);
  assert.equal(isArchivedSnapshot('other/registry/0.0.1.json'), false);
});

test('the plugin floor raised (PR #536, 20979a65: >=0.0.21 -> >=0.0.22) is red, naming the file and the rule', () => {
  const v = findViolations({ ...SAME, changedFiles: [RANGE_FILE], baseRanges: { [RANGE_FILE]: '>=0.0.21 <1.0.0' }, currentRanges: { [RANGE_FILE]: '>=0.0.22 <1.0.0' } });
  assert.equal(v.length, 1);
  assert.match(v[0], /idea-loop\/dyna-version/);
  assert.match(v[0], />=0\.0\.21 <1\.0\.0/);
  assert.match(v[0], RULE);
});

test('a range file that is gone is red; only its comments changed is fine', () => {
  assert.equal(findViolations({ ...SAME, changedFiles: [RANGE_FILE], currentRanges: { [OTHER_RANGE_FILE]: RANGES[OTHER_RANGE_FILE] } }).length, 1);
  assert.deepEqual(findViolations({ ...SAME, changedFiles: [RANGE_FILE] }), []);
});

test('dyna/ or the range not on the base yet (new) is not checked', () => {
  assert.deepEqual(findViolations({ changedFiles: [VERSION_FILE, RANGE_FILE], baseVersion: null, currentVersion: '0.0.1', currentRanges: { [RANGE_FILE]: '>=0.0.1 <1.0.0' } }), []);
});

test('every plugin with a range is checked: the second one changed is red and names itself only', () => {
  const v = findViolations({ ...SAME, changedFiles: [OTHER_RANGE_FILE], currentRanges: { ...RANGES, [OTHER_RANGE_FILE]: '>=0.0.45 <1.0.0' } });
  assert.equal(v.length, 1);
  assert.match(v[0], /^design-studio\/dyna-version: 范围从 >=0\.0\.44/);
});

test('a plugin that brings its range file for the first time is not a change of the range', () => {
  assert.deepEqual(findViolations({ ...SAME, changedFiles: [OTHER_RANGE_FILE], baseRanges: { [RANGE_FILE]: RANGES[RANGE_FILE] } }), []);
});

test('a Go test file is not dyna code (the daily release reads this)', () => {
  assert.equal(isDynaChange('dyna/internal/issues/issues_test.go'), false);
  assert.equal(isDynaChange('dyna/internal/issues/issues.go'), true);
  assert.equal(isDynaChange('dynamo/a.go'), false);
});

test('versionIn reads a var or a const', () => {
  assert.equal(versionIn('package version\n\nvar Version = "0.0.1"\n'), '0.0.1');
  assert.equal(versionIn('const Version = "12.3.40"'), '12.3.40');
  assert.equal(versionIn('var Version = "next"'), null);
});

// ---------- real repository state ----------

const git = (...args) => execFileSync('git', args, { cwd: repoRoot, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
const atFork = (fork, file) => {
  try {
    return git('show', `${fork}:${file}`);
  } catch {
    return null; // not there at the fork point: new
  }
};

test('this branch leaves dyna\'s version, the archived snapshots and every plugin\'s floor as they were at the fork point', (t) => {
  const baseRef = process.env.DYNA_VERSION_BASE || 'origin/main';
  try {
    git('rev-parse', '--verify', '--quiet', `${baseRef}^{commit}`);
  } catch {
    t.skip(`base ref ${baseRef} does not exist (no fetch yet?); cannot tell what changed, so the check is skipped`);
    return;
  }
  // the fork point, not the tip of the base: a release merged into the base after this branch forked is not this branch's change
  const fork = git('merge-base', 'HEAD', baseRef).trim();
  const changedFiles = [...git('diff', '--name-only', fork).split('\n'), ...git('ls-files', '--others', '--exclude-standard').split('\n')].filter(Boolean);
  const baseVersionFile = atFork(fork, VERSION_FILE);
  const ranges = (dirs, textOf) => Object.fromEntries(dirs.map(rangeFile).map((f) => [f, textOf(f)]).filter(([, text]) => text !== null).map(([f, text]) => [f, readRange(text)]));
  const inTree = (f) => (existsSync(join(repoRoot, f)) ? readFileSync(join(repoRoot, f), 'utf8') : null);
  const violations = findViolations({
    changedFiles,
    baseVersion: baseVersionFile === null ? null : versionIn(baseVersionFile),
    currentVersion: versionIn(readFileSync(join(repoRoot, VERSION_FILE), 'utf8')),
    baseRanges: ranges(git('ls-tree', '--name-only', fork).split('\n').filter(Boolean), (f) => atFork(fork, f)),
    currentRanges: ranges(readdirSync(repoRoot), inTree),
    baseRef,
  });
  assert.deepEqual(violations, [], `\n${violations.join('\n')}`);
});
