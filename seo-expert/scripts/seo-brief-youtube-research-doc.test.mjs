/**
 * Pins that seo-writing's brief branch wires on-demand YouTube transcript & comments research via
 * `dyna research youtube` with trigger rules, sampling budget & `-o` offloading, non-blocking
 * degradation, fact boundaries, the 「一手视频与评论信号」 template section, and README summary.
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = process.env.SEO_DOCS_ROOT ?? join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(root, ...p), 'utf8');

const BRIEF = read('skills', 'seo-writing', 'references', 'brief.md');
const README = read('README.md');

function section(doc, title) {
  const m = doc.match(new RegExp(`^## ${title}\\s*$([\\s\\S]*?)(?=^## |(?![\\s\\S]))`, 'm'));
  return m ? m[1] : '';
}

const STEP3 = section(BRIEF, '3\\. 看前 10 名');
const STEP4 = section(BRIEF, '4\\. 判意图、类型、能补什么');
const STEP6 = section(BRIEF, '6\\. 写进去');

test('brief step 3 defines YouTube research trigger conditions and explicit-off precedence', () => {
  assert.match(STEP3, /YouTube/);
  assert.match(STEP3, /显式关闭/);
  assert.match(STEP3, /显式开启/);
  assert.match(STEP3, /重点页面/);
  assert.match(STEP3, /视频站/);
  assert.match(STEP3, /默认跳过/);
});

test('brief step 3 enforces sampling budget (1 search + up to 2–3 videos, 7 calls max) and -o offloading', () => {
  assert.match(STEP3, /dyna research youtube search/);
  assert.match(STEP3, /--limit 5|最多 5 条/);
  assert.match(STEP3, /2[–-]3\s*个/);
  assert.match(STEP3, /transcript/);
  assert.match(STEP3, /comments/);
  assert.match(STEP3, /--limit 20|最多 20 条/);
  assert.match(STEP3, /7\s*次/);
  assert.match(STEP3, /`-o`/);
  assert.match(STEP3, /临时目录/);
});

test('brief step 3 defines non-blocking degradation for missing Key, 429, 404, and no results', () => {
  assert.match(STEP3, /Monid Key|未配.*Key|缺.*Key/);
  assert.match(STEP3, /429/);
  assert.match(STEP3, /404/);
  assert.match(STEP3, /跳过该视频|继续下一个/);
  assert.match(STEP3, /不阻断/);
});

test('brief defines fact boundaries: YouTube signals inform gaps/FAQ, not standalone unique info or official facts', () => {
  assert.match(STEP3, /前提核查/);
  assert.match(STEP3, /未答清单/);
  assert.match(STEP4, /搬运[^\n]*口述|视频观点/);
});

test('brief template includes 「#### 一手视频与评论信号」 and step 3 completion criteria cover it', () => {
  const tpl = STEP6.match(/```markdown([\s\S]*?)```/)?.[1] ?? '';
  assert.match(tpl, /^#### 一手视频与评论信号$/m);
  assert.match(tpl, /候选 FAQ/);
  assert.match(tpl, /未触发|降级/);
  assert.match(STEP3, /完成条件：[\s\S]*YouTube|一手视频与评论信号/);
});

test('seo-expert README blog workflow Brief step summarizes on-demand YouTube research', () => {
  const briefLine = README.split('\n').find((l) => l.includes('**Brief**'));
  assert.ok(briefLine, 'README has a **Brief** line');
  assert.match(briefLine, /dyna research youtube/);
  assert.match(briefLine, /YouTube|transcript|字幕|comments|评论/i);
});
