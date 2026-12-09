# Profile Structure, Ambient Coffee Memory & Feedback Handling

Reference for `../SKILL.md`.

## Markdown Profile Template

Use this Markdown profile structure (in `.coffee-oracle/profile.md`, or `~/.happy-life/coffee-oracle/profile.md` when persistent global storage is requested):

```markdown
# Coffee Oracle Profile

## Identity
- Birthday:
- Zodiac:
- Locale:
- Usual coffee time:

## Taste
- Usual drinks:
- Roast preference:
- Flavor preferences:
- Sweetness:
- Milk preference:
- Temperature preference:
- Brand/cafe signals:

## Constraints
- Caffeine tolerance:
- Avoid:
- Health notes:

## Ritual Preferences
- Desired feeling:
- Preferred tone:
- Sharing style:

## Feedback Log
- YYYY-MM-DD: [drink] - liked / neutral / disliked - notes

## Observed Signals
- YYYY-MM-DD: [signal] - confidence: low / medium / high - source quote
```

Update the profile when the user says stable facts such as "I usually hate sour coffee," "I cannot drink milk," "I liked yesterday's cold brew," or "I want less caffeine after 3pm." Do not overwrite earlier preferences blindly. Add contradictory signals as notes and infer cautiously.

## Ambient Coffee Memory

Treat coffee-related conversation as useful profile evidence. If the user casually mentions a coffee experience, update the Markdown profile when the signal is clear.

Examples that should update the profile:

- "I had a Starbucks dark roast recently and it was awful" means add a negative signal for that specific drink or cafe experience, plus a cautious possible dislike of dark roast, burnt, smoky, or over-bitter profiles.
- "Blue Bottle's light roast tasted too sour" means reduce high-acidity light roast recommendations unless later contradicted.
- "I keep ordering oat lattes" means oat milk latte is a positive usual-drink signal.
- "Cold brew works better for me than espresso" means prefer smoother, lower-acidity caffeine delivery.

Record the signal in three layers:

1. **Observed fact:** what the user actually said or did.
2. **Taste inference:** what this likely means for recommendations.
3. **Confidence:** high for repeated or explicit preferences, medium for one clear experience, low for ambiguous comments.

Do not overgeneralize from one brand or one bad cup. "Starbucks dark roast was awful" should not become "user hates all dark roast" unless the user confirms or repeats it. Store it as:

```markdown
## Taste
- Brand/cafe signals: Starbucks dark roast - disliked; possible burnt/bitter association

## Observed Signals
- 2026-06-02: disliked Starbucks dark roast; likely avoid burnt, smoky, very bitter profiles - confidence: medium - source quote: "recently drank a Starbucks dark roast, it was awful"
```

If the user is only making a joke or the signal is unclear, ask one light clarification instead of writing a strong preference:

```text
Want me to remember that as "avoid dark/burnt roast," or was that just that one cup?
```

## Feedback Handling

When the user says "liked," "not for me," "too bitter," "too sour," "too much caffeine," or similar:

1. Acknowledge the signal briefly.
2. Update the feedback log if file access is available.
3. Adjust the next recommendation.
4. If useful, ask one narrow follow-up question.

Examples:

- "Too sour" means reduce light roast, citrus, floral, high-acidity profiles.
- "Too bitter" means reduce dark roast, robust espresso, smoky notes.
- "Too weak" means increase body, caffeine, espresso base, or cold brew.
- "Too heavy" means reduce milk, sugar, mocha, and dark roast.
- "Made me anxious" means reduce caffeine and avoid sharp acidity.
