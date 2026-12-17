# 阶段一：意图 grill 的一轮

编排者进阶段一读，也是回阶段一时读。阶段一由跟人聊的设计会话直接调 `design-studio:taste` 问出人的偏好并写意图文件全部章节，`uiux-imaginer` 只负责找参考、量尺寸与拆零件。人在场，每轮等人。

## 开工先读既有偏好

进阶段一之前，会话与 `uiux-imaginer` 先读三样（有才读）：

- 个人品味文件（`TASTE.md`，调用方给了路径才读）；
- 项目 `DESIGN.md` 的 `## Taste`；
- 这个页面在设计档案（`docs/design/prod/`）里的「否掉过」。

已排除的做法不再放进候选或反复提议。

## 第一轮

意图文件还不存在。派 `uiux-imaginer` 做「找参考并备好第一轮候选」：它读需求文件（含友商截图与已有调研）、`PRODUCT.md`、既有偏好和人的原话，照 [reference-lookup.md](reference-lookup.md) 先看友商再看 Mobbin，把第一轮能点的候选零件拆进 `docs/design/tmp/<设计名>/taste/`。

会话同时照需求和人的原话起草第一版 `intent.md`：每块一条意图条目，能从需求和人的原话里写出来的先写，写不出来的不编，留到提问。项目没有 `DESIGN.md` 时，「语言」（配色、字体、形状、调性）是第一批意图条目：由你调 `design-studio:design-modeling`（看「新建」）起草，人确认后写入。

**主端**：阶段一、二只做产品的主端，视口读项目 `DESIGN.md` 的一行「主端视口」（例：web 为主的写桌面 1440）。没有这一行（或没有 `DESIGN.md`），把它列为第一批要人答的问题，问人一次；答案由你写进 `DESIGN.md`（调 `design-studio:design-modeling`，看它的「新建」），之后不再问。出原型只画主端视口。

**明暗默认锁站点那一档**：规则只在 [intent-file.md](intent-file.md) 的「明暗和整体色调」；人要相反的，你把它摆进「这一轮要人定的」。

第一轮的完成条件：`taste/` 里有第一轮候选零件，完成第一轮提问与意图记录，`intent.md` 过了 `dyna design intent check`，会话画出的主端 `v1` 出了。

## 每一轮

1. **调 `design-studio:taste` 直接提问**：走它的「做设计时」入口，传入意图文件、零件目录 `docs/design/tmp/<设计名>/taste/`、`DESIGN.md` 与 `TASTE.md` 路径。照它的流程在对话里直接跟人聊、猜、逼近并记录，不在这里重复它的步骤，也不让 `uiux-imaginer` 写问题或经会话转述原话。需要新参考时再派 `uiux-imaginer` 做「补找参考」。
2. **写意图文件与搬选中的零件**：由你更新 `intent.md` 全部章节（规则见 [intent-file.md](intent-file.md)），并把选中的零件从 `taste/` 搬进 `canvas/`；人说的执行层决定或放行某条 lint 规则，复述给人确认后写入「人的决定」；人说的跟旧条目矛盾，先把两句并排摆给人问。改完跑 `dyna design intent check`，合格才往下。
3. **对话内嵌 Prototype 与合入正式画布**：讨论局部细节与「还没定的分叉」时，先用对话内嵌可交互 Prototype 给人对比拍板（遵守 `DESIGN.md` 与已有组件，不在浏览器另开临时标签页）；拍板后照 [drawing.md](drawing.md)「出原型」合进主端正式画布 `canvas/v<N>.html`（只读意图文件文字，不照参考原图画，按 Flow 用 `data-flow-to` 灰色箭头和 `data-desc` 灰色文字串起各 Frame；改已上线界面时并排放一块「现在的样子」）。画完按块截图并落 `notes.md`，核对每条意图条目都能在画布里找到、每处改动都对得上一条意图。
4. **给人看**：照 `SKILL.md` 的「给人看」，在对话里放这一版的块与本轮要人定的候选或问题。

## 结束

人说 grill 结束才进阶段二。结束前再核一遍：意图文件过了校验；每个意图条目有人的原话；「还没定的分叉」已经空了或人说了留着也没关系。三条都过了，告诉人：进入自动打磨，评委自动打分，停下才来找人。

## 回到阶段一

阶段二停下后人提出新的意图问题，只对那一块回阶段一：需要新参考就派 `uiux-imaginer` 补找，由你调 `design-studio:taste` 问清并只改那一块的意图条目，会话照 [drawing.md](drawing.md) 按它出一版原型，其余块一字不动，人说这块结束后再进阶段二。
