---
name: to-spec
description: 把当前上下文（一场讨论，或一组复现过的 issue）写成一份 spec。讨论收尾要落成 spec 时用。
---

把当前上下文和你对代码库的理解综合成一份 spec，交付是写好并提交到 home（`dyna home commit`）的 `docs/spec/<slug>/<slug>.md`。不访谈，只把已知的写下来。综合时发现思考本身有洞，停下，调 `idea-loop:grill-with-everything` 把洞问清，spec 只写问清了的。

spec 只给下游 agent 读；人读第 5 步写在会话里的那一段。

## 过程

1. **开工**：issue tracker 见项目目录 `ISSUE_TRACKER.md`（没有就让人先跑 `/idea-loop:setup`）。调 `idea-loop:wiki-conventions` 和 `idea-loop:issues`；`<docs>` 指 `<项目目录>/docs/`（`idea-loop:wiki-conventions` 的「项目目录」）。先跑 `dyna spec check <docs>`，报的问题照 `idea-loop:issues` 处理；结构报告只管这次写的 spec，老 spec 的不处理、不挡路。完成条件：除老 spec 的结构报告外无未处理报告。

2. **落 raw**：上下文里有跟人的讨论才写，照 [`references/raw-template.md`](references/raw-template.md)。

3. **探代码并谈 seam**：没探过就先探，每条现状说清在哪、何时查的（调 `idea-loop:verify` 核）。改给 agent 读的文档时读 [`references/agent-docs.md`](references/agent-docs.md)。有 `GLOSSARY.md` 照 `idea-loop:wiki-conventions` 的「术语表」命名，有 ADR 就守它。涉及用户交互、核心路径或服务端行为且有 `OBSERVABILITY.md` 时，先调 `idea-loop:observability` 读线上现状与既有埋点；没有就跳过，spec 各节（含实现决策、测试决策）都不提档案和埋点。seam 是测试观察行为的公共边界，优先复用、取最高一层、越少越好（理想一个），每个写清能抓到什么、漏掉什么；人在场摆给人确认，不在场自己定，写进「测试决策」。

4. **写 spec**：写进 `docs/spec/<slug>/<slug>.md`（slug 全局唯一、异于 transcript）。frontmatter：`type: spec`、`tags`、`summary`（≤60 字）、`related`（挂 `"[[<transcript-slug>]]"` 及相关 spec/ADR，无则 `[]`）、`issues`（覆盖的 issue 号，无则照 [`references/no-issue.md`](references/no-issue.md)）；spec 没有自己的状态，走到哪只看覆盖的 issue。正文 `# <标题>` 后照 `<spec-template>`。完成条件：模板每节有内容或写明「不涉及」。

5. **交 spec**：在会话里给人写一段「现状 → 目标 → 要你定」（要人定的每件事照 home 固定文案的「要我定的事写成一道题」，没有就写没有；证据照 `idea-loop:evidence`）。点名还剩的 `> 需要 grill` 与 `### 待定`（留在 spec 里由 triage 定完删掉，翻 todo 时命令会核，见 `idea-loop:issues` 的「状态」）；人在场就在这里接着定。最后跑 `dyna spec index <docs>`。完成条件：会话里有现状、目标、要你定，还剩的标记都点了名，索引已刷新。

6. **提交并收工**：照 [`references/land-on-main.md`](references/land-on-main.md)。完成条件：spec 已进 home，人知道它到了哪个状态。

<spec-template>

以下每节的「给下游什么」是写这一节的依据，不写进 spec。

开头（标题下，还有没问清的洞才写）：`> 需要 grill：<为什么>`。

给下游什么：这份 spec 还没定稿，issue 翻 todo 前它要被删掉。

多仓库项目（`ISSUE_TRACKER.md` 有「仓库」一节）加 `## 涉及仓库`：`references/multi-repo.md`。

## 问题陈述

给下游什么：用户现在遇到什么问题，下游照它找代码、定验收。用户视角，不是「我们要建 X」；每个问题一个小节，只写文字：测了什么、看到什么、本该是什么，带一个具体例子，原因写在同一段里，一条原因对应一处证据。没复现的句末标「（未复现：卡在哪；依据：…）」，只用于人确认过不复现的；复现推翻了先前的说法，写「修正：原先认为 X，实测是 Y」。新功能写哪里不够用。失败输出、堆栈、查询语句、整段日志放文件，小节末尾写「复现材料：`<路径>`」。

## 方案

给下游什么：改完用户得到什么，以及怎么做的全貌，按这四点写：

1. 先写用户最终得到什么、由哪些输入决定，再写做法；
2. 选项差在用户能感到的地方，只差内部结构的不是选项；
3. 每个选项牵出的中间状态写全；
4. 改了方案，测试表同步改。

同一行为的其他入口（页面、接口、调用方）逐个标纳入还是排除，排除的写理由，只在这里列。

有 `OBSERVABILITY.md` 才写（没有就跳过，见第 3 步）：涉及第 3 步那几类的，埋点、日志、指标与看板逐样写变动，不涉及的写不涉及。

涉及界面改动时读 [`references/ui-spec.md`](references/ui-spec.md)：只有需要精细 UI 设计才加唯一子小节 `### 前端交互`（命令靠有没有这一小节判断 spec 碰不碰 UI，开头标「待补图」）；不涉及的不写，局部 UI 修正也不写。

## User Stories

给下游什么：这个特性每一面的期望行为，`idea-loop:pr-review` 的 Spec 轴逐条对，目标用例的 `goal_from` 指它。一个编号列表，每条：

1. 作为 <角色>，我想要 <能力>，以便 <收益>

按场景分组，编号在每个场景内从 1 开始，别处引用写「场景名 + 编号」。只修问题、不加能力的 spec：每个问题一行「期望行为」，编号跟「问题陈述」的小节对上。

## 实现决策

给下游什么：已经定下的决定和它的依据；还要人定的题。

模块、接口、schema、API 契约、具体交互这类决定；不写文件路径和代码片段。照用户规则 `~/home/AGENTS.md` 的「思考与决策」判：落在「只由我做」「停下问我」里的写成 `### 待定：<要定的问题>`（含选项与推荐，人定后删「待定」）；其余自己定并注明目标原文与依据（靠着没证实的说法的，先调 `idea-loop:verify` 写结论和证据），边缘情形在此定好。兜底、降级、重试、空值保护、原型片段或碰 UI，再读 [`references/decisions.md`](references/decisions.md)。

## 测试决策

给下游什么：怎么证明做对了，`idea-loop:to-ticket`、`idea-loop:tdd` 和执行方照它选仪器。过一遍下表，只写这次碰到的行、各自怎么验；写不出仪器就是还没想清楚要改什么。

| 变的是什么 | 仪器 | 本次 |
|---|---|---|
| 纯逻辑、数据转换、状态机 | TDD 单元测试 | |
| API 契约（路由、schema、序列化） | TDD API 测试 | |
| DB schema、迁移、并发与事务语义 | 真 DB 测试 | |
| LLM 行为（prompt、工具上下文、workflow 升级） | eval pipeline / benchmark，见 [`references/llm-eval-gate.md`](references/llm-eval-gate.md) | 跑前冻结准出（见左）；skill 改动写「见杠杆诊断各处的验证」 |
| 视觉正确性 | `design-studio:designer-master` 下限检查（1–2 轮三路分流）+ 合并前验收（`design-studio:check-acceptance`），见 [`references/ui-spec.md`](references/ui-spec.md) | |
| 端到端用户路径 | 浏览器端到端测试 | |

前三行能先写红测试，走 TDD（`idea-loop:tdd`）；后三行换对应仪器；prompt 产出的结构（schema、字段、枚举闭集）走 TDD；工具用目标项目自己的。然后写：

- **seam**：第 3 步定下的那几个。
- **增量功能测试**：新行为的黑盒验收，用户视角、可证伪，写成前置 / 步骤 / 期望 / 覆盖（场景名 + 编号），标明落在哪个页面。
- **照着谁写**：仓库里同类测试的先例。

## Out of scope

给下游什么：明确不做的事，下游不顺手做。

## 关联

给下游什么：跟别处的关系：raw 素材、相关 spec、相关 ADR；相邻还没完成的 spec 与 issue：查过，写明有没有重叠、谁先谁后，没有写「无」。

</spec-template>
