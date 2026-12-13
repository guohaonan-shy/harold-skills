# 阶段二：合并后上线自查、台账与回滚

改动合入主分支后，逐个核对线上页面是否与合并提交的构建产物一致、是否存在 `noindex` 或 meta 异常；全过写本地台账并按周预算开排名追踪，失败则准备撤销回滚交给人确认合并与发布，并由本地台账判定是否连续二次失败。中间文件放 `.tmp/seo-publish/`，结束后整个清理。

前提：已通过 `dyna seo workspace show` 取得 `<seoMd>` 与 `<recordsDir>`，并拿到本次合并提交号（或引用）、基准分支名与上线自查网址清单（每行 `<网址> 目标词：<词>`）。

## 1. 准备网址清单与期望构建产物

1. 将网址清单写入 `.tmp/seo-publish/urls.txt`。若清单为空，跳过线上自查并告知调用方「未提供网址清单，未做上线自查」。
2. 在独立临时目录检出合并提交（分离头指针，不改动当前工作区），按目标仓库的构建命令构建，得到期望产物目录 `<build产物目录>`（相对临时检出目录的 `build.distDir`）。构建失败时停止自查、报告原因，**不回滚**（无产物可比对）。

完成条件：`.tmp/seo-publish/urls.txt` 非空，且 `<build产物目录>` 已由合并提交成功构建。

## 2. 等待上线并核对

运行：

```
dyna seo verify-live <seoMd> <build产物目录> --urls=.tmp/seo-publish/urls.txt --wait > .tmp/seo-publish/result.json
```

命令每分钟轮询一次线上页面，全部网址的 title、description 与正文均与产物一致后，再逐页校验四项：可访问、无 `noindex`（meta robots 与 `X-Robots-Tag`）、title 与 description 同产物、位于 `sitemap.xml` 中。最长等待 `SEO.md`「构建与检查」的「上线等待」分钟（默认 30）；预计等待较久时放后台执行，向调用方说明正在等待的网址与最长时限，返回后再继续。

完成条件：命令结束并拿到退出码及 `.tmp/seo-publish/result.json`（退出码 0 时）。

## 3. 按结果分流处理

### 结局 A：`verdict` 为 `pass`（全过）

1. **写入本地台账**：
   ```
   dyna seo record add <recordsDir> .tmp/seo-publish/result.json --status=pass --date=<YYYY-MM-DD> --ref=<合并引用>
   ```
   将本次上线改动追加进 `<recordsDir>/changes.jsonl`，供效果分析归因。
2. **按周预算开启排名追踪**（OpenSEO 已连接且网址清单含非空目标词时）：
   - 调 `get_project_context` 存成 `.tmp/seo-publish/context.json`，调 `whoami` 读余额。
   - 跑 `dyna seo allocate <seoMd> <余额> --context .tmp/seo-publish/context.json --today <YYYY-MM-DD>`，取 `week.shares` 中「排名追踪」的 `left`（同时不超过 `week.floorRoom`）。
   - 调 `get_rank_tracker`（用 `openseo.projectId`）找追踪器；没有则 `create_rank_tracker`（不排期，零消耗）。
   - 对去重后的目标词调 `estimate_rank_tracker_cost`（传 `additionalKeywords`）。若预估超过可用额度，跳过添加并向人汇报目标词、预估花费与剩余额度；未超额则调 `add_rank_tracking_keywords`（追踪器已排期时带上估价的每次检查上限）。
   - 再次 `whoami` 算花费差值，调 `update_project_context` 的 `appendResearchLog` 记一笔：第一行 `排名追踪 <YYYY-MM-DD>：<合并引用>`，第二行 `花费：<n | 未知> credits，余额 <n | 未知>，份：排名追踪`。
3. 汇报「上线自查全过」，列出已核验网址、台账路径与排名追踪结果。

### 结局 B：`verdict` 为 `fail`（存在未通过项）

1. **先判是否连续二次失败**：
   ```
   dyna seo record rollback-check <recordsDir> <失败网址...>
   ```
   读取 `consecutiveRollback`（若任一失败网址在本地台账最近一次记录已是 `rollback`，则为 `true`）。命令报错无法读取台账时，按 `true` 处理，避免无限回滚循环。
2. **准备并验证撤销回滚**（无论首次还是连续二次失败均须准备回滚；不未经人确认直接合入主分支）：
   - 在独立临时检出目录基于主分支切出回滚分支，撤销本次合并提交并运行构建与站点检查（`dyna seo check`），验证通过后开回滚 PR（或推送回滚分支）交给人确认合并与发布。**坑**：原合并提交为 merge commit 时，撤销须加 `-m 1` 参数，否则版本库拒绝；非 merge commit 去掉 `-m 1`。
   - 若回滚改动未通过站点检查或推送/建 PR 失败，立即停下报告人工「回滚分支未就绪，线上仍存在异常」，附失败详情。
3. **写入回滚台账**：
   ```
   dyna seo record add <recordsDir> .tmp/seo-publish/result.json --status=rollback --date=<YYYY-MM-DD> --ref=<合并引用> --reason="<失败项摘要>"
   ```
4. **分流汇报**：
   - `consecutiveRollback` 为 `false`（首次失败）：汇报「已准备回滚，待确认合并与发布」，附回滚 PR/分支、原引用、失败网址与 `failed` 原文，供人确认合并与发布并后续修复重发。
   - `consecutiveRollback` 为 `true`（连续二次失败）：**停下报告人工**「同一页面连续二次上线自查失败，已准备回滚（待确认合并与发布），需人工排查站点级根因后再决定是否重做」，附回滚 PR/分支、`failed` 原文与上次 `rollback` 记录。

### 结局 C：`verdict` 为 `not-live`（超时未上线）

不回滚、不写台账、不开排名追踪。汇报已等待 `limitMinutes` 分钟与 `pending` 网址，提示部署完成后可重跑阶段二。

### 结局 D：命令退出码非 0（清单格式错或网址对不上产物）

不回滚、不写台账。将命令报错原文汇报给调用方，提示修正网址清单或构建产物后重跑阶段二。

## 4. 清理

四种结局结束后，移除临时检出目录（含回滚用临时目录）并删除 `.tmp/seo-publish/`。

完成条件：对应结局的处理动作已执行完毕，且临时目录与 `.tmp/seo-publish/` 已清理。
