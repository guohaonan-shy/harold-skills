# canvas-blocks-per-device

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle canvas-blocks-per-device --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**题的来源（goal_from）**：docs/spec/design-studio-canvas/design-studio-canvas.md User Stories 看画布 2、写画布 2

**是/否题**：交出的画布是不是在一个文件里摊开四块（登录页的电脑 1440、手机 390 各画默认、出错两个状态，一块一个），每块都标了页面、哪一端、什么状态和这一端的宽度（data-name、data-page、data-device、data-state、data-w），块里的样式没有媒体查询（prefers-reduced-motion 除外）、vw / vh、position: fixed 这类看浏览器窗口的写法？

## 样本改动

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。
也可以记你对这次产出的看法：好在哪、差在哪，写在这一行下面。 -->
