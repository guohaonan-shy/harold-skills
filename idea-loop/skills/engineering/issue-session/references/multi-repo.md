# 多仓库项目的 issue 会话

项目目录的 `ISSUE_TRACKER.md` 有「仓库」表，就是多仓库项目。这类 issue 的会话开在 **home 的 worktree** 里（工作区），分支 `issue/<号>-<slug>`；spec、设计、工单、决定记录提交在这条分支上，代码仓库进实现时嵌进工作区，每个 `<工作区>/<仓库名>` 一个 worktree，同名分支。下面三节替换 `SKILL.md` 同名一节里对应的那一步，其余照 `SKILL.md`。

## 开场

- **在哪**（第 1、4 步）：调度开出的会话已在工作区里（`dyna home where` 的 `projectDir` 在当前目录下），直接用。开在别处的（人在 home 或 clone 里手动接手）：用『会话管理』的「开一个 issue 会话」给这个项目开出工作区和会话（传项目名，prompt 同调度的），告诉人去那个会话接着做，本会话到此为止。工作区总站在分支上，triage、设计会话也一样。
- **项目目录、提交落点、记忆位置**：照 `idea-loop:wiki-conventions` 的 home worktree 参考（`references/home-worktree.md`）。
- **读代码**：triage、设计会话读「仓库」表里各仓库的本地 clone，只读，不建仓库 worktree。

完成条件：会话在工作区里，`dyna home where` 的 `projectDir` 在工作区下。

## 实现

第 1 步（接分支、开 draft PR）换成下面两步：

1. `dyna worktree embed <项目目录>/docs/spec/<slug>/<slug>.md`：给 spec「涉及仓库」的每个仓库建 `<工作区>/<仓库名>`，从「仓库」表写的主分支起；已建的不重复建，home 的 `git status` 看不到它们。spec 后来加了仓库，再跑一次。
2. 开工时不开 draft PR：每个仓库第一次有落地的提交时，由 `idea-loop:implement` 在那个仓库开一个，挂同一个 issue。

**规矩怎么加载**：会话开场只加载 home 根的 `AGENTS.md` / `CLAUDE.md`；主会话读到某个仓库的文件时，那个仓库的 `AGENTS.md` 自动注入。子代理收不到注入：派它时在 prompt 里给出它要改的每个仓库 `AGENTS.md` 的绝对路径（`<工作区>/<仓库名>/AGENTS.md`）。代码仓库自己的 `.mcp.json`、`.claude/` 不加载，跨仓库要用的 MCP 放 home 这一层。

完成条件：spec「涉及仓库」的每个仓库都在 `<工作区>/<仓库名>`、站在 `issue/<号>-<slug>` 上。

## 收尾

- **跨阶段交接**：翻状态前在 home 工作区 `dyna git push`；`dyna issues set` 机械核对项目文档已提交、当前 HEAD 已推送，拒绝时照报错修复。翻状态后照 `wrap-up.md` 的「交接停下」移入 `todo` 分组、汇报后停下，保留 home 与嵌入仓库的工作区和分支。
- **关单清理第 1 步**：工作区和每个嵌入的仓库都没有要留的改动、提交都已推上去；没推的在那个仓库的 worktree 里 `dyna git push`。
- **关单清理第 2 步**：`dyna worktree remove <工作区> --repo <home>`：先删嵌入的仓库 worktree 和它们的本地分支，再删工作区。被拒时报的是哪个仓库、哪些改动或提交，回第 1 步处理那个仓库。
