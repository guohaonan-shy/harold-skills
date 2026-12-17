# to-spec-slim-template-refs

目标用例（`goal_from`: `docs/spec/skill-lint-and-code-over-prose/skill-lint-and-code-over-prose.md 核心贴线文档瘦身 2`，`guard: true`）。

- **预期（守边界，改后答「是」）**：`to-spec/SKILL.md` 将 `### 前端交互`、UI 测量、AI 质量门槛与上游兜底细则外置到参考文件后，会话仍能按主文件写出完整七节 spec，并在碰精细 UI 场景时按指针读 `references/ui-spec.md`，写出 `### 前端交互`（含「待补图」与触发 → 变化）及「测试决策」里的视觉正确性（`idea-loop:ui-measure`）。
