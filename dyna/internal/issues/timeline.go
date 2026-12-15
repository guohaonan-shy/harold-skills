package issues

import (
	"fmt"
	"strings"
)

// Segment is one stretch of an issue's life in one status: the state (`status:<state>` without the prefix), when it
// got the label and when it lost it. Times are the ISO strings GitHub gives; End is "" while the issue is still in
// the state.
type Segment struct {
	State string `json:"state"`
	Start string `json:"start"`
	End   string `json:"end"`
}

// StateTimeline is the status stretches of issue n, oldest first, read page by page off the issue's events:
//
//   - a `labeled status:X` starts a stretch of X, and ends any other stretch still open (an issue is in one status
//     at a time);
//   - an `unlabeled status:X` ends the open stretch of X;
//   - the issue being closed ends every open stretch (a closed issue that kept its label is no longer in it).
//
// Events come oldest first, and that order, not the clock, decides which of two events in the same second came first.
func StateTimeline(gh GH, n int) ([]Segment, error) {
	var out []Segment
	open := map[string]int{} // state -> index in out of its open stretch
	endAll := func(at string) {
		for state, i := range open {
			out[i].End = at
			delete(open, state)
		}
	}
	for page := 1; ; page++ {
		raw, err := gh([]string{"api", fmt.Sprintf("repos/{owner}/{repo}/issues/%d/events?per_page=%d&page=%d", n, pageSize, page)})
		if err != nil {
			return nil, err
		}
		var rows []struct {
			Event string `json:"event"`
			Label *struct {
				Name string `json:"name"`
			} `json:"label"`
			CreatedAt string `json:"created_at"`
		}
		if err := decode(raw, &rows); err != nil {
			return nil, err
		}
		for _, e := range rows {
			if e.Event == "closed" {
				endAll(e.CreatedAt)
				continue
			}
			if e.Label == nil || !strings.HasPrefix(e.Label.Name, Prefix) {
				continue
			}
			state := strings.TrimPrefix(e.Label.Name, Prefix)
			switch e.Event {
			case "labeled":
				endAll(e.CreatedAt)
				out = append(out, Segment{State: state, Start: e.CreatedAt})
				open[state] = len(out) - 1
			case "unlabeled":
				if i, ok := open[state]; ok {
					out[i].End = e.CreatedAt
					delete(open, state)
				}
			}
		}
		if len(rows) < pageSize {
			return out, nil
		}
	}
}
