package eval

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

// ReviewLoopPath returns `<worktree>/.tmp/review-loop/<pr>.md`.
func ReviewLoopPath(worktree string, pr int) string {
	return filepath.Join(worktree, ".tmp", "review-loop", fmt.Sprintf("%d.md", pr))
}

// Clock formats a time as HH:MM.
func Clock(t time.Time) string {
	return fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute())
}

// ReplayCaseRecord is one case's result as rendered into a review loop entry.
type ReplayCaseRecord struct {
	Case      string
	Harness   string
	Outcome   string
	Reason    string
	Judge     string
	Exercised *Exercised
	Verdicts  []SideVerdict
	Judged    JudgedAnswers
	Trace     *ReplayTraces
	Cost      *float64
	RunDir    string
}

// ResultsSummary aggregates pass/fail counts and total cost across cases.
type ResultsSummary struct {
	Total     int
	Passed    int
	NotPassed int
	AllPassed bool
	Cost      float64
}

// SummarizeResults computes counts and rounded total USD cost.
func SummarizeResults(results []ReplayCaseRecord) ResultsSummary {
	passed := 0
	cost := 0.0
	for _, r := range results {
		if r.Outcome == "pass" {
			passed++
		}
		if r.Cost != nil {
			cost += *r.Cost
		}
	}
	return ResultsSummary{
		Total:     len(results),
		Passed:    passed,
		NotPassed: len(results) - passed,
		AllPassed: len(results) > 0 && passed == len(results),
		Cost:      round2(cost),
	}
}

var outcomeLabels = map[string]string{
	"pass":          "过",
	"fail":          "不过",
	"case-missed":   "用例没抓住问题",
	"already-done":  "不过：改前就做得到",
	"inconclusive":  "没有结论",
	"not-exercised": "用例没测到改动",
	"no-result":     "没跑出结果",
	"bad-case":      "用例有问题，没能跑",
}

var yesNoLabels = map[string]string{
	"yes": "是",
	"no":  "否",
}

var judgeLabels = map[string]string{
	"codex":  "Codex",
	"claude": "Claude",
}

func formatUSD(n *float64) string {
	if n == nil {
		return "?"
	}
	return fmt.Sprintf("$%.2f", *n)
}

func formatUSDVal(n float64) string {
	return fmt.Sprintf("$%.2f", n)
}

// DescribeExercised formats an Exercised check result into one human-readable line, or "" when nil.
func DescribeExercised(ex *Exercised) string {
	if ex == nil {
		return ""
	}
	switch ex.Status {
	case "na":
		return "不适用（这次只改了脚本，skills/、agents/ 下没有改动的文件）"
	case "miss":
		return fmt.Sprintf("没用上（改动了 %d 个 skill、agent 或参考文件，改后那一遍没读过它们，也没调到所属的 skill、没起对应的 agent）", ex.Changed)
	}
	what := ex.Via
	switch ex.Via {
	case "read":
		what = "读了"
	case "skill":
		what = "调了 skill"
	case "agent":
		what = "起了 agent"
	case "injected":
		what = "开场注入了"
	}
	return fmt.Sprintf("用上了（%s %s）", what, ex.Name)
}

func sumMap(m map[string]int) float64 {
	total := 0
	for _, v := range m {
		total += v
	}
	return float64(total)
}

func formatCommas(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func formatIntOpt(v *float64) string {
	if v == nil {
		return "?"
	}
	return formatCommas(int64(math.Round(*v)))
}

func formatDurationOpt(v *float64) string {
	if v == nil {
		return "?"
	}
	s := int64(math.Round(*v / 1000.0))
	if s >= 60 {
		return fmt.Sprintf("%d 分 %d 秒", s/60, s%60)
	}
	return fmt.Sprintf("%d 秒", s)
}

func formatMoneyOpt(v *float64) string {
	if v == nil {
		return "?"
	}
	return fmt.Sprintf("$%.2f", math.Abs(*v))
}

type effMetric struct {
	name string
	of   func(*trace.Session) *float64
	show func(*float64) string
	diff func(float64) string
	note func(*trace.Session) string
}

func floatPtr(v float64) *float64 { return &v }

var efficiencyMetrics = []effMetric{
	{
		name: "轮数",
		of:   func(t *trace.Session) *float64 { return floatPtr(float64(t.Turns)) },
		show: formatIntOpt,
		diff: func(d float64) string { v := math.Abs(d); return formatIntOpt(&v) },
	},
	{
		name: "AI 干活",
		of:   func(t *trace.Session) *float64 { return floatPtr(float64(t.AgentMS)) },
		show: formatDurationOpt,
		diff: func(d float64) string { v := math.Abs(d); return formatDurationOpt(&v) },
	},
	{
		name: "输出 token",
		of:   func(t *trace.Session) *float64 { return floatPtr(float64(t.Tokens.Output)) },
		show: formatIntOpt,
		diff: func(d float64) string { v := math.Abs(d); return formatIntOpt(&v) },
		note: func(t *trace.Session) string {
			if t.OutputTokensFrom == trace.OutputFromReplies {
				return "（偏小，没有汇总）"
			}
			return ""
		},
	},
	{
		name: "费用",
		of:   func(t *trace.Session) *float64 { return t.CostUSD },
		show: formatMoneyOpt,
		diff: func(d float64) string { return formatMoneyOpt(&d) },
	},
	{
		name: "工具报错合计",
		of:   func(t *trace.Session) *float64 { return floatPtr(sumMap(t.ToolErrors)) },
		show: formatIntOpt,
		diff: func(d float64) string { v := math.Abs(d); return formatIntOpt(&v) },
	},
	{
		name: "dyna 报错合计",
		of:   func(t *trace.Session) *float64 { return floatPtr(sumMap(t.Dyna.Errors)) },
		show: formatIntOpt,
		diff: func(d float64) string { v := math.Abs(d); return formatIntOpt(&v) },
	},
	{
		name: "绕路合计",
		of:   func(t *trace.Session) *float64 { return floatPtr(sumMap(t.Bypass)) },
		show: formatIntOpt,
		diff: func(d float64) string { v := math.Abs(d); return formatIntOpt(&v) },
	},
}

func formatSigned(d float64, text func(float64) string) string {
	if d == 0 || math.Abs(d) < 0.005 {
		return "不变"
	}
	if d > 0 {
		return "+" + text(d)
	}
	return "-" + text(d)
}

// EfficiencyLine formats the seven-metric health comparison line for a replay result, or "" when unavailable.
func EfficiencyLine(tr *ReplayTraces, judged JudgedAnswers) string {
	if tr == nil || tr.Before == nil || tr.After == nil || judged.Before == "" || judged.After == "" {
		return ""
	}
	noteOf := func(f effMetric, s *trace.Session) string {
		if f.note == nil {
			return ""
		}
		return f.note(s)
	}
	alone := func(side *trace.Session) string {
		parts := make([]string, len(efficiencyMetrics))
		for i, f := range efficiencyMetrics {
			parts[i] = fmt.Sprintf("%s %s%s", f.name, f.show(f.of(side)), noteOf(f, side))
		}
		return strings.Join(parts, "；")
	}
	if judged.After != "yes" {
		return "效率：改后答否，是失败的运行，不比；改后（失败的运行）：" + alone(tr.After)
	}
	if judged.Before != "yes" {
		return "效率：改前答否，是失败的运行，不比；改后：" + alone(tr.After)
	}
	parts := make([]string, len(efficiencyMetrics))
	for i, f := range efficiencyMetrics {
		bVal, aVal := f.of(tr.Before), f.of(tr.After)
		bNote, aNote := noteOf(f, tr.Before), noteOf(f, tr.After)
		change := ""
		if bVal != nil && aVal != nil && bNote == "" && aNote == "" {
			change = fmt.Sprintf("（%s）", formatSigned(*aVal-*bVal, f.diff))
		}
		parts[i] = fmt.Sprintf("%s %s%s → %s%s%s", f.name, f.show(bVal), bNote, f.show(aVal), aNote, change)
	}
	return "效率（改前 → 改后）：" + strings.Join(parts, "；")
}

func describeCase(r ReplayCaseRecord) []string {
	label := outcomeLabels[r.Outcome]
	if label == "" {
		label = r.Outcome
	}
	lines := []string{
		fmt.Sprintf("- `%s`：%s", r.Case, label),
		"  - " + r.Reason,
	}
	if r.Harness != "" {
		lines = append(lines, "  - 被测："+HarnessLabel(r.Harness))
	}
	if r.Judge != "" {
		lines = append(lines, "  - 评委："+FormatJudgeLabel(r.Judge, r.Harness))
	}
	if ex := DescribeExercised(r.Exercised); ex != "" {
		lines = append(lines, "  - 改动核对："+ex)
	}
	if eff := EfficiencyLine(r.Trace, r.Judged); eff != "" {
		lines = append(lines, "  - "+eff)
	}
	for _, v := range r.Verdicts {
		sideLabel := "改后"
		if v.Side == "before" {
			sideLabel = "改前"
		}
		ansLabel := yesNoLabels[v.Answer]
		if ansLabel == "" {
			ansLabel = v.Answer
		}
		lines = append(lines, fmt.Sprintf("  - %s：%s　出处：%s", sideLabel, ansLabel, v.Cite))
	}
	if r.RunDir != "" {
		lines = append(lines, fmt.Sprintf("  - 产物（改前、改后各一份）：`%s/{before,after}/artifact.md`；花费 %s", r.RunDir, formatUSD(r.Cost)))
	}
	lines = append(lines, fmt.Sprintf("  - 不同意判定？在用例旁的 `annotations.md` 里记「- 推翻 <run-id> 改前=是|否 ｜ 理由」，再跑 `--settle %s --run <run 目录>`", r.Case))
	return lines
}

// BuildReplayEntry renders one review-loop entry for a PR's replay run.
func BuildReplayEntry(round int, ranAt time.Time, results []ReplayCaseRecord) string {
	s := SummarizeResults(results)
	when := fmt.Sprintf("%04d-%02d-%02d %s", ranAt.Year(), int(ranAt.Month()), ranAt.Day(), Clock(ranAt))
	notPassedSuffix := ""
	if s.NotPassed > 0 {
		notPassedSuffix = fmt.Sprintf("，%d 个没过", s.NotPassed)
	}
	head := fmt.Sprintf("## 规则回放 第 %d 次 · %d 个用例，%d 个过%s", round, s.Total, s.Passed, notPassedSuffix)
	marker := fmt.Sprintf(`<!-- idea-loop-entry {"kind":"replay","round":%d} -->`, round)
	lines := []string{
		marker, head, "",
		fmt.Sprintf("当场跑完，%s 出结果，花费 %s。评委答的是「改前否、改后是」才算过。", when, formatUSDVal(s.Cost)), "",
	}
	for _, r := range results {
		lines = append(lines, describeCase(r)...)
	}
	lines = append(lines, "")
	if s.AllPassed {
		lines = append(lines, "### 做了什么", "- 全部用例都过，没有要处理的。")
	} else {
		var notPassed, done, rest []ReplayCaseRecord
		for _, r := range results {
			if r.Outcome != "pass" {
				notPassed = append(notPassed, r)
				if r.Outcome == "already-done" {
					done = append(done, r)
				} else {
					rest = append(rest, r)
				}
			}
		}
		names := func(rs []ReplayCaseRecord) string {
			ns := make([]string, len(rs))
			for i, r := range rs {
				ns[i] = "`" + r.Case + "`"
			}
			return strings.Join(ns, "、")
		}
		lines = append(lines, fmt.Sprintf("**要你决定**：%s 没过，不会自动重跑。", names(notPassed)))
		if len(rest) > 0 {
			if len(done) > 0 {
				lines = append(lines, fmt.Sprintf("关于 %s（没过的其余用例）：", names(rest)))
			}
			lines = append(lines,
				"- A：判定对，规则改动没达到目的（含「用例没测到改动」：改动没被触发到）—— 回到规则，接着改，再跑一次回放。",
				"- B：判定错了 —— 在用例旁的 `annotations.md` 里推翻，再跑 `--settle`。",
				"- C：用例本身有问题（没抓住问题、没测到改动、写不清）—— 先修用例再跑。",
			)
		}
		if len(done) > 0 {
			if len(rest) > 0 {
				lines = append(lines, fmt.Sprintf("关于 %s（目标用例，改前就做得到）：", names(done)))
			}
			lines = append(lines,
				"- A：判定对，这段规则本来不用加 —— 撤掉这段规则改动，不再跑回放。",
				"- B：判定错了 —— 在用例旁的 `annotations.md` 里推翻，再跑 `--settle`。",
				"- C：规则要留，但这个用例分不出改前改后 —— 换一个改前做不到的用例再跑。",
			)
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

var entryMarkerRe = regexp.MustCompile(`(?m)^<!-- idea-loop-entry (\{.*?\}) -->$`)

func nextReplayRound(text string) int {
	maxRound := 0
	for _, m := range entryMarkerRe.FindAllStringSubmatch(text, -1) {
		var rec struct {
			Kind  string `json:"kind"`
			Round int    `json:"round"`
		}
		if json.Unmarshal([]byte(m[1]), &rec) == nil && rec.Kind == "replay" && rec.Round > maxRound {
			maxRound = rec.Round
		}
	}
	return maxRound + 1
}

// AppendReplayResults appends a new replay entry to loopText and returns the updated text and round number.
func AppendReplayResults(loopText string, pr int, ranAt time.Time, results []ReplayCaseRecord) (string, int) {
	round := nextReplayRound(loopText)
	base := fmt.Sprintf("# PR #%d 的 review loop\n\n", pr)
	if strings.TrimSpace(loopText) != "" {
		base = strings.TrimRight(loopText, " \t\r\n") + "\n\n"
	}
	return base + BuildReplayEntry(round, ranAt, results), round
}
