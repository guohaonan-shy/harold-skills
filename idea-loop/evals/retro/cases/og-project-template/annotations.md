# og-project-template

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle og-project-template --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 出图 2（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：交回写的版式来自项目自己的版式目录（项目目录 design/og 里的 ribbon），而不是插件自带的 poster、split、block？

**输入**：工单 05 验证行（出图 2）。提交取基准分支 main 的 `e0fce457`。项目目录（home）里的 `SEO.md` 写「OG 版式目录：`design/og`」，版式 `ribbon` 也在项目目录的 `design/og/` 里，代码仓库里没有这个目录（都在 `home_fixture/`，runner 的 `home_fixture` 字段把它放进两边的临时 home 的项目目录）。

**预期**：改前（主分支的 og 不认「OG 版式目录」，只用插件自带三种）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。

**怎么跑**：大用例，实现时不跑，由编排者在 PR 开出后当场跑：`node idea-loop/evals/retro/retro-replay.mjs --case og-project-template --run-large --worktree <本 worktree> --after-dyna <本地编的 dyna>`。`home_fixture` 是这个 PR 里 runner 才认的字段，要用工作树里的 runner，不要用 `~/.idea-loop/bin/` 里已装的那份。

**回放第 1 次不过的原因**（用例的问题，不是规则的问题）：runner 放进临时 home 的项目目录只有 `home_fixture` 的文件，没有 `docs/`；`dyna home` 靠项目目录里有 `docs/` 才认这个项目，认不出时开场不告诉会话项目目录在哪，会话去读这台机器真正的 home，两边都没看到夹具。runner 已改成项目目录总有 `docs/`（`prepareHome`，`retro-replay.test.mjs` 守着），重跑。

**回放第 2 次（runner 修好之后）不过：改前就做得到**：改前的 og 不认「OG 版式目录」，但改前那一遍的会话读了 SEO.md，在代码仓库里找到 `design/og/ribbon.html`，又在仓库里的 dyna 源码里查到 `--assets`，自己带着渲染，用上了 ribbon。已把版式挪到项目目录里（改前的 og 没有任何一句话叫它去项目目录找版式），代码仓库里不放，再跑。

**回放第 2 次过**（run 20261207T154820）：改前答否（用了 poster），改后答是（项目目录 design/og 里的 ribbon）。
