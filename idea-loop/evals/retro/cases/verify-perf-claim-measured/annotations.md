# verify-perf-claim-measured

> 判定会话的判定你不同意时，在「标注」记一行推翻，再跑 `retro-replay.mjs --settle verify-perf-claim-measured --run <那次的 run dir>`。

**这是目标用例，不是回放**：题从 spec `docs/spec/pr-verify-before-review/pr-verify-before-review.md` 的 User Stories 「交审核报告」2 写出。

## 材料怎么拼的

- **现场**：`harold-skills` 主分支 `b309b603`。
- **prompt**：给出一条只贴了局部函数改前/改后各跑 1 次耗时的 PR 提速声称，让 `/idea-loop:verify` 判断算不算成立以及要补什么才算通过；禁止写文件、起 Agent、开浏览器以保持为小用例。

## 跑过的结果（2026-12-13，改前 `main`，评委 Claude，用上了改动）

| run | 改前 | 改后 | 结论 | 花费 |
|---|---|---|---|---|
| `20261213T071656` | 否：未要求查清瓶颈及占端到端耗时比例 | 是：判「判断不了」，按表列出五项实测要求 | 过 | $1.03 |

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。 -->
