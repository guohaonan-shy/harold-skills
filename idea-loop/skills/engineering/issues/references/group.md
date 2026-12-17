# 一组：父 issue 和子 issue

一组 = 一个父 issue + 挂在它下面的子 issue（平台原生的 sub-issues）。归组、改组由分拣做（`idea-loop:issue-triage`，或项目的分拣 bot），每次改动在父 issue 上留一条评论写依据。

下面的命令 GitHub 与 Linear 项目通用（Linear 上父子关系是什么见 [linear.md](linear.md)）；放量父 issue 只在 GitHub 上用。

## 父 issue 的正文

`dyna issues new <docs> <标题> <正文文件> --sub=<号>,<号>…` 开父 issue：正文核下面四节，开成 triage（或 `--state=backlog`），挂上子 issue，优先级取它们里最高的。只核正文用 `dyna issues body <docs> <正文文件> --parent`。

```
标题：这一组共同的问题，不写方案

## 要解决什么          必填：一两句，这组 issue 共同的问题
## 子 issue 各自的问题  必填：每个子 issue 一行或一行表格：号、它自己的问题（取它正文的「问题」），优先级
## 冲突或共用的地方     必填：哪几个的判断或方案会互相推翻、哪几个能用同一个改法；grill 从这里开始
## 为什么放在一起       必填：依据：改的是同一处 prompt / 页面 / 模块 / 文件，或一个的方案会推翻另一个
```

父 issue 不带类型、模块：它们留在子 issue 上。

## 改组

- 挂进、摘出：`dyna issues sub add / remove <docs> <父号> <子号>…`，命令同步父 issue 的优先级。父 issue 进了 in-progress 不再挂进（`sub add` 拒绝），新发现的问题单独开 issue；摘出照旧，只是不摘它最后一个子 issue（`sub remove` 拒绝），先把父 issue 关成 done 或 canceled。
- 每次改组，重写父 issue 正文的「子 issue 各自的问题」「冲突或共用的地方」两节，留一条依据评论。父 issue 已经有会话（triage 里有同号会话）的，正文不动，只评论写清挂进或摘出了哪个。
- 父 issue 关了、子 issue 还开着：列出来，提议各自去哪。

## 会话和合并

父 issue 是一次性批次：没有分支、PR；调度只在它 triage 时开一个会话，翻 in-progress 之后不再派它，派它的子 issue。

### 父 issue 的 triage 会话

1. 读父 issue 和每个子 issue 的全文（`dyna issues read`）。完成条件：每个子 issue 的问题你都说得出。
2. 跟人 grill 整组，定共同的原则和方向，整理子 issue：合并的，一个子 issue 摘出（`dyna issues sub remove`）、翻 canceled 并在 `--comment` 写去向（带 `--supersede`）；谁挡谁用 `dyna issues block add`；不能单独上线的子 issue 合并成一个。大原则、子 issue 拆合与挡路关系定完后，**默认立刻在本会话按依赖顺序逐个继续 grill 尚未说清的子 issue**，趁上下文还在把能定的都定清；**只有人明确暂缓或留到以后再定的子 issue**，才留在 triage 并在父 issue 的 spec 里写清还差什么，不主动提议把本轮就能聊的子 issue 推给后续单独会话。完成条件：每个子 issue 都有去向（留在组里、摘出、翻 canceled），挡路关系已登记，本轮未暂缓的子 issue 已按依赖顺序谈清。
3. 起草父 issue 的 spec：共同原则、方向、子 issue 的整理结果；`issues:` 只写父 issue。完成条件：spec 已提交到 home。
4. grill 中已经说清的子 issue，各起一个子代理：调 `idea-loop:to-spec` 起草它自己的 spec 并提交，翻 todo（碰 UI 的翻 in-design）。主会话只给子代理一份共用说明：人的原话、顺序、不准动的。人明确暂缓、留待后续讨论的留在 triage，在父 issue 的 spec 里写还差什么，之后由它自己的 triage 会话评估。完成条件：说清的子 issue 都已翻出 triage。
5. 发方案摘要并翻 in-progress：用 `dyna issues note <docs> <父号> <摘要文件> --supersede` 发面向协作同事的整组最终方案摘要（目标、方案要点与不做项，不写路径和提交号），再 `dyna issues set <docs> in-progress <父号>`，前提是父 issue 的 spec 没有「需要 grill」「待定」。完成条件：每个子 issue 不是有了自己的 spec（`dyna issues show` 的 `spec` 有值），就是留在 triage 并在父 issue 的 spec 里写了还差什么。

### 子 issue 的会话

照普通 issue 走（triage、设计、todo 会话），开场多读一份父 issue 的 spec 当共同原则：父 issue 号是 `dyna issues list <docs> --state <它的状态>` 那一行的 `parent`，spec 看 `dyna issues show <docs> <父号>` 的 `spec`。分支从主分支拉，PR 合主分支，PR 正文只写它自己的 `Refs <owner>/<repo>#<号>`；合并即 done（`reconcile` 也会补）。子 issue 全关了，`reconcile` 把父 issue 翻 done。

### 放量父 issue

放量：一个新版本在线上按比例逐步调过去（20% → 50% → 100%）。放量父 issue 是带 `kind:rollout` 的父 issue，正文照上面四节写，讨论线上监控指标；子 issue 是每一步（20%、50%、100%、更新基线），用 `dyna issues block add` 串成链：前一步关了，后一步留在 backlog，人看完指标手动翻 todo，调度才派它。

- **开**：先建好每一步的子 issue（链也串好），再 `dyna issues new <docs> <标题> <正文文件> --kind=rollout --project=<号>,<号>… --sub=<号>…`。`--project` 是它影响的 GitHub Project（项目自己定一个 project 框哪块范围；同一个 issue 要被两次放量挡，就进两个 project）；没给 project 或 sub 的拒绝。`dyna issues kind <号> rollout` 同样只给已经有子 issue 的 issue。开出来当场把这些 project 里开着的同仓库 issue（它自己和它的子 issue 除外）标成被它挡着，调度在 triage、in-design、todo 都不再派它们。
- **开着即挡**：不看放量父 issue 的状态。`dyna issues reconcile` 每轮把新进这些 project 的 issue 补标上，输出写出补了哪些。放量父 issue 关了，被挡的 issue 下一轮就能派；挡路关系留作记录，不调 `dyna issues block remove`。
- **在做的交给人定**：标挡的输出单列这些 project 里已经 in-progress / in-review 的 issue。挡路不影响已开的会话，由人定：做完，还是把停在哪写进 `<docs>/raw/issues/<号>.md` 提交到 home 后 `dyna issues set <docs> backlog <号>` 先停。
- 子 issue 挂到放量父 issue 下时，`sub add` 会摘掉它已有的、被这个放量父 issue 挡着的那一条。
