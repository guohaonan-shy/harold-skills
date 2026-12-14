# 开一个 issue

流程里顺手发现、这次不做的事（不影响本次改动的存量问题、review 里人批了「开 issue」的、对账发现的产品缺陷），开 issue 只走 `dyna issues new`，它先校验正文五个必填节、再查重（同标题开着的 issue 已有就拒绝并报号）：

1. **bug 先复现**：开之前调 `idea-loop:verify` 复现它；证据落在它场景表「不算数的」一栏里的，算复现不出。复现不出的不开，在手上的汇报或交回里记成已知限制（一句：什么条件下可能出、为什么没开）。人要求开的照开，不拦。
2. 照 SKILL.md「正文」的格式把正文写进一个文件，写给一个没有上下文的人看，包括几周后的自己和人。
3. `dyna issues new <docs> <标题> <正文文件>`，默认开成 backlog，输出新 issue 的号。人在当前会话里明说了「做」的，加 `--state=todo --priority=<P0|P1|P2|P3>`（问人优先级）；分类用 `--kind=…`、`--type=…`。已有同一个问题的，用那一条，写「已有 #N」。
4. 判断是 P0 的，开成 backlog 后调 `/idea-loop:issue-triage P0 <号>`，当场复现。
5. 正文被拒（缺节、节为空）就补上再开；开不成的，记下原因交给人。完成条件：拿到新 issue 的号，或「已有 #N」，或写明开不成的原因（含复现不出、记成已知限制的 bug）。

Linear 项目没有 `dyna issues new`：`dyna issues body` 校验正文，再照 [linear.md](linear.md) 的「开 issue」用 MCP 开。
