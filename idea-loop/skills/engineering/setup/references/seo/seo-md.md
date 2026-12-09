# SEO.md 的格式

项目目录里的 `SEO.md` 是 seo 分类所有 skill、agent、命令读的项目配置。`/idea-loop:setup` 的 SEO 模块照这份模板写；人之后可以直接改。命令（`dyna seo parse`）按下面的格式读它：

- 十个 `## ` 小节（「分析」可选），标题照写，顺序不限；少了的小节当作空。
- 每项一行：`- <键>：<值>`（中文冒号或英文冒号都行）。值里的域名、网址、路径、id 放反引号里。「内容原则」是例外：一行一条原则，写成 `- <原则>（出处：<人说的那句话、哪个 issue>）`。
- 一个小节到下一个 `## ` 为止；不认识的行忽略，可以写说明文字。
- 人确认过「这一项不要」，就写 `无`：`- 品牌词：无`；竞品这类按行列的节，整节留空写一行 `- 无`。命令把「无」读成空值，并标成已确认（`confirmed`），和「没写」分得开。

```markdown
# SEO

## 站点
- 域名：`cookbook.example`
- 语言：`en` → `/`；`zh-CN` → `/zh/`
- Search Console：`sc-domain:cookbook.example`
- Bing：`https://cookbook.example/`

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
- 菜谱页先写成品图和耗时，再写步骤（出处：#12，「先让人看到成品」）

## 分析
- 工具：PostHog
- 项目：`12345`
- dashboard：`https://analytics.example/project/12345/dashboard/7`
```

## 每节读的人

| 节 | 键 | 谁读 |
|---|---|---|
| 站点 | 域名、语言（语言代码 → URL 前缀，`；` 分隔）、Search Console、Bing | 全部 |
| OpenSEO | 项目（project id）、余额下限（credits）、套餐额度（每月多少、每月几号重置）、每周分配（排名追踪、各方向扫描、起草与验证三份，`；` 分隔；没列的方向或份为 0，只做免费调用）；规则见下一节 | `seo-scan`、`dyna seo allocate`、issue 会话起草 spec |
| 竞品 | 每行一个：反引号里的域名，冒号后是名字和一句定位（第一个逗号前是名字） | `dyna seo sync-context`，页面、关键词、外链、GEO 方向 |
| 重点页面 | 每行一个：反引号里的网址，冒号后可写「头词 `<词>`」 | `dyna seo sync-context`、`dyna seo compare-audits`，技术、页面方向 |
| 构建与检查 | 产物目录（相对代码仓库根）、检查参数（原样传给 `dyna seo check`）、内容路径（SEO 改动可以碰的文件：glob 列表，每个放反引号里，`；` 分隔，`*` 不跨目录、`**` 跨目录，写目录路径就含它下面所有文件；路径相对代码仓库根；`.astro`、`.tsx`、`.css` 这类要显式列出才算；没写或写 `无`，什么都不算内容，SEO PR 不会自动合并）、上线等待（合并后最多等多少分钟，线上页面还没换成这次的构建就不算上线；写分钟数，没写或写 `无` 按 30） | 检查 hook；内容路径：`dyna seo scope`（判一个 SEO PR 是不是只改内容）；上线等待：`dyna seo verify-live`（合并后的上线自查） |
| 写作 | 文风、失败案例（项目文件路径）、类型字段（文章 frontmatter 里记类型的字段名）、类型映射（项目的取值 → 通用类型：对比与研究 / 数据研究 / 故事 / 教程）、lint 配置（覆盖写作 lint 默认阈值和词表的 JSON 文件路径，相对项目目录；没写或写 `无`，用默认值）、补充 lint（项目自己的 lint 命令，放反引号里，在代码仓库根目录跑；没有写 `无`）、第二评委（另一个模型的评审命令，放反引号里，在代码仓库根目录跑；没有写 `无`） | `seo-writing`（改稿循环读 lint 配置、补充 lint、第二评委）、`seo-writing` 的 brief 分支（读类型映射）、`seo-outreach` |
| 配图 | 图片目录（相对代码仓库根，必须在「构建与检查」的内容路径以内：SEO 模块写入前用 `dyna seo scope --image-dir` 检查，不在就不写）、生图工具（MCP 工具名或命令）、封面字段、OG 字段（文章 frontmatter 里放封面图、分享图路径的字段名）、DESIGN.md 路径（有多份 `DESIGN.md` 时指定读哪份，只有一份可以不写；先相对项目目录找，没有再相对代码仓库根找）、OG 版式目录（项目自己的分享卡版式所在的目录，找法同 DESIGN.md 路径；没写，`og` 用插件自带的三种）；没有这一节、键没写或写 `无`，都读成空，写 `无` 另外标成已确认 | 写作（`seo-writing` 在改稿循环之后出图）、封面（`cover`）、分享卡（`og`） |
| 品牌 | 品牌词（站点名的各种写法，每个放反引号里，`；` 分隔；没写或写 `无` 都读成空，蚕食判定不排除任何查询；写 `无` 另外标成已确认） | `page-optimizer`、`keyword-clustering`（判蚕食时排除含品牌词的查询） |
| 内容原则 | 每行一条原则，行尾 `（出处：<人说的那句话、哪个 issue>）`；没有这一节、节里没有条目或只写 `无`，都读成没有原则 | 起草 SEO spec 的 issue 会话（`draft-spec` 的「输入」，以及它处理「需要 grill」的那一节） |
| 分析（可选） | 工具（分析工具的名字）、项目（它那边的项目 id）、dashboard（报告里附的链接）；没有这一节、键没写或写 `无`，都读成没有接分析工具 | `results-analyst`（效果报告里「分析工具」那一段：营销站访问和 CTA 点击；只附链接，不截图） |

## 写作：lint 配置示例，和文风文件里的范文

**lint 配置**（「写作」的 `lint 配置` 指到的 JSON，没写的键用插件默认值）：

```json
{
  "thresholds": { "maxSentencesPerParagraphByType": { "故事": 6 } },
  "fields": { "cta": "cta.buttonHref" },
  "disableRules": ["zh-corner-quote"]
}
```

- `maxSentencesPerParagraphByType`：键是通用类型（对比与研究 / 数据研究 / 故事 / 教程），值是该类型的段落句数线；对上类型的文件用它，其余用 `maxSentencesPerParagraph`。
- 三条较新的规则：`zh-corner-quote`（中文正文里的直角引号「」『』）默认开；`cta-link` 在 `fields.cta` 写了 CTA 链接的 frontmatter 字段名（点号进嵌套，如 `cta.buttonHref`）后才跑，没写不跑；`correction-phrasing`（对比文里「纠正别人的说法」的句式）只对类型是对比与研究的文章报，词表按语言写在 `wordlists.correctionPhrases`。
- 关某一条：把规则名列进 `disableRules`，例如繁体站关 `zh-corner-quote`。`correction-phrasing` 的类型靠改稿循环给 lint 带的 `--seo-md` 读出（「写作」的类型字段和类型映射）；取不到类型的文件在输出的 `skipped` 里，不算问题。

**范文**：「写作」的 `文风` 指到的文件里，可以写一节「范文」，按通用类型列，每篇写学它什么和链接。写作评委打这个类型的 `hook`、`thesis`、`voice_register`、`human_warmth` 时对照它；某个类型没列，写作评委按评分表的线打。格式：

```markdown
## 范文

### 对比与研究
- [A vs B：两款分析工具怎么选](https://blog.example/a-vs-b)：学开头一句话摊开利益关系，和单设一段写对方的强项
- [为什么我们不做自动同步](https://blog.example/why-no-sync)：学结尾第一人称写一条不可兼得的取舍

### 故事
- [一次凌晨三点的数据库迁移](https://blog.example/migration-night)：学先用一个具体场景带入，第二段才亮论点
```

范文由项目自己挑，插件不带；推荐值不推测，人给了才写。

**第二评委命令**的参数：改稿循环依次传稿件文件路径、评分表路径、目标词、文章模式、语言、类型（通用类型，取不到传 `无`）。第六个是新加的，只读前五个的现有命令照常能用。

内容原则是人对内容说过的话，不是从仓库里推测出来的项目信息（下一节的推测、确认、写入不管它）：内容由项目自己填，插件只定节名和格式，不写任何项目的原则。人以后说的新原则，由说它的那个会话在当时 issue 的 PR 里往这一节追加一行，带上那句话和 issue 号。读它的人（起草 SEO spec 的 issue 会话）拿命令输出里的 `principles` 取用。

方向名固定为 `technical`、`pages`、`keywords`、`backlinks`、`geo`，和「issue 分类」里 `seo` 的子类同名。

## 封面按类型分套，和 OG 版式目录

**封面**：`blog-cover` 组件写在项目 `DESIGN.md` 的 Components 章（不写进 `SEO.md`），可以按项目自己的类型值分几套：`cover` 按文章 frontmatter 里「写作」的类型字段的原值挑同名那套（是项目自己的值，不是通用类型），挑不到用默认套。每套写出图方式（`模板` 带模板文件路径，或 `生图` 带提示词骨架）、底色、主体风格；`模板` 的套再写字从哪来：

```markdown
### blog-cover
- 默认：出图方式 `生图`；底色 <颜色 token>；主体风格 <一句话>；提示词骨架 <…>
- 类型 `<类型值甲>`：出图方式 `模板`，模板文件 `<路径>`；底色 <…>；主体风格 <…>；字：标题
- 类型 `<类型值乙>`：出图方式 `模板`，模板文件 `<路径>`；底色 <…>；主体风格 <…>；字：一个大号数字，取 frontmatter 的 `<字段名>`
```

模板文件的路径先相对项目目录找，没有再相对代码仓库根找。生图的套，图里没有字；模板的套，图里的字（标题、大号数字）页面标题或正文里也要有。不分套的 `blog-cover` 照旧：整个组件就是默认套。

**OG 版式目录**：「配图」的 `OG 版式目录` 指到项目自己的分享卡版式：每个版式一个 `<名字>.html`，加共享的 `_shared.css`、`_shared.js`，格式同插件自带的版式（`og` 的 `references/templates.md`）。没写，`og` 用插件自带的三种。

## 额度按周算：套餐额度与每周分配

OpenSEO 的套餐额度每月重置、不累积，用不完就作废，所以按周花完它，不给单次扫描设上限：

- `套餐额度：每月 <n>，每月 <日> 日重置`：账期从重置日算起，每 7 天一周（最后一周可能不满 7 天）。另外买的额度不算套餐额度，不要求用完。
- `每周分配：排名追踪 <n>；扫描 <方向> <n>，…；起草与验证 <n>`：只用它们之间的比例。「扫描」里除了五个方向，还认 `results`（效果报告），它在这里只占一个名额，方向本身由别处建。
- 本周预算 = (套餐额度 − 本周开始前本账期已花) ÷ 含本周的剩余周数（向上取整），按每周分配的比例拆成三份：排名追踪、扫描（再按比例分给各方向）、起草与验证。某一项预估超过它那一份本周剩余，这周不跑，进 `skipped` 并推送给人。
- 「已花」从研究日志的「花费」行加总；行里的「份」字段说它记在哪一份，没有「份」的行记在扫描（格式见 `seo-scan` 的研究日志模板）。
- 旧的 `单次额度` 键读到就报错，提示跑 `/idea-loop:setup` 迁移；迁法在 SEO 模块的「读现状，备推荐值」。

## 项目信息从哪来：推测、确认、写入，skill 只读写着的

seo 的 skill 要用的项目信息，因项目而异（竞品、品牌词、业务概述、当前目标、定位），一个来路：SEO 模块推测出推荐值，人确认或补充后写进它的存放处，skill 只读写着的。`seo-scan` 开场发现这次要跑的方向缺了，就推测、停下等人确认，写入后再跑；不在运行时推一个值直接拿去用。品牌词是第一个实例。人确认「这一项不要」的，写成 `无`，写在这一项自己的存放处：竞品、品牌词写进 `SEO.md` 对应的节；业务概述、当前目标、定位写进 OpenSEO 项目上下文对应的那一节，内容就是 `无`。缺口检查对两处一视同仁：写着 `无` 就是问过、不要，之后的扫描不再问，读这项信息的 skill 当作没有。

每个方向要用的信息（`dyna seo gaps` 照这张表查缺口）：

| 方向 | 要用的信息 | 存放处 |
|---|---|---|
| technical | 业务概述 `business_overview` | OpenSEO 项目上下文 |
| pages | 竞品；品牌词 | `SEO.md` |
| keywords | 业务概述、当前目标 `current_goal` | OpenSEO 项目上下文 |
| backlinks | 定位 `positioning`；竞品 | 定位在 OpenSEO 项目上下文，竞品在 `SEO.md` |
| geo | 不新增 | — |

给 seo 加一个新参数：定下它的存放处，在这张表加一行，补进 `dyna seo gaps`（改命令行），在 SEO 模块里加上推测和提问。「缺」的意思：`SEO.md` 的键没写（写了 `无` 不算缺），或项目上下文的字段为空（写了 `无` 不算缺）。

不写进 SEO.md 的：扫描节奏（插件固定：seo-scan 按研究日志挑方向，`dyna seo due`）、issue 标签（插件固定为 `type:seo/<方向>`）、各方向怎么查（在 skill 里）。
