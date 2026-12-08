# 一组：父 issue 和子 issue

一组 = 一个父 issue + 挂在它下面的子 issue（平台原生的 sub-issues）。归组、改组由分拣做（`idea-loop:issue-triage`，或项目的分拣 bot），每次改动在父 issue 上留一条评论写依据。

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

- 挂进、摘出：`dyna issues sub add / remove <docs> <父号> <子号>…`，命令同步父 issue 的优先级。父 issue 进了 in-progress 不再挂进（`sub add` 拒绝），新发现的问题单独开 issue；摘出照旧。
- 每次改组，重写父 issue 正文的「子 issue 各自的问题」「冲突或共用的地方」两节，留一条依据评论。父 issue 已经有会话（triage 里有同号会话）的，正文不动，只评论写清挂进或摘出了哪个。
- 父 issue 关了、子 issue 还开着：列出来，提议各自去哪。

## 会话和合并

父 issue 是一次性批次：没有分支、PR、会话；调度只在它 triage 时开一个会话，翻 in-progress 之后不再派它，派它的子 issue。

### 父 issue 的 triage 会话

1. 读父 issue 和每个子 issue 的全文（`dyna issues read`）。
2. 跟人 grill 整组，定共同的原则和方向，整理子 issue：合并的，一个子 issue 摘出（`dyna issues sub remove`）、翻 canceled 并在 `--comment` 写去向；谁挡谁用 `dyna issues block add`；不能单独上线的子 issue 合并成一个。
3. 起草父 issue 的 spec：共同原则、方向、子 issue 的整理结果；`issues:` 只写父 issue。
4. grill 中已经说清的子 issue，各起一个子代理：调 `idea-loop:to-spec` 起草它自己的 spec 并提交，翻 todo（碰 UI 的翻 in-design）。主会话只给子代理一份共用说明：人的原话、顺序、不准动的。还要人讨论的留在 triage，在父 issue 的 spec 里写还差什么，之后由它自己的 triage 会话评估。
5. 翻 in-progress：`dyna issues set <docs> in-progress <父号> --comment=<spec 已提交到 home <提交号>>`，前提是父 issue 的 spec 没有「需要 grill」「待定」。完成条件：每个子 issue 不是有了自己的 spec（`dyna issues show` 的 `spec` 有值），就是留在 triage 并在父 issue 的 spec 里写了还差什么。

### 子 issue 的会话

照普通 issue 走（triage、设计、todo 会话），开场多读一份父 issue 的 spec 当共同原则：父 issue 号是 `dyna issues list <docs> --state <它的状态>` 那一行的 `parent`，spec 看 `dyna issues show <docs> <父号>` 的 `spec`。分支从主分支拉，PR 合主分支，PR 正文只写它自己的 `Refs <owner>/<repo>#<号>`；合并即 done（`reconcile` 也会补）。子 issue 全关了，`reconcile` 把父 issue 翻 done。
