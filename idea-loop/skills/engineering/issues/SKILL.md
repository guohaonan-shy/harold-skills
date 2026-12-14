---
name: issues
description: issue 这个实体：状态、谁在什么时候翻、正文格式、blocked by、先放着。翻 issue 的状态、开 issue、标挡路、让 issue 先放着时用。
---

issue 是一件事的唯一记录：它走到哪，只看它的状态。spec 是文档，没有自己的状态；spec 了结 = 它 frontmatter `issues:` 列的 issue 全关了。

状态改只走命令：`<docs>` 指 `<项目目录>/docs/`（`idea-loop:wiki-conventions` 的「项目目录」）。命令先核前提再写，拒绝时说原因和能翻成什么，照办。

字段在平台上怎么表达：GitHub 用命令，读 [references/github.md](references/github.md)；Linear 用 MCP，读 [references/linear.md](references/linear.md)。两边翻状态的前提都由 `dyna issues check` 核。平台看项目目录 `ISSUE_TRACKER.md` 首个标题。

## 实体

| 字段 | 意思 |
|---|---|
| 号、标题、正文 | 格式见「正文」 |
| 状态 | 下面八个之一 |
| 类型 | Bug / Feature / Improvement / 放量四选一；放量只挂在放量父 issue 上 |
| 模块 | issue 落在项目的哪一块，项目自己定（`ISSUE_TRACKER.md` 的「分类 label」） |
| 优先级 | P0 / P1 / P2 / P3，最多一个，没有即无（GitHub：`priority:P0`–`P3`）。P0 = 线上坏了、安全或核心主路径阻塞，拿不准不判；P1–P3 判据见 `ISSUE_TRACKER.md` |
| blocked by | 挡着它的 issue |
| 父 issue | 它所在的一组（见「一组」）；没有就是单独一个 |
| 相关（relates to） | 无向关联（强度分界见「blocked by、相关与先放着」） |
| 挂着的 PR | 这个 issue 的 PR，状态是 draft / ready / merged |
| 评论 | 停在哪、等什么、为什么关；写法和认法见「评论」 |

## 一组

按「blocked by、相关与先放着」归成一组的用父子关系：一个父 issue + 多个子 issue。父 issue 是一次性批次，triage 讨论完翻 in-progress 后不再调度，子 issue 全关后自动 done，优先级取开着的子 issue 最高者。细则、改组与放量父 issue 读 [references/group.md](references/group.md)。版本用 milestone，模块用分类。

## 状态

| 状态 | 意思 |
|---|---|
| backlog | 新进来、没验证（每周由 `idea-loop:issue-triage` 分拣）；或人说先放着 |
| triage | 验证过，要人评估（grill、起草 spec）；做完翻 todo，碰 UI 的翻 in-design |
| in-design | 碰 UI 的 spec 已定稿，设计会话在做设计；冻结后翻 todo |
| todo | 可以被调度派成会话 |
| in-progress | 会话在做，spec 提交后开 draft PR |
| in-review | PR 转 ready，等人看 |
| done | PR 合并；已被做掉、验证为不存在（带证据评论） |
| canceled | 不做；重复 |

| 从 | 到 | 谁、什么时候 |
|---|---|---|
| （新开） | backlog | agent 或人开的；没有 `status:*` 的开着的 GitHub issue 也算 |
| backlog | triage / todo / done / canceled | `idea-loop:issue-triage` 按子代理建议直接翻；不要人评估的直接 todo |
| triage | in-design | triage 会话把碰 UI 的 spec 定稿后收尾，spec 还没有冻结摘要 |
| triage | todo | 人评估完：spec 里没有「需要 grill」「待定」，碰 UI 的设计已冻结 |
| triage | in-progress | 父 issue 专有：整组讨论完，spec 里没有「需要 grill」「待定」 |
| in-design | todo | 设计冻结，冻结摘要写进了 spec |
| in-design | triage | 做设计时发现推翻了 spec 的一句：评论写清是哪一句，回 triage 接着 grill |
| todo | in-progress | 调度派出的会话认领；spec 提交后开 draft PR |
| in-progress | in-review | PR 转 ready，第一轮 Review 汇报交给人 |
| in-progress | triage | todo 会话起草 spec 时冒出要人定的：评论停在哪，人在 triage 里定 |
| in-progress | in-design | todo 会话发现 spec 已定稿、碰 UI、设计没冻结：评论停在哪 |
| in-review | in-progress | 人批了要改、会话回去改 |
| in-review | done | PR 合并；父 issue 还有子 issue 开着的不能翻 |
| in-progress | done | 父 issue 专有：子 issue 全关了，`reconcile` 翻 |
| 任意开着的 | backlog | 人说先放着（见「先放着」） |
| 任意开着的 | done | 查出已被做掉或验证为不存在，带证据评论，没有活着的 PR |
| 任意开着的 | canceled | 人决定不做 |

- 阶段写了「不用」（`ISSUE_TRACKER.md` 对照表里该阶段写成「不用」）：翻不进这个阶段，`set` 会拒；`triage` 不用时 backlog 直接翻 todo，`in-design` 不用时设计在 todo 会话里做。
- 翻状态前提由 `dyna issues set` / `check` 核（`--skip-design`、`--comment`、证据关闭等细则见 `dyna issues set --help` 与 [references/github.md](references/github.md)）。
- **一个 issue 几个 PR**（多仓库项目）：每个改到的仓库一个 PR，全部 ready 才 in-review，全部合并才 done；`show / set / reconcile` 均算上「仓库」表里的 PR。
- done、canceled 之后不再翻；重开是人的事。

## 正文

```
标题：一句现象，用户视角：什么情况下，出了什么事；不写方案

## 背景        必填：读懂问题要先知道的机制或现状
## 问题        必填：看到了什么，带一个具体例子；在哪（页面、接口、文件或 skill）
## 证据        必填：查询、日志、截图的摘要和出处；没有就写「无，待验证」
## 影响范围    必填：多少次、多少用户；查不到写原因
## 从哪发现    必填：哪个会话、哪次扫描、哪个 PR；人开的写「人」
## 已确认原因  可选：验证后补
```

读懂问题要先知道的机制或现状，写给隔了几周回来、已经忘了这一块的人：问题里第一次出现的叫法（规则名、字段、页面、命令）各用一句说清它是什么、管什么；规则或现状互相牵扯的，写出各自原文和出处。确实不需要的写『无』。

类型、模块、优先级不写进正文，用平台的字段或 label。

## 评论

- **写**：走 `dyna issues note` 或 `set --comment`，命令把第一行 `<!-- idea-loop -->`（页面不显示）加上，不手写。Linear 上不加标记。
- **读**：接上次的会话取最近一条 idea-loop 写的评论（GitHub 上认这个标记），它写着上次停在哪、分支叫什么。

## blocked by、相关与先放着

三种关系按强度分界：改同一处（同一段 prompt、页面、模块、文件）或方案会互相推翻 → **父子**（见「一组」）；必须等对方先定或先合并 → **blocked by**；看着相关但不到前两种程度（或拿不准） → **相关（relates to）**（无向，设一次两端可见，不挡调度）。

不设「被挡」的状态：

- **被别的 issue 挡**：用平台的 blocked by；调度跳过还被挡着的 todo。
- **相关**：用平台的 relates to（GitHub：`dyna issues related add / remove / list`；Linear 见 linear 参考）。
- **等人给条件**：评论「等你：X」，回 backlog。
- **先放着**：`dyna issues set <docs> backlog <号> --comment=<停在哪、分支名>`，评论必填。

## 开一个 issue

流程里顺手发现、这次不做的事，开 issue 只走 `dyna issues new`，它先校验正文五个必填节、再查重。要开时读 [references/open-issue.md](references/open-issue.md)：写正文、开、P0 当场复现、被拒怎么办，Linear 项目的开法也在那里。

## 命令

参数用 `dyna issues --help`、`dyna issues <命令> --help` 查。读 issue 全文和评论（GitHub）：`dyna issues read <docs> <号>`；Linear 用 MCP。`--help` 查不到的：`set` 的 done、canceled 同时关闭 issue；Linear 上怎么翻、怎么开见 linear 参考。

PR 正文怎么挂到 issue，见两份 reference。

分类（模块、类型）和 spec 的 `issues:`、`dyna spec` 怎么用，读 [references/category-and-spec.md](references/category-and-spec.md)。
