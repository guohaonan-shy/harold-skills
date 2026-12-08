package trace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// What the replay runner asks of a run: which files of the plugin were read, which of its agents started. All made up.

const (
	root     = "/tmp/ab12/idea-loop"
	rootRef  = "skills/engineering/demo/references/more.md"
	rootSkil = "skills/engineering/demo/SKILL.md"
)

// pluginRun is a run that read a reference by its path under the plugin root, a SKILL.md by a path relative to the
// project in a Bash command, and started an agent of the plugin; a subagent reads one more file and starts another agent.
func pluginRun() []step {
	return []step{
		asStep(amsg("m1", opus, usage(1, 1, 1, 1),
			call("t1", "Read", rec{"file_path": root + "/" + rootRef}),
			bash("t2", "sed -n 1,5p idea-loop/"+rootSkil),
			call("t3", "Agent", rec{"subagent_type": "idea-loop:designer", "prompt": "x"}),
			call("t4", "Read", rec{"file_path": "/work/app/README.md"})), ""),
		asStep(amsg("sa1", opus, usage(1, 1, 1, 1),
			call("s1", "Read", rec{"file_path": root + "/agents/helper.md"}),
			call("s2", "Task", rec{"subagent_type": "idea-loop:helper"})), "toolu_A"),
	}
}

func scopeOf(t *testing.T, roots, relDirs []string) PluginScope {
	t.Helper()
	s, err := NewPluginScope(roots, relDirs)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func readWith(t *testing.T, text string, scope PluginScope) Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "run.jsonl")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := ReadSessionWith(path, Deps{GitTop: func(string) string { return "" }}, scope)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func readTranscriptWith(t *testing.T, steps []step, scope PluginScope) Session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s1.jsonl")
	write(t, path, jsonlOf(t, steps, path)...)
	s, err := ReadSessionWith(path, Deps{GitTop: func(string) string { return "" }}, scope)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAReadUnderThePluginRootAndABashPathRelativeToTheProjectAndAnAgentAreCountedInBothFormats(t *testing.T) {
	scope := scopeOf(t, []string{root}, []string{"idea-loop"})
	fromStream := readWith(t, streamOf(pluginRun(), nil), scope)
	fromLog := readTranscriptWith(t, pluginRun(), scope)
	wantFiles := map[string]int{rootRef: 1, rootSkil: 1, "agents/helper.md": 1}
	wantAgents := map[string]int{"idea-loop:designer": 1, "idea-loop:helper": 1}
	for name, s := range map[string]Session{"stream": fromStream, "session log": fromLog} {
		if !reflect.DeepEqual(s.PluginFiles, wantFiles) {
			t.Errorf("%s: plugin files = %v, want %v", name, s.PluginFiles, wantFiles)
		}
		if !reflect.DeepEqual(s.Agents, wantAgents) {
			t.Errorf("%s: agents = %v, want %v", name, s.Agents, wantAgents)
		}
	}
}

func TestWithNoPluginAskedAboutBothAreEmptyObjectsAndNothingElseChanges(t *testing.T) {
	steps := pluginRun()
	for name, s := range map[string]Session{
		"stream":      readWith(t, streamOf(steps, nil), PluginScope{}),
		"session log": readTranscriptWith(t, steps, PluginScope{}),
	} {
		if s.PluginFiles == nil || len(s.PluginFiles) != 0 || s.Agents == nil || len(s.Agents) != 0 {
			t.Errorf("%s: plugin files = %#v, agents = %#v, want two empty maps", name, s.PluginFiles, s.Agents)
		}
	}
}

// A project-relative directory alone does not say which plugin was asked about: without a root both are empty objects
// (the spec's "不给 --plugin-root 时这两项是空对象"); with a root it only adds the project-relative spelling.
func TestARelDirWithoutARootCountsNothingAndWithARootOnlyAddsItsSpelling(t *testing.T) {
	steps := pluginRun()
	relOnly := scopeOf(t, nil, []string{"idea-loop"})
	for name, s := range map[string]Session{
		"stream":      readWith(t, streamOf(steps, nil), relOnly),
		"session log": readTranscriptWith(t, steps, relOnly),
	} {
		if s.PluginFiles == nil || len(s.PluginFiles) != 0 || s.Agents == nil || len(s.Agents) != 0 {
			t.Errorf("%s: plugin files = %#v, agents = %#v, want two empty maps", name, s.PluginFiles, s.Agents)
		}
	}
	withRoot := readWith(t, streamOf(steps, nil), scopeOf(t, []string{root}, []string{"idea-loop"}))
	if withRoot.PluginFiles[rootSkil] != 1 || len(withRoot.Agents) == 0 {
		t.Errorf("with a root: plugin files = %v, agents = %v", withRoot.PluginFiles, withRoot.Agents)
	}
}

func TestOnlyTheFilesUnderTheRootOrRelDirCountAndNotTheTailOfALongerPathOrADirectory(t *testing.T) {
	steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1),
		bash("b1", "cat /other"+root+"/"+rootSkil),                         // the tail of a longer path: not this root
		bash("b2", "ls "+root+"/skills/engineering/demo"),                  // a directory
		bash("b3", "ls "+root+"/skills/"),                                  // a directory with a slash
		bash("b4", "cat "+root+"/skills/*/SKILL.md"),                       // a glob stops at the star: no file named
		bash("b5", "cat ./idea-loop/"+rootSkil+" && echo done"),            // ./ before it, an operator after it: counts
		bash("b6", `grep x "`+root+`/`+rootRef+`" '`+root+`/agents/a.md'`), // quoted, two files in one command: both count
		bash("b7", "cat "+root+"/"+rootSkil+" "+root+"/"+rootSkil),         // twice in one command is one read: counts once
		bash("b8", "cat my-idea-loop/"+rootSkil),                           // another directory by a longer name
		call("r1", "Read", rec{"file_path": root + "/../elsewhere/x.md"}),  // a path that leaves the root
	), "")}
	got := readWith(t, streamOf(steps, nil), scopeOf(t, []string{root}, []string{"idea-loop"})).PluginFiles
	want := map[string]int{rootSkil: 2, rootRef: 1, "agents/a.md": 1} // SKILL.md from b5 and b7
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestARootThatIsASymlinkIsAlsoMatchedByItsRealPath(t *testing.T) {
	realDir := t.TempDir()
	link := filepath.Join(t.TempDir(), "plugin")
	if err := os.Symlink(realDir, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	realResolved, _ := filepath.EvalSymlinks(realDir)
	steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1), call("r1", "Read", rec{"file_path": realResolved + "/" + rootSkil})), "")}
	got := readWith(t, streamOf(steps, nil), scopeOf(t, []string{link}, nil)).PluginFiles
	if !reflect.DeepEqual(got, map[string]int{rootSkil: 1}) {
		t.Fatalf("got %v", got)
	}
}

func TestSpellingsThatCannotBeMatchedAreRefused(t *testing.T) {
	for name, c := range map[string]struct{ roots, rel []string }{
		"a relative root":      {[]string{"idea-loop"}, nil},
		"an empty rel dir":     {nil, []string{""}},
		"the project itself":   {nil, []string{"."}},
		"a rel dir leaving it": {nil, []string{"../x"}},
		"an absolute rel dir":  {nil, []string{"/x"}},
	} {
		if _, err := NewPluginScope(c.roots, c.rel); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	scope, err := NewPluginScope([]string{"/a/b/", "/a/b"}, []string{"idea-loop/", "./idea-loop"})
	if err != nil || !strings.Contains(strings.Join(scope.Roots, " "), "/a/b") || len(scope.Roots) != 1 || !reflect.DeepEqual(scope.RelDirs, []string{"idea-loop"}) {
		t.Fatalf("tidied: %+v, %v", scope, err)
	}
}

// The skills a subagent loaded are listed apart (subagents.skills): the main session's `skills` holds only its own,
// and "was the changed skill used" asks both.
func TestTheSkillsASubagentLoadedAreInSubagentsSkillsAndNotInTheMainOnesInBothFormats(t *testing.T) {
	steps := []step{
		asStep(amsg("m1", opus, usage(1, 1, 1, 1), call("t1", "Skill", rec{"skill": "idea-loop:grill"}), call("t2", "Agent", rec{"subagent_type": "idea-loop:helper"})), ""),
		asStep(amsg("sa1", opus, usage(1, 1, 1, 1), call("s1", "Skill", rec{"skill": "idea-loop:demo"})), "toolu_A"),
		asStep(amsg("sa2", opus, usage(1, 1, 1, 1), call("s2", "Skill", rec{"skill": "idea-loop:demo"}), call("s3", "Skill", rec{"skill": "idea-loop:other"})), "toolu_A"),
	}
	for name, s := range map[string]Session{
		"stream":      readWith(t, streamOf(steps, nil), PluginScope{}),
		"session log": readTranscriptWith(t, steps, PluginScope{}),
	} {
		if want := map[string]int{"idea-loop:grill": 1}; !reflect.DeepEqual(s.Skills, want) {
			t.Errorf("%s: skills = %v, want %v", name, s.Skills, want)
		}
		if want := map[string]int{"idea-loop:demo": 2, "idea-loop:other": 1}; !reflect.DeepEqual(s.Subagents.Skills, want) {
			t.Errorf("%s: subagent skills = %v, want %v", name, s.Subagents.Skills, want)
		}
	}
}

func TestSubagentsSkillsIsAnEmptyObjectWhenNoSubagentLoadedOneAndIsInTheJSON(t *testing.T) {
	steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1), call("t1", "Skill", rec{"skill": "idea-loop:grill"})), "")}
	s := readWith(t, streamOf(steps, nil), PluginScope{})
	if s.Subagents.Skills == nil || len(s.Subagents.Skills) != 0 {
		t.Fatalf("subagent skills = %#v, want an empty map", s.Subagents.Skills)
	}
	b, _ := json.Marshal(s)
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if sk, ok := got["subagents"].(map[string]any)["skills"].(map[string]any); !ok || len(sk) != 0 {
		t.Fatalf("subagents.skills in the JSON = %v (%s)", got["subagents"], b)
	}
}
