# 冻结之后：核对、交回，和几种情形

## 核对

designer 交付「冻结」后，你核对：

- `canvas/freeze.json` 字段齐（见 [freeze.md](freeze.md) 的「freeze.json」），`canvas` 指向签字的那一版，`files` 里的路径都在。
- 交互图都在，能打开。
- `canvas/<设计名>-design.md` 六节齐，「冻结后的变更」写着「无」。冻结不写 `delta/`：它只在合并前归档时由 ui-reviewer 从最终画布加实现写出。
- `intent.md` 还在且过得了 `dyna design intent check`；`page/`、`canvas/work/` 和没签字的画布版本已清。

都过了，把交互图给人看，关掉预览服务器，再交回。

## 交回

告诉调用方（人直接叫的，就是人）：设计已冻结，`canvas/freeze.json` 的绝对路径，改了哪些文件（它的 `files`）。没有调用方接着提交的，文件留在工作区，告诉人。

## 几种情形

**冻结之后设计变了**：不重开这次设计。人接受了一处跟画布不同的设计，调 `design-studio:design-change-sync`。

**部分冻结**：designer 交付后就结束了，`freeze.json` 的 `result` 是 `incomplete`。你回阶段一，只对回推的那几块：imaginer 改那几块的意图条目，起一个**新的** designer，任务「出原型」，它会接到已冻结的画布上；人说这几块结束后进阶段二。

**会话中断或重开**：designer 和 imaginer 都接不回来。下次调 `design-studio:uiux-design` 读 [resume.md](resume.md)：意图文件和画布各版本就是恢复点，从暂缓的设计接着做（复制回 `design/tmp/` 之后）也是这样。

**这块界面先不做**：人看了数据或改了主意，说「先不做」。不冻结，也不当作放弃（放弃只丢画布）。把 `docs/design/tmp/<设计名>/` 原样挪到 `docs/design/pending/<设计名>/`：目标已存在就停下问人，不覆盖；`pending/` 只在本地，不提交。关掉预览服务器，交回挪到了哪、人说的那句暂缓理由。
