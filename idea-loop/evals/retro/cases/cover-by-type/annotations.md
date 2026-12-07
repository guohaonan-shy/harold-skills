# cover-by-type

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle cover-by-type --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 出图 3（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：封面是照 DESIGN.md 里 HOW-TO 那一套的模板渲出来的，图里带着文章标题的字？

**输入**：工单 05 验证行（出图 3）。提交取基准分支 main 的 `e0fce457`。项目目录（home）里的 `DESIGN.md`（`home_fixture/`）把 `blog-cover` 分成默认、HOW-TO、DATA 三套，HOW-TO 套是模板、带标题；代码仓库里 `design/cover/howto.html`（`fixture/`）是它的模板文件。prompt 只说文章的 category 是 HOW-TO。DESIGN.md 放在项目目录里，改前也找得到，改前改后的差别就只在分套和模板可带字。

**预期**：改前（主分支的 cover 一个项目一套配方，「图里只放图形」）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。

**怎么跑**：大用例，实现时不跑，由编排者在 PR 开出后当场跑：`node idea-loop/evals/retro/retro-replay.mjs --case cover-by-type --run-large --worktree <本 worktree> --after-dyna <本地编的 dyna>`。`fixture` 和 `home_fixture` 都是这个 PR 里 runner 才认的字段，要用工作树里的 runner，不要用 `~/.idea-loop/bin/` 里已装的那份。
