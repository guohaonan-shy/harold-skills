# 跑一轮：机械检查 → 判档 → 跨模型评审 → 核实 → 汇报

`../SKILL.md` 的「跑一轮」第 2 步读这份。**这一轮由调用 pr-review 的主会话自己做，不起审查者子代理。** 这一步只读代码：不改代码、不提交、不推送；不碰 PR（描述、评论、合并）和 review loop 文件（SKILL.md 第 3 步才往里追加）；处置只标不执行，也不宣布能不能合并。

开工先读 [review-standards.md](review-standards.md)（两轴问什么、什么算问题、怎么验、每条怎么标处置）；处置怎么判看它的「依据：只认四种」，停不停下看会话已加载的用户规则（`~/home/AGENTS.md`），汇报的写法看 [review-report.md](review-report.md)，配图看 `idea-loop:evidence` 的「视图菜单」。

这一轮的工作目录是 `.tmp/pr-review/<PR 号>/round-<N>/`，配图放 `.tmp/pr-review/<PR 号>/evidence/`。要用到：worktree 路径（集成分支，已推送）、`<owner/repo>`、PR 号、基准分支、轮次 N、spec 路径（`<项目目录>/docs/spec/<spec-slug>/<spec-slug>.md`，给评审进程的也是它）和同目录 `tickets/`、review loop 文件（从里面读之前几轮的汇报和人的批示，**尤其是人推翻过的条目**）。有设计产物时还有 UI 走查的结果 `ui/result.json`（路径与换算见 [ui-walkthrough.md](ui-walkthrough.md)，没装 design-studio 也看它）。

## 开跑前

1. **工作区干净**（不算未跟踪的文件），本地 HEAD 已推送、等于 PR 的 head。不对就停下告诉人：审的必须是人在 PR 上看到的那个版本。工作区保持原样；需要旧状态时把那个提交导出到临时目录，不 reset、不 stash、不 checkout。
2. **merge-base**：HEAD 与 `origin/<基准分支>` 的共同祖先。
3. **有可用的跨模型评审命令行在 PATH 上**（与作者不同家族的 `codex` / `claude` / `agy`，或由运行环境选定的 provider）。都不在，停下告诉人缺什么；不装、不改配置。
4. **没有未处理的 `replay` 条目**：`dyna pr loop check .tmp/review-loop/<PR 号>.md` 列出有用例没过的，先交给人，处理完再起这一轮。

## 机械检查（Standards 轴的一半）

照 review-standards 的「机械检查」：全量测试命令、以及 CI 已在这个 head 上跑过的测试不在本机跑，读 CI 结论，写成 `<检查名> | CI 结论 | 链接`，没跑完写「CI 未完成」（不算通过）；PR 上没有检查时，全量测试先 `dyna pr full-suite show <HEAD 的完整提交号>`：有记录、退出码 0，就复用，写成 `全量测试 | 复用 <head> 的本机结果`；没有记录（退出 2）、记录是红的、或 head 变了，才本机跑，跑完 `dyna pr full-suite record <head> <退出码> <日志文件>`。typecheck、lint 照旧本机跑，每条输出过一遍 `dyna pr diagnostics filter <merge-base>`，记下每条命令的退出码、只留改动行的诊断、其余的计数；跑不了的写「未运行：<原因>」。再跑 `dyna pr skill-growth <merge-base>`，列出主体字数变了的 SKILL.md 和 agent 定义（改前 → 改后），只报事实，增长合不合适交给 Standards 判。核实某条发现要跑测试时，只跑对应的那几个。这些结果是事实，原样交给 Standards 进程。

## 判档：轻档还是重档

每轮起跨模型评审前判一次档位。轻档、重档只差跨模型评审怎么跑（下一节）；机械检查、核实、`dyna pr candidates submit` 校验和汇报两档一样。顺序查，命中即停；**拿不准一律重档**：

1. **人指定了档位**（「走重档」「走轻档」）：照人说的，优先级最高。只管本轮；人说了以后都这样，就持续到人改口（从 review loop 文件里人的批示找）。
2. **轻档连修 2 轮**：review loop 文件里此前最近 2 个 review 条目都是 `"tier":"light"`，且两轮都有修复（只数「修」）→ 重档。
3. **有设计产物**（这一轮要起 UI 走查）→ 重档。
4. **第 1 轮**看整份改动（merge-base 到 HEAD）。改动全部落在下面四类、又没命中排除清单 → 轻档；否则重档。
   - **低风险四类**：纯文档、注释、README 或测试文件；单模块局部小 bug 修复，不改架构、跨模块接口或公共契约；改动文件全落在项目规则文件写明的内容路径里的纯内容更新；skill / agent 文档只改措辞、修断链、同步 README，不改流程与行为规则。
   - **排除清单**（命中任一项就重档）：涉及安全、权限、认证、支付、生产数据或数据库迁移；新增功能或跨模块接口变更；新增或修改核心 workflow / skill / agent 的流程规则、判断标准或 prompt 行为；纯内容更新里夹着内容路径以外的改动。
5. **第 2 轮起**看上一轮 `verify` 条目记的 head 到当前 HEAD 的增量（本轮的修复）：只是局部小修（一两处断言、文案、单点条件），没碰排除清单、没扩范围、没改设计 → 轻档（重档 PR 由此降档）；否则 → 重档（轻档 PR 由此升档）。

判完记下档位和一句理由（命中第几条、看的是哪段改动），写进汇报开头和条目标记的 `tier`（「写出汇报」）。夜间模式照同一套规则自己判，不停下问人。

## 跨模型评审：重档两个进程并行，轻档一个进程

prompt 是固定模板，只填这一轮不一样的引用。先把机械检查结果写进工作目录的 `checks.md`，把前几轮人批了「不修」或「开 issue」的条目写进 `wontfix.md`（没有就写「无」）。规则来源照 review-standards 的「规则来源：只认写下来的」列。命令拒绝时照它说的补齐再跑。不写死模型名；重档传 `--tier t3`、轻档传 `--tier t2`（读取 `dyna env` 对应档位，不写死 `--effort` 免得盖掉档位内强度；未配置或档位 provider 命中 `--exclude-provider self` 时均自动丢弃冲突档位并跨家族回退，在 PATH 上挑与当前会话不同家族的可用 provider；需临时覆盖可追加 `--provider` / `--model` / `--effort`）。两档都：

- **沙箱保持默认只读**，不加 `--sandbox workspace-write`；模板里也已写明只读。
- 超时退出 124 并结束整个进程组，那一轴记为「未完成」。启动失败、非零退出、没有结果都算未完成，**未完成不等于没问题**。
- 原始输出就是 `--out` 的文件（过程日志在 `<out>.log`），留在工作目录。

### 重档：Spec、Standards 两个进程并行

```
dyna agent review prompt spec <工作目录>/spec-prompt.md worktree=<worktree> base=<merge-base> spec=<spec 路径> tickets=<工单目录> wontfix=<工作目录>/wontfix.md
dyna agent review prompt standards <工作目录>/standards-prompt.md worktree=<worktree> base=<merge-base> rules=<规则来源的路径，逗号隔开> checks=<工作目录>/checks.md wontfix=<工作目录>/wontfix.md
```

然后**并行**在后台起两个进程，各自等它退出：

```
dyna agent review run --tier t3 --exclude-provider self --prompt-file <工作目录>/spec-prompt.md --cwd <worktree> --out <工作目录>/spec-out.md
dyna agent review run --tier t3 --exclude-provider self --prompt-file <工作目录>/standards-prompt.md --cwd <worktree> --out <工作目录>/standards-out.md
```

- 命令自带 20 分钟超时。**20 分钟是总预算，从这两个进程起跑的那一刻算，两轴评审与等 UI 走查结果共用**，不是各 20 分钟。

### 轻档：一个进程，先审 Spec 再审 Standards

```
dyna agent review prompt light <工作目录>/light-prompt.md worktree=<worktree> base=<merge-base> spec=<spec 路径> tickets=<工单目录> rules=<规则来源的路径，逗号隔开> checks=<工作目录>/checks.md wontfix=<工作目录>/wontfix.md
dyna agent review run --tier t2 --exclude-provider self --timeout 10m --prompt-file <工作目录>/light-prompt.md --cwd <worktree> --out <工作目录>/light-out.md
```

- 输出是一个 `{"spec": [...], "standards": [...]}`：拆成两组候选，`spec` 当 Spec 进程的输出、`standards` 当 Standards 进程的输出，往下核实、去重、校验、分开编号照旧。进程未完成，两轴都记「未完成」。

## 等 UI 走查的结果

有设计产物时，进「核实、画图、校验」第 1 步（并进候选）之前，确认它（谁起 UI 走查、各种结果怎么办见 [ui-walkthrough.md](ui-walkthrough.md)）：

- 文件已经在位，或 UI 走查已交回：照那份的「拿回什么」办，不再等。
- 还不在，也没交回：先做不依赖它的事（等两个评审进程、整理机械检查），每隔一会儿看一次；从两个评审进程起跑算起总共 20 分钟到了还没出现，UI 这一轴同样记「未完成」，写进「没覆盖到的」，说明是等超时。**未完成不等于没问题**，不要因为没有 UI 发现就写成「UI 没有问题」。
- 之后文件才出现：这一轮不再用它，会话里告诉人它晚到了。

## 核实、画图、校验

1. **合并候选**：同一个失败行为、同一种修法的只留一条。去掉人在之前几轮批了「不修」或「开 issue」、这一轮又没有新证据的。**从 review loop 里人的批示找出推翻记录**（「推翻 C1」「这个不用改」这类），照 review-standards 的「后面几轮」处理：不再按同一依据标成照规则，标「要你决定」，前提里说明上一轮按什么依据处理、被推翻了。
   **UI 走查的发现也在这里并进来**：照 [ui-walkthrough.md](ui-walkthrough.md) 的「拿回什么」换成 Spec 候选（图的文件名以 `r<N>-ui-` 开头），与评审进程的 Spec 候选一起去重，同一个失败行为留证据更清楚的那条。它们不再由评审进程重审，但**要核实**：引文是否真在原文里、图是否真存在、所说的行为是否看得出来；对不上的照样走第 5 步被丢弃或改写。它的 `coverage` 写进汇报折叠区：走过的状态与边进「核对过、没有问题的」，进不去、标了「人看」、没来得及跑的进「没覆盖到的」。
2. **Spec 候选逐条核实**（review-standards 的「Spec 轴」），标明 `behavior`：
   - **行为问题**：先调 `idea-loop:verify`，照它场景表对应的一行真的走一遍，把复现结果做成最快能让人看懂的证据，标明 `on_screen`；界面上看得到的必须有取自实现的截图。**复现不了的不做证据**，让它在第 5 步被校验掉，原因写「没复现：<卡在哪>」，不开 issue；证据落在那一行「不算数的」一栏里的也算复现不了（付款、丢数据、越权例外，照 review-standards 同一节）。
   - **非行为问题**：用 diff 核实，没有证据块。说到用户在某种情况下会碰到什么的候选不算这一类，哪怕写成文字矛盾。
3. **给每条候选标处置**，照 review-standards 的「每条候选标处置」，每条都要标。改动行以外的存量只在「Standards 轴」那三种例外下报。
4. **写成拍板的人读得懂的样子**：照 review-standards 的「每条写成拍板的人读得懂的样子」和 [review-report.md](review-report.md)。位置全放 `locations`。
5. **校验**：`dyna pr candidates submit candidates.json <merge-base> <证据目录> <N> --spec <spec 路径>`（不带 `--spec`，种类是「目标」的依据会被丢弃）。`discarded` 进「丢弃的候选」。`rewrite` 不为空（退出码 2）就改写那几条再跑，直到为空；校验过了才算候选交齐。只有 `spec` 与 `standards` 里的条目进汇报。
6. **编号**：UI 走查条目原来的 `U1` 等编号作废，Spec 依次 `S1`、`S2`……，Standards 依次 `C1`、`C2`……。

## 写出汇报

照 [review-report.md](review-report.md) 写（来自 review），存成 `.tmp/pr-review/<PR 号>/round-<N>/report.md`：

- 第一行是 review loop 的条目标记 `<!-- idea-loop-entry {"kind":"review","round":<N>,"tier":"<light|heavy>"} -->`，`tier` 是「判档」判出的档位；开头一句写明本轮档位和判档理由（[review-report.md](review-report.md)）。
- 「已按规则处理」一节只放照规则的候选里属于四类的（分类和每条的写法照 home 固定文案「其余你自己定」「替我定掉、交给我的」），每条行尾留 `〔链接〕` 占位（之后补成提交或 issue 链接）；其余只关于代码怎么写的，一行一条记进「只关于代码怎么写的」一节，不进会话。列进这两节的不在下面重复。
- **图写本地路径**，相对 review loop 文件所在的 `.tmp/review-loop/`，即 `../pr-review/<PR 号>/evidence/r<N>-….png`。不上传。
- 写完自己读一遍折叠区以外的部分：有没有反引号、路径、提交号、章节编号。

## 做完手上有什么

交给 SKILL.md 第 3 步往下的是：汇报文件；每个条目的处置（照规则·动作 / 要你决定）和指到的工单文件；读到的推翻记录和据此改成「要你决定」的条目；每条机械检查命令的退出码、改动行上的诊断数、其余计数；本轮档位和判档理由；未完成的轴或检查及原因（含晚到的 UI 走查结果）；丢弃的条数；缺词（概念 → 推荐叫法）。原始评审输出、检查日志、复现过程都留在工作目录，不搬进会话。
