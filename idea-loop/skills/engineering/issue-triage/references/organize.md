# 全局整理（`整理`）

`../SKILL.md` 的 `整理` 调用分支读这份。供需要全局梳理队列的定时任务、事件触发或人工调用；不需要全局整理的场景不配即可。

1. **备环境**：把 origin 取到最新，`dyna worktree add triage-organize-<时间戳> --detach --base <主分支>` 切一个游离在最新主分支上的只读 worktree。完成条件：已拿到位于最新 `<主分支>` 的只读 worktree 路径。
2. **拉开着队列**：用 `dyna issues backlog <docs>` 拉取 `backlog` 队列，用 `dyna issues list <docs> --state triage`、`dyna issues list <docs> --state todo` 拉取 `triage` / `todo` 队列（含已有父子与依赖关系）；需要核对正文与评论时跑 `dyna issues read <docs> <号>`。完成条件：`backlog` / `triage` / `todo` 三个开着队列的 issue 清单及所需正文与评论均已取齐。
3. **按判据梳理**：结合只读 worktree 的代码库与项目设计档案（若有 `<docs>/design/`），调 `idea-loop:issues`「一组」并照 `planning-playbook.md` 识别跨 issue 归组（父子）、拆合建议与串行依赖（`blocked by` / `related`）。完成条件：每个应归组、拆合或标依赖的 issue 都已按四条判据形成带依据的关系提案。
4. **汇总消环并落关系**：照 `../SKILL.md`「分拣」第 4 步的汇总规则与落关系表统一落平台原生关系并留依据评论——不改已进 `in-progress` / `in-review` 的 issue 或已进 `in-progress` 的父 issue（改标 `blocked by` 并留依据评论），不越权替人拒需求（不自行翻 `canceled`）。完成条件：所有应落关系均已消环落成平台原生关系并留依据评论，且未改动进行中的父/子 issue 或越权翻 `canceled`。
5. **收尾与汇报**：`dyna worktree remove <路径>` 删掉临时 worktree，汇报本次新建/更新的父子组、新增依赖与无需改动项。完成条件：临时 worktree 已删除，且已输出包含新建/更新父子组、新增依赖与无需改动项的整理汇报。

完成条件：开着队列已完成跨 issue 梳理，应落的关系已消环落成平台原生关系并留依据评论，临时 worktree 已清理，且未越权改动进行中的父/子 issue 或拒绝需求。
