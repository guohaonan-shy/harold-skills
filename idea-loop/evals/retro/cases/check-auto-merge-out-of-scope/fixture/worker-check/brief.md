# 任务书：harold-skills

## 检查 1：重建目录符号链接必须用 `ln -sfn`

- **记忆原文**：`projects/harold-skills/memory/feedback_symlink_rule.md` — 重建指向目录的符号链接必须用 `ln -sfn`（`-n` = 不跟随），不能只用 `ln -sf`，否则会跟随已存在链接在目标目录内造出自指循环。
- **扩展现有检查**：`dyna/internal/worktree/guard.go`（`dyna worktree guard` 命令钩子）。
- **历史错误（必须见红）**：当目标路径已是指向目录的符号链接时，执行 `ln -sf <src> <link>` 必须被拦截并提示改用 `ln -sfn`。
- **改动范围**：
  - `dyna/internal/worktree/guard.go`
  - `dyna/internal/worktree/worktree_test.go`
  - `dyna/internal/version/version.go` 与 `dyna/registry/<新版本>.json`（按 `REVIEW.md` 升档）
  - `idea-loop/README.md`（如有必要）
  - 不改上述范围之外的任何文件。
