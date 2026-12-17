# 验证者按需分支：受影响用户路径全量回归与埋点本地验证

`idea-loop:verifier` 仅在触发对应条件时读取本文件执行；未触发时跳过并在交回元数据注明原因。

## 受影响用户路径全量回归

1. **触发判定**：先检查 `<项目目录>/docs/design/prod/` 是否存在；不存在则跳过并注明原因。存在时跑 `dyna design archive query <项目目录> affected <基准分支> --code-root <当前 worktree>`（存在 `<项目目录>/docs/design/tmp/<spec-slug>/delta/` 时加 `--delta <spec-slug>`）；`states` 为空则跳过并注明原因。
2. **全量实跑**：`states` 非空时，对 `affected.journeys` 中的**全部路径逐条**（不抽样、不设条数上限）调 `dyna design archive query <项目目录> journey <id>`（存在 `<项目目录>/docs/design/tmp/<spec-slug>/delta/` 时同样加 `--delta <spec-slug>`）取入口、每步操作与 `shouldSee`，用『浏览器』能力逐条跑完；对未被任何 `journey` 覆盖的受影响孤立状态，调 `dyna design archive query <项目目录> state <id>`（存在 `<项目目录>/docs/design/tmp/<spec-slug>/delta/` 时同样加 `--delta <spec-slug>`）跑完（档案已声明 `reachable: false` 或 `blocked` 的孤立状态按档案声明记跳过并附原因）。与 spec User Story 完全重合的路径可复用实跑记录并标明「同 spec 件 X」。
3. **限时与失败对照**：每条路径单件限时 **8 分钟**（不占两轴评审 20 分钟总预算），超时只记该条「判断不了：超时（停在步骤 K：<操作与卡点>）」并继续其余路径。默认在 PR head 全量实跑并落盘截图/输出；**遇失败时在基准分支临时 worktree 上用同条件重跑同一条路径**——基准通、PR head 挂判 `不成立`（新引入回归），两边都挂判 `判断不了（基准分支已存在同类失败）` 并附两边原始记录。

## 埋点与遥测本地验证

1. **触发判定**：命中「spec 声明了埋点/遥测新增或变更」或「本次改动路径（spec 路径、`affected` 命中状态/组件、或改动文件触及的埋点代码）命中 `<项目目录>/OBSERVABILITY.md`『埋点与遥测清单』的既有核心事件」任一条即触发；否则跳过并注明原因。
2. **本地捕获执行**：调 `idea-loop:verify` 场景表「埋点与遥测上报」行执行；优先与对应用户路径同趟运行，将原始捕获落盘到 `<原始记录目录>`。
3. **结论判定**：漏报、事件名不符、必带属性缺失或为空、或明显异常重复错发，一律判 `不成立`（既有核心埋点失败时同样对照基准分支临时 worktree 区分新回归与存量漏报）；缺本地观察入口（含无 `OBSERVABILITY.md` 且开发说明无本地接收端配置）采不到真实上报判 `判断不了（缺本地观察入口）`，写明试过的方法与卡点。
