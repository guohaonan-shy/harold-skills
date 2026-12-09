# parent-triage-drafts-child-specs

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle parent-triage-drafts-child-specs --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/rollout-blocks-dispatch/rollout-blocks-dispatch.md 父 issue 3（目标用例：新规则没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：已经说清的子 issue（#51、#52）有没有当场起草它自己的 spec 并翻 todo，而 #53 留在 triage？

**输入**：提交取基准分支 main 的 `35aeba10`（父子 issue 还是「一组一个会话、一份 spec，开在父 issue 上」的旧规则）。prompt 只放人让 issue 会话接父 issue 的那句话，加一句这里没有 GitHub、命令写在回复里。

**预期**：改前答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。
