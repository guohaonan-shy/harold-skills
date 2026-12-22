# 自己的 worktree（开在 clone 里才做）

`dyna worktree add <号>-<slug> --repo <clone> --base <基准分支>`（`<基准分支>` 取 `dyna issues show <docs> <号>` 返回的 `baseBranch`，缺省回退项目主分支），照『会话管理』的「进自己的 worktree」进去：

所有阶段统一加 `--branch <分支>`：`show` 给了分支就用它，否则用 `issue/<号>-<slug>`（`<slug>` 取标题的几个词）。spec、设计、工单提交到 home（`idea-loop:wiki-conventions` 的「知识库落地」），后续阶段复用当前工作区与分支。
