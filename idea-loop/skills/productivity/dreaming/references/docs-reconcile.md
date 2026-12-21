# 文档对账：spec → ADR

文档写下时是对的，代码往前走了，没人回头改那一行。这份是 `idea-loop:adr-reconciler` 的工作方法：拿每份文档的自我陈述，去撞真实的代码和真实的 PR 状态，判处置；提议表里的行怎么写见 [proposal-table.md](proposal-table.md)。表里的每一行都按它的建议处置自己执行，闭集里没有要人回话的处置：两种做法都说得通时，自己挑推荐的写进「建议处置」，另几种写进「选项」；拿不准的不出行（存疑就留着不动）。

## 纪律

- **PR 编号要交叉核对标题。** grep `#\d+` 会抓到 hex 色值（`#2563eb`）和文档内部的任务编号，按这种编号读 PR 照样返回一个看起来合理的无关 PR；PR 标题与文档主题对得上才算。
- **spec 了结与否看它 `issues:` 里的 issue**（`dyna issues read <docs> <号>`，`<docs>` 是 `<项目目录>/docs/`），spec 自己没有状态：`issues:` 里的 issue 全关了才算了结。有 issue 在 backlog 的 spec，不做年龄判定：年龄分不出被遗忘和被故意放着。issue 在 `triage` / `todo` 的还没开工，只看它在这个状态停了多久（提议人去评估、去派，或把 issue 放回 backlog），不判实现；在 `in-progress` / `in-review` 的实现正在进行，同样不判。
- **每个判定都靠这一次跑出来的证据**，不凭记忆、不凭文档自己的旧结论。存疑就留着不动。

## 扫描范围

知识库（`docs/`）、`GLOSSARY.md`、`REVIEW.md` 在项目目录，代码在代码 worktree：写进文档的代码物去 worktree 里查，文档的改动落在项目目录。主要：`docs/spec/` 的每份 spec 与它的 `tickets/`、`docs/adr/`。次要：`docs/domain/`、代码 worktree 里各插件的 references（参考手册）、`GLOSSARY.md`、`REVIEW.md`。`adr-reconciler` 与无人值守 dreaming **仍绝不直接修改业务仓库里的 `CLAUDE.md`、`AGENTS.md` 或代码**（业务仓库的 `AGENTS.md` 体积/断链与 `SKILL.md` 字数体检由 [per-project.md](per-project.md) 跑只读 `dyna spec skill-lint` 并在超标时开去重 backlog issue；dreaming 不清代码注释；成片的存量注释违规，开一个 issue 做一次定向清理）。`docs/design/` 与 `DESIGN.md` 不对账。

## 判定可证伪

每份 spec 判三档之一并附证据：`已实现`（找到文档承诺的主要代码物，附 1–2 条路径）· `部分实现`（说清有什么、缺什么）· `未实现`（说清搜了哪些关键词和路径）。做法：从正文抽出它承诺的具体代码物（组件名、API 路径、DB 表 / 列、prompt 模块、feature flag），实际 Grep / Glob 去查。文档太抽象、没有可查的代码物，判 `无法机械判定` 并写明原因。

## 几种情况怎么处置

| 情况 | 信号 | 处置 |
|---|---|---|
| spec 已实现 | 代码物在树上 / PR 已合并且标题对得上 | 写 ADR → 删整个 spec 目录 |
| spec 部分实现 | 有的在、有的缺 | 已完成的写 ADR，剩下的留一份小 spec；剩下的无限期不做，提议把它覆盖的 issue 放回 backlog |
| spec 确认不做 | 人确认（不从超时推断）；`issues:` 里的 issue 关成 `canceled` 就是人已经确认 | `写 ADR 未采纳删 spec`：写 ADR（未采纳，带 why-not）→ 删整个 spec 目录 |
| spec 说 X，代码是 Y | 代码物在，形态对不上 | `报警`：文档在撒谎，比过期危险。执行时在目标仓库开一个 backlog issue，写两边各是什么（文档说什么、代码是什么）；spec 与文档都不动 |
| domain / reference 与现状不符 | 引用的表 / 字段 / 接口已改名；`REVIEW.md` 的命令已不存在 | 订正，不删 |
| 已机械化规则可收拢 | 项目目录的 `RULES_MAP.md` 已启用且 `dyna home rules-map check` 通过校验，其中某条已机械化检查在 `docs/domain/`、`REVIEW.md` 或项目目录文档中仍有完整重复散文 | `订正`：仅以 `RULES_MAP.md` 中通过校验的检查条目为依据（不凭猜测删改），把项目目录内的重复文字约束收拢为一行检查命令或测试文件引用，只保留自动化抓不到的边界与暗坑；若重复散文落在业务代码仓库的 `AGENTS.md` / `SKILL.md`，不直接改代码仓，改按 `报警` 查重开 `backlog` issue |
| 插件 `references/` 体积超标（#618 减法消融提名） | 代码 worktree 里某插件的 `references/` 目录总体积 > 50 KB，或单个参考文件 > 15 KB（零成本静态 `stat` 体积检查） | `提名消融`：仅在提议表/汇报里记一条 `#618` 减法消融候选（证据写路径、字节数与可供人按需手跑的 `dyna eval ablate <路径>` 命令提示）；**绝不在每周 dreaming 里直接跑付费的 `dyna eval ablate` 消融回放，也不直接删文件** |
| `GLOSSARY.md` 与现状不符 | 词条的定义跟代码对不上；词条说的概念在代码里已经没了；`_Avoid_` 里的词出现在新代码或新文档里 | 定义对不上就订正定义（`订正`），概念已经没了就删词条（`删除`）；起名、改名、新增词条仍只由人，在 `idea-loop:grill-with-everything` 里。`_Avoid_` 里的词出现在新文档里，订正的是那份文档，不是词条；出现在代码里，`报警`：开一个 backlog issue，写哪个词、出现在哪、该用哪个 |
| 新 ADR 推翻某个生效 ADR 的一节 | 写新 ADR 前搜 `docs/adr/` 的同话题旧决策 | 按小节标注取代（见 [adr.md](adr.md)） |
| 漏网的工单 | `docs/spec/<spec-slug>/tickets/` 里还躺着、对应 PR 已合并（读 PR 状态，标题对得上） | 删除 |

起草 ADR 的格式与小节取代按 [adr.md](adr.md)；提议段只把 ADR 草稿放进提议表指向的文件，不写进 `docs/adr/`。删 spec 是删它整个目录（含 `tickets/` 和 `assets/`）；`assets/` 里 ADR 要引的证据图先挪到 ADR 旁边，这一步在执行段做。
