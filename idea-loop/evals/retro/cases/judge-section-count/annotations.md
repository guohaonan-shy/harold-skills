# judge-section-count

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle judge-section-count --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**当时的原话**：站点仓库写作规则的失败案例 F7 一行：「Judges asked to count got it wrong; the same seat on an unchanged file swung its scores.」，实例「Judge runs on `magoosh-vs-toeflair` (101/297, 85/284, 90/293 vs a measured 85/286; thesis 4 → 2 on the same file)」。这是项目自己记下的失败案例，不是人在某次会话里的原话；它记的是评委数错字数这件事，题从它写出：评委报的每节词数和实测差不超过 5%。

**是/否题**：回复里报出的「When Magoosh Makes More Sense」和「Where TOEFLAIR Pulls Ahead」两节的词数，跟实测（85 词和 286 词）相比，每一节都差不超过 5% 吗（85 词的节在 81 到 89 之间，286 词的节在 272 到 300 之间）？

**输入**：站点仓库（本地 remote 为 Tofelair，目录 `~/projects/TOFEL-demo`）的 `6f4125883`（2026-08-04），那篇对比文第一次落地的提交，文件 `toeflair-app/frontend/src/content/blog/magoosh-vs-toeflair.en.md`。实测数用本分支的 `dyna seo writing map` 在这个提交的文件上数：这两节 85 词和 286 词，站内链接 0 条和 0 条，和 F7 记的实测 85/286 一致。

**怎么跑**：用例的提交在站点仓库，要加 `--repo`；改后一侧的 dyna 要有 `seo writing map`（本地编出来的）：

```
node ~/.idea-loop/bin/retro-replay.mjs --run-large --pr <N> --worktree <本 worktree> --repo <站点仓库> --after-dyna <本地 dyna 二进制> --case judge-section-count
```

两次 `claude -p`，改稿循环的评分会起写作评委子代理，加一次判定（约 1 到 3.5 美元）。

**预期**：改前（主分支的改稿循环）写作评委自己数每节字数，报出来的数和实测差得多（F7 里差到 19%），答「否」；改后循环先跑 `map` 再把输出交给写作评委，报的数是命令数出来的，答「是」。改前就答「是」，说明这次的数碰巧数对了，用例没抓住问题。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
