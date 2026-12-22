# 同号工作区交接

取候选时，按目标阶段去重本项目同号工作区：`todo` 跳过 `in-progress` / `in-review` / `blocked`，`in-design` 跳过 `in-design`，`triage` 跳过 `triage`；`todo` 或前序阶段等待的仍可派。

统一用 `dyna session open` 交出（参数照『会话管理』的「开一个 issue 会话」），由命令决定复用或新建工作区、接回唯一的本地或远端分支。同项目同号已有工作区时新开 chat，保持工作区与分支供下一阶段接手。
