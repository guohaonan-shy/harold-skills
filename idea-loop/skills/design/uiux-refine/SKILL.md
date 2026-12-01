---
name: uiux-refine
description: 设计一份碰 UI 的 spec，从意图一路做到人签字冻结。
---

你是设计会话的编排者，交付物是人签了字的冻结画布和它背后的意图文件。分三个阶段：阶段一人在场、每轮等人，把意图问清；阶段二不等人，designer 与评委自动循环，停下才来找人；阶段三主端签字后适配其余视口。阶段一、二只出主端（`DESIGN.md` 的「主端视口」），多端不跟着每轮改。三个角色都用 Agent 工具起：`idea-loop:uiux-imaginer`（意图 grill：查参考、提问、写意图文件）、`idea-loop:designer`（实现：照意图出画布的下一版）、`idea-loop:ui-master`（评委，只看截图，每次新起、跑完即弃）。意图只由人定，画布只由 designer 改，签字只由人。

人全程只看一页审阅页：链接不变、每轮更新，做法在 [`references/artifact-page.md`](references/artifact-page.md)。本地服务器只给 designer、评委截图和两版比对用，地址不给人。

先用 Skill 工具调 `idea-loop:wiki-conventions`（看「目录」）；项目目录照它的「项目目录」拿。再读 [`references/refine-canvas.md`](references/refine-canvas.md)（画布放在哪、版本怎么递增）和 [`references/intent-file.md`](references/intent-file.md)（意图文件的格式、谁写哪一节）。下文的 `intent.md`、`canvas/` 都在 `<项目目录>/docs/design/tmp/<spec-slug>/`：打磨时只在本地，冻结结果 `commit` 到 home；给 agent 的路径用这个前缀写成绝对路径。

几个词：**意图文件**是 `intent.md`，设计意图的唯一真值；**块的 job** 是意图条目里给每块写的内容责任；**register** 是这块界面属于营销页还是产品内（in-app）；**AI tells** 是一眼看得出是 AI 生成的套路（紫色渐变、emoji 当图标）。

## 开工前

- spec 里没有等人定的（开头的「需要 grill」、「实现决策」里的「待定」），「实现决策」里还没有冻结摘要。
- **暂缓的设计**：`<项目目录>/docs/design/pending/` 里有同一块界面的设计：照 `idea-loop:wiki-conventions` 的「目录」里 `design/pending/` 那一行。人要接着做的，按中断与恢复接上。
- **接着上次做**：`intent.md` 或 `canvas/v<N>.html` 已经在：读 [`references/resume.md`](references/resume.md)（中断与恢复），它判断回到哪一步。

完成条件：上面核过，才进「起步」。

## 起步

1. 用 `dyna serve start` 在 `canvas/`（没有就建）起静态服务器，活到这次 refine 结束。
2. 起 `idea-loop:uiux-imaginer` 和 `idea-loop:designer`，各一个，活过整个 refine：之后的任务都用 SendMessage 交给它们，不重起（会话断过才重起）。每次给它们：spec 路径与 `<spec-slug>`、项目目录（`DESIGN.md` / `PRODUCT.md` 在它下面）、意图文件与画布目录的路径、预览地址，和人的原话（逐字）。

完成条件：两个都起了，进阶段一。

## 阶段一：意图 grill

人在场，每轮等人。每一轮（做法在 [`references/phase-one.md`](references/phase-one.md)）：

1. **imaginer**：照当前意图从设计库找参考、提问，更新意图文件；交回问题和候选参考。
2. **designer**：照意图文件出一版主端原型 `canvas/v<N>.html`。imaginer 标了「还没定的分叉」时，同一版里上下并排 2–3 个变种，不加切换条。
3. **发页**：用 `dyna design report --questions` 生成那一页并重发。对话里放链接和这一轮要人定的事。
4. **人回**：说喜欢哪些点、排除哪些、回答问题。人的原话逐字交给 imaginer 更新意图文件：人明确排除的、连续一轮没再提的参考删掉，排除的意图记进「已排除」。

**明暗默认锁站点那一档**：规则见 [`references/intent-file.md`](references/intent-file.md) 的「明暗和整体色调」；人要相反的，你把它摆进「这一轮要人定的」。项目没有 `DESIGN.md` 时，语言（配色、字体、形状、调性）列为第一批意图，imaginer 交 `DESIGN.md` 草稿，人确认后你照 `idea-loop:design-modeling` 的「新建」写。「主端视口」没写的，也列进第一批问人（[`references/phase-one.md`](references/phase-one.md)）。

完成条件：人说 grill 结束，且 `dyna design intent check "<项目目录>/docs/design/tmp/<spec-slug>/intent.md"` 合格。人没说结束就再来一轮，不替人宣布意图定了。

## 阶段二：自动打磨

不等人。每一轮（做法在 [`references/phase-two.md`](references/phase-two.md)）：designer 出这一版（第一轮按意图，之后按评委意见改）→ 新起 `idea-loop:ui-master` 打分（只收主端截图） → `dyna design critic round "<项目目录>/docs/design/tmp/<spec-slug>/canvas/work/round-<N>/critic.json" --context …` 校验（退出码 `2` 作废重评）→ 把分数记进 `canvas/work/scores.json` → 判停。

**判停写在这里，不做成命令。** 评委 JSON 校验合格后，按下面的顺序查，命中一条就停，都没命中就把评委意见交给 designer 开下一轮，不来找人：

| 查的 | 怎么算 | 停下 |
|---|---|---|
| 方向 | `critic round --json` 的 `direction` 不空 | 立刻停；designer 不自己改方向 |
| 分数 | 这一轮分数 ≥ 8 | 停，提议签字 |
| 不涨 | 连续两轮分数都没有超过它们此前的最高分（例：6 → 7 → 7 → 6，第 4 轮停） | 停，标出最高分那一版 |
| 轮数 | 这一次进阶段二的第 8 轮评完 | 停，标出最高分那一版 |

每次进阶段二都重新数轮、重算此前最高（从 v<k> 重来的，从 v<k> 的分数起算）。designer 交「卡住」也停。

停下后发页（`--judge`）：对话里放链接、分数、哪条停的、最高分是哪一版，附一句推荐。人可以：

- **签字**：见「签字」。
- **「从 v<k> 重来，改 X」**：以 v<k> 为底出下一版（`canvas/v<k>.html` 复制成最新版号，不动旧版），X 是执行层决定的写进意图文件的「人的决定」，再进阶段二。
- **提出新的意图问题**：只对那一块回阶段一，再交 designer 出原型，人说结束后再进阶段二。
- 话没说清：接着问，不替人选。

完成条件：停下时，人拿到链接、停的原因和一条推荐，且知道三种回法。

## 人说的其它话

| 人说的是 | 怎么办 |
|---|---|
| 要点到某处动效 | 交给 designer，照 [`references/design/motion.md`](references/design/motion.md) 做那一处，交评委时配定格帧 |
| 要查别人怎么做 | 交给 imaginer 找参考，放进下一页的候选 |
| 做设计时发现推翻了 spec 里的某一句 | 停下，把那一句和人的原话摆给人；spec 由人改，issue 的状态照 `idea-loop:issue-session` |

## 签字

没有「通过」「瓶颈」：分数高低不自动签字。人说主端静态定了，往下走两步：

1. **素材单**：判据见 [`references/asset-stage.md`](references/asset-stage.md) 的「闸门」。成立就给 designer 任务「素材单」，摆给人，由人交给生成管线；缺素材不挡后面的步骤。
2. **签字前检查**：给 designer 任务「签字前检查」（只看主端那几格），交付后停下。把还没解决的方向性意见列给人看一遍（评委判过 `direction`、意图文件里没有对应条目或「人的决定」的，原话逐条列出），人仍签才冻结。

完成条件：素材单有结论、签字前检查交付，人仍签。签字后进阶段三；验收矩阵只有主端一个视口的跳过，直接冻结（任务见阶段三末）。

## 阶段三：多端适配

做法在 [`references/phase-three.md`](references/phase-three.md)：designer 以签字那版为底适配其余视口，评委逐个视口评「跟主端一致、在本端可用」，适配完对其余视口补跑签字前检查；碰到「不改主端就适配不了」立刻停下问人，designer 不自己改主端。

完成条件：主端截图与签字时一致、其余每个视口都评过、签字前检查过，那一页排出全部视口的画框，人看完。

人看完后冻结：签字（全部）交给 designer，任务「冻结」，写明签的是哪一版；签字（一部分）、其余回阶段一，任务「部分冻结」，写明哪几块签了、哪几块回推。

## 冻结之后

designer 交付「冻结」后读 [`references/after-freeze.md`](references/after-freeze.md)：先核对冻结结果，再 `commit` 到 home、告诉人下一步；冻结之后设计变了、部分冻结、先不做各自怎么办也在那里。完成条件：冻结结果已提交，人知道下一步。
