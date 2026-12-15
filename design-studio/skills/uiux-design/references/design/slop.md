# Slop — what reads as AI-made

Read before handing over every version (the self-check in [drawing.md](../drawing.md), 「交付前自检」): the static
section always, the motion section when the version moves. Each entry is a look that gives the work away as a
training-data reflex. Its only exemption is the order in [design-law.md](design-law.md), "Whose word wins": a human
decision this time or a project `DESIGN.md` choice wins over an entry here.

Entries marked *(lint: `<id>`)* are also caught by the design lint, a hook on every canvas write; code polished
directly in the light track has no such check, so the line stays here.

## Static

### Defaults to reach past

- Aggressive purple/violet/indigo gradients or accents, the AI-default hex family *(lint: `ai-purple-indigo`)*.
- Centered hero over a dark mesh; three equal feature cards as the default feature row; generic glassmorphism;
  the same templated section rhythm on every page.
- Generic emoji feature icons (✨ 🚀 🎯 …) *(lint: `emoji-icon`)*.
- Rounded card with a left colored border accent, the "AI dashboard tile" *(lint: `left-accent-card`)*.
- Hand-drawn SVG humans / faces / scenery.
- An icon next to every heading; a gradient on every background.
- Warm beige / cream / peach page backgrounds, unless `DESIGN.md` chose them.
- Gradient text on large headers *(lint: `gradient-text`)*; neon glow; glassmorphism by default.
- Lucide icons as editorial/marketing decoration (decoration ≠ demonstration).
- More than ~12 raw hex values outside `:root`: tokens were not honoured.
- The brand accent token used 6+ times in the rendered body; cap at 2 visible uses per screen.

### Named looks

- **dark-glow**: zero-offset, saturated colored box-shadow used as an ambient glow.
- **radial-halo**: a saturated radial gradient glow behind content on a dark background.
- **marquee**: auto-scrolling ticker/marquee text or logo strip (also a motion tell).
- **gpt-thin-border-wide-shadow**: a thin 1px border paired with a wide, diffuse drop shadow (the "AI card"
  signature).
- **repeating-stripes-gradient**: a diagonal repeating-linear-gradient stripe texture as a fill.
- **codex-grid-background**: a decorative faint grid-line pattern behind content.
- **shape-assembled-illustration**: an illustration built from generic primitives (circles/blobs/triangles)
  standing in for real photography or a real screenshot.
- **theater-slop-phrase**: copy framing the product as a stage/performance ("take center stage", "the spotlight
  is yours").
- **calm-editorial-serif-default**: the *other* current AI default: a serif display face + ivory/olive/clay palette
  + generous whitespace, applied because it "looks premium" rather than because the brief calls for it.
  Self-check: (1) would this palette survive a brand-color swap: if yes, it's decoration, not identity; (2) is the
  serif carrying a specific brand claim, or just "editorial = trustworthy"; (3) does the whitespace serve the
  content's density, or hide a thin brief; (4) would three different briefs produce the same look: if yes, it's a
  template.
- **reference-averaging**: blending several references for one question into a safe median instead of picking the
  one whose reasoning answers it. A reference is evidence for a specific claim, not a vote; references that
  disagree are a decision for the human.

### Type

- Overused AI-default typefaces (Inter, Roboto, Fraunces, Geist, Plus Jakarta Sans, Space Grotesk) as an
  unexamined default: fine when `DESIGN.md` picked one deliberately; this is "did you choose it or default to it",
  not a ban.
- Oversized italic serif as a hero headline (Fraunces/Recoleta/Playfair-family italic at display size).

### Layout

- Max 1 uppercase-tracked eyebrow per 3 sections, hero included *(lint: `eyebrow-overuse`)*.
- Zigzag cap: max 2 consecutive image/text split sections; the 3rd consecutive is a fail.
- Layout-family repetition: one layout family (3-col cards, full-width quote, split) appears at most once per page;
  a page with 8 sections needs ≥4 families.
- Bento cell count = content count: never a blank tile to fill a grid; grids need background variety (not 6
  white-on-white text cells).
- Split header: "big left headline + small right floater paragraph" is banned as default; stack vertically (max-width
  65ch) unless the right column carries a real element.

### Copy and data

- Zero `—` (and separator `–`) in user-visible copy; use a period, comma, colon or ` - `, ranges take a hyphen
  (`2018-2026`) *(lint: `em-dash-copy`)*.
- No filler verbs/adjectives ("Elevate", "Seamless", "Unleash", "Next-Gen", …) *(lint: `filler-verbs` holds the
  list)*; no "Feature One / Feature Two" or lorem ipsum *(lint: `lorem-ipsum`)*.
- No invented metrics ("10× faster", "99.9% uptime") without a source; no fake-perfect numbers (99.99%, 1234567):
  organic data reads real (47.2%).
- No generic names/avatars ("John Doe", egg avatars): locale-appropriate, believable.
- No version labels as hero eyebrows (`BETA`, `V2.0`, `EARLY ACCESS`) unless the brief is a launch.
- No section-number eyebrows (`001 · Capabilities`), no `01 / 4` pagination labels on tiles.
- No scroll cues ("Scroll to explore", animated mouse icons) *(lint: `scroll-cue`)*.
- No locale/time/weather strips ("LIS 14:23 · 18°C"): agency-portfolio tells.
- No decorative status dots: a colored dot only when it conveys real semantic state, sparingly.
- Middle-dot `·` rationed: max 1 per metadata line *(lint: `middle-dot-chain`)*.
- No poetic section labels ("From the field", "On our desks"): plain functional labels or none.
- No photo-credit captions as decoration; no pills/tags overlaid on images.

### Assets

- No div-built fake screenshots: capture the real running product or use none.
- No hot-linked stock CDNs (unsplash/placehold); local assets under the canvas folder's `assets/`
  *(lint: `external-stock-image`)*.

## Motion

- Infinite-loop micro-animations; ambient loops in-app (the in-app ambient budget is zero, [motion.md](motion.md),
  "Restraint budget & in-app whitelist").
- **pulsing-dot**: a decorative pulsing status dot with no real state change; a pulse is earned only by a genuine
  live-data transition, otherwise a static indicator with a label.
- **blinking-cursor**: a decorative typing-cursor animation with no real text-entry purpose.
- **image-hover-transform**: an image that scales/rotates on hover for no functional reason.
- Bounce/elastic easing in-app: overshoot reads playful/toy-like, a marketing-register decision *(lint: `bounce-easing`)*.

## Provenance

open-design discovery §C (the defaults list, reconciled), taste-skill §0.D / §4.7 / §9.D / §9.F / §9.G, the
`impeccable` plugin v4.0.1 (`critique.md`, the named looks), `great-web-copy` (the filler-word extension),
motion-anything's `MOTION-SPEC.md` (the motion entries).
