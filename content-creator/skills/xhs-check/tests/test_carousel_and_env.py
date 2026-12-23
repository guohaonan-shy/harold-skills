"""多图图文（Carousel）、uv PEP 723 入口与默认个人数据目录回归测试。"""
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

SKILL = Path(__file__).resolve().parent.parent
HERE = SKILL / "scripts"
RULES = str(SKILL / "rules" / "rules.json")
PY = sys.executable
sys.path.insert(0, str(HERE))

import desktop_edges  # noqa: E402
import opc_core as core  # noqa: E402
import preflight_check as preflight  # noqa: E402


def make_icons(side: str):
    size = desktop_edges.SIZE
    rgb = bytearray(3 * size * size)
    for i in range(9):
        for x in range(6, 14):
            for y in range(60 + i * 20, 70 + i * 20):
                index = y * size + x if side == "left" else (size - 1 - x) * size + y
                rgb[3 * index + (i % 3)] = 255
    return desktop_edges.edge_candidates(bytes(rgb))


class TestCarousel(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="xhs-carousel-"))
        self.data = self.tmp / "data"
        self.data.mkdir()
        (self.data / "cases.jsonl").write_text("", encoding="utf-8")
        (self.data / "profile.json").write_text("{}", encoding="utf-8")
        self.imgs = self.tmp / "slides"
        self.imgs.mkdir()

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def run_cli(self, *args):
        p = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--rules", RULES, "--data-dir", str(self.data), *args],
            capture_output=True,
            text=True,
        )
        return p

    def test_collect_images_natural_sort_skips_hidden_and_filters_ext(self):
        for name in ("slide-10.png", "slide-2.JPG", "slide-1.webp", ".DS_Store", ".hidden.png", "notes.txt", "slide-3.jpeg"):
            (self.imgs / name).write_bytes(b"x")
        found = [p.name for p in core.collect_images([self.imgs])]
        self.assertEqual(found, ["slide-1.webp", "slide-2.JPG", "slide-3.jpeg", "slide-10.png"])

    def test_collect_images_explicit_files_and_errors(self):
        p1 = self.imgs / "b.png"
        p2 = self.imgs / "a.png"
        p1.write_bytes(b"x")
        p2.write_bytes(b"x")
        self.assertEqual([p.name for p in core.collect_images([p1, p2])], ["b.png", "a.png"])
        empty = self.tmp / "empty"
        empty.mkdir()
        with self.assertRaises(ValueError):
            core.collect_images([empty])
        bad = self.imgs / "bad.txt"
        bad.write_text("not an image", encoding="utf-8")
        with self.assertRaises(ValueError):
            core.collect_images([bad])

    def test_mutual_exclusion_and_save_validation(self):
        img = self.imgs / "1.png"
        img.write_bytes(b"x")
        vid = self.tmp / "v.mp4"
        vid.write_bytes(b"x")
        oj = self.tmp / "ocr.json"
        oj.write_text("[]", encoding="utf-8")
        for args in (
            ("--images", str(img), "--video", str(vid)),
            ("--images", str(img), "--ocr-json", str(oj)),
            ("--images", str(img), "--images-json", str(oj)),
            ("--images-json", str(oj), "--video", str(vid)),
            ("--title", "only title", "--save-images-ocr", str(self.tmp / "out.json")),
        ):
            with self.subTest(args=args):
                p = self.run_cli(*args)
                self.assertEqual(p.returncode, 2, p.stderr)

    def test_carousel_images_json_contract_and_cover_reuse(self):
        slides = [
            {"image_index": 1, "filename": "slide-1.png", "lines": [["Claude Code github.com/acme/demo", [0.1, 0.2, 0.5, 0.05]]]},
            {"image_index": 2, "filename": "slide-2.png", "lines": [["本地代码调试步骤", [0.1, 0.3, 0.5, 0.05]]]},
            {"image_index": 3, "filename": "slide-3.png", "lines": [["加我微信领取完整源码", [0.1, 0.4, 0.5, 0.05]]]},
        ]
        sj = self.tmp / "slides.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--title", "Claude Code 实战", "--format", "json")
        self.assertEqual(p.returncode, 20, p.stderr)
        r = json.loads(p.stdout)
        self.assertEqual(r["mode"], "carousel")
        self.assertEqual(r["coverage"]["image_count"], 3)
        self.assertTrue(r["coverage"]["images_ocr"])
        self.assertTrue(r["coverage"]["cover_ocr"])
        self.assertEqual(r["inputs"]["cover"], "slide-1.png")
        self.assertEqual(r["inputs"]["cover_source"], "slide_1")
        self.assertEqual(r["missing_channels"], ["desktop_edges"])
        edge_unchecked = next(u for u in r["unchecked"] if u["rule_id"] == "CW-XHS-DESKTOP-EDGE")
        self.assertIn("缺少边缘采样数据", edge_unchecked["reason"])
        self.assertNotIn("图片数不足", edge_unchecked["reason"])
        ids = {f["rule_id"] for f in r["findings"]}
        wl = {f["rule_id"] for f in r["whitelisted"]}
        self.assertIn("HB-OFFSITE-TRADE-GUIDE", ids)
        self.assertIn("WL-MODEL-NAMES", wl)
        self.assertIn("WL-DEV-URLS", wl)
        trade = next(f for f in r["findings"] if f["rule_id"] == "HB-OFFSITE-TRADE-GUIDE")
        self.assertEqual(trade["samples"][0]["image_index"], 3)
        self.assertEqual(trade["samples"][0]["filename"], "slide-3.png")
        self.assertEqual(trade["samples"][0]["label"], "图 3（slide-3.png）")
        self.assertIsNone(trade["samples"][0]["t"])
        self.assertIsNone(trade["samples"][0]["time_s"])

        md = preflight.to_md(r)
        self.assertIn("图片 3 张", md)
        self.assertIn("未查通道 桌面边缘", md)
        self.assertNotIn("未查通道 无", md)
        self.assertIn("缺少边缘采样数据", md)
        self.assertNotIn("图片数不足", md)
        self.assertIn("图 3（slide-3.png）", md)
        self.assertNotIn("视频抽帧", md)
        self.assertNotRegex(md, r"\b00:\d{2}\b")

    def test_carousel_explicit_cover_overrides_slide_1(self):
        slides = [
            {"image_index": 1, "filename": "slide-1.png", "lines": [["普通技术封面", [0.1, 0.2, 0.5, 0.05]]]},
            {"image_index": 2, "filename": "slide-2.png", "lines": [["正常内页", [0.1, 0.2, 0.5, 0.05]]]},
        ]
        cover = [{"t": 0, "lines": [["跑出 10 万播放复盘", [0.1, 0.2, 0.5, 0.05]]]}]
        sj = self.tmp / "slides.json"
        cj = self.tmp / "cover.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        cj.write_text(json.dumps(cover, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--cover-json", str(cj), "--format", "json")
        self.assertEqual(p.returncode, 0, p.stderr)
        r = json.loads(p.stdout)
        self.assertEqual(r["inputs"]["cover_source"], "explicit")
        self.assertIn("HY-COVER-PERFORMANCE", {f["rule_id"] for f in r["findings"]})

    def test_carousel_cross_channel_rules_and_no_video_segment_merge(self):
        icons = make_icons("left")
        slides = [
            {
                "image_index": 1,
                "filename": "p1.png",
                "edge_candidates": icons,
                "lines": [["https://shop.example/buy", [0.1, 0.2, 0.4, 0.03]], ["立即购买", [0.1, 0.3, 0.3, 0.03]]],
            },
            {
                "image_index": 2,
                "filename": "p2.png",
                "edge_candidates": icons,
                "lines": [["https://shop.example/buy", [0.1, 0.2, 0.4, 0.03]], ["立即购买", [0.1, 0.3, 0.3, 0.03]]],
            },
            {
                "image_index": 3,
                "filename": "p3.png",
                "edge_candidates": icons,
                "lines": [["微信文件", [0.1, 0.4, 0.2, 0.03]], ["四、商单取舍", [0.02, 0.4, 0.12, 0.03]]],
            },
            {
                "image_index": 4,
                "filename": "p4.png",
                "lines": [["限时免费", [0.2, 0.4, 0.2, 0.03]]],
            },
        ]
        sj = self.tmp / "cross.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--desc", "评论区领教程", "--format", "json")
        self.assertEqual(p.returncode, 20, p.stderr)
        r = json.loads(p.stdout)
        by_id = {f["rule_id"]: f for f in r["findings"]}
        for rid in (
            "HB-XHS-SCREEN-OFFSITE-PRODUCT",
            "CW-XHS-FILE-SOURCE",
            "CW-XHS-DESKTOP-EDGE",
            "CW-XHS-HARD-AD-COMBO",
            "CW-PERSISTENT-COMMERCE-NAV",
        ):
            self.assertIn(rid, by_id, rid)

        prod = by_id["HB-XHS-SCREEN-OFFSITE-PRODUCT"]
        self.assertEqual(len(prod["samples"]), 2)
        self.assertEqual([s["label"] for s in prod["samples"]], ["图 1（p1.png）", "图 2（p2.png）"])
        self.assertNotIn("ocr_segments_s", prod["metrics"])

        src = by_id["CW-XHS-FILE-SOURCE"]
        self.assertEqual(src["samples"][0]["label"], "图 3（p3.png）")
        self.assertNotIn("ocr_segments_s", src["metrics"])

        nav = by_id["CW-PERSISTENT-COMMERCE-NAV"]
        self.assertEqual(nav["samples"][0]["label"], "图 3（p3.png）")
        self.assertNotIn("estimated_s", json.dumps(nav))

        md = preflight.to_md(r)
        self.assertNotRegex(md, r"\b00:\d{2}\b")
        self.assertNotIn("视频抽帧", md)
        self.assertNotIn("常规有效帧", md)

    def test_carousel_non_macos_degrades_gracefully(self):
        p1 = self.imgs / "1.png"
        p1.write_bytes(b"synthetic")
        out = self.tmp / "out.json"
        with mock.patch.object(core, "ocr_available", return_value=False):
            code = preflight.main(
                ["--images", str(self.imgs), "--data-dir", str(self.data), "--format", "json", "--out", str(out)]
            )
        self.assertEqual(code, 10)
        r = json.loads(out.read_text(encoding="utf-8"))
        self.assertEqual(r["mode"], "carousel")
        self.assertIn("images_ocr", r["missing_channels"])
        self.assertNotIn("desktop_edges", r["missing_channels"])
        edge_one = next(u for u in r["unchecked"] if u["rule_id"] == "CW-XHS-DESKTOP-EDGE")
        self.assertIn("图片数不足", edge_one["reason"])
        self.assertIn("--images-json", r["timings"]["images_ocr_skipped"])

        for name in ("2.png", "3.png"):
            (self.imgs / name).write_bytes(b"synthetic")
        out3 = self.tmp / "out3.json"
        with mock.patch.object(core, "ocr_available", return_value=False):
            code3 = preflight.main(
                ["--images", str(self.imgs), "--data-dir", str(self.data), "--format", "json", "--out", str(out3)]
            )
        self.assertEqual(code3, 10)
        r3 = json.loads(out3.read_text(encoding="utf-8"))
        self.assertEqual(r3["mode"], "carousel")
        self.assertIn("images_ocr", r3["missing_channels"])
        self.assertIn("desktop_edges", r3["missing_channels"])
        edge_three = next(u for u in r3["unchecked"] if u["rule_id"] == "CW-XHS-DESKTOP-EDGE")
        self.assertIn("缺少边缘采样数据", edge_three["reason"])
        self.assertNotIn("图片数不足", edge_three["reason"])
        md3 = preflight.to_md(r3)
        self.assertIn("桌面边缘", md3)
        self.assertIn("缺少边缘采样数据", md3)
        self.assertNotIn("图片数不足", md3)

    def test_carousel_edge_sampling_states(self):
        two = [
            {"image_index": 1, "filename": "1.png", "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]]},
            {"image_index": 2, "filename": "2.png", "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]]},
        ]
        f_two = self.tmp / "two.json"
        f_two.write_text(json.dumps(two, ensure_ascii=False), encoding="utf-8")
        r_two = json.loads(self.run_cli("--images-json", str(f_two), "--format", "json").stdout)
        self.assertEqual(r_two["missing_channels"], [])
        u_two = next(u for u in r_two["unchecked"] if u["rule_id"] == "CW-XHS-DESKTOP-EDGE")
        self.assertIn("图文图片数不足（少于 3 张）", u_two["reason"])

        partial = [
            {"image_index": 1, "filename": "1.png", "edge_candidates": {}, "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]]},
            {"image_index": 2, "filename": "2.png", "edge_candidates": {}, "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]]},
            {"image_index": 3, "filename": "3.png", "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]]},
        ]
        f_partial = self.tmp / "partial.json"
        f_partial.write_text(json.dumps(partial, ensure_ascii=False), encoding="utf-8")
        r_partial = json.loads(self.run_cli("--images-json", str(f_partial), "--format", "json").stdout)
        self.assertEqual(r_partial["missing_channels"], ["desktop_edges"])
        u_partial = next(u for u in r_partial["unchecked"] if u["rule_id"] == "CW-XHS-DESKTOP-EDGE")
        self.assertIn("边缘采样不足（少于 3 张）", u_partial["reason"])
        self.assertNotIn("图片数不足", u_partial["reason"])
        md_partial = preflight.to_md(r_partial)
        self.assertIn("未查通道 桌面边缘", md_partial)
        self.assertNotIn("未查通道 无", md_partial)

        full = [
            {"image_index": 1, "filename": "1.png", "edge_candidates": {}, "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]]},
            {"image_index": 2, "filename": "2.png", "edge_candidates": {}, "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]]},
            {"image_index": 3, "filename": "3.png", "edge_candidates": {}, "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]]},
        ]
        f_full = self.tmp / "full.json"
        f_full.write_text(json.dumps(full, ensure_ascii=False), encoding="utf-8")
        r_full = json.loads(self.run_cli("--images-json", str(f_full), "--format", "json").stdout)
        self.assertEqual(r_full["missing_channels"], [])
        self.assertFalse(any(u["rule_id"] == "CW-XHS-DESKTOP-EDGE" for u in r_full["unchecked"]))
        self.assertIn("未查通道 无", preflight.to_md(r_full))

    def test_carousel_save_images_ocr_roundtrip(self):
        p1 = self.imgs / "slide-1.png"
        p2 = self.imgs / "slide-2.png"
        p1.write_bytes(b"a")
        p2.write_bytes(b"b")
        saved = self.tmp / "saved.json"
        fake = [
            {"t": 0.0, "image_index": 1, "filename": "slide-1.png", "regular": True, "confidence": [0.95], "lines": [["Claude Code", [0.1, 0.2, 0.3, 0.05]]]},
            {"t": 1.0, "image_index": 2, "filename": "slide-2.png", "regular": True, "confidence": [0.91], "lines": [["微信文件", [0.1, 0.2, 0.2, 0.05]]]},
        ]
        out = self.tmp / "res.json"
        with mock.patch.object(core, "ocr_images", return_value=fake):
            code = preflight.main(
                ["--images", str(self.imgs), "--save-images-ocr", str(saved), "--data-dir", str(self.data), "--format", "json", "--out", str(out)]
            )
        self.assertEqual(code, 10)
        self.assertTrue(saved.exists())
        data = json.loads(saved.read_text(encoding="utf-8"))
        self.assertEqual(len(data), 2)
        self.assertEqual(data[1]["filename"], "slide-2.png")

    def test_annotate_images_does_not_write_to_source_dir(self):
        if not shutil.which("ffmpeg"):
            self.skipTest("需要 ffmpeg")
        img = self.imgs / "test.png"
        subprocess.run(
            ["ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=white:s=64x64", "-frames:v", "1", str(img)],
            check=True,
        )
        before = set(self.imgs.iterdir())
        frames = [{"t": 0.0, "image_index": 1, "filename": "test.png", "lines": []}]
        desktop_edges.annotate_images([img], frames)
        self.assertEqual(set(self.imgs.iterdir()), before)
        self.assertIn("edge_candidates", frames[0])


class TestDataDirAndUvEntrypoints(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="xhs-env-"))

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def test_default_data_dir_and_legacy_hint(self):
        fake_home = self.tmp / "home"
        legacy = fake_home / ".xhs-check"
        legacy.mkdir(parents=True)
        (legacy / "profile.json").write_text("{}", encoding="utf-8")
        env = {k: v for k, v in os.environ.items() if k not in ("XHS_CHECK_HOME", "OIL_PUBLISH_CHECK_HOME")}
        env["HOME"] = str(fake_home)

        doc = subprocess.run([PY, str(HERE / "setup.py"), "doctor"], env=env, capture_output=True, text=True)
        self.assertEqual(doc.returncode, 0, doc.stderr)
        report = json.loads(doc.stdout)
        expected_dir = str((fake_home / ".content-creator" / "xhs-check").resolve())
        self.assertEqual(report["data_dir"], expected_dir)
        self.assertIn(".xhs-check", report.get("legacy_data_dir_notice", ""))

        pre = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--title", "Claude Code 入门", "--format", "json"],
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(pre.returncode, 0, pre.stderr)
        r = json.loads(pre.stdout)
        self.assertEqual(r["data_dir"], expected_dir)
        self.assertIn(".xhs-check", r.get("legacy_data_dir_notice", ""))
        self.assertIn(".xhs-check", preflight.to_md(r))
        self.assertFalse((fake_home / ".content-creator" / "xhs-check").exists())

        pre_override = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--data-dir", str(legacy), "--title", "Claude Code 入门", "--format", "json"],
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(pre_override.returncode, 0, pre_override.stderr)
        r_override = json.loads(pre_override.stdout)
        self.assertEqual(r_override["data_dir"], str(legacy.resolve()))
        self.assertIsNone(r_override.get("legacy_data_dir_notice"))

    def test_empty_default_data_dir_shows_legacy_hint_until_populated(self):
        fake_home = self.tmp / "home_empty"
        legacy = fake_home / ".xhs-check"
        legacy.mkdir(parents=True)
        (legacy / "profile.json").write_text("{}", encoding="utf-8")
        default_dir = fake_home / ".content-creator" / "xhs-check"
        default_dir.mkdir(parents=True)
        env = {k: v for k, v in os.environ.items() if k not in ("XHS_CHECK_HOME", "OIL_PUBLISH_CHECK_HOME")}
        env["HOME"] = str(fake_home)

        doc = subprocess.run([PY, str(HERE / "setup.py"), "doctor"], env=env, capture_output=True, text=True)
        self.assertEqual(doc.returncode, 0, doc.stderr)
        report = json.loads(doc.stdout)
        self.assertIn(".xhs-check", report.get("legacy_data_dir_notice", ""))
        self.assertIn("为空目录", report.get("legacy_data_dir_notice", ""))

        pre = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--title", "Claude Code 入门", "--format", "json"],
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(pre.returncode, 0, pre.stderr)
        r = json.loads(pre.stdout)
        self.assertIn(".xhs-check", r.get("legacy_data_dir_notice", ""))
        self.assertIn("为空目录", r.get("legacy_data_dir_notice", ""))
        self.assertIn(".xhs-check", preflight.to_md(r))

        (default_dir / "profile.json").write_text("{}", encoding="utf-8")
        doc_filled = subprocess.run([PY, str(HERE / "setup.py"), "doctor"], env=env, capture_output=True, text=True)
        self.assertEqual(doc_filled.returncode, 0, doc_filled.stderr)
        self.assertNotIn("legacy_data_dir_notice", json.loads(doc_filled.stdout))

        pre_filled = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--title", "Claude Code 入门", "--format", "json"],
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(pre_filled.returncode, 0, pre_filled.stderr)
        r_filled = json.loads(pre_filled.stdout)
        self.assertIsNone(r_filled.get("legacy_data_dir_notice"))
        self.assertNotIn(".xhs-check", preflight.to_md(r_filled))

    @unittest.skipUnless(shutil.which("uv"), "需要 uv")
    def test_uv_run_script_all_four_entrypoints_from_other_cwd(self):
        fake_home = self.tmp / "uv_home"
        fake_home.mkdir()
        env = dict(os.environ, HOME=str(fake_home))

        p_doc = subprocess.run(
            ["uv", "run", "--script", str(HERE / "setup.py"), "doctor"],
            cwd=str(self.tmp),
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(p_doc.returncode, 0, p_doc.stderr)
        self.assertTrue(json.loads(p_doc.stdout)["python_ok"])

        p_pre = subprocess.run(
            ["uv", "run", "--script", str(HERE / "preflight_check.py"), "--title", "Claude Code 实测", "--format", "json"],
            cwd=str(self.tmp),
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(p_pre.returncode, 0, p_pre.stderr)
        self.assertEqual(json.loads(p_pre.stdout)["verdict"], "PASS")

        p_diag = subprocess.run(
            [
                "uv", "run", "--script", str(HERE / "diagnose_throttle.py"),
                "--views", "40", "--elapsed-hours", "8", "--history-views", "900,1000,1100",
                "--under-100", "--format", "json",
            ],
            cwd=str(self.tmp),
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(p_diag.returncode, 10, p_diag.stderr)
        diag_res = json.loads(p_diag.stdout)
        self.assertEqual(diag_res["level"], "suspected")
        self.assertIn("静默限流", diag_res["message"])

        p_rec = subprocess.run(
            [
                "uv", "run", "--script", str(HERE / "record_outcome.py"),
                "add", "--id", "uv-case-1", "--title", "测试登记", "--views", "500",
            ],
            cwd=str(self.tmp),
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(p_rec.returncode, 0, p_rec.stderr)
        self.assertTrue((fake_home / ".content-creator" / "xhs-check" / "cases.jsonl").exists())


if __name__ == "__main__":
    unittest.main()
