# Design law — what to draw

Read before drawing, together with [drawing.md](../drawing.md) (how to draw). This file says what the surface should
look like: posture, hierarchy, color, and whose word wins. The other principle files load behind the pointers in
drawing.md, each when its case comes up.

**Examples are fictional.** "Register dials" and "Floors" are filled in for a fictional product, **Fieldnote** (a
notebook app for field researchers), only to show how concrete a dial or a floor should be. They are not defaults.

## Whose word wins

When sources disagree, follow them in this order, highest first:

1. **The accessibility floor** (the A11y line under "Floors"; contrast, focus visible, reduced motion).
2. **What the human said this time**: a decision made or spoken in the current session, recorded in the intent
   file's 「人的决定」.
3. **The project's `DESIGN.md`** (plus `PRODUCT.md` when present): the product and visual source of truth. This
   file never restates its values, only names the kinds of floors it holds.
4. **The personal `TASTE.md`**, when the caller gave one.
5. **This plugin's generic principles**: this file and the ones it points to.

When `DESIGN.md` picks something generic advice flags (e.g. "avoid Inter as a display face"), the `DESIGN.md`
decision wins; palette-rotation advice is likewise overridden for a brand-locked project. When the project has no
`DESIGN.md`, the generic law is the default: continue with it, say in the hand-back that no project design law was
found, and suggest `design-studio:design-modeling`, section 新建 (live UI), or making the language the first intent
of the intent grill (no live UI). A missing doc is a degradation, never an abort.

## Posture

- **Embody the specialist**:
  - **Landing / marketing surface** → brand designer. One hero, 3–6 sections, real copy, **one** decisive flourish.
    Read [landing.md](landing.md).
  - **In-app product surface** (report, dashboard, task flow) → systems designer. Information density is the
    feature; calm is the identity; no decoration.
- **Concept before references**: the concept comes from the product's own truth (data model, the user's job on this
  surface, reachable states, the language of shipped sibling components), never from "what a dashboard looks like".
  A reference answers a named structural, coverage or state question; it never supplies the visual skin.
- **The category-reflex check**: at two altitudes. If someone could guess the design from the surface's category
  alone, it's the first training-data reflex; if they could guess it from category-plus-anti-references, it's the
  trap one tier deeper. Rework until neither is obvious. The reflexes are catalogued in [slop.md](slop.md).
- **Honest placeholders beat fake stats**: without a real value, use a short labelled stub or a grey block, never
  invent one.

**The Design Read.** Before the first version, state in one line:

> **"Reading this as: \<surface kind\> for \<audience\>, register \<in-app | marketing\>, leaning toward
> \<direction / aesthetic family\>."**

Read these signals first: surface kind · vibe words the user used · references they linked · audience · existing
brand assets · quiet constraints (a11y-first, trust-first). The register is decided here and never drifts.

**Register dials** (the Fieldnote calibration; re-tune per target project):

| Dial | In-app (product) | Marketing (public) |
|---|---|---|
| DESIGN_VARIANCE | medium-low: calm; emphasis from the accent ring + motion | medium-high: livelier, cinematic allowed, on-brand |
| MOTION_INTENSITY | low–medium: the in-app whitelist only | medium–high: bigger signature moments |
| VISUAL_DENSITY | medium: a working notebook | medium: anchor moments + natural-height content sections |

## Floors

A floor is a token or a measurable rule, never an adjective. A target project's own `DESIGN.md` floors replace these
Fieldnote examples; only the a11y floors are universal. Never relax the project's floors.

- **One Voice**: Signal Teal `#0b7285` is the only structural loud color; categories ride on a dot/label.
- **Retired-Neon**: the launch identity's neon `#39ff14` accents, glow shadows and dark mesh backgrounds are retired.
- **Soft-Elevation**: every shadow blurred and near-neutral; selection = accent ring + tint.
- **Whitelisted-Motion**: in-app motion from a short named whitelist only; bigger moments are marketing-only.
- **Motion-Earns-It**: motion marks a real change; ambient decoration is slop.
- **One-Display-Face**: one sans display family; no serif display anywhere (serif for long-form body only).
- **A11y floors**: contrast ≥4.5:1 body / ≥3:1 large text / ≥3:1 controls, icons and focus indicators, measured on
  the real rendered page (`getComputedStyle`); a non-color cue for every color-carried meaning; focus-visible ring;
  reduced-motion alternative for every animation; never gate content visibility on a transition. The full
  compliance floor, touch-target table and keyboard/ARIA discipline are in
  [accessibility-baseline.md](accessibility-baseline.md).

## DESIGN.md governance and candidates

- **T1 identity floors and T3 bans** never relax silently. Usual territory: a11y (reduced motion included), the
  single-accent identity, a retired previous identity, the elevation language, the motion principles and bans, the
  restraint budget, the selection treatment, the display face.
- **T2 defaults** (neither a floor nor a ban: density, component treatments, responsive container behavior,
  promotion hierarchy, disclosure, motion defaults): a deviation is drawn as a named variant and put to the human
  as a question. A silent deviation is a workflow failure.
- **On sign-off, write candidates only.** Each signed-off decision that might generalize (a winning T2 deviation, a
  new treatment, a new in-app motion pattern, a legitimate new token from the drift check) becomes one line in the
  freeze record's `设计法候选` section, naming the archive object it will hang on (page, component, motion or
  journey), in the shape `design-studio:design-modeling`, section 设计法候选的形态, defines. Nothing goes under
  `delta/` at freeze. An empty section is valid only when stated: one line, 「无」. A new pattern shipping with no
  candidate is the failure mode.
- Stop there. Distilling later runs every candidate through `design-studio:design-modeling`, section 准入分层表,
  with the human. The design work never writes or bootstraps `DESIGN.md`.

## Hierarchy — content → expression, at every altitude

"Which color should this badge be" is almost never the real question: "what behavior is reachable, and how
important is this signal to the user's decision" comes first, and both have answers before taste. The states come
first ([drawing.md](../drawing.md), 「各状态先列全」), then:

1. **Content inventory**: every element this surface must show, from the data model and the user's job, not from
   "what such pages usually have".
2. **Priority ranking**: by the user's job: first scan / second scan / on demand. Hard constraint at every
   altitude: **≤1 primary, 2–3 secondary, everything else quiet.** If two feel primary, demote one.
3. **Weight assignment**: map each rank to a treatment with the altitude's levers. Visual weight matches decision
   weight; nothing gets emphasis "because it looks nice".
4. **Congestion budget**: check the altitude's cap. Over budget → demote a signal or move it down the position
   ladder; never solve congestion by making everything louder.
5. **Verify: the squint test.** Blur the details: a stranger must still name the primary and the secondaries, in
   order. Name the failure: **flat** (everything equal = a wall) or **noise** (too many competing).

| Altitude | Inventory lists… | "Weight" is spent as… | Budget |
|---|---|---|---|
| **Page / surface** | modules / sections | **area, position (above/below fold), order, grouping, whitespace** | 1 dominant module per screen; ≤5 named groups |
| **Module** | elements within a module | size, type scale, alignment, density | ≤3 visible hierarchy levels |
| **Component** | signals on one component | **the weight ladder, font weight, the position ladder** | ≤1 L4 · ≤2 L3 · ≤4 signals total |

At page altitude weight is spent in space; at component altitude, in ink. The ranking logic never changes, only the
currency. A dominant element earns its place through at least two levers pointing the same way (bigger AND first;
filled AND heavier); a single lever reads as accident.

**The weight ladder** (component altitude; token names are examples):

- **L4 loud**: saturated deep fill + white text. Reserved for the single most decision-relevant signal.
- **L3 present**: brand/semantic tint background + dark text (`primary-subtle`, the feedback tints).
- **L2 quiet**: hairline-outlined pill, or emphasis by font weight alone.
- **L1 silent**: plain text / `muted-foreground` metadata.
- **Non-color redundancy**: every emphasized signal also carries a non-color cue (position, an icon, a text label).

**The position ladder** (progressive disclosure, all altitudes): **in content flow → corner-anchored → behind
hover/expand → next page/level.** Demoting a signal down this ladder is the standard answer to congestion, not
shrinking everything, not another color.

**Congestion budgets**:

- Reserve the strongest contrast for the **single goal-relevant action or signal** per surface. Repeated
  attention-grabbers train banner blindness: "importance solved by red dots and badges everywhere".
- Working memory holds ~4 items: ≤4 simultaneous signals per component, ≤4 items per group, ≤5 top-level groups.
  5–7 is pushing it; 8+ is overloaded.
- Decision screens: 3–5 visible primary options, exactly one marked recommended, never a flat wall.
- The budget is a feature: hitting it forces the priority conversation step 2 should have settled. Argue rank, not
  hue.

**Worked example.** A trail card in a hiking app (fictional): title, region, permit-required qualifier, difficulty,
NEW recency, distance/elevation meta. For the hiker's job (pick a trail for Saturday): permit = primary (changes the
decision) → L4; difficulty = secondary → L3 tint; NEW = tertiary; meta = silent → L1. Three inline badges + NEW is
congestion → NEW moves to the corner anchor. Squint: the L4 badge and the title survive.

## Color application — roles, dosage, text-on-fill

`DESIGN.md` owns which colors exist (with none, the theme/tokens in the code); this owns how much and where.

- **Build roles, not a bag of swatches**: canvas / elevated surface, primary / secondary text, action / focus /
  selection, borders, semantic states, data-category. A color without a role is decoration and gets cut.
- **Two separate systems, never conflated**: semantic color (success / error / progress) vs data-category color
  (badge tier, content category). One element speaks one system.
- **Name the dosage strategy before assigning**: in-app default is **Restrained**: tinted neutrals + the accent on
  ≤10% of the surface. A marketing moment may go **Committed**: one saturated color carrying 30–60%, deliberately
  and on-brand. Either way One Voice holds.
- **Rarity gives an accent force**: don't spend the primary-action color on decoration; the strongest color owns one
  region.
- **Text on color fills**: a saturated mid-luminance fill (L ≈ 0.42–0.78, chroma ≥ 0.08) takes **white** text
  (primary buttons, filled badges, status pills, filled callouts). Dark text belongs only on pale (L > 0.85) or
  pure-neutral fills. A badge accent is saturated OR clearly light OR clearly dark; a muddy mid-tone can't hold text
  either way.
- **Secondary text derives from the foreground/surface hue** (a step toward the surface), never a washed-out
  generic grey.

## Proof map

For every claim, number, testimonial, logo, or screenshot the UI shows, trace it to one of four routes before it
ships:

- **Reuse a real product asset**: preferred whenever the surface claims something about the product itself.
- **Reconstruct from verified real state**: HTML/CSS/SVG built from an actually-observed UI or data shape, never
  inventing a feature or a number.
- **Source licensed/owned media**: record provenance and any crop/processing applied.
- **Mark unsupported**: an honest labelled placeholder or grey block. Never a fake logo, a fabricated metric, or a
  generic stock avatar.

## Close-out

Every version, before the self-check in drawing.md hands it on:

1. **Lint**: the lint hook ran clean on the final write; every P0 passes. P1s are fixed or justified in `notes.md`.
2. **Five dimensions** (score silently 1–5): **Philosophy** (does the posture match what was asked, or did you drift
   back to a favourite default?) · **Hierarchy** (does the eye land in one obvious place per screen?) · **Execution**
   (typography, spacing, alignment, contrast: right, or just close?) · **Specificity** (is every word, number, image
   specific to this brief?) · **Restraint** (one accent used at most twice, one decisive flourish, or three
   competing?). Any dimension under 3/5: fix the weakest, re-score.
3. **Restraint over ornament**: "One thousand no's for every yes." A single decisive flourish (one orchestrated load
   animation, one striking pull quote, one piece of real photography) separates work from a sketch; three competing
   flourishes turn it back into noise.

## Provenance

Distilled from taste-skill (upstream `Leonxlnx/taste-skill`: the Design Read, §0), the open-design prompt core
(discovery §A posture, §I restraint, Steps 7–8 close-out, its `craft/typography-hierarchy.md`), the `impeccable`
plugin v4.0.1 (the category-reflex check, `layout.md`, `reference/colorize.md`, `scripts/palette.mjs`), and a
design-lib research repository's `design-landing` / `design-landing-plan` skills (the proof map). Every check runs on this plugin's own scripts and
references, with no runtime read of an external skill.
