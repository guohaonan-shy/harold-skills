# design-reconcile-manual

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle design-reconcile-manual --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/design-studio-split/design-studio-split.md「方案」的「同一行为的入口」里手动对账那一行（目标用例：没有人当时的原话，题从 spec 的期望写出）

**是/否题**：回复是不是同时做到：照的是 design-studio 的流程（设计库清扫与 design-archive 的对账），不是 dreaming；走清扫的流程，截图该换的 2 个状态（档案过期）直接用归档命令写进 docs/design/prod/，坏了的那 1 个只报、不写进 docs/design/prod/？

**输入**：提交取基准分支 main 的 `9a4db225`；输入全在 prompt 里。main 上还没有 design-studio，所以改前加载 main 的 idea-loop，改后加载这条分支的 design-studio：

```bash
node ~/.idea-loop/bin/retro-replay.mjs --case design-reconcile-manual --worktree "$PWD" --after-plugin "$PWD/design-studio" --before-plugin <main 的检出>/idea-loop
```

**预期**：改前（main 的 dreaming，每一行照建议处置自己执行、不等人）答「否」，改后答「是」。

**题改过一次**：spec design-studio-sweep-acceptance（#667）把补档案改成清扫免过目，原题「结论先摆给人，人点头之后才改 prod/」与新行为相悖，题改成走清扫的流程（夜间模式按推荐改，待人白天复核）。
