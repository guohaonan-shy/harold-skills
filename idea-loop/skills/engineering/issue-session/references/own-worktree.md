# 自己的 worktree（开在 clone 里才做）

`dyna worktree add <号>-<slug> --repo <clone> --base <基准分支>`（`<基准分支>` 取 `dyna issues show <docs> <号>` 返回的 `baseBranch`，缺省回退项目主分支），照『会话管理』的「进自己的 worktree」进去：

- **triage 会话、设计会话**：不切分支（加 `--detach`）；spec、设计、工单提交到 home（`idea-loop:wiki-conventions` 的「知识库落地」）。
- **todo 会话**：`show` 给了分支加 `--branch <它>`。
