/**
 * Tripwire — skills and agent definitions speak only in the eight stage names and flip stages
 * through `dyna issues set`; platform state names, stage labels, integration-push wording and
 * MCP state writes belong only in project tracker templates and dyna.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

function walkMd(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walkMd(p, out);
    else if (name.endsWith('.md')) out.push(p);
  }
  return out;
}

const EXCLUDED_FILES = new Set([
  'skills/engineering/setup/references/issue-tracker.md',
  'skills/engineering/setup/references/issue-tracker-linear.md',
  'skills/engineering/issue-dispatch/SKILL.md',
]);

const BANNED_PATTERNS = [
  { name: '集成推', re: /集成推/ },
  { name: '由集成', re: /由集成/ },
  { name: '用 MCP 翻', re: /用 MCP 翻/ },
  { name: '--from=', re: /--from=/ },
  { name: 'status:* stage label', re: /`status:(triage|in-design|todo|in-progress|in-review)`/ },
  { name: 'In Review', re: /\bIn Review\b/ },
  { name: 'In Progress', re: /\bIn Progress\b/ },
];

const NON_SETUP_BANNED_PATTERNS = [
  { name: 'status:* wildcard label', re: /`status:\*`/ },
  { name: 'NOT_PLANNED', re: /\bNOT_PLANNED\b/ },
  { name: 'not planned', re: /\bnot planned\b/i, skipGithubWriteCol: true },
  { name: 'closed as completed', re: /\bclosed as completed\b/i, skipGithubWriteCol: true },
];

test('skills and agents use stage names only: no integration-push, --from=, status:* labels, platform state names or save_issue state flips', () => {
  const files = [...walkMd(join(root, 'skills')), ...walkMd(join(root, 'agents'))];
  const hits = [];

  for (const f of files) {
    const rel = relative(root, f).split('\\').join('/');
    if (EXCLUDED_FILES.has(rel)) continue;
    const isSetupDoc = rel.startsWith('skills/engineering/setup/');
    const lines = readFileSync(f, 'utf8').split('\n');
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      for (const { name, re } of BANNED_PATTERNS) {
        if (re.test(line)) hits.push(`${rel}:${i + 1}: ${name}`);
      }
      if (!isSetupDoc) {
        const lineWithoutGithubWriteCol =
          rel === 'skills/engineering/issues/references/github.md' && line.startsWith('|')
            ? line.split('|').slice(0, 4).join('|')
            : line;
        for (const { name, re, skipGithubWriteCol } of NON_SETUP_BANNED_PATTERNS) {
          const target = skipGithubWriteCol ? lineWithoutGithubWriteCol : line;
          if (re.test(target)) hits.push(`${rel}:${i + 1}: ${name}`);
        }
      }
      // Creating a new issue on Linear uses save_issue; it is not a stage flip.
      const isLinearCreateRow = rel === 'skills/engineering/issues/references/linear.md' && line.startsWith('| 开 issue |');
      if (!isLinearCreateRow && /\bsave_issue\b/.test(line) && /\bstate\b/.test(line)) {
        hits.push(`${rel}:${i + 1}: save_issue with state`);
      }
    }
  }

  assert.deepEqual(hits, []);
});

test('Linear tracker template carries no integration-push, MCP stage flip or hardcoded platform state transition wording', () => {
  const tpl = read('skills', 'engineering', 'setup', 'references', 'issue-tracker-linear.md');
  assert.doesNotMatch(tpl, /集成推|由集成|用 MCP 翻|读写 issue 用 Linear 的 MCP/);
  assert.doesNotMatch(tpl, /翻 In Progress|进了 In Progress/);
});

test('group.md and to-ticket drop Linear-specific stage branches', () => {
  const group = read('skills', 'engineering', 'issues', 'references', 'group.md');
  assert.doesNotMatch(group, /check[^。\n]*--parent|\bparentId\b|Parent auto-close/);
  const toTicket = read('skills', 'engineering', 'to-ticket', 'SKILL.md');
  assert.doesNotMatch(toTicket, /Linear 项目照它的 Linear 做法/);
});

test('linear.md duplicates flip via dyna issues set canceled before save_issue duplicateOf, and stops on missing Linear key', () => {
  const linear = read('skills', 'engineering', 'issues', 'references', 'linear.md');
  assert.doesNotMatch(linear, /^## 谁翻状态/m);
  const dupRow = linear.split('\n').find((l) => l.startsWith('| 取消（重复） |')) ?? '';
  assert.ok(dupRow, 'linear.md has 取消（重复） row');
  assert.match(dupRow, /dyna issues set <docs> canceled <号> --comment=跟 <原号> 重复/);
  assert.match(dupRow, /save_issue[^\n]*duplicateOf/);
  assert.doesNotMatch(dupRow, /\bstate\b/);
  assert.match(linear, /缺 Linear key[^\n]*停下[^\n]*原样告诉人/);
});

test('pr-review merge checks stage before flipping done and runs merge-issue when already closed; review-report asks human about QA for untestable gaps', () => {
  const merge = read('skills', 'engineering', 'pr-review', 'references', 'merge.md');
  assert.match(merge, /dyna issues show <docs> <号>[^\n]*不是 done 才 `dyna issues set <docs> done <号>`/);
  assert.match(merge, /已经是 done[^\n]*多仓库项目[^\n]*dyna home merge-issue <号>/);
  const report = read('skills', 'engineering', 'pr-review', 'references', 'review-report.md');
  assert.match(report, /DEVELOPMENT\.md[^\n]*测试设施都测不了[^\n]*要你定[^\n]*QA/);
  assert.match(report, /由人在平台上翻状态，会话不翻/);
});

test('github.md, draft-spec.md and README.md defer stage labels and close reasons to the project tracker table', () => {
  const github = read('skills', 'engineering', 'issues', 'references', 'github.md');
  assert.doesNotMatch(github, /status:<该状态>|`status:\*`/);
  const draftSpec = read('skills', 'engineering', 'issue-session', 'references', 'draft-spec.md');
  assert.doesNotMatch(draftSpec, /Not planned/);
  const readme = read('README.md');
  assert.doesNotMatch(readme, /Closed as completed/);
});
