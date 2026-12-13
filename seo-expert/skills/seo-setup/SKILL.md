---
name: seo-setup
description: 站点 SEO 初始化与维护：配置工作目录、读写 SEO.md、同步 OpenSEO 上下文、校验内容与配图路径、配 AI 可见性跟踪。新站点接入 SEO、修改工作目录或 SEO.md 配置、迁移旧额度、同步 OpenSEO 上下文时用。
---

# seo-setup

为一个站点初始化或维护 `seo-expert` 配置：定下工作目录并登记项目、写入经校验的 `SEO.md`、单向同步 OpenSEO 项目上下文、按需开启 AI 可见性跟踪。在目标站点代码仓库里交互执行，中间文件放 `.tmp/seo-setup/`。

- `SEO.md` 格式只有一份定义：[references/seo-md.md](references/seo-md.md)。已有文件只补空的小节与空的键，人写过的内容原样保留。
- 写进 OpenSEO 的改动（新建项目、上下文、可见性跟踪）立刻生效，每一笔先给人看、经人确认再写。

## 1. 检查 `dyna` 与工作目录、登记项目

1. 跑 `dyna seo workspace show` 查看当前工作目录（默认 `~/.seo-expert/`，优先级：`SEO_EXPERT_HOME` > `~/.seo-expert/config.json` > 默认）和当前代码仓库是否已登记。若 `dyna` 不可用，停下提示用户先安装或确认 `dyna` 在 `PATH` 中。
2. 需要改工作目录时（例如复用已有 `projects/` 布局的目录），经人确认后跑 `dyna seo workspace set <目录>` 写入 `~/.seo-expert/config.json` 的 `workspaceDir`。
3. 当前仓库尚未登记时，跑 `dyna seo workspace list` 看已有项目，与人确认项目名后跑 `dyna seo workspace register <项目名>`（自动绑定当前仓库路径与 remote，并建好 `<工作目录>/projects/<项目名>/`）。

完成条件：`dyna seo workspace show` 返回确定的 `workspaceDir`、`project`、`projectDir`、`seoMd` 与 `recordsDir`。

## 2. 连上 OpenSEO，定下项目

1. 调 `whoami` 验证 OpenSEO 连接器。调不通时，告知用户在当前运行环境配置 OpenSEO HTTP 连接器（`https://app.openseo.so/mcp`）并登录；若暂不连接，继续执行本地步骤（`SEO.md` 里依赖 OpenSEO 的项留给人填，第 6、7 步记「未做：OpenSEO 未连接」）。
2. 调 `list_projects`，按 `SEO.md` 域名或人说的站点匹配唯一项目；对不上唯一一个时读 [references/pick-project.md](references/pick-project.md)。

研究类工具只用于正式研究，连通性用 `whoami` 与 `list_projects` 即可。

完成条件：拿到人确认过的 OpenSEO 项目 id，或明确记下「OpenSEO 未连接」。

## 3. 读现状，备推荐值

1. 若 `<seoMd>` 含旧键「单次额度」：`dyna seo parse` 会报错，先照 [references/seo-md.md](references/seo-md.md)「额度按周算」备好迁移为「套餐额度」与「每周分配」的方案（除旧值为 0 的 `geo` 取其余方向均值外，其余方向数字照搬进「扫描」），第 4 步确认后替换并删旧行。
2. `<seoMd>` 存在时跑 `dyna seo parse <seoMd>`，记下空项（`confirmed: true` 已写值或写 `无`，不再问）。
3. OpenSEO 已连接时，调 `get_project_context` 存成 `.tmp/seo-setup/context.json`，取竞品、重点页面、业务概述作推荐值，记录 `missingSections`（问法见 [references/project-context.md](references/project-context.md)）。
4. 在代码仓库探查其余小节推荐值并记出处：**站点**（域名、多语言前缀、`robots.txt`、`sitemap`、可选存量「记录目录」）、**构建与检查**（构建命令、产物目录、内容路径——文章/配图/`robots.txt`/`sitemap`/`llms.txt`，组件与样式留人显式指定）、**写作**（文风、失败案例、frontmatter 类型字段与取值）、**品牌**（域名去后缀，出处「域名」）；写作检查键与配图见 [references/writing-images.md](references/writing-images.md)。
5. 竞品仍空时先问人；人拿不准时经人同意才调 `find_serp_competitors`（花 credits），名单经人确认才算数。

完成条件：每个待填键都有推荐值与出处，或标明「探查不到」。

## 4. 逐节确认

按 `SEO.md` 顺序只问空项，每轮最多三问，附推荐值与出处；人说「照推荐」即确认。

- **OpenSEO**：余额下限、套餐额度（月额度与重置日）、每周分配（无历史花费时推荐周总量 = 月额度 ÷ 4.3 取整到百，按 排名追踪 1：扫描 6：起草与验证 3 拆分，扫描各方向平分）。
- **竞品**：OpenSEO 有而 `SEO.md` 没有的逐个问去留，说明第 6 步单向同步会删掉不留的。
- **重点页面**：需守护页面（常态 10–30 个）及头词。
- **构建与检查**：产物目录、检查参数、上线等待、内容路径（决定发布门禁的纯内容范围）。
- **品牌**：品牌词（排除自相蚕食），可照推荐、增补或写 `无`。
- **写作检查键、配图与 OpenSEO 上下文**：分别照 [references/writing-images.md](references/writing-images.md) 与 [references/project-context.md](references/project-context.md) 问。

完成条件：每个空键都有人确认的值，或人明确说不要。

## 5. 写 `SEO.md` 并校验

照 [references/seo-md.md](references/seo-md.md) 写入 `<seoMd>`，已有文件只补空项：

- 人确认不要的键写 `无`（列表节写 `- 无`），让扫描区分「已确认不要」与「未配置」。
- 写完「构建与检查」的内容路径后，若配置了「配图」的图片目录，先跑 `dyna seo scope <seoMd> --image-dir=<图片目录>`，仅当 `inScope` 为 `true` 时写入（处理见 [references/writing-images.md](references/writing-images.md)）。
- 「内容原则」新建时只留空标题，已有文件缺此节则补标题，不代写原则；「分析」节仅在人主动提供时写入。
- 跑 `dyna seo parse <seoMd>` 校验解析成功，把改动给人看。

完成条件：`dyna seo parse <seoMd>` 退出码 0，已写图片目录的 `inScope` 为 `true`。

## 6. 同步进 OpenSEO 项目上下文

OpenSEO 已连接时执行：

1. 将确认过的业务概述、当前目标、定位、写作偏好照 [references/project-context.md](references/project-context.md) 用 `update_project_context` 写入对应 `section`（已有内容先合并再写回；人说不需要的写 `无`）。
2. 重新 `get_project_context` 存成 `.tmp/seo-setup/context.json`，跑 `dyna seo sync-context <seoMd> .tmp/seo-setup/context.json`。
3. `updates` 非空时把 `summary`（增删明细）给人看，人确认后原样传给 `update_project_context` 的 `updates` 执行。

完成条件：再次拉取上下文跑 `dyna seo sync-context`，输出的 `updates` 为空数组。

## 7. AI 可见性跟踪

OpenSEO 已连接时，照 [references/ai-visibility.md](references/ai-visibility.md) 检查或配置定期检查，付费计划经人明确批准后才保存并开启。

完成条件：跟踪已开启，或人明确拒绝并已记录。

## 8. 交回摘要

列一张步骤状态表（每步一行：`完成` / `未做（原因）` / `人拒绝`）与下一步建议，再补：

- 工作目录路径、项目目录内改了哪些文件。
- OpenSEO 写入了哪些内容（项目、上下文各节、竞品与重点页面增删、可见性跟踪提示词数与月估价）。
- Search Console 连接状态：若 `get_search_console_performance` 返回未连接，提醒人到 OpenSEO 项目集成页绑定。
- 后续入口：运行 `/seo-expert:seo-scan` 做多方向扫描、`/seo-expert:seo-publish` 做发布前后验收、`/seo-expert:seo-coach` 规划下一步。
