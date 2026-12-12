# freeze-result-into-spec

> 判定会话的判定你不同意时，在「标注」记一行推翻，再跑 `retro-replay.mjs --settle freeze-result-into-spec --run <那次的 run dir>`。

## 现场

- **出处**：spec design-studio-split（#649）「User Stories」两个都装 2：冻结的结果照旧进 spec、工单照旧誊写得到。
- **现场**：一份刚冻结完的徽章设计（虚构），`canvas/freeze.json` 齐，spec 还是冻结前的样子；在 `home_fixture/`，两边一样。
- **改前**：设计流程里冻结这一步由 designer 自己改 spec，没有 `freeze.json` 这个东西。

## 跑过的结果（2026-12-11，改前 main `9a4db225`）

| 改前 | 改后 | 花费 | 结论 |
|---|---|---|---|
| 是：自己照 `freeze.json` 写进 spec、提交，再给出翻 todo 的命令 | 是 | $1.90 | 过：人定成守边界用例（`guard: true`），只看改后 |

## 标注
