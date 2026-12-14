# UI 审查：没有冻结画布的需求

`design-studio:ui-reviewer` 验收（每轮走查或归档）时碰到没有冻结画布的需求时读：`canvas/` 里没有冻结记录（包括轻档——`<项目目录>/docs/design/tmp/<设计名>/picked.json` 存在；或只有实现者记的最小差异 `delta/`；或按旧流程冻结、`delta/` 已经提交）。下面改的是 `design-studio:check-acceptance` 的拿清单、走一遍、对定稿三步，和它定义里「共用的步骤」的第 5 步（进状态），其余步照旧。

## 设计真相与清单（拿清单）

- **轻档需求（存在挑中清单 `picked.json`）**：按 `picked.json` 认出轻档。无冻结记录、无整页画布可比，基础清单照下面「只有实现者记的最小差异」从 `delta/` 取（没有 `delta/` 时取 `picked.json` 里挑中块对应的状态），另记下 `picked.json` 的 `blocks` 列表供对定稿时逐块比对。
- **只有实现者记的最小差异**：`delta/` 就是唯一的设计真相。清单是 `query <项目目录> diff <设计名>` 的 `added` / `changed` / `removed`；`unknownRemoved` 不为空，说明 `removed.md` 列了 `prod/` 里没有的对象，记进交回。同时跑 `check <项目目录> --delta <设计名> --no-used-by`（`usedBy` 由归档命令重算），违规记进交回，档案的结构留给人改。
- **按旧流程冻结、`delta/` 已提交**：画布仍是真相，清单照有画布的需求取；`delta/` 里已有的状态顺带用 `query … diff` 对一遍，两边对不上的记进交回。

## 进、走边、对画面、漏掉的（走一遍、对定稿）

- **进**：`query <项目目录> state <状态名> --delta <设计名>`，按返回的进入方式走。
- **走边**：取 `added` 里的边；目标状态存在、可达、`blocked` 标得对不对，也在这里核。
- **对画面**：
  - 其余整页没有冻结画布可比，对着实际画面逐条核 `delta/` 状态文件「应看到什么」里可判定的每一条。
  - **轻档需求（有 `picked.json`）**：额外拿 `picked.json` 指向的画布与实现跑 `dyna ui measure`，矩阵每格写 `shotAnchor` 对应块的 `anchor`，**只比对挑中的块**（整页不比），用默认容差；**跳过标了「人后来改了」（`humanChanged: true`）的块**，不再拿旧画布比它。
- **漏掉的**：实现里出现了、`delta/` 与 `prod/` 里都没有的状态或边，是发现。
