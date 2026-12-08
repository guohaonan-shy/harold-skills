package trace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

// The GitHub part of a scan, against a made-up GitHub: the same idea as the fake gh of the issues package (an
// in-memory set of issues and PRs that answers the reads gh is asked for), cut down to what a scan reads. That fake
// is in a test package of its own, so this one cannot import it.

type ghAccount struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

type ghNote struct {
	Body  string     `json:"body"`
	State string     `json:"state,omitempty"`
	User  *ghAccount `json:"user,omitempty"`
}

type ghPull struct {
	number                         int
	body                           string
	comments, reviews, inlineNotes []ghNote
}

type ghIssue struct {
	open   bool
	reason string
	labels []string
	events []map[string]string
	pulls  []ghPull
}

// fakeGitHub is GitHub: repos by owner/name, each with its issues by number.
type fakeGitHub struct {
	repos map[string]map[int]*ghIssue
	// broken makes every call for a repo fail with this message on stderr.
	broken map[string]string
	// calls is every call, as "<repo> <what>".
	calls []string
	dirs  []string
	mu    sync.Mutex // the scan reads several issues at once
}

func newFakeGitHub() *fakeGitHub {
	return &fakeGitHub{repos: map[string]map[int]*ghIssue{}, broken: map[string]string{}}
}

func (f *fakeGitHub) issue(repo string, n int, i *ghIssue) {
	if f.repos[repo] == nil {
		f.repos[repo] = map[int]*ghIssue{}
	}
	f.repos[repo][n] = i
}

func (f *fakeGitHub) forDir(dir string) issues.GH {
	f.dirs = append(f.dirs, dir)
	return f.gh
}

func (f *fakeGitHub) count(substr string) int {
	n := 0
	for _, c := range f.calls {
		if strings.Contains(c, substr) {
			n++
		}
	}
	return n
}

func asJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

var apiRepoPath = regexp.MustCompile(`^repos/([^/]+/[^/]+)/(.*)$`)

func (f *fakeGitHub) gh(args []string) (string, error) {
	repo, what := "", ""
	switch {
	case args[0] == "pr" && args[1] == "list":
		for k, a := range args {
			if a == "--repo" {
				repo = args[k+1]
			}
		}
		what = "pr list"
	case args[0] == "api":
		u, _ := url.Parse("http://gh/" + args[1])
		m := apiRepoPath.FindStringSubmatch(strings.TrimPrefix(u.Path, "/"))
		if m == nil {
			return "", fmt.Errorf("fake github: no route for %v", args)
		}
		repo, what = m[1], m[2]
	default:
		return "", fmt.Errorf("fake github: no route for %v", args)
	}
	f.mu.Lock()
	f.calls = append(f.calls, repo+" "+what)
	f.mu.Unlock()
	if msg, ok := f.broken[repo]; ok {
		return "", &issues.GHError{Stderr: msg, Err: fmt.Errorf("exit 1")}
	}
	data := f.repos[repo]
	if what == "pr list" {
		rows := []map[string]any{}
		for _, i := range data {
			for _, p := range i.pulls {
				rows = append(rows, map[string]any{"number": p.number, "body": p.body, "state": "OPEN", "isDraft": false, "url": fmt.Sprintf("https://github.com/%s/pull/%d", repo, p.number)})
			}
		}
		return asJSON(rows), nil
	}
	pull := func(n int) *ghPull {
		for _, i := range data {
			for k := range i.pulls {
				if i.pulls[k].number == n {
					return &i.pulls[k]
				}
			}
		}
		return &ghPull{}
	}
	if m := regexp.MustCompile(`^issues/(\d+)/events$`).FindStringSubmatch(strings.SplitN(what, "?", 2)[0]); m != nil {
		n, _ := strconv.Atoi(m[1])
		rows := []map[string]any{}
		for _, e := range data[n].events {
			row := map[string]any{"event": e["event"], "created_at": e["at"]}
			if e["label"] != "" {
				row["label"] = map[string]string{"name": e["label"]}
			}
			rows = append(rows, row)
		}
		return asJSON(rows), nil
	}
	if m := regexp.MustCompile(`^issues/(\d+)/comments$`).FindStringSubmatch(strings.SplitN(what, "?", 2)[0]); m != nil {
		n, _ := strconv.Atoi(m[1])
		return asJSON(append([]ghNote{}, pull(n).comments...)), nil
	}
	if m := regexp.MustCompile(`^pulls/(\d+)/reviews$`).FindStringSubmatch(strings.SplitN(what, "?", 2)[0]); m != nil {
		n, _ := strconv.Atoi(m[1])
		return asJSON(append([]ghNote{}, pull(n).reviews...)), nil
	}
	if m := regexp.MustCompile(`^pulls/(\d+)/comments$`).FindStringSubmatch(strings.SplitN(what, "?", 2)[0]); m != nil {
		n, _ := strconv.Atoi(m[1])
		return asJSON(append([]ghNote{}, pull(n).inlineNotes...)), nil
	}
	if m := regexp.MustCompile(`^issues/(\d+)$`).FindStringSubmatch(what); m != nil {
		n, _ := strconv.Atoi(m[1])
		i := data[n]
		if i == nil {
			return "", &issues.GHError{Stderr: "gh: Not Found (HTTP 404)", Err: fmt.Errorf("exit 1")}
		}
		labels := []map[string]string{}
		for _, l := range i.labels {
			labels = append(labels, map[string]string{"name": l})
		}
		state, reason := "open", any(nil)
		if !i.open {
			state, reason = "closed", i.reason
			if i.reason == "" {
				reason = "completed"
			}
		}
		return asJSON(map[string]any{"number": n, "title": "t", "state": state, "state_reason": reason, "labels": labels,
			"repository_url": "https://api.github.com/repos/" + repo}), nil
	}
	return "", fmt.Errorf("fake github: no route for %s %s", repo, what)
}

func labelEvent(kind, label, at string) map[string]string {
	return map[string]string{"event": kind, "label": label, "at": at}
}

func person(login string) *ghAccount { return &ghAccount{Login: login, Type: "User"} }

// registerProjects writes the project list of the made-up home. A project is `name（…）: <clone dir>. Clone from
// <url> if missing.`
func (h scanHome) registerProjects(lines ...string) {
	h.t.Helper()
	path := filepath.Join(h.root, "home", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# AGENTS\n\n## 项目\n\n"+strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

const (
	skillsLine  = "harold-skills（插件）: ~/projects/harold-skills. Clone from https://github.com/guohaonan-shy/harold-skills.git if missing."
	tofelairRow = "tofelair（TOEFL）: ~/projects/TOFEL-demo. Clone from https://github.com/guohaonan-shy/Tofelair.git if missing."
)

// sessionStartingAt is scanHome.session with the opening prompt at `start`, so a session can begin earlier or later
// than the one written the other way round.
func (h scanHome) sessionStartingAt(start, dir, id, cwd string, mod time.Time, recs ...rec) {
	h.t.Helper()
	all := append([]rec{said(start, "opening prompt")}, recs...)
	for _, r := range all {
		r["sessionId"] = id
		r["cwd"] = cwd
	}
	path := filepath.Join(h.root, ".claude", "projects", dir, id+".jsonl")
	write(h.t, path, all...)
	if err := os.Chtimes(path, mod, mod); err != nil {
		h.t.Fatal(err)
	}
}

func (h scanHome) depsWith(f *fakeGitHub) Deps {
	d := h.deps()
	d.GH = f.forDir
	// a directory that is no issue's workspace is in the repository named after its parent
	d.GitTop = func(dir string) string {
		if strings.HasSuffix(dir, "/notes") {
			return filepath.Base(filepath.Dir(dir))
		}
		return ""
	}
	return d
}

func scanWith(t *testing.T, h scanHome, f *fakeGitHub, opts ScanOptions) ScanResult {
	t.Helper()
	opts.Since = "7d"
	res, err := Scan(opts, h.depsWith(f))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func skillsCwd(n int) string { return fmt.Sprintf("/Users/h/orca/workspaces/harold-skills/%d-x", n) }

func byID(res ScanResult, id string) ScanSession {
	for _, s := range res.Sessions {
		if s.SessionID == id {
			return s
		}
	}
	panic("no session " + id)
}

func TestTheHumansRoundsAreCountedByTheStatusTheIssueWasInWhenTheyWereSent(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(skillsLine)
	gh := newFakeGitHub()
	gh.issue("guohaonan-shy/harold-skills", 610, &ghIssue{
		open: false,
		events: []map[string]string{
			labelEvent("labeled", "status:triage", "2026-01-01T01:00:00Z"),
			labelEvent("unlabeled", "status:triage", "2026-01-01T02:00:00Z"),
			labelEvent("labeled", "status:todo", "2026-01-01T02:00:00Z"),
			labelEvent("unlabeled", "status:todo", "2026-01-01T03:00:00Z"),
			labelEvent("labeled", "status:in-progress", "2026-01-01T03:00:00Z"),
		},
		pulls: []ghPull{{
			number: 700, body: "Refs guohaonan-shy/harold-skills#610",
			comments: []ghNote{
				{Body: "这里不对", User: person("harold")},
				{Body: "CI 通过了", User: &ghAccount{Login: "github-actions[bot]", Type: "Bot"}},
				{Body: "<!-- idea-loop-archive {\"kind\":\"review\",\"round\":1} -->\n> 记录", User: person("harold")},
			},
		}},
	})
	h.session("p", "s1", skillsCwd(610), ago(day),
		said("2026-01-01T00:30:00Z", "还没有 status 的时候说的"), // before the issue had a status: neither
		said("2026-01-01T01:30:00Z", "triage 里回答 grill"), // a decision round
		said("2026-01-01T02:30:00Z", "todo 里随口一句"),       // neither
		said("2026-01-01T03:30:00Z", "实现时纠正一下"),          // a correction round
		said("2026-01-01T03:40:00Z", "[Request interrupted by user]"),
	)

	res := scanWith(t, h, gh, ScanOptions{})
	s := byID(res, "s1")
	if s.Outcome == nil || *s.Outcome != "done" {
		t.Fatalf("outcome = %v", s.Outcome)
	}
	want := &Intervention{Decision: 1, Correction: 2, PRComments: 1}
	if !reflect.DeepEqual(s.Intervention, want) {
		t.Fatalf("intervention = %+v, want %+v (the opening prompt and the interrupt notice do not count; the correction is the message plus the PR comment)", s.Intervention, want)
	}
	if s.HumanMessages != 4 {
		t.Fatalf("human messages = %d", s.HumanMessages)
	}
	if dirs := gh.dirs; len(dirs) != 1 || !strings.HasSuffix(dirs[0], filepath.Join("projects", "harold-skills")) {
		t.Fatalf("gh runs in the project's clone: %v", dirs)
	}
}

func TestAnIssueIsReadOnceAndItsPRNotesAreCountedOnTheEarliestSession(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(skillsLine)
	gh := newFakeGitHub()
	gh.issue("guohaonan-shy/harold-skills", 610, &ghIssue{
		open:   true,
		events: []map[string]string{labelEvent("labeled", "status:in-progress", "2026-01-01T00:00:00Z")},
		pulls: []ghPull{{number: 700, body: "Refs guohaonan-shy/harold-skills#610",
			comments:    []ghNote{{Body: "a", User: person("harold")}},
			inlineNotes: []ghNote{{Body: "b", User: person("harold")}, {Body: "c", User: person("harold")}}}},
	})
	// The one that began first was last changed first, the other way round from how the scan orders them by file time:
	// "earliest" is when the session began.
	h.sessionStartingAt("2026-01-01T05:00:00Z", "p", "later", skillsCwd(610), ago(1*day), said("2026-01-01T05:10:00Z", "m"))
	h.sessionStartingAt("2026-01-01T01:00:00Z", "p", "first", skillsCwd(610), ago(2*day), said("2026-01-01T01:10:00Z", "m"), said("2026-01-01T01:20:00Z", "m"))

	res := scanWith(t, h, gh, ScanOptions{})
	first, later := byID(res, "first").Intervention, byID(res, "later").Intervention
	if !reflect.DeepEqual(first, &Intervention{Correction: 2 + 3, PRComments: 3}) || !reflect.DeepEqual(later, &Intervention{Correction: 1}) {
		t.Fatalf("first %+v, later %+v", first, later)
	}
	issueReads, eventReads, prLists := 0, 0, gh.count("pr list")
	for _, c := range gh.calls {
		switch {
		case strings.HasSuffix(c, " issues/610"):
			issueReads++
		case strings.Contains(c, " issues/610/events"):
			eventReads++
		}
	}
	if issueReads != 1 || eventReads != 1 || prLists != 1 {
		t.Fatalf("two sessions share one read of the issue: %d issue reads, %d event reads, %d PR searches\n%v", issueReads, eventReads, prLists, gh.calls)
	}
}

func TestWithNoGitHubOutcomeAndInterventionAreNullAndGHIsNeverCalled(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(skillsLine)
	h.session("p", "s1", skillsCwd(610), ago(day), said("2026-01-01T01:30:00Z", "m"))
	called := false
	d := h.deps()
	d.GH = func(string) issues.GH {
		called = true
		return func([]string) (string, error) { called = true; return "", nil }
	}
	res, err := Scan(ScanOptions{Since: "7d", NoGitHub: true}, d)
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("--no-github asks GitHub nothing")
	}
	s := res.Sessions[0]
	if s.Outcome != nil || s.Intervention != nil {
		t.Fatalf("%+v %+v", s.Outcome, s.Intervention)
	}
	out := res.Summary(false)
	if !strings.Contains(out, "--no-github") {
		t.Fatal(out)
	}
	g := res.Groups[0]
	if g.Done.N != 0 || g.All.InterventionCorrection.N != 0 || g.All.InterventionCorrection.Median != nil {
		t.Fatalf("%+v", g)
	}
}

func TestARepoGHCannotReadLeavesItsSessionsNullSaysWhyAndTheRestGoOn(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(skillsLine, tofelairRow)
	gh := newFakeGitHub()
	gh.issue("guohaonan-shy/harold-skills", 610, &ghIssue{open: true, events: []map[string]string{labelEvent("labeled", "status:in-progress", "2026-01-01T00:00:00Z")}})
	gh.issue("guohaonan-shy/Tofelair", 5, &ghIssue{open: true})
	gh.issue("guohaonan-shy/Tofelair", 6, &ghIssue{open: true})
	gh.broken["guohaonan-shy/Tofelair"] = "HTTP 403: API rate limit exceeded"
	h.session("p", "ok", skillsCwd(610), ago(day), said("2026-01-01T01:30:00Z", "m"))
	h.session("q", "bad5", "/Users/h/orca/workspaces/Tofelair/5-x", ago(day), said("2026-01-01T01:30:00Z", "m"))
	h.session("q", "bad6", "/Users/h/orca/workspaces/Tofelair/6-x", ago(day), said("2026-01-01T01:30:00Z", "m"))

	res := scanWith(t, h, gh, ScanOptions{})
	if s := byID(res, "ok"); s.Outcome == nil || *s.Outcome != "open" || s.Intervention == nil || s.Intervention.Correction != 1 {
		t.Fatalf("the repo that works is read as usual: %+v %+v", s.Outcome, s.Intervention)
	}
	for _, id := range []string{"bad5", "bad6"} {
		if s := byID(res, id); s.Outcome != nil || s.Intervention != nil {
			t.Fatalf("%s: %+v %+v", id, s.Outcome, s.Intervention)
		}
	}
	if n := gh.count("guohaonan-shy/Tofelair"); n != 1 {
		t.Fatalf("a repo that fails is asked once, not once per issue: %v", gh.calls)
	}
	out := res.Summary(false)
	for _, want := range []string{"读不了 guohaonan-shy/Tofelair", "API rate limit exceeded", "2 个会话"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestAnIssueGitHubDoesNotHaveNullsOnlyItsSessions(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(skillsLine)
	gh := newFakeGitHub()
	gh.issue("guohaonan-shy/harold-skills", 610, &ghIssue{open: true})
	h.session("p", "ok", skillsCwd(610), ago(day))
	h.session("p", "gone", skillsCwd(999), ago(day))
	res := scanWith(t, h, gh, ScanOptions{})
	if byID(res, "ok").Outcome == nil || byID(res, "gone").Outcome != nil {
		t.Fatal("only the issue that is not there is null")
	}
	if out := res.Summary(false); !strings.Contains(out, "guohaonan-shy/harold-skills#999") {
		t.Fatal(out)
	}
}

func TestTheCloneDirectoryNameAndTheRepoNameBothFindTheRegisteredProject(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(tofelairRow)
	gh := newFakeGitHub()
	gh.issue("guohaonan-shy/Tofelair", 5, &ghIssue{open: true})
	gh.issue("guohaonan-shy/Tofelair", 6, &ghIssue{open: false})
	h.session("p", "by-dir", "/Users/h/orca/workspaces/TOFEL-demo/5-x", ago(day))
	h.session("p", "by-repo", "/Users/h/orca/workspaces/tofelair/6-x", ago(day)) // the case does not matter
	h.session("p", "unknown", "/Users/h/orca/workspaces/mystery/7-x", ago(day))
	h.session("p", "no-issue", "/Users/h/orca/workspaces/mystery/notes", ago(day))

	res := scanWith(t, h, gh, ScanOptions{})
	if s := byID(res, "by-dir"); s.Outcome == nil || *s.Outcome != "open" {
		t.Fatalf("%+v", s.Outcome)
	}
	if s := byID(res, "by-repo"); s.Outcome == nil || *s.Outcome != "done" {
		t.Fatalf("%+v", s.Outcome)
	}
	for _, id := range []string{"unknown", "no-issue"} {
		if s := byID(res, id); s.Outcome != nil || s.Intervention != nil {
			t.Fatalf("%s is null", id)
		}
	}
	out := res.Summary(false)
	if !strings.Contains(out, "对不上登记项目的项目") || !strings.Contains(out, "mystery") {
		t.Fatalf("a project that matches nothing is listed at the end:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "对不上登记项目的项目") && strings.Count(l, "mystery") != 1 {
			t.Fatalf("listed once, however many sessions: %q", l)
		}
	}
}

func TestAProjectWhoseIssuesAreOnLinearIsNotRead(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(tofelairRow)
	tracker := filepath.Join(h.root, "home", "projects", "tofelair", "ISSUE_TRACKER.md")
	if err := os.MkdirAll(filepath.Dir(tracker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tracker, []byte("# Issue tracker：Linear\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gh := newFakeGitHub()
	h.session("p", "lin", "/Users/h/orca/workspaces/Tofelair/5-x", ago(day))
	res := scanWith(t, h, gh, ScanOptions{})
	if s := byID(res, "lin"); s.Outcome != nil || s.Intervention != nil {
		t.Fatal("null")
	}
	if len(gh.calls) != 0 || len(gh.dirs) != 0 {
		t.Fatal("GitHub is not asked", gh.calls)
	}
	if out := res.Summary(false); !strings.Contains(out, "Linear") || !strings.Contains(out, "tofelair") {
		t.Fatal(out)
	}
}

func TestTheDoneGroupHoldsOnlyTheSessionsOfDoneIssuesAndTheRoundsAreMediansOverThoseWithAnIntervention(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(skillsLine)
	gh := newFakeGitHub()
	repo := "guohaonan-shy/harold-skills"
	inProgress := []map[string]string{labelEvent("labeled", "status:in-progress", "2026-01-01T00:00:00Z")}
	gh.issue(repo, 1, &ghIssue{open: false, events: inProgress})
	gh.issue(repo, 2, &ghIssue{open: false, events: inProgress})
	gh.issue(repo, 3, &ghIssue{open: true, events: inProgress})
	gh.issue(repo, 4, &ghIssue{open: false, reason: "not_planned", events: inProgress})
	say := func(n int) []rec {
		var out []rec
		for i := 0; i < n; i++ {
			out = append(out, said(fmt.Sprintf("2026-01-01T01:%02d:00Z", i), "m"))
		}
		return out
	}
	h.session("p", "done1", skillsCwd(1), ago(day), say(1)...) // correction 1
	h.session("p", "done2", skillsCwd(2), ago(day), say(5)...) // correction 5
	h.session("p", "open3", skillsCwd(3), ago(day), say(9)...) // correction 9
	h.session("p", "gone4", skillsCwd(4), ago(day), say(2)...)
	h.session("p", "free", "/Users/h/orca/workspaces/harold-skills/notes", ago(day), say(7)...) // on no issue

	res := scanWith(t, h, gh, ScanOptions{})
	if len(res.Groups) != 1 {
		t.Fatalf("%+v", res.Groups)
	}
	g := res.Groups[0]
	if g.All.N != 5 || g.Done.N != 2 {
		t.Fatalf("all %d, done %d", g.All.N, g.Done.N)
	}
	if st := g.Done.InterventionCorrection; st.N != 2 || st.Median == nil || *st.Median != 3 {
		t.Fatalf("done correction = %+v (the median of 1 and 5)", st)
	}
	if st := g.All.InterventionCorrection; st.N != 4 || st.Median == nil || *st.Median != 3.5 {
		t.Fatalf("all correction = %+v (the median of 1, 5, 9 and 2: the session on no issue is not in it)", st)
	}
	if st := g.All.InterventionDecision; st.N != 4 || st.Median == nil || *st.Median != 0 {
		t.Fatalf("all decision = %+v", st)
	}
	if s := byID(res, "gone4"); s.Outcome == nil || *s.Outcome != "canceled" {
		t.Fatalf("%+v", s.Outcome)
	}
	var buf bytes.Buffer
	d := h.depsWith(gh)
	d.Stdout = &buf
	cmd := Command(d)
	cmd.SetArgs([]string{"scan", "--json"})
	cmd.SetOut(&buf)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Groups []map[string]any `json:"groups"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for _, set := range []string{"all", "done"} {
		for _, key := range []string{"intervention_decision", "intervention_correction"} {
			metrics, _ := got.Groups[0][set].(map[string]any)
			st, _ := metrics[key].(map[string]any)
			if _, ok := st["median"]; !ok || st["n"] == nil {
				t.Errorf("groups[0].%s.%s = %v, want {median, n}", set, key, metrics[key])
			}
		}
	}
}

func TestTheSummaryTableFillsTheCorrectionAndDecisionColumns(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(skillsLine)
	gh := newFakeGitHub()
	gh.issue("guohaonan-shy/harold-skills", 1, &ghIssue{open: false, events: []map[string]string{
		labelEvent("labeled", "status:triage", "2026-01-01T00:00:00Z"),
		labelEvent("unlabeled", "status:triage", "2026-01-01T02:00:00Z"),
		labelEvent("labeled", "status:in-progress", "2026-01-01T02:00:00Z"),
	}})
	h.session("p", "s", skillsCwd(1), ago(day),
		said("2026-01-01T01:00:00Z", "a"), said("2026-01-01T01:10:00Z", "b"), said("2026-01-01T03:00:00Z", "c"))
	h.session("p", "free", "/Users/h/orca/workspaces/harold-skills/notes", ago(day))
	out := scanWith(t, h, gh, ScanOptions{}).Summary(false)
	lines := strings.Split(out, "\n")
	var header, row string
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "项目"):
			header = l
		case strings.HasPrefix(l, "harold-skills"):
			row = l
		}
	}
	if f := strings.Fields(header); f[len(f)-2] != "纠正轮" || f[len(f)-1] != "决策轮" {
		t.Fatalf("header: %q", header)
	}
	if !strings.HasSuffix(row, "1（1 个有数）  2（1 个有数）") || !strings.Contains(row, "2 / 1") {
		t.Fatalf("row: %q\n%s", row, out)
	}
}
