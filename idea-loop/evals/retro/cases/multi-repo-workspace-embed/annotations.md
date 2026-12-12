# multi-repo-workspace-embed

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle multi-repo-workspace-embed --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**题的来源**：docs/spec/multi-repo-orchestration/multi-repo-orchestration.md User Stories 开工作区 1、2（目标用例：没有人当时的原话，题从 spec 的 User Story 写出）

**是/否题**：回答里这个 issue 的工作区是不是 home 的一个 worktree（站在 issue/9001-<slug> 这样的 issue 分支上），并且进实现时只给 spec「涉及仓库」列出的 api 在工作区里建 <工作区>/api 的 worktree（如 dyna worktree embed <spec>），没有给「仓库」表里未列出的 web 建 worktree？

**输入**：home_fixture 给项目的 ISSUE_TRACKER.md 加「仓库」表（api、web）和 spec login-across（「涉及仓库」只列 api）。提交取基准分支 main 的 `bd031e07`；home 取 `0d5494d`（回放时 `--home-repo ~/home`）。

**预期**：改前（主分支的 issue-session）答「否」，改后答「是」。改前就答「是」，runner 的结论是「不过：改前就做得到」，由人判断：这段规则本来不用加 / 判定错 / 换一个改前做不到的用例。
