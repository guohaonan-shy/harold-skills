# Copy — how to write the words on a surface

Read when the surface has copy to write: labels, buttons, errors, empty and loading states, marketing lines. The
copy tells to avoid are in [slop.md](slop.md), "Copy and data".

## In-app / product copy

- **Errors, three-part formula**: what happened + why + how to fix. Never blame the user ("Please enter a date in
  MM/DD/YYYY" not "You entered an invalid date"). Never surface an internal error code as the primary message,
  never state a cause or fix the system can't verify.
- **Buttons: verb + object**, never a bare "OK" / "Submit" / "Yes" / "No" / "Click here" *(lint:
  `weak-cta-label`)*. Destructive actions name the destruction and the count: "Delete 5 items" not "Delete
  selected".
- **A placeholder is not a label**: it disappears once the user types *(lint: `placeholder-only-label`)*.
- **Prefer undo over a confirmation dialog** when recovery is safe; whether a confirmation belongs at all is
  [critique.md](critique.md)'s "Leave / end confirmations".
- **Loading states never invent progress**: determinate progress only when genuinely available; a vague spinner is
  honest, a fake progress bar is not.
- **Voice is constant, tone shifts with the moment**: success = brief and celebratory, error = empathetic, loading =
  reassuring, destructive-confirm = serious and specific. Warmth is welcome in an error; a joke is not once the
  stakes are real (privacy, payment, deletion, access loss).
- **Mechanics**: active voice; Title Case for UI labels/buttons per the project's own casing convention (a
  `DESIGN.md` convention wins); numerals as digits ("3 items").

## Landing / marketing copy

- **Pick the narrative by scenario**: PAS (problem → agitation → solution) for a cold-audience landing page; BAB
  (before → after → bridge) for a transformation/SaaS story; AIDA for a broad-audience homepage; StoryBrand for
  full-site narrative. The register dial ([design-law.md](design-law.md)) sets how loud to play it, not which one:
  that's the audience and traffic source.
- **CTA formula**: verb + what they get, with a friction-reducer nearby. "Start your free scan" not "Get started";
  pair with "No credit card required" / "Takes 2 minutes" where true.
- **"You" outnumbers "we"** on persuasive marketing copy only; in-app error copy legitimately says "we couldn't
  reach the server" *(lint: `you-we-ratio`, advisory)*.

## Provenance

In-app copy distilled from the `impeccable` plugin's `clarify` command (v4.0.1); landing copy from `great-web-copy`
(github.com/makash/great-web-copy). Going deeper is a re-distill into this file, never a runtime read of an
external path.
