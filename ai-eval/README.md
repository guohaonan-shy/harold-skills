# ai-eval plugin

判断一次 AI 流水线的改动（提示词、模型、思考预算）有没有让产物变差：把候选放进产品自己的流水线，在一组固定样本上跑，用确定性断言加 Codex 判官打分，和存好的线上基线比，对着项目 `EVAL.md` 里写的准出标准判过或不过。

插件里不写任何项目的名字、路径或数字。项目的事实（命令、存放处、样本的问题类型、准出标准）只写在项目根目录的 `EVAL.md` 里，由 `eval-setup` 生成。

## 安装

```
/plugin marketplace add guohaonan-shy/harold-skills
/plugin install ai-eval@harold-skills
```

然后在目标仓库里调 `ai-eval:eval-setup`，生成 `EVAL.md`。

插件从本仓库的 `release` 分支安装：`main` 有改动时每日发版把它往前推并升插件版本，`/plugin update` 拿到新版。

## 报数口径

报告里的数字按同一套口径写，规则只在 `references/reporting-rules.md` 里写一次：门槛对线上基线、pass¹ / pass³ 带定义、平台报错先重跑到零再算数、差别看区间、跑完报实际花费（跑前不设费用同意卡点）。`EVAL.md` 的「跑基线」「两段式实验」两节各写一条「平台报错怎么重跑」的命令，eval-run 和 eval-baseline 在比较前用它；已有 `EVAL.md` 缺这两项时，`eval-setup` 会点名补。

## 依赖

下面两样是插件声明的依赖，不抽象成可替换的后端：

- **PostHog**：存样本（dataset）和判官 scorer 的定义。读 LLM analytics 需要 `POSTHOG_PERSONAL_API_KEY`，凭据的位置写在项目的 `EVAL.md`「费用与额度」。
- **Codex**：当判官。每个 scorer × 样本起一次全新的 `codex exec`，判官走 Codex 订阅，调用环境里会扣留 `OPENAI_API_KEY` 和 `CODEX_API_KEY`。

## Skills

| Skill | 什么时候用 | 用法示例 |
|---|---|---|
| `ai-eval:eval-setup` | 第一次在项目里用、或评测的存放处、用户任务、判官配置、准出标准有变 | 「给这个项目建 `EVAL.md`」：读项目的代码和文档，写出 `EVAL.md`，读不到的列成待确认清单问你 |
| `ai-eval:eval-run` | 改一个 AI 任务的提示词、模型或思考预算 | 「我要改摘要任务的提示词，跑一次实验」：先评估现有样本和指标看不看得出这次改动，再开两段式实验（比较前先把平台报错重跑到零）、诊断、写带 pass¹ / pass³ 的报告，放量前核对基线 |
| `ai-eval:eval-replay` | 改多轮对话里的某一步（工具定义、说明文字、某一轮的提示词、模型参数），想在真实对话上比线上写法和新写法 | 「给退款工具加一个 `reason` 参数，在真实对话上比一下」：照它在项目里写一个只回放那一步的脚本，跑出结果文件，再用 `replay-stats` 算每个变体的 pass¹ / pass³、对基线的差、按会话分组的 95% 区间和「变好 / 变差 / 持平」（通过率和分数方向相反时是「冲突」，交人判断） |
| `ai-eval:eval-samples` | 看每个 case 有几个样本、往评测集加样本或期望 | 「数一下覆盖」「加一个超长输入的样本」：数出缺口、逐条提议，你同意才入库 |
| `ai-eval:eval-baseline` | 候选全量上线后升基线、新用户任务建第一份基线、加了样本之后补基线 | 「候选全量上线了，升基线」：按新的生产配置重跑基线，跑完报实际花费并把触发清单交你逐条判 |
| `ai-eval:eval-judge` | 实验到了判官这一步、重判某几个 scorer 或样本、结束判官会话 | 「重判 `tone` 这个 scorer」：生成判官任务、起判官、还原分数 |
| `ai-eval:eval-metrics-review` | 一个用户任务接入评测之前、改了判官 scorer 之后、判官的分总是不稳 | 「审一下这个用户任务的判官」：出保留、改写、挪成确定性断言、删掉四种结论的表，交你拍板 |

## 目录

- `skills/`：7 个 skill。
- `references/`：跨 skill 共享的插件级参考文件——`reporting-rules.md`（报数口径：门槛对线上基线、pass¹ / pass³ 带定义、平台报错先重跑、差别看区间、跑完报实际花费；eval-run、eval-baseline 比较前引它，eval-replay 报数时引它，各 skill 交回花费时引它）、`judge-format.md`（判官用到的文件格式）、`judge-prompt.md`（判官的固定提示）。各 skill 自己的 skill 级参考文件放在各自目录下的 `references/`（即 `skills/<skill>/references/`），目前有 `eval-run/references/diagnose-and-report.md`（术语、诊断分流与报告分析写法）和 `eval-metrics-review/references/audit-table-example.md`（审核表示例）。
- `scripts/`：判官流水线（`judge-pack` / `judge-run` / `judge-validate` / `judge-settle` / `judge-launch` / `judge-agreement`）、配对统计 `paired-stats`、回放统计 `replay-stats`（读回放脚本写的结果文件，算 pass¹ / pass³ 和对基线的分组重抽区间；还有平台报错行就拒绝出数）、覆盖统计 `coverage`、`read-json`，每个脚本旁有同名的 `.test.mjs`；`no-project-leak.test.mjs` 守着插件里不出现任何项目的名字和领域词，`reporting-rules.test.mjs` 守着 skill 在该引报数口径的步骤引它、没有把规则重抄一遍，`post-run-cost.test.mjs` 守着全插件不设跑前费用同意卡点、跑完报实际花费且保留非费用人工审批，`eval-replay.test.mjs` 守着 eval-replay 的八条完成条件、结果文件的行形状和统计命令都在。

跑测试：

```
node --test 'ai-eval/scripts/*.test.mjs'
```
