# 重档：内嵌 Prototype 探索与轻量 Figma 参考板组装

编排者进重档探索与参考板组装时读。本阶段由设计会话直接完成参考调研、内嵌 Prototype 方向探索、写意图文件与组装轻量 Figma 参考板，人在场，每轮等人。

## 开工先读既有偏好

动手前先读三样（有才读）：

- 个人品味文件（`TASTE.md`，调用方给了路径才读）；
- 项目 `DESIGN.md`（审美标杆、全局视觉原则、`Never` 硬红线与品味条目）；
- 这个页面在设计档案（`docs/design/prod/`）里的「否掉过」。

已排除的做法不再放进候选或反复提议。

## 第一轮

意图文件还不存在：

1. **参考调研与拆零件**（按需）：读需求文件（含调用方给的友商截图与已有调研）、`PRODUCT.md`、既有偏好和人的原话，照 [reference-lookup.md](reference-lookup.md) 先看友商再看设计库，把第一轮能点的候选零件拆进 `docs/design/tmp/<设计名>/taste/`。
2. **起草 `intent.md`**：每块一条意图条目，能从需求和人的原话里写出来的先写，写不出来的不编，留到提问。项目没有 `DESIGN.md` 时，「语言」（配色、字体、形状、调性）是第一批意图条目：调 `design-studio:design-modeling`（看「新建」）起草，人确认后写入。
3. **主端视口**：读项目 `DESIGN.md` 的主端视口（例：web 为主用桌面 1440）；没有这一行（或没有 `DESIGN.md`），列为第一批要人答的问题问一次，答案调 `design-studio:design-modeling`（看「新建」）写进 `DESIGN.md`，之后不再问。
4. **明暗默认锁站点那一档**：规则只在 [intent-file.md](intent-file.md) 的「明暗和整体色调」；人要相反的，摆进「这一轮要人定的」。

第一轮完成条件：既有偏好已读，首批方向变种（内嵌 Prototype）或候选零件已备好，`intent.md` 过 `dyna design intent check`。

## 每一轮

1. **调 `design-studio:taste` 提问与逼近**（需要定品味/挑零件时）：走它的「做设计时」入口，传入意图文件、零件目录 `docs/design/tmp/<设计名>/taste/`、`DESIGN.md` 与 `TASTE.md` 路径，在对话里直接跟人聊、猜、逼近并记录。
2. **对话内嵌 Prototype 挑方向**：针对核心版式、视觉方向或「还没定的分叉」，在对话里出 **2–3 个拉开差距的可交互 HTML Prototype 变种**给人点着挑（须遵守 `DESIGN.md` 并复用已有组件，不在浏览器另开临时对比标签页）。局部单组件/动效需要深磨时，可引导人跑 `/design-studio:polish-details`。
3. **更新 `intent.md`**：更新全部章节（规则见 [intent-file.md](intent-file.md)），原话逐字抄；人说的执行层决定或放行某条 lint 规则，复述确认后写入「人的决定」；与旧条目矛盾时先并排摆给人问。改完跑 `dyna design intent check`，合格才往下。
4. **组装轻量 Figma 参考板**：核心方向拍板后，照 [drawing.md](drawing.md) 将多屏关键状态组装进无限缩放参考板 `canvas/v<N>.html`（只读意图文件文字，不照参考原图画；按用户路径用 `data-flow-to` 灰色箭头和 `data-desc` 灰字描述串起各 Frame；改已上线界面时并排放一块「现在的样子」；需要多端参考时在同一张参考板加对应端 Frame）。
5. **给人看**：照 `SKILL.md` 的「给人看」，在对话里摆内嵌 Prototype 或以 `file://` 打开最新一版参考板供人体验整体用户路径。

## 拍板收尾

人看完全局路径并明确拍板后才进入交接（不自动收敛、不替人拍板）。拍板前核对：
- `intent.md` 过 `dyna design intent check`，每条意图条目有人的原话；
- 「还没定的分叉」已清空或人明确留到开发阶段定；
- 参考板已覆盖拍板的关键状态与用户路径，并过了一遍 [drawing.md](drawing.md)「交付前自检」。

三项都过，照 [handoff.md](handoff.md) 清点「已排除」并交回轻量化「设计定稿摘要」。
