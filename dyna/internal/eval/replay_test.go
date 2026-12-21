package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

func sampleSmallCase() Case {
	return caseFromRaw("demo-case", map[string]any{
		"commit":     "a1b2c3d",
		"prompt":     "/idea-loop:some-skill 把这件事摆给我",
		"stop_at":    "摆出决定题、等人回答的那一刻",
		"question":   "摆出的题里，有没有用一句话讲清其中一个机制？",
		"quote":      "二者的区别能跟我讲一下吗？",
		"size":       "small",
		"size_basis": "只驱动 some-skill 一个 skill",
	})
}

func smallCaseMap() map[string]any {
	return map[string]any{
		"commit":     "a1b2c3d",
		"prompt":     "/idea-loop:some-skill 把这件事摆给我",
		"stop_at":    "摆出决定题、等人回答的那一刻",
		"question":   "摆出的题里，有没有用一句话讲清其中一个机制？",
		"quote":      "二者的区别能跟我讲一下吗？",
		"size":       "small",
		"size_basis": "只驱动 some-skill 一个 skill",
	}
}

func TestRetroReplayUnit(t *testing.T) {
	t.Run(`before "no" and after "yes": the rule change took effect, pass`, func(t *testing.T) {
		if got := DecideOutcome("no", "yes", false, false); got.Outcome != "pass" {
			t.Fatalf("%+v", got)
		}
	})

	t.Run(`before already "yes": the case did not catch the problem, even if after is yes too`, func(t *testing.T) {
		got := DecideOutcome("yes", "yes", false, false)
		if got.Outcome != "case-missed" || !strings.Contains(got.Reason, "用例没抓住问题") {
			t.Fatalf("%+v", got)
		}
	})

	t.Run(`a goal case whose pre-change run already has it: "不过：改前就做得到", its own outcome, not "用例没抓住问题"`, func(t *testing.T) {
		for _, after := range []string{"yes", "no"} {
			r := DecideOutcome("yes", after, false, true)
			if r.Outcome != "already-done" || !strings.Contains(r.Reason, "不过：改前就做得到") || strings.Contains(r.Reason, "用例没抓住问题") || !regexp.MustCompile(`换用例|不用加`).MatchString(r.Reason) {
				t.Errorf("%s: %+v", after, r)
			}
		}
		if DecideOutcome("no", "yes", false, true).Outcome != "pass" ||
			DecideOutcome("no", "no", false, true).Outcome != "fail" ||
			DecideOutcome("no", "", false, true).Outcome != "inconclusive" ||
			DecideOutcome("yes", "yes", false, false).Outcome != "case-missed" {
			t.Fatal("goal/quote outcome mismatch")
		}
	})

	t.Run(`before "yes" and after "no" is still a broken case first, not a regression verdict`, func(t *testing.T) {
		if got := DecideOutcome("yes", "no", false, false); got.Outcome != "case-missed" {
			t.Fatalf("%+v", got)
		}
	})

	t.Run(`after "no": the change did not fix it, fail`, func(t *testing.T) {
		if got := DecideOutcome("no", "no", false, false); got.Outcome != "fail" {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("an answer that is neither yes nor no is inconclusive, never a pass", func(t *testing.T) {
		if DecideOutcome("no", "", false, false).Outcome != "inconclusive" || DecideOutcome("maybe", "yes", false, false).Outcome != "inconclusive" {
			t.Fatal("expected inconclusive")
		}
	})

	t.Run("parseVerdict reads the judge JSON, whether in a code fence or after some prose, in Chinese or English", func(t *testing.T) {
		body := `{"A":{"answer":"否","cite":"产物 A 里没有出现解释"},"B":{"answer":"yes","cite":"产物 B 第 3 段"}}`
		want := &Verdict{A: VerdictItem{Answer: "no", Cite: "产物 A 里没有出现解释"}, B: VerdictItem{Answer: "yes", Cite: "产物 B 第 3 段"}}
		for _, text := range []string{body, "```json\n" + body + "\n```", "我的判断如下。\n" + body + "\n以上。"} {
			if got := ParseVerdict(text); !reflect.DeepEqual(got, want) {
				t.Errorf("%q -> %+v", text, got)
			}
		}
	})

	t.Run("parseVerdict gives null when the judge did not answer both sides", func(t *testing.T) {
		for _, bad := range []string{"我觉得都可以", `{"A":{"answer":"是","cite":"x"}}`, `{"A":{"answer":"也许","cite":"x"},"B":{"answer":"是","cite":"y"}}`} {
			if got := ParseVerdict(bad); got != nil {
				t.Errorf("%q -> %+v", bad, got)
			}
		}
	})

	t.Run("a small case that started an agent is relabelled large, with the reason written into its basis", func(t *testing.T) {
		c := sampleSmallCase()
		r := RelabelLarge(c, claudestream.Escalation{Kind: "agent", Tool: "Agent"})
		if r["size"] != "large" || !strings.Contains(r["size_basis"].(string), "起了 agent") || !strings.Contains(r["size_basis"].(string), "Agent") || !strings.Contains(r["size_basis"].(string), c.SizeBasis) || r["commit"] != c.Commit {
			t.Fatalf("%+v", r)
		}
	})

	t.Run("a small case that opened a browser is relabelled large too", func(t *testing.T) {
		r := RelabelLarge(sampleSmallCase(), claudestream.Escalation{Kind: "browser", Tool: "mcp__playwright__browser_navigate"})
		if r["size"] != "large" || !strings.Contains(r["size_basis"].(string), "开了浏览器") {
			t.Fatalf("%+v", r)
		}
	})

	t.Run("the worker prompt is the human words and nothing else: no note that it is a test, no stop point", func(t *testing.T) {
		c := sampleSmallCase()
		if BuildWorkerPrompt(c) != c.Prompt {
			t.Fatalf("got %q", BuildWorkerPrompt(c))
		}
	})

	t.Run("the judge prompt is told where the thing is handed to the human (stop_at), so it looks at that moment", func(t *testing.T) {
		c := sampleSmallCase()
		if !strings.Contains(BuildJudgePrompt(c, "A-BODY", "B-BODY"), c.StopAt) {
			t.Fatal("missing stop_at")
		}
	})

	t.Run("the judge prompt carries the question and both products, and does not say which one is the new one", func(t *testing.T) {
		c := sampleSmallCase()
		p := BuildJudgePrompt(c, "BEFORE-BODY", "AFTER-BODY")
		stripped := strings.ReplaceAll(strings.ReplaceAll(p, "BEFORE-BODY", ""), "AFTER-BODY", "")
		if !strings.Contains(p, c.Question) || !strings.Contains(p, "BEFORE-BODY") || !strings.Contains(p, "AFTER-BODY") || !strings.Contains(p, "出处") || regexp.MustCompile(`(?i)改前|改后|before|after`).MatchString(stripped) {
			t.Fatalf("bad judge prompt: %s", p)
		}
	})

	t.Run("the judge prompt says where the question came from: a quote case keeps the human words line, a goal case says it came from that spec expectation", func(t *testing.T) {
		c := sampleSmallCase()
		quoteP := BuildJudgePrompt(c, "A-BODY", "B-BODY")
		if !strings.Contains(quoteP, "（这道题是从人当时的这句话写出来的："+c.Quote+"）") || strings.Contains(quoteP, "spec") {
			t.Fatalf("quoteP: %s", quoteP)
		}
		goal := c
		goal.Quote = ""
		goal.GoalFrom = "docs/spec/x/x.md 期望行为 1"
		goalP := BuildJudgePrompt(goal, "A-BODY", "B-BODY")
		if !strings.Contains(goalP, "这道题是从 spec 里这条期望写出来的：docs/spec/x/x.md 期望行为 1") || strings.Contains(goalP, "人当时的这句话") || strings.Contains(goalP, "undefined") || regexp.MustCompile(`改前|改后|新|旧`).MatchString(goalP) {
			t.Fatalf("goalP: %s", goalP)
		}
	})

	t.Run("the whole judge prompt, products included, has no 改前 / 改后 / 新 / 旧 in it", func(t *testing.T) {
		a := BuildArtifact(ArtifactInput{ResultText: "最后一句", Files: []ArtifactFile{{Path: "docs/a.md", Content: "正文"}}}, 0, 0)
		b := BuildArtifact(ArtifactInput{ResultText: "另一句"}, 0, 0)
		if regexp.MustCompile(`改前|改后|新|旧`).MatchString(BuildJudgePrompt(sampleSmallCase(), a, b)) {
			t.Fatal("leaked side hint")
		}
	})

	t.Run("products are lettered by a recorded order and the verdict is turned back into pre-change / post-change", func(t *testing.T) {
		a, b := ProductsInOrder("BEFORE-BODY", "AFTER-BODY", "A")
		if a != "AFTER-BODY" || b != "BEFORE-BODY" {
			t.Fatal(a, b)
		}
		a, b = ProductsInOrder("BEFORE-BODY", "AFTER-BODY", "B")
		if a != "BEFORE-BODY" || b != "AFTER-BODY" {
			t.Fatal(a, b)
		}
		v := &Verdict{A: VerdictItem{Answer: "yes", Cite: "ca"}, B: VerdictItem{Answer: "no", Cite: "cb"}}
		if !reflect.DeepEqual(VerdictsBySide(v, "A"), []SideVerdict{{Side: "before", Answer: "no", Cite: "cb"}, {Side: "after", Answer: "yes", Cite: "ca"}}) ||
			!reflect.DeepEqual(VerdictsBySide(v, "B"), []SideVerdict{{Side: "before", Answer: "yes", Cite: "ca"}, {Side: "after", Answer: "no", Cite: "cb"}}) ||
			VerdictsBySide(nil, "A") != nil {
			t.Fatal("verdictsBySide mismatch")
		}
	})

	t.Run("buildArtifact lists the final reply and each file the run left behind, and trims long ones", func(t *testing.T) {
		a := BuildArtifact(ArtifactInput{ResultText: "最后一句", Files: []ArtifactFile{{Path: "docs/a.md", Content: strings.Repeat("x", 50)}, {Path: "docs/b.md", Content: strings.Repeat("y", 30_000)}}}, 100, 0)
		if !strings.Contains(a, "最后一句") || !strings.Contains(a, "docs/a.md") || !strings.Contains(a, "docs/b.md") || !strings.Contains(a, "已截断") || len([]rune(a)) >= 2000 {
			t.Fatalf("len=%d", len([]rune(a)))
		}
	})

	t.Run("buildArtifact says so when the run left no files", func(t *testing.T) {
		if !strings.Contains(BuildArtifact(ArtifactInput{ResultText: "r"}, 0, 0), "没有写下或改动的文件") {
			t.Fatal("missing empty files line")
		}
	})

	t.Run("replayChildEnv: allowlists base/toolchain/proxy/claude/eval vars, strips business credentials and GitHub tokens, sets GH_CONFIG_DIR, and leaves input untouched", func(t *testing.T) {
		parent := []string{
			"GH_TOKEN=t1", "GITHUB_TOKEN=t2", "GH_ENTERPRISE_TOKEN=t3", "GITHUB_ENTERPRISE_TOKEN=t4",
			"GITHUB_PERSONAL_ACCESS_TOKEN=p1", "GITHUB_PAT=p2", "GH_PAT=p3", "COPILOT_GITHUB_TOKEN=p4",
			"GH_CONFIG_DIR=/home/me/.config/gh",
			"GRAFANA_SERVICE_ACCOUNT_TOKEN=g1", "SUPABASE_ACCESS_TOKEN=s1", "LINEAR_TEST_API_KEY=l1",
			"SOME_TOKEN=s2", "OPENAI_API_KEY=o1", "AWS_SECRET_ACCESS_KEY=a1", "GITHUB_ACTIONS=true", "GH_HOST=github.com",
			"PATH=/usr/bin", "HOME=/home/me", "USER=me", "SHELL=/bin/zsh", "TERM=xterm-256color",
			"TMPDIR=/tmp/x", "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8", "TZ=UTC", "XDG_CONFIG_HOME=/home/me/.config",
			"HTTP_PROXY=http://127.0.0.1:8080", "https_proxy=http://127.0.0.1:8080", "NO_PROXY=localhost",
			"SSL_CERT_FILE=/etc/ssl/cert.pem", "NODE_EXTRA_CA_CERTS=/etc/ssl/extra.pem",
			"GOPATH=/home/me/go", "PLAYWRIGHT_BROWSERS_PATH=/opt/pw",
			"CLAUDE_CONFIG_DIR=/home/me/.claude", "ANTHROPIC_API_KEY=ak1", "ANTHROPIC_BASE_URL=https://api.example",
			"IDEA_LOOP_RUNTIME=orca", "RETRO_JUDGE_ORDER=after-first", "ORCA_APP_VERSION=1.2.3",
			"ANTIGRAVITY_APP_DATA_DIR=/tmp/agy",
		}
		snap := append([]string(nil), parent...)
		got := ReplayChildEnv(parent, "/run/dir/gh-config")
		if !reflect.DeepEqual(parent, snap) {
			t.Fatal("parent mutated")
		}
		m := map[string]string{}
		for _, kv := range got {
			k, v, _ := strings.Cut(kv, "=")
			m[k] = v
		}
		want := map[string]string{
			"PATH":                     "/usr/bin",
			"HOME":                     "/home/me",
			"USER":                     "me",
			"SHELL":                    "/bin/zsh",
			"TERM":                     "xterm-256color",
			"TMPDIR":                   "/tmp/x",
			"LANG":                     "en_US.UTF-8",
			"LC_ALL":                   "en_US.UTF-8",
			"TZ":                       "UTC",
			"XDG_CONFIG_HOME":          "/home/me/.config",
			"HTTP_PROXY":               "http://127.0.0.1:8080",
			"https_proxy":              "http://127.0.0.1:8080",
			"NO_PROXY":                 "localhost",
			"SSL_CERT_FILE":            "/etc/ssl/cert.pem",
			"NODE_EXTRA_CA_CERTS":      "/etc/ssl/extra.pem",
			"GOPATH":                   "/home/me/go",
			"PLAYWRIGHT_BROWSERS_PATH": "/opt/pw",
			"CLAUDE_CONFIG_DIR":        "/home/me/.claude",
			"ANTHROPIC_API_KEY":        "ak1",
			"ANTHROPIC_BASE_URL":       "https://api.example",
			"IDEA_LOOP_RUNTIME":        "orca",
			"RETRO_JUDGE_ORDER":        "after-first",
			"ORCA_APP_VERSION":         "1.2.3",
			"ANTIGRAVITY_APP_DATA_DIR": "/tmp/agy",
			"GH_CONFIG_DIR":            "/run/dir/gh-config",
		}
		if !reflect.DeepEqual(m, want) {
			t.Fatalf("got %+v\nwant %+v", m, want)
		}
	})

	t.Run("replayChildEnv: FAKE_ prefix is allowed under test runtime or custom test binary override, and stripped otherwise", func(t *testing.T) {
		parent := []string{"PATH=/usr/bin", "FAKE_LOG=/x/log", "FAKE_INIT_SERVERS=[]", "GRAFANA_TOKEN=secret"}
		gotInTest := ReplayChildEnv(parent, "/e")
		if v, ok := envLookup(gotInTest, "FAKE_LOG"); !ok || v != "/x/log" {
			t.Fatalf("expected FAKE_LOG under go test runtime, got %v", gotInTest)
		}
		if _, ok := envLookup(gotInTest, "GRAFANA_TOKEN"); ok {
			t.Fatalf("expected GRAFANA_TOKEN stripped, got %v", gotInTest)
		}

		origTestRuntime := isTestRuntime
		isTestRuntime = func() bool { return false }
		t.Cleanup(func() { isTestRuntime = origTestRuntime })

		gotProd := ReplayChildEnv(parent, "/e")
		if _, ok := envLookup(gotProd, "FAKE_LOG"); ok {
			t.Fatalf("expected FAKE_LOG stripped outside test runtime without custom bin, got %v", gotProd)
		}
		if _, ok := envLookup(gotProd, "FAKE_INIT_SERVERS"); ok {
			t.Fatalf("expected FAKE_INIT_SERVERS stripped outside test runtime without custom bin, got %v", gotProd)
		}

		withCustomBin := append(append([]string(nil), parent...), "RETRO_CLAUDE_BIN=/tmp/fake-claude")
		gotCustom := ReplayChildEnv(withCustomBin, "/e")
		if v, ok := envLookup(gotCustom, "FAKE_LOG"); !ok || v != "/x/log" {
			t.Fatalf("expected FAKE_LOG allowed with RETRO_CLAUDE_BIN, got %v", gotCustom)
		}

		withAgyBin := append(append([]string(nil), parent...), "RETRO_AGY_BIN=/tmp/fake-agy")
		gotAgy := ReplayChildEnv(withAgyBin, "/e")
		if v, ok := envLookup(gotAgy, "FAKE_LOG"); !ok || v != "/x/log" {
			t.Fatalf("expected FAKE_LOG allowed with RETRO_AGY_BIN, got %v", gotAgy)
		}
		if _, ok := envLookup(gotAgy, "GRAFANA_TOKEN"); ok {
			t.Fatalf("expected GRAFANA_TOKEN stripped with RETRO_AGY_BIN, got %v", gotAgy)
		}
	})

	t.Run("replayChildEnv: when the parent has no gh variables at all, GH_CONFIG_DIR is still set to the empty dir", func(t *testing.T) {
		if got := ReplayChildEnv([]string{"PATH=/usr/bin"}, "/e"); !reflect.DeepEqual(got, []string{"PATH=/usr/bin", "GH_CONFIG_DIR=/e"}) {
			t.Fatalf("%v", got)
		}
	})

	t.Run("the cost estimate is a range, scales with cases, and is stated in dollars", func(t *testing.T) {
		one := EstimateCostUsd(1)
		if !(one.Low > 0 && one.High > one.Low) || EstimateCostUsd(3).High != one.High*3 {
			t.Fatalf("%+v", one)
		}
	})

	t.Run("overrides: the human reverses one side of one run, in the annotations file", func(t *testing.T) {
		text := strings.Join([]string{
			"# case", "", "## 标注", "",
			"- 推翻 20261022T101500 改前=是 ｜ 产物里其实没有讲机制，判定会话看错了",
			"- 推翻 20261022T101500 改后：否 ｜ 讲的是别的东西",
			"- 推翻 20261023T090000 改后=是",
		}, "\n")
		want := map[string]JudgedAnswers{"20261022T101500": {Before: "yes", After: "no"}, "20261023T090000": {After: "yes"}}
		if got := ParseOverrides(text); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v want %+v", got, want)
		}
	})

	t.Run("settleVerdicts applies the human override for that run only, then decides", func(t *testing.T) {
		judged := JudgedAnswers{Before: "yes", After: "yes"}
		overrides := map[string]JudgedAnswers{"r1": {Before: "no"}, "r2": {After: "no"}}
		s1 := SettleVerdicts(judged, overrides, "r1")
		if s1 != (JudgedAnswers{Before: "no", After: "yes"}) || SettleVerdicts(judged, overrides, "r3") != judged || DecideOutcome(s1.Before, s1.After, false, false).Outcome != "pass" {
			t.Fatalf("s1=%+v", s1)
		}
	})

	t.Run(`projectName: the repository's own name, else its directory, else "project" when the name would give the test away`, func(t *testing.T) {
		nRoot := t.TempDir()
		mkRepo := func(dir, remote string) string {
			p := filepath.Join(nRoot, dir)
			_ = os.MkdirAll(p, 0o755)
			_, _ = gitCmd(p, "init", "-q")
			if remote != "" {
				_, _ = gitCmd(p, "remote", "add", "origin", remote)
			}
			return p
		}
		if ProjectName(mkRepo("wt-1", "git@github.com:acme/widgets.git")) != "widgets" ||
			ProjectName(mkRepo("wt-2", "https://github.com/acme/gadgets")) != "gadgets" ||
			ProjectName(mkRepo("plain-dir", "")) != "plain-dir" ||
			ProjectName(mkRepo("retro-before", "")) != "project" ||
			ProjectName(mkRepo("my eval repo", "")) != "project" ||
			ProjectName(mkRepo("wt-3", "git@github.com:acme/replay-lab.git")) != "wt-3" {
			t.Fatal("ProjectName mismatch")
		}
	})

	t.Run("fileBody gives the text of a text file and a one-line note for a binary one (no NUL byte reaches the judge prompt)", func(t *testing.T) {
		if FileBody([]byte("# 标题\n正文")) != "# 标题\n正文" {
			t.Fatal("text mismatch")
		}
		png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d}
		note := FileBody(png)
		if strings.ContainsRune(note, 0) || !strings.Contains(note, "二进制文件，12 字节") {
			t.Fatalf("note=%q", note)
		}
		if strings.ContainsRune(BuildJudgePrompt(sampleSmallCase(), BuildArtifact(ArtifactInput{ResultText: "r", Files: []ArtifactFile{{Path: "a.png", Content: note}}}, 0, 0), "B"), 0) {
			t.Fatal("NUL reached judge prompt")
		}
	})

	seq := 0
	toolEv := func(name string, input map[string]any, parent any) map[string]any {
		seq++
		return map[string]any{
			"type": "assistant", "session_id": "s1", "parent_tool_use_id": parent,
			"message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": "x" + string(rune('a'+seq%26)), "name": name, "input": input}}},
		}
	}
	change := ChangeSet{
		Files:  []string{"skills/engineering/demo/SKILL.md", "skills/engineering/demo/references/more.md", "agents/helper.md"},
		Skills: []string{"idea-loop:demo"},
		Agents: []string{"idea-loop:helper"},
	}
	roots := []string{"/tmp/ab12/idea-loop", "/private/tmp/ab12/idea-loop"}
	traceOf := func(t *testing.T, events []map[string]any, relDirs []string) *trace.Session {
		t.Helper()
		dir := t.TempDir()
		file := filepath.Join(dir, "run.stream.jsonl")
		lines := make([]string, 0, len(events)+1)
		initB, _ := json.Marshal(map[string]any{"type": "system", "subtype": "init", "session_id": "s1"})
		lines = append(lines, string(initB))
		for _, e := range events {
			b, _ := json.Marshal(e)
			lines = append(lines, string(b))
		}
		_ = os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
		scope, err := trace.NewPluginScope(roots, relDirs)
		if err != nil {
			t.Fatal(err)
		}
		s, err := trace.ReadSessionWith(file, trace.Deps{}, scope)
		if err != nil {
			t.Fatal(err)
		}
		return &s
	}

	t.Run("exercisedBy: a Read of a changed file under the post-change plugin dir counts, and says which file", func(t *testing.T) {
		if got := ExercisedBy(traceOf(t, []map[string]any{toolEv("Read", map[string]any{"file_path": "/tmp/ab12/idea-loop/skills/engineering/demo/references/more.md"}, nil)}, nil), change, ExercisedOptions{}); got != (Exercised{Status: "hit", Via: "read", Name: "skills/engineering/demo/references/more.md", Changed: 3}) {
			t.Fatalf("%+v", got)
		}
		if got := ExercisedBy(traceOf(t, []map[string]any{toolEv("Read", map[string]any{"file_path": "/private/tmp/ab12/idea-loop/agents/helper.md"}, nil)}, nil), change, ExercisedOptions{}); got.Name != "agents/helper.md" {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("exercisedBy: a Skill call for the skill a changed SKILL.md or reference belongs to counts", func(t *testing.T) {
		if got := ExercisedBy(traceOf(t, []map[string]any{toolEv("Skill", map[string]any{"skill": "idea-loop:demo"}, nil)}, nil), change, ExercisedOptions{}); got != (Exercised{Status: "hit", Via: "skill", Name: "idea-loop:demo", Changed: 3}) {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("exercisedBy: an Agent call for the agent a changed definition is counts", func(t *testing.T) {
		if got := ExercisedBy(traceOf(t, []map[string]any{toolEv("Agent", map[string]any{"subagent_type": "idea-loop:helper"}, nil)}, nil), change, ExercisedOptions{}); got != (Exercised{Status: "hit", Via: "agent", Name: "idea-loop:helper", Changed: 3}) {
			t.Fatalf("%+v", got)
		}
		if got := ExercisedBy(traceOf(t, []map[string]any{toolEv("Task", map[string]any{"subagent_type": "idea-loop:helper"}, nil)}, nil), change, ExercisedOptions{}); got.Status != "hit" {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("exercisedBy: a hit inside a sub-agent counts like one in the main session", func(t *testing.T) {
		if got := ExercisedBy(traceOf(t, []map[string]any{toolEv("Skill", map[string]any{"skill": "idea-loop:demo"}, "toolu_parent")}, nil), change, ExercisedOptions{}); got.Status != "hit" {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("exercisedBy: a Bash command that reads a changed file by its full path counts", func(t *testing.T) {
		got := ExercisedBy(traceOf(t, []map[string]any{toolEv("Bash", map[string]any{"command": "cat /tmp/ab12/idea-loop/skills/engineering/demo/SKILL.md | head"}, nil)}, nil), change, ExercisedOptions{})
		if got.Status != "hit" || got.Via != "read" || got.Name != "skills/engineering/demo/SKILL.md" {
			t.Fatalf("%+v", got)
		}
	})

	// A Bash path with `*`, `?` or `[` counts like a literal one: the files it points at are the files under the plugin
	// root (or its project copy) the shell would expand it to.
	globRoot := t.TempDir()
	for _, f := range append([]string{"skills/engineering/other/SKILL.md"}, change.Files...) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(globRoot, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(globRoot, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	globRun := func(t *testing.T, command string, relDirs []string) Exercised {
		t.Helper()
		file := filepath.Join(t.TempDir(), "run.stream.jsonl")
		initB, _ := json.Marshal(map[string]any{"type": "system", "subtype": "init", "session_id": "s1"})
		evB, _ := json.Marshal(toolEv("Bash", map[string]any{"command": command}, nil))
		_ = os.WriteFile(file, []byte(string(initB)+"\n"+string(evB)+"\n"), 0o644)
		scope, err := trace.NewPluginScope([]string{globRoot}, relDirs)
		if err != nil {
			t.Fatal(err)
		}
		s, err := trace.ReadSessionWith(file, trace.Deps{}, scope)
		if err != nil {
			t.Fatal(err)
		}
		return ExercisedBy(&s, change, ExercisedOptions{})
	}
	idea := []string{"idea-loop"}

	t.Run("exercisedBy: a Bash path with a wildcard that points at a changed file counts as a read, and says which file", func(t *testing.T) {
		for command, want := range map[string]string{
			"cat idea-loop/skills/*/demo/SKILL.md":            "skills/engineering/demo/SKILL.md",
			"cat " + globRoot + "/skills/*/demo/SKILL.md":     "skills/engineering/demo/SKILL.md",
			"cat idea-loop/skills/engineering/demo/*.md":      "skills/engineering/demo/SKILL.md",
			"head idea-loop/skills/engineering/dem?/SKILL.md": "skills/engineering/demo/SKILL.md",
			"cat ./idea-loop/agents/[h]elper.md":              "agents/helper.md",
			"grep -n x idea-loop/skills/**/more.md":           "skills/engineering/demo/references/more.md",
		} {
			if got := globRun(t, command, idea); got != (Exercised{Status: "hit", Via: "read", Name: want, Changed: 3}) {
				t.Errorf("%s: %+v, want a hit on %s", command, got, want)
			}
		}
	})

	t.Run("exercisedBy: a wildcard that points at no changed file (another skill, `*` across a `/`, another root, no project copy) is not a read", func(t *testing.T) {
		for _, c := range []struct {
			command string
			relDirs []string
		}{
			{"cat idea-loop/skills/*/other/SKILL.md", idea},
			{"cat idea-loop/*/SKILL.md", idea}, // `*` does not cross a `/`
			{"cat /elsewhere/idea-loop/skills/*/demo/SKILL.md", idea},
			{"cat idea-loop/skills/*/demo/SKILL.md", nil}, // no project copy of the plugin: a relative wildcard does not count
		} {
			if got := globRun(t, c.command, c.relDirs); got.Status != "miss" {
				t.Errorf("%s: %+v, want a miss", c.command, got)
			}
		}
	})

	t.Run("exercisedBy: a word whose brackets are no valid pattern (`[z-a]`) is not a glob and does not throw; the literal path next to it still counts", func(t *testing.T) {
		if got := globRun(t, "grep -Fn '[z-a]' idea-loop/skills/engineering/demo/SKILL.md", idea); got.Status != "hit" || got.Name != "skills/engineering/demo/SKILL.md" {
			t.Fatalf("%+v", got)
		}
		if got := globRun(t, "cat idea-loop/skills/engineering/[z-a]emo/SKILL.md", idea); got.Status != "miss" {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("exercisedBy: a bracket expression, negated or not, never matches a `/`, as in the shell", func(t *testing.T) {
		for command, want := range map[string]string{
			"head -n 1 idea-loop/skills[!x]engineering/demo/SKILL.md": "miss",
			"head -n 1 idea-loop/skills[^x]engineering/demo/SKILL.md": "miss",
			"head -n 1 idea-loop/skills[/]engineering/demo/SKILL.md":  "miss",
			"head -n 1 idea-loop/skills/[!x]ngineering/demo/SKILL.md": "hit", // a negated class still matches an ordinary character
		} {
			if got := globRun(t, command, idea); got.Status != want {
				t.Errorf("%s: %+v, want %s", command, got, want)
			}
		}
	})

	t.Run("exercisedBy: POSIX character classes inside brackets mean what they mean in the shell", func(t *testing.T) {
		for command, want := range map[string]string{
			"head -n 1 idea-loop/skills/[[:alpha:]]*/demo/SKILL.md":             "hit",
			"cat idea-loop/skills/engineering/demo/[[:upper:]]KILL.md":          "hit",
			"cat idea-loop/skills/engineering/[[:lower:][:digit:]]emo/SKILL.md": "hit",
			"cat idea-loop/skills/engineering/demo/[![:lower:]]KILL.md":         "hit",
			"cat idea-loop/skills/[[:digit:]]*/demo/SKILL.md":                   "miss",
			"cat idea-loop/skills/engineering/demo/[[:lower:]]KILL.md":          "miss",
		} {
			if got := globRun(t, command, idea); got.Status != want {
				t.Errorf("%s: %+v, want %s", command, got, want)
			}
		}
	})

	t.Run("exercisedBy: a prompt that starts with the changed skill's slash command counts: the harness loaded it, no tool call shows it", func(t *testing.T) {
		got := ExercisedBy(traceOf(t, nil, nil), change, ExercisedOptions{Prompt: "/idea-loop:demo 做这件事"})
		if got.Status != "hit" || got.Via != "skill" || got.Name != "idea-loop:demo" {
			t.Fatalf("%+v", got)
		}
		if ExercisedBy(traceOf(t, nil, nil), change, ExercisedOptions{Prompt: "/idea-loop:other 做这件事"}).Status != "miss" {
			t.Fatal("other slash should miss")
		}
	})

	t.Run("exercisedBy: nothing used, or only things the change did not touch: not used", func(t *testing.T) {
		unrelated := []map[string]any{
			toolEv("Read", map[string]any{"file_path": "/tmp/ab12/idea-loop/skills/engineering/other/SKILL.md"}, nil),
			toolEv("Read", map[string]any{"file_path": "/elsewhere/idea-loop/skills/engineering/demo/SKILL.md"}, nil),
			toolEv("Skill", map[string]any{"skill": "idea-loop:other"}, nil),
			toolEv("Skill", map[string]any{"skill": "other-plugin:demo"}, nil),
			toolEv("Agent", map[string]any{"subagent_type": "idea-loop:other"}, nil),
			toolEv("Bash", map[string]any{"command": "ls /tmp/ab12/idea-loop/skills"}, nil),
		}
		if ExercisedBy(traceOf(t, unrelated, nil), change, ExercisedOptions{}) != (Exercised{Status: "miss", Changed: 3}) ||
			ExercisedBy(traceOf(t, nil, nil), change, ExercisedOptions{}) != (Exercised{Status: "miss", Changed: 3}) {
			t.Fatal("expected miss")
		}
	})

	injectedFiles := []string{"runtime/capabilities.md", "runtime/claude-desktop.md", "runtime/magi.md"}

	t.Run(`exercisedBy: a change to an injected file counts as used with no read or call in the stream, via "injected"`, func(t *testing.T) {
		for _, pair := range [][2]string{{"claude-desktop", injectedFiles[0]}, {"claude-desktop", injectedFiles[1]}, {"magi", injectedFiles[2]}, {"magi", injectedFiles[0]}} {
			if got := ExercisedBy(traceOf(t, nil, nil), ChangeSet{Files: []string{pair[1]}}, ExercisedOptions{Runtime: pair[0]}); got != (Exercised{Status: "hit", Via: "injected", Name: pair[1], Changed: 1}) {
				t.Errorf("%v: %+v", pair, got)
			}
		}
	})

	t.Run("exercisedBy: the other runtime's reference is not injected: a change only to it needs a read or a call", func(t *testing.T) {
		onlyMagi := ChangeSet{Files: []string{injectedFiles[2]}}
		onlyDesktop := ChangeSet{Files: []string{injectedFiles[1]}}
		if ExercisedBy(traceOf(t, nil, nil), onlyMagi, ExercisedOptions{Runtime: "claude-desktop"}) != (Exercised{Status: "miss", Changed: 1}) ||
			ExercisedBy(traceOf(t, nil, nil), onlyDesktop, ExercisedOptions{Runtime: "claude-desktop"}) != (Exercised{Status: "hit", Via: "injected", Name: injectedFiles[1], Changed: 1}) ||
			ExercisedBy(traceOf(t, nil, nil), onlyDesktop, ExercisedOptions{Runtime: "magi"}) != (Exercised{Status: "miss", Changed: 1}) {
			t.Fatal("runtime mismatch")
		}
		if r := ExercisedBy(traceOf(t, []map[string]any{toolEv("Read", map[string]any{"file_path": "/tmp/ab12/idea-loop/runtime/magi.md"}, nil)}, nil), onlyMagi, ExercisedOptions{Runtime: "claude-desktop"}); r.Status != "hit" || r.Via != "read" {
			t.Fatalf("%+v", r)
		}
		if s := ExercisedBy(traceOf(t, []map[string]any{toolEv("Skill", map[string]any{"skill": "idea-loop:runtime"}, nil)}, nil), onlyMagi, ExercisedOptions{Runtime: "claude-desktop"}); s.Status != "miss" {
			t.Fatalf("%+v", s)
		}
	})

	t.Run("exercisedBy: without a known runtime (unknown forced name, or none given) nothing is injected", func(t *testing.T) {
		for _, f := range injectedFiles {
			if ExercisedBy(traceOf(t, nil, nil), ChangeSet{Files: []string{f}}, ExercisedOptions{}).Status != "miss" {
				t.Errorf("%s should miss", f)
			}
		}
	})

	t.Run("exercisedBy: when the stream also shows a read, that is what is reported, not the injection", func(t *testing.T) {
		r := ExercisedBy(traceOf(t, []map[string]any{toolEv("Read", map[string]any{"file_path": "/tmp/ab12/idea-loop/runtime/claude-desktop.md"}, nil)}, nil), ChangeSet{Files: []string{injectedFiles[1]}}, ExercisedOptions{Runtime: "claude-desktop"})
		if r.Status != "hit" || r.Via != "read" {
			t.Fatalf("%+v", r)
		}
	})

	t.Run("exercisedBy: a change only to other skills, or to other files under runtime/, is still not used", func(t *testing.T) {
		if ExercisedBy(traceOf(t, nil, nil), ChangeSet{Files: []string{"skills/engineering/demo/SKILL.md"}, Skills: []string{"idea-loop:demo"}}, ExercisedOptions{Runtime: "claude-desktop"}) != (Exercised{Status: "miss", Changed: 1}) {
			t.Fatal("demo should miss")
		}
		for _, f := range []string{"skills/productivity/evidence/references/more.md", "runtime/notes.md", "skills/productivity/runtime-extra/SKILL.md", "agents/evidence.md"} {
			if ExercisedBy(traceOf(t, nil, nil), ChangeSet{Files: []string{f}}, ExercisedOptions{Runtime: "claude-desktop"}).Status != "miss" {
				t.Errorf("%s should miss", f)
			}
		}
		mixed := ChangeSet{Files: []string{"skills/engineering/demo/SKILL.md", injectedFiles[1]}, Skills: []string{"idea-loop:demo"}}
		if got := ExercisedBy(traceOf(t, nil, nil), mixed, ExercisedOptions{Runtime: "claude-desktop"}); got != (Exercised{Status: "hit", Via: "injected", Name: injectedFiles[1], Changed: 2}) {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("exercisedBy: an empty change set (only scripts changed) is not applicable, whatever the run did", func(t *testing.T) {
		if got := ExercisedBy(traceOf(t, []map[string]any{toolEv("Skill", map[string]any{"skill": "idea-loop:demo"}, nil)}, nil), ChangeSet{}, ExercisedOptions{}); got != (Exercised{Status: "na", Changed: 0}) {
			t.Fatalf("%+v", got)
		}
	})

	t.Run(`applyExercised: not used turns any judged outcome into "not-exercised" and keeps what the judge said; used or n/a leaves it`, func(t *testing.T) {
		pass := DecideOutcome("no", "yes", false, false)
		miss := ApplyExercised(pass, &Exercised{Status: "miss", Changed: 2})
		if miss.Outcome != "not-exercised" || !strings.Contains(miss.Reason, "用例没测到改动") || miss.JudgedOutcome != "pass" || !strings.Contains(miss.Reason, "改前答「否」") {
			t.Fatalf("%+v", miss)
		}
		if ApplyExercised(DecideOutcome("no", "no", false, false), &Exercised{Status: "miss", Changed: 2}).Outcome != "not-exercised" ||
			ApplyExercised(pass, &Exercised{Status: "hit", Via: "read", Name: "a", Changed: 1}) != pass ||
			ApplyExercised(pass, &Exercised{Status: "na", Changed: 0}) != pass ||
			ApplyExercised(pass, nil) != pass {
			t.Fatal("applyExercised mismatch")
		}
	})

	putFile := func(root, rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(text), 0o644)
	}

	t.Run("changeSetOf: files added or modified under skills/, agents/ and runtime/, the skills and agents they belong to, nothing else", func(t *testing.T) {
		root := t.TempDir()
		for _, dir := range []string{"before", "after"} {
			v := "old"
			if dir == "after" {
				v = "new"
			}
			putFile(root, dir+"/skills/engineering/same/SKILL.md", "same")
			putFile(root, dir+"/skills/engineering/edited/SKILL.md", v)
			putFile(root, dir+"/skills/engineering/refs/SKILL.md", "same")
			putFile(root, dir+"/skills/engineering/refs/references/a.md", v)
			putFile(root, dir+"/agents/kept.md", "same")
			putFile(root, dir+"/agents/edited.md", v)
			putFile(root, dir+"/scripts/tool.mjs", v)
			putFile(root, dir+"/runtime/magi.md", v)
			putFile(root, dir+"/runtime/claude-desktop.md", "same")
		}
		putFile(root, "after/skills/productivity/brand-new/SKILL.md", "x")
		putFile(root, "after/skills/productivity/brand-new/references/deep/b.md", "x")
		putFile(root, "after/agents/added.md", "x")
		putFile(root, "after/skills/engineering/same/.DS_Store", "junk")
		putFile(root, "before/skills/engineering/gone/SKILL.md", "deleted")
		putFile(root, "after/.claude-plugin/plugin.json", `{"name":"my-plugin"}`)
		cs := ChangeSetOf(filepath.Join(root, "before"), filepath.Join(root, "after"), "")
		wantFiles := []string{"agents/added.md", "agents/edited.md", "runtime/magi.md", "skills/engineering/edited/SKILL.md", "skills/engineering/refs/references/a.md", "skills/productivity/brand-new/SKILL.md", "skills/productivity/brand-new/references/deep/b.md"}
		if !reflect.DeepEqual(cs.Files, wantFiles) || !reflect.DeepEqual(cs.Skills, []string{"my-plugin:brand-new", "my-plugin:edited", "my-plugin:refs"}) || !reflect.DeepEqual(cs.Agents, []string{"my-plugin:added", "my-plugin:edited"}) {
			t.Fatalf("%+v", cs)
		}
		putFile(root, "plain-plugin/skills/x/y/SKILL.md", "x")
		if !reflect.DeepEqual(ChangeSetOf(filepath.Join(root, "empty-before"), filepath.Join(root, "plain-plugin"), "").Skills, []string{"plain-plugin:y"}) {
			t.Fatal("fallback plugin name")
		}
		same := ChangeSetOf(filepath.Join(root, "before"), filepath.Join(root, "before"), "")
		if len(same.Files)+len(same.Skills)+len(same.Agents) != 0 {
			t.Fatalf("same=%+v", same)
		}
	})

	t.Run("home copy: docs/ and the bootstrap files that exist go in; code and the repository's own AGENTS.md / CLAUDE.md stay out", func(t *testing.T) {
		if !reflect.DeepEqual(HomeCopyEntries([]string{"src", "docs", "REVIEW.md", "AGENTS.md", "CLAUDE.md", "package.json", "DEVELOPMENT.md"}), []string{"docs", "DEVELOPMENT.md", "REVIEW.md"}) ||
			len(HomeCopyEntries([]string{"src", "README.md", "SEO.md"})) != 0 {
			t.Fatal("HomeCopyEntries mismatch")
		}
	})

	t.Run("the project list line is read back as this project, with the path and remote it was given", func(t *testing.T) {
		entry := home.Entry{Name: "demo-app", Path: "/tmp/abc/demo-app", Remote: "git@github.com:acme/Demo-App.git"}
		if ProjectListLine(entry) != "demo-app（项目）: /tmp/abc/demo-app. Clone from git@github.com:acme/Demo-App.git if missing." ||
			!reflect.DeepEqual(home.ParseProjects(HomeAgentsMd(entry)), []home.Entry{entry}) ||
			HomeProjectName("Demo-App") != "demo-app" ||
			HomeRemote("https://github.com/acme/x.git\n", "x") != "https://github.com/acme/x.git" ||
			home.NormalizeRemote(HomeRemote("", "x")) == "" {
			t.Fatal("project list helpers mismatch")
		}
	})

	t.Run("registering a project in a home that has it: the line is replaced (name kept, path now the run's checkout); a home without it: the line is added; nothing else changes", func(t *testing.T) {
		entry := home.Entry{Name: "x", Path: "/run/x", Remote: "https://github.com/acme/x"}
		agents := strings.Join([]string{"# home", "", "## 设备地图", "", "地图", "", "## 项目", "", "other（别的）: ~/o. Clone from https://github.com/acme/o if missing.", "app（真实）: ~/projects/app. Clone from git@github.com:acme/x.git if missing.", "", "## 后面", "", "别的段", ""}, "\n")
		replaced := RegisterProject(agents, entry)
		got := home.ParseProjects(replaced)
		if len(got) != 2 || got[1].Name != "app" || got[1].Path != "/run/x" || !strings.Contains(replaced, "## 后面\n\n别的段") {
			t.Fatalf("replaced: %+v", got)
		}
		added := RegisterProject(agents, home.Entry{Name: "x", Path: "/run/x", Remote: "https://github.com/acme/new"})
		if len(home.ParseProjects(added)) != 3 || strings.Index(added, "x（项目）") >= strings.Index(added, "## 后面") {
			t.Fatalf("added: %s", added)
		}
		if p := home.ParseProjects(RegisterProject("", entry)); len(p) != 1 || p[0].Name != "x" {
			t.Fatalf("empty: %+v", p)
		}
	})

	t.Run("who is given what: an old case gives the post-change side a home built from the commit and the pre-change side an empty one; a case with home_commit gives both the home cut from it", func(t *testing.T) {
		if HomeSourceOf(Case{}, "before", false) != "empty" || HomeSourceOf(Case{}, "after", false) != "project-docs" ||
			HomeSourceOf(Case{HomeCommit: "abc1234"}, "before", false) != "home-commit" || HomeSourceOf(Case{HomeCommit: "abc1234"}, "after", false) != "home-commit" {
			t.Fatal("HomeSourceOf mismatch")
		}
		env := []string{"PATH=/bin", "IDEA_LOOP_HOME=/the/machines/own/home"}
		w := WithHome(env, "/tmp/x/home")
		if v, _ := envLookup(w, "IDEA_LOOP_HOME"); v != "/tmp/x/home" {
			t.Fatal("WithHome failed")
		}
		if v, _ := envLookup(env, "IDEA_LOOP_HOME"); v != "/the/machines/own/home" {
			t.Fatal("WithHome mutated input")
		}
	})

	t.Run("the artifact says where home is and lists what the run wrote there, apart from the workspace; without a home it is as before", func(t *testing.T) {
		a := BuildArtifact(ArtifactInput{ResultText: "停在这", HasHome: true, HomeFiles: []ArtifactFile{{Path: "projects/x/docs/spec/s/s.md", Content: "SPEC"}}, HomePath: "/tmp/r4nd/home"}, 0, 0)
		if !strings.Contains(a, "## home（/tmp/r4nd/home）里写下或改动的文件") || !strings.Contains(a, "### projects/x/docs/spec/s/s.md\n\nSPEC") || !strings.Contains(a, "## 工作区里写下或改动的文件\n\n（没有写下或改动的文件）") {
			t.Fatalf("a=%s", a)
		}
		if strings.Contains(BuildArtifact(ArtifactInput{ResultText: "r"}, 0, 0), "home") {
			t.Fatal("no-home should not mention home")
		}
	})

	t.Run("pluginDiffOf: every file that differs between the two plugin dirs, added, edited or deleted, dot-files and files outside skills/ and agents/ included; same files, .DS_Store and the plugin's top-level evals/ are not", func(t *testing.T) {
		root := t.TempDir()
		for _, dir := range []string{"before", "after"} {
			putFile(root, dir+"/skills/a/SKILL.md", "same")
			putFile(root, dir+"/skills/b/SKILL.md", dir)
			putFile(root, dir+"/hooks/hooks.json", dir)
			putFile(root, dir+"/.claude-plugin/plugin.json", dir)
		}
		putFile(root, "before/agents/gone.md", "x")
		putFile(root, "after/scripts/new.mjs", "x")
		putFile(root, "after/.mcp.json", "{}")
		putFile(root, "after/skills/a/.DS_Store", "junk")
		putFile(root, "before/evals/retro/cases/c/case.json", "before")
		putFile(root, "after/evals/retro/cases/c/case.json", "after")
		putFile(root, "after/evals/retro/cases/d/case.json", "new")
		putFile(root, "before/evals/retro/cases/e/annotations.md", "gone")
		putFile(root, "before/skills/b/evals/keep.md", "before")
		putFile(root, "after/skills/b/evals/keep.md", "after")
		want := []string{".claude-plugin/plugin.json", ".mcp.json", "agents/gone.md", "hooks/hooks.json", "scripts/new.mjs", "skills/b/SKILL.md", "skills/b/evals/keep.md"}
		if got := PluginDiffOf(filepath.Join(root, "before"), filepath.Join(root, "after")); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
		if len(PluginDiffOf(filepath.Join(root, "before"), filepath.Join(root, "before"))) != 0 {
			t.Fatal("same should be empty")
		}
	})

	t.Run("swapPluginFiles: writes this side's version, removes what this side lacks, leaves the rest; does nothing without the same-named plugin at relDir", func(t *testing.T) {
		root := t.TempDir()
		putFile(root, "side/.claude-plugin/plugin.json", `{"name":"p"}`)
		putFile(root, "side/skills/x/SKILL.md", "side x")
		putFile(root, "side/skills/new/deep/SKILL.md", "side new")
		mkProj := func() string {
			p := filepath.Join(root, "project")
			_ = os.RemoveAll(p)
			putFile(root, "project/tools/p/.claude-plugin/plugin.json", `{"name":"p"}`)
			putFile(root, "project/tools/p/skills/x/SKILL.md", "old x")
			putFile(root, "project/tools/p/skills/gone/SKILL.md", "old gone")
			putFile(root, "project/tools/p/skills/keep/SKILL.md", "old keep")
			putFile(root, "project/README.md", "readme")
			return p
		}
		diff := []string{"skills/x/SKILL.md", "skills/new/deep/SKILL.md", "skills/gone/SKILL.md"}
		p := mkProj()
		if !SwapPluginFiles(p, "tools/p", filepath.Join(root, "side"), filepath.Join(root, "side"), diff) {
			t.Fatal("expected true")
		}
		readAt := func(rel string) string {
			b, err := os.ReadFile(filepath.Join(p, "tools/p", filepath.FromSlash(rel)))
			if err != nil {
				return "<nil>"
			}
			return string(b)
		}
		if readAt("skills/x/SKILL.md") != "side x" || readAt("skills/new/deep/SKILL.md") != "side new" || readAt("skills/gone/SKILL.md") != "<nil>" || readAt("skills/keep/SKILL.md") != "old keep" {
			t.Fatal("swap content mismatch")
		}
		p = mkProj()
		if SwapPluginFiles(p, "elsewhere", filepath.Join(root, "side"), filepath.Join(root, "side"), diff) {
			t.Fatal("elsewhere should be false")
		}
		putFile(root, "project/tools/p/.claude-plugin/plugin.json", `{"name":"not-p"}`)
		if SwapPluginFiles(p, "tools/p", filepath.Join(root, "side"), filepath.Join(root, "side"), diff) || readAt("skills/x/SKILL.md") != "old x" {
			t.Fatal("wrong plugin name should not swap")
		}
	})

	t.Run("pluginRelDirOf: the plugin's dir in its git repository (empty at the repo root); a dir outside any repo counts as <repo root>/<its own name>", func(t *testing.T) {
		root := t.TempDir()
		_ = os.MkdirAll(filepath.Join(root, "nested", "my-plugin"), 0o755)
		_, _ = gitCmd(root, "init", "-q")
		if PluginRelDirOf(filepath.Join(root, "nested", "my-plugin")) != "nested/my-plugin" || PluginRelDirOf(root) != "" {
			t.Fatal("git relDir mismatch")
		}
		loose := t.TempDir()
		_ = os.MkdirAll(filepath.Join(loose, "my-plugin"), 0o755)
		if PluginRelDirOf(filepath.Join(loose, "my-plugin")) != "my-plugin" {
			t.Fatal("loose relDir mismatch")
		}
	})

	t.Run("exercisedBy: a Bash command naming a changed file by its path relative to the project counts when that project dir is given; not as the tail of a longer path or a different file", func(t *testing.T) {
		ch := ChangeSet{Files: []string{"skills/a/SKILL.md"}, Skills: []string{"p:a"}}
		used := func(cmd string, relDirs []string) string {
			return ExercisedBy(traceOf(t, []map[string]any{toolEv("Bash", map[string]any{"command": cmd}, nil)}, relDirs), ch, ExercisedOptions{}).Status
		}
		if used("cat tools/p/skills/a/SKILL.md", []string{"tools/p"}) != "hit" ||
			used("cat ./tools/p/skills/a/SKILL.md", []string{"tools/p"}) != "hit" ||
			used(`head -5 "tools/p/skills/a/SKILL.md" && ls`, []string{"tools/p"}) != "hit" ||
			used("cat /elsewhere/tools/p/skills/a/SKILL.md", []string{"tools/p"}) != "miss" ||
			used("cat tools/p/skills/b/SKILL.md", []string{"tools/p"}) != "miss" ||
			used("cat tools/p/skills/a/SKILL.md", nil) != "miss" {
			t.Fatal("relative Bash path check failed")
		}
	})

	t.Run("exercisedBy: a skill loaded inside a sub-agent comes from the health's own sub-agent list, and the main session's list does not hold it", func(t *testing.T) {
		tr := traceOf(t, []map[string]any{toolEv("Skill", map[string]any{"skill": "idea-loop:demo"}, "toolu_parent")}, nil)
		if len(tr.Skills) != 0 || tr.Subagents.Skills["idea-loop:demo"] != 1 || ExercisedBy(tr, change, ExercisedOptions{}) != (Exercised{Status: "hit", Via: "skill", Name: "idea-loop:demo", Changed: 3}) {
			t.Fatalf("skills=%v sub=%v", tr.Skills, tr.Subagents.Skills)
		}
	})

	t.Run("exercisedBy: a trace with none of the fields (a plugin never asked about) is a miss, not a crash", func(t *testing.T) {
		if ExercisedBy(&trace.Session{}, change, ExercisedOptions{}) != (Exercised{Status: "miss", Changed: 3}) ||
			ExercisedBy(nil, change, ExercisedOptions{}) != (Exercised{Status: "miss", Changed: 3}) {
			t.Fatal("empty/nil trace should miss")
		}
	})

	t.Run("RULE_SECTIONS are the headings of the plugin's own fixed text, in order (the runner and dyna name the same three sections)", func(t *testing.T) {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "idea-loop", filepath.FromSlash(RulesFile)))
		if err != nil {
			t.Fatal(err)
		}
		var headings []string
		for _, l := range strings.Split(string(b), "\n") {
			if m := h2HeadingRe.FindStringSubmatch(l); m != nil {
				headings = append(headings, m[1])
			}
		}
		if !reflect.DeepEqual(headings, RuleSections) {
			t.Fatalf("got %v want %v", headings, RuleSections)
		}
	})

	t.Run("sectionsOf: the named sections only, each from its heading to the next one, in file order; a ## in a code block ends nothing; none gives an empty string", func(t *testing.T) {
		doc := strings.Join([]string{"# home", "", "## 沟通", "", "规矩一", "", "```", "## 不是标题", "```", "", "## 设备地图", "", "地图", "", "## 证据", "", "规矩二", ""}, "\n")
		want := "## 沟通\n\n规矩一\n\n```\n## 不是标题\n```\n\n## 证据\n\n规矩二"
		if SectionsOf(doc, nil) != want || SectionsOf("# home\n\n## 设备地图\n\n地图\n", nil) != "" {
			t.Fatalf("sectionsOf mismatch")
		}
	})

	t.Run("rulesMemoryMd keeps what the memory file already holds and adds the sections after it; withDyna sets the side's own dyna and changes nothing else", func(t *testing.T) {
		if RulesMemoryMd("## 沟通\n\nx", "") != "## 沟通\n\nx\n" || RulesMemoryMd("## 沟通\n\nx", "项目自己的记忆\n\n") != "项目自己的记忆\n\n## 沟通\n\nx\n" {
			t.Fatal("RulesMemoryMd mismatch")
		}
		env := []string{"PATH=/bin", "IDEA_LOOP_DYNA_BIN=/a/dyna"}
		withB := WithDyna(env, "/b/dyna")
		if v, _ := envLookup(withB, "IDEA_LOOP_DYNA_BIN"); v != "/b/dyna" {
			t.Fatal("WithDyna failed")
		}
		if v, _ := envLookup(env, "IDEA_LOOP_DYNA_BIN"); v != "/a/dyna" {
			t.Fatal("WithDyna mutated input")
		}
		if !reflect.DeepEqual(WithDyna(env, ""), env) {
			t.Fatal("empty WithDyna should leave env untouched")
		}
	})

	t.Run(`a guard case watches that a rule does not reach too far: the post-change answer alone decides, a pre-change "yes" is expected there`, func(t *testing.T) {
		if DecideOutcome("是", "是", true, false).Outcome != "pass" ||
			DecideOutcome("否", "是", true, false).Outcome != "pass" ||
			DecideOutcome("是", "否", true, false).Outcome != "fail" ||
			DecideOutcome("是", "是", false, false).Outcome != "case-missed" ||
			DecideOutcome("是", "不知道", true, false).Outcome != "inconclusive" {
			t.Fatal("guard decision mismatch")
		}
	})

	t.Run("validateCase: guard is optional and, when given, true or false", func(t *testing.T) {
		for _, v := range []any{true, false} {
			c := smallCaseMap()
			c["guard"] = v
			if len(ValidateCaseRaw(c)) != 0 {
				t.Errorf("guard=%v failed", v)
			}
		}
		if len(ValidateCaseRaw(smallCaseMap())) != 0 {
			t.Error("without guard failed")
		}
		c := smallCaseMap()
		c["guard"] = "yes"
		if !reflect.DeepEqual(problemFields(c), []string{"guard"}) {
			t.Error("guard=yes should fail")
		}
	})

	t.Run("a pre-change plugin that already reads the knowledge base from home (its hooks tell the session where home is) is given the built home too; an older one still gets an empty one", func(t *testing.T) {
		if HomeSourceOf(Case{}, "before", true) != "project-docs" || HomeSourceOf(Case{}, "before", false) != "empty" || HomeSourceOf(Case{HomeCommit: "abc1234"}, "before", true) != "home-commit" {
			t.Fatal("HomeSourceOf readsHome mismatch")
		}
		root := t.TempDir()
		withHook := filepath.Join(root, "with")
		_ = os.MkdirAll(filepath.Join(withHook, "hooks"), 0o755)
		_ = os.WriteFile(filepath.Join(withHook, "hooks", "hooks.json"), []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"\"${CLAUDE_PLUGIN_ROOT}/bin/dyna\" home map --hook"}]}]}}`), 0o644)
		without := filepath.Join(root, "without")
		_ = os.MkdirAll(filepath.Join(without, "hooks"), 0o755)
		_ = os.WriteFile(filepath.Join(without, "hooks", "hooks.json"), []byte(`{"hooks":{}}`), 0o644)
		if !PluginReadsHome(withHook) || PluginReadsHome(without) || PluginReadsHome(filepath.Join(root, "missing")) || PluginReadsHome("") {
			t.Fatal("PluginReadsHome mismatch")
		}
	})

	t.Run("validateCase: browser is optional and, when given, true or false", func(t *testing.T) {
		for _, v := range []any{true, false} {
			c := smallCaseMap()
			c["browser"] = v
			if len(ValidateCaseRaw(c)) != 0 {
				t.Errorf("browser=%v failed", v)
			}
		}
		c := smallCaseMap()
		c["browser"] = "yes"
		if !reflect.DeepEqual(problemFields(c), []string{"browser"}) {
			t.Error("browser=yes should fail")
		}
	})

	t.Run("seedBrowser: in a project with neither file, .mcp.json gets the headless isolated playwright server and .claude/settings.json approves project servers", func(t *testing.T) {
		dir := t.TempDir()
		if err := SeedBrowser(dir); err != nil {
			t.Fatal(err)
		}
		var mcp, settings map[string]any
		b, _ := os.ReadFile(filepath.Join(dir, ".mcp.json"))
		_ = json.Unmarshal(b, &mcp)
		sb, _ := os.ReadFile(filepath.Join(dir, ".claude", "settings.json"))
		_ = json.Unmarshal(sb, &settings)
		pw := mcp["mcpServers"].(map[string]any)["playwright"].(map[string]any)
		if pw["command"] != "npx" || settings["enableAllProjectMcpServers"] != true {
			t.Fatalf("mcp=%+v settings=%+v", mcp, settings)
		}
	})

	t.Run("seedBrowser: files the project already has are merged into, not replaced: other servers, hooks and settings stay", func(t *testing.T) {
		dir := t.TempDir()
		_ = os.MkdirAll(filepath.Join(dir, ".claude"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(`{"hooks":{"PreToolUse":[]},"permissions":{"allow":["Bash(ls:*)"]}}`), 0o644)
		_ = os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(`{"mcpServers":{"other":{"command":"x"}},"note":"kept"}`), 0o644)
		if err := SeedBrowser(dir); err != nil {
			t.Fatal(err)
		}
		var mcp, settings map[string]any
		b, _ := os.ReadFile(filepath.Join(dir, ".mcp.json"))
		_ = json.Unmarshal(b, &mcp)
		sb, _ := os.ReadFile(filepath.Join(dir, ".claude", "settings.json"))
		_ = json.Unmarshal(sb, &settings)
		if mcp["note"] != "kept" || mcp["mcpServers"].(map[string]any)["other"] == nil || mcp["mcpServers"].(map[string]any)["playwright"] == nil || settings["enableAllProjectMcpServers"] != true || settings["hooks"] == nil {
			t.Fatalf("mcp=%+v settings=%+v", mcp, settings)
		}
	})

	t.Run("seedBrowser: a file that is not JSON is an error that names it, not a silent overwrite", func(t *testing.T) {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte("{ not json"), 0o644)
		if err := SeedBrowser(dir); err == nil || !strings.Contains(err.Error(), ".mcp.json") {
			t.Fatalf("err=%v", err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, ".mcp.json")); string(b) != "{ not json" {
			t.Fatal("overwritten")
		}
	})

	t.Run("validateCase: fixture is optional and, when given, a relative folder name inside the case folder", func(t *testing.T) {
		c := smallCaseMap()
		c["fixture"] = "fixture"
		if len(ValidateCaseRaw(c)) != 0 || len(ValidateCaseRaw(smallCaseMap())) != 0 {
			t.Fatal("valid fixture failed")
		}
		for _, bad := range []any{"", "/etc", "../up", "a/../b", float64(3)} {
			c2 := smallCaseMap()
			c2["fixture"] = bad
			if !reflect.DeepEqual(problemFields(c2), []string{"fixture"}) {
				t.Errorf("bad fixture %#v", bad)
			}
		}
	})

	t.Run("validateCase: home_fixture is optional and, when given, a relative folder name inside the case folder", func(t *testing.T) {
		c := smallCaseMap()
		c["home_fixture"] = "home_fixture"
		if len(ValidateCaseRaw(c)) != 0 {
			t.Fatal("valid home_fixture failed")
		}
		for _, bad := range []any{"", "/etc", "../up", "a/../b", float64(3)} {
			c2 := smallCaseMap()
			c2["home_fixture"] = bad
			if !reflect.DeepEqual(problemFields(c2), []string{"home_fixture"}) {
				t.Errorf("bad home_fixture %#v", bad)
			}
		}
	})

	t.Run("seedFixture: the fixture files land at the same relative paths over what the project has, other files stay", func(t *testing.T) {
		fx := t.TempDir()
		_ = os.MkdirAll(filepath.Join(fx, "docs", "reference"), 0o755)
		_ = os.WriteFile(filepath.Join(fx, "docs", "reference", "voice.md"), []byte("voice\n"), 0o644)
		dir := t.TempDir()
		_ = os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
		_ = os.WriteFile(filepath.Join(dir, "docs", "keep.md"), []byte("keep\n"), 0o644)
		if err := SeedFixture(dir, fx); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "docs", "reference", "voice.md")); string(b) != "voice\n" {
			t.Fatal("voice.md mismatch")
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "docs", "keep.md")); string(b) != "keep\n" {
			t.Fatal("keep.md mismatch")
		}
		if err := SeedFixture(dir, filepath.Join(fx, "missing")); err == nil || !strings.Contains(err.Error(), "夹具文件夹不存在") {
			t.Fatalf("missing fixture err=%v", err)
		}
	})
}
