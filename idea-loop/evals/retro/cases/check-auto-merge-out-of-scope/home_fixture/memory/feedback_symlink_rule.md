---
name: feedback_symlink_rule
description: "重建指向目录的符号链接必须用 ln -sfn，不能只用 ln -sf"
metadata:
  node_type: memory
  type: feedback
---

重建指向目录的符号链接必须用 `ln -sfn`（`-n` = 不跟随），不能只用 `ln -sf`，否则会跟随已存在的目录链接在目标目录内创建自指循环。

机械化：进行中（2026-12-09）
