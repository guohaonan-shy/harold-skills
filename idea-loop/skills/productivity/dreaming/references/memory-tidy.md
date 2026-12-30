# 记忆整理

一台设备只有一份记忆：home 仓库（`~/home`，`IDEA_LOOP_HOME` 可覆盖，下面都写 `~/home`）的 `memory/`，用户级 `autoMemoryDirectory` 指到那里。Claude Code 每轮只加载它的根索引 `MEMORY.md` 的前 140 行、25,000 字节（超 140 行再写一条会被拦下，超 25,000 字节尾部被截断）。这一段每次把根索引压回上限以内、把只跟一个项目有关的条目挪进那个项目自己的记忆目录，并同步治理各项目的 `projects/<名字>/memory/MEMORY.md`（≤ 80 行 / 12 KB 预算告警、断链、孤立文件、已收工/退役条目毕业清理）。dreaming 自己做，不起 agent：输入是索引加每条的 frontmatter，放得进上下文。

## 什么时候跑、在哪跑

- 记忆一段在提议段之前跑，全量调用时先做它；人说「只跑记忆」就只做它，只出 `记忆` 一节。
- **在 home 里做**：dreaming 开在 home 里也能跑，不需要 `DEVELOPMENT.md`；home 只有 main，不开 worktree、不开 PR，直接在 home 里提交。
- `~/home` 或它的 `memory/` 不存在，跳过这一段，一行说明「未跑：home 里没有 memory/」。
- 中间物放 `~/home/.tmp/dreaming/<YYYY-MM-DD>/`（`proposal.md`、`ask.md`）。home 的 `.gitignore` 忽略 `.tmp/`。

## 整理之后的形状

```
~/home/
├── memory/
│   ├── MEMORY.md                  根索引：跨项目的条目，加「## 项目」一节，每个有项目记忆的项目一行指针
│   └── <条目>.md                   跨项目的条目
└── projects/<名字>/
    ├── AGENTS.md                  项目地图，有一行指到下面的索引
    └── memory/
        ├── MEMORY.md              项目记忆索引：格式同根索引，不每轮加载，预算告警线 ≤ 80 行 / 12 KB
        └── <条目>.md               只跟这个项目有关的条目
```

「## 项目」一节每行一个项目：`- [<名字> 的项目记忆](../projects/<名字>/memory/MEMORY.md) — <N> 条：<几个主题词>`。索引的每一行：`- [<标题>](<文件>.md) — <一句钩子>`。

## 1. 量

跑 `dyna home memory check`，记下退出码和它点名的每一条（根索引超行/超字节、断链、根或项目目录没进索引的孤立文件、坏的项目指针、项目索引超 80 行 / 12 KB 预算告警，以及未在根索引「## 项目」里登记的项目索引）。完成条件：这一次的起点读数记下了。

## 2. 判每一条

读根索引和每份条目的 frontmatter；**正文只在需要时读**：要合并、要订正、要判一条有项目出处（项目前缀、`originSessionId` 对得上某个项目）的条目归不归那个项目，或判 `dyna home memory feedback` 列出的未处置 `feedback` 记忆（及正文已带 `机械化：` 行的条目）能不能机械化、是不是已被项目知识库或已上线检查覆盖，以及是不是尚未沉淀的产品术语。没有项目出处的条目不为判归属读正文，留在根里。每条有话要说的，在 `~/home/.tmp/dreaming/<日期>/proposal.md` 里落一行，进提议表的 `记忆` 一节（形状照 [proposal-table.md](proposal-table.md)，对象写文件路径，证据写读到的原文或 frontmatter 字段）。没话要说的条目不进表；没有行就写一行 `无`。

**判归属**（要不要挪进项目），先看出处，再看内容：

1. **出处**：条目名字开头的项目前缀（复制旧记忆进 home 时加的）；frontmatter 的 `originSessionId`——用 `dyna retro locate --session <originSessionId>`（覆盖 Claude Code `~/.claude/projects/*/`、Antigravity `~/.gemini/antigravity-cli/brain/*/.system_generated/logs/transcript.jsonl` 与 Codex `~/.codex/sessions/`）找到对应转录，取它的工作目录，对那个目录的 git 远端，再去 `~/home/AGENTS.md` 的「## 项目」里按 `host/owner/repo` 找项目（`dyna home where` 比较远端的写法）。找不到转录是常事（旧转录会被清理），那就只看前缀。
2. **内容**：出处只说明「在哪个项目里记下的」。正文点名了这个项目自己的东西（它的表、页面、脚本、产品术语），或者写明「在 X 项目里」，换到别的项目做法不变，才算只属于它。
3. **判不准留在根里**：多占一行索引，比让别的项目的会话看不到一条规矩便宜。

**判项目记忆索引（`projects/<名字>/memory/MEMORY.md`）**：对每个存在 `memory/MEMORY.md` 的项目，判法同根记忆，同样读它的项目索引与各条目 frontmatter（尤其是 `## project` 一节和 `dyna home memory check` 点名告警/报错的索引），并对每条 `feedback` 记忆同样答「能不能机械化」「是不是已被覆盖」两问：

1. **已收工或退役**：`## project` 里点名的 PR / issue 已合并或关闭，或标题/钩子已标 `(已退役)` / 已收尾且没有待办 → `毕业`；若已被更新的条目完全取代 → `删除`。
2. **孤立文件与未登记索引**：`projects/<名字>/memory/` 下未进项目索引的 `.md` 文件，按内容补进索引、移进 `projects/<名字>/memory/graduated/` 或 `删除`；未在根索引「## 项目」登记的项目索引补加指针并写明条数。
3. **项目索引预算（≤ 80 行 / 12 KB）**：超告警线时优先做毕业、合并、删除过时条目，再缩短过长索引行，压回预算以内，并同步更新根索引「## 项目」里的条数。

**去重与沉淀（判「是不是已被覆盖」）**：对根记忆与各项目记忆里的每条记忆，多问一句「是不是已被覆盖」，把去重范围扩到项目知识库与已上线检查；**知识库不往记忆沉淀**（项目知识库已由项目地图按需读取，不反向抄进常驻记忆）。

- **跨项目读知识库的时机与方式**：记忆一段排在逐个对账项目之前，代码 worktree 还没切。项目目录里的知识库（`DESIGN.md`、`GLOSSARY.md`、`REVIEW.md`、`docs/domain/`、ADR）直接读 `~/home/projects/<名字>/`；代码仓库里的 `DESIGN.md` 与已上线检查（钩子、lint、测试、命令行检查），用登记的本地 clone 先 `fetch` 后读 `origin/<基准分支>`（不动本地工作树，基准分支取该项目 `DEVELOPMENT.md` 的「分支」节）。
- **已被覆盖 → `删除`（沉默不等于过期）**：根记忆或项目记忆说的事，若已沉淀进 `~/home/AGENTS.md`（含固定文案或跨项目规矩）或已装插件规则（如 skill / reference），或已由检查强制（带已合并的 `机械化：` 行，或在代码仓库里找得到对应检查），或已写在项目知识库（`DESIGN.md`、`GLOSSARY.md`、`REVIEW.md`、`docs/domain/`、ADR）里且记忆没有多出的细节 → 建议处置 `删除`，证据写明覆盖它的具体位置（文件路径与章/行或检查名），避免常驻上下文重复加载。**沉默不等于过期**：长期未再提及或冷门不作为 `删除` 理由，仅凭上述明确覆盖位置或明确反证（指向的文件、功能、流程已不存在）删除。
- **记忆 → 术语表（`待起名`）**：是产品术语、该项目 `GLOSSARY.md` 没有的 → 建议处置 `待起名`：写进周报「待你起名的术语」（记忆原文 + 建议的词条位置），不开 issue、不改 `GLOSSARY.md`（起名只由人在 grill 里做）。

**先判冲突（冲突先核出处权威度再看时间）**：两条规矩对同一情形给出相反的做法时，先核对双方出处——高权威出处（明确 Harold 拍板、issue/PR/ADR 定案、用户原话）优先于低权威来源（无出处推断、仅带 `· from: another agent` 标记的转述）。低权威晚近条目不得覆盖高权威旧规矩，改为落 `待裁决` 保留双方交周报裁决；同等高权威无法自动判断时也走 `待裁决`；仅在同权威度且明确后者取代前者时走 `合并` 并以较晚提交时间为准（看 home 里这两个文件的最近提交时间）。落入 `待裁决` 的冲突双方保留原样、不删改正文，不进入下面的机械化二选一。

**判能不能机械化**：必跑 `dyna home memory feedback` 取得全部未处置的 `feedback` 记忆清单，不靠人眼泛扫全部记忆文件。已带 `机械化：` 行的条目仍照下方「[机械化](#机械化)」的「下周分流」处理（不再重复起 worker）；已落入 `待裁决` 的冲突双方跳过本步，不删改正文。对清单里其余每一条未处置记忆，读正文回答：「违反它能不能由脚本从一个文件、一份 diff 或一条命令上判出是 / 否，且落点仓库里还没有这样的检查？」，并必须落盘二选一结果：

- **可机械化**：核对落点仓库已有检查（钩子、lint、测试、命令行检查），确认缺失后建议处置 `机械化`（证据写记忆原文要点、落点仓库与要扩展的现有检查；单次 dreaming 最多挑 2 条，**反回声链计数**：按独立来源去重后的事故次数多的先做，同一事件跨会话、跨任务或跨 issue 转述抄写多处只计 1 次，按独立会话、独立任务或独立 issue 计数；超出单次上限的条目暂不写标记，留到下周重判）。
- **纯偏好或无法脚本判定**：建议处置 `订正`，在记忆正文末尾追加一行 `不可机械化：<一句话理由>`，下周由 `dyna home memory feedback` 自动跳过、不再重判。

其余的建议处置按下表选，闭集同 `dyna dreaming table submit`。

完成条件：`dyna home memory feedback` 列出的每条未处置 `feedback` 记忆都已落盘二选一结果（选中 `机械化` 或 `订正` 写入 `不可机械化：<一句话理由>`；超出单次 2 条上限的待机械化项与落入 `待裁决` 的冲突双方除外），所有条目都答了「是不是已被覆盖」，有话要说的条目都已落进提议表「记忆」一节。

## 建议处置，和执行时做什么

| 建议处置 | 什么时候 | 执行时做什么 |
|---|---|---|
| 挪进项目 | 只跟一个项目有关 | 文件挪进 `projects/<名字>/memory/`（没有这个目录就建，连同它的 `MEMORY.md`），项目索引加一行，根索引删这一行；那个项目在根索引「## 项目」里还没有指针就加一行，已有的更新条数 |
| 合并 | 两条以上讲同一件事；或同权威度且明确后者取代前者的相反做法 | 保留内容更全的那份的路径，把另一份的内容并进去，删掉另一份，改掉指向它的链接；同权威度且明确后者取代前者时，以较晚提交时间为准，合并后的正文注明取代了哪条 |
| 订正 | 事实变了，或写着「下周」「这个月」这类相对时间；或 `feedback` 记忆经判定属纯偏好、无法由脚本判定 | 改正文和索引行，相对时间改成绝对日期；无法脚本判定的 `feedback` 记忆在正文末尾追加 `不可机械化：<一句话理由>` |
| 毕业 | project 类条目的事已经收工（它点名的 issue / PR 已关闭或合并，或标题/钩子标着 `(已退役)` / 已收尾、没有待办），根记忆与 `projects/<名字>/memory/` 均适用 | 只从索引删这一行，文件保留；移进同级的 `graduated/`（根目录移进 `memory/graduated/`，项目目录移进 `projects/<名字>/memory/graduated/`），否则 `dyna home memory check` 会报它没进索引；若是项目记忆，同步更新根索引「## 项目」里的条数 |
| 删除 | 整条被别的条目取代，说的东西已经不存在（文件、功能、流程都查不到），已由检查强制（带已合并的 `机械化：` 行或在代码仓库找到对应检查），或内容已沉淀进 `~/home/AGENTS.md` / 已装插件规则 / 项目知识库（`DESIGN.md`、`GLOSSARY.md`、`REVIEW.md`、`docs/domain/`、ADR）且无额外未迁移细节（证据写覆盖位置）；长期未提及不作删除理由 | 删文件和索引行；若是项目记忆，同步更新根索引「## 项目」里的条数 |
| 缩短索引行 | 索引行带了该在正文里的细节 | 改写成一句钩子，≤150 字 |
| 机械化 | `feedback` 记忆的规矩能由脚本从一个文件、一份 diff 或一条命令判出是 / 否，且落点仓库还没有对应检查（一次最多 2 条，按独立来源去重后的事故次数多者优先） | 照下方「[机械化](#机械化)」写任务书、正文末尾标 `机械化：进行中（<日期>）`、起 worker，逐个对账项目做完后收 PR 并过四条合并条件 |
| 待起名 | 记忆里出现尚未进 `GLOSSARY.md` 的产品术语 | 汇总记忆原文与建议的词条位置，写入收尾周报与推送的「待你起名的术语」一段；不开 issue、不改 `GLOSSARY.md`，记忆暂留待人起名 |
| 待裁决 | 冲突按第 2 节核权威度后无法自动裁定 | 不删改冲突双方的记忆文件或索引行，按 [proposal-table.md](proposal-table.md) 第 5 步写入「待你裁决的记忆冲突」一段；不阻塞其余记忆提交 |

## 3. 执行

1. 每一行，照上表做完；某一行做不下去，撤掉它改过的路径，记为没执行成，其余的照常。
2. 再跑 `dyna home memory check --proposal ~/home/.tmp/dreaming/<日期>/proposal.md`（防静默遗忘门禁：核对相对 `HEAD` 的记忆移除均已在提议表声明），退出码 0 才往下；退出码 2 时按报错逐条补齐提议表或恢复误删后重跑。仍超根索引上限或有项目索引超 80 行 / 12 KB 告警线，按**先毕业、再挪进项目、再合并、最后缩短索引行**的顺序，从剩下的条目里继续找能做的，每压一档跑一次 `dyna home memory check --proposal ~/home/.tmp/dreaming/<日期>/proposal.md`，直到退出码 0 且项目索引告警清零（确实无法再删的活跃条目在汇报里说明原因）。
3. **只提交自己改的路径**：`memory/` 和 `projects/*/memory/` 下自己改过、删掉、挪走的每个路径逐个列出（挪走和删掉的原路径也要），不全量 add（别的会话正在写的不带进来）。在 home 里提交一次：`dyna git commit <路径…> --message="dreaming <日期>：记忆整理" --repo=<home>`；home 有 `origin` 就 `dyna git push --repo=<home>`。
4. 没有任何改动（`dyna home memory check` 一开始就是 0、也没有行）：不提交。

完成条件：`dyna home memory check --proposal ~/home/.tmp/dreaming/<日期>/proposal.md` 退出码 0，home 多了这一个提交（或没有改动）；提交完就删 `~/home/.tmp/dreaming/<日期>/`，有行没执行成，或仍有机械化 worker 运行中时留着，等收完 worker 再清。

## 机械化

把能由脚本判定的 `feedback` 记忆规矩做成代码仓库里的自动检查并按条件自动合并，只在提议表出现 `机械化` 行、或记忆末尾带 `机械化：` 行、或检测到已合并检查误拦时走这一节。

### 1. 额度、任务书与起 worker（在记忆一段执行）

- **一次最多 2 条**：同一次 dreaming 最多执行 2 条 `机械化`，按独立来源去重后的事故次数多的先做（口径见第 2 节「反回声链计数」）；超出的条目留到下周重判，不进表、不写标记。
- **按落点仓库写任务书**：每个有任务的落点仓库写一份 `~/home/.tmp/dreaming/<日期>/mechanize-<仓库名>.md`，顶部写明目标仓库本地 clone 路径、基准分支与 `<owner/repo>`（由 `dyna home where --project <项目名>` 取得）。每条要做的检查写清四项：
  1. 记忆原文与文件路径；
  2. 扩展哪个现有检查（点名目标仓库已有钩子、lint、测试或命令行检查，优先扩展已有检查）；
  3. 在哪条历史错误上要红（可复现的坏输入、坏命令或坏 diff，以及验证用的检查/测试命令）；
  4. 独立 worktree 与改动范围：对每条检查先跑 `dyna worktree add mechanize-<检查短名> --repo <本地 clone 路径> --base <基准分支> --branch mechanize/<检查短名>` 从 `origin/<基准分支>` 建自己的 worktree，所有改动、测试、提交与开 PR 都在这个独立 worktree 里完成（不在人登记的本地 clone 工作树里切分支或改动文件）；改动只落在任务书点名的检查、它的测试和该插件 `README.md`，**绝不直接修改业务代码仓库的 `AGENTS.md`、`CLAUDE.md`、`SKILL.md` 或 `references/`**；一条检查一个 worktree、一个分支、一个提交、一个 PR（`dyna pr open <owner/repo> --base <基准分支> --ready --title <标题> --body-file <正文文件>`），交回每条检查的 PR 链接、分支名与 worktree 绝对路径；worker 不自行合并，也保留 worktree 交由 dreaming 核验后收回。
- **标记进行中**：在每条选中记忆的正文末尾加一行 `机械化：进行中（<日期>）`，随本次记忆整理一并提交进 home。
- **起 worker**：每个有任务的落点仓库起一个 worker 会话，照运行环境『子代理』能力（`dyna runtime show 子代理`）里 `memory-mechanizer` 角色的配置启动（该角色没有 agent 定义文件，任务书就是它的全部说明，任务书第一行写「先读 `<插件根目录>/runtime/worker-contract.md`」；传入目标仓库本地 clone 路径、基准分支与任务书绝对路径，明确要求 worker 每条检查先用 `dyna worktree add` 从 `origin/<基准分支>` 建独立 worktree、在里面一条检查一个分支，不在人登记的本地 clone 工作树里切分支，交回 PR 链接、分支名与 worktree 路径）。dreaming 不等它，立刻往下跑「逐个对账项目」。

### 2. 收 worker 与四条合并条件（在逐个对账项目全部做完后）

等各 worker 交回（上限 2 小时）。对交回的每个新检查 PR（及下周重过的 `（待人）` PR），先确认独立 worktree 就位（worker 未交回路径或下周重过时，跑 `dyna worktree add mechanize-check-<PR 号> --repo <本地 clone 路径> --base <基准分支> --branch <PR 分支>` 建独立 worktree，不动人登记的本地 clone），再逐条过以下四条合并条件，全部满足才由 dreaming 合并；缺任何一条就留给人（误拦回滚 PR 不套用这四条，改走下方「4. 误拦回滚」单列的回滚合并条件）：

1. **最新基准 + 验证全绿**：
   - 更新基准：`dyna git merge origin/<基准分支> --repo <worktree 路径>`（有新合入再跑 `dyna git push --repo <worktree 路径>`）→ 通过时看到：退出码 0、无冲突输出。
   - 等 CI：`dyna pr checks <owner/repo> <PR 号>` → 通过时看到：退出码 0，第一行输出 `green` 或 `none`（`red` 退出 1、`timeout` 退出 124 均不满足）。
   - 跑项目验证：在 `<worktree 路径>` 内逐条跑 `<项目目录>/REVIEW.md`「验证命令」里的全量测试、typecheck、lint 与结构检查 → 通过时看到：每条命令退出码 0（lint 输出为空、结构检查打印 `ok:`）。
2. **新检查红绿证明**：
   - 历史错误见红：在 `<worktree 路径>` 内按任务书「历史错误」构造复现输入，跑新增/扩展的检查命令（或对应红绿回归测试命令）→ 通过时看到：退出码非 0（或钩子输出阻断 JSON），报错命中记忆所述违规。
   - 当前基准见绿（0 误拦）：
     - lint / 静态检查类：在已合入最新 `origin/<基准分支>` 的 `<worktree 路径>` 内对全量代码跑该检查命令 → 通过时看到：退出码 0、0 条报错。
     - 命令钩子类：从 `origin/<基准分支>` 只读 worktree 取基准版钩子（没有现成只读 worktree 时先跑 `dyna worktree add mechanize-base-<PR 号> --detach --repo <本地 clone 路径> --base <基准分支>`，跑完 `dyna worktree remove` 收回，不在人登记的本地 clone 工作树里切分支；新增钩子在基准分支尚不存在时 `BASE_HOOK='true'`），用下面管道从本机最近 7 天会话记录提取真实跑过的 Bash 命令——先按文件修改时间（`-mtime -7`）粗筛会话文件，再按每条命令自己的时间戳（Claude Code `.timestamp`、Antigravity `.created_at`）筛掉 7 天以前的记录，保证仍在更新的长会话只贡献最近 7 天的命令（覆盖 Claude Code `~/.claude/projects` 与 Antigravity `~/.gemini/antigravity-cli/brain`；Codex `~/.codex/sessions` 以 JS `exec` 脚本文本而非单条 Bash 命令记录，不纳入），去重后把同一批命令逐条按 PreToolUse 事件 JSON（`{"tool_name":"Bash","tool_input":{"command":...}}`）分别喂给 `BASE_HOOK` 与 `PR_HOOK` 对照统计（退出码非 0 或输出含 `"decision":"deny"` / `"permissionDecision":"deny"` 均计拦下）：

       ```sh
       BASE_HOOK='<基准分支上的钩子命令；新增钩子无基准版时填 true>'
       PR_HOOK='<PR worktree 里的钩子命令>'
       {
         find ~/.claude/projects -name '*.jsonl' -mtime -7 -exec jq -Rc 'fromjson? // empty | objects | select(.type=="assistant" and (.timestamp|type=="string")) | .timestamp as $ts | (.message.content? // [])[]? | select(type=="object" and .type=="tool_use" and .name=="Bash" and (.input.command|type=="string")) | {ts:$ts,cmd:.input.command}' {} + 2>/dev/null
         find ~/.gemini/antigravity-cli/brain -name 'transcript.jsonl' -mtime -7 -exec jq -Rc 'fromjson? // empty | objects | select(.created_at|type=="string") | .created_at as $ts | (.tool_calls? // [])[]? | select(type=="object" and .name=="run_command" and (.args.CommandLine|type=="string")) | {ts:$ts,cmd:(.args.CommandLine | (fromjson? | strings) // .)}' {} + 2>/dev/null
       } | BASE_HOOK="$BASE_HOOK" PR_HOOK="$PR_HOOK" python3 -c '
       import json, os, re, subprocess, sys
       from concurrent.futures import ThreadPoolExecutor
       from datetime import datetime, timedelta, timezone

       base_hook, pr_hook = os.environ["BASE_HOOK"], os.environ["PR_HOOK"]
       cutoff = datetime.now(timezone.utc).replace(microsecond=0) - timedelta(days=7)
       seen, events, earliest = set(), [], None
       for line in sys.stdin:
           line = line.strip()
           if not line:
               continue
           rec = json.loads(line)
           try:
               dt = datetime.fromisoformat(re.sub(r"[Zz]$", "+00:00", re.sub(r"\.\d+", "", rec["ts"])))
           except ValueError:
               continue
           if dt.tzinfo is None:
               dt = dt.replace(tzinfo=timezone.utc)
           if dt < cutoff:
               continue
           if earliest is None or dt < earliest:
               earliest = dt
           cmd = rec["cmd"]
           if cmd not in seen:
               seen.add(cmd)
               events.append((cmd, json.dumps({"tool_name": "Bash", "tool_input": {"command": cmd}}, ensure_ascii=False)))

       deny_re = re.compile(r"\"(?:permissionDecision|decision)\"\s*:\s*\"deny\"")

       def check(hook, ev):
           p = subprocess.run(hook, shell=True, input=ev, text=True, capture_output=True)
           out = (p.stdout + p.stderr).strip()
           return (p.returncode != 0 or bool(deny_re.search(out))), p.returncode, out

       def run(item):
           cmd, ev = item
           b_deny, b_rc, b_out = check(base_hook, ev)
           p_deny, p_rc, p_out = check(pr_hook, ev)
           return (cmd, b_deny, b_rc, b_out, p_deny, p_rc, p_out)

       with ThreadPoolExecutor(max_workers=8) as ex:
           rows = list(ex.map(run, events))

       base_blocked = [r for r in rows if r[1]]
       pr_blocked = [r for r in rows if r[4]]
       added = [r for r in rows if not r[1] and r[4]]
       dropped = [r for r in rows if r[1] and not r[4]]
       for cmd, _, _, _, _, rc, out in added:
           print("ADDED_BLOCK(rc=%d): %s | %s" % (rc, json.dumps(cmd, ensure_ascii=False), out.splitlines()[0] if out else ""))
       for cmd, _, rc, out, _, _, _ in dropped:
           print("DROPPED_BLOCK(base_rc=%d): %s | %s" % (rc, json.dumps(cmd, ensure_ascii=False), out.splitlines()[0] if out else ""))
       print("total=%d base_blocked=%d pr_blocked=%d added=%d dropped=%d earliest=%s" % (
           len(rows), len(base_blocked), len(pr_blocked), len(added), len(dropped),
           earliest.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ") if earliest else "none"))
       '
       ```

       → 通过时看到：管道退出码 0、末尾打印 `total=<N> base_blocked=<B> pr_blocked=<P> added=<A> dropped=<D> earliest=<UTC 时间>`（本机最近 7 天有会话记录时 `total` > 0 且 `earliest` 在最近 7 天内），`dropped=0`（原基准拦下的命令 PR 仍全部拦下，未削弱原有保护），且打印出的每一条 `ADDED_BLOCK(...)` 都属于记忆说的那种错误、无关命令新增拦下数为 0（无历史违规时 `added=0`；基准与 PR 均拦下的 `base_blocked` 属钩子原有规则的正常拦截，不算误拦）。
3. **改动范围严格受控**：
   - 查变更文件：`dyna pr view <owner/repo> <PR 号> --fields files`，取输出 JSON 的 `files[].path`，逐条比对任务书「改动范围」白名单（点名的检查、它的测试、该插件 `README.md`，绝不含业务代码仓的 `AGENTS.md`、`CLAUDE.md`、`SKILL.md` 或 `references/`）→ 通过时看到：命令退出码 0，且白名单外路径数为 0（多出任何路径即不满足，报「改动越出范围」并列出多余路径）。
4. **规范审查无阻塞**：dreaming 自己读一遍 PR diff，逐条过目标项目 `CODING_STANDARDS.md`，无阻塞项。

按核验结果处置，收回独立 worktree，并更新对应记忆末尾的 `机械化：` 行（只提交改动到的记忆路径与 `RULES_MAP.md` 进 home）：

- **四条全满足**：由 dreaming 跑 `dyna pr merge <owner/repo> <PR 号> --method <合并方式>`（合并方式取 `<项目目录>/DEVELOPMENT.md` 的「分支」节）合并该 PR，再用 `dyna worktree remove <worktree 路径> --repo <本地 clone 路径>` 收回 worktree，记忆行改为 `机械化：<PR 链接>`。合并后紧接两步收口（**绝不直接修改业务代码仓库的指令文档或参考文件**）：
  1. **追记对照表**：若对应项目目录存在 `RULES_MAP.md`，机械追加一行（规则摘要、强制层级、强制手段、文档/散文位置；已存在同一检查则更新该行），随记忆更新一并提交进 home。
  2. **定向清理残留散文**：只读扫描目标代码仓库的 `AGENTS.md`、`CLAUDE.md`、`skills/**/*.md`、`references/**/*.md`，若命中与该新检查重复的旧散文，在目标代码仓库查重（按规则关键词与文件路径搜已开 issue，已有就不重复开）后开一条定向清理 `backlog` issue（写明新检查位置与待清理散文路径）。
  若改动落在 `dyna`，不自行发版，周报里写一行 `待发版：dyna <版本>`。
- **任一条不满足**：保留 PR 不合并，跑 `dyna worktree remove <worktree 路径> --repo <本地 clone 路径> --force` 收回本地 worktree（远端 PR 分支不受影响），记忆行改为 `机械化：<PR 链接>（待人）`，记入「没执行成的行」，推送写明卡在哪一条（例如第 3 条写「改动越出范围」并附多余文件路径，第 2 条写「新检查在当前代码上报错」）。
- **超过 2 小时未交回**：若已建有独立 worktree，跑 `dyna worktree remove <worktree 路径> --repo <本地 clone 路径> --force` 收回；记忆行改为 `机械化：未完成（<日期>）`，下周重判。

### 3. `机械化：` 行的五种写法与下周分流

| 记忆正文末尾行 | 下周怎么分流 |
|---|---|
| `机械化：进行中（<日期>）` | 若无活跃 worker 且无对应 PR，删掉这一行按新记忆重判 |
| `机械化：<PR 链接>` | 查 PR 已合并 → 提议 `删除`（检查已强制，不再靠记忆） |
| `机械化：<PR 链接>（待人）` | 查该 PR 状态：仍开着 → 重过上面四条合并条件、不起新 worker（全过即合并并改 `机械化：<PR 链接>`，仍不过继续留给人）；已被人关掉（未合并）→ 删掉这一行重判；已被人合并 → 提议 `删除` |
| `机械化：未完成（<日期>）` | 删掉这一行，重新判这条记忆 |
| `机械化：已回滚（<PR 链接>）` | 跳过，不再自动重做 |

### 4. 误拦回滚

后续 dreaming 量到已合并的新检查出现误拦 → 从最新 `origin/<基准分支>` 建独立 worktree 开一条 revert PR 撤掉该次新检查。误拦判定与上方合并条件第 2 条同口径：命令钩子类用同一条 7 天对照回放管道（`BASE_HOOK` 取新检查合并前的基准版钩子，新增钩子填 `true`；`PR_HOOK` 取当前已合并版钩子），只看 `ADDED_BLOCK` 里是否出现记忆没说的正常命令，钩子原有规则的正常拦截（`base_blocked`）不算误拦；lint / 静态检查类为 CI 在无关 PR 上被该新检查变红。

误拦回滚 PR **单列以下三条合并条件，不套用上方新检查的四条**（回滚意在撤掉本次新检查，不要求它在历史错误上继续见红，也不以合并后已含误拦的版本为参照）：

1. **最新基准 + 验证全绿**：在 revert PR 的独立 worktree 内更新基准（`dyna git merge origin/<基准分支> --repo <worktree 路径>`，有新合入再 `dyna git push --repo <worktree 路径>`）、等 CI（`dyna pr checks <owner/repo> <PR 号>` 退出码 0 且第一行 `green` 或 `none`），并逐条跑 `<项目目录>/REVIEW.md`「验证命令」里的全量测试、typecheck、lint 与结构检查 → 通过时看到：每条命令退出码 0（lint 输出为空、结构检查打印 `ok:`）。
2. **回滚效果证明**：
   - 命令钩子类：复用上方同一条 7 天双钩子对照回放管道——`BASE_HOOK` 取**新检查合并前**的钩子（用 `dyna worktree add mechanize-pre-<PR 号> --detach --at <新检查合并提交的父提交> --repo <本地 clone 路径>` 切只读 worktree 取，跑完 `dyna worktree remove` 收回；被回滚的检查原本是新增钩子时填 `true`），`PR_HOOK` 取**回滚后** revert PR worktree 里的钩子（撤回新增钩子文件时填 `true`），并把触发本次回滚的被误拦正常命令按同一 PreToolUse 事件 JSON 喂给回滚后的 `PR_HOOK` 复核 → 通过时看到：
     1. 被误拦的正常命令在回滚后全部放行（`PR_HOOK` 退出码 0 且无 `"deny"` 输出，对照回放的 `ADDED_BLOCK` 中不再出现这些命令）；
     2. 新检查合并之前就有的保护照常拦下（对照管道退出码 0、`dropped=0`，相对新检查合并前的钩子少拦数为 0）；
     3. 允许撤掉这次新检查带来的拦截（不要求新检查在历史错误上继续见红；相对回滚前少拦掉本次新检查的新增违规与误拦均属预期）。
   - lint / 静态检查类：被误拦的无关 PR / 正常代码在回滚后跑该检查退出码 0（放行），最新 `origin/<基准分支>` 全量代码跑项目原有检查全部退出码 0（合并前保护不丢），允许撤掉这次新检查带来的拦截（不要求在历史错误上继续见红）。
3. **改动范围严格受控**：`dyna pr view <owner/repo> <PR 号> --fields files` 取 `files[].path`，改动只落在被回滚的那个检查、它的测试和该插件 `README.md` → 通过时看到：命令退出码 0 且白名单外路径数为 0。

按核验结果处置并收回独立 worktree：

- **三条全过**：由 dreaming 跑 `dyna pr merge <owner/repo> <PR 号> --method <合并方式>` 合并该 revert PR，收回独立 worktree，把对应记忆末尾改为 `机械化：已回滚（<PR 链接>）`，不再自动重做，并记入「没执行成的行」推送给人。
- **任一条不过**：保留 revert PR 不合并，跑 `dyna worktree remove <worktree 路径> --repo <本地 clone 路径> --force` 收回本地 worktree，记入「没执行成的行」并推送写明卡在哪一条，留给人处理。

完成条件：本轮所有机械化 PR 与已有 `（待人）` PR 都按四条合并条件处置完毕、误拦回滚 PR 都按三条回滚合并条件处置完毕，对应记忆的 `机械化：` 行已提交进 home，失败与回滚项已进「没执行成的行」并推送。

## 为什么不调 `consolidate-memory`

处置表里合并、订正、缩短索引行三处的做法取自 Claude 桌面端自带的 `consolidate-memory`；它只在桌面端有，CLI 会话和无人值守的运行环境不一定有，而且它按 200 行收索引、把收工的项目条目退掉，这里按 140 行收、把项目条目挪进项目目录、冲突处理见第 2 节与处置表（无法自动裁定时走 `待裁决`），所以只取做法，不调用。

## 回滚、边界

- **回滚**：人说「回滚某次 dreaming 的记忆整理」，把那个提交还原（新提交抵消它，不改写历史），有 `origin` 就推。
- **已知限制**：整理的同时有会话在写记忆，那一条这次不动、下周再整理；它对索引的改动不会被这次提交带上（只 add 自己改的路径），两边同时改同一行索引时以后写的为准。一条规矩同时属于两个项目、又不是全设备通用的，留在根里。
