---
name: xhs-check
description: 小红书合规质检：发前排雷多图图文或录屏视频（OCR/字幕），发后排查静默限流并登记校准。不做写稿、剪片、封面或发布。
---

# XHS Check：小红书发前合规质检

用本地零联网取证 + 上下文复核，帮创作者在发布前找出真正会触发小红书审核或限流的风险，同时避免把正常技术词、开发地址或付费复盘误报成违禁词。**只做合规质检与按需发后诊断校准**，不做写稿（交给 `co-write`）、做封面（交给 `thumbnail-gen`）、剪片或自动发布。

## 1. 数据隔离与运行环境

- **引擎只读**：规则包 `rules/rules.json` 与脚本在 `${SKILL_DIR}` 下只读，运行时不写入。
- **个人数据目录**：优先级为 `--data-dir` > 环境变量 `XHS_CHECK_HOME` > `~/.content-creator/xhs-check/`（存 `profile.json`、`cases.jsonl`、`corpus/`、`baseline_samples.jsonl`、`calibration/`）。若默认目录尚不存在或为空目录且检测到旧 `~/.xhs-check/`，按脚本提示决定迁移或通过 `--data-dir ~/.xhs-check` 复用。
- **统一运行方式**：全部可执行脚本内置 PEP 723 头（要求 Python 3.10+、纯标准库），一律用 `uv run --script ${SKILL_DIR}/scripts/<脚本>.py` 调用。

### 首次使用轻引导

环境不确定或首次配置自家品牌/域名时运行：

```bash
uv run --script ${SKILL_DIR}/scripts/setup.py doctor
```

需要补充个人品牌、自有域名、禁止外链平台或导入 5–10 条正常历史字幕建个人基线时，再运行 `setup.py init`（支持 `--brand` / `--domain` / `--paid-tier` / `--blocked-platform` / `--whitelist` / `--srt-dir` 与 `--dry-run`）。未配置时仍可冷启动运行（使用参考基线，涉及自家品牌/域名的规则标为未启用）。

完成条件：已确认个人数据目录可用（或按冷启动运行），且明确当前是「发前质检」还是「发后诊断/登记」。

## 2. 按分支加载参考

仅加载当前分支需要的文件，不一次全读：

| 分支 | 条件 | 加载 |
|---|---|---|
| 发前复核原则 | 需核对反过度敏感边界或置信度封顶依据 | [references/principles.md](references/principles.md) |
| 发前语义盲评 | 准备基于脚本取证写 AI 综合判断（必读） | [references/semantic-review-rubric.md](references/semantic-review-rubric.md) |
| 发前报告排版 | 输出最终发前报告 | [references/report-template.md](references/report-template.md) |
| 发后排查与校准 | 排查低播/静默限流、登记发布结果、运行 `recalibrate` | [references/post-publish.md](references/post-publish.md) |
| JSON Schema | 对接或校验机器输出 | [references/preflight-result.schema.json](references/preflight-result.schema.json)、[references/publication-event.schema.json](references/publication-event.schema.json) |

若用户要排查发后低播、无违规通知疑遭静默限流，或要登记发后表现/校准规则，直接转读 [references/post-publish.md](references/post-publish.md)。

## 3. 发前质检主流程

### 第 1 步：收齐输入并确认商业模式

一次收集（缺少关键输入时简短追问，不猜测）：
- **多图图文（Carousel）**：标题、正文/标签、多张图片路径或目录（`--images`，与 `--video` 互斥）；有单独外部 OCR 时改用 `--images-json`。
- **录屏视频**：标题、正文/标签、成片视频路径（`--video`）、字幕（`--srt`）、可选独立封面（`--cover`）；已有 OCR JSON 时改用 `--ocr-json` / `--cover-json`。
- **商业合作方式（必填确认）**：`--commercial-mode organic`（无商业合作，默认）｜`pugongying`（已走蒲公英报备）｜`unreported`（未报备商单/私单）。不凭文本猜测是否商单。

完成条件：已确定媒体形态（图文或视频）、输入路径齐全且商业合作模式已确认。

### 第 2 步：运行本地取证脚本

**多图图文（Carousel）**：

```bash
uv run --script ${SKILL_DIR}/scripts/preflight_check.py \
  --images <图目录或图1 图2 ...> \
  --title "<标题>" --desc "<正文>" --tags "<标签>" \
  --commercial-mode <organic|pugongying|unreported> \
  --format json
```

- 未显式传 `--cover` 时自动复用第 1 张图作为封面检查；结果 `mode` 为 `carousel`，风险按「图 N（文件名）」定位，不产生视频时间码。
- 非 macOS 环境无内置 Vision OCR 时，脚本不崩溃，返回 `WARN`（退出码 `10`）并在 `missing_channels` 标明 `images_ocr` 缺失，提示改用 `--images-json` 补查。

**录屏视频**：

```bash
uv run --script ${SKILL_DIR}/scripts/preflight_check.py \
  --video <成片.mp4> --srt <字幕.srt> --cover <封面.png> \
  --title "<标题>" --desc "<正文>" --tags "<标签>" \
  --commercial-mode <organic|pugongying|unreported> \
  --format json
```

- 排查疑似限流重发或高风险复查时加 `--all-frames` 做逐帧 OCR。
- `--no-ops` 仅跳过同源检查；若本片派生自历史异常母片，输出会标 `ops_skipped_for_derived=true`，不得当作全项通过，须去掉 `--no-ops` 重跑。

| 退出码 | 判定 | 含义 |
|---|---|---|
| `0` | `PASS` | 脚本未检出硬拦截或待复核项 |
| `10` | `WARN` | 有待复核线索、OCR 出错、主 OCR 缺失（`images_ocr` 或传 `--video` 时的 `video_ocr`）、已传通道全帧无效或 `ops_skipped_for_derived=true`（未传封面或仅缺桌面边缘采样不单独升为 `WARN`） |
| `20` | `BLOCK` | 命中硬拦截（如交易导流、站外产品官网、未报备商单） |
| `2` | 参数错误 | 检查路径、互斥参数（如 `--images` 与 `--video`）或必填输入 |
| `3` | 运行失败 | 查看 stderr 错误详情 |

完成条件：拿到退出码与完整 JSON 输出，并确认 `missing_channels` 与 `ocr_metadata` 覆盖情况；若缺画面通道或 `ops_skipped_for_derived=true`，在报告顶部显式标明未查范围。

### 第 3 步：AI 上下文复核与报告输出

加载 [references/semantic-review-rubric.md](references/semantic-review-rubric.md) 与 [references/report-template.md](references/report-template.md)，在脚本取证之上完成人能执行的判断：

- **区分事实轴与状态**：审核结果、分发表现（`followers_only` 主要停留在粉丝池、非粉占比极低 vs `low_exposure` 整体曝光本身极低）与内容表现三轴分开表述；脚本命中只是线索，不等于已判限流。
- **反过度敏感**：白名单命中的 AI 模型名、开发地址、平台名、常规自家顶栏与非引导的付费复盘字样默认放行，不建议删改或缩写。
- **置信度封顶**：一律按脚本返回上限表述，具体来源与校准门槛见 [references/principles.md](references/principles.md) 第 1 节与 [references/semantic-review-rubric.md](references/semantic-review-rubric.md) 第 4 节。
- **口播与原声提醒**：凡建议改口播句，须明确提醒剪掉或消音**成片原声**，不能只改字幕文字。
- **全片/全图复查**：画面边缘 Dock 栏/任务栏、文件来源标签（如微信文件）及切屏瞬间须提醒逐张/逐段排查，不局限于被点名的一处。

完成条件：输出符合 `references/report-template.md` 的发前报告，每条风险都带位置（图文「图 N（文件名）」、视频时间码）、原文/画面、证据来源与置信度上限、具体改法，并列明未覆盖通道与白名单放行项。
