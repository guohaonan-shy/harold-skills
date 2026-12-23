"""合成数据验证发后诊断，OPC_TEST_RULES 可指定故障注入副本。"""
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path
from unittest.mock import patch

SCRIPTS = Path(__file__).resolve().parents[1] / "scripts"
sys.path.insert(0, str(SCRIPTS))
import diagnose_throttle as diag


class Diagnosis(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.data = Path(tmp.name)
        self.cmd = [sys.executable, str(SCRIPTS / "diagnose_throttle.py"), "--data-dir", tmp.name,
                    "--format", "json", "--rules", os.environ.get("OPC_TEST_RULES", str(diag.core.RULES_PATH))]

    def check(self, level, code, views, minutes, *args):
        p = subprocess.run([*self.cmd, "--views", str(views), "--elapsed-minutes", str(minutes), *args],
                           capture_output=True, text=True)
        self.assertEqual(p.returncode, code, p.stderr or p.stdout)
        result = json.loads(p.stdout)
        self.assertEqual(result["exit_code"], code)
        self.assertEqual(result["level"], level)
        return result

    def test_normal_outlier(self):
        r = self.check("normal", 0, 500, 360, "--history-views", "900,1000,10100")
        self.assertEqual((r["mean"], r["median"]), (4000, 1000))
        self.assertEqual((r["ratio_to_mean"], r["ratio_to_median"]), (.125, .5))

    def test_silent_boundary(self):
        r = self.check("suspected", 10, 80, 360, "--history-views", "700,800,900", "--under-100")
        self.assertEqual(len(r["actions"]), 3)
        for phrase in ("首次定位可能不全", "Dock", "所有切屏瞬间", "文件列表", "重发前"):
            self.assertIn(phrase, "".join(r["notes"]))
        self.assertIn("无违规通知不代表没违规", "".join(r["notes"]))
        self.assertIn("--all-frames", r["actions"][0])
        actions = "".join(r["actions"])
        for phrase in ("字幕", "Dock", "微信", "标题", "封面", "当天"):
            self.assertIn(phrase, actions)
        self.assertNotRegex(actions, r"冷却|(?:24|72)\s*(?:小时|h)")
        self.check("low", 10, 81, 360, "--baseline-views", "800")
        self.check("low", 10, 80, 359, "--baseline-views", "800")
        self.check("low", 10, 80, 360, "--history-views", "800,900")
        self.assertIsNone(self.check("suspected", 10, 80, 360, "--baseline-views", "800")["median"])

    def test_insufficient_evidence(self):
        self.check("early", 10, 0, 119, "--baseline-views", "800", "--under-100")
        self.check("no_baseline", 10, 0, 600, "--under-100")
        self.check("no_baseline", 10, 0, 600, "--history-views", "0,0,0")
        self.check("notice", 10, 0, 600, "--violation-notice", "--baseline-views", "800")
        self.check("normal", 0, 60, 600, "--under-100", "--baseline-views", "80")

    def test_local_cases(self):
        start = datetime.now(timezone.utc) - timedelta(days=10)
        row = dict(platform="xhs", account="demo", published_at=start.isoformat(), views=900,
                   distribution_axis={"status": "normal"}, title="私有测试标题")
        rows = [row, dict(row, distribution_axis={}, status="normal", views=1100),
                dict(row, platform="x"), dict(row, account="default"), dict(row, id="current"),
                dict(row, published_at=datetime.now(timezone.utc).isoformat()),
                dict(row, distribution_axis={"status": "low_exposure"}, status="normal")]
        path = self.data / "cases.jsonl"
        diag.core.save_cases(rows, path)
        args = ("--account", "demo", "--exclude-case", "current")
        r = self.check("unmatched", 10, 10, 360, *args)
        self.assertEqual((r["mean"], r["median"], r["samples"]), (1000, 1000, 2))
        self.assertNotIn(row["title"], json.dumps(r, ensure_ascii=False))
        for i in range(3):
            snaps = [dict(at=(start + timedelta(hours=h)).isoformat(), views=v)
                     for h, v in [(5, 300), (6, 500+i), (24, 5000)]]
            rows.append(dict(row, id=str(i), distribution_axis={"status": "normal", "metric_snapshots": snaps}))
        diag.core.save_cases(rows, path)
        before = path.read_bytes()
        r = self.check("suspected", 10, 10, 360, *args)
        self.assertEqual((r["baseline_source"], r["mean"], r["samples"]), ("snapshots", 501, 3))
        self.assertEqual(path.read_bytes(), before)

    def test_review_separate(self):
        srt = self.data / "sample.txt"
        srt.write_text("加我微信领取模板", encoding="utf-8")
        r = self.check("normal", 20, 800, 360, "--baseline-views", "800", "--srt", str(srt))
        self.assertEqual(r["review"]["verdict"], "BLOCK")
        self.assertNotIn(str(self.data), json.dumps(r))
        self.assertIn("video_ocr", r["review"]["missing_channels"])

    def test_video_review_requests_all_frames(self):
        a = diag.preflight.parser().parse_args(["--video", "demo.mp4", "--data-dir", str(self.data)])
        with patch.object(diag.preflight, "run") as run:
            diag.review(a, datetime.now(timezone.utc))
            self.assertTrue(run.call_args.args[0].all_frames)

    @unittest.skipUnless(shutil.which("ffmpeg") and shutil.which("ffprobe"), "需要 ffmpeg 和 ffprobe")
    def test_all_frames_preserves_timing(self):
        video = self.data / "sample.mp4"
        subprocess.run(["ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i",
                        "color=black:size=320x240:rate=5", "-t", "1", str(video)], check=True)

        def fake_ocr(items, fast):
            return [{"t": f["time"]} for f in items]

        with patch.object(diag.core, "_run_ocr", fake_ocr):
            frames = diag.core.ocr_video(video, all_frames=True)
        self.assertEqual(len(frames), 5)
        self.assertTrue(all(f["regular"] for f in frames))
        self.assertAlmostEqual(sum(f["weight_s"] for f in frames), 1)

    def test_errors(self):
        for args in [("--views", "-1"), ("--elapsed-hours", "nan"), ("--history-views", "2,-1"),
                     ("--baseline-views", "inf"), ("--history-views", "1,,2")]:
            p = subprocess.run([*self.cmd, "--views", "5", "--elapsed-hours", "8", *args], capture_output=True)
            self.assertEqual(p.returncode, 2)
        (self.data / "cases.jsonl").write_text("{", encoding="utf-8")
        p = subprocess.run([*self.cmd, "--views", "5", "--elapsed-hours", "8"], capture_output=True)
        self.assertEqual(p.returncode, 3)


if __name__ == "__main__":
    unittest.main()
