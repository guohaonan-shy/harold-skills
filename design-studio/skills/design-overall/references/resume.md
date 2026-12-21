# 中断与恢复

会话断过、重开，或从暂缓的设计接着做时，编排者读。恢复点是意图文件和参考板的各个版本，不是上一个会话的记忆。

## 从暂缓的设计接着做

`<项目目录>/docs/design/pending/` 里有同一块界面的设计、人要接着做：复制回 `docs/design/tmp/<设计名>/`（`pending/` 那份留着），再从下面判断回到哪一步。

## 判断回到哪一步

先核 `intent.md` 过得了 `dyna design intent check`，过不了就先补到过（缺的原话向人要，不编）。然后看 `canvas/` 与 `prototype/`，下表从上往下查，命中即停：

| 看到 | 说明 | 回到 |
|---|---|---|
| 没有 `intent.md` | 探索还没开始 | 「起步」，读既有偏好并开始内嵌 Prototype 探索或参考调研 |
| 有 `intent.md`，没有 `canvas/v1.html` | 还在轻档探索或重档方向未组装 | 重档照 [phase-one.md](phase-one.md) 继续方向探索或组装 `v1`；轻档照 [light-track.md](light-track.md) 继续拍板 |
| 有 `canvas/v<N>.html` | 参考板已有版本、还没交接 | 读最新一版 `canvas/v<N>.html` 与 `intent.md`，给人在对话里确认是否继续调或直接拍板交接 |

对不上上面任何一行，把看到的东西告诉人，由人说从哪接。

## 接上的会话

- 会话自己读 `intent.md`、最新一版参考板（或 `prototype/` 快照）接着做。
- 参考板目录已在：不再建画布；新旧照 [canvas.md](canvas.md)（有 `canvas.js` 是新画布，没有是旧画布）。

完成条件：回到哪一步说清了，断之前的参考板各版与意图文件都接着用，没有重建。
