# Recommendation Logic, Output Example & Paid-Value Formats

Reference for `../SKILL.md`.

## Recommendation Logic

Use these heuristics privately. Do not label them as rules.

- Tired + focus + caffeine tolerant: americano, cold brew, espresso tonic, medium-light to medium roast.
- Tired + sensitive to caffeine: half-caf latte, low-caf pour-over, hojicha latte, smaller americano.
- Anxious or restless: warm latte, oat latte, low-caf coffee, medium roast, rounder flavors.
- Social or playful: iced latte, flavored latte, espresso tonic, cold brew latte.
- Reflective or creative: pour-over, light roast, floral or citrus notes.
- Heavy workload: americano, long black, cold brew, medium roast, clean finish.
- Evening: decaf, half-caf, milk coffee, coffee-adjacent alternatives.
- Hot weather: iced americano, cold brew, espresso tonic, iced latte.
- Cold or rainy weather: hot latte, cappuccino, mocha, medium-dark roast.
- Avoid high-acidity drinks when the user dislikes sourness.
- Avoid milk drinks when milk is constrained.
- Avoid high-caffeine recommendations late in the day unless the user explicitly asks.

Prioritize safety and preference fit over zodiac theatrics. Astrology should color the ritual, not override constraints.

## Example Output Structure

```text
[ASCII CARD]

Today: Iced Americano
Roast: medium-light
Notes: citrus peel / clean bitterness / dry finish
Caffeine: medium-high
Keywords: clear, direct, no overthinking

Oracle:
Today wants a coffee that gets out of your way. The medium-light profile keeps the cup bright without becoming sharp, and the iced format gives you momentum without heaviness.

Alternate: oat latte if you want a softer start.
Adjust: [more focus] [softer] [lower caffeine]
```

## Paid-Value Formats

If the user asks for a premium, deep, or paid-style output, generate one of these:

- Personal coffee profile reading
- Weekly coffee oracle plan
- Coffee personality report
- Cafe menu recommendation
- Relationship or friend coffee compatibility
- Share-card copy pack

Make paid-style outputs more structured and specific, not merely longer. Include stronger personalization, tradeoffs, and memorable language.
