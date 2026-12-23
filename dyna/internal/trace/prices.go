package trace

import (
	"regexp"
	"sort"
)

// Price is what one model charges, in US dollars per million tokens.
type Price struct {
	Input        float64
	Output       float64
	CacheRead    float64
	CacheWrite5m float64 // writing the 5-minute cache; also what an unlabelled cache write is charged at
	CacheWrite1h float64
}

// The price table, by model id.
//
// Source: the `claude-api` skill bundled with Claude Code (2.1.327), read on 2026-12-07: its "Current Models
// (cached: 2026-11-03)" table for input and output, `shared/prompt-caching.md` "Economics" for the cache
// multipliers (cache write 1.25x the input price for 5 minutes, 2x for 1 hour; cache read 0.1x, except 0.05x on
// Claude Opus 5.5 and Claude Sonnet 5.5 and 0.025x on Claude Fable 5.1 / 5.2), `shared/models.md` for the cache
// prices it states per model (Fable 5.2 reads $0.20, writes $10 / $16; Fable 5.1 reads $0.25; Fable 5 reads $1;
// Opus 5.5 reads $0.20; Sonnet 5.5 reads $0.10). A number the skill does not state per model (the cache prices of
// Opus 5 / 4.x, Sonnet 5 / 4.6, Haiku 4.5, and the write prices of Fable 5.1 / 5) is the stated multiplier applied
// to that model's input price.
//
// Checked and added on 2026-12-23: Claude Opus 5.6 (same fixed rates as Opus 5.5) and Claude Haiku 5.5 (tiered per
// reply by prompt tokens = input + cache read + cache write, using the whole reply at that tier's rates:
// <= 100,000 tokens at $0.10 / $0.50 / $0.01 / $0.125 / $0.20; > 100,000 tokens at $0.50 / $2.50 / $0.05 /
// $0.625 / $1.00).
//
// Any model not listed here has no cost: cost_usd is null and the model is named in unpriced_models, nothing is
// estimated. Fast mode (`usage.speed` "fast") is charged at a higher rate the table does not carry.
var prices = map[string]Price{
	"claude-fable-5-2":  {8, 40, 0.20, 10, 16},
	"claude-mythos-5-2": {8, 40, 0.20, 10, 16},
	"claude-fable-5-1":  {10, 50, 0.25, 12.5, 20},
	"claude-mythos-5-1": {10, 50, 0.25, 12.5, 20},
	"claude-fable-5":    {10, 50, 1.00, 12.5, 20},
	"claude-mythos-5":   {10, 50, 1.00, 12.5, 20},
	"claude-opus-5-6":   {4, 20, 0.20, 5, 8},
	"claude-opus-5-5":   {4, 20, 0.20, 5, 8},
	"claude-opus-5":     {5, 25, 0.50, 6.25, 10},
	"claude-opus-4-8":   {5, 25, 0.50, 6.25, 10},
	"claude-opus-4-7":   {5, 25, 0.50, 6.25, 10},
	"claude-opus-4-6":   {5, 25, 0.50, 6.25, 10},
	"claude-sonnet-5-5": {2, 10, 0.10, 2.5, 4},
	"claude-sonnet-5":   {2, 10, 0.20, 2.5, 4},
	"claude-sonnet-4-6": {3, 15, 0.30, 3.75, 6},
	"claude-haiku-4-5":  {1, 5, 0.10, 1.25, 2},
}

type tieredPrice struct {
	limit int64
	low   Price
	high  Price
}

var tieredPrices = map[string]tieredPrice{
	"claude-haiku-5-5": {
		limit: 100_000,
		low:   Price{0.10, 0.50, 0.01, 0.125, 0.20},
		high:  Price{0.50, 2.50, 0.05, 0.625, 1.00},
	},
}

var (
	datedSuffix  = regexp.MustCompile(`-\d{8}$`)
	bracketTrail = regexp.MustCompile(`\[[^\]]*\]$`)
)

// priceOf is the price of a model id for one reply's prompt token count; Claude Code may write the id with a
// context-window tag (`[1m]`) or a date suffix.
func priceOf(model string, promptTokens int64) (Price, bool) {
	id := bracketTrail.ReplaceAllString(model, "")
	base := datedSuffix.ReplaceAllString(id, "")
	if p, ok := prices[id]; ok {
		return p, true
	}
	if p, ok := prices[base]; ok {
		return p, true
	}
	t, ok := tieredPrices[id]
	if !ok {
		t, ok = tieredPrices[base]
	}
	if ok {
		if promptTokens > t.limit {
			return t.high, true
		}
		return t.low, true
	}
	return Price{}, false
}

// usageSum is the tokens one model produced, over a set of replies.
type usageSum struct {
	Input, CacheRead, CacheWrite, Output int64
	// Write1h is the part of CacheWrite the log says went to the 1-hour cache; the rest is charged at the
	// 5-minute price.
	Write1h int64
}

func (u *usageSum) add(o usageSum) {
	u.Input += o.Input
	u.CacheRead += o.CacheRead
	u.CacheWrite += o.CacheWrite
	u.Output += o.Output
	u.Write1h += o.Write1h
}

func (u usageSum) cost(p Price) float64 {
	w1h := u.Write1h
	if w1h > u.CacheWrite {
		w1h = u.CacheWrite
	}
	w5m := u.CacheWrite - w1h
	return (float64(u.Input)*p.Input + float64(u.Output)*p.Output + float64(u.CacheRead)*p.CacheRead +
		float64(w5m)*p.CacheWrite5m + float64(w1h)*p.CacheWrite1h) / 1e6
}

// costOf prices every reply individually; ok is false when any reply uses a model with no price (the unpriced model
// names are returned deduplicated and sorted).
func costOf(replies []*reply) (cost float64, unpriced []string, ok bool) {
	seen := map[string]bool{}
	for _, r := range replies {
		p, found := priceOf(r.model, r.context())
		if !found {
			if !seen[r.model] {
				seen[r.model] = true
				unpriced = append(unpriced, r.model)
			}
			continue
		}
		cost += r.u.cost(p)
	}
	sort.Strings(unpriced)
	return cost, unpriced, len(unpriced) == 0
}
