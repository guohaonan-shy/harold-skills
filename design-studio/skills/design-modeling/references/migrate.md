# 旧项目瘦身迁移

旧项目存着 13 章或含 frontmatter token 镜像的 `DESIGN.md`（`dyna design md lint` 报 `legacy-format` warning），人说「迁移」「瘦身 `DESIGN.md`」时走这一份。完成条件：旧文件已备份、frontmatter token 镜像已剥离、正文压缩至 4 节 ≤2000 字、游离规则逐条交人分流、`dyna design md lint` 0 error。

## 步骤

1. **备份旧文件**
   - 照 [write.md](write.md) 第 0 步找到项目正在用的 `DESIGN.md`，备份到 `/tmp/design-md/before.md`。
   - 完成条件：`/tmp/design-md/before.md` 已落盘且与原文件一致。

2. **核对真值路径并剥离 frontmatter token 镜像**
   - 在代码仓库与项目目录核实实际承载数值与配方的文件：CSS tokens / theme 文件、已有共用实现组件路径、平面视觉资产版式/色板/字体目录，整理进 `## 代码与资产真值指针`（共用实现条目照 [sections.md](sections.md) 五项格式）。
   - 移除文件开头 frontmatter 中的旧 token 镜像键（`colors`、`typography`、`rounded`、`spacing`、`components`）；若无其余元数据需要保留，直接去掉 frontmatter。
   - 完成条件：每条 `@<路径>` 指针在代码或项目目录中实测存在，frontmatter 不含旧 token 镜像键。

3. **压缩合并进 4 节（≤ 2000 字）**
   - 把原 13 章与 `## Taste` 中的核心标杆、全局立场、无障碍底线、主端视口与硬红线压缩合并进 `## 审美标杆`、`## 全局视觉原则`、`## Never`、`## 代码与资产真值指针` 四节（写法见 [sections.md](sections.md)）。
   - 删掉重抄的裸 hex 色号、字号/间距数值表、带日期先例、已过时条目与重复措辞，把正文压到 2000 字以内。
   - 完成条件：4 个必备 `##` 节齐全且不重复，正文 UTF-8 字符数 ≤ 2000。

4. **游离规则与旧页面特例分流裁决**
   - 盘点原文件里「代码尚未承载的游离规则」与「只针对单个页面的特例」，单列一张分流清单。
   - 每条配**并排渲染画面**（现状截图或正反例渲染图）+ **一句话 Why** 摆给人裁决去留：**转代码 issue**（补进代码 token 或组件）/ **留设计档案**（下沉为单页决定）/ **丢弃**（已过时或不再适用）。
   - 完成条件：每条游离规则与旧页面特例都有人确认的明确去向。

5. **人确认后落笔并校验**
   - 把压缩后的 4 节全文与分流清单摆给人确认（可放审核页，见 [write.md](write.md)）。人确认后再落笔写入 `DESIGN.md`。
   - 运行校验：

     ```
     dyna design md lint <DESIGN.md 路径>
     ```

   - 若有 error 当场修到 0 error；输出前后字数对比、已写入的 4 节摘要与分流清单（起草的 issue 全文一并交回）。
   - 完成条件：`dyna design md lint` 返回 0 error，改动与分流结果已向人报告。
