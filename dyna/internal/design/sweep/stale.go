package sweep

import (
	"fmt"
	"time"
)

// Stale is the line an acceptance carries when the design library has not been swept for over two cycles (the
// record's own interval), counted from the last run that finished: "设计库 N 天没清扫". A project never swept to the
// end, or swept within two cycles, gets "". A run cut off half way or never started on time cannot report itself;
// this line is how it is seen.
func (r Record) Stale(now time.Time) string {
	r = r.normal()
	if r.LastFinish == nil {
		return ""
	}
	at, err := time.Parse(time.RFC3339, r.LastFinish.At)
	if err != nil {
		return ""
	}
	gone := now.Sub(at)
	if gone <= time.Duration(2*r.Interval)*24*time.Hour {
		return ""
	}
	return fmt.Sprintf("设计库 %d 天没清扫", int(gone/(24*time.Hour)))
}
