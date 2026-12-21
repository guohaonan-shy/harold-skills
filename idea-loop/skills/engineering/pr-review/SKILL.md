---
name: pr-review
description: PR review 与合并（含归档与翻状态）：在 open 的 PR 上跑两轴 review 并处理批示，或把 PR 归档、合并并翻 issue 状态。implement 全部落地后、人说再跑一轮，或人一说「合并」「审核报告看完了」合并 PR 时立刻先调它。
---

**一次调用跑一轮**（`prs.md` 里这个 issue 的 PR；多仓库每个改到的仓库一个，一轮一起看）：先全局验证，再两轴评审（标准见 [`references/review-standards.md`](references/review-standards.md)）、交汇报并处理批示；修复归 `idea-loop:implementer`，合并照 [`references/merge.md`](references/merge.md)。

开工先调 `idea-loop:pr`。照规则与停下边界见 `references/review-standards.md`「依据：只认四种」与 `~/home/AGENTS.md`。往来都在会话里，PR 上不开 thread。改 spec、工单单独提交到 home（`docs(spec): …` / `docs(tickets): …`，照 `idea-loop:wiki-conventions`「知识库落地」）。

`<loop>` 指 `.tmp/review-loop/<PR 号>.md`；**设计产物**指 `<项目目录>/docs/design/tmp/<spec-slug>/` 下除 `research/` 以外的东西。

## 前提

- PR 是 **ready**（open、不是 draft；几个 PR 的照 `idea-loop:issues`「一个 issue 几个 PR」，全部 ready）。是 draft，说明工单没落地完或有等决定的事，回 `idea-loop:implement`。
- **PR 先合入最新目标分支**：`dyna git merge origin/<PR 目标分支>`（当前 PR 指向的目标分支——普通 PR 为 `<项目目录>/DEVELOPMENT.md`「分支」的主分支，集成分支子 PR 为父集成分支），合并而不 rebase；已是最新就什么都不做。有冲突就解决，命令生成的文件（例：spec 索引）重新生成、不手拼；判断不了保留哪边的，照用户规则的「停下问我」摆成一道题。然后推送，等 CI。
- **PR 的 head 上 CI 全绿（或没有检查）**：`dyna pr checks <owner/repo> <PR 号>` 等这个 head 的检查跑完，`green`、`none` 往下；`red`、`timeout` 调 `idea-loop:implement`，看它的「等 CI」，照它处理。

## 全局验证

跨模型评审开跑前，先验 PR 是否解决了 spec 写的问题、受影响路径与埋点（输入、核对、限时、夜间模式与重验分档见 [`references/global-verify.md`](references/global-verify.md)）：

1. 按分档决定是否重验；需要验时照『子代理』能力起 `idea-loop:verifier`，核对两边原始记录与提交号一致（缺则退回补一次，仍缺记「判断不了」）。
2. 结论记进 `<loop>` 为本轮 `verify` 条目（`dyna pr loop next <loop> verify`）。
3. 有「不成立」的件照「回工单」修（落地推送后回「前提」）、有「显著退步」的件停下交人判（细则见 `references/global-verify.md`），均不起跨模型评审；其余进「跑一轮」（「判断不了」写进本轮汇报「要你决定」）。

完成条件：`<loop>` 已有本轮 `verify` 条目，且无「不成立」和未放行的「显著退步」才进「跑一轮」。

## 跑一轮

1. 轮次取 `dyna pr loop next <loop> review`（缺本轮 `verify` 条目时拒绝）；工作目录 `.tmp/pr-review/<PR 号>/round-<N>/`。
2. 照 [`references/run-a-round.md`](references/run-a-round.md) 跑机械检查、判档（轻档起一个、重档并行起 Spec / Standards 两个跨模型评审进程；人说「走轻档」「走重档」照人的）、核实候选、写汇报（过 `dyna pr candidates submit`；全局验证「判断不了」并入「要你决定」）。有设计产物时照『子代理』多起 `design-studio:designer-master`，先读 [`references/ui-walkthrough.md`](references/ui-walkthrough.md)。
3. 汇报原样追加进 `<loop>`。
4. 处理照规则的条目（「处理条目」），不等人。
5. 补全「已按规则处理」每行的 `〔链接〕` 并同步 `<loop>`；未落地修复写「已派修，提交随后补上」。第 1 轮另列 implement 期间开的存量问题 issue，照下面的「Review 汇报」。
6. 照 [`references/review-report.md`](references/review-report.md)「在会话里给人看」发出汇报。
7. 用『推送』能力（`dyna runtime show 推送`）通知轮次、照规则数、要你决定数及未完成的轴或检查。

完成条件：汇报已记进 `<loop>`，照规则条目已处理，人已读到。

## 处理条目

条目来自两处：第 2 步标了「照规则」的（已过 `dyna pr candidates submit` 校验，贴汇报前处理），和人的批示（先逐字记进本轮「你的批示」再办）。无依据或冲突的留给人（「依据：只认四种」）。

| 动作 | 怎么做 | 链接记什么 |
|---|---|---|
| **修**、**恢复** | 回工单；不等落地，继续往下 | 追加那一格的提交；落地后补修复提交 |
| **同步改** | spec、工单、说明文字跟已定做法对不上，直接改（spec 里交代由来的历史段落保留，标明后来改了） | 那个提交 |
| **接受并补记** | 代码不动，偏差补记进 spec 或工单（例外清单、验收标准、改过的路径） | 那个提交 |
| **开 issue**（「进 backlog」） | 调 `idea-loop:issues`，看它的「开一个 issue」 | issue 链接 |
| **不修**（人批示） | 记下，下一轮不再报，除非有新证据 | |

人批示除了上表这些动作，还有疑问、设计变更、带出上线前后的事、推翻（上表每个动作怎么撤回）、要求改写汇报几种：[references/other-directives.md](references/other-directives.md)。

全部处理完，在会话里回**一条**汇总，逐点说做了什么、带提交链接；同样的内容记进这一轮条目的「做了什么」，PR 描述 `your-todo` 里人已看过的几项勾上。修复落地前不记「做了什么」；本来就没有修复的，记「没有要修的」。

### 回工单

修复都走这一条，一处定义：

1. **找归属工单**。Spec：引用的那张；Standards：对代码行做 blame 找引入提交，`dyna spec ticket-of <提交>` 读出；UI 走查：改了该状态或组件的工单（读「要建什么」或 blame 看 `Ticket:`）；找不到问人归哪张。
2. 在那张工单的验收标准末尾追加 `- [ ] review 第 <N> 轮 <编号>（<日期>）：<应有的行为，或要遵守的规则原文>`（写行为，不抄审查者给的文件、行号；全局验证「不成立」的写 `全局验证第 <N> 轮`；设计变更写 `- [ ] 设计变更（<日期>）：<格> 照拍板决定（或参考板 canvas/v<终>.html）改实现并过下限检查`）。单独提交到 home，消息 `docs(tickets): <NN> — review 第 <N> 轮 <编号>`（或 `— 设计变更`）。
3. 派 `idea-loop:implementer` 做这张工单：派工、核对、落地、回收调 `idea-loop:implement`，看它的「派工」「核对与落地」「回收」。它只做没勾的格，提交带同一个 `Ticket:` trailer。同一张工单的几条一次写完再派，多张工单并行派；全部落地后推送。

## 设计变更

人接受了跟参考板不同的设计（接受实现，或自己改了主意）：读 [references/design-change.md](references/design-change.md)。

## 一轮之后往哪走

**前提：这一轮的条目都处理完。** 要修的都已落地并推送；`dyna pr loop check <loop>` 没有未处理的条目（含 `replay`）；并且逐题核过：对着汇报数「要你决定」，每道都在「你的批示」里找得到人的批示（接受 / 修 / 不修 / 开 issue / 疑问已答清）。`check` 只判整轮，代替不了逐题核对；缺的那几道回头问人。不成立就等批示、等落地，齐了再判。

前提成立，三选一：

1. **这一轮有修复**（只数「修」，照规则的和人批的都算）：`dyna pr loop next` 给的下一轮编号不超过 5（人触发的轮次也计入；人要再跑随时可以），先走完「前提」（合入最新目标分支、推送、等 CI 绿），再自动起下一轮：会话里说一句「第 N 轮的修复已落地，自动起第 N+1 轮」，发推送通知，回到「全局验证」（按改动分档重验后再进「跑一轮」，按这轮修复重新判档，轻档连修 2 轮升重档）。编号超过 5 就不自动起：第 5 轮的修复落地后停下，说「已跑满 5 轮，第 5 轮的修复还没审，要再跑或合并请直接说」，等人。
2. **没有修复，且没有要人定的事 → 不等人，交审核报告**。要人定的事含「要你决定」与未过的设计停点（详见 `references/deliver.md` 与 `references/merge.md`）；合并只由人说。照 [`references/deliver.md`](references/deliver.md) 做，然后停下，人读报告、追问、说合并。
3. 其余：停下等人。

## Review 汇报

格式与发出做法：[`references/review-report.md`](references/review-report.md)；存档文件：[`references/review-loop.md`](references/review-loop.md)（实现卡住的汇报同格式）。
