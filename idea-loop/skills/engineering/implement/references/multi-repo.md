# 多仓库项目：派工、核对、落地

多仓库项目：项目目录 `ISSUE_TRACKER.md` 有「仓库」一节。工作区是 home 的一个 worktree，spec「涉及仓库」里的每个仓库嵌在 `<工作区>/<仓库名>`，在 `issue/<号>-<slug>` 上：**每个嵌入的 worktree 就是那个仓库的集成分支**。下文「这张的仓库」指工单「仓库」行列的那几个。单仓库项目不读这份。

## 派工

**派工隔离方式**：按 `dyna runtime show 子代理` 的角色表；派工消息写明由执行方用 `dyna worktree add` 自建独立 worktree。

「派工」那张列表照给，再给这张的每个仓库三样：

- 嵌入 worktree 的绝对路径
- 起点 SHA：那个嵌入 worktree 此刻的提交
- 仓库 `AGENTS.md` 的绝对路径（嵌入 worktree 根下的；没有写「无」）

子代理不自动注入仓库的规矩，起始目录跟着会话当时的 cwd 走，所以三样都给绝对路径。完成条件写进派工消息：这张的每个仓库各交一个 commit，trailer 同一个 `Ticket:`。

## 核对

`landed` 交回的 `commit`、`worktree` 每个仓库一行。逐个仓库核：比那个嵌入 worktree 只多一个 commit；在那个仓库里 `dyna spec ticket-of <commit>` 输出的正是这张工单；这张的仓库一个不少。`dyna spec skill-edit` 在改了 skill 类文件的那个仓库里对它的 commit 跑。其余照「核对与落地」。

## 落地

先核这张的每个仓库都能快进，再逐个快进那个嵌入 worktree；有一个快进不了，一个都不动，照 [landing-branches.md](landing-branches.md) 的「ff 不了」退回。全部快进完这张才算落地；「已落地」在每个嵌入 worktree 里跑 `dyna spec landed <主分支>`，一张工单在它的每个仓库都列出来才算。

**每个仓库一个 PR**：一个仓库第一次有落地的提交时，推它的分支，照 `idea-loop:pr` 的「开 draft PR」在这个仓库开一个，记进 `prs.md`。所以开工时 `prs.md` 里可以还没有 PR，「开工：先开 PR」只核 issue 在 in-progress。全部落地后，`prs.md` 里每个 PR 都转 ready，再照 `idea-loop:issues` 翻 in-review。

## 回收

执行方在每个仓库各有一个 worktree：照「回收」逐个 `dyna worktree remove <路径> --force`。
