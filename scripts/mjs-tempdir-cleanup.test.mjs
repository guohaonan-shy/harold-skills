/**
 * Guard — every .mjs file in this repository that creates a temp directory with mkdtemp / mkdtempSync
 * must also clean it up (rmSync / rm), so bare `node --test` runs do not leak into $TMPDIR.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = join(dirname(fileURLToPath(import.meta.url)), '..');

const MKDTEMP_CALL = /\bmkdtemp(Sync)?\s*\(/;
const RM_CALL = /\brm(Sync)?\s*\(/;
const COMMENT_LINE = /^\s*(\/\/|\/\*|\*)/;
const SKIP_DIRS = new Set(['.git', 'node_modules', '.tmp', '.worktrees']);

function codeLines(source) {
  return source
    .split('\n')
    .filter((line) => !COMMENT_LINE.test(line))
    .join('\n');
}

function walkMjsFiles(rootDir, currentDir = rootDir, out = []) {
  for (const entry of readdirSync(currentDir, { withFileTypes: true })) {
    if (entry.isDirectory()) {
      if (SKIP_DIRS.has(entry.name)) continue;
      walkMjsFiles(rootDir, join(currentDir, entry.name), out);
    } else if (entry.isFile() && entry.name.endsWith('.mjs')) {
      out.push(relative(rootDir, join(currentDir, entry.name)));
    }
  }
  return out.sort();
}

export function findMkdtempCleanupViolations(rootDir, files = null) {
  const candidates = files ?? walkMjsFiles(rootDir);
  const violations = [];
  for (const rel of candidates) {
    const abs = join(rootDir, rel);
    if (!existsSync(abs)) continue;
    const code = codeLines(readFileSync(abs, 'utf8'));
    if (MKDTEMP_CALL.test(code) && !RM_CALL.test(code)) {
      violations.push(`${rel}: calls mkdtemp/mkdtempSync without rm/rmSync cleanup`);
    }
  }
  return violations;
}

function withTempRoot(setup, run) {
  const root = mkdtempSync(join(tmpdir(), 'mjs-tempdir-guard-'));
  try {
    setup(root);
    run(root);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
}

function writeFile(filePath, content) {
  mkdirSync(dirname(filePath), { recursive: true });
  writeFileSync(filePath, content);
}

test('a .mjs file calling mkdtempSync without rmSync/rm is rejected', () => {
  withTempRoot(
    (root) => {
      writeFile(
        join(root, 'scripts', 'leaker.test.mjs'),
        "import { mkdtempSync } from 'node:fs';\nconst dir = mkdtempSync('/tmp/leak-');\n",
      );
    },
    (root) => {
      const violations = findMkdtempCleanupViolations(root);
      assert.equal(violations.length, 1);
      assert.match(violations[0], /scripts\/leaker\.test\.mjs/);
    },
  );
});

test('a .mjs file calling async mkdtemp without rm/rmSync is rejected', () => {
  withTempRoot(
    (root) => {
      writeFile(
        join(root, 'scripts', 'async-leaker.mjs'),
        "import { mkdtemp } from 'node:fs/promises';\nexport const make = () => mkdtemp('/tmp/leak-');\n",
      );
    },
    (root) => {
      const violations = findMkdtempCleanupViolations(root);
      assert.equal(violations.length, 1);
      assert.match(violations[0], /scripts\/async-leaker\.mjs/);
    },
  );
});

test('a .mjs file calling mkdtempSync with rmSync or rm cleanup passes', () => {
  withTempRoot(
    (root) => {
      writeFile(
        join(root, 'scripts', 'clean-sync.test.mjs'),
        "import { mkdtempSync, rmSync } from 'node:fs';\nconst d = mkdtempSync('/tmp/ok-');\nrmSync(d, { recursive: true, force: true });\n",
      );
      writeFile(
        join(root, 'scripts', 'clean-async.mjs'),
        "import { mkdtemp, rm } from 'node:fs/promises';\nexport async function run() { const d = await mkdtemp('/tmp/ok-'); await rm(d, { recursive: true, force: true }); }\n",
      );
    },
    (root) => {
      assert.deepEqual(findMkdtempCleanupViolations(root), []);
    },
  );
});

test('a .mjs file without mkdtemp calls is ignored', () => {
  withTempRoot(
    (root) => {
      writeFile(join(root, 'scripts', 'plain.mjs'), 'export const value = 1;\n');
    },
    (root) => {
      assert.deepEqual(findMkdtempCleanupViolations(root), []);
    },
  );
});

test('all committed .mjs files in this repository clean up their mkdtemp directories', () => {
  const files = execFileSync('git', ['ls-files', '*.mjs'], { cwd: repoRoot, encoding: 'utf8' })
    .split('\n')
    .filter(Boolean);
  assert.ok(files.length > 50, `expected committed .mjs files, got ${files.length}`);
  const violations = findMkdtempCleanupViolations(repoRoot, files);
  assert.deepEqual(violations, [], `\n${violations.join('\n')}`);
});
