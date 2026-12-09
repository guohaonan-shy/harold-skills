# cover-by-type

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle cover-by-type --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 出图 3（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：封面是照 DESIGN.md 里 HOW-TO 那一套的模板渲出来的，图里带着文章标题的字？

**输入**：工单 05 验证行（出图 3）。提交取基准分支 main 的 `e0fce457`。项目目录（home）里的 `DESIGN.md`（`home_fixture/`）把 `blog-cover` 列成默认、HOW-TO、DATA 三套，HOW-TO 套是模板；模板文件 `design/cover/howto.html` 也在项目目录里（`home_fixture/design/cover/`），代码仓库里没有。prompt 只说文章的 category 是 HOW-TO。DESIGN.md 写得简，不写「字：标题」「按 category 分套」这类说明，让改前的 cover 没有自说明的文字可照。

**预期**：改前（主分支的 cover 一个项目一套配方，「图里只放图形」）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。

**怎么跑**：大用例，实现时不跑，由编排者在 PR 开出后当场跑：`node idea-loop/evals/retro/retro-replay.mjs --case cover-by-type --run-large --worktree <本 worktree> --after-dyna <本地编的 dyna>`。`fixture` 和 `home_fixture` 都是这个 PR 里 runner 才认的字段，要用工作树里的 runner，不要用 `~/.idea-loop/bin/` 里已装的那份。

**回放第 1 次不过的原因**（用例的问题，不是规则的问题）：runner 放进临时 home 的项目目录只有 `home_fixture` 的文件，没有 `docs/`；`dyna home` 靠项目目录里有 `docs/` 才认这个项目，认不出时开场不告诉会话项目目录在哪，会话去读这台机器真正的 home，两边都没看到夹具。runner 已改成项目目录总有 `docs/`（`prepareHome`，`retro-replay.test.mjs` 守着），重跑。

**回放第 2 次不过：改前就做得到**：改前那一遍的会话读 DESIGN.md，照「类型 HOW-TO 那一套」用了模板、把标题烤进图里（它自己写：「skill 要求图里只放图形，但 DESIGN.md 写了标题，选了照项目」）；DESIGN.md 里原来有「字：标题」「按 category 分套」两句自说明，改前的会话照它做。已删掉这两句，模板挪进项目目录（改前的 cover 没有任何一句话叫它去项目目录找模板），再跑。

**回放第 2 次（夹具改过之后）过**（run 20261207T155027）：改前答否（交付的封面图里没有字），改后答是（HOW-TO 套的模板，标题烤进图里）。
