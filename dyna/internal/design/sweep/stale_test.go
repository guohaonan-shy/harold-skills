package sweep

import (
	"testing"
	"time"
)

func finishedAt(at time.Time, interval int) Record {
	return Record{Interval: interval, LastStart: stamp(at.Add(-time.Hour)), LastFinish: &Finish{At: stamp(at), Result: Done}}.normal()
}

func TestStaleSaysNothingForAProjectNeverSwept(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, cst)
	if s := (Record{}).normal().Stale(now); s != "" {
		t.Fatalf("never swept: %q, want nothing", s)
	}
	// A first run that started and never finished: still never swept to the end.
	r := Record{LastStart: stamp(now.AddDate(0, 0, -40))}.normal()
	if s := r.Stale(now); s != "" {
		t.Fatalf("started, never finished: %q, want nothing", s)
	}
}

func TestStaleSaysNothingWithinTwoCycles(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, cst)
	for _, days := range []int{0, 3, 7, 10, 14} {
		if s := finishedAt(now.AddDate(0, 0, -days), 0).Stale(now); s != "" {
			t.Fatalf("finished %d days ago, interval 7: %q, want nothing", days, s)
		}
	}
}

func TestStaleSaysHowManyDaysOnceOverTwoCycles(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, cst)
	if s := finishedAt(now.AddDate(0, 0, -14).Add(-time.Hour), 0).Stale(now); s != "设计库 14 天没清扫" {
		t.Fatalf("14 days and an hour, interval 7: %q", s)
	}
	if s := finishedAt(now.AddDate(0, 0, -20), 0).Stale(now); s != "设计库 20 天没清扫" {
		t.Fatalf("20 days, interval 7: %q", s)
	}
	// The cycle is the record's own interval.
	if s := finishedAt(now.AddDate(0, 0, -20), 14).Stale(now); s != "" {
		t.Fatalf("20 days, interval 14: %q, want nothing", s)
	}
	if s := finishedAt(now.AddDate(0, 0, -3), 1).Stale(now); s != "设计库 3 天没清扫" {
		t.Fatalf("3 days, interval 1: %q", s)
	}
	// A run cut off after the last finish does not count as swept.
	r := finishedAt(now.AddDate(0, 0, -30), 0)
	r.LastStart = stamp(now.AddDate(0, 0, -2))
	if s := r.Stale(now); s != "设计库 30 天没清扫" {
		t.Fatalf("finished 30 days ago, cut off 2 days ago: %q", s)
	}
}
