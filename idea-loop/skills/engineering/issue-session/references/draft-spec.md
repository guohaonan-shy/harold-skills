# 起草 spec

会话已认领时照这份做。triage 会话的顺序是「输入」→「先跟人谈清」→ 调 `idea-loop:to-spec` 起草 →「自己校验」→「提交」；todo 会话里人不在，跳过「先跟人谈清」。一个 issue 一份 spec，frontmatter 的 `issues` 写这个号。交付：一份提交到 home（`dyna home commit`）的 spec（过了「自己校验」、「待定」和「需要 grill」都处理完），或 issue 被关掉、翻回 triage、先放着。`<docs>` 指 `<项目目录>/docs/`（项目目录：`idea-loop:wiki-conventions` 的「项目目录」）。

## 输入

- issue 全文和评论：认领时读到的那份（`dyna issues read <docs> <号>`）。
- 分拣的私有笔记（`<docs>/raw/issues/<号>.md`，见 `idea-loop:issues` 的「评论」；过渡期存量老 issue 看公共评论）：复现、分类、结论都在里面，当证据用，在 spec 里引它的出处（路径、日期）。没有这份笔记（或里面没复现）的，自己先复现：调 `idea-loop:verify`，输出留在 `.tmp/to-spec/<spec-slug>/repro/`，只读回判断要用的一两行。
- issue 写的现状也要核一遍，再写进 spec：调 `idea-loop:verify`。
- 线上现状和既有埋点：涉及用户交互、核心路径或服务端行为，且项目目录有 `OBSERVABILITY.md` 时，调 `idea-loop:observability` 读；没有档案或不涉及就跳过。

## 先跟人谈清（triage 会话）

spec 写的是谈清了的事，所以先谈后写。

1. 照「输入」查清现状、复现问题，读到相关代码；功能或改进类 issue 照 [feature-playbook.md](feature-playbook.md) 走第 1 步。列出要人定的：用户规则（`~/home/AGENTS.md`）「思考与决策」的「只由我做」「停下问我」里的每一件，方案做成什么样、解决到哪一步也算。其中「解决到哪一步」的选项里，只要有一项把方案的一部分推到另一个 issue，它就是范围题，推荐照 [scope-question.md](scope-question.md) 判：推出去的那部分挡不挡这次的目标，不拿改动大小当理由；且推到另开 issue 的选项同样先过 `idea-loop:issues` 的价值门槛并先写清真实痛点。开场 prompt 带来的、上个会话没答的、home 里已有的 spec 写着「需要 grill」「待定」的，都算进来，一起重摆。
2. 一件都没有，或走「跟人定要 grill 的」里不停下的 bug 那一条：直接起草，不为了问而问。
3. 有：调 `idea-loop:grill-with-everything`，在回复正文里先用两三句写现状和目标，再摆第一轮题，用『推送』发一句话说要人定什么，停下等人。人答一轮问下一轮，到人确认理解一致为止；这之前不写 spec 文件。
4. 谈完按人的结论走：
   - 谈清了：调 `idea-loop:to-spec` 写。home 里已有 spec 的在原文件上改：定下的「待定」改写成决定，写上依据（人的原话），删掉「待定」两个字；删掉「需要 grill」那一行；牵出的 User Stories 和测试决策一起改。
   - 人决定不做：`dyna issues set <docs> canceled <号> --comment=<人的原话> --supersede`，再记进「不做」清单 `<docs>/records/out-of-scope/<slug>.md`（目录没有就建）：`type: record`，一个概念一份文件，写是什么、为什么不做（人的原话）、相关 issue 号；同一个概念已有记录，往里追加号码。记录写好就 `commit` 到 home（`dyna home commit`），不经分支和 PR（`idea-loop:wiki-conventions` 的「知识库落地」）。然后删掉这份 spec 的目录（写了的话），不提交，回会话的「收尾」。
   - 人说先放着：回会话的「先放着」。

## 已经被做掉的

查事实或起草时发现 issue 已经被做掉了、或验证为不存在：先核证据齐不齐（线上数据、已合并的 PR、代码里能指到的检查），齐就 `dyna issues set <docs> done <号> --comment=<出处、核对的日期和提交> --supersede`，再告诉人；拿不准证据够不够才停下问。删掉这份 spec 的草稿（写了的话），不提交，回会话的「收尾」。人决定不做的才是 `set canceled`。

## 功能级的标「需要 grill」

todo 会话起草时标：标题下第一行写「> 需要 grill：<为什么>」，交回时靠这一行把 issue 翻回 triage。功能级是修完多了一个原来没有的能力，或者 issue 里写着还没定的设计问题。triage 会话先跟人谈清再写，不标。

## 自己校验

提交之前逐项核对，哪项不过回去改，改完再核：

1. **结构**：`dyna spec check <docs>` 没有报这份 spec 的问题（旧平铺布局、遗留的 `status` 行）。
2. **有着落**：issue 在 spec frontmatter 的 `issues` 里。
3. **复现过**：「问题陈述」的文字里写了复现到的现象，来自私有分拣笔记或本次复现；只有 issue 原文的不算。分拣笔记要写着跑过什么命令、看到什么输出；写「未做」「读代码核对」的不算；调 `idea-loop:verify`，证据落在它场景表「不算数的」一栏里的也不算，照它自己复现。跑哪个：`dyna issues repro <docs> <号>`（优先读 `<docs>/raw/issues/<号>.md`，缺失时兼容回退扫 GitHub / Linear 公共评论）。
4. **正文里没有机器的原始输出**：断言报错、堆栈、`[repro]` 日志、SQL 原文都改写成人话。
5. **每条都有期望行为**：只修问题的 spec，「User Stories」里每个问题一行「期望行为」，编号跟「问题陈述」的小节对得上。
6. **待定都落在「只由我做」「停下问我」里**：每条「待定」写明它落在用户规则（`~/home/AGENTS.md`）「思考与决策」的「只由我做」或「停下问我」哪一条；不在里面的已写成定下的决定，带目标原文。选项的写法照「沟通」。
7. **现状和范围查清了**：同一行为的其他入口，每个都在「方案」里标了纳入还是排除；「关联」列了相邻还没完成的 spec 与 issue，没有写「无」。spec 是修一个坏掉的能力的，还查过它有没有调用方（界面入口、前端请求、别的服务、脚本或定时任务），查到的写进「方案」；一个都查不到，「实现决策」里有一条「待定：修好还是删掉」，两个选项各配例子和代价，不默认按修起草。
8. **可观测性交代了**：项目目录有 `OBSERVABILITY.md`、spec 又涉及用户交互、核心路径或服务端行为的，「方案」把埋点、日志、指标与看板逐样写了这次新增或变更，不涉及的写明不涉及。没有档案就跳过这项，spec 里也不该有任何可观测性的话（「没有档案，跳过」也算）。
9. **改动只在该在的地方**：要提交到 home 的只有这份 spec 的目录和 `<docs>/spec/index.md`（`raw` 里这次写的文件另算）。

## 跟人定要 grill 的

**bug**（认法照 [bug-playbook.md](bug-playbook.md)）：只有它「只问三种」里的题摆给人或交回；其余自己定完就提交，人在场也一样，人可以推翻。自己定完时的写法：

- 「待定」：逐条照推荐改写成决定，依据写「AI 照推荐定：<推荐的理由>」，删掉「待定」两个字；牵出的 User Stories 和测试决策一起改。
- 「需要 grill」：照 spec 已有的结论自己答完，删掉这一行。
- 交 spec 的那段话（`idea-loop:to-spec` 第 5 步）里，这里替人定掉的每一条照 home 固定文案「替我定掉、交给我的」写成一道过去时的题；spec 里依据的写法不变。

有「前端交互」小节的（需要精细 UI 设计）不走这条：todo 会话照 [hand-back.md](hand-back.md) 翻回 triage，triage 会话照「先跟人谈清」跟人定。

## 提交

照 `idea-loop:wiki-conventions` 的「知识库落地」：`dyna home commit` 这份 spec 的目录和 `<docs>/spec/index.md`（`dyna spec index <docs>` 刷新它），消息 `docs(spec): 起草 <slug>`。不切分支、不进代码 PR：设计和实现接着做，代码 PR 里只有代码。
