package part

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/console"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

type fakeConsole struct {
	chatOpts    console.ChatOptions
	chatSession console.Session
	chatErr     error

	sentSession string
	sentText    string
	sentResult  console.Sent
	sendErr     error
}

func (f *fakeConsole) Open(console.OpenOptions) (console.Opened, error) {
	return console.Opened{}, nil
}
func (f *fakeConsole) Chat(o console.ChatOptions) (console.Session, error) {
	f.chatOpts = o
	return f.chatSession, f.chatErr
}
func (f *fakeConsole) Send(session, text string) (console.Sent, error) {
	f.sentSession, f.sentText = session, text
	return f.sentResult, f.sendErr
}
func (f *fakeConsole) Wait(string, time.Duration) (console.Waited, error) {
	return console.Waited{}, nil
}
func (f *fakeConsole) Read(string, int) (console.Transcript, error)  { return console.Transcript{}, nil }
func (f *fakeConsole) List(string, int) ([]console.Workspace, error) { return nil, nil }
func (f *fakeConsole) Set(string, string, string) (console.Workspace, error) {
	return console.Workspace{}, nil
}
func (f *fakeConsole) Close(io.Writer, string, string, bool, bool) error { return nil }

func run(d Deps, args ...string) (string, error) {
	cmd := Command(d)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestStartOpensFocusedChildSessionAndFinishHandsOffToParent(t *testing.T) {
	dir := t.TempDir()
	canvasPath := filepath.Join(dir, "docs", "design", "tmp", "checkout", "canvas", "v2.html")
	fc := &fakeConsole{
		chatSession: console.Session{ID: "child-123"},
		sentResult:  console.Sent{Session: "parent-999", Request: "req-42"},
	}
	deps := Deps{
		Env: func(k string) string {
			if k == "ORCA_AGENT_SESSION_ID" {
				return "parent-999"
			}
			return ""
		},
		Cwd: dir,
		Picker: func(home.Env, string) (console.Console, string, error) {
			return fc, "orca", nil
		},
		Now: func() time.Time { return time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC) },
	}

	out, err := run(deps, "start",
		"--part", "Score Card Motion",
		"--kind", "motion",
		"--design", "checkout",
		"--canvas", canvasPath,
		"--block", "checkout-summary--desktop",
		"--json",
	)
	if err != nil {
		t.Fatalf("start failed: %v", err)
	}
	var startRes StartResult
	if err := json.Unmarshal([]byte(out), &startRes); err != nil {
		t.Fatalf("unmarshal start: %v (%s)", err, out)
	}
	if startRes.Mode != "child-session" || startRes.SessionID != "child-123" {
		t.Fatalf("unexpected start result: %+v", startRes)
	}
	if !fc.chatOpts.Focus || fc.chatOpts.Workspace != dir || !strings.Contains(fc.chatOpts.Prompt, "/design-studio:polish-details") {
		t.Fatalf("unexpected chat call: %+v", fc.chatOpts)
	}
	if _, err := os.Stat(startRes.BriefPath); err != nil {
		t.Fatalf("brief.json missing: %v", err)
	}

	snippetPath := filepath.Join(filepath.Dir(startRes.BriefPath), "snippet.html")
	out, err = run(deps, "finish",
		"--brief", startRes.BriefPath,
		"--quote", "这个缓动刚好",
		"--summary", "入场改为 220ms cubic-bezier(0.2, 0.8, 0.2, 1)",
		"--snippet", snippetPath,
		"--json",
	)
	if err != nil {
		t.Fatalf("finish failed: %v", err)
	}
	var finishRes FinishResult
	if err := json.Unmarshal([]byte(out), &finishRes); err != nil {
		t.Fatalf("unmarshal finish: %v (%s)", err, out)
	}
	if !finishRes.HandedOff || finishRes.ParentSession != "parent-999" || finishRes.RequestID != "req-42" {
		t.Fatalf("unexpected finish result: %+v", finishRes)
	}
	if fc.sentSession != "parent-999" || !strings.Contains(fc.sentText, startRes.ResultPath) || !strings.Contains(fc.sentText, "checkout-summary--desktop") {
		t.Fatalf("unexpected handoff message: session=%q text=%q", fc.sentSession, fc.sentText)
	}
	rawResult, err := os.ReadFile(startRes.ResultPath)
	if err != nil {
		t.Fatalf("result.json missing: %v", err)
	}
	var doc Result
	if err := json.Unmarshal(rawResult, &doc); err != nil {
		t.Fatalf("unmarshal result.json: %v", err)
	}
	if doc.Kind != "motion" || doc.Quote != "这个缓动刚好" || doc.Snippet != snippetPath {
		t.Fatalf("unexpected result.json: %+v", doc)
	}
}

func TestStartFallsBackToInlineWhenRuntimeHasNoConsole(t *testing.T) {
	dir := t.TempDir()
	deps := Deps{
		Env: func(string) string { return "" },
		Cwd: dir,
		Picker: func(home.Env, string) (console.Console, string, error) {
			return nil, "", errors.New("运行环境不支持")
		},
	}
	out, err := run(deps, "start", "--part", "按钮圆角", "--json")
	if err != nil {
		t.Fatalf("start should degrade cleanly, got: %v", err)
	}
	var res StartResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if res.Mode != "inline-fallback" || !strings.Contains(res.Reason, "不支持") {
		t.Fatalf("expected inline-fallback, got: %+v", res)
	}
	if _, err := os.Stat(res.BriefPath); err != nil {
		t.Fatalf("brief.json should still be written: %v", err)
	}
}

func TestStartUsesDesignEnvModelAndPartEffortWithFlagOverride(t *testing.T) {
	dir := t.TempDir()
	homeDir := t.TempDir()
	envJSON := `{"design.agent": "antigravity", "design.model": "claude-opus-5-5", "design.effort": "high", "design.part.effort": "medium"}`
	if err := os.WriteFile(filepath.Join(homeDir, "env.json"), []byte(envJSON+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fc := &fakeConsole{chatSession: console.Session{ID: "child-env"}}
	deps := Deps{
		Env: func(k string) string {
			if k == "IDEA_LOOP_HOME" {
				return homeDir
			}
			return ""
		},
		Cwd: dir,
		Picker: func(home.Env, string) (console.Console, string, error) {
			return fc, "orca", nil
		},
	}

	if _, err := run(deps, "start", "--part", "Button", "--json"); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	if fc.chatOpts.Agent != "antigravity" || fc.chatOpts.Model != "claude-opus-5-5" || fc.chatOpts.Effort != "medium" {
		t.Fatalf("want env defaults (antigravity/claude-opus-5-5/medium), got %+v", fc.chatOpts)
	}

	if _, err := run(deps, "start", "--part", "Button", "--effort", "high", "--json"); err != nil {
		t.Fatalf("start override failed: %v", err)
	}
	if fc.chatOpts.Effort != "high" || fc.chatOpts.Model != "claude-opus-5-5" {
		t.Fatalf("want flag override effort=high, got %+v", fc.chatOpts)
	}
}
