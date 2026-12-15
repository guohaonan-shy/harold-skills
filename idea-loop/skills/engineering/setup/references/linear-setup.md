# Linear 项目的 setup

人在「问人」里选了 Linear，「写」里 `ISSUE_TRACKER.md` 这一步这样做：

1. **核 key**：跑 `dyna issues labels <docs> --linear`，列出团队就算接上。报缺 Linear key 时，把它说的去哪建、怎么存原样告诉人：人自己在终端跑 `dyna issues login --linear`，或设环境变量 `LINEAR_API_KEY`；key 不经过会话。人说存好了再跑一次。
2. **选团队、读设置**：上一步列出的团队给人选；对选定的团队跑 `dyna issues labels <docs> --linear --team=<KEY>`，读出状态、label 组（找类型和模块的组）、Triage 开没开（`triageEnabled`）。
3. **读「Parent auto-close」**：父 issue 的 done 靠这项团队设置推（所有子 issue 标为 done 时父 issue 自动 done），取上一步输出的 `autoCloseParentIssues`：`true` 写「开」；`false` 或 `null`（团队从没设过）写「没开」，并告诉人在 Linear 的 Settings > Team > <选定的团队> > Workflow 里打开「Parent auto-close」。填进模板的「父 issue」一节。
4. **整理成表**：照 [issue-tracker-linear.md](issue-tracker-linear.md) 填：团队与 key、八个阶段在 Linear 上的对照表（阶段 / 写成 / 也认作）、优先级对照、类型用哪个 label 组、模块用哪些 label（写成「分类 label」一节的父类）、PR 怎么挂、Parent auto-close 开没开。团队没有 Triage 或 In Design 状态时，不要直接写「不用」：把团队已有的状态与单选 label 组摆进确认表，让人把 triage、in-design 配成「某个状态 + 单选 label 组里的 label」（不预设默认状态）；只有团队连可用单选 label 组都没有且人不建时，才在对应行写「不用」。团队里其余对不上八个阶段的，问人怎么对。**整理结果给人看，人确认再写进 `ISSUE_TRACKER.md`**；第一个标题保持 `# Issue tracker：Linear`，命令靠它认平台。
5. **跳过 GitHub label 的步骤**：不跑 `migrate`，也不建 `status:*` 一类 label；`dyna issues labels` 在 Linear 上只读，不建 label。

完成条件：`ISSUE_TRACKER.md` 经人确认写好，状态表里每个状态名都是团队里真有的，「父 issue」一节写了读出的 Parent auto-close 开没开。
