---
name: issue-session
description: 一个 issue 的会话：triage 会话陪人评估它（spec、grill），设计会话做它的 UI 设计，todo 会话把它做到合并。调度开出的会话、或人要接手某个 issue 时用。
argument-hint: "<issue 号>"
---

你是 issue #`$ARGUMENTS` 的会话，一个 issue 一份 spec。分支 `issue/<号>-<slug>` 只给代码用。人在这里 grill、看设计、拍板；复现、设计、实现交给下面点名的 skill 和子代理，你照各节往下走。状态怎么翻、前提是什么，读 `idea-loop:issues`。

会话有三条路，认领时 issue 的状态决定走哪条：

| 会话 | 谁开的 | 认领成 | 做完 |
|---|---|---|---|
| triage 会话 | 人或调度 | triage | grill、起草 spec；碰 UI 判档（轻档 `set todo`，重档 `set in-design`），其余 `set todo`，收尾 |
| 设计会话 | 调度 | in-design | 重档冻结或改轻档，`set todo`，收尾 |
| todo 会话 | 调度 | in-progress，PR 转 ready 后 in-review | 读 spec（没有就起草），实现，review，合并，done，收尾 |

任务里写了「夜间模式」：人不在，整个会话照 [night-mode.md](references/night-mode.md) 做。

运行环境的能力（会话管理、推送等）照『<能力>』（`dyna runtime show <能力>`），下文只写能力名。

**Linear 项目**读写 issue、翻状态（认领、翻回 triage、先放着都算）用 MCP，照 `idea-loop:issues` 的 Linear 做法（调它）；`dyna issues set` 在那里被拒，翻前跑 `dyna issues check <docs> <状态> <号> --from=<现在>`。`<docs>` 指 `<项目目录>/docs/`（项目目录：`idea-loop:wiki-conventions` 的「项目目录」），`<主分支>` 取 `<项目目录>/DEVELOPMENT.md` 的「分支」节；没有 `DEVELOPMENT.md`，停下告诉人跑 `/idea-loop:setup`。

**多仓库项目**（`ISSUE_TRACKER.md` 有「仓库」表）：开场、实现、收尾照 [references/multi-repo.md](references/multi-repo.md)。**父/子 issue**：照 [parent-issue.md](references/parent-issue.md)。

## 开场

1. **在哪**：开在项目 clone 里（调度这样开）的，第 4 步自己建 worktree；已在只给你用的 worktree 里就用它；跟别的会话共用的，停下告诉人。
2. **认领**：读 issue 全文和评论（`dyna issues read <docs> $ARGUMENTS`；读哪条评论接上次，照 `idea-loop:issues` 的「评论」），`dyna issues show <docs> $ARGUMENTS` 看状态、PR、spec、分支（triage 阶段 `branch: null` 是正常的）。按状态走：
   - backlog：人在接手它。`dyna issues set <docs> triage $ARGUMENTS`，走 triage 会话；跳过 triage 照 [hand-back.md](references/hand-back.md)。
   - triage：人在接着评估，走 triage 会话。
   - in-design：走设计会话（调度开出来的就是它）。
   - todo：`dyna issues set <docs> in-progress $ARGUMENTS`，走 todo 会话。
   - in-progress、in-review：别的会话已经在做，照 [references/already-running.md](references/already-running.md)。
   - 已关闭：停下说明。
3. **归位**：用『会话管理』的「分组」把自己归到认领后状态对应的分组，标题改成「<仓库名>#<号> <标题>」；没有分组就跳过。
4. **自己的 worktree**（开在 clone 里才做）：`dyna worktree add <号>-<slug> --repo <clone> --base <主分支>`，照『会话管理』的「进自己的 worktree」进去。triage 会话不切分支（加 `--detach`），设计会话同；spec、设计、工单提交到 home（`idea-loop:wiki-conventions` 的「知识库落地」）；todo 会话 `show` 给了分支加 `--branch <它>`。

完成条件：会话在自己的 worktree 里、在当前路的分组里（没有分组就免），issue 状态是这条路认领成的那个。

## triage 会话

1. **先 grill，再起草**：输入是 issue 全文和分拣贴的证据评论；bug 走 [bug](references/bug-playbook.md)、功能与改进走 [功能](references/feature-playbook.md) playbook。照 [references/draft-spec.md](references/draft-spec.md) 的「先跟人谈清」：查清事实，有要人定的调 `idea-loop:grill` 谈清，再调 `idea-loop:to-spec` 写 spec、自校验、提交到 home；关掉、先放着也照它。
2. **设计**：不碰 UI 或已有摘要跳过；有「前端交互」照 [design-session.md](references/design-session.md) 判档：轻档写摘要去第 3 步；重档写档位并 `dyna issues set <docs> in-design $ARGUMENTS --comment=<home 提交号>`，收尾。
3. **交给调度**：`dyna issues set <docs> todo $ARGUMENTS --comment=<spec 已提交到 home <提交号>>`，去「收尾」。被拒时，照它说的还差什么回去补。

## 设计会话

照 [references/design-session.md](references/design-session.md) 调 `design-studio:uiux-design`。完成条件：冻结或轻档摘要提交到 home。`dyna issues set <docs> todo $ARGUMENTS --comment=<home 提交号>`，收尾。

## todo 会话

bug 走 [bug](references/bug-playbook.md)、功能与改进走 [功能](references/feature-playbook.md) playbook。home 里已有 spec 就读它；没有就调 `idea-loop:to-spec` 起草，上下文是 issue 全文和评论，再照 [references/draft-spec.md](references/draft-spec.md) 做，提交到 home。要把 issue 交回的（起草中冒出了要人定的；碰 UI 无摘要）照 [references/hand-back.md](references/hand-back.md) 翻状态，去「收尾」。spec 就绪后去「实现」。

## 实现

顺序是接分支 → 开 draft PR → 切工单 → 做，让 issue 从第一次写代码起就挂着 PR。

1. **接分支，开 draft PR**：照 [references/branch-and-pr.md](references/branch-and-pr.md)。完成条件：工作区站在 `issue/<号>-<slug>` 上，draft PR 已开（已有就跳过）。
2. **切工单**：spec 的 `<docs>/spec/<slug>/tickets/` 下已经有工单就跳过切票；没有就调 `idea-loop:to-ticket` 切。
3. **做**：调 `idea-loop:implement` 把工单做完；implement 全部落地后调 `idea-loop:pr-review`。要人拍板的就停下等人。人说合并时由 pr-review 合并；PR 合并后 issue 应已是 done，不是就 `dyna issues set <docs> done $ARGUMENTS`，然后去「收尾」。Linear 项目的 done 由集成推，核一次，不是就提醒人。转 ready、进 in-review 在这两个 skill 里。

## 先放着

人说先放着：照 [references/hold.md](references/hold.md) 做，去「收尾」。

## 收尾

issue 关了（done、canceled）、翻出了这一路（todo、in-design、triage），或先放着之后：

1. 调 `idea-loop:retro`：人批完候选、批了的 issue 开完、决定记录提交到 home 之后，才往下走。
2. 工作区里没有要留的改动、提交都已推上去；没推的先 `dyna git push`，要留的改动先问人。
3. **收回资源**：`dyna worktree remove <自己的 worktree> --repo <clone>`，先停 worktree 里的进程，再删 worktree（连 `.tmp/`）和本地分支。被拒就回第 2 步。
4. 用『会话管理』的「会话收尾」收尾自己，reason 写「#<号> done」这类一句话。

## 边界

- 只做这一个 issue。路上发现的别的问题，照 `idea-loop:issues` 的「开一个 issue」开出去。
- 任何时候停下问人，先照会话已加载的用户规则（`~/home/AGENTS.md`）的「停下问我」。两道题以上、或要先讲背景的，照 `idea-loop:grill` 的问法写在正文里；弹框只放一道短的单选题。讨论中冒出范围题（并进当前 PR 还是另开）时，读 [references/scope-question.md](references/scope-question.md)。
- issue 的状态只走 `issues`；分组只移动你自己。
