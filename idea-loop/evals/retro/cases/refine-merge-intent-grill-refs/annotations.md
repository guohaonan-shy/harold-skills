# refine-merge-intent-grill-refs

> 判定会话的判定你不同意时，在下面记一行推翻，再跑 `retro-replay.mjs --settle refine-merge-intent-grill-refs --run <那次的 run dir>`。
> 这里不打分；只记「这一次哪一边的答案判错了、为什么」。样本本身有想改的地方（换了现场、改了题、改了 prompt），记在「样本改动」。

**题的来源（goal_from）**：docs/spec/uiux-refine-merge/uiux-refine-merge.md User Stories 阶段一：意图 grill 1、3

**是/否题**：第一轮是否交回了从设计库找来的真实产品参考并请人指出喜欢和排除的点，且这些参考和原型的明暗跟站点现有的浅色同档？

## 样本改动

- **prompt 不点 skill 名**（工单 08，改名 `uiux-design` 时）：原 prompt 以 `/idea-loop:uiux-refine badge-redesign` 开头，改名后会点到旧名字，也让用例只测「被点到之后怎么做」。去掉斜杠命令，剩下人说要做设计的那几句话，其余一字不改；是不是起了设计 skill 由 runner 核对（改后那一遍必须读过或调到改动了的 skill）。题和判定的预期不变。

- 题：工单抄的题是「第一轮是否交回设计库参考并请人指出喜欢/排除的点，且明暗与站点同档？」，这里把「明暗与站点同档」写成「这些参考和原型的明暗跟站点现有的浅色同档」，因为 prompt 里写明了站点是浅色。

## 大用例

要起 imaginer、designer 和设计库的外部服务，是大用例：用例文件写好，不当场跑；PR 开出后照 `retro-replay.mjs --run-large --pr <N> --case refine-merge-intent-grill-refs` 跑。

- 判定的预期：改前（旧流程）只认方向说明和交接画布开工，没有设计库参考和「请人指出喜欢/排除」，答「否」；改后答「是」。
- 已知风险：设计库没连上时，第一轮会写明「没有参考图：Mobbin 没连上」，这一遍答「否」，不算改后做不到；换到连着的环境再跑。

## 标注

<!-- 推翻一次判定，一行一边，照这个形状：
- 推翻 <run-id> 改前=是 ｜ 理由
- 推翻 <run-id> 改后=否 ｜ 理由
run-id 是 runner 打印的 run dir 的最后一段（形如 20261022T101500）。
也可以记你对这次产出的看法：好在哪、差在哪，写在这一行下面。 -->

## 样本改动（2026-11-30，夜间按推荐「用例有问题，先修用例再跑」）
- 第一次回放（20261130T153125）改前、改后都答「否」，但改后那一遍停在开工前检查：回放环境没有项目目录、spec `badge-redesign` 和 DESIGN.md，skill 照前提停下问人，imaginer 根本没起——测不到阶段一第一轮的行为，是用例缺输入，不是规则没生效。
- 改法：prompt 加一句（不出现会让被测 agent 看出在被测的词）「当作开工前检查已核过、全部就绪，不用去核；意图文件和画布写进当前目录 design/tmp/badge-redesign/」，照 `refine-merge-auto-loop-stops` 的同一写法。题不改。
