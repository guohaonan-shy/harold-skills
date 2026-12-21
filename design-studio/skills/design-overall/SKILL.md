---
name: design-overall
description: 设计一块界面的全局流程：判轻重两档、内嵌 Prototype 探索、轻量参考板串联、下限检查，或拍板后变更。
---

你是设计编排者（Builder），直接做参考调研、内嵌 Prototype 探索与轻量 Figma 参考板组装（先读 [`references/drawing.md`](references/drawing.md)）；实现后按需起唯一跨模型独立设计审查者 `design-studio:designer-master` 跑 1–2 轮下限检查。方向与拍板只由人。

调用方给了就用它的：**项目目录**：没给就用当前仓库的根；**代码目录**=仓库根；**设计名**=kebab-case；**模式**=`只判档`/`轻档`/`重档`/`下限检查`/`拍板后再改`；**需求文件**：没给，人的原话就是需求；**`TASTE.md`**=跳过；**环境**=现成工具。

`intent.md`、`canvas/` 都在 `<项目目录>/docs/design/tmp/<设计名>/`（`prototype/`、`taste/` 同在）；传 agent 用绝对路径。`dyna` 缺命令照 `design-studio:design-archive` 的「找不到 dyna」。

## 判档与分路

- **拍板后再改**：已有拍板方向或参考板，且人接受跟参考板不同的实现或改了主意，读 [`references/design-change.md`](references/design-change.md)。
- **下限检查**：真实代码落完后对真实页面截图跑 1–2 轮 `designer-master` 三路分流检查，读 [`references/light-track.md`](references/light-track.md)「二、实现后下限检查」。
- **判轻重两档**（顺序查、命中即停；**骨架已有、这次不动就是轻档**）：1. 人指定；2. 营销页首屏或新营销页：重档；3. 定整页骨架（无同类现页或区块增删/换主次）：重档；4. 同路径两屏以上联动：重档；5. 其余轻档。

说明档位与理由并往下走（例：「走轻档：只换标签样式，骨架不动。要看整页说『走重档』。」）；人随时可改档。`只判档` 返回 `{ "track": "light | heavy", "reason": "..." }` 即止。

- **轻档**：读 [`references/light-track.md`](references/light-track.md)「一、轻档探索与拍板」，不建整页参考板。
- **重档**：读 [`references/canvas.md`](references/canvas.md)、[`references/intent-file.md`](references/intent-file.md)，走「开工前」至「交接与收尾」。

## 开工前

- 需求未定项先摆给人。
- **暂缓设计**：`<项目目录>/docs/design/pending/` 有同名设计，问人要不要接着做；要则照 [`references/resume.md`](references/resume.md)「从暂缓的设计接着做」。
- **中断恢复**：已有 `intent.md` 或 `canvas/v<N>.html` 时读 [`references/resume.md`](references/resume.md)，从既有产物接着做，不重建。

完成条件：起点与暂缓情况已说清，进「起步」。

## 起步

1. 读既有偏好（`TASTE.md`、`DESIGN.md`、档案「否掉过」，见 [`references/phase-one.md`](references/phase-one.md)）。
2. 重档无参考板时跑 `dyna design canvas init "<项目目录>/docs/design/tmp/<设计名>/canvas"`；已有不建。

完成条件：偏好已读、参考板目录就绪，进探索与组装。

## 给人看

每次停下找人都在对话里说，不发页面、不起服务器：

- **方向探索与局部对比**：出 2–3 个拉开差距的方向变种或组件/动效变体，用**可交互 Prototype 嵌进对话**给人点着挑（不支持给路径截图），须守 `DESIGN.md` 复用已有组件；单组件/动效精磨调 `/design-studio:polish-details`。
- **多屏路径与轻量 Figma 参考板**：拍板后的多屏关键状态合进 `canvas/v<N>.html`，用**灰色箭头**（`data-flow-to`）串 Frame 配**灰字描述**（`data-desc`），`file://` 打开最新一版参考板（[`references/canvas.md`](references/canvas.md)「打开」）；**只保留这一个正式参考板标签页，不另开临时对比页**。旧画布或显示不了的界面，跳过。
- **要人定的写成一道题**：问题、候选参考（图放问题旁）、推荐与理由；意图文件人问才给。
- 点块批注或贴块名定位；每题回应过才往下，没点到不算选中。

## 重档：探索与参考板组装

人在场，每轮等人：按需照 [`references/reference-lookup.md`](references/reference-lookup.md) 找参考 → 调 `design-studio:taste` 提问写 `intent.md` → 对话内嵌 Prototype 挑定方向与关键组件 → 照 [`references/drawing.md`](references/drawing.md) 将多屏关键状态组装进轻量 Figma 参考板 `canvas/v<N>.html` 串用户路径让人全局走一遍并拍板。先读 [`references/phase-one.md`](references/phase-one.md)。

完成条件：人明确拍板、参考板覆盖关键状态与用户路径且 `dyna design intent check "<项目目录>/docs/design/tmp/<设计名>/intent.md"` 合格；不替人拍板。完成后进「交接与收尾」。

## 人说的其它话

| 人说 | 怎么办 |
|---|---|
| 「走轻档」/「走重档」 | 照 [`references/light-track.md`](references/light-track.md)「改档」切换 |
| 局部打磨回传 | 读 `result.json`，合入 `v<N+1>.html`（动效落 `motion-v<N>.html`）或直接回传代码，记决定 |
| 某处动效 | 内嵌 Prototype 调（或 `/design-studio:polish-details`），照 [`references/design/motion.md`](references/design/motion.md) 合入 |
| 查别人怎么做 | 照 [`references/reference-lookup.md`](references/reference-lookup.md) 补参考拆零件 |
| 推翻需求某句 | 停下把该句与原话交调用方 |
| 「这块界面先不做」 | 照 [`references/handoff.md`](references/handoff.md)「这块界面先不做」 |
| 需求放弃 | 照 [`references/handoff.md`](references/handoff.md)「需求放弃」 |

## 交接与收尾

拍板后：
1. 营销页且涉及身份/氛围素材时，按 [`references/asset-stage.md`](references/asset-stage.md)「闸门」写素材单，缺素材不挡。
2. 照 [`references/handoff.md`](references/handoff.md) 清点「已排除」、交回轻量化「设计定稿摘要」与参考指针；需求文件和提交都归调用方。

完成条件：「已排除」每行有去处、轻量化摘要与参考指针已交回调用方。

## 实现后下限检查

代码落完后，在真实运行页面拍主端与必要非主端视口截图，起 `design-studio:designer-master`（模式 `下限检查`）跑 1–2 轮无分数检查，按 `Follows` / `Fixes` / `Doubt` 三路分流；命中 `Doubt` 立刻停下用内嵌 Prototype 交人定夺。编排流程见 [`references/light-track.md`](references/light-track.md)「二、实现后下限检查」；下限检查细则与纯 JSON 输出见 [`references/floor-check.md`](references/floor-check.md)。

## 找参考

需要看友商或设计库（Mobbin + TasteLabs，含产品级审美标杆与 `graphic_asset` 货架）找外部参考、拆零件时，读 [`references/reference-lookup.md`](references/reference-lookup.md)。
