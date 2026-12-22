---
name: issue-triage
description: backlog issue 的每周分拣、疑似 P0 的当场复现，与跨队列全局整理。分拣 backlog、开完疑似 P0 的 issue、或整理开着队列的归组与依赖时用。
argument-hint: "[全部 | P0 <issue 号> | 整理]"
---

backlog 里的 issue 没人验证过。你把它们交给 `idea-loop:issue-triager` 一个个查完，按各自交回的建议去向直接翻状态。状态怎么翻、前提是什么，读 `idea-loop:issues`。

推送等运行环境的能力，照『<能力>』（`dyna runtime show <能力>`）。`<docs>` 指 `<项目目录>/docs/`（项目目录：`idea-loop:wiki-conventions` 的「项目目录」），`<主分支>` 取 `<项目目录>/DEVELOPMENT.md` 的「分支」节；没有 `DEVELOPMENT.md`，停下告诉人跑 `/idea-loop:setup`。

**Linear 项目**（`ISSUE_TRACKER.md` 第一个标题写 Linear）的号形如 `ENG-123`。

四种调用，`$ARGUMENTS` 决定：

| 调用 | 做什么 |
|---|---|
| 不带参数 | 每周分拣：取最早的 15 个 backlog issue，走「分拣」 |
| `全部` | 存量分批跑完：每 15 个一批，一批接一批，直到取不到还没处理过的 |
| `P0 <号>` | 走「P0 当场复现」 |
| `整理` | 走「整理」：跨项目开着队列（`backlog` / `triage` / `todo`）做全局归组、拆合与串行依赖梳理 |

## 分拣

1. **备环境**：把 origin 取到最新，`dyna worktree add triage-<批次或 P0 的号> --detach --base <主分支>` 切一个游离在最新主分支上的 worktree，给子代理查代码、复现用（它打印路径）；中间物放它的 `.tmp/triage/<号>/`。
2. **取一批**：`dyna issues backlog <docs> 15`。`全部`：不带上限列出全部，每批取还没处理过的最早 15 个。
3. **派子代理**：每个 issue 起一个 `idea-loop:issue-triager`，给 issue 号、项目目录的绝对路径（`<docs>` 就在它下面）和上面 worktree 的绝对路径，kickoff 第一行写「先读 `<插件根目录>/runtime/worker-contract.md`」；**同时最多 5 个**，一个交回再补下一个。它们各自把分拣结论与复现证据写进 `<docs>/raw/issues/<号>.md` 提交到 home（仅需作者补信息时发公共评论），交回一行 JSON（号、结论、笔记路径、公共评论链接或 `null`、建议去向、建议优先级，以及可选的 `relations` 关联提议）。**等本批全部子代理交回后再进入第 4 步。**
4. **汇总并落关系**：先把本批所有 `relations` 提议照 `idea-loop:issues`「一组」（`planning-playbook.md`）汇总消解，再统一写关系并留依据评论：
   - **汇总规则**：① 本批建议 `done` 或 `canceled`（且理由合规范）的 issue，不再为它建组或标挡路；② 同批互指或传递 `group`（如 A↔B、A–B–C）合并为同一组，只开一个父 issue；③ 同批双向 `blocked_by`（B 挡 C 且 C 挡 B）不建环，属同一处冲突的改按 `group` 归组，其余降为 `related`。
   - **落关系表**（每次落关系都在对应 issue 或父 issue 留依据评论：首次落关系不带 `--supersede`；同一父 issue 重复巡检更新归组依据时用 `dyna issues note <docs> <父号> <依据文件> --supersede` 删旧发新）：

     | 关系 | 目标状态 | 执行 | 对翻状态的影响 |
     |---|---|---|---|
     | `group` | 目标已有未进 `in-progress` 的父 issue | `dyna issues sub add <docs> <父号> <号>`，照 `idea-loop:issues`「一组」更新父 issue 正文并留依据评论 | 当前 issue 翻 `triage` |
     | `group` | 双方均无父 issue，且目标未进 `in-progress` / `in-review` | `dyna issues new <docs> <标题> <正文文件> --sub=<号>,<目标号>…` 新建 `triage` 父 issue（正文按 `idea-loop:issues`「一组」四节写清共同问题与冲突点），在父 issue 留依据评论 | 当前 issue 翻 `triage` |
     | `group` | 目标已在 `in-progress` / `in-review`，或其父 issue 已是 `in-progress` | 不建父 issue、不 `sub add`；改标 `dyna issues block add <docs> <号> <目标或该父号>`，评论写明对方正在进行中、待合并后重评 | 当前 issue 翻 `triage` |
     | `blocked_by` | 任意 | `dyna issues block add <docs> <号> <目标号>`，评论写依据 | 照自身建议去向翻（调度自动跳过被开着的 issue 挡着的） |
     | `related` | 任意 | `dyna issues related add <docs> <号> <目标号>`，评论写依据 | 不影响建议去向 |

   完成条件：本批所有非重复且未关闭的关联提议已合并消环并落成平台原生关系，且留有依据评论。
5. **照建议翻状态**：每个 issue 按子代理交回的建议去向（及上一步 `group` 的覆盖规则）翻。建议去向有五种：

   | 建议 | 执行 |
   |---|---|
   | todo + P1 / P2 / P3 | `dyna issues set <docs> todo <号>`，`dyna issues priority <docs> <P1 / P2 / P3> <号>` |
   | triage + P1 / P2 / P3 | `dyna issues set <docs> triage <号>`，`dyna issues priority <docs> <P1 / P2 / P3> <号>`；白天的调度先派指派给本人的，未指派 `P0 / P1` 优先，有空名额时从未指派 `P2`（`kind:bug` 优先）补位；未指派 `P3` 留在 triage 队列 |
   | done | `dyna issues set <docs> done <号> --comment=<理由> --supersede` |
   | canceled | `dyna issues set <docs> canceled <号> --comment=<理由> --supersede` |
   | 留在 backlog | 什么都不做 |

   项目 triage 为「不用」的（见 `idea-loop:issues` 的「状态」节），没有 triage 这一行。
   - **不替人拒需求**：canceled 只来自重复、命中「不做」清单、复现不出三种；子代理建议 canceled 而理由不在这三种里的，改翻 triage。拿不准值不值得做的翻 triage，不 canceled，交给人评估。
   - **疑似 P0**：结论里标了「疑似 P0」的，照建议去向翻，优先级写 P1；P0 由人改。
6. **推送**：只在两种情况，用『推送』能力点名这几个号：有留在 backlog 的 issue（子代理评论里写了「还要你补」），或有疑似 P0。都没有，不推送。
7. **收尾**：`dyna worktree remove <路径>` 删掉第 1 步的 worktree。`全部` 还有没处理的，回第 2 步，一批接一批跑完。

完成条件：这一批每一行都按建议去向处理了，且所有非重复关联提议已落成平台原生关系。

## 整理

跨项目开着队列（`backlog` / `triage` / `todo`）照 `idea-loop:issues`「一组」（`planning-playbook.md`）做全局归组、拆合与串行依赖梳理；只读 worktree、落关系与不碰 `in-progress` 父/子 issue、不越权拒需求的完整步骤读 [references/organize.md](references/organize.md)。完成条件：应落关系已消环落盘并留依据评论、临时 worktree 已清理。

## P0 当场复现

「开一个 issue」开出疑似 P0（线上坏了、安全问题）的 backlog issue 后调到这里。备环境同上，只起一个 `idea-loop:issue-triager`（不走批量归组、不为 P0 新建父 issue；若带回 `blocked_by` 或 `related` 可按需标）：

- 复现到了：`dyna issues set <docs> todo <号>`，`dyna issues priority <docs> P0 <号>`，用『推送』能力通知人。
- 没复现到：留在 backlog，`dyna issues note <docs> <号> <文件>` 贴一条「疑似 P0，没复现到」，写试了什么。

## 边界

- 子代理只读不翻状态、不写关系、不开父 issue；关系与状态只走 `issues`，在这里统一落地。
- 一批最多 15 个；不为凑数多取。
- 「不做」清单在 `<docs>/records/out-of-scope/<slug>.md`，由 triage 会话里人决定不做时写（`idea-loop:issue-session` 的起草 spec），这里不写。
