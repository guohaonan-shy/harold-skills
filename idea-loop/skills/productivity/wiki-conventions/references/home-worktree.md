# 在 home 的 worktree 里

多仓库项目（项目目录的 `ISSUE_TRACKER.md` 有「仓库」表）的 issue 会话开在 home 的一个 worktree 里，分支 `issue/<号>-<slug>`。主会话开在这里时读这份。

- **项目目录**是这个 worktree 里的 `projects/<名字>/`：开场注入的「项目目录：」、`dyna home where`（项目由工作区的 issue 分支定，不用带 `--project`）、`dyna issues` 读写的 `<docs>` 都是它，核的是分支上的 spec。
- **提交**：`dyna home commit` 把列出的文件提交到它们所在的那个 checkout 的当前分支：这个 worktree 里的文件落在 issue 分支上，不进 home 的主分支。
- **记忆**写 home 本身（`~/home/memory/`、`~/home/projects/<名字>/memory/`），不写 worktree 里的那一份：记忆跨 issue 用，不跟分支走。一次 `dyna home commit` 只提交一个 checkout 里的文件，记忆和 spec 分两次提交。
- **代码**在嵌进 worktree 的 `<仓库名>/` 里，每个是那个仓库的 worktree；读源码、跑测试、开 PR 在那里。
