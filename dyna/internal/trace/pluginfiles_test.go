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

// A project-relative directory alone does not say which plugin was asked about.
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

// A wildcard path reads what the shell expands it to: the files under the root it points at, and only those.
func TestABashWildcardPathCountsTheFilesUnderTheRootItPointsAtAndNoOthers(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"skills/top/SKILL.md", rootSkil, rootRef, ".git/skills/x/SKILL.md"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1),
		bash("b1", "cat "+dir+"/skills/*/SKILL.md"),                    // one level under skills/: top's SKILL.md, not demo's two levels down
		bash("b2", "cat idea-loop/skills/**/more.md "+dir+"/"+rootRef), // a glob and the literal path of the same file: one read
		bash("b3", "cat "+dir+"/.git/*/x/SKILL.md"),                    // .git is not listed
	), "")}
	scope := scopeOf(t, []string{dir}, []string{"idea-loop"})
	for name, s := range map[string]Session{
		"stream":      readWith(t, streamOf(steps, nil), scope),
		"session log": readTranscriptWith(t, steps, scope),
	} {
		if want := map[string]int{"skills/top/SKILL.md": 1, rootRef: 1}; !reflect.DeepEqual(s.PluginFiles, want) {
			t.Errorf("%s: plugin files = %v, want %v", name, s.PluginFiles, want)
		}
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

// "Was the changed skill used" asks both `skills` and `subagents.skills`, so neither may hold the other's loads.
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

func TestABashCommandTrackingCdAndSimpleVariablesCountsPluginFiles(t *testing.T) {
	scope := scopeOf(t, []string{root}, []string{"idea-loop"})
	cases := []struct {
		name string
		cmd  string
		want map[string]int
	}{
		{
			name: "cd into subdir then cat relative paths",
			cmd:  "cd " + root + "/skills/engineering; cat implement/references/stop-and-resume.md; echo =======; cat implement/references/landing-branches.md; echo ======; cat pr/SKILL.md; ls -R pr pr-review implement",
			want: map[string]int{
				"skills/engineering/implement/references/stop-and-resume.md":  1,
				"skills/engineering/implement/references/landing-branches.md": 1,
				"skills/engineering/pr/SKILL.md":                              1,
			},
		},
		{
			name: "variable assignment then $VAR paths",
			cmd:  "S=" + root + "/skills; cat $S/engineering/pr-review/references/review-loop.md $S/engineering/pr-review/references/review-report.md; dyna pr loop --help; cat $S/engineering/pr/references/description.md",
			want: map[string]int{
				"skills/engineering/pr-review/references/review-loop.md":   1,
				"skills/engineering/pr-review/references/review-report.md": 1,
				"skills/engineering/pr/references/description.md":          1,
			},
		},
		{
			name: "braced and double-quoted variable expansion",
			cmd:  `S="` + root + `/skills"; cat "${S}/engineering/demo/SKILL.md" "$S/engineering/demo/references/more.md"`,
			want: map[string]int{
				rootSkil: 1,
				rootRef:  1,
			},
		},
		{
			name: "single-quoted variable is not expanded",
			cmd:  `S=` + root + `/skills; cat '$S/engineering/demo/SKILL.md'`,
			want: map[string]int{},
		},
		{
			name: "chained variable and cd with && and newline",
			cmd:  "P=" + root + "\nS=$P/skills\ncd \"$S/engineering\" && cat demo/SKILL.md",
			want: map[string]int{
				rootSkil: 1,
			},
		},
		{
			name: "cd relative to plugin rel dir",
			cmd:  "cd idea-loop/skills/engineering && cat implement/references/stop-and-resume.md",
			want: map[string]int{
				"skills/engineering/implement/references/stop-and-resume.md": 1,
			},
		},
		{
			name: "relative variable under rel dir",
			cmd:  "S=idea-loop/skills; cat $S/engineering/demo/SKILL.md",
			want: map[string]int{
				rootSkil: 1,
			},
		},
		{
			name: "cd leaves plugin root and stops matching subsequent relative files",
			cmd:  "cd " + root + "/skills/engineering; cat demo/SKILL.md; cd /other/project; cat demo/references/more.md",
			want: map[string]int{
				rootSkil: 1,
			},
		},
		{
			name: "cd with no arg resets cwd",
			cmd:  "cd " + root + "/skills/engineering; cd; cat demo/SKILL.md",
			want: map[string]int{},
		},
		{
			name: "parent traversal leaving plugin root is ignored",
			cmd:  "cd " + root + "/skills; cat ../../elsewhere/x.md",
			want: map[string]int{},
		},
		{
			name: "heredoc body mentioning cd and variables is ignored",
			cmd:  "cat > /tmp/note.md <<'EOF'\ncd " + root + "/skills/engineering\nS=" + root + "/skills\ncat demo/SKILL.md\nEOF",
			want: map[string]int{},
		},
		{
			name: "same file referenced directly and via variable in one call counts once",
			cmd:  "S=" + root + "/skills; cat " + root + "/" + rootSkil + " $S/engineering/demo/SKILL.md",
			want: map[string]int{
				rootSkil: 1,
			},
		},
		{
			name: "real-trace scope-question command with cd to plugin root",
			cmd:  "cd " + root + "; cat skills/productivity/evidence/SKILL.md; cat skills/engineering/issue-session/references/scope-question.md skills/engineering/issue-session/references/draft-spec.md",
			want: map[string]int{
				"skills/productivity/evidence/SKILL.md":                         1,
				"skills/engineering/issue-session/references/scope-question.md": 1,
				"skills/engineering/issue-session/references/draft-spec.md":     1,
			},
		},
		{
			name: "cd into subdir with dot-relative and parent-relative paths inside plugin",
			cmd:  "cd " + root + "/skills/engineering; cat ./demo/SKILL.md ../other/SKILL.md",
			want: map[string]int{
				rootSkil:                1,
				"skills/other/SKILL.md": 1,
			},
		},
		{
			name: "cd overwritten with unrelated variable does not keep old cwd",
			cmd:  "P=" + root + "/skills/engineering; cd $P; cd $UNSET/sub; cat demo/SKILL.md",
			want: map[string]int{},
		},
		{
			name: "variable overwritten before use uses latest value",
			cmd:  "S=" + root + "/skills; S=/other/dir; cat $S/engineering/demo/SKILL.md",
			want: map[string]int{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1), bash("b1", tc.cmd)), "")}
			got := readWith(t, streamOf(steps, nil), scope).PluginFiles
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v\nwant %v", got, tc.want)
			}
		})
	}
}

func TestABashCommandWithCdOrVariableAndWildcardCountsMatchingPluginFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"skills/top/SKILL.md", rootSkil, rootRef} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scope := scopeOf(t, []string{dir}, []string{"idea-loop"})
	for name, cmd := range map[string]string{
		"cd then glob":       "cd " + dir + "/skills; cat */SKILL.md",
		"variable then glob": "S=" + dir + "/skills; cat $S/*/SKILL.md",
		"braced var glob":    "S=" + dir + "/skills; cat ${S}/**/more.md",
	} {
		t.Run(name, func(t *testing.T) {
			steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1), bash("b1", cmd)), "")}
			got := readWith(t, streamOf(steps, nil), scope).PluginFiles
			want := map[string]int{"skills/top/SKILL.md": 1}
			if strings.Contains(name, "braced") {
				want = map[string]int{rootRef: 1}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v\nwant %v", got, want)
			}
		})
	}
}

func TestExtensionlessPluginFilesAreCountedOnlyWhenListedInThePluginScope(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"dyna-version", "bin/dyna", rootSkil} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scope := scopeOf(t, []string{dir}, []string{"idea-loop"})
	cases := []struct {
		name  string
		scope PluginScope
		cmd   string
		want  map[string]int
	}{
		{
			name:  "variable path to extensionless file",
			scope: scope,
			cmd:   "P=" + dir + "; cat $P/dyna-version",
			want:  map[string]int{"dyna-version": 1},
		},
		{
			name:  "cd into plugin root then read extensionless files",
			scope: scope,
			cmd:   "cd " + dir + " && cat dyna-version bin/dyna",
			want:  map[string]int{"dyna-version": 1, "bin/dyna": 1},
		},
		{
			name:  "direct absolute path to extensionless file",
			scope: scope,
			cmd:   "cat " + dir + "/dyna-version",
			want:  map[string]int{"dyna-version": 1},
		},
		{
			name:  "project-relative variable path to extensionless file",
			scope: scope,
			cmd:   "P=idea-loop; cat $P/dyna-version",
			want:  map[string]int{"dyna-version": 1},
		},
		{
			name:  "trailing punctuation stripped for extensionless file",
			scope: scope,
			cmd:   "P=" + dir + "; cat $P/dyna-version.",
			want:  map[string]int{"dyna-version": 1},
		},
		{
			name:  "trailing slash prevents matching extensionless file",
			scope: scope,
			cmd:   "P=" + dir + "; cat $P/dyna-version/",
			want:  map[string]int{},
		},
		{
			name:  "existing extensionless directory is not counted via direct or variable path",
			scope: scope,
			cmd:   "P=" + dir + "; ls " + dir + "/skills/engineering/demo $P/skills/engineering/demo",
			want:  map[string]int{},
		},
		{
			name:  "missing root in historical log does not count unknown extensionless names",
			scope: scopeOf(t, []string{root}, []string{"idea-loop"}),
			cmd:   "P=" + root + "; cat $P/dyna-version; ls $P/skills/engineering/demo",
			want:  map[string]int{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1), bash("b1", tc.cmd)), "")}
			got := readWith(t, streamOf(steps, nil), tc.scope).PluginFiles
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v\nwant %v", got, tc.want)
			}
		})
	}
}

func TestABashCommandUnwrapsOuterShellWrappers(t *testing.T) {
	scope := scopeOf(t, []string{root}, []string{"idea-loop"})
	cases := []struct {
		name string
		cmd  string
		want map[string]int
	}{
		{
			name: "zsh -lc with cd and relative file",
			cmd:  "/bin/zsh -lc 'cd " + root + "/skills/engineering && cat implement/references/stop-and-resume.md'",
			want: map[string]int{"skills/engineering/implement/references/stop-and-resume.md": 1},
		},
		{
			name: "bash -c with variable assignment and expansion",
			cmd:  "/bin/bash -c 'S=" + root + "/skills/engineering; cat $S/implement/references/stop-and-resume.md'",
			want: map[string]int{"skills/engineering/implement/references/stop-and-resume.md": 1},
		},
		{
			name: "bare sh with separate -l -c flags",
			cmd:  "sh -l -c 'cd " + root + "/skills/engineering && cat demo/SKILL.md'",
			want: map[string]int{rootSkil: 1},
		},
		{
			name: "double-quoted zsh -lc with escaped dollar var",
			cmd:  `zsh -lc "S=` + root + `/skills; cat \$S/engineering/demo/SKILL.md"`,
			want: map[string]int{rootSkil: 1},
		},
		{
			name: "bash -euo pipefail -c with rel dir",
			cmd:  "/bin/bash -euo pipefail -c 'cd idea-loop/skills/engineering; cat demo/SKILL.md'",
			want: map[string]int{rootSkil: 1},
		},
		{
			name: "attached -o option containing c does not trigger unwrap early",
			cmd:  "/bin/bash -onoclobber -c 'cd " + root + "/skills/engineering; cat demo/SKILL.md'",
			want: map[string]int{rootSkil: 1},
		},
		{
			name: "nested shell wrappers unwrap both levels",
			cmd:  `/bin/zsh -lc 'bash -c "cd ` + root + `/skills/engineering && cat demo/SKILL.md"'`,
			want: map[string]int{rootSkil: 1},
		},
		{
			name: "inner cd does not leak back to outer shell",
			cmd:  "cd " + root + "/skills/engineering && /bin/zsh -lc 'cd /other && cat foo.md' && cat demo/SKILL.md",
			want: map[string]int{rootSkil: 1},
		},
		{
			name: "non-c script invocation still counts script path",
			cmd:  "bash " + root + "/skills/engineering/demo/script.sh",
			want: map[string]int{"skills/engineering/demo/script.sh": 1},
		},
		{
			name: "double dash stops shell option parsing",
			cmd:  "bash -- -c 'cd " + root + "/skills/engineering && cat demo/SKILL.md'",
			want: map[string]int{},
		},
		{
			name: "non-shell binary is not unwrapped",
			cmd:  "mybash -c 'cd " + root + "/skills/engineering && cat demo/SKILL.md'",
			want: map[string]int{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1), bash("b1", tc.cmd)), "")}
			got := readWith(t, streamOf(steps, nil), scope).PluginFiles
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v\nwant %v", got, tc.want)
			}
		})
	}
}

func TestABashShellWrapperWithWildcardCountsMatchingPluginFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"skills/top/SKILL.md", rootSkil, rootRef} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scope := scopeOf(t, []string{dir}, []string{"idea-loop"})
	cases := []struct {
		name string
		cmd  string
		want map[string]int
	}{
		{
			name: "zsh -lc cd then glob",
			cmd:  "/bin/zsh -lc 'cd " + dir + "/skills && cat */SKILL.md'",
			want: map[string]int{"skills/top/SKILL.md": 1},
		},
		{
			name: "bash -c variable then glob",
			cmd:  "/bin/bash -c 'S=" + dir + "/skills; cat $S/**/more.md'",
			want: map[string]int{rootRef: 1},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1), bash("b1", tc.cmd)), "")}
			got := readWith(t, streamOf(steps, nil), scope).PluginFiles
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v\nwant %v", got, tc.want)
			}
		})
	}
}
