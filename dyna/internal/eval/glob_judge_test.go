package eval

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

var globChange = ChangeSet{
	Files:  []string{"skills/engineering/demo/SKILL.md", "skills/engineering/demo/references/more.md", "agents/helper.md"},
	Skills: []string{"idea-loop:demo"},
	Agents: []string{"idea-loop:helper"},
}

// globPluginRoot is a plugin on disk at `<tmp>/ab12/idea-loop`: a wildcard counts only the files it can expand to.
func globPluginRoot(t *testing.T) string {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tmp, "ab12", "idea-loop")
	for _, f := range append([]string{"skills/engineering/other/SKILL.md"}, globChange.Files...) {
		writePluginFile(t, root, f)
	}
	return root
}

func writePluginFile(t *testing.T, root, rel string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func globTraceOf(t *testing.T, root string, relDirs []string, command string) *trace.Session {
	t.Helper()
	seq := 0
	return traceOfEvents(t, []map[string]any{ablateToolEvent(&seq, "Bash", map[string]any{"command": command}, nil)}, []string{root}, relDirs)
}

func TestExercisedByCountsABashWildcardPathThatPointsAtAChangedFileAsARead(t *testing.T) {
	root := globPluginRoot(t)
	read := func(command string) Exercised {
		return ExercisedBy(globTraceOf(t, root, []string{"idea-loop"}, command), globChange, ExercisedOptions{})
	}
	for command, want := range map[string]string{
		"cat idea-loop/skills/*/demo/SKILL.md":            "skills/engineering/demo/SKILL.md",
		"cat " + root + "/skills/*/demo/SKILL.md":         "skills/engineering/demo/SKILL.md",
		"cat idea-loop/skills/engineering/demo/*.md":      "skills/engineering/demo/SKILL.md",
		"head idea-loop/skills/engineering/dem?/SKILL.md": "skills/engineering/demo/SKILL.md",
		"cat ./idea-loop/agents/[h]elper.md":              "agents/helper.md",
		"grep -n x idea-loop/skills/**/more.md":           "skills/engineering/demo/references/more.md",
	} {
		if got := read(command); got.Status != "hit" || got.Via != "read" || got.Name != want {
			t.Errorf("%s: %+v, want a read of %s", command, got, want)
		}
	}
}

func TestExercisedByMissesAWildcardThatPointsAtNoChangedFile(t *testing.T) {
	root := globPluginRoot(t)
	status := func(command string, relDirs []string) string {
		return ExercisedBy(globTraceOf(t, root, relDirs, command), globChange, ExercisedOptions{}).Status
	}
	rel := []string{"idea-loop"}
	for command, relDirs := range map[string][]string{
		"cat idea-loop/skills/*/other/SKILL.md":           rel,
		"cat idea-loop/*/SKILL.md":                        rel,
		"cat /elsewhere/idea-loop/skills/*/demo/SKILL.md": rel,
		"cat idea-loop/skills/*/demo/SKILL.md":            nil,
	} {
		if got := status(command, relDirs); got != "miss" {
			t.Errorf("%s (rel dirs %v): %s, want miss", command, relDirs, got)
		}
	}
}

func TestExercisedByReadsBracketExpressionsTheWayTheShellDoes(t *testing.T) {
	root := globPluginRoot(t)
	status := func(command string) string {
		return ExercisedBy(globTraceOf(t, root, []string{"idea-loop"}, command), globChange, ExercisedOptions{}).Status
	}
	for command, want := range map[string]string{
		"grep -Fn '[z-a]' idea-loop/skills/engineering/demo/SKILL.md":       "hit",
		"cat idea-loop/skills/engineering/[z-a]emo/SKILL.md":                "miss",
		"head -n 1 idea-loop/skills[!x]engineering/demo/SKILL.md":           "miss",
		"head -n 1 idea-loop/skills[^x]engineering/demo/SKILL.md":           "miss",
		"head -n 1 idea-loop/skills[/]engineering/demo/SKILL.md":            "miss",
		"head -n 1 idea-loop/skills/[!x]ngineering/demo/SKILL.md":           "hit",
		"head -n 1 idea-loop/skills/[[:alpha:]]*/demo/SKILL.md":             "hit",
		"cat idea-loop/skills/engineering/demo/[[:upper:]]KILL.md":          "hit",
		"cat idea-loop/skills/engineering/[[:lower:][:digit:]]emo/SKILL.md": "hit",
		"cat idea-loop/skills/engineering/demo/[![:lower:]]KILL.md":         "hit",
		"cat idea-loop/skills/[[:digit:]]*/demo/SKILL.md":                   "miss",
		"cat idea-loop/skills/engineering/demo/[[:lower:]]KILL.md":          "miss",
		"cat idea-loop/skills/engineering/demo/[[:nosuchclass:]]KILL.md":    "miss",
	} {
		if got := status(command); got != want {
			t.Errorf("%s: %s, want %s", command, got, want)
		}
	}
}

func TestAuditTranscriptReadsCountsTheTargetsABashWildcardPointsAt(t *testing.T) {
	root := globPluginRoot(t)
	targets := []string{"skills/engineering/demo/SKILL.md", "skills/engineering/demo/references/more.md", "skills/engineering/other/SKILL.md"}
	audit := AuditTranscriptReads(globTraceOf(t, root, []string{"idea-loop"}, "cat idea-loop/skills/*/demo/*.md"), targets)
	want := map[string]int{"skills/engineering/demo/SKILL.md": 1, "skills/engineering/demo/references/more.md": 0, "skills/engineering/other/SKILL.md": 0}
	if !reflect.DeepEqual(audit.ByFile, want) || audit.TotalReads != 1 {
		t.Fatalf("audit = %+v, want by file %v and 1 read", audit, want)
	}
	count := func(command string) int {
		return AuditTranscriptReads(globTraceOf(t, root, []string{"idea-loop"}, command), targets[:1]).ByFile[targets[0]]
	}
	for command, want := range map[string]int{
		"grep -Fn '[z-a]' idea-loop/skills/engineering/demo/SKILL.md": 1,
		"head -n 1 idea-loop/skills[!x]engineering/demo/SKILL.md":     0,
		"head -n 1 idea-loop/skills/[[:alpha:]]*/demo/SKILL.md":       1,
	} {
		if got := count(command); got != want {
			t.Errorf("%s: %d reads, want %d", command, got, want)
		}
	}
}

func TestParseVerdictClosesAJudgeJSONThatOnlyLacksItsLastBraces(t *testing.T) {
	body := `{"A":{"answer":"是","cite":"产物 A 第 2 段"},"B":{"answer":"否","cite":"产物 B 没提到"}}`
	whole := ParseVerdict(body)
	if whole == nil || *whole != (Verdict{A: VerdictItem{Answer: "yes", Cite: "产物 A 第 2 段"}, B: VerdictItem{Answer: "no", Cite: "产物 B 没提到"}}) {
		t.Fatalf("whole = %+v", whole)
	}
	for _, text := range []string{
		body[:len(body)-1],
		body[:len(body)-2],
		"我读完了两份产物。\n```json\n" + body[:len(body)-1] + "\n```\n",
	} {
		if got := ParseVerdict(text); got == nil || *got != *whole {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestParseVerdictGivesNilWhenClosingTheBracesWouldNotMakeAVerdict(t *testing.T) {
	for name, text := range map[string]string{
		"B missing":           `{"A":{"answer":"是","cite":"x"}`,
		"cut off in a string": `{"A":{"answer":"是","cite":"x"},"B":{"answer":"否","cite":"产物 B 第`,
		"an open array":       `{"A":{"answer":"是","cite":"x"},"B":{"answer":"否","cite":["y"`,
		"no answer":           `{"A":{"answer":"也许","cite":"x"},"B":{"answer":"否","cite":"y"}`,
	} {
		if got := ParseVerdict(text); got != nil {
			t.Errorf("%s: %+v, want nil", name, got)
		}
	}
}

func TestTheCodexJudgeIsUsedOnlyWhenItsTextReadsAsAVerdict(t *testing.T) {
	good := `{"A":{"answer":"是","cite":"x"},"B":{"answer":"否","cite":"y"}}`
	for name, c := range map[string]struct {
		text, answer, why string
		err               error
	}{
		"failed":          {err: &nexterr.Exit{Code: 2, Msg: "boom"}, why: "退出码 2"},
		"printed nothing": {text: " \n", why: "没有输出"},
		"no verdict":      {text: "我觉得都可以", why: "输出解析不出判定"},
		"a verdict":       {text: good, answer: good},
	} {
		answer, why := codexJudgeText(c.text, c.err)
		if answer != c.answer || why != c.why {
			t.Errorf("%s: answer %q why %q, want %q %q", name, answer, why, c.answer, c.why)
		}
	}
}

func TestStagePluginLeavesOutThePluginsTopLevelEvalsAndKeepsTheRest(t *testing.T) {
	src := filepath.Join(t.TempDir(), "idea-loop")
	for _, f := range []string{"evals/retro/cases/x/case.json", "skills/demo/evals/keep.md", "skills/demo/SKILL.md", "README.md"} {
		writePluginFile(t, src, f)
	}
	dir, remove, err := StagePlugin(t.TempDir(), src, src)
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	var got []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			got = append(got, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(got)
	if want := []string{"README.md", "skills/demo/SKILL.md", "skills/demo/evals/keep.md"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("staged %v, want %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(src, "evals", "retro", "cases", "x", "case.json")); err != nil {
		t.Fatal("the source plugin lost its evals/")
	}
	if !strings.HasSuffix(dir, string(filepath.Separator)+"idea-loop") {
		t.Fatalf("staged dir %s does not keep the plugin's name", dir)
	}
}
