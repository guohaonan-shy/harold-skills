# HTML Template, CSS Art Text, Archetypes, Design Rules & Fonts

Reference for `../SKILL.md` Steps 3 and 6.

## HTML Template Structure

```html
<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Noto+Sans+SC:wght@700;900&display=swap" rel="stylesheet">
<style>
  /* If custom fonts exist, load via @font-face — path is absolute under ${SKILL_DIR}/fonts/ */
  /* @font-face { font-family: 'Smiley Sans'; src: url('file:///<SKILL_DIR>/fonts/SmileySans-Oblique.ttf.woff2') format('woff2'); } */

  * { margin: 0; padding: 0; box-sizing: border-box; }
  body {
    width: {WIDTH}px;
    height: {HEIGHT}px;
    overflow: hidden;
    font-family: 'Smiley Sans', 'Noto Sans SC', sans-serif;
  }
  .thumbnail { position: relative; width: 100%; height: 100%; }

  /* Background — gradient, solid, or photo via background-image */
  .background { /* ... */ }

  /* Person — only used in cutout style */
  .person { position: absolute; bottom: 0; object-fit: contain; }

  /* Title */
  .title { position: absolute; font-weight: 900; /* see CSS Art Text Effects */ }

  /* Logos */
  .logos { position: absolute; display: flex; }
  .logos img { width: 80px; height: 80px; object-fit: contain; }
</style>
</head>
<body>
<div class="thumbnail">
  <div class="background"></div>
  <img class="person" src="file:///tmp/thumbnail-gen/person_nobg.png" /> <!-- cutout only -->
  <div class="logos"><img src="file:///<absolute-logo-path>" /></div>
  <h1 class="title">标题文字</h1>
</div>
</body>
</html>
```

### Path rules
- Because the HTML lives in `/tmp/thumbnail-gen/` but assets may live elsewhere, **use absolute `file://` URLs** in all `src` / `url(...)` references (fonts, logos, person cutouts, photos). Don't rely on relative paths — they break when HTML and assets are in different dirs.

---

## CSS Art Text Effects

### 1. Gradient Fill Text
```css
.title {
  background: linear-gradient(135deg, #FF6B35, #FFD700);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
}
```
> ⚠️ Avoid combining gradient text with `font-style: italic` — webkit clips the trailing characters. Use solid color for italic accents.

### 2. Multi-layer Stroke + Shadow (3D Pop)
```css
.title {
  color: #FFFFFF;
  -webkit-text-stroke: 3px #222;
  paint-order: stroke fill;
  text-shadow: 0 4px 0 #1a1a2e, 0 8px 0 #16213e, 0 12px 20px rgba(0,0,0,0.4);
}
```

### 3. Neon Glow
```css
.title {
  color: #fff;
  text-shadow: 0 0 10px #00f0ff, 0 0 20px #00f0ff, 0 0 40px #00f0ff, 0 0 80px #0066ff;
}
```

### 4. Bold Outline with Color Fill
```css
.title {
  color: #FFD700;
  -webkit-text-stroke: 4px #FFFFFF;
  paint-order: stroke fill;
  text-shadow: 4px 4px 0 rgba(0,0,0,0.3);
}
```

### 5. Embossed / Letterpress
```css
.title { color: #2d3436; text-shadow: 1px 1px 0 #fff, -1px -1px 0 rgba(0,0,0,0.2); }
```

### 6. Multi-color Gradient with Stroke
```css
.title {
  background: linear-gradient(180deg, #FF4444 0%, #FF8800 50%, #FFDD00 100%);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  -webkit-text-stroke: 2px #FFFFFF;
  filter: drop-shadow(3px 3px 0 rgba(0,0,0,0.3));
}
```

### Choosing the right effect
| Archetype | Recommended |
|-----------|-------------|
| Shock Face | #2 or #6 |
| Number Achievement | #4 |
| Tutorial | #1 (solid color for italic) |
| Secret Revealed | #3 |
| Controversial | #2 with red tones |
| Transformation | split — different effect per half |

---

## Thumbnail Archetypes

1. **Shock Face**: wide eyes, mouth open, hands near face. Text: "不敢相信…". High contrast dark bg + bright accent.
2. **Number Achievement**: confident pose pointing at number. Text: "10倍速", "7天学会". Bold mono bg.
3. **Transformation**: split composition, muted vs saturated. Text: "再见了 X", "从 X 到 Y".
4. **Controversial**: direct eye contact, slight smirk. Text: "Stop Using X". Red/orange accent.
5. **Tutorial / How-to**: friendly, gesturing. Text: "3步搞定…". Clean white/light bg + blue/teal accent.
6. **Secret Revealed**: finger to lips, leaning in. Text: "没人告诉你的…". Dark bg + gold accent.

---

## Universal Design Rules

### Text
- Headline: max 6 words. Punchy > complete.
- ≤ 2 text elements (headline + optional subtitle)
- Font weight 700-900
- Large enough to read at small thumbnail size

### Color
- Max 3 colors total
- Saturate more than real life
- Strong contrast vs background (stroke or shadow as insurance)

### Person
- Waist-up or chest-up — face fills 30-50% of frame
- Expression priority: shock > curiosity > excitement > confidence

### Logos
- White rounded-square badge with subtle shadow
- Max 3 logos
- Empty space opposite the person

### Logo Sources (priority order)
1. User provides files
2. logo.dev API (requires `LOGO_DEV_KEY` env var)
3. Skip if not needed

**Brand domain caveat**: `claude.ai` returns the Claude orange flower; `anthropic.com` returns the Anthropic A-mark. They are NOT interchangeable.

**White-on-color logo**: when overlaying a white logo on a colored badge, do NOT use `filter: brightness(0) invert(1)` on a PNG with a white background — it produces a solid white block. Use an inline SVG with `fill: white`, or get a transparent-background PNG.

---

## Font Setup

Strategy:
1. Check `${SKILL_DIR}/fonts/` for `.woff2` files → load via `@font-face` with absolute `file://` URL
2. Fall back to Google Fonts CDN (Noto Sans SC weight 700/900)

Currently bundled in `${SKILL_DIR}/fonts/`:
- `SmileySans-Oblique.ttf.woff2` — 得意黑 (Smiley Sans Oblique), commercial-use friendly, great for Chinese title hooks

When a needed font isn't bundled and a CDN path 404s, download the official release zip from GitHub (e.g. Smiley Sans from `atelier-anchor/smiley-sans` releases). Do not depend on third-party CDN mirrors — they break.

See [../fonts/README.md](../fonts/README.md) for the recommended commercial-use Chinese title font list.
