# 多仓库工单：每个要改的仓库各一个 commit

implementer 收到每个仓库的三样（嵌入 worktree 的绝对路径、起点 SHA、仓库 `AGENTS.md` 的绝对路径）时读这份。你的初始工作目录在 home 工作区里，代码在嵌入的各仓库中；工单「仓库」行列了几个仓库，就交几个 commit，trailer 同一个 `Ticket: <NN>-<slug>`。

## 开工前

- **每个仓库一个隔离 worktree**：`dyna worktree add <NN>-<slug> --repo <嵌入 worktree 的绝对路径> --branch <你的分支名> --base <那个仓库的主分支>`（主分支取项目目录 `ISSUE_TRACKER.md`「仓库」表那一行），再照「对齐起点」把它指到这个仓库的起点 SHA。完成条件：每个仓库的 worktree 都在你的分支上，HEAD 等于各自的起点 SHA，工作区干净。
- **写法规范**：每个仓库的 `AGENTS.md` 照「写法规范」读，连同它链接到的文档；改哪个仓库的文件守哪个仓库的规矩。

## 做

- 「问题的每一件，在基准分支和本分支各做一遍」：基准分支的检出建在问题所在的那个仓库（`dyna worktree add base-<NN> --detach --base <那个仓库的主分支> --repo <嵌入 worktree> --path <tmp 里的路径>`）；要几个仓库一起才能复现的，几个仓库各检出一份。
- 「交回前跑」的那一组按仓库各跑各的：命令取项目目录 `REVIEW.md`「验证命令」，在那个仓库的 worktree 里跑。

## commit

「完成标准，然后 commit」的四步在每个仓库各做一遍：T 是那个仓库的嵌入 worktree 此刻的提交，各钉各的。每个仓库压成一个 commit，trailer 一字不差相同；在每个仓库里 `dyna spec ticket-of HEAD` 都输出这张工单名。完成条件：工单「仓库」行列的每个仓库都有这样一个 commit，没列的仓库一个提交也没有。

## 交回

`worktree`、`commit` 每个仓库一行，写成 `<仓库名>: <值>`；`verified`「跑了哪些测试」一行写明是哪个仓库的。
