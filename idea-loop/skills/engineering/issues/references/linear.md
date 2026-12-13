# Linear 上的 issue

项目的 `ISSUE_TRACKER.md` 第一个标题写 `Linear`，issue 就在 Linear 上。读写 issue 用 Linear 的 MCP，调用经『调用 MCP』能力（做法照 `dyna runtime show 调用 MCP`；工具名和参数名不随运行环境变），工具只写名字（前缀随连接方式不同，到工具列表里找）；**翻状态之前的前提、PR 怎么算、正文格式仍由 `issues` 判**。`<docs>` 指 `<项目目录>/docs/`，`<号>` 是 Linear 的 issue 号（形如 `ENG-123`）。

**状态名、label 组名从项目目录的 `ISSUE_TRACKER.md` 取**：下面写 `<某状态的名字>` 的，都是它的状态表里那一行「Linear 上」一列的字，团队改过名也照那一列。`list_issue_statuses`（`team`）能看团队实际有哪些。

## 字段

| 字段 | Linear 上 |
|---|---|
| 状态 | 团队的 workflow state，名字取 `ISSUE_TRACKER.md` 的状态表。不用 label 表达状态 |
| 类型 | 单选 label 组里的 Bug / Feature / Improvement，组名取 `ISSUE_TRACKER.md` 的「分类」 |
| 模块 | 另一组 label（或普通 label），名字取 `ISSUE_TRACKER.md` 的「分类」，父类名就是 label 名 |
| 优先级 | Linear 自带的 priority，对照见「优先级」 |
| blocked by | issue relation「blocked by」 |
| 相关（relates to） | issue relation「related」（无向，设一次两端可见） |
| 父子关系 | 平台原生的 sub-issue：子 issue 的 `parentId` 是父 issue。读 `get_issue`（`fields` 带 `parentId`）；某 issue 的子 issue 用 `list_issues`（`parentId`: 它的号），查到的不是空的，它就是父 issue |
| 挂着的 PR | PR 标题前缀 `[<号>]`，正文第一行 `Linear: <号>`；平台据此把 PR 挂到 issue 上 |
| 评论 | comment，不加前缀也不加标记 |

## 谁翻状态

- **in-progress、in-review、done 由 GitHub 集成按 PR 推**：PR 一开到 in-progress，转 ready 到 in-review，全部 PR 合并到 done。会话不手翻 in-review、done（没有 PR 的证据关闭除外，见下一条）；in-progress 只在认领时先翻一次（集成要等 PR 才推）。
- **父 issue 没有 PR，集成不推它**：它的 triage 会话整组讨论完，用 `save_issue` 翻 in-progress；done 由团队设置「Parent auto-close」推（所有子 issue 标为 done 时父 issue 自动 done）。有子 issue 被取消、没触发自动 done 的，由人手动关。
- 其余（backlog、triage、in-design、todo、canceled）会话用 `save_issue` 翻：in-design 集成不推，触发它的是 triage 会话收尾，做完设计的会话翻回 todo，翻的时候都要先 `check`。没有 PR、凭证据关的 done 也由会话用 `save_issue` 翻（集成只按 PR 推，没有 PR 推不了）。
- **多仓库项目（`ISSUE_TRACKER.md` 有「仓库」表）关闭后合 home 的 issue 分支**：Linear 上关闭不经 `dyna issues set`，由关它的会话跑 `dyna home merge-issue <号>`（在 issue 的 home worktree 里跑，不在就带 `--project <名字>`）：集成推 Done 的，在 `idea-loop:pr-review` 合并最后一个 PR、核到 issue 已是 Done 的那一步，删工作区之前；会话自己 `save_issue` 翻 Canceled、Duplicate 或证据关闭的 Done，紧接在 `save_issue` 之后。输出里有「没合进」照 `idea-loop:wiki-conventions` 的 home worktree 参考处理。
- **翻之前先核前提**：`dyna issues check <docs> <要翻成的状态> <号> --from=<现在的状态>`。Linear 项目上 `check` 不读 issue 状态，现在的状态由你用 `get_issue` 读出来，换算回八个状态名之一（对着状态表）传给 `--from`；它也读不到父子关系，要翻的是父 issue（`list_issues` 按 `parentId` 查到子 issue）就加 `--parent`，按父 issue 核（只走 triage → in-progress）；它核 spec 有没有定完、PR 是不是全合并，不过就按它说的原因处理，不翻。没带 `--from` 它会拒绝。
- `dyna issues show <docs> <号>` 照常给 spec、PR、分支；`state` 是 null。

## 每个操作

| 操作 | 工具与参数 |
|---|---|
| 读 issue | `get_issue`（`id`: `<号>`；要挡路或相关关系加 `includeRelations: true`，要标签和优先级 `fields` 里带 `labels`、`priority`） |
| 读评论 | `list_comments`（`issueId`: `<号>`）；读最近几条 idea-loop 写的评论，接上上次停在哪、分支叫什么 |
| 列某状态的 issue | `list_issues`（`team`、`state`: 那个状态的名字、`orderBy`: `createdAt`、`limit`；`fields` 带 `priority`、`createdAt`、`labels`）；多页用返回的 `cursor` 接着取。**结果是新的在前**，要最早的，得一页页翻到最后一页（带 `cursor` 取，直到 `hasNextPage` 为 false）再从末尾往前数 |
| 翻状态 | 先 `dyna issues check … --from=…`（父 issue 加 `--parent`），再 `save_issue`（`id`: `<号>`、`state`: 目标状态的名字） |
| 评论 | `save_comment`（`issueId`: `<号>`、`body`: 正文，不带开头） |
| 先放着 | 先 `check --from=…`；`save_comment` 写停在哪、分支名；再 `save_issue` 翻 `state` 到 backlog 的名字 |
| 证据关闭（已被做掉、验证为不存在） | 先 `check … done <号> --from=… --comment=<证据>`（核对要带同一份证据，不带会因为没有评论拒绝）；`save_comment` 写同一份证据；再 `save_issue`（`id`、`state`: Done 的名字） |
| 取消（不做） | 先 `check --from=…`；`save_comment` 写理由；再 `save_issue`（`id`、`state`: Canceled 的名字） |
| 取消（重复） | 同上，但 `save_issue` 翻到 Duplicate 的名字（`ISSUE_TRACKER.md` canceled 那行的第二个名字；团队没有 Duplicate 就翻 Canceled），并带 `duplicateOf`: 原 issue 的号；评论写「跟 <原号> 重复」 |
| 打类型 | `save_issue`（`id`、`addLabels`: [类型 label 名]）；单选组里已有别的类型的，同一次调用 `removeLabels` 去掉 |
| 打模块 | `save_issue`（`id`、`addLabels`: [模块 label 名]，换模块时 `removeLabels` 去掉旧的）；`list_issue_labels`（`team`）看有哪些 |
| 优先级 | `save_issue`（`id`、`priority`），见下表 |
| blocked by | 读：`get_issue` 带 `includeRelations: true`；写：`save_issue`（`id`、`blockedBy`: [挡路的号]） |
| 相关（relates to） | 读：`get_issue` 带 `includeRelations: true`；写：`save_issue`（`id`、`relatedTo`: [相关的号] / `removeRelatedTo`: [取消相关的号]） |
| 挂、摘子 issue | 挂：`save_issue`（`id`: 子 issue 的号、`parentId`: 父 issue 的号）；摘：`save_issue`（`id`: 子 issue 的号、`parentId`: null）。父 issue 已是 in-progress 时不挂，新发现的问题单独开 issue；也不摘它最后一个子 issue，先把父 issue 关成 done 或 canceled。挂、摘之后照 [group.md](group.md)「改组」改父 issue 正文、留依据评论 |
| 开 issue | 先 `dyna issues body <docs> <正文文件>` 过了（打印「正文齐了」，不过会退出 1 并说缺哪节），再 `save_issue`（`team`、`title`、`description`: 正文、`state`: backlog 的名字；有了类型、模块、优先级一并给 `labels`、`priority`）。开之前 `list_issues`（`team`、`query`: 标题关键词）查重，已有同一个问题的用那一条 |
| 列团队、团队设置 | `list_teams`；`get_team`（`query`: 团队 key，看开没开 Triage）；`list_issue_statuses`（`team`）；`list_issue_labels`（`team`、`includeGroups: true`） |

## 优先级

| idea-loop | Linear `priority` |
|---|---|
| P0 | 1（Urgent） |
| P1 | 2（High） |
| P2 | 3（Medium） |
| P3 | 4（Low） |
| 没有 | 0（No priority） |

读出来是 0 的按「没有」排；要清掉优先级写 0。

## 调度与分拣怎么取

- **派发候选**：先取指派给本人的，再取未指派的，指派给别人的不取。
  1. `list_issues`（`team`、`state`: 当前要派的状态名、`assignee`: `"me"`、`fields`: `priority`、`createdAt`、`labels`、`parentId`），结果是新的在前，要翻到最后一页（`cursor` 直到 `hasNextPage` 为 false）才取全；去掉三种：blocked by 还没关的（每个 `get_issue` 带 `includeRelations: true`）；不在 triage 的父 issue（`list_issues` 按 `parentId` 查到子 issue 的；在 triage 的照普通 issue 取，它的 triage 会话讨论整组）；`parentId` 有值、而父 issue 不是 in-progress 的（`get_issue` 父 issue，`fields` 带 `status`，对着状态表），父 issue 是 in-progress 的子 issue 照普通 issue 取。本人名下不论优先级全保留，按 P0 → P1 → P2 → P3 → 没有排，同级按 `createdAt` 早的在前。
  2. 这一步剩下的是空的（没有指派给本人、又没被去掉的），才取未指派的：`list_issues` 同上，`assignee` 换成 `"null"`，`fields` 加 `updatedAt`；同样去掉那三种；取 `triage` 候选时未指派的只留 `P0 / P1`（`priority` 为 1 或 2），`P2 / P3 / 没有` 留在 triage 队列不自动派，`in-design` 与 `todo` 不过滤；按 P0 → P1 → P2 → P3 → 没有排，同级按 `updatedAt` 早的在前。Linear 不给「进入当前状态的时间」，`updatedAt`（最近一次改动，评论、改字段、翻状态都算）是最接近「在当前状态里放了多久没动」的字段。
- **分拣取 backlog**：`list_issues`（`state`: backlog 的名字、`orderBy`: `createdAt`），结果是新的在前，翻到最后一页（`cursor` 直到 `hasNextPage` 为 false），从末尾取最早的 15 个；最近一条评论是分拣写的、含「还要你补」，之后没人更新的，跳过、不占这 15 个的名额。

## 要知道的几件事

- **Triage 团队可能没开**：没开的，`ISSUE_TRACKER.md` 写「triage：跳过」，backlog 直接到 todo。
- **PR 带 issue 的号**；PR 合并才算 done，跟 GitHub 一致。
- **不读不写**：Linear 的 Project、Cycle、Estimate。放量父 issue 和放量挡路只在 GitHub 项目上用，Linear 上要挡用 blocked by。
- Linear 的 PR 与 issue 是多对多的，idea-loop 仍按一个 issue 一个会话、每个改到的仓库一个 PR 用（单仓库项目就是一个 PR）。
- `issues` 里写 GitHub issue 的命令（`set`、`new`、`sub`、`related`、`candidates`、`reconcile` 这些）在 Linear 项目上会被拒绝；`backlog`、`read`、`note`、`priority`、`type` 也不跑。都改用上面的工具，翻状态前仍先跑 `check --from`。例外是 `dyna issues new … --repo=<owner/repo>`：它自己点名了一个 GitHub 仓库（比如把插件的问题开到插件仓库），Linear 项目也能用。
