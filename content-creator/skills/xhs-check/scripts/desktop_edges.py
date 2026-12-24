"""从本地抽帧估计桌面边缘是否反复出现彩色图标列，不识别具体 App。"""
import shutil
import subprocess
from itertools import groupby

SIZE = 384


def signature(rgb, offset, side):
    """沿边缘取一条扫描线，保留短色块的中心与主色，忽略长色带和单像素噪声。"""
    def colors():
        for i in range(SIZE):
            pixel = i * SIZE + offset if side == "left" else (SIZE - offset - 1) * SIZE + i
            color = rgb[3 * pixel:3 * pixel + 3]
            peak = max(color)
            yield color.index(peak) if peak - min(color) >= 65 else None

    runs = []
    pos = 0
    for color, group in groupby(colors()):
        length = sum(1 for _ in group)
        if color is not None and 3 <= length <= 22:
            runs.append((pos + length // 2, color))
        pos += length
    # 需要跨越多个位置、至少三种主色。单色工具条和局部徽章不算。
    if (len(runs) >= 6 and len({c for _, c in runs}) == 3
            and runs[-1][0] - runs[0][0] >= SIZE // 5):
        return runs
    return []


def edge_candidates(rgb):
    result = {}
    for side in ("left", "bottom"):
        for offset in range(2, SIZE // 12, 2):
            runs = signature(rgb, offset, side)
            if runs:
                result[f"{side}-{offset}"] = runs
    return result


def annotate(files, frames):
    """复用 JPEG 和源帧时间。约每三秒一张，长片最多取 120 张。"""
    interval = max(3, (frames[-1]["t"] - frames[0]["t"]) / 119)
    picked = []
    dest = files[0].parent / "edges"
    dest.mkdir()
    for file, frame in zip(files, frames):
        if not picked or frame["t"] - picked[-1]["t"] >= interval:
            picked.append(frame)
            (dest / f"{len(picked)}.jpg").hardlink_to(file)
    data = subprocess.check_output([
        "ffmpeg", "-nostdin", "-loglevel", "error", "-i", str(dest / "%d.jpg"),
        "-vf", f"scale={SIZE}:{SIZE}:flags=area", "-pix_fmt", "rgb24", "-f", "rawvideo", "-"
    ])
    stride = SIZE * SIZE * 3
    if len(data) != len(picked) * stride:
        raise RuntimeError("边缘取样与源帧未对齐")
    for i, frame in enumerate(picked):
        frame["edge_candidates"] = edge_candidates(data[i * stride:(i + 1) * stride])


def annotate_images(files, frames):
    """逐张读取图片边缘色块；不向源图片目录写入临时文件，缺 ffmpeg 时跳过。"""
    if not shutil.which("ffmpeg"):
        return
    stride = SIZE * SIZE * 3
    for file, frame in zip(files, frames):
        p = subprocess.run(
            [
                "ffmpeg", "-nostdin", "-loglevel", "error", "-i", str(file),
                "-frames:v", "1", "-vf", f"scale={SIZE}:{SIZE}:flags=area",
                "-pix_fmt", "rgb24", "-f", "rawvideo", "-",
            ],
            capture_output=True,
        )
        if p.returncode == 0 and len(p.stdout) == stride:
            frame["edge_candidates"] = edge_candidates(p.stdout)


def persistent_edges(frames, thresholds, *, carousel=False):
    """要求同一边缘、同一位置的色块在多帧重复，允许少量压缩抖动。"""
    sampled = [f for f in frames if "edge_candidates" in f]
    if carousel:
        minimum = thresholds["min_frames"]
        key_fn = lambda f: f["image_index"]
        total = len({key_fn(f) for f in sampled})
    else:
        minimum = max(thresholds["min_frames"], thresholds["min_ratio"] * len(sampled))
        key_fn = lambda f: f["t"]
        total = len(sampled)
    for side in ("left", "bottom"):
        votes = {}
        for frame in sampled:
            ident = key_fn(frame)
            for key, runs in frame["edge_candidates"].items():
                if not key.startswith(side + "-"):
                    continue
                # 同帧相邻色块不能重复投票。
                points = {(key, pos + delta, color) for pos, color in runs for delta in (-1, 0, 1)}
                for point in points:
                    votes.setdefault(point, set()).add(ident)
        if carousel:
            by_key = {}
            for (key, pos, color), stamps in sorted(votes.items()):
                if len(stamps) < minimum:
                    continue
                frozen = frozenset(stamps)
                locs = by_key.setdefault(key, {}).setdefault((color, frozen), [])
                if not locs or pos - locs[-1][0] >= 4:
                    locs.append((pos, color, frozen))
            merged = set()
            for groups in by_key.values():
                all_locs = [loc for locs in groups.values() for loc in locs]
                stamp_sets = {stamps for _, _, stamps in all_locs}
                seen = set(stamp_sets)
                queue = list(stamp_sets)
                while queue:
                    cand = queue.pop()
                    if cand <= merged:
                        continue
                    collapsed = []
                    for pos in sorted({pos for pos, _, stamps in all_locs if cand <= stamps}):
                        if not collapsed or pos - collapsed[-1] >= 4:
                            collapsed.append(pos)
                    if len(collapsed) >= 5 and collapsed[-1] - collapsed[0] >= SIZE // 5:
                        merged.update(cand)
                        continue
                    for other in stamp_sets:
                        inter = cand & other
                        if len(inter) >= minimum and inter not in seen and not inter <= merged:
                            seen.add(inter)
                            queue.append(inter)
            if merged:
                yield side, sorted(merged), total
        else:
            stable = {}
            for (key, pos, color), stamps in sorted(votes.items()):
                if len(stamps) < minimum:
                    continue
                locations = stable.setdefault(key, [])
                if not locations or pos - locations[-1][0] >= 4:
                    locations.append((pos, color, stamps))
            best = []
            for locations in stable.values():
                if len(locations) < 5 or locations[-1][0] - locations[0][0] < SIZE // 5:
                    continue
                hits = [key_fn(f) for f in sampled
                        if sum(key_fn(f) in stamps for _, _, stamps in locations) >= 5]
                if len(hits) >= minimum and len(hits) > len(best):
                    best = hits
            if best:
                yield side, best, total
