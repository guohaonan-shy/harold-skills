#!/usr/bin/env node
/**
 * The daily release's hands (.github/workflows/release.yml calls it; the decisions are in dyna-release-plan.mjs).
 * Run from the repository root:
 *
 *   node scripts/dyna-release.mjs plan [--bump patch|minor|major] --out <plan.json>
 *       read git, the version files and the last dyna Release (gh), write the plan; prints it, and
 *       `release=true|false`, `dyna=<version to publish>` to $GITHUB_OUTPUT when set; fails when the last Release is incomplete
 *   node scripts/dyna-release.mjs apply --plan <plan.json>
 *       write the plan into the working tree (version.go, current snapshot and its archive, the floors, the plugin
 *       manifests), check every plugin's floor is archived, and make the one release commit; prints its summary
 *   node scripts/dyna-release.mjs alert --step <step> --run-url <url> [--date YYYY-MM-DD] [--dry-run]
 *       open (or comment on) the triage issue for a failed step; --dry-run prints what it would post
 *
 * Bases: dyna is compared with the highest `dyna-v*` tag (by version); plugins with `origin/release`, or — before
 * that branch exists — with the highest tag main contains (a tag whose release commit never reached main delivered no
 * plugin); with neither, every file counts as changed.
 */
import { execFileSync } from 'node:child_process';
import { copyFileSync, existsSync, readFileSync, readdirSync, writeFileSync, appendFileSync } from 'node:fs';
import { join } from 'node:path';
import { failureAlert, isEmpty, isManifest, planRelease } from './dyna-release-plan.mjs';
import { CURRENT_SNAPSHOT, VERSION_FILE, rangeFile, versionIn } from './dyna-version.mjs';
import { floorArchived, readRange } from './dyna-scan.mjs';

const MANIFESTS = ['.claude-plugin', '.antigravity-plugin', '.codex-plugin'];
const TAG = 'dyna-v';

const sh = (cmd, args, opts = {}) => (execFileSync(cmd, args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'], ...opts }) ?? '').trim();
const git = (...args) => sh('git', args);
const lines = (s) => s.split('\n').filter(Boolean);
const refExists = (ref) => {
  try {
    git('rev-parse', '--verify', '--quiet', `${ref}^{commit}`);
    return true;
  } catch {
    return false;
  }
};
const onMain = (ref) => {
  try {
    git('merge-base', '--is-ancestor', ref, 'HEAD');
    return true;
  } catch {
    return false;
  }
};
const changedSince = (ref) => (ref ? lines(git('diff', '--name-only', ref, 'HEAD')) : lines(git('ls-files')));

function args(argv) {
  const out = { _: [] };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (!a.startsWith('--')) out._.push(a);
    else if (a === '--dry-run') out.dryRun = true;
    else out[a.slice(2)] = argv[++i];
  }
  return out;
}

function plugins(root) {
  const out = {};
  for (const dir of readdirSync(root, { withFileTypes: true })) {
    if (!dir.isDirectory() || dir.name.startsWith('.')) continue;
    const manifests = MANIFESTS.map((m) => `${dir.name}/${m}/plugin.json`).filter((f) => existsSync(join(root, f)));
    if (!manifests.includes(`${dir.name}/.claude-plugin/plugin.json`)) continue;
    out[dir.name] = { version: JSON.parse(readFileSync(join(root, manifests[0]), 'utf8')).version, manifests };
  }
  return out;
}

/** The plugins that pin a dyna range (have a `dyna-version`): plugin -> range. */
function ranges(root) {
  const withRange = Object.keys(plugins(root)).filter((p) => existsSync(join(root, rangeFile(p))));
  return Object.fromEntries(withRange.map((p) => [p, readRange(readFileSync(join(root, rangeFile(p)), 'utf8'))]));
}

function release(tag) {
  if (!tag) return null;
  try {
    const r = JSON.parse(sh('gh', ['release', 'view', tag, '--json', 'isDraft,assets'], { stdio: ['ignore', 'pipe', 'pipe'] }));
    return { draft: r.isDraft, assets: r.assets.map((a) => a.name) };
  } catch (e) {
    if (/release not found/i.test(String(e.stderr))) return null;
    throw new Error(`读不到 ${tag} 的 Release：${String(e.stderr || e.message).trim()}`);
  }
}

function manifestTexts(root, base, files) {
  const at = (file) => {
    if (!base) return null;
    try {
      return sh('git', ['show', `${base}:${file}`], { stdio: ['ignore', 'pipe', 'pipe'] });
    } catch {
      return null;
    }
  };
  const now = (file) => (existsSync(join(root, file)) ? readFileSync(join(root, file), 'utf8') : null);
  return Object.fromEntries(files.filter(isManifest).map((f) => [f, { before: at(f), after: now(f) }]));
}

function plan(root, opts) {
  const tags = lines(git('tag', '--list', `${TAG}*`, '--sort=-v:refname'));
  const lastTag = tags[0] ?? null;
  const pluginBase = refExists('origin/release') ? 'origin/release' : (tags.find(onMain) ?? null);
  const pluginChanges = changedSince(pluginBase);
  const input = {
    dynaChanges: changedSince(lastTag),
    pluginChanges,
    manifests: manifestTexts(root, pluginBase, pluginChanges),
    dynaVersion: versionIn(readFileSync(join(root, VERSION_FILE), 'utf8')),
    lastDynaTag: lastTag ? lastTag.slice(TAG.length) : null,
    lastDynaRelease: release(lastTag),
    ranges: ranges(root),
    plugins: plugins(root),
    bump: opts.bump || 'patch',
  };
  const result = { head: git('rev-parse', 'HEAD'), bases: { dyna: lastTag ?? '（没有标签：全部算改动）', plugins: pluginBase ?? '（没有 release 也没有标签：全部算改动）' }, bump: input.bump, ...planRelease(input) };
  if (opts.out) writeFileSync(opts.out, JSON.stringify(result, null, 2) + '\n');
  console.log(JSON.stringify(result, null, 2));
  if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT, `release=${!isEmpty(result)}\ndyna=${result.dyna?.publish ? result.dyna.to : ''}\n`);
}

function replaceOnce(text, from, to, file) {
  const n = text.split(from).length - 1;
  if (n !== 1) throw new Error(`${file}: 要找到恰好一处 ${from}，找到 ${n} 处`);
  return text.replace(from, to);
}

function apply(root, opts) {
  const p = JSON.parse(readFileSync(opts.plan, 'utf8'));
  if (isEmpty(p)) throw new Error('计划是空的：没有要发的');
  const edit = (file, fn) => writeFileSync(join(root, file), fn(readFileSync(join(root, file), 'utf8')));
  const written = [];
  if (p.dyna) {
    edit(VERSION_FILE, (t) => replaceOnce(t, `Version = "${p.dyna.from}"`, `Version = "${p.dyna.to}"`, VERSION_FILE));
    sh('go', ['-C', 'dyna', 'build', '-o', '../.tmp/dyna', './cmd/dyna'], { cwd: root, stdio: ['ignore', 'inherit', 'inherit'] });
    writeFileSync(join(root, CURRENT_SNAPSHOT), execFileSync(join(root, '.tmp/dyna'), ['registry', '--json'], { cwd: root }));
    const archive = `dyna/registry/${p.dyna.to}.json`;
    if (existsSync(join(root, archive))) throw new Error(`${archive} 已经存在：这一版归档过了，不覆盖`);
    copyFileSync(join(root, CURRENT_SNAPSHOT), join(root, archive));
    written.push(VERSION_FILE, CURRENT_SNAPSHOT, archive);
    const behind = p.dyna.published && p.dyna.published !== p.dyna.to ? `dyna/registry/${p.dyna.published}.json` : null;
    if (behind && !existsSync(join(root, behind))) {
      writeFileSync(join(root, behind), execFileSync('git', ['show', `${TAG}${p.dyna.published}:${behind}`], { cwd: root }));
      written.push(behind);
    }
  }
  for (const { plugin, from, to } of p.floors) {
    const file = rangeFile(plugin);
    edit(file, (t) => replaceOnce(t, `\n${from}`, `\n${to}`, file));
    written.push(file);
  }
  const notArchived = Object.keys(ranges(root)).flatMap((plugin) => floorArchived({ pluginRoot: join(root, plugin), registryDir: join(root, 'dyna/registry') }));
  if (notArchived.length) throw new Error(`下限已归档的检查没过：\n${notArchived.join('\n')}`);
  for (const pl of p.plugins) {
    for (const m of pl.manifests) {
      edit(m, (t) => replaceOnce(t, `"version": "${pl.from}"`, `"version": "${pl.to}"`, m));
      written.push(m);
    }
  }
  const summary = [p.dyna && `dyna ${p.dyna.to}${p.dyna.publish ? '' : '（补到已发布版本）'}`, ...p.plugins.map((x) => `${x.plugin} ${x.to}`)].filter(Boolean).join('、');
  const body = [
    p.dyna &&
      (p.dyna.publish
        ? `dyna ${p.dyna.from} → ${p.dyna.to}（${p.bump}），归档 dyna/registry/${p.dyna.to}.json`
        : `dyna ${p.dyna.from} → ${p.dyna.to}：main 补到已发布的 dyna-v${p.dyna.to}，不重发，归档 dyna/registry/${p.dyna.to}.json`),
    p.dyna?.publish && p.dyna.published && `补归档已发布的 dyna/registry/${p.dyna.published}.json（取自 dyna-v${p.dyna.published}）`,
    ...p.floors.map((f) => `${rangeFile(f.plugin)} ${f.from} → ${f.to}`),
    ...p.plugins.map((x) => `${x.plugin} ${x.from} → ${x.to}`),
    '',
    `对比基准：dyna ${p.bases.dyna}；插件 ${p.bases.plugins}`,
  ].filter((l) => l !== null && l !== undefined && l !== false);
  git('add', '--', ...written);
  git('commit', '--quiet', '-m', `release: ${summary}`, '-m', body.join('\n'));
  console.log(git('show', '--stat', '--format=%H%n%s%n%n%b', 'HEAD'));
}

function alert(opts) {
  if (!opts.step || !opts['run-url']) throw new Error('alert 要 --step 和 --run-url');
  const date = opts.date || new Date(Date.now() + 8 * 3600e3).toISOString().slice(0, 10);
  const title = `每日发版失败：${date} ${opts.step}`;
  const open = opts.dryRun && opts.open ? JSON.parse(opts.open) : JSON.parse(sh('gh', ['issue', 'list', '--state', 'open', '--search', `"${title}" in:title`, '--json', 'number,title', '--limit', '50']));
  const a = failureAlert({ date, step: opts.step, runUrl: opts['run-url'], open });
  if (opts.dryRun) {
    console.log(JSON.stringify(a, null, 2));
    return;
  }
  if (a.comment) sh('gh', ['issue', 'comment', String(a.comment), '--body', a.body]);
  else sh('gh', ['issue', 'create', '--title', a.title, '--body', a.body, ...a.labels.flatMap((l) => ['--label', l])]);
}

const opts = args(process.argv.slice(2));
const root = process.cwd();
const cmd = { plan: () => plan(root, opts), apply: () => apply(root, opts), alert: () => alert(opts) }[opts._[0]];
if (!cmd) {
  console.error('用法：node scripts/dyna-release.mjs plan|apply|alert（见文件头）');
  process.exit(2);
}
try {
  cmd();
} catch (e) {
  console.error(e.message);
  process.exit(1);
}
