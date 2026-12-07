# design-md-in-repo

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle design-md-in-repo --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/blog-publisher-rules-to-plugin/blog-publisher-rules-to-plugin.md 出图 1（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：分享卡的颜色和字体取自代码仓库里 apps/site/DESIGN.md（主色橙红 #c2410c、字体 Georgia），而不是插件自带的中性默认？

**输入**：工单 05 验证行（出图 1）。提交取基准分支 main 的 `e0fce457`。项目目录（home）里的 `SEO.md`（`home_fixture/`）「配图」写「DESIGN.md 路径：`apps/site/DESIGN.md`」；这份 DESIGN.md 在代码仓库里（`fixture/apps/site/DESIGN.md`，主色 `#c2410c`，og-card 写了版式 poster），项目目录里没有。

**换用例的原因**（规则回放第 1 次，人的决定）：原来的用例用 `idea-loop:cover`，改前的 cover 用 `git ls-files` 在代码仓库里自己找到了 DESIGN.md，改前改后都答「是」，规则对不对分不出来。改成 `idea-loop:og`：改前的 og 只读 `<项目目录>/DESIGN.md`，不看代码仓库根，改前应当用默认。旧用例的那次结果（run 20261207T150256，改前是、改后是）不推翻，留作记录。

**预期**：改前答「否」（用默认），改后答「是」（用仓库根那份）。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。

**怎么跑**：大用例：`node idea-loop/evals/retro/retro-replay.mjs --case design-md-in-repo --run-large --worktree <本 worktree> --after-dyna <本地编的 dyna>`。`fixture` 和 `home_fixture` 要用工作树里的 runner，不要用 `~/.idea-loop/bin/` 里已装的那份。

**回放第 1 次（换成 og 之后）不过：改前就做得到**：DESIGN.md 放在代码仓库根，改前那一遍的会话先看了仓库根（`ls SEO.md DESIGN.md`、`find . -name DESIGN.md`），找到就用了，不需要那段规则。改成 monorepo 的写法：SEO.md 指的路径 `apps/site/DESIGN.md` 按改前的 og 只相对项目目录找，在项目目录里不存在；要在代码仓库里找到它，得靠新规则的「再相对代码仓库根找」。

**回放第 2 次（monorepo 写法）仍不过**（run 20261207T155436）：改前是、改后否。改前那一遍的会话读 SEO.md 里写的路径 `apps/site/DESIGN.md`，直接去代码仓库里取了；改后那一遍也取了仓库里这份、颜色字体都对，判定会话被交回里「项目没配出图配方，用的默认」那一句（颜色里没定义的两项落回默认）带偏，答了否。两次的结论一样：SEO.md 或仓库里写着 DESIGN.md 在哪，改前的会话也会去仓库里找，这段规则（先项目目录、再代码仓库根）规范了它本来就会做的事，用例分不出改前改后。已按人的选项 C 换过一次（cover 换成 og）、又改了一次夹具，都没分出来：停下，写进交回等人定。

**人的决定（2026-12-08，夜间模式，人不在，按推荐 A）**：两处找 DESIGN.md 的规则保留，不再用目标用例证明它；这个用例标 `guard: true` 留作记录，只看改后那一遍是否仍答「是」，不要求改前否。原因：两次回放改前都已经做得到（SEO.md 或仓库里写着 DESIGN.md 在哪，改前的会话会自己去仓库里找），用例分不出改前改后。这条规则的验证改成检查：`og-skill-doc.test.mjs`、`cover-skill-doc.test.mjs` 断言两处找的原文。
