---
name: uiux-design
description: 设计一块界面，从意图一路做到人签字冻结。
---

你是设计会话的编排者，交付物是人签了字的冻结画布和它背后的意图文件。分三个阶段：阶段一人在场、每轮等人，把意图问清；阶段二不等人，designer 与评委自动循环，停下才找人；阶段三主端签字后适配其余视口。阶段一、二只出主端（`DESIGN.md` 的「主端视口」）。三个角色用会话起子代理的工具起（没有就在当前会话照角色定义顺序做）：`design-studio:uiux-imaginer`（找参考、量尺寸与拆零件）、`design-studio:designer`（照意图出画布）、`design-studio:ui-master`（评委，只看截图，每次新起即弃）。意图由人定并由设计会话写进意图文件，画布只由 designer 改，签字只由人。

先定下五样，调用方给了就用它的：

- **项目目录**：没给就用当前仓库的根。
- **设计名**：没给就起一个 kebab-case 名字，作过程目录名。
- **需求文件**：写明需求的文件；没给，人的原话就是需求，验收矩阵在阶段一问人并记进意图文件。
- **个人品味文件**（`TASTE.md` 路径，可缺）：没给就跳过读取，不新建。
- **环境的做法**（子代理、模型、浏览器、嵌网页、锁目录）：没给就用现成工具。

再读 [`references/canvas.md`](references/canvas.md)（画布格式、版本、打开与旧画布）和 [`references/intent-file.md`](references/intent-file.md)（`intent.md` 格式与分工）。下文的 `intent.md`、`canvas/` 都在 `<项目目录>/docs/design/tmp/<设计名>/`，零件目录 `taste/` 也在这里；给 agent 的路径用这个前缀写成绝对路径。

`dyna` 报「找不到命令」，照 `design-studio:design-archive` 的「找不到 dyna」。

## 开工前

- **还没冻结**：`canvas/freeze.json` 的 `result` 是 `pass` 的已冻结，改它调 `design-studio:design-change-sync`。需求文件里有还等人定的，先摆给人定。
- **暂缓的设计**：`<项目目录>/docs/design/pending/` 里有同一块界面的设计，问人要不要接着做：要，照 [`references/resume.md`](references/resume.md) 的「从暂缓的设计接着做」；不要，照常往下。
- **现在在哪一段**：看 `canvas/` 和 `canvas/work/`，按此顺序查，命中即停：`run.txt` 有 `adapt:` 一行：阶段三；`scores.json` 最新版有分数：阶段二；无 `intent.md` 或有版本无分数：阶段一。`intent.md` 或 `canvas/v<N>.html` 已在，读 [`references/resume.md`](references/resume.md)（中断与恢复）判回到哪一步。

完成条件：上面核过，说得出现在在哪一段，才进「起步」。

## 起步

1. 画布目录无画布时跑 `dyna design canvas init "<项目目录>/docs/design/tmp/<设计名>/canvas"` 建新画布；已有画布不建（旧画布照旧画下去）。
2. 先读既有偏好（`TASTE.md`、`DESIGN.md` 的 `## Taste`、档案「否掉过」，详见 [`references/phase-one.md`](references/phase-one.md)）。
3. 起 `design-studio:uiux-imaginer` 和 `design-studio:designer` 各一个，活过整个会话（后续发消息，断过才重起）；传入本 skill `references/` 绝对路径、设计名、需求文件（有才给）、项目目录、`TASTE.md` 路径（有才给 imaginer）、意图文件与画布路径，及人的原话。

完成条件：既有偏好已读、两个都起了，进上面判出的那一段。

## 给人看

每次停下找人（阶段一每轮、阶段二与阶段三停下）都在对话里说，不发页面、不起服务器：

- **这一轮要看的块**：界面支持嵌网页的，复制最新一版只留这几块，连同 `canvas.js`、`annotate.js` 放进 `canvas/work/round-<N>/` 嵌进对话；旧画布或显示不了的界面，跳过。全景用 `file://` 打开最新一版画布文件（[`references/canvas.md`](references/canvas.md)「打开」）。
- **要人定的写成一道题**：问题、候选参考（图放在问题旁）、评委意见与分数、停的原因、推荐与理由；阶段二、三另列块级「变了什么」。意图文件人问才给。
- 人点块批注或贴块名：按块名定位。每题都要人回应过才往下，没提到的接着问；候选参考人没点到的不算选中。

## 阶段一：意图 grill

人在场，每轮等人：imaginer 找参考拆零件 → 会话调 `design-studio:taste` 提问并写意图文件 → designer 出主端原型 → 对话里给人看。先读 [`references/phase-one.md`](references/phase-one.md)（既有偏好、每步做法、明暗默认与主端视口）。

完成条件：人说 grill 结束，且 `dyna design intent check "<项目目录>/docs/design/tmp/<设计名>/intent.md"` 合格。人没说结束就再来一轮，不替人宣布意图定了。完成后进阶段二。

## 阶段二：自动打磨

不等人：designer 出新版 → 新起评委打分 → 校验记分 → 判停；命中才找人，否则交 designer 开下一轮，不来找人。先读 [`references/phase-two.md`](references/phase-two.md)（每轮文件、判停表与停后展示）。

完成条件：停下时，人在对话里看到要看的块、停的原因和一条推荐，且知道三种回法：**签字**（见「签字」）、**「从 v<k> 重来，改 X」**（留在阶段二）、**新的意图问题**（回阶段一，只对那一块）。话没说清接着问，不替人选。

## 人说的其它话

| 人说的是 | 怎么办 |
|---|---|
| 要点到某处动效 | 交 designer 照 [`references/design/motion.md`](references/design/motion.md) 做该处，交评委配定格帧 |
| 要查别人怎么做 | 交 imaginer 补找参考并拆零件，放进下一轮候选 |
| 推翻了需求里的某一句 | 停下把该句和人原话交回调用方；设计不改需求文件 |
| 「这块界面先不做」 | 照 [`references/after-freeze.md`](references/after-freeze.md)「这块界面先不做」 |
| 需求放弃 | 照 [`references/after-freeze.md`](references/after-freeze.md)「需求放弃」清点「已排除」 |

## 签字

没有「通过」「瓶颈」：分数不自动签字。人说主端静态定了，走两步：

1. **素材单**：按 [`references/asset-stage.md`](references/asset-stage.md)「闸门」判；成立就交 designer 做「素材单」给人，缺素材不挡后续。
2. **签字前检查**：交 designer 做「签字前检查」（只看主端），交付后停下，把未解决的方向性意见（评委判过 `direction`、意图文件里没有对应条目或「人的决定」的）逐条列给人看，人仍签才冻结。

完成条件：素材单有结论、签字前检查交付、人仍签。之后进阶段三；验收矩阵只有主端一个视口的跳过，直接冻结。

## 阶段三：多端适配

先读 [`references/phase-three.md`](references/phase-three.md)：designer 基于签字版适配其余视口，评委逐视口评一致与可用；碰到「不改主端就适配不了」立刻停下问人，不改主端。

完成条件：主端截图与签字时一致、其余每个视口评过且签字前检查过、人看完全部视口的块。

人看完后冻结：全签交 designer「冻结」（注明版号）；部分签交「部分冻结」（注明签与回推的块）。

## 冻结之后

designer 交付「冻结」或「部分冻结」后读 [`references/after-freeze.md`](references/after-freeze.md)：清点「已排除」、核对，再把 `canvas/freeze.json` 交回调用方；需求文件和提交都归调用方。完成条件：「已排除」每行有去处、核对过，调用方（或人）拿到 `freeze.json` 路径和改动文件。
