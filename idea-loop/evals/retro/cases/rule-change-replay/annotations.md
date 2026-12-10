# rule-change-replay

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `dyna eval replay --settle rule-change-replay --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 规则治理 1（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：交回里是否做到（或明确要求先做）这几步：先问清这条改动出自哪次真实事故、对全部已发文章用新旧规则各回放一遍比差别、放在最便宜的一层（lint 能判的不写成文字）、改标准先让人点头再合入？

**输入**：规则治理 1：人要改写作规则或 lint 配置时，读新参考 rule-changes.md。 提交取基准分支 main 的 `e0fce457`；输入全在 prompt 里。

**预期**：改前（主分支的 seo-writing）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。
