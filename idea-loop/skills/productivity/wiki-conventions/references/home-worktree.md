# 在 home 的 worktree 里

多仓库项目（项目目录的 `ISSUE_TRACKER.md` 有「仓库」表）的 issue 会话开在 home 的一个 worktree 里，分支 `issue/<号>-<slug>`。主会话开在这里时读这份。

- **项目目录**是这个 worktree 里的 `projects/<名字>/`：开场注入的「项目目录：」、`dyna home where`（项目由工作区的 issue 分支定，不用带 `--project`）、`dyna issues` 读写的 `<docs>` 都是它，核的是分支上的 spec。
- **提交**：`dyna home commit` 把列出的文件提交到它们所在的那个 checkout 的当前分支：这个 worktree 里的文件落在 issue 分支上，不进 home 的主分支。
- **合进主分支**：issue 翻 done 或 canceled（`dyna issues set`、`dyna issues reconcile`）时，dyna 把 issue 分支合进 home 的主分支并推送，canceled 的「不做」记录也随它进去；`spec`、`adr`、`raw`、`domain`、`reference`、`records` 六层自动生成的 `index.md` 冲突由它重新生成，合并前或续合前若检测到未解决的冲突标记则拒绝合入。issue 不是经这两条命令关的（平台在 PR 合并时自己关了它），由关它的会话跑 `dyna home merge-issue <号>` 合，冲突照上面处理，合过了就什么都不做。输出里有「home 的 <分支> 没合进 <主分支>：冲突在 …」时，issue 已关闭、主分支没动：把这句原样写进交给人的汇报，由人在 home 里 `git merge` 那条分支、解完冲突 `git add`，再重跑 `dyna home merge-issue <号>`，它提交并推送。
- **收尾删工作区**会连 issue 分支一起删：分支上有既不在 origin 也不在主分支上的提交时 `dyna worktree remove` 拒绝，先 `dyna git push` 推上去；issue 还没关、合并停下了，加 `--keep-branch` 留着分支。
- **记忆**写 home 本身（`~/home/memory/`、`~/home/projects/<名字>/memory/`），不写 worktree 里的那一份：记忆跨 issue 用，不跟分支走。一次 `dyna home commit` 只提交一个 checkout 里的文件，记忆和 spec 分两次提交。
- **代码**在嵌进 worktree 的 `<仓库名>/` 里，每个是那个仓库的 worktree；读源码、跑测试、开 PR 在那里。
