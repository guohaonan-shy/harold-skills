//go:build unix

package session_test

// Which console `dyna session` drives follows `dyna runtime`: the runtime this session is in, or the first one up its
// `基于：` chain with an implementation. A runtime with none is an error that says so; dyna never guesses its commands.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTheOrcaRuntimeByItsMarkerDrivesOrca(t *testing.T) {
	w := orcaWorld(t)
	w.answer("worktree-list", map[string]any{"worktrees": []any{}}, 0)
	w.answer("agent-list", map[string]any{"agents": []any{}}, 0)
	if r := w.dyna(noCwd, "session", "list", "--json"); r.code != 0 || len(w.calls()) != 2 {
		t.Fatalf("%+v %q", r, w.calls())
	}
}

func TestARuntimeBasedOnOrcaDrivesOrcaWithTheBasesGroupTable(t *testing.T) {
	child := "# orca-other\n\n标记：`ORCA_APP_VERSION` + `OTHER_AGENT`\n基于：orca\n\n## 会话管理\n\n- **列会话**：同 `orca`\n"
	w := newWorld(t, map[string]string{"orca.md": orcaMD, "orca-other.md": child}, map[string]string{"ORCA_APP_VERSION": "1", "OTHER_AGENT": "1"})
	if r := w.dyna(noCwd, "runtime", "name"); strings.TrimSpace(r.stdout) != "orca-other" {
		t.Fatalf("not in the derived runtime: %+v", r)
	}
	w.answer("worktree-set", map[string]any{"worktree": orcaRow("/ws/x", "x", "x", "status-7")}, 0)
	r := w.dyna(noCwd, "session", "set", "--workspace", "/ws/x", "--group", "in-design", "--json")
	if r.code != 0 || len(w.calls()) != 1 || w.calls()[0][len(w.calls()[0])-2] != "status-7" {
		t.Fatalf("%+v %q", r, w.calls())
	}
}

func TestARuntimeWithoutAnImplementationSaysSoAndCallsNoConsole(t *testing.T) {
	desk := "# desk\n\n标记：没有\n\n## 会话管理\n\n- **列会话**：`mcp__sessions__list`\n"
	w := newWorld(t, map[string]string{"desk.md": desk, "orca.md": orcaMD}, nil)
	write(t, filepath.Join(w.env["IDEA_LOOP_HOME"], "env.json"), `{"runtime": "desk"}`+"\n")
	r := w.dyna(noCwd, "session", "list", "--json")
	if r.code != 1 || !strings.Contains(r.stderr, "desk") || !strings.Contains(r.stderr, "没有 dyna 的会话管理实现") || !strings.Contains(r.stderr, "orca") || len(w.calls()) != 0 {
		t.Fatalf("%+v %q", r, w.calls())
	}
}

func TestARuntimeDynaCannotTellIsAnErrorNotAGuess(t *testing.T) {
	w := newWorld(t, map[string]string{"orca.md": orcaMD}, nil)
	r := w.dyna(noCwd, "session", "list", "--json")
	if r.code != 1 || !strings.Contains(r.stderr, "认不出运行环境") || len(w.calls()) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestAForcedRuntimeWinsOverTheMarker(t *testing.T) {
	desk := "# desk\n\n标记：没有\n\n## 会话管理\n\n没有\n"
	w := newWorld(t, map[string]string{"desk.md": desk, "orca.md": orcaMD}, map[string]string{"ORCA_APP_VERSION": "1", "IDEA_LOOP_RUNTIME": "desk"})
	r := w.dyna(noCwd, "session", "list")
	if r.code != 1 || !strings.Contains(r.stderr, "「desk」") || len(w.calls()) != 0 {
		t.Fatalf("%+v", r)
	}
}
