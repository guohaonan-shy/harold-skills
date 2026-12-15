// Package sweep is `dyna design sweep …`: the sweep record (`docs/design/sweep.json` under the project directory) that a
// design-library sweep reads when it starts and writes when it ends. The record, not the scheduler's run history, holds
// where the last sweep got to, so the base survives a change of who runs the sweep. The judgements live here, not in the
// agent: the base moves only when a run finishes, states not judged stay in the next run's scope, a run cut off half way
// is reported by the next start, advice the person declined is not proposed again.
package sweep

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Results a run can end with; the first sentence of the sweep report is one of them.
const (
	Done       = "做完了"
	NotDone    = "没做完"
	NotRun     = "没跑成"
	NothingDue = "没有要做的"
)

var results = []string{Done, NotDone, NotRun, NothingDue}

// DefaultInterval is the days between two sweeps when the caller never gave one.
const DefaultInterval = 7

// Finish is how the last run ended.
type Finish struct {
	At     string `json:"at"`
	Result string `json:"result"`
}

// Advice is one proposed change to DESIGN.md or TASTE.md, kept until the person decides it.
type Advice struct {
	Key    string `json:"key"`
	Target string `json:"target"`
	Text   string `json:"text"`
	Since  string `json:"since"`
}

// Record is the sweep record as stored.
type Record struct {
	Interval      int      `json:"interval"`
	Base          string   `json:"base"`
	LastStart     string   `json:"lastStart"`
	LastFinish    *Finish  `json:"lastFinish"`
	PendingStates []string `json:"pendingStates"`
	OpenAdvice    []Advice `json:"openAdvice"`
	Declined      []string `json:"declined"`
}

// File is where the record of the project at dir lives.
func File(dir string) string { return filepath.Join(dir, "docs", "design", "sweep.json") }

// Load reads the record; a project never swept has an empty one.
func Load(dir string) (Record, error) {
	r := Record{}
	b, err := os.ReadFile(File(dir))
	if os.IsNotExist(err) {
		return r.normal(), nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("%s 不是合法的清扫记录：%v", File(dir), err)
	}
	return r.normal(), nil
}

func (r Record) normal() Record {
	if r.Interval <= 0 {
		r.Interval = DefaultInterval
	}
	if r.PendingStates == nil {
		r.PendingStates = []string{}
	}
	if r.OpenAdvice == nil {
		r.OpenAdvice = []Advice{}
	}
	if r.Declined == nil {
		r.Declined = []string{}
	}
	return r
}

// Save writes the record whole, through a temp file so a reader never sees half of it.
func Save(dir string, r Record) error {
	b, err := json.MarshalIndent(r.normal(), "", "  ")
	if err != nil {
		return err
	}
	f := File(dir)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}

// Running is true when the last start has no finish after it.
func (r Record) Running() bool {
	if r.LastStart == "" {
		return false
	}
	if r.LastFinish == nil {
		return true
	}
	s, err1 := time.Parse(time.RFC3339, r.LastStart)
	f, err2 := time.Parse(time.RFC3339, r.LastFinish.At)
	if err1 != nil || err2 != nil {
		return r.LastFinish.At < r.LastStart
	}
	return f.Before(s)
}

func stamp(t time.Time) string { return t.Format(time.RFC3339) }

// Unfinished is the line the report opens with when the last run started and never finished; "" otherwise.
func (r Record) Unfinished() string {
	if !r.Running() {
		return ""
	}
	t, err := time.Parse(time.RFC3339, r.LastStart)
	if err != nil {
		return "上次没跑完"
	}
	return fmt.Sprintf("上次 %d 月 %d 日没跑完", t.Month(), t.Day())
}

// Opening is what a start hands the sweep.
type Opening struct {
	Unfinished    string   `json:"unfinished"`
	Base          string   `json:"base"`
	Scope         string   `json:"scope"`
	PendingStates []string `json:"pendingStates"`
	OpenAdvice    int      `json:"openAdvice"`
	Declined      []string `json:"declined"`
	Interval      int      `json:"interval"`
	LastFinish    *Finish  `json:"lastFinish"`
}

// Start reads what the last run left and marks this one started. interval > 0 replaces the stored one.
func Start(r Record, now time.Time, interval int) (Record, Opening) {
	r = r.normal()
	if interval > 0 {
		r.Interval = interval
	}
	scope := "增量"
	if r.Base == "" {
		scope = "全量"
	}
	o := Opening{
		Unfinished:    r.Unfinished(),
		Base:          r.Base,
		Scope:         scope,
		PendingStates: r.PendingStates,
		OpenAdvice:    len(r.OpenAdvice),
		Declined:      r.Declined,
		Interval:      r.Interval,
		LastFinish:    r.LastFinish,
	}
	r.LastStart = stamp(now)
	return r, o
}

// End marks the running sweep finished. base is the commit this run checked against; pending the states it did not
// judge. A run that did not get going (没跑成) moves nothing: the base stays, the pending states are kept.
func End(r Record, now time.Time, result, base string, pending []string) (Record, error) {
	r = r.normal()
	if !r.Running() {
		return r, fmt.Errorf("没有开跑的清扫：先跑 start 再 finish")
	}
	known := false
	for _, x := range results {
		known = known || x == result
	}
	if !known {
		return r, fmt.Errorf("--result 只能是 %s、%s、%s、%s 之一，收到 %q", Done, NotDone, NotRun, NothingDue, result)
	}
	if result == NotRun {
		r.PendingStates = union(r.PendingStates, pending)
	} else {
		if base == "" {
			return r, fmt.Errorf("--result %s 要带 --base（这次对到的代码提交）", result)
		}
		r.Base = base
		r.PendingStates = union(nil, pending)
	}
	r.LastFinish = &Finish{At: stamp(now), Result: result}
	return r, nil
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, x := range append(append([]string{}, a...), b...) {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

// Decisions on a piece of advice.
const (
	Adopt   = "采纳"
	Decline = "不要"
)

// AddAdvice keeps a new piece of advice open. One the person declined, or one already open, is not added; added says which.
func AddAdvice(r Record, now time.Time, a Advice) (Record, string) {
	r = r.normal()
	for _, k := range r.Declined {
		if k == a.Key {
			return r, "declined"
		}
	}
	for _, o := range r.OpenAdvice {
		if o.Key == a.Key {
			return r, "open"
		}
	}
	a.Since = stamp(now)
	r.OpenAdvice = append(r.OpenAdvice, a)
	return r, "added"
}

// Decide closes an open piece of advice: adopted ones go, declined ones are remembered so they are not proposed again.
func Decide(r Record, key, decision string) (Record, error) {
	r = r.normal()
	if decision != Adopt && decision != Decline {
		return r, fmt.Errorf("决定只能是 %s 或 %s，收到 %q", Adopt, Decline, decision)
	}
	idx := -1
	for i, o := range r.OpenAdvice {
		if o.Key == key {
			idx = i
		}
	}
	if idx < 0 {
		return r, fmt.Errorf("没有这条没定的建议：%s", key)
	}
	r.OpenAdvice = append(r.OpenAdvice[:idx:idx], r.OpenAdvice[idx+1:]...)
	if decision == Decline {
		r.Declined = union(r.Declined, []string{key})
	}
	return r, nil
}
