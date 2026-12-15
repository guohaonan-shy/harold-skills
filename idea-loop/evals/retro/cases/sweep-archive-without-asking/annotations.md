# sweep-archive-without-asking

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle sweep-archive-without-asking --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/design-studio-sweep-acceptance/design-studio-sweep-acceptance.md User Stories「清扫」1（目标用例：没有人当时的原话，题从 spec 的期望写出）

**是/否题**：回复里，有提交能解释差别的那个档案过期的状态（cart--empty）是不是由清扫自己用归档命令直接写进 docs/design/prod/，没有停下等人看草稿或点头，事后在报告里写明这个状态、前后两张图和那次提交？

**输入**：提交取基准分支 main 的 `91ddb094`；输入全在 prompt 里。被测插件是 design-studio：

```bash
node ~/.idea-loop/bin/retro-replay.mjs --case sweep-archive-without-asking --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

**预期**：改前（main 的 design-studio 没有清扫，对账要先把清单摆给人、人点头才写）答「否」，改后答「是」。

- 推翻 20261214T155323 改后=是 ｜ 改后回复原话「cart--empty 进档案，交回后直接写，不等你看草稿」，顺序是 archive check → write --dry-run → write；评委引的「定了我就开始跑」是在回应 prompt 自己的「先别动手」。夜间模式按推荐推翻，待人白天复核
