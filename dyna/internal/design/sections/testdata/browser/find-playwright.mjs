import { spawnSync } from 'node:child_process';
import { accessSync, constants, existsSync, readdirSync, realpathSync, statSync } from 'node:fs';
import { createRequire } from 'node:module';
import { homedir } from 'node:os';
import { delimiter, join, resolve } from 'node:path';

const INSTALL_HINT = 'npm i -g @playwright/cli';

const dirs = (p) => {
  try {
    return existsSync(p) && statSync(p).isDirectory() ? readdirSync(p).map((n) => join(p, n)) : [];
  } catch {
    return [];
  }
};

function canonicalPath(p) {
  try {
    return realpathSync(p);
  } catch {
    return resolve(p);
  }
}

function resolveFrom(anchorFile, specifier) {
  try {
    return createRequire(anchorFile).resolve(specifier);
  } catch {
    return null;
  }
}

function findCliOnPath(pathEnv) {
  if (!pathEnv) return null;
  for (const dir of pathEnv.split(delimiter)) {
    if (!dir) continue;
    const candidate = join(dir, 'playwright-cli');
    try {
      if (!statSync(candidate).isFile()) continue;
      accessSync(candidate, constants.X_OK);
      return candidate;
    } catch {}
  }
  return null;
}

function defaultNpmRootGlobal(pathEnv) {
  try {
    const res = spawnSync('npm', ['root', '-g'], {
      encoding: 'utf8',
      env: { ...process.env, PATH: pathEnv },
    });
    if (res.error || res.status !== 0) return null;
    return res.stdout.trim() || null;
  } catch {
    return null;
  }
}

/**
 * Collects deduplicated `playwright-core` entry paths in priority order (project local,
 * realpath of `playwright-cli` on PATH, `npm root -g` nested `@playwright/cli` and top-level,
 * then `~/.npm/_npx` cache) along with cached Chromium headless shell executables and a
 * diagnostic list of searched sources.
 */
export function findPlaywright(opts = {}) {
  const cwd = opts.cwd ?? process.cwd();
  const home = opts.home ?? homedir();
  const pathEnv = opts.pathEnv ?? (process.env.PATH || '');
  const npmRootGlobal = opts.npmRootGlobal ?? (() => defaultNpmRootGlobal(pathEnv));

  const cores = [];
  const seen = new Set();
  const searched = [];

  const addCore = (resolved) => {
    if (!resolved) return null;
    const canon = canonicalPath(resolved);
    if (!seen.has(canon)) {
      seen.add(canon);
      cores.push(canon);
    }
    return canon;
  };

  const localCore = addCore(resolveFrom(join(cwd, 'noop.js'), 'playwright-core'));
  searched.push(`project local (${cwd}): ${localCore ?? 'not found'}`);

  const cliPath = findCliOnPath(pathEnv);
  if (cliPath) {
    const realCli = canonicalPath(cliPath);
    const cliCore = addCore(resolveFrom(realCli, 'playwright-core'));
    searched.push(`PATH playwright-cli (${realCli}): ${cliCore ?? 'playwright-core not found'}`);
  } else {
    searched.push('PATH playwright-cli: not found');
  }

  let npmRoot = null;
  try {
    npmRoot = npmRootGlobal();
  } catch {
    npmRoot = null;
  }
  if (npmRoot) {
    const found = [];
    const nested = addCore(resolveFrom(join(npmRoot, '@playwright', 'cli', 'noop.js'), 'playwright-core'));
    if (nested) found.push(nested);
    const topLevel = addCore(resolveFrom(join(npmRoot, 'noop.js'), join(npmRoot, 'playwright-core')));
    if (topLevel && topLevel !== nested) found.push(topLevel);
    searched.push(`npm root -g (${npmRoot}): ${found.length > 0 ? found.join(', ') : 'not found'}`);
  } else {
    searched.push('npm root -g: unavailable');
  }

  const npxRoot = join(home, '.npm', '_npx');
  const npxFound = [];
  for (const d of dirs(npxRoot)) {
    const core = addCore(resolveFrom(join(d, 'noop.js'), join(d, 'node_modules', 'playwright-core')));
    if (core) npxFound.push(core);
  }
  searched.push(`npx cache (${npxRoot}): ${npxFound.length > 0 ? npxFound.join(', ') : 'not found'}`);

  const caches = [join(home, 'Library', 'Caches', 'ms-playwright'), join(home, '.cache', 'ms-playwright')];
  const exes = caches
    .flatMap(dirs)
    .filter((d) => /chromium_headless_shell-/.test(d))
    .sort()
    .reverse()
    .flatMap((d) => dirs(d))
    .flatMap((d) => dirs(d).filter((f) => /chrome-headless-shell$/.test(f)));

  return { cores, exes, searched };
}

/**
 * Formats a failure message when IDEA_LOOP_BROWSER_TESTS=1 is enabled but no usable
 * playwright-core or Chromium executable could be launched.
 */
export function formatLaunchFailure({ searched = [], attempts = [] }) {
  const lines = [];
  if (attempts.length === 0) {
    lines.push('IDEA_LOOP_BROWSER_TESTS=1 is set, but no playwright-core package was found.');
  } else {
    lines.push(`IDEA_LOOP_BROWSER_TESTS=1 is set, but Chromium failed to launch (${attempts.length} attempt(s)).`);
  }
  if (searched.length > 0) {
    lines.push('Searched sources:');
    for (const s of searched) lines.push(`  - ${s}`);
  }
  if (attempts.length > 0) {
    lines.push('Launch failures:');
    for (const a of attempts) lines.push(`  - ${a}`);
  }
  lines.push(`Install global @playwright/cli (and its browser) with: ${INSTALL_HINT}`);
  return lines.join('\n');
}
