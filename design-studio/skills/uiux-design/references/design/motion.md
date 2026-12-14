# Motion — law, build, and verification

Read when the human names a motion ([drawing.md](../drawing.md), 「动效」): to decide whether it earns a place, then to
build and verify it on the signed-off static version. The law below is adapted from motion-anything's
`MOTION-SPEC.md` (Apache-2.0; itself aligned with Material motion, Apple HIG, and Emil Kowalski's principles). **The
target project's `DESIGN.md` Motion chapter wins on any conflict** (it holds global principles, bans, and house
duration/easing tokens, no list of specific animations); this file quantifies what it leaves open and is the default
law when there is none ([design-law.md](design-law.md), "Whose word wins"). The motion tells are in
[slop.md](slop.md), "Motion".

## 开不开 — when to open

Motion serves the **block's job**, taken from that block's intent entry in the intent file
([intent-file.md](../intent-file.md), 「意图条目」). Open the stage only when a block's job is one of four:

| job | What motion does there |
|---|---|
| **状态** (state) | Makes "which state is this, which did it just come from" readable (loading, disabled, expand, selection changes) |
| **结果** (result) | Makes the result of a user intent visible (submit succeeded, delete undoable, a count changes) |
| **身份** (identity) | Makes the brand's character felt in one action (a marketing-register signature move) |
| **氛围** (atmosphere) | Keeps the environment alive while the subject is still (**marketing register only**; the in-app ambient-loop budget is zero) |

"Looks more alive" is not a job; motion without a job is filler. If none match, don't open the stage
and say so in one line of this round's `notes.md`. Every moving element owes **one sentence of reason** tied to that job;
an element with no such sentence is cut, not tuned.

## First principles

Verbatim where possible.

1. **Motion must mean something.** Every animation gives feedback, shows a relationship / continuity,
   or directs attention. If it does none of these, cut it. "It looked cool" is not a reason.
2. **The best motion is felt, not noticed.** If users consciously notice it, it is usually too slow,
   too big, or too frequent.
3. **Restraint is the craft.** A single, well-placed moment beats ten.
4. **Performance is part of taste.** Janky motion reads as cheap.
5. **Accessibility is non-negotiable.** Always honor `prefers-reduced-motion`.

## The Motion Pyramid — how much justification an animation needs

Answer "should this exist at all" before "how to build it"; steeper levels need a stronger, more
specific reason (a vague "it'll feel nice" only clears Level 1):

1. **Micro-feedback** — hover/press/focus changes. Acknowledges the input happened. Almost always
   earns its place; keep it in the shortest tokens.
2. **State transition** — a value/tab/step changes and the UI shows before→after (sliding indicator,
   crossfade, expand/collapse height). Continuity: track *what* changed without re-scanning.
3. **Entrance/attention** — new content, a toast, a highlight pulse on a genuine update. Directs
   attention to something needed *now*, not "nicer with a fade". Counts against the restraint budget.
4. **Expressive/atmospheric** — ambient loops, marketing flourishes, brand-personality motion. A
   specific brand reason tied to the register dial; marketing only. A Level 4 animation proposed
   in-app is a register mismatch, not an implementation question.

## Duration tokens

Do not invent durations. The larger the element or distance, the longer — but stay in band. In-app
micro-interactions are almost always `fast`.

| Token | ms | Register | Use for |
|-------|----|----------|---------|
| `instant` | 80–120 | both | hover/press feedback, tiny state flips |
| `fast` | 140–220 | both | micro-interactions, button/toggle states, small reveals — **the in-app default** (the house 150–220ms band) |
| `base` | 220–320 | both | standard transitions, panel enter (e.g. `panel-enter` = 220ms) |
| `slow` | 320–500 | both | cross-screen / section transitions — nothing else should take this long |
| `deliberate` | 500–800 | marketing only | hero moments, celebratory bursts |
| `cinematic` | 800–2000 | marketing only | launch-film moments |

## Easing tokens

| Token | value | Use for |
|-------|-------|---------|
| `ease-out` | `cubic-bezier(0.22, 1, 0.36, 1)` | **default** — things entering / responding (the house curve) |
| `ease-in` | `cubic-bezier(0.4, 0, 1, 1)` | things leaving the screen |
| `ease-in-out` | `cubic-bezier(0.65, 0, 0.35, 1)` | moves that start and end on screen |
| `spring-soft` | spring(stiffness ~170, damping ~26) | organic feel; hover lift |
| `spring-snappy` | spring(stiffness ~300–380, damping ~30–32) | crisp controls; e.g. `tab-indicator` = spring(380, 32) |

Linear is for continuous loops only (spinners). **No bounce/elastic in-app**: overshoot reads
playful/toy-like, a marketing-register decision *(lint: `bounce-easing`)*.

## Restraint budget

Per visible viewport; parts composed together (library blocks, recipes) that each want "the one
moment" count as a **sum** — pick one.

- **≤ 1** celebratory / attention-grabbing moment.
- **≤ 3** simultaneous entrances; stagger the rest at **40–80ms**, the whole sequence finishing within
  `slow` (≤500ms).
- **In-app: zero ambient loops** (ambient decoration is slop). Marketing: at most one ambient/looping
  animation on screen.
- **Never auto-play celebratory motion.** Delight triggers on user intent (tap/submit), not load.

## The in-app whitelist vs marketing

- **In-app** motion comes from the project's whitelist (its `DESIGN.md` Motion chapter). With none
  declared, the default whitelist is: sliding tab/segment indicator · highlight reveal · hover lift
  (~1px + shadow-md) · content crossfade/small rise · clean connectors. Anything beyond is a
  `DESIGN.md` deviation — surface and ask.
- **Marketing** may go bigger (beams, spotlight, tracing reveals, staggered scroll moments), on-brand
  (the project's own accent and neutrals), within this budget and the a11y floors.

## Performance and craft rules

- Animate **`transform` and `opacity` only**: a layout-triggering property recomputes layout every frame
  instead of compositing on the GPU; a translate replaces a top/left animation, a scale most width/height
  animations. Name the 1–2 properties actually transitioned, never `transition: all` *(lint: `layout-transition`)*.
- `will-change` sparingly; remove it after the animation ends. Target 60fps; if a pattern can't hold
  it, simplify. Clean up: cancel timers/rAF, remove injected DOM (particles).
- **Set `transform-origin` explicitly** with any `scale`/`rotate` — the default `50% 50%` is rarely
  right; a menu opening from a trigger pivots from the trigger's corner (`top left` / `top right`).
- **SVG scale/rotate needs a wrapper**: wrap the animated content in a `<g>` with
  `transform-box: fill-box` for consistent pivoting across browsers.
- **Every animation is interruptible by user input** (a second click, a route change mid-animation);
  otherwise the UI feels queued/stuck.
- **Off-screen/hidden animations pause** — including loops that *are* allowed (a marketing loop still
  must not burn cycles off-screen).
- **Focus is not lost or skipped during an animation**: an element entering, exiting, or reordering
  stays in the tab order until it has genuinely left the DOM. Check animated lists/panels
  specifically; the static focus-order checks in `accessibility-baseline.md` don't cover a moving
  target.

## Reduced motion

Mandatory. Every animation ships a `prefers-reduced-motion: reduce` fallback: `scale-only` (a tiny
scale/opacity cue), `crossfade`, or `none` (instant end state).

- **The reveal enhances an already-visible default — never gate content visibility on a transition**
  (it ships blank on hidden tabs / headless renders; an a11y floor, not a preference).
- **The fallback preserves state change and hierarchy, not just kills everything.** No global
  near-zero duration override (forcing every transition to `0.01ms`): it makes a real state change
  (a tab indicator showing which tab is active) imperceptible. The reduced variant still *shows* the
  change (snap, crossfade, instant swap).
- The flashing floor (WCAG 2.3.1) is in `accessibility-baseline.md`.

## Freezable timeline — how motion is verified

A single screenshot can't verify motion, and `getComputedStyle` mid-transition reads the *target* (a
frozen animation looks fine). The falsifiable signal is **deterministic frames** *(from
motion-anything's `MA_RUNTIME`)*:

1. **Every motion preview exposes a seek handle**, in a page-level script after the blocks:
   ```js
   // Freezable timeline: pause every animation at global time T (ms) for deterministic capture.
   // The canvas mounts each block in a Shadow DOM, which document.getAnimations() does not reach:
   // collect from the document and from every open shadow root under it.
   window.__maTimeline = {
     duration() { return TOTAL_MS; },
     animations() {
       const all = [...document.getAnimations()];
       const walk = (root) => root.querySelectorAll('*').forEach((el) => {
         if (el.shadowRoot) { all.push(...el.shadowRoot.getAnimations()); walk(el.shadowRoot); }
       });
       walk(document);
       return all;
     },
     seek(t) {
       this.animations().forEach(a => { a.pause(); a.currentTime = t; });
       // CSS-delay-based entrances not covered by getAnimations() (e.g. paused-at-load
       // keyframes): set animationDelay = -(t - ownDelay) with animationPlayState 'paused'.
     },
     resume() { this.animations().forEach(a => a.play()); },
   };
   ```
   WAAPI/CSS animations are seekable through `getAnimations()`; pure rAF/JS-clock motion is not
   — prefer WAAPI/CSS for choreography, or expose the JS clock through the same `seek(t)`.
2. **Verify by seeking, not by waiting**: run `__maTimeline.seek(t)` in the page (arbitrary JS via the browser tool; with one that can't, hand the step back as 未完成) at t = 0 / mid /
   end (+ keyframes of interest) → screenshot each → confirm the frames DIFFER and match the intended
   choreography. Identical frames = the animation never played. For scroll-driven or pointer
   interactions the timeline can't cover, capture before / during / after instead.
3. **Reduced-motion check**: emulate `prefers-reduced-motion` and confirm the fallback.
4. A seekable preview can later be rendered frame-exact to MP4/GIF (motion-anything's
   `html-capture.js` / HyperFrames) if motion recordings are ever needed.

## Recipe library

Parts, not paste. `~/projects/motion-anything/recipes/` (when present on this machine; skip silently
if absent) — ~400 dependency-free recipes, each a folder with `recipe.motion.yaml` + self-contained
`preview.html` + implementation, used alongside component/motion libraries (e.g. Aceternity, React
Bits). **Respect `avoid_when` + `restraint`** in each yaml: a recipe whose `avoid_when` matches the
context is discarded, whatever it looks like. **Adapt into the project's language** (the tokens above
+ `DESIGN.md`), never paste defaults.

## Build on the canvas

1. **Motion concept**, written: for each moving/interactive element, its one-sentence reason, its category
   (entrance / hover-press / state-transition / …, motion-anything's MOTION-SPEC §7 taxonomy), and its duration &
   easing tokens (the project's own when its Motion chapter has them). Sum the entrances against the restraint
   budget before building.
2. **Parts, not paste**: component/motion libraries + the project's own (`motion` / framer v12, `gsap`, sibling
   components) + the recipe library; adapt everything into the project's tokens. Match or extend the interactions
   of the sibling shipped components.
3. **Build on the static HTML**: copy the signed-off static version to
   `docs/design/tmp/<设计名>/canvas/motion-v1.html` and version up from there ([canvas.md](../canvas.md); the lint
   hook watches it too). On a canvas with `canvas.js` it is a canvas too: one block per motion, its script attached
   with the canvas's `taste.setup('<block id>', (root) => …)` (scripts inside a `<template>` are dropped), looping on
   its own with a pause. The static versions carry no autoplaying script: the comparison can only freeze CSS
   animations. React-heavy preview → inline `react@18.3.1` + `react-dom@18.3.1` + `@babel/standalone` + framer
   (`window.Motion`); else plain HTML + CSS + small JS on the tokens. Motion is a layer on top: a layout problem
   found here is written down and put to the human, never quietly re-skinned.
4. **Expose the freezable timeline** and the **reduced-motion** fallback, per their sections.
5. Open it as a `file://` address and drive it with the session's headless browser tool (the caller's way of using
   it, when the task gives one): navigate, interact, capture.

## Definition of done

Before a motion version goes to the judge or the human, every produced motion:

- [ ] Serves feedback, continuity, or attention, stated in one sentence in `notes.md`; clears the Motion Pyramid.
- [ ] Duration + easing from the tokens, appropriate to element size.
- [ ] Within the restraint budget; in-app additionally within the whitelist; none of [slop.md](slop.md)'s motion
      entries.
- [ ] Transforms/opacity only; cleans up after itself; keeps focus and keyboard order mid-animation
      ([accessibility-baseline.md](accessibility-baseline.md)); pauses offscreen.
- [ ] Working `prefers-reduced-motion` fallback; content visible without the transition.
- [ ] The canvas exposes `__maTimeline.seek(t)` and the frame check ran.
- [ ] Usability the motion touches passes [critique.md](critique.md).

A motion round is an ordinary round: the judge gets **frame sequences** (`__maTimeline.seek(t)` at t = 0 / mid /
end plus keyframes, in time order; before / during / after for what the timeline can't cover) instead of
screenshots. When the motion is done the human watches the running canvas; the hand-back's 「改了什么」 carries each
motion's reason sentence and tokens, the reduced-motion fallback, the restraint tally for the viewport, the
frame-evidence paths, and every `DESIGN.md` deviation and why. A genuinely new in-app motion pattern gets a
candidate on sign-off ([design-law.md](design-law.md), "DESIGN.md governance and candidates"), never a direct edit
to `DESIGN.md`.
