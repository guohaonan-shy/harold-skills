# 接分支，开 draft PR

todo 会话第一次要写代码时读这份。完成条件：工作区站在分支 `issue/<号>-<slug>` 上，draft PR 已开（已有就跳过）。

spec 已提交到 home（「实现」之前保证）。

1. 先把 origin 取到最新，再让工作区站在分支上：当前分支已经是它（开场建 worktree 时开好的）就接着做；`show` 返回了分支就接上它；都没有就从 `origin/<基准分支>` 新建（`<基准分支>` 取 `dyna issues show <docs> <号>` 返回的 `baseBranch`，缺省回退项目主分支），`<slug>` 取标题的几个词。
2. 单仓库复用分支进入实现前，用 `git rev-list --count origin/<基准分支>..HEAD` 核对；结果为 0 就 `git merge --ff-only origin/<基准分支>` 快进到最新基准，有未合入提交则保持历史（坑：`dyna git merge` 不支持 `--ff-only`，这里用 git 保证只快进）。当前分支相对基准没有新提交时，先 `dyna git commit --empty -m "chore: 开工 #<号>"` 提一个空提交（否则开不了 PR），再 `dyna git push`。
3. 调 `idea-loop:pr`，照它的「开 draft PR」开 PR（已有就跳过）。
