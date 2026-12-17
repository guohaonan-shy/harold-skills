---
name: polish-details
description: 手动开独立子会话精磨单个组件或动效：对话内嵌可交互 Prototype（遵守 DESIGN.md 与已有组件），拍板后自动回传主会话合入正式画布。
disable-model-invocation: true
---

专门用于局部细节打磨（单个 **Component** 的变体、字号、配色、状态，或单个 **Motion** 的曲线、节奏、微交互）。由人手动调用；开子会话与回传主会话均由 `dyna design part` 统一封装。

`dyna` 报「找不到命令」，照 `design-studio:design-archive` 的「找不到 dyna」。

## 两种运行位置

- **在主会话被手动调用**（人输入 `/design-studio:polish-details <组件或动效>`）：走「一、开子会话」。
- **在子会话里被 `dyna design part start` 唤醒**（开场消息带 `brief.json` 路径），或当前环境不支持开子会话降级回来：走「二、对话内嵌 Prototype 打磨」。

## 一、开子会话（主会话）

1. 明确要打磨的目标（`--part`）与类型（`--kind component` 或 `motion`）；目标不清先问人一句。
2. 收集当前会话已知的上下文指针（有就传，没有省略）：`--design`（当前设计名）、`--project`（项目目录，默认当前仓库根）、`--canvas`（最新一版 `v<N>.html` 绝对路径）、`--block`（目标 Frame 的块 id）、`--intent`（`intent.md` 绝对路径）、`--taste`（个人 `TASTE.md` 绝对路径）、`--note`（人的原话或补充要求）。
3. 跑 `dyna design part start --part "<目标>" --kind <component|motion> [--design "<设计名>"] [--project "<项目目录>"] [--canvas "<画布路径>"] [--block "<块id>"] [--intent "<意图路径>"] [--taste "<品味路径>"] [--note "<原话>"] --json`：
   - **`mode` 为 `child-session`**：同工作区子会话已开出并切焦点。停下告诉人已切往子会话（附 `sessionId` 与 `briefPath`），主会话与右侧浏览器继续只保留唯一正式画布 `v<N>.html`，等子会话拍板回传后再合入。
   - **`mode` 为 `inline-fallback`**：当前运行环境不支持开子会话。向人说明已降级在当前会话处理，直接拿 `briefPath` 进下方「二、对话内嵌 Prototype 打磨」。

完成条件：已产出 `brief.json`；子会话已开出并告知人，或已降级进入打磨流程。

## 二、对话内嵌 Prototype 打磨（子会话 / 降级当前会话）

1. **先读上下文**：读 `brief.json`；有则读项目 `DESIGN.md`、`docs/design/library/`（组件画布）、`canvas` 中对应 `block` 的现行 HTML/CSS、`intent.md` 约束与个人 `TASTE.md`。
2. **硬底线（每轮必守）**：
   - **只用对话内嵌可交互 Prototype**：每轮在对话里嵌可交互 HTML Prototype 给人点着试（支持多方案变体并排或切换，动效配重播/暂停按钮与 `prefers-reduced-motion`）；不支持嵌网页的界面退回给文件路径与截图。**绝不在浏览器窗口另开临时对比标签页。**
   - **对齐 `DESIGN.md` 与已有组件**：即便是局部 Prototype，也必须遵守项目 `DESIGN.md` 的 token、字阶、配色与 T1/T3 护栏（无 `DESIGN.md` 时对齐项目线上风格），并复用项目已有组件，只在当前要打磨的那个维度上做变体。
   - 动效规范读 [`motion.md`](../design-overall/references/design/motion.md)，禁止项对照 [`slop.md`](../design-overall/references/design/slop.md)。
3. **反复微调直到人拍板**：按人的每轮反馈调整 Prototype；不替人拍板。
4. **拍板落盘与回传主会话**：
   - 把拍板定稿的干净 HTML/CSS/JS 片段写进 `brief.json` 同目录的 `snippet.html`；
   - 跑 `dyna design part finish --brief "<brief.json>" --quote "<人拍板时的原话>" --summary "<改动摘要>" --snippet "<snippet.html>" --json`；
   - `handedOff` 为 `true`：已自动落盘 `result.json` 并唤醒主会话合入 `v<N+1>.html`（动效落 `motion-v<N>.html`）刷新右侧唯一画布标签页；告诉人可以切回主会话看全局 1:1 实效。
   - `handedOff` 为 `false`（无主会话或环境不支持自动发消息）：直接把 `resultPath`、`snippet.html` 路径和改动摘要交给人。

完成条件：人已明确拍板，`snippet.html` 与 `result.json` 已落盘，已自动回传主会话或已向人交回路径与摘要。
