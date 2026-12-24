---
name: growth-diagnose
description: 产品增长三路只读诊断（四维漏斗与脱敏切片、满观察窗上线改动复盘、用户反馈与问卷主题聚类、可选社媒痛点采样）：做产品增长诊断、分析留存与付费转化、总结问卷反馈或产出 gtm-memory.md 更新建议时用；查单次报错、事件次数、埋点定义或维护看板用 observability。
---

对当前项目执行一次纯只读、可复用的三路产品增长诊断。交付：一份固定 4 节的纯 Markdown 报告（默认 `/tmp/growth-diagnose/<YYYYMMDD-HHMM>/report.md`，调用方可指定路径），以及会话末尾交回的 1 屏速览与报告路径。

全程保持只读：产出的候选项、issue 草稿与商业记忆更新建议全部写进报告，交由人或调用方确认后处理；业务代码、issue、线上看板与 `<项目目录>/docs/reference/gtm-memory.md` 保持原状。

## 可选输入

调用方可按需传入以下参数；未传时使用默认值：

- **输出路径**：默认 `/tmp/growth-diagnose/<YYYYMMDD-HHMM>/report.md`。
- **时间窗**：默认近 28 天基线，外加近 7 天对比上 7 天。
- **信号范围**：默认全跑三路（产品指标与改动复盘、用户反馈与问卷、社媒痛点）；可指定只跑其中几路。
- **数据输入形态**：每路支持在线连接器，以及**文件路径**（导出文件）、**粘贴文本**与**项目内已有文件**；缺在线源时的处置统一按 [references/signal-playbook.md](references/signal-playbook.md) 第 4 节判定。
- **社媒目标**：关键词或目标社区；未传时尝试从项目 `PRODUCT.md` 提炼明确产品词。

## 第 1 步：读项目上下文与确认只读范围

调 `idea-loop:wiki-conventions`（看「项目目录」）定位 `<项目目录>`，按需读取三份文件（不存在就记入缺失项并继续，不阻断诊断）：

- `<项目目录>/OBSERVABILITY.md`：存在时调 `idea-loop:observability` 认数据源、连接器与口径；不存在时探测当前会话可见连接器，无可用在线源时按 [references/signal-playbook.md](references/signal-playbook.md) 第 4 节处置，并在降级说明里指引起草 `OBSERVABILITY.md`。
- `<项目目录>/docs/reference/gtm-memory.md`：读取上期基线、ICP/反 ICP、已验证阻力与 14 天实验台账；不存在时继续诊断，第 4 步产出完整四节初版草稿。
- `<项目目录>/PRODUCT.md`：可选，用于提炼产品定位、产品名与目标社区。

完成条件：列出已读上下文文件、缺失项及原因、本轮要跑的信号路数与时间窗。

## 第 2 步：采集三路只读信号

采集前先读 [references/signal-playbook.md](references/signal-playbook.md)，按其中的防坑判别逐路采集；调用连接器照『调用 MCP』能力（`dyna runtime show 调用 MCP`），互不依赖的查询尽量并行执行：

1. **产品指标、脱敏切片与满窗改动复盘**（产品分析连接器 + 可选只读业务库）：先核真实 schema 与采集连通性，区分「采集断流」与「无业务流」；拉取四维漏斗（获客 / 激活 / 留存 / 付费）及剔除挂机段后的有效使用时长；转化率或留存率波动先过**分母稳定判别**；有只读业务库时按核心分层抽样对比并强制替换为**脱敏代号**（如 `Paid-1`、`PowerFree-1`）；对照 `gtm-memory.md` 第 4 节实验台账，仅复盘**已上线且满观察窗（默认 14 天）**的改动。
2. **用户反馈与问卷主题聚类**（产品分析问卷 / 应用内反馈或 `OBSERVABILITY.md` 登记的反馈源）：先按 [references/signal-playbook.md](references/signal-playbook.md) 第 4 节判定是否为「采集断流」或「未启用」（后者跳过）；有数据时汇总新增原文、评分分布与关闭率，并聚成可行动主题。
3. **社媒用户痛点采样**（可选软依赖 `dyna research`）：目标社区 / 产品词明确且 `dyna research` 可用时采样近 7 天真实痛点与竞品对比；不可用或无明确社区时按 [references/signal-playbook.md](references/signal-playbook.md) 第 4 节处置（不阻断前两路）。

完成条件：每路信号均归类为「已采集（带数据源 / 提供材料、时间窗与原始数字 / 原话出处）」或「已跳过（明确写清采集断流 / 未启用 / 无连接器 / 鉴权失败 / 缺 Key）」；所有用户切片均已完成脱敏代号替换，无真实邮箱、姓名、生产 UID 或可识别订单号。

## 第 3 步：防坑核验与问题分级

只把有数据或用户原话证据撑着的真实问题列入候选清单，按 `P0 / P1 / P2` 分级（判据见 [references/signal-playbook.md](references/signal-playbook.md)）：

- 漏斗转化率或留存率变化须注明分母是否稳定；分母异常波动先作为爬虫噪音或采集断流排查项处理。
- 问卷小样本评分抖动不单独立项，以多条收敛的开放文本主题作为高权重证据。
- 满观察窗改动符合预期的只记入记忆更新建议，未生效或引发退化的升为候选行动项。
- 每条候选写明信号出处、押注指标与建议去处；每条 `P2` 项按 `idea-loop:issues`「正文」格式附 issue 草稿（仅补增长诊断专属要求：内容全脱敏、`从哪发现` 标注 `growth-diagnose 诊断（<YYYYMMDD-HHMM>）`）。

完成条件：每条候选均带证据出处、分级依据与押注指标，无未验证推测混入，且所有 `P2` 项均已按 `idea-loop:issues`「正文」格式附齐脱敏 issue 草稿。

## 第 4 步：起草 `gtm-memory.md` 增量或初版

读 [references/report-and-memory-templates.md](references/report-and-memory-templates.md)：

- 项目已有 `gtm-memory.md`：只列本轮新增或变更的基线、ICP/反 ICP、已知阻力与实验台账行，保留原有结构与未变内容。
- 项目缺 `gtm-memory.md`：产出完整四节初版草稿（核心基线与当前主瓶颈、ICP/反 ICP 与真付费画像、用户原话与已验证阻力、需求与实验效果台账），交由人或调用方确认后落盘。

完成条件：草稿覆盖全部四节语义，所有用户原话与分层事例均已脱敏，且未直接改写项目目录中的原文件。

## 第 5 步：落盘报告并交回 1 屏速览

按 [references/report-and-memory-templates.md](references/report-and-memory-templates.md) 的固定 4 节纯 Markdown 模板（无 JSON 壳）写入报告文件（默认 `/tmp/growth-diagnose/<YYYYMMDD-HHMM>/report.md`）：

1. 1 屏速览
2. 分级候选清单
3. `gtm-memory.md` 增量更新建议
4. 未采集与降级说明

在会话末尾直接贴出精简版 1 屏速览与报告绝对路径；收尾前自检业务代码、issue、线上看板与原 `gtm-memory.md` 均未改动。

完成条件：输出路径上的报告文件可读、含全部 4 节纯 Markdown，会话交回包含 1 屏速览与报告路径。
