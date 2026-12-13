# 开场的四步

`seo-scan` 的「开场」一节指到这里。

1. **认项目**：跑 `dyna seo workspace show` 取项目目录、`<SEO.md>` 与 `<台账目录>`。当前仓库尚未登记、`<SEO.md>` 不存在，或 `dyna seo parse <SEO.md>` 报错、`openseo.projectId` 为空：停下，交回原因和「先由人跑 `/seo-expert:seo-setup`」。
2. **运行目录**：建好 `<工作根>/.tmp/seo-scan/<YYYYMMDD-HHMM>/`（工作根是会话所在 git 仓库的根，时间取当前时间），确认 `.tmp/` 已被 git 忽略（未忽略则在 `.git/info/exclude` 加上 `.tmp/`）。
3. **认 OpenSEO**：会话里有连接器同时带 `whoami` 和 `get_project_context` 就往下；一个都没有：停下，不派子代理，照 [stops.md](stops.md) 交回。
4. **项目上下文**：调 `get_project_context`（`projectId`），原始返回原样写到 `<运行目录>/context.json`。失败：原因记下，下面挑方向和同步都当作没有上下文。
