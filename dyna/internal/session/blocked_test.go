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
		"--wait-repo", "harold-skills",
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
		WaitRepo   string `json:"waitRepo"`
		Reason     string `json:"reason"`
		HostAction string `json:"hostAction"`
		OnResume   string `json:"onResume"`
		BlockedAt  string `json:"blockedAt"`
	}
	decode(t, r, &got)
	if got.Workspace != "/ws/811" || got.SessionID != "sess-811" || got.Issue != "811" ||
		got.FromGroup != "in-progress" || got.WaitFor != "release" || got.WaitRepo != "harold-skills" ||
		got.Reason != "等发版后验证" || got.HostAction != "dyna setup" || got.OnResume != "验证新版本并标完成" {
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
	if len(stored.Entries) != 1 || stored.Entries[0]["fromGroup"] != "in-progress" || stored.Entries[0]["workspace"] != "/ws/811" || stored.Entries[0]["waitRepo"] != "harold-skills" {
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
		"--wait-repo", "harold-skills",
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
		"--wait-repo", "harold-skills",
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
		{"session", "block", "--workspace", "/ws/4", "--wait-for", "release", "--wait-repo", "harold-skills", "--on-resume", "x"},
		{"session", "block", "--workspace", "/ws/4", "--wait-for", "release", "--wait-repo", "harold-skills", "--reason", "r"},
		{"session", "block", "--workspace", "/ws/4", "--from", "blocked", "--wait-for", "release", "--wait-repo", "harold-skills", "--reason", "r", "--on-resume", "x"},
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
				"--wait-repo", "harold-skills",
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

func TestSessionBlockRequiresAndNormalizesWaitRepo(t *testing.T) {
	userHome := t.TempDir()
	w := orcaWorld(t, "HOME", userHome)
	regPath := filepath.Join(userHome, ".idea-loop", "blocked.json")

	for _, args := range [][]string{
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "release", "--reason", "等发版", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "release", "--wait-repo", "", "--reason", "等发版", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "release", "--wait-repo", "   ", "--reason", "等发版", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "release", "--wait-repo", "/", "--reason", "等发版", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "release", "--wait-repo", ".git", "--reason", "等发版", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "release", "--wait-repo", "owner/.git", "--reason", "等发版", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "release", "--wait-repo", "owner/.git/", "--reason", "等发版", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "release", "--wait-repo", "git@github.com:", "--reason", "等发版", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "external", "--wait-repo", "   ", "--reason", "等回复", "--on-resume", "继续", "--json"},
		{"session", "block", "--workspace", "/ws/a", "--wait-for", "other", "--wait-repo", ".git", "--reason", "等条件", "--on-resume", "继续", "--json"},
	} {
		r := w.dyna(noCwd, args...)
		if r.code == 0 || !strings.Contains(r.stderr, "--wait-repo") {
			t.Fatalf("args %v: want non-zero error mentioning --wait-repo, got %+v", args, r)
		}
		if len(w.calls()) != 0 {
			t.Fatalf("args %v: must not call console, got %q", args, w.calls())
		}
		if _, err := os.Stat(regPath); !os.IsNotExist(err) {
			t.Fatalf("args %v: must not write blocked.json", args)
		}
	}

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"short", "harold-skills", "harold-skills"},
		{"trimmed short", "  fish-agent  ", "fish-agent"},
		{"owner repo", "guohaonan-shy/harold-skills", "harold-skills"},
		{"owner repo trailing slash", "guohaonan-shy/harold-skills/", "harold-skills"},
		{"https git", "https://github.com/guohaonan-shy/harold-skills.git", "harold-skills"},
		{"https git trailing slash", "https://github.com/guohaonan-shy/harold-skills.git/", "harold-skills"},
		{"ssh git", "git@github.com:guohaonan-shy/harold-skills.git", "harold-skills"},
		{"ssh url", "ssh://git@github.com:22/guohaonan-shy/harold-skills.git", "harold-skills"},
	}
	for i, tc := range cases {
		homeDir := t.TempDir()
		wc := orcaWorld(t, "HOME", homeDir)
		ws := fmt.Sprintf("/ws/norm-%d", i)
		wc.answer("worktree-set", map[string]any{"worktree": orcaRow(ws, "issue/1", "app#1 A", "status-6")}, 0)
		r := wc.dyna(noCwd, "session", "block",
			"--workspace", ws,
			"--from", "in-progress",
			"--wait-for", "release",
			"--wait-repo", tc.raw,
			"--reason", "等发版",
			"--on-resume", "继续",
			"--json")
		if r.code != 0 {
			t.Fatalf("case %s (%q) failed: %+v", tc.name, tc.raw, r)
		}
		var got struct {
			WaitRepo string `json:"waitRepo"`
		}
		decode(t, r, &got)
		if got.WaitRepo != tc.want {
			t.Fatalf("case %s (%q): waitRepo = %q, want %q", tc.name, tc.raw, got.WaitRepo, tc.want)
		}

		rText := wc.dyna(noCwd, "session", "block",
			"--workspace", ws,
			"--from", "in-progress",
			"--wait-for", "release",
			"--wait-repo", tc.raw,
			"--reason", "等发版",
			"--on-resume", "继续")
		if rText.code != 0 {
			t.Fatalf("case %s text output failed: %+v", tc.name, rText)
		}
		wantTag := "[release:" + tc.want + "]"
		if !strings.Contains(rText.stdout, wantTag) {
			t.Fatalf("case %s text output %q missing %q", tc.name, rText.stdout, wantTag)
		}
	}
}

func TestSessionBlockedFiltersStrictlyByWaitRepoAndDisplaysTag(t *testing.T) {
	userHome := t.TempDir()
	w := orcaWorld(t, "HOME", userHome)
	regPath := filepath.Join(userHome, ".idea-loop", "blocked.json")

	write(t, regPath, `{
  "entries": [
    {
      "workspace": "/ws/legacy",
      "sessionId": "sess-legacy",
      "issue": "800",
      "fromGroup": "in-progress",
      "waitFor": "release",
      "reason": "存量旧记录",
      "onResume": "继续",
      "blockedAt": "2026-12-20T01:00:00Z"
    },
    {
      "workspace": "/ws/manual-owner-repo",
      "sessionId": "sess-manual",
      "issue": "878",
      "fromGroup": "in-progress",
      "waitFor": "release",
      "waitRepo": "guohaonan-shy/harold-skills",
      "reason": "手写 owner/repo 记录",
      "onResume": "继续",
      "blockedAt": "2026-12-21T01:00:00Z"
    }
  ]
}`+"\n")

	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/hs", "issue/877", "app#877", "status-6")}, 0)
	if r := w.dyna(noCwd, "session", "block",
		"--workspace", "/ws/hs",
		"--from", "in-progress",
		"--wait-for", "release",
		"--wait-repo", "guohaonan-shy/harold-skills",
		"--reason", "等 harold-skills 发版",
		"--on-resume", "继续",
		"--json"); r.code != 0 {
		t.Fatalf("block /ws/hs failed: %+v", r)
	}
	if r := w.dyna(noCwd, "session", "block",
		"--workspace", "/ws/fa",
		"--from", "in-progress",
		"--wait-for", "release",
		"--wait-repo", "fish-agent",
		"--reason", "等 fish-agent 发版",
		"--on-resume", "继续",
		"--json"); r.code != 0 {
		t.Fatalf("block /ws/fa failed: %+v", r)
	}

	rAll := w.dyna(noCwd, "session", "blocked", "--wait-for", "release", "--json")
	if rAll.code != 0 {
		t.Fatalf("blocked all failed: %+v", rAll)
	}
	var all struct {
		Entries []struct {
			Workspace string `json:"workspace"`
			WaitRepo  string `json:"waitRepo"`
		} `json:"entries"`
	}
	decode(t, rAll, &all)
	if len(all.Entries) != 4 {
		t.Fatalf("expected 4 release entries without --wait-repo, got %+v", all.Entries)
	}

	for _, args := range [][]string{
		{"session", "blocked", "--wait-for", "release", "--wait-repo", "harold-skills", "--json"},
		{"session", "blocked", "--wait-for", "release", "--wait-repo", "guohaonan-shy/harold-skills", "--json"},
		{"session", "blocked", "--wait-repo", "git@github.com:guohaonan-shy/harold-skills.git", "--json"},
	} {
		r := w.dyna(noCwd, args...)
		if r.code != 0 {
			t.Fatalf("args %v failed: %+v", args, r)
		}
		var got struct {
			Entries []struct {
				Workspace string `json:"workspace"`
				WaitRepo  string `json:"waitRepo"`
			} `json:"entries"`
		}
		decode(t, r, &got)
		if len(got.Entries) != 2 || got.Entries[0].Workspace != "/ws/manual-owner-repo" || got.Entries[1].Workspace != "/ws/hs" {
			t.Fatalf("args %v: got %+v, want [/ws/manual-owner-repo, /ws/hs]", args, got.Entries)
		}
		if got.Entries[1].WaitRepo != "harold-skills" {
			t.Fatalf("expected normalized waitRepo harold-skills, got %q", got.Entries[1].WaitRepo)
		}
	}

	rText := w.dyna(noCwd, "session", "blocked", "--wait-for", "release")
	if rText.code != 0 {
		t.Fatalf("blocked text failed: %+v", rText)
	}
	if !strings.Contains(rText.stdout, "[release:harold-skills]") || !strings.Contains(rText.stdout, "[release]") {
		t.Fatalf("blocked text missing expected wait tags: %q", rText.stdout)
	}

	for _, bad := range []string{"", "   ", "/", ".git", "owner/.git"} {
		rBad := w.dyna(noCwd, "session", "blocked", "--wait-repo", bad, "--json")
		if rBad.code == 0 || !strings.Contains(rBad.stderr, "--wait-repo") {
			t.Fatalf("blocked --wait-repo %q: want error, got %+v", bad, rBad)
		}
	}
}

func TestSessionBlockExternalOptionalClearsWaitRepoAndUnblockPreservesIt(t *testing.T) {
	userHome := t.TempDir()
	w := orcaWorld(t, "HOME", userHome)
	regPath := filepath.Join(userHome, ".idea-loop", "blocked.json")
	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/hs", "issue/877", "app#877", "status-6")}, 0)

	if r := w.dyna(noCwd, "session", "block",
		"--workspace", "/ws/hs",
		"--from", "in-progress",
		"--wait-for", "release",
		"--wait-repo", "harold-skills",
		"--reason", "等发版",
		"--on-resume", "继续",
		"--json"); r.code != 0 {
		t.Fatalf("initial release block failed: %+v", r)
	}
	if r := w.dyna(noCwd, "session", "block",
		"--workspace", "/ws/keep",
		"--from", "in-review",
		"--wait-for", "release",
		"--wait-repo", "https://github.com/guohaonan-shy/harold-skills.git",
		"--reason", "等发版",
		"--on-resume", "继续",
		"--json"); r.code != 0 {
		t.Fatalf("second release block failed: %+v", r)
	}

	rExt := w.dyna(noCwd, "session", "block",
		"--workspace", "/ws/hs",
		"--from", "in-progress",
		"--wait-for", "external",
		"--reason", "等同事回复",
		"--on-resume", "继续",
		"--json")
	if rExt.code != 0 {
		t.Fatalf("external re-block failed: %+v", rExt)
	}
	if strings.Contains(rExt.stdout, "waitRepo") {
		t.Fatalf("expected waitRepo omitted from external re-block JSON, got %s", rExt.stdout)
	}
	raw, err := os.ReadFile(regPath)
	if err != nil {
		t.Fatal(err)
	}
	var stored struct {
		Entries []map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	for _, e := range stored.Entries {
		if e["workspace"] == "/ws/hs" {
			if _, has := e["waitRepo"]; has {
				t.Fatalf("expected waitRepo omitted from stored /ws/hs entry, got %+v", e)
			}
		}
	}

	rOther := w.dyna(noCwd, "session", "block",
		"--workspace", "/ws/other",
		"--from", "in-progress",
		"--wait-for", "other",
		"--reason", "等其他条件",
		"--on-resume", "继续",
		"--json")
	if rOther.code != 0 || strings.Contains(rOther.stdout, "waitRepo") {
		t.Fatalf("other block failed or leaked waitRepo: %+v", rOther)
	}

	rUnblock := w.dyna(noCwd, "session", "unblock", "--workspace", "/ws/keep", "--json")
	if rUnblock.code != 0 {
		t.Fatalf("unblock /ws/keep failed: %+v", rUnblock)
	}
	var unblocked struct {
		Removed bool `json:"removed"`
		Entry   struct {
			WaitRepo string `json:"waitRepo"`
		} `json:"entry"`
	}
	decode(t, rUnblock, &unblocked)
	if !unblocked.Removed || unblocked.Entry.WaitRepo != "harold-skills" {
		t.Fatalf("expected unblock to preserve waitRepo=harold-skills, got %+v", unblocked)
	}
}
