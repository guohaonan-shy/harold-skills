# 委托设计：给什么、拿回什么、没装怎么退

会话里要做设计、要接一份冻结好的设计时读这份：设计会话；in-design 为「不用」时的 todo 会话。设计怎么做在 `design-studio:uiux-design`，这里只管它的两头。完成条件：冻结摘要进了 spec、已提交到 home，issue 照最后一节翻了；或停下，人知道为什么。

`canvas/freeze.json`（在 `<项目目录>/docs/design/tmp/<spec-slug>/` 下）已经在、`result` 是 `pass` 的，设计做完了，从「写进 spec」接着做。

## 没装 design-studio

会话的 skill 清单里没有 `design-studio:` 开头的：停下，把开场提示里那行装法告诉人，issue 留在 in-design。人说跳过设计才往下：翻 todo 时带 `--skip-design`，评论里写人的原话，交给人的话里写明这次没有设计。

## 给什么

调 `design-studio:uiux-design`，给它：

- 设计名：`<spec-slug>`；需求文件：spec 的绝对路径；项目目录的绝对路径
- 个人品味文件：home 根目录的 `TASTE.md`（`<home>/TASTE.md`，即项目目录上两级下的 `TASTE.md`；文件尚不存在也照传，人点头后由设计侧新建）
- 起子代理、开浏览器、发页的做法：照 `dyna runtime show 子代理`、`dyna runtime show 浏览器`、`dyna runtime show 发布审阅页`

做设计时发现推翻了 spec 里的某一句：摆给人，人认了就 `dyna issues set <docs> triage $ARGUMENTS --comment=<推翻的是哪一句>`，去 `../SKILL.md` 的「收尾」，人在 triage 会话里接着 grill。人说「这块界面先不做」，它把设计挪到 `docs/design/pending/`：你在 spec 里写一句指向那里的指针和人说的理由，`commit` 到 home（不列 `pending/`）。

## 写进 spec

拿回 `freeze.json`。`result` 不是 `pass`、文件不在或解析不了，都是还没冻结：spec 不动、不翻状态，接着做没签的那几块，或把缺什么告诉人。是 `pass`：

1. 「实现决策」写入冻结摘要，五样一样不少，工单之后原样誊写：

   ```
   ### 冻结摘要

   - **画布指针**：<`canvas`，写路径，不写 wikilink>
   - **矩阵**：<`matrix`，一格一行：viewport × 主题 × 语言 × 状态 × 减弱动效；`human` 是 true 的标「人看」>
   - **mismatch 阈值**：<`tolerance`：默认值；按格覆盖的写覆盖值和理由>
   - **一行打磨摘要**：<`polish`>
   - **状态矩阵与数据契约变更**：<`matrix` 里的状态名；`contract` 逐条，没有写「无」>
   ```
2. 「前端交互」的文字和「待补图」标记换成交互图：`interactions` 一个场景一张图，图下写它的 `note`。spec 里还留着「设计方向」小节的，删掉，免得有两份真值。
3. 核对：五样齐，画布指针和每张图的路径都打得开，`dyna spec check <docs>` 没有报这份 spec。
4. 照 `idea-loop:wiki-conventions` 的「知识库落地」一次 `commit` 到 home：spec 目录，加 `freeze.json` 的 `files`（含人点头改动个人 `TASTE.md` 后写入的那一项）。消息 `design(<spec-slug>): 冻结`。画布不进代码分支。

## 提交之后，按会话走

- **设计会话**：回 `../SKILL.md` 的「设计会话」，翻 todo、收尾。
- **triage 会话**（人在 triage 里直接做了设计）：去「triage 会话」第 3 步「交给调度」，不切工单。
- **todo 会话**：去「实现」，先开 draft PR，再切工单。
- **不在 issue 会话里**：把提交号告诉人，往下由人定。
