# 中断与恢复

会话断过、重开，或从暂缓的设计接着做时，编排者读。恢复点是意图文件和画布的各个版本，不是上一个会话的记忆；agent 都接不回来，新起的 agent 从这两样接上。

## 从暂缓的设计接着做

`<项目目录>/docs/design/pending/` 里有同一块界面的设计、人要接着做：复制回 `docs/design/tmp/<设计名>/`（`pending/` 那份留着），再从下面判断回到哪一步。

## 判断回到哪一步

先核 `intent.md` 过得了 `dyna design intent check`，过不了就先补到过（缺的原话向人要，不编）。然后看 `canvas/` 和 `canvas/work/`，下表从上往下查，命中即停：阶段三的适配分数在 `adapt-scores.json`，不在 `scores.json`，最新一版只有适配分数时会被「没有分数」那几行当成阶段一，所以阶段三的标记排第一。

| 看到 | 说明 | 回到 |
|---|---|---|
| `run.txt` 有 `adapt:` 一行 | 阶段三中（主端已签字） | 照 [phase-three.md](phase-three.md)：`adapt-scores.json` 重做判停，没分数的那一轮从评委接 |
| 没有 `intent.md` | 阶段一第一轮还没开始 | 「起步」，派 imaginer 做「找参考并备好第一轮候选」 |
| 有 `intent.md`，没有 `canvas/v1.html` | 阶段一第一轮中断 | 阶段一第 3 步，会话照 [drawing.md](drawing.md) 出 `v1` |
| 有版本，`scores.json` 里一个分数都没有（或不存在） | 阶段一中 | 阶段一，从最新一版接着出下一轮；给人看之前先问人 grill 结束了没有 |
| `scores.json` 里最新一版有分数 | 阶段二中断或已停下 | 对分数序列重做一遍判停：命中了就照 [phase-two.md](phase-two.md)「停下以后」给人看，没命中就开下一轮 |
| 最新一版有 `round-<N>/critic.json` 但没有分数 | 评委交回了、没记分 | 校验 `critic.json`，合格就记分再判停 |
| 最新一版有 `v<N>.html`，没有 `round-<N>/critic.json` | 这一版画完了，评委没打 | 新起评委 |

对不上上面任何一行，把看到的东西告诉人，由人说从哪接。

## 接上的会话与 agent

- 新起 `uiux-imaginer`，路径和人的原话照「起步」给；会话自己读意图文件、最新一版画布和最新一轮的 `notes.md` 接上画图。
- 画布目录已在：不再建画布；新旧照 [canvas.md](canvas.md)（有 `canvas.js` 是新画布，没有是旧画布）。
- 阶段二的轮数、此前最高分按 `run.txt` 和 `scores.json` 重数，判停照 [phase-two.md](phase-two.md)。

完成条件：回到哪一步说清了，断之前的画布各版、分数和意图文件都接着用，没有重建。
