package sweep

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// What the sweep's PRs on the repository say about opening one this run. The repository, not the sweep record, is the
// truth: handled = merged or closed.
const (
	PROpen        = "有开着的"   // a sweep PR is waiting: open nothing, report its link and the days it waited
	PRUnopened    = "有没开的分支" // a pushed sweep branch never had a PR: redo the self-check on it, open it as this run's one
	PRFree        = "可以挑"    // nothing waiting: pick one, skipping the keys in closed
	PRUnavailable = "查不了"    // the PR list could not be had: open nothing, report why
)

// DefaultPRPrefix is the branch-name prefix that marks a sweep PR when the caller gives none.
const DefaultPRPrefix = "design-sweep/"

// markerRe is the machine-read line a sweep PR's description carries to name the one thing it changes.
var markerRe = regexp.MustCompile(`<!--\s*design-sweep-key:\s*(\S+?)\s*-->`)

// PR is one entry of `gh pr list --state all --json number,url,state,headRefName,createdAt,body`.
type PR struct {
	Number      int    `json:"number"`
	URL         string `json:"url"`
	State       string `json:"state"`
	HeadRefName string `json:"headRefName"`
	CreatedAt   string `json:"createdAt"`
	Body        string `json:"body"`
}

// OpenPR is a sweep PR still waiting.
type OpenPR struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Branch string `json:"branch"`
	Key    string `json:"key"`
	Days   int    `json:"days"`
}

// Branch is a pushed sweep branch that never had a PR.
type Branch struct {
	Branch string `json:"branch"`
	Key    string `json:"key"`
}

// PRState is the judgement.
type PRState struct {
	Verdict  string   `json:"verdict"`
	MayOpen  bool     `json:"mayOpen"`
	Open     []OpenPR `json:"open"`
	Unopened []Branch `json:"unopened"`
	Closed   []string `json:"closed"`
	Reason   string   `json:"reason"`
}

// keyOf is the PR's marker, or the branch name after the prefix when the description has none.
func keyOf(body, branch, prefix string) string {
	if m := markerRe.FindStringSubmatch(body); m != nil {
		return m[1]
	}
	return strings.TrimPrefix(branch, prefix)
}

// ParsePRs reads the PR list; it must be a JSON array.
func ParsePRs(b []byte) ([]PR, error) {
	var prs []PR
	if err := json.Unmarshal(b, &prs); err != nil {
		return nil, fmt.Errorf("PR 列表不是 JSON 数组（要 gh pr list --state all --json number,url,state,headRefName,createdAt,body 的输出）：%v", err)
	}
	return prs, nil
}

// ParseBranches reads branch names, one a line, bare or as `git ls-remote --heads` prints them.
func ParseBranches(b []byte) []string {
	out := []string{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		out = append(out, strings.TrimPrefix(f[len(f)-1], "refs/heads/"))
	}
	return out
}

// JudgePRs puts the sweep PRs (branch name starting with prefix) into the four cases. An open PR wins over a half-way
// branch: one waiting at a time. Closed keys are reported whatever the verdict, so the pick skips them.
func JudgePRs(prs []PR, branches []string, prefix string, now time.Time) PRState {
	s := PRState{Open: []OpenPR{}, Unopened: []Branch{}, Closed: []string{}}
	hadPR := map[string]bool{}
	closed := map[string]bool{}
	for _, p := range prs {
		if !strings.HasPrefix(p.HeadRefName, prefix) {
			continue
		}
		hadPR[p.HeadRefName] = true
		key := keyOf(p.Body, p.HeadRefName, prefix)
		switch strings.ToUpper(p.State) {
		case "OPEN":
			days := 0
			if t, err := time.Parse(time.RFC3339, p.CreatedAt); err == nil && now.After(t) {
				days = int(now.Sub(t) / (24 * time.Hour))
			}
			s.Open = append(s.Open, OpenPR{Number: p.Number, URL: p.URL, Branch: p.HeadRefName, Key: key, Days: days})
		case "CLOSED":
			closed[key] = true
		}
	}
	for _, b := range branches {
		if strings.HasPrefix(b, prefix) && !hadPR[b] {
			s.Unopened = append(s.Unopened, Branch{Branch: b, Key: strings.TrimPrefix(b, prefix)})
		}
	}
	for k := range closed {
		s.Closed = append(s.Closed, k)
	}
	sort.Strings(s.Closed)
	switch {
	case len(s.Open) > 0:
		s.Verdict = PROpen
	case len(s.Unopened) > 0:
		s.Verdict, s.MayOpen = PRUnopened, true
	default:
		s.Verdict, s.MayOpen = PRFree, true
	}
	return s
}

func prText(s PRState) string {
	var b strings.Builder
	switch s.Verdict {
	case PRUnavailable:
		fmt.Fprintf(&b, "%s：不开 PR；原因：%s", s.Verdict, s.Reason)
	case PROpen:
		fmt.Fprintf(&b, "%s：不开新的", s.Verdict)
		for _, o := range s.Open {
			fmt.Fprintf(&b, "\n  %s 等了 %d 天（%s）", o.URL, o.Days, o.Key)
		}
	case PRUnopened:
		fmt.Fprintf(&b, "%s：对它重做自查，过了补开，算这次的一个", s.Verdict)
		for _, u := range s.Unopened {
			fmt.Fprintf(&b, "\n  %s", u.Branch)
		}
	default:
		fmt.Fprintf(&b, "%s：挑一件", s.Verdict)
	}
	if len(s.Closed) > 0 {
		fmt.Fprintf(&b, "\n人关掉过、不再提的：%s", strings.Join(s.Closed, " "))
	}
	return b.String()
}
