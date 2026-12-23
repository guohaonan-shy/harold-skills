# 上游来源与本地改造说明

本目录的规则引擎、脚本与基础回归测试源自开源项目 `oil-oil/xhs-check`（MIT 协议，见同目录 [LICENSE](LICENSE)）。

- **上游仓库**：`https://github.com/oil-oil/xhs-check`
- **基准版本**：`v0.12.0`
- **基准提交**：`c3a781d`（`c3a781dbfe632dbd0d80e6f0ec6138211bc659b3`）
- **开源协议**：MIT License（完整保留于 `LICENSE`）

## 完整保留的上游资产

- `rules/rules.json`：保留 v0.12.0 的 29 条规则结构（含 4 条 `hard_block`、2 条 `high_risk_empirical`、13 条 `context_warn`、4 条 `hypothesis`、6 条 `falsified_whitelist` 反过度敏感白名单），规则匹配与白名单有本地增强（见下方第 5 项）。
- `scripts/vision_ocr.swift`：原样保留 macOS Vision 本地并发 OCR 源码。
- `tests/test_diagnose.py` 与 `tests/test_preflight.py`：保留全部既有回归测试。

## 本地改造清单

1. **多图图文（Carousel）原生批检**（`scripts/preflight_check.py`、`scripts/opc_core.py`、`scripts/desktop_edges.py`）：
   - `preflight_check.py` 新增 `--images`（支持多张图片路径或目录，目录按文件名自然排序读取 `.png`/`.jpg`/`.jpeg`/`.webp` 并跳过隐藏文件）、`--images-json` 与 `--save-images-ocr`，并与 `--video`、`--ocr-json` 互斥。
   - 新增 `opc_core.collect_images`、`normalize_image_frames`、`ocr_images` 与 `desktop_edges.annotate_images`（逐张调用 `ffmpeg` 检测桌面边缘色块，不向源图片目录写入临时文件）。
   - 未显式传 `--cover` / `--cover-json` 时自动复用第 1 张图作为封面检查，显式传入时以显式封面为准。
   - 图文模式 JSON 输出 `mode: "carousel"`、`coverage.image_count`、`coverage.images_ocr` 与 `ocr_metadata.images`；各画面检测器按「图 N（文件名）」输出样本，不跨图合并为视频时间段、不输出假时间码、不误套视频时长占比阈值；非 macOS 下返回 `WARN`（退出码 `10`）并在 `missing_channels` 标明 `images_ocr` 缺失。
   - Markdown 报告按「图 N（文件名）」定位样本，不输出「视频抽帧」「常规有效帧」或 `00:xx` 时间码。
2. **Python 3.10+ 与 `uv run --script` 兼容**（`scripts/preflight_check.py`、`scripts/setup.py`、`scripts/diagnose_throttle.py`、`scripts/record_outcome.py`）：
   - 全部 4 个可执行入口脚本顶部新增 PEP 723 元数据（`requires-python = ">=3.10"`，`dependencies = []`），同时保持纯标准库、兼容直接用 Python 3.10+ 运行。
   - 为 `diagnose_throttle.py` 补齐 `sys.path.insert(0, str(Path(__file__).resolve().parent))`，确保通过 `uv run --script` 从任意工作目录启动时可正确导入同目录模块。
3. **个人数据目录默认路径与旧目录提示**（`scripts/opc_core.py`、`scripts/setup.py`、`scripts/preflight_check.py`、`scripts/record_outcome.py`）：
   - `opc_core.default_data_dir()` 默认路径由 `~/.xhs-check` 改为 `~/.content-creator/xhs-check`，严格采用三层优先级 `--data-dir` > `XHS_CHECK_HOME` > `~/.content-creator/xhs-check`（旧环境变量 `OIL_PUBLISH_CHECK_HOME` 不再静默覆盖默认路径），继续禁止写入引擎目录。
   - 未显式指定 `--data-dir` / `XHS_CHECK_HOME` 时，若检测到旧环境变量 `OIL_PUBLISH_CHECK_HOME`，或默认目录尚不存在/为空目录且检测到旧 `~/.xhs-check`，`setup.py doctor` 与 `preflight_check.py`（JSON 与 Markdown）输出非阻塞的迁移/复用提示（`legacy_data_dir_notice`）。
4. **既有单测适配**（`tests/test_preflight.py`）：
   - 更新 `test_data_home_env_ignores_legacy_and_uses_new_name` 期望新默认目录 `~/.content-creator/xhs-check`，并校验旧环境变量 `OIL_PUBLISH_CHECK_HOME` 不再覆盖默认目录。
   - 依赖 `SKILL.md` / `references/` 文档文件的断言已随文档补齐生效运行（不再跳过）。
   - 新增 `tests/test_carousel_and_env.py` 覆盖多图批检、互斥校验、跨通道规则、桌面边缘非侵入标注、非 macOS 降级、默认数据目录提示及 4 个入口的 `uv run --script` 运行。
5. **规则包匹配与白名单微调**（`rules/rules.json`、`scripts/opc_core.py`）：
   - 保持 29 条规则结构与 6 条反过度敏感白名单不变。
   - 调整 `HB-XHS-SCREEN-OFFSITE-PRODUCT` 的 `domain`：扩充常见电商后缀（`.shop`、`.store`、`.online`、`.vip`、`.mall`、`.buy`、`.sale`、`.market`、`.biz`、`.club`、`.pro`、`.top`），并将路径匹配收紧为 `(?:/[a-z0-9._~%!$&'*+=@/?#-]*)?`，以在中文标点及非 URL 字符处正确切分网址。
   - 从 `HB-XHS-SCREEN-OFFSITE-PRODUCT.signal_groups.offer` 拆分出 `direct_offer`（`one-time purchase`、`view pricing`、`查看定价`、立即购买/马上购买/购买授权/立即订阅/`buy now`/`purchase now`/`subscribe now`），并在 `opc_core.eval_screen_product` 中使其不受 `workspace` 上下文豁免。
   - 在 `WL-DEV-URLS` 白名单补齐 `npmjs.com` 与 `npmjs.org` 官方域名。
