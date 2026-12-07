package trace_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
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
