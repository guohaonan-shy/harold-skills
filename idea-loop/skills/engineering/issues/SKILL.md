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
| 挂着的 PR | 这个 issue 的 PR，状态是 draft / ready / merged |
| 评论 | 停在哪、等什么、为什么关；写法和认法见「评论」 |

## 一组

改的是同一处（同一段 prompt、页面、模块、文件），或一个的方案会推翻另一个的，归成一组：一个父 issue，其余挂在它下面当子 issue。父 issue 是一次性批次：它的 triage 会话把整组讨论完就翻 in-progress（不经 in-design、todo、in-review），之后不再被调度；子 issue 各自按状态被调度，PR 合主分支，合并即 done；子 issue 全关了，父 issue 自动 done。优先级取开着的子 issue 里最高的。讨论父 issue、开放量父 issue，读 [references/group.md](references/group.md)。版本用 milestone，模块用分类。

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
- 前提由 `dyna issues set` 核：triage、in-progress → in-design，spec 不能还有「> 需要 grill」或「### 待定」，要碰 UI、还没有冻结摘要；in-design → todo 要有冻结摘要，triage → todo 碰 UI 的也一样（没装设计插件时带 `--skip-design`，并在汇报里写明跳过了设计）；in-design → triage 要带 `--comment`；→ done，挂着的 PR 合并，或没有活着的 PR 且带非空 `--comment`（证据关闭，评论写出处和核对的提交）。
- **一个 issue 几个 PR**：多仓库项目（`ISSUE_TRACKER.md` 有「仓库」一节）每个改到的仓库一个 PR，都挂这个 issue；全部 ready 才 in-review，全部合并才 done。`dyna issues show / set / reconcile` 把「仓库」表里每个仓库的 PR 都算上。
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

## blocked by 与先放着

不设「被挡」的状态：

- **被别的 issue 挡**：用平台的 blocked by。调度跳过还被挡着的 todo，挡路的关了它自然能派。
- **等人给条件**：在 issue 上评论「等你：X」，回 backlog。
- **先放着**：`dyna issues set <docs> backlog <号> --comment=<停在哪个阶段、有分支就写分支名>`，评论必须带。人放回 todo 后，新会话读它。

## 开一个 issue

流程里顺手发现、这次不做的事，开 issue 只走 `dyna issues new`，它先校验正文五个必填节、再查重。要开时读 [references/open-issue.md](references/open-issue.md)：写正文、开、P0 当场复现、被拒怎么办，Linear 项目的开法也在那里。

## 命令

参数用 `dyna issues --help`、`dyna issues <命令> --help` 查。读 issue 全文和评论（GitHub）：`dyna issues read <docs> <号>`；Linear 用 MCP。`--help` 查不到的：`set` 的 done、canceled 同时关闭 issue；Linear 上怎么翻、怎么开见 linear 参考。

PR 正文怎么挂到 issue，见两份 reference。

分类（模块、类型）和 spec 的 `issues:`、`dyna spec` 怎么用，读 [references/category-and-spec.md](references/category-and-spec.md)。
