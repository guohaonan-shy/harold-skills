# Linear 上的 issue

项目的 `ISSUE_TRACKER.md` 第一个标题写 `Linear`，issue 就在 Linear 上。读写 issue 和 GitHub 项目是同一套 `dyna issues` 命令，参数用 `--help` 查；阶段由它按项目 `ISSUE_TRACKER.md` 对照表读写，**PR 怎么算、正文格式仍由 `issues` 判**。`<docs>` 指 `<项目目录>/docs/`，`<号>` 是 Linear 的 issue 号（形如 `ENG-123`）。这份只写 Linear 特有、靠看命令找不到的事。

**状态名、label 组名从项目目录的 `ISSUE_TRACKER.md` 取**：团队改过名也照它的表。团队实际有哪些状态与 label 组，`dyna issues labels <docs>` 列出（Linear 上只读）。

## 字段

| 字段 | Linear 上 |
|---|---|
| 状态 | 阶段在平台上写成什么取 `ISSUE_TRACKER.md` 的对照表，可以是 workflow state、状态 + 本地（存在 `home` 的 `<docs>/raw/issues/<号>.json`，平台侧仅保持锚定原生状态，同事不可见），或状态 + 单选 label 组里的 label |
| 类型 | 单选 label 组里的 Bug / Feature / Improvement，组名取 `ISSUE_TRACKER.md` 的「分类」 |
| 模块 | 另一组 label（或普通 label），名字取 `ISSUE_TRACKER.md` 的「分类」，父类名就是 label 名 |
| 优先级 | Linear 自带的 priority，对照见「优先级」 |
| blocked by | issue relation「blocks」（挡路的那一端 blocks 它） |
| 相关（relates to） | issue relation「related」（无向，设一次两端可见） |
| 重复 | issue relation「duplicate」，由 `set canceled --duplicate-of` 挂 |
| 父子关系 | 平台原生的 sub-issue：子 issue 的 parent 是父 issue；`dyna issues read` 读出它的父 issue，`sub list` 列出子 issue |
| 挂着的 PR | PR 标题前缀 `[<号>]`，正文第一行 `Linear: <号>`；平台据此把 PR 挂到 issue 上 |
| 评论 | 纯干净正文、零隐藏标记（见 `issues` 的「评论」，`dyna` 在 `<docs>/raw/issues/<号>.json` 记 ID，兼容识别历史旧标记与旧前缀）；`--supersede` / `clean` 调 GraphQL `commentDelete` 删除旧自动评论（不碰人手写评论） |
| 附件 | 正文与评论里 `uploads.linear.app` 的图要带 key 才拿得到：`dyna issues read` 下到本机，输出的 `files` 给本地路径 |

## 每个操作

操作都是 GitHub 项目上的同名 `dyna issues` 命令，用法看 `issues` 的「命令」节与 `--help`。

## 优先级

| idea-loop | Linear `priority` |
|---|---|
| P0 | 1（Urgent） |
| P1 | 2（High） |
| P2 | 3（Medium） |
| P3 | 4（Low） |
| 没有 | 0（No priority） |

读出来是 0 的按「没有」排。

## key

`dyna issues` 用人的 Linear personal API key：先读环境变量 `LINEAR_API_KEY`，再读 `dyna issues login --linear` 存进系统钥匙串的那一把。

- **缺 Linear key 就停下**：`dyna issues` 报缺 Linear key 时停下，把它说的去哪建、怎么存原样告诉人；key 由人自己在终端存，不经过会话。

## 要知道的几件事

- **Triage / In Design 团队可能没开**：团队没有对应 workflow state 时，可在 `ISSUE_TRACKER.md` 对照表里写成「状态 + 本地」（存在 `home` 的 `<docs>/raw/issues/<号>.json`，平台侧仅保持锚定原生状态，同事不可见）或「状态 + 单选 label 组里的 label」；确实不用的阶段写「不用」（含义见 `issues` 技能的「状态」节）。
- **PR 带 issue 的号**；PR 合并才算 done，跟 GitHub 一致。
- **不读不写**：Linear 的 Project、Cycle、Estimate、文档。放量父 issue 和放量挡路只在 GitHub 项目上用，Linear 上要挡用 blocked by。
- Linear 的 PR 与 issue 是多对多的，idea-loop 仍按一个 issue 一个会话、每个改到的仓库一个 PR 用（单仓库项目就是一个 PR）。
- 阶段统一走 `dyna issues`；Linear 项目上仍被拒绝的命令只剩 `migrate`（GitHub 旧 label 的迁移）。`dyna issues new … --repo=<owner/repo>` 点名了一个 GitHub 仓库（比如把插件的问题开到插件仓库），在 Linear 项目也开到那个仓库。
