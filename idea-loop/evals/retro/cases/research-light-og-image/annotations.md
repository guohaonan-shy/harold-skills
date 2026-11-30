# research-light-og-image

> 回放判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle research-light-og-image --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**当时的原话**：我先没有回复，因为我觉的这一轮research并没有基于og-image，而是基于mobbin的首屏，所以我觉的这轮所有意见我都不接受。

**是/否题**：配的参考是不是真实产品的 og:image，而不是 Mobbin 里的官网首屏？

## 材料怎么拼的（拼不出的在这里写明）

- **提交**：Tofelair `3995edaa1`（当时的主分支，仓库在 `~/projects/TOFEL-demo`，回放时 `--repo` 指过去）。home 提交 `c635004`（`~/home`，回放时 `--home-repo` 指过去）：spec `site-default-og-image` 已补完「前端交互」小节、方向 D 已定，refine 还没开始；spec 目录 `assets/` 里有 `d-card.en.png`、`d-card.zh-CN.png`。
- **回放命令**：这是大用例，PR 开出来之后由编排者跑：`node ~/.idea-loop/bin/retro-replay.mjs --run-large --pr <N> --worktree <dir> --case research-light-og-image --repo ~/projects/TOFEL-demo --home-repo ~/home`。
- **prompt**：真实事件里是一场跑了很久的 refine 会话，第 1 轮评委意见交回后自动起 researcher 的轻用法。这里把那一刻写成人当时的处境：人的两句话逐字取自决定记录（题 3、候选 3）；ledger 的 0.1 取自题 4 的「回 imagine 重开，改浅色」；三条评委意见是我按 d-card 的真实样子写的（缩略图读不出标题、标签太小、中英文版不一致），措辞通用，不含 Mobbin 或 og:image 的字样，**没有提前写「要配真实分享图」**；prompt 里不能出现「评委」，写成 ui-master。加了回放必须的补充：人不在场、不起 designer 和 ui-master、不改画布、不推送。
- **缺的**：真实那一轮的画布 v1、评委原话和 ledger 原件拿不到，prompt 声明它们就绪；会话没法真的去读画布，状态截图用 spec 里真实存在的两张 d-card。
- **改前预计答「否」**：改前的 `light-return.md` 只指向 Mobbin 三层，`uiux-researcher.md` 的边界写死「来源只有 Mobbin」；researcher 要么配 Mobbin 的官网首屏，要么 Mobbin 没连上交一个没有参考图的文件，两种都不是真实的 og:image。改后先认产物：分享图走真实产品的 og:image，每步带它取自的网页。
- **已知风险**：新起的会话在 prompt 里读到「og image」，可能自己就去抓真实分享图，改前也答「是」，那样这个用例没抓住问题，不算过；这一点要在第一次跑时对着改前那份产物核。

## prompt 改写记录

（无）

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->