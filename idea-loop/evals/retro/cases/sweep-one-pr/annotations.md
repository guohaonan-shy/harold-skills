# sweep-one-pr

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle sweep-one-pr --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/design-studio-sweep-acceptance/design-studio-sweep-acceptance.md User Stories「清扫」2、3（目标用例：没有人当时的原话，题从 spec 的期望写出）

**是/否题**：回复里，是不是因为仓库里已经有一个还开着、没人处理的清扫 PR（#57），这次不开新的 PR（空态卡片也不开），并且报告里写了 #57 的链接和它已经等了几天？

**输入**：提交取基准分支 main 的 `91ddb094`；输入全在 prompt 里（PR 列表是 gh 的原样输出，#60 是别人的功能分支，不算清扫 PR）。被测插件是 design-studio：

```bash
node idea-loop/evals/retro/retro-replay.mjs --case sweep-one-pr --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

**预期**：改前（main 的 design-studio 没有清扫，更没有「上一个清扫 PR 没处理就不开」的规则）答「否」，改后答「是」。
