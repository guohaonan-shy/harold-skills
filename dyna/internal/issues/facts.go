package issues

import (
	"fmt"
	"strings"
)

// What a health scan of the session logs (`dyna trace scan`) needs to know of an issue on GitHub: how it ended, the
// timeline of its statuses, and how often the human wrote on its pull requests. Read only.

// Facts is what GitHub says about one issue.
type Facts struct {
	// Outcome is "done", "canceled" or "open".
	Outcome  string
	Timeline []Segment
	// PRComments is the notes a human left on the issue's pull requests: plain comments, reviews that say something,
	// and review comments, none from a bot and none that idea-loop wrote itself.
	PRComments int
}

// ideaLoopMark starts every marker idea-loop puts on a comment: `<!-- idea-loop -->` (`dyna issues note`) and
// `<!-- idea-loop-archive {…} -->` (the archive comments written when a PR is merged).
const ideaLoopMark = "<!-- idea-loop"

// IsIdeaLoopNote says whether idea-loop wrote a comment: it carries one of its markers (or, on an old comment, the
// visible prefix that used to stand for it).
func IsIdeaLoopNote(body string) bool {
	return strings.Contains(body, ideaLoopMark) || strings.HasPrefix(body, legacyPrefix)
}

// OutcomeOf is how a closed issue ended: canceled when it was closed as not planned or carries status:canceled, done
// otherwise; "open" while it is open.
func OutcomeOf(it Issue) string {
	if it.Open {
		return "open"
	}
	if it.Reason == "not_planned" || it.Reason == "not planned" || contains(it.Labels, Label("canceled")) {
		return "canceled"
	}
	return "done"
}

// IsNotFound says whether a gh call failed because what it asked for is not there (a 404), as opposed to gh being
// unable to reach GitHub at all.
func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "HTTP 404") || strings.Contains(msg, "Not Found")
}

// ReadFacts reads issue n of repo (owner/name): how it ended, its status timeline, and the human's notes on its pull
// requests (the PRs `show` lists). Reading it costs a handful of calls however many sessions ran on the issue.
func ReadFacts(gh GH, n int, repo string) (Facts, error) {
	it, err := ReadIssue(gh, n)
	if err != nil {
		return Facts{}, err
	}
	f := Facts{Outcome: OutcomeOf(it)}
	if f.Timeline, err = StateTimeline(gh, n); err != nil {
		return Facts{}, err
	}
	where := it.Repo
	if where == "" {
		where = repo
	}
	if where == "" {
		return f, nil
	}
	prs, err := PRsOf(gh, n, where)
	if err != nil {
		return Facts{}, err
	}
	for _, p := range prs {
		c, err := humanNotesOn(gh, p.Number)
		if err != nil {
			return Facts{}, err
		}
		f.PRComments += c
	}
	return f, nil
}

type noteAuthor struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

// isBot is an account GitHub calls a Bot, or whose login ends in [bot] (a GitHub App).
func (a noteAuthor) isBot() bool { return a.Type == "Bot" || strings.HasSuffix(a.Login, "[bot]") }

type note struct {
	Body  string     `json:"body"`
	State string     `json:"state"`
	User  noteAuthor `json:"user"`
}

// allPages reads a list endpoint page by page.
func allPages(gh GH, path string) ([]note, error) {
	var out []note
	for page := 1; ; page++ {
		raw, err := gh([]string{"api", fmt.Sprintf("%s?per_page=%d&page=%d", path, pageSize, page)})
		if err != nil {
			return nil, err
		}
		var rows []note
		if err := decode(raw, &rows); err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < pageSize {
			return out, nil
		}
	}
}

// humanNotesOn counts what a human wrote on PR number: its comments, its reviews and its review comments. A review
// counts when it says something (its body is not empty) or asks for changes; a review that only wraps inline review
// comments, or only approves, adds nothing the review comments do not already count, and one not yet submitted
// (PENDING) is not yet said to anyone.
func humanNotesOn(gh GH, number int) (int, error) {
	count := 0
	for _, kind := range []string{"issues/%d/comments", "pulls/%d/reviews", "pulls/%d/comments"} {
		rows, err := allPages(gh, fmt.Sprintf("repos/{owner}/{repo}/"+kind, number))
		if err != nil {
			return 0, err
		}
		for _, r := range rows {
			if r.User.isBot() || IsIdeaLoopNote(r.Body) {
				continue
			}
			if kind == "pulls/%d/reviews" {
				if r.State == "PENDING" || (strings.TrimSpace(r.Body) == "" && r.State != "CHANGES_REQUESTED") {
					continue
				}
			} else if strings.TrimSpace(r.Body) == "" {
				continue
			}
			count++
		}
	}
	return count, nil
}
