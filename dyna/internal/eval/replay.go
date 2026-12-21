package eval

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

var answerMap = map[string]string{
	"是":   "yes",
	"yes": "yes",
	"y":   "yes",
	"否":   "no",
	"no":  "no",
	"n":   "no",
}

// NormalizeAnswer maps Chinese/English yes/no tokens to "yes" or "no", or "" if unrecognized.
func NormalizeAnswer(a string) string {
	return answerMap[strings.ToLower(strings.TrimSpace(a))]
}

// Decision is the outcome of comparing pre-change and post-change answers.
type Decision struct {
	Outcome       string `json:"outcome"`
	Reason        string `json:"reason"`
	JudgedOutcome string `json:"judgedOutcome,omitempty"`
}

// DecideOutcome decides the replay outcome from pre-change and post-change answers.
func DecideOutcome(before, after string, guard, goal bool) Decision {
	b := NormalizeAnswer(before)
	a := NormalizeAnswer(after)
	if b == "" || a == "" {
		return Decision{Outcome: "inconclusive", Reason: "判定会话没有对两份产物都给出「是」或「否」"}
	}
	if guard {
		if a == "yes" {
			suffix := ""
			if b == "yes" {
				suffix = "（改前也答「是」，这类用例本来如此）"
			}
			return Decision{Outcome: "pass", Reason: "过（守边界的用例）：改后答「是」，边界没有被新规则放宽" + suffix}
		}
		return Decision{Outcome: "fail", Reason: "不过：守边界的用例，改后答「否」，新规则把不该自己定的事也自己定了"}
	}
	if b == "yes" && goal {
		return Decision{Outcome: "already-done", Reason: "不过：改前就做得到：改前的插件跑出来就已经答「是」，这段规则加了跟没加一样。由人判断：换一个改前做不到的用例，还是这段规则本来不用加"}
	}
	if b == "yes" {
		return Decision{Outcome: "case-missed", Reason: "用例没抓住问题：改前的插件跑出来就已经答「是」，先修用例"}
	}
	if a == "no" {
		return Decision{Outcome: "fail", Reason: "不过：改后的插件跑出来仍然答「否」，规则改动没有让问题消失"}
	}
	return Decision{Outcome: "pass", Reason: "过：改前答「否」（问题复现），改后答「是」"}
}

// InjectedFiles returns the plugin files injected by the SessionStart hook for runtime (empty when runtime is "").
func InjectedFiles(runtime string) []string {
	if runtime == "" {
		return nil
	}
	return []string{"runtime/capabilities.md", "runtime/" + runtime + ".md"}
}

// Exercised describes whether the post-change run used any file, skill, or agent touched by the change.
type Exercised struct {
	Status  string `json:"status"` // hit | miss | na
	Via     string `json:"via,omitempty"`
	Name    string `json:"name,omitempty"`
	Changed int    `json:"changed"`
}

// ExercisedOptions provides extra signals not present in trace.Session (prompt, runtime, injected files).
type ExercisedOptions struct {
	Prompt   string
	Runtime  string
	Injected []string
}

var slashCmdRe = regexp.MustCompile(`^\s*/(\S+)`)

// ExercisedBy checks whether the post-change run used anything in change, reading directly from trace.Session.
func ExercisedBy(tr *trace.Session, change ChangeSet, opts ExercisedOptions) Exercised {
	seen := map[string]bool{}
	var files []string
	for _, f := range change.Files {
		if !seen[f] {
			seen[f] = true
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return Exercised{Status: "na", Changed: 0}
	}
	changed := len(files)
	hit := func(via, name string) Exercised {
		return Exercised{Status: "hit", Via: via, Name: name, Changed: changed}
	}
	loaded := func(counts map[string]int, name string) bool {
		return counts != nil && counts[name] > 0
	}

	if m := slashCmdRe.FindStringSubmatch(opts.Prompt); m != nil {
		slash := m[1]
		for _, s := range change.Skills {
			if s == slash {
				return hit("skill", slash)
			}
		}
	}
	if tr != nil {
		for _, f := range files {
			if loaded(tr.PluginFiles, f) {
				return hit("read", f)
			}
		}
		for _, n := range change.Skills {
			if loaded(tr.Skills, n) || loaded(tr.Subagents.Skills, n) {
				return hit("skill", n)
			}
		}
		for _, n := range change.Agents {
			if loaded(tr.Agents, n) {
				return hit("agent", n)
			}
		}
	}
	injectedSet := make(map[string]bool)
	for _, f := range InjectedFiles(opts.Runtime) {
		injectedSet[f] = true
	}
	for _, f := range opts.Injected {
		injectedSet[f] = true
	}
	for _, f := range files {
		if injectedSet[f] {
			return hit("injected", f)
		}
	}
	return Exercised{Status: "miss", Changed: changed}
}

// ApplyExercised turns any judged decision into `not-exercised` when the post-change run missed the change.
func ApplyExercised(decision Decision, ex *Exercised) Decision {
	if ex == nil || ex.Status != "miss" {
		return decision
	}
	return Decision{
		Outcome:       "not-exercised",
		Reason:        fmt.Sprintf("用例没测到改动：改后那一遍没有读过、调过、起过这次改动涉及的任何 skill、agent 定义或参考文件（改动了 %d 个文件），说明不了规则生效。评委那边的结论：%s", ex.Changed, decision.Reason),
		JudgedOutcome: decision.Outcome,
	}
}

// VerdictItem is one anonymous product's answer and citation from the judge.
type VerdictItem struct {
	Answer string `json:"answer"`
	Cite   string `json:"cite"`
}

// Verdict is the judge's parsed A/B verdict.
type Verdict struct {
	A VerdictItem
	B VerdictItem
}

// SideVerdict is one side's verdict after un-blinding A/B.
type SideVerdict struct {
	Side   string `json:"side"`
	Answer string `json:"answer"`
	Cite   string `json:"cite"`
}

// ParseVerdict extracts the last valid JSON object containing A and B yes/no answers from text. A text whose JSON only
// lacks its closing braces is read with them added.
func ParseVerdict(text string) *Verdict {
	if v := parseVerdictObjects(text); v != nil {
		return v
	}
	closed, ok := closeTrailingBraces(text)
	if !ok {
		return nil
	}
	return parseVerdictObjects(closed)
}

// closeTrailingBraces adds only missing closing braces: a broader repair would turn a judge answer that was really cut
// off into a verdict. A text ending inside a string was cut off, not just left unclosed, so it is not closed; nor is an
// open array, which no verdict has.
func closeTrailingBraces(s string) (string, bool) {
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return "", false
	}
	body := trailingFenceRe.ReplaceAllString(s[start:], "")
	var open []byte
	inString := false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case inString:
			if ch == '\\' {
				i++
			} else if ch == '"' {
				inString = false
			}
		case ch == '"':
			inString = true
		case ch == '{' || ch == '[':
			open = append(open, ch)
		case ch == '}' || ch == ']':
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
		}
	}
	if inString || len(open) == 0 || bytes.IndexByte(open, '[') >= 0 {
		return "", false
	}
	return body + strings.Repeat("}", len(open)), true
}

var trailingFenceRe = regexp.MustCompile("\\s*(```\\s*)?$")

// codexJudgeText is the Codex judge's answer when the runner takes it: only when Codex printed text a verdict can be
// read from. Otherwise why says what the terminal reports, and the judge falls back to Claude.
func codexJudgeText(text string, err error) (answer, why string) {
	switch {
	case err != nil:
		return "", codexFailureReason(err)
	case strings.TrimSpace(text) == "":
		return "", "没有输出"
	case ParseVerdict(text) == nil:
		return "", "输出解析不出判定"
	}
	return text, ""
}

func parseVerdictObjects(text string) *Verdict {
	var candidates []map[string]any
	for i := strings.IndexByte(text, '{'); i >= 0; {
		for j := strings.LastIndexByte(text, '}'); j > i; {
			var obj map[string]any
			if json.Unmarshal([]byte(text[i:j+1]), &obj) == nil && obj != nil {
				candidates = append(candidates, obj)
				break
			}
			j = strings.LastIndexByte(text[:j], '}')
		}
		next := strings.IndexByte(text[i+1:], '{')
		if next < 0 {
			break
		}
		i = i + 1 + next
	}
	for idx := len(candidates) - 1; idx >= 0; idx-- {
		obj := candidates[idx]
		itemOf := func(k string) (VerdictItem, bool) {
			sub, ok := obj[k].(map[string]any)
			if !ok || sub == nil {
				return VerdictItem{}, false
			}
			rawAns, _ := sub["answer"].(string)
			ans := NormalizeAnswer(rawAns)
			if ans == "" {
				return VerdictItem{}, false
			}
			cite := ""
			if sub["cite"] != nil {
				if s, ok := sub["cite"].(string); ok {
					cite = s
				} else {
					cite = fmt.Sprint(sub["cite"])
				}
			}
			return VerdictItem{Answer: ans, Cite: cite}, true
		}
		a, okA := itemOf("A")
		b, okB := itemOf("B")
		if okA && okB {
			return &Verdict{A: a, B: b}
		}
	}
	return nil
}

// RelabelLarge returns a copy of c's JSON map relabelled as size="large" with the escalation basis prepended.
func RelabelLarge(c Case, esc claudestream.Escalation) map[string]any {
	what := "开了浏览器"
	if esc.Kind == "agent" {
		what = "起了 agent"
	}
	out := map[string]any{}
	if c.Raw != nil {
		for k, v := range c.Raw {
			if k == "name" {
				continue
			}
			out[k] = v
		}
	} else {
		b, _ := json.Marshal(c)
		_ = json.Unmarshal(b, &out)
		delete(out, "name")
	}
	out["size"] = "large"
	out["size_basis"] = fmt.Sprintf("跑的时候从事件流里看到%s（工具 %s），按「碰到任何一样是大」改标成大；原依据：%s", what, esc.Tool, c.SizeBasis)
	return out
}

// BuildWorkerPrompt returns the case's prompt verbatim.
func BuildWorkerPrompt(c Case) string {
	return c.Prompt
}

// ProductsInOrder maps before/after products into anonymous A/B slots based on afterIs ("A" or "B").
func ProductsInOrder(before, after, afterIs string) (a, b string) {
	if afterIs == "A" {
		return after, before
	}
	return before, after
}

// VerdictsBySide maps an anonymous A/B verdict back into [before, after].
func VerdictsBySide(v *Verdict, afterIs string) []SideVerdict {
	if v == nil {
		return nil
	}
	before, after := v.A, v.B
	if afterIs == "A" {
		before, after = v.B, v.A
	}
	return []SideVerdict{
		{Side: "before", Answer: before.Answer, Cite: before.Cite},
		{Side: "after", Answer: after.Answer, Cite: after.Cite},
	}
}

// BuildJudgePrompt formats the anonymous A/B judge prompt.
func BuildJudgePrompt(c Case, productA, productB string) string {
	originLine := fmt.Sprintf("（这道题是从人当时的这句话写出来的：%s）", c.Quote)
	if c.GoalFrom != "" {
		originLine = fmt.Sprintf("（这道题是从 spec 里这条期望写出来的：%s）", c.GoalFrom)
	}
	return strings.Join([]string{
		"你是一个判定员。下面有同一件事跑出来的两份产物（A、B），请只回答一道是/否题。",
		"",
		"规则：只依据产物里写了的东西作答，不要脑补；答「是」要能指出产物里的原文作为出处，找不到出处就答「否」。不要使用任何工具。",
		"",
		"题：" + c.Question,
		originLine,
		fmt.Sprintf("（两份产物都是同一件事做到交给人的那一刻留下的，看产物里交给人的那一刻：%s）", c.StopAt),
		"",
		`最后一行只输出一个 JSON 对象，形如：{"A":{"answer":"是或否","cite":"出处，引原文"},"B":{"answer":"是或否","cite":"出处，引原文"}}`,
		"",
		"===== 产物 A =====",
		productA,
		"",
		"===== 产物 B =====",
		productB,
	}, "\n")
}

// FileBody returns the UTF-8 text of buf, or a one-line binary placeholder if buf contains a NUL byte.
func FileBody(buf []byte) string {
	if bytes.IndexByte(buf, 0) >= 0 {
		return fmt.Sprintf("（二进制文件，%d 字节，内容略）", len(buf))
	}
	return string(buf)
}

// ArtifactFile is one file written or modified by a run.
type ArtifactFile struct {
	Path    string
	Content string
}

// ArtifactInput holds what a run left behind.
type ArtifactInput struct {
	ResultText string
	Files      []ArtifactFile
	HasHome    bool
	HomeFiles  []ArtifactFile
	HomePath   string
}

// BuildArtifact renders a run's final reply and changed files into one text for the judge.
// perFile defaults to 12000 runes; total defaults to 60000 runes.
func BuildArtifact(in ArtifactInput, perFile, total int) string {
	if perFile <= 0 {
		perFile = 12_000
	}
	if total <= 0 {
		total = 60_000
	}
	resText := in.ResultText
	if resText == "" {
		resText = "（没有最后回复）"
	}
	parts := []string{"## 最后一段回复", "", resText, "", "## 工作区里写下或改动的文件", ""}
	addFiles := func(list []ArtifactFile) {
		if len(list) == 0 {
			parts = append(parts, "（没有写下或改动的文件）")
			return
		}
		for _, f := range list {
			runes := []rune(f.Content)
			body := f.Content
			if len(runes) > perFile {
				body = fmt.Sprintf("%s\n…（已截断，原长 %d 字）", string(runes[:perFile]), len(runes))
			}
			parts = append(parts, "### "+f.Path, "", body, "")
		}
	}
	addFiles(in.Files)
	if in.HasHome {
		parts = append(parts,
			fmt.Sprintf("## home（%s）里写下或改动的文件", in.HomePath),
			"",
			"（home 里 `projects/<项目名>/` 是这个项目的目录：它的 `docs/` 是知识库，引导文件也在那里；下面的路径从 home 起算）",
			"",
		)
		addFiles(in.HomeFiles)
	}
	text := strings.Join(parts, "\n")
	runes := []rune(text)
	if len(runes) > total {
		return string(runes[:total]) + "\n…（已截断）"
	}
	return text
}

// CostRange is a rough low–high cost estimate in USD.
type CostRange struct {
	Low  float64
	High float64
}

// EstimateCostUsd estimates USD cost for nCases replay runs (two workers + one judge each).
func EstimateCostUsd(nCases int) CostRange {
	n := float64(nCases)
	return CostRange{Low: 3 * 0.35 * n, High: (2*1.5 + 0.5) * n}
}

// JudgedAnswers holds the yes/no answers for before and after.
type JudgedAnswers struct {
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

var overrideLineRe = regexp.MustCompile(`^\s*[-*]\s*推翻\s+(\S+)\s+(改前|改后)\s*[=：:]\s*(是|否)`)

// ParseOverrides reads human overrides from a case's annotations.md.
func ParseOverrides(text string) map[string]JudgedAnswers {
	out := map[string]JudgedAnswers{}
	for _, line := range strings.Split(text, "\n") {
		m := overrideLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		cur := out[m[1]]
		if m[2] == "改前" {
			cur.Before = NormalizeAnswer(m[3])
		} else {
			cur.After = NormalizeAnswer(m[3])
		}
		out[m[1]] = cur
	}
	return out
}

// SettleVerdicts applies overrides for runID (if any) to judged.
func SettleVerdicts(judged JudgedAnswers, overrides map[string]JudgedAnswers, runID string) JudgedAnswers {
	ov, ok := overrides[runID]
	if !ok {
		return judged
	}
	out := judged
	if ov.Before != "" {
		out.Before = ov.Before
	}
	if ov.After != "" {
		out.After = ov.After
	}
	return out
}

// ReplayTraces holds the before and after trace.Session health records.
type ReplayTraces struct {
	Before *trace.Session `json:"before,omitempty"`
	After  *trace.Session `json:"after,omitempty"`
}

// ReplayCosts holds per-session costs (in USD). Judge is omitted when judged by Codex.
type ReplayCosts struct {
	Before *float64 `json:"before"`
	After  *float64 `json:"after"`
	Judge  *float64 `json:"judge,omitempty"`
}

// ReplayResult is the JSON contract written to `<runDir>/result.json`.
type ReplayResult struct {
	Case          string          `json:"case"`
	RunID         string          `json:"runId"`
	Commit        string          `json:"commit"`
	Harness       string          `json:"harness,omitempty"`
	Question      string          `json:"question"`
	Judge         string          `json:"judge"`
	AfterIs       string          `json:"afterIs"`
	Verdicts      []SideVerdict   `json:"verdicts"`
	Judged        JudgedAnswers   `json:"judged"`
	Exercised     *Exercised      `json:"exercised"`
	Trace         *ReplayTraces   `json:"trace,omitempty"`
	Outcome       string          `json:"outcome"`
	Reason        string          `json:"reason"`
	JudgedOutcome string          `json:"judgedOutcome,omitempty"`
	Guard         bool            `json:"guard"`
	Goal          bool            `json:"goal"`
	Costs         ReplayCosts     `json:"costs"`
	Cost          float64         `json:"cost"`
	Settled       bool            `json:"settled"`
	Overridden    json.RawMessage `json:"overridden,omitempty"`
}

func round2(x float64) float64 {
	return math.Round(x*100) / 100
}
