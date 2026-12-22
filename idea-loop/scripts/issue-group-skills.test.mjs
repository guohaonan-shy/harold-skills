// 调度与 issue 会话按「一个 issue 一个会话」走（triage 会话、todo 会话），一个 issue 一份 spec、一条分支：三份 SKILL.md 与相关说明里能机械判定的那几条。
// 判会话怎么走得对不靠这里（没有 eval），这里只守：停点句没被动、字数、引用的脚本命令真存在、关键结构写了、旧模型的说法没回来。
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { dynaCommands } from './dyna-test-bin.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const skill = (name) => readFileSync(join(root, 'skills/engineering', name, 'SKILL.md'), 'utf8');
const front = (md) => md.match(/^---\n([\s\S]*?)\n---\n/)[1];
const body = (md) => md.replace(/^---\n[\s\S]*?\n---\n/, '');
const NAMES = ['issue-dispatch', 'issue-session', 'issue-triage'];

test('issue-triager：在途分支检查在查关系或定位文件后运行，按优先级和分支类型分流', () => {
  const md = readFileSync(join(root, 'agents/issue-triager.md'), 'utf8');
  const steps = md.slice(md.indexOf('## 五步'), md.indexOf('## 建议去向'));
  const first = steps.slice(0, steps.indexOf('\n2. '));
  assert.match(first, /dyna issues branch-diff <docs> <文件>\.\.\. --exclude-issue <号>/);
  assert.match(first, /点名文件[\s\S]*第 1 步/);
  assert.match(first, /第 3\/4 步[\s\S]*定位[\s\S]*立即补跑/);
  assert.match(first, /`deleted` \/ `renamed` \/ `rewritten`/);
  assert.match(first, /issue\/<N>-\*[\s\S]*P2 \/ P3[\s\S]*`relations`[\s\S]*`blocked_by`[\s\S]*强制 `triage`/);
  assert.match(first, /P0 \/ P1[\s\S]*不挡[\s\S]*先修主分支，另开移植 issue/);
  assert.match(first, /release\/\*[\s\S]*不标 `blocked_by`[\s\S]*P2 \/ P3[\s\S]*`triage`[\s\S]*分支与文件[\s\S]*P0 \/ P1 同上/);
  assert.match(first, /`modified`[\s\S]*私有笔记[\s\S]*不挡[\s\S]*不改去向/);
  assert.ok(dynaCommands().has('issues branch-diff'));
});
const OLD_STATES = ['待验证', '验证中', '审核中', '待设计', '设计中', '待实现', '实现中', '搁置'];

test('文中写到的 issues 命令都是命令行认得的，已删的命令一条也不写', () => {
  const commands = dynaCommands();
  const known = new Set([...commands].filter((c) => c.startsWith('issues ')).map((c) => c.split(' ')[1]));
  for (const gone of ['advance', 'resume', 'handoff', 'unhandoff', 'drop', 'queue', 'group', 'split']) assert.ok(!known.has(gone), `命令行不该再认得 issues ${gone}`);
  assert.ok(known.has('set') && known.has('show'), '命令行至少认得 issues set 和 issues show');
  for (const n of NAMES) {
    for (const m of skill(n).matchAll(/`dyna issues ([a-z]+)\b/g)) assert.ok(known.has(m[1]), `${n} 写了不存在的命令 dyna issues ${m[1]}`);
  }
});

test('三份 skill 里没有旧中文状态名、根 issue、整合、advance / group、spec-status', () => {
  for (const n of NAMES) {
    const md = skill(n);
    for (const s of OLD_STATES) assert.ok(!md.includes(s), `${n} 还写着旧状态「${s}」`);
    assert.doesNotMatch(md, /根 issue|根号|整合|不再被整合|没被整合/, `${n} 还带着根 issue 或整合的说法`);
    assert.doesNotMatch(md, /\badvance\b|\bgroup <docs>|issues group|spec-status/, `${n} 还写着 advance / group / spec-status`);
  }
});

test('issue-dispatch：派 todo 和 triage，一个 issue 一个会话，对账、按时段与各状态的上限、候选、每轮最多 3 个、汇报；怎么跑、怎么数、怎么交出交给 runtime', () => {
  const md = skill('issue-dispatch');
  assert.match(front(md), /todo/);
  assert.match(front(md), /一个 issue 一个会话/);
  assert.match(md, /`triage`、`in-design` 或 `todo` 的 issue/);
  assert.match(md, /issues candidates/);
  assert.match(md, /issues reconcile/);
  assert.match(md, /dyna home dispatch/);
  assert.match(md, /status:in-progress/);
  assert.match(md, /没有同号会话的记进汇报/);
  assert.match(md, /<docs>\/raw\/issues\/<号>\.md[^\n]*issues set <docs> backlog <号>(?![^\n]*--comment=)/, '无会话放回写进 home 私有笔记，不发公共评论');
  assert.match(md, /这一轮能开几个 = min\(`perRound`/);
  assert.match(md, /dyna runtime show/);
  for (const part of ['怎么一轮一轮跑', '怎么数开着的会话', '怎么交出 issue']) assert.ok(md.includes(part), `缺交给 runtime 的「${part}」`);
  // the how is not in the body: no sidebar section, card or in-session loop
  assert.doesNotMatch(md, /section(?!Limit)|卡片|CronCreate|会话内循环|(?<![\w-])loop(?![\w-])/, 'dispatch 正文还写着 section、卡片或会话内循环的做法');
});

test('issue-dispatch：汇报里的子会话只剩设计阶段的会话，不提实现会话', () => {
  const md = skill('issue-dispatch');
  assert.doesNotMatch(md, /实现阶段按 spec 开的实现会话|实现会话/);
  assert.match(md, /子会话/);
});

test('issue-session：triage 会话、设计会话、todo 会话三条路，认领成 triage / in-design / in-progress', () => {
  const md = skill('issue-session');
  assert.match(md, /\| triage 会话 \|/);
  assert.match(md, /\| 设计会话 \|/);
  assert.match(md, /\| todo 会话 \|/);
  assert.match(md, /issues set <docs> triage \$ARGUMENTS/);
  assert.match(md, /issues set <docs> in-progress \$ARGUMENTS/);
  assert.match(md, /issues set <docs> todo \$ARGUMENTS/);
  assert.doesNotMatch(md, /spec 已提交到 home/, 'issue-session 不再要求 spec 已提交到 home 流水评论');
  assert.doesNotMatch(md, /设计已冻结/, 'issue-session 不再要求设计已冻结流水评论');
  assert.match(md, /dyna issues note <docs> \$ARGUMENTS[^\n]*--supersede/, 'triage 定稿写明 note --supersede 发最终方案摘要');
  assert.match(md, /<docs>\/raw\/issues\/\$ARGUMENTS\.md/, '开场认领读取 home 私有笔记');
  assert.doesNotMatch(md, /旧评论已折叠|未隐藏评论/, '不再使用折叠/未隐藏旧表述');
  assert.match(md, /issues show <docs> \$ARGUMENTS/);
  assert.match(md, /<仓库名>#<号> <标题>/);
  assert.match(md, /issue\/<号>-<slug>/);
  assert.match(md, /- in-design：[^\n]*设计会话/, '开场认领：in-design 走设计会话');
});

test('issue-session：triage 会话读分拣笔记、调 to-spec 起草并照 draft-spec；todo 会话没有分支就自己起草 spec，冒出要人定的写私有笔记翻回 triage', () => {
  const md = skill('issue-session');
  assert.match(md, /<docs>\/raw\/issues\/\$ARGUMENTS\.md/);
  // #646：triage 会话先 grill、谈清了才写 spec；倒过来时人只能在会话自己选好的方案上挑错。
  const step1 = md.slice(md.indexOf('## triage 会话'), md.indexOf('## 设计会话')).split('\n').find((l) => l.startsWith('1. '));
  assert.ok(step1.indexOf('idea-loop:grill-with-everything') > 0 && step1.indexOf('idea-loop:grill-with-everything') < step1.indexOf('idea-loop:to-spec'), 'triage 会话第 1 步：grill 在 to-spec 前面');
  assert.match(step1, /references\/draft-spec\.md/);
  const draft = readFileSync(join(root, 'skills/engineering/issue-session/references/draft-spec.md'), 'utf8');
  assert.ok(draft.indexOf('## 先跟人谈清') > draft.indexOf('## 输入') && draft.indexOf('## 先跟人谈清') < draft.indexOf('## 自己校验'), 'draft-spec：谈清在输入之后、校验之前');
  assert.match(draft, /<docs>\/raw\/issues\/<号>\.md/, 'draft-spec 优先读 home 私有分拣笔记');
  assert.match(md.slice(md.indexOf('## 边界')), /两道题以上[^\n]*`idea-loop:grill-with-everything` 的问法写在正文里/);
  assert.match(md, /调 `idea-loop:to-spec` 起草，上下文是 issue 全文、公共评论与私有笔记，再照 \[references\/draft-spec\.md\]/);
  const handBack = readFileSync(join(root, 'skills/engineering/issue-session/references/hand-back.md'), 'utf8');
  assert.match(handBack, /<docs>\/raw\/issues\/\$ARGUMENTS\.md[^\n]*issues set <docs> triage \$ARGUMENTS(?![^\n]*--comment=)/, 'todo 会话把冒出要人定的写进私有笔记并翻回 triage，做法在 hand-back.md');
});

test('issue-session：triage 会话碰 UI 走 design-session.md 判档，轻档写摘要去第 3 步，重档 set in-design 收尾；design-handoff 不存在', () => {
  const md = skill('issue-session');
  const triage = md.slice(md.indexOf('## triage 会话'), md.indexOf('## 设计会话'));
  const step = triage.split('\n').find((l) => /^2\.\s+\*\*设计\*\*/.test(l));
  assert.ok(step, 'triage 会话有第 2 步「设计」');
  assert.match(step, /references\/design-session\.md/);
  assert.match(step, /判档/);
  assert.match(step, /issues set <docs> in-design \$ARGUMENTS(?![^\n]*--comment=)/);
  assert.match(step, /收尾/);
  assert.doesNotMatch(step, /uiux-imagine|design-handoff/, 'triage 会话不含退役名字');
  assert.ok(!existsSync(join(root, 'skills/engineering/issue-session/references/design-handoff.md')), 'design-handoff.md 不存在');
});

test('issue-session：设计会话一节——调 design-overall，冻结提交到 home 后 set todo、收尾；推翻 spec 的一句 set triage 带评论', () => {
  const md = skill('issue-session');
  const at = md.indexOf('## 设计会话');
  assert.ok(at >= 0, '有「## 设计会话」一节');
  const rest = md.slice(at + 1);
  const section = md.slice(at, at + 1 + (rest.indexOf('\n## ') < 0 ? rest.length : rest.indexOf('\n## ')));
  assert.match(section, /调 `design-studio:design-overall`/);
  assert.match(section, /提交到 home/);
  assert.match(section, /issues set <docs> todo \$ARGUMENTS(?![^\n]*--comment=)/);
  assert.match(section, /note <docs> \$ARGUMENTS[^\n]*--supersede/, '设计会话仅改了方案时用 note --supersede 发更新摘要');
  assert.match(section, /references\/design-session\.md/);
  // 推翻 spec 的一句只有部分设计会话走到，所以写在 design-session.md 而不在 SKILL.md
  const design = readFileSync(join(root, 'skills/engineering/issue-session/references/design-session.md'), 'utf8');
  assert.match(design, /推翻了 spec 里的某一句[^\n]*<docs>\/raw\/issues\/\$ARGUMENTS\.md[^\n]*issues set <docs> triage \$ARGUMENTS(?![^\n]*--comment=)[^\n]*「收尾」/);
  assert.doesNotMatch(design, /--comment=[^\n]*设计已冻结/, 'design-session 不再要求「设计已冻结」流水 --comment');
  assert.match(design, /\*\*设计会话\*\*：回 `\.\.\/SKILL\.md` 的「设计会话」/, 'design-session 的设计会话只指回主流程');
  assert.doesNotMatch(design, /note <docs> \$ARGUMENTS[^\n]*--supersede/, 'design-session 不重复写发送更新摘要命令（单一事实来源在 SKILL.md）');
  assert.match(section, /收尾/);
  assert.match(section, /完成条件/);
  const todo = md.slice(md.indexOf('## todo 会话'), md.indexOf('## 实现'));
  assert.match(todo, /references\/hand-back\.md/, 'todo 会话把交回的做法放在参考里');
  const handBack = readFileSync(join(root, 'skills/engineering/issue-session/references/hand-back.md'), 'utf8');
  assert.match(handBack, /碰 UI[^\n]*没有设计定稿摘要[^\n]*<docs>\/raw\/issues\/\$ARGUMENTS\.md[^\n]*issues set <docs> in-design \$ARGUMENTS(?![^\n]*--comment=)/, 'todo 会话碰 UI 无设计定稿摘要、spec 已定稿：写私有笔记后翻 in-design');
  assert.match(handBack, /<docs>\/raw\/issues\/\$ARGUMENTS\.md[^\n]*issues set <docs> triage \$ARGUMENTS(?![^\n]*--comment=)/, '要人定的写私有笔记后翻回 triage');
});

test('draft-spec：自己校验、跟人定要 grill 的、起草时发现已被做掉或验证为不存在的就 done 带证据评论并删草稿；没有「验证为不存在」的落地 PR', () => {
  const md = readFileSync(join(root, 'skills/engineering/issue-session/references/draft-spec.md'), 'utf8');
  assert.match(md, /## 自己校验/);
  assert.match(md, /## 跟人定要 grill 的/);
  assert.match(md, /issues set <docs> done <号> --comment=[^\n]*--supersede/);
  assert.match(md, /issues set <docs> canceled <号> --comment=[^\n]*--supersede/);
  assert.doesNotMatch(md, /Linear 项目把评论存成文件/, 'draft-spec 的 repro 已直接支持 Linear');
  assert.match(md, /人决定不做的才是 `set canceled`/, '人决定不做才走 canceled，已被做掉的不走');
  assert.match(md, /删掉这份 spec 的草稿/);
  assert.doesNotMatch(md, /gh pr create|gh pr merge/, '不存在的 issue 在分拣里就关了，不再有它的落地 PR');
});

test('issue-session：先放着与夜间停下把交接写进 home 私有笔记，不发公共评论', () => {
  const md = skill('issue-session');
  assert.match(md, /## 先放着/);
  assert.match(md, /references\/hold\.md/);
  const hold = readFileSync(join(root, 'skills/engineering/issue-session/references/hold.md'), 'utf8');
  assert.match(hold, /<docs>\/raw\/issues\/\$ARGUMENTS\.md/);
  assert.match(hold, /issues set <docs> backlog \$ARGUMENTS/);
  assert.match(hold, /dyna issues show/);
  assert.doesNotMatch(hold, /读这条未隐藏评论/);
  const night = readFileSync(join(root, 'skills/engineering/issue-session/references/night-mode.md'), 'utf8');
  assert.match(night, /<docs>\/raw\/issues\/<号>\.md/);
  assert.doesNotMatch(night, /在 issue 上留一条评论|dyna issues note/);
  assert.doesNotMatch(night, /issues set <docs> in-design <号> --comment=/);
});

test('issue-session：别的仓库的 worktree 不手写 git 建，多仓库项目交给 dyna worktree embed（references/multi-repo.md）', () => {
  const md = skill('issue-session');
  assert.doesNotMatch(md, /git -C <那个仓库的本地路径> worktree add/);
  assert.doesNotMatch(md, /「仓库」一节/);
});

test('issue-session：本会话里切票、实现、review，指向 implement 与 pr-review，PR 合并后 done', () => {
  const md = skill('issue-session');
  for (const s of ['idea-loop:to-ticket', 'idea-loop:implement', 'idea-loop:pr-review']) assert.ok(md.includes(s), `缺 ${s}`);
  assert.match(md, /调 `idea-loop:implement`/);
  assert.match(md, /调 `idea-loop:pr-review`/);
  assert.match(md, /PR 合并后 issue 应已是 done/);
});

test('issue-session：没有实现子会话、简报、两种合并去向、集成分支与集成 review', () => {
  const md = skill('issue-session');
  assert.doesNotMatch(md, /start_session/, '不开子会话');
  assert.doesNotMatch(md, /子会话/, '不再有子会话（imagine 之类设计会话由人起，不在这份里写）');
  assert.doesNotMatch(md, /简报/);
  assert.doesNotMatch(md, /release\/<plugin>/);
  assert.doesNotMatch(md, /集成分支|集成 review/);
  assert.doesNotMatch(md, /根代表一个(版本|页面)/);
  assert.doesNotMatch(md, /根没有自己的 spec/);
});

test('issue-session：停点规则原样保留，不再收夜里发来的规则回放消息', () => {
  const md = skill('issue-session');
  assert.ok(md.includes('要人拍板的就停下等人'));
  assert.ok(md.includes('人说合并时由 pr-review'));
  assert.ok(!md.includes('规则回放的结果'));
});

test('pr-review 合并说明：合并统一在 issue 会话里做，没有实现子会话和通知根的会话', () => {
  for (const f of ['merge.md', 'deliver.md']) {
    const md = readFileSync(join(root, 'skills/engineering/pr-review/references', f), 'utf8');
    assert.doesNotMatch(md, /子会话/, `${f} 不再提实现子会话`);
    assert.doesNotMatch(md, /根的会话/, `${f} 不再通知根的会话`);
  }
  const merge = readFileSync(join(root, 'skills/engineering/pr-review/references/merge.md'), 'utf8');
  assert.match(merge, /合并统一在[^。\n]*issue 会话/);
});

test('setup 的 issue 追踪模板：一个 issue 一个会话', () => {
  const md = readFileSync(join(root, 'skills/engineering/setup/references/issue-tracker.md'), 'utf8');
  assert.match(md, /一个 issue 一个会话/);
  assert.doesNotMatch(md, /一组/);
});

test('README：流程总览没有版本分支的例外，三个 skill 的行没有一组 / 根 / 子会话结构', () => {
  const md = readFileSync(join(root, 'README.md'), 'utf8');
  assert.match(md, /committed straight to home's main/);
  assert.match(md, /the issue's branch and the code PR carry\s+code only/);
  assert.doesNotMatch(md, /implementation child session/);
  for (const k of ['issue-session', 'issue-triage', 'issue-dispatch']) {
    const row = md.split('\n').find((l) => l.startsWith(`| \`idea-loop:${k}\``) || l.startsWith(`| \`/idea-loop:${k}\``));
    assert.ok(row, `README 缺 ${k} 一行`);
    assert.doesNotMatch(row, /child session(s)? per spec|integration branch|once per sub-issue|root issue|sub-issue|unconsolidated|\bgroup (?:session|of issues)\b/, `${k} 行还留着一组 / 根 / 子会话结构`);
    for (const s of OLD_STATES) assert.ok(!row.includes(s), `${k} 行还写着旧状态「${s}」`);
  }
});

test('issue-triage：四种调用、同时最多 5 个 issue-triager、15 个一批、表好了通知、「不做」写进 records', () => {
  const md = skill('issue-triage');
  assert.match(front(md), /每周分拣/);
  assert.match(front(md), /P0/);
  assert.match(front(md), /argument-hint:[^\n]*整理/);
  assert.doesNotMatch(front(md), /disable-model-invocation/, '可被模型调用');
  for (const k of ['不带参数', '`全部`', '`P0 <号>`', '`整理`']) assert.ok(md.includes(k), `缺调用 ${k}`);
  assert.match(md, /idea-loop:issue-triager/);
  assert.match(md, /issues backlog <docs> 15/);
  assert.match(md, /issues note/);
  assert.match(md, /--supersede[^\n]*删旧发新/, 'issue-triage 归组更新写明 --supersede 删旧发新');
  assert.doesNotMatch(md, /隐藏旧归组评论/);
  assert.match(md, /同时最多 5 个/);
  assert.match(md, /『推送』/);
  assert.match(md, /<docs>\/records\/out-of-scope\/<slug>\.md/);
  for (const k of ['todo + P1 / P2 / P3', 'triage + P1 / P2 / P3', 'canceled', '留在 backlog']) assert.ok(md.includes(k), `缺去向 ${k}`);
  assert.match(md, /triage 为「不用」/);
});

test('planning-playbook.md：单一真相源含四条多 agent 并行整理判据，issues、group.md 与 issue-triage 均指向它', () => {
  const playbookPath = join(root, 'skills/engineering/issues/references/planning-playbook.md');
  assert.ok(existsSync(playbookPath), '缺少 skills/engineering/issues/references/planning-playbook.md');
  const playbook = readFileSync(playbookPath, 'utf8');
  assert.match(playbook, /共用设计|共用组件/, '缺共用设计/组件统一归位判据');
  assert.match(playbook, /同一个子 issue/, '缺合进同一个子 issue 要求');
  assert.match(playbook, /同一.*模块/, '缺同代码模块防冲突判据');
  assert.match(playbook, /blocked by/, '缺 blocked by 串行化说明');
  assert.match(playbook, /并行/, '缺最大化无冲突并行判据');
  assert.match(playbook, /in-progress[\s\S]{0,20}in-review/, '缺安全边界（in-progress / in-review）');
  assert.match(playbook, /sub add/, '缺安全边界（不 sub add）');
  assert.match(playbook, /done[\s\S]{0,15}canceled/, '缺安全边界（done / canceled 不参与归组）');

  const issuesMd = skill('issues');
  const groupSection = issuesMd.slice(issuesMd.indexOf('## 一组'), issuesMd.indexOf('## 状态'));
  assert.match(groupSection, /references\/planning-playbook\.md/, 'issues/SKILL.md「一组」应指向 references/planning-playbook.md');

  const groupMd = readFileSync(join(root, 'skills/engineering/issues/references/group.md'), 'utf8');
  const groupHead = groupMd.slice(0, groupMd.indexOf('## 父 issue 的正文'));
  assert.match(groupHead, /planning-playbook\.md/, 'group.md 开头归组条件应指向 planning-playbook.md');
  const parentTriage = groupMd.slice(groupMd.indexOf('### 父 issue 的 triage 会话'), groupMd.indexOf('### 子 issue 的会话'));
  const step2 = parentTriage.split('\n').find((l) => l.startsWith('2. '));
  assert.ok(step2, 'group.md 缺父 issue 的 triage 会话第 2 步');
  assert.match(step2, /planning-playbook\.md/, 'group.md 父 issue triage 第 2 步应指向 planning-playbook.md');
  assert.match(step2, /共用设计|设计主题|同一个子 issue/, 'group.md 父 issue triage 第 2 步应覆盖共用设计主题归位');
});

test('issue-triage 整理分支：覆盖 backlog/triage/todo，指向 planning-playbook.md，保留不碰进行中父单边界并同步 README', () => {
  const md = skill('issue-triage');
  assert.ok(md.includes('## 整理'), 'issue-triage 缺「## 整理」一节');
  const triageSection = md.slice(md.indexOf('## 分拣'), md.indexOf('## 整理'));
  assert.match(triageSection, /planning-playbook\.md/, '分拣第 4 步归组判据应指向 planning-playbook.md');
  const organizeSection = md.slice(md.indexOf('## 整理'), md.indexOf('## P0 当场复现'));
  for (const k of ['backlog', 'triage', 'todo', 'planning-playbook.md', 'references/organize.md', '完成条件']) {
    assert.ok(organizeSection.includes(k), `整理分支缺「${k}」`);
  }
  assert.match(organizeSection, /in-progress/, '整理分支应保留不碰 in-progress 父/子 issue 的安全边界');
  assert.match(organizeSection, /不.*拒需求|不越权/, '整理分支应保留不越权替人拒需求边界');

  const organizeRefPath = join(root, 'skills/engineering/issue-triage/references/organize.md');
  assert.ok(existsSync(organizeRefPath), '缺少 skills/engineering/issue-triage/references/organize.md');
  const organizeRef = readFileSync(organizeRefPath, 'utf8');
  for (const k of ['backlog', 'triage', 'todo', 'planning-playbook.md', 'dyna worktree add', 'dyna worktree remove', 'dyna issues backlog <docs>', '完成条件']) {
    assert.ok(organizeRef.includes(k), `organize.md 缺「${k}」`);
  }
  assert.doesNotMatch(organizeRef, /--state\s+backlog/, 'organize.md 不得使用会被拒绝的 --state backlog，应使用 dyna issues backlog <docs>');
  const organizeSteps = organizeRef.split('\n').filter((l) => /^\d+\.\s+/.test(l));
  assert.equal(organizeSteps.length, 5, 'organize.md 应包含 5 个编号步骤');
  for (const step of organizeSteps) {
    assert.match(step, /完成条件：.+/, `organize.md 步骤缺结尾「完成条件：…」：${step}`);
  }
  assert.match(front(md), /^description:[^\n]*整理/m, 'issue-triage 的 description 应包含全局整理分支触发词');
  assert.match(organizeRef, /in-progress/, 'organize.md 应保留不碰 in-progress 父/子 issue 的安全边界');
  assert.match(organizeRef, /不.*拒需求|不越权/, 'organize.md 应保留不越权替人拒需求边界');

  const readme = readFileSync(join(root, 'README.md'), 'utf8');
  const triageRow = readme.split('\n').find((l) => l.startsWith('| `idea-loop:issue-triage`'));
  assert.ok(triageRow && triageRow.includes('整理'), 'README.md 的 issue-triage 表格行应同步「整理」分支说明');
  assert.ok(readme.includes('planning-playbook.md'), 'README.md 应同步 planning-playbook.md 说明');
});

test('issue-triager：frontmatter 不硬编码 provider model/effort，只读不翻状态，五步、复现调 verify、分拣证据写进 home 私有笔记、交回一行 JSON', () => {
  const md = readFileSync(join(root, 'agents/issue-triager.md'), 'utf8');
  assert.doesNotMatch(front(md), /^model:/m);
  assert.doesNotMatch(front(md), /^effort:/m);
  for (const k of ['查重', '「不做」清单', '是否已实现', '复现', '打分类']) assert.ok(md.includes(k), `缺步骤 ${k}`);
  assert.match(md, /^4\. \*\*复现\*\*：调 `idea-loop:verify`/m);
  assert.doesNotMatch(md, /复现手段 \|/, '手段表在 verify，这里不再有自己的一张');
  assert.match(md, /\.tmp\/triage\/<号>\//);
  assert.match(md, /<docs>\/raw\/issues\/<号>\.md/, 'issue-triager 分拣证据写进 home 私有笔记');
  assert.match(md, /dyna issues repro --file <docs>\/raw\/issues\/<号>\.md/, '复现校验指向 home 私有笔记');
  assert.match(md, /issues note/, '需要作者补信息（还要你补）时发公共评论');
  assert.match(md, /交回一行 JSON/);
  assert.match(md, /不翻状态/);
});

test('issue-triager 不设 tools 白名单（浏览器要用得上），skill 都写「调 `<插件>:<名字>`」，评论链接两个平台都取自 issues note 的输出', () => {
  const md = readFileSync(join(root, 'agents/issue-triager.md'), 'utf8');
  assert.doesNotMatch(front(md), /^tools:/m);
  assert.match(md, /调 `idea-loop:evidence`/, 'idea-loop:evidence 没写「调 `idea-loop:evidence`」');
  assert.match(md, /起浏览器前跑 `dyna runtime show 浏览器`/, '浏览器没写 dyna runtime show');
  assert.match(md, /继承会话全部工具（浏览器要用得上）/);
  assert.match(md, /已评论 <链接>/);
  assert.doesNotMatch(md, /save_comment|Linear MCP/);
});

// 插件里（除 docs/raw 与 evals 的历史记录）没有 issue-verify 与 issues open；开 issue 都指向 idea-loop:issues 的「开一个 issue」
function walk(dir, out = []) {
  for (const f of readdirSync(dir)) {
    const p = join(dir, f);
    if (statSync(p).isDirectory()) {
      if (['node_modules', 'evals', 'raw'].includes(f)) continue;
      walk(p, out);
    } else if (/\.(md|mjs|json)$/.test(f) && !/\.test\.mjs$/.test(f)) out.push(p);
  }
  return out;
}

test('插件里没有 issue-verify，也没有 issues open', () => {
  for (const f of walk(root)) {
    const md = readFileSync(f, 'utf8');
    assert.doesNotMatch(md, /issue-verify/, `${f} 还提到 issue-verify`);
    assert.doesNotMatch(md, /issues(\.mjs)? open\b/, `${f} 还提到 issues open`);
  }
});

test('implement、pr-review、retro、dreaming、issue-session 的开 issue 都指向 idea-loop:issues 的「开一个 issue」', () => {
  const files = [
    'skills/engineering/implement/references/landing-branches.md',
    'skills/engineering/pr-review/SKILL.md',
    'skills/productivity/retro/SKILL.md',
    'skills/productivity/dreaming/references/proposal-table.md',
    'skills/engineering/issue-session/SKILL.md',
  ];
  for (const f of files) {
    const md = readFileSync(join(root, f), 'utf8');
    assert.match(md, /`idea-loop:issues`[^\n]{0,12}「开一个 issue」/, `${f} 的开 issue 没指向「开一个 issue」`);
  }
});
