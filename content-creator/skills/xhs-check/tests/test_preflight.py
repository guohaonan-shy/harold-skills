#!/usr/bin/env python3
"""xhs-check 回归测试（标准库 unittest，不跑真实 OCR，只用合成样本）。

故障注入：OPC_TEST_RULES=<改坏的 rules.json> 时用该规则库跑，对应测试应失败。
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from datetime import datetime, timedelta
from pathlib import Path

SKILL = Path(__file__).resolve().parent.parent
HERE = SKILL / "scripts"
RULES = os.environ.get("OPC_TEST_RULES") or str(SKILL / "rules" / "rules.json")
PY = sys.executable
sys.path.insert(0, str(HERE))
import record_outcome as ro
import preflight_check as preflight
import opc_core as core  # noqa: E402

CST = core.CST
PROFILE = {"own_brands": ["acme ?n[o0]tes"], "own_domains": ["acme-notes\\.dev"],
           "paid_tiers": ["pro ?会员", "开通 ?pro", "\\+ ?pro"], "brand_blocked_platforms": ["bilibili"],
           "status_thresholds": {"viral": 10000, "normal": 2000}}


def srt(lines, path):
    out = []
    for i, t in enumerate(lines):
        out.append(f"{i + 1}\n00:00:{i * 3:02d},000 --> 00:00:{i * 3 + 3:02d},000\n{t}\n")
    Path(path).write_text("\n".join(out), encoding="utf-8")
    return path


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="opc-test-"))
        self.cases = self.tmp / "data" / "cases.jsonl"
        self.cases.parent.mkdir()
        self.cases.write_text("", encoding="utf-8")
        (self.cases.parent / "profile.json").write_text(json.dumps(PROFILE), encoding="utf-8")

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def check(self, *args, cases=None):
        cases_path = cases or self.cases
        p = subprocess.run([PY, str(HERE / "preflight_check.py"), "--rules", RULES,
                            "--data-dir", str(cases_path.parent), "--cases", str(cases_path),
                            "--format", "json", *args], capture_output=True, text=True)
        r = json.loads(p.stdout) if p.stdout.strip().startswith("{") else None
        return p.returncode, r

    @staticmethod
    def ids(r, key="findings"):
        return {f["rule_id"] for f in r[key]}


class TestAICompetitor(Base):
    rule_id = "CW-XHS-AI-COMPETITOR-UNREPORTED"

    def test_five_channels_and_modes(self):
        for channel, name in (("title", "豆包工作"), ("desc", "千问"), ("tags", "#Code Buddy"),
                              ("subtitle", "WorkBuddy"), ("ocr", "Qoder")):
            args = ["--" + channel, name]
            if channel == "subtitle":
                args = ["--srt", str(srt(["开场", name], self.tmp / "sample.srt"))]
            elif channel == "ocr":
                path = self.tmp / "screen.json"
                path.write_text(json.dumps([{"t": 3, "lines": [[name, [0, 0, .2, .1]]]}]), encoding="utf-8")
                args = ["--ocr-json", str(path)]
            for mode, expected in (("organic", 10), ("unreported", 20), ("pugongying", 0)):
                with self.subTest(channel=channel, mode=mode):
                    code, result = self.check(*args, "--commercial-mode", mode)
                    self.assertEqual(code, expected)
                    if mode == "pugongying":
                        self.assertNotIn(self.rule_id, self.ids(result))
                        continue
                    self.assertIn(self.rule_id, self.ids(result))
                    f = next(f for f in result["findings"] if f["rule_id"] == self.rule_id)
                    self.assertEqual((f["layer"], f["provenance"], f["evidence_level"]),
                                     ("context_warn", "internal_convention", "作者声明的提醒策略"))
                    self.assertEqual(f["samples"][0]["scope"], channel)
                    if channel in ("subtitle", "ocr"):
                        self.assertEqual(f["samples"][0]["time_s"], 3)
                    for word in ("蒲公英", "非合作", "遮盖"):
                        self.assertIn(word, f["action_hint"])

    def test_organic_names_in_title_subtitle_and_screen(self):
        rules = core.load_rules(RULES, PROFILE)
        for name in ("豆包", "豆包工作", "豆 包 办 公", "豆包工作台", "豆包爱学", "Doubao", "通 义 千 问",
                     "千问", "腾讯元宝", "WorkBuddy", "WORK Buddy", "CodeBuddy", "code buddy", "AI Buddy",
                     "DevBuddy", "办公 Buddy", "Buddy 插件", "Qoder", "qO der"):
            for key, value in (("title", name), ("cues", [(0, 3, name)]),
                               ("ocr", [{"t": 1, "lines": [[name, [0, 0, .2, .1]]]}])):
                with self.subTest(name=name, key=key):
                    findings = core.evaluate(rules, core.Doc(**{key: value}), {})
                    self.assertIn(self.rule_id, {f["rule_id"] for f in findings})

    def test_ordinary_words_and_other_platforms(self):
        for title in ("my buddy, hey buddy, study buddy", "Claude GPT Gemini Qwen", "NetworkBuddy Qoderly 元宝"):
            code, result = self.check("--title", title)
            self.assertEqual(code, 0)
            self.assertNotIn(self.rule_id, self.ids(result))
        _, result = self.check("--platform", "douyin", "--title", "豆包工作 WorkBuddy 千问 Qoder")
        self.assertNotIn(self.rule_id, self.ids(result))


class TestScreenAIVendor(Base):
    rule_id = "CW-XHS-SCREEN-AI-VENDOR-UNREPORTED"

    def test_screen_ocr_vendors_and_commercial_modes(self):
        samples = (
            "阿里云百炼 CosyVoice v3.5 Plus",
            "百炼语音接口",
            "cosyvoice-v3.5-plus",
            "火山引擎 seed-icl-2.0",
            "MiniMax speech-2.8-hd",
            "HeyGen heygen-avatar-6-turbo",
            "Kling 4.0 (kling-4.0-cn)",
            "HappyWan (happywan-cn)",
            "Renoise MCP Connection",
            "Seedance 2.5 (seedance-2.5-cn)",
            "按官方定价 $0.10/秒",
            "实扣$0.70，同条实扣$0.35",
            "标准充值包 $20/1,000 credits",
            "约 $4.83/分钟",
        )
        for text in samples:
            path = self.tmp / "vendor_ocr.json"
            path.write_text(json.dumps([{"t": 9, "lines": [[text, [0.25, 0.4, 0.4, 0.03]]]}], ensure_ascii=False), encoding="utf-8")
            for mode, expected in (("organic", 10), ("unreported", 20), ("pugongying", 0)):
                with self.subTest(text=text, mode=mode):
                    code, result = self.check("--ocr-json", str(path), "--commercial-mode", mode)
                    self.assertEqual(code, expected)
                    if mode == "pugongying":
                        self.assertNotIn(self.rule_id, self.ids(result))
                        continue
                    self.assertIn(self.rule_id, self.ids(result))
                    f = next(f for f in result["findings"] if f["rule_id"] == self.rule_id)
                    self.assertEqual((f["layer"], f["provenance"], f["evidence_level"]),
                                     ("context_warn", "internal_convention", "作者声明的提醒策略"))
                    self.assertEqual(f["samples"][0]["scope"], "ocr")
                    self.assertEqual(f["samples"][0]["time_s"], 9)

    def test_text_channels_whitelisted_and_non_false_positives(self):
        # 标题、正文、口播提及这些模型名不触发画面 OCR 规则，也不破坏模型名白名单。
        s = srt(["今天对比 MiniMax 和 Kling", "再看 HeyGen、CosyVoice 和 Seedance"], self.tmp / "vendor.srt")
        code, result = self.check("--title", "MiniMax vs Kling vs HeyGen 语音视频对比", "--desc", "阿里云百炼 CosyVoice", "--srt", str(s))
        self.assertEqual(code, 0)
        self.assertNotIn(self.rule_id, self.ids(result))
        self.assertIn("WL-MODEL-NAMES", self.ids(result, "whitelisted"))

        # 普通词、成语「千锤百炼」、白名单大模型及其他平台不触发。
        clean_ocr = self.tmp / "clean_ocr.json"
        clean_ocr.write_text(json.dumps([
            {"t": 3, "lines": [["千锤百炼打磨作品", [0.2, 0.3, 0.4, 0.03]], ["Claude GPT Gemini", [0.2, 0.4, 0.4, 0.03]]]},
        ], ensure_ascii=False), encoding="utf-8")
        code, result = self.check("--ocr-json", str(clean_ocr))
        self.assertEqual(code, 0)
        self.assertNotIn(self.rule_id, self.ids(result))

        vendor_ocr = self.tmp / "douyin_ocr.json"
        vendor_ocr.write_text(json.dumps([{"t": 3, "lines": [["HeyGen MiniMax 阿里云百炼", [0.2, 0.3, 0.4, 0.03]]]}], ensure_ascii=False), encoding="utf-8")
        _, douyin_res = self.check("--platform", "douyin", "--ocr-json", str(vendor_ocr))
        self.assertNotIn(self.rule_id, self.ids(douyin_res))

    def test_own_site_topbar_and_pro_badge_not_forced_redaction(self):
        frames = [
            {"t": i * 3.0, "lines": [
                ["acme-notes.dev/articles/demo", [0.05, 0.02, 0.3, 0.02]],
                ["Pro 专享 · 已解锁", [0.72, 0.06, 0.14, 0.02]],
                ["+ Pro 会员", [0.88, 0.06, 0.08, 0.02]],
                ["正文只讲动作幅度与帧率补帧方法", [0.2, 0.4, 0.6, 0.03]],
            ]}
            for i in range(6)
        ]
        oj = self.tmp / "topbar.json"
        oj.write_text(json.dumps(frames, ensure_ascii=False), encoding="utf-8")
        code, result = self.check("--ocr-json", str(oj), "--title", "数字人动作与补帧技巧")
        self.assertEqual(code, 0)
        self.assertNotIn(self.rule_id, self.ids(result))
        self.assertIn("WL-OWN-SITE-TOPBAR", self.ids(result, "whitelisted"))


class TestDesktopScreen(Base):
    edge = "CW-XHS-DESKTOP-EDGE"
    source = "CW-XHS-FILE-SOURCE"

    @staticmethod
    def icons(side, mono=False):
        size = core.desktop_edges.SIZE
        rgb = bytearray(3 * size * size)
        for i in range(9):
            for x in range(6, 14):
                for y in range(60 + i * 20, 70 + i * 20):
                    index = y * size + x if side == "left" else (size - 1 - x) * size + y
                    rgb[3 * index + (0 if mono else i % 3)] = 255
        return core.desktop_edges.edge_candidates(bytes(rgb))

    def scan(self, frames, *args):
        path = self.tmp / "screen.json"
        path.write_text(json.dumps(frames), encoding="utf-8")
        return self.check("--ocr-json", str(path), *args)

    def test_persistent_edges(self):
        for side in ("left", "bottom"):
            icons = self.icons(side)
            frames = [dict(t=t, lines=[], edge_candidates=icons) for t in range(0, 15, 3)]
            code, result = self.scan(frames, "--commercial-mode", "pugongying")
            self.assertEqual(code, 10)
            hit = next(f for f in result["findings"] if f["rule_id"] == self.edge)
            self.assertEqual(hit["metrics"][side]["times_s"], [0, 3, 6, 9, 12])
            self.assertEqual(hit["provenance"], "platform_policy")
            self.assertIn("自动隐藏", preflight.to_md(result))
            self.assertNotIn(self.edge, self.ids(self.scan(frames, "--platform", "douyin")[1]))

    def test_transient_or_plain_toolbar(self):
        self.assertFalse(self.icons("left", mono=True))
        icons = self.icons("bottom")
        for n, total in ((2, 5), (3, 12)):
            frames = [dict(t=i*3, lines=[], edge_candidates=icons if i < n else {}) for i in range(total)]
            self.assertEqual(self.scan(frames)[0], 0)

    def test_source_positions_and_segments(self):
        box = [.4, .3, .09, .03]
        rows = [(1.25, "• 微 信 文件"), (2, "微信文件"), (3, "普通讨论"),
                (4, "微信文件"), (5, "飞书文件"), (6, "企业微信", "最近打开")]
        frames = [dict(t=t, lines=[[x, box] for x in texts]) for t, *texts in rows]
        frames[0]["regular"] = False
        frames.append(dict(t=12, lines=[["企业微信", [.01, .4, .07, .02]]]))
        code, result = self.scan(frames)
        self.assertEqual(code, 10)
        hit = next(f for f in result["findings"] if f["rule_id"] == self.source)
        self.assertEqual(hit["metrics"]["ocr_segments_s"], [[1.25, 2], [4, 4], [5, 5], [6, 6], [12, 12]])
        self.assertEqual(hit["samples"][0]["time_s"], 1.25)
        self.assertIn("00:01.250–00:02", preflight.to_md(result))
        self.assertIn("00:12", preflight.to_md(result))
        self.assertNotIn(self.source, self.ids(self.scan(frames, "--platform", "bilibili")[1]))

    def test_discussion_and_non_video_channels(self):
        box = [.4, .4, .1, .03]
        frames = [dict(t=1, lines=[[s, box] for s in ["今天讨论微信文件管理", "企业微信", "飞书"]]),
                  dict(t=2, lines=[["企业微信", [.45, .93, .1, .03]]]),
                  dict(t=3, lines=[["微信文件", box]], error="failed")]
        cover = self.tmp / "cover.json"
        cover.write_text(json.dumps([dict(t=0, lines=[["飞书文件", box]])]))
        code, result = self.scan(frames, "--cover-json", str(cover), "--title", "微信文件",
                                 "--srt", str(srt(["微信文件", "企业微信"], self.tmp / "demo.srt")))
        self.assertNotIn(self.source, self.ids(result))
        self.assertIn(self.edge, {u["rule_id"] for u in result["unchecked"]})
        self.assertIn("全片排查", preflight.to_md(result))


class TestScreenProduct(Base):
    rule_id = "HB-XHS-SCREEN-OFFSITE-PRODUCT"

    def scan(self, rows, platform="xhs"):
        path = self.tmp / "pages.json"
        frames = [{"t": t, "lines": [[x, [.1, .2, .4, .03]] for x in texts]}
                  for t, *texts in rows]
        path.write_text(json.dumps(frames), encoding="utf-8")
        return self.check("--platform", platform, "--ocr-json", str(path),
                          "--commercial-mode", "pugongying", "--title", "测试语音控制")

    def test_screen_product_segments(self):
        rows = [(5, "https://design.example/start", "Design Pro →"),
                (8, "design.example/start", "Design Pro →"),
                (9, "read.example", "+ Pro 会员", "PRO"),
                (10, "edit.example", "Download Editor", "$20"),
                (11, "edit.example", "普通界面"),
                (12, "edit.example", "Buy now"),
                (90, "Design Pro 配套插件 · design.example")]
        code, result = self.scan(rows)
        self.assertEqual(code, 20)
        hit = next(f for f in result["findings"] if f["rule_id"] == self.rule_id)
        self.assertEqual((hit["layer"], hit["provenance"]), ("hard_block", "platform_policy"))
        self.assertEqual(hit["metrics"]["ocr_segments_s"], [[5, 8], [9, 9], [10, 10], [12, 12], [90, 90]])
        self.assertEqual(hit["samples"][-1]["t"], "01:30")
        self.assertIn("遮罩", hit["action_hint"])
        self.assertNotIn(self.rule_id, self.ids(self.scan(rows, "douyin")[1]))

    def test_screen_product_whitelist_conflict(self):
        code, result = self.scan([(2, "acme-notes.dev", "立即购买")])
        self.assertEqual(code, 20)
        self.assertIn(self.rule_id, self.ids(result))
        self.assertTrue(result["conflicts"])

    def test_screen_product_no_cross_frame_or_normal_ui(self):
        rows = [(0, "news.example", "立即订阅", "$20"),
                (1, "docs.example", "Pricing", "Download", "$20"),
                (2, "code.example/issues/123", "Buy now"),
                (3, "assistant.example/c/123", "ChatGPT Pro →", "New chat"),
                (4, "editor.example", "Cursor Pro", "Upgrade to Pro →", "Download"),
                (5, "notes.example", "+ Pro 会员"),
                (6, "PRO", "立即购买", "Download", "$20"),
                (7, "localhost:8080", "立即购买"),
                (8, "tool.example", "新闻报道提到立即购买按钮", "不要立即购买"),
                (9, "tool.example", "Download ZIP", "README"),
                (10, "assistant.example", "ChatGPT Pro →", "New chat"),
                (11, "editor.example", "Cursor Pro →", "Source Control")]
        self.assertNotIn(self.rule_id, self.ids(self.scan(rows)[1]))

    def test_screen_product_missing_video_ocr_warns(self):
        from unittest import mock
        path = self.tmp / "clip.mp4"
        path.touch()
        out = self.tmp / "report.json"
        with mock.patch.object(core, "ocr_available", return_value=False):
            code = preflight.main(["--video", str(path), "--no-motion", "--platform", "xhs",
                                   "--data-dir", str(self.cases.parent), "--cases", str(self.cases),
                                   "--out", str(out), "--format", "json"])
        self.assertEqual(code, 10)
        self.assertIn("video_ocr", json.loads(out.read_text())["missing_channels"])


class TestPreflight(Base):
    def test_data_home_env_ignores_legacy_and_uses_new_name(self):
        keep = {k: os.environ.pop(k, None) for k in ("XHS_CHECK_HOME", "OIL_PUBLISH_CHECK_HOME")}
        try:
            default = Path.home() / ".content-creator" / "xhs-check"
            self.assertEqual(core.default_data_dir(), default)
            os.environ["OIL_PUBLISH_CHECK_HOME"] = str(self.tmp / "old")
            self.assertEqual(core.default_data_dir(), default)
            os.environ["XHS_CHECK_HOME"] = str(self.tmp / "new")
            self.assertEqual(core.default_data_dir(), self.tmp / "new")
        finally:
            for k, v in keep.items():
                os.environ.pop(k, None)
                if v is not None:
                    os.environ[k] = v


    def test_bilibili_own_brand_link_blocks(self):
        code, r = self.check("--platform", "bilibili", "--title", "AI 剪辑实测",
                             "--desc", "文字版见 https://acme-notes.dev/articles/x")
        self.assertEqual(code, 20)
        self.assertIn("HB-OWN-BRAND-BLOCKED-PLATFORM-TEXT", self.ids(r))

    def test_xhs_same_desc_not_hard_blocked_by_bili_rule(self):
        code, r = self.check("--platform", "xhs", "--title", "AI 剪辑实测", "--desc", "Acme Notes 上有文字版")
        self.assertNotIn("HB-OWN-BRAND-BLOCKED-PLATFORM-TEXT", self.ids(r))

    def test_offsite_trade_guide_blocks(self):
        s = srt(["这个模板想要的话", "大家可以加我微信领取"], self.tmp / "a.srt")
        code, r = self.check("--srt", str(s), "--title", "模板分享")
        self.assertEqual(code, 20)
        self.assertIn("HB-OFFSITE-TRADE-GUIDE", self.ids(r))

    def test_model_names_whitelisted_not_flagged(self):
        s = srt(["今天对比 Claude Opus 和 GPT", "再看看 Gemini 和 Codex 写前端代码的效果"], self.tmp / "m.srt")
        code, r = self.check("--srt", str(s), "--title", "Claude vs GPT vs Gemini 前端实测")
        self.assertEqual(code, 0)
        self.assertEqual(r["verdict"], "PASS")
        self.assertIn("WL-MODEL-NAMES", self.ids(r, "whitelisted"))

    def test_unattended_pipeline_warns(self):
        s = srt(["我搭了一个定时任务每天自主生产视频", "然后自动三端发布", "每天早上做低粉爆款调研",
                 "平台登录态每小时保活"], self.tmp / "p.srt")
        code, r = self.check("--srt", str(s), "--title", "AI 视频工作流")
        self.assertEqual(code, 10)
        self.assertIn("HR-AI-UNATTENDED-PIPELINE", self.ids(r))

    def test_own_site_topbar_ocr_whitelisted_on_xhs(self):
        frames = [{"t": i * 3.0, "lines": [["acme-notes.dev/blog/x", [0.05, 0.2, 0.3, 0.01]], ["+ 开通 Pro", [0.7, 0.21, 0.1, 0.01]],
                                           ["今天讲怎么写前端组件", [0.1, 0.5, 0.8, 0.02]]]} for i in range(20)]
        oj = self.tmp / "o.json"
        oj.write_text(json.dumps(frames, ensure_ascii=False))
        code, r = self.check("--ocr-json", str(oj), "--title", "前端组件实测")
        self.assertEqual(code, 0)
        self.assertIn("WL-OWN-SITE-TOPBAR", self.ids(r, "whitelisted"))

    def test_persistent_commerce_sidebar_warns(self):
        frames = [{"t": i * 3.0, "lines": [["四、商单取舍与创作心态", [0.03, 0.42, 0.11, 0.01]],
                                           ["正文段落讲怎么找选题，这一段很长很长很长很长很长很长很长很长", [0.35, 0.5 + (i % 5) * 0.05, 0.6, 0.02]]]}
                  for i in range(20)]
        oj = self.tmp / "s.json"
        oj.write_text(json.dumps(frames, ensure_ascii=False))
        code, r = self.check("--ocr-json", str(oj), "--title", "怎么找选题")
        self.assertIn("CW-PERSISTENT-COMMERCE-NAV", self.ids(r))
        self.assertEqual(code, 10)

    def _seed_case(self, hours_ago, s):
        cues, dur = core.parse_subtitle(s)
        doc = core.Doc("同一个视频", "", "", cues, dur)
        ref = core.save_corpus("seed", doc, self.cases.parent / "corpus")
        pub = (datetime.now(CST) - timedelta(hours=hours_ago)).isoformat(timespec="minutes")
        self.cases.write_text(json.dumps({"id": "seed", "topic_key": "seed", "platform": "xhs", "title": "同一个视频",
                                          "status": "throttled", "published_at": pub, "corpus_ref": ref},
                                         ensure_ascii=False) + "\n", encoding="utf-8")

    def test_prior_distribution_warning_is_independent_of_elapsed_time(self):
        s = srt([f"第{i}句讲 Remotion 用 React 组件写画面和逐帧渲染的原理" for i in range(15)], self.tmp / "r.srt")
        for hours in (0.5, 96):
            with self.subTest(hours=hours):
                self._seed_case(hours, s)
                code, r = self.check("--srt", str(s), "--title", "全新标题")
                self.assertEqual(code, 10)
                self.assertEqual(self.ids(r), {"CW-DERIVED-FROM-THROTTLED"})
                schema_path = SKILL / "references/preflight-result.schema.json"
                if schema_path.exists():
                    schema = json.loads(schema_path.read_text())
                    self.assertIn(r["schema_version"], schema["properties"]["schema_version"]["enum"])
                    self.assertIn(r["findings"][0]["evidence_level"],
                                  schema["$defs"]["finding"]["properties"]["evidence_level"]["enum"])

    def test_usage_error_exit_2(self):
        code, _ = self.check()
        self.assertEqual(code, 2)


class TestRepostAssets(Base):
    prior = dict(id="old", platform="xhs", published_at="2026-01-01T12:00", title="用组件实现逐帧渲染")
    target = ("--publish-at", "2026-01-01T12:30")

    def test_same_account_republish_within_hour(self):
        sub = srt(["今天用组件实现逐帧渲染，看看如何控制画面变化"], self.tmp / "demo.srt")
        doc = core.Doc(self.prior["title"], cues=core.parse_subtitle(sub)[0])
        ref = core.save_corpus("old", doc, self.cases.parent / "corpus")
        prior = dict(self.prior, account="demo", corpus_ref=ref, status="normal", topic_key="demo")
        for count in (1, 3):
            if count == 3:
                # 升级前遗留的账号配置不应重新启用时间告警。
                (self.cases.parent / "profile.json").write_text(json.dumps(dict(PROFILE, cooldown_hours=72)))
            core.save_cases([dict(prior, id=f"v{i}", published_at=f"2026-01-01T12:0{i}") for i in range(count)],
                            self.cases)
            for title in (prior["title"], "动画中的时间控制"):
                with self.subTest(count=count, title=title):
                    code, report = self.check(*self.target, "--account", "demo", "--srt", str(sub),
                                              "--title", title, "--strict")
                    self.assertEqual(code, 0)
                    self.assertEqual(report["coverage"]["history_cases"], count)
                    self.assertEqual(report["findings"], [])

    def test_draft_rechecks_never_record_attempts(self):
        before = {p.name: p.read_bytes() for p in self.cases.parent.iterdir()}
        for title in (self.prior["title"], self.prior["title"], self.prior["title"] + "！"):
            self.assertEqual(self.check("--title", title)[0], 0)
        self.assertEqual(before, {p.name: p.read_bytes() for p in self.cases.parent.iterdir()})

    def test_cover_digest_without_ocr_and_partial_update(self):
        import hashlib
        import io
        from contextlib import redirect_stdout
        from unittest.mock import patch
        image = self.tmp / "private.png"
        image.write_bytes(b"synthetic cover")
        args = ["--data-dir", str(self.cases.parent), "--cases", str(self.cases), "--rules", RULES]
        def check_cover(at):
            out = io.StringIO()
            with redirect_stdout(out):
                code = preflight.main([*args, "--publish-at", at, "--format", "json", "--cover", str(image)])
            return code, json.loads(out.getvalue())
        with patch.object(core, "ocr_available", return_value=False), redirect_stdout(io.StringIO()):
            for _ in range(2):
                self.assertEqual(check_cover(self.target[1])[0], 0)
            add = [*args, "add", "--id", "old"]
            self.assertEqual(ro.main([*add, "--published-at", self.prior["published_at"],
                                      "--title", self.prior["title"], "--cover", str(image)]), 0)
            self.assertEqual(ro.main([*add, "--views", "10"]), 0)
            row, = core.load_cases(self.cases)
            self.assertEqual(row["cover_sha256"], hashlib.sha256(image.read_bytes()).hexdigest())
            self.assertEqual(row["title"], self.prior["title"])
            self.assertEqual(row["published_at"], self.prior["published_at"])
            self.assertNotIn(image.name, self.cases.read_text())
            self.assertNotIn(str(self.tmp), self.cases.read_text())
            image = image.rename(self.tmp / "renamed.png")
            for title, data in ((self.prior["title"], b"synthetic cover"), ("动画中的时间控制", b"different")):
                image.write_bytes(data)
                out = io.StringIO()
                with redirect_stdout(out):
                    code = preflight.main([*args, *self.target, "--format", "json", "--cover", str(image),
                                           "--title", title])
                self.assertEqual(code, 0)
                self.assertEqual(json.loads(out.getvalue())["findings"], [])


class TestRecordOutcome(Base):
    def test_add_then_recalibrate_never_writes_engine(self):
        rules_before = Path(RULES).read_bytes()
        engine_before = sorted(str(x) for x in SKILL.rglob("*") if "__pycache__" not in x.parts)
        s = srt(["今天讲多 Agent 并发", "怎么写前端组件"], self.tmp / "n.srt")
        base = [PY, str(HERE / "record_outcome.py"), "--rules", RULES, "--data-dir", str(self.cases.parent)]
        p = subprocess.run(base + ["add", "--id", "t-new", "--title", "测试新片", "--views", "3000",
                                   "--srt", str(s), "--published-at", "2026-12-12T20:00+08:00"], capture_output=True, text=True)
        self.assertEqual(p.returncode, 0, p.stderr)
        p = subprocess.run(base + ["add", "--id", "t-new", "--views", "12000"], capture_output=True, text=True)
        self.assertEqual(p.returncode, 0, p.stderr)
        row = next(c for c in core.load_cases(self.cases) if c["id"] == "t-new")
        self.assertEqual((row["views"], row["status"]), (12000, "normal"))
        self.assertTrue(row["history"])
        p = subprocess.run(base + ["recalibrate", "--apply-metrics"], capture_output=True, text=True)
        self.assertEqual(p.returncode, 0, p.stderr)
        state = json.loads((self.cases.parent / "calibration" / "state.json").read_text())
        self.assertEqual(state["changelog"][-1]["by"], "recalibrate")
        self.assertTrue((self.cases.parent / "calibration" / "latest.md").exists())
        self.assertEqual(Path(RULES).read_bytes(), rules_before)
        self.assertEqual(sorted(str(x) for x in SKILL.rglob("*") if "__pycache__" not in x.parts), engine_before)
        p = subprocess.run(base + ["recalibrate", "--out-dir", str(SKILL / "rules")], capture_output=True, text=True)
        self.assertEqual(p.returncode, 2)


class TestEvidence(Base):
    def frames(self, texts, filename="frames.json"):
        f = self.tmp / filename
        f.write_text(json.dumps([{"t": i*3., "lines": [[t, [.04,.4,.17,.02]]]}
                                 for i, t in enumerate(texts)]))
        return str(f)

    def test_invitation_in_video_and_cover(self):
        for arg in ("--ocr-json", "--cover-json"):
            code, r = self.check(arg, self.frames(["邀请支持 Acme Notes 订阅"]))
            self.assertEqual(code, 20)
            item = next(f for f in r["findings"] if f["rule_id"] == "HB-OFFSITE-TRADE-GUIDE")
            self.assertEqual(item["samples"][0]["boxes"], [[.04,.4,.17,.02]])

    def test_subscription_invite_with_classifier_and_icon_noise(self):
        texts = ["如果你觉得这篇复盘对你有帮助，不妨来支持一个 Acme Notes 的订阅，里面还有更多实战干货内容",
                 "不妨来支持一个 d Acme Notes 的订阅", "不妨来支持一个©Acme N0tes的订阅", "不妨来支持一个日AcmeNotes的订阅",
                 "欢迎订阅 Acme Notes 会员"]
        for t in texts:
            code, r = self.check("--ocr-json", self.frames([t]))
            self.assertEqual(code, 20, t)
            self.assertIn("HB-OFFSITE-TRADE-GUIDE", self.ids(r), t)
        # OCR 把一句拆成上下两行时也要命中
        f = self.tmp / "split.json"
        f.write_text(json.dumps([{"t": 1891.0, "lines": [["不妨来支持一个", [.1, .40, .3, .03]],
                                                        ["Acme Notes 的订阅", [.1, .44, .3, .03]]]}]))
        self.assertEqual(self.check("--ocr-json", str(f))[0], 20)
        for t in ("这是一篇付费订阅文章", "这是一篇订阅付费文章", "Pro 会员", "不要订阅", "别加我微信",
                  "千万别再加我微信", "这个工具支持会员订阅", "系统不支持订阅"):
            code, r = self.check("--desc", t)
            self.assertNotIn("HB-OFFSITE-TRADE-GUIDE", self.ids(r), t)

    def test_negative_and_neutral(self):
        for t in ("不要加我微信", "禁止引导站外交易", "请勿扫码购买", "系统不支持订阅", "我做了付费产品"):
            code, result = self.check("--desc", t)
            self.assertNotEqual(code, 20, t)
        self.assertEqual(self.check("--desc", "不要加我微信，但是请扫码购买")[0], 20)

    def test_adjacent_preserves_both_coordinates(self):
        s = srt(["扫码", "购买"], self.tmp/"c.srt")
        code, r = self.check("--srt", str(s), "--export-review-pack", str(self.tmp/"pack"))
        self.assertEqual(code, 20)
        self.assertEqual(r["findings"][0]["samples"][0]["cue_ranges"], [[0,3],[3,6]])
        pack = json.loads((self.tmp/"pack/context.json").read_text())
        self.assertEqual(pack["windows_s"], [[0,6]])
        self.assertNotIn("verdict", pack)
        srt(["不要扫码", "购买"], s)
        self.assertNotEqual(self.check("--srt", str(s))[0], 20)

    def test_ui_exemption_does_not_override_payment(self):
        for text in ("在我的个人站点完成付款就能查看付费章节", "现在扫码购买付费课程", "完成支付即可解锁会员付费功能"):
            code, r = self.check("--ocr-json", self.frames([text]))
            self.assertIn(code, (10, 20))
            self.assertNotIn("WL-PAID-PRO-INCOME-SCREEN", self.ids(r, "whitelisted"))
            self.assertIn("WL-PAID-PRO-INCOME-SCREEN", self.ids(r, "conflicts"))
            self.assertTrue(r["review_required"])
        code, r = self.check("--ocr-json", self.frames(["我的商业化收入"]))
        self.assertEqual(code, 0)
        self.assertIn("WL-PAID-PRO-INCOME-SCREEN", self.ids(r, "whitelisted"))

    def test_same_location_is_not_same_phrase(self):
        for k in (1, 4):
            code, r = self.check("--ocr-json", self.frames(["前言"]*(10-k) + ["商单取舍"]*k))
            self.assertEqual(code, 0 if k == 1 else 10)
            if k == 4:
                item = r["findings"][0]["metrics"]["items"][0]
                self.assertEqual((item["frames"],item["ratio"],item["estimated_s"]), (4,.4,12))

    def test_bucket_boundaries_and_distinct_locations(self):
        data = [{"t":i*2, "lines":[["变现案例分析", [.044 if i%2 else .046,.2,.1,.01]],
                                    ["变现案例分析", [.046,.2,.1,.01]],
                                    ["变现案例分析", [.046,.6,.1,.01]]]} for i in range(10)]
        items = core.persistent_texts(data, .9)
        self.assertEqual([(x["frames"], x["estimated_s"]) for x in items], [(10,20),(10,20)])

    def test_local_pipeline_strict(self):
        items = ["每天自主生产", "自动分发", "低粉爆款调研"]
        s = srt(items, self.tmp/"p.srt")
        code, r = self.check("--strict", "--srt", str(s))
        self.assertEqual(code, 10)
        self.assertTrue(r["findings"][0]["provisional"])
        self.assertIn("暂定高风险", preflight.to_md(r))
        self.assertNotIn("HR-AI-", preflight.to_md(r))
        s.write_text(s.read_text().replace("00:00:06,000 --> 00:00:09", "00:02:06,000 --> 00:02:09"))
        self.assertNotIn("HR-AI-UNATTENDED-PIPELINE", self.ids(self.check("--srt",str(s))[1]))
        for t in ("不要做营销号，禁止无人值守、自动分发、养号", "开会定时任务，不支持自动分发，数据回收站"):
            self.assertNotIn("HR-AI-UNATTENDED-PIPELINE", self.ids(self.check("--title",t)[1]))

    def test_opening_balanced(self):
        rules = core.load_rules(RULES)
        d = core.Doc(cues=[[0, 3, "做视频 做视频 做视频 做视频"]])
        self.assertEqual(core.family_density(d, rules["families"], "ops", 0, 30), 0)
        d.ocr = [{"t": i, "lines": [["运营涨粉爆款", [.3,.3,.6,.1]]]} for i in range(15)]
        rule = next(r for r in rules["rules"] if r["detector"] == "opening")
        self.assertIsNone(core.eval_opening(rule, d, rules))
        d.cues = [[0, 3, "粉丝流量"]]
        self.assertEqual(core.eval_opening(rule, d, rules)["metrics"]["ops_hits"], 4)
        d.ocr[0]["lines"].append(["代码开发", [.3,.3,.6,.1]])
        self.assertIsNone(core.eval_opening(rule, d, rules))

    def test_cover_only_real_cli_path(self):
        import io
        from contextlib import redirect_stdout
        from unittest.mock import patch
        image = self.tmp/"cover.png"
        image.touch()
        data = [{"t":0., "lines":[["开通 Pro", [.3,.3,.2,.1]]], "confidence":[.82]}]
        buf = io.StringIO()
        with patch.object(core,"ocr_image",return_value=data), redirect_stdout(buf):
            code = preflight.main(["--cover",str(image),"--platform","bilibili","--rules",RULES,
                                   "--format","json","--data-dir",str(self.cases.parent),"--cases",str(self.cases)])
        r = json.loads(buf.getvalue())
        self.assertEqual((code,r["mode"],r["missing_channels"]), (10,"partial",["video_ocr"]))
        self.assertIn("CW-OWN-BRAND-BLOCKED-PLATFORM-SCREEN",self.ids(r))
        self.assertEqual(r["ocr_metadata"]["cover"]["confidence_min"], .82)

    def test_frame_error_and_dense_edges(self):
        frames = [{"t": 0, "lines": [], "error": "decode failed"}, {"t": 3., "lines": []}]
        f = self.tmp/"bad.json"
        f.write_text(json.dumps(frames))
        code, r = self.check("--ocr-json",str(f))
        self.assertEqual(code,10)
        self.assertEqual(r["ocr_metadata"]["video"]["errors"][0]["error"], "decode failed")
        frames.extend({"t":i/2,"regular":False,"lines":[["商单取舍", [.01,.4,.1,.01]]]} for i in range(1,6))
        frames.append({"t":3.5,"regular":False,"lines":[["扫码购买", [.01,.4,.1,.01]]]})
        f.write_text(json.dumps(frames))
        code, r = self.check("--ocr-json",str(f))
        self.assertEqual(code,20)
        self.assertNotIn("CW-PERSISTENT-COMMERCE-NAV", self.ids(r))

    def test_history_strict_platform_account_result(self):
        s = srt(["本片是原创测试内容写代码"], self.tmp/"h.srt")
        d = core.Doc("同一个标题",cues=core.parse_subtitle(s)[0])
        ref = core.save_corpus("same",d,self.cases.parent/"corpus")
        base = dict(platform="xhs", account="a",status="throttled", title=d.title, corpus_ref=ref)
        rows = [dict(base,id=f"v{i}",published_at=f"2026-12-12T{h}:00+08:00") for i,h in enumerate([17,18,19,20,21])]
        rows.extend([dict(rows[0],id="foreign",platform="douyin"),dict(rows[0],id="other",account="b")])
        core.save_cases(rows,self.cases)
        args = ("--srt",str(s),"--title",d.title,"--account","a","--publish-at","2026-12-12T17:00+08:00")
        self.assertEqual(self.check(*args)[0],0)
        rows.append(dict(rows[0],id="prior",published_at="2026-12-12T16:00+08:00",outcome_at="2026-12-12T17:01+08:00"))
        core.save_cases(rows,self.cases)
        code, r = self.check(*args)
        self.assertEqual(code, 0)
        rows[-1]["outcome_at"] = "2026-12-12T16:59+08:00"
        core.save_cases(rows, self.cases)
        code, r = self.check(*args)
        self.assertEqual(code, 10)
        self.assertEqual(self.ids(r), {"CW-DERIVED-FROM-THROTTLED"})
        self.assertEqual(r["findings"][0]["layer"],"context_warn")
        self.assertEqual(r["findings"][0]["metrics"]["matches"],1)


class TestV021(Base):
    """双向同源、流程守卫、只记录的动态测量与无损局部更新。"""

    def corpus_case(self, cid, lines, **kw):
        cues = [[i * 3.0, i * 3.0 + 3, t] for i, t in enumerate(lines)]
        ref = core.save_corpus(cid, core.Doc(kw.pop("title", cid), cues=cues), self.cases.parent / "corpus")
        return dict(id=cid, topic_key=cid, platform="xhs", account="default", title=cid, corpus_ref=ref, **kw)

    def test_bidirectional_overlap_separates_trimmed_and_kept(self):
        body = [f"第{i}段讲自媒体选题、复盘和商单取舍的具体做法编号{i}" for i in range(40)]
        parent = core.Doc(cues=[[i * 3.0, i * 3.0 + 3, t] for i, t in enumerate(body)])
        trimmed = core.Doc(cues=[[i * 3.0, i * 3.0 + 3, t] for i, t in enumerate(body[3:23])])
        kept_lines = body[:30] + body[32:]
        kept = core.Doc(cues=[[i * 3.0, i * 3.0 + 3, t] for i, t in enumerate(kept_lines)])
        o_t, ob = core.source_overlap(trimmed, parent), core.source_overlap(kept, parent)
        self.assertGreaterEqual(o_t["child_in_parent"], .95)
        self.assertGreaterEqual(ob["child_in_parent"], .95)
        self.assertLess(o_t["parent_coverage"], .6)
        self.assertGreater(ob["parent_coverage"], .9)
        self.assertEqual(o_t["opening_same_s"], 0)
        self.assertAlmostEqual(ob["opening_same_s"], 90.0, delta=1)
        self.assertIn("jaccard", ob)

    def test_derived_no_ops_guard(self):
        lines = [f"第{i}句讲 Remotion 用 React 组件写画面和逐帧渲染的原理" for i in range(15)]
        self.cases.write_text(json.dumps(self.corpus_case("mother", lines, status="throttled",
                              published_at="2026-12-01T10:00+08:00"), ensure_ascii=False) + "\n")
        s = srt(lines[:10], self.tmp / "d.srt")
        code, r = self.check("--srt", str(s), "--derived-from", "mother", "--no-ops")
        self.assertEqual(code, 10)
        self.assertTrue(r["ops_skipped_for_derived"])
        self.assertIn("--no-ops", r["ops_skipped_warning"])
        self.assertEqual(r["features"]["source_overlap"]["parent_id"], "mother")
        self.assertEqual(r["features"]["source_overlap"]["opening_same_s"], 30.0)
        md = subprocess.run([PY, str(HERE / "preflight_check.py"), "--rules", RULES,
                             "--data-dir", str(self.cases.parent), "--cases", str(self.cases),
                             "--srt", str(s), "--derived-from", "mother", "--no-ops"], capture_output=True, text=True).stdout
        self.assertIn("ops_skipped_for_derived=true", md.split("\n## ")[0])
        # 历史自动识别异常母片同样触发守卫；无母片时不触发
        code, r = self.check("--srt", str(s), "--no-ops")
        self.assertTrue(r["ops_skipped_for_derived"])
        code, r = self.check("--srt", str(srt(["全新内容讲别的事情"], self.tmp / "n.srt")), "--no-ops")
        self.assertFalse(r["ops_skipped_for_derived"])
        self.assertEqual(code, 0)
        self.assertEqual(self.check("--srt", str(s), "--derived-from", "missing")[0], 2)

    def make_video(self, name, filt):
        out = self.tmp / name
        p = subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", filt, "-t", "20", "-g", "10",
                            "-pix_fmt", "yuv420p", "-c:v", "libx264", "-preset", "ultrafast", str(out)], capture_output=True)
        if p.returncode:
            self.skipTest("本机 ffmpeg 无法合成测试视频")
        return out

    def test_visual_motion_records_only(self):
        if not shutil.which("ffmpeg"):
            self.skipTest("无 ffmpeg")
        still = self.make_video("still.mp4", "color=c=0xf2e6cc:s=320x240:r=10")
        moving = self.make_video("moving.mp4", "testsrc2=s=320x240:r=10")
        ms, mm = core.visual_motion(still), core.visual_motion(moving)
        self.assertEqual(ms["static_ratio"], 1.0)
        self.assertFalse(ms["first5s_has_motion"])
        self.assertGreaterEqual(ms["max_static_span_s"], 15)
        self.assertLess(mm["static_ratio"], .2)
        self.assertTrue(mm["first5s_has_motion"])
        self.assertGreater(mm["first5s_motion"], ms["first5s_motion"])
        self.assertLess(ms["elapsed_s"] + mm["elapsed_s"], 10)
        # 静止整片在 CLI 里只记录，不产生任何告警（无 OCR，用 --ocr-json 跳过真实 OCR 不适用，这里直接测引擎结论）
        d = core.Doc(title="动态测试")
        d.motion = ms
        rules = core.load_rules(RULES)
        self.assertEqual(core.evaluate(rules, d, {"cases": []}), [])
        self.assertFalse(any("motion" in json.dumps(r, ensure_ascii=False) for r in rules["rules"]))
        series = core.motion_from_series([1] * 10, [0, 0, 0, 9, 9, 0, 0, 0, 0, 0])
        self.assertEqual((series["static_ratio"], series["max_static_span_s"]), (.8, 5))

    def test_preflight_cli_motion_never_warns(self):
        if not shutil.which("ffmpeg"):
            self.skipTest("无 ffmpeg")
        from unittest import mock
        still = self.make_video("still2.mp4", "color=c=0xf2e6cc:s=320x240:r=10")
        fake = [{"t": i * 3.0, "regular": True, "weight_s": 3.0, "confidence": [.9],
                 "lines": [["今天讲前端组件写法", [.1, .5, .8, .02]]]} for i in range(7)]

        def ocr(video, interval, meta=None, dense_edges=True, all_frames=False):
            self.assertFalse(all_frames)
            meta.update(duration_s=20.0)
            return fake
        out = self.tmp / "pre.json"
        with mock.patch.object(core, "ocr_video", ocr):
            code = preflight.main(["--rules", RULES, "--data-dir", str(self.cases.parent), "--cases", str(self.cases),
                                   "--video", str(still),
                                   "--title", "前端组件实测", "--content-type", "ai_demo", "--format", "json", "--out", str(out)])
        r = json.loads(out.read_text())
        self.assertEqual((code, r["verdict"]), (0, "PASS"))
        self.assertEqual(r["features"]["visual_motion"]["static_ratio"], 1.0)
        self.assertFalse(r["features"]["visual_motion"]["first5s_has_motion"])
        self.assertEqual(r["features"]["content_type"], "ai_demo")
        self.assertIsNone(r["features"]["source_overlap"])
        self.assertFalse(r["ops_skipped_for_derived"])
        self.assertIn("visual_motion_s", r["timings"])

    def test_partial_updates_are_lossless(self):
        s = srt(["测试字幕原文保留"], self.tmp / "a.srt")
        rec = lambda *x: subprocess.run([PY, str(HERE / "record_outcome.py"),
                                          "--data-dir", str(self.cases.parent), "--cases", str(self.cases),
                                          "--rules", RULES, "add", "--id", "e", *x], capture_output=True, text=True)
        self.assertEqual(rec("--title", "原标题", "--srt", str(s), "--published-at", "2026-12-13T16:26+08:00",
                             "--distribution", "unknown", "--views", "100").returncode, 0)
        pre = self.tmp / "pre.json"
        pre.write_text(json.dumps({"features": {"visual_motion": {"static_ratio": .63, "first5s_motion": .4},
                                                "source_overlap": {"parent_coverage": .95, "opening_same_s": 156.5}}}))
        steps = [["--content-type", "personal_review", "--preflight-json", str(pre)],
                 ["--traffic-sources", "recommend=60%,search=0.1"],
                 ["--traffic-sources", "following=0.25"],
                 ["--snapshot", '{"at":"2026-12-13T16:41+08:00","views":156}'],
                 ["--snapshot", '{"at":"2026-12-13T18:31+08:00","views":272,"non_follower_ratio_views":"40%"}'],
                 ["--retention-curve", "0=1,1=0.8,5=0.3,7=0.25", "--retention-peer-5s", "46%"],
                 ["--non-follower-ratio-impressions", "0.3"],
                 ["--op-type", "rename_title", "--op-at", "2026-12-13T18:26+08:00", "--op-from", "原标题", "--op-to", "新标题"],
                 ["--op-type", "rename_title", "--op-at", "2026-12-13T18:26+08:00", "--op-to", "新标题", "--op-evidence", "user_update_time"],
                 ["--note", "补录"]]
        for x in steps:
            p = rec(*x)
            self.assertEqual(p.returncode, 0, (x, p.stderr))
        row = core.load_cases(self.cases)[0]
        f, dist, content = row["features"], row["distribution_axis"], row["content_axis"]
        self.assertEqual(f["content_type"], "personal_review")
        self.assertEqual(f["visual_motion"]["static_ratio"], .63)
        self.assertEqual(f["source_overlap"]["opening_same_s"], 156.5)
        self.assertIn("ops_per_min", f)
        self.assertEqual(dist["traffic_sources"], {"recommend": .6, "search": .1, "following": .25})
        self.assertEqual([x["views"] for x in dist["metric_snapshots"]], [156, 272])
        self.assertEqual(dist["metric_snapshots"][0]["age_h"], .25)
        self.assertEqual(dist["metric_snapshots"][1]["non_follower_ratio_views"], .4)
        self.assertEqual(dist["non_follower_ratio_impressions"], .3)
        self.assertEqual(dist["status"], "unknown")
        self.assertEqual(content["retention_curve"]["points"][2], [5.0, .3])
        self.assertEqual(content["retention_curve"]["peer_retention_5s"], .46)
        self.assertEqual(content["views"], 100)
        self.assertEqual(len(row["operations"]), 1)
        self.assertEqual(row["operations"][0]["evidence"], "user_update_time")
        self.assertEqual(row["title"], "原标题")
        self.assertEqual(core.load_case_doc(row, self.cases.parent / "corpus").sub_text(), "测试字幕原文保留")
        before = self.cases.read_bytes()
        for bad in (["--traffic-sources", "weibo=0.1"], ["--traffic-sources", "recommend=0.9,search=0.5"],
                    ["--retention-curve", "0=0.5,1=0.9"], ["--op-type", "delete"], ["--snapshot", '{"views":1}']):
            self.assertEqual(rec(*bad).returncode, 2, bad)
        self.assertEqual(self.cases.read_bytes(), before)

    def test_skill_docs_distinguish_axes(self):
        if not (SKILL / "SKILL.md").exists():
            self.skipTest("SKILL.md 与 references/ 将在文档工单中新增")
        for name in ("SKILL.md", "references/semantic-review-rubric.md"):
            text = (SKILL / name).read_text(encoding="utf-8")
            self.assertIn("followers_only", text)
            self.assertIn("low_exposure", text)
        self.assertIn("ops_skipped_for_derived", (SKILL / "SKILL.md").read_text(encoding="utf-8"))


class TestCalibration(Base):
    def record(self, *args):
        p = subprocess.run([PY,str(HERE/"record_outcome.py"),"--data-dir",str(self.cases.parent),"--cases",str(self.cases),"--rules",RULES,*args],
                           capture_output=True,text=True)
        self.assertEqual(p.returncode,0,p.stderr)
        return p.stdout

    def test_partial_update_and_history(self):
        frames = self.tmp/"ocr.json"
        frames.write_text(json.dumps([{"t":0,"lines":[["站内预览",[.1,.2,.3,.1]]]}]))
        s = srt(["测试字幕"],self.tmp/"a.srt")
        self.record("add","--id","a","--title","测试","--desc","留存描述","--tags","留存标签",
                    "--srt",str(s),"--ocr-json",str(frames),"--cover-json",str(frames),"--platform","douyin")
        self.record("add","--id","a","--title","新版","--ctr","4.1%")
        row = core.load_cases(self.cases)[0]
        d = core.load_case_doc(row,self.cases.parent/"corpus")
        self.assertEqual((d.title,d.desc,d.tags,d.sub_text(),d.platform),("新版","留存描述","留存标签","测试字幕","douyin"))
        self.assertEqual(d.ocr,d.cover)
        self.assertEqual(d.ocr[0]["lines"][0][0],"站内预览")
        self.assertAlmostEqual(row["content_axis"]["ctr"],.041)

    def test_distribution_calibration_and_freeze(self):
        for i, dist in enumerate(["followers_only","low_exposure","normal","normal","unknown"]):
            self.record("add","--event-id",str(i),"--topic",str(i),"--title","10 万粉","--distribution",dist,
                        "--impressions","20","--impressions-2h","10","--impressions-24h","19",
                        "--non-follower-ratio","0.002","--home-feed-impressions","1","--baseline-ratio","0.01",
                        "--review-notice","无通知","--audit-status","pending","--visibility","public",
                        "--publish-method","manual","--receipt-verified","--published-at",f"2026-11-0{i+1}T09:00",
                        "--ctr","0.01","--avg-watch-sec","4","--retention-5s","0.4","--views","1",
                        "--likes","0","--collects","1","--comments","0")
        rows = core.load_cases(self.cases)
        for i in (0,1):
            c=rows[i]
            self.assertEqual(c["distribution_axis"]["impressions_total"],20)
            self.assertEqual(c["distribution_axis"]["non_follower_ratio"],.002)
            self.assertEqual(c["review_axis"]["review_notice"],"无通知")
            self.assertEqual(c["content_axis"]["avg_watch_sec"],4)
            self.assertEqual(c["publish_method"],"manual")
        self.assertEqual(core.outcome(rows[2]),"ok")
        self.assertIsNone(core.outcome(rows[4]))
        self.record("recalibrate","--out-dir",str(self.tmp/"cal"),"--apply-transitions")
        report=json.loads((self.tmp/"cal/latest.json").read_text())
        m=report["rules"]["HY-MILESTONE-TITLE"]
        self.assertEqual((m["n_ok"],m["n_throttled_topics"],m["throttled_topic_hits"]),(2,2,2))
        self.assertEqual(set(report["suggestions"].values()),{ro.FREEZE})
        self.assertIn("多重检验",report["mined"]["warning"])

    def test_snapshot_conflicts_and_id_priority(self):
        for i in range(2):
            self.record("add","--id",f"event{i}","--note-id",f"n{i}","--title","同标题","--distribution","followers_only")
        f = self.tmp/"snapshot.json"
        f.write_text(json.dumps([dict(title="同标题",views=999),dict(title="已经改名",note_id="n1",views=10,imp=101,
            ctr="9.8%",avgsec="35s",collects=4,likes=3,comments=2,status="normal",audit_status=1)]))
        log=self.record("import-snapshot","--file",str(f))
        self.assertIn("待核 1 条",log)
        a,b=core.load_cases(self.cases)
        self.assertIsNone(a["views"])
        self.assertEqual(b["distribution_axis"]["status"],"followers_only")
        self.assertEqual(b["distribution_axis"]["impressions_total"],101)
        self.assertEqual(b["review_axis"]["audit_status"],1)
        self.assertEqual([b["content_axis"][k] for k in ["views","likes","collects","comments","avg_watch_sec"]],[10,3,4,2,35])
        self.assertAlmostEqual(b["content_axis"]["ctr"],.098)
        self.assertIn("更新 0 条",self.record("import-snapshot","--file",str(f)))

    def test_raw_snapshot(self):
        f = self.tmp/"pages.json"
        note = dict(id="abc", title="A", read_count=42, imp_count=111, coverClickRate=.08, view_time_avg=9,
                    like_count=3, comment_count=1, fav_count=2, audit_status=0, post_time=1796263233000)
        f.write_text(json.dumps({"pages":[{"data":{"data":{"note_infos":[note]}}}]}))
        item=ro.read_snapshot(f,"xhs")[0]
        self.assertEqual([item[k] for k in ["note_id","impressions_total","avg_watch_sec","collects","audit_status"]],
                         ["abc",111,9,2,0])

    def test_no_bad_no_lift_no_promotion(self):
        rules = core.load_rules(RULES)
        for n, m, lift in [(31,0,None),(0,4,None),(31,3,None),(31,2,21)]:
            stats=dict(evaluable=True,n_ok=n,n_throttled_topics=m,viral_hits=5,lift=lift)
            self.assertEqual(ro.suggest({"layer":"hypothesis"},stats,rules["lifecycle"]),ro.FREEZE)
        self.record("recalibrate","--out-dir",str(self.tmp/"cal"))
        report=json.loads((self.tmp/"cal/latest.json").read_text())
        self.assertEqual(set(report["suggestions"].values()),{ro.FREEZE})
        self.assertAlmostEqual(ro.exact_upper(0,2),.841886,places=5)
        self.assertAlmostEqual(ro.exact_upper(0,31),.11219,places=4)
        self.assertAlmostEqual(ro.exact_upper(1,2),.987421,places=5)
        self.assertEqual(ro.exact_upper(2,2),1)
        self.assertIsNone(ro.exact_upper(0,0))

    def test_per_topic_platform_channel_and_pairs(self):
        rows,docs=[],{}
        for i in range(8):
            name=str(i)
            row = ro.patch_event({}, dict(id=name,topic=str(i//2),status="normal" if i<4 else "throttled",
                                    receipt_verified=i!=7,platform="douyin" if i==6 else "xhs",
                                    published_at=f"2026-12-0{i+1}T10:00"))
            rows.append(row)
            docs[name]=core.Doc(title="10 万粉" if i%2 else "正常标题", cues=[[0,1,"示例"]],
                 ocr=None if i==0 else [{"t":j,"lines":[["爆款",[.3,.3,.2,.05]]]} for j in range(3)])
        rules=core.load_rules(RULES)
        m=ro.rule_metrics(rules,rows[::-1],self.tmp,docs=docs)
        self.assertEqual(m["HY-MILESTONE-TITLE"]["ok_hits"],0)
        self.assertEqual((m["HY-MILESTONE-TITLE"]["n_ok"],m["HY-MILESTONE-TITLE"]["n_throttled_topics"]),(2,1))
        self.assertEqual(len(m["HY-MILESTONE-TITLE"]["paired_versions"]),3)
        self.assertEqual(m["HR-AI-UNATTENDED-PIPELINE"]["n_ok"],1)
        self.assertEqual(m["HR-AI-UNATTENDED-PIPELINE"]["additional_channels"]["subtitle"]["n_ok"],2)
        self.assertEqual(m["HR-OCR-VIRAL-OPS-SCREEN"]["ok_hits"],1)
        self.assertEqual(m["HR-OCR-VIRAL-OPS-SCREEN"]["leave_one_topic_out"]["valid"],0)

    def test_real_calibration_without_bad_never_whitelists(self):
        rows=[]
        for i in range(3):
            row=ro.patch_event({},dict(id=str(i),title="10 万粉",status="viral",receipt_verified=True,
                                       published_at=f"2026-01-0{i+1}T10:00"))
            rows.append(row)
        core.save_cases(rows,self.cases)
        self.record("recalibrate","--out-dir",str(self.tmp/"cal"))
        report=json.loads((self.tmp/"cal/latest.json").read_text())
        self.assertEqual(report["rules"]["HY-MILESTONE-TITLE"]["viral_hits"],3)
        self.assertIsNone(report["rules"]["HY-MILESTONE-TITLE"]["lift"])
        self.assertEqual(report["suggestions"]["HY-MILESTONE-TITLE"],ro.FREEZE)

    def test_results_known_after_target_do_not_leak(self):
        target = core.Doc(published_at="2026-02-01T12:00:00+08:00",account="A")
        row = ro.patch_event({},dict(id="prior",account="A",published_at="2026-02-01T10:00:00+08:00",
                                     outcome_at="2026-02-01T12:00:00+08:00",receipt_verified=True,
                                     distribution="low_exposure"))
        self.assertEqual(list(core.history_before([row],target)),[row])
        self.assertFalse(list(core.history_before([row],target,require_result=True)))
        row["outcome_at"]="2026-02-01T03:59:00Z"
        self.assertTrue(list(core.history_before([row],target,require_result=True)))

    def test_shared_asset_id_corpus_copy_on_update(self):
        doc=core.Doc("原名",desc="原描述",ocr=[{"t":0,"lines":[]}],cover=[{"t":0,"lines":[]}])
        ref=core.save_corpus("asset",doc,self.cases.parent/"corpus")
        rows=[dict(ro.patch_event({},dict(id=i,title="原名",asset_id="asset")),corpus_ref=ref) for i in ["v3","v4"]]
        core.save_cases(rows,self.cases)
        self.record("add","--id","v4","--title","改名")
        a,b=core.load_cases(self.cases)
        self.assertNotEqual(a["corpus_ref"],b["corpus_ref"])
        self.assertEqual(core.load_case_doc(a,self.cases.parent/"corpus").title,"原名")
        self.assertEqual(core.load_case_doc(b,self.cases.parent/"corpus").cover,doc.cover)

    def test_invalid_inputs_no_write_and_unverified_sensitivity(self):
        before=self.cases.read_bytes()
        p=subprocess.run([PY,str(HERE/"record_outcome.py"),"--data-dir",str(self.cases.parent),"--cases",str(self.cases),"add","--id","bad",
                          "--non-follower-ratio","1.6"],capture_output=True)
        self.assertEqual(p.returncode,2)
        self.assertEqual(self.cases.read_bytes(),before)
        self.record("add","--id","x","--distribution","low_exposure","--published-at","2026-01-01T10:00")
        rows=core.load_cases(self.cases)
        self.assertFalse(core.independent(rows)[0])
        self.assertEqual(len(core.independent(rows,sensitivity=True)[0]),1)


class TestPublicEngine(Base):
    """冷启动、init、profile 动态规则、平台差异与提案脱敏。"""

    def setup_cmd(self, *args, data=None):
        return subprocess.run([PY, str(HERE / "setup.py"), "--data-dir", str(data or self.cases.parent), *args],
                              capture_output=True, text=True)

    def test_cold_start_without_profile_or_history(self):
        empty = self.tmp / "fresh"
        p = subprocess.run([PY, str(HERE / "preflight_check.py"), "--rules", RULES, "--data-dir", str(empty),
                            "--format", "json", "--title", "用 DeepSeek 和 Qwen 做个小工具"], capture_output=True, text=True)
        self.assertEqual(p.returncode, 0, p.stderr)
        r = json.loads(p.stdout)
        self.assertEqual(r["baseline_source"], "reference")
        self.assertFalse(r["profile_loaded"])
        self.assertIn("HB-OWN-BRAND-BLOCKED-PLATFORM-TEXT", {u["rule_id"] for u in r["unchecked"]})
        self.assertIn("WL-MODEL-NAMES", self.ids(r, "whitelisted"))
        self.assertFalse(empty.exists(), "预检不应写数据目录")
        md = subprocess.run([PY, str(HERE / "preflight_check.py"), "--rules", RULES, "--data-dir", str(empty),
                             "--title", "测试"], capture_output=True, text=True).stdout
        self.assertIn("当前使用参考基线", md)

    def test_reference_baseline_only_observes(self):
        lines = [f"第{i}句 涨粉 流量 爆款 播放 算法 推荐" for i in range(20)]
        s = srt(lines, self.tmp / "ops.srt")
        code, r = self.check("--srt", str(s), "--title", "随便聊聊")
        item = next(f for f in r["findings"] if f["rule_id"] == "CW-OPS-FAMILY-DENSITY")
        self.assertEqual(item["layer"], "hypothesis")
        self.assertIn("参考基线", item["baseline_note"])

    def test_init_dedup_and_personal_baseline(self):
        d = self.tmp / "subs"
        d.mkdir()
        for i in range(4):
            srt([f"第{i}期 今天讲提示词和工作流 {j}" for j in range(10)], d / f"{i}.srt")
        self.assertEqual(self.setup_cmd("init", "--srt-dir", str(d), "--dry-run").returncode, 0)
        self.assertFalse((self.cases.parent / "baseline_samples.jsonl").exists())
        self.assertEqual(self.setup_cmd("init", "--srt-dir", str(d)).returncode, 0)
        code, r = self.check("--title", "测试")
        self.assertEqual((r["baseline_source"], r["baseline_samples"]), ("reference", 4))
        p = self.setup_cmd("init", "--srt-dir", str(d))
        self.assertIn("重复跳过 4 条", p.stdout)
        srt([f"第五期 讲出图参数 {j}" for j in range(10)], d / "5.srt")
        self.setup_cmd("init", "--srt-dir", str(d), "--brand", "foo ?studio")
        rows = (self.cases.parent / "baseline_samples.jsonl").read_text().splitlines()
        self.assertEqual(len(rows), 5)
        code, r = self.check("--title", "测试")
        self.assertEqual(r["baseline_source"], "personal_init")
        prof = json.loads((self.cases.parent / "profile.json").read_text())
        self.assertNotIn("cooldown_hours", prof)
        self.assertEqual(prof["own_brands"], PROFILE["own_brands"] + ["foo ?studio"])
        self.assertEqual(prof["status_thresholds"], PROFILE["status_thresholds"])

    def test_doctor_reports_tiers(self):
        p = self.setup_cmd("doctor")
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("标题/简介/字幕快检", json.loads(p.stdout)["available"][0])

    def test_profile_brand_rules_follow_declared_platforms(self):
        code, r = self.check("--platform", "bilibili", "--desc", "完整笔记在 Acme Notes")
        self.assertEqual(code, 20)
        self.assertIn("HB-OWN-BRAND-BLOCKED-PLATFORM-TEXT", self.ids(r))
        code, r = self.check("--platform", "douyin", "--desc", "完整笔记在 Acme Notes")
        self.assertEqual(code, 0)
        prof = dict(PROFILE, brand_blocked_platforms=["douyin"])
        (self.cases.parent / "profile.json").write_text(json.dumps(prof))
        code, r = self.check("--platform", "douyin", "--desc", "完整笔记在 Acme Notes")
        self.assertEqual(code, 20)

    def test_youtube_and_x_offsite_trade_is_context_warn(self):
        for plat, code_expected, layer in (("xhs", 20, "hard_block"), ("douyin", 20, "hard_block"), ("bilibili", 20, "hard_block"),
                                           ("youtube", 10, "context_warn"), ("x", 10, "context_warn")):
            code, r = self.check("--platform", plat, "--desc", "加我微信领取模板")
            self.assertEqual(code, code_expected, plat)
            item = next(f for f in r["findings"] if f["rule_id"] == "HB-OFFSITE-TRADE-GUIDE")
            self.assertEqual(item["layer"], layer, plat)
            self.assertEqual(item["confidence_cap_pct"], 85 if plat == "xhs" else 50, plat)

    def test_author_observation_capped_at_50(self):
        s = srt(["定时任务每天自主生产视频", "自动三端发布", "参考低粉爆款调研"], self.tmp / "p.srt")
        code, r = self.check("--srt", str(s))
        item = next(f for f in r["findings"] if f["rule_id"] == "HR-AI-UNATTENDED-PIPELINE")
        self.assertEqual((item["provenance"], item["confidence_cap_pct"]), ("author_observation", 50))

    def test_xhs_unreported_sponsor_blocks_and_pugongying_passes(self):
        code, r = self.check("--title", "AI 剪辑工具实测", "--commercial-mode", "unreported")
        self.assertEqual(code, 20)
        self.assertEqual(r["inputs"]["commercial_mode"], "unreported")
        item = next(f for f in r["findings"] if f["rule_id"] == "HB-XHS-UNREPORTED-SPONSOR")
        self.assertEqual((item["layer"], item["provenance"], item["confidence_cap_pct"]), ("hard_block", "platform_policy", 85))
        self.assertIn("蒲公英报备", item["samples"][0]["text"])
        for mode in ("pugongying", "organic"):
            code, r = self.check("--title", "AI 剪辑工具实测", "--commercial-mode", mode)
            self.assertEqual(code, 0, mode)
            self.assertEqual(r["inputs"]["commercial_mode"], mode)
        code, r = self.check("--title", "AI 剪辑工具实测", "--platform", "douyin", "--commercial-mode", "unreported")
        self.assertNotIn("HB-XHS-UNREPORTED-SPONSOR", self.ids(r))

    def test_xhs_hard_ad_combo_needs_both_signals(self):
        ad = srt(["这款 AI 写作工具现在有专属福利", "用我的优惠码首月打5折", "大家快去试试，点击链接官网注册"], self.tmp / "ad.srt")
        code, r = self.check("--srt", str(ad), "--title", "AI 写作工具")
        self.assertEqual(code, 10)
        item = next(f for f in r["findings"] if f["rule_id"] == "CW-XHS-HARD-AD-COMBO")
        self.assertEqual((item["layer"], item["provenance"], item["confidence_cap_pct"]), ("context_warn", "author_observation", 50))
        self.assertIn("去掉价格/福利与强引导", item["action_hint"])
        code, r = self.check("--srt", str(ad), "--title", "AI 写作工具", "--commercial-mode", "pugongying")
        self.assertNotIn("CW-XHS-HARD-AD-COMBO", self.ids(r))
        code, r = self.check("--srt", str(ad), "--title", "AI 写作工具", "--platform", "douyin")
        self.assertNotIn("CW-XHS-HARD-AD-COMBO", self.ids(r))
        self.assertIn("CW-XHS-HARD-AD-COMBO", self.ids(self.check("--title", "限时免费", "--desc", "评论区领教程")[1]))

    def test_xhs_hard_ad_combo_no_false_positive(self):
        samples = {
            "oss": ["今天分享一个 GitHub 上的开源工具", "用 Claude 配合它写前端代码", "效果不错，大家快去试试"],
            "promo_only": ["这个模型最近限时免费", "我测了三个场景，下面看效果"],
            "cta_only": ["项目地址在 GitHub", "感兴趣的点击链接看看文档"],
            "negated": ["不要乱放优惠码", "这不是广告，也没有优惠码", "大家快去试试这个开源项目"],
        }
        for name, lines in samples.items():
            s = srt(lines, self.tmp / f"{name}.srt")
            code, r = self.check("--srt", str(s), "--title", "Claude Code 开源工具分享")
            self.assertNotIn("CW-XHS-HARD-AD-COMBO", self.ids(r), name)
            self.assertNotIn("CW-XHS-OFFSITE-ACQUISITION", self.ids(r), name)
            self.assertNotIn("HB-XHS-UNREPORTED-SPONSOR", self.ids(r), name)

    def test_xhs_offsite_acquisition_covers_free_acquisition_pugongying_and_ocr(self):
        cases = {
            "invite_credits": ["前面是完整的工具演示", "如果你也想试试，注册前记得去活动页填我的邀请码，新用户领 800 积分"],
            "promo_free_try": ["这个流程跑完效果不错", "推广期间可以免费体验某某模型，赶紧去试试这些 Skill"],
            "split_cues": ["如果你也想", "试试的话，去活动页填我的", "邀请码就能免费体验"],
        }
        for name, lines in cases.items():
            s = srt(lines, self.tmp / f"{name}.srt")
            for mode in ("organic", "pugongying"):
                code, r = self.check("--srt", str(s), "--title", "AI 工具实测", "--commercial-mode", mode)
                self.assertEqual(code, 10, (name, mode))
                self.assertIn("CW-XHS-OFFSITE-ACQUISITION", self.ids(r), (name, mode))
                item = next(f for f in r["findings"] if f["rule_id"] == "CW-XHS-OFFSITE-ACQUISITION")
                self.assertEqual((item["layer"], item["confidence_cap_pct"]), ("context_warn", 50))
                self.assertIn("薯条", item["action_hint"])
                self.assertIn("原声", item["action_hint"])
        # 画面 OCR 单独出现（含末尾加密帧与两行拆分卡片）应命中
        ocr_card = self.tmp / "card.json"
        ocr_card.write_text(json.dumps([
            {"t": 0.0, "regular": True, "lines": [["代码演示", [.1, .3, .4, .03]]]},
            {"t": 58.5, "regular": False, "lines": [["新用户填邀请码", [.2, .40, .3, .03]],
                                                    ["领 800 积分", [.2, .44, .3, .03]],
                                                    ["立即下载", [.2, .52, .2, .03]]]},
        ], ensure_ascii=False))
        code, r = self.check("--ocr-json", str(ocr_card), "--title", "AI 工具实测", "--commercial-mode", "pugongying")
        self.assertEqual(code, 10)
        self.assertIn("CW-XHS-OFFSITE-ACQUISITION", self.ids(r))
        # 口播 + 画面 OCR 跨通道 90 秒共现，且当 OCR 命中多帧时 samples 仍保留两端样本
        many_ocr = self.tmp / "many.json"
        many_ocr.write_text(json.dumps([
            {"t": float(i * 3), "regular": True, "lines": [["活动页填邀请码", [.2, .4, .3, .03]]]}
            for i in range(10)
        ], ensure_ascii=False))
        sub = srt(["如果你也想试试可以看一下"], self.tmp / "cross.srt")
        code, r = self.check("--srt", str(sub), "--ocr-json", str(many_ocr), "--title", "AI 工具实测")
        self.assertEqual(code, 10)
        item = next(f for f in r["findings"] if f["rule_id"] == "CW-XHS-OFFSITE-ACQUISITION")
        scopes_in_samples = {x["scope"] for x in item["samples"]}
        self.assertEqual(scopes_in_samples, {"ocr", "subtitle"})

    def test_xhs_offsite_acquisition_no_false_positive_on_normal_tutorials(self):
        # 普通教程常见表述：单说免费体验+直接下载、界面露出送积分、终端 Downloads 路径、否定语境
        s = srt(["版本的话最好是直接下载", "因为这个软件是可以免费体验的", "默认会送 100 积分",
                 "不要填邀请码，不要去活动页注册"], self.tmp / "norm.srt")
        ocr = self.tmp / "norm_ocr.json"
        ocr.write_text(json.dumps([
            {"t": 0.0, "regular": True, "lines": [["~/Downloads/deck", [.1, .1, .5, .02]],
                                                  ["生图消耗积分，新账号送 100 积分。查看余额或充值", [.1, .5, .6, .02]]]}
        ], ensure_ascii=False))
        code, r = self.check("--srt", str(s), "--ocr-json", str(ocr), "--title", "Windows AI 剪辑工具实测")
        self.assertNotIn("CW-XHS-OFFSITE-ACQUISITION", self.ids(r))
        self.assertNotIn("CW-XHS-HARD-AD-COMBO", self.ids(r))
        if (SKILL / "SKILL.md").exists():
            self.assertIn("成片原声", (SKILL / "SKILL.md").read_text(encoding="utf-8"))

    def test_extra_whitelist_and_profile_legacy_ids(self):
        prof = dict(PROFILE, extra_whitelist=["fooagent"], legacy_ids={"OLD-RULE-ID": "WL-OWN-SITE-TOPBAR"},
                    rule_overrides={"OLD-RULE-ID": {"title": "改名后的顶栏"}})
        rules = core.load_rules(RULES, prof)
        self.assertEqual(core.canonical_id(rules, "OLD-RULE-ID"), "WL-OWN-SITE-TOPBAR")
        self.assertEqual(next(r for r in rules["rules"] if r["id"] == "WL-OWN-SITE-TOPBAR")["title"], "改名后的顶栏")
        (self.cases.parent / "profile.json").write_text(json.dumps(prof))
        code, r = self.check("--title", "FooAgent 上手")
        self.assertIn("WL-MODEL-NAMES", self.ids(r, "whitelisted"))

    def test_status_thresholds_come_from_profile(self):
        self.assertEqual(ro.status_from_views(5000, {}), "unknown")
        self.assertEqual(ro.status_from_views(5000, {"viral": 100000, "normal": 3000}), "normal")
        self.assertEqual(ro.status_from_views(5000, {"viral": 4000, "normal": 1000}), "viral")

    def test_data_dir_inside_engine_rejected(self):
        p = subprocess.run([PY, str(HERE / "preflight_check.py"), "--data-dir", str(SKILL / "data"), "--title", "x"],
                           capture_output=True, text=True)
        self.assertEqual(p.returncode, 2)
        self.assertFalse((SKILL / "data").exists())

    def test_non_macos_video_skips_ocr_but_keeps_quick_checks(self):
        args = preflight.main.__globals__["argparse"].Namespace
        orig = core.ocr_available
        core.ocr_available = lambda: False
        try:
            a = args(srt=None, title="t", desc="", tags="", platform="xhs", publish_at=None, account="default",
                     ocr_json=None, video=str(self.tmp / "none.mp4"), motion=False, cover=None, cover_json=None,
                     ocr_interval=3.0, dense_edges=True)
            doc, timings = preflight.build_doc(a)
        finally:
            core.ocr_available = orig
        self.assertIsNone(doc.ocr)
        self.assertIn("仅支持 macOS", timings["video_ocr_skipped"])

    def propose(self, *extra, **kw):
        args = dict(rule_id="CW-NEW-SIGNAL", title="新线索", platforms="xhs", scope="subtitle",
                    pattern="批量.{0,4}搬运", observation="多个独立选题都在开场教批量搬运他人素材",
                    throttled=3, ok=20)
        args.update(kw)
        cmd = [PY, str(HERE / "record_outcome.py"), "--rules", RULES, "--data-dir", str(self.cases.parent), "propose-rule",
               "--rule-id", args["rule_id"], "--title", args["title"], "--platforms", args["platforms"], "--scope", args["scope"],
               "--pattern", args["pattern"], "--observation", args["observation"],
               "--throttled-topics", str(args["throttled"]), "--ok-topics", str(args["ok"]), *extra]
        return subprocess.run(cmd, capture_output=True, text=True)

    def test_propose_rule_clean_proposal(self):
        p = self.propose()
        self.assertEqual(p.returncode, 0, p.stderr)
        out = self.cases.parent / "proposals"
        data = json.loads((out / "CW-NEW-SIGNAL.json").read_text())
        self.assertTrue(data["privacy_check"]["passed"])
        self.assertEqual(data["evidence"]["confidence_cap_pct"], 70)
        self.assertIn("未上传", (out / "CW-NEW-SIGNAL.md").read_text())
        self.assertEqual(self.propose(rule_id="HB-OFFSITE-TRADE-GUIDE").returncode, 2)

    def test_propose_rule_blocks_private_material(self):
        cues = core.parse_subtitle(srt(["这一期我们来聊一下如何把别人的视频批量下载再重新剪辑发布出去"], self.tmp / "c.srt"))[0]
        ref = core.save_corpus("ev-1", core.Doc("我的私房标题十分独特", cues=cues), self.cases.parent / "corpus")
        core.save_cases([{"id": "ev-1", "title": "我的私房标题十分独特", "note_id": "abc123note", "platform": "xhs",
                          "corpus_ref": ref}], self.cases)
        bad = [dict(observation="在 " + "/".join(["", "Users", "someone", "video"]) + " 里发现"), dict(observation="《我的私房标题十分独特》被限流"),
               dict(observation="笔记 abc123note 曝光很低"), dict(observation="播放 79,000 后停住"),
               dict(observation="把别人的视频批量下载再重新剪辑发布出去就会被限流"), dict(pattern="acme ?notes"),
               dict(observation="见 https://example.com"), dict(pattern="这一期我们来聊一下如何把别人的视频批量下载")]
        for kw in bad:
            p = self.propose(**kw)
            self.assertEqual(p.returncode, 2, kw)
            self.assertIn("脱敏检查未通过", p.stderr, kw)
        self.assertFalse((self.cases.parent / "proposals").exists())
        p = self.propose(out_dir=None) if False else self.propose("--out-dir", str(SKILL / "rules"))
        self.assertEqual(p.returncode, 2)


if __name__ == "__main__":
    unittest.main(verbosity=1)
