# review loop 文件：Review 汇报的存档

一个 PR 从开出来到合并，要人决定的事都在**会话**里进行（怎么给人看见 [`review-report.md`](review-report.md) 的「在会话里给人看」）：汇报给人看，人回复批示，编排者照做、回一条汇总。同样的内容逐字记进本地一份文件，合并时合并归档进 PR 作为记录，然后删掉。汇报的格式在 `review-report.md`，这里只管这份文件。

## 一个 PR 一份文件

```
<worktree 根>/.tmp/review-loop/<PR 号>.md
```

```markdown
# PR #<N> 的 review loop

<!-- idea-loop-entry {"kind":"review","round":1,"from":"impl"} -->
## 来自实现 · 第 1 次 · 落地 3 张，等你决定 1 件
<汇报，和会话里给人看的一字不差>

### 你的批示（<时间>）
> <人说的话，逐字>

### 做了什么
- <逐点：做了什么，带提交链接；没做的说为什么>

<!-- idea-loop-entry {"kind":"verify","round":1,"head":"<SHA>"} -->
## 全局验证 · 第 1 轮（head `<短 SHA>`）
| 来源 | 件 | verify 场景表行 | 改前（基准分支） | 改后（PR head） | 结论 | 原始记录 |
|---|---|---|---|---|---|---|
| spec / 受影响路径 / 埋点与遥测 | … | … | … | … | 成立 / 不成立 / 判断不了 | … |

<!-- idea-loop-entry {"kind":"review","round":1,"tier":"light"} -->
## 来自 review · 第 1 轮
……
```

- **一份汇报一个条目**，按时间顺序往下加，前面的不改。标记的 `kind` 有四种：`review`（`from` 写 `impl` 的是实现的汇报，不写的是 review 轮次，两边各自从 1 数）、`verify`（全局验证记录）、`replay`（规则回放）和旧版 `pause`。轮次用 `dyna pr loop next <文件> <review|verify|replay> [impl]` 取。合并前的设计归档也记一个 `from: impl` 的条目（核不过的结论，或给人过目的草稿，加人的批示）。
- **review 轮次的条目标记带 `tier`**：本轮跨模型评审的档位，`"light"`（轻档）或 `"heavy"`（重档），由编排者照 [`run-a-round.md`](run-a-round.md) 的「判档」写入；没写的旧条目算重档，写了别的值 `dyna pr loop` 拒绝。后面几轮靠它数连续几轮轻档，`dyna pr loop check` 的输出也带上它。
- **全局验证的结果是 `verify` 条目**（标记 `{"kind":"verify","round":N,"head":"<SHA>"}`），由编排者在每轮跨模型评审之前写入（写法见 [`global-verify.md`](global-verify.md)），记录这一轮的 head、重验分档、结论表、「判断不了」的卡点以及 AI 行为类的实际耗时。起第 N 轮 review 前，`dyna pr loop next <文件> review` 会检查文件里是否已有第 N 轮的 `verify` 条目，没有就拒绝。`verify` 条目是验证记录，不等待批示（`dyna pr loop check` 不把它列为未处理）；归档时标题写「全局验证第 N 轮」。
- **规则回放的结果是 `replay` 条目**（标记 `{"kind":"replay","round":N}`），由回放 runner 追加（`--run-large`），不由编排者写，轮次自己数。全过的条目末尾已有「做了什么」，算处理完；有没过的用例，条目带「要你决定」，列在 `check` 的未处理里，等人批示、处理后才算完。归档时标题写「规则回放第 N 次」。
- **人的话逐字记**，原样不摘要；人在一个条目上来回说了几次，就有几组「你的批示 / 做了什么」。
- **照规则处理的条目也在这里**：「已按规则处理」连同链接一起记在条目里。人说「推翻 C1」，就是这个条目里多一组「你的批示 / 做了什么」，逐字记；下一轮的审查者读到它，不再按同一依据自动处理那条。没有任何要你决定的事时，修复都落地、推送之后，条目末尾记一节「做了什么」，这一份就算处理完（`dyna pr loop check` 认这种条目；什么时候不等人，见 `idea-loop:implement` 的「没活了就停下」）。
- **它是这个 loop 的记忆**：会话被压缩、重开或换人接手，先读这份文件，就知道每份汇报说了什么、人怎么批的、做到了哪一步。它活到合并归档之后才删，进行中的条目只在这里。
- 图写本地路径（指向 `.tmp/` 下的证据目录，相对这份文件），归档时才上传。

## 归档进 PR

合并时由 `idea-loop:pr-review` 跑：

```
dyna pr loop archive <文件> <owner/repo> <PR 号>
```

把未归档的条目合并成 PR 上的一条普通评论：顶部总览条目计数，默认只展开最后一轮 review（无 review 时展开最后一条），其余条目按时间正序收进单个外层折叠块并各自平级折叠（含批示的标出「含批示」）；合体超过 65,000 字符上限时自动把较早的折叠条目拆成前置评论。条目里引用的本地图在组装前统一上传到这个 PR 的素材分支（交付证据的做法见 `idea-loop:pr`），地址换成点开能看原图的链接。已经归档过的条目不再重复发，中途失败可以直接重跑。

归档评论用谁的账号发：仓库在 `~/.idea-loop/github-apps.json` 里配了 GitHub App（通常叫 `<project>-claude`）时，由 bot 发（令牌只在命令进程里，不经过 agent）；没配时用 gh 当前登录的账号发。两种都不加署名。

```json
{ "<owner>/<repo>": { "appId": 123456, "privateKeyPath": "~/.idea-loop/keys/<app-name>.pem" } }
```

App 要的权限：Pull requests 写（发评论）、Contents 读。**不给 Contents 写。**
