---
name: dreaming
description: 知识库、记忆和术语表跟代码的对账：提议该订正、归档、删除的内容。人要对账、说文档过期了、或说 dreaming 时用。
---

文档写下时是对的，代码往前走了，没人回头改。这个 skill 拿每份文档的自我陈述去撞真实的代码和 PR 状态，判处置。**每一行都按它自己的建议处置执行**，提交进 home，没有一行等人回：定时跑完终端就关，人的回话没人接。只有执行失败的行才摆给人。

**dreaming 只编排**：起环境、派工、汇提议表、执行并提交 home、没执行成的行做小表与推送。文档对账由专职 agent 做，提议段里只读，只写自己的中间物。

先调 `idea-loop:wiki-conventions`（项目目录、frontmatter、死链检查、术语表都按它）和 `idea-loop:issues`（issue 的状态；spec 了结与否）。

## 纪律

- **代码的核实对 `origin/<基准分支>`**，不对本地工作树：本地会落后，在落后的树上判「未实现」就是误判；派给 agent 的是下面新切的 worktree。
- **每个判定都靠这一次跑出来的证据**，不凭记忆、不凭文档自己的旧结论。存疑就留着不动。
- **扫描范围**：项目目录的 `docs/`、`GLOSSARY.md`、`REVIEW.md`，代码仓库里各插件的 references；`docs/design/` 与 `DESIGN.md` 不对账；**绝不直接改业务仓库的代码或 `AGENTS.md` / `CLAUDE.md`**，但每项目对代码 worktree 跑只读 `dyna spec skill-lint`（超标/断链只开去重 issue），并只读巡检 home 地图与 skill 噪音（做法见 [references/per-project.md](references/per-project.md)）。

## 记忆一段（在提议段之前）

设备上只有一份记忆（home 的 `memory/`）。全量调用时先整理它：量根索引、把项目事实挪进项目目录、直接提交到 home；步骤照 [references/memory-tidy.md](references/memory-tidy.md)。判出能机械化的交给 worker，做法见 memory-tidy。这一段开在 home 里也能跑，不需要 `DEVELOPMENT.md`；home 或它的 `memory/` 不存在就跳过。

## 逐个对账项目（在记忆一段之后）

照项目清单（home `AGENTS.md` 的 `## 项目`）的顺序，每个项目做 1–3 步，全部做完做第 4 步；做法见 [references/per-project.md](references/per-project.md)。

1. **取项目**：`where --project <名字>` 拿项目目录；把登记的本地 clone 同步到 origin 最新，从 `origin/<基准分支>` 在 home 的 `.worktrees/` 下切一个 worktree（不动人在 clone 里的工作），对完删掉。基准分支取 `<项目目录>/DEVELOPMENT.md` 的「分支」节。完成条件：项目目录和代码 worktree 都在。
2. **对账**：下面的「流程」。`<docs>` 指 `<项目目录>/docs/`，对的是这个 worktree 里的代码。完成条件：每一行都执行了或记为没执行成，提交已进 home；汇报写每个项目提交了几行和提交号。
3. **重写项目地图** `projects/<名字>/AGENTS.md`，不超过 2000 字，`commit` 到 home（内容没变就没有提交）。
4. **重写设备地图**：只改 `~/home/AGENTS.md` 的「## 设备地图」一节，不超过 2000 字；「## 项目」一节由 setup 维护，不改。随后做只读的 home 体检与 skill 噪音巡检（不自动删文件）。
5. **收机械化 PR**：全部项目做完后收 worker 交回的 PR，照 memory-tidy。
6. **设备级健康度巡检**（收尾之前）：跑 `dyna trace health`，出 `健康度` 一节、过校验、执行、把快照提交进 home，做法和完成条件见 [references/health-check.md](references/health-check.md)。

跑不了的项目（本地 clone 不在、fetch 失败、`where` 报「还没搬」）跳过，汇报里写一行原因，不挡后面的项目。有项目没对完，这次就不算成功，汇报里写明哪个。人手敲时（会话开在某个项目的代码 worktree 里）只对这一个项目做 1–3 步。开在 home 时项目自己的 hook、`.mcp.json`、`.claude/skills` 都不加载，对账只用 idea-loop 自己的工具。

## 流程：提议段，之后执行

**提议段**，只读不写：

1. **起环境**：上一节第 1 步的 worktree 就是环境；中间物放 home 的 `.tmp/dreaming/<YYYY-MM-DD>/<名字>/`。
2. **retro 候选**（自己做，不起 agent）：候选池里出现 ≥ 3 次的，照 [references/retro-candidates.md](references/retro-candidates.md) 摆进提议表；照建议处置开成 issue，不改 skill。
3. **派工**：照运行环境的『子代理』能力（`dyna runtime show 子代理`，由运行环境按角色选 provider、模型与思考强度）起 `idea-loop:adr-reconciler`，只给指针（项目目录和代码 worktree 的绝对路径、基准分支、中间物目录、范围；kickoff 第一行写「先读 `<插件根目录>/runtime/worker-contract.md`」）。它做 spec → ADR：判 spec 上线没有、起草 ADR、标被取代的 ADR 小节、找漏网的工单，顺带查 `docs/domain/`、参考手册、`GLOSSARY.md`、`REVIEW.md` 的过期，方法在 [references/docs-reconcile.md](references/docs-reconcile.md)；交回 `rows-docs.md`（`文档` 一节）。
4. **汇提议表**：把它交回的行和 retro 候选的行并成一张表；开头的说明行、各类行的处置闭集、怎么摆给人，照 [references/proposal-table.md](references/proposal-table.md)。先过 `dyna dreaming table submit <表>`，退出码 0 才往下走。完整表是执行段的输入和提交消息正文的来源，不摆给人。完成条件：校验通过。

**执行段**（汇提议表后立刻做）：照 [references/proposal-table.md](references/proposal-table.md) 的「执行段」，按完整表里每一行自己的建议处置执行，改动照 `idea-loop:wiki-conventions` 的「知识库落地」`commit` 到 home。执行段不拆给 agent。提交前照该 reference 的「提交前检查」过一遍；没过就不提交，改动留在工作区。

**没执行成的行**（有才有）：那一行的改动从工作区撤掉，不进提交；在会话里按节摆成一张同提议表形状的小表；用『推送』通知人。人不回，不挡什么，下次对账这些行会再出现。

**收尾**（何时推送、回滚、中间物清理、重跑）：照 [references/proposal-table.md](references/proposal-table.md) 的「收尾」。

人说只跑某一部分（只跑记忆、只跑 spec → ADR、只跑 retro 候选、只跑健康度）：照 [references/partial-runs.md](references/partial-runs.md)。
