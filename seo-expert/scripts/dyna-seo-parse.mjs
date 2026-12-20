/**
 * The SEO.md parser and image-directory scope check for seo-expert tests, backed by `dyna seo parse` and
 * `dyna seo scope --image-dir`.
 */
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { runDyna } from './dyna-test-bin.mjs';

function withSeoMdFile(md, fn) {
  const dir = mkdtempSync(join(tmpdir(), 'seo-md-'));
  try {
    const file = join(dir, 'SEO.md');
    writeFileSync(file, md);
    return fn(file);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

function json(r, what) {
  if (r.status !== 0) throw new Error(`${what} exited ${r.status}: ${r.stderr}`);
  return JSON.parse(r.stdout);
}

/** `dyna seo parse` on this SEO.md text. */
export function parseSeoMd(md) {
  return withSeoMdFile(md, (file) => json(runDyna(['seo', 'parse', file]), 'dyna seo parse'));
}

/** `dyna seo scope <SEO.md> --image-dir=<dir>`: is the image directory inside the 内容路径 this SEO.md lists. */
export function imageDirInScope(dir, contentPaths) {
  const md = contentPaths.length ? `# SEO\n\n## 构建与检查\n- 内容路径：${contentPaths.map((c) => `\`${c}\``).join('；')}\n` : '# SEO\n';
  return withSeoMdFile(md, (file) => json(runDyna(['seo', 'scope', file, `--image-dir=${dir}`]), 'dyna seo scope --image-dir'));
}
