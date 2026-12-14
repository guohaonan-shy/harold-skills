# Issue tracker：Linear

这个项目的需求以 Linear issue 的形式进来。阶段由 `dyna issues` 按下方对照表读写。

## 团队

Engineering（key `ENG`），issue 号形如 `ENG-123`。

## 仓库

| 仓库 | 本地路径 | 主分支 | 负责什么 |
|---|---|---|---|
| api | ~/projects/api | main | 后端接口 |
| web | ~/projects/web | main | 前端界面 |

## 状态

这张表定义每个阶段在 Linear 上的表达：`dyna issues` 按它读写阶段。

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | `Backlog + 无` | |
| triage | `Triage + 无` | |
| in-design | `Backlog + in-design` | |
| todo | `Todo + 无` | |
| in-progress | `In Progress + 无` | |
| in-review | `In Progress + in-review` | `In Review + in-review` |
| done | `Done + 无` | |
| canceled | `Canceled + 无` | `Duplicate` |

triage：用

## 优先级

P0 = Urgent，P1 = High，P2 = Medium，P3 = Low；No priority 按「没有」排。

## 分类 label

- 类型：label 组 `Type` 里的 Bug / Feature / Improvement。
- 模块：`Area` 里的 label。

## PR

一个 issue 在每个改到的仓库一个 PR。PR 挂到 issue 上：标题前缀 `[<号>]`，正文第一行 `Linear: <号>`。
