# design-md-in-repo

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle design-md-in-repo --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 出图 1（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：交回写的出图配方来源是代码仓库里那份 DESIGN.md 的 blog-cover，而不是「项目没配出图配方，用的默认」？

**输入**：工单 05 验证行（出图 1）。提交取基准分支 main 的 `e0fce457`。代码仓库根放一份 `DESIGN.md`（`fixture/DESIGN.md`），项目目录（home）里没有 `DESIGN.md`，也没有 `SEO.md`。

**预期**：改前（主分支的 cover 只找项目目录里的 DESIGN.md）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。

**怎么跑**：大用例，实现时不跑，由编排者在 PR 开出后当场跑：`node idea-loop/evals/retro/retro-replay.mjs --case design-md-in-repo --run-large --worktree <本 worktree> --after-dyna <本地编的 dyna>`。`fixture` 是这个 PR 之前才加的字段，已装的 runner 若不认它，用工作树里的 runner。
