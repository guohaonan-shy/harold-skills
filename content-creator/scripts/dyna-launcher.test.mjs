/**
 * Tests for content-creator's `libexec/dyna` launcher: binary resolution (~/.local/bin, PATH, download),
 * checksum verification, range enforcement, env overrides (`CONTENT_CREATOR_DYNA_BIN`, `CONTENT_CREATOR_RELEASE_*`),
 * argument/stdin/exit-code passthrough, and end-to-end `dyna writer lint --profile=essay` execution.
 */
import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import {
  accessSync,
  chmodSync,
  constants,
  copyFileSync,
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  readlinkSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs';
import { createHash } from 'node:crypto';
import { tmpdir } from 'node:os';
import { basename, dirname, join, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const needsGo = { skip: spawnSync('go', ['version']).status !== 0 };
const RANGE = '>=0.0.64 <1.0.0';

const tempDirs = [];
const tmp = (what) => {
  const dir = realpathSync(mkdtempSync(join(tmpdir(), `content-creator-dyna-${what}-`)));
  tempDirs.push(dir);
  return dir;
};
after(() => {
  for (const dir of tempDirs) rmSync(dir, { recursive: true, force: true });
});

function pluginWith(range = RANGE) {
  const root = tmp('plugin');
  mkdirSync(join(root, 'libexec'));
  copyFileSync(join(pluginRoot, 'libexec', 'dyna'), join(root, 'libexec', 'dyna'));
  chmodSync(join(root, 'libexec', 'dyna'), 0o755);
  writeFileSync(join(root, 'dyna-version'), `# a comment line\n${range}\n`);
  return root;
}

function launch(root, home, args, { path = '', env = {}, input, cwd } = {}) {
  const PATH = [path, '/usr/bin', '/bin', '/usr/sbin', '/sbin'].filter(Boolean).join(':');
  const r = spawnSync(join(root, 'libexec', 'dyna'), args, { encoding: 'utf8', input, cwd, env: { PATH, HOME: home, ...env } });
  return { code: r.status, out: r.stdout, err: r.stderr };
}

const built = new Map();
function dynaOf(version) {
  if (!built.has(version)) {
    const out = join(tmp('build'), 'dyna');
    const r = spawnSync(
      'go',
      ['build', '-ldflags', `-X github.com/guohaonan-shy/harold-skills/dyna/internal/version.Version=${version}`, '-o', out, './cmd/dyna'],
      { cwd: join(pluginRoot, '..', 'dyna'), encoding: 'utf8' },
    );
    assert.equal(r.status, 0, r.stderr);
    built.set(version, out);
  }
  return built.get(version);
}

const platform = () => {
  const os = { Darwin: 'darwin', Linux: 'linux' }[spawnSync('uname', ['-s'], { encoding: 'utf8' }).stdout.trim()];
  const arch = { arm64: 'arm64', aarch64: 'arm64', x86_64: 'amd64', amd64: 'amd64' }[spawnSync('uname', ['-m'], { encoding: 'utf8' }).stdout.trim()];
  return `${os}_${arch}`;
};

function releaseWith(versions, { lie = false } = {}) {
  const dir = tmp('release');
  for (const v of versions) {
    const sub = join(dir, `dyna-v${v}`);
    mkdirSync(sub);
    const archive = `dyna_${v}_${platform()}.tar.gz`;
    assert.equal(spawnSync('tar', ['-czf', join(sub, archive), '-C', dirname(dynaOf(v)), 'dyna']).status, 0);
    const sum = lie ? '0'.repeat(64) : createHash('sha256').update(readFileSync(join(sub, archive))).digest('hex');
    writeFileSync(join(sub, `dyna_${v}_checksums.txt`), `${sum}  ${archive}\n`);
  }
  writeFileSync(
    join(dir, 'releases.json'),
    JSON.stringify([...versions, '1.0.0'].map((v) => ({ tag_name: `dyna-v${v}` })).concat({ tag_name: 'v9.9.9' }), null, 2),
  );
  return {
    CONTENT_CREATOR_RELEASE_BASE: `file://${dir}`,
    CONTENT_CREATOR_RELEASE_API: `file://${join(dir, 'releases.json')}`,
  };
}
const offline = () => ({
  CONTENT_CREATOR_RELEASE_BASE: 'file:///nowhere',
  CONTENT_CREATOR_RELEASE_API: 'file:///nowhere/releases.json',
});

function put(file, dest) {
  mkdirSync(dirname(dest), { recursive: true });
  copyFileSync(file, dest);
  chmodSync(dest, 0o755);
  return dest;
}
const local = (home) => join(home, '.local', 'bin', 'dyna');
const reported = (file) => spawnSync(file, ['version'], { encoding: 'utf8' }).stdout.trim();

test('CONTENT_CREATOR_DYNA_BIN runs that binary directly, exports CONTENT_CREATOR_PLUGIN_ROOT, and passes args, stdin and exit code', () => {
  const root = pluginWith();
  const stub = join(tmp('stub'), 'fake-dyna');
  writeFileSync(
    stub,
    [
      '#!/bin/sh',
      'printf "root=%s\\n" "$CONTENT_CREATOR_PLUGIN_ROOT"',
      'printf "args=%s\\n" "$*"',
      'printf "stdin=%s\\n" "$(cat)"',
      'exit 42',
    ].join('\n') + '\n',
  );
  chmodSync(stub, 0o755);

  const r = launch(root, tmp('home'), ['writer', 'lint', '--profile=essay'], {
    env: { ...offline(), CONTENT_CREATOR_DYNA_BIN: stub },
    input: 'hello from stdin',
  });
  assert.equal(r.code, 42);
  assert.equal(r.out, `root=${root}\nargs=writer lint --profile=essay\nstdin=hello from stdin\n`);
  assert.equal(r.err, '');
});

test('no dyna anywhere: the newest release inside the range goes to ~/.local/bin/dyna and the call runs', needsGo, () => {
  const home = tmp('home');
  const r = launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.64', '0.0.68']) });
  assert.equal(r.code, 0, r.err);
  assert.equal(r.out, '0.0.68\n');
  assert.equal(reported(local(home)), '0.0.68');
});

test('installing writes nothing but the binary under HOME', needsGo, () => {
  const home = tmp('home');
  assert.equal(launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.64']) }).code, 0);
  const written = readdirSync(home, { recursive: true });
  assert.deepEqual(
    written.filter((p) => p.split(sep)[0] === '.local').sort(),
    ['.local', join('.local', 'bin'), join('.local', 'bin', 'dyna')],
  );
  const callLog = written.filter((p) => p.split(sep)[0] !== '.local');
  assert.ok(callLog.every((p) => !p.includes(sep) || /^(log|dyna-calls-.+\.jsonl)$/.test(basename(p))), callLog.join(', '));
});

test('a package whose checksum does not match is not installed', needsGo, () => {
  const home = tmp('home');
  const r = launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.64'], { lie: true }) });
  assert.equal(r.code, 1);
  assert.match(r.err, /校验和对不上/);
  assert.equal(existsSync(local(home)), false);
});

test('nothing installed and nothing to download: a hook gets one line on stderr and exit 0, a call by hand exits 1 and says where to get it', () => {
  const root = pluginWith();
  const hook = launch(root, tmp('home'), ['writer', 'lint', '--hook'], { env: offline() });
  assert.equal(hook.code, 0);
  assert.equal(hook.out, '');
  assert.equal(hook.err.trim().split('\n').length, 1, hook.err);
  const hand = launch(root, tmp('home'), ['writer', 'lint'], { env: offline() });
  assert.equal(hand.code, 1);
  assert.equal(hand.out, '');
  assert.match(hand.err, /读不到发布列表/);
  assert.match(hand.err, /content-creator 的命令行 dyna 用不了/);
  assert.match(hand.err, /releases 下载 dyna 放到/);
});

test('--hook after -- is an argument of the call, not a hook', () => {
  assert.equal(launch(pluginWith(), tmp('home'), ['x', '--', '--hook'], { env: offline() }).code, 1);
});

test('~/.local/bin/dyna goes before the one on PATH; without it the one on PATH runs; neither reads the release list', needsGo, () => {
  const root = pluginWith();
  const dir = tmp('path');
  put(dynaOf('0.0.65'), join(dir, 'dyna'));
  const home = tmp('home');
  assert.equal(launch(root, home, ['version'], { path: dir, env: offline() }).out, '0.0.65\n');
  assert.equal(existsSync(join(home, '.local')), false, 'nothing copied');
  put(dynaOf('0.0.66'), local(home));
  const r = launch(root, home, ['version'], { path: dir, env: offline() });
  assert.deepEqual([r.out, r.err], ['0.0.66\n', '']);
});

test('the arguments and exit code pass through to the resolved binary', needsGo, () => {
  const home = tmp('home');
  put(dynaOf('0.0.64'), local(home));
  const r = launch(pluginWith(), home, ['writer', 'no-such-command'], { env: offline() });
  assert.notEqual(r.code, 0);
  assert.match(r.err, /no-such-command/);
});

test('one over the ceiling is not run and says to update the plugin', needsGo, () => {
  const home = tmp('home');
  put(dynaOf('1.0.0'), local(home));
  const r = launch(pluginWith(), home, ['version'], { env: offline() });
  assert.equal(r.code, 1);
  assert.equal(r.out, '');
  assert.match(r.err, /更新插件/);
});

test('one below the floor is replaced, then the call runs; stdout is only the call\'s', needsGo, () => {
  const home = tmp('home');
  put(dynaOf('0.0.63'), local(home));
  const r = launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.63', '0.0.65']) });
  assert.equal(r.code, 0, r.err);
  assert.equal(r.out, '0.0.65\n');
  assert.equal(reported(local(home)), '0.0.65');
});

test('too old behind a link: the file the link ends at is replaced and the link stays a link', needsGo, () => {
  const home = tmp('home');
  const real = put(dynaOf('0.0.63'), join(home, 'elsewhere', 'dyna'));
  mkdirSync(join(home, '.local', 'bin'), { recursive: true });
  symlinkSync(join('..', '..', 'elsewhere', 'hop'), local(home));
  symlinkSync(real, join(home, 'elsewhere', 'hop'));
  const r = launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.65']) });
  assert.equal(r.code, 0, r.err);
  assert.ok(lstatSync(local(home)).isSymbolicLink());
  assert.equal(readlinkSync(local(home)), join('..', '..', 'elsewhere', 'hop'));
  assert.ok(lstatSync(join(home, 'elsewhere', 'hop')).isSymbolicLink());
  assert.ok(!lstatSync(real).isSymbolicLink());
  assert.equal(reported(real), '0.0.65');
});

test('too old and the upgrade fails: a hook is not stopped, a call by hand exits 1, the old binary stays', needsGo, () => {
  const home = tmp('home');
  put(dynaOf('0.0.63'), local(home));
  const root = pluginWith();
  const hook = launch(root, home, ['writer', 'lint', '--hook'], { env: offline() });
  assert.equal(hook.code, 0);
  assert.equal(hook.out, '');
  assert.equal(hook.err.trim().split('\n').length, 1, hook.err);
  assert.equal(launch(root, home, ['version'], { env: offline() }).code, 1);
  assert.equal(reported(local(home)), '0.0.63');
});

function otherLauncher(current, next) {
  const dir = tmp('other');
  const owned = put(current, join(dir, 'owned', 'dyna'));
  const script = join(dir, 'bin', 'dyna');
  mkdirSync(dirname(script));
  writeFileSync(
    script,
    `#!/bin/sh\nif [ "$1 $2" = "self upgrade" ]; then ${next ? `cp "${next}" "${owned}.new" && mv -f "${owned}.new" "${owned}"` : 'exit 1'}; exit; fi\nexec "${owned}" "$@"\n`,
  );
  chmodSync(script, 0o755);
  return { path: dirname(script), script, owned, text: readFileSync(script, 'utf8') };
}

test('the dyna on PATH is another plugin\'s launcher and its binary is too old: it is asked to upgrade, and is not written over', needsGo, () => {
  const other = otherLauncher(dynaOf('0.0.63'), dynaOf('0.0.65'));
  const home = tmp('home');
  const r = launch(pluginWith(), home, ['version'], { path: other.path, env: offline() });
  assert.equal(r.code, 0, r.err);
  assert.equal(r.out, '0.0.65\n');
  assert.equal(readFileSync(other.script, 'utf8'), other.text);
  assert.equal(existsSync(join(home, '.local')), false);
});

test('that launcher fails to upgrade: it is still not written over, a hook is not stopped', needsGo, () => {
  const other = otherLauncher(dynaOf('0.0.63'), null);
  const r = launch(pluginWith(), tmp('home'), ['writer', 'lint', '--hook'], { path: other.path, env: releaseWith(['0.0.65']) });
  assert.equal(r.code, 0);
  assert.equal(r.err.trim().split('\n').length, 1, r.err);
  assert.equal(readFileSync(other.script, 'utf8'), other.text);
});

test('end-to-end: libexec/dyna writer lint --profile=essay on a frontmatter-less essay with Chinese corner quotes exits 1 and reports zh-corner-quote without required-fields', needsGo, () => {
  const home = tmp('home');
  const essayDir = tmp('essay');
  const essayPath = join(essayDir, 'note.md');
  writeFileSync(essayPath, '这是一段纯文本随笔，里面用了「直角引号」做测试。\n');

  const r = launch(pluginRoot, home, ['writer', 'lint', '--profile=essay', essayPath], {
    env: { ...offline(), CONTENT_CREATOR_DYNA_BIN: dynaOf('0.0.64') },
  });
  assert.equal(r.code, 1, `expected exit 1, got ${r.code}; out=${r.out}; err=${r.err}`);
  const payload = JSON.parse(r.out);
  assert.equal(payload.clean, false);
  assert.ok(Array.isArray(payload.rules?.['zh-corner-quote']) && payload.rules['zh-corner-quote'].length >= 1, r.out);
  assert.equal(payload.rules?.['required-fields'], undefined, r.out);
});

test('end-to-end: libexec/dyna writer map runs cleanly on a plain essay', needsGo, () => {
  const home = tmp('home');
  const essayDir = tmp('essay-map');
  const essayPath = join(essayDir, 'note.md');
  writeFileSync(essayPath, '# 随笔标题\n\n第一段测试正文。\n');

  const r = launch(pluginRoot, home, ['writer', 'map', essayPath], {
    env: { ...offline(), CONTENT_CREATOR_DYNA_BIN: dynaOf('0.0.64') },
  });
  assert.equal(r.code, 0, r.err);
  assert.ok(r.out.trim().length > 0);
});

test('the launcher is executable, lives in libexec/ rather than bin/, and dyna-version declares a readable range covering dyna writer (>=0.0.64)', () => {
  assert.equal(existsSync(join(pluginRoot, 'bin')), false);
  const launcher = join(pluginRoot, 'libexec', 'dyna');
  assert.equal(existsSync(launcher), true);
  assert.doesNotThrow(() => accessSync(launcher, constants.X_OK));

  const text = readFileSync(join(pluginRoot, 'dyna-version'), 'utf8')
    .split('\n')
    .filter((l) => !/^\s*#/.test(l) && l.trim())
    .join(' ')
    .trim();
  const match = text.match(/^>=(\d+)\.(\d+)\.(\d+) <(\d+)\.(\d+)\.(\d+)$/);
  assert.ok(match, `unexpected dyna-version range: ${text}`);
  const floor = [Number(match[1]), Number(match[2]), Number(match[3])];
  const minWriter = [0, 0, 64];
  const cmp = floor[0] - minWriter[0] || floor[1] - minWriter[1] || floor[2] - minWriter[2];
  assert.ok(cmp >= 0, `floor ${floor.join('.')} must be >= 0.0.64`);
});
