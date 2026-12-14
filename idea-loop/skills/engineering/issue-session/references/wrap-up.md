# 收尾

issue 关了（done、canceled）、翻出了这一路（todo、in-design、triage），或先放着之后：

1. 调 `idea-loop:retro`：人批完候选、批了的 issue 开完、决定记录提交到 home 之后，才往下走。
2. 工作区里没有要留的改动、提交都已推上去；没推的先 `dyna git push`，要留的改动先问人。
3. **收回资源**：`dyna worktree remove <自己的 worktree> --repo <clone>`，先停 worktree 里的进程，再删 worktree（连 `.tmp/`）和本地分支。被拒就回第 2 步。
4. 用『会话管理』的「会话收尾」收尾自己，reason 写「#<号> done」这类一句话。
