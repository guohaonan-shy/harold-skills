//go:build unix

package session_test

// `dyna session …` through a fake `orca` on PATH: the tests assert the command lines dyna builds and how it reads
// Orca's replies. The fake logs every call and answers from <dir>/<a>-<b>.json (exit code from <dir>/<a>-<b>.code);
// `agent wait` answers timed_out (exit 2) as many times as <dir>/wait-timeouts says, then done.

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
)

const fakeOrca = `#!/bin/sh
for a in "$@"; do printf '%s\n' "$a" >> "$FAKE_DIR/calls"; done
echo '---' >> "$FAKE_DIR/calls"
key="$1-$2"
if [ "$key" = agent-wait ]; then
  n=$(cat "$FAKE_DIR/wait-timeouts" 2>/dev/null || echo 0)
  if [ "$n" -gt 0 ]; then
    echo $((n - 1)) > "$FAKE_DIR/wait-timeouts"
    echo '{"ok":true,"result":{"status":"timed_out","stage":"running"}}'
    exit 2
  fi
fi
cat "$FAKE_DIR/$key.json" 2>/dev/null || echo '{"ok":true,"result":{}}'
[ -f "$FAKE_DIR/$key.code" ] && exit "$(cat "$FAKE_DIR/$key.code")"
exit 0
`

// orcaMD is a minimal Orca runtime description without any markdown board-column table.
const orcaMD = "# orca\n\n标记：`ORCA_APP_VERSION`\n\n" +
	"## 会话管理\n\n- **列会话**：`dyna session list --json`\n"

type world struct {
	t    *testing.T
	fake string
	env  map[string]string
}

func newWorld(t *testing.T, descriptions map[string]string, env map[string]string) *world {
	t.Helper()
	fake := t.TempDir()
	if err := os.WriteFile(filepath.Join(fake, "orca"), []byte(fakeOrca), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DIR", fake)
	home := t.TempDir()
	for name, text := range descriptions {
		write(t, filepath.Join(home, "runtime", name), text)
	}
	e := map[string]string{"IDEA_LOOP_HOME": home, "HOME": "/nonexistent-user"}
	for k, v := range env {
		e[k] = v
	}
	return &world{t: t, fake: fake, env: e}
}

func orcaWorld(t *testing.T, env ...string) *world {
	m := map[string]string{"ORCA_APP_VERSION": "1.4.302"}
	for i := 0; i+1 < len(env); i += 2 {
		m[env[i]] = env[i+1]
	}
	return newWorld(t, map[string]string{"orca.md": orcaMD}, m)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// answer makes the fake answer `orca <a> <b>` with result (and exit code).
func (w *world) answer(key string, result any, code int) {
	b, err := json.Marshal(map[string]any{"ok": true, "result": result})
	if err != nil {
		w.t.Fatal(err)
	}
	write(w.t, filepath.Join(w.fake, key+".json"), string(b))
	if code != 0 {
		write(w.t, filepath.Join(w.fake, key+".code"), string(rune('0'+code)))
	}
}

func (w *world) refuse(key, code, message string) {
	write(w.t, filepath.Join(w.fake, key+".json"), `{"ok":false,"error":{"code":"`+code+`","message":"`+message+`"}}`)
	write(w.t, filepath.Join(w.fake, key+".code"), "1")
}

// calls are the fake's calls, each its arguments.
func (w *world) calls() [][]string {
	b, _ := os.ReadFile(filepath.Join(w.fake, "calls"))
	var out [][]string
	var cur []string
	for _, l := range strings.Split(string(b), "\n") {
		if l == "---" {
			out = append(out, cur)
			cur = nil
			continue
		}
		if l != "" {
			cur = append(cur, l)
		}
	}
	return out
}

type outcome struct {
	stdout, stderr string
	code           int
}

func (w *world) dyna(cwd string, args ...string) outcome {
	var out, errb bytes.Buffer
	code := app.Run(args, app.IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb, Env: func(k string) string { return w.env[k] }, Cwd: cwd})
	return outcome{out.String(), errb.String(), code}
}

func decode(t *testing.T, r outcome, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.stdout), v); err != nil {
		t.Fatalf("not JSON: %v\n%+v", err, r)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "first")
	return dir
}

const noCwd = "/nonexistent-dyna-test-cwd"

func orcaRow(path, branch, title, status string) map[string]any {
	return map[string]any{"id": "repo::" + path, "path": path, "branch": "refs/heads/" + branch, "displayName": title, "workspaceStatus": status, "isArchived": false}
}

func TestOpenWithAPromptMakesAnIndependentChatWorkspaceOnTheDefaultAgentAndPutsItUnderItsTitleAndGroup(t *testing.T) {
	w := orcaWorld(t)
	repo := newRepo(t)
	ws := "/ws/12-thing"
	w.answer("agent-installed", map[string]any{"agents": []map[string]any{{"id": "codex", "default": false}, {"id": "claude", "default": true}}}, 0)
	w.answer("worktree-create", map[string]any{
		"worktree": orcaRow(ws, "issue/12-thing", "12-thing", "in-progress"),
		"launch":   map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-1"}},
	}, 0)
	w.answer("worktree-set", map[string]any{"worktree": orcaRow(ws, "issue/12-thing", "app#12 Thing", "status-7")}, 0)

	r := w.dyna(noCwd, "session", "open", "--repo", repo, "--name", "12-thing", "--branch", "issue/12-thing", "--base", "origin/main",
		"--title", "app#12 Thing", "--group", "in-design", "--issue", "12", "--prompt", "do #12", "--json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	want := [][]string{
		{"agent", "installed", "--json"},
		{"worktree", "create", "--repo", "path:" + repo, "--name", "12-thing", "--branch", "issue/12-thing", "--base-branch", "origin/main",
			"--no-parent", "--issue", "12", "--agent", "claude", "--surface", "chat", "--prompt", "do #12", "--json"},
		{"worktree", "set", "--worktree", "path:" + ws, "--display-name", "app#12 Thing", "--workspace-status", "status-7", "--json"},
	}
	if got := w.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls:\n%q\nwant\n%q", got, want)
	}
	var got struct {
		Workspace struct{ Path, Branch, Title, Group, Status string }
		Session   *struct{ ID, Kind string }
	}
	decode(t, r, &got)
	if got.Workspace.Path != ws || got.Workspace.Branch != "issue/12-thing" || got.Workspace.Title != "app#12 Thing" ||
		got.Workspace.Group != "in-design" || got.Workspace.Status != "status-7" || got.Session == nil || got.Session.ID != "sess-1" || got.Session.Kind != "structured" {
		t.Fatalf("%+v", got)
	}
}

func TestOpenInDesignAppliesDesignEnvModelAndEffortAndChatPassesFlags(t *testing.T) {
	w := orcaWorld(t)
	repo := newRepo(t)
	write(t, filepath.Join(w.env["IDEA_LOOP_HOME"], "env.json"),
		`{"design.model": "claude-opus-5-5", "design.effort": "high", "design.part.effort": "medium"}`+"\n")
	ws := "/ws/12-design"
	w.answer("agent-installed", map[string]any{"agents": []map[string]any{{"id": "antigravity", "default": true}}}, 0)
	w.answer("worktree-create", map[string]any{
		"worktree": orcaRow(ws, "issue/12-design", "12-design", "todo"),
		"launch":   map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-d"}},
	}, 0)
	w.answer("worktree-set", map[string]any{"worktree": orcaRow(ws, "issue/12-design", "app#12 Design", "status-7")}, 0)

	r := w.dyna(noCwd, "session", "open", "--repo", repo, "--name", "12-design", "--group", "in-design", "--prompt", "design #12", "--json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	want := [][]string{
		{"agent", "installed", "--json"},
		{"worktree", "create", "--repo", "path:" + repo, "--name", "12-design", "--no-parent",
			"--agent", "antigravity", "--surface", "chat", "--model", "claude-opus-5-5", "--effort", "high", "--prompt", "design #12", "--json"},
		{"worktree", "set", "--worktree", "path:" + ws, "--workspace-status", "status-7", "--json"},
	}
	if got := w.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls:\n%q\nwant\n%q", got, want)
	}

	// Non-design group ignores design.* defaults.
	w2 := orcaWorld(t)
	write(t, filepath.Join(w2.env["IDEA_LOOP_HOME"], "env.json"),
		`{"design.model": "claude-opus-5-5", "design.effort": "high"}`+"\n")
	w2.answer("agent-installed", map[string]any{"agents": []map[string]any{{"id": "antigravity", "default": true}}}, 0)
	w2.answer("worktree-create", map[string]any{
		"worktree": orcaRow(ws, "issue/13-triage", "13-triage", "todo"),
		"launch":   map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-t"}},
	}, 0)
	w2.answer("worktree-set", map[string]any{"worktree": orcaRow(ws, "issue/13-triage", "13-triage", "todo")}, 0)
	if r := w2.dyna(noCwd, "session", "open", "--repo", repo, "--name", "13-triage", "--group", "triage", "--prompt", "triage #13", "--json"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, call := range w2.calls() {
		for _, arg := range call {
			if arg == "--model" || arg == "--effort" {
				t.Fatalf("triage open should not apply design model/effort: %q", call)
			}
		}
	}

	// Explicit --effort without --model fails clearly.
	w3 := orcaWorld(t)
	if r := w3.dyna(noCwd, "session", "chat", "--workspace", ws, "--effort", "high", "--prompt", "hi", "--json"); r.code != 1 || !strings.Contains(r.stderr, "--model") {
		t.Fatalf("want error requiring --model, got %+v", r)
	}
}

func TestOpenWithoutAPromptOnlyMakesTheWorkspaceAndTakesTheAgentNoOneAskedFor(t *testing.T) {
	w := orcaWorld(t)
	repo := newRepo(t)
	w.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", "in-progress")}, 0)
	r := w.dyna(noCwd, "session", "open", "--repo", repo, "--name", "x", "--json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	want := [][]string{{"worktree", "create", "--repo", "path:" + repo, "--name", "x", "--no-parent", "--json"}}
	if got := w.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(r.stdout, `"session": null`) || !strings.Contains(r.stdout, `"group": "in-progress"`) {
		t.Fatalf("%s", r.stdout)
	}
}

func TestOpenMakesABranchOnlyOriginHasLocalSoOrcaPicksUpItsCommits(t *testing.T) {
	w := orcaWorld(t)
	repo := newRepo(t)
	head := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "update-ref", "refs/remotes/origin/issue/9-old", head)
	w.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/9", "issue/9-old", "9", "todo")}, 0)
	if r := w.dyna(noCwd, "session", "open", "--repo", repo, "--name", "9-old", "--branch", "issue/9-old", "--json"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := git(t, repo, "rev-parse", "refs/heads/issue/9-old"); got != head {
		t.Fatalf("local branch at %q, want %q", got, head)
	}
}

func TestOpenThatOrcaRefusesSaysOrcasReasonAndExitsOne(t *testing.T) {
	w := orcaWorld(t)
	repo := newRepo(t)
	w.refuse("worktree-create", "repo_not_found", "no such repo")
	r := w.dyna(noCwd, "session", "open", "--repo", repo, "--name", "x", "--json")
	if r.code != 1 || !strings.Contains(r.stderr, "repo_not_found") || !strings.Contains(r.stderr, "no such repo") {
		t.Fatalf("%+v", r)
	}
}

func TestOpenWhoseGroupingFailsSaysWhereTheWorkspaceAndChatAreAndExitsOne(t *testing.T) {
	w := orcaWorld(t)
	repo := newRepo(t)
	w.answer("worktree-create", map[string]any{
		"worktree": orcaRow("/ws/x", "x", "x", "in-progress"),
		"launch":   map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-9"}},
	}, 0)
	w.refuse("worktree-set", "selector_not_found", "selector_not_found")
	r := w.dyna(noCwd, "session", "open", "--repo", repo, "--name", "x", "--agent", "claude", "--prompt", "p", "--group", "triage", "--json")
	if r.code != 1 || !strings.Contains(r.stderr, "/ws/x") || !strings.Contains(r.stderr, "sess-9") || !strings.Contains(r.stderr, "归位没成") {
		t.Fatalf("%+v", r)
	}
}

func TestAnUnknownGroupIsRefusedBeforeOrcaIsCalledAndDefaultGroupsMapWithoutATable(t *testing.T) {
	w := orcaWorld(t)
	r := w.dyna(noCwd, "session", "set", "--workspace", "/ws/x", "--group", "doing", "--json")
	if r.code != 1 || !strings.Contains(r.stderr, "doing") || len(w.calls()) != 0 {
		t.Fatalf("%+v %q", r, w.calls())
	}

	defaults := []struct{ group, status string }{
		{"triage", "todo"},
		{"in-design", "status-7"},
		{"in-progress", "in-progress"},
		{"in-review", "in-review"},
		{"blocked", "status-6"},
		{"done", "completed"},
	}
	for _, tc := range defaults {
		w2 := orcaWorld(t)
		w2.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", tc.status)}, 0)
		r = w2.dyna(noCwd, "session", "set", "--workspace", "/ws/x", "--group", tc.group, "--json")
		want := [][]string{{"worktree", "set", "--worktree", "path:/ws/x", "--workspace-status", tc.status, "--json"}}
		if r.code != 0 || !reflect.DeepEqual(w2.calls(), want) || !strings.Contains(r.stdout, `"group": "`+tc.group+`"`) {
			t.Fatalf("%s: %+v %q", tc.group, r, w2.calls())
		}
	}
}

func TestInDesignStatusIDReadsFromDynaEnvAndIgnoresMarkdownTable(t *testing.T) {
	tableMD := "# orca\n\n标记：`ORCA_APP_VERSION`\n\n| in-design | `status-99` |\n\n## 会话管理\n\n- **列会话**：`dyna session list --json`\n"
	w := newWorld(t, map[string]string{"orca.md": tableMD}, map[string]string{"ORCA_APP_VERSION": "1.4.302"})
	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", "status-7")}, 0)
	r := w.dyna(noCwd, "session", "set", "--workspace", "/ws/x", "--group", "in-design", "--json")
	wantDefault := [][]string{{"worktree", "set", "--worktree", "path:/ws/x", "--workspace-status", "status-7", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w.calls(), wantDefault) {
		t.Fatalf("default ignoring markdown table: %+v %q", r, w.calls())
	}

	w2 := orcaWorld(t)
	write(t, filepath.Join(w2.env["IDEA_LOOP_HOME"], "env.json"), `{"orca.status.in-design": "status-9"}`+"\n")
	w2.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", "status-9")}, 0)
	r = w2.dyna(noCwd, "session", "set", "--workspace", "/ws/x", "--group", "in-design", "--json")
	wantCustom := [][]string{{"worktree", "set", "--worktree", "path:/ws/x", "--workspace-status", "status-9", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w2.calls(), wantCustom) || !strings.Contains(r.stdout, `"group": "in-design"`) {
		t.Fatalf("custom env.json set: %+v %q", r, w2.calls())
	}

	w2.answer("worktree-list", map[string]any{"worktrees": []any{
		orcaRow("/ws/custom", "issue/9-a", "app#9 A", "status-9"),
		orcaRow("/ws/old", "issue/7-b", "app#7 B", "status-7"),
	}}, 0)
	w2.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	r = w2.dyna(noCwd, "session", "list", "--json")
	if r.code != 0 {
		t.Fatalf("custom env.json list: %+v", r)
	}
	var got struct {
		Workspaces []struct{ Path, Group, Status string }
	}
	decode(t, r, &got)
	if len(got.Workspaces) != 2 || got.Workspaces[0].Group != "in-design" || got.Workspaces[0].Status != "status-9" ||
		got.Workspaces[1].Group != "" || got.Workspaces[1].Status != "status-7" {
		t.Fatalf("custom list mapping: %+v", got.Workspaces)
	}

	w3 := orcaWorld(t, "IDEA_LOOP_ORCA_STATUS_IN_DESIGN", "status-11")
	write(t, filepath.Join(w3.env["IDEA_LOOP_HOME"], "env.json"), `{"orca.status.in-design": "status-9"}`+"\n")
	w3.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", "status-11")}, 0)
	r = w3.dyna(noCwd, "session", "set", "--workspace", "/ws/x", "--group", "in-design", "--json")
	wantEnv := [][]string{{"worktree", "set", "--worktree", "path:/ws/x", "--workspace-status", "status-11", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w3.calls(), wantEnv) {
		t.Fatalf("env var override: %+v %q", r, w3.calls())
	}
}

func TestChatLaunchesAChatInTheWorkspaceAndPrintsItsSession(t *testing.T) {
	w := orcaWorld(t)
	w.answer("agent-launch", map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-2"}}, 0)
	r := w.dyna(noCwd, "session", "chat", "--workspace", "/ws/x", "--agent", "codex", "--prompt", "hello", "--json")
	want := [][]string{{"agent", "launch", "--agent", "codex", "--worktree", "path:/ws/x", "--surface", "chat", "--prompt", "hello", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w.calls(), want) {
		t.Fatalf("%+v %q", r, w.calls())
	}
	var s struct{ ID, Kind, Agent string }
	decode(t, r, &s)
	if s.ID != "sess-2" || s.Kind != "structured" || s.Agent != "codex" {
		t.Fatalf("%+v", s)
	}
}

func TestSendGivesTheMessageAndPrintsTheRequestToWaitOn(t *testing.T) {
	w := orcaWorld(t, "ORCA_AGENT_SESSION_ID", "me")
	w.answer("agent-send", map[string]any{"status": "accepted", "receipt": map[string]any{"requestId": "req-1"}, "mutation": map[string]any{"requestId": "req-1"}}, 0)
	r := w.dyna(noCwd, "session", "send", "self", "hi there", "--json")
	want := [][]string{{"agent", "send", "me", "hi there", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w.calls(), want) {
		t.Fatalf("%+v %q", r, w.calls())
	}
	var s struct{ Session, Request string }
	decode(t, r, &s)
	if s.Session != "me" || s.Request != "req-1" {
		t.Fatalf("%+v", s)
	}
}

// A turn longer than one wait: Orca takes at most 600 seconds a wait, so dyna asks again with what is left.
func TestWaitLongerThanOrcasSingleWaitAsksAgainWithWhatIsLeftUntilTheTurnIsDone(t *testing.T) {
	w := orcaWorld(t)
	write(t, filepath.Join(w.fake, "wait-timeouts"), "2")
	w.answer("agent-wait", map[string]any{"status": "done", "turn": "own", "outcome": "success"}, 0)
	r := w.dyna(noCwd, "session", "wait", "req-1", "--limit", "25m", "--json")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	var timeouts []string
	for _, c := range w.calls() {
		if c[0] != "agent" || c[1] != "wait" || c[2] != "req-1" || c[3] != "--timeout" {
			t.Fatalf("%q", c)
		}
		timeouts = append(timeouts, c[4])
	}
	if !reflect.DeepEqual(timeouts, []string{"600", "600", "300"}) {
		t.Fatalf("timeouts %q", timeouts)
	}
	var got struct {
		Status, Outcome string
		Rounds          int
	}
	decode(t, r, &got)
	if got.Status != "done" || got.Outcome != "success" || got.Rounds != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestWaitThatRunsOutOfItsLimitStopsThereAndExitsTwo(t *testing.T) {
	w := orcaWorld(t)
	write(t, filepath.Join(w.fake, "wait-timeouts"), "99")
	r := w.dyna(noCwd, "session", "wait", "req-1", "--limit", "15m", "--json")
	if r.code != 2 {
		t.Fatalf("%+v", r)
	}
	if n := len(w.calls()); n != 2 || w.calls()[1][4] != "300" {
		t.Fatalf("%q", w.calls())
	}
	if !strings.Contains(r.stdout, `"status": "timed_out"`) || !strings.Contains(r.stdout, `"rounds": 2`) {
		t.Fatalf("%s", r.stdout)
	}
}

func TestWaitThatOrcaCannotTellSaysWhyAndExitsOne(t *testing.T) {
	w := orcaWorld(t)
	w.answer("agent-wait", map[string]any{"status": "unproven"}, 1)
	r := w.dyna(noCwd, "session", "wait", "req-1", "--json")
	if r.code != 1 || !strings.Contains(r.stdout, `"status": "unproven"`) || w.calls()[0][4] != "600" {
		t.Fatalf("%+v %q", r, w.calls())
	}
}

func TestReadSelfReadsThisSessionsConversation(t *testing.T) {
	w := orcaWorld(t, "ORCA_AGENT_SESSION_ID", "me")
	w.answer("agent-read", map[string]any{"orcaSessionId": "me", "state": "done", "entries": []map[string]any{
		{"kind": "message", "role": "user", "text": "ping"}, {"kind": "message", "role": "assistant", "text": "pong"}}}, 0)
	r := w.dyna(noCwd, "session", "read", "self", "--limit", "2", "--json")
	want := [][]string{{"agent", "read", "me", "--limit", "2", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w.calls(), want) {
		t.Fatalf("%+v %q", r, w.calls())
	}
	var tr struct {
		Session, State string
		Entries        []struct{ Kind, Role, Text string }
	}
	decode(t, r, &tr)
	if tr.Session != "me" || tr.State != "done" || len(tr.Entries) != 2 || tr.Entries[1].Role != "assistant" || tr.Entries[1].Text != "pong" {
		t.Fatalf("%+v", tr)
	}
}

func TestReadSelfOutsideAnOrcaChatSaysSo(t *testing.T) {
	w := orcaWorld(t)
	r := w.dyna(noCwd, "session", "read", "self", "--json")
	if r.code != 1 || !strings.Contains(r.stderr, "ORCA_AGENT_SESSION_ID") || len(w.calls()) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestListJoinsWorkspacesWithTheirSessionsNamesGroupsAndLeavesArchivedOnesOut(t *testing.T) {
	w := orcaWorld(t)
	archived := orcaRow("/ws/old", "old", "app#1 old", "completed")
	archived["isArchived"] = true
	w.answer("worktree-list", map[string]any{"worktrees": []any{
		orcaRow("/ws/a", "issue/3-a", "app#3 A", "status-7"),
		orcaRow("/ws/b", "issue/4-b", "app#4 B", "todo"),
		orcaRow("/ws/c", "c", "c", "status-9"),
		archived,
	}}, 0)
	w.answer("agent-list", map[string]any{"agents": []any{
		map[string]any{"orcaSessionId": "s-a", "kind": "chat", "agent": "claude", "state": "working", "worktreeId": "repo::/ws/a", "title": "A"},
		map[string]any{"orcaSessionId": "s-f", "kind": "chat", "agent": "claude", "state": "done", "worktreeId": "folder:x", "title": "F"},
	}}, 0)
	r := w.dyna(noCwd, "session", "list", "--json")
	want := [][]string{{"worktree", "list", "--json"}, {"agent", "list", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w.calls(), want) {
		t.Fatalf("%+v %q", r, w.calls())
	}
	var got struct {
		Workspaces []struct {
			Path, Branch, Title, Group, Status string
			Sessions                           []struct{ ID, State string }
		}
	}
	decode(t, r, &got)
	if len(got.Workspaces) != 3 {
		t.Fatalf("%+v", got)
	}
	a, b, c := got.Workspaces[0], got.Workspaces[1], got.Workspaces[2]
	if a.Group != "in-design" || a.Branch != "issue/3-a" || len(a.Sessions) != 1 || a.Sessions[0].ID != "s-a" || a.Sessions[0].State != "working" {
		t.Errorf("%+v", a)
	}
	if b.Group != "triage" || len(b.Sessions) != 0 {
		t.Errorf("%+v", b)
	}
	if c.Group != "" || c.Status != "status-9" {
		t.Errorf("a column that is no group keeps its id and no group: %+v", c)
	}

	r = w.dyna(noCwd, "session", "list", "--group", "triage", "--json")
	decode(t, r, &got)
	if len(got.Workspaces) != 1 || got.Workspaces[0].Path != "/ws/b" {
		t.Fatalf("%+v", got)
	}
}

func TestCloseRemovesTheWorktreeAndBranchWithoutAskingOrcaAndEndsTheSessionWhenAsked(t *testing.T) {
	sleeper := exec.Command("sleep", "60")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- sleeper.Wait() }()
	t.Cleanup(func() { _ = sleeper.Process.Kill() })

	w := orcaWorld(t, "CLAUDE_PID", itoa(sleeper.Process.Pid))
	repo := newRepo(t)
	wt := filepath.Join(filepath.Dir(repo), filepath.Base(repo)+"-wt")
	git(t, repo, "worktree", "add", "-q", "-b", "issue/5-x", wt)

	r := w.dyna(noCwd, "session", "close", wt, "--repo", repo, "--end-self", "--json")
	if r.code != 0 || len(w.calls()) != 0 {
		t.Fatalf("%+v %q", r, w.calls())
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("worktree still there: %v", err)
	}
	if out := git(t, repo, "branch", "--list", "issue/5-x"); out != "" {
		t.Fatalf("branch still there: %q", out)
	}
	if !strings.Contains(r.stdout, `"endSelf": true`) || !strings.Contains(r.stdout, "已删除 worktree") {
		t.Fatalf("%s", r.stdout)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the session's process was not ended")
	}
}

func TestCloseRefusesAWorkspaceWithUncommittedWork(t *testing.T) {
	w := orcaWorld(t)
	repo := newRepo(t)
	wt := filepath.Join(filepath.Dir(repo), filepath.Base(repo)+"-wt")
	git(t, repo, "worktree", "add", "-q", "-b", "issue/6-x", wt)
	write(t, filepath.Join(wt, "new.txt"), "x")
	r := w.dyna(noCwd, "session", "close", wt, "--repo", repo, "--json")
	if r.code != 1 || !strings.Contains(r.stderr, "没提交的改动") {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("removed anyway")
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestOpenAndChatWithTierPassResolvedOptionsAndAllowOverrides(t *testing.T) {
	// 1. session open --tier t2 passes tier provider/model/effort to orca worktree create.
	w := orcaWorld(t)
	repo := newRepo(t)
	write(t, filepath.Join(w.env["IDEA_LOOP_HOME"], "env.json"),
		`{"tier.t2":"antigravity:gemini-helium:high","design.agent":"claude","design.model":"claude-opus-5-5","design.effort":"low"}`+"\n")
	ws := "/ws/20-tier"
	w.answer("worktree-create", map[string]any{
		"worktree": orcaRow(ws, "issue/20-tier", "20-tier", "in-progress"),
		"launch":   map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-t2"}},
	}, 0)
	w.answer("worktree-set", map[string]any{"worktree": orcaRow(ws, "issue/20-tier", "20-tier", "in-progress")}, 0)

	r := w.dyna(noCwd, "session", "open", "--repo", repo, "--name", "20-tier", "--tier", "t2", "--prompt", "do #20", "--json")
	if r.code != 0 {
		t.Fatalf("open --tier t2: %+v", r)
	}
	wantOpen := [][]string{
		{"worktree", "create", "--repo", "path:" + repo, "--name", "20-tier", "--no-parent",
			"--agent", "antigravity", "--surface", "chat", "--model", "gemini-helium", "--effort", "high", "--prompt", "do #20", "--json"},
	}
	if got := w.calls(); !reflect.DeepEqual(got, wantOpen) {
		t.Fatalf("open calls:\n%q\nwant\n%q", got, wantOpen)
	}

	// 2. session open --tier t2 --effort medium overrides only effort; --group in-design does not leak design.* over --tier.
	w2 := orcaWorld(t)
	write(t, filepath.Join(w2.env["IDEA_LOOP_HOME"], "env.json"),
		`{"tier.t2":"antigravity:gemini-helium","design.agent":"claude","design.model":"claude-opus-5-5","design.effort":"high"}`+"\n")
	w2.answer("worktree-create", map[string]any{
		"worktree": orcaRow(ws, "issue/21-design-tier", "21-design-tier", "status-7"),
		"launch":   map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-dt"}},
	}, 0)
	w2.answer("worktree-set", map[string]any{"worktree": orcaRow(ws, "issue/21-design-tier", "21-design-tier", "status-7")}, 0)

	r = w2.dyna(noCwd, "session", "open", "--repo", repo, "--name", "21-design-tier", "--group", "in-design", "--tier", "t2", "--prompt", "design #21", "--json")
	if r.code != 0 {
		t.Fatalf("open in-design --tier t2: %+v", r)
	}
	wantDesignTier := [][]string{
		{"worktree", "create", "--repo", "path:" + repo, "--name", "21-design-tier", "--no-parent",
			"--agent", "antigravity", "--surface", "chat", "--model", "gemini-helium", "--prompt", "design #21", "--json"},
		{"worktree", "set", "--worktree", "path:" + ws, "--workspace-status", "status-7", "--json"},
	}
	if got := w2.calls(); !reflect.DeepEqual(got, wantDesignTier) {
		t.Fatalf("in-design + --tier calls:\n%q\nwant\n%q", got, wantDesignTier)
	}

	// 3. session open --tier t2 --effort medium overrides only effort.
	w3 := orcaWorld(t)
	write(t, filepath.Join(w3.env["IDEA_LOOP_HOME"], "env.json"), `{"tier.t2":"antigravity:gemini-helium:high"}`+"\n")
	w3.answer("worktree-create", map[string]any{
		"worktree": orcaRow(ws, "issue/22-ovr", "22-ovr", "in-progress"),
		"launch":   map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-ovr"}},
	}, 0)
	r = w3.dyna(noCwd, "session", "open", "--repo", repo, "--name", "22-ovr", "--tier", "t2", "--effort", "medium", "--prompt", "do #22", "--json")
	if r.code != 0 {
		t.Fatalf("open --tier t2 --effort medium: %+v", r)
	}
	wantOpenOvr := [][]string{
		{"worktree", "create", "--repo", "path:" + repo, "--name", "22-ovr", "--no-parent",
			"--agent", "antigravity", "--surface", "chat", "--model", "gemini-helium", "--effort", "medium", "--prompt", "do #22", "--json"},
	}
	if got := w3.calls(); !reflect.DeepEqual(got, wantOpenOvr) {
		t.Fatalf("open override calls:\n%q\nwant\n%q", got, wantOpenOvr)
	}

	// 4. session chat --tier t2 passes tier triple, and --agent claude overrides only agent.
	w4 := orcaWorld(t)
	write(t, filepath.Join(w4.env["IDEA_LOOP_HOME"], "env.json"), `{"tier.t2":"antigravity:gemini-helium:high"}`+"\n")
	w4.answer("agent-launch", map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-c1"}}, 0)
	r = w4.dyna(noCwd, "session", "chat", "--workspace", ws, "--tier", "t2", "--prompt", "hello", "--json")
	if r.code != 0 {
		t.Fatalf("chat --tier t2: %+v", r)
	}
	wantChat := [][]string{
		{"agent", "launch", "--agent", "antigravity", "--worktree", "path:" + ws, "--surface", "chat",
			"--model", "gemini-helium", "--effort", "high", "--prompt", "hello", "--json"},
	}
	if got := w4.calls(); !reflect.DeepEqual(got, wantChat) {
		t.Fatalf("chat calls:\n%q\nwant\n%q", got, wantChat)
	}

	w5 := orcaWorld(t)
	write(t, filepath.Join(w5.env["IDEA_LOOP_HOME"], "env.json"), `{"tier.t2":"antigravity:gemini-helium:high"}`+"\n")
	w5.answer("agent-launch", map[string]any{"outcome": map[string]any{"kind": "structured", "sessionId": "sess-c2"}}, 0)
	r = w5.dyna(noCwd, "session", "chat", "--workspace", ws, "--tier", "t2", "--agent", "claude", "--prompt", "hello", "--json")
	if r.code != 0 {
		t.Fatalf("chat --tier t2 --agent claude: %+v", r)
	}
	wantChatOvr := [][]string{
		{"agent", "launch", "--agent", "claude", "--worktree", "path:" + ws, "--surface", "chat",
			"--model", "gemini-helium", "--effort", "high", "--prompt", "hello", "--json"},
	}
	if got := w5.calls(); !reflect.DeepEqual(got, wantChatOvr) {
		t.Fatalf("chat override calls:\n%q\nwant\n%q", got, wantChatOvr)
	}

	// 5. Invalid --tier fails before calling orca.
	w6 := orcaWorld(t)
	if r := w6.dyna(noCwd, "session", "chat", "--workspace", ws, "--tier", "t9", "--prompt", "hi", "--json"); r.code != 1 || !strings.Contains(r.stderr, "t9") || len(w6.calls()) != 0 {
		t.Fatalf("invalid tier in chat: %+v %q", r, w6.calls())
	}
	if r := w6.dyna(noCwd, "session", "open", "--repo", repo, "--name", "bad", "--tier", "t9", "--prompt", "hi", "--json"); r.code != 1 || !strings.Contains(r.stderr, "t9") || len(w6.calls()) != 0 {
		t.Fatalf("invalid tier in open: %+v %q", r, w6.calls())
	}
}
