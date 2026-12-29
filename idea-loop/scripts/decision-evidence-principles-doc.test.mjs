/**
 * Tripwire — `evidence` says how to show an answer to a human: its opening (who reads, the smallest view that makes
 * the point), then two sections, the view menu and how to lay views out. Whether a thing is true belongs to `verify`,
 * which has its own test file.
 *
 * These checks pin:
 * - evidence leaves placement to its caller (pr's delivery-evidence.md says where figures go), and does not restate
 *   home's fixed text: not its 「证据」 section, not 「一道题」, nothing that clashes with its 「沟通」
 * - the view menu's rows and order, the heading dyna finds it by, and one how-to file per collected form
 * - `pr-review`'s review standards give the basis as four kinds, as principles, with no per-case dispositions
 * - the skills that hand a question to the human decide that by the user rules (「只由我做」, 「停下问我」), and
 *   those that judge a scope question point at the review standards
 * - no removed skill or reference is named, and every cited section of evidence and verify exists
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync, statSync } from 'node:fs';
import { join, dirname, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const pluginRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (...p) => readFileSync(join(pluginRoot, ...p), 'utf8');
const bodyOf = (raw) => raw.replace(/^---\n[\s\S]*?\n---\n/, '');
const headings = (body) => [...body.matchAll(/^## (.+)$/gm)].map((m) => m[1].trim());

const evidenceBody = bodyOf(read('skills', 'productivity', 'evidence', 'SKILL.md'));
const evidenceDir = join(pluginRoot, 'skills', 'productivity', 'evidence');
const standards = read('skills', 'engineering', 'pr-review', 'references', 'review-standards.md');
/** the basis section of the review standards: from 「依据：只认四种」 to the next `## ` */
const basisSection = standards.split('## 依据：只认四种')[1]?.split('\n## ')[0] ?? '';

function walk(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (['node_modules', '.git', 'evals'].includes(name)) continue;
    const p = join(dir, name);
    if (statSync(p).isDirectory()) walk(p, out);
    else if (/\.(md|mjs|json)$/.test(name) && !/\.test\.mjs$/.test(name)) out.push(p);
  }
  return out;
}

test('the evidence skill is two sections: the view menu, how to lay views out; its description only routes', () => {
  assert.deepEqual(headings(evidenceBody), ['视图菜单', '怎么摆']);
  const raw = read('skills', 'productivity', 'evidence', 'SKILL.md');
  assert.match(raw, /^---\nname: evidence\n/);
  assert.doesNotMatch(raw, /disable-model-invocation/, 'evidence 要能被别的 skill 和 agent 调到');
  const description = raw.match(/^description: (.+)$/m)[1];
  for (const word of ['证据', '视图', '截图', '流程图', '图表', '动图', '流程动画', '讲解视频', 'spec 的那段话']) assert.ok(description.includes(word), `description 缺触发词：${word}`);
});

test('the review standards give the basis as four kinds, with 「目标」, the scope-question recommendation, and no per-case dispositions', () => {
  assert.ok(basisSection, 'review-standards 缺「依据：只认四种」一节');
  for (const kind of ['规则原文', '人的决定', '现有做法', '目标']) assert.match(basisSection, new RegExp(`\\*\\*${kind}\\*\\*`), `依据缺：${kind}`);
  for (const phrase of ['达成', '达成一部分', '没达成', '--spec', '推翻', '范围题', '本分支']) assert.match(basisSection, new RegExp(phrase), `依据一节缺：${phrase}`);
  for (const re of [/\*\*修\*\*/, /\*\*开 issue\*\*/, /\*\*沿用\*\*/, /\*\*恢复\*\*/, /本次同步改/, /接受并补记/, /代价相称/, /改动最小/, /自己定的四条/]) {
    assert.doesNotMatch(basisSection, re, `依据一节里还有逐情形的答案：${re}`);
  }
});

test('the 「边缘情形 → 要你决定」 line is gone from pr-review and pr', () => {
  const places = [standards, read('skills', 'engineering', 'pr-review', 'SKILL.md'), read('skills', 'engineering', 'pr-review', 'references', 'review-report.md')];
  for (const text of places) {
    assert.doesNotMatch(text, /只在兜底路径或罕见异常里出现|含被降级的边缘情形|边缘情形不放这里/);
  }
});

test('「要人定的写成一道题」 is not restated in the evidence skill', () => {
  assert.doesNotMatch(evidenceBody, /一道题/);
  assert.doesNotMatch(evidenceBody, /评判标准/);
});

test('the evidence sections say the style and the figure kinds; they decide no placement', () => {
  for (const phrase of ['挑能讲清要点的最小一种视图', '叠上去的东西要说明']) {
    assert.match(evidenceBody, new RegExp(phrase), `evidence 缺：${phrase}`);
  }
  assert.match(evidenceBody, /放在哪[^\n]*由调用你的 skill 定/);
  const all = [evidenceBody, ...readdirSync(join(evidenceDir, 'references')).map((f) => readFileSync(join(evidenceDir, 'references', f), 'utf8'))].join('\n');
  for (const re of [/docs\/raw/, /docs\/design\/tmp/, /\.tmp\//, /idea-loop-evidence-pr-/, /选哪种形态/]) {
    assert.doesNotMatch(all, re, `证据一节或它的参考里还写着放哪 / 按情形选图：${re}`);
  }
  assert.deepEqual(readdirSync(join(evidenceDir, 'references')).sort(), ['chart.md', 'explainer-video.md', 'gif.md', 'screenshot.md', 'ui-flow.md', 'video.md']);
});

test('evidence 正文不重复 home「证据」一节，也没有跟 home「沟通」冲突的「结论在前」', () => {
  assert.doesNotMatch(evidenceBody, /结论在前/);
  assert.doesNotMatch(evidenceBody, /带出处和/, '「带出处和数字」是 home「证据」一节的第一条');
  assert.doesNotMatch(evidenceBody, /图文结合/);
  assert.doesNotMatch(evidenceBody, /图放在它支撑的那句话旁边/, '这一条 home「证据」一节已有');
  assert.match(evidenceBody.split('\n## ')[0], /home 固定文案「证据」一节是总纲/, '正文开头缺「home 是总纲」那句');
});

test('「视图菜单」按「要讲清的是什么」排：代码形状的视图在前，采集来的形态在后，每行指向的做法文件都存在', () => {
  const section = (evidenceBody.split('## 视图菜单')[1] ?? '').split('\n## ')[0];
  const rows = section.split('\n').filter((l) => l.startsWith('|')).slice(2); // 去掉表头和分隔行
  assert.deepEqual(
    rows.map((r) => r.split('|')[2].trim()),
    ['伪代码', '调用树', '组件树', '文件树', '时序图', '图表', '在上面几种上画 diff', '整块写出来', '截图标注', 'UI 流程图', '频率', '动图', '录屏', '流程动画微讲解', '表或一行例子'],
  );
  // 做法文件写相对路径：evidence 不在开场注入，读自己 references/ 下的文件照旧写相对路径
  const pointed = rows.flatMap((r) => [...r.matchAll(/`(references\/[\w.-]+\.md)`/g)].map((m) => m[1]));
  assert.deepEqual(pointed.map((p) => p.split('/').pop()), ['chart.md', 'chart.md', 'screenshot.md', 'ui-flow.md', 'gif.md', 'video.md', 'explainer-video.md']);
  for (const p of pointed) assert.ok(existsSync(join(evidenceDir, p)), `做法文件不存在：${p}`);
  assert.doesNotMatch(section, /mermaid/i);
});

test('视图菜单是一个稳定的小节：dyna 拒写问题或证据节时从它读出打印', () => {
  const lines = evidenceBody.split('\n');
  assert.equal(lines.filter((l) => l === '## 视图菜单').length, 1, '「## 视图菜单」要恰好一个，dyna 按这个标题找');
  assert.doesNotMatch(evidenceBody, /证据的几种形态/, '旧节名已被视图菜单取代');
});

test('evidence 的正文和它自己的做法文件指自己 references/ 下的文件时写相对路径，不写插件根下的完整路径', () => {
  const files = [join(evidenceDir, 'SKILL.md'), ...readdirSync(join(evidenceDir, 'references')).map((f) => join(evidenceDir, 'references', f))];
  for (const f of files) {
    assert.doesNotMatch(readFileSync(f, 'utf8'), /\$\{CLAUDE_PLUGIN_ROOT\}|skills\/productivity\/evidence\//, `${relative(pluginRoot, f)} 还写着完整路径`);
  }
});

test('截图标注、图表、录屏三份做法各自写全该写的，图表禁用 mermaid/ASCII 且没有 mermaid 退路', () => {
  const ref = (f) => readFileSync(join(evidenceDir, 'references', f), 'utf8');
  const shot = ref('screenshot.md');
  for (const phrase of ['只截那个组件', '浮层', '2 倍像素密度', '主语言', '390', 'flow compose', '第一格没有箭头', 'circles', 'caption', '不手画', '浏览器', '无头']) {
    assert.match(shot, new RegExp(phrase), `screenshot.md 缺：${phrase}`);
  }
  const chart = ref('chart.md');
  for (const entry of ['sequence', 'state-machine', 'flowchart', 'tree', 'comparison', 'chart', 'architecture']) {
    assert.match(chart, new RegExp(`excalidrawer:${entry}`), `chart.md 缺入口：${entry}`);
  }
  assert.match(chart, /停下/);
  assert.match(chart, /装上/);
  assert.match(chart, /excalidrawer[^\n]*不用\s*mermaid\s*或\s*ASCII\s*图/i, 'chart.md 缺「一律用 excalidrawer，不用 mermaid 或 ASCII 图」硬护栏');
  const mermaidLines = chart.split('\n').filter((line) => /mermaid/i.test(line));
  assert.ok(mermaidLines.length > 0, 'chart.md 应显式写出禁用 mermaid 的硬护栏');
  for (const line of mermaidLines) {
    assert.match(line, /不用|禁止/, `chart.md 提到 mermaid 的行不是禁令：${line}`);
    assert.doesNotMatch(line, /退路|退回|降级|改用\s*mermaid|fallback/i, `chart.md 不得把 mermaid 当退路：${line}`);
  }
  const video = ref('video.md');
  for (const phrase of ['端到端', '完整交互链路', 'PR 里让人验收', '底部固定步骤字幕条', '不遮挡', '10MB', '动效', 'recordVideo', 'simctl', 'ffmpeg', 'H\\.264', 'faststart', '分段', '开头', '加速', '不带声音', '日志或接口响应', '<video', 'controls', '发文件给人']) {
    assert.match(video, new RegExp(phrase), `video.md 缺：${phrase}`);
  }
  const explainer = ref('explainer-video.md');
  for (const phrase of ['连续', '分镜', 'HTML/SVG', '底部固定同步字幕条', 'Playwright', 'playwright-cli', 'dyna serve', 'python3 -m http\\.server', 'http://127\\.0\\.0\\.1:<port>/index\\.html', 'ffmpeg', '1280×720', '960:540', '960x540', '超限降级', '总时长', '逐段', 'H\\.264', 'faststart', '-an', '10MB', '抽帧', '不遮挡', '缺', '发文件给人', '<video']) {
    assert.match(explainer, new RegExp(phrase), `explainer-video.md 缺：${phrase}`);
  }
  assert.doesNotMatch(explainer, /打开 `file:\/\/</, 'explainer-video.md 不得指示直接打开 file:// 地址');
  assert.match(ref('gif.md'), /video\.md/, '动图做法缺「端到端交付用录屏」那句');
});

test('the old decision skill is gone: no directory, no mention anywhere in the plugin (evals aside)', () => {
  assert.equal(existsSync(join(pluginRoot, 'skills', 'productivity', ['decision', 'rules'].join('-'))), false);
  const old = new RegExp(['decision', 'rules'].join('[-_]'));
  const hits = walk(pluginRoot).filter((f) => old.test(readFileSync(f, 'utf8'))).map((f) => relative(pluginRoot, f));
  assert.deepEqual(hits, [], `还提着旧名：${hits.join(', ')}`);
});

test('placement moved to the caller: pr delivery-evidence.md (to-spec no longer places figures: its spec is for downstream agents)', () => {
  assert.equal(existsSync(join(pluginRoot, 'skills', 'engineering', 'to-spec', 'references', 'figures.md')), false);
  assert.doesNotMatch(read('skills', 'engineering', 'to-spec', 'SKILL.md'), /references\/figures\.md/);
  const delivery = read('skills', 'engineering', 'pr', 'references', 'delivery-evidence.md');
  for (const phrase of ['idea-loop-evidence-pr-', 'dyna pr evidence publish', 'cleanup', '看什么', '做素材本身就是一道验证']) assert.match(delivery, new RegExp(phrase.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
  assert.match(read('skills', 'engineering', 'pr', 'SKILL.md'), /references\/delivery-evidence\.md/);
});

test('pr 的 delivery-evidence.md 不再括号列形态，只指「视图菜单」；交付证据补了录屏的分段和 <video>（#438、#452）', () => {
  const delivery = read('skills', 'engineering', 'pr', 'references', 'delivery-evidence.md');
  assert.match(delivery, /照 `idea-loop:evidence` 的「视图菜单」/);
  assert.doesNotMatch(delivery, /图怎么做（/, '形态又被括号列出来了');
  assert.doesNotMatch(delivery, /UI 标注、UI flow/);
  assert.match(delivery, /录屏[^。]*分段/);
  assert.match(delivery, /<video src="<地址>" controls><\/video>/);
});

test('every cited section of the evidence and verify skills exists, and nothing points at the removed references', () => {
  const sections = {
    evidence: headings(evidenceBody),
    verify: headings(bodyOf(read('skills', 'productivity', 'verify', 'SKILL.md'))),
  };
  const problems = [];
  for (const file of walk(pluginRoot)) {
    const text = readFileSync(file, 'utf8');
    const where = relative(pluginRoot, file);
    if (/spec-figures\.md|evidence\/references\/delivery\.md|references\/delivery\.md/.test(text)) problems.push(`${where}：指着已删的参考`);
    for (const [skill, names] of Object.entries(sections)) {
      // `idea-loop:<skill>` 的「<节>」 / `<skill>`「<节>」 / `idea-loop:<skill>`，看它的「<节>」
      const re = new RegExp(`\`(?:idea-loop:)?${skill}\`(?: 的|，看它的|，照它的)?「([^」]+)」`, 'g');
      for (const m of text.matchAll(re)) {
        const cited = m[1];
        if (!names.some((n) => n === cited || n.startsWith(cited))) problems.push(`${where}：${skill} 没有「${cited}」这一节`);
      }
    }
  }
  assert.deepEqual(problems, []);
});

test('issue-session 的「边界」把讨论中冒出的范围题指向 pr-review review 标准的范围题推荐法', () => {
  const bound = bodyOf(read('skills', 'engineering', 'issue-session', 'SKILL.md')).split('## 边界')[1] ?? '';
  assert.match(bound, /范围题（并进当前 PR 还是另开）[^\n]*references\/scope-question\.md/, '边界一节没把范围题指向参考');
  // 范围题的做法在 issue-session 自己的参考里，边界一节只留一行指针
  const boundary = bound + read('skills', 'engineering', 'issue-session', 'references', 'scope-question.md');
  assert.match(boundary, /`idea-loop:pr-review` 的 review 标准/, '范围题没指向 pr-review 的 review 标准');
  assert.doesNotMatch(boundary, /基准分支和本分支各走一遍/, '范围题推荐法不在这里转述，只指过去');
  assert.match(standards, /范围题（冒出的问题并进当前 PR，还是另开或放弃）/, 'review 标准里的范围题推荐法没了');
});

const STANDARDS_PATH = '<插件根目录>/skills/engineering/pr-review/references/review-standards.md';

test('issue 会话「边界」和 PR 汇报写法读 review 标准时写从插件根目录起的完整位置，照字面找得到', () => {
  const boundary = read('skills', 'engineering', 'issue-session', 'references', 'scope-question.md');
  assert.ok(boundary.includes(STANDARDS_PATH), 'issue-session 的范围题参考没写 review 标准的完整位置');
  assert.ok(boundary.includes('dyna plugin root'), 'issue-session 的范围题参考没写怎么取插件根目录');
  const report = read('skills', 'engineering', 'pr-review', 'references', 'review-report.md');
  assert.ok(report.includes(STANDARDS_PATH), 'pr-review 的汇报写法没写 review 标准的完整位置');
  assert.ok(report.includes('dyna plugin root'), 'pr-review 的汇报写法没写怎么取插件根目录');
  assert.ok(existsSync(join(pluginRoot, STANDARDS_PATH.replace('<插件根目录>/', ''))), '写的位置不存在');
});

test('spec drafting decides what becomes a 待定 by the user rule 「思考与决策」「停下问我」, not by 「依据冲突或没有」', () => {
  const toSpec = bodyOf(read('skills', 'engineering', 'to-spec', 'SKILL.md'));
  const decisions = toSpec.split('## 实现决策')[1]?.split('\n## ')[0] ?? '';
  assert.match(decisions, /「思考与决策」/);
  assert.match(decisions, /「只由我做」/);
  assert.match(decisions, /「停下问我」/);
  assert.doesNotMatch(decisions, /依据冲突或没有/);
  const draft = read('skills', 'engineering', 'issue-session', 'references', 'draft-spec.md');
  const item = draft.split('\n').find((l) => /^6\. /.test(l)) ?? '';
  assert.match(item, /「只由我做」/);
  assert.match(item, /「停下问我」/);
  assert.doesNotMatch(item, /冲突或没有/);
});

test('implement 分拣表里标「spec 缺口」的 found，判要不要交给人时「只由我做」和「停下问我」都算', () => {
  const row = read('skills', 'engineering', 'implement', 'SKILL.md').split('\n').find((l) => l.startsWith('| 标「spec 缺口」的 `found`')) ?? '';
  assert.ok(row, '分拣表里没有标「spec 缺口」的 found 那一行');
  assert.match(row, /「只由我做」/);
  assert.match(row, /「停下问我」/);
});

test('to-ticket 切的过程中冒出的事，判要不要交给人时「只由我做」和「停下问我」都算', () => {
  const body = bodyOf(read('skills', 'engineering', 'to-ticket', 'SKILL.md'));
  const stop = body.split('## 切法直接落盘，不停下')[1]?.split('\n## ')[0] ?? '';
  assert.ok(stop, '没找到「切法直接落盘，不停下」一节');
  assert.match(stop, /「思考与决策」/);
  assert.match(stop, /「只由我做」/);
  assert.match(stop, /「停下问我」/);
  assert.doesNotMatch(stop, /「停下问我」之外的自己定/);
});
