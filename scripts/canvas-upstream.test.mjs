/**
 * The upstream canvas check: the daily release workflow's own job (.github/workflows/release.yml) asks GitHub for
 * the last commit of ibelick/skills' skills/extract-taste and opens one triage issue when it is past the
 * path_commit in dyna's UPSTREAM.json. GitHub is the only thing faked; the decision is the real one.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { checkUpstream, MANIFEST } from './canvas-upstream.mjs';

const manifest = { repo: 'ibelick/skills', path: 'skills/extract-taste', path_commit: 'dfa72b2542d3fee5ac17ab4b45b41f99cbaeaf5a' };
const LATER = '0123456789abcdef0123456789abcdef01234567';

/** A fake GitHub: the latest commit (or a failure), the issues already there; records what was opened. */
function github({ latest = LATER, issues = [], failLatest, failIssues } = {}) {
  const gh = {
    opened: [],
    logs: [],
    asked: null,
    latestCommit: async (repo, path) => {
      gh.asked = [repo, path];
      if (failLatest) throw new Error(failLatest);
      return latest;
    },
    issuesTitled: async (text) => {
      if (failIssues) throw new Error(failIssues);
      return issues.filter((i) => i.title.includes(text));
    },
    openIssue: async (issue) => gh.opened.push(issue),
    log: (line) => gh.logs.push(line),
  };
  return gh;
}

test('upstream has not moved past path_commit: nothing is opened', async () => {
  const gh = github({ latest: manifest.path_commit });
  await checkUpstream({ manifest, ...gh });
  assert.deepEqual(gh.asked, ['ibelick/skills', 'skills/extract-taste']);
  assert.deepEqual(gh.opened, []);
});

test('a new upstream commit never opened before: one triage issue, its title carries the short commit', async () => {
  const gh = github({ issues: [{ number: 3, title: '上游画布有更新：ibelick/skills skills/extract-taste @ aaaaaaa', state: 'CLOSED' }] });
  await checkUpstream({ manifest, ...gh });
  assert.equal(gh.opened.length, 1);
  const [issue] = gh.opened;
  assert.match(issue.title, /0123456/);
  assert.deepEqual(issue.labels, ['status:triage']);
  assert.match(issue.body, /dfa72b2542d3fee5ac17ab4b45b41f99cbaeaf5a\.\.\.0123456789abcdef0123456789abcdef01234567/);
});

test('the same short commit was opened before, even closed: nothing is opened', async () => {
  const gh = github({ issues: [{ number: 9, title: '上游画布有更新：ibelick/skills skills/extract-taste @ 0123456', state: 'CLOSED' }] });
  await checkUpstream({ manifest, ...gh });
  assert.deepEqual(gh.opened, []);
});

test('GitHub cannot be reached: only a log line, no issue, no throw', async () => {
  for (const fail of [{ failLatest: 'TLS handshake timeout' }, { failIssues: 'HTTP 502' }]) {
    const gh = github(fail);
    await checkUpstream({ manifest, ...gh });
    assert.deepEqual(gh.opened, []);
    assert.equal(gh.logs.length, 1);
    assert.match(gh.logs[0], /TLS handshake timeout|HTTP 502/);
  }
});

test('UPSTREAM.json the script reads is the one dyna embeds and holds its files to', () => {
  const m = JSON.parse(readFileSync(new URL(`../${MANIFEST}`, import.meta.url), 'utf8'));
  assert.equal(m.repo, 'ibelick/skills');
  assert.match(m.path_commit, /^[0-9a-f]{40}$/);
});

/** The jobs of release.yml: name → its lines (two-space-indented keys under `jobs:`). */
function jobs(yml) {
  const out = {};
  let name = null;
  for (const line of yml.slice(yml.indexOf('\njobs:\n') + 7).split('\n')) {
    const m = line.match(/^  ([\w-]+):\s*$/);
    if (m) out[(name = m[1])] = [];
    else if (name) out[name].push(line);
  }
  return out;
}

test('the release workflow runs the check as its own job that cannot stop or fail the release', () => {
  const j = jobs(readFileSync(new URL('../.github/workflows/release.yml', import.meta.url), 'utf8'));
  assert.ok(j.release, 'the release job is still there');
  const check = Object.entries(j).find(([, lines]) => lines.some((l) => l.includes('scripts/canvas-upstream.mjs')));
  assert.ok(check, 'a job runs scripts/canvas-upstream.mjs');
  const [name, lines] = check;
  assert.notEqual(name, 'release');
  assert.ok(lines.some((l) => /^    continue-on-error: true\s*$/.test(l)), 'the check job has continue-on-error: true');
  for (const [job, body] of Object.entries(j)) assert.ok(!body.some((l) => /^    needs:/.test(l)), `${job} waits on another job`);
});
