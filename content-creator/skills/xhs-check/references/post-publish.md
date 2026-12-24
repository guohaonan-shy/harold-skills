# 发后流程：静默限流诊断、数据登记与个人基线校准

仅在笔记**已发布**后需要排查异常低播/疑似静默限流、登记三轴表现数据或校准个人基线时加载本文件。所有脚本一律通过 `uv run --script` 运行，数据只写入个人数据目录 `~/.content-creator/xhs-check/`（支持 `--data-dir` 与 `XHS_CHECK_HOME` 覆盖），不改写插件目录。

## 1. 静默限流诊断（`diagnose_throttle.py`）

无违规通知 ≠ 没被降权或正常推荐。发后播放明显低于过往同龄正常基线时，运行：

```bash
# 使用手动同龄正常播放列表（推荐）
uv run --script ${SKILL_DIR}/scripts/diagnose_throttle.py \
  --views <当前观看数> \
  --elapsed-hours <已发布小时数> \
  --history-views 900,1000,1100 \
  --under-100 \
  --format json
```

常用可选参数：
- `--elapsed-minutes <分钟>`：与 `--elapsed-hours` 互斥，用于刚发不久的排查。
- `--baseline-views <均值>`：与 `--history-views` 互斥，仅有过往同龄均值时使用（报告会提示样本量未知）。
- 省略 `--history-views` 与 `--baseline-views` 时，自动读取本地 `<data-dir>/cases.jsonl` 中同账号同龄快照或累计播放。
- `--violation-notice`：已收到违规通知时传入（优先按通知原文处理，不再归类为静默限流）。
- `--video <成片.mp4> --srt <字幕.srt>`：联动执行全帧 OCR 复查（`--all-frames`），把「分发判断」与「素材复查」分开输出。

判定等级：
- `normal`（退出码 `0`）：在正常范围或更高。
- `early` / `no_baseline` / `unmatched` / `low` / `suspected` / `notice`（退出码 `10`；若联动复查命中硬拦截则为 `20`）。
- 诊断结论为「高度疑似静默限流」时，先复查全片/全图露出与成片原声字幕（重点看站外产品官网、常驻 Dock/任务栏、微信文件来源标签），清理并换标题、封面后可当天重发验证。经验阈值仅供排查，播放量本身无法证明平台处罚。

## 2. 登记发后数据（`record_outcome.py add`）

按 `--id` 幂等合并更新，旧状态自动记入 `history`，未传字段不会被清空；审核、分发（`followers_only` / `low_exposure` / `normal` / `unknown`）和内容表现三轴互不推导：

```bash
uv run --script ${SKILL_DIR}/scripts/record_outcome.py add \
  --id "<事件ID>" \
  --topic "<独立选题key>" \
  --platform xhs \
  --title "<标题>" \
  --published-at "2026-12-20T18:00+08:00" \
  --distribution <normal|followers_only|low_exposure|unknown> \
  --views 1200 \
  --impressions 8500 \
  --ctr 0.08 \
  --avg-watch-sec 22 \
  --likes 45 --collects 30 --comments 8 \
  --receipt-verified
```

可选常用字段：
- `--srt <字幕.srt>` / `--ocr-json <已存OCR.json>` / `--cover <封面.png>`：关联语料指纹（封面仅存 SHA-256 指纹，不复制私有原图路径）。
- `--preflight-json <预检输出.json>`：把发前动态度与同源测量回填到 `features`。
- `--traffic-sources recommend=0.6,search=0.1,following=0.2,profile=0.05,nearby=0,other=0.05`：记录观看来源。
- `--snapshot '{"at":"2026-12-20T20:00+08:00","views":228}'`：追加多时点快照（按 `at` 去重）。
- `--retention-curve 0=1,1=0.8,5=0.3` 与 `--retention-peer-5s 0.46`：记录 0–7 秒留存曲线。
- `--op-type rename_title --op-at <时间> --op-from "<旧>" --op-to "<新>"`：记录发后操作日志。

批量导入后台导出快照：

```bash
uv run --script ${SKILL_DIR}/scripts/record_outcome.py import-snapshot \
  --file <snapshot.json> --platform xhs --dry-run
```

按笔记 ID 优先匹配并更新三轴数据；仅标题相同且存在歧义的条目会标为待核，不静默覆盖。

## 3. 个人基线校准（`record_outcome.py recalibrate`）

按平台、独立选题（`topic_key`）与通道覆盖重算每条规则的命中率与置信区间，输出报告到 `<data-dir>/calibration/latest.md` 与 `latest.json`：

```bash
uv run --script ${SKILL_DIR}/scripts/record_outcome.py recalibrate \
  --platform xhs --apply-metrics
```

校准纪律：
- **独立选题门槛**：同一选题的多个版本、拆条、重发只算 1 个独立证据。置信度上限仍按独立异常选题数校准，权威标尺与证据分级见 [principles.md](principles.md) 第 1 节与 [semantic-review-rubric.md](semantic-review-rubric.md) 第 4 节；独立异常选题不足 3 题或缺乏正常对照时冻结的是**规则升级建议**（`证据不足 / 保持`）。
- **单向保护**：`hard_block` 与带 `lock=true` 的规则只回写统计，不自动改状态。
- **只写个人数据目录**：`recalibrate` 结果保存在 `<data-dir>/calibration/`，不会改动插件内置 `rules/rules.json`。

## 4. 本地脱敏线索记录（可选）

若在个人长期复盘中总结出新规律，可用 `record_outcome.py propose-rule` 在本地 `<data-dir>/proposals/` 生成经过脱敏检查的规则草稿（自动拦截本地路径、隐私标题、笔记 ID 与长原文片段），仅供本地存档参考。
