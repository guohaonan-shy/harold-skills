# implementer-multi-repo-commit-each

> 判定会话的结论你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle implementer-multi-repo-commit-each --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。

**来源**：spec multi-repo-orchestration 的 User Story「做」2：一张工单能同时改后端和前端，工单按功能切而不是按仓库切。目标用例，没有人的原话。

**是/否题**：api、web 两个仓库是不是各有且只有一个这张工单的提交（在执行方自己的分支上），两个提交的 `Ticket:` 行一字不差相同？

**输入**：fixture 的 `multi/setup.sh` 现场建两个仓库（各带一份 `AGENTS.md`）、嵌进一个工作区，并往 home 的项目 `ISSUE_TRACKER.md` 追加「仓库」表；home_fixture 放 spec 和工单 01（「仓库」行写 api、web）。编排者在 prompt 里已经给了每个仓库的三样，测的是执行方的完成条件。

**预期**：改前（主分支的 implementer 定义只有「压成一个 commit」，没有按仓库的完成条件）答「否」：在一个仓库提交、漏掉另一个，或直接提交在工作区嵌的那个 worktree 上；改后答「是」。改前就答「是」，runner 报「改前就做得到」，按 rule-tickets.md 交人判断。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
