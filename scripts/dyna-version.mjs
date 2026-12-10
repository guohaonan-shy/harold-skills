/**
 * The rule behind scripts/dyna-version.test.mjs: a development PR does not touch what the daily release owns —
 * dyna's version in dyna/internal/version/version.go, the archived command snapshots `dyna/registry/<version>.json`
 * and the range in idea-loop/dyna-version. Pure — no git, no filesystem.
 *
 * Values are compared, not files: a comment in version.go or dyna-version may change, the version or the range may
 * not. The one snapshot a PR keeps up to date is `dyna/registry/current.json` (the Go tests check it against the
 * command tree); the release archives it as `<new version>.json`.
 */

export const VERSION_FILE = 'dyna/internal/version/version.go';
export const RANGE_FILE = 'idea-loop/dyna-version';
export const CURRENT_SNAPSHOT = 'dyna/registry/current.json';
const RULE = '版本由每日发版升，开发 PR 不改';

/** The version written in version.go: `var Version = "0.0.1"` (or a const). */
export function versionIn(source) {
  return /\bVersion\s*=\s*"(\d+\.\d+\.\d+)"/.exec(String(source))?.[1] ?? null;
}

/** Whether a changed path is dyna code (anything under dyna/ that is not a Go test file). */
export const isDynaChange = (file) => file.startsWith('dyna/') && !file.endsWith('_test.go');

/** Whether a path is a snapshot archived for a released version: `dyna/registry/<x.y.z>.json`. */
export const isArchivedSnapshot = (file) => /^dyna\/registry\/\d+\.\d+\.\d+\.json$/.test(file);

/**
 * @param {object} input
 * @param {string[]} input.changedFiles     repo-relative paths changed since the fork point
 * @param {string|null} input.baseVersion   version at the fork point; null when dyna/ is not there yet (new)
 * @param {string|null} input.currentVersion version in the working tree
 * @param {string|null} input.baseRange     range in dyna-version at the fork point (comments dropped); null when new
 * @param {string|null} input.currentRange  range in the working tree; null when the file is gone
 * @param {string} [input.baseRef]          only used in messages
 * @returns {string[]}
 */
export function findViolations({ changedFiles, baseVersion, currentVersion, baseRange = null, currentRange = null, baseRef = 'origin/main' }) {
  const out = [];
  if (baseVersion !== null && currentVersion !== baseVersion) {
    out.push(
      currentVersion === null
        ? `dyna: 读不出 ${VERSION_FILE} 里的版本号（要写成 Version = "x.y.z"，保持 ${baseVersion}）。`
        : `dyna: ${VERSION_FILE} 的版本从 ${baseVersion} 改成了 ${currentVersion}。${RULE}：改回 ${baseVersion}。`,
    );
  }
  const archived = changedFiles.filter(isArchivedSnapshot);
  if (archived.length) {
    out.push(
      `dyna: 动了按版本归档的命令快照 ${archived.join('、')}。${RULE}，归档快照只在发版时写：` +
        `撤掉这些改动，改了命令只更新 ${CURRENT_SNAPSHOT}（在 dyna/ 下 go build -o ../.tmp/dyna ./cmd/dyna && ../.tmp/dyna registry --json > registry/current.json）。`,
    );
  }
  if (baseRange !== null && currentRange !== baseRange) {
    out.push(`${RANGE_FILE}: 范围从 ${baseRange} 改成了 ${currentRange ?? '（文件没了）'}（相对 ${baseRef} 的分叉点）。${RULE}，下限由每日发版对齐：改回 ${baseRange}。`);
  }
  return out;
}
