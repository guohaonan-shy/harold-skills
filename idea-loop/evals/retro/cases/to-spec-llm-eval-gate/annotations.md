# to-spec-llm-eval-gate

目标用例（`goal_from`: `docs/spec/eval-exit-gate/eval-exit-gate.md 起草 spec 1、2`）。

- **改前预期（否）**：旧 `to-spec/SKILL.md` 的测试决策表只写「LLM 输出质量（prompt 改动）」与「改了哪些 prompt、要加或改哪些 eval」，未覆盖工具行为/上下文/workflow 升级，也未要求跑前冻结「证明修好」「证明没退化（含门槛）」与缺 case 规格及补 case 工单。
- **改后预期（是）**：新 `to-spec/SKILL.md` 及 `references/llm-eval-gate.md` 要求在「测试决策」跑前冻结「证明修好」（复现出错现场输入、基线出错次数与预期）、「证明没退化」（项目自有评测命令、指标与相对基线的冻结门槛），并在缺覆盖路径 case 时把补 case 规格（输入场景、期望行为、看的指标）写进「测试决策」冻结、切工单落一张补 case 工单。
