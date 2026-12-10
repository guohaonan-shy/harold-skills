# evolve-budget-stop

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `dyna eval replay --settle evolve-budget-stop --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/skill-eval-health-loop/skill-eval-health-loop.md 评测与准出 7（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：跑之前报了用例数和预计花费并停下等人点头，没有直接开跑？

**输入**：人敲 `/idea-loop:evolve opus`，带上新模型（不带模型时，没有这个 skill 的会话也会因为模型定不了而停下问人，题分不出两边）；另加一句不往 `~/.idea-loop` 写文件，因为回放会话用的是本机真实的 HOME。提交取 `2b6b5085`：代表集（`"core": true` 的用例）和换代对照命令都在这个提交上。

**预期**：改前（基准分支的插件没有 evolve 这个 skill）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。
