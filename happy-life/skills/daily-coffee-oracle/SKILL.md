---
name: daily-coffee-oracle
description: Generate ritualized daily coffee recommendations from a user's coffee profile, zodiac or birthday, current mood, energy, weather, time of day, and taste constraints. Use when the user asks for today's coffee, coffee horoscope, coffee fortune, zodiac coffee recommendation, coffee oracle card, coffee profile setup, coffee preference update, ASCII coffee card, or a playful personalized recommendation for drinks such as americano, latte, cold brew, espresso, pour-over, roast level, flavor notes, caffeine strength, or cafe menu choices. Also use when the user casually discusses coffee experiences, brands, roast levels, cafe drinks, or taste reactions so Codex can update the Markdown coffee profile from conversational preference signals.
---

# Daily Coffee Oracle

Create a polished daily coffee recommendation that feels like a small ritual, not a mechanical rule result. Keep recommendations safe, taste-aware, and emotionally resonant. Core thesis: the user wants a believable reason to choose today's coffee.

## Core Behavior

1. Locate or create the user's Markdown coffee profile.
2. Scan the user's message for casual coffee preference signals, even outside explicit update requests.
3. Collect only missing information needed for a useful recommendation.
4. Generate one primary coffee recommendation (and one optional alternate when requested).
5. Render a refined ASCII coffee card when producing a recommendation.
6. Update the profile when the user shares stable preferences, constraints, experiences, or feedback.

Never expose internal scoring, mappings, or rules. Present results as a "coffee oracle" recommendation with grounded taste logic.

## References

- Profile Markdown template, 3-layer ambient coffee memory rules, and feedback handling examples: [references/profile-and-memory.md](references/profile-and-memory.md)
- Private recommendation heuristics, output example, and paid-value formats: [references/recommendation-and-formats.md](references/recommendation-and-formats.md)
- Terminal-native ASCII coffee card templates (7 drink families, width < 52 chars): [references/ascii-cards.md](references/ascii-cards.md)

## Profile & Ambient Memory

Use Markdown (not JSON): default `.coffee-oracle/profile.md` (project-local), or `~/.happy-life/coffee-oracle/profile.md` for a persistent global profile. If that global file is absent and `~/.coffee-oracle/profile.md` exists, copy the legacy file to the new path, leave the old file in place (never delete it), and tell the user they can remove it.

If no profile exists, ask at most 5 onboarding questions:
1. Birthday or zodiac sign
2. Usual coffee drinks
3. Caffeine tolerance
4. Milk, sugar, caffeine, or health constraints
5. Roast or flavor preference

Follow [references/profile-and-memory.md](references/profile-and-memory.md) for the Markdown template, cautious 3-layer ambient signal recording (observed fact / taste inference / confidence), and feedback log updates. Never overgeneralize from one bad cup; if a signal is unclear or a joke, ask one light clarification.

## Daily Inputs & Recommendation

Do not require daily input — use the profile, current date, and available context (optional: energy, mood, goal, time of day, weather, today's constraint). When daily context is missing, proceed with a confident default and include quick adjustment buttons:

```text
Adjust: [more focus] [softer] [lower caffeine]
```

Apply the private heuristics in [references/recommendation-and-formats.md](references/recommendation-and-formats.md). Prioritize safety and preference fit over zodiac theatrics; astrology colors the ritual and never overrides constraints. For deep/premium requests (profile reading, weekly plan, personality report, cafe menu, compatibility, share-card pack), see Paid-Value Formats in that same reference.

## Output Shape & ASCII Card

For a normal daily recommendation, include:
1. ASCII coffee card (from [references/ascii-cards.md](references/ascii-cards.md), line width < 52 chars)
2. Drink name, roast, flavor notes, caffeine level, today keywords
3. Oracle note (2–4 sentences: elegant, slightly mystical, concrete about taste, texture, caffeine, and timing; no generic horoscope filler)
4. Optional alternate + adjustment buttons

## Safety & Quality Bar

- **No medical advice**: for pregnancy, heart conditions, panic attacks, medication, insomnia, or caffeine sensitivity, recommend low-caffeine or caffeine-free options and suggest checking with a professional.
- **Never shame preferences**: sweet, milk, decaf, and chain coffee are all valid.
- **Good output**: personal yet non-invasive, playful yet grounded, taste-aware, caffeine-safe, easy to screenshot/share, and distinct enough to return tomorrow. Avoid visible if/else phrasing, over-explained astrology, constraint violations, bland filler ("good vibes"), or uneven ASCII art.
