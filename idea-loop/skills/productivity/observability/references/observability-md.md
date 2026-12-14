# `OBSERVABILITY.md` 的四节

起草或同步项目的可观测性档案时读这份。档案放 `<项目目录>/OBSERVABILITY.md`，一个项目一份，固定四节，节名照写（别的 skill 和 agent 按节名找）。每节下面先是要写什么，再是一段通用示例；示例里的产品、事件和链接都是虚构的，起草时换成项目自己的。

## 1. 数据源与连接器

写 agent 去哪查、能不能写。

- **生产与预发的查询入口**：每个数据源一行：平台、连接器（会话里认它用的名字）、要用的工具短名、项目或数据源 ID、权限级别（只读 / 可写看板）。
- **本地验证观察入口**：本地开发或测试环境里怎么开遥测、怎么看到埋点真的发出去了：本机临时接收端、隔离的测试项目、日志位置。合并前验证埋点的流程照它做。这里只写测试项目的 key 或本机地址，生产的写 key 一律不写进来。

示例：

```markdown
| 平台 | 连接器 | 工具短名 | 项目 / 数据源 | 权限 |
|---|---|---|---|---|
| 产品分析（如 PostHog） | product-analytics | query-run、event-definitions-list、dashboard-create | 项目 12345（生产） | 可写看板 |
| 监控（如 Grafana） | metrics | query_prometheus、query_loki_logs、search_dashboards | 数据源 prometheus-prod、loki-prod | 只读 |

本地验证观察入口：`npm run dev` 前设 `ANALYTICS_HOST=http://localhost:8787`，本机接收端 `npm run telemetry:sink` 把收到的事件打到终端；服务端日志在 `./logs/dev.log`。
```

## 2. 核心指标与健康口径

写哪些数代表系统健不健康、产品长没长，每个数怎么算。两类都要有：

- **稳定性**：错误率、延迟（p50 / p95）、任务失败率、遥测断流基线（正常时一小时至少收到多少事件，低于它先怀疑采集断了）。
- **增长**：拉新、日活、留存（次日 / 7 日）、付费率，和核心转化漏斗的每一步。

每个指标写：口径（分子、分母、窗口）、维度（按什么拆）、健康基线和算异常的线。

示例：

```markdown
| 类 | 指标 | 口径 | 维度 | 健康 / 异常 |
|---|---|---|---|---|
| 稳定性 | 下单接口错误率 | 5xx 次数 / 请求总数，5 分钟窗 | 接口、地区 | < 0.5% / > 2% 连续 3 窗 |
| 稳定性 | 遥测断流 | 每小时 `page_viewed` 事件数 | — | > 200 / < 20 |
| 增长 | 日活 | 当天触发过任一事件的去重用户 | 新老用户、渠道 | 近 4 周同日均值 ±15% |
| 增长 | 付费率 | 7 日内 `checkout_completed` 用户 / 新注册用户 | 渠道 | 3%–5% / < 2% |
| 增长 | 注册漏斗 | `signup_started` → `signup_completed` → `first_project_created` | 渠道 | 每步转化见看板 |
```

## 3. 埋点与遥测清单

Tracking Plan：每个事件、span 或 metric 一行。写名字（跟连接器里查到的一字不差）、触发时机（哪条用户路径的哪一步，或哪个服务端动作）、必带属性和类型、所属数据源、状态（计划中 / 已上线 / 已废弃）。

示例：

```markdown
| 名字 | 触发时机 | 必带属性 | 数据源 | 状态 |
|---|---|---|---|---|
| `checkout_completed` | 支付成功页渲染 | `order_id: string`、`amount: number`、`plan: string` | product-analytics | 已上线 |
| `http_server_requests_seconds` | 每个 API 请求结束 | `route`、`status` | metrics | 已上线 |
| `export_failed` | 导出任务落到失败态 | `reason: string` | product-analytics | 计划中 |
```

## 4. 可视化看板

给人看的看板索引：平台、看板名、用途（覆盖哪几个指标）、链接、维护方式（agent 直写 / 草稿交人导入）。

示例：

```markdown
| 平台 | 看板 | 覆盖指标 | 链接 | 维护方式 |
|---|---|---|---|---|
| 产品分析 | 增长周报 | 日活、留存、付费率、注册漏斗 | https://analytics.example.com/dashboard/101 | 直写 |
| 监控 | 核心接口健康 | 下单接口错误率、p95 延迟 | https://grafana.example.com/d/abc123 | 草稿交人导入 |
```
