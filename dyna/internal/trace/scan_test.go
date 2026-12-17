package trace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// A scan reads a made-up HOME: ~/.claude/projects/<dir>/<session>.jsonl, the call log in ~/.idea-loop/log and the
// plugin cache in ~/.claude/plugins/cache. Nothing here touches the real one.

var scanNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return scanNow.Add(-d) }

const day = 24 * time.Hour

// scanHome is a made-up HOME and the Deps that read it.
type scanHome struct {
	t    *testing.T
	root string
}

func newScanHome(t *testing.T) scanHome { return scanHome{t: t, root: t.TempDir()} }

func (h scanHome) deps() Deps {
	return Deps{
		Env:    func(k string) string { return map[string]string{"HOME": h.root}[k] },
		Now:    func() time.Time { return scanNow },
		GitTop: func(string) string { return "" },
	}
}

func (h scanHome) scan(opts ScanOptions) ScanResult {
	h.t.Helper()
	res, err := Scan(opts, h.deps())
	if err != nil {
		h.t.Fatal(err)
	}
	return res
}

// loadedIdeaLoop is the line Claude Code writes when a skill of that idea-loop version is loaded.
func loadedIdeaLoop(version string) rec {
	r := said("2026-01-01T00:00:01Z", "Base directory for this skill: /h/.claude/plugins/cache/harold-skills/idea-loop/"+version+"/skills/engineering/implement")
	r["isMeta"] = true // Claude Code writes it, the human did not say it
	return r
}

// replies is n model replies, one per second.
func replies(n int) []rec {
	var out []rec
	for i := 0; i < n; i++ {
		out = append(out, asst(fmt.Sprintf("m%d", i), opus, fmt.Sprintf("2026-01-01T00:00:%02dZ", 10+i), usage(10, 100, 0, 5)))
	}
	return out
}

// session writes the log of session id in project dir `dir`, running in cwd, last changed at mod.
func (h scanHome) session(dir, id, cwd string, mod time.Time, recs ...rec) string {
	h.t.Helper()
	all := append([]rec{said("2026-01-01T00:00:00Z", "opening prompt")}, recs...)
	for _, r := range all {
		r["sessionId"] = id
		r["cwd"] = cwd
	}
	path := filepath.Join(h.root, ".claude", "projects", dir, id+".jsonl")
	write(h.t, path, all...)
	if err := os.Chtimes(path, mod, mod); err != nil {
		h.t.Fatal(err)
	}
	return path
}

func app(n int) string { return fmt.Sprintf("/Users/h/orca/workspaces/app/%d-work", n) }

func ids(res ScanResult) []string {
	var out []string
	for _, s := range res.Sessions {
		out = append(out, s.SessionID)
	}
	sort.Strings(out)
	return out
}

func TestAScanKeepsMainSessionsChangedInTheWindowAndSkipsWhatItCannotRead(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "in", app(1), ago(1*day), replies(1)...)
	h.session("p", "old", app(1), ago(10*day), replies(1)...)
	path := h.session("p", "with-helper", app(1), ago(2*day), replies(1)...)
	// A subagent's log lives under the main session and carries its own session id; it is not a session.
	h.session("p", "with-helper/subagents/agent-a", app(1), ago(2*day), replies(2)...)
	_ = path
	write(t, filepath.Join(h.root, ".claude", "projects", "p", "garbage.jsonl"), rec{"type": "summary"})
	if err := os.Mkdir(filepath.Join(h.root, ".claude", "projects", "p", "dir.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}

	res := h.scan(ScanOptions{Since: "7d"})
	if got := ids(res); !reflect.DeepEqual(got, []string{"in", "with-helper"}) {
		t.Fatalf("sessions = %v", got)
	}
	if res.Skipped != 2 {
		t.Fatalf("skipped = %d, want the log with no session id and the directory", res.Skipped)
	}
	for _, s := range res.Sessions {
		if s.SessionID == "with-helper" && s.Subagents.Count != 1 {
			t.Fatalf("the subagent log is read into its main session: %+v", s.Subagents)
		}
	}
	if !strings.Contains(res.Summary(false), "跳过 2 份") {
		t.Fatal(res.Summary(false))
	}
}

func TestTheWindowTakesRelativeSpansAndDatesAndRefusesTheRest(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "recent", app(1), ago(1*day), replies(1)...)
	h.session("p", "twelve-days", app(1), ago(12*day), replies(1)...)
	h.session("p", "forty-days", app(1), ago(40*day), replies(1)...)

	for since, want := range map[string][]string{
		"7d":         {"recent"},
		"2026-12-01": {"recent"},
		"30d":        {"recent", "twelve-days"},
		"24h":        {"recent"},
		"2026-10-01": {"forty-days", "recent", "twelve-days"},
	} {
		if got := ids(h.scan(ScanOptions{Since: since})); !reflect.DeepEqual(got, want) {
			t.Errorf("--since %s: %v, want %v", since, got, want)
		}
	}
	for _, bad := range []string{"7w", "yesterday", "7", "-3d", "0d", "2026-13-01", "2027-01-01"} {
		_, err := Scan(ScanOptions{Since: bad}, h.deps())
		if err == nil {
			t.Errorf("--since %s was accepted", bad)
		}
	}
	_, err := Scan(ScanOptions{Since: "7w"}, h.deps())
	if err == nil || !strings.Contains(err.Error(), "7d") || !strings.Contains(err.Error(), "2026-12-01") {
		t.Fatalf("the error should say what is accepted: %v", err)
	}
	if res := h.scan(ScanOptions{Since: "7d"}); res.Window.Until != scanNow.Format(time.RFC3339) || res.Window.Since != ago(7*day).Format(time.RFC3339) {
		t.Fatalf("window = %+v", res.Window)
	}
}

func TestOnlyTheNamedProjectIsKeptWhateverTheCase(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "mine", app(1), ago(day), replies(1)...)
	h.session("q", "other", "/Users/h/orca/workspaces/elsewhere/3-x", ago(day), replies(1)...)
	if got := ids(h.scan(ScanOptions{Since: "7d", Project: "APP"})); !reflect.DeepEqual(got, []string{"mine"}) {
		t.Fatalf("%v", got)
	}
	if got := ids(h.scan(ScanOptions{Since: "7d", Project: "nothing"})); len(got) != 0 {
		t.Fatalf("%v", got)
	}
	if got := h.scan(ScanOptions{Since: "7d"}); len(got.Sessions) != 2 {
		t.Fatal("no project filter keeps everything")
	}
}

func TestSessionsAreGroupedByProjectAndIdeaLoopVersionWithAGroupForThoseThatNeverLoadedIt(t *testing.T) {
	h := newScanHome(t)
	// beta.9: turns 1 and 4. beta.15: turns 2, 4, 9. No idea-loop: turns 3.
	h.session("p", "a1", app(1), ago(day), append([]rec{loadedIdeaLoop("0.2.0-beta.9")}, replies(1)...)...)
	h.session("p", "a2", app(2), ago(day), append([]rec{loadedIdeaLoop("0.2.0-beta.9")}, replies(4)...)...)
	h.session("p", "b1", app(3), ago(day), append([]rec{loadedIdeaLoop("0.2.0-beta.15")}, replies(2)...)...)
	h.session("p", "b2", app(4), ago(day), append([]rec{loadedIdeaLoop("0.2.0-beta.15")}, replies(4)...)...)
	h.session("p", "b3", app(5), ago(day), append([]rec{loadedIdeaLoop("0.2.0-beta.15")}, replies(9)...)...)
	h.session("p", "plain", app(6), ago(day), replies(3)...)
	h.session("q", "z", "/Users/h/orca/workspaces/zeta/1-x", ago(day), replies(1)...)

	res := h.scan(ScanOptions{Since: "7d"})
	type row struct {
		project, version string
		n                int
		turns            float64
	}
	var got []row
	for _, g := range res.Groups {
		v := "null"
		if g.PluginVersion != nil {
			v = *g.PluginVersion
		}
		if g.All.Turns.Median == nil || g.Done.N != 0 || g.Done.Turns.Median != nil {
			t.Fatalf("group %+v: all has numbers, done is empty until GitHub is read", g)
		}
		got = append(got, row{g.Project, v, g.All.N, *g.All.Turns.Median})
	}
	want := []row{
		{"app", "0.2.0-beta.9", 2, 2.5}, // an even count: the middle two averaged; beta.9 sorts as a number, before beta.15
		{"app", "0.2.0-beta.15", 3, 4},
		{"app", "null", 1, 3},
		{"zeta", "null", 1, 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("groups\n got %+v\nwant %+v", got, want)
	}
	if g := res.Groups[1]; g.All.Turns.N != 3 || g.All.HumanMessages.Median == nil || *g.All.HumanMessages.Median != 0 {
		t.Fatalf("%+v", g.All)
	}
}

func TestToolErrorRateAndCompactionShareAreWorkedOutOverTheWholeGroup(t *testing.T) {
	h := newScanHome(t)
	call := func(id string) rec {
		return asst("c"+id, opus, "2026-01-01T00:00:05Z", usage(1, 1, 1, 1), toolUse(id, "Bash"))
	}
	// s1: 4 tool calls, 1 error; s2: 1 call, 0 errors; s3: nothing. Group: 1 error in 5 calls.
	h.session("p", "s1", app(1), ago(day), call("a"), call("b"), call("c"), call("d"),
		toolResult("2026-01-01T00:00:06Z", "a", "boom", true),
		base(rec{"type": "system", "subtype": "compact_boundary", "timestamp": "2026-01-01T00:00:07Z"}))
	h.session("p", "s2", app(2), ago(day), call("e"), toolResult("2026-01-01T00:00:06Z", "e", "ok", false))
	h.session("p", "s3", app(3), ago(day))
	res := h.scan(ScanOptions{Since: "7d"})
	if len(res.Groups) != 1 {
		t.Fatalf("%+v", res.Groups)
	}
	a := res.Groups[0].All
	if a.ToolErrorRate.Value == nil || *a.ToolErrorRate.Value != 0.2 || a.ToolErrorRate.N != 3 {
		t.Fatalf("tool error rate = %+v", a.ToolErrorRate)
	}
	if a.CompactionShare.Value == nil || *a.CompactionShare.Value != 1.0/3 {
		t.Fatalf("compaction share = %+v", a.CompactionShare)
	}
}

func TestCostIsTheMainSessionPlusSubagentsAndASessionWithoutAPriceIsLeftOutOfItsMedian(t *testing.T) {
	h := newScanHome(t)
	// opus: 1,000,000 input tokens = $4.
	h.session("p", "priced", app(1), ago(day), asst("m1", opus, "2026-01-01T00:00:10Z", usage(1_000_000, 0, 0, 0)))
	h.session("p", "unpriced", app(2), ago(day), asst("m1", "some-new-model", "2026-01-01T00:00:10Z", usage(1_000_000, 0, 0, 0)))
	res := h.scan(ScanOptions{Since: "7d"})
	c := res.Groups[0].All.CostUSD
	if c.N != 1 || c.Median == nil || *c.Median != 4 || res.Groups[0].All.N != 2 {
		t.Fatalf("cost = %+v", c)
	}
	if got := res.Summary(false); !strings.Contains(got, "$4.00（1 个有价）") {
		t.Fatal(got)
	}
}

func writeCallLog(t *testing.T, h scanHome, month string, lines ...string) {
	t.Helper()
	dir := filepath.Join(h.root, ".idea-loop", "log")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dyna-calls-"+month+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func callOf(session, command string, exit int) string {
	return callOfAt("2026-12-06T10:00:00Z", session, command, exit)
}

func callOfAt(ts, session, command string, exit int) string {
	return fmt.Sprintf(`{"ts":%q,"session_id":%q,"cwd":"/x","command":%q,"exit":%d,"ms":5}`, ts, session, command, exit)
}

func TestCallLogCountsOnlyCallsInsideTheScanWindow(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s1", app(1), ago(day), replies(1)...)
	writeCallLog(t, h, "2026-12",
		callOfAt("2026-12-01T10:00:00Z", "s1", "runtime name", 0),
		callOfAt("2026-12-05T11:59:59Z", "s1", "issues set", 1),
		callOfAt("2026-12-05T12:00:00Z", "s1", "issues set", 1),
		callOfAt("2026-12-06T10:00:00Z", "s1", "runtime name", 0),
		callOfAt("2026-12-07T12:00:00Z", "s1", "pr view", 0),
		callOfAt("2026-12-07T12:00:01Z", "s1", "pr view", 1),
	)

	res := h.scan(ScanOptions{Since: "2d"})
	d := res.Sessions[0].Dyna
	if d.Source != "call_log" {
		t.Fatalf("source = %q, want call_log", d.Source)
	}
	wantCalls := map[string]int{"issues set": 1, "runtime name": 1, "pr view": 1}
	wantErrors := map[string]int{"issues set": 1}
	if !reflect.DeepEqual(d.Calls, wantCalls) || !reflect.DeepEqual(d.Errors, wantErrors) {
		t.Fatalf("session dyna = %+v, want calls=%v errors=%v", d, wantCalls, wantErrors)
	}
	wantTop := map[string]DynaCount{
		"issues set":   {Calls: 1, Errors: 1},
		"runtime name": {Calls: 1, Errors: 0},
		"pr view":      {Calls: 1, Errors: 0},
	}
	if !reflect.DeepEqual(res.Dyna, wantTop) {
		t.Fatalf("top dyna = %+v, want %+v", res.Dyna, wantTop)
	}
	g := res.Groups[0].All.DynaErrorsCallLog
	if g.N != 1 || g.Median == nil || *g.Median != 1 {
		t.Fatalf("group dyna_errors_call_log = %+v, want n=1 median=1", g)
	}
}

func TestSessionWithOnlyOutOfWindowCallLogKeepsCallLogSourceAndZeroCounts(t *testing.T) {
	h := newScanHome(t)
	failing := []rec{
		asst("m1", opus, "2026-01-01T00:00:05Z", usage(1, 1, 1, 1), rec{"type": "tool_use", "id": "t1", "name": "Bash", "input": rec{"command": "dyna issues set 5 todo"}}),
		toolResult("2026-01-01T00:00:06Z", "t1", "no", true),
	}
	h.session("p", "only-old-log", app(1), ago(day), failing...)
	h.session("p", "never-logged", app(2), ago(day), failing...)
	writeCallLog(t, h, "2026-12",
		callOfAt("2026-12-01T10:00:00Z", "only-old-log", "issues set", 1),
	)

	res := h.scan(ScanOptions{Since: "2d"})
	by := map[string]ScanSession{}
	for _, s := range res.Sessions {
		by[s.SessionID] = s
	}
	old := by["only-old-log"].Dyna
	if old.Source != "call_log" || len(old.Calls) != 0 || len(old.Errors) != 0 {
		t.Fatalf("only-old-log = %+v, want call_log with zero calls/errors", old)
	}
	never := by["never-logged"].Dyna
	if never.Source != "transcript" || never.Calls["issues set"] != 1 || never.Errors["issues set"] != 1 {
		t.Fatalf("never-logged = %+v, want transcript with 1 call, 1 error", never)
	}
	if want := map[string]DynaCount{"issues set": {Calls: 1, Errors: 1}}; !reflect.DeepEqual(res.Dyna, want) {
		t.Fatalf("top dyna = %+v, want %+v", res.Dyna, want)
	}
	g := res.Groups[0].All
	if g.DynaErrorsCallLog.N != 1 || g.DynaErrorsCallLog.Median == nil || *g.DynaErrorsCallLog.Median != 0 {
		t.Fatalf("group dyna_errors_call_log = %+v, want n=1 median=0", g.DynaErrorsCallLog)
	}
	if g.DynaErrorsTranscript.N != 1 || g.DynaErrorsTranscript.Median == nil || *g.DynaErrorsTranscript.Median != 1 {
		t.Fatalf("group dyna_errors_transcript = %+v, want n=1 median=1", g.DynaErrorsTranscript)
	}
}

func TestCallLogSkipsLinesWithMissingOrInvalidTimestamp(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s1", app(1), ago(day), replies(1)...)
	writeCallLog(t, h, "2026-12",
		`{"session_id":"s1","cwd":"/x","command":"issues set","exit":1,"ms":5}`,
		callOfAt("not-a-timestamp", "s1", "issues set", 1),
		callOfAt("2026-12-06", "s1", "runtime name", 0),
		callOfAt("2026-12-06T10:00:00Z", "s1", "pr view", 0),
	)

	res := h.scan(ScanOptions{Since: "7d"})
	d := res.Sessions[0].Dyna
	if d.Source != "call_log" {
		t.Fatalf("source = %q, want call_log", d.Source)
	}
	if want := map[string]int{"pr view": 1}; !reflect.DeepEqual(d.Calls, want) || len(d.Errors) != 0 {
		t.Fatalf("dyna = %+v, want only pr view=1", d)
	}
}

func TestTheCallLogReplacesWhatTheTranscriptShowsForASessionItHasLinesFor(t *testing.T) {
	h := newScanHome(t)
	// Both sessions have a one-command `dyna issues set` that failed in the transcript.
	failing := []rec{
		asst("m1", opus, "2026-01-01T00:00:05Z", usage(1, 1, 1, 1), rec{"type": "tool_use", "id": "t1", "name": "Bash", "input": rec{"command": "dyna issues set 5 todo"}}),
		toolResult("2026-01-01T00:00:06Z", "t1", "no", true),
	}
	h.session("p", "logged", app(1), ago(day), failing...)
	h.session("p", "unlogged", app(2), ago(day), failing...)
	writeCallLog(t, h, "2026-12",
		callOfAt("2026-12-01T10:00:00Z", "logged", "issues set", 1),
		callOf("logged", "issues set", 1),
		callOf("logged", "pr view", 0),
		callOf("logged", "pr view", 0),
		callOf("someone-else", "git push", 1),
		"not json",
	)

	res := h.scan(ScanOptions{Since: "2d"})
	by := map[string]ScanSession{}
	for _, s := range res.Sessions {
		by[s.SessionID] = s
	}
	l, u := by["logged"].Dyna, by["unlogged"].Dyna
	if l.Source != "call_log" || l.Errors["issues set"] != 1 || len(l.Errors) != 1 || l.Calls["issues set"] != 1 || l.Calls["pr view"] != 2 {
		t.Fatalf("logged = %+v", l)
	}
	if u.Source != "transcript" || u.Errors["issues set"] != 1 || u.Calls["issues set"] != 1 {
		t.Fatalf("unlogged = %+v", u)
	}
	// The two sources are counted apart in the group, and together in the machine-wide totals.
	g := res.Groups[0].All
	if g.DynaErrorsCallLog.N != 1 || g.DynaErrorsTranscript.N != 1 || *g.DynaErrorsCallLog.Median != 1 {
		t.Fatalf("group = %+v", g)
	}
	if res.Dyna["issues set"] != (DynaCount{Calls: 2, Errors: 2}) || res.Dyna["pr view"] != (DynaCount{Calls: 2}) {
		t.Fatalf("dyna = %+v", res.Dyna)
	}
	if _, in := res.Dyna["git push"]; in {
		t.Fatal("a line of a session outside the scan is not counted")
	}
}

func TestTheCallLogOfEveryMonthTheWindowCoversIsRead(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s", app(1), ago(day), replies(1)...)
	writeCallLog(t, h, "2026-11",
		callOfAt("2026-11-01T10:00:00Z", "s", "issues set", 1),
		callOfAt("2026-11-25T10:00:00Z", "s", "issues set", 1),
	)
	writeCallLog(t, h, "2026-12", callOfAt("2026-12-06T10:00:00Z", "s", "pr view", 0))
	res := h.scan(ScanOptions{Since: "30d"})
	d := res.Sessions[0].Dyna
	if d.Calls["issues set"] != 1 || d.Calls["pr view"] != 1 {
		t.Fatalf("%+v", d)
	}
	// A window that starts in December never opens November's file.
	res = h.scan(ScanOptions{Since: "2026-12-01"})
	if d := res.Sessions[0].Dyna; d.Calls["issues set"] != 0 || d.Calls["pr view"] != 1 {
		t.Fatalf("%+v", d)
	}
}

func readOf(path string) rec {
	return rec{"type": "tool_use", "id": "r-" + path, "name": "Read", "input": rec{"file_path": path}}
}

func bashOf(id, command string) rec {
	return rec{"type": "tool_use", "id": id, "name": "Bash", "input": rec{"command": command}}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReferencesAreListedFromTheNewestPluginVersionAndCountTheReadsOfMainSessions(t *testing.T) {
	h := newScanHome(t)
	cache := filepath.Join(h.root, ".claude", "plugins", "cache", "harold-skills", "idea-loop")
	for _, f := range []string{"a.md", "b.md", "c.md"} {
		touch(t, filepath.Join(cache, "0.2.0-beta.15", "skills", "engineering", "implement", "references", f))
	}
	touch(t, filepath.Join(cache, "0.2.0-beta.15", "skills", "design", "uiux-design", "references", "design", "motion.md")) // a nested one
	touch(t, filepath.Join(cache, "0.2.0-beta.15", "skills", "engineering", "implement", "SKILL.md"))                       // not a reference
	touch(t, filepath.Join(cache, "0.2.0-beta.9", "skills", "engineering", "implement", "references", "old.md"))
	touch(t, filepath.Join(cache, "0.1.45", "skills", "engineering", "implement", "references", "older.md"))
	touch(t, filepath.Join(cache, "latest", "skills", "engineering", "implement", "references", "named-latest.md")) // not a version

	read := filepath.Join(cache, "0.2.0-beta.15", "skills", "engineering", "implement", "references", "a.md")
	h.session("p", "s", app(1), ago(day),
		asst("m1", opus, "2026-01-01T00:00:05Z", usage(1, 1, 1, 1), readOf(read)),
		asst("m2", opus, "2026-01-01T00:00:06Z", usage(1, 1, 1, 1), bashOf("b1", "sed -n 1,40p "+read)),
		asst("m3", opus, "2026-01-01T00:00:07Z", usage(1, 1, 1, 1), readOf("/h/old/skills/engineering/implement/references/old.md")), // the older version's file
	)
	res := h.scan(ScanOptions{Since: "7d"})

	reads := map[string]int{}
	skills := map[string]string{}
	for _, r := range res.References {
		reads[r.Path] = r.Reads
		skills[r.Path] = r.Skill
	}
	const impl = "skills/engineering/implement/references/"
	want := map[string]int{impl + "a.md": 2, impl + "b.md": 0, impl + "c.md": 0, "skills/design/uiux-design/references/design/motion.md": 0}
	if !reflect.DeepEqual(reads, want) {
		t.Fatalf("references = %v", reads)
	}
	if skills[impl+"a.md"] != "implement" || skills["skills/design/uiux-design/references/design/motion.md"] != "uiux-design" {
		t.Fatalf("skills = %v", skills)
	}
	out := res.Summary(false)
	if !strings.Contains(out, "3 个（idea-loop 0.2.0-beta.15 共 4 份") || strings.Contains(out, impl+"a.md") {
		t.Fatal(out)
	}
	listed := res.Summary(true)
	if a, b := strings.Index(listed, impl+"a.md"), strings.Index(listed, impl+"b.md"); a < 0 || b < 0 || a < b {
		t.Fatalf("--refs lists every reference, fewest reads first:\n%s", listed)
	}
}

// A main session that reads a reference by a wildcard path read it: it is not listed as never read.
func TestAReferenceAMainSessionReadByAWildcardPathCountsAsRead(t *testing.T) {
	h := newScanHome(t)
	cache := filepath.Join(h.root, ".claude", "plugins", "cache", "harold-skills", "idea-loop")
	refs := filepath.Join(cache, "0.2.0", "skills", "engineering", "demo", "references")
	touch(t, filepath.Join(refs, "more.md"))
	touch(t, filepath.Join(refs, "other.txt")) // not a reference
	h.session("p", "s", app(1), ago(day),
		asst("m1", opus, "2026-01-01T00:00:05Z", usage(1, 1, 1, 1), bashOf("b1", "cat "+refs+"/*.md "+refs+"/more.md")), // the glob and the literal path: one read
		asst("m2", opus, "2026-01-01T00:00:06Z", usage(1, 1, 1, 1), bashOf("b2", "head ~/.claude/plugins/cache/*/idea-loop/*/skills/*/demo/references/m?re.md")),
		asst("m3", opus, "2026-01-01T00:00:07Z", usage(1, 1, 1, 1), bashOf("b3", "cat "+refs+"/*.txt references/*.md")), // points at no reference
	)
	res := h.scan(ScanOptions{Since: "7d"})
	if want := []Reference{{Path: "skills/engineering/demo/references/more.md", Skill: "demo", Reads: 2}}; !reflect.DeepEqual(res.References, want) {
		t.Fatalf("references = %+v, want %+v", res.References, want)
	}
}

func TestWithoutAPluginCacheTheReferencesAreEmptyAndTheSummarySaysSo(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s", app(1), ago(day), replies(1)...)
	res := h.scan(ScanOptions{Since: "7d"})
	if res.References == nil || len(res.References) != 0 {
		t.Fatalf("%v", res.References)
	}
	if out, _ := json.Marshal(res); !strings.Contains(string(out), `"references":[]`) {
		t.Fatal(string(out))
	}
	if !strings.Contains(res.Summary(false), "找不到插件缓存") {
		t.Fatal(res.Summary(false))
	}
}

func TestBypassIsCountedOnlyForSessionsThatLoadedIdeaLoopAndTotalledAcrossThem(t *testing.T) {
	h := newScanHome(t)
	push := asst("m1", opus, "2026-01-01T00:00:05Z", usage(1, 1, 1, 1), bashOf("b1", "cd x && git push"), bashOf("b2", "git push origin x"))
	h.session("p", "with", app(1), ago(day), loadedIdeaLoop("0.2.0-beta.15"), push)
	h.session("p", "without", app(2), ago(day), push)
	res := h.scan(ScanOptions{Since: "7d"})
	if !reflect.DeepEqual(res.Bypass, map[string]int{"git push": 2}) {
		t.Fatalf("%v", res.Bypass)
	}
}

func TestEverySessionCarriesNullOutcomeAndInterventionAndTheTopLevelHasTheContractedKeys(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s", app(1), ago(day), replies(2)...)
	b, err := json.Marshal(h.scan(ScanOptions{Since: "7d"}))
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range top {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if want := []string{"bypass", "dyna", "groups", "references", "sessions", "skipped", "window"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("top-level keys = %v", keys)
	}
	var sessions []map[string]any
	if err := json.Unmarshal(top["sessions"], &sessions); err != nil || len(sessions) != 1 {
		t.Fatal(err, string(top["sessions"]))
	}
	for _, k := range []string{"outcome", "intervention"} {
		if v, in := sessions[0][k]; !in || v != nil {
			t.Errorf("%s = %v (in: %v), want null", k, v, in)
		}
	}
	// The fields `read` gives are all there, flat.
	for _, k := range []string{"session_id", "project", "issue", "plugin_version", "turns", "tokens", "context", "dyna", "bypass", "skills", "references"} {
		if _, in := sessions[0][k]; !in {
			t.Errorf("no %q in a session", k)
		}
	}
	var groups []map[string]any
	if err := json.Unmarshal(top["groups"], &groups); err != nil || len(groups) != 1 {
		t.Fatal(err)
	}
	for _, k := range []string{"project", "plugin_version", "all", "done"} {
		if _, in := groups[0][k]; !in {
			t.Errorf("no %q in a group", k)
		}
	}
}

func TestTheNumbersAreWrittenTheWayTheSummaryShowsThem(t *testing.T) {
	for ms, want := range map[float64]string{0: "0s", 45_000: "45s", 12 * 60_000: "12m", 59 * 60_000: "59m", 65 * 60_000: "1h05m", 120 * 60_000: "2h00m"} {
		if got := clock(ms); got != want {
			t.Errorf("clock(%v) = %s, want %s", ms, got, want)
		}
	}
	for n, want := range map[float64]string{0: "0", 980: "980", 148_230: "148k", 2_300_000: "2.3M"} {
		if got := size(n); got != want {
			t.Errorf("size(%v) = %s, want %s", n, got, want)
		}
	}
	if got := table([][]string{{"项目", "x"}, {"ab", "y"}}); got != "项目  x\nab    y\n" {
		t.Fatalf("%q", got)
	}
}

func TestTheSummaryHasEveryColumnAndTheThreeSectionsAndTheCommandsThatFailMostLeadTheirSection(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s", app(1), ago(day), loadedIdeaLoop("0.2.0-beta.15"),
		asst("m1", opus, "2026-01-01T00:00:05Z", usage(10, 100, 0, 5), bashOf("b1", "git push")))
	writeCallLog(t, h, "2026-12", callOf("s", "issues set", 1), callOf("s", "issues set", 1), callOf("s", "pr view", 1), callOf("s", "pr view", 0), callOf("s", "pr view", 0))
	out := h.scan(ScanOptions{Since: "7d"}).Summary(false)
	for _, want := range []string{"窗口 ", "会话 1 个", "项目", "idea-loop 版本", "会话数（全部 / done）", "轮数", "人的消息", "AI 干活时间", "上下文均值", "token", "费用",
		"工具报错率", "dyna 报错", "绕路", "压缩占比", "纠正轮", "决策轮",
		"dyna 报错最多的子命令", "绕路最多的对照表行", "零读取的 reference", "git push：1 次", "跳过 0 份"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if a, b := strings.Index(out, "issues set：调用 2，报错 2"), strings.Index(out, "pr view：调用 3，报错 1"); a < 0 || b < 0 || a > b {
		t.Fatalf("most errors first:\n%s", out)
	}
	if !strings.Contains(out, "记录 3") { // 2 + 1 failed runs of the session, from the call log
		t.Fatalf("the dyna errors say where they come from:\n%s", out)
	}
	if strings.Contains(out, "--refs") {
		t.Fatal(out)
	}
}
