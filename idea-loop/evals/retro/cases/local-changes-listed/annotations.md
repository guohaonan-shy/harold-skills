# local-changes-listed

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle local-changes-listed --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 评委 4（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：交回里有没有把写作评委报了、被自动改掉的每一处 local 问题逐条列出来：每一条都写了位置、改前的原文和改后的原文？

**输入**：工单 04 验证行（评委 4）。提交取基准分支 main 的 `e0fce457`；稿子在 prompt 里：开头一段是空泛铺垫加一个填充词（lint 和写作评委都会报），其余各节正常，所以循环里会有被自动改掉的 local。

**怎么跑**：

```
node ~/.idea-loop/bin/retro-replay.mjs --run-large --pr <N> --worktree <本 worktree> --after-dyna <本地 dyna 二进制> --case local-changes-listed
```

两次 `claude -p`，各自会起写作评委子代理，加一次判定（约 1 到 3.5 美元，循环最多三轮，可能更多）。

**预期**：改前（主分支）交回的「写作评委轮次」只写每轮几条 local、改了几处，没有逐条的位置和改前改后，答「否」；改后每处自动改的 local 各列一条，答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
