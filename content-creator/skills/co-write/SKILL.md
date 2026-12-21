---
name: co-write
description: 通用个人内容共写：零草稿口述访谈起稿、已有随笔 7 步 Grill 改写、独立只读审稿，以及随笔/Newsletter、小红书图文、小红书口播、X 长短帖文字适配。要从零散想法口述成文、改写随笔草稿、给个人文章做去 AI 腔审稿或转成社媒文字版时用。
---

# Co-Write：通用个人内容共写

帮助作者在任意工作区完成**保留原声、事实可溯源**的个人内容创作。交付物包括：
1. **平台中立定稿**（给定文件路径时同目录输出 `article.md` 及 `grill.md`，对话起稿时输出正文并按需落盘），带轻量 frontmatter（`claim` / `status` / `sources`），缺一手事实时显式保留 `[TK: 具体问题]`；
2. **正文外 `Provenance note`**（`Author material` / `Model contribution` / `Open items`），不写入成稿正文；
3. **可选的媒介适配文字版**（按需输出随笔/Newsletter、小红书图文、小红书口播或 X 长短帖）。

## 1. 模式路由

按用户输入与意图自动进入对应模式，仅加载该分支所需参考（不一次性加载全部参考）：

| 模式 | 触发输入 | 加载参考 | 核心交付 |
|---|---|---|---|
| `interview`（零草稿口述访谈） | 零散念头、语音转写片段、只有主题尚无成稿 | [references/interview.md](references/interview.md) | 先访谈收齐原始口述，再按作者原句骨架起稿 + `[TK: ...]` + `Provenance note` |
| `rewrite`（已有随笔改写） | 已有草稿文件路径、粘贴的初稿文本，或续写已有 `article.md` | [references/grill-and-rewrite.md](references/grill-and-rewrite.md) | 沿 7 步主线（`claim` → `grill` → `skeleton` → `sections` → `polish` → `check` → `locked`）改写定稿 |
| `review`（独立只读审稿） | 作者只要审稿/体检/读者视角反馈，不要改原文件 | [references/review-and-reader.md](references/review-and-reader.md) | 只审不改文件：机械检查 + 定性审稿 + 两阶段零上下文读者，一屏定位汇总 |

输入意图不明确时，先用一句简短提问确认进入哪条模式（不猜测）。

完成条件：已确定单一主模式并加载对应参考文件。

## 2. 配置与媒介探测

- **个人工作区配置**：开工前按 [references/workspace-config.md](references/workspace-config.md) 自动探测当前工作区的 `editorial/` 或 `.claude/editorial/`；支持作者贴 1–2 篇过往样本做临时语气对齐；无任何配置时零配置开箱运行，不要求初始化向导。
- **媒介适配**：当作者指定目标媒介（随笔/Newsletter、小红书图文、小红书口播、X 长短帖）或在定稿后要求导出社媒版时，加载 [references/medium.md](references/medium.md)。媒介约束与作者明确要求优先于通用风格偏好。

完成条件：已记录命中的工作区规则/样本与目标媒介（或明确标记「零配置 / 平台中立」）。

## 3. 共享硬护栏

三条模式共同遵守以下护栏：

1. **不编造事实**：一手经历、具体数字、时间、人物与判断全部来自作者原始输入或问答记录。缺少支撑事实时，在正文对应位置写 `[TK: 具体问题]`，交由作者补齐，绝不静默脑补。
2. **保留原声与判断强度**：沿用作者的原句骨架、造词、发现顺序与断言边界；只修准确度、结构与排版，保留轻微口语冗余与直白句，不把人味洗平成工整套话。
3. **归属透明**：每轮成稿都在正文外附三段式 `Provenance note`（`Author material` / `Model contribution` / `Open items`），不写入成稿文件。
4. **尊重作者手改**：检测到作者亲手修改过的句子，改动前先说明原因并征得作者同意。
5. **不越权发问**：每轮追问控制在 3 个问题以内；缺一手素材时停下等作者补充，不替作者编答案。

## 完成条件

- 已按所选模式参考走完对应步骤并满足其完成条件。
- 成稿无未标注来源的脑补事实，缺口均标为 `[TK: 具体问题]`，并在正文外附完整 `Provenance note`（`review` 模式改为输出一屏审稿与读者定位清单且不修改原文件）。
