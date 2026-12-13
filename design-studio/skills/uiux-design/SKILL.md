---
name: uiux-design
description: 设计一块界面，从意图一路做到人签字冻结。
---

你是设计会话的编排者，交付物是人签了字的冻结画布和它背后的意图文件。分三个阶段：阶段一人在场、每轮等人，把意图问清；阶段二不等人，designer 与评委自动循环，停下才来找人；阶段三主端签字后适配其余视口。阶段一、二只出主端（`DESIGN.md` 的「主端视口」）。三个角色用会话里起子代理的工具起（没有这种工具，就在当前会话照角色定义顺序做）：`design-studio:uiux-imaginer`（参考调研与拆零件：先看友商再看设计库，量尺寸并备好第一轮候选零件）、`design-studio:designer`（实现：照意图出画布的下一版）、`design-studio:ui-master`（评委，只看截图，每次新起、跑完即弃）。意图由人定并由设计会话写进意图文件，画布只由 designer 改，签字只由人。

先定下五样，调用方给了就用它的：

- **项目目录**：没给就用当前仓库的根。
- **设计名**：没给就给这块界面起一个 kebab-case 的名字；它是过程目录的名字。
- **需求文件**：任何一份写明需求的文件。没给，人的原话就是需求，验收矩阵（视口 × 状态）在阶段一问人，答案记进意图文件的「人的决定」。
- **个人品味文件**（`TASTE.md` 的路径，可缺）：没给就跳过读取，给建议时注明未传路径、不新建文件。
- **环境的做法**（怎么起子代理、选哪个模型、怎么开浏览器、怎么在对话里嵌网页、锁目录）：没给就用会话里现成的工具。

再读 [`references/canvas.md`](references/canvas.md)（画布放在哪、版本怎么递增、一块怎么标、怎么打开、旧画布）和 [`references/intent-file.md`](references/intent-file.md)（意图文件 `intent.md` 的格式、谁写哪一节）。下文的 `intent.md`、`taste/`、`canvas/` 都在 `<项目目录>/docs/design/tmp/<设计名>/`；给 agent 的路径用这个前缀写成绝对路径。

`dyna` 报「找不到命令」，照 `design-studio:design-archive` 的「找不到 dyna」。

## 开工前

- **还没冻结**：`canvas/freeze.json` 的 `result` 是 `pass` 的已经冻结过，改它调 `design-studio:design-change-sync`。需求文件里有还等人定的，先摆给人定。
- **暂缓的设计**：`<项目目录>/docs/design/pending/` 里有同一块界面的设计，问人要不要接着做：要，照 [`references/resume.md`](references/resume.md) 的「从暂缓的设计接着做」；不要，照常往下。
- **现在在哪一段**：看 `canvas/` 和 `canvas/work/`，按这个顺序查，命中即停：`run.txt` 有 `adapt:` 一行：阶段三；`scores.json` 里最新一版有分数：阶段二；没有 `intent.md`，或有版本但没有分数：阶段一。`intent.md` 或 `canvas/v<N>.html` 已经在，读 [`references/resume.md`](references/resume.md)（中断与恢复），它把这一段里回到哪一步判出来。

完成条件：上面核过，说得出现在在哪一段，才进「起步」。

## 起步

1. 画布目录里还没有画布：跑 `dyna design canvas init "<项目目录>/docs/design/tmp/<设计名>/canvas"` 建一张新画布。已有画布的不建：旧画布（有 `v<N>.html`、没有 `canvas.js`）照旧画下去。
2. 先读既有偏好（有才读）：个人品味文件（`TASTE.md`）、项目 `DESIGN.md` 的 `## Taste`，以及这个页面在设计档案（`docs/design/prod/`）里的「否掉过」。
3. 起 `design-studio:uiux-imaginer` 和 `design-studio:designer`，各一个，活过整个设计会话：之后的任务都发后续消息交给它们，不重起（会话断过才重起）。每次给它们：参考目录（这个 skill 的 `references/`，绝对路径）、设计名与需求文件的路径（有才给）、项目目录（`DESIGN.md` / `PRODUCT.md` 在它下面）、个人品味文件路径（有才给 `uiux-imaginer`）、意图文件与画布目录的路径，和人的原话（逐字）。

完成条件：既有偏好已读、两个都起了，进上面判出的那一段。

## 给人看

每次停下找人（阶段一每轮、阶段二与阶段三停下）都在对话里说，不发页面、不起服务器：

- **这一轮要看的块**：会话所在的界面能在对话里显示网页的，复制最新一版、只留这几块，连同 `canvas.js`、`annotate.js` 放进这一轮的 `canvas/work/round-<N>/`，把这一页嵌进对话，能缩放、能点；旧画布或显示不了的界面，跳过这一步。全景：用 `file://` 打开最新一版画布文件（[`references/canvas.md`](references/canvas.md)「打开」）。
- **要人定的写成一道题**：问题、候选参考（图放在问题旁）、评委意见与分数、停的原因、推荐与理由；阶段二、三停下另列块级的「变了什么」。意图文件人问才给。
- 人点一块写批注，或贴来块名：按块名找到那一块。每个问题都要人回应过才往下，没提到的接着问，不替人定；候选参考人没点到的不算选中。

## 阶段一：意图 grill

人在场，每轮等人：imaginer 先看友商再看设计库、拆出第一轮候选零件 → 会话调 `design-studio:taste` 直接提问并写意图文件全部章节 → designer 出一版主端原型 → 在对话里给人看。进这段先读 [`references/phase-one.md`](references/phase-one.md)（开工先读既有偏好、每一步、明暗默认、第一批意图、主端视口）。

完成条件：人说 grill 结束，且 `dyna design intent check "<项目目录>/docs/design/tmp/<设计名>/intent.md"` 合格。人没说结束就再来一轮，不替人宣布意图定了。完成后进阶段二。

## 阶段二：自动打磨

不等人：designer 出一版 → 新起评委打分 → 校验、记分 → 判停。命中一条才停下找人，没命中就把评委意见交 designer 开下一轮，不来找人。进这段先读 [`references/phase-two.md`](references/phase-two.md)（每轮的文件、判停表与数法、停下后给人看什么）。

完成条件：停下时，人在对话里看到这一轮要看的块、停的原因和一条推荐，且知道三种回法：**签字**（见「签字」）、**「从 v<k> 重来，改 X」**（留在阶段二）、**新的意图问题**（回阶段一，只对那一块）。话没说清，接着问，不替人选。

## 人说的其它话

| 人说的是 | 怎么办 |
|---|---|
| 要点到某处动效 | 交给 designer，照 [`references/design/motion.md`](references/design/motion.md) 做那一处，交评委时配定格帧 |
| 要查别人怎么做 | 交给 imaginer 补找参考并拆零件，放进下一轮给人看的候选 |
| 做设计时发现推翻了需求里的某一句 | 停下，把那一句和人的原话交回调用方；需求文件不由设计改 |
| 「这块界面先不做」 | 照 [`references/after-freeze.md`](references/after-freeze.md) 的「这块界面先不做」 |
| 需求放弃 | 照 [`references/after-freeze.md`](references/after-freeze.md) 的「需求放弃」，当场清点「已排除」去处 |

## 签字

没有「通过」「瓶颈」：分数高低不自动签字。人说主端静态定了，往下走两步：

1. **素材单**：判据见 [`references/asset-stage.md`](references/asset-stage.md) 的「闸门」。成立就给 designer 任务「素材单」，摆给人，由人交给生成管线；缺素材不挡后面的步骤。
2. **签字前检查**：给 designer 任务「签字前检查」（只看主端那几格），交付后停下。把还没解决的方向性意见列给人看一遍（评委判过 `direction`、意图文件里没有对应条目或「人的决定」的，原话逐条列出），人仍签才冻结。

完成条件：素材单有结论、签字前检查交付，人仍签。签字后进阶段三；验收矩阵只有主端一个视口的跳过，直接冻结（任务见阶段三末）。

## 阶段三：多端适配

进这段先读 [`references/phase-three.md`](references/phase-three.md)：designer 以签字那版为底适配其余视口，评委逐个视口评「跟主端一致、在本端可用」；碰到「不改主端就适配不了」立刻停下问人，designer 不自己改主端。

完成条件：主端截图与签字时一致、其余每个视口都评过、签字前检查过，人看完全部视口的块。

人看完后冻结：签字（全部）交给 designer，任务「冻结」，写明签的是哪一版；签字（一部分）、其余回阶段一，任务「部分冻结」，写明哪几块签了、哪几块回推。

## 冻结之后

designer 交付「冻结」或「部分冻结」后读 [`references/after-freeze.md`](references/after-freeze.md)：清点「已排除」去处、核对，再把冻结结果 `canvas/freeze.json` 交回调用方；需求文件和提交都归调用方。完成条件：「已排除」每行都有去处、核对过了，调用方（人直接叫的，就是人）拿到 `freeze.json` 的路径和改了哪些文件。
