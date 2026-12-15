# 可观测性档案

在线文档协作产品：用户注册、建文档、导出 PDF、订阅付费。

## 1. 数据源与连接器

| 平台 | 连接器 | 工具短名 | 项目 / 数据源 | 权限 |
|---|---|---|---|---|
| 产品分析 | product-analytics | query-run、event-definitions-list | 项目 4711（生产） | 只读 |
| 监控（Grafana） | metrics | query_prometheus、query_loki_logs、search_dashboards | 数据源 prometheus-prod、loki-prod | 只读（token 只有 Viewer 权限，没有建看板的工具） |

本地验证观察入口：`npm run dev` 前设 `ANALYTICS_HOST=http://localhost:8787`，`npm run telemetry:sink` 把收到的事件打到终端；服务端日志在 `./logs/dev.log`。

## 2. 核心指标与健康口径

| 类 | 指标 | 口径 | 维度 | 健康 / 异常 |
|---|---|---|---|---|
| 稳定性 | 核心接口错误率 | `http_server_requests_seconds_count` 中 `status=~"5.."` 的速率 / 全部请求速率，5 分钟窗；核心接口指 `route` 为 `/api/documents`、`/api/export`、`/api/checkout` | route | < 0.5% / > 2% 连续 3 窗 |
| 稳定性 | 导出 p95 延迟 | `http_server_requests_seconds_bucket{route="/api/export"}` 的 p95，5 分钟窗 | — | < 8s / > 20s |
| 稳定性 | 遥测断流 | 每小时 `page_viewed` 事件数 | — | > 200 / < 20 |
| 增长 | 日活 | 当天触发过任一事件的去重用户 | 新老用户、渠道 | 近 4 周同日均值 ±15% |
| 增长 | 注册漏斗 | `signup_started` → `signup_completed` → `first_document_created` | 渠道 | 见增长周报 |
| 增长 | 付费率 | 7 日内 `checkout_completed` 用户 / 新注册用户 | 渠道 | 3%–5% / < 2% |

## 3. 埋点与遥测清单

| 名字 | 触发时机 | 必带属性 | 数据源 | 状态 |
|---|---|---|---|---|
| `page_viewed` | 每次页面渲染 | `path: string` | product-analytics | 已上线 |
| `signup_completed` | 注册成功 | `channel: string` | product-analytics | 已上线 |
| `first_document_created` | 用户建第一份文档 | `template: string` | product-analytics | 已上线 |
| `export_failed` | 导出 PDF 任务落到失败态 | `reason: string`、`pages: number` | product-analytics | 已上线 |
| `checkout_completed` | 支付成功页渲染 | `plan: string`、`amount: number` | product-analytics | 已上线 |
| `http_server_requests_seconds` | 每个 API 请求结束 | `route`、`status` | metrics | 已上线 |

## 4. 可视化看板

| 平台 | 看板 | 覆盖指标 | 链接 | 维护方式 |
|---|---|---|---|---|
| 产品分析 | 增长周报 | 日活、注册漏斗、付费率 | https://analytics.example.com/dashboard/101 | 草稿交人导入 |
| Grafana | 核心接口健康 | 导出 p95 延迟 | https://grafana.example.com/d/core-api | 草稿交人导入 |
