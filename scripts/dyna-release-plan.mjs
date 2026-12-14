/**
 * The daily release plan (.github/workflows/release.yml carries it out; scripts/dyna-release.mjs gathers its input).
 * Pure — no git, no filesystem — so scripts/dyna-release-plan.test.mjs can feed it constructed inputs.
 *
 * dyna is released when something under dyna/ other than a Go test changed since the last `dyna-v*` tag; a plugin
 * when something in its directory changed since the last release (the `release` branch). The files the release
 * commit itself writes — versions, snapshots, the range, a manifest's `version` — never count, so the release does not
 * feed the next one. Nothing is planned while the last `dyna-v*` tag lacks a public Release with every package: a
 * plugin must not go out needing a dyna that was never published.
 * A complete tag ahead of version.go is a Release whose commit never reached main (the push after it failed): main is
 * brought up to that version without releasing it again, and a new dyna change goes out from there.
 * Releases are patch by default; a manual run may ask dyna for minor or major. A plugin still on a prerelease
 * (`0.2.0-beta.N`) goes to `beta.N+1`. When dyna and a plugin with a `dyna-version` both changed, that plugin's
 * floor moves to the new dyna.
 */
import { compareVersions } from './plugin-version.mjs';
import { VERSION_FILE, isArchivedSnapshot, isDynaChange, isRangeFile, rangeFile, CURRENT_SNAPSHOT } from './dyna-version.mjs';
import { lowerBound } from './dyna-scan.mjs';

export const BUMPS = ['patch', 'minor', 'major'];
/** The platforms a dyna Release carries a package for (the launcher's `<os>_<arch>`). */
export const PLATFORMS = ['darwin_amd64', 'darwin_arm64', 'linux_amd64', 'linux_arm64'];

/** Whether the release commit writes this whole file (so a difference in it is not a change to release). */
export const isReleaseOwned = (file) =>
  file === VERSION_FILE || file === CURRENT_SNAPSHOT || isRangeFile(file) || isArchivedSnapshot(file);

export const isManifest = (file) => /^[^/]+\/\.(claude|antigravity|codex)-plugin\/plugin\.json$/.test(file);

/** Whether two manifest texts differ only in `version` (a manifest missing on either side is a real change). */
export function onlyVersionDiffers(before, after) {
  if (before == null || after == null) return false;
  const rest = (text) => {
    const { version, ...others } = JSON.parse(text);
    return JSON.stringify(others);
  };
  return rest(before) === rest(after);
}

/** The files a published dyna Release of `version` carries: a package per platform and the checksums. */
export const releaseAssets = (version) => [...PLATFORMS.map((p) => `dyna_${version}_${p}.tar.gz`), `dyna_${version}_checksums.txt`];

/** What the Release of `version` still lacks before it counts as published; empty when nothing. */
export function releaseGaps(version, release) {
  if (!release) return ['没有 Release'];
  const gaps = release.draft ? ['Release 还是草稿'] : [];
  return [...gaps, ...releaseAssets(version).filter((a) => !release.assets.includes(a)).map((a) => `缺 ${a}`)];
}

/**
 * The next version. patch: `x.y.z` → `x.y.(z+1)`, a prerelease `x.y.z-beta.N` → `x.y.z-beta.(N+1)`;
 * minor → `x.(y+1).0`; major → `(x+1).0.0`.
 */
export function nextVersion(version, bump = 'patch') {
  const m = /^(\d+)\.(\d+)\.(\d+)(?:-(.+))?$/.exec(version);
  if (!m) throw new Error(`not an x.y.z version: ${version}`);
  const [x, y, z] = [1, 2, 3].map((i) => Number(m[i]));
  if (bump === 'major') return `${x + 1}.0.0`;
  if (bump === 'minor') return `${x}.${y + 1}.0`;
  if (bump !== 'patch') throw new Error(`bump must be one of ${BUMPS.join(' / ')}: ${bump}`);
  if (m[4] === undefined) return `${x}.${y}.${z + 1}`;
  const pre = /^(.*\.)?(\d+)$/.exec(m[4]);
  if (!pre) throw new Error(`prerelease ${version} does not end in a number to raise`);
  return `${x}.${y}.${z}-${pre[1] ?? ''}${Number(pre[2]) + 1}`;
}

/** The range written in `file`, its floor moved to `version`: `>=0.0.42 <1.0.0` → `>=0.0.46 <1.0.0`. Throws when the ceiling is in the way. */
export function alignFloor(file, range, version) {
  const floor = lowerBound(range);
  if (!floor) throw new Error(`${file}: 范围里没有下限：${range}`);
  const parts = range.trim().split(/\s+/);
  const ceiling = parts.map((p) => /^<v?(\d+\.\d+\.\d+)$/.exec(p)?.[1]).find(Boolean);
  if (ceiling && compareVersions(version, ceiling) >= 0) {
    throw new Error(`${file}: 新版本 ${version} 不在上限 <${ceiling} 之内，下限对不齐；先由人改上限`);
  }
  return parts.map((p) => (lowerBound(p) === floor && !p.startsWith('<') ? `>=${version}` : p)).join(' ');
}

/**
 * @param {object} input
 * @param {string[]} input.dynaChanges    files changed since the last `dyna-v*` tag
 * @param {string[]} input.pluginChanges  files changed since the last release (the `release` branch)
 * @param {string} input.dynaVersion      version in version.go
 * @param {string|null} input.lastDynaTag version of the last `dyna-v*` tag (null: none yet)
 * @param {{draft:boolean,assets:string[]}|null} [input.lastDynaRelease]  that tag's Release (null: none)
 * @param {Record<string,{before:string|null,after:string|null}>} [input.manifests]  texts of the changed manifests
 *   at the plugin base and now; a changed manifest left out counts as a change
 * @param {Record<string,string>} input.ranges  plugin -> the range in its dyna-version (comments dropped), for the plugins that have one
 * @param {Record<string,{version:string,manifests:string[]}>} input.plugins  this repository's plugins
 * @param {'patch'|'minor'|'major'} [input.bump]  for dyna; plugins always take the default step
 * `dyna.publish` false: main only catches up to `dyna.to`, already published. `dyna.published`: the published version
 * main is behind on (null when none), whose snapshot the release commit archives too.
 * @returns {{dyna: null|{from:string,to:string,publish:boolean,published:string|null}, floors: {plugin:string,from:string,to:string}[], plugins: {plugin:string,from:string,to:string,manifests:string[]}[]}}
 */
export function planRelease({ dynaChanges, pluginChanges, dynaVersion, lastDynaTag = null, lastDynaRelease = null, manifests = {}, ranges, plugins, bump = 'patch' }) {
  if (lastDynaTag) {
    const gaps = releaseGaps(lastDynaTag, lastDynaRelease);
    if (gaps.length) throw new Error(`上次发版 dyna-v${lastDynaTag} 没发完（${gaps.join('；')}）：补完那次 Release 或删掉这个标签后再发`);
  }
  const behind = lastDynaTag && compareVersions(lastDynaTag, dynaVersion) > 0 ? lastDynaTag : null;
  let dyna = null;
  if (dynaChanges.some((f) => isDynaChange(f) && !isReleaseOwned(f))) {
    dyna = { from: dynaVersion, to: nextVersion(behind ?? dynaVersion, bump), publish: true, published: behind };
  } else if (behind) {
    dyna = { from: dynaVersion, to: behind, publish: false, published: behind };
  }
  const counts = (f) => !isReleaseOwned(f) && !(isManifest(f) && manifests[f] && onlyVersionDiffers(manifests[f].before, manifests[f].after));
  const changed = (plugin) => pluginChanges.some((f) => f.startsWith(`${plugin}/`) && counts(f));
  const bumped = Object.keys(plugins)
    .filter(changed)
    .map((plugin) => ({ plugin, from: plugins[plugin].version, to: nextVersion(plugins[plugin].version), manifests: plugins[plugin].manifests }));
  const floors = bumped
    .filter(({ plugin }) => dyna && ranges[plugin])
    .map(({ plugin }) => ({ plugin, from: ranges[plugin], to: alignFloor(rangeFile(plugin), ranges[plugin], dyna.to) }));
  return { dyna, floors, plugins: bumped };
}

/**
 * What to post when a release step fails: a triage issue titled with the day and the step, or — when an issue with
 * that title is already open — a comment on it. The body has the five sections an idea-loop issue needs.
 * @param {object} input
 * @param {string} input.date    YYYY-MM-DD of the run
 * @param {string} input.step    the step that failed, as the workflow names it
 * @param {string} input.runUrl  link to the workflow run
 * @param {{number:number,title:string}[]} input.open  open issues (any title)
 * @returns {{title:string, body:string, labels:string[], comment:number|null}}
 */
export function failureAlert({ date, step, runUrl, open }) {
  const title = `每日发版失败：${date} ${step}`;
  const same = open.find((i) => i.title === title);
  const body = same
    ? `又一次失败在「${step}」：${runUrl}`
    : [
        '## 背景',
        '每天北京时间 04:00 的发版工作流（.github/workflows/release.yml）把 main 上 CI 通过的改动发成 dyna Release、升插件版本，再 fast-forward 推到 release 分支。任一步失败就停在那一步，不推 release。',
        '',
        '## 问题',
        `${date} 的发版停在「${step}」：这一天的改动没有发出去。`,
        '',
        '## 证据',
        `运行日志：${runUrl}`,
        '',
        '## 影响范围',
        '用插件的机器拿不到上次发版以来的改动，直到下一次发版成功。',
        '',
        '## 从哪发现',
        '每日发版工作流',
      ].join('\n');
  return { title, body, labels: ['status:triage'], comment: same ? same.number : null };
}

/** Whether the plan releases nothing. */
export const isEmpty = (plan) => !plan.dyna && plan.floors.length === 0 && plan.plugins.length === 0;
