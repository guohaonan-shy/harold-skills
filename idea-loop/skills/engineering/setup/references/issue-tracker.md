# Issue tracker：GitHub

这个项目的需求以 GitHub issue 的形式进来。所有操作用 `gh`，每条带 `-R <owner/repo>`（home 项目清单里这个项目登记的仓库），不靠当前目录推仓库。

issue 是需求的入口，也是工作的队列：idea-loop 的调度给每个 triage、todo 的 issue 出一个会话（一个 issue 一个会话），从评估、设计一路走到实现合并。要做的事写在 spec 里（`docs/spec/<slug>/` 下的文件，工单也在那里），issue 里不放 spec 正文。

## 操作

- **读一个 issue**：`gh issue view <号> --comments`，正文和评论都读完。
- **列 issue**：`gh issue list --state open --json number,title,labels`，按需加 `--label`。
- **评论**：`gh issue comment <号> --body "..."`，多行正文用 heredoc。
- **加、去 label**：`gh issue edit <号> --add-label "..."` / `--remove-label "..."`；`status:*` 不走这里，用 `dyna issues set`（手写的会被 hook 拦下）。
- **关闭**：`gh issue close <号> --reason completed|"not planned" --comment "..."`。

## 状态

状态只由 idea-loop 的 `dyna issues` 改。

| 状态 | GitHub 上 | 意思 |
|---|---|---|
| backlog | open，没有 `status:*` | 新进来、没验证；或先放着 |
| triage | `status:triage` | 验证过，要人评估（grill、起草 spec） |
| in-design | `status:in-design` | 碰 UI 的 spec 已定稿，设计会话在做设计；冻结后翻 todo |
| todo | `status:todo` | 可以被调度派成会话 |
| in-progress | `status:in-progress` | 会话在做，spec 提交后开 draft PR |
| in-review | `status:in-review` | PR 全部转 ready，等人看 |
| done | closed，completed | 全部 PR 合并；已被做掉、验证为不存在（带证据评论） |
| canceled | closed，not planned | 不做；重复 |

triage：用 / 不用

（选一个写在这一行：「triage：用」，或「triage：不用」——「不用」的含义见 `idea-loop:issues` 的「状态」节。）

## 优先级

issue 的优先级是 `priority:P0`、`priority:P1`、`priority:P2`、`priority:P3` 四个 label（对齐 Linear 的 Urgent / High / Medium / Low），一个 issue 最多一个，没有就是没有优先级。

- **P0**：线上坏了、安全问题（权限、付款、数据越权）、核心主路径阻塞，拿不准不判；开出疑似 P0 的 issue 时当场复现，复现到了翻 todo 并通知人。
- **P1**：直接服务于下方「本期焦点」，或明显损伤核心用户 / 工作流主路径。
- **P2**：成立、值得做，但不属于本期焦点（常规体验修补、局部规范对齐、内容维护、影响效率的测试债务）。
- **P3**：低频毛刺、边角打磨、锦上添花的小改进、不阻塞日常的纯清理。

调度优先级规则：
- 三态都按本人名下在前、未指派候选紧随其后返回；去掉已有同号会话后，本人不足以填满空位时顺延未指派。白天 `triage` 的未指派 `P0 / P1` 优先，有空名额时从未指派 `P2`（`kind:bug` 优先，同桶在该状态停留久、同时间编号小在前）补位；未指派 `P3 / 无优先级` 不自动开会话。
- `in-design` 与夜间 `todo` 按「指派给本人 > 未指派；每档内 `P0 → P1 → P2 → P3 → 无优先级`；本人名下同级最早在前，未指派同级在该状态停留久在前；指派给别人的不派」全部照常派发。

## 本期焦点

<一两句：这个阶段最重要的一件事，分拣靠它判 P1；没有明确焦点时留空，P1 仅用于明显损伤核心主路径的问题>

## PR

一个 issue 一个 PR，PR 正文写 `Refs <owner>/<repo>#<号>`（不写 `Closes`：状态只由 `dyna issues` 改）。

## 分类 label

issue 还带两种分类 label：模块 `type:<父类>`，可选的子类 `type:<父类>/<子类>`，打子类时父类一起打；类型 `kind:bug`、`kind:feature`、`kind:improvement`，放量父 issue 另带 `kind:rollout`（见 `idea-loop:issues`）。分类由 idea-loop 分拣 issue 时打，人也可以手动打。不在状态、分类和保留清单里的 label 会被清掉，要留的列在「保留的 label」。

模块的写法（命令照这个格式读本节：父类、子类各一行，名字放反引号里，后面「：」接说明，子类缩进两格；「保留的 label」一行把别的要留的 label 放反引号里；本节到下一个 `##` 标题为止）：

- `<父类>`：<什么样的 issue 归它>
  - `<子类>`：<什么样的 issue 归它>
- `<父类>`：<什么样的 issue 归它>

保留的 label：`<label>`、`<label>`
