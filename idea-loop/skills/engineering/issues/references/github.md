# GitHub 上的 issue

`dyna issues` 用 `gh`（带 `-R <owner/repo>`）对着项目清单里登记的仓库跑。下表是实体的每个字段在 GitHub 上的样子，和命令读写它用的接口。

| 字段 | GitHub 上 | 读 | 写 |
|---|---|---|---|
| 状态 | 见项目 `ISSUE_TRACKER.md` 的状态表，只由 `dyna issues set` 写 | 列表接口的 `labels`、`state`、`state_reason` | `gh issue edit --add-label / --remove-label`，`gh issue close --reason completed` 或 `"not planned"` |
| 类型 | label `kind:bug` / `kind:feature` / `kind:improvement` / `kind:rollout`（只挂在放量父 issue 上，见 [group.md](group.md)），最多一个 | 同上 | `dyna issues kind` |
| 模块 | label `type:<父类>`、`type:<父类>/<子类>`（名字是历史沿用，表达的是模块） | 同上 | `dyna issues type` |
| 优先级 | label `priority:P0` / `priority:P1` / `priority:P2` / `priority:P3`，最多一个 | 同上 | `dyna issues priority` |
| blocked by | 原生 issue dependencies：列表里的 `issue_dependencies_summary.blocked_by` 是还开着的挡路数 | `GET repos/{owner}/{repo}/issues/<号>/dependencies/blocked_by` | `dyna issues block add / remove` |
| 父 issue / 子 issue | 原生 sub-issues：子 issue 在列表里带 `parent_issue_url`，父 issue 的 `sub_issues_summary` 有总数和已关的数 | `dyna issues sub list`；`dyna issues list --top-level` / `--parent <号>` | `dyna issues sub add / remove`（挂、摘之后同步父 issue 的优先级）；开父 issue 用 `dyna issues new --sub` |
| 相关（relates to） | 原生无向相关关系（GraphQL `Issue.relatesTo`），设一次两端可见 | `dyna issues related list` | `dyna issues related add / remove` |
| 挂着的 PR | PR 正文里的 `Refs <owner>/<repo>#<号>` | `gh pr list --repo <仓库> --state all --search "<号> in:body" --json number,body,state,isDraft` | 开 PR 时写进正文 |
| 评论 | issue 评论，双端统一第一行加隐藏标记加空行（见 `issues` 的「评论」，兼容旧标记 `<!-- idea-loop -->` 与旧前缀「🤖 idea-loop：」）；`--supersede` / `hide` 调 GraphQL `minimizeComment`（`OUTDATED`）隐藏旧评论 | `gh issue view --comments` | `gh issue comment`，或 `gh issue close --comment` |

- **翻状态前提**：`dyna issues set` / `check` 会核：triage / in-progress → in-design 要求 spec 无「> 需要 grill」或「### 待定」、碰 UI 且未冻结；in-design → todo（及碰 UI 的 triage → todo）要有冻结摘要（没装设计插件时带 `--skip-design` 并在汇报写明）；in-design → triage 要带 `--comment`；→ done 要求挂着的 PR 全合并（不再自动拼发 PR 评论），或无活着的 PR 且带非空 `--comment`（证据关闭，写出处和提交，加 `--supersede`）。
- **PR 挂 issue 写 `Refs`，不写 `Closes`**：issue 的 done 由合并步骤翻，不靠 PR 一合并就关。不带仓库的 `Refs #<号>` 只在 issue 自己的仓库里认，别的仓库的 PR（多仓库项目）写全 `Refs <owner>/<repo>#<号>`。
- **指派人与优先级**：`dyna issues candidates` 按指派人排候选。本人是 `gh api user` 的登录；指派给别人的不派；未指派的先按优先级（`P0 → P1 → P2 → P3 → 无`）排，同一优先级里按在该状态（todo，`--state=triage` 或 `--state=in-design` 时是那个状态）里停留的时间排，时间取 issue events 里最后一次加上该阶段对应 label（见项目 `ISSUE_TRACKER.md` 的状态表）的时刻，没有这条事件就用创建时间，只对与别的未指派 issue 同一优先级的读 events。在 `--state=triage` 下，本人名下的候选不论优先级都保留，未指派的只保留 `P0 / P1`（未指派的 `P2 / P3 / 无优先级` 留在 triage 队列，也不查它们的 events）；`todo` 与 `in-design` 不过滤。
- 列表接口会混进 PR（带 `pull_request` 字段），命令跳过它们。
- 人在 GitHub 上直接开的 issue 按项目 `ISSUE_TRACKER.md` 的状态表归入 backlog；旧的中文阶段 label 调度认不出，`dyna issues migrate` 换成 `ISSUE_TRACKER.md` 状态表的。
