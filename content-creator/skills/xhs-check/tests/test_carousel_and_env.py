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


def make_icons(side: str, offset: int = 6):
    size = desktop_edges.SIZE
    rgb = bytearray(3 * size * size)
    for i in range(9):
        for x in range(offset, offset + 8):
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

    def test_screen_product_multiple_domains_skips_dev_url(self):
        slides = [
            {
                "image_index": 1,
                "filename": "multi-hit.png",
                "lines": [
                    ["github.com/acme/demo", [0.1, 0.1, 0.4, 0.03]],
                    ["https://shop.example/buy", [0.1, 0.2, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.3, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 2,
                "filename": "multi-bundle.png",
                "lines": [
                    ["github.com/acme/repo", [0.1, 0.1, 0.4, 0.03]],
                    ["other.example", [0.1, 0.2, 0.3, 0.03]],
                    ["shop.example", [0.1, 0.3, 0.3, 0.03]],
                    ["shop.example pro 配套工具", [0.1, 0.4, 0.5, 0.03]],
                ],
            },
            {
                "image_index": 3,
                "filename": "multi-non-product.png",
                "lines": [
                    ["github.com/acme/demo", [0.1, 0.1, 0.4, 0.03]],
                    ["docs.example.com", [0.1, 0.2, 0.3, 0.03]],
                    ["立即订阅", [0.1, 0.3, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 4,
                "filename": "multi-no-offer.png",
                "lines": [
                    ["github.com/acme/demo", [0.1, 0.1, 0.4, 0.03]],
                    ["shop.example", [0.1, 0.2, 0.3, 0.03]],
                ],
            },
        ]
        sj = self.tmp / "multi_domain.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--format", "json")
        self.assertEqual(p.returncode, 20, p.stderr)
        r = json.loads(p.stdout)
        prod = next(f for f in r["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        self.assertEqual([s["label"] for s in prod["samples"]], ["图 1（multi-hit.png）", "图 2（multi-bundle.png）"])
        self.assertTrue(prod["samples"][0]["text"].startswith("shop.example"))
        self.assertTrue(prod["samples"][1]["text"].startswith("shop.example"))

        video_frames = [
            {
                "t": 0.0,
                "regular": True,
                "lines": [
                    ["github.com/acme/demo", [0.1, 0.1, 0.4, 0.03]],
                    ["https://shop.example/buy", [0.1, 0.2, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.3, 0.2, 0.03]],
                ],
            },
        ]
        oj = self.tmp / "video_multi.json"
        oj.write_text(json.dumps(video_frames, ensure_ascii=False), encoding="utf-8")
        pv = self.run_cli("--ocr-json", str(oj), "--format", "json")
        self.assertEqual(pv.returncode, 20, pv.stderr)
        rv = json.loads(pv.stdout)
        vprod = next(f for f in rv["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        self.assertTrue(vprod["samples"][0]["text"].startswith("shop.example"))

    def test_carousel_desktop_edges_dedup_by_index_and_no_ratio_threshold(self):
        icons = make_icons("left")
        slides = [
            {
                "image_index": i,
                "filename": f"s-{i}.png",
                "t": 0.0,
                "edge_candidates": icons if i <= 3 else {},
                "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]],
            }
            for i in range(1, 12)
        ]
        sj = self.tmp / "eleven.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--format", "json")
        self.assertEqual(p.returncode, 10, p.stderr)
        r = json.loads(p.stdout)
        edge = next(f for f in r["findings"] if f["rule_id"] == "CW-XHS-DESKTOP-EDGE")
        expected_labels = ["图 1（s-1.png）", "图 2（s-2.png）", "图 3（s-3.png）"]
        self.assertEqual(edge["metrics"]["left"]["images"], expected_labels)
        self.assertEqual(edge["metrics"]["left"]["total"], 11)
        self.assertEqual(edge["samples"][0]["images"], expected_labels)
        md = preflight.to_md(r)
        for lbl in expected_labels:
            self.assertIn(lbl, md)

        slides_two = [
            {
                "image_index": i,
                "filename": f"s-{i}.png",
                "t": 0.0,
                "edge_candidates": icons if i <= 2 else {},
                "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]],
            }
            for i in range(1, 12)
        ]
        sj2 = self.tmp / "eleven_two.json"
        sj2.write_text(json.dumps(slides_two, ensure_ascii=False), encoding="utf-8")
        p2 = self.run_cli("--images-json", str(sj2), "--format", "json")
        self.assertEqual(p2.returncode, 0, p2.stderr)
        r2 = json.loads(p2.stdout)
        self.assertNotIn("CW-XHS-DESKTOP-EDGE", {f["rule_id"] for f in r2["findings"]})

    def test_carousel_cover_location_explicit_and_reused_slide_1(self):
        slides = [
            {"image_index": 1, "filename": "slide-1.png", "lines": [["跑出 10 万播放复盘", [0.1, 0.2, 0.5, 0.05]]]},
            {"image_index": 2, "filename": "slide-2.png", "lines": [["正常内页", [0.1, 0.2, 0.5, 0.05]]]},
        ]
        sj = self.tmp / "reused_cover.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--format", "json")
        self.assertEqual(p.returncode, 0, p.stderr)
        r = json.loads(p.stdout)
        cov = next(f for f in r["findings"] if f["rule_id"] == "HY-COVER-PERFORMANCE")
        self.assertEqual(cov["samples"][0]["scope"], "cover")
        self.assertEqual(cov["samples"][0]["image_index"], 1)
        self.assertEqual(cov["samples"][0]["filename"], "slide-1.png")
        self.assertEqual(cov["samples"][0]["label"], "图 1（slide-1.png）")
        self.assertIsNone(cov["samples"][0]["t"])
        self.assertIsNone(cov["samples"][0]["time_s"])
        md = preflight.to_md(r)
        self.assertIn("封面 图 1（slide-1.png）", md)
        self.assertNotRegex(md, r"\b00:\d{2}\b")

        plain_slides = [
            {"image_index": 1, "filename": "s1.png", "lines": [["普通封面", [0.1, 0.2, 0.5, 0.05]]]},
        ]
        explicit_cover = [{"t": 0.0, "lines": [["加我微信领取完整源码", [0.1, 0.2, 0.5, 0.05]]]}]
        psj = self.tmp / "plain.json"
        ecj = self.tmp / "explicit_cover.json"
        psj.write_text(json.dumps(plain_slides, ensure_ascii=False), encoding="utf-8")
        ecj.write_text(json.dumps(explicit_cover, ensure_ascii=False), encoding="utf-8")
        pe = self.run_cli("--images-json", str(psj), "--cover-json", str(ecj), "--format", "json")
        self.assertEqual(pe.returncode, 20, pe.stderr)
        re_ = json.loads(pe.stdout)
        trade = next(f for f in re_["findings"] if f["rule_id"] == "HB-OFFSITE-TRADE-GUIDE")
        cov_sample = next(s for s in trade["samples"] if s["scope"] == "cover")
        self.assertIsNone(cov_sample["t"])
        self.assertIsNone(cov_sample["time_s"])
        md_e = preflight.to_md(re_)
        self.assertIn("封面", md_e)
        self.assertNotRegex(md_e, r"\b00:\d{2}\b")

    def test_carousel_retains_all_hit_images_without_truncation(self):
        slides = [
            {"image_index": 1, "filename": "s1.png", "lines": [["普通封面", [0.1, 0.2, 0.4, 0.05]]]},
            *[
                {
                    "image_index": i,
                    "filename": f"s{i}.png",
                    "lines": [
                        ["加我微信领取", [0.1, 0.2, 0.4, 0.05]],
                        ["付费文章", [0.1, 0.3, 0.4, 0.05]],
                        ["限时免费", [0.1, 0.4, 0.4, 0.05]],
                    ],
                }
                for i in range(2, 11)
            ],
        ]
        sj = self.tmp / "ten.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--desc", "评论区领教程", "--format", "json")
        self.assertEqual(p.returncode, 20, p.stderr)
        r = json.loads(p.stdout)
        expected = [f"图 {i}（s{i}.png）" for i in range(2, 11)]
        for rid in ("HB-OFFSITE-TRADE-GUIDE", "HY-PAYWALL-SCREEN", "CW-XHS-HARD-AD-COMBO"):
            f = next(x for x in r["findings"] if x["rule_id"] == rid)
            labels = [s["label"] for s in f["samples"] if s.get("label")]
            for lbl in expected:
                self.assertIn(lbl, labels, f"{rid} 缺少 {lbl}")
        md = preflight.to_md(r)
        self.assertIn("图 10（s10.png）", md)
        self.assertIn("、".join(expected), md)

    def test_screen_product_skips_full_wl_dev_urls_and_keeps_commercial_domain(self):
        slides = [
            {
                "image_index": 1,
                "filename": "hf-and-shop.png",
                "lines": [
                    ["huggingface.co/acme/model", [0.1, 0.1, 0.4, 0.03]],
                    ["https://shop.example/buy", [0.1, 0.2, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.3, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 2,
                "filename": "vercel-and-shop.png",
                "lines": [
                    ["acme.vercel.app/demo", [0.1, 0.1, 0.4, 0.03]],
                    ["https://shop.example/buy", [0.1, 0.2, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.3, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 3,
                "filename": "hf-only.png",
                "lines": [
                    ["huggingface.co/acme/model", [0.1, 0.1, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.2, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 4,
                "filename": "vercel-only.png",
                "lines": [
                    ["acme.vercel.app", [0.1, 0.1, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.2, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 5,
                "filename": "fake-hf.png",
                "lines": [
                    ["fake-huggingface.co", [0.1, 0.1, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.2, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 6,
                "filename": "evil-vercel.png",
                "lines": [
                    ["evilvercel.app", [0.1, 0.1, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.2, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 7,
                "filename": "npm-store.png",
                "lines": [
                    ["npm-store.example", [0.1, 0.1, 0.4, 0.03]],
                    ["立即订阅", [0.1, 0.2, 0.2, 0.03]],
                ],
            },
            {
                "image_index": 8,
                "filename": "both-dev-and-bundle.png",
                "lines": [
                    ["huggingface.co", [0.1, 0.1, 0.3, 0.03]],
                    ["acme.vercel.app", [0.1, 0.2, 0.3, 0.03]],
                    ["shop.example", [0.1, 0.3, 0.3, 0.03]],
                    ["shop.example pro 配套工具", [0.1, 0.4, 0.5, 0.03]],
                ],
            },
        ]
        sj = self.tmp / "wl_dev_urls.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--format", "json")
        self.assertEqual(p.returncode, 20, p.stderr)
        r = json.loads(p.stdout)
        self.assertIn("WL-DEV-URLS", {f["rule_id"] for f in r["whitelisted"]})
        prod = next(f for f in r["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        expected = [
            ("图 1（hf-and-shop.png）", "shop.example"),
            ("图 2（vercel-and-shop.png）", "shop.example"),
            ("图 5（fake-hf.png）", "fake-huggingface.co"),
            ("图 6（evil-vercel.png）", "evilvercel.app"),
            ("图 7（npm-store.png）", "npm-store.example"),
            ("图 8（both-dev-and-bundle.png）", "shop.example"),
        ]
        self.assertEqual([(s["label"], s["text"].split(" · ")[0]) for s in prod["samples"]], expected)

    def test_carousel_desktop_edges_merges_multiple_qualified_groups_per_side(self):
        group_a = {k: v for k, v in make_icons("left", offset=4).items() if k == "left-4"}
        group_b = {k: v for k, v in make_icons("left", offset=16).items() if k == "left-16"}
        group_c = {k: v for k, v in make_icons("left", offset=28).items() if k == "left-28"}
        slides = []
        for i in range(1, 9):
            cands = {}
            if i in (1, 2, 3, 4):
                cands.update(group_a)
            if i in (3, 5, 6):
                cands.update(group_b)
            if i in (7, 8):
                cands.update(group_c)
            slides.append({
                "image_index": i,
                "filename": f"s-{i}.png",
                "edge_candidates": cands,
                "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]],
            })
        sj = self.tmp / "multi_group_edges.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--format", "json")
        self.assertEqual(p.returncode, 10, p.stderr)
        r = json.loads(p.stdout)
        edge = next(f for f in r["findings"] if f["rule_id"] == "CW-XHS-DESKTOP-EDGE")
        expected = [f"图 {i}（s-{i}.png）" for i in range(1, 7)]
        self.assertEqual(edge["metrics"]["left"]["images"], expected)
        self.assertEqual(edge["metrics"]["left"]["total"], 8)
        self.assertEqual(edge["samples"][0]["images"], expected)
        md = preflight.to_md(r)
        for lbl in expected:
            self.assertIn(lbl, md)
        self.assertNotIn("图 7（s-7.png）", md)
        self.assertNotIn("图 8（s-8.png）", md)

        two_each = []
        for i in range(1, 5):
            cands = group_a if i <= 2 else group_b
            two_each.append({
                "image_index": i,
                "filename": f"u-{i}.png",
                "edge_candidates": cands,
                "lines": [["普通内容", [0.1, 0.2, 0.3, 0.05]]],
            })
        sj2 = self.tmp / "two_each_edges.json"
        sj2.write_text(json.dumps(two_each, ensure_ascii=False), encoding="utf-8")
        p2 = self.run_cli("--images-json", str(sj2), "--format", "json")
        self.assertEqual(p2.returncode, 0, p2.stderr)
        self.assertNotIn("CW-XHS-DESKTOP-EDGE", {f["rule_id"] for f in json.loads(p2.stdout)["findings"]})

    def test_carousel_concept_groups_retains_all_hit_images_and_counts_distinct_groups(self):
        slides = [
            {"image_index": 1, "filename": "s1.png", "lines": [["普通封面", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 2, "filename": "s2.png", "lines": [["自动生产", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 3, "filename": "s3.png", "lines": [["自动分发", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 4, "filename": "s4.png", "lines": [["爆款调研", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 5, "filename": "s5.png", "lines": [["无人值守定时任务", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 6, "filename": "s6.png", "lines": [["自动多平台发布", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 7, "filename": "s7.png", "lines": [["低粉爆款", [0.1, 0.2, 0.4, 0.05]]]},
        ]
        sj = self.tmp / "concept_seven.json"
        sj.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        p = self.run_cli("--images-json", str(sj), "--format", "json")
        self.assertEqual(p.returncode, 10, p.stderr)
        r = json.loads(p.stdout)
        hit = next(f for f in r["findings"] if f["rule_id"] == "HR-AI-UNATTENDED-PIPELINE")
        self.assertEqual(hit["metrics"]["n_groups"], 3)
        self.assertEqual(len(hit["metrics"]["groups_hit"]), 3)
        expected = [f"图 {i}（s{i}.png）" for i in range(2, 8)]
        labels = [s["label"] for s in hit["samples"]]
        for lbl in expected:
            self.assertIn(lbl, labels)
        md = preflight.to_md(r)
        for lbl in expected:
            self.assertIn(lbl, md)

        two_groups = [
            {"image_index": 1, "filename": "g1.png", "lines": [["自动生产", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 2, "filename": "g2.png", "lines": [["自动分发", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 3, "filename": "g3.png", "lines": [["无人值守定时任务", [0.1, 0.2, 0.4, 0.05]]]},
            {"image_index": 4, "filename": "g4.png", "lines": [["自动多平台发布", [0.1, 0.2, 0.4, 0.05]]]},
        ]
        sj2 = self.tmp / "concept_two_groups.json"
        sj2.write_text(json.dumps(two_groups, ensure_ascii=False), encoding="utf-8")
        p2 = self.run_cli("--images-json", str(sj2), "--format", "json")
        r2 = json.loads(p2.stdout)
        self.assertNotIn("HR-AI-UNATTENDED-PIPELINE", {f["rule_id"] for f in r2["findings"]})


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

    def test_legacy_env_ignored_with_non_blocking_hint(self):
        fake_home = self.tmp / "home_env"
        old_dir = self.tmp / "old_env_data"
        old_dir.mkdir(parents=True)
        (old_dir / "profile.json").write_text("{}", encoding="utf-8")
        default_dir = fake_home / ".content-creator" / "xhs-check"
        default_dir.mkdir(parents=True)
        (default_dir / "profile.json").write_text("{}", encoding="utf-8")

        env = {k: v for k, v in os.environ.items() if k not in ("XHS_CHECK_HOME", "OIL_PUBLISH_CHECK_HOME")}
        env["HOME"] = str(fake_home)
        env["OIL_PUBLISH_CHECK_HOME"] = str(old_dir)

        doc = subprocess.run([PY, str(HERE / "setup.py"), "doctor"], env=env, capture_output=True, text=True)
        self.assertEqual(doc.returncode, 0, doc.stderr)
        report = json.loads(doc.stdout)
        self.assertEqual(report["data_dir"], str(default_dir.resolve()))
        self.assertIn("OIL_PUBLISH_CHECK_HOME", report.get("legacy_data_dir_notice", ""))

        pre = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--title", "Claude Code 入门", "--format", "json"],
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(pre.returncode, 0, pre.stderr)
        r = json.loads(pre.stdout)
        self.assertEqual(r["data_dir"], str(default_dir.resolve()))
        self.assertIn("OIL_PUBLISH_CHECK_HOME", r.get("legacy_data_dir_notice", ""))
        self.assertIn("OIL_PUBLISH_CHECK_HOME", preflight.to_md(r))

        env_new = dict(env, XHS_CHECK_HOME=str(self.tmp / "new_home"))
        pre_new = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--title", "Claude Code 入门", "--format", "json"],
            env=env_new,
            capture_output=True,
            text=True,
        )
        self.assertEqual(pre_new.returncode, 0, pre_new.stderr)
        r_new = json.loads(pre_new.stdout)
        self.assertEqual(r_new["data_dir"], str((self.tmp / "new_home").resolve()))
        self.assertIsNone(r_new.get("legacy_data_dir_notice"))

        pre_flag = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--data-dir", str(old_dir), "--title", "Claude Code 入门", "--format", "json"],
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(pre_flag.returncode, 0, pre_flag.stderr)
        r_flag = json.loads(pre_flag.stdout)
        self.assertEqual(r_flag["data_dir"], str(old_dir.resolve()))
        self.assertIsNone(r_flag.get("legacy_data_dir_notice"))

    def test_plugin_root_is_read_only_for_all_outputs(self):
        plugin_root = SKILL.parent.parent
        self.assertEqual(core.PLUGIN_ROOT, plugin_root)
        self.assertTrue((core.PLUGIN_ROOT / ".claude-plugin").is_dir())

        plugin_target = plugin_root / "__xhs_check_ro_test_output__"
        plugin_data = plugin_root / "__xhs_check_ro_test_data__"
        self.assertFalse(plugin_target.exists())
        self.assertFalse(plugin_data.exists())

        with self.assertRaises(ValueError):
            core.DataDir(plugin_data)

        safe_data = self.tmp / "safe_data"
        safe_data.mkdir()
        (safe_data / "cases.jsonl").write_text("", encoding="utf-8")
        slides = self.tmp / "s.json"
        slides.write_text(json.dumps([{"image_index": 1, "filename": "1.png", "lines": []}]), encoding="utf-8")
        cover = self.tmp / "c.json"
        cover.write_text(json.dumps([{"t": 0.0, "lines": []}]), encoding="utf-8")

        for args in (
            ("--data-dir", str(plugin_data), "--title", "x"),
            ("--data-dir", str(safe_data), "--title", "x", "--out", str(plugin_target / "r.md")),
            ("--data-dir", str(safe_data), "--ocr-json", str(slides), "--save-ocr", str(plugin_target / "ocr.json")),
            ("--data-dir", str(safe_data), "--images-json", str(slides), "--save-images-ocr", str(plugin_target / "imgs.json")),
            ("--data-dir", str(safe_data), "--cover-json", str(cover), "--save-cover-ocr", str(plugin_target / "cov.json")),
            ("--data-dir", str(safe_data), "--title", "x", "--export-review-pack", str(plugin_target / "pack")),
        ):
            with self.subTest(preflight_args=args):
                p = subprocess.run([PY, str(HERE / "preflight_check.py"), *args], capture_output=True, text=True)
                self.assertEqual(p.returncode, 2, p.stdout + p.stderr)
                self.assertFalse(plugin_target.exists())
                self.assertFalse(plugin_data.exists())

        for args in (
            ("--cases", str(plugin_data / "cases.jsonl"), "add", "--id", "c1", "--title", "x"),
            ("--data-dir", str(safe_data), "recalibrate", "--out-dir", str(plugin_target / "cal")),
            (
                "--data-dir", str(safe_data), "propose-rule",
                "--rule-id", "HY-RO-TEST", "--title", "只读拦截测试",
                "--platforms", "xhs", "--scope", "title", "--pattern", "测试词",
                "--observation", "合成单测观察", "--throttled-topics", "2", "--ok-topics", "5",
                "--out-dir", str(plugin_target / "prop"),
            ),
        ):
            with self.subTest(record_args=args):
                p = subprocess.run([PY, str(HERE / "record_outcome.py"), *args], capture_output=True, text=True)
                self.assertEqual(p.returncode, 2, p.stdout + p.stderr)
                self.assertFalse(plugin_target.exists())
                self.assertFalse(plugin_data.exists())

        plugin_cache = plugin_root / "__xhs_check_ro_test_cache__"
        self.assertFalse(plugin_cache.exists())
        try:
            with mock.patch.dict(os.environ, {"OPC_CACHE_DIR": str(plugin_cache)}):
                with self.assertRaises(ValueError):
                    core._cache_dir()
                with self.assertRaises(ValueError):
                    core.ocr_binary()
                self.assertFalse(plugin_cache.exists())
            env_cache = dict(os.environ, OPC_CACHE_DIR=str(plugin_cache))
            p_cache = subprocess.run(
                [PY, str(HERE / "preflight_check.py"), "--data-dir", str(safe_data), "--title", "x"],
                env=env_cache,
                capture_output=True,
                text=True,
            )
            self.assertEqual(p_cache.returncode, 2, p_cache.stdout + p_cache.stderr)
            self.assertIn("插件目录", p_cache.stderr)
            self.assertFalse(plugin_cache.exists())
        finally:
            shutil.rmtree(plugin_cache, ignore_errors=True)

    def test_cases_flag_does_not_override_data_dir(self):
        fake_home = self.tmp / "cases_home"
        default_dir = fake_home / ".content-creator" / "xhs-check"
        default_dir.mkdir(parents=True)
        (default_dir / "profile.json").write_text(
            json.dumps({
                "own_brands": ["DefaultBrand"],
                "brand_blocked_platforms": ["bilibili"],
                "status_thresholds": {"viral": 400, "normal": 100},
            }),
            encoding="utf-8",
        )
        legacy = fake_home / ".xhs-check"
        legacy.mkdir(parents=True)
        other_dir = self.tmp / "other_cases_dir"
        other_dir.mkdir(parents=True)
        other_cases = other_dir / "cases.jsonl"
        other_cases.write_text("", encoding="utf-8")
        (other_dir / "profile.json").write_text(
            json.dumps({
                "own_brands": ["OtherBrand"],
                "brand_blocked_platforms": ["bilibili"],
                "status_thresholds": {"viral": 99999, "normal": 50000},
            }),
            encoding="utf-8",
        )

        env = {k: v for k, v in os.environ.items() if k not in ("XHS_CHECK_HOME", "OIL_PUBLISH_CHECK_HOME")}
        env["HOME"] = str(fake_home)

        p_def = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--cases", str(other_cases), "--platform", "bilibili",
             "--desc", "完整内容在 DefaultBrand", "--format", "json"],
            env=env, capture_output=True, text=True,
        )
        self.assertEqual(p_def.returncode, 20, p_def.stdout + p_def.stderr)
        r_def = json.loads(p_def.stdout)
        self.assertEqual(r_def["data_dir"], str(default_dir.resolve()))
        self.assertIn("HB-OWN-BRAND-BLOCKED-PLATFORM-TEXT", {f["rule_id"] for f in r_def["findings"]})

        p_other = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--cases", str(other_cases), "--platform", "bilibili",
             "--desc", "完整内容在 OtherBrand", "--format", "json"],
            env=env, capture_output=True, text=True,
        )
        self.assertEqual(p_other.returncode, 0, p_other.stdout + p_other.stderr)
        self.assertNotIn("HB-OWN-BRAND-BLOCKED-PLATFORM-TEXT", {f["rule_id"] for f in json.loads(p_other.stdout)["findings"]})

        env_xhs = dict(env, XHS_CHECK_HOME=str(self.tmp / "env_dir"))
        p_env = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--cases", str(other_cases), "--title", "test", "--format", "json"],
            env=env_xhs, capture_output=True, text=True,
        )
        self.assertEqual(p_env.returncode, 0, p_env.stderr)
        self.assertEqual(json.loads(p_env.stdout)["data_dir"], str((self.tmp / "env_dir").resolve()))

        flag_dir = self.tmp / "flag_dir"
        p_flag = subprocess.run(
            [PY, str(HERE / "preflight_check.py"), "--data-dir", str(flag_dir), "--cases", str(other_cases),
             "--title", "test", "--format", "json"],
            env=env_xhs, capture_output=True, text=True,
        )
        self.assertEqual(p_flag.returncode, 0, p_flag.stderr)
        self.assertEqual(json.loads(p_flag.stdout)["data_dir"], str(flag_dir.resolve()))

        p_add = subprocess.run(
            [PY, str(HERE / "record_outcome.py"), "--cases", str(other_cases), "add",
             "--id", "c1", "--title", "测试阈值", "--views", "500"],
            env=env, capture_output=True, text=True,
        )
        self.assertEqual(p_add.returncode, 0, p_add.stderr)
        row = core.load_cases(other_cases)[0]
        self.assertEqual(row["status"], "viral")

        p_cal = subprocess.run(
            [PY, str(HERE / "record_outcome.py"), "--cases", str(other_cases), "recalibrate"],
            env=env, capture_output=True, text=True,
        )
        self.assertEqual(p_cal.returncode, 0, p_cal.stderr)
        self.assertTrue((default_dir / "calibration").exists())
        self.assertFalse((other_dir / "calibration").exists())


class TestScreenUrlCalibrationAndReadOnly(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="xhs-screen-cal-"))
        self.data = self.tmp / "data"
        self.data.mkdir()
        (self.data / "cases.jsonl").write_text("", encoding="utf-8")
        (self.data / "profile.json").write_text("{}", encoding="utf-8")

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _run_ocr_json(self, frames, *extra):
        ocr_file = self.tmp / "ocr.json"
        ocr_file.write_text(json.dumps(frames, ensure_ascii=False), encoding="utf-8")
        out_file = self.tmp / "report.json"
        code = preflight.main([
            "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
            "--commercial-mode", "pugongying", "--ocr-json", str(ocr_file),
            "--format", "json", "--out", str(out_file), *extra,
        ])
        return code, json.loads(out_file.read_text(encoding="utf-8"))

    @staticmethod
    def _shifted_icons(side: str, offset: int, y_start: int, color_shift: int = 0, count: int = 9):
        size = desktop_edges.SIZE
        rgb = bytearray(3 * size * size)
        for i in range(count):
            for x in range(offset, offset + 8):
                for y in range(y_start + i * 20, y_start + 10 + i * 20):
                    index = y * size + x if side == "left" else (size - 1 - x) * size + y
                    rgb[3 * index + ((i + color_shift) % 3)] = 255
        return desktop_edges.edge_candidates(bytes(rgb))

    def test_screen_product_splits_urls_on_cjk_punctuation(self):
        for sep in ("，", "、", "；", "。"):
            with self.subTest(sep=sep):
                frames = [{"t": 0.0, "lines": [[f"github.com/foo/bar{sep}shop.example", [.1, .2, .6, .03]],
                                               ["立即订阅", [.1, .3, .2, .03]]]}]
                code, r = self._run_ocr_json(frames)
                self.assertEqual(code, 20)
                hit = next(f for f in r["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn("shop.example", hit["samples"][0]["text"])
        clean_frames = [{"t": 0.0, "lines": [["github.com/foo/bar，docs.example/guide", [.1, .2, .6, .03]],
                                             ["立即订阅", [.1, .3, .2, .03]]]}]
        code, r = self._run_ocr_json(clean_frames)
        self.assertEqual(code, 0)
        self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in r["findings"]})

    def test_workspace_nav_does_not_suppress_explicit_buy_on_commercial_domain(self):
        blocked_cases = [
            ["shop.example", "Issues", "立即订阅"],
            ["github.com/foo/bar", "shop.example", "Issues", "Buy now"],
            ["shop.example", "Pull requests", "立即购买"],
        ]
        for lines in blocked_cases:
            with self.subTest(blocked=lines):
                frames = [{"t": 0.0, "lines": [[t, [.1, .2 + i * .05, .4, .03]] for i, t in enumerate(lines)]}]
                code, r = self._run_ocr_json(frames)
                self.assertEqual(code, 20)
                self.assertIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in r["findings"]})
        allowed_cases = [
            ["github.com/foo/bar", "Issues", "立即订阅"],
            ["github.com/foo/bar", "Issues", "README.md"],
            ["assistant.example", "ChatGPT Pro →", "New chat"],
            ["editor.example", "Cursor Pro →", "Source Control"],
        ]
        for lines in allowed_cases:
            with self.subTest(allowed=lines):
                frames = [{"t": 0.0, "lines": [[t, [.1, .2 + i * .05, .4, .03]] for i, t in enumerate(lines)]}]
                code, r = self._run_ocr_json(frames)
                self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in r["findings"]})

    def test_overlapping_icon_groups_on_same_scanline_preserve_all_images(self):
        group_a = self._shifted_icons("left", offset=6, y_start=60)
        group_b = self._shifted_icons("left", offset=6, y_start=80)
        frames = [
            {"image_index": i, "edge_candidates": group_a if i <= 3 else group_b}
            for i in range(1, 7)
        ]
        res = list(desktop_edges.persistent_edges(frames, {"min_frames": 3, "min_ratio": 0.3}, carousel=True))
        self.assertEqual(res, [("left", [1, 2, 3, 4, 5, 6], 6)])

        same_color_overlap = self._shifted_icons("left", offset=6, y_start=120)
        frames_same = [
            {"image_index": i, "edge_candidates": group_a if i <= 3 else same_color_overlap}
            for i in range(1, 7)
        ]
        res_same = list(desktop_edges.persistent_edges(frames_same, {"min_frames": 3, "min_ratio": 0.3}, carousel=True))
        self.assertEqual(res_same, [("left", [1, 2, 3, 4, 5, 6], 6)])

        frames_short = [
            {"image_index": i, "edge_candidates": group_a if i <= 3 else group_b}
            for i in range(1, 6)
        ]
        res_short = list(desktop_edges.persistent_edges(frames_short, {"min_frames": 3, "min_ratio": 0.3}, carousel=True))
        self.assertEqual(res_short, [("left", [1, 2, 3], 5)])

    def test_recalibrate_shares_dev_url_whitelist_with_preflight(self):
        import record_outcome as ro
        rules = core.load_rules(RULES)
        corpus_dir = self.data / "corpus"
        samples = [
            ("c-hf", "huggingface.co/acme/model", "立即订阅", "normal", False),
            ("c-vercel", "acme.vercel.app", "Buy now", "normal", False),
            ("c-shop", "shop.example", "立即订阅", "throttled", True),
        ]
        cases = []
        for idx, (cid, url, cta, status, expect_hit) in enumerate(samples):
            frames = [{"t": 0.0, "regular": True, "lines": [[url, [.1, .2, .5, .03]], [cta, [.1, .3, .2, .03]]]}]
            code, r = self._run_ocr_json(frames)
            hit_pre = "HB-XHS-SCREEN-OFFSITE-PRODUCT" in {f["rule_id"] for f in r["findings"]}
            self.assertEqual(hit_pre, expect_hit, cid)
            doc = core.Doc(title=cid, platform="xhs", ocr=frames, commercial_mode="pugongying")
            ref = core.save_corpus(cid, doc, corpus_dir)
            cases.append({
                "id": cid, "topic_key": cid, "platform": "xhs", "account": "default",
                "title": cid, "status": status, "published_at": f"2026-12-0{idx + 1}T10:00+08:00",
                "receipt_verified": True, "commercial_mode": "pugongying", "corpus_ref": ref,
            })
        metrics = ro.rule_metrics(rules, cases, corpus_dir, platform="xhs")
        m = metrics["HB-XHS-SCREEN-OFFSITE-PRODUCT"]
        self.assertEqual(m["ok_hits"], 0)
        self.assertEqual(m["throttled_topic_hits"], 1)

    def test_heuristic_rules_capped_at_70_when_calibrated_and_85_for_platform_text(self):
        (self.data / "profile.json").write_text(json.dumps({"own_brands": ["Acme"]}), encoding="utf-8")
        icons = self._shifted_icons("left", offset=6, y_start=60)
        frames = [
            {"t": float(i * 3), "regular": True, "edge_candidates": icons,
             "lines": [["微信文件", [.4, .3, .1, .03]]]}
            for i in range(4)
        ]
        _, r_uncal = self._run_ocr_json(frames, "--title", "邀请支持 Acme 订阅")
        caps_uncal = {f["rule_id"]: f["confidence_cap_pct"] for f in r_uncal["findings"]}
        self.assertEqual(caps_uncal["CW-XHS-DESKTOP-EDGE"], 50)
        self.assertEqual(caps_uncal["CW-XHS-FILE-SOURCE"], 50)
        self.assertEqual(caps_uncal["HB-OFFSITE-TRADE-GUIDE"], 85)

        cal_dir = self.data / "calibration"
        cal_dir.mkdir(parents=True, exist_ok=True)
        (cal_dir / "state.json").write_text(json.dumps({
            "metrics_by_platform": {"xhs": {
                "CW-XHS-DESKTOP-EDGE": {"n_throttled_topics": 3},
                "CW-XHS-FILE-SOURCE": {"n_throttled_topics": 3},
                "HB-OFFSITE-TRADE-GUIDE": {"n_throttled_topics": 3},
            }}
        }), encoding="utf-8")
        _, r_cal = self._run_ocr_json(frames, "--title", "邀请支持 Acme 订阅")
        caps_cal = {f["rule_id"]: f["confidence_cap_pct"] for f in r_cal["findings"]}
        self.assertEqual(caps_cal["CW-XHS-DESKTOP-EDGE"], 70)
        self.assertEqual(caps_cal["CW-XHS-FILE-SOURCE"], 70)
        self.assertEqual(caps_cal["HB-OFFSITE-TRADE-GUIDE"], 85)

    def test_entry_scripts_do_not_write_pycache(self):
        skill_copy = self.tmp / "skill_copy"
        shutil.copytree(SKILL, skill_copy, ignore=shutil.ignore_patterns("__pycache__", "*.pyc"))
        scripts = skill_copy / "scripts"
        env = {k: v for k, v in os.environ.items() if k != "PYTHONDONTWRITEBYTECODE"}
        commands = [
            [PY, str(scripts / "preflight_check.py"), "--data-dir", str(self.data), "--title", "test", "--format", "json"],
            [PY, str(scripts / "setup.py"), "--data-dir", str(self.data), "doctor"],
            [PY, str(scripts / "diagnose_throttle.py"), "--help"],
            [PY, str(scripts / "record_outcome.py"), "--help"],
        ]
        for cmd in commands:
            p = subprocess.run(cmd, env=env, capture_output=True, text=True)
            self.assertEqual(p.returncode, 0, f"{cmd}: {p.stderr}")
        self.assertEqual(list(skill_copy.rglob("__pycache__")), [])
        self.assertEqual(list(skill_copy.rglob("*.pyc")), [])


class TestUrlBoundaryAndEdgeOverlap(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="xhs-url-edge-"))
        self.data = self.tmp / "data"
        self.data.mkdir()
        (self.data / "cases.jsonl").write_text("", encoding="utf-8")
        (self.data / "profile.json").write_text("{}", encoding="utf-8")

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _run_ocr_json(self, frames, *extra):
        ocr_file = self.tmp / "ocr.json"
        ocr_file.write_text(json.dumps(frames, ensure_ascii=False), encoding="utf-8")
        out_file = self.tmp / "report.json"
        code = preflight.main([
            "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
            "--commercial-mode", "pugongying", "--ocr-json", str(ocr_file),
            "--format", "json", "--out", str(out_file), *extra,
        ])
        return code, json.loads(out_file.read_text(encoding="utf-8"))

    @staticmethod
    def _shifted_icons(side: str, offset: int, y_start: int, color_shift: int = 0, count: int = 9):
        size = desktop_edges.SIZE
        rgb = bytearray(3 * size * size)
        for i in range(count):
            for x in range(offset, offset + 8):
                for y in range(y_start + i * 20, y_start + 10 + i * 20):
                    index = y * size + x if side == "left" else (size - 1 - x) * size + y
                    rgb[3 * index + ((i + color_shift) % 3)] = 255
        return desktop_edges.edge_candidates(bytes(rgb))

    def test_fullwidth_url_delimiters_split_urls_and_keep_ascii_queries(self):
        for sep in ("？", "！", "﹖", "﹗", "／", "＆", "＝", "＃"):
            with self.subTest(sep=sep):
                frames = [{"t": 0.0, "lines": [[f"github.com/foo/bar{sep}shop.example", [.1, .2, .6, .03]],
                                               ["立即订阅", [.1, .3, .2, .03]]]}]
                code, r = self._run_ocr_json(frames)
                self.assertEqual(code, 20)
                hit = next(f for f in r["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn("shop.example", hit["samples"][0]["text"])

        mixed_frames = [
            {"t": 0.0, "lines": [["https://github.com/foo/bar?tab=readme？https://shop.example/a?x=1", [.1, .2, .6, .03]],
                                 ["立即订阅", [.1, .3, .2, .03]]]},
        ]
        code, r = self._run_ocr_json(mixed_frames)
        self.assertEqual(code, 20)
        hit = next(f for f in r["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        self.assertIn("shop.example", hit["samples"][0]["text"])

        rules = core.load_rules(RULES)
        prod_rule = next(x for x in rules["rules"] if x["id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        domain_rx = core._rx(prod_rule["signal_groups"]["domain"])
        ascii_url = core._norm_for_url("https://example.com/a?x=1")
        self.assertEqual([m.group() for m in domain_rx.finditer(ascii_url)], ["example.com/a?x=1"])
        split_url = core._norm_for_url("https://github.com/foo/bar？https://example.com/a?x=1")
        self.assertEqual(
            [m.group() for m in domain_rx.finditer(split_url)],
            ["github.com/foo/bar", "example.com/a?x=1"],
        )

        allowed_frames = [
            {"t": 0.0, "lines": [["https://github.com/foo/bar?x=1", [.1, .2, .5, .03]],
                                 ["立即订阅", [.1, .3, .2, .03]]]},
            {"t": 3.0, "lines": [["github.com/foo/bar？docs.example/guide", [.1, .2, .5, .03]],
                                 ["立即订阅", [.1, .3, .2, .03]]]},
        ]
        code, r = self._run_ocr_json(allowed_frames)
        self.assertEqual(code, 0)
        self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in r["findings"]})

    def test_official_npm_domains_exempted_while_lookalikes_blocked(self):
        exempt_urls = [
            "www.npmjs.com/package/react",
            "npmjs.com/package/typescript",
            "registry.npmjs.org",
            "https://registry.npmjs.org/react/-/react-18.2.0.tgz",
        ]
        for url in exempt_urls:
            with self.subTest(exempt=url):
                frames = [{"t": 0.0, "lines": [[url, [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}]
                code, r = self._run_ocr_json(frames)
                self.assertEqual(code, 0)
                self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in r["findings"]})

        mixed_cases = [
            ["www.npmjs.com/package/react", "https://shop.example/buy", "立即订阅"],
            ["registry.npmjs.org", "https://shop.example/buy", "立即订阅"],
        ]
        for lines in mixed_cases:
            with self.subTest(mixed=lines):
                frames = [{"t": 0.0, "lines": [[t, [.1, .2 + i * .05, .5, .03]] for i, t in enumerate(lines)]}]
                code, r = self._run_ocr_json(frames)
                self.assertEqual(code, 20)
                hit = next(f for f in r["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn("shop.example", hit["samples"][0]["text"])

        blocked_urls = [
            "npm-store.example",
            "fake-npmjs.com",
            "evilnpmjs.com",
            "npmjs.com.shop.example",
            "my-npmjs.org",
        ]
        for url in blocked_urls:
            with self.subTest(blocked=url):
                frames = [{"t": 0.0, "lines": [[url, [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}]
                code, r = self._run_ocr_json(frames)
                self.assertEqual(code, 20)
                hit = next(f for f in r["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn(url.split("/")[0], hit["samples"][0]["text"])

    def test_three_or_more_overlapping_icon_groups_preserve_middle_group(self):
        th = {"min_frames": 3, "min_ratio": 0.3}
        group_a = self._shifted_icons("left", offset=6, y_start=20, color_shift=0, count=7)
        group_b = self._shifted_icons("left", offset=6, y_start=80, color_shift=0, count=8)
        group_c = self._shifted_icons("left", offset=6, y_start=160, color_shift=1, count=7)

        mid_three_frames = [
            {"image_index": 1, "edge_candidates": group_a},
            {"image_index": 2, "edge_candidates": group_b},
            {"image_index": 3, "edge_candidates": group_b},
            {"image_index": 4, "edge_candidates": group_b},
            {"image_index": 5, "edge_candidates": group_c},
        ]
        self.assertEqual(
            list(desktop_edges.persistent_edges(mid_three_frames, th, carousel=True)),
            [("left", [2, 3, 4], 5)],
        )

        all_nine_frames = [
            {"image_index": i, "edge_candidates": group_a if i <= 3 else (group_b if i <= 6 else group_c)}
            for i in range(1, 10)
        ]
        self.assertEqual(
            list(desktop_edges.persistent_edges(all_nine_frames, th, carousel=True)),
            [("left", [1, 2, 3, 4, 5, 6, 7, 8, 9], 9)],
        )

        g20 = self._shifted_icons("left", offset=6, y_start=20)
        g80 = self._shifted_icons("left", offset=6, y_start=80)
        g140 = self._shifted_icons("left", offset=6, y_start=140)
        frames_20_80_140_mid = [
            {"image_index": 1, "edge_candidates": g20},
            {"image_index": 2, "edge_candidates": g80},
            {"image_index": 3, "edge_candidates": g80},
            {"image_index": 4, "edge_candidates": g80},
            {"image_index": 5, "edge_candidates": g140},
        ]
        res_mid = list(desktop_edges.persistent_edges(frames_20_80_140_mid, th, carousel=True))
        self.assertEqual(len(res_mid), 1)
        self.assertTrue({2, 3, 4}.issubset(set(res_mid[0][1])))

        frames_20_80_140_all = [
            {"image_index": i, "edge_candidates": g20 if i <= 3 else (g80 if i <= 6 else g140)}
            for i in range(1, 10)
        ]
        self.assertEqual(
            list(desktop_edges.persistent_edges(frames_20_80_140_all, th, carousel=True)),
            [("left", [1, 2, 3, 4, 5, 6, 7, 8, 9], 9)],
        )

        mid_six = {"left-6": [(60 + i * 20, i % 3) for i in range(6)]}
        top_two = {"left-6": mid_six["left-6"][:2] + [(20, 1), (40, 2)]}
        left_two = {"left-6": mid_six["left-6"][2:4] + [(200, 1), (220, 2)]}
        bot_two = {"left-6": mid_six["left-6"][4:6] + [(260, 1), (280, 2)]}
        four_group_frames = [
            {"image_index": 1, "edge_candidates": top_two},
            {"image_index": 2, "edge_candidates": mid_six},
            {"image_index": 3, "edge_candidates": mid_six},
            {"image_index": 4, "edge_candidates": mid_six},
            {"image_index": 5, "edge_candidates": left_two},
            {"image_index": 6, "edge_candidates": bot_two},
        ]
        self.assertEqual(
            list(desktop_edges.persistent_edges(four_group_frames, th, carousel=True)),
            [("left", [2, 3, 4], 6)],
        )

        grp_x = {"left-6": [(20 + i * 20, i % 3) for i in range(6)]}
        grp_y = {"left-6": [(160 + i * 20, i % 3) for i in range(6)]}
        stitch = {"left-6": grp_x["left-6"][:3] + grp_y["left-6"][:3]}
        stitch_frames = [
            {"image_index": 1, "edge_candidates": stitch},
            {"image_index": 2, "edge_candidates": grp_x},
            {"image_index": 3, "edge_candidates": grp_x},
            {"image_index": 4, "edge_candidates": grp_x},
            {"image_index": 5, "edge_candidates": grp_y},
            {"image_index": 6, "edge_candidates": grp_y},
            {"image_index": 7, "edge_candidates": grp_y},
        ]
        self.assertEqual(
            list(desktop_edges.persistent_edges(stitch_frames, th, carousel=True)),
            [("left", [2, 3, 4, 5, 6, 7], 7)],
        )

    def _run_carousel_json(self, slides, *extra):
        slides_file = self.tmp / "slides.json"
        slides_file.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        out_file = self.tmp / "carousel_report.json"
        code = preflight.main([
            "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
            "--commercial-mode", "pugongying", "--images-json", str(slides_file),
            "--format", "json", "--out", str(out_file), *extra,
        ])
        return code, json.loads(out_file.read_text(encoding="utf-8"))

    def test_ellipsis_and_dash_delimiters_split_urls_in_video_and_carousel(self):
        rules = core.load_rules(RULES)
        prod_rule = next(x for x in rules["rules"] if x["id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        domain_rx = core._rx(prod_rule["signal_groups"]["domain"])
        for sep in ("…", "……", "‥", "︙", "︰", "—", "–", "·", "‼", "⁇", "⁈", "⁉"):
            with self.subTest(sep=sep):
                normed = core._norm_for_url(f"github.com/foo/bar{sep}shop.example")
                self.assertEqual([m.group() for m in domain_rx.finditer(normed)], ["github.com/foo/bar", "shop.example"])

                video_frames = [{"t": 0.0, "regular": True,
                                 "lines": [[f"github.com/foo/bar{sep}shop.example", [.1, .2, .6, .03]],
                                           ["立即订阅", [.1, .3, .2, .03]]]}]
                v_code, v_res = self._run_ocr_json(video_frames)
                self.assertEqual(v_code, 20)
                v_hit = next(f for f in v_res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn("shop.example", v_hit["samples"][0]["text"])

                slides = [{"image_index": 1, "filename": "slide-1.png",
                           "lines": [[f"github.com/foo/bar{sep}shop.example", [.1, .2, .6, .03]],
                                     ["立即订阅", [.1, .3, .2, .03]]]}]
                c_code, c_res = self._run_carousel_json(slides)
                self.assertEqual(c_code, 20)
                c_hit = next(f for f in c_res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn("shop.example", c_hit["samples"][0]["text"])

        ascii_url = core._norm_for_url("https://example.com/a.b/c?x=1&y=2")
        self.assertEqual([m.group() for m in domain_rx.finditer(ascii_url)], ["example.com/a.b/c?x=1&y=2"])

        clean_frames = [{"t": 0.0, "regular": True,
                         "lines": [["github.com/foo/bar……docs.example/guide", [.1, .2, .6, .03]],
                                   ["立即订阅", [.1, .3, .2, .03]]]}]
        code, res = self._run_ocr_json(clean_frames)
        self.assertEqual(code, 0)
        self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in res["findings"]})

    def test_commercial_ecommerce_tlds_detected_with_dev_whitelist_and_cta_guards(self):
        for tld in ("shop", "store", "online", "vip", "site", "tech", "mall", "buy", "sale", "market", "biz", "club", "pro", "top"):
            url = f"acme.{tld}/checkout"
            with self.subTest(blocked_tld=tld):
                frames = [{"t": 0.0, "regular": True, "lines": [[url, [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}]
                code, res = self._run_ocr_json(frames)
                self.assertEqual(code, 20)
                hit = next(f for f in res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn(url.split("/")[0], hit["samples"][0]["text"])

        mixed_slides = [{"image_index": 1, "filename": "slide-1.png",
                         "lines": [["github.com/foo/bar……acme.shop/buy", [.1, .2, .6, .03]],
                                   ["立即订阅", [.1, .3, .2, .03]]]}]
        code, res = self._run_carousel_json(mixed_slides)
        self.assertEqual(code, 20)
        hit = next(f for f in res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        self.assertIn("acme.shop", hit["samples"][0]["text"])

        safe_cases = [
            ["acme.shop", "README.md"],
            ["acme.store", "查看文档"],
            ["github.com/acme/demo.shop", "立即订阅"],
            ["acme.vercel.app", "立即订阅"],
            ["docs.acme.store/guide", "立即订阅"],
            ["acme.online/docs", "立即订阅"],
        ]
        for lines in safe_cases:
            with self.subTest(safe=lines):
                frames = [{"t": 0.0, "regular": True, "lines": [[t, [.1, .2 + i * .05, .5, .03]] for i, t in enumerate(lines)]}]
                code, res = self._run_ocr_json(frames)
                self.assertEqual(code, 0)
                self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in res["findings"]})


class TestCarouselPostPublishCalibration(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="xhs-carousel-cal-"))
        self.data = self.tmp / "data"
        self.data.mkdir()
        (self.data / "profile.json").write_text("{}", encoding="utf-8")

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _carousel_doc(self, title="", desc="", tags="", ocr_text="普通教程截图"):
        frames = [{"image_index": 1, "filename": "1.png", "regular": True, "lines": [[ocr_text, [.1, .2, .5, .05]]]}]
        return core.Doc(title=title, desc=desc, tags=tags, cues=[], ocr=frames, platform="xhs", media_mode="carousel")

    def test_three_subtitleless_carousels_calibrate_cross_channel_rule_and_raise_cap(self):
        import record_outcome as ro
        rules = core.load_rules(RULES)
        corpus_dir = self.data / "corpus"
        cases = []
        raw_docs = [
            ("car-1", "普通标题一", "", "", "豆包工作台演示", "throttled"),
            ("car-2", "豆包实战教程", "", "", "普通截图", "throttled"),
            ("car-3", "工具对比", "推荐通义千问", "#AI", "普通截图", "throttled"),
            ("car-ok", "咖啡日常", "好喝", "", "咖啡拉花", "normal"),
        ]
        for idx, (cid, title, desc, tags, ocr_text, status) in enumerate(raw_docs):
            doc = self._carousel_doc(title=title, desc=desc, tags=tags, ocr_text=ocr_text)
            ref = core.save_corpus(cid, doc, corpus_dir)
            cases.append({
                "id": cid, "topic_key": cid, "platform": "xhs", "account": "default",
                "title": title, "status": status, "published_at": f"2026-12-0{idx + 1}T10:00+08:00",
                "receipt_verified": True, "commercial_mode": "organic", "corpus_ref": ref,
            })

        metrics = ro.rule_metrics(rules, cases, corpus_dir, platform="xhs")
        ai_m = metrics["CW-XHS-AI-COMPETITOR-UNREPORTED"]
        self.assertEqual(ai_m["n_throttled_topics"], 3)
        self.assertEqual(ai_m["throttled_topic_hits"], 3)
        self.assertEqual(ai_m["n_ok"], 1)
        self.assertEqual(ai_m["ok_hits"], 0)
        self.assertNotIn("subtitle", ai_m["channels"])
        self.assertIsNone(ai_m.get("per_min_throttled"))

        opening_m = metrics["CW-OPENING-OPS-NO-TECH"]
        self.assertEqual(opening_m["n_throttled_topics"], 0)
        self.assertEqual(opening_m["n_ok"], 0)

        cases_file = self.data / "cases.jsonl"
        core.save_cases(cases, cases_file)
        slides_file = self.tmp / "new_slides.json"
        slides_file.write_text(json.dumps(
            [{"image_index": 1, "filename": "1.png", "regular": True, "lines": [["豆包", [.1, .2, .3, .05]]]}],
            ensure_ascii=False,
        ), encoding="utf-8")

        out_before = self.tmp / "before.json"
        preflight.main([
            "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
            "--images-json", str(slides_file), "--format", "json", "--out", str(out_before),
        ])
        cap_before = next(
            f["confidence_cap_pct"]
            for f in json.loads(out_before.read_text(encoding="utf-8"))["findings"]
            if f["rule_id"] == "CW-XHS-AI-COMPETITOR-UNREPORTED"
        )
        self.assertEqual(cap_before, 50)

        cal_out = self.data / "calibration"
        p = subprocess.run(
            [PY, str(HERE / "record_outcome.py"), "--rules", RULES, "--data-dir", str(self.data),
             "--cases", str(cases_file), "recalibrate", "--platform", "xhs",
             "--out-dir", str(cal_out), "--apply-metrics"],
            capture_output=True, text=True,
        )
        self.assertEqual(p.returncode, 0, p.stderr)
        state = json.loads((cal_out / "state.json").read_text(encoding="utf-8"))
        self.assertEqual(state["metrics_by_platform"]["xhs"]["CW-XHS-AI-COMPETITOR-UNREPORTED"]["n_throttled_topics"], 3)

        out_after = self.tmp / "after.json"
        preflight.main([
            "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
            "--images-json", str(slides_file), "--format", "json", "--out", str(out_after),
        ])
        cap_after = next(
            f["confidence_cap_pct"]
            for f in json.loads(out_after.read_text(encoding="utf-8"))["findings"]
            if f["rule_id"] == "CW-XHS-AI-COMPETITOR-UNREPORTED"
        )
        self.assertEqual(cap_after, 70)

    def test_video_without_subtitle_still_excluded_and_mixed_density_not_diluted(self):
        import record_outcome as ro
        rules = core.load_rules(RULES)
        corpus_dir = self.data / "corpus"
        video_no_sub = core.Doc(
            title="豆包视频无字幕",
            cues=[],
            ocr=[{"t": 0.0, "regular": True, "lines": [["豆包", [.1, .2, .3, .05]]]}],
            platform="xhs",
            media_mode="video",
        )
        video_full = core.Doc(
            title="完整视频",
            cues=[[0.0, 60.0, "豆包 豆包"]],
            duration=60.0,
            ocr=[{"t": 0.0, "regular": True, "lines": [["普通画面", [.1, .2, .3, .05]]]}],
            platform="xhs",
            media_mode="video",
        )
        carousel_one = self._carousel_doc(title="图文豆包", ocr_text="普通画面")
        cases = []
        for idx, (cid, doc) in enumerate((("v-nosub", video_no_sub), ("v-full", video_full), ("car-1", carousel_one))):
            ref = core.save_corpus(cid, doc, corpus_dir)
            cases.append({
                "id": cid, "topic_key": cid, "platform": "xhs", "account": "default",
                "title": doc.title, "status": "throttled", "published_at": f"2026-12-0{idx + 1}T10:00+08:00",
                "receipt_verified": True, "commercial_mode": "organic", "corpus_ref": ref,
            })

        ai_m = ro.rule_metrics(rules, cases, corpus_dir, platform="xhs")["CW-XHS-AI-COMPETITOR-UNREPORTED"]
        self.assertEqual(ai_m["n_throttled_topics"], 2)
        self.assertEqual(ai_m["throttled_topic_hits"], 2)
        self.assertEqual(ai_m["per_min_throttled"], 2.0)

        no_ocr_carousel = core.Doc(title="无图OCR图文", cues=[], ocr=None, platform="xhs", media_mode="carousel")
        ref_empty = core.save_corpus("car-empty", no_ocr_carousel, corpus_dir)
        reloaded = core.load_case_doc({"id": "car-empty", "title": "无图OCR图文", "corpus_ref": ref_empty}, corpus_dir)
        self.assertEqual(reloaded.media_mode, "carousel")
        self.assertTrue(core.is_carousel(reloaded))


class TestDirectOfferDomainBoundaryStatsAndImport(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="xhs-edge-cases-"))
        self.data = self.tmp / "data"
        self.data.mkdir()
        (self.data / "cases.jsonl").write_text("", encoding="utf-8")
        (self.data / "profile.json").write_text("{}", encoding="utf-8")

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _run_video(self, frames):
        ocr_file = self.tmp / "video.json"
        ocr_file.write_text(json.dumps(frames, ensure_ascii=False), encoding="utf-8")
        out_file = self.tmp / "video_out.json"
        code = preflight.main([
            "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
            "--commercial-mode", "pugongying", "--ocr-json", str(ocr_file),
            "--format", "json", "--out", str(out_file),
        ])
        return code, json.loads(out_file.read_text(encoding="utf-8"))

    def _run_carousel(self, slides, commercial_mode="pugongying"):
        slides_file = self.tmp / "slides.json"
        slides_file.write_text(json.dumps(slides, ensure_ascii=False), encoding="utf-8")
        out_file = self.tmp / "carousel_out.json"
        code = preflight.main([
            "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
            "--commercial-mode", commercial_mode, "--images-json", str(slides_file),
            "--format", "json", "--out", str(out_file),
        ])
        return code, json.loads(out_file.read_text(encoding="utf-8"))

    def _run_desc(self, desc, profile=None):
        prof_file = self.data / "profile.json"
        old = prof_file.read_text(encoding="utf-8")
        if profile is not None:
            prof_file.write_text(json.dumps(profile, ensure_ascii=False), encoding="utf-8")
        try:
            out_file = self.tmp / "desc_out.json"
            code = preflight.main([
                "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
                "--commercial-mode", "pugongying", "--desc", desc,
                "--format", "json", "--out", str(out_file),
            ])
            return code, json.loads(out_file.read_text(encoding="utf-8"))
        finally:
            if profile is not None:
                prof_file.write_text(old, encoding="utf-8")

    def test_direct_offer_buttons_with_inline_prices_block_while_negations_and_prose_pass(self):
        blocked_ctas = [
            "Buy now $19",
            "Buy now $19.99/mo",
            "Buy now 19 USD",
            "Buy now for $19",
            "Buy now $1,299",
            "Buy now ($19)",
            "Purchase now €29/yr",
            "Subscribe now £9/month",
            "立即订阅 9.9元/月",
            "立即购买 ¥99/年",
            "立即购买￥199/年",
            "马上购买 199元起",
            "购买授权 299元终身",
            "立即订阅 ¥9.9每月",
            "立即订阅：9.9元/月",
            "立即购买（¥99/年）",
            "$19 Buy now",
            "$19.99/mo · Buy now",
            "19 USD Purchase now",
            "9.9元/月 立即订阅",
            "¥99/年 立即购买",
            "￥199/年 马上购买",
            "199元起 购买授权",
            "($19) Buy now",
            "¥99/年：立即购买",
            "9.9元/月立即订阅",
        ]
        for cta in blocked_ctas:
            with self.subTest(blocked=cta):
                v_code, v_res = self._run_video([{"t": 0.0, "regular": True, "lines": [["acme.shop", [.1, .2, .4, .03]], [cta, [.1, .3, .4, .03]]]}])
                self.assertEqual(v_code, 20)
                self.assertIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in v_res["findings"]})

                c_code, c_res = self._run_carousel([{"image_index": 1, "filename": "s1.png", "lines": [["acme.shop", [.1, .2, .4, .03]], [cta, [.1, .3, .4, .03]]]}])
                self.assertEqual(c_code, 20)
                self.assertIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in c_res["findings"]})

        safe_lines = [
            "不要立即订阅 9.9元/月",
            "不要 9.9元/月 立即订阅",
            "9.9元/月 不要立即订阅",
            "请勿点击 Buy now $19",
            "请勿点击 $19 Buy now",
            "系统不支持立即购买 ¥99/年",
            "这里不点 Buy now $19，仅做演示",
            "这篇教程介绍了如何配置 Buy now $19 按钮和回调逻辑",
            "这篇教程介绍了如何配置 $19 Buy now 按钮样式和回调逻辑",
            "点击立即订阅 9.9元/月 后会跳转到支付页，本文仅做界面说明",
            "Buy now $19 to unlock all pro features and cloud sync",
            "立即订阅 9.9元/月 可以解锁更多功能，大家按需了解",
            "9.9元/月 立即订阅 可以解锁更多功能，大家按需了解",
            "Buy now 按钮文案演示",
            "立即订阅 2",
            "Do not buy now $19",
        ]
        for text in safe_lines:
            with self.subTest(safe=text):
                v_code, v_res = self._run_video([{"t": 0.0, "regular": True, "lines": [["acme.shop", [.1, .2, .4, .03]], [text, [.1, .3, .6, .03]]]}])
                self.assertEqual(v_code, 0)
                self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in v_res["findings"]})

                c_code, c_res = self._run_carousel([{"image_index": 1, "filename": "s1.png", "lines": [["acme.shop", [.1, .2, .4, .03]], [text, [.1, .3, .6, .03]]]}])
                self.assertEqual(c_code, 0)
                self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in c_res["findings"]})

    def test_dev_host_exemptions_require_exact_domain_or_real_subdomain(self):
        disguised_domains = [
            "github.com.acme.shop",
            "api.github.com.acme.shop",
            "github.acme.shop",
            "www.github.acme.shop",
            "gitlab.com.acme.shop",
            "gitlab.acme.shop",
            "localhost.acme.shop",
            "www.localhost.acme.shop",
            "my-github.com",
            "acme.shop/github.com",
            "huggingface.co.acme.shop",
            "acme.vercel.app.shop",
        ]
        for url in disguised_domains:
            with self.subTest(disguised=url):
                v_code, v_res = self._run_video([{"t": 0.0, "regular": True, "lines": [[url, [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}])
                self.assertEqual(v_code, 20)
                hit = next(f for f in v_res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn(url.split("/")[0], hit["samples"][0]["text"])

                c_code, c_res = self._run_carousel([{"image_index": 1, "filename": "s1.png", "lines": [[url, [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}])
                self.assertEqual(c_code, 20)
                c_hit = next(f for f in c_res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
                self.assertIn(url.split("/")[0], c_hit["samples"][0]["text"])

        mixed_code, mixed_res = self._run_carousel([
            {"image_index": 1, "filename": "mixed.png", "lines": [["github.com，github.com.acme.shop", [.1, .2, .6, .03]], ["立即订阅", [.1, .3, .2, .03]]]}
        ])
        self.assertEqual(mixed_code, 20)
        mixed_hit = next(f for f in mixed_res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        self.assertIn("github.com.acme.shop", mixed_hit["samples"][0]["text"])

        real_dev_domains = [
            "github.com",
            "api.github.com",
            "github.com/acme/demo",
            "user.github.io",
            "gitlab.com",
            "docs.gitlab.com",
            "user.gitlab.io",
            "app.localhost",
        ]
        for url in real_dev_domains:
            with self.subTest(allowed=url):
                v_code, v_res = self._run_video([{"t": 0.0, "regular": True, "lines": [[url, [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}])
                self.assertEqual(v_code, 0)
                self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in v_res["findings"]})

    def test_trailing_sentence_period_separates_from_subdomain_dots(self):
        rules = core.load_rules(RULES)
        prod_rule = next(x for x in rules["rules"] if x["id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        domain_rx = core._rx(prod_rule["signal_groups"]["domain"])

        cases = [
            ("github.com，acme.shop.", ["github.com", "acme.shop"]),
            ("github.com. acme.shop.", ["github.com", "acme.shop"]),
            ("visit acme.shop. Buy now", ["acme.shop"]),
            ("acme.shop., next", ["acme.shop"]),
            ("acme.shop.)", ["acme.shop"]),
            ("github.com.", ["github.com"]),
            ("acme.shop.example", ["acme.shop.example"]),
            ("acme.shop.com.", ["acme.shop.com"]),
            ("github.com.acme.shop", ["github.com.acme.shop"]),
            ("acme.shop.local", []),
            ("acme.shop.co.uk", []),
            ("github.com.co.uk", []),
            ("acme.shop-dev", []),
        ]
        for text, expected in cases:
            with self.subTest(text=text):
                found = [m.group() for m in domain_rx.finditer(core._norm_for_url(text))]
                self.assertEqual(found, expected)

        v_code, v_res = self._run_video([
            {"t": 0.0, "regular": True, "lines": [["github.com，acme.shop.", [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}
        ])
        self.assertEqual(v_code, 20)
        v_hit = next(f for f in v_res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        self.assertIn("acme.shop", v_hit["samples"][0]["text"])

        c_code, c_res = self._run_carousel([
            {"image_index": 1, "filename": "s1.png", "lines": [["github.com，acme.shop.", [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}
        ])
        self.assertEqual(c_code, 20)
        c_hit = next(f for f in c_res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        self.assertIn("acme.shop", c_hit["samples"][0]["text"])

        clean_code, clean_res = self._run_carousel([
            {"image_index": 1, "filename": "dev.png", "lines": [["github.com.", [.1, .2, .5, .03]], ["立即订阅", [.1, .3, .2, .03]]]}
        ])
        self.assertEqual(clean_code, 0)
        self.assertNotIn("HB-XHS-SCREEN-OFFSITE-PRODUCT", {f["rule_id"] for f in clean_res["findings"]})

    def test_trade_guide_allows_member_headcount_stats_and_income_reviews_without_conflict(self):
        neutral_texts = [
            "已有 100 位订阅会员",
            "2026年收入复盘：共 100 位订阅会员",
            "累计新增 50 名订阅会员",
            "目前共有 200 个订阅会员",
            "2026年收入复盘：订阅会员人数突破 500",
            "订阅会员占比超过 60%",
            "2026年收入复盘：订阅会员 120 人",
            "今年订阅会员收入占总收入一半",
            "去年累计十位订阅会员",
            "2026年收入复盘：订阅会员：100人",
            "2026年收入复盘:订阅会员:100人",
            "2026年收入复盘：订阅会员共100人",
            "订阅会员累计 100 位",
            "订阅会员：共 100 位",
            "订阅会员共计50名",
            "订阅会员已有 100 人",
            "订阅会员突破 500 人",
            "订阅会员约 30 位",
        ]
        for text in neutral_texts:
            with self.subTest(neutral=text):
                code, res = self._run_desc(text)
                self.assertEqual(code, 0)
                self.assertNotIn("HB-OFFSITE-TRADE-GUIDE", {f["rule_id"] for f in res["findings"]})
                self.assertEqual(res["conflicts"], [])

        for sample_text, expect_income_wl in (
            ("2026年收入复盘：共 100 位订阅会员", True),
            ("2026年收入复盘：订阅会员：100人", True),
            ("2026年收入复盘：订阅会员共100人", True),
            ("订阅会员累计 100 位", False),
        ):
            for runner, frame in (
                (self._run_video, [{"t": 0.0, "regular": True, "lines": [[sample_text, [.1, .2, .6, .03]]]}]),
                (self._run_carousel, [{"image_index": 1, "filename": "review.png", "lines": [[sample_text, [.1, .2, .6, .03]]]}]),
            ):
                with self.subTest(screen=sample_text, runner=runner.__name__):
                    code, res = runner(frame)
                    self.assertEqual(code, 0)
                    self.assertNotIn("HB-OFFSITE-TRADE-GUIDE", {f["rule_id"] for f in res["findings"]})
                    self.assertEqual(res["conflicts"], [])
                    if expect_income_wl:
                        wl_ids = {f["rule_id"] for f in res["whitelisted"]}
                        self.assertIn("WL-PAID-PRO-INCOME-SCREEN", wl_ids)

        cta_texts = [
            "立即订阅会员",
            "立即订阅会员：100人",
            "点击订阅会员",
            "欢迎订阅会员",
            "请订阅会员",
            "扫码订阅会员",
            "订阅会员即可解锁全部功能",
            "订阅会员 99 元/月",
            "订阅会员：99元/月",
            "订阅会员共99元/月",
            "订阅会员仅 100 位",
            "订阅会员满100人抽周边",
            "订阅会员",
            "已有 100 位订阅会员，点击订阅会员",
            "2026年收入复盘：共 100 位订阅会员，立即订阅会员",
            "订阅会员：100人，立即订阅会员",
            "订阅会员：100人：点击订阅会员",
            "已有 100 位订阅会员 acme.shop",
            "2026年收入复盘：已有 100 位订阅会员：https://acme.shop",
            "2026年收入复盘：订阅会员：100人 acme.shop",
            "2026年收入复盘：订阅会员：100人：https://acme.shop",
            "欢迎订阅本站会员",
            "已有 100 位订阅会员，但是立即订阅本站",
        ]
        for text in cta_texts:
            with self.subTest(cta=text):
                code, res = self._run_desc(text)
                self.assertEqual(code, 20)
                self.assertIn("HB-OFFSITE-TRADE-GUIDE", {f["rule_id"] for f in res["findings"]})

        brand_code, brand_res = self._run_desc("欢迎订阅 Acme Notes 会员", profile={"own_brands": ["acme ?n[o0]tes"]})
        self.assertEqual(brand_code, 20)
        self.assertIn("HB-OFFSITE-TRADE-GUIDE", {f["rule_id"] for f in brand_res["findings"]})

    def test_images_json_normalizes_successful_static_images_as_regular_and_keeps_errors(self):
        slides = [
            {"image_index": 1, "filename": "clean.png", "regular": False, "lines": [["github.com/acme/demo", [.1, .2, .4, .03]]]},
            {"image_index": 2, "filename": "risky.png", "regular": False, "lines": [["豆包工作台", [.1, .2, .4, .03]]]},
            {"image_index": 3, "filename": "broken.png", "regular": True, "error": "Vision OCR failed", "lines": []},
        ]
        normed = core.normalize_image_frames(slides)
        self.assertTrue(normed[0]["regular"])
        self.assertTrue(normed[1]["regular"])
        self.assertFalse(normed[2]["regular"])
        self.assertEqual(normed[2]["error"], "Vision OCR failed")

        code, res = self._run_carousel(slides, commercial_mode="organic")
        self.assertEqual(code, 10)
        img_meta = res["ocr_metadata"]["images"]
        self.assertEqual(img_meta["sampled"], 3)
        self.assertEqual(img_meta["regular_valid"], 2)
        self.assertEqual(len(img_meta["errors"]), 1)
        self.assertEqual(img_meta["errors"][0]["filename"], "broken.png")
        self.assertIn("WL-DEV-URLS", {f["rule_id"] for f in res["whitelisted"]})
        self.assertIn("CW-XHS-AI-COMPETITOR-UNREPORTED", {f["rule_id"] for f in res["findings"]})
        self.assertNotIn("images_ocr", res["missing_channels"])

    def test_dev_urls_whitelist_enforces_domain_boundaries_and_keeps_real_dev_refs(self):
        disguised = [
            "github.com.acme.shop",
            "api.github.com.acme.shop",
            "github.acme.shop",
            "www.github.acme.shop",
            "github.io.acme.shop",
            "my-github.com",
            "localhost.acme.shop",
            "www.localhost.acme.shop",
            "127.0.0.1.acme.shop",
            "huggingface.co.acme.shop",
            "fake-huggingface.co",
            "acme.vercel.app.shop",
            "evilvercel.app",
            "npmjs.com.acme.shop",
            "npmjs.org.acme.shop",
            "npm.acme.shop",
            "npm-store.example",
            "acme.shop/github.com",
        ]
        for text in disguised:
            with self.subTest(disguised=text):
                _, v_res = self._run_video([{"t": 0.0, "regular": True, "lines": [[text, [.1, .2, .5, .03]]]}])
                self.assertNotIn("WL-DEV-URLS", {f["rule_id"] for f in v_res["whitelisted"]})

                _, c_res = self._run_carousel([{"image_index": 1, "filename": "s1.png", "lines": [[text, [.1, .2, .5, .03]]]}])
                self.assertNotIn("WL-DEV-URLS", {f["rule_id"] for f in c_res["whitelisted"]})

                srt = self.tmp / "sub_disguised.srt"
                srt.write_text(f"1\n00:00:00,000 --> 00:00:03,000\n{text}\n", encoding="utf-8")
                out_file = self.tmp / "sub_disguised.json"
                preflight.main([
                    "--rules", RULES, "--data-dir", str(self.data), "--platform", "xhs",
                    "--srt", str(srt), "--format", "json", "--out", str(out_file),
                ])
                s_res = json.loads(out_file.read_text(encoding="utf-8"))
                self.assertNotIn("WL-DEV-URLS", {f["rule_id"] for f in s_res["whitelisted"]})

        allowed = [
            "github.com",
            "api.github.com",
            "user.github.io",
            "www.npmjs.com",
            "npmjs.org",
            "huggingface.co",
            "acme.vercel.app",
            "localhost:3000",
            "app.localhost",
            "127.0.0.1:8000",
            "pip install requests",
            "打开 GitHub 看源码",
            "npm run dev",
            "github.com.",
            "git@github.com:org/repo.git",
            "github.com……acme.shop",
        ]
        for text in allowed:
            with self.subTest(allowed=text):
                _, v_res = self._run_video([{"t": 0.0, "regular": True, "lines": [[text, [.1, .2, .5, .03]]]}])
                self.assertIn("WL-DEV-URLS", {f["rule_id"] for f in v_res["whitelisted"]})

                _, c_res = self._run_carousel([{"image_index": 1, "filename": "s1.png", "lines": [[text, [.1, .2, .5, .03]]]}])
                self.assertIn("WL-DEV-URLS", {f["rule_id"] for f in c_res["whitelisted"]})

        mixed_code, mixed_res = self._run_carousel([
            {"image_index": 1, "filename": "mixed.png", "lines": [["github.com，github.com.acme.shop", [.1, .2, .6, .03]], ["立即订阅", [.1, .3, .2, .03]]]}
        ])
        self.assertEqual(mixed_code, 20)
        self.assertIn("WL-DEV-URLS", {f["rule_id"] for f in mixed_res["whitelisted"]})
        mixed_hit = next(f for f in mixed_res["findings"] if f["rule_id"] == "HB-XHS-SCREEN-OFFSITE-PRODUCT")
        self.assertIn("github.com.acme.shop", mixed_hit["samples"][0]["text"])

    def test_record_outcome_expands_tilde_paths_outside_plugin_dir(self):
        fake_home = self.tmp / "fake-home"
        fake_home.mkdir()
        env = dict(os.environ, HOME=str(fake_home), PYTHONDONTWRITEBYTECODE="1")
        plugin_root = core.PLUGIN_ROOT
        tilde_in_plugin = plugin_root / "~"
        self.assertFalse(tilde_in_plugin.exists())

        script = str(Path(HERE) / "record_outcome.py")
        data_dir = self.tmp / "ro-data"
        add_proc = subprocess.run(
            [
                sys.executable, script,
                "--rules", RULES,
                "--data-dir", str(data_dir),
                "--cases", "~/custom/cases.jsonl",
                "add", "--id", "tilde-case-1", "--title", "测试标题",
            ],
            cwd=str(plugin_root),
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(add_proc.returncode, 0, add_proc.stderr)
        self.assertFalse(tilde_in_plugin.exists(), "不得在插件目录内创建字面 ~ 目录")
        expanded_cases = fake_home / "custom" / "cases.jsonl"
        self.assertTrue(expanded_cases.exists())
        rows = [json.loads(line) for line in expanded_cases.read_text(encoding="utf-8").splitlines() if line.strip()]
        self.assertEqual([r["id"] for r in rows], ["tilde-case-1"])

        propose_proc = subprocess.run(
            [
                sys.executable, script,
                "--rules", RULES,
                "--data-dir", str(data_dir),
                "--cases", "~/custom/cases.jsonl",
                "propose-rule",
                "--rule-id", "HY-TEST-TILDE",
                "--title", "测试提案",
                "--platforms", "xhs",
                "--scope", "desc",
                "--pattern", "测试结构",
                "--observation", "脱敏观察描述",
                "--throttled-topics", "1",
                "--ok-topics", "2",
                "--out-dir", "~/custom-out",
            ],
            cwd=str(plugin_root),
            env=env,
            capture_output=True,
            text=True,
        )
        self.assertEqual(propose_proc.returncode, 0, propose_proc.stderr)
        self.assertFalse(tilde_in_plugin.exists(), "不得在插件目录内创建字面 ~ 目录")
        self.assertTrue((fake_home / "custom-out" / "HY-TEST-TILDE.json").exists())


if __name__ == "__main__":
    unittest.main()
