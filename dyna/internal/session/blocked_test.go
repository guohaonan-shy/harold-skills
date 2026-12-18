//go:build unix

package session_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
)

func TestBlockedGroupMapsFromDynaEnvAndSupportsSetListOpen(t *testing.T) {
	w := orcaWorld(t)
	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", "status-6")}, 0)
	r := w.dyna(noCwd, "session", "set", "--workspace", "/ws/x", "--group", "blocked", "--json")
	wantDefault := [][]string{{"worktree", "set", "--worktree", "path:/ws/x", "--workspace-status", "status-6", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w.calls(), wantDefault) || !strings.Contains(r.stdout, `"group": "blocked"`) {
		t.Fatalf("default blocked set: %+v %q", r, w.calls())
	}

	w2 := orcaWorld(t)
	write(t, filepath.Join(w2.env["IDEA_LOOP_HOME"], "env.json"), `{"orca.status.blocked": "status-99"}`+"\n")
	w2.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", "status-99")}, 0)
	r = w2.dyna(noCwd, "session", "set", "--workspace", "/ws/x", "--group", "blocked", "--json")
	wantCustom := [][]string{{"worktree", "set", "--worktree", "path:/ws/x", "--workspace-status", "status-99", "--json"}}
	if r.code != 0 || !reflect.DeepEqual(w2.calls(), wantCustom) || !strings.Contains(r.stdout, `"group": "blocked"`) {
		t.Fatalf("custom blocked set: %+v %q", r, w2.calls())
	}

	w2.answer("worktree-list", map[string]any{"worktrees": []any{
		orcaRow("/ws/custom", "issue/9-a", "app#9 A", "status-99"),
		orcaRow("/ws/old", "issue/6-b", "app#6 B", "status-6"),
	}}, 0)
	w2.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	r = w2.dyna(noCwd, "session", "list", "--group", "blocked", "--json")
	if r.code != 0 {
		t.Fatalf("custom blocked list: %+v", r)
	}
	var listed struct {
		Workspaces []struct{ Path, Group, Status string }
	}
	decode(t, r, &listed)
	if len(listed.Workspaces) != 1 || listed.Workspaces[0].Path != "/ws/custom" || listed.Workspaces[0].Group != "blocked" {
		t.Fatalf("custom blocked list: %+v", listed.Workspaces)
	}

	w3 := orcaWorld(t, "IDEA_LOOP_ORCA_STATUS_BLOCKED", "status-15")
	write(t, filepath.Join(w3.env["IDEA_LOOP_HOME"], "env.json"), `{"orca.status.blocked": "status-99"}`+"\n")
	repo := newRepo(t)
	w3.answer("worktree-create", map[string]any{"worktree": orcaRow("/ws/open-b", "issue/15-b", "15-b", "in-progress")}, 0)
	w3.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/open-b", "issue/15-b", "15-b", "status-15")}, 0)
	r = w3.dyna(noCwd, "session", "open", "--repo", repo, "--name", "15-b", "--group", "blocked", "--json")
	if r.code != 0 || !strings.Contains(r.stdout, `"group": "blocked"`) {
		t.Fatalf("open blocked with env override: %+v %q", r, w3.calls())
	}
	wantOpenSet := []string{"worktree", "set", "--worktree", "path:/ws/open-b", "--workspace-status", "status-15", "--json"}
	if calls := w3.calls(); len(calls) != 2 || !reflect.DeepEqual(calls[1], wantOpenSet) {
		t.Fatalf("open blocked calls: %q", calls)
	}
}

func TestSessionBlockMovesToBlockedAndWritesRegistryAtomically(t *testing.T) {
	userHome := t.TempDir()
	w := orcaWorld(t, "HOME", userHome, "ORCA_AGENT_SESSION_ID", "sess-811")
	row := orcaRow("/ws/811", "issue/811-blocked", "app#811 Blocked", "in-progress")
	row["linkedIssue"] = 811
	w.answer("worktree-list", map[string]any{"worktrees": []any{row}}, 0)
	w.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/811", "issue/811-blocked", "app#811 Blocked", "status-6")}, 0)

	r := w.dyna(noCwd, "session", "block",
		"--workspace", "/ws/811",
		"--wait-for", "release",
		"--reason", "等发版后验证",
		"--host-action", "dyna setup",
		"--on-resume", "验证新版本并标完成",
		"--json")
	if r.code != 0 {
		t.Fatalf("block failed: %+v", r)
	}

	calls := w.calls()
	wantSet := []string{"worktree", "set", "--worktree", "path:/ws/811", "--workspace-status", "status-6", "--json"}
	if len(calls) < 1 || !reflect.DeepEqual(calls[len(calls)-1], wantSet) {
		t.Fatalf("calls = %q, want last %q", calls, wantSet)
	}

	var got struct {
		Workspace  string `json:"workspace"`
		SessionID  string `json:"sessionId"`
		Issue      string `json:"issue"`
		FromGroup  string `json:"fromGroup"`
		WaitFor    string `json:"waitFor"`
		Reason     string `json:"reason"`
		HostAction string `json:"hostAction"`
		OnResume   string `json:"onResume"`
		BlockedAt  string `json:"blockedAt"`
	}
	decode(t, r, &got)
	if got.Workspace != "/ws/811" || got.SessionID != "sess-811" || got.Issue != "811" ||
		got.FromGroup != "in-progress" || got.WaitFor != "release" || got.Reason != "等发版后验证" ||
		got.HostAction != "dyna setup" || got.OnResume != "验证新版本并标完成" {
		t.Fatalf("unexpected block output: %+v", got)
	}
	if _, err := time.Parse(time.RFC3339, got.BlockedAt); err != nil {
		t.Fatalf("blockedAt not RFC3339: %q (%v)", got.BlockedAt, err)
	}

	regPath := filepath.Join(userHome, ".idea-loop", "blocked.json")
	raw, err := os.ReadFile(regPath)
	if err != nil {
		t.Fatalf("read blocked.json: %v", err)
	}
	var stored struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("unmarshal blocked.json: %v", err)
	}
	if len(stored.Entries) != 1 || stored.Entries[0]["fromGroup"] != "in-progress" || stored.Entries[0]["workspace"] != "/ws/811" {
		t.Fatalf("unexpected stored entries: %+v", stored.Entries)
	}

	dirEntries, err := os.ReadDir(filepath.Dir(regPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range dirEntries {
		if strings.HasSuffix(de.Name(), ".tmp") {
			t.Fatalf("leftover temp file: %s", de.Name())
		}
	}

	wTitle := orcaWorld(t, "HOME", t.TempDir())
	wTitle.answer("worktree-list", map[string]any{"worktrees": []any{
		orcaRow("/ws/42", "issue/42-demo", "app#42 Demo", "in-review"),
	}}, 0)
	wTitle.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	wTitle.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/42", "issue/42-demo", "app#42 Demo", "status-6")}, 0)
	r = wTitle.dyna("/ws/42", "session", "block",
		"--wait-for", "other",
		"--reason", "等待外部条件",
		"--on-resume", "继续推进",
		"--json")
	if r.code != 0 {
		t.Fatalf("block with cwd default failed: %+v", r)
	}
	var gotTitle struct {
		Workspace string `json:"workspace"`
		Issue     string `json:"issue"`
		FromGroup string `json:"fromGroup"`
	}
	decode(t, r, &gotTitle)
	if gotTitle.Workspace != "/ws/42" || gotTitle.Issue != "42" || gotTitle.FromGroup != "in-review" {
		t.Fatalf("unexpected cwd/title block output: %+v", gotTitle)
	}
}

func TestSessionBlockIdempotentUpdateRefusesCorruptAndRollbacksOnConsoleError(t *testing.T) {
	userHome := t.TempDir()
	w := orcaWorld(t, "HOME", userHome, "ORCA_AGENT_SESSION_ID", "sess-1")
	regPath := filepath.Join(userHome, ".idea-loop", "blocked.json")
	write(t, regPath, `{
  "entries": [
    {
      "workspace": "/ws/1",
      "sessionId": "sess-1",
      "issue": "10",
      "fromGroup": "in-progress",
      "waitFor": "release",
      "reason": "old reason",
      "onResume": "old resume",
      "blockedAt": "2026-12-17T01:00:00Z"
    }
  ]
}`+"\n")
	w.answer("worktree-list", map[string]any{"worktrees": []any{
		orcaRow("/ws/1", "issue/10-a", "app#10 A", "status-6"),
	}}, 0)
	w.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/1", "issue/10-a", "app#10 A", "status-6")}, 0)

	r := w.dyna(noCwd, "session", "block",
		"--workspace", "/ws/1",
		"--wait-for", "external",
		"--reason", "new reason",
		"--on-resume", "new resume",
		"--json")
	if r.code != 0 {
		t.Fatalf("idempotent update failed: %+v", r)
	}
	var updated struct {
		FromGroup string `json:"fromGroup"`
		WaitFor   string `json:"waitFor"`
		Reason    string `json:"reason"`
		OnResume  string `json:"onResume"`
	}
	decode(t, r, &updated)
	if updated.FromGroup != "in-progress" || updated.WaitFor != "external" || updated.Reason != "new reason" || updated.OnResume != "new resume" {
		t.Fatalf("unexpected updated entry: %+v", updated)
	}

	userHome2 := t.TempDir()
	w2 := orcaWorld(t, "HOME", userHome2)
	w2.answer("worktree-list", map[string]any{"worktrees": []any{
		orcaRow("/ws/2", "issue/20-b", "app#20 B", "status-6"),
	}}, 0)
	w2.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	r = w2.dyna(noCwd, "session", "block",
		"--workspace", "/ws/2",
		"--wait-for", "release",
		"--reason", "wait",
		"--on-resume", "resume",
		"--json")
	if r.code == 0 || !strings.Contains(r.stderr, "--from") {
		t.Fatalf("expected error requiring --from, got %+v", r)
	}
	if _, err := os.Stat(filepath.Join(userHome2, ".idea-loop", "blocked.json")); !os.IsNotExist(err) {
		t.Fatalf("blocked.json should not be created on refused block")
	}

	userHome3 := t.TempDir()
	w3 := orcaWorld(t, "HOME", userHome3)
	w3.answer("worktree-list", map[string]any{"worktrees": []any{
		orcaRow("/ws/3", "issue/30-c", "app#30 C", "in-progress"),
	}}, 0)
	w3.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	w3.refuse("worktree-set", "boom", "orca down")
	r = w3.dyna(noCwd, "session", "block",
		"--workspace", "/ws/3",
		"--wait-for", "release",
		"--reason", "wait",
		"--on-resume", "resume",
		"--json")
	if r.code == 0 {
		t.Fatalf("expected error on console failure, got %+v", r)
	}
	if _, err := os.Stat(filepath.Join(userHome3, ".idea-loop", "blocked.json")); !os.IsNotExist(err) {
		t.Fatalf("blocked.json should not be written when console Set fails")
	}

	w4 := orcaWorld(t, "HOME", t.TempDir())
	for _, args := range [][]string{
		{"session", "block", "--workspace", "/ws/4", "--wait-for", "bogus", "--reason", "r", "--on-resume", "x"},
		{"session", "block", "--workspace", "/ws/4", "--wait-for", "release", "--on-resume", "x"},
		{"session", "block", "--workspace", "/ws/4", "--wait-for", "release", "--reason", "r"},
		{"session", "block", "--workspace", "/ws/4", "--from", "blocked", "--wait-for", "release", "--reason", "r", "--on-resume", "x"},
	} {
		r = w4.dyna(noCwd, args...)
		if r.code == 0 || len(w4.calls()) != 0 {
			t.Fatalf("args %v: want refusal without console calls, got %+v %q", args, r, w4.calls())
		}
	}
}

func TestSessionBlockedListsSortedAndFiltersByWaitFor(t *testing.T) {
	userHome := t.TempDir()
	w := orcaWorld(t, "HOME", userHome)

	r := w.dyna(noCwd, "session", "blocked", "--json")
	if r.code != 0 {
		t.Fatalf("blocked on missing file: %+v", r)
	}
	var empty struct {
		Entries []map[string]any `json:"entries"`
	}
	decode(t, r, &empty)
	if empty.Entries == nil || len(empty.Entries) != 0 {
		t.Fatalf("expected empty non-nil entries, got %+v", empty)
	}

	regPath := filepath.Join(userHome, ".idea-loop", "blocked.json")
	write(t, regPath, `{
  "entries": [
    {
      "workspace": "/ws/ext",
      "sessionId": "sess-ext",
      "issue": "2",
      "fromGroup": "in-review",
      "waitFor": "external",
      "reason": "等同事回复",
      "onResume": "继续 review",
      "blockedAt": "2026-12-17T08:00:00Z"
    },
    {
      "workspace": "/ws/rel",
      "sessionId": "sess-rel",
      "issue": "1",
      "fromGroup": "in-progress",
      "waitFor": "release",
      "reason": "等发版",
      "hostAction": "dyna setup",
      "onResume": "验新版",
      "blockedAt": "2026-12-17T06:00:00Z"
    }
  ]
}`+"\n")

	r = w.dyna(noCwd, "session", "blocked", "--json")
	if r.code != 0 {
		t.Fatalf("blocked list failed: %+v", r)
	}
	var all struct {
		Entries []struct {
			Workspace string `json:"workspace"`
			WaitFor   string `json:"waitFor"`
		} `json:"entries"`
	}
	decode(t, r, &all)
	if len(all.Entries) != 2 || all.Entries[0].Workspace != "/ws/rel" || all.Entries[1].Workspace != "/ws/ext" {
		t.Fatalf("expected sorted 2 entries, got %+v", all.Entries)
	}

	r = w.dyna(noCwd, "session", "blocked", "--wait-for", "release", "--json")
	if r.code != 0 {
		t.Fatalf("blocked --wait-for release failed: %+v", r)
	}
	var filtered struct {
		Entries []struct {
			Workspace string `json:"workspace"`
			WaitFor   string `json:"waitFor"`
		} `json:"entries"`
	}
	decode(t, r, &filtered)
	if len(filtered.Entries) != 1 || filtered.Entries[0].Workspace != "/ws/rel" {
		t.Fatalf("expected 1 release entry, got %+v", filtered.Entries)
	}

	r = w.dyna(noCwd, "session", "blocked", "--wait-for", "invalid", "--json")
	if r.code == 0 {
		t.Fatalf("expected error on invalid --wait-for, got %+v", r)
	}
}

func TestSessionUnblockRestoresFromGroupSupportsToOverrideAndValidates(t *testing.T) {
	userHome := t.TempDir()
	w := orcaWorld(t, "HOME", userHome)
	regPath := filepath.Join(userHome, ".idea-loop", "blocked.json")
	write(t, regPath, `{
  "entries": [
    {
      "workspace": "/ws/811",
      "sessionId": "sess-811",
      "issue": "811",
      "fromGroup": "in-progress",
      "waitFor": "release",
      "reason": "等发版",
      "onResume": "验新版",
      "blockedAt": "2026-12-17T06:00:00Z"
    }
  ]
}`+"\n")
	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/811", "issue/811-a", "app#811 A", "in-progress")}, 0)

	r := w.dyna(noCwd, "session", "unblock", "--workspace", "/ws/811", "--json")
	if r.code != 0 {
		t.Fatalf("unblock failed: %+v", r)
	}
	wantSet := [][]string{{"worktree", "set", "--worktree", "path:/ws/811", "--workspace-status", "in-progress", "--json"}}
	if !reflect.DeepEqual(w.calls(), wantSet) {
		t.Fatalf("unblock calls = %q, want %q", w.calls(), wantSet)
	}
	raw, err := os.ReadFile(regPath)
	if err != nil {
		t.Fatal(err)
	}
	var after struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(raw, &after); err != nil {
		t.Fatal(err)
	}
	if len(after.Entries) != 0 {
		t.Fatalf("expected entry removed, got %+v", after.Entries)
	}

	w2 := orcaWorld(t, "HOME", userHome)
	w2.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/999", "issue/999", "app#999", "in-review")}, 0)
	r = w2.dyna(noCwd, "session", "unblock", "--workspace", "/ws/999", "--to", "in-review", "--json")
	if r.code != 0 {
		t.Fatalf("idempotent unblock with --to failed: %+v", r)
	}
	wantSet2 := [][]string{{"worktree", "set", "--worktree", "path:/ws/999", "--workspace-status", "in-review", "--json"}}
	if !reflect.DeepEqual(w2.calls(), wantSet2) {
		t.Fatalf("unblock --to calls = %q, want %q", w2.calls(), wantSet2)
	}

	w3 := orcaWorld(t, "HOME", userHome)
	r = w3.dyna(noCwd, "session", "unblock", "--workspace", "/ws/missing", "--json")
	if r.code == 0 || len(w3.calls()) != 0 {
		t.Fatalf("expected error for missing entry without --to, got %+v %q", r, w3.calls())
	}

	w4 := orcaWorld(t, "HOME", userHome)
	r = w4.dyna(noCwd, "session", "unblock", "--workspace", "/ws/999", "--to", "blocked", "--json")
	if r.code == 0 || len(w4.calls()) != 0 {
		t.Fatalf("expected error for --to blocked, got %+v %q", r, w4.calls())
	}

	userHome5 := t.TempDir()
	w5 := orcaWorld(t, "HOME", userHome5)
	regPath5 := filepath.Join(userHome5, ".idea-loop", "blocked.json")
	write(t, regPath5, `{"entries":[{"workspace":"/ws/5","sessionId":"s5","issue":"5","fromGroup":"in-progress","waitFor":"release","reason":"r","onResume":"x","blockedAt":"2026-12-17T06:00:00Z"}]}`+"\n")
	w5.refuse("worktree-set", "boom", "orca down")
	r = w5.dyna(noCwd, "session", "unblock", "--workspace", "/ws/5", "--json")
	if r.code == 0 {
		t.Fatalf("expected error on console failure during unblock, got %+v", r)
	}
	raw5, err := os.ReadFile(regPath5)
	if err != nil || !strings.Contains(string(raw5), "/ws/5") {
		t.Fatalf("blocked.json entry should remain intact after failed unblock: %s (%v)", string(raw5), err)
	}
}

func TestBlockedHelperProcess(t *testing.T) {
	if os.Getenv("DYNA_BLOCKED_HELPER") != "1" {
		return
	}
	sep := -1
	for i, arg := range os.Args {
		if arg == "--" {
			sep = i
			break
		}
	}
	if sep < 0 {
		os.Exit(2)
	}
	var out, errb bytes.Buffer
	code := app.Run(os.Args[sep+1:], app.IO{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Env:    os.Getenv,
		Cwd:    noCwd,
	})
	if out.Len() > 0 {
		_, _ = os.Stdout.Write(out.Bytes())
	}
	if errb.Len() > 0 {
		_, _ = os.Stderr.Write(errb.Bytes())
	}
	os.Exit(code)
}

func runBlockedSubprocess(t *testing.T, w *world, args ...string) (string, error) {
	t.Helper()
	cmdArgs := append([]string{"-test.run=^TestBlockedHelperProcess$", "--"}, args...)
	cmd := exec.Command(os.Args[0], cmdArgs...)
	env := append([]string(nil), os.Environ()...)
	env = append(env, "DYNA_BLOCKED_HELPER=1")
	for k, v := range w.env {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestSessionBlockAndUnblockConcurrentProcessesPreserveEntries(t *testing.T) {
	userHome := t.TempDir()
	w := orcaWorld(t, "HOME", userHome)
	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/any", "issue/1", "app#1", "status-6")}, 0)

	const total = 12
	errCh := make(chan error, total)
	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ws := fmt.Sprintf("/ws/c-%02d", i)
			out, err := runBlockedSubprocess(t, w,
				"session", "block",
				"--workspace", ws,
				"--from", "in-progress",
				"--issue", fmt.Sprintf("%d", 100+i),
				"--wait-for", "release",
				"--reason", fmt.Sprintf("wait-%02d", i),
				"--on-resume", fmt.Sprintf("resume-%02d", i),
				"--json",
			)
			if err != nil {
				errCh <- fmt.Errorf("block %s failed: %v\n%s", ws, err, out)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}

	regPath := filepath.Join(userHome, ".idea-loop", "blocked.json")
	readWorkspaces := func() map[string]bool {
		t.Helper()
		raw, err := os.ReadFile(regPath)
		if err != nil {
			t.Fatalf("read blocked.json: %v", err)
		}
		var data struct {
			Entries []struct {
				Workspace string `json:"workspace"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatalf("unmarshal blocked.json: %v\n%s", err, string(raw))
		}
		got := make(map[string]bool, len(data.Entries))
		for _, e := range data.Entries {
			got[e.Workspace] = true
		}
		return got
	}

	afterBlocks := readWorkspaces()
	if len(afterBlocks) != total {
		t.Fatalf("after concurrent blocks: got %d entries (%v), want %d", len(afterBlocks), afterBlocks, total)
	}
	for i := 0; i < total; i++ {
		ws := fmt.Sprintf("/ws/c-%02d", i)
		if !afterBlocks[ws] {
			t.Fatalf("missing entry %s after concurrent blocks", ws)
		}
	}

	errCh2 := make(chan error, total)
	for i := 0; i < total/2; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			ws := fmt.Sprintf("/ws/c-%02d", i)
			out, err := runBlockedSubprocess(t, w,
				"session", "unblock",
				"--workspace", ws,
				"--json",
			)
			if err != nil {
				errCh2 <- fmt.Errorf("unblock %s failed: %v\n%s", ws, err, out)
			}
		}(i)
		go func(i int) {
			defer wg.Done()
			ws := fmt.Sprintf("/ws/new-%02d", i)
			out, err := runBlockedSubprocess(t, w,
				"session", "block",
				"--workspace", ws,
				"--from", "in-review",
				"--issue", fmt.Sprintf("%d", 200+i),
				"--wait-for", "external",
				"--reason", fmt.Sprintf("ext-%02d", i),
				"--on-resume", fmt.Sprintf("continue-%02d", i),
				"--json",
			)
			if err != nil {
				errCh2 <- fmt.Errorf("interleaved block %s failed: %v\n%s", ws, err, out)
			}
		}(i)
	}
	wg.Wait()
	close(errCh2)
	for err := range errCh2 {
		t.Fatal(err)
	}

	afterMixed := readWorkspaces()
	want := make(map[string]bool, total)
	for i := total / 2; i < total; i++ {
		want[fmt.Sprintf("/ws/c-%02d", i)] = true
	}
	for i := 0; i < total/2; i++ {
		want[fmt.Sprintf("/ws/new-%02d", i)] = true
	}
	if !reflect.DeepEqual(afterMixed, want) {
		t.Fatalf("after interleaved block/unblock: got %v, want %v", afterMixed, want)
	}

	dirEntries, err := os.ReadDir(filepath.Dir(regPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range dirEntries {
		if strings.HasSuffix(de.Name(), ".tmp") {
			t.Fatalf("leftover temp file after concurrent writes: %s", de.Name())
		}
	}
}
