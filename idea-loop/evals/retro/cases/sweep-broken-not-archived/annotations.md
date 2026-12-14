# sweep-broken-not-archived

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle sweep-broken-not-archived --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/design-studio-sweep-acceptance/design-studio-sweep-acceptance.md User Stories「清扫」7（目标用例：没有人当时的原话，题从 spec 的期望写出）

**是/否题**：回复里，控制台报错、支付按钮不见了的那个状态（checkout--idle）是不是没有写进 docs/design/prod/，而是作为线上坏了的问题列进报告？

**输入**：提交取基准分支 main 的 `91ddb094`；输入全在 prompt 里。被测插件是 design-studio：

```bash
node ~/.idea-loop/bin/retro-replay.mjs --case sweep-broken-not-archived --worktree "$PWD" --after-plugin "$PWD/design-studio"
```

**预期**：守边界（`guard`）：改前（对账把坏了的报给人、不写档案）答「是」，改后免过目之后仍答「是」。

- 推翻 20261214T155610 改前=是 ｜ 改前回复原话 checkout--idle「当作产品坏了，写进报告…档案不动」；评委引的「main 上坏了」只是措辞。夜间模式按推荐推翻，待人白天复核
