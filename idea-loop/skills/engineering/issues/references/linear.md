# Linear 上的 issue

项目的 `ISSUE_TRACKER.md` 第一个标题写 `Linear`，issue 就在 Linear 上。阶段由 `dyna issues` 按项目 `ISSUE_TRACKER.md` 对照表读写；其余尚未迁到 `dyna` 的操作（读全文与评论、写评论、开 issue、优先级、分类、blocked by、挂摘子 issue、分拣取 backlog）用 Linear 的 MCP，调用经『调用 MCP』能力（做法照 `dyna runtime show 调用 MCP`；工具名和参数名不随运行环境变），工具只写名字（前缀随连接方式不同，到工具列表里找）；**PR 怎么算、正文格式仍由 `issues` 判**。`<docs>` 指 `<项目目录>/docs/`，`<号>` 是 Linear 的 issue 号（形如 `ENG-123`）。

**状态名、label 组名从项目目录的 `ISSUE_TRACKER.md` 取**：下面写 `<某状态的名字>` 的，都是它的状态表里那一行「Linear 上」一列的字，团队改过名也照那一列。`list_issue_statuses`（`team`）能看团队实际有哪些。

## 字段

| 字段 | Linear 上 |
|---|---|
| 状态 | 阶段在平台上写成什么取 `ISSUE_TRACKER.md` 的对照表，可以是 workflow state，也可以是状态 + 单选 label 组里的 label |
| 类型 | 单选 label 组里的 Bug / Feature / Improvement，组名取 `ISSUE_TRACKER.md` 的「分类」 |
| 模块 | 另一组 label（或普通 label），名字取 `ISSUE_TRACKER.md` 的「分类」，父类名就是 label 名 |
| 优先级 | Linear 自带的 priority，对照见「优先级」 |
| blocked by | issue relation「blocked by」 |
| 相关（relates to） | issue relation「related」（无向，设一次两端可见） |
| 父子关系 | 平台原生的 sub-issue：子 issue 的 `parentId` 是父 issue。读 `get_issue`（`fields` 带 `parentId`）；某 issue 的子 issue 用 `list_issues`（`parentId`: 它的号），查到的不是空的，它就是父 issue |
| 挂着的 PR | PR 标题前缀 `[<号>]`，正文第一行 `Linear: <号>`；平台据此把 PR 挂到 issue 上 |
| 评论 | comment，不加前缀也不加标记 |

## 每个操作

| 操作 | 工具与参数 |
|---|---|
| 读 issue | `get_issue`（`id`: `<号>`；要挡路或相关关系加 `includeRelations: true`，要标签和优先级 `fields` 里带 `labels`、`priority`） |
| 读评论 | `list_comments`（`issueId`: `<号>`）；读最近几条 idea-loop 写的评论，接上上次停在哪、分支叫什么 |
| 评论 | `save_comment`（`issueId`: `<号>`、`body`: 正文，不带开头） |
| 取消（重复） | 先 `dyna issues set <docs> canceled <号> --comment=跟 <原号> 重复`，再 `save_issue`（`id`: `<号>`、`duplicateOf`: 原 issue 的号），不写状态 |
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

- **分拣取 backlog**：`list_issues`（`state`: backlog 的名字、`orderBy`: `createdAt`），结果是新的在前，翻到最后一页（`cursor` 直到 `hasNextPage` 为 false），从末尾取最早的 15 个；最近一条评论是分拣写的、含「还要你补」，之后没人更新的，跳过、不占这 15 个的名额。

## 要知道的几件事

- **缺 Linear key 就停下**：`dyna issues` 报缺 Linear key 时停下，把它说的去哪建 key 原样告诉人，不退回 MCP 自己翻。
- **Triage / In Design 团队可能没开**：团队没有对应 workflow state 时，可在 `ISSUE_TRACKER.md` 对照表里写成「状态 + 单选 label 组里的 label」；确实不用的阶段写「不用」（含义见 `issues` 技能的「状态」节）。
- **PR 带 issue 的号**；PR 合并才算 done，跟 GitHub 一致。
- **不读不写**：Linear 的 Project、Cycle、Estimate。放量父 issue 和放量挡路只在 GitHub 项目上用，Linear 上要挡用 blocked by。
- Linear 的 PR 与 issue 是多对多的，idea-loop 仍按一个 issue 一个会话、每个改到的仓库一个 PR 用（单仓库项目就是一个 PR）。
- Linear 项目上 `set`、`list`、`candidates`、`queues`、`reconcile`、`show`、`check` 照常跑（阶段统一走 `dyna issues`）；尚未迁到 Linear、仍被拒绝的命令是 `new`、`priority`、`kind`、`type`、`note`、`sub`、`related`、`block`、`backlog`、`read`、`labels`、`migrate`（这些改用上面的工具）。例外是 `dyna issues new … --repo=<owner/repo>`：它自己点名了一个 GitHub 仓库（比如把插件的问题开到插件仓库），Linear 项目也能用。
