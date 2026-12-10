---
name: thumbnail-gen
description: Generate eye-catching social-feed thumbnails for Xiaohongshu (小红书), 视频号, YouTube. Any mention of 封面 / 缩略图 / thumbnail / cover / share card / 分享卡片 / feed cover / video thumbnail / 视频封面 / 小红书封面 / 视频号封面 / RedNote cover / YouTube thumbnail — interactive HTML/CSS composer with portrait-photo layout math, multi-platform spec presets, and Playwright screenshot rendering.
---

# Thumbnail Generator

Interactive HTML/CSS thumbnail designer for Xiaohongshu, 视频号, and YouTube, rendered via Playwright.

## Conventions & File Layout

- **AskUserQuestion at each decision point** — never assume content, platform, style, or photo.
- **Language**: follow user input language (bilingual mixing is fine for short headlines).
- **Plugin dir is read-only**: resolve `${SKILL_DIR}` once as an absolute path and use `file://` URLs for all local assets.

| Kind | Location | Example |
|---|---|---|
| Generated HTML & intermediate PNGs / cutouts | `/tmp/thumbnail-gen/` | `/tmp/thumbnail-gen/preview_1.html`, `person_nobg.png` |
| **Final deliverable** | user cwd | `./cover-<name>.png` or `./cover-<name>-4x3.png` |
| Skill assets (read-only) | `${SKILL_DIR}/fonts/`, `${SKILL_DIR}/scripts/` | [fonts/README.md](fonts/README.md) |

## References

- Photo prep (HEIC/EXIF/downscale), with-background layout math, multi-ratio derivation, and script flags: [references/photo-and-layout.md](references/photo-and-layout.md)
- HTML template, 6 CSS art text effects, 6 thumbnail archetypes, universal design rules, logo caveats, and font setup: [references/html-and-design.md](references/html-and-design.md)

## Interactive Workflow

### Step 1: Gather Content Info
Use `AskUserQuestion`: topic & key message / target audience; featured products or brand logos; style preference or reference image.

### Step 2: Choose Platform & Spec

| Platform | Use | Ratio | Pixels |
|---|---|---|---|
| 小红书 / 视频号 | feed / 视频封面 | 3:4 | 1080×1440 |
| 视频号 | 分享卡片 (朋友圈/聊天) | 4:3 | 1440×1080 |
| YouTube | thumbnail | 16:9 | 1280×720 |
| YouTube Shorts / Reels | vertical | 9:16 | 1080×1920 |

**Multi-spec derivation**: if the user already has a cover and wants another ratio for the same campaign, do NOT re-design or re-prompt — follow Multi-ratio Derivation in [references/photo-and-layout.md](references/photo-and-layout.md).

### Step 3: Generate 2–3 Style Previews
Read [references/html-and-design.md](references/html-and-design.md). Build 2–3 distinct HTML directions in `/tmp/thumbnail-gen/preview_{1,2,3}.html` (varying palette, CSS art text effect, layout composition, mood) using a gray silhouette placeholder for the person area. Screenshot via `uv run --script ${SKILL_DIR}/scripts/screenshot.py` (first-time setup: `--install`), downscale to ≤900 px (`sips -Z 900`) before reading.

### Step 4: User Selects Style
`AskUserQuestion`: which preview direction and what to adjust.

### Step 5: Photo (if used)
Two modes: **cutout** (subject layered over designed background) or **with-background** (full photo background with overlays).
1. **Photo brief**: pose, gesture, expression, framing, clothing, background (solid wall for cutout; in-scene for with-background).
2. **Photo prep**: convert HEIC→JPG, flatten EXIF pixels, inspect dimensions, and downscale preview per [references/photo-and-layout.md](references/photo-and-layout.md).
3. **With-background analysis**: read the downscaled photo, report key regions as y-percentages (head top, face, collar, hands, bottom), `AskUserQuestion` which regions to preserve (face + hands / face only / hands + product / other), then compute `background-size` and `background-position-y` per Layout Math in [references/photo-and-layout.md](references/photo-and-layout.md).

### Step 6: Final Composition & Render
- **Cutout**: run `uv run --script ${SKILL_DIR}/scripts/rembg_cutout.py <photo> /tmp/thumbnail-gen/person_nobg.png` and place `<img class="person">`.
- **With-background**: apply computed `background-size` / `background-position` on `.background`.
- Write `/tmp/thumbnail-gen/final.html`, render to `./cover-<name>.png` in user cwd, downscale a preview with `sips -Z 900` to inspect via Read, then present `./cover-<name>.png`.

## Output Checklist

- [ ] Headline ≤ 6 words, readable at small thumbnail size, ≤ 2 text elements
- [ ] Background intentional (no busy patterns or awkward black strips)
- [ ] Person cutout clean OR must-keep regions preserved in with-background
- [ ] ≤ 3 colors total; artistic text with strong contrast
- [ ] Logos (≤ 3) do not compete with person or text
- [ ] Dimensions match platform spec; final PNG written to **user cwd**
