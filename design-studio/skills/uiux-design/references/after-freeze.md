# 冻结之后：清点「已排除」、核对、交回，和几种情形

## 清点「已排除」

人签字冻结时，由你在交回前把 `intent.md` 的「已排除」清点一遍：

1. 核对每一行末尾都标了去处（`只这一页`、`项目`、`个人`、`候选`）；未标清的先问人定去处。
2. 把去处为「项目」和「个人」的条目合并成**最多 5 条**修改建议，**旧文新文并排**给人看，停下等人明确点头再写（未点头前不改写任何目标文件）：
   - 属于「项目」的，人点头后调 `design-studio:design-modeling` 写入项目 `DESIGN.md` 的 `## Taste`；
   - 属于「个人」的，人点头后照 `design-studio:taste` 的 `references/taste-file.md` 写入个人品味文件（`TASTE.md`，未传路径则注明「没给 `TASTE.md` 的路径，没写」且不新建）；若写入了个人品味文件，把它的路径补进 `canvas/freeze.json` 的 `files`。
3. 人没空看、或当前没法直接改 `DESIGN.md`（例如它在代码仓库里、手上没有分支）时，写成设计法候选（照 `design-studio:design-modeling` 的 `references/candidate.md`，放进冻结记录的「设计法候选」一节）：「并进」写 `Taste` 或个人品味文件（`TASTE.md`），人已经点过头的注明「已点头」，留待后续清扫处理。

完成条件：`intent.md` 的「已排除」每行都有去处；属于「项目」「个人」的建议已旧新并排给人看，未获点头的目标文件未被改写；写入了个人品味文件的已记进 `freeze.json` 的 `files`。

## 核对

designer 交付「冻结」后，你核对：

- `canvas/freeze.json` 字段齐（见 [freeze.md](freeze.md) 的「freeze.json」），`canvas` 指向签字的那一版，`files` 里的路径都在且不含 `taste/`。
- 交互图都在，能打开。
- `canvas/<设计名>-design.md` 六节齐，「冻结后的变更」写着「无」。冻结不写 `delta/`：它只在合并前归档时由 ui-reviewer 从最终画布加实现写出。
- `intent.md` 还在且过得了 `dyna design intent check`；`canvas/work/`、旧审阅页留下的 `page/`（有才有）和没签字的画布版本已清。

都过了，把交互图给人看，再交回。

## 交回

告诉调用方（人直接叫的，就是人）：设计已冻结，`canvas/freeze.json` 的绝对路径，改了哪些文件（它的 `files`）。没有调用方接着提交的，文件留在工作区，告诉人。

## 几种情形

**冻结之后设计变了**：不重开这次设计。人接受了一处跟画布不同的设计，调 `design-studio:design-change-sync`。

**部分冻结**：designer 交付后就结束了，`freeze.json` 的 `result` 是 `incomplete`。你回阶段一，只对回推的那几块：由你调 `design-studio:taste` 改那几块的意图条目（需要新参考再派 imaginer），起一个**新的** designer，任务「出原型」，它会接到已冻结的画布上；人说这几块结束后进阶段二。

**会话中断或重开**：designer 和 imaginer 都接不回来。下次调 `design-studio:uiux-design` 读 [resume.md](resume.md)：意图文件和画布各版本就是恢复点，从暂缓的设计接着做（复制回 `design/tmp/` 之后）也是这样。

**这块界面先不做**：人看了数据或改了主意，说「先不做」。不冻结，也不当作放弃（放弃只丢画布）。把 `docs/design/tmp/<设计名>/` 原样挪到 `docs/design/pending/<设计名>/`：目标已存在就停下问人，不覆盖；`pending/` 只在本地，不提交。交回挪到了哪、人说的那句暂缓理由。

**需求放弃**：人明确放弃这次设计需求时，没有设计档案可挂设计法候选，必须**当场清点** `intent.md` 的「已排除」：照上面「清点『已排除』」把每行标清去处，属于「项目」「个人」的合并成最多 5 条建议、旧新并排给人看，由人当场定是否写入（`只这一页` 随放弃丢弃）。完成条件：「已排除」每行都有去处，建议已旧新并排给人看并按人当场决定处理。
