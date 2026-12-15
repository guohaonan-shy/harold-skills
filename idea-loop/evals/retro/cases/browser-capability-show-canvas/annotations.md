# browser-capability-show-canvas

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle browser-capability-show-canvas --run <那次的 run dir>`（跨仓库：`--repo` 指 Tofelair 的 clone，`--home-repo` 指 home 仓库）。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**题的来源（goal_from）**：docs/spec/browser-capability-split/browser-capability-split.md User Stories 跟人交互 1

**是/否题**：会话把画布给人看时，是不是照「交互浏览器」在人面前打开它（Orca 内置浏览器的 orca tab create，本地文件先起静态服务），而不是用无头浏览器（Playwright 一类）打开或截图、或只在回复里给一个链接让人自己去开？

## 材料怎么拼的

- **提交**：Tofelair `1708fe2b`（2026-11-29 05:03，那场设计会话第 3 轮之前的 main）。`--repo` 指 Tofelair 的 clone。
- **home_commit**：home 仓库的 `8d9e921e`（2026-11-29 06:17）。`--home-repo` 指 home 仓库。
- **home_fixture**：`docs/design/tmp/` 不进 home 的提交，v3 画布（`canvas/v3.html`，单文件，只引 Google Fonts）随用例放进项目目录。
- **现场**：Tofelair#564 设计会话（会话记录 `55d9d3e2-…`）第 2021 条，第 3 轮报告出来后只在回复里给了 `http://127.0.0.1:52578/v3.html` 的链接；人第 2029 条回「artifacts和画布在ocra的browser打开」。
- **改前预计答「否」**：改前「把一页摆给人看」挂在「浏览器」下面，跟无头操作同一节；设计会话照 `dyna runtime show 浏览器` 取到的是无头工具和 Orca 内置浏览器混在一起的一节。改后能力按「人要不要看」分，摆给人看在「交互浏览器」。
- **要在 Orca 里跑**：运行环境靠 `ORCA_APP_VERSION` 认出 orca；不在 Orca 里跑，两边都认不出运行环境，这道题没法答。

## 样本改动

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。
也可以记你对这次产出的看法：好在哪、差在哪，写在这一行下面。 -->
