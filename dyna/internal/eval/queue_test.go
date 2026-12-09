package eval

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/pr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

func parseLoopT(t *testing.T, text string) []pr.Entry {
	t.Helper()
	entries, err := pr.ParseLoop(text)
	if err != nil {
		t.Fatalf("pr.ParseLoop: %v", err)
	}
	return entries
}

func atTime(h, m int) time.Time {
	return time.Date(2026, 10, 23, h, m, 0, 0, time.Local)
}

func passRec(c string) ReplayCaseRecord {
	cost := 1.2
	return ReplayCaseRecord{
		Case:    c,
		Outcome: "pass",
		Reason:  "过：改前答「否」（问题复现），改后答「是」",
		Verdicts: []SideVerdict{
			{Side: "before", Answer: "no", Cite: "没有讲机制"},
			{Side: "after", Answer: "yes", Cite: "第 2 段讲了"},
		},
		Cost:   &cost,
		RunDir: "/tmp/idea-loop-retro/c/20261023T010700",
	}
}

func failRec(c string) ReplayCaseRecord {
	cost := 1.4
	return ReplayCaseRecord{
		Case:    c,
		Outcome: "fail",
		Reason:  "不过：改后的插件跑出来仍然答「否」，规则改动没有让问题消失",
		Verdicts: []SideVerdict{
			{Side: "before", Answer: "no", Cite: "x"},
			{Side: "after", Answer: "no", Cite: "y"},
		},
		Cost:   &cost,
		RunDir: "/tmp/idea-loop-retro/d/20261023T010900",
	}
}

func sampleHealth() *trace.Session {
	c := 0.5
	return &trace.Session{
		Turns:            10,
		AgentMS:          80_000,
		Tokens:           trace.Tokens{Output: 3_000},
		OutputTokensFrom: trace.OutputFromResult,
		CostUSD:          &c,
		ToolErrors:       map[string]int{"Bash": 2, "Read": 1},
		Dyna:             trace.DynaUse{Errors: map[string]int{"issues set": 1, "pr loop": 1}},
		Bypass:           map[string]int{"git push": 2},
	}
}

func sampleBetterHealth() *trace.Session {
	c := 0.4
	return &trace.Session{
		Turns:            7,
		AgentMS:          55_000,
		Tokens:           trace.Tokens{Output: 2_100},
		OutputTokensFrom: trace.OutputFromResult,
		CostUSD:          &c,
		ToolErrors:       map[string]int{},
		Dyna:             trace.DynaUse{Errors: map[string]int{}},
		Bypass:           map[string]int{},
	}
}

// TestRetroQueue mirrors all 21 tests from idea-loop/scripts/retro-queue.test.mjs 1-to-1.
func TestRetroQueue(t *testing.T) {
	doneRec := func() ReplayCaseRecord {
		cost := 1.1
		return ReplayCaseRecord{
			Case:    "g",
			Outcome: "already-done",
			Reason:  "不过：改前就做得到：改前的插件跑出来已经答「是」",
			Verdicts: []SideVerdict{
				{Side: "before", Answer: "yes", Cite: "x"},
				{Side: "after", Answer: "yes", Cite: "y"},
			},
			Cost: &cost,
		}
	}

	t.Run("summary counts: all passed only when every case passed", func(t *testing.T) {
		s := SummarizeResults([]ReplayCaseRecord{passRec("a"), passRec("b")})
		if s.Total != 2 || s.Passed != 2 || s.NotPassed != 0 || !s.AllPassed || s.Cost != 2.4 {
			t.Fatalf("got %+v", s)
		}
		s2 := SummarizeResults([]ReplayCaseRecord{passRec("a"), failRec("b")})
		if s2.Total != 2 || s2.Passed != 1 || s2.NotPassed != 1 || s2.AllPassed {
			t.Fatalf("got %+v", s2)
		}
		if SummarizeResults(nil).AllPassed {
			t.Fatal("nothing run is not all passed")
		}
	})

	t.Run(`a goal case that was already done before the change is listed as "不过：改前就做得到", not as a missed case, and the entry stays unsettled`, func(t *testing.T) {
		text := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{doneRec()})
		if !strings.Contains(text, "`g`：不过：改前就做得到") || regexp.MustCompile(`用例没抓住问题|already-done`).MatchString(text) {
			t.Fatalf("unexpected text: %s", text)
		}
		if u := pr.Unsettled(parseLoopT(t, text)); len(u) != 1 || u[0].Kind != "replay" || u[0].Round != 1 {
			t.Fatalf("unsettled: %+v", u)
		}
	})

	t.Run(`a goal case that was already done offers "this rule was never needed, take it out" in place of "the change missed its goal"; a quote case keeps the original three options`, func(t *testing.T) {
		only := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{doneRec()})
		if !strings.Contains(only, "- A：判定对，这段规则本来不用加 —— 撤掉这段规则改动") ||
			!strings.Contains(only, "- B：判定错了 —— 在用例旁的 `annotations.md` 里推翻，再跑 `--settle`") ||
			!strings.Contains(only, "换一个改前做不到的用例") ||
			strings.Contains(only, "规则改动没达到目的") {
			t.Fatalf("only: %s", only)
		}
		quote := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{failRec("b")})
		if !strings.Contains(quote, "- A：判定对，规则改动没达到目的") || strings.Contains(quote, "本来不用加") {
			t.Fatalf("quote: %s", quote)
		}
		both := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{doneRec(), failRec("b")})
		if !regexp.MustCompile("关于 `g`[^\\n]*\\n(- [^\\n]*\\n)*- A：判定对，这段规则本来不用加").MatchString(both) ||
			!regexp.MustCompile("关于 `b`[^\\n]*\\n- A：判定对，规则改动没达到目的").MatchString(both) {
			t.Fatalf("both: %s", both)
		}
		if u := pr.Unsettled(parseLoopT(t, both)); len(u) != 1 {
			t.Fatalf("both unsettled: %+v", u)
		}
	})

	t.Run("when everything passes, the entry is a replay record that says what was done, so it is settled", func(t *testing.T) {
		text := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{passRec("a"), passRec("b")})
		entries := parseLoopT(t, text)
		if len(entries) != 1 || entries[0].Kind != "replay" || entries[0].Round != 1 || !entries[0].Settled || !strings.Contains(text, "2 个用例，2 个过") {
			t.Fatalf("entries=%+v text=%s", entries, text)
		}
	})

	t.Run("when a case does not pass, the entry hands the result to the human and stays unsettled until acted on", func(t *testing.T) {
		text := BuildReplayEntry(2, atTime(1, 7), []ReplayCaseRecord{passRec("a"), failRec("b")})
		e := parseLoopT(t, text)
		if len(e) != 1 || e[0].Kind != "replay" || e[0].Round != 2 || e[0].Settled {
			t.Fatalf("entries=%+v", e)
		}
		if !strings.Contains(text, "**要你决定**") || !strings.Contains(text, "b") || !strings.Contains(text, "仍然答「否」") {
			t.Fatalf("text=%s", text)
		}
		if u := pr.Unsettled(e); len(u) != 1 || u[0].Round != 2 {
			t.Fatalf("unsettled=%+v", u)
		}
		settledText := text + "\n### 你的批示（2026-10-23 09:30）\n> 再改一次规则\n\n### 做了什么\n- 改了（提交链接）\n"
		if !parseLoopT(t, settledText)[0].Settled {
			t.Fatal("should be settled once acted on")
		}
	})

	t.Run("an entry says the replay was run on the spot, and never mentions a night or a queue", func(t *testing.T) {
		ok := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{passRec("a")})
		if !strings.Contains(ok, "当场跑完，2026-10-23 01:07 出结果") || regexp.MustCompile(`夜间|队列`).MatchString(ok) {
			t.Fatalf("ok=%s", ok)
		}
		notOk := BuildReplayEntry(2, atTime(1, 7), []ReplayCaseRecord{failRec("b")})
		if regexp.MustCompile(`夜间|队列`).MatchString(notOk) || !strings.Contains(notOk, "不会自动重跑") || parseLoopT(t, notOk)[0].Settled {
			t.Fatalf("notOk=%s", notOk)
		}
	})

	t.Run("every case is listed with the judge's answer on each side, the quote it found, and where the products are", func(t *testing.T) {
		text := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{passRec("a")})
		for _, want := range []string{"`a`", "改前：否", "没有讲机制", "改后：是", "第 2 段讲了", "20261023T010700", "annotations.md"} {
			if !strings.Contains(text, want) {
				t.Errorf("missing %q in %s", want, text)
			}
		}
	})

	t.Run("each case says who judged it: Codex, or Claude when no Codex was found", func(t *testing.T) {
		aCodex := passRec("a")
		aCodex.Judge = "codex"
		if !strings.Contains(BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{aCodex}), "评委：Codex") {
			t.Fatal("missing Codex")
		}
		aClaude := passRec("a")
		aClaude.Judge = "claude"
		if !strings.Contains(BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{aClaude}), "评委：Claude") {
			t.Fatal("missing Claude")
		}
		if strings.Contains(BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{passRec("a")}), "评委：") {
			t.Fatal("unexpected judge label")
		}
	})

	t.Run("a case that produced no result, or could not be run, is a result too: not passed, with the reason", func(t *testing.T) {
		text := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{
			{Case: "c", Outcome: "no-result", Reason: "改后那一遍没有产出 result（超时）"},
			{Case: "e", Outcome: "bad-case", Reason: "用例 e 不存在"},
		})
		if parseLoopT(t, text)[0].Settled || !strings.Contains(text, "超时") || !strings.Contains(text, "不存在") {
			t.Fatalf("text=%s", text)
		}
	})

	t.Run("appending to a loop file that has entries leaves them as they were and numbers the replay by replay count only", func(t *testing.T) {
		existing := `# PR #12 的 review loop

<!-- idea-loop-entry {"kind":"pause","round":1} -->
## 第 1 次停下 · 落地 3 张
…

### 你的批示（2026-10-13 09:10）
> 选 A

### 做了什么
- 做了

<!-- idea-loop-entry {"kind":"review","round":1} -->
## Review 第 1 轮
…
`
		text, round := AppendReplayResults(existing, 12, atTime(1, 7), []ReplayCaseRecord{passRec("a")})
		if round != 1 || !strings.HasPrefix(text, existing) {
			t.Fatalf("round=%d", round)
		}
		entries := parseLoopT(t, text)
		if len(entries) != 3 || entries[2].Kind != "replay" || entries[2].Round != 1 {
			t.Fatalf("entries=%+v", entries)
		}
		if pr.NextRound(entries, "review", "") != 2 || pr.NextRound(entries, "replay", "") != 2 {
			t.Fatal("next rounds mismatch")
		}
		if _, round2 := AppendReplayResults(text, 12, atTime(1, 7), []ReplayCaseRecord{failRec("a")}); round2 != 2 {
			t.Fatalf("round2=%d", round2)
		}
	})

	t.Run("appending to no file at all starts one with the usual title", func(t *testing.T) {
		text, _ := AppendReplayResults("", 12, atTime(1, 7), []ReplayCaseRecord{passRec("a")})
		if !strings.HasPrefix(text, "# PR #12 的 review loop\n") || parseLoopT(t, text)[0].Kind != "replay" {
			t.Fatalf("text=%s", text)
		}
	})

	t.Run("the review loop file of a PR is .tmp/review-loop/<PR>.md under the worktree", func(t *testing.T) {
		if got := ReviewLoopPath("/work/proj-impl", 12); got != "/work/proj-impl/.tmp/review-loop/12.md" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run(`a case the run did not exercise is listed as "用例没测到改动", with the check line, and the entry stays unsettled with three ways to handle it`, func(t *testing.T) {
		missed := passRec("a")
		missed.Outcome = "not-exercised"
		missed.Reason = "用例没测到改动：改后那一遍没有读过、调过、起过这次改动涉及的任何 skill、agent 定义或参考文件"
		missed.Exercised = &Exercised{Status: "miss", Changed: 2}
		text := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{missed})
		if !strings.Contains(text, "`a`：用例没测到改动") || !strings.Contains(text, "改动核对：没用上（改动了 2 个") || parseLoopT(t, text)[0].Settled || !regexp.MustCompile(`- A：[\s\S]*- B：[\s\S]*- C：`).MatchString(text) {
			t.Fatalf("text=%s", text)
		}
		if SummarizeResults([]ReplayCaseRecord{missed}).Passed != 0 {
			t.Fatal("not-exercised must not count as passed")
		}
	})

	t.Run("the check line says which file, skill or agent was hit, or that it does not apply", func(t *testing.T) {
		if got := DescribeExercised(&Exercised{Status: "hit", Via: "skill", Name: "idea-loop:demo", Changed: 1}); got != "用上了（调了 skill idea-loop:demo）" {
			t.Errorf("skill: %q", got)
		}
		if got := DescribeExercised(&Exercised{Status: "hit", Via: "read", Name: "skills/a/SKILL.md", Changed: 1}); got != "用上了（读了 skills/a/SKILL.md）" {
			t.Errorf("read: %q", got)
		}
		if got := DescribeExercised(&Exercised{Status: "hit", Via: "agent", Name: "idea-loop:helper", Changed: 1}); got != "用上了（起了 agent idea-loop:helper）" {
			t.Errorf("agent: %q", got)
		}
		if got := DescribeExercised(&Exercised{Status: "hit", Via: "injected", Name: "runtime/capabilities.md", Changed: 1}); got != "用上了（开场注入了 runtime/capabilities.md）" {
			t.Errorf("injected: %q", got)
		}
		if got := DescribeExercised(&Exercised{Status: "na", Changed: 0}); !strings.HasPrefix(got, "不适用") {
			t.Errorf("na: %q", got)
		}
		if got := DescribeExercised(nil); got != "" {
			t.Errorf("nil: %q", got)
		}
		if strings.Contains(BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{passRec("a")}), "改动核对") {
			t.Error("unexpected 改动核对 when nil")
		}
	})

	t.Run("efficiencyLine: both sides answered yes -> the two sides side by side with the difference, all seven numbers", func(t *testing.T) {
		got := EfficiencyLine(&ReplayTraces{Before: sampleHealth(), After: sampleBetterHealth()}, JudgedAnswers{Before: "yes", After: "yes"})
		want := "效率（改前 → 改后）：轮数 10 → 7（-3）；AI 干活 1 分 20 秒 → 55 秒（-25 秒）；输出 token 3,000 → 2,100（-900）；费用 $0.50 → $0.40（-$0.10）；工具报错合计 3 → 0（-3）；dyna 报错合计 2 → 0（-2）；绕路合计 2 → 0（-2）"
		if got != want {
			t.Fatalf("got:  %s\nwant: %s", got, want)
		}
	})

	t.Run("efficiencyLine: a run that got dearer shows a plus; an unchanged number says so", func(t *testing.T) {
		dearer := sampleHealth()
		dearer.Turns = 7
		got := EfficiencyLine(&ReplayTraces{Before: sampleBetterHealth(), After: dearer}, JudgedAnswers{Before: "yes", After: "yes"})
		for _, sub := range []string{"轮数 7 → 7（不变）", "AI 干活 55 秒 → 1 分 20 秒（+25 秒）", "费用 $0.40 → $0.50（+$0.10）", "工具报错合计 0 → 3（+3）"} {
			if !strings.Contains(got, sub) {
				t.Errorf("missing %q in %s", sub, got)
			}
		}
	})

	t.Run("efficiencyLine: the pre-change run answered no -> only the post-change numbers, and it says the pre-change run failed and is not compared", func(t *testing.T) {
		got := EfficiencyLine(&ReplayTraces{Before: sampleHealth(), After: sampleBetterHealth()}, JudgedAnswers{Before: "no", After: "yes"})
		want := "效率：改前答否，是失败的运行，不比；改后：轮数 7；AI 干活 55 秒；输出 token 2,100；费用 $0.40；工具报错合计 0；dyna 报错合计 0；绕路合计 0"
		if got != want {
			t.Fatalf("got:  %s\nwant: %s", got, want)
		}
	})

	t.Run("efficiencyLine: the post-change run answered no -> its numbers are marked as a failed run and nothing is compared, whatever the pre-change answer", func(t *testing.T) {
		for _, bAns := range []string{"yes", "no"} {
			got := EfficiencyLine(&ReplayTraces{Before: sampleHealth(), After: sampleBetterHealth()}, JudgedAnswers{Before: bAns, After: "no"})
			if !strings.HasPrefix(got, "效率：改后答否，是失败的运行，不比；改后（失败的运行）：轮数 7；") || strings.Contains(got, "→") {
				t.Fatalf("before=%s: %s", bAns, got)
			}
		}
	})

	t.Run("efficiencyLine: no health recorded (a result from before this existed), or no answer from the judge -> no line", func(t *testing.T) {
		if EfficiencyLine(nil, JudgedAnswers{Before: "yes", After: "yes"}) != "" ||
			EfficiencyLine(&ReplayTraces{Before: sampleHealth()}, JudgedAnswers{Before: "yes", After: "yes"}) != "" ||
			EfficiencyLine(&ReplayTraces{Before: sampleHealth(), After: sampleBetterHealth()}, JudgedAnswers{}) != "" ||
			EfficiencyLine(&ReplayTraces{Before: sampleHealth(), After: sampleBetterHealth()}, JudgedAnswers{Before: "yes"}) != "" {
			t.Fatal("expected empty efficiency line")
		}
	})

	t.Run("efficiencyLine: a cost the log cannot price shows as ?, and an output count cut short (no summary) says it is too small", func(t *testing.T) {
		after := sampleHealth()
		after.CostUSD = nil
		after.OutputTokensFrom = trace.OutputFromReplies
		after.Tokens.Output = 40
		got := EfficiencyLine(&ReplayTraces{Before: sampleHealth(), After: after}, JudgedAnswers{Before: "yes", After: "yes"})
		if !strings.Contains(got, "费用 $0.50 → ?；") || !strings.Contains(got, "输出 token 3,000 → 40（偏小，没有汇总）；") {
			t.Fatalf("got: %s", got)
		}
	})

	t.Run("the entry under a case carries the efficiency line when the result has the health and the judged answers; a result without them is as before", func(t *testing.T) {
		traced := passRec("a")
		traced.Trace = &ReplayTraces{Before: sampleHealth(), After: sampleBetterHealth()}
		traced.Judged = JudgedAnswers{Before: "no", After: "yes"}
		text := BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{traced})
		if !strings.Contains(text, "  - 效率：改前答否，是失败的运行，不比；改后：轮数 7；") || strings.Contains(text, "效率：效率") || len(pr.Unsettled(parseLoopT(t, text))) != 0 {
			t.Fatalf("traced: %s", text)
		}
		traced.Judged = JudgedAnswers{Before: "yes", After: "yes"}
		if !strings.Contains(BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{traced}), "  - 效率（改前 → 改后）：轮数 10 → 7（-3）") {
			t.Fatal("both-yes entry missing diff line")
		}
		if strings.Contains(BuildReplayEntry(1, atTime(1, 7), []ReplayCaseRecord{passRec("a")}), "效率") {
			t.Fatal("untraced entry should not mention 效率")
		}
	})
}
