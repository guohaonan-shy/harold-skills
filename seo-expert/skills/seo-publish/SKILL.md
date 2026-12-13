---
name: seo-publish
description: SEO 发布安全门禁与上线验收：合并前核验纯内容范围与构建产物，合并后做线上自查、写本地台账、判连续回滚并按周预算开排名追踪。准备发布 SEO 改动、检查纯内容范围与构建产物、合并后验收线上页面时用。
---

# seo-publish

为站点 SEO 改动提供独立于工程研发流程的发布安全门禁与上线验收闭环。两个阶段既可单独调用，也可在合并前后依次执行：

- **阶段一（合并前门禁）**：核验改动是否全部落在纯内容路径内、构建产物是否无 SEO error，并产出上线自查网址清单与「通过 / 拦截」结论。
- **阶段二（合并后上线自查）**：检出合并提交构建产物并轮询线上页面，全过写本地改动台账并按周预算开排名追踪；失败则准备并验证撤销回滚（交给人确认合并与发布）、记录回滚台账并在连续二次失败时停下报告人工。

## 开场：定位工作目录与读取配置

1. 跑 `dyna seo workspace show` 取得 `<seoMd>` 与 `<recordsDir>`。若当前仓库尚未登记或缺少 `SEO.md`，停下提示先运行 `/seo-expert:seo-setup`。
2. 跑 `dyna seo parse <seoMd>` 读出 `build.distDir`、`build.checkArgs`、`build.contentPaths`、`build.liveWait` 与 `openseo.projectId`。

完成条件：已拿到解析成功的 `SEO.md` 配置对象与 `<recordsDir>` 路径。

## 按阶段执行

根据调用方当前所处时机进入对应阶段（未指定且尚未合并时跑阶段一；已提供合并提交与网址清单时跑阶段二）：

1. **合并前门禁**：读 [references/pre-merge.md](references/pre-merge.md) 并逐条执行——核验 `dyna seo scope`、`dyna seo check`，输出上线自查网址清单与「通过 / 拦截」结论。
2. **合并后上线自查**：读 [references/post-deploy.md](references/post-deploy.md) 并逐条执行——独立检出合并提交构建产物，跑 `dyna seo verify-live --wait`，按 `pass` / `fail` / `not-live` / 出错四种结局处理本地台账（`dyna seo record`）、连续回滚判定（`dyna seo record rollback-check`）、准备撤销回滚（交给人确认合并与发布）与排名追踪，最后清理 `/tmp/seo-publish/`。

完成条件：目标阶段的结论、台账写入（若适用）与临时文件清理全部完成并汇报给调用方。
