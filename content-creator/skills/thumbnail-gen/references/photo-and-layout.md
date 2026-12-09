# Photo Handling, Layout Math, Multi-ratio Derivation & Scripts

Reference for `../SKILL.md` Steps 3, 5, 6 and multi-ratio derivation.

## Photo Handling

### HEIC → JPG
PIL cannot read HEIC directly. Convert via `sips` first:
```bash
sips -s format jpeg <in.heic> --out <out.jpg>
```

### EXIF orientation
`sips -r N` only modifies the EXIF rotation tag — PIL and rembg read raw pixels and ignore the tag, so orientation may differ from Preview. Flatten EXIF into pixels before any further processing:
```bash
python3 -c "from PIL import Image, ImageOps; img=ImageOps.exif_transpose(Image.open('<in>')); img.save('<out>')"
```

### Inspect dimensions
```bash
sips -g pixelWidth -g pixelHeight <photo>
```

### Preview for the assistant (Read tool)
Read refuses images > 2000 px in many-image contexts. After each screenshot/preview, downscale before reading:
```bash
sips -Z 900 <large.png> --out <preview.png>
```

---

## Layout Math (with-background)

Given:
- Original photo `W × H` (e.g. 2316 × 3088, ratio 0.75)
- Target canvas `W' × H'` (e.g. 1440 × 1080, ratio 1.33)
- Must-keep y-range in original photo: `[y0, y1]`

**Step 1 — Fit strategy**:
- Photo ratio == canvas ratio → `background-size: 100% auto`, `background-position: center top`. No cropping.
- Ratios differ, can afford to crop one axis → `background-size: cover`, adjust `background-position`.
- Neither axis can be cropped without losing critical content → `background-size: <W'>px auto` (or `auto <H'>px`), fit one axis, fill the remaining strip with a sibling background (gradient / blurred copy / solid).

**Step 2 — Compute `background-position-y` for cover mode**:
- Cover scale `s = max(W'/W, H'/H)`
- Scaled height `H_s = H * s`
- Total cropped pixels `crop = H_s - H'`
- For `[y0, y1]` to remain visible: `top_offset` must satisfy `top_offset ≤ y0*s` AND `top_offset + H' ≥ y1*s`
- `bg-position-y%` = `(top_offset / crop) * 100`

**Step 3 — Sanity check**: mentally map the 4 reference y values (head, face, collar, hands) into canvas coords; confirm they fall where you expect before rendering.

Document the chosen layout in an HTML comment so subsequent revisions don't re-derive it.

---

## Multi-ratio Derivation

When the user already has a cover at ratio A and wants ratio B for the same content:

1. Read the existing HTML.
2. List reusable assets: photo path, title HTML, icon set, card images.
3. Compute new canvas dimensions from the target platform.
4. **Recompute only what changed by ratio**:
   - Photo `background-size` / `background-position` (re-run Layout Math above)
   - Element positions (title, icons, cards) — proportionally OR by re-anchoring to features in the photo (face center, hand position)
5. Write a new HTML to `/tmp/thumbnail-gen/<name>-<ratio>.html`.
6. Render to a new PNG in cwd, e.g. `./cover-<name>-4x3.png`.

Do NOT re-prompt for content, style, photo, or copy. Only ask if the new layout has genuinely ambiguous positioning.

---

## Scripts

Both scripts use **uv inline metadata** — dependencies auto-resolve on each run, nothing to pre-install except `uv` itself. Run from any cwd.

### Screenshot
```bash
# One-time browser install:
uv run --script ${SKILL_DIR}/scripts/screenshot.py --install

# Render:
uv run --script ${SKILL_DIR}/scripts/screenshot.py <html> <output_png> [--width 1080] [--height 1440] [--scale 2]
```

### Background removal
```bash
uv run --script ${SKILL_DIR}/scripts/rembg_cutout.py <input_photo> <output_png>
# First run downloads ~170MB U^2-Net model to ~/.u2net/
```
