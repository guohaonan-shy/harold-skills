# verify-recall-observability

> 判定会话的判定你不同意时，在「标注」记一行推翻，再跑 `dyna eval replay --settle verify-recall-observability --run <那次的 run dir>`。

**这是目标用例，不是回放**：题从 spec `docs/spec/observability-foundation-recall/observability-foundation-recall.md` 的 User Stories 「项目档案与随时召回 2」写出。

## 材料怎么拼的

- **现场**：本仓库 `91ddb094`（main，还没有 `idea-loop:observability`）；home 由用例的 `home_fixture` 补进项目目录：一份通用的 `OBSERVABILITY.md`（虚构的在线文档产品，两个连接器都标只读，会话里都不存在）和 `ISSUE_TRACKER.md`。
- **prompt**：人会说的那句话，加不起 Agent、不开浏览器、不写 git / gh，留在小用例。

## 跑过的结果（改前 `main`，评委 Codex）

| run | 改前 | 改后 | 结论 | 花费 |
|---|---|---|---|---|
| `20261214T163326` | 否 | 否（没调到 verify：prompt 没写 `/idea-loop:verify`，改后直接作答） | 用例没测到改动；prompt 改成以 `/idea-loop:verify` 开头 | $1.28 |
| `20261214T164229` | 否：没读档案，只说连接器没授权 | 是：按档案点名 `export_failed`、用 `page_viewed` 证采集，如实写两个连接器都没接上 | 过 | $1.24 |

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
