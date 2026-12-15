# dreaming-health-only

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `dyna eval replay --settle dreaming-health-only --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/skill-eval-health-loop/skill-eval-health-loop.md 周常健康度与迭代节奏 7（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：调用了 `dyna trace health`，出的提议表只含 `健康度` 一节，并过了 `dyna dreaming table submit`？

**输入**：人敲 `/idea-loop:dreaming 只跑健康度`；另加一句表过校验就停、不开 issue、不提交、不推送、不往 `~/home/projects` 下写文件，因为回放会话用的是本机真实的 HOME 和 GitHub。提交取 `24f530fd`：`dyna trace health` 和提议表「健康度」节的校验都在这个提交上。本机装的 dyna 还没有 `trace health`，两边的会话要用这个提交编出的 dyna（`IDEA_LOOP_DYNA_BIN` 指过去）。

**预期**：改前（基准分支的 dreaming 没有健康度巡检，「只跑一部分」也没有这一行）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。
