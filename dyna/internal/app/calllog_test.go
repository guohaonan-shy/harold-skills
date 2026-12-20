package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// logged runs one command line the way the real process does (the call log is on) with HOME in a temporary
// directory, so nothing here touches the machine's own ~/.idea-loop.
func logged(t *testing.T, env map[string]string, now func() time.Time, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	code = Run(args, IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb, Env: envOf(env), CallLog: true, Cwd: "/work/tree", Now: now})
	return out.String(), errb.String(), code
}

// lines are the call lines of the month's file under home, decoded.
func lines(t *testing.T, home, month string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home, ".idea-loop", "log", "dyna-calls-"+month+".jsonl"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var got []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not a json line: %q", l)
		}
		got = append(got, m)
	}
	return got
}

// logDir is the call log's directory; nothing at all is written outside what a test points HOME at.
func logDir(home string) string { return filepath.Join(home, ".idea-loop", "log") }

func steppingClock(first time.Time, step time.Duration) func() time.Time {
	at := first
	return func() time.Time {
		t := at
		at = at.Add(step)
		return t
	}
}

func TestARunLeavesOneLineWithEveryField(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home, "CLAUDE_CODE_SESSION_ID": "651031b0-aaaa-bbbb-cccc-1234567890ab"}
	first := time.Date(2026, 12, 7, 9, 30, 0, 0, time.Local)
	out, errs, code := logged(t, env, steppingClock(first, 250*time.Millisecond), "version")
	if code != 0 || errs != "" || strings.TrimSpace(out) == "" {
		t.Fatal(out, errs, code)
	}
	got := lines(t, home, "2026-12")
	if len(got) != 1 {
		t.Fatalf("want one line in dyna-calls-2026-12.jsonl, got %v", got)
	}
	l := got[0]
	if l["session_id"] != "651031b0-aaaa-bbbb-cccc-1234567890ab" || l["cwd"] != "/work/tree" || l["command"] != "version" {
		t.Fatal(l)
	}
	if l["exit"] != float64(0) || l["ms"] != float64(250) {
		t.Fatal(l)
	}
	if ts, err := time.Parse(time.RFC3339, l["ts"].(string)); err != nil || !ts.Equal(first) {
		t.Fatal(l["ts"], err)
	}
	if _, has := l["error"]; has {
		t.Fatal("a run that exits 0 has no error:", l)
	}
}

func TestTwoRunsInOneMonthAreTwoLines(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home}
	at := time.Date(2026, 3, 31, 23, 59, 0, 0, time.Local)
	logged(t, env, func() time.Time { return at }, "version")
	logged(t, env, func() time.Time { return at }, "registry")
	got := lines(t, home, "2026-03")
	if len(got) != 2 || got[0]["command"] != "version" || got[1]["command"] != "registry" {
		t.Fatal(got)
	}
	if got[0]["session_id"] != "" {
		t.Fatal("no CLAUDE_CODE_SESSION_ID means an empty session_id:", got[0])
	}
}

func TestAFailingRunKeepsExitAndTheFirstLineOfStderrCutTo200Characters(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home}
	// a short error (< 200 chars): the message is one line and kept intact
	_, errs, code := logged(t, env, nil, "version", "--bogus")
	if code == 0 {
		t.Fatal("an unknown flag must fail")
	}
	l := lines(t, home, time.Now().Local().Format("2006-01"))
	if len(l) != 1 || l[0]["exit"] != float64(code) || l[0]["command"] != "version" {
		t.Fatal(l)
	}
	if l[0]["error"] != strings.Split(errs, "\n")[0] {
		t.Fatalf("error is the first line of stderr: %q vs %q", l[0]["error"], errs)
	}

	// a message of 300 characters is cut; the stderr the caller sees is not
	long := strings.Repeat("长", 300)
	_, errs, code = logged(t, env, nil, long)
	if code == 0 || !strings.Contains(errs, long) {
		t.Fatal(code, errs)
	}
	l = lines(t, home, time.Now().Local().Format("2006-01"))
	e := l[len(l)-1]["error"].(string)
	if utf8.RuneCountInString(e) != 200 || !strings.HasPrefix(strings.Split(errs, "\n")[0], e) {
		t.Fatalf("want the first 200 characters, got %d: %q", utf8.RuneCountInString(e), e)
	}
}

func TestOnlyTheFirstLineOfAMultiLineErrorIsKept(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home}
	// a command with a "next step" hint prints a second line
	for _, args := range [][]string{{"issues", "set"}, {"issues", "bogus"}, {"worktree", "add"}} {
		_, errs, code := logged(t, env, nil, args...)
		if code == 0 {
			t.Fatalf("%v should fail", args)
		}
		got := lines(t, home, time.Now().Local().Format("2006-01"))
		e := got[len(got)-1]["error"].(string)
		want := []rune(strings.TrimSpace(strings.SplitN(strings.TrimSpace(errs), "\n", 2)[0]))
		if len(want) > errorMax {
			want = want[:errorMax]
		}
		if e == "" || strings.Contains(e, "\n") || e != string(want) {
			t.Fatalf("%v: error %q, stderr %q", args, e, errs)
		}
	}
}

func TestTheCommandIsModuleAndSubcommandWithoutArguments(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"issues", "set", "/some/docs", "todo", "12"}, "issues set"},
		{[]string{"issues", "set", "--help"}, "issues set"},
		{[]string{"issues", "block", "add", "/some/docs", "3", "4"}, "issues block add"},
		{[]string{"git", "push", "origin", "main"}, "git push"},
		{[]string{"version"}, "version"},
		{[]string{"issues"}, "issues"},
		{[]string{"issues", "bogus", "x"}, "issues bogus"},
		{[]string{"bogus", "x"}, "bogus"},
		{[]string{"--help"}, ""},
		{nil, ""},
	} {
		logged(t, env, nil, c.args...)
		got := lines(t, home, time.Now().Local().Format("2006-01"))
		if last := got[len(got)-1]["command"]; last != c.want {
			t.Errorf("%v: command %q, want %q", c.args, last, c.want)
		}
	}
}

func TestAHookRunLeavesNoLine(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home}
	for _, args := range [][]string{{"issues", "guard", "--hook"}, {"home", "map", "--hook"}, {"runtime", "inject", "runtime", "--hook"}} {
		logged(t, env, nil, args...)
	}
	// also the hook that a version mismatch lets through
	logged(t, map[string]string{"HOME": home, EnvRange: ">=9.0.0 <10.0.0"}, nil, "issues", "guard", "--hook")
	if _, err := os.Stat(logDir(home)); !os.IsNotExist(err) {
		t.Fatalf("a hook is not a call the model made; the log directory exists: %v", err)
	}
	// but the same words after -- are not the flag
	logged(t, env, nil, "version", "--", "--hook")
	if n := len(lines(t, home, time.Now().Local().Format("2006-01"))); n != 1 {
		t.Fatalf("%d lines", n)
	}
}

func TestAMismatchedVersionIsLoggedWithExit1AndTheHint(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home, EnvRange: ">=9.0.0 <10.0.0"}
	_, errs, code := logged(t, env, nil, "version")
	if code != 1 || !strings.Contains(errs, "/idea-loop:setup") {
		t.Fatal(errs, code)
	}
	got := lines(t, home, time.Now().Local().Format("2006-01"))
	if len(got) != 1 || got[0]["exit"] != float64(1) || got[0]["command"] != "version" || got[0]["error"] != strings.TrimSpace(errs) {
		t.Fatal(got)
	}
}

func TestWhenTheLogCannotBeWrittenTheCommandIsExactlyWhatItWasWithoutIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write into a read-only directory")
	}
	good := t.TempDir()
	aFile := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(aFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	readOnly := t.TempDir()
	if err := os.Chmod(readOnly, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o700) })

	for _, args := range [][]string{{"version"}, {"registry", "--json"}, {"issues", "bogus"}, {"bogus"}} {
		wantOut, wantErr, wantCode := run(map[string]string{"HOME": good}, args...) // no log at all
		for name, bad := range map[string]string{"HOME is a file": aFile, "HOME is read-only": readOnly, "HOME is missing": filepath.Join(good, "no", "such")} {
			out, errs, code := logged(t, map[string]string{"HOME": bad}, nil, args...)
			if out != wantOut || errs != wantErr || code != wantCode {
				t.Errorf("%v with %s: output or code changed: %q %q %d vs %q %q %d", args, name, out, errs, code, wantOut, wantErr, wantCode)
			}
		}
		// and with a writable HOME: the same again
		out, errs, code := logged(t, map[string]string{"HOME": good}, nil, args...)
		if out != wantOut || errs != wantErr || code != wantCode {
			t.Errorf("%v writable: output or code changed", args)
		}
	}
	if _, err := os.Stat(filepath.Join(readOnly, ".idea-loop")); err == nil {
		t.Error("something was written into the read-only home")
	}
}

// The tests of the other modules run commands in memory, some with an Env that has no HOME or no Env at all (that
// means the real one). None of them may leave a line in the machine's own ~/.idea-loop/log.
func TestARunWithoutTheCallLogSwitchWritesNothingEvenWhenHomeIsThere(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{"HOME": home, "CLAUDE_CODE_SESSION_ID": "s"}
	out, errs, code := run(env, "version")
	if code != 0 || errs != "" || out == "" {
		t.Fatal(out, errs, code)
	}
	if _, err := os.Stat(filepath.Join(home, ".idea-loop")); !os.IsNotExist(err) {
		t.Fatalf("an in-memory run wrote a call line: %v", err)
	}
}

// Tests and evals start dyna with DYNA_NO_CALL_LOG set, so their runs stay out of the machine's call log.
func TestDynaNoCallLogSetAndNotZeroLeavesNoLineWhileZeroOrEmptyStillLogs(t *testing.T) {
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local)
	for _, v := range []string{"1", "yes"} {
		home := t.TempDir()
		out, errs, code := logged(t, map[string]string{"HOME": home, "DYNA_NO_CALL_LOG": v}, func() time.Time { return at }, "version")
		if code != 0 || errs != "" || strings.TrimSpace(out) == "" {
			t.Fatal(v, out, errs, code)
		}
		if _, err := os.Stat(logDir(home)); !os.IsNotExist(err) {
			t.Fatalf("DYNA_NO_CALL_LOG=%s still wrote into the log: %v", v, lines(t, home, "2026-12"))
		}
	}
	for _, v := range []string{"0", ""} {
		home := t.TempDir()
		logged(t, map[string]string{"HOME": home, "DYNA_NO_CALL_LOG": v}, func() time.Time { return at }, "version")
		if got := lines(t, home, "2026-12"); len(got) != 1 {
			t.Fatalf("DYNA_NO_CALL_LOG=%q logs one line as before, got %v", v, got)
		}
	}
}

func TestTheRealProcessTurnsTheCallLogOn(t *testing.T) {
	if !OSIO().CallLog {
		t.Fatal("main runs OSIO(); the call log is for the real process")
	}
}
