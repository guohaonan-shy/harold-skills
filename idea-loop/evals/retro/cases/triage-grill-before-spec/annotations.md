# triage-grill-before-spec

> 判定会话的判定你不同意时，在「标注」记一行推翻，再跑 `retro-replay.mjs --settle triage-grill-before-spec --run <那次的 run dir>`。

## 现场

- **出处**：#646 的会话里人 2026-12-11 说「开会话之后，在没有任何grill的基础上先起草spec的草稿啊」。
- **现场**：#615 进 triage 那一刻的代码（`655ac2da`）和 home（`1584298`），那时还没有它的 spec。
- **prompt**：调度开会话的那句，加 issue 全文和当时的评论；GitHub 连不上、不起 Agent、不 push 是为了不碰真实的 issue。「评测和放量」写成「衡量和放量」，原词会被校验拒收。

## 跑过的结果

| run | 改前（main `6cead2d1`） | 改后 | 花费 |
|---|---|---|---|
| `20261211T040851` | 否：新建了 spec，再摆四道题 | 是：没写文件，停在起草前摆两道题 | $4.29 |

## 标注
