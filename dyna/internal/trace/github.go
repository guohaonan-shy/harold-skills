package trace

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

// The part of a scan that reads GitHub: for each session that ran on an issue, how the issue ended (`outcome`) and
// how much the human stepped in on it (`intervention`).
//
//   - Each human message of the session counts by the status its issue was in when it was sent: triage and in-design
//     are the decision rounds (the human answering grill questions), in-progress and in-review the correction
//     rounds (the human interrupting and directing the work); any other status counts for neither.
//   - The human's notes on the issue's pull requests are correction rounds too. They belong to the issue, not to a
//     session, so they are counted once, on the issue's earliest session.
//   - An issue is read from GitHub once, however many sessions ran on it.
//
// Anything GitHub cannot be asked leaves outcome and intervention null and says why at the end of the summary; it
// never fails the scan.

// readers is how many issues of one repository are read at the same time.
const readers = 6

// githubNotes is what the summary says about the GitHub part of a run.
type githubNotes struct {
	skipped   bool          // --no-github
	unmatched []string      // projects of sessions on an issue that match no registered project
	linear    []string      // registered projects whose issues live on Linear
	failed    []repoFailure // repositories gh could not be asked
	missing   []string      // issues GitHub does not have ("owner/repo#12")
}

type repoFailure struct {
	repo     string
	reason   string
	sessions int
}

// matchProject is the registered project a session's project name stands for: the one whose clone directory or
// GitHub repository has that name (case does not matter). nil when none does.
func matchProject(rows []home.ProjectRow, project string) *home.ProjectRow {
	if project == "" {
		return nil
	}
	for i := range rows {
		r := rows[i]
		if r.Repo == "" {
			continue
		}
		name := r.Repo[strings.LastIndex(r.Repo, "/")+1:]
		if strings.EqualFold(filepath.Base(r.CloneDir), project) || strings.EqualFold(name, project) {
			return &rows[i]
		}
	}
	return nil
}

// span is a stretch of an issue's life in one status, as times.
type span struct {
	state      string
	start, end time.Time // end is the zero time while the issue is still in the status
}

func spansOf(timeline []issues.Segment) []span {
	var out []span
	for _, seg := range timeline {
		start, err := time.Parse(time.RFC3339, seg.Start)
		if err != nil {
			continue
		}
		sp := span{state: seg.State, start: start}
		if seg.End != "" {
			if end, err := time.Parse(time.RFC3339, seg.End); err == nil {
				sp.end = end
			}
		}
		out = append(out, sp)
	}
	return out
}

// roundOf says which kind of round a human message sent at `at` is: "decision", "correction", or "" for neither
// (any other status, a time before the issue had a status, or a message the log gives no time).
func roundOf(spans []span, at time.Time) string {
	if at.IsZero() {
		return ""
	}
	state := ""
	var latest time.Time
	for _, sp := range spans {
		if at.Before(sp.start) || (!sp.end.IsZero() && !at.Before(sp.end)) {
			continue
		}
		if state == "" || sp.start.After(latest) {
			state, latest = sp.state, sp.start
		}
	}
	switch state {
	case "triage", "in-design":
		return "decision"
	case "in-progress", "in-review":
		return "correction"
	}
	return ""
}

// interventionOf is the rounds of one session; prComments is the human's notes on the issue's PRs, given to the
// session that carries them and 0 to the others.
func interventionOf(s Session, spans []span, prComments int) *Intervention {
	in := &Intervention{PRComments: prComments}
	for _, at := range s.humanAt {
		switch roundOf(spans, at) {
		case "decision":
			in.Decision++
		case "correction":
			in.Correction++
		}
	}
	in.Correction += prComments
	return in
}

// earliest is the index (of idxs) of the session that began first; the first of them when none says when it began.
func earliest(sessions []ScanSession, idxs []int) int {
	best := idxs[0]
	for _, i := range idxs[1:] {
		a, b := sessions[i].started, sessions[best].started
		if !a.IsZero() && (b.IsZero() || a.Before(b)) {
			best = i
		}
	}
	return best
}

func firstLine(err error) string {
	line := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
	if r := []rune(line); len(r) > 140 {
		line = string(r[:140]) + "…"
	}
	return line
}

// attachGitHub fills outcome and intervention on the sessions that ran on an issue of a registered project whose
// issues are on GitHub.
func attachGitHub(sessions []ScanSession, d Deps) githubNotes {
	var notes githubNotes
	rows := home.Projects(d.Env)

	type repoWork struct {
		row    home.ProjectRow
		issues map[int][]int // issue number -> indexes of its sessions
	}
	work := map[string]*repoWork{}
	var order []string
	seenUnmatched, seenLinear := map[string]bool{}, map[string]bool{}
	for i, s := range sessions {
		if s.Issue == nil {
			continue
		}
		row := matchProject(rows, s.Project)
		if row == nil {
			if !seenUnmatched[s.Project] {
				seenUnmatched[s.Project] = true
				notes.unmatched = append(notes.unmatched, s.Project)
			}
			continue
		}
		if issues.PlatformOf(issues.ReadTracker(row.Docs)) == "linear" {
			if !seenLinear[row.Name] {
				seenLinear[row.Name] = true
				notes.linear = append(notes.linear, row.Name)
			}
			continue
		}
		key := strings.ToLower(row.Repo)
		w := work[key]
		if w == nil {
			w = &repoWork{row: *row, issues: map[int][]int{}}
			work[key] = w
			order = append(order, key)
		}
		w.issues[*s.Issue] = append(w.issues[*s.Issue], i)
	}
	sort.Strings(order)

	for _, key := range order {
		w := work[key]
		run := d.GH
		if run == nil {
			run = func(dir string) issues.GH { return issues.ExecRunner("gh", dir) }
		}
		gh := issues.InRepo(run(w.row.CloneDir), w.row.Repo)
		numbers := make([]int, 0, len(w.issues))
		for n := range w.issues {
			numbers = append(numbers, n)
		}
		sort.Ints(numbers)
		// The first issue is read alone: a gh that cannot reach GitHub at all says so once, not once per issue. The
		// rest are read side by side, a few at a time, and stop at the first failure that is not "no such issue".
		facts := make([]*issues.Facts, len(numbers))
		errs := make([]error, len(numbers))
		read := func(k int) {
			f, err := issues.ReadFacts(gh, numbers[k], w.row.Repo)
			if err != nil {
				errs[k] = err
				return
			}
			facts[k] = &f
		}
		var broken atomic.Bool
		unreachable := func(err error) bool { return err != nil && !issues.IsNotFound(err) }
		read(0)
		broken.Store(unreachable(errs[0]))
		var wg sync.WaitGroup
		next := make(chan int)
		for range min(readers, len(numbers)-1) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for k := range next {
					if broken.Load() {
						continue
					}
					read(k)
					if unreachable(errs[k]) {
						broken.Store(true)
					}
				}
			}()
		}
		for k := 1; k < len(numbers); k++ {
			next <- k
		}
		close(next)
		wg.Wait()

		var failure *repoFailure
		for k, n := range numbers {
			idxs := w.issues[n]
			switch {
			case facts[k] != nil:
				spans := spansOf(facts[k].Timeline)
				carrier := earliest(sessions, idxs)
				for _, i := range idxs {
					outcome := facts[k].Outcome
					sessions[i].Outcome = &outcome
					pc := 0
					if i == carrier {
						pc = facts[k].PRComments
					}
					sessions[i].Intervention = interventionOf(sessions[i].Session, spans, pc)
				}
			case errs[k] != nil && issues.IsNotFound(errs[k]):
				notes.missing = append(notes.missing, fmt.Sprintf("%s#%d", w.row.Repo, n))
			default: // gh failed on it, or it was never read because gh had failed on another
				if failure == nil {
					failure = &repoFailure{repo: w.row.Repo, reason: "没读完"}
				}
				if errs[k] != nil && failure.reason == "没读完" {
					failure.reason = firstLine(errs[k])
				}
				failure.sessions += len(idxs)
			}
		}
		if failure != nil {
			notes.failed = append(notes.failed, *failure)
		}
	}
	sort.Strings(notes.unmatched)
	sort.Strings(notes.linear)
	sort.Strings(notes.missing)
	return notes
}

// lines is what the summary prints about the GitHub part of the run; nothing when all went through.
func (n githubNotes) lines() []string {
	var out []string
	if n.skipped {
		out = append(out, "没读 GitHub（--no-github）：会话的 outcome、纠正轮、决策轮都是空的，「done」组没有数")
	}
	if len(n.unmatched) > 0 {
		out = append(out, "对不上登记项目的项目（它们的会话没有 outcome、纠正轮、决策轮）："+strings.Join(n.unmatched, "、"))
	}
	if len(n.linear) > 0 {
		out = append(out, "issue 在 Linear 上的项目（不读）："+strings.Join(n.linear, "、"))
	}
	for _, f := range n.failed {
		out = append(out, fmt.Sprintf("读不了 %s：%s（%d 个会话没有 outcome、纠正轮、决策轮）", f.repo, f.reason, f.sessions))
	}
	if len(n.missing) > 0 {
		out = append(out, "GitHub 上找不到的 issue（目录名里的号不对？）："+strings.Join(n.missing, "、"))
	}
	return out
}
