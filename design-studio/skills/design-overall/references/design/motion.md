# Motion — law, build, and verification

Read when the human names a motion ([drawing.md](../drawing.md), 「动效」): to decide whether it earns a place, then to
build and verify it on the signed-off static version. The project's `DESIGN.md` Motion chapter wins on any conflict
([design-law.md](design-law.md), "Whose word wins"). Motion tells live in [slop.md](slop.md), "Motion".

## 开不开 — when to open

Motion serves the **block's job**, taken from the intent file ([intent-file.md](../intent-file.md), 「意图条目」). Open
the stage only when a block's job is one of four:

| job | What motion does there |
|---|---|
| **状态** (state) | Makes "which state is this, which did it just come from" readable (loading, disabled, expand, selection) |
| **结果** (result) | Makes the result of a user intent visible (submit succeeded, delete undoable, a count changes) |
| **身份** (identity) | Makes the brand's character felt in one action (a marketing-register signature move) |
| **氛围** (atmosphere) | Keeps the environment alive while the subject is still (**marketing register only**; in-app ambient budget is zero) |

"Looks more alive" is not a job. If none match, don't open the stage and note it in one line of `notes.md`. Every
moving element owes one sentence of reason tied to that job; cut anything without one.

## Restraint budget & in-app whitelist

Per visible viewport (composed parts count as a sum):

- **≤ 1** celebratory / attention-grabbing moment; **≤ 3** simultaneous entrances (stagger 40–80ms, total ≤500ms);
  never auto-play celebratory motion on load.
- **In-app**: zero ambient loops. Motion stays within the project's `DESIGN.md` whitelist (default when none: sliding
  tab/segment indicator · highlight reveal · hover lift ~1px · content crossfade/small rise · clean connectors).
  Anything beyond is a `DESIGN.md` deviation — surface and ask.
- **Marketing**: may go bigger on-brand, at most one ambient loop on screen, within this budget and the a11y floor.

## Performance and craft rules

- Animate **`transform` and `opacity` only**; name the 1–2 transitioned properties explicitly, never `transition: all`
  *(lint: `layout-transition`)*.
- Set `transform-origin` explicitly for `scale`/`rotate`; wrap animated SVG elements in `<g>` with
  `transform-box: fill-box`.
- Every animation must be interruptible by user input, pause when off-screen/hidden, and clean up timers/rAF/injected
  DOM.
- Keep keyboard focus and tab order intact mid-animation; an element stays focusable until it genuinely leaves the DOM.

## Reduced motion

Mandatory. Every animation ships a `prefers-reduced-motion: reduce` fallback (snap, crossfade, or instant end state)
that preserves state change and hierarchy without gating content visibility on a transition.

## Freezable timeline — how motion is verified

A single screenshot cannot verify motion. Every motion preview exposes a deterministic seek handle in a page-level
script after the blocks:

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
  },
  resume() { this.animations().forEach(a => a.play()); },
};
```

Prefer WAAPI/CSS animations (seekable via `getAnimations()`), or expose any JS clock through `seek(t)`. Verify by
seeking (`t = 0 / mid / end` + key moments) and screenshotting each frame — identical frames mean the animation never
played. Also emulate `prefers-reduced-motion` to confirm the fallback.

## Build on the canvas

1. Write each moving element's one-sentence reason, duration/easing (project tokens when present; default in-app
   micro-interaction 140–220ms `ease-out`), and restraint-budget tally in `notes.md`.
2. Copy the signed-off static HTML to `docs/design/tmp/<设计名>/canvas/motion-v1.html` and version up from there
   ([canvas.md](../canvas.md)). One block per motion; attach its script with `taste.setup('<block id>', (root) => …)`
   (scripts inside `<template>` are dropped), looping with a pause. The static versions carry no autoplaying script.
3. Expose `__maTimeline` and the `prefers-reduced-motion` fallback, then capture frames with the headless browser tool.

## Definition of done

Before handing a motion round to the judge or human:

- [ ] One-sentence reason tied to a valid job in `notes.md`; within restraint budget and in-app whitelist; none of
      [slop.md](slop.md)'s motion tells.
- [ ] `transform`/`opacity` only, interruptible, off-screen paused, focus order preserved, `prefers-reduced-motion`
      fallback verified.
- [ ] `__maTimeline.seek(t)` exposed and frame sequence (`t = 0 / mid / end`) captured and differing.

Any genuinely new in-app motion pattern becomes a candidate on sign-off ([design-law.md](design-law.md), "DESIGN.md
governance and candidates"), never a direct edit to `DESIGN.md`.
