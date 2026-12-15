# Landing — the skeleton and the hero of a marketing page

Read when the surface is a landing, marketing or multi-product page. Its copy is in [copy.md](copy.md), "Landing /
marketing copy".

## Page taxonomy

Before composing, classify the page's one primary responsibility: Company Homepage · Product Family Landing ·
Specific Product Page · Capability Deep Dive · Use Case / Solution Page · Pricing / Enterprise / Trust Page ·
Activation / Docs / Template Page. For a multi-product page, map Parent / Sibling / Cross-cutting nodes and which
sections carry a **Product**, **Capability**, **Router**, **Use Case**, **Buying**, **Trust**, or **Activation**
responsibility. URL depth and nav labels don't decide the taxonomy: a page three levels deep can be a Router; a
top-level page can be a Capability Deep Dive.

## Narrative skeleton

- **Every section has exactly one job**: hook, proof, educate, or convert. A section that can't name its job is cut.
- **Default funnel order** (deviate deliberately, never by drift): hook → proof bar → features / use case →
  testimonial → pricing → FAQ → final CTA.
- **Pace the scroll**: vary section intensity at least twice (lighter → richer → calmer); monotone slabs read as a
  template.
- **One unmistakable primary action per viewport tier**; secondary actions look secondary (scale, outline, ghost),
  never primary clones.
- **The final section closes**: a single strong CTA + one trust cue. A mood-reel ending with no funnel logic is a
  fail.

## The hero

Seven slots; the content and proof actually available ([design-law.md](design-law.md), "Proof map") choose which
exist and how they're weighted:

```text
Nav / Headline / Supporting / Primary CTA / Proof / Visual / Scroll hook
```

- **Hero fits the initial viewport**: headline ≤2 lines desktop, subtext ≤20 words, CTAs visible without scroll,
  top padding ≤ `pt-24`, **max 4 text elements** (eyebrow-or-nothing, headline, subtext, CTAs). Trust strips /
  pricing teasers / feature bullets move below the hero.
- Nav single-line at desktop, height ≤80px.
- Four geometry archetypes (Full-bleed image · Image-first editorial · Engineering grid · Split header + product
  mockup) are same-source hypotheses from one designer's portfolio with no Mobile evidence: a vocabulary, not a menu
  or a ranking. Mobile reordering is always a fresh decision, never a shrink of the Desktop slot order.

## Flagship pages

For a flagship marketing surface that wants the full playbook (GSAP skeletons, design-system mapping, redesign
protocol), deep-read taste-skill §4 / §9 / §11 / §14 (upstream `Leonxlnx/taste-skill`). In-app surfaces, modules
and components don't pay that token cost.

## Provenance

The skeleton from the `imagegen-frontend-web` taste skill; the hero fit rules from taste-skill §4.7; the taxonomy,
the seven slots and the archetypes from a design-lib research repository's `design-landing-plan` /
`design-landing` skills.
