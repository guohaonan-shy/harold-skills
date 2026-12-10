/**
 * The rule behind scripts/plugin-version.test.mjs: a development PR leaves every plugin's `version` as it
 * was at the fork point; the daily release raises it. Pure — no git, no filesystem — so the test can feed
 * it constructed inputs. `compareVersions` is also what the release uses to order versions.
 */

// `x.y.z`, optionally with a semver prerelease suffix such as `-beta.1` (a beta of x.y.z).
const VERSION = /^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z]+(?:\.[0-9A-Za-z]+)*))?$/;

/** Compare two prerelease suffixes the semver way: dot-separated, numbers numerically, words as text, numbers first. */
function comparePrerelease(a, b) {
  const xa = a.split('.');
  const xb = b.split('.');
  for (let i = 0; i < Math.max(xa.length, xb.length); i++) {
    if (xa[i] === undefined) return -1;
    if (xb[i] === undefined) return 1;
    const na = /^\d+$/.test(xa[i]);
    const nb = /^\d+$/.test(xb[i]);
    if (na && nb) {
      const d = Number(xa[i]) - Number(xb[i]);
      if (d !== 0) return d;
    } else if (na !== nb) {
      return na ? -1 : 1;
    } else if (xa[i] !== xb[i]) {
      return xa[i] < xb[i] ? -1 : 1;
    }
  }
  return 0;
}

/**
 * Compare two `x.y.z[-prerelease]` strings: the three numbers segment by segment, then a release
 * sorts after its own prereleases (`0.2.0-beta.1` < `0.2.0`). Returns <0, 0 or >0.
 */
export function compareVersions(a, b) {
  const pa = VERSION.exec(a);
  const pb = VERSION.exec(b);
  if (!pa || !pb) throw new Error(`not an x.y.z version: ${!pa ? a : b}`);
  for (let i = 1; i <= 3; i++) {
    const d = Number(pa[i]) - Number(pb[i]);
    if (d !== 0) return d;
  }
  if (pa[4] === undefined && pb[4] === undefined) return 0;
  if (pa[4] === undefined) return 1;
  if (pb[4] === undefined) return -1;
  return comparePrerelease(pa[4], pb[4]);
}

/**
 * @param {object} input
 * @param {Record<string,string>} input.baseVersions     plugin dir -> version at the fork point (absent = new plugin)
 * @param {Record<string,string>} input.currentVersions  plugin dir -> version in the working tree
 * @param {string} [input.baseRef]  only used in messages
 * @returns {string[]} one message per plugin whose version changed
 */
export function findViolations({ baseVersions, currentVersions, baseRef = 'origin/main' }) {
  const violations = [];
  for (const [plugin, current] of Object.entries(currentVersions)) {
    if (!(plugin in baseVersions)) continue;
    const base = baseVersions[plugin];
    if (current === base) continue;
    violations.push(
      `${plugin}: version 从 ${base} 改成了 ${current}（相对 ${baseRef} 的分叉点）。` +
        `版本由每日发版升，开发 PR 不改：把 ${plugin}/.claude-plugin/plugin.json 的 version 改回 ${base}（有 .antigravity-plugin、.codex-plugin 清单的一起改回）。`,
    );
  }
  return violations;
}
