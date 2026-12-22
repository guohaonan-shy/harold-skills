# Issue tracker：Linear

这个项目的需求以 Linear issue 的形式进来。读写 issue 都走 `dyna issues`（和 GitHub 项目同一套命令，Linear 上各字段是什么见 `idea-loop:issues` 的 Linear 做法），阶段按下方对照表读写；翻阶段的前提、PR 怎么算、正文格式由 `dyna issues` 判。

issue 是需求的入口，也是工作的队列：idea-loop 的调度给每个 triage、todo 的 issue 出一个会话（一个 issue 一个会话），从评估、设计一路走到实现合并。要做的事写在 spec 里（`docs/spec/<slug>/` 下的文件，工单也在那里），issue 里不放 spec 正文。

## 团队

`<团队名>`（key `<KEY>`），issue 号形如 `<KEY>-123`。

## 状态

这张表定义每个阶段在 Linear 上的表达：`dyna issues` 按它读写阶段。「写成」填「`<状态名> + <label 名或无>`」或「`<状态名> + 本地`」（缺原生状态时记在 `home` 本地，不写平台 label；项目不用的阶段写「不用」）；「也认作」可填多个「`<状态名> + <label 名或无>`」组合（用 `、` 分隔），读时也算这个阶段。`done`、`canceled` 只看状态，label 与本地记录不参与匹配。

| 阶段 | 写成 | 也认作 | 谁翻 |
|---|---|---|---|
| backlog | `<Backlog 状态名> + 无` | | 开出来就是；分拣、先放着时翻 |
| triage | `<Triage 状态名> + 无（团队没有 Triage 原生状态时默认 <锚定原生状态> + 本地，如 Backlog + 本地；不想用写「不用」；团队已有约定阶段 label 才写 <状态名> + <label>）` | | 分拣后翻 |
| in-design | `<In Design 状态名> + 无（团队没有 In Design 原生状态时默认 <锚定原生状态> + 本地，如 Backlog + 本地；不想用写「不用」；团队已有约定阶段 label 才写 <状态名> + <label>）` | | triage 会话收尾翻进来，设计冻结后翻 todo |
| todo | `<Todo 状态名> + 无` | | 同上 |
| in-progress | `<In Progress 状态名> + <label 或无>` | | 会话认领时 `dyna issues set` 翻；父 issue 由它的 triage 会话整组讨论完翻 |
| in-review | `<In Progress 或 In Review 状态名> + <label 或无>` | `<如 In Review + in-review，没有留空>` | PR 全部转 ready 后由会话 `dyna issues set` 翻 |
| done | `<Done 状态名> + 无` | | 全部 PR 合并后由平台关或会话 `dyna issues set` 翻；没有 PR、凭证据关的由会话翻；父 issue 由 `reconcile` 翻（见「父 issue」） |
| canceled | `<Canceled 状态名> + 无` | `<Duplicate 状态名，没有留空>` | 由会话 `dyna issues set` 翻；重复的用 `set canceled <号> --duplicate-of=<原号>` |

triage：用 / 不用

（旧格式兼容行：新项目直接在上方表格的 `triage` 行「写成」列配原生状态、`<锚定原生状态> + 本地`、状态 + label 或写「不用」即可；保留此行供旧版本过渡。）

## 父 issue

改同一处的几个 issue 归成一组：一个父 issue，其余挂在它下面当子 issue（Linear 原生的 sub-issue）。父 issue 不被调度派发，它的 triage 会话讨论完整组就翻 `in-progress`；子 issue 在父 issue 进了 `in-progress` 后各自被派。

Parent auto-close：开 / 没开

（选一个写在这一行，setup 从团队设置读出的（Settings > Team > Workflow）。开着时，子 issue 全标为 Done，父 issue 自动 Done；没开，或有子 issue 被取消而没触发的，父 issue 由人手动关。）

## 优先级

P0 = Urgent，P1 = High，P2 = Medium，P3 = Low；No priority 按「没有」排。

- **P0**：线上坏了、安全问题（权限、付款、数据越权）、核心主路径阻塞，拿不准不判。
- **P1**：直接服务于下方「本期焦点」，或明显损伤核心用户 / 工作流主路径。
- **P2**：成立、值得做，但不属于本期焦点（常规体验修补、局部规范对齐、内容维护、影响效率的测试债务）。
- **P3**：低频毛刺、边角打磨、锦上添花的小改进、不阻塞日常的纯清理。

调度优先级规则：
- 三态都按本人名下在前、未指派候选紧随其后返回；去掉已有同号会话后，本人不足以填满空位时顺延未指派。白天 `triage` 的未指派 `P0 / P1` 优先，有空名额时从未指派 `P2`（`kind:bug` 优先，同桶在该状态停留久、同时间编号小在前）补位；未指派 `P3 / 无优先级` 不自动开会话。
- `in-design` 与夜间 `todo` 按「指派给本人 > 未指派；每档内 `P0 → P1 → P2 → P3 → 无优先级`；本人名下同级最早创建的先派，未指派同级在当前状态放得久的先；指派给别人的不派」全部照常派发。

## 本期焦点

<一两句：这个阶段最重要的一件事，分拣靠它判 P1；没有明确焦点时留空，P1 仅用于明显损伤核心主路径的问题>

## 分类 label

- 类型：label 组 `<组名>` 里的 Bug / Feature / Improvement。
- 模块：`<label 名或 label 组名>` 里的 label，下面每个父类对应一个（格式同 GitHub 模板的「分类 label」一节）：

- `<父类>`：<什么样的 issue 归它>
  - `<子类>`：<什么样的 issue 归它>

## PR

一个 issue 一个 PR。PR 挂到 issue 上：标题前缀 `[<号>]`，正文第一行 `Linear: <号>`。
