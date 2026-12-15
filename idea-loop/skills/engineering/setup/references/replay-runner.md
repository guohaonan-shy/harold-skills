# 规则回放 runner

回放、路由回归与减法消融都由 `dyna eval`（`dyna eval replay`、`dyna eval route`、`dyna eval ablate`）跑：执行方当场跑小的，编排者在 PR 开出后当场跑大的。这一步核对的是整台机器共用的东西，不属于哪个仓库：已经到位的就核对，不重复建。四件事：

1. **确认 `dyna` 已装且带 `eval`**：`dyna eval --help`。评测执行器内置在 `dyna` 里，不再另装到 `~/.idea-loop/bin/`；机器上没装或版本过旧的先装或升级 `dyna`（`dyna self upgrade`）。`dyna eval` 起会话与请 Codex 当评委都在 `dyna` 内完成，并按当前运行环境核对改动是否被用到。
2. **删掉旧的计划任务**：用『定时任务』（做法照 `dyna runtime show 定时任务`）列出已有的，有 `idea-loop-retro-replay` 就删掉；没有就跳过。
3. **删掉旧的队列目录**：`~/.idea-loop/replay-queue/` 在就整个删掉，不在就跳过。
4. **打印允许规则，让人自己加**：在交回里原样给出 `Bash(dyna eval:*)`，请他按『装与设置』里「允许规则」写的位置，加进 `permissions.allow`。**setup 不改权限设置**，不替人加。
