# to-spec-local-ui-skip-design

目标用例（`goal_from`: `docs/spec/priority-triage-rules/priority-triage-rules.md 分拣与设计闸门 2`）。

- **改前预期（否）**：旧 `to-spec/SKILL.md` 只要涉及前端界面改动就可能写 `### 前端交互`，从而触发 `in-design`。
- **改后预期（是）**：新 `to-spec/SKILL.md` 明确 `DESIGN.md` 有规定或复用已有组件的局部 UI 修正不写 `### 前端交互`（跳过 `in-design`，在 PR 附改前 / 改后截图）。
