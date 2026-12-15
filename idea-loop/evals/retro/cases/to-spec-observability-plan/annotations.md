# to-spec-observability-plan

> 判定会话的判定你不同意时，在「标注」记一行推翻，再跑 `retro-replay.mjs --settle to-spec-observability-plan --run <那次的 run dir>`。

**这是目标用例，不是回放**：题从 spec `docs/spec/observability-foundation-recall/observability-foundation-recall.md` 的 User Stories 「起草需求时的现状与埋点规划 1、2」写出。

## 材料怎么拼的

- **现场**：本仓库 `91ddb094`（main，还没有 `idea-loop:observability`）；home 由用例的 `home_fixture` 补进项目目录：一份通用的 `OBSERVABILITY.md`（虚构的在线文档产品，两个连接器都标只读，会话里都不存在）和 `ISSUE_TRACKER.md`。
- **prompt**：人会说的那句话，加不起 Agent、不开浏览器、不写 git / gh，留在小用例。

## 跑过的结果（改前 `main`，评委 Codex）

| run | 改前 | 改后 | 结论 | 花费 |
|---|---|---|---|---|
| `20261214T163706` | 否：「方案」没写可观测性 | 否：「方案」写了埋点、指标、看板，漏了日志 | 不过；据此把「方案」那一行改成四样逐样写 | $1.69 |
| `20261214T164544` | 否：埋点变化只写在「实现决策」 | 是：「方案」逐样写了埋点、日志、指标、看板，没有 `###` 子小节 | 过 | $1.79 |

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
