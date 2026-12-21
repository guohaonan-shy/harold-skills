# Design law — what to draw

Read before drawing, together with [drawing.md](../drawing.md) (how to draw). This file holds the hard constraints and
project contracts; the AI tell blacklist lives in [slop.md](slop.md), and copy / landing / motion load on demand from
[drawing.md](../drawing.md).

## Whose word wins

When sources disagree, follow them in this order, highest first:

1. **The accessibility floor** (below).
2. **What the human said this time**: recorded in the intent file's 「人的决定」.
3. **The project's `DESIGN.md`** (plus `PRODUCT.md` when present): the product and visual source of truth.
4. **The personal `TASTE.md`**, when provided.
5. **This plugin's generic principles**: this file and the ones [drawing.md](../drawing.md) points to.

When `DESIGN.md` chooses something generic advice flags, `DESIGN.md` wins. When a project has no `DESIGN.md`, continue
with these defaults, note its absence in the hand-back, and suggest `design-studio:design-modeling` (「新建」) to
bootstrap one. A missing doc is a degradation, never an abort.

## Floors

Universal hard floors (never relaxed silently; a project's `DESIGN.md` adds its own identity floors and bans):

- **A11y**: contrast ≥4.5:1 body / ≥3:1 large text, controls, icons and focus rings (measured on rendered
  `getComputedStyle`); non-color cue for every color-carried meaning; visible focus ring and keyboard reachability;
  touch targets ≥44px on touch surfaces; `prefers-reduced-motion` fallback for every animation; never gate content
  visibility on a transition; no flashing >3×/sec.
- **Hierarchy cap**: at every altitude, **≤1 primary**, 2–3 secondary, everything else quiet. If two elements feel
  primary, demote one; solve congestion by demoting down the disclosure ladder (in-flow → corner → hover/expand →
  sub-page), not by adding borders or cards-inside-cards.
- **Register**: **In-app** surfaces are calm, dense, zero-decoration workbenches (no ambient loops). **Marketing**
  surfaces allow one decisive flourish per viewport and a clear funnel ([landing.md](landing.md)).

## Color application

`DESIGN.md` (or shipped code tokens) owns which colors exist; this owns dosage:

- **One Voice / accent cap**: tinted neutrals carry the surface; the brand accent appears on **≤10% of the viewport
  and at most 2 visible places per screen** (e.g. primary CTA + one focal control). Never spend the brand accent on
  decoration.
- **Separate semantic from category**: semantic color (error / warning / success) and data-category color never share
  a role on the same element. On neutral metric bars, highlight only the outlier that needs action.
- **Text on fills**: saturated mid-luminance fills take **white** text; dark text belongs only on pale or neutral
  fills.

## Proof map

Every claim, metric, logo, or screenshot shown on a surface must follow one of four routes:

- **Reuse a real product asset**, or **reconstruct from verified real state** (never invent a feature, testimonial, or
  number).
- **Source licensed/owned media** (record provenance), or **mark unsupported** with an honest labelled placeholder.

## DESIGN.md governance and candidates

- **T1 identity floors and T3 bans** never relax silently. **T2 defaults**: draw any deviation as a named variant and
  ask the human — never deviate silently.
- **Prototypes and candidates obey the same contract**: even throwaway inline interactive prototypes and design-stage
  candidates must follow `DESIGN.md` (tokens, type, colors, floors/bans; or the project's live style when absent) and
  reuse existing project components (`DESIGN.md`, `docs/design/library/`, or shipped code), varying only the dimension
  being compared.
- **DESIGN.md drift check** (before sign-off, when `DESIGN.md` exists): sample computed values (color, spacing, type
  scale, radius) from the rendered preview against the project's declared tokens. Any off-token value is either fixed
  to a token or named as a candidate.
- **On sign-off, record candidates only**: capture generalizable decisions in `intent.md` and the lightweight sign-off
  summary (or as candidates via `design-studio:design-modeling`, naming the archive object; 「无」 if none). Never edit
  `DESIGN.md` silently during design; any rule update goes through `design-studio:design-modeling` with human approval.

## Close-out

Before handing over any version:

1. **Lint**: the lint hook ran clean on the final write with zero P0s; every P1 is fixed or justified in `notes.md`.
2. **Slop check**: pass [slop.md](slop.md) (static; add motion if the version moves).
3. **Squint & restraint**: blur the page — one obvious primary focal point, accent used ≤2 times, no nested card walls,
   every word and number grounded in the brief.
