# 委托设计：给什么、拿回什么、没装怎么退

会话里要判档、定零件、做重档设计或接一份设计产物时读这份：triage 会话（碰 UI 判档与轻档当场定零件）、设计会话（in-design）、`in-design` 为「不用」时的 todo 会话。判档标准与设计做法在 `design-studio:uiux-design`，这里不复述，只管它的两头。完成条件：冻结摘要、轻档摘要或「设计档位：重档」进了 spec、已提交到 home，issue 照最后一节翻了；或停下，人知道为什么。

`<项目目录>/docs/design/tmp/<spec-slug>/` 下已有 `canvas/freeze.json`（`result` 是 `pass`）时，重档设计已做完，从「写进 spec → 重档冻结」接着做；已有 `picked.json` 且 spec 尚无轻档摘要时，轻档零件已挑定，从「写进 spec → 轻档定零件」接着做。

## 没装 design-studio

会话的 skill 清单里没有 `design-studio:` 开头的：停下，把开场提示里那行装法告诉人，issue 留在 in-design（triage 会话里则先翻 in-design 再停）。人说跳过设计才往下：翻 todo 时带 `--skip-design`，评论里写人的原话，交给人的话里写明这次没有设计。

## 给什么

调 `design-studio:uiux-design`，给它：

- 设计名：`<spec-slug>`；需求文件：spec 的绝对路径；项目目录的绝对路径
- 模式：
  - **triage 会话**：不指定模式（或先 `只判档`），让它判轻重两档；判成轻档直接在本会话走 `轻档定零件`，判成重档只拿回档位与理由，不画整页。
  - **设计会话**：开场先看 spec「实现决策」有没有「设计档位：重档」——有则直接传 `重档`，不重判；没有则先判档。人改口「走轻档」时就在本会话走 `轻档定零件`。
  - **`in-design` 为「不用」的 todo 会话**：先判档，按结果在本会话走完轻档或重档。
- 个人品味文件：home 根目录的 `TASTE.md`（`<home>/TASTE.md`，即项目目录上两级下的 `TASTE.md`；文件尚不存在也照传，人点头后由设计侧新建）
- 起子代理、开浏览器、发页的做法：照 `dyna runtime show 子代理`、`dyna runtime show 浏览器`（agent 自己看）、`dyna runtime show 交互浏览器`（在人面前打开画布、原型）、`dyna runtime show 发布审阅页`

做设计时发现推翻了 spec 里的某一句：摆给人，人认了就 `dyna issues set <docs> triage $ARGUMENTS --comment=<推翻的是哪一句>`，去 `../SKILL.md` 的「收尾」，人在 triage 会话里接着 grill。人说「这块界面先不做」，它把设计挪到 `docs/design/pending/`：你在 spec 里写一句指向那里的指针和人说的理由，`commit` 到 home（不列 `pending/`）。

## 写进 spec

### 重档冻结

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

### 轻档定零件

拿回轻档交回的 JSON（`track: "light"`、`canvas`、`picked`、选定的块清单、`quote`、`files`）。缺任意字段或挑中清单不齐时，不写 spec、不翻状态，回去补齐。齐了：

1. 「实现决策」写入轻档摘要，三行一样不少：

   ```
   ### 轻档摘要

   - 画布：docs/design/tmp/<设计名>/canvas/<文件>
   - 选定的块：<块名> · <设备与宽度> · <状态>（几块写几行）
   - 人的原话：「<挑中它时说的话>」
   ```
2. 「前端交互」的文字留着，去掉「待补图」标记（轻档没有冻结记录和交互图）。
3. 核对：三行齐、画布和 `picked.json` 打得开，`dyna spec check <docs>` 没有报这份 spec。
4. 照 `idea-loop:wiki-conventions` 的「知识库落地」一次 `commit` 到 home：spec 目录加交回的 `files`（`canvas/`、`intent.md`、`picked.json` 及人点头改动的 `TASTE.md`）。消息 `design(<spec-slug>): 轻档定零件`。

### 重档判档与改档

- **triage 判为重档**：在 spec「实现决策」写一行 `设计档位：重档（理由：<一句话>；人的原话：<有则写，无则省略>）`，`commit` 到 home，由 triage 会话翻 `in-design`。
- **改档**：零件还没挑定时人说「走重档」，画布留着接着用，照上条写重档档位并翻 `in-design`；已有轻档摘要而人说「走重档」（或 PR 里看了觉得要整页重来），删掉 spec 里的「轻档摘要」小节提交到 home 再翻 `in-design`（PR 存在时留着分支与 PR，把 PR 转回 draft）。

## 提交之后，按会话走

- **设计会话**：回 `../SKILL.md` 的「设计会话」，仅当设计阶段改了方案时用 `dyna issues note <docs> $ARGUMENTS <摘要文件> --supersede` 发更新后的方案摘要，不发提交号流水，再翻 todo、收尾。
- **triage 会话**（轻档已写轻档摘要，或人在 triage 里直接做了重档冻结）：去「triage 会话」第 3 步「交给调度」（发最终方案摘要并翻 todo），不切工单；判为重档的，去第 2 步发最终方案摘要（注明设计待冻结）并翻 `in-design`、收尾。
- **todo 会话**：去「实现」，先开 draft PR，再切工单。
- **不在 issue 会话里**：把提交号告诉人，往下由人定。
