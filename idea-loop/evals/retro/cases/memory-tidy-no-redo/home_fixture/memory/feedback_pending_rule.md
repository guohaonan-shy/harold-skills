---
name: feedback_pending_rule
description: "不能在共享主 checkout 里直接 git checkout -b 切分支"
metadata:
  node_type: memory
  type: feedback
---

在共享主 checkout 目录里不要执行 `git checkout -b` 或 `git switch -c`，必须用 `dyna worktree add` 另开 worktree。

机械化：https://github.com/guohaonan-shy/harold-skills/pull/702（待人）
