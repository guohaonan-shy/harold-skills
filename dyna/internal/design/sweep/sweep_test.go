package sweep

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// project is an empty project directory; the record goes to docs/design/sweep.json under it.
func project(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs", "design"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

var cst = time.FixedZone("CST", 8*3600)

// run runs `dyna design sweep <args…>` at the given moment and returns its JSON output and the exit code.
func run(t *testing.T, at time.Time, args ...string) (map[string]any, int) {
	t.Helper()
	var out bytes.Buffer
	c := CommandWith(Deps{Now: func() time.Time { return at }, Stdout: &out})
	c.SetArgs(args)
	c.SetOut(&out)
	c.SetErr(&bytes.Buffer{})
	err := c.Execute()
	code := 0
	if err != nil {
		var ex *nexterr.Exit
		if errors.As(err, &ex) {
			code = ex.Code
		} else {
			code = 1
		}
	}
	var got map[string]any
	if s := strings.TrimSpace(out.String()); strings.HasPrefix(s, "{") {
		if err := json.Unmarshal([]byte(s), &got); err != nil {
			t.Fatalf("not JSON: %v\n%s", err, s)
		}
	}
	return got, code
}

func day(d int) time.Time { return time.Date(2026, 12, d, 3, 0, 0, 0, cst) }

func list(v any) []string {
	out := []string{}
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func recordFile(dir string) string { return filepath.Join(dir, "docs", "design", "sweep.json") }

func TestAProjectNeverSweptStartsWithAFullScopeAndNoUnfinishedRun(t *testing.T) {
	dir := project(t)
	got, code := run(t, day(7), "start", dir, "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got["scope"] != "全量" || got["base"] != "" || got["unfinished"] != "" {
		t.Fatalf("got %v", got)
	}
	if got["interval"] != float64(7) {
		t.Fatalf("default interval is 7, got %v", got["interval"])
	}
	if _, err := os.Stat(recordFile(dir)); err != nil {
		t.Fatalf("start writes the record: %v", err)
	}
}

func TestTheBaseMovesOnlyWhenARunFinishes(t *testing.T) {
	dir := project(t)
	run(t, day(7), "start", dir, "--json")
	if _, code := run(t, day(7), "finish", dir, "--result", "做完了", "--base", "aaa111", "--json"); code != 0 {
		t.Fatalf("finish exit %d", code)
	}
	got, _ := run(t, day(14), "start", dir, "--json")
	if got["base"] != "aaa111" || got["scope"] != "增量" {
		t.Fatalf("second run starts from the first run's commit: %v", got)
	}
	// this run is cut off: a start with no finish leaves the base where it was
	got, _ = run(t, day(21), "start", dir, "--json")
	if got["base"] != "aaa111" {
		t.Fatalf("a run that did not finish moved the base: %v", got)
	}
}

func TestARunCutOffHalfWayIsReportedByTheNextStart(t *testing.T) {
	dir := project(t)
	run(t, day(7), "start", dir, "--json")
	run(t, day(7), "finish", dir, "--result", "做完了", "--base", "aaa111", "--json")
	run(t, day(14), "start", dir, "--json")
	got, _ := run(t, day(21), "start", dir, "--json")
	if got["unfinished"] != "上次 12 月 14 日没跑完" {
		t.Fatalf("got %q", got["unfinished"])
	}
	run(t, day(21), "finish", dir, "--result", "做完了", "--base", "bbb222", "--json")
	got, _ = run(t, day(28), "start", dir, "--json")
	if got["unfinished"] != "" {
		t.Fatalf("a finished run is not unfinished: %v", got["unfinished"])
	}
}

func TestFinishWithoutAStartIsRefusedAndWritesNothing(t *testing.T) {
	dir := project(t)
	if _, code := run(t, day(7), "finish", dir, "--result", "做完了", "--base", "aaa111", "--json"); code != 2 {
		t.Fatalf("want exit 2, got %d", code)
	}
	if _, err := os.Stat(recordFile(dir)); !os.IsNotExist(err) {
		t.Fatalf("a refused finish wrote the record")
	}
}

func TestStatesNotJudgedAreInTheNextRunsScope(t *testing.T) {
	dir := project(t)
	run(t, day(7), "start", dir, "--json")
	run(t, day(7), "finish", dir, "--result", "没做完", "--base", "aaa111", "--pending", "home--idle", "--pending", "home--loading", "--json")
	got, _ := run(t, day(14), "start", dir, "--json")
	if p := list(got["pendingStates"]); strings.Join(p, ",") != "home--idle,home--loading" {
		t.Fatalf("pending states: %v", p)
	}
	if got["base"] != "aaa111" {
		t.Fatalf("a run that ended still moves the base; the pending states carry what it missed: %v", got["base"])
	}
	// judged this time: the list becomes what is still not judged
	run(t, day(14), "finish", dir, "--result", "做完了", "--base", "bbb222", "--json")
	got, _ = run(t, day(21), "start", dir, "--json")
	if p := list(got["pendingStates"]); len(p) != 0 {
		t.Fatalf("judged states stay pending: %v", p)
	}
}

func TestARunThatDidNotGetGoingKeepsTheBaseAndThePendingStates(t *testing.T) {
	dir := project(t)
	run(t, day(7), "start", dir, "--json")
	run(t, day(7), "finish", dir, "--result", "没做完", "--base", "aaa111", "--pending", "home--idle", "--json")
	run(t, day(14), "start", dir, "--json")
	run(t, day(14), "finish", dir, "--result", "没跑成", "--json")
	got, _ := run(t, day(21), "start", dir, "--json")
	if got["base"] != "aaa111" {
		t.Fatalf("没跑成 moved the base: %v", got["base"])
	}
	if p := list(got["pendingStates"]); strings.Join(p, ",") != "home--idle" {
		t.Fatalf("没跑成 dropped the pending states: %v", p)
	}
}

func TestFinishTakesOnlyTheFourResultsAndABaseOnceTheRunGotGoing(t *testing.T) {
	dir := project(t)
	run(t, day(7), "start", dir, "--json")
	if _, code := run(t, day(7), "finish", dir, "--result", "pass", "--base", "a", "--json"); code != 2 {
		t.Fatalf("want exit 2 for an unknown result, got %d", code)
	}
	if _, code := run(t, day(7), "finish", dir, "--result", "做完了", "--json"); code != 2 {
		t.Fatalf("want exit 2 for 做完了 with no base, got %d", code)
	}
}

func TestLegacySweepRecordWithOpenAdviceAndDeclinedIsIgnoredOnLoadAndOmittedOnSave(t *testing.T) {
	dir := project(t)
	legacy := `{
  "interval": 7,
  "base": "aaa111",
  "lastStart": "2026-12-07T03:00:00+08:00",
  "lastFinish": {"at": "2026-12-07T03:10:00+08:00", "result": "做完了"},
  "pendingStates": ["home--idle"],
  "openAdvice": [{"key": "design-md-buttons", "target": "DESIGN.md", "text": "x", "since": "2026-12-07T03:05:00+08:00"}],
  "declined": ["taste-spacing"]
}
`
	if err := os.WriteFile(recordFile(dir), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	got, code := run(t, day(14), "start", dir, "--json")
	if code != 0 || got["base"] != "aaa111" || got["scope"] != "增量" {
		t.Fatalf("start on legacy record: %v %d", got, code)
	}
	for _, k := range []string{"openAdvice", "declined"} {
		if _, ok := got[k]; ok {
			t.Fatalf("start output still contains %s: %v", k, got)
		}
	}
	got, code = run(t, day(14), "finish", dir, "--result", "做完了", "--base", "bbb222", "--json")
	if code != 0 || got["base"] != "bbb222" {
		t.Fatalf("finish on legacy record: %v %d", got, code)
	}
	got, code = run(t, day(14), "show", dir, "--json")
	if code != 0 || got["base"] != "bbb222" {
		t.Fatalf("show after finish: %v %d", got, code)
	}
	raw, err := os.ReadFile(recordFile(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"openAdvice", "declined"} {
		if _, ok := got[k]; ok {
			t.Fatalf("show output still contains %s: %v", k, got)
		}
		if strings.Contains(string(raw), k) {
			t.Fatalf("saved sweep.json still contains %s:\n%s", k, string(raw))
		}
	}
}

func TestRetiredAdviceAndPRSubcommandsFail(t *testing.T) {
	dir := project(t)
	if _, code := run(t, day(7), "advice", "add", dir, "--key", "k", "--target", "DESIGN.md", "--text", "x"); code == 0 {
		t.Fatalf("retired advice subcommand succeeded")
	}
	if _, code := run(t, day(7), "pr", "--unavailable", "offline"); code == 0 {
		t.Fatalf("retired pr subcommand succeeded")
	}
}

func TestShowReadsWithoutWriting(t *testing.T) {
	dir := project(t)
	got, code := run(t, day(7), "show", dir, "--json")
	if code != 0 || got["base"] != "" {
		t.Fatalf("show on a project never swept: %v %d", got, code)
	}
	if _, err := os.Stat(recordFile(dir)); !os.IsNotExist(err) {
		t.Fatalf("show wrote the record")
	}
}
