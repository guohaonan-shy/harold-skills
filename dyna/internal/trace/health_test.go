package trace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/dreaming"
)

// The seam is the command line `dyna trace health`, run on a made-up HOME (session logs, call log, plugin cache, a
// registered clone, evolve/runs.jsonl) at the fixed clock scanNow; the tests read its --json and the snapshot file.

type healthOut struct {
	Date      string `json:"date"`
	Window7d  Window `json:"window_7d"`
	Window30d Window `json:"window_30d"`
	Projects  []struct {
		Project         string `json:"project"`
		N               int    `json:"n"`
		CompactionShare Rate   `json:"compaction_share"`
	} `json:"projects"`
	ZeroReadRefs []struct {
		Path       string  `json:"path"`
		FirstAdded *string `json:"first_added"`
	} `json:"zero_read_refs"`
	DynaAlerts []struct {
		Command string `json:"command"`
		Calls   int    `json:"calls"`
		Errors  int    `json:"errors"`
	} `json:"dyna_alerts"`
	BypassAlerts []struct {
		Key            string   `json:"key"`
		Count          int      `json:"count"`
		Sessions       int      `json:"sessions"`
		PluginVersions []string `json:"plugin_versions"`
	} `json:"bypass_alerts"`
	TrendAlerts []struct {
		Project string `json:"project"`
		Metric  string `json:"metric"`
		N       int    `json:"n"`
	} `json:"trend_alerts"`
	EvolveReminder struct {
		Model     string  `json:"model"`
		LastModel *string `json:"last_model"`
		Needed    bool    `json:"needed"`
	} `json:"evolve_reminder"`
	ProposalRows []string `json:"proposal_rows"`
	ShouldPush   bool     `json:"should_push"`
}

func (h scanHome) health(args ...string) (string, error) {
	h.t.Helper()
	var out bytes.Buffer
	d := h.deps()
	d.Stdout = &out
	cmd := Command(d)
	cmd.SetArgs(append([]string{"health"}, args...))
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	err := cmd.Execute()
	return out.String(), err
}

func (h scanHome) healthJSON(args ...string) (healthOut, string) {
	h.t.Helper()
	raw, err := h.health(append([]string{"--json", "--no-github"}, args...)...)
	if err != nil {
		h.t.Fatal(err)
	}
	var got healthOut
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		h.t.Fatal(err, raw)
	}
	return got, raw
}

// rowsWith is the proposal rows whose 建议处置 cell is d.
func rowsWith(rows []string, d string) []string {
	var out []string
	for _, r := range rows {
		cells := strings.Split(strings.Trim(r, "| "), " | ")
		if len(cells) == 5 && cells[3] == d {
			out = append(out, r)
		}
	}
	return out
}

// mustPassSubmit checks that the rows, under a 健康度 heading, are a table `dreaming table submit` accepts.
func mustPassSubmit(t *testing.T, rows []string) {
	t.Helper()
	md := "# 提议表 2026-12-07\n\n## 健康度\n\n| 对象 | 发现 | 证据 | 建议处置 | 选项 |\n|---|---|---|---|---|\n" + strings.Join(rows, "\n") + "\n"
	if r := dreaming.Check(md); !r.Valid {
		t.Fatalf("%v\n%s", r.Errors, md)
	}
}

// ideaLoopSession is a session of idea-loop 0.2.0-beta.15 in cwd that took agentMin minutes of the model's work and
// cost costUSD (input tokens of claude-opus-4-6, $5 a million).
func (h scanHome) ideaLoopSession(id, cwd string, mod time.Time, agentMin int, costUSD float64) {
	h.t.Helper()
	h.ideaLoopSessionWithStart(id, cwd, mod.Add(-time.Duration(agentMin)*time.Minute), mod, agentMin, costUSD, 0)
}

func callAt(session, cwd, command string, exit int) string {
	return fmt.Sprintf(`{"ts":"2026-12-06T10:00:00Z","session_id":%q,"cwd":%q,"command":%q,"exit":%d,"ms":5}`, session, cwd, command, exit)
}

func TestHealthAlertsOnlyADenoisedFailingCommandThatIsNotACheckAndProposesAnIssue(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s1", app(1), ago(day))
	var lines []string
	for i := 0; i < 100; i++ {
		lines = append(lines, callAt("s1", "/var/folders/q1/abc/T/sbx-1", "home where", 1))
	}
	for i := 0; i < 15; i++ {
		lines = append(lines, callAt("s1", app(1), "issues set", map[bool]int{true: 1}[i < 4]))
		lines = append(lines, callAt("s1", app(1), "spec skill-lint", map[bool]int{true: 1}[i < 6]))
	}
	writeCallLog(t, h, "2026-12", lines...)

	got, _ := h.healthJSON()
	if len(got.DynaAlerts) != 1 || got.DynaAlerts[0].Command != "issues set" || got.DynaAlerts[0].Calls != 15 || got.DynaAlerts[0].Errors != 4 {
		t.Fatalf("dyna_alerts = %+v", got.DynaAlerts)
	}
	rows := rowsWith(got.ProposalRows, "开 issue：健康度")
	if len(rows) != 1 || !strings.Contains(rows[0], "issues set") {
		t.Fatalf("rows = %q", got.ProposalRows)
	}
	mustPassSubmit(t, got.ProposalRows)
	if got.ShouldPush {
		t.Fatal("a dyna alert alone does not push")
	}
}

func TestHealthCountsOnlyTheDynaCallsMadeInsideTheWeekEvenOfASessionStillActiveInIt(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s1", app(1), ago(day))
	call := func(ts, command string, exit int) string {
		return fmt.Sprintf(`{"ts":%q,"session_id":"s1","cwd":%q,"command":%q,"exit":%d,"ms":5}`, ts, app(1), command, exit)
	}
	const before, inside = "2026-11-29T23:49:00+08:00", "2026-12-06T10:00:00Z"
	var lastMonth, thisMonth []string
	for i := 0; i < 86; i++ {
		lastMonth = append(lastMonth, call(before, "trace read", map[bool]int{true: 1}[i < 40]))
	}
	for i := 0; i < 109; i++ {
		thisMonth = append(thisMonth, call(inside, "trace read", 0))
	}
	for i := 0; i < 100; i++ {
		lastMonth = append(lastMonth, call(before, "issues set", 0))
	}
	for i := 0; i < 12; i++ {
		thisMonth = append(thisMonth, call(inside, "issues set", map[bool]int{true: 1}[i < 3]))
	}
	writeCallLog(t, h, "2026-11", lastMonth...)
	writeCallLog(t, h, "2026-12", thisMonth...)

	got, _ := h.healthJSON()
	if len(got.DynaAlerts) != 1 || got.DynaAlerts[0].Command != "issues set" || got.DynaAlerts[0].Calls != 12 || got.DynaAlerts[0].Errors != 3 {
		t.Fatalf("dyna_alerts = %+v, want only issues set at 12 calls, 3 errors", got.DynaAlerts)
	}
}

func TestHealthCountsOnlyBypassCallsInsideTheWeekWhileScanKeepsAll(t *testing.T) {
	h := newScanHome(t)
	oldTS := ago(10 * day).Format(time.RFC3339)
	newTS := ago(2 * day).Format(time.RFC3339)

	makeBlocks := func(prefix string, n int) []any {
		blocks := make([]any, 0, n)
		for i := 0; i < n; i++ {
			blocks = append(blocks, bash(fmt.Sprintf("%s-%d", prefix, i), "gh pr view 42"))
		}
		return blocks
	}

	path := h.session("p", "s-main", app(1), ago(day),
		loadedIdeaLoop("0.2.0-beta.44"),
		asst("m-old", opus, oldTS, usage(1, 1, 1, 1), makeBlocks("old", 15)...),
		asst("m-new", opus, newTS, usage(1, 1, 1, 1), makeBlocks("new", 2)...),
	)
	subOld := asst("sa-old", opus, oldTS, usage(1, 1, 1, 1), makeBlocks("so", 10)...)
	subOld["isSidechain"] = true
	subOld["sessionId"] = "s-main"
	subNew := asst("sa-new", opus, newTS, usage(1, 1, 1, 1), makeBlocks("sn", 1)...)
	subNew["isSidechain"] = true
	subNew["sessionId"] = "s-main"
	write(t, filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents", "agent-a.jsonl"), subOld, subNew)

	// Without idea-loop, even 25 recent bypasses do not count.
	h.session("p", "s-plain", app(2), ago(day),
		asst("p-new", opus, newTS, usage(1, 1, 1, 1), makeBlocks("pl", 25)...),
	)

	got, _ := h.healthJSON()
	if len(got.BypassAlerts) != 0 {
		t.Fatalf("bypass_alerts = %+v, want empty (only 3 recent calls in idea-loop session)", got.BypassAlerts)
	}
	res := h.scan(ScanOptions{Since: "7d", NoGitHub: true})
	if res.Bypass["gh pr view"] != 28 {
		t.Fatalf("scan bypass = %v, want gh pr view=28", res.Bypass)
	}

	// Subagent calls inside the week combine with main session calls inside the week.
	subMore := asst("sa-more", opus, newTS, usage(1, 1, 1, 1), makeBlocks("sm", 17)...)
	subMore["isSidechain"] = true
	subMore["sessionId"] = "s-main"
	write(t, filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents", "agent-b.jsonl"), subMore)

	got, _ = h.healthJSON()
	if len(got.BypassAlerts) != 1 || got.BypassAlerts[0].Key != "gh pr view" || got.BypassAlerts[0].Count != 20 {
		t.Fatalf("bypass_alerts = %+v, want gh pr view at 20 (not 45)", got.BypassAlerts)
	}
	if got.BypassAlerts[0].Sessions != 1 || strings.Join(got.BypassAlerts[0].PluginVersions, ",") != "0.2.0-beta.44" {
		t.Fatalf("bypass_alerts attribution = %+v, want sessions=1 plugin_versions=[0.2.0-beta.44]", got.BypassAlerts[0])
	}
	summary, err := h.health("--no-github")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "  gh pr view：20 次（1 个会话，0.2.0-beta.44），该用 dyna pr view\n") {
		t.Fatalf("summary single-version bypass line = %q", summary)
	}
	rows := rowsWith(got.ProposalRows, "开 issue：健康度")
	if len(rows) != 1 || !strings.Contains(rows[0], "7 天加载 idea-loop 的会话里 20 次（1 个会话，0.2.0-beta.44），到了红线 20 次") {
		t.Fatalf("proposal rows = %q", got.ProposalRows)
	}
	mustPassSubmit(t, got.ProposalRows)
}

func TestHealthBypassAlertsIncludeSessionsAndSortedVersionRange(t *testing.T) {
	h := newScanHome(t)
	oldTS := ago(10 * day).Format(time.RFC3339)
	newTS := ago(2 * day).Format(time.RFC3339)
	makeBlocks := func(prefix string, n int) []any {
		blocks := make([]any, 0, n)
		for i := 0; i < n; i++ {
			blocks = append(blocks, bash(fmt.Sprintf("%s-%d", prefix, i), "gh pr view 42"))
		}
		return blocks
	}
	h.session("p", "s1", app(1), ago(day),
		loadedIdeaLoop("0.2.0-beta.55"),
		asst("m1", opus, newTS, usage(1, 1, 1, 1), makeBlocks("s1", 7)...),
	)
	h.session("p", "s2", app(2), ago(day),
		loadedIdeaLoop("0.2.0-beta.3"),
		asst("m2", opus, newTS, usage(1, 1, 1, 1), makeBlocks("s2", 5)...),
	)
	h.session("p", "s3", app(3), ago(day),
		loadedIdeaLoop("0.2.0-beta.57"),
		asst("m3", opus, newTS, usage(1, 1, 1, 1), makeBlocks("s3", 8)...),
	)
	// Session with only out-of-window bypass hits must not affect sessions or plugin_versions.
	h.session("p", "s-old", app(4), ago(day),
		loadedIdeaLoop("0.2.0-beta.1"),
		asst("m4", opus, oldTS, usage(1, 1, 1, 1), makeBlocks("so", 10)...),
	)

	got, _ := h.healthJSON()
	if len(got.BypassAlerts) != 1 {
		t.Fatalf("bypass_alerts = %+v, want 1 alert", got.BypassAlerts)
	}
	a := got.BypassAlerts[0]
	if a.Key != "gh pr view" || a.Count != 20 || a.Sessions != 3 {
		t.Fatalf("bypass alert = %+v, want gh pr view count=20 sessions=3", a)
	}
	wantVersions := "0.2.0-beta.3,0.2.0-beta.55,0.2.0-beta.57"
	if strings.Join(a.PluginVersions, ",") != wantVersions {
		t.Fatalf("plugin_versions = %v, want %s", a.PluginVersions, wantVersions)
	}
	wantSummary := "  gh pr view：20 次（3 个会话，0.2.0-beta.3 ~ 0.2.0-beta.57），该用 dyna "
	summary, err := h.health("--no-github")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, wantSummary) {
		t.Fatalf("summary missing %q:\n%s", wantSummary, summary)
	}
	wantRow := "7 天加载 idea-loop 的会话里 20 次（3 个会话，0.2.0-beta.3 ~ 0.2.0-beta.57），到了红线 20 次"
	rows := rowsWith(got.ProposalRows, "开 issue：健康度")
	if len(rows) != 1 || !strings.Contains(rows[0], wantRow) {
		t.Fatalf("proposal rows = %q, want %q", got.ProposalRows, wantRow)
	}
	mustPassSubmit(t, got.ProposalRows)

	snap := filepath.Join(h.root, "records", "health-weekly.jsonl")
	h.healthJSON("--snapshot", snap, "--write")
	b, err := os.ReadFile(snap)
	if err != nil {
		t.Fatal(err)
	}
	var line struct {
		Alerts struct {
			Bypass []string `json:"bypass"`
		} `json:"alerts"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(b), &line); err != nil {
		t.Fatal(err, string(b))
	}
	if strings.Join(line.Alerts.Bypass, ",") != "gh pr view" {
		t.Fatalf("snapshot alerts.bypass = %v, want [gh pr view]", line.Alerts.Bypass)
	}
}

func TestBypassAlertsWithoutVersionsSerializesEmptySliceAndSortsNonSemverLast(t *testing.T) {
	since := ago(7 * day)
	week := []ScanSession{
		{Session: Session{SessionID: "no-ver-1", Bypass: map[string]int{"gh pr view": 10}}},
		{Session: Session{SessionID: "no-ver-2", Bypass: map[string]int{"gh pr view": 10}}},
		{Session: Session{SessionID: "old-only", PluginVersion: ptr("0.2.0-beta.1"), bypassLog: []bypassHit{{at: ago(10 * day), key: "gh pr view"}}}},
	}
	got := bypassAlerts(week, since)
	if len(got) != 1 || got[0].Count != 20 || got[0].Sessions != 2 {
		t.Fatalf("bypassAlerts = %+v, want count=20 sessions=2", got)
	}
	if got[0].PluginVersions == nil || len(got[0].PluginVersions) != 0 {
		t.Fatalf("plugin_versions = %#v, want empty non-nil slice", got[0].PluginVersions)
	}
	raw, err := json.Marshal(got[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"plugin_versions":[]`) {
		t.Fatalf("json = %s, want \"plugin_versions\":[]", raw)
	}
	h := Health{BypassAlerts: got}
	if !strings.Contains(h.Summary(), "  gh pr view：20 次（2 个会话），该用 dyna ") {
		t.Fatalf("summary = %q", h.Summary())
	}
	rows := proposalRows(h)
	if len(rows) != 1 || !strings.Contains(rows[0], "7 天加载 idea-loop 的会话里 20 次（2 个会话），到了红线 20 次") {
		t.Fatalf("proposal rows = %q", rows)
	}

	// Duplicate SessionIDs deduplicate to 1 session; non-standard version strings sort lexicographically after semver.
	mixed := []ScanSession{
		{Session: Session{SessionID: "dup", PluginVersion: ptr("dev-z"), Bypass: map[string]int{"gh issue view": 5}}},
		{Session: Session{SessionID: "dup", PluginVersion: ptr("0.2.0-beta.55"), Bypass: map[string]int{"gh issue view": 5}}},
		{Session: Session{SessionID: "s-a", PluginVersion: ptr("dev-a"), Bypass: map[string]int{"gh issue view": 5}}},
		{Session: Session{SessionID: "s-b", PluginVersion: ptr("0.2.0-beta.9"), Bypass: map[string]int{"gh issue view": 5}}},
	}
	gotMixed := bypassAlerts(mixed, since)
	if len(gotMixed) != 1 || gotMixed[0].Sessions != 3 {
		t.Fatalf("mixed bypassAlerts = %+v, want sessions=3", gotMixed)
	}
	wantMixed := "0.2.0-beta.9,0.2.0-beta.55,dev-a,dev-z"
	if strings.Join(gotMixed[0].PluginVersions, ",") != wantMixed {
		t.Fatalf("mixed plugin_versions = %v, want %s", gotMixed[0].PluginVersions, wantMixed)
	}

	// Defensive omission when attribution summary is empty.
	emptyAttr := Health{BypassAlerts: []BypassAlert{{Key: "gh pr view", Count: 20, Dyna: []string{"pr view"}}}}
	if !strings.Contains(emptyAttr.Summary(), "  gh pr view：20 次，该用 dyna pr view\n") {
		t.Fatalf("empty attribution summary = %q", emptyAttr.Summary())
	}
	if rows := proposalRows(emptyAttr); len(rows) != 1 || !strings.Contains(rows[0], "7 天加载 idea-loop 的会话里 20 次，到了红线 20 次") {
		t.Fatalf("empty attribution proposal rows = %q", rows)
	}
}

func TestBypassAlertsKeepsZeroTimestampHitsAndFallsBackToSessionBypassSummary(t *testing.T) {
	since := ago(7 * day)
	week := []ScanSession{
		{
			Session: Session{
				PluginVersion: ptr("0.2.0-beta.44"),
				Bypass:        map[string]int{"gh pr view": 25},
			},
		},
		{
			Session: Session{
				PluginVersion: ptr("0.2.0-beta.44"),
				Bypass:        map[string]int{"gh issue view": 20},
				bypassLog: []bypassHit{
					{at: time.Time{}, key: "gh issue view"},
					{at: ago(10 * day), key: "gh issue view"},
				},
			},
		},
	}
	got := bypassAlerts(week, since)
	if len(got) != 1 || got[0].Key != "gh pr view" || got[0].Count != 25 {
		t.Fatalf("bypassAlerts = %+v, want only gh pr view=25", got)
	}

	// Zero-timestamp entries inside bypassLog are still counted and can cross the threshold.
	zeroWeek := []ScanSession{{
		Session: Session{
			PluginVersion: ptr("0.2.0-beta.44"),
			Bypass:        map[string]int{"gh issue view": 25},
			bypassLog:     make([]bypassHit, 25),
		},
	}}
	for i := range zeroWeek[0].bypassLog {
		if i < 20 {
			zeroWeek[0].bypassLog[i] = bypassHit{at: time.Time{}, key: "gh issue view"}
		} else {
			zeroWeek[0].bypassLog[i] = bypassHit{at: ago(10 * day), key: "gh issue view"}
		}
	}
	got = bypassAlerts(zeroWeek, since)
	if len(got) != 1 || got[0].Key != "gh issue view" || got[0].Count != 20 {
		t.Fatalf("zero-timestamp bypassAlerts = %+v, want gh issue view=20", got)
	}
}

func ptr[T any](v T) *T { return &v }

func TestHealthFlagsARegisteredProjectsTrendOnlyWithTenSessionsAndThenPushes(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects(
		"proj-a（应用）: ~/projects/proj-a. Clone from https://github.com/o/proj-a.git if missing.",
		"proj-b（应用）: ~/projects/proj-b. Clone from https://github.com/o/proj-b.git if missing.",
	)
	for i := 0; i < 12; i++ {
		h.ideaLoopSession(fmt.Sprintf("a%d", i), fmt.Sprintf("/Users/h/orca/workspaces/proj-a/%d-x", i+1), ago(day), 80, 14)
	}
	for i := 0; i < 5; i++ {
		h.ideaLoopSession(fmt.Sprintf("b%d", i), fmt.Sprintf("/Users/h/orca/workspaces/proj-b/%d-x", i+1), ago(day), 90, 20)
	}
	// an unregistered project far over every line is no project of the health check
	for i := 0; i < 12; i++ {
		h.ideaLoopSession(fmt.Sprintf("c%d", i), app(i+1), ago(day), 200, 50)
	}
	// evolve already ran on the main model, so only the trend can push
	h.evolveRuns(`{"date":"2026-12-01","model":"claude-opus-4-6","pluginVersion":"0.2.0-beta.9","cases":[]}`)

	got, _ := h.healthJSON()
	flagged := map[string]bool{}
	for _, a := range got.TrendAlerts {
		if a.Project != "proj-a" || a.N != 12 {
			t.Fatalf("trend_alerts = %+v", got.TrendAlerts)
		}
		flagged[a.Metric] = true
	}
	if !flagged["cost_usd"] || !flagged["agent_ms"] || len(flagged) != 2 {
		t.Fatalf("trend_alerts = %+v", got.TrendAlerts)
	}
	if !got.ShouldPush {
		t.Fatal("a trend alert pushes")
	}
	if len(got.Projects) != 2 || got.Projects[0].Project != "proj-a" || got.Projects[1].Project != "proj-b" || got.Projects[1].N != 5 {
		t.Fatalf("projects = %+v", got.Projects)
	}
	rows := rowsWith(got.ProposalRows, "开 issue：健康度")
	if len(rows) != 2 {
		t.Fatalf("rows = %q", got.ProposalRows)
	}
	objects := map[string]bool{}
	for _, r := range rows {
		objects[strings.Split(strings.Trim(r, "| "), " | ")[0]] = true
	}
	// a space between Chinese and a Latin word, none between two Chinese words
	if !objects["项目 proj-a 的 AI 干活时间（中位数）"] || !objects["项目 proj-a 的单会话费用（中位数）"] {
		t.Fatalf("objects = %v", objects)
	}
	mustPassSubmit(t, got.ProposalRows)
}

// The health check of dreaming opens one issue per kind of 开 issue row and tells the kind by how the 对象 cell
// begins, so each prefix the command writes is one the reference names.
func TestHealthIssueRowKindsAreTheOnesTheDreamingReferenceGroupsBy(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s1", app(1), ago(day))
	h.registerProjects("proj-a（应用）: ~/projects/proj-a. Clone from https://github.com/o/proj-a.git if missing.")
	var lines []string
	for i := 0; i < 15; i++ {
		lines = append(lines, callAt("s1", app(1), "issues set", map[bool]int{true: 1}[i < 4]))
	}
	writeCallLog(t, h, "2026-12", lines...)
	for i := 0; i < 12; i++ {
		h.ideaLoopSession(fmt.Sprintf("a%d", i), fmt.Sprintf("/Users/h/orca/workspaces/proj-a/%d-x", i+1), ago(day), 80, 14)
	}
	got, _ := h.healthJSON()

	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "idea-loop", "skills", "productivity", "dreaming", "references", "health-check.md"))
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, r := range rowsWith(got.ProposalRows, "开 issue：健康度") {
		object := strings.Split(strings.Trim(r, "| "), " | ")[0]
		prefix := ""
		for _, p := range []string{"dyna 子命令 ", "手写 ", "项目 "} {
			if strings.HasPrefix(object, p) {
				prefix = p
			}
		}
		if prefix == "" {
			t.Fatalf("对象 %q begins with no kind the reference names", object)
		}
		kinds[prefix] = true
		if !strings.Contains(string(doc), "| `"+strings.TrimSpace(prefix)+"` |") {
			t.Fatalf("health-check.md has no kind row for 对象 beginning %q", prefix)
		}
	}
	if !kinds["dyna 子命令 "] || !kinds["项目 "] {
		t.Fatalf("kinds = %v, rows = %q", kinds, got.ProposalRows)
	}
}

// gitAt runs git in dir with the author and committer date at `at`.
func gitAt(t *testing.T, dir string, at time.Time, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	stamp := at.Format(time.RFC3339)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}

const refVersion = "0.2.0-beta.15"

func (h scanHome) pluginRef(name string) string {
	h.t.Helper()
	p := filepath.Join(h.root, ".claude", "plugins", "cache", "m", "idea-loop", refVersion, "skills", "x", "references", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("# x\n"), 0o644); err != nil {
		h.t.Fatal(err)
	}
	return p
}

func readIn(id, path string) rec {
	return asst(id, opus, "2026-01-01T00:00:05Z", usage(1, 1, 1, 1), readOf(path))
}

func TestHealthNominatesOnlyAnOldReferenceNobodyReadInThirtyDays(t *testing.T) {
	h := newScanHome(t)
	a := h.pluginRef("a.md")
	h.pluginRef("b.md")
	h.pluginRef("c.md")
	// A is read twice, both outside the 7-day window but inside the 30-day one.
	h.session("p", "r1", app(1), ago(20*day), readIn("m1", a))
	h.session("p", "r2", app(2), ago(25*day), readIn("m2", a))

	clone := filepath.Join(h.root, "projects", "plugins")
	refs := filepath.Join(clone, "idea-loop", "skills", "x", "references")
	if err := os.MkdirAll(refs, 0o755); err != nil {
		t.Fatal(err)
	}
	gitAt(t, clone, ago(45*day), "init", "-q")
	for _, f := range []string{"a.md", "b.md"} {
		// distinct text each: `git log --follow` takes a file with the same text as an older one for a copy of it
		if err := os.WriteFile(filepath.Join(refs, f), []byte("# "+f+"\n\nreference text of "+f+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitAt(t, clone, ago(45*day), "add", ".")
	gitAt(t, clone, ago(45*day), "commit", "-q", "-m", "old")
	if err := os.WriteFile(filepath.Join(refs, "c.md"), []byte("# c.md\n\nnothing like the others, a new file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitAt(t, clone, ago(10*day), "add", ".")
	gitAt(t, clone, ago(10*day), "commit", "-q", "-m", "new")
	h.registerProjects("plugins（插件）: ~/projects/plugins. Clone from https://github.com/o/plugins.git if missing.")

	got, _ := h.healthJSON()
	if len(got.ZeroReadRefs) != 1 || got.ZeroReadRefs[0].Path != "skills/x/references/b.md" || got.ZeroReadRefs[0].FirstAdded == nil {
		t.Fatalf("zero_read_refs = %+v", got.ZeroReadRefs)
	}
	rows := rowsWith(got.ProposalRows, "提名消融")
	if len(rows) != 1 || !strings.Contains(rows[0], "skills/x/references/b.md") || strings.Contains(rows[0], "c.md") {
		t.Fatalf("rows = %q", got.ProposalRows)
	}
	mustPassSubmit(t, got.ProposalRows)
}

func TestHealthWithoutAClonePutsEveryUnreadReferenceInAndSaysItsAgeIsUnknown(t *testing.T) {
	h := newScanHome(t)
	h.pluginRef("b.md")
	got, raw := h.healthJSON()
	if len(got.ZeroReadRefs) != 1 || got.ZeroReadRefs[0].FirstAdded != nil {
		t.Fatalf("zero_read_refs = %s", raw)
	}
	summary, err := h.health("--no-github")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "找不到插件仓库的本地 clone") {
		t.Fatal(summary)
	}
}

func (h scanHome) evolveRuns(lines ...string) {
	h.t.Helper()
	p := filepath.Join(h.root, ".idea-loop", "evolve", "runs.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func TestHealthRemindsOfAnEvolveRunWhenTheMainModelChangedAndPushes(t *testing.T) {
	h := newScanHome(t)
	for i := 0; i < 3; i++ {
		h.ideaLoopSession(fmt.Sprintf("s%d", i), app(i+1), ago(day), 10, 1)
	}
	// a session that never loaded idea-loop does not vote for the main model
	h.session("p", "plain", app(9), ago(day), asst("x", "claude-sonnet-4-6", "2026-01-01T00:00:05Z", usage(1, 1, 1, 1)))
	h.evolveRuns(`{"date":"2026-10-01","model":"claude-opus-4-6","pluginVersion":"0.2.0-beta.1","cases":[]}`,
		`{"date":"2026-11-01","model":"claude-opus-4-5","pluginVersion":"0.2.0-beta.9","cases":[]}`)

	got, _ := h.healthJSON()
	r := got.EvolveReminder
	if r.Model != "claude-opus-4-6" || r.LastModel == nil || *r.LastModel != "claude-opus-4-5" || !r.Needed || !got.ShouldPush {
		t.Fatalf("evolve_reminder = %+v, should_push = %v", r, got.ShouldPush)
	}
	if rows := rowsWith(got.ProposalRows, "提醒换代"); len(rows) != 1 {
		t.Fatalf("rows = %q", got.ProposalRows)
	}
	if s, err := h.health("--no-github"); err != nil || !strings.Contains(s, "新模型平替选型走 /idea-loop:model-bench，主力底线模型整体换代走 /idea-loop:evolve") {
		t.Fatalf("summary = %q, err = %v", s, err)
	}
	mustPassSubmit(t, got.ProposalRows)

	h.evolveRuns(`{"date":"2026-12-01","model":"claude-opus-4-6","pluginVersion":"0.2.0-beta.9","cases":[]}`)
	got, _ = h.healthJSON()
	if got.EvolveReminder.Needed || got.ShouldPush || len(rowsWith(got.ProposalRows, "提醒换代")) != 0 {
		t.Fatalf("same model: %+v", got)
	}
}

func TestHealthRemindsWhenEvolveNeverRanButNotWhenThereIsNoMainModel(t *testing.T) {
	h := newScanHome(t)
	got, _ := h.healthJSON()
	if got.EvolveReminder.Needed || got.ShouldPush {
		t.Fatalf("no sessions: %+v", got.EvolveReminder)
	}
	h.ideaLoopSession("s1", app(1), ago(day), 10, 1)
	got, _ = h.healthJSON()
	if !got.EvolveReminder.Needed || got.EvolveReminder.LastModel != nil || !got.ShouldPush {
		t.Fatalf("never ran: %+v", got.EvolveReminder)
	}
	if s, err := h.health("--no-github"); err != nil || !strings.Contains(s, "新模型平替选型走 /idea-loop:model-bench，主力底线模型整体换代走 /idea-loop:evolve") {
		t.Fatalf("summary = %q, err = %v", s, err)
	}
}

func TestHealthWritesOneSnapshotLinePerDayWithNoSessionTextAndNothingWithoutWrite(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects("proj-a（应用）: ~/projects/proj-a. Clone from https://github.com/o/proj-a.git if missing.")
	h.ideaLoopSession("a1", "/Users/h/orca/workspaces/proj-a/1-x", ago(day), 10, 1)
	snap := filepath.Join(h.root, "records", "health-weekly.jsonl")
	if err := os.MkdirAll(filepath.Dir(snap), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snap, []byte(`{"date":"2026-11-30","main_model":"claude-opus-4-5"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h.healthJSON("--snapshot", snap)
	if b, _ := os.ReadFile(snap); strings.Count(string(b), "\n") != 1 {
		t.Fatalf("without --write the snapshot changed:\n%s", b)
	}
	h.healthJSON("--snapshot", snap, "--write")
	h.healthJSON("--snapshot", snap, "--write")
	b, err := os.ReadFile(snap)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], `{"date":"2026-11-30"`) {
		t.Fatalf("snapshot:\n%s", b)
	}
	var today map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &today); err != nil {
		t.Fatal(err)
	}
	if today["date"] != "2026-12-07" || today["main_model"] != "claude-opus-4-6" {
		t.Fatalf("today = %v", today)
	}
	for _, k := range []string{"window_7d", "window_30d", "projects", "zero_read_refs", "alerts"} {
		if _, ok := today[k]; !ok {
			t.Errorf("no %q in %v", k, today)
		}
	}
	if strings.Contains(lines[1], "opening prompt") || strings.Contains(lines[1], "Base directory") {
		t.Fatalf("session text in the snapshot: %s", lines[1])
	}
}

func TestHealthWriteWithoutASnapshotIsRefusedAndWritesNothing(t *testing.T) {
	h := newScanHome(t)
	if _, err := h.health("--write", "--no-github"); err == nil || !strings.Contains(err.Error(), "--snapshot") {
		t.Fatalf("err = %v", err)
	}
}

func TestHealthJSONHasExactlyTheContractedFields(t *testing.T) {
	h := newScanHome(t)
	_, raw := h.healthJSON()
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	want := []string{"date", "window_7d", "window_30d", "projects", "zero_read_refs", "dyna_alerts", "bypass_alerts", "trend_alerts", "evolve_reminder", "proposal_rows", "should_push"}
	for _, k := range want {
		if _, ok := got[k]; !ok {
			t.Errorf("no %q", k)
		}
	}
	if len(got) != len(want) {
		t.Errorf("keys = %v", got)
	}
	for _, k := range []string{"projects", "zero_read_refs", "dyna_alerts", "bypass_alerts", "trend_alerts", "proposal_rows"} {
		if _, ok := got[k].([]any); !ok {
			t.Errorf("%s = %v, want an array", k, got[k])
		}
	}
}

func TestHealthExemptsExpectedExitCodesInCallLogButAlertsOnRealFailures(t *testing.T) {
	h := newScanHome(t)
	h.session("p", "s1", app(1), ago(day))
	var lines []string
	for _, code := range []int{1, 1, 1, 1, 3, 3, 3, 4, 4, 4} {
		lines = append(lines, callAt("s1", app(1), "eval replay", code))
	}
	for i := 0; i < 10; i++ {
		lines = append(lines, callAt("s1", app(1), "eval route", 1))
	}
	for i := 0; i < 10; i++ {
		lines = append(lines, callAt("s1", app(1), "eval ablate", 4))
	}
	for i := 0; i < 10; i++ {
		lines = append(lines, callAt("s1", app(1), "pr body set", 2))
	}
	lines = append(lines, callAt("s1", app(1), "pr body set", 1))
	for i := 0; i < 10; i++ {
		lines = append(lines, callAt("s1", app(1), "pr candidates submit", 2))
	}
	writeCallLog(t, h, "2026-12", lines...)

	got, _ := h.healthJSON()
	if len(got.DynaAlerts) != 0 {
		t.Fatalf("expected no alerts when only exempted codes and <20%% real errors, got %+v", got.DynaAlerts)
	}

	lines = append(lines,
		callAt("s1", app(1), "pr body set", 1),
		callAt("s1", app(1), "pr body set", 1),
		callAt("s1", app(1), "eval replay", 2),
		callAt("s1", app(1), "eval replay", 5),
		callAt("s1", app(1), "eval replay", 2),
		callAt("s1", app(1), "eval route", 2),
		callAt("s1", app(1), "eval route", 5),
		callAt("s1", app(1), "eval route", 2),
		callAt("s1", app(1), "eval ablate", 1),
		callAt("s1", app(1), "eval ablate", 2),
		callAt("s1", app(1), "eval ablate", 5),
		callAt("s1", app(1), "pr candidates submit", 1),
		callAt("s1", app(1), "pr candidates submit", 1),
		callAt("s1", app(1), "pr candidates submit", 1),
	)
	writeCallLog(t, h, "2026-12", lines...)

	got, _ = h.healthJSON()
	want := map[string]bool{
		"pr body set":          true,
		"eval replay":          true,
		"eval route":           true,
		"eval ablate":          true,
		"pr candidates submit": true,
	}
	if len(got.DynaAlerts) != len(want) {
		t.Fatalf("dyna_alerts = %+v", got.DynaAlerts)
	}
	for _, a := range got.DynaAlerts {
		if !want[a.Command] || a.Calls != 13 || a.Errors != 3 {
			t.Fatalf("unexpected alert %+v (want calls=13 errors=3)", a)
		}
	}
}

func (h scanHome) ideaLoopSessionWithStart(id, cwd string, start, mod time.Time, agentMin int, costUSD float64, compactions int) {
	h.t.Helper()
	end := start.Add(time.Duration(agentMin) * time.Minute)
	recs := []rec{
		said(start.Format(time.RFC3339), "opening prompt"),
		func() rec {
			r := said(start.Add(time.Second).Format(time.RFC3339), "Base directory for this skill: /h/.claude/plugins/cache/harold-skills/idea-loop/0.2.0-beta.15/skills/engineering/implement")
			r["isMeta"] = true
			return r
		}(),
		asst(id+"-m", "claude-opus-4-6", end.Format(time.RFC3339), usage(int(costUSD*200_000), 0, 0, 1)),
	}
	for i := 0; i < compactions; i++ {
		recs = append(recs, base(rec{"type": "system", "subtype": "compact_boundary", "timestamp": end.Add(time.Duration(i+1) * time.Second).Format(time.RFC3339), "content": "Conversation compacted"}))
	}
	for _, r := range recs {
		r["sessionId"] = id
		r["cwd"] = cwd
	}
	path := filepath.Join(h.root, ".claude", "projects", "p", id+".jsonl")
	write(h.t, path, recs...)
	if err := os.Chtimes(path, mod, mod); err != nil {
		h.t.Fatal(err)
	}
}

func TestHealthExcludesCrossWeekSessionsFromProjectTrendsWhileKeepingTheirDynaErrors(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects("proj-a（应用）: ~/projects/proj-a. Clone from https://github.com/o/proj-a.git if missing.")
	for i := 0; i < 10; i++ {
		h.ideaLoopSessionWithStart(fmt.Sprintf("new-%d", i), fmt.Sprintf("/Users/h/orca/workspaces/proj-a/%d-new", i+1), ago(2*day), ago(day), 10, 2, 0)
	}
	for i := 0; i < 5; i++ {
		h.ideaLoopSessionWithStart(fmt.Sprintf("old-%d", i), fmt.Sprintf("/Users/h/orca/workspaces/proj-a/%d-old", 100+i), ago(14*day), ago(day), 120, 25, 1)
	}
	var lines []string
	for i := 0; i < 12; i++ {
		lines = append(lines, callAt("old-0", "/Users/h/orca/workspaces/proj-a/100-old", "issues set", map[bool]int{true: 1}[i < 4]))
	}
	writeCallLog(t, h, "2026-12", lines...)

	got, _ := h.healthJSON()
	if len(got.Projects) != 1 || got.Projects[0].Project != "proj-a" || got.Projects[0].N != 10 {
		t.Fatalf("projects = %+v, want proj-a with n=10", got.Projects)
	}
	if got.Projects[0].CompactionShare.Value == nil || *got.Projects[0].CompactionShare.Value != 0 {
		t.Fatalf("compaction_share = %+v, want 0", got.Projects[0].CompactionShare)
	}
	if len(got.TrendAlerts) != 0 {
		t.Fatalf("trend_alerts = %+v, want empty", got.TrendAlerts)
	}
	if len(got.DynaAlerts) != 1 || got.DynaAlerts[0].Command != "issues set" || got.DynaAlerts[0].Calls != 12 || got.DynaAlerts[0].Errors != 4 {
		t.Fatalf("dyna_alerts = %+v, want issues set calls=12 errors=4", got.DynaAlerts)
	}
}

func TestHealthIncludesSessionWithZeroStartTimeWhenModTimeIsInWindow(t *testing.T) {
	h := newScanHome(t)
	h.registerProjects("proj-a（应用）: ~/projects/proj-a. Clone from https://github.com/o/proj-a.git if missing.")
	load := rec{
		"type":      "user",
		"isMeta":    true,
		"sessionId": "no-ts",
		"cwd":       "/Users/h/orca/workspaces/proj-a/1-nots",
		"message":   rec{"role": "user", "content": "Base directory for this skill: /h/.claude/plugins/cache/harold-skills/idea-loop/0.2.0-beta.15/skills/engineering/implement"},
	}
	reply := rec{
		"type":      "assistant",
		"sessionId": "no-ts",
		"cwd":       "/Users/h/orca/workspaces/proj-a/1-nots",
		"message":   rec{"id": "m1", "role": "assistant", "model": opus, "usage": usage(10, 0, 0, 1), "content": []any{rec{"type": "text", "text": "ok"}}},
	}
	path := filepath.Join(h.root, ".claude", "projects", "p", "no-ts.jsonl")
	write(t, path, load, reply)
	if err := os.Chtimes(path, ago(day), ago(day)); err != nil {
		t.Fatal(err)
	}

	got, _ := h.healthJSON()
	if len(got.Projects) != 1 || got.Projects[0].Project != "proj-a" || got.Projects[0].N != 1 {
		t.Fatalf("projects = %+v, want proj-a with n=1", got.Projects)
	}
}

func TestHealthTranscriptFallbackUsesOnlyCheckCommandsWhitelist(t *testing.T) {
	h := newScanHome(t)
	var recs []rec
	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("b%d", i)
		recs = append(recs,
			asst(id, opus, "2026-12-06T10:00:00Z", usage(1, 0, 0, 1), bash(id+"-t", "dyna eval replay --case x")),
			toolResult("2026-12-06T10:00:01Z", id+"-t", "failed", true),
		)
	}
	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("c%d", i)
		recs = append(recs,
			asst(id, opus, "2026-12-06T10:01:00Z", usage(1, 0, 0, 1), bash(id+"-t", "dyna spec skill-lint --changed origin/main")),
			toolResult("2026-12-06T10:01:01Z", id+"-t", "lint failed", true),
		)
	}
	h.session("p", "transcript-only", app(1), ago(day), recs...)

	got, _ := h.healthJSON()
	if len(got.DynaAlerts) != 1 || got.DynaAlerts[0].Command != "eval replay" || got.DynaAlerts[0].Calls != 10 || got.DynaAlerts[0].Errors != 10 {
		t.Fatalf("transcript fallback dyna_alerts = %+v", got.DynaAlerts)
	}
}
