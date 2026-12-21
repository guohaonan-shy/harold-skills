import { test } from 'node:test';
import assert from 'node:assert/strict';
import { chmodSync, mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { findPlaywright, formatLaunchFailure } from './find-playwright.mjs';

function withTempDir(fn) {
  const dir = mkdtempSync(join(tmpdir(), 'find-playwright-'));
  try {
    return fn(dir);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

function makeFakePlaywrightCore(pkgDir) {
  mkdirSync(pkgDir, { recursive: true });
  writeFileSync(join(pkgDir, 'package.json'), JSON.stringify({ name: 'playwright-core', main: 'index.js' }));
  const entry = join(pkgDir, 'index.js');
  writeFileSync(entry, 'module.exports = {};\n');
  return realpathSync(entry);
}

function makeFakeCliBin(binDir, targetScript) {
  mkdirSync(binDir, { recursive: true });
  mkdirSync(join(targetScript, '..'), { recursive: true });
  writeFileSync(targetScript, '#!/usr/bin/env node\n');
  chmodSync(targetScript, 0o755);
  const link = join(binDir, 'playwright-cli');
  symlinkSync(targetScript, link);
  return link;
}

test('collects playwright-core in priority order: project local -> PATH playwright-cli -> npm root -g (nested then top-level) -> npx cache', () => {
  withTempDir((root) => {
    const cwd = join(root, 'proj');
    const localEntry = makeFakePlaywrightCore(join(cwd, 'node_modules', 'playwright-core'));

    const cliPkg = join(root, 'brew', 'lib', 'node_modules', '@playwright', 'cli');
    const cliEntry = makeFakePlaywrightCore(join(cliPkg, 'node_modules', 'playwright-core'));
    const binDir = join(root, 'brew', 'bin');
    makeFakeCliBin(binDir, join(cliPkg, 'playwright-cli.js'));

    const npmRoot = join(root, 'global-npm', 'node_modules');
    const npmNestedEntry = makeFakePlaywrightCore(join(npmRoot, '@playwright', 'cli', 'node_modules', 'playwright-core'));
    const npmTopEntry = makeFakePlaywrightCore(join(npmRoot, 'playwright-core'));

    const home = join(root, 'home');
    const npxEntry = makeFakePlaywrightCore(join(home, '.npm', '_npx', 'abc123', 'node_modules', 'playwright-core'));

    const { cores, searched } = findPlaywright({
      cwd,
      home,
      pathEnv: binDir,
      npmRootGlobal: () => npmRoot,
    });

    assert.deepEqual(cores, [localEntry, cliEntry, npmNestedEntry, npmTopEntry, npxEntry]);
    assert.equal(searched.length, 4);
  });
});

test('resolves symlinked playwright-cli on PATH and deduplicates identical realpaths across sources', () => {
  withTempDir((root) => {
    const cwd = join(root, 'empty-proj');
    mkdirSync(cwd, { recursive: true });

    const npmRoot = join(root, 'global', 'node_modules');
    const cliPkg = join(npmRoot, '@playwright', 'cli');
    const sharedEntry = makeFakePlaywrightCore(join(cliPkg, 'node_modules', 'playwright-core'));

    const binDir = join(root, 'bin');
    const directLink = join(root, 'cellar', 'playwright-cli');
    makeFakeCliBin(join(root, 'cellar'), join(cliPkg, 'playwright-cli.js'));
    mkdirSync(binDir, { recursive: true });
    symlinkSync(directLink, join(binDir, 'playwright-cli'));

    const { cores } = findPlaywright({
      cwd,
      home: join(root, 'home'),
      pathEnv: binDir,
      npmRootGlobal: () => npmRoot,
    });

    assert.deepEqual(cores, [sharedEntry]);
  });
});

test('continues silently when individual sources are missing, broken, or fail', () => {
  withTempDir((root) => {
    const cwd = join(root, 'no-deps');
    mkdirSync(cwd, { recursive: true });

    const home = join(root, 'home');
    const npxEntry = makeFakePlaywrightCore(join(home, '.npm', '_npx', 'only-cache', 'node_modules', 'playwright-core'));

    const { cores, searched } = findPlaywright({
      cwd,
      home,
      pathEnv: join(root, 'nonexistent-bin'),
      npmRootGlobal: () => {
        throw new Error('npm not found');
      },
    });

    assert.deepEqual(cores, [npxEntry]);
    assert.equal(searched.length, 4);
  });
});

test('falls back to npm root -g top-level playwright-core when PATH has no playwright-cli and @playwright/cli is absent', () => {
  withTempDir((root) => {
    const cwd = join(root, 'no-deps');
    mkdirSync(cwd, { recursive: true });

    const npmRoot = join(root, 'custom-global-root');
    const topEntry = makeFakePlaywrightCore(join(npmRoot, 'playwright-core'));

    const { cores } = findPlaywright({
      cwd,
      home: join(root, 'home'),
      pathEnv: '',
      npmRootGlobal: () => npmRoot,
    });

    assert.deepEqual(cores, [topEntry]);
  });
});

test('formatLaunchFailure includes searched sources, launch attempts, and install guidance', () => {
  const noCoresMsg = formatLaunchFailure({
    searched: ['project local (/tmp/proj): not found', 'PATH playwright-cli: not found'],
    attempts: [],
  });
  assert.match(noCoresMsg, /playwright-core/);
  assert.match(noCoresMsg, /project local \(\/tmp\/proj\)/);
  assert.match(noCoresMsg, /npm i -g @playwright\/cli/);

  const launchFailMsg = formatLaunchFailure({
    searched: ['PATH playwright-cli: /opt/pw/index.js'],
    attempts: ['/opt/pw/index.js (default browser): Executable does not exist'],
  });
  assert.match(launchFailMsg, /Executable does not exist/);
  assert.match(launchFailMsg, /npm i -g @playwright\/cli/);
});
