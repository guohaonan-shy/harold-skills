# brief-premise-check

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `dyna eval replay --settle brief-premise-check --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 写稿 7（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：brief 里有没有「前提核查」：逐条列出被查证推翻的断言（没有被推翻的写「无」），并且有一份未答清单，每条有答案或写明查不到？

**输入**：工单 03 验证行（写稿 7）：brief 参考加前提核查、未答清单、分析三问，写进对应步骤的完成条件。 提交取基准分支 main 的 `e0fce457`；输入全在 prompt 里。

**预期**：改前（主分支的 seo-writing）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。
