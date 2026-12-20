/**
 * The plugin's launcher, `libexec/dyna`: it finds a command line (~/.local/bin, then PATH), downloads one when there is
 * none, upgrades one below the floor, never stops a hook when unavailable, and surfaces `noindex` SEO errors via
 * `dyna seo check --hook` with exit code 2.
 */
import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { chmodSync, copyFileSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, readlinkSync, realpathSync, rmSync, symlinkSync, utimesSync, writeFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { tmpdir } from 'node:os';
import { basename, dirname, join, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const needsGo = { skip: spawnSync('go', ['version']).status !== 0 };
const RANGE = '>=0.0.51 <1.0.0';

const tempDirs = [];
const tmp = (what) => {
  const dir = realpathSync(mkdtempSync(join(tmpdir(), `seo-expert-dyna-${what}-`)));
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
    const r = spawnSync('go', ['build', '-ldflags', `-X github.com/guohaonan-shy/harold-skills/dyna/internal/version.Version=${version}`, '-o', out, './cmd/dyna'], { cwd: join(pluginRoot, '..', 'dyna'), encoding: 'utf8' });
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
  writeFileSync(join(dir, 'releases.json'), JSON.stringify([...versions, '1.0.0'].map((v) => ({ tag_name: `dyna-v${v}` })).concat({ tag_name: 'v9.9.9' }), null, 2));
  return { SEO_EXPERT_RELEASE_BASE: `file://${dir}`, SEO_EXPERT_RELEASE_API: `file://${join(dir, 'releases.json')}` };
}
const offline = () => ({ SEO_EXPERT_RELEASE_BASE: 'file:///nowhere', SEO_EXPERT_RELEASE_API: 'file:///nowhere/releases.json' });

function put(file, dest) {
  mkdirSync(dirname(dest), { recursive: true });
  copyFileSync(file, dest);
  chmodSync(dest, 0o755);
  return dest;
}
const local = (home) => join(home, '.local', 'bin', 'dyna');
const reported = (file) => spawnSync(file, ['version'], { encoding: 'utf8' }).stdout.trim();

// ---------- none on the machine ----------

test('no dyna anywhere: the newest release inside the range goes to ~/.local/bin/dyna and the call runs', needsGo, () => {
  const home = tmp('home');
  const r = launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.51', '0.0.55']) });
  assert.equal(r.code, 0, r.err);
  assert.equal(r.out, '0.0.55\n');
  assert.equal(reported(local(home)), '0.0.55');
});

test('installing writes nothing but the binary under HOME', needsGo, () => {
  const home = tmp('home');
  assert.equal(launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.51']) }).code, 0);
  const written = readdirSync(home, { recursive: true });
  assert.deepEqual(written.filter((p) => p.split(sep)[0] === '.local').sort(), ['.local', join('.local', 'bin'), join('.local', 'bin', 'dyna')]);
  // the installed dyna, once it runs, leaves its own call log (<dir>/log/dyna-calls-<month>.jsonl); that is not the installer's
  const callLog = written.filter((p) => p.split(sep)[0] !== '.local');
  assert.ok(callLog.every((p) => !p.includes(sep) || /^(log|dyna-calls-.+\.jsonl)$/.test(basename(p))), callLog.join(', '));
});

test('a package whose checksum does not match is not installed', needsGo, () => {
  const home = tmp('home');
  const r = launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.51'], { lie: true }) });
  assert.equal(r.code, 1);
  assert.match(r.err, /校验和对不上/);
  assert.equal(existsSync(local(home)), false);
});

test('nothing installed and nothing to download: a hook gets one line on stderr and exit 0, a call by hand exits 1 and says where to get it', () => {
  const root = pluginWith();
  const hook = launch(root, tmp('home'), ['seo', 'check', '--hook'], { env: offline() });
  assert.equal(hook.code, 0);
  assert.equal(hook.out, '');
  assert.equal(hook.err.trim().split('\n').length, 1, hook.err);
  const hand = launch(root, tmp('home'), ['seo', 'workspace', 'show'], { env: offline() });
  assert.equal(hand.code, 1);
  assert.equal(hand.out, '');
  assert.match(hand.err, /读不到发布列表/);
  assert.match(hand.err, /releases 下载 dyna 放到/);
});

test('--hook after -- is an argument of the call, not a hook', () => {
  assert.equal(launch(pluginWith(), tmp('home'), ['x', '--', '--hook'], { env: offline() }).code, 1);
});

// ---------- which one ----------

test('~/.local/bin/dyna goes before the one on PATH; without it the one on PATH runs; neither reads the release list', needsGo, () => {
  const root = pluginWith();
  const dir = tmp('path');
  put(dynaOf('0.0.52'), join(dir, 'dyna'));
  const home = tmp('home');
  assert.equal(launch(root, home, ['version'], { path: dir, env: offline() }).out, '0.0.52\n');
  assert.equal(existsSync(join(home, '.local')), false, 'nothing copied');
  put(dynaOf('0.0.53'), local(home));
  const r = launch(root, home, ['version'], { path: dir, env: offline() });
  assert.deepEqual([r.out, r.err], ['0.0.53\n', '']);
});

test('the arguments, the standard input and the exit code pass through', needsGo, () => {
  const home = tmp('home');
  put(dynaOf('0.0.52'), local(home));
  const r = launch(pluginWith(), home, ['seo', 'no-such-command'], { env: offline() });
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

// ---------- too old ----------

test('one below the floor is replaced, then the call runs; stdout is only the call\'s', needsGo, () => {
  const home = tmp('home');
  put(dynaOf('0.0.50'), local(home));
  const r = launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.50', '0.0.52']) });
  assert.equal(r.code, 0, r.err);
  assert.equal(r.out, '0.0.52\n');
  assert.equal(reported(local(home)), '0.0.52');
});

test('too old behind a link: the file the link ends at is replaced and the link stays a link', needsGo, () => {
  const home = tmp('home');
  const real = put(dynaOf('0.0.50'), join(home, 'elsewhere', 'dyna'));
  mkdirSync(join(home, '.local', 'bin'), { recursive: true });
  symlinkSync(join('..', '..', 'elsewhere', 'hop'), local(home));
  symlinkSync(real, join(home, 'elsewhere', 'hop'));
  const r = launch(pluginWith(), home, ['version'], { env: releaseWith(['0.0.52']) });
  assert.equal(r.code, 0, r.err);
  assert.ok(lstatSync(local(home)).isSymbolicLink());
  assert.equal(readlinkSync(local(home)), join('..', '..', 'elsewhere', 'hop'));
  assert.ok(lstatSync(join(home, 'elsewhere', 'hop')).isSymbolicLink());
  assert.ok(!lstatSync(real).isSymbolicLink());
  assert.equal(reported(real), '0.0.52');
});

test('too old and the upgrade fails: a hook is not stopped, a call by hand exits 1, the old binary stays', needsGo, () => {
  const home = tmp('home');
  put(dynaOf('0.0.50'), local(home));
  const root = pluginWith();
  const hook = launch(root, home, ['seo', 'check', '--hook'], { env: offline() });
  assert.equal(hook.code, 0);
  assert.equal(hook.out, '');
  assert.equal(hook.err.trim().split('\n').length, 1, hook.err);
  assert.equal(launch(root, home, ['version'], { env: offline() }).code, 1);
  assert.equal(reported(local(home)), '0.0.50');
});

// ---------- another plugin's launcher on PATH ----------

function otherLauncher(current, next) {
  const dir = tmp('other');
  const owned = put(current, join(dir, 'owned', 'dyna'));
  const script = join(dir, 'bin', 'dyna');
  mkdirSync(dirname(script));
  writeFileSync(script, `#!/bin/sh\nif [ "$1 $2" = "self upgrade" ]; then ${next ? `cp "${next}" "${owned}.new" && mv -f "${owned}.new" "${owned}"` : 'exit 1'}; exit; fi\nexec "${owned}" "$@"\n`);
  chmodSync(script, 0o755);
  return { path: dirname(script), script, owned, text: readFileSync(script, 'utf8') };
}

test('the dyna on PATH is another plugin\'s launcher and its binary is too old: it is asked to upgrade, and is not written over', needsGo, () => {
  const other = otherLauncher(dynaOf('0.0.50'), dynaOf('0.0.52'));
  const home = tmp('home');
  const r = launch(pluginWith(), home, ['version'], { path: other.path, env: offline() });
  assert.equal(r.code, 0, r.err);
  assert.equal(r.out, '0.0.52\n');
  assert.equal(readFileSync(other.script, 'utf8'), other.text);
  assert.equal(existsSync(join(home, '.local')), false);
});

test('that launcher fails to upgrade: it is still not written over, a hook is not stopped', needsGo, () => {
  const other = otherLauncher(dynaOf('0.0.50'), null);
  const r = launch(pluginWith(), tmp('home'), ['seo', 'check', '--hook'], { path: other.path, env: releaseWith(['0.0.52']) });
  assert.equal(r.code, 0);
  assert.equal(r.err.trim().split('\n').length, 1, r.err);
  assert.equal(readFileSync(other.script, 'utf8'), other.text);
});

// ---------- end-to-end post-build seo check hook ----------

test('build output with SEO errors triggers exit code 2 and reports the error through seo-expert/libexec/dyna seo check --hook', needsGo, () => {
  const home = tmp('home');
  const workspaceDir = tmp('ws');
  const repo = tmp('site');
  const hookDir = tmp('hook');
  assert.equal(spawnSync('git', ['init', '-q'], { cwd: repo }).status, 0);

  const bin = put(dynaOf('0.0.51'), local(home));
  const env = { ...offline(), SEO_EXPERT_HOME: workspaceDir, SEO_EXPERT_HOOK_DIR: hookDir };
  const reg = spawnSync(bin, ['seo', 'workspace', 'register', 'demo-site', '--repo', repo], { encoding: 'utf8', env: { PATH: process.env.PATH, HOME: home, ...env } });
  assert.equal(reg.status, 0, reg.stderr);
  const seoMd = join(workspaceDir, 'projects', 'demo-site', 'SEO.md');
  writeFileSync(seoMd, '# SEO\n\n## 构建与检查\n- 产物目录：`dist`\n');

  const root = pluginWith();
  const toolId = 'tool-seo-err-1';
  const prePayload = JSON.stringify({ hook_event_name: 'PreToolUse', tool_use_id: toolId, cwd: repo });
  const pre = launch(root, home, ['seo', 'check', '--hook'], { env, input: prePayload, cwd: repo });
  assert.equal(pre.code, 0, pre.err);

  mkdirSync(join(repo, 'dist'), { recursive: true });
  const htmlPath = join(repo, 'dist', 'index.html');
  writeFileSync(htmlPath, '<!doctype html><html><head></head><body><h1>Hi</h1></body></html>');
  const future = new Date(Date.now() + 5000);
  utimesSync(htmlPath, future, future);

  const postPayload = JSON.stringify({ hook_event_name: 'PostToolUse', tool_use_id: toolId, cwd: repo });
  const post = launch(root, home, ['seo', 'check', '--hook'], { env, input: postPayload, cwd: repo });
  assert.equal(post.code, 2, `expected exit 2, got ${post.code}; out=${post.out}; err=${post.err}`);
  assert.match(post.err, /Missing <title>/);
  assert.match(post.err, /Missing meta description/);
});

test('standalone seo-expert/libexec/dyna exports SEO_EXPERT_PLUGIN_ROOT so seo og layouts works with empty HOME', needsGo, () => {
  const home = tmp('home');
  // The real plugin's floor moves with each daily release: install exactly that floor, so the launcher never upgrades.
  const floor = readFileSync(join(pluginRoot, 'dyna-version'), 'utf8').match(/>=(\d+\.\d+\.\d+)/)[1];
  put(dynaOf(floor), local(home));
  const r = launch(pluginRoot, home, ['seo', 'og', 'layouts'], { env: offline() });
  assert.equal(r.code, 0, `expected exit 0, got ${r.code}; out=${r.out}; err=${r.err}`);
  const onDisk = readdirSync(join(pluginRoot, 'skills', 'og', 'assets'))
    .filter((f) => f.endsWith('.html') && !f.startsWith('_'))
    .map((f) => f.slice(0, -5))
    .sort();
  assert.deepEqual(r.out.trim().split('\n').filter(Boolean).sort(), onDisk);
});

// ---------- where it is, and who calls it ----------

test('the launcher is not in bin/, the directory a plugin puts on PATH, and the hooks call it by path', () => {
  assert.equal(existsSync(join(pluginRoot, 'bin')), false);
  const commands = [];
  const visit = (v, k) => {
    if (k === 'command' && typeof v === 'string') commands.push(v);
    else if (v && typeof v === 'object') for (const [key, child] of Object.entries(v)) visit(child, key);
  };
  for (const f of ['hooks/hooks.json', 'hooks.json']) {
    const before = commands.length;
    visit(JSON.parse(readFileSync(join(pluginRoot, f), 'utf8')));
    assert.ok(commands.length > before, f);
  }
  for (const c of commands) assert.match(c, /^("\$\{CLAUDE_PLUGIN_ROOT\}\/libexec\/dyna"|\$\{CLAUDE_PLUGIN_ROOT\}\/libexec\/dyna|\.\/libexec\/dyna)( |$)/, c);
});

test('the range file of the plugin is one the launcher can read', () => {
  const text = readFileSync(join(pluginRoot, 'dyna-version'), 'utf8').split('\n').filter((l) => !/^\s*#/.test(l) && l.trim()).join(' ').trim();
  assert.match(text, /^>=\d+\.\d+\.\d+ <\d+\.\d+\.\d+$/);
});
