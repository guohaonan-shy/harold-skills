# UI 走查与归档：委托给 design-studio 验收

**有设计产物**时读：`../SKILL.md` 的「跑一轮」第 2 步起每轮走查，[merge.md](merge.md) 的「合并前归档」起归档。两处都是起一次 `design-studio:designer-master` 做验收（它调 `design-studio:check-acceptance`），只差模式：照这份给输入、换算结果。没有设计产物的 PR 不读。

## 没装 design-studio

看会话的 skill 清单里有没有 `design-studio:` 开头的。没有就不起，告诉人 UI 没人核、缺 design-studio（装法：Claude Code 跑 `claude plugin install design-studio@harold-skills`，别的 harness 用它装插件的办法），然后：

- **每轮走查**：UI 这一轴记「未完成：没装 design-studio」，写进汇报的「没覆盖到的」，代码审查照常。
- **合并前归档**：当 `incomplete`，照 [merge.md](merge.md) 停下不合。

## 给什么

按『子代理』能力（`dyna runtime show 子代理`）起 `design-studio:designer-master`。每轮走查跟 [run-a-round.md](run-a-round.md) 的两个评审进程同一轮起，不等它走完才起两轴评审。任务第一行写「先读 `<插件根目录>/runtime/worker-contract.md`」（操作者底线），再写这些，路径都用绝对路径：

| 输入 | 每轮走查 | 归档 |
|---|---|---|
| 模式 | 每轮走查 | 归档 |
| 档位 | 设计产物的 `canvas/` 有参考板 `v<N>.html`（或历史 `freeze.json`）给「重」；只有 `prototype/` 快照、`intent.md` 或历史 `picked.json` 给「轻」 | 同左 |
| 上一轮的结果文件 | `round-<N-1>/ui/result.json`；第 1 轮不给 | 最近一轮的 `round-<N>/ui/result.json` |
| 设计名 | spec 名 `<spec-slug>` | 同左 |
| 项目目录 | 项目目录 | 同左 |
| 代码目录 | 集成 worktree | 同左 |
| 输出目录 | `.tmp/pr-review/<PR 号>/round-<N>/ui/` | `.tmp/pr-review/<PR 号>/archive/` |
| 图的前缀 | `r<N>-ui-` | `r<N>-ui-merge-`（N 是最近一轮的轮次） |
| 端口 | 一个没人在听的 | 同左 |
| 怎么起服务的说明文件 | `<项目目录>/DEVELOPMENT.md` | 同左 |
| 需求文件 | 这份 spec | 同左 |
| 人的批示文件 | 不给 | `<loop>` |
| 浏览器做法 | `dyna runtime show 浏览器` 的输出 | 同左 |

## 拿回什么

它交回后读 `<输出目录>/result.json`。`result` 由命令算好，照下表走；`findings`、`advice`、`coverage`、`sweep` 的去处在下一节。没有这个文件、解析不了、`result` 不是这四个的，一律当 `incomplete`，原因写「没拿到能读的结果」。**没做完不等于没问题。**

| `result` | 每轮走查 | 归档 |
|---|---|---|
| `pass` | 没有 UI 发现 | `draft` 是给人看的草稿，往下走 |
| `fail` | `findings` 逐条换成 Spec 候选 | 归档被拦下，`findings` 是原因 |
| `incomplete` | 已有的 `findings` 照样换成候选；UI 这一轴记「未完成」，`reason` 写进「没覆盖到的」；代码审查照常 | 不合并，把 `reason` 告诉人 |
| `skipped` | 同 `incomplete` | 照实告诉人，按没有设计产物往下走 |

## 四个字段各去哪

图都从输出目录挪进 `.tmp/pr-review/<PR 号>/evidence/`（归档被拦下的也挪）。

| 字段 | 去处 |
|---|---|
| `findings` | 每条都拦合并，进汇报的「要你决定」，不标照规则：换成 Spec 候选（下面），选项照旧是改实现、接受实现走设计变更 |
| `advice` | 汇报的「审美建议」一节，一条一行，有图配图；写法和为什么不算未处理见 [review-report.md](review-report.md) 的「审美建议」。归档时跟草稿一起贴 |
| `coverage` | 汇报折叠区：`walked` 进「核对过、没有问题的」，`unreachable`、`human`、`notRun` 进「没覆盖到的」 |
| `sweep` | 不是 `null` 就把这句原样接在汇报「结论」那一行末尾 |

**换成 Spec 候选**：每条的 `title`、`quote`、`now`、`impact`、`figure`（拍不到的是 `no_screenshot`）、`locations` 原样；`kind`（走不通、违背硬红线或明显偏离拍板方向、归档没过）写在 `now` 开头；`options` 与 `recommend` 放进 `decide`；补 `id`（`U1`、`U2`……）、`behavior: true`、`on_screen: true`。

## 走查发现的去处

走查的发现并进汇报的 Spec 部分。修复归属工单的办法见 `../SKILL.md` 的「回工单」；选了「接受实现，走设计变更」的，走 `../SKILL.md` 的「设计变更」。
