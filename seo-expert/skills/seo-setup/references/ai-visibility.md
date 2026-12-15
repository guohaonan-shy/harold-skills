# AI 可见性跟踪

`seo-setup` 第 7 步：配置长期 AI 可见性跟踪需经人明确批准付费计划，扫描阶段仅在已有跟踪上读取或按周预算执行检查，不替人新建跟踪。

1. 调 `get_ai_visibility_tracker`。若已配置且定期检查已开启，向人汇报提示词数、引擎与频率，此步完成。
2. 未配置时起草提示词列表，来源按顺序：人直接提供；由重点页面头词改写为用户会向 AI 提的问题；经人同意消耗一次模型调用后调 `generate_ai_visibility_prompts`。提示词原文经人确认后原样保存。
3. 调 `estimate_ai_visibility_cost`（`patch` 带草稿提示词与引擎，`scheduleInterval` 按人选频率，默认推荐 `weekly`），把单次与每月预估花费报给人。
4. 人批准后，调 `save_ai_visibility_tracker` 保存提示词与引擎，再调 `set_ai_visibility_schedule`（`enabled: true` 与人选频率）。首次开启会自动排期基线检查，直接读取该次结果，不额外买 `run_ai_visibility_check`。人拒绝则不保存，记下「geo 方向保持未采集」。
5. 本次 setup 若消耗了 credits（如 `find_serp_competitors`、`generate_ai_visibility_prompts`），用 `update_project_context` 的 `appendResearchLog` 记一笔（查了什么、花了多少），避免后续扫描重复消费。
