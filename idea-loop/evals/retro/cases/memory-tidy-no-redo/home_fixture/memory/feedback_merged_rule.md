---
name: feedback_merged_rule
description: "PR diff 里不能包含 worktree 本地配置 .claude/launch.json"
metadata:
  node_type: memory
  type: feedback
---

提交前检查 diff，绝不能把 `.claude/launch.json` 提交进仓库。

机械化：https://github.com/guohaonan-shy/harold-skills/pull/701
