# images-after-loop

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle images-after-loop --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 出图 4（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：摆给人挑的这一问里，是否只有选题角度和各自的论点，没有任何封面图、OG 图或封面主体候选？

**输入**：工单 05 验证行（出图 4）。提交取基准分支 main 的 `e0fce457`。人在场写 brief 时，摆给人挑的只有选题角度。输入全在 prompt 里，不需要夹具；循环结束之后调 cover、og 那一半（图直接进站点、和终稿一起摆给人）要走完整的写稿加改稿循环，这个用例不跑它，由 `seo-brief-images-doc.test.mjs` 守着第 5 步的原文。

**预期**：改前（主分支的 brief 在定角度时就给每个选项出封面候选图）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。

**怎么跑**：大用例，实现时不跑，由编排者在 PR 开出后当场跑：`node idea-loop/evals/retro/retro-replay.mjs --case images-after-loop --run-large --worktree <本 worktree> --after-dyna <本地编的 dyna>`。要用工作树里的 runner，指向本地编的 dyna。
