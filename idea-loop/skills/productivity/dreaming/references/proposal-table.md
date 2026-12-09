# 提议表：形状，执行与提交

提议表是提议段唯一的输出，也是执行段唯一的输入。执行段碰表里的每一行，按各自的建议处置，不等人确认。写完表先过 `dyna dreaming table submit`，退出码 0 才往下走，2 就按它逐条点名的问题改。

## 放哪、谁看

- 表写在这个项目的中间物目录 `<home>/.tmp/dreaming/<YYYY-MM-DD>/<名字>/proposal.md`（home 的 `.gitignore` 忽略 `.tmp/`，不进版本库）；下文与各 reference 写的 `.tmp/dreaming/<日期>/` 都指这个项目的目录。代码在从 `origin/<基准分支>` 新切的 worktree 里，不是任何一个进行中需求的工作区；知识库在项目目录，改动直接 `commit` 到 home（[per-project.md](per-project.md)）。
- **完整表不摆给人**：它是执行段的输入和提交消息正文的来源。
- **只摆没执行成的行**：执行失败的行（见执行段）整理成一张同提议表形状的小表（空节不写），写到 `.tmp/dreaming/<日期>/not-done.md`。一屏摆得下就在会话里按节摆给人；摆不下就用『发布审阅页』发出，会话里按节摆。其中有 `候选` 和 `DESIGN.md 条目` 的行，另做审核页（[review-page.md](review-page.md)）。有行就用『推送』发一句：几类、共几行、各卡在哪。没有没执行成的行就没有这一份。
- 人不回，不挡任何东西：其余的行已经执行并提交；没执行成的行下次对账会再出现。
- 『发布审阅页』『推送』等运行环境的能力，做法照 `dyna runtime show <能力>`。

## 表怎么汇成

提议段的行来自三个专职 agent 与 dreaming 自己的机械检查，各写一段，dreaming 把它们并成一张表：

| 段 | 谁写 | 放哪 |
|---|---|---|
| 文档 | `idea-loop:adr-reconciler` | `.tmp/dreaming/<YYYY-MM-DD>/rows-docs.md` |
| 候选、DESIGN.md 条目，及它们牵出的缺陷行 | `idea-loop:design-steward` | `.tmp/dreaming/<YYYY-MM-DD>/rows-design.md` |
| 档案对象、档案状态，及产品坏了的缺陷行 | `idea-loop:ui-reviewer` 的对账模式（[archive-reconcile.md](archive-reconcile.md)：源码波出 `档案对象`，实时波出 `档案状态` 与缺陷） | dreaming 自己的 tmp 目录与交回的结果文件 |
| 初扫页面 | dreaming 自己（[initial-scan.md](initial-scan.md)：`prod/` 为空，或 reviewer 报了 `补扫页面`） | dreaming 自己的 tmp 目录 |
| 漏归档 | dreaming 自己机械地查 | 直接写进表 |
| 暂缓设计 | dreaming 自己（[pending-designs.md](pending-designs.md)：读项目目录的 `docs/design/pending/`） | 直接写进表 |
| retro 候选 | dreaming 自己（[retro-candidates.md](retro-candidates.md)：读候选池、调计数命令） | 直接写进表 |
| 记忆 | dreaming 自己（[memory-tidy.md](memory-tidy.md)：量索引、判每一条）；这一节在 home 里单独成表、单独执行，不并进项目的那张 | home 的 `.tmp/dreaming/<YYYY-MM-DD>/proposal.md` |

同一行类型只出现在一节里：`缺陷` 有两个来源，并成一节。并好后过校验命令，退出码 0 才交出去。

## 一张表的形状

一个 `#` 标题（写日期）。标题下、第一个 `##` 节之前，先写说明行，每行一句，不是表的行，校验命令不数它们：

- **对账范围**（起了 ui-reviewer 的那次一定有）：`对账范围：增量——…` 或 `对账范围：全量——…`，三样都要写：全量还是增量、为什么、对了几个状态。怎么定、怎么写，见 [incremental-scope.md](incremental-scope.md)。
- **上一张还没处理**：`上一次（<日期>）的提议表还没处理`，只在上一张确实没处理时写，两张表不合并。

下面按行类型分 `##` 节，节名就是行类型，闭集。每节一个表，列固定为：

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|

- 一行一个对象（一份文档、一个档案状态、一条候选、一个漏归档的需求、一条攒够次数的 retro 候选、`DESIGN.md` 的一处）。五列都要填。
- 「建议处置」从该行类型自己的闭集里取，后面可以跟一个括号写补充（`订正（路径改名）`）。闭集里找不到合适的，说明这份文件缺一条：先补闭集和校验命令的单测，再写表。
- 「选项」写这一行另外能走的做法（闭集里别的处置，各一句；两种解释分不清时把两种都写上）。执行只读「建议处置」，不读这一格。
- 跑过的部分，一节没有行就写一行 `无`：节在，才说明这一部分跑过了。没跑的部分整节不写。
- 节内可以有表格以外的说明行，最常见的是全站初扫末尾的 `未扫：…`；说明行不算「行」，不让表变成非空。
- 没跑成的批（实时波交回 `incomplete`、环境起不来）写在表末尾一行说明里：哪些状态没判、为什么，再附一句「下次可说全量补上」。它也是说明行，不让空表变成非空。
- 「一致」的状态没有话要说，不进表。

| 节（行类型） | 一行是什么 | 建议处置的闭集 |
|---|---|---|
| `文档` | 文档对账（`adr-reconciler`）里一份有话要说的文档，或 `per-project` 的 `dyna spec skill-lint` 违规项 | 写 ADR 删 spec · 写 ADR 未采纳删 spec · 报警 · 订正 · 标注被取代 · 删漏网工单 · 迁移布局 · 删除 · 提名消融 |
| `档案对象` | 设计档案里源码一侧查出问题的一个对象 | 改代码路径 · 删对象 · 补扫页面 · 标进入方式过期 |
| `档案状态` | 实时重新驱动后，一个有话要说的状态 | 替换档案 · 改进入方式 · 补进不去说明 |
| `初扫页面` | 全站初扫建出来的一整页（整页一行） | 新增页面 |
| `候选` | 一条待蒸馏的设计法候选 | 改写已有规则 · 追加新规则 · 已覆盖不加 · 留在原处 · 起草通用原则 issue · 起草缺陷 issue · 驳回 |
| `漏归档` | 基准分支上 `docs/design/tmp/<spec-slug>/` 里还留着设计产物、而 spec 已完成或已没有 spec 目录的一个需求（绕过合并步骤合进去的），见 [missed-archive.md](missed-archive.md) | 补归档 · 丢弃 |
| `retro 候选` | 候选池（`docs/records/retro-candidates/`）里出现 ≥ 3 次、还在池里的一条候选，见 [retro-candidates.md](retro-candidates.md) | 开 issue：机械检查 · 开 issue：改 skill · 留在池里 · 驳回 |
| `记忆` | 设备记忆（`<home>/memory/`）里一条有话要说的记忆文件或索引行，见 [memory-tidy.md](memory-tidy.md) | 挪进项目 · 合并 · 订正 · 毕业 · 删除 · 缩短索引行 · 机械化 · 转设计法候选 · 待起名 |
| `DESIGN.md 条目` | `DESIGN.md` 里对账出问题的一处 | 改法 · 移出 · 删除 · 改写为全局规则 · 合并为一条 · 新建 DESIGN.md · 处理 lint 警告 |
| `暂缓设计` | 项目目录的 `docs/design/pending/` 里暂缓的一份设计，和它的 spec 是否已了结，见 [pending-designs.md](pending-designs.md) | 删除（挪进备份）· 留着 |
| `缺陷` | 一条要开到目标仓库的 issue 草稿 | 开 issue · 已有 #N（N 是已开着的那条的编号） |

### 「发现」的开头是判定

- `档案状态`：以 `档案过期：` / `进入方式过期：` / `进不去：` 开头，判定和处置对得上（档案过期 → 替换档案，进入方式过期 → 改进入方式，进不去 → 补进不去说明）。
- `缺陷`：以 `产品坏了：` 或 `法对代码错：` 开头。分不清是档案过期还是产品坏了，按产品坏了报，在冒号后写出两种解释。

### 证据格要有的东西

- **档案行的两张图**：`档案状态` 里除了「进不去」，和 `缺陷` 里的「产品坏了」，证据格放两张图并排，次序固定：先是 `prod/` 里档案原本的样子，再是 `tmp/` 里这次新拍的。「进不去」没有可拍的，写「缺…」「试过…」：缺什么前置条件、试过哪些路线。
- **产品坏了不改档案**：「产品坏了」的行只进 `缺陷` 一节，处置只有「开 issue」或「已有 #N」。把坏掉的样子写进档案，就是把一次回归冻成真值。
- **初扫行指向 `tmp/`**：`初扫页面` 的证据指向 `tmp/` 下这次建出来的页面草稿。
- **删对象写引用**：`档案对象` 的 `删对象`，证据里写「引用：」，列出还引用它的节点与边；没有就写「引用：无」。
- **`候选`**：证据里有图（这条规则说的那块界面，取自设计档案或实现）；实在没有界面写「无图：原因」。处置是 `改写已有规则` 或 `追加新规则` 的，还要写「并进：」（进哪一章哪一条）和旧文新文并排（`旧：「…」→ 新：「…」`，追加写 `旧：无`）。执行时人不在场，并排的文字写在表里，执行段照它落笔。
- **`暂缓设计`**：证据格写三样：项目目录的路径、目录里有什么（`intent.md`、`canvas/` 到哪一版）、spec 是否了结的查法与结果（spec 目录还在不在、`issues:` 里的 issue 各什么状态）。
- **`retro 候选`**：证据格放各次出现的逐字原话和决定记录链接，不能空；它是开出去的 issue 的正文素材，也是这条候选攒够次数的凭据。
- **`DESIGN.md 条目`**：证据里写「依据：」并点名那条标准（design-modeling 的哪一节，具体到哪条规则或哪一行；官方 design.md 规范；或 lint 规则名），还要有旧文（`旧：「…」`）和改后的样子（`→ 新：「…」`，删掉写 `→ 删`）。`新建 DESIGN.md` 没有旧文。

档案那几类行怎么产生，见 [archive-reconcile.md](archive-reconcile.md) 与 [initial-scan.md](initial-scan.md)。

## 样例

下面这张表是合规的，校验命令的单测会跑它，改格式时这里和命令一起改。例子是虚构的结账产品。

```markdown
# 提议表 2026-10-19

对账范围：增量——自 2026-10-12 的提交 a1b2c3d 起，改过的代码牵到 3 个状态（档案共 42 个）

上一次（2026-10-12）的提议表还没处理

## 文档

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| docs/spec/cart-promo/cart-promo.md | 它 `issues:` 里的 #31 还开着；促销徽章组件与接口都已在树上，PR 标题对得上 | src/cart/promo.ts、PR 已合并 | 写 ADR 删 spec | 留着 spec 并重开 issue |

## 档案对象

无

## 档案状态

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| pages/cart--empty | 档案过期：空购物车的文案改了，引用的代码自上次改动有 3 次提交 | ![档案里的](docs/design/prod/pages/cart/assets/cart--empty.png) ![现在的](docs/design/tmp/dreaming-2026-10-19/delta/pages/cart/assets/cart--empty.png) | 替换档案 | 改进入方式 |

## 初扫页面

无

## 候选

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| 候选：卡片内边距统一 16px（来源：对象正文的候选；组件 PromoCard、OrderCard 重复，共 2 次） | 与已有规则「卡片内边距 12px」矛盾 | ![促销卡](docs/design/prod/components/PromoCard/assets/promo-card.png) ![订单卡](docs/design/prod/components/OrderCard/assets/order-card.png) 并进：Components · 卡片（改写）；旧：「卡片内边距 12px」→ 新：「卡片内边距 16px」 | 改写已有规则 | 留在原处 / 驳回 |

## 漏归档

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| docs/design/tmp/cart-promo/ | spec 已是「完成」；tmp 里还留着 canvas/ 与 delta/，没经过归档 | home 的 HEAD 里 projects/cart/docs/design/tmp/cart-promo/ 列出 12 个文件；spec 状态：完成 | 补归档 | 丢弃 |

## 暂缓设计

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| docs/design/pending/menu-redesign/ | spec 还在：它 `issues:` 里的 #44 开着，设计先暂缓着 | 项目目录 ~/home/projects/shop；intent.md、canvas/ 到 v7；项目目录里 docs/spec/menu-redesign/ 在，#44 open | 留着 | 删除 |

## retro 候选

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| 候选：下单前先核对自动填好的字段（落点 `idea-loop:seo-outreach`；docs/records/retro-candidates/2026-10-26-seo-outreach-verify-autofilled-fields.md） | 出现 3 次（acme-shop#12、#19、#23）；已推翻 0 条；无反例 | acme-shop#12：「提交前先看一眼自动填的邮箱对不对。」，决定记录：[[12]]；acme-shop#19：「又是自动填错了邮箱。」，决定记录：[[19]]；acme-shop#23：「还是先核对再提交。」，决定记录：[[23]] | 开 issue：改 skill | 留在池里 / 驳回 |

## DESIGN.md 条目

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| Motion 章第 3 条 | 带日期的先例：不属于设计系统本身 | DESIGN.md 第 88 行；旧：「结算弹层淡入 0.2s（2026-07-16 定）」→ 删；依据：design-modeling「五条写法规则」第 5 条「只写当前状态」、「明确不进 DESIGN.md 的内容」里的带日期的先例 | 删除 | 改法 |

## 记忆

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| memory/cart-promo-rollout.md | 只讲结账产品自己的促销上线批次，别的项目用不到 | 正文第一句「在结账产品里…」；frontmatter 的 originSessionId 对到的工作目录是结账产品 | 挪进项目 | 合并 |

## 缺陷

| 对象 | 发现 | 证据 | 建议处置 | 选项 |
|---|---|---|---|---|
| pages/cart--checkout | 产品坏了：结算按钮点了没反应；也可能是档案没跟上。控制台 TypeError | ![档案里的](docs/design/prod/pages/cart/assets/cart--checkout.png) ![现在的](docs/design/tmp/dreaming-2026-10-19/delta/pages/cart/assets/cart--checkout.png) | 开 issue | 已有 #N |

没跑成的批：pantry 页的 2 个状态（开发服务没起来），没判。下次可说全量补上。
```

## 执行段

代码在提议段那个 worktree 里读，知识库在项目目录；知识库的改动直接 `commit` 到 home（`idea-loop:wiki-conventions` 的「知识库落地」），不开 PR。**只做一次**：表里的每一行，按它自己的建议处置执行，没有一行等人确认。

顺序：

1. 先处理会删掉东西的行，再处理会改写的行，最后删除后查死链、刷各层 `index.md`（`dyna home index`，spec 层也是它）。
2. 每类行这样执行：

| 行类型 | 怎么执行 |
|---|---|
| `文档` | 照 [docs-reconcile.md](docs-reconcile.md) 的「几种情况怎么处置」：先写 ADR（提议段把草稿放在 `adr-drafts/`），再删掉整个 spec 目录；写 ADR、删 spec 时，顺带把设计档案里「决定」的来源链接 `[[<spec-slug>]]` 改指新 ADR（编号不复用、原地改写）。知识库还是旧平铺布局时，提议表先提议 `迁移布局`，执行照 `idea-loop:wiki-conventions` 的「从平铺布局迁移」 |
| `文档` 的「报警」 | 照下面 `缺陷` 一行的做法查重后开成 backlog issue，开到目标仓库（若是 spec 与代码不符，正文写两边各是什么，spec 不动，文档也不动；若是 `dyna spec skill-lint` 检出的 `AGENTS.md` / `SKILL.md` 超标或相对路径断链，正文贴原始输出，绝不直接改业务仓库代码或 `AGENTS.md`） |
| `文档` 的「提名消融」 | 只把该路径、体积与手跑 `retro-replay.mjs --ablate <路径>` 提示记入本次 dreaming 汇报的「减法消融候选」清单；不改任何文件，绝不在每周 dreaming 里直接跑付费消融回放 |
| `候选` / `DESIGN.md 条目` | 照 [candidate-distillation.md](candidate-distillation.md) 与 [design-md-reconcile.md](design-md-reconcile.md) 的「执行段」落笔；lint 过了才算执行成 |
| `缺陷` | 照 `idea-loop:issues` 的「开一个 issue」开成 backlog issue，开到**目标仓库**，标题和正文用表里起草的，查重时连状态 id 一起搜；「已有 #N」的不开。产品坏了的行只开 issue，档案不动，它的 `evidence/` 图随 tmp 目录一起丢 |
| `retro 候选` | 照 [retro-candidates.md](retro-candidates.md) 的「执行段」：建议开 issue 的，开到落点所在的仓库，并把候选文件的状态改成 `已开 issue（<链接>）`；建议驳回的改成 `驳回（<理由>）`；留在池里的不动。dreaming 不改 skill |
| `记忆` | 照 [memory-tidy.md](memory-tidy.md) 的「执行」在 home 里做、直接提交，不走下面第 3、4 步；其中 `机械化` 行照该文件「机械化」一节写任务书、标进行中并起 worker，逐个对账项目做完后收 PR 按四条合并条件处置；`转设计法候选` 写入该项目中间物目录的 `memory-design-candidates.md` 交给同一次 dreaming 的 `design-steward`；`待起名` 汇总进收尾周报「待你起名的术语」（不开 issue、不改 `GLOSSARY.md`） |
| `漏归档` | 照 [missed-archive.md](missed-archive.md) 的「执行段」：补归档是对它跑一次 ui-reviewer 归档模式、草稿过档案校验、归档命令并进 `prod/`；丢弃是删掉 `docs/design/tmp/<spec-slug>/`。都跟其余改动同一次 `commit` |
| `暂缓设计` | 照 [pending-designs.md](pending-designs.md) 的「执行段」：`留着` 不动；`删除` 把那一个目录挪进 home 的 `.backup/dreaming/<日期>/`，不删。它不进 git，不在提交里，只在汇报里说挪到哪、怎么挪回 |
| `候选` 的「起草通用原则 issue」 | 照建议开，开到 harold-skills 仓库，命令照 `idea-loop:design-modeling` 的「蒸馏」 |
| `档案对象` / `档案状态` / `初扫页面` | 产物都在 `docs/design/tmp/dreaming-<日期>/delta/`：校验过，再跑档案的归档命令整目录并进 `prod/`。步骤见 [archive-reconcile.md](archive-reconcile.md) 的「执行段」与 [initial-scan.md](initial-scan.md) 的「执行段」 |

档案对象文件的任何改动都走 `delta/` 加归档命令，包括「处理完的候选从档案对象里删掉」：把改过的对象全文放进 `delta/`，随同一次归档并进 `prod/`。

**没执行成的行**：某一行执行时失败（旧文对不上、lint 红、开 issue 失败、挪目录失败、ui-reviewer 核不过、归档命令拒绝、删档案对象时引用改不了），不重试：把那一行改过的路径上的改动撤掉，不进提交，记下哪一行、卡在哪，其余的行照常做完。撤掉后工作区里不留那一行的半成品。

3. **只提交知识库文件**：项目目录里的 `docs/`、`DESIGN.md`、`GLOSSARY.md`（`docs/design/prod/` 里归档命令写的页面、状态、组件与素材在 `docs/` 之内）。归档后 `docs/design/tmp/dreaming-<日期>/` 若还在（这次没有要归档的档案行），整个删掉，不然下一次 dreaming 会把它当成漏归档。`commit` 到 home，只列这次改到的文件，消息「dreaming：<日期> 知识库对账」，正文按节列执行了哪些行、开出去的 issue 编号、挪走的暂缓设计；没执行成的行另列一节。
4. **提交前检查**：不等人看。依次：
   - 在代码 worktree 里跑 `<项目目录>/REVIEW.md` 的验证命令（那张表里的每一条）、`dyna spec check <docs>`（它报的结构问题只管这次写的 spec，dreaming 不写 spec，所以照旧列出、不处理、不挡提交；别的报告算没过）、删除后查死链；有设计档案时跑 `dyna design archive check`。
   - 全过就第 3 步的 `commit`。有一条没过：不提交，改动留在工作区，用『推送』说哪一条没过。`commit` 报「home 没推上去」不算没过，在汇报里带上这一句，流程照走。
5. 最后报告：每个项目提交了几行、提交号；没执行成的小表；没提交成、没跑成的部分；机械化 PR 的合并/待人结果与 `待发版：dyna <版本>` 提示；「待你起名的术语」（有 `待起名` 行时：每条记忆原文与建议的词条位置，不开 issue、不改术语表）；以及只读巡检产出的「待清理噪音提示」与「减法消融候选」（有才有）。

## 收尾

- **推送只有三种情况**：有行没执行成、执行的改动没提交成、哪一部分没跑成（另有 `待起名` 行时，在收尾周报与推送里单列「待你起名的术语」一段：每条写记忆原文与建议的词条位置，不开 issue、不改 `GLOSSARY.md`）。都没有就不推送，空表（这次无事）也不发。
- **回滚**：人说「回滚某次 dreaming」，把那次提交还原（新提交抵消它，不改写历史），home 有 `origin` 的接着推送。
- **中间物何时删**：提交已进 home（空表没有要提交的）就删这个项目的中间物目录；有行没执行成的留着，没提交成的也留着，下次对账凭它在表头写「上一次（<日期>）的提议表还没处理」。
- **幂等**：同一批文档重跑，提议表应为空。
