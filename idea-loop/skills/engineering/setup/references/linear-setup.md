# Linear 项目的 setup

人在「问人」里选了 Linear，「写」里 `ISSUE_TRACKER.md` 这一步这样做：

1. **连 MCP**：用『调用 MCP』能力调 `list_teams`，能调就算连上。没连上，用『装与设置』能力告诉人怎么接 Linear（MCP 地址 `https://mcp.linear.app/mcp`，做法照『装与设置』（`dyna runtime show 装与设置`））。人连好再往下。
2. **选团队、读设置**：`list_teams` 列团队给人选；对选定的团队读 `list_issue_statuses`（状态）、`get_team`（Triage 开没开）、`list_issue_labels`（`includeGroups: true`，找类型和模块的 label 组）。
3. **核「Parent auto-close」**：父 issue 的 done 靠这项团队设置推（所有子 issue 标为 done 时父 issue 自动 done），MCP 读不到它。用『向人提问』问人，选项「开了」「没开」，题干写明在哪看：Linear 的 Settings > Team > <选定的团队> > Workflow 里的「Parent auto-close」。选「没开」，告诉人就在那里打开。人选的（开 / 没开）填进模板的「父 issue」一节。
4. **整理成表**：照 [issue-tracker-linear.md](issue-tracker-linear.md) 填：团队与 key、八个阶段在 Linear 上的对照表（阶段 / 写成 / 也认作）、优先级对照、类型用哪个 label 组、模块用哪些 label（写成「分类 label」一节的父类）、PR 怎么挂、Parent auto-close 开没开。团队没有 Triage 或 In Design 状态时，不要直接写「不用」：把团队已有的状态与单选 label 组摆进确认表，让人把 triage、in-design 配成「某个状态 + 单选 label 组里的 label」（不预设默认状态）；只有团队连可用单选 label 组都没有且人不建时，才在对应行写「不用」。团队里其余对不上八个阶段的，问人怎么对。**整理结果给人看，人确认再写进 `ISSUE_TRACKER.md`**；第一个标题保持 `# Issue tracker：Linear`，命令靠它认平台。
5. **跳过 GitHub label 的步骤**：不跑 `dyna issues labels`、`migrate`，也不建 `status:*` 一类 label。

完成条件：`ISSUE_TRACKER.md` 经人确认写好，状态表里每个状态名都是团队里真有的，「父 issue」一节写了人答的 Parent auto-close 开没开。
