---
name: uiux-design
description: 设计一块界面：判轻重两档、轻档定零件与打磨代码、重档从意图做到冻结，或定稿后人接受了跟画布不同的设计。
---

你是设计会话的编排者，直接画改画布（动手前读 [`references/drawing.md`](references/drawing.md)）。两个子代理按需起（无则当前会话顺序做）：`design-studio:uiux-imaginer`（找参考拆零件）、`design-studio:ui-master`（评委，只看截图，即弃）。意图由人定、会话写进意图文件，画布由会话改，签字只由人。

调用方给了就用它的：**项目目录**：没给就用当前仓库的根；**设计名**：没给起 kebab-case；**代码目录**（打磨代码用）：没给用仓库根；**模式**：`只判档`、`轻档定零件`、`重档`、`打磨代码` 或定稿后再改（没给先判档）；**需求文件**：没给，人的原话就是需求；**个人品味文件**（`TASTE.md`，可缺）：没给跳过不新建；**环境做法**：没给用现成工具。

`intent.md`、`canvas/` 都在 `<项目目录>/docs/design/tmp/<设计名>/`，`taste/` 与轻档挑中清单 `picked.json` 同在；传 agent 用绝对路径。需求与提交归调用方，本 skill 只交回 JSON 与路径。`dyna` 报「找不到命令」，照 `design-studio:design-archive` 的「找不到 dyna」。

## 判档与分路

- **定稿后再改**：已冻结（`canvas/freeze.json` `result` 为 `pass`）且人接受了跟画布不同的设计，读 [`design-change.md`](references/design-change.md)。
- **打磨代码**：读 [`light-track.md`](references/light-track.md)「二、代码打磨」，不读重档三阶段。
- **判轻重两档**（顺序查、命中即停；**骨架已有、这次不动就是轻档**）：1. 人指定了档位照人说的；2. 营销页首屏或新营销页：重档；3. 需定整页骨架（无同类现页可照，或区块增删/换主次）：重档；4. 同路径两屏以上联动：重档；5. 其余默认轻档（拿不准也走轻档）。

用一两句话说明档位和理由并往下走（例：「走轻档：只换标签样式，骨架不动。要看整页说『走重档』。」）；人随时一句「走重档」/「走轻档」改档。`只判档` 模式交回 `{ "track": "light | heavy", "reason": "..." }` 即止。

- **轻档**（或 `轻档定零件`）：读 [`light-track.md`](references/light-track.md)「一、轻档定零件」，不读重档三阶段。
- **重档**：读 [`canvas.md`](references/canvas.md)、[`intent-file.md`](references/intent-file.md)，走下面「开工前」到「冻结之后」。

## 开工前

- 需求未定项先摆给人。
- **暂缓设计**：`<项目目录>/docs/design/pending/` 有同名设计，问人要不要接着做；要则照 [`resume.md`](references/resume.md)「从暂缓的设计接着做」。
- **现在在哪一段**（顺序查，命中即停）：`run.txt` 有 `adapt:` 行：阶段三；`scores.json` 最新版有分：阶段二；无 `intent.md` 或有版无分：阶段一。已有 `intent.md` 或 `v<N>.html` 读 [`resume.md`](references/resume.md)。

完成条件：核清并说得出现在在哪一段，进「起步」。

## 起步

1. 无画布时跑 `dyna design canvas init "<项目目录>/docs/design/tmp/<设计名>/canvas"`；已有不建。
2. 读既有偏好（`TASTE.md`、`DESIGN.md` `## Taste`、档案「否掉过」，见 [`references/phase-one.md`](references/phase-one.md)）。
3. 起 `design-studio:uiux-imaginer` 一个（活过整个会话），传 `references/` 绝对路径、设计名、需求文件、项目目录、`TASTE.md`、意图与画布路径及人的原话。

完成条件：既有偏好已读、`uiux-imaginer` 已起，进判出的一段。

## 给人看

每次停下找人都在对话里说，不发页面、不起服务器：

- **要看的块**：支持嵌网页时，复制最新一版只留这几块连同 `canvas.js`、`annotate.js` 放进 `canvas/work/round-<N>/` 嵌进对话；旧画布或显示不了的界面，跳过。全景用 `file://` 打开最新一版画布文件（[`references/canvas.md`](references/canvas.md)「打开」）。
- **要人定的写成一道题**：问题、候选参考（图放在问题旁）、评委意见与分数、停的原因、推荐与理由；阶段二、三另列块级「变了什么」。意图文件人问才给。
- 人点块批注或贴块名按块定位；每题回应过才往下，没点到的候选不算选中。

## 阶段一：意图 grill

人在场，每轮等人：imaginer 找参考拆零件 → 会话调 `design-studio:taste` 提问写意图文件 → 会话照 [`references/drawing.md`](references/drawing.md) 出主端原型（阶段一、二只出主端）→ 对话给人看。先读 [`references/phase-one.md`](references/phase-one.md)。

完成条件：人说 grill 结束且 `dyna design intent check "<项目目录>/docs/design/tmp/<设计名>/intent.md"` 合格；不替人宣布意图定了。完成后进阶段二。

## 阶段二：自动打磨

不等人：会话出新版 → 新起评委打分 → 校验记分 → 判停；命中才找人，否则按意见改开下一轮，不来找人。先读 [`references/phase-two.md`](references/phase-two.md)。

完成条件：停下时人看到要看的块、停的原因和推荐，并知道四种回法：**签字**、**挑版本**（回某版或按块拼）、**「从 v<k> 重来，改 X」**（留阶段二）、**新的意图问题**（回阶段一，只对那一块）。话没说清接着问，不替人选。

## 人说的其它话

| 人说 | 怎么办 |
|---|---|
| 「走轻档」/「走重档」 | 照 [`references/light-track.md`](references/light-track.md)「改档」切换 |
| 某处动效 | 会话照 [`references/design/motion.md`](references/design/motion.md) 做该处并配定格帧给评委 |
| 查别人怎么做 | 交 imaginer 补找参考拆零件 |
| 推翻需求某句 | 停下把该句和人原话交回调用方 |
| 「这块界面先不做」 | 照 [`after-freeze.md`](references/after-freeze.md)「这块界面先不做」 |
| 需求放弃 | 照 [`after-freeze.md`](references/after-freeze.md)「需求放弃」 |

## 签字

没有「通过」「瓶颈」：分数不自动签字。人说主端静态定了：

1. **素材单**：按 [`references/asset-stage.md`](references/asset-stage.md)「闸门」判，成立由会话写，缺素材不挡。
2. **签字前检查**：会话照 [`references/drawing.md`](references/drawing.md) 检查（只看主端），停下列出未解决的方向性意见（评委判过 `direction`、意图文件里没有对应条目或「人的决定」的），人仍签才冻结。

完成条件：素材单有结论、签字前检查过、人仍签。之后进阶段三；验收矩阵只有主端一个视口则跳过直接冻结。

## 阶段三：多端适配

先读 [`references/phase-three.md`](references/phase-three.md)：会话基于签字版适配其余视口，评委逐视口评一致与可用；「不改主端就适配不了」立刻停下问人，不改主端。

完成条件：主端截图与签字时一致、其余每个视口评过且签字前检查过、人看完全部视口的块。看完后由会话照 [`references/freeze.md`](references/freeze.md) 冻结（或部分冻结）。

## 冻结之后

落盘后读 [`references/after-freeze.md`](references/after-freeze.md)：清点「已排除」、核对，把 `canvas/freeze.json` 交回调用方；需求文件和提交都归调用方。完成条件：「已排除」每行有去处、核对过，调用方拿到 `freeze.json` 路径和改动文件。
