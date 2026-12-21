package acceptance

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/design/sweep"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// file is a well-formed acceptance result with nothing found; every test bends one thing of it.
func file(over map[string]any) map[string]any {
	f := map[string]any{
		"mode":     "每轮走查",
		"reason":   "",
		"reviewed": "0123456789abcdef0123456789abcdef01234567",
		"findings": []any{},
		"advice":   []any{},
		"sweep":    nil,
		"coverage": map[string]any{"walked": []any{"首页"}, "unreachable": []any{}, "human": []any{}, "notRun": []any{}},
		"draft":    nil,
		"files":    []any{},
	}
	for k, v := range over {
		if v == drop {
			delete(f, k)
			continue
		}
		f[k] = v
	}
	return f
}

var drop = &struct{}{}

func finding(kind string) map[string]any {
	return map[string]any{"kind": kind, "title": "点了提交没反应", "figure": "r1-submit.png"}
}

func coverage(unreachable, notRun []any) map[string]any {
	return map[string]any{"walked": []any{"首页"}, "unreachable": unreachable, "human": []any{"深色"}, "notRun": notRun}
}

func mustCompute(t *testing.T, v map[string]any, hasDesign bool) string {
	t.Helper()
	r, errs := Compute(v, hasDesign)
	if len(errs) > 0 {
		t.Fatalf("a well-formed file was refused: %v", errs)
	}
	return r
}

func TestNothingFoundAndEverythingWalkedIsPass(t *testing.T) {
	if r := mustCompute(t, file(nil), true); r != "pass" {
		t.Fatalf("result = %q, want pass", r)
	}
}

func TestOnlyAdviceIsStillPass(t *testing.T) {
	advice := []any{map[string]any{"state": "首页", "where": "首屏标题", "detail": "标题和副标题挤在一起", "why": "层级不清", "figure": "r1-advice-1.png"}}
	if r := mustCompute(t, file(map[string]any{"advice": advice}), true); r != "pass" {
		t.Fatalf("advice blocked the merge: result = %q, want pass", r)
	}
	// The one-line "no taste read this time" advice has only the words.
	if r := mustCompute(t, file(map[string]any{"advice": []any{map[string]any{"detail": "这次没看成审美"}}}), true); r != "pass" {
		t.Fatalf("result = %q, want pass", r)
	}
}

func TestEachOfTheThreeKindsOfFindingIsFail(t *testing.T) {
	for _, kind := range Kinds {
		v := file(map[string]any{"findings": []any{finding(kind)}, "coverage": coverage([]any{"弹层"}, []any{"手机宽"})})
		if r := mustCompute(t, v, true); r != "fail" {
			t.Fatalf("%s: result = %q, want fail (findings win over what was not walked)", kind, r)
		}
	}
}

func TestNotRunOrUnreachableWithNoFindingIsIncomplete(t *testing.T) {
	for name, cov := range map[string]map[string]any{
		"notRun":      coverage([]any{}, []any{"服务起不来"}),
		"unreachable": coverage([]any{"设置页"}, []any{}),
	} {
		if r := mustCompute(t, file(map[string]any{"coverage": cov}), true); r != "incomplete" {
			t.Fatalf("%s not empty: result = %q, want incomplete", name, r)
		}
	}
}

func TestHumanCellsAndTheSweepLineDoNotCount(t *testing.T) {
	v := file(map[string]any{"coverage": coverage([]any{}, []any{}), "sweep": "设计库 20 天没清扫"})
	if r := mustCompute(t, v, true); r != "pass" {
		t.Fatalf("result = %q, want pass", r)
	}
}

func TestNoDesignIsSkipped(t *testing.T) {
	if r := mustCompute(t, file(nil), false); r != "skipped" {
		t.Fatalf("result = %q, want skipped", r)
	}
}

func TestWhatTheAgentWroteInResultIsIgnored(t *testing.T) {
	v := file(map[string]any{"result": "pass", "coverage": coverage([]any{}, []any{"截图取不到"})})
	if r := mustCompute(t, v, true); r != "incomplete" {
		t.Fatalf("result = %q, want incomplete", r)
	}
}

func refused(t *testing.T, v map[string]any, parts ...string) {
	t.Helper()
	_, errs := Compute(v, true)
	for _, e := range errs {
		ok := true
		for _, p := range parts {
			ok = ok && strings.Contains(e, p)
		}
		if ok {
			return
		}
	}
	t.Fatalf("want an error naming %v, got %v", parts, errs)
}

func TestAFindingKindOutsideTheThreeIsRefused(t *testing.T) {
	refused(t, file(map[string]any{"findings": []any{finding("不好看")}}), "findings[0].kind", "不好看")
	refused(t, file(map[string]any{"findings": []any{finding("跟定稿对不上")}}), "findings[0].kind", "跟定稿对不上", "走不通、违背硬红线或明显偏离拍板方向、归档没过")
	refused(t, file(map[string]any{"findings": []any{map[string]any{"title": "x"}}}), "findings[0].kind")
	refused(t, file(map[string]any{"findings": []any{map[string]any{"kind": KindBroken}}}), "findings[0].title")
}

func TestTheShapeIsChecked(t *testing.T) {
	refused(t, file(map[string]any{"mode": "对账"}), "mode")
	refused(t, file(map[string]any{"mode": drop}), "mode")
	refused(t, file(map[string]any{"advice": []any{map[string]any{"state": "首页"}}}), "advice[0].detail")
	refused(t, file(map[string]any{"advice": drop}), "advice")
	refused(t, file(map[string]any{"coverage": map[string]any{"walked": []any{}}}), "coverage.notRun")
	refused(t, file(map[string]any{"coverage": map[string]any{"walked": []any{}, "unreachable": []any{}, "human": []any{}, "notRun": []any{}, "skipped": []any{}}}), "coverage.skipped")
	refused(t, file(map[string]any{"advise": []any{}}), "advise")
	refused(t, file(map[string]any{"score": 7}), "score")
}

// ---------- the command ----------

func run(args ...string) (string, error) {
	c := Command()
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&out)
	c.SetArgs(args)
	err := c.Execute()
	return out.String(), err
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var e *nexterr.Exit
	if errors.As(err, &e) {
		return e.Code
	}
	return -1
}

// project makes <project>/docs/design/tmp/<name>/ holding the given entries, and writes the result file.
func project(t *testing.T, entries []string, v map[string]any) (dir, resultFile string) {
	t.Helper()
	dir = t.TempDir()
	design := filepath.Join(dir, "docs", "design", "tmp", "checkout")
	if entries != nil {
		if err := os.MkdirAll(design, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range entries {
		if err := os.MkdirAll(filepath.Join(design, e), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := json.Marshal(v)
	resultFile = filepath.Join(dir, "out", "result.json")
	_ = os.MkdirAll(filepath.Dir(resultFile), 0o755)
	if err := os.WriteFile(resultFile, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, resultFile
}

func readBack(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("written file is not JSON: %v\n%s", err, raw)
	}
	return v
}

func TestTheCommandWritesTheResultBackAndKeepsEverythingElse(t *testing.T) {
	v := file(map[string]any{"findings": []any{finding("违背硬红线或明显偏离拍板方向")}, "reason": "违背 DESIGN.md Never 红线"})
	dir, rf := project(t, []string{"canvas"}, v)
	out, err := run("result", rf, "--project", dir, "--design", "checkout")
	if exitCode(err) != 0 {
		t.Fatalf("exit %d: %v\n%s", exitCode(err), err, out)
	}
	back := readBack(t, rf)
	if back["result"] != "fail" {
		t.Fatalf("result written = %v, want fail", back["result"])
	}
	if back["reason"] != "违背 DESIGN.md Never 红线" || len(back["findings"].([]any)) != 1 {
		t.Fatalf("the rest of the file changed: %v", back)
	}
	if !strings.Contains(out, "fail") {
		t.Fatalf("output does not say the result: %q", out)
	}
}

func TestTheCommandSaysSkippedWhenTheDesignHasNoArtifact(t *testing.T) {
	for name, entries := range map[string][]string{"no folder": nil, "empty": {}, "only research": {"research"}} {
		dir, rf := project(t, entries, file(nil))
		if _, err := run("result", rf, "--project", dir, "--design", "checkout"); exitCode(err) != 0 {
			t.Fatalf("%s: exit %d: %v", name, exitCode(err), err)
		}
		if got := readBack(t, rf)["result"]; got != "skipped" {
			t.Fatalf("%s: result = %v, want skipped", name, got)
		}
	}
	// A light-track design has only its picked list: that is an artifact.
	dir, rf := project(t, []string{"research"}, file(nil))
	_ = os.WriteFile(filepath.Join(dir, "docs", "design", "tmp", "checkout", "picked.json"), []byte("{}"), 0o644)
	if _, err := run("result", rf, "--project", dir, "--design", "checkout"); exitCode(err) != 0 {
		t.Fatal(err)
	}
	if got := readBack(t, rf)["result"]; got != "pass" {
		t.Fatalf("picked.json only: result = %v, want pass", got)
	}
}

func TestTheCommandRefusesABadFileWithExit2AndLeavesItAlone(t *testing.T) {
	for _, badKind := range []string{"不好看", "跟定稿对不上"} {
		v := file(map[string]any{"findings": []any{finding(badKind)}})
		dir, rf := project(t, []string{"canvas"}, v)
		before, _ := os.ReadFile(rf)
		out, err := run("result", rf, "--project", dir, "--design", "checkout")
		if exitCode(err) != 2 {
			t.Fatalf("%s: exit %d, want 2: %v\n%s", badKind, exitCode(err), err, out)
		}
		if !strings.Contains(out, "findings[0].kind") || !strings.Contains(out, "走不通、违背硬红线或明显偏离拍板方向、归档没过") {
			t.Fatalf("%s: output does not name the bad field and new closed set: %q", badKind, out)
		}
		after, _ := os.ReadFile(rf)
		if !bytes.Equal(before, after) {
			t.Fatalf("%s: a refused file was rewritten", badKind)
		}
	}
}

func TestTheCommandIsAUsageErrorWithoutItsArguments(t *testing.T) {
	dir, rf := project(t, []string{"canvas"}, file(nil))
	for _, args := range [][]string{
		{"result"},
		{"result", rf, "--project", dir},
		{"result", rf, "--design", "checkout"},
		{"result", filepath.Join(dir, "nobody.json"), "--project", dir, "--design", "checkout"},
	} {
		if _, err := run(args...); exitCode(err) != 1 {
			t.Fatalf("%v: exit %d, want 1 (%v)", args, exitCode(err), err)
		}
	}
	_ = os.WriteFile(rf, []byte("not json"), 0o644)
	if _, err := run("result", rf, "--project", dir, "--design", "checkout"); exitCode(err) != 2 {
		t.Fatalf("a file that is not JSON: exit %d, want 2 (%v)", exitCode(err), err)
	}
}

// ---------- the sweep line ----------

var clock = time.Date(2026, 12, 15, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))

// swept writes the project's sweep record with its last run finished `ago` before the command's clock.
func swept(t *testing.T, dir string, ago time.Duration) {
	t.Helper()
	at := clock.Add(-ago).Format(time.RFC3339)
	if err := sweep.Save(dir, sweep.Record{Interval: 7, Base: "abc", LastStart: at, LastFinish: &sweep.Finish{At: at, Result: sweep.Done}}); err != nil {
		t.Fatal(err)
	}
}

func sweepAfterRun(t *testing.T, dir, rf string) any {
	t.Helper()
	old := now
	now = func() time.Time { return clock }
	defer func() { now = old }()
	if out, err := run("result", rf, "--project", dir, "--design", "checkout"); exitCode(err) != 0 {
		t.Fatalf("exit %d: %v\n%s", exitCode(err), err, out)
	}
	back := readBack(t, rf)
	s, ok := back["sweep"]
	if !ok {
		t.Fatalf("the command did not write sweep: %v", back)
	}
	return s
}

func TestTheCommandFillsTheSweepLineFromTheSweepRecord(t *testing.T) {
	// Never swept: null, and what the agent wrote there is not kept.
	dir, rf := project(t, []string{"canvas"}, file(map[string]any{"sweep": "设计库 99 天没清扫"}))
	if s := sweepAfterRun(t, dir, rf); s != nil {
		t.Fatalf("never swept: sweep = %v, want null", s)
	}
	// Swept within a cycle: null.
	dir, rf = project(t, []string{"canvas"}, file(nil))
	swept(t, dir, 3*24*time.Hour)
	if s := sweepAfterRun(t, dir, rf); s != nil {
		t.Fatalf("swept 3 days ago: sweep = %v, want null", s)
	}
	// Over two cycles: the line; the agent need not write the field at all.
	dir, rf = project(t, []string{"canvas"}, file(map[string]any{"sweep": drop}))
	swept(t, dir, 20*24*time.Hour)
	if s := sweepAfterRun(t, dir, rf); s != "设计库 20 天没清扫" {
		t.Fatalf("swept 20 days ago: sweep = %v", s)
	}
	if got := readBack(t, rf)["result"]; got != "pass" {
		t.Fatalf("the sweep line changed the result: %v", got)
	}
}

func TestAnUnreadableSweepRecordIsSaidNotHidden(t *testing.T) {
	dir, rf := project(t, []string{"canvas"}, file(nil))
	_ = os.WriteFile(sweep.File(dir), []byte("not json"), 0o644)
	s, _ := sweepAfterRun(t, dir, rf).(string)
	if !strings.Contains(s, "清扫记录读不了") {
		t.Fatalf("a broken sweep record: sweep = %q", s)
	}
}
