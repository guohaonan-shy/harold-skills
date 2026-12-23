# 委托设计：给什么、拿回什么、没装怎么退

会话里要判档、轻档探索拍板、做重档参考板或接一份设计产物时读这份：triage 会话（碰 UI 判档与轻档当场拍板）、设计会话（in-design）、`in-design` 为「不用」时的 todo 会话。判档标准与设计做法在 `design-studio:design-overall`，这里不复述，只管它的两头。完成条件：轻量化「设计定稿摘要」或「设计档位：重档」进了 spec、已提交到 home，issue 照最后一节翻了；或停下，人知道为什么。

`<项目目录>/docs/design/tmp/<spec-slug>/` 下已有拍板后的参考板 `canvas/v<N>.html`（或历史 `canvas/freeze.json`）、单屏快照 `prototype/` 或 `intent.md` 且 spec 尚无「设计定稿摘要」时，核对人已拍板后直接从「写进 spec → 设计定稿摘要」接着做。

## 没装 design-studio

会话的 skill 清单里没有 `design-studio:` 开头的：停下，把开场提示里那行装法告诉人，issue 留在 in-design（triage 会话里则先翻 in-design 再停）。人说跳过设计才往下：翻 todo 时带 `--skip-design`，评论里写人的原话，交给人的话里写明这次没有设计。

## 给什么

调 `design-studio:design-overall`，给它：

- 设计名：`<spec-slug>`；需求文件：spec 的绝对路径；项目目录的绝对路径
- 模式：
  - **triage 会话**：不指定模式（或先 `只判档`），让它判轻重两档；判成轻档直接在本会话走 `轻档`（内嵌 Prototype 探索拍板），判成重档只拿回档位与理由，不画整页参考板。
  - **设计会话**：开场先看 spec「实现决策」有没有「设计档位：重档」——有则直接传 `重档`，不重判；没有则先判档。人改口「走轻档」时就在本会话走 `轻档`。
  - **`in-design` 为「不用」的 todo 会话**：先判档，按结果在本会话走完轻档或重档。
- 个人品味文件：home 根目录的 `TASTE.md`（`<home>/TASTE.md`，即项目目录上两级下的 `TASTE.md`；文件尚不存在也照传，人点头后由设计侧新建）
- 起子代理、开浏览器、发页的做法：照 `dyna runtime show 子代理`、`dyna runtime show 浏览器`（agent 自己看）、`dyna runtime show 交互浏览器`（在人面前打开参考板、原型）、`dyna runtime show 发布审阅页`

做设计时发现推翻了 spec 里的某一句：摆给人，人认了就把推翻的是哪一句写进 `<docs>/raw/issues/$ARGUMENTS.md` 并提交到 home（不发公共评论），再 `dyna issues set <docs> triage $ARGUMENTS`，去 `../SKILL.md` 的「收尾」，人在 triage 会话里接着 grill。人说「这块界面先不做」，它把设计挪到 `docs/design/pending/`：你在 spec 里写一句指向那里的指针和人说的理由，`commit` 到 home（不列 `pending/`）。

## 写进 spec

### 设计定稿摘要

拿回 `design-studio:design-overall` 交回的四项摘要与改动文件清单（`files`）。四项缺任意项、参考指针打不开（轻档写「无独立画布，见下方拍板结论」除外）或人尚未明确拍板时，都是还没定稿：spec 不动、不翻状态，接着补齐或把缺什么告诉人。四项齐了：

1. 「实现决策」写入轻量化「设计定稿摘要」，四项一样不少，工单之后原样誊写：

   ```
   ### 设计定稿摘要

   - **档位**：<重档（轻量 Figma 参考板） | 轻档（单屏 Prototype 快照 / 拍板结论）>
   - **参考指针**：<参考板路径 `docs/design/tmp/<设计名>/canvas/v<N>.html` 或 Prototype 快照路径，不写 wikilink；轻档可写「无独立画布，见下方拍板结论」>
   - **拍板方向与关键决策**：<核心视觉方向、人定下的决定与已排除项，附人原话>
   - **状态与数据契约变更**：<涉及的关键状态清单及新增/变更的数据字段，没有写「无」>
   ```
2. 「前端交互」的文字留着，去掉「待补图」标记；若重档生成了 `flows/` 静态路径图，可按场景贴进「前端交互」。spec 里还留着「设计方向」小节的，删掉，免得有两份真值。
3. 核对：四项齐，参考指针（如有文件）打得开，`dyna spec check <docs>` 没有报这份 spec。
4. 照 `idea-loop:wiki-conventions` 的「知识库落地」一次 `commit` 到 home：spec 目录，加交回的最终版具体文件 `files`（重档只传最终版参考板 `canvas/v<N>.html`、它实际引用的脚本和素材、`intent.md`，及人点头改动个人 `TASTE.md` 后写入的那一项；不传 `design/tmp/<设计名>/` 或 `canvas/` 整目录，也不带旧版画布与未用素材）。消息 `design(<spec-slug>): 设计定稿`。设计过程产物不进代码分支。

### 重档判档与改档

- **triage 判为重档**：在 spec「实现决策」写一行 `设计档位：重档（理由：<一句话>；人的原话：<有则写，无则省略>）`，`commit` 到 home，由 triage 会话翻 `in-design`。
- **改档**：尚未定稿时人说「走重档」，已有 `intent.md` 与 `prototype/` 留着接着用，照上条写重档档位并翻 `in-design`；已有轻档「设计定稿摘要」而人说「走重档」（或 PR 里看了觉得要整页重来），删掉 spec 里的「设计定稿摘要」小节提交到 home 再翻 `in-design`（PR 存在时留着分支与 PR，把 PR 转回 draft）。

## 提交之后，按会话走

- **设计会话**：回 `../SKILL.md` 的「设计会话」，翻 todo、收尾。
- **triage 会话**（轻档已写设计定稿摘要，或人在 triage 里直接完成了重档定稿）：去「triage 会话」第 3 步「交给调度」（发最终方案摘要并翻 todo），不切工单；判为重档的，去第 2 步发最终方案摘要（注明设计待定稿）并翻 `in-design`、收尾。
- **todo 会话**：去「实现」，先开 draft PR，再切工单。
- **不在 issue 会话里**：把提交号告诉人，往下由人定。
