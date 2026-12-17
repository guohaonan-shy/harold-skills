package trace_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

// dynaAt runs dyna in memory with HOME at home.
func dynaAt(home string, args ...string) (stdout, stderr string, code int) {
	var out, errb bytes.Buffer
	code = app.Run(args, app.IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb, Env: func(k string) string {
		if k == "HOME" {
			return home
		}
		return ""
	}})
	return out.String(), errb.String(), code
}

// scanHome is a HOME with one session of the project "harold-skills" in it (its file was just written, so it is
// inside any window) and a plugin cache with two reference files.
func scanHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".claude", "projects", "p")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s1.jsonl"), []byte(opener+"\n"+reply+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.md", "b.md"} {
		p := filepath.Join(home, ".claude", "plugins", "cache", "harold-skills", "idea-loop", "0.2.0-beta.15", "skills", "x", "references", f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestScanJSONHasTheContractedTopLevelAndNullOutcomeAndIntervention(t *testing.T) {
	out, errs, code := dynaAt(scanHome(t), "trace", "scan", "--json")
	if code != 0 {
		t.Fatal(errs, code)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err, out)
	}
	for _, k := range []string{"window", "sessions", "groups", "references", "dyna", "bypass", "skipped"} {
		if _, ok := got[k]; !ok {
			t.Errorf("no %q", k)
		}
	}
	if len(got) != 7 {
		t.Errorf("keys = %v", got)
	}
	sessions := got["sessions"].([]any)
	if len(sessions) != 1 {
		t.Fatal(out)
	}
	s := sessions[0].(map[string]any)
	if s["project"] != "harold-skills" || s["issue"] != float64(610) || s["outcome"] != nil || s["intervention"] != nil {
		t.Fatal(s)
	}
	if len(got["references"].([]any)) != 2 {
		t.Fatal(got["references"])
	}
}

// A test run's call lines carry the session id of the session that ran the tests; their temporary working
// directory tells them apart, and they must not count as that session's calls.
func TestScanJSONLeavesOutCallLinesThatRanInATemporaryDirectory(t *testing.T) {
	home := scanHome(t)
	const work = "/Users/h/orca/workspaces/harold-skills/610-x"
	callTime := time.Now().Add(-time.Hour).Local()
	ts := callTime.Format(time.RFC3339)
	line := func(cwd, command string, exit int) string {
		b, _ := json.Marshal(map[string]any{"ts": ts, "session_id": "s1", "cwd": cwd, "command": command, "exit": exit, "ms": 5})
		return string(b)
	}
	var lines []string
	for i := 0; i < 100; i++ {
		lines = append(lines, line("/var/folders/q1/abc123/T/sbx-1", "home where", 1))
	}
	lines = append(lines,
		line("/tmp/dyna-runs/run-1/tmp/x", "home where", 1),
		line("/private/tmp/y", "home where", 1),
		line("/private/var/folders/q1/abc123/T/z", "home where", 1),
		line("/Users/h/sbx-42/repo", "home where", 1),
		line(work, "issues set", 1),
		line(work, "issues set", 0),
		line(work, "pr view", 0),
	)
	dir := filepath.Join(home, ".idea-loop", "log")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dyna-calls-"+callTime.Format("2006-01")+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errs, code := dynaAt(home, "trace", "scan", "--json", "--no-github")
	if code != 0 {
		t.Fatal(errs, code)
	}
	var got struct {
		Dyna map[string]map[string]int `json:"dyna"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err, out)
	}
	if _, in := got.Dyna["home where"]; in {
		t.Fatalf("the temporary directories' lines are left out: %v", got.Dyna)
	}
	if got.Dyna["issues set"]["calls"] != 2 || got.Dyna["issues set"]["errors"] != 1 || got.Dyna["pr view"]["calls"] != 1 {
		t.Fatalf("the session's own calls still count: %v", got.Dyna)
	}
}

// go test runs a package's tests in that package's directory, so the call lines that dyna's own Go tests wrote
// before DYNA_NO_CALL_LOG existed sit under dyna/internal/<package>; a session that cd'd into dyna/ still counts.
func TestScanJSONLeavesOutCallLinesThatRanInADynaGoPackageDirectory(t *testing.T) {
	home := scanHome(t)
	const work = "/Users/h/orca/workspaces/harold-skills/613-x"
	callTime := time.Now().Add(-time.Hour).Local()
	ts := callTime.Format(time.RFC3339)
	line := func(cwd, command string, exit int) string {
		b, _ := json.Marshal(map[string]any{"ts": ts, "session_id": "s1", "cwd": cwd, "command": command, "exit": exit, "ms": 5})
		return string(b)
	}
	var lines []string
	for i := 0; i < 50; i++ {
		lines = append(lines, line(work+"/dyna/internal/eval", "eval replay", 1), line(work+"/dyna/internal/eval", "eval ablate", 1))
	}
	lines = append(lines,
		line(work+"/dyna", "eval replay", 1),
		line(work+"/dyna", "eval replay", 0),
		line(work, "eval ablate", 0),
	)
	dir := filepath.Join(home, ".idea-loop", "log")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dyna-calls-"+callTime.Format("2006-01")+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errs, code := dynaAt(home, "trace", "scan", "--json", "--no-github")
	if code != 0 {
		t.Fatal(errs, code)
	}
	var got struct {
		Dyna map[string]map[string]int `json:"dyna"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err, out)
	}
	if got.Dyna["eval replay"]["calls"] != 2 || got.Dyna["eval replay"]["errors"] != 1 || got.Dyna["eval ablate"]["calls"] != 1 || got.Dyna["eval ablate"]["errors"] != 0 {
		t.Fatalf("only the session's own calls count, not the package directory's: %v", got.Dyna)
	}
}

func TestScanJSONFiltersCallLogByWindow(t *testing.T) {
	home := scanHome(t)
	const work = "/Users/h/orca/workspaces/harold-skills/776-x"
	now := time.Now().Local()
	inside := now.Add(-10 * time.Minute)
	before := now.Add(-2 * time.Hour)
	line := func(ts time.Time, command string, exit int) string {
		b, _ := json.Marshal(map[string]any{"ts": ts.Format(time.RFC3339), "session_id": "s1", "cwd": work, "command": command, "exit": exit, "ms": 5})
		return string(b)
	}
	byMonth := map[string][]string{}
	add := func(ts time.Time, command string, exit int) {
		m := ts.Format("2006-01")
		byMonth[m] = append(byMonth[m], line(ts, command, exit))
	}
	add(before, "runtime name", 0)
	add(before, "issues set", 1)
	add(inside, "runtime name", 0)
	add(inside, "pr view", 1)
	dir := filepath.Join(home, ".idea-loop", "log")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for m, lines := range byMonth {
		if err := os.WriteFile(filepath.Join(dir, "dyna-calls-"+m+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, errs, code := dynaAt(home, "trace", "scan", "--since", "1h", "--json", "--no-github")
	if code != 0 {
		t.Fatal(errs, code)
	}
	var got struct {
		Dyna map[string]map[string]int `json:"dyna"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err, out)
	}
	if _, in := got.Dyna["issues set"]; in {
		t.Fatalf("call before window should be filtered out: %v", got.Dyna)
	}
	if got.Dyna["runtime name"]["calls"] != 1 || got.Dyna["runtime name"]["errors"] != 0 || got.Dyna["pr view"]["calls"] != 1 || got.Dyna["pr view"]["errors"] != 1 {
		t.Fatalf("dyna = %v, want only calls inside --since 1h", got.Dyna)
	}
}

func TestScanPrintsTheSummaryAndRefsAddsTheReadCounts(t *testing.T) {
	home := scanHome(t)
	out, errs, code := dynaAt(home, "trace", "scan")
	if code != 0 {
		t.Fatal(errs, code)
	}
	for _, want := range []string{"会话 1 个", "harold-skills", "idea-loop 版本", "纠正轮", "决策轮", "dyna 报错最多的子命令", "绕路最多的对照表行", "零读取的 reference", "2 个", "跳过 0 份"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "skills/x/references/a.md") {
		t.Fatal("the reference list is only with --refs")
	}
	out, _, _ = dynaAt(home, "trace", "scan", "--refs")
	if !strings.Contains(out, "   0  skills/x/references/a.md") || !strings.Contains(out, "skills/x/references/b.md") {
		t.Fatal(out)
	}
}

func TestScanTakesAProjectAndASinceAndRefusesWhatItDoesNotKnow(t *testing.T) {
	home := scanHome(t)
	out, _, code := dynaAt(home, "trace", "scan", "--project", "HAROLD-SKILLS", "--since", "30d")
	if code != 0 || !strings.Contains(out, "会话 1 个") || !strings.Contains(out, "只看项目 HAROLD-SKILLS") {
		t.Fatal(out, code)
	}
	out, _, code = dynaAt(home, "trace", "scan", "--project", "other")
	if code != 0 || !strings.Contains(out, "会话 0 个") {
		t.Fatal(out, code)
	}
	_, errs, code := dynaAt(home, "trace", "scan", "--since", "last-week")
	if code != 1 || !strings.Contains(errs, "7d") || !strings.Contains(errs, "2026-12-01") {
		t.Fatal(errs, code)
	}
	_, errs, code = dynaAt(home, "trace", "scan", "extra")
	if code != 1 || !strings.Contains(errs, "用法") {
		t.Fatal(errs, code)
	}
}

func TestTheScanHelpIsInChinese(t *testing.T) {
	out, _, code := dynaAt(t.TempDir(), "trace", "scan", "--help")
	if code != 0 || !strings.Contains(out, "项目 × idea-loop 版本") || !strings.Contains(out, "--since") || !strings.Contains(out, "--refs") || !strings.Contains(out, "--json") {
		t.Fatal(out)
	}
}

// registered makes the session of scanHome one of a registered project, and says what GitHub does.
func registered(t *testing.T, gh func(args []string) (string, error)) (run func(args ...string) (string, string, int)) {
	t.Helper()
	home := scanHome(t)
	agents := "## 项目\n\nharold-skills（插件）: ~/projects/harold-skills. Clone from https://github.com/guohaonan-shy/harold-skills.git if missing.\n"
	if err := os.MkdirAll(filepath.Join(home, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "home", "AGENTS.md"), []byte(agents), 0o644); err != nil {
		t.Fatal(err)
	}
	return func(args ...string) (string, string, int) {
		var out, errb bytes.Buffer
		code := app.Run(args, app.IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb,
			Env: func(k string) string {
				if k == "HOME" {
					return home
				}
				return ""
			},
			GH: func(string) issues.GH { return gh },
		})
		return out.String(), errb.String(), code
	}
}

func TestScanExitsZeroAndSaysWhyWhenGitHubCannotBeRead(t *testing.T) {
	run := registered(t, func([]string) (string, error) {
		return "", &issues.GHError{Stderr: "gh: To get started with GitHub CLI, please run:  gh auth login", Err: errors.New("exit 4")}
	})
	out, errs, code := run("trace", "scan", "--json")
	if code != 0 || errs != "" {
		t.Fatal(errs, code)
	}
	var got struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Sessions) != 1 {
		t.Fatal(err, out)
	}
	if s := got.Sessions[0]; s["outcome"] != nil || s["intervention"] != nil || s["issue"] != float64(610) {
		t.Fatal(s)
	}
	out, errs, code = run("trace", "scan")
	if code != 0 || errs != "" || !strings.Contains(out, "读不了 guohaonan-shy/harold-skills") || !strings.Contains(out, "gh auth login") {
		t.Fatal(out, errs, code)
	}
}

func TestScanNoGitHubFlagKeepsGHUntouchedThroughTheCommandLine(t *testing.T) {
	calls := 0
	run := registered(t, func([]string) (string, error) { calls++; return "", nil })
	out, _, code := run("trace", "scan", "--no-github")
	if code != 0 || calls != 0 || !strings.Contains(out, "--no-github") {
		t.Fatal(out, code, calls)
	}
	if out, _, _ := run("trace", "scan", "--help"); !strings.Contains(out, "--no-github") {
		t.Fatal(out)
	}
}
