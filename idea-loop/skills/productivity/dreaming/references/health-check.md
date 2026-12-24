# 设备级健康度巡检

全部项目对账完、收尾前跑一次；人说「只跑健康度」时只跑这一段。数字、红线和每行的建议处置都由 `dyna trace health` 算好，这里照它的输出出表、执行、提交，不自己算，也不改它给的处置。中间物放 home 的 `.tmp/dreaming/<YYYY-MM-DD>/`（和记忆那张表同一个目录）。

1. **体检**：`dyna home where --project harold-skills` 取 `projectDir`，跑 `dyna trace health --snapshot <projectDir>/docs/records/health-weekly.jsonl --write --json`，输出存成 `health.json`。`where` 或命令报错，这一部分算没跑成，记下原因，跳到第 5 步。完成条件：退出 0，快照文件里有当天那一行。
2. **出表**：写 `.tmp/dreaming/<YYYY-MM-DD>/health-proposal.md`：`# 提议表 <日期>`，一节 `## 健康度`，表头照 [proposal-table.md](proposal-table.md) 的五列，`proposal_rows` 每条原样抄成一行；一条都没有就写一行 `无`。过 `dyna dreaming table submit <表>`。完成条件：退出 0。
3. **执行**：每一行按它的建议处置做，不等人：

| 建议处置 | 怎么执行 |
|---|---|
| `开 issue：健康度` | 按类开，每类一条：这一节里同类的行并成一个 issue，标题照下面的表。照 `idea-loop:issues` 的「开一个 issue」跑 `dyna issues new <projectDir>/docs <这一类的标题> <正文文件> --repo=guohaonan-shy/harold-skills`（它按标题查重）：正文逐行写这一类每一行的对象、发现、证据，和这是 `dyna trace health` 周常巡检出的。它报已有同标题的 open issue #N，就把同样的内容用 `dyna issues note <projectDir>/docs <N> <正文文件>` 评论在 #N 上，不另开 |
| `提名消融` | 把「证据」里的文件逐个记进本次汇报的「减法消融候选」，每个附 `dyna eval ablate <路径>` 手跑提示；再照上一行的开法汇总开一条 issue，标题 `健康度：30 天零读取的 reference`，列全部路径和命令，不逐个文件开。不删文件，不跑消融 |
| `提醒换代` | 本次汇报单列「换代对照提醒」：当前主力模型、上次换代对照的模型和日期（或还没跑过），明确区分入口——新模型平替选型走 `/idea-loop:model-bench`，主力底线模型整体换代再走 `/idea-loop:evolve`。不开 issue，不跑对照 |
| `仅记录` | 数字已在快照里；本次汇报的健康度摘要带一句，不开 issue |

`开 issue：健康度` 的行按「对象」的开头分类：

| 对象开头 | issue 标题 |
|---|---|
| `dyna 子命令` | `健康度：dyna 子命令报错过多` |
| `手写` | `健康度：手写命令绕过 dyna` |
| `项目` | `健康度：项目会话趋势超过红线` |

   某一行执行失败（开 issue 失败），照 [proposal-table.md](proposal-table.md) 执行段的「没执行成的行」处理，其余的行照常做完。完成条件：每一行都执行了或记为没执行成。
4. **提交快照**：`dyna home commit "dreaming：<日期> 健康度巡检" <projectDir>/docs/records/health-weekly.jsonl`，只提交这一个文件。报「home 没推上去」不算没提交成，汇报里带上这一句。
5. **汇报与推送**：本次汇报加「健康度」一段：开出去的 issue 编号、减法消融候选、换代对照提醒、`仅记录` 的摘要。`should_push` 为真时，收尾推送带一句健康度摘要（照 [proposal-table.md](proposal-table.md) 的「收尾」）；为假不因健康度推送。中间物照同一节的「中间物何时删」。
