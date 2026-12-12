#!/usr/bin/env node
/**
 * The upstream canvas check: dyna vendors ibelick/skills' skills/extract-taste byte for byte
 * (dyna/internal/design/upstream/, where UPSTREAM.json says which upstream commit last changed that directory).
 * The daily release workflow (.github/workflows/release.yml) runs this in a job of its own; run from the repository root:
 *
 *   node scripts/canvas-upstream.mjs [--dry-run]
 *       ask GitHub for the last commit of that directory; past path_commit and no issue (open or closed) yet carries
 *       its short commit in the title → open one triage issue; --dry-run prints it instead.
 *
 * GitHub unreachable or the issue search failing only writes a log line and exits 0: it never stops the release, and
 * the next day asks again.
 */
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

export const MANIFEST = 'dyna/internal/design/upstream/extract-taste/UPSTREAM.json';

const short = (sha) => sha.slice(0, 7);
const titleFor = (manifest, sha) => `上游画布有更新：${manifest.repo} ${manifest.path} @ ${short(sha)}`;

/** The issue for an upstream commit past the one we vendored. */
function issueFor(manifest, sha) {
  const compare = `https://github.com/${manifest.repo}/compare/${manifest.path_commit}...${sha}`;
  return {
    title: titleFor(manifest, sha),
    labels: ['status:triage'],
    body: [
      '## 背景',
      `dyna 原样内嵌了上游 ${manifest.repo} 的 ${manifest.path}（画布脚本 canvas.js、annotate.js、量参考的 measure.mjs、许可），放在 dyna/internal/design/upstream/extract-taste/，来自哪个提交记在 UPSTREAM.json 的 path_commit。每日发版工作流里的独立 job 每天问一次上游这个目录最新的提交。`,
      '',
      '## 问题',
      `上游这个目录有了新提交 ${short(sha)}，我们内嵌的还是 ${short(manifest.path_commit)}：要决定跟不跟。`,
      '',
      '## 证据',
      `两次提交之间的改动：${compare}`,
      '',
      '## 影响范围',
      '`dyna design canvas init` 建的新画布和 `dyna design reference` 用的还是旧的上游文件；不跟不会坏，只是拿不到上游的新改动。',
      '',
      '## 怎么跟',
      '覆盖内嵌目录里的文件、更新 UPSTREAM.json（commit、path_commit、synced_at、每个文件的 sha256），跑 `cd dyna && go test ./...`；测试红了改我们的外层，不改上游文件。',
      '',
      '## 从哪发现',
      '每日发版工作流的上游画布检查',
    ].join('\n'),
  };
}

/**
 * The check, with GitHub passed in: latestCommit(repo, path) → sha, issuesTitled(text) → issues whose title
 * contains text (open and closed), openIssue({ title, body, labels }), log(line). Never throws for GitHub's failures.
 */
export async function checkUpstream({ manifest, latestCommit, issuesTitled, openIssue, log = console.log }) {
  let sha;
  try {
    sha = await latestCommit(manifest.repo, manifest.path);
  } catch (err) {
    log(`问不到上游 ${manifest.repo} ${manifest.path} 最新的提交，明天再问：${err.message}`);
    return;
  }
  if (sha === manifest.path_commit) return;
  let seen;
  try {
    seen = await issuesTitled(short(sha));
  } catch (err) {
    log(`查不到开过的 issue，这次不开（免得重开）：${err.message}`);
    return;
  }
  const title = titleFor(manifest, sha);
  if (seen.some((i) => i.title === title)) return;
  await openIssue(issueFor(manifest, sha));
}

const gh = (args) => execFileSync('gh', args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  const dryRun = process.argv.includes('--dry-run');
  const manifest = JSON.parse(readFileSync(MANIFEST, 'utf8'));
  try {
    await checkUpstream({
      manifest,
      latestCommit: async (repo, path) => {
        const sha = gh(['api', `repos/${repo}/commits?path=${path}&per_page=1`, '--jq', '.[0].sha']);
        if (!/^[0-9a-f]{40}$/.test(sha)) throw new Error(`GitHub 回的不是提交号：${sha}`);
        return sha;
      },
      issuesTitled: async (text) => JSON.parse(gh(['issue', 'list', '--state', 'all', '--search', `"${text}" in:title`, '--json', 'number,title,state', '--limit', '100'])),
      openIssue: async (issue) => {
        if (dryRun) return console.log(JSON.stringify(issue, null, 2));
        gh(['issue', 'create', '--title', issue.title, '--body', issue.body, ...issue.labels.flatMap((l) => ['--label', l])]);
        console.log(`开了 issue：${issue.title}`);
      },
    });
  } catch (err) {
    // opening the issue failed: say so, but this job never fails the run
    console.log(`上游画布检查没做完：${err.message}`);
  }
}
