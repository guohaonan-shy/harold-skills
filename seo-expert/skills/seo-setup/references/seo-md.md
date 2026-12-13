# SEO.md 的格式

项目目录（`<工作目录>/projects/<项目名>/`）里的 `SEO.md` 是 `seo-expert` 所有 skill、agent 与命令读取的站点配置。`seo-setup` 照这份模板写入，人之后可直接编辑。`dyna seo parse` 按以下格式解析：

- 十个 `## ` 小节（「分析」可选），标题照写，顺序不限；缺省小节视为空。
- 每项一行：`- <键>：<值>`（中英文冒号皆可）。域名、网址、路径、id 放反引号里。「内容原则」每行一条原则，写成 `- <原则>（出处：<来源>）`。
- 一个小节到下一个 `## ` 为止；不认识的行忽略，可写说明文字。
- 人确认不要的项写 `无`：`- 品牌词：无`；竞品等列表节整节留空写 `- 无`。命令把 `无` 解析为空值并标成 `confirmed: true`，与「未填写」区分开。

```markdown
# SEO

## 站点
- 域名：`cookbook.example`
- 语言：`en` → `/`；`zh-CN` → `/zh/`
- Search Console：`sc-domain:cookbook.example`
- Bing：`https://cookbook.example/`
- 记录目录：`records`

## OpenSEO
- 项目：`00000000-0000-4000-8000-000000000000`
- 余额下限：1000
- 套餐额度：每月 10000，每月 1 日重置
- 每周分配：排名追踪 300；扫描 technical 200，pages 300，keywords 600，backlinks 400，geo 200，results 100；起草与验证 400

## 竞品
- `recipebox.example`：RecipeBox，按食材搜菜谱的订阅制 app
- `panfry.example`：PanFry，短视频菜谱

## 重点页面
- `https://cookbook.example/pricing`：头词 `recipe app subscription`
- `https://cookbook.example/blog/weeknight-dinners`：头词 `weeknight dinner ideas`

## 构建与检查
- 产物目录：`apps/site/dist`
- 检查参数：`--title-max=70 --desc-max=160`
- 内容路径：`apps/site/src/content/blog/`；`apps/site/public/images/**`；`apps/site/public/robots.txt`；`apps/site/public/llms.txt`
- 上线等待：30

## 写作
- 文风：`docs/reference/voice.md`（路径相对项目目录）
- 失败案例：`docs/reference/writing-failures.md`
- 类型字段：`category`
- 类型映射：`COMPARISON` → 对比与研究；`DATA` → 数据研究；`STORY` → 故事；`HOW-TO` → 教程
- lint 配置：`docs/reference/writing-lint.json`
- 补充 lint：`node scripts/post-lint.mjs`
- 第二评委：无

## 配图
- 图片目录：`apps/site/public/images/blog/`
- 生图工具：`mcp__imagegen__generate_image`
- 封面字段：`cover`
- OG 字段：`ogImage`
- DESIGN.md 路径：`apps/site/DESIGN.md`
- OG 版式目录：`apps/site/design/og`

## 品牌
- 品牌词：`cookbook`；`cook book`

## 内容原则
- 菜谱页先写成品图和耗时，再写步骤（出处：审稿反馈，「先让人看到成品」）

## 分析
- 工具：PostHog
- 项目：`12345`
- dashboard：`https://analytics.example/project/12345/dashboard/7`
```

## 每节读的人

| 节 | 键 | 谁读 |
|---|---|---|
| 站点 | 域名、语言（语言代码 → URL 前缀，`；` 分隔）、Search Console、Bing、记录目录（可选，相对项目目录，默认 `records`，存放 `changes.jsonl`、效果报告与外联跟进表） | 全部 |
| OpenSEO | 项目（project id）、余额下限（credits）、套餐额度（每月额度与重置日）、每周分配（排名追踪、各方向扫描、起草与验证三份，`；` 分隔；没列的方向或份为 0 时只做免费调用） | `seo-scan`、`seo-publish`、`dyna seo allocate` |
| 竞品 | 每行一个：反引号域名，冒号后为名字与一句定位（第一个逗号前是名字） | `dyna seo sync-context`，页面、关键词、外链、GEO 方向 |
| 重点页面 | 每行一个：反引号网址，冒号后可写「头词 `<词>`」 | `dyna seo sync-context`、`dyna seo compare-audits`，技术、页面方向 |
| 构建与检查 | 产物目录（相对代码仓库根）、检查参数（原样传给 `dyna seo check`）、内容路径（允许的纯内容 glob 列表，每个放反引号内，`；` 分隔，`*` 不跨目录、`**` 跨目录，目录路径含其下全部文件；相对代码仓库根；组件/样式需显式列出才算；未写或 `无` 时任何改动均不算纯内容）、上线等待（合并后最多等待分钟数，未写或 `无` 默认 30） | 构建检查钩子、`seo-publish`、`dyna seo scope`、`dyna seo verify-live` |
| 写作 | 文风、失败案例（相对项目目录）、类型字段（frontmatter 类型字段名）、类型映射（站点取值 → 通用类型：对比与研究 / 数据研究 / 故事 / 教程）、lint 配置（覆盖默认阈值与词表的 JSON 路径，相对项目目录；无则用默认）、补充 lint（站点自检命令，在代码仓库根运行；没有写 `无`）、第二评委（另一模型评审命令，在代码仓库根运行；没有写 `无`） | `seo-writing`、`seo-outreach` |
| 配图 | 图片目录（相对代码仓库根，须在内容路径以内，写入前经 `dyna seo scope --image-dir` 校验）、生图工具（工具短名或命令）、封面字段、OG 字段、DESIGN.md 路径（多份时指定，先相对项目目录找再相对代码仓库根找）、OG 版式目录（站点自定义分享卡版式目录，无则用插件默认） | `seo-writing`、`cover`、`og` |
| 品牌 | 品牌词（站点名各种写法，反引号内，`；` 分隔；无或留空则蚕食判定不排除品牌词） | `page-optimizer`、`keyword-clustering` |
| 内容原则 | 每行一条原则，行尾 `（出处：<来源>）`；无或只写 `无` 视为没有原则 | 内容起草与审稿流程 |
| 分析（可选） | 工具、项目 id、dashboard 链接；无此节或写 `无` 视为未接入分析工具 | `results-analyst` |

## 写作：lint 配置、范文与第二评委

**lint 配置**（JSON，未写的键用默认值）：

```json
{
  "thresholds": { "maxSentencesPerParagraphByType": { "故事": 6 } },
  "fields": { "cta": "cta.buttonHref" },
  "disableRules": ["zh-corner-quote"]
}
```

- `maxSentencesPerParagraphByType`：按通用类型覆盖段落句数上限。
- `zh-corner-quote` 默认开启；`cta-link` 在 `fields.cta` 配置后启用；`correction-phrasing` 仅对「对比与研究」文章生效（依赖 `--seo-md` 解析类型）。关闭某规则将其名加入 `disableRules`。
- **范文**：在「文风」文档中可加 `## 范文` 按通用类型列链接与学习要点，供写作评委对照；由项目自选，不推测。
- **第二评委命令**：依次传入稿件路径、评分表路径、目标词、文章模式、语言、通用类型（取不到传 `无`）。

## 封面按类型分套与 OG 版式目录

- **封面**：在站点 `DESIGN.md` 的 Components 章下写 `### blog-cover`，可按站点原类型值分套（`模板` 带模板路径与字来源，或 `生图` 带提示词骨架），匹配不到用默认套；模板路径先相对项目目录找再相对代码仓库根找。
- **OG 版式目录**：放 `<名字>.html` 及共享 `_shared.css`、`_shared.js`；未配置时 `og` 使用内置版式。

## 额度按周算：套餐额度与每周分配

OpenSEO 套餐额度每月重置、不累积，按周分配使用：

- `套餐额度：每月 <n>，每月 <日> 日重置`：从重置日起每 7 天一周；额外购买的额度不计入。
- `每周分配：排名追踪 <n>；扫描 <方向> <n>，…；起草与验证 <n>`：按比例拆分本周预算（扫描含 `technical`、`pages`、`keywords`、`backlinks`、`geo`、`results`）。
- 本周预算 = (套餐额度 − 本账期本周前已花) ÷ 含本周的剩余周数（向上取整）。单项预估超出本周对应份额剩余时，本周跳过并通知人。
- 读到旧键 `单次额度` 时命令会报错，需经 `seo-setup` 迁移为新两项后删除旧行。

## 项目信息来源：推测、确认、写入

各方向依赖的项目信息统一经 `seo-setup` 推测、人确认、写入后，由其它 skill 直接读取，不在运行时自行猜值。`dyna seo gaps` 按下表检查缺口（写了 `无` 不算缺）：

| 方向 | 要用的信息 | 存放处 |
|---|---|---|
| technical | 业务概述 `business_overview` | OpenSEO 项目上下文 |
| pages | 竞品；品牌词 | `SEO.md` |
| keywords | 业务概述、当前目标 `current_goal` | OpenSEO 项目上下文 |
| backlinks | 定位 `positioning`；竞品 | 定位在 OpenSEO 项目上下文，竞品在 `SEO.md` |
| geo | 无新增 | — |
