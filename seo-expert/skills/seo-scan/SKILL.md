---
name: seo-scan
description: 跑一次 SEO 扫描。定时触发时用；人要手动扫一次站点、或按方向跑几个时用。
argument-hint: "[<方向>...]（不给：按节奏挑；给了只跑这几个：technical pages keywords backlinks geo results）"
allowed-tools: Read, Write, Edit, Bash(git rev-parse:*), Bash(git check-ignore:*), Bash(mkdir:*), Bash(date:*), Bash(wc:*), Bash(dyna seo:*), Bash(cp:*), Bash(node -e:*), mcp__openseo__whoami, mcp__openseo__get_project_context, mcp__openseo__update_project_context, mcp__openseo__find_serp_competitors
---

一次扫描：挑方向，每个方向起一个子代理并行查，合并结构化发现清单 JSON（`<运行目录>/findings.json`），写研究日志，跟进已有外联，并每 3 天落盘一份效果报告到项目台账目录。发现是否需要进一步处理交由调用方决定。

可能没有人在场（定时触发）：任何一步缺数据，记下来接着往下走，直到「交回」。只有四种情形停下：开场的三种，和「缺口关卡」里要用的项目信息缺了（等人确认）。

`dyna seo` 的命令输出 JSON 到 stdout，出错退出码 1、原因在 stderr。

## 开场

用 `dyna seo workspace show` 定位项目目录、`<SEO.md>` 与 `<台账目录>`；运行目录是 `<工作根>/.tmp/seo-scan/<YYYYMMDD-HHMM>/`（工作根是会话所在 git 仓库的根）。四步（认项目、建运行目录、认 OpenSEO、取项目上下文）见 [references/opening.md](references/opening.md)：没有可读的 `SEO.md`、或会话里没有 OpenSEO，就停下交回，不派子代理。

完成条件：拿到项目目录、`<SEO.md>`、`<台账目录>`、OpenSEO 项目 id、一个运行目录、`context.json` 或它的失败原因。

## 方向

- `$ARGUMENTS` 不为空：就跑这几个。不在 `technical pages keywords backlinks geo results` 里的词，记成「不认识的方向」进研究日志，不跑。
- 为空（每天调一次时）：`dyna seo due <运行目录>/context.json <YYYY-MM-DD>`，跑 `due` 里的方向。节奏由命令定：`results` 每 3 天，其余五个每 7 天。没有 `context.json`：跑全部六个。

完成条件：一个方向列表（可以为空：为空就跳过预算、派子代理、合并发现，研究日志只写一行）。

## 缺口关卡

这次方向要用的项目信息缺了，不拿推出来的值直接跑：推测、等人确认、写下来，再往下。

1. 方向列表为空：跳过。
2. `dyna seo gaps <SEO.md> <运行目录>/context.json <方向>...`（没有 `context.json` 时第二个参数写 `-`），输出存到 `<运行目录>/gaps.json`。
3. `gaps` 为空：进「预算」。有缺口：照 [references/gap-gate.md](references/gap-gate.md) 逐项推测、通知人、停下等确认，人回复后写回、重跑第 2 步。

完成条件：`gaps` 为空，或已通知人并停下。

## 预算

1. 重新读一次余额：调 `whoami` 读 `creditsRemaining`。「开始余额」是本次扫描第一次读到的（关卡调过就是它那次），「已花」= 开始余额 − 余额。读不到或 `null`：余额传 `null`、记原因（付费全不放行）。
2. `dyna seo allocate <SEO.md> <余额> <方向>... --spent <已花> --context <运行目录>/context.json --today <YYYY-MM-DD>`，输出存到 `<运行目录>/budget.json`。额度按周算，读法见 [references/budget.md](references/budget.md)。

`allow` 里的方向都派（额度是它能花的 credits，0 只做免费）。`skipped` 的原因原样进研究日志；本周份额不够的另用推送或会话消息提醒人。

完成条件：每个要跑的方向在 `allow` 里有数，或在 `skipped` 里有原因。

## 竞品与重点页面同步

步骤见 [references/context-sync.md](references/context-sync.md)；失败只记原因，不拦下面派子代理。

## 派方向子代理

| 方向 | 子代理 |
|---|---|
| `technical` | `seo-expert:technical-auditor` |
| `pages` | `seo-expert:page-optimizer` |
| `keywords` | `seo-expert:keyword-miner` |
| `backlinks` | `seo-expert:backlink-analyst` |
| `geo` | `seo-expert:geo-analyst` |
| `results` | `seo-expert:results-analyst` |

用当前运行环境的子代理能力把 `allow` 里的方向全部并行起好（不支持并行时顺序执行）。提示照 [references/findings.md](references/findings.md) 的「提示模板」填，不加别的。

每个子代理交回一行（格式见 [references/findings.md](references/findings.md) 的「交回」）。逐个核对 `<运行目录>/<方向>.json`：没有合法文件的，照 `findings.md` 的「未采集」替它写。

完成条件：每个派出去的方向都有一个合法的 `<方向>.json`。

## 合并发现清单

把各方向文件里的发现拼成 `<运行目录>/findings.json`、去掉 `uncollected` 对象，命令见 [references/merge-findings.md](references/merge-findings.md)。没有派任何方向时跳过。

完成条件：`<运行目录>/findings.json` 存在且是合法 JSON 数组，或本轮未派方向。

## 研究日志

1. 再调一次 `whoami`，开始余额减去这次余额就是本次花费；任一次读不到写「未知」；「花费」行的份写 `扫描`。
2. 照 [references/research-log.md](references/research-log.md) 的模板把摘要写到 `<运行目录>/log.txt`，`wc -m` 不超过 1000 字符。
3. 调 `update_project_context`，`updates: [{ "appendResearchLog": { "summary": "<log.txt 的内容>" } }]`。失败就把 `log.txt` 的路径写进交回。

完成条件：研究日志写入成功，或交回里写明了没写成的原因和 `log.txt` 路径。

## 外联跟进

`<台账目录>/outreach/` 下有跟进表时，调 `seo-expert:seo-outreach`，走它的「跟进」分支，不论这次跑了哪些方向；没有跟进表就跳过。

## 效果报告

跑了 `results` 且 `<运行目录>/results/<今天>.md` 写出来了：照 [references/results-report.md](references/results-report.md) 落成 `<台账目录>/seo-results/<日期>.md`，并提醒人报告路径。没跑、没有报告：跳过。失败只记原因。

## 交回

最后一条消息照这个模板，不加别的：

```
seo-scan <YYYY-MM-DD HH:MM> 跑完：<方向...>
- <方向>：<N> 条发现 | 未采集（<原因>） | 预算跳过（<原因>）
- 发现清单：<运行目录>/findings.json（共 <n> 条）
- 花费：<n | 未知> credits
- 效果报告：<报告路径 | 没跑 | 没落成（原因）>
- 研究日志：已写入 | 没写成（<原因>），摘要在 <log.txt 路径>
- SEO.md：这次改了（<哪几项>）| 没改
- 运行目录：<路径>
```

不发布审阅页：发现清单 JSON 与效果报告就是交付物。
