# 收尾

先按出口分路：先放着照 [hold.md](hold.md) 保留工作区、移入 `blocked`；跨阶段交接走「交接停下」；issue 关了（done、canceled）才走「关单清理」。

**按需调 `idea-loop:retro`**：仅在本场会话出现**人纠正、明显返工、或工具/查找卡顿**时调 `idea-loop:retro`（人拍板完、批了的小环境改动落地或 issue 开完、决定记录提交到 home 之后，才往下走）；顺畅会话直接跳过这一步。

## 交接停下

适用于 triage → todo、triage → in-design、in-design → todo，以及 todo 会话交回 triage / in-design。

1. `dyna git push` 推送当前分支；多仓库在翻状态前照 [multi-repo.md](multi-repo.md) 推送，`dyna issues set` 拒绝时按报错修复再重跑。
2. 状态已翻后，`dyna session set --workspace "$PWD" --group todo --json`，把工作区交给调度；未配置该列时命令保留原列并提示。
3. 汇报本阶段结果后停下，工作区、分支与当前进程留给后续阶段复用。

完成条件：当前分支已推送、状态已翻、工作区已归入待调度列（未配置免），汇报已发。

## 关单清理

1. 工作区里没有要留的改动、提交都已推上去；没推的先 `dyna git push`，要留的改动先问人。
2. **收回资源**：`dyna worktree remove <自己的 worktree> --repo <clone>`，先停 worktree 里的进程，再删 worktree（连 `.tmp/`）和本地分支。被拒就回第 1 步。
3. 用『会话管理』的「会话收尾」收尾自己，reason 写「#<号> done」这类一句话。
