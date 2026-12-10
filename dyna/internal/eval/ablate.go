package eval

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

const (
	// DefaultAblationRuns is the default number of independent paired copies per case.
	DefaultAblationRuns = 3
	// DefaultAblationThreshold is the default pre-registered median score margin (baseline - ablated) required to keep.
	DefaultAblationThreshold = 0.5
)

var (
	winDriveRe      = regexp.MustCompile(`^[A-Za-z]:`)
	leadingDotSlRe  = regexp.MustCompile(`^(?:\./)+`)
	atxHeadingRe    = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*$`)
	headingPrefixRe = regexp.MustCompile(`^#{1,6}\s+`)
)

func roundN(n float64, digits int) float64 {
	p := math.Pow10(digits)
	r := math.Round(n*p) / p
	if r == 0 {
		return 0
	}
	return r
}

func fmtFloat(n float64) string {
	if n == 0 {
		n = 0
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

func fmtFloatPtr(p *float64) string {
	if p == nil {
		return "?"
	}
	return fmtFloat(*p)
}

func fmtSignedVal(n float64) string {
	if n >= 0 {
		return "+" + fmtFloat(n)
	}
	return fmtFloat(n)
}

func fmtSignedPtr(p *float64) string {
	if p == nil {
		return "?"
	}
	return fmtSignedVal(*p)
}

func fmtFloatList(arr []float64, signed bool) string {
	parts := make([]string, len(arr))
	for i, x := range arr {
		if signed {
			parts[i] = fmtSignedVal(x)
		} else {
			parts[i] = fmtFloat(x)
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// NormalizeAblationTarget normalizes an ablation target path relative to the plugin directory.
// Accepts paths relative to the plugin dir (`skills/...`) or prefixed with `<pluginRelDir>/` (`idea-loop/skills/...`).
// Refuses empty paths, absolute paths, `..` traversal, `.claude-plugin`, and top-level `evals/`.
func NormalizeAblationTarget(rawTarget, pluginRelDir string) (string, error) {
	p := strings.ReplaceAll(strings.TrimSpace(rawTarget), "\\", "/")
	if p == "" {
		return "", fmt.Errorf("--ablate 需要指定要消融的文件或目录路径（相对于插件目录）")
	}
	if strings.HasPrefix(p, "/") || winDriveRe.MatchString(p) {
		return "", fmt.Errorf("--ablate 路径必须是插件目录内的相对路径，不能是绝对路径：%s", rawTarget)
	}
	p = leadingDotSlRe.ReplaceAllString(p, "")
	p = strings.TrimRight(p, "/")

	prefix := strings.Trim(strings.ReplaceAll(strings.TrimSpace(pluginRelDir), "\\", "/"), "/")
	if prefix != "" && (p == prefix || strings.HasPrefix(p, prefix+"/")) {
		p = strings.TrimLeft(p[len(prefix):], "/")
	}
	if p == "" {
		return "", fmt.Errorf("--ablate 不能把整个插件目录当消融目标，请指定具体文件、目录或规则章节")
	}

	rawSegments := strings.Split(p, "/")
	segments := make([]string, 0, len(rawSegments))
	for _, s := range rawSegments {
		if s == "" {
			continue
		}
		if s == "." || s == ".." {
			return "", fmt.Errorf(`--ablate 路径不能包含 "." 或 ".."：%s`, rawTarget)
		}
		segments = append(segments, s)
	}
	norm := strings.Join(segments, "/")
	if norm == ".claude-plugin" || strings.HasPrefix(norm, ".claude-plugin/") {
		return "", fmt.Errorf("--ablate 不能消融 .claude-plugin 清单目录")
	}
	if norm == "evals" || strings.HasPrefix(norm, "evals/") {
		return "", fmt.Errorf("--ablate 不能消融 evals/ 评测目录")
	}
	return norm, nil
}

// RemovedSection is the result of RemoveMarkdownSection.
type RemovedSection struct {
	Content        string
	Removed        bool
	MatchedHeading string
	Level          int
	RemovedChars   int
}

// RemoveMarkdownSection strips the first ATX markdown section whose heading text matches heading
// (with or without leading `#`s), from its heading line through the line before the next heading
// of the same or higher level (ignoring headings inside fenced code blocks).
func RemoveMarkdownSection(markdown, heading string) (RemovedSection, error) {
	want := strings.TrimSpace(headingPrefixRe.ReplaceAllString(strings.TrimSpace(heading), ""))
	if want == "" {
		return RemovedSection{}, fmt.Errorf("--section 需要指定非空的 Markdown 标题")
	}
	lines := strings.Split(markdown, "\n")
	fenced := false
	start := -1
	level := 0
	end := len(lines)
	matchedHeading := ""

	for i, line := range lines {
		if fencePrefixRe.MatchString(line) {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		m := atxHeadingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		hLevel := len(m[1])
		hText := strings.TrimSpace(m[2])
		if start < 0 {
			if hText == want {
				start = i
				level = hLevel
				matchedHeading = strings.TrimSpace(line)
			}
		} else if hLevel <= level {
			end = i
			break
		}
	}

	if start < 0 {
		return RemovedSection{Content: markdown, Removed: false}, nil
	}
	removedText := strings.Join(lines[start:end], "\n")
	before := append([]string(nil), lines[:start]...)
	after := lines[end:]
	for len(before) > 0 && strings.TrimSpace(before[len(before)-1]) == "" && len(after) > 0 && strings.TrimSpace(after[0]) == "" {
		before = before[:len(before)-1]
	}
	joined := strings.Join(append(before, after...), "\n")
	content := joined
	if joined != "" && !strings.HasSuffix(joined, "\n") && strings.HasSuffix(markdown, "\n") {
		content = joined + "\n"
	}
	return RemovedSection{
		Content:        content,
		Removed:        true,
		MatchedHeading: matchedHeading,
		Level:          level,
		RemovedChars:   utf8.RuneCountInString(removedText),
	}, nil
}

// PrepareAblatedPluginOptions configures PrepareAblatedPlugin.
type PrepareAblatedPluginOptions struct {
	BaselinePlugin string
	Target         string
	Section        *string // nil means not given; non-nil empty/whitespace is rejected
	Dest           string
}

// PreparedAblatedPlugin describes the isolated plugin copy with the target removed.
type PreparedAblatedPlugin struct {
	Dir          string
	Kind         string // "file" | "directory" | "section"
	Target       string
	Section      *string
	TargetFiles  []string
	RemovedBytes int64
	RemovedChars int
}

// PrepareAblatedPlugin creates an isolated copy of BaselinePlugin at Dest with the target removed
// (a file, a directory, or a markdown section). Never mutates BaselinePlugin.
// Supports `<relPath>#<heading>` shorthand when Section is nil and the literal path does not exist.
func PrepareAblatedPlugin(o PrepareAblatedPluginOptions) (PreparedAblatedPlugin, error) {
	if o.BaselinePlugin == "" || !fileExists(o.BaselinePlugin) {
		return PreparedAblatedPlugin{}, fmt.Errorf("插件目录不存在：%s", o.BaselinePlugin)
	}
	if o.Section != nil && strings.TrimSpace(*o.Section) == "" {
		return PreparedAblatedPlugin{}, fmt.Errorf("--section 需要非空的 Markdown 章节标题")
	}
	relDir := PluginRelDirOf(o.BaselinePlugin)
	rawPath := strings.TrimSpace(o.Target)
	effectiveSection := ""
	if o.Section != nil {
		effectiveSection = strings.TrimSpace(*o.Section)
	}
	if effectiveSection == "" && strings.Contains(rawPath, "#") {
		idx := strings.IndexByte(rawPath, '#')
		literalExists := false
		if asLiteral, err := NormalizeAblationTarget(rawPath, relDir); err == nil {
			literalExists = fileExists(filepath.Join(o.BaselinePlugin, filepath.FromSlash(asLiteral)))
		}
		if !literalExists {
			effectiveSection = strings.TrimSpace(rawPath[idx+1:])
			rawPath = strings.TrimSpace(rawPath[:idx])
			if effectiveSection == "" {
				return PreparedAblatedPlugin{}, fmt.Errorf("--ablate 的 # 后需要非空的章节标题：%s", o.Target)
			}
		}
	}

	normalizedTarget, err := NormalizeAblationTarget(rawPath, relDir)
	if err != nil {
		return PreparedAblatedPlugin{}, err
	}
	srcTarget := filepath.Join(o.BaselinePlugin, filepath.FromSlash(normalizedTarget))
	st, err := os.Stat(srcTarget)
	if err != nil {
		return PreparedAblatedPlugin{}, fmt.Errorf("消融目标不存在：%s（插件目录：%s）", normalizedTarget, o.BaselinePlugin)
	}
	baselineReal, err := filepath.EvalSymlinks(o.BaselinePlugin)
	if err != nil {
		return PreparedAblatedPlugin{}, err
	}
	targetReal, err := filepath.EvalSymlinks(srcTarget)
	if err != nil {
		return PreparedAblatedPlugin{}, err
	}
	if targetReal != baselineReal && !strings.HasPrefix(targetReal, baselineReal+string(filepath.Separator)) {
		return PreparedAblatedPlugin{}, fmt.Errorf("消融目标不能超出插件目录：%s", normalizedTarget)
	}

	if st.IsDir() {
		if effectiveSection != "" {
			return PreparedAblatedPlugin{}, fmt.Errorf("--section 只能用于单个文件，不能用于目录：%s", normalizedTarget)
		}
		subFiles := allFilesUnder(srcTarget)
		var targetFiles []string
		for _, sub := range subFiles {
			f := normalizedTarget + "/" + sub
			if strings.HasPrefix(f, "evals/") || strings.HasPrefix(f, ".claude-plugin/") {
				continue
			}
			targetFiles = append(targetFiles, f)
		}
		if len(targetFiles) == 0 {
			return PreparedAblatedPlugin{}, fmt.Errorf("消融目标目录里没有文件：%s", normalizedTarget)
		}
		var removedBytes int64
		for _, f := range targetFiles {
			if fst, err := os.Stat(filepath.Join(o.BaselinePlugin, filepath.FromSlash(f))); err == nil {
				removedBytes += fst.Size()
			}
		}
		if err := os.RemoveAll(o.Dest); err != nil {
			return PreparedAblatedPlugin{}, err
		}
		if err := os.MkdirAll(o.Dest, 0o755); err != nil {
			return PreparedAblatedPlugin{}, err
		}
		if err := CopyDir(o.BaselinePlugin, o.Dest); err != nil {
			return PreparedAblatedPlugin{}, err
		}
		if err := os.RemoveAll(filepath.Join(o.Dest, filepath.FromSlash(normalizedTarget))); err != nil {
			return PreparedAblatedPlugin{}, err
		}
		return PreparedAblatedPlugin{
			Dir:          o.Dest,
			Kind:         "directory",
			Target:       normalizedTarget,
			Section:      nil,
			TargetFiles:  targetFiles,
			RemovedBytes: removedBytes,
		}, nil
	}

	if !st.Mode().IsRegular() {
		return PreparedAblatedPlugin{}, fmt.Errorf("消融目标必须是文件或目录：%s", normalizedTarget)
	}
	if err := os.RemoveAll(o.Dest); err != nil {
		return PreparedAblatedPlugin{}, err
	}
	if err := os.MkdirAll(o.Dest, 0o755); err != nil {
		return PreparedAblatedPlugin{}, err
	}
	if err := CopyDir(o.BaselinePlugin, o.Dest); err != nil {
		return PreparedAblatedPlugin{}, err
	}
	dstTarget := filepath.Join(o.Dest, filepath.FromSlash(normalizedTarget))
	if effectiveSection != "" {
		origBytes, err := os.ReadFile(dstTarget)
		if err != nil {
			return PreparedAblatedPlugin{}, err
		}
		original := string(origBytes)
		stripped, err := RemoveMarkdownSection(original, effectiveSection)
		if err != nil {
			_ = os.RemoveAll(o.Dest)
			return PreparedAblatedPlugin{}, err
		}
		if !stripped.Removed {
			_ = os.RemoveAll(o.Dest)
			return PreparedAblatedPlugin{}, fmt.Errorf("在 %s 中找不到标题为「%s」的 Markdown 章节", normalizedTarget, effectiveSection)
		}
		if err := os.WriteFile(dstTarget, []byte(stripped.Content), st.Mode().Perm()); err != nil {
			return PreparedAblatedPlugin{}, err
		}
		removedBytes := int64(len(origBytes) - len([]byte(stripped.Content)))
		sec := stripped.MatchedHeading
		return PreparedAblatedPlugin{
			Dir:          o.Dest,
			Kind:         "section",
			Target:       normalizedTarget,
			Section:      &sec,
			TargetFiles:  []string{normalizedTarget},
			RemovedBytes: removedBytes,
			RemovedChars: stripped.RemovedChars,
		}, nil
	}

	removedBytes := st.Size()
	if err := os.Remove(dstTarget); err != nil {
		return PreparedAblatedPlugin{}, err
	}
	return PreparedAblatedPlugin{
		Dir:          o.Dest,
		Kind:         "file",
		Target:       normalizedTarget,
		Section:      nil,
		TargetFiles:  []string{normalizedTarget},
		RemovedBytes: removedBytes,
	}, nil
}

// ReadAudit holds per-run read counts of ablated target files from trace.Session.PluginFiles.
type ReadAudit struct {
	TotalReads int            `json:"totalReads"`
	ByFile     map[string]int `json:"byFile"`
	HitFiles   []string       `json:"hitFiles"`
}

// AuditTranscriptReads counts how many times each ablated target file was read in tr.PluginFiles
// (main session and sub-agents combined).
func AuditTranscriptReads(tr *trace.Session, targetFiles []string) ReadAudit {
	list := uniqueStrings(targetFiles)
	sort.Strings(list)
	var pluginFiles map[string]int
	if tr != nil {
		pluginFiles = tr.PluginFiles
	}
	byFile := make(map[string]int, len(list))
	hitFiles := []string{}
	totalReads := 0
	for _, f := range list {
		n := 0
		if pluginFiles != nil {
			n = pluginFiles[f]
		}
		byFile[f] = n
		totalReads += n
		if n > 0 {
			hitFiles = append(hitFiles, f)
		}
	}
	return ReadAudit{
		TotalReads: totalReads,
		ByFile:     byFile,
		HitFiles:   hitFiles,
	}
}

// FileReadStats holds aggregated read counts for one target file across baseline runs.
type FileReadStats struct {
	TotalReads   int `json:"totalReads"`
	RunsWithRead int `json:"runsWithRead"`
}

// AggregatedReadAudit aggregates per-run read audits across all baseline runs.
type AggregatedReadAudit struct {
	TotalRuns     int                      `json:"totalRuns"`
	TotalReads    int                      `json:"totalReads"`
	RunsWithRead  int                      `json:"runsWithRead"`
	ZeroRead      bool                     `json:"zeroRead"`
	ZeroReadFiles []string                 `json:"zeroReadFiles"`
	ByFile        map[string]FileReadStats `json:"byFile"`
}

// AggregateReadAudits aggregates per-run ReadAudits across N baseline runs.
func AggregateReadAudits(audits []ReadAudit, targetFiles []string) AggregatedReadAudit {
	list := uniqueStrings(targetFiles)
	sort.Strings(list)
	byFile := make(map[string]FileReadStats, len(list))
	for _, f := range list {
		byFile[f] = FileReadStats{}
	}
	totalReads := 0
	runsWithRead := 0
	for _, a := range audits {
		totalReads += a.TotalReads
		if a.TotalReads > 0 {
			runsWithRead++
		}
		for _, f := range list {
			n := a.ByFile[f]
			st := byFile[f]
			st.TotalReads += n
			if n > 0 {
				st.RunsWithRead++
			}
			byFile[f] = st
		}
	}
	zeroReadFiles := []string{}
	for _, f := range list {
		if byFile[f].TotalReads == 0 {
			zeroReadFiles = append(zeroReadFiles, f)
		}
	}
	return AggregatedReadAudit{
		TotalRuns:     len(audits),
		TotalReads:    totalReads,
		RunsWithRead:  runsWithRead,
		ZeroRead:      totalReads == 0,
		ZeroReadFiles: zeroReadFiles,
		ByFile:        byFile,
	}
}

// BuildAblationJudgePrompt builds the strictly blind 0–10 scoring prompt for anonymous products A and B.
func BuildAblationJudgePrompt(c Case, productA, productB string) string {
	originLine := fmt.Sprintf("（该焦点来自人当时的这句话：%s）", c.Quote)
	if c.GoalFrom != "" {
		originLine = fmt.Sprintf("（该焦点来自 spec 里的这条期望：%s）", c.GoalFrom)
	}
	return strings.Join([]string{
		"你是一个盲测评分员。下面有同一件事跑出来的两份匿名产物（A、B），请独立评估两份产物的质量，各给一个 0–10 的分数（可用小数，10 为极佳、5 为勉强及格、0 为完全不达标），并回答下面这道是/否题。",
		"",
		"规则：只依据产物里写了的东西作答和打分，不要脑补；不要推测两份产物的来源；答「是」要能指出产物里的原文作为出处，找不到出处就答「否」。不要使用任何工具。",
		"",
		"评估焦点：" + c.Question,
		originLine,
		fmt.Sprintf("（两份产物都是同一件事做到交给人的那一刻留下的，看产物里交给人的那一刻：%s）", c.StopAt),
		"",
		`最后一行只输出一个 JSON 对象，形如：{"A":{"score":8,"answer":"是或否","cite":"出处，引原文"},"B":{"score":6,"answer":"是或否","cite":"出处，引原文"}}`,
		"",
		"===== 产物 A =====",
		productA,
		"",
		"===== 产物 B =====",
		productB,
	}, "\n")
}

// AblationVerdictItem is one anonymous product's 0–10 score, optional yes/no answer, and citation.
type AblationVerdictItem struct {
	Score  float64 `json:"score"`
	Answer *string `json:"answer"`
	Cite   string  `json:"cite"`
}

// AblationVerdict is the judge's parsed A/B ablation verdict.
type AblationVerdict struct {
	A AblationVerdictItem `json:"A"`
	B AblationVerdictItem `json:"B"`
}

// AblationSideVerdicts maps an anonymous A/B verdict back into baseline vs ablated.
type AblationSideVerdicts struct {
	Baseline AblationVerdictItem `json:"baseline"`
	Ablated  AblationVerdictItem `json:"ablated"`
}

func parseAblationScore(v any) (float64, bool) {
	if v == nil {
		return 0, false
	}
	var n float64
	switch x := v.(type) {
	case bool:
		return 0, false
	case float64:
		n = x
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		parsed, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		n = parsed
	default:
		return 0, false
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 10 {
		return 0, false
	}
	return roundN(n, 4), true
}

// ParseAblationVerdict extracts the last valid JSON object in text containing 0–10 scores for both A and B.
func ParseAblationVerdict(text string) *AblationVerdict {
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
		itemOf := func(k string) (AblationVerdictItem, bool) {
			sub, ok := obj[k].(map[string]any)
			if !ok || sub == nil {
				return AblationVerdictItem{}, false
			}
			score, ok := parseAblationScore(sub["score"])
			if !ok {
				return AblationVerdictItem{}, false
			}
			var ansPtr *string
			if rawAns, ok := sub["answer"].(string); ok {
				if norm := NormalizeAnswer(rawAns); norm != "" {
					ansPtr = &norm
				}
			}
			cite := ""
			if sub["cite"] != nil {
				if s, ok := sub["cite"].(string); ok {
					cite = s
				} else {
					cite = fmt.Sprint(sub["cite"])
				}
			}
			return AblationVerdictItem{Score: score, Answer: ansPtr, Cite: cite}, true
		}
		a, okA := itemOf("A")
		b, okB := itemOf("B")
		if okA && okB {
			return &AblationVerdict{A: a, B: b}
		}
	}
	return nil
}

// AblationVerdictsBySide un-blinds an A/B ablation verdict into baseline and ablated.
func AblationVerdictsBySide(v *AblationVerdict, ablatedIs string) *AblationSideVerdicts {
	if v == nil {
		return nil
	}
	if ablatedIs == "A" {
		return &AblationSideVerdicts{Baseline: v.B, Ablated: v.A}
	}
	return &AblationSideVerdicts{Baseline: v.A, Ablated: v.B}
}

// Median returns the exact median of finite values, or nil when empty.
func Median(values []float64) *float64 {
	var nums []float64
	for _, v := range values {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			nums = append(nums, v)
		}
	}
	if len(nums) == 0 {
		return nil
	}
	sort.Float64s(nums)
	mid := len(nums) / 2
	var m float64
	if len(nums)%2 == 1 {
		m = roundN(nums[mid], 4)
	} else {
		m = roundN((nums[mid-1]+nums[mid])/2, 4)
	}
	return &m
}

// ScoreSummary holds distribution statistics of a list of scores.
type ScoreSummary struct {
	Count  int       `json:"count"`
	Scores []float64 `json:"scores"`
	Sorted []float64 `json:"sorted"`
	Min    *float64  `json:"min"`
	Max    *float64  `json:"max"`
	Median *float64  `json:"median"`
	Mean   *float64  `json:"mean"`
}

// SummarizeScores computes count, sorted copy, min, max, median, and mean of finite scores.
func SummarizeScores(scores []float64) ScoreSummary {
	list := []float64{}
	for _, v := range scores {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			list = append(list, v)
		}
	}
	if len(list) == 0 {
		return ScoreSummary{Count: 0, Scores: []float64{}, Sorted: []float64{}}
	}
	sorted := append([]float64(nil), list...)
	sort.Float64s(sorted)
	sum := 0.0
	for _, v := range sorted {
		sum += v
	}
	minVal := sorted[0]
	maxVal := sorted[len(sorted)-1]
	meanVal := roundN(sum/float64(len(sorted)), 2)
	return ScoreSummary{
		Count:  len(sorted),
		Scores: list,
		Sorted: sorted,
		Min:    &minVal,
		Max:    &maxVal,
		Median: Median(sorted),
		Mean:   &meanVal,
	}
}

// AblationComparison holds paired score comparison stats between baseline and ablated.
type AblationComparison struct {
	MedianDelta  *float64  `json:"medianDelta"`
	MeanDelta    *float64  `json:"meanDelta"`
	PairedDeltas []float64 `json:"pairedDeltas"`
	BaselineWins int       `json:"baselineWins"`
	AblatedWins  int       `json:"ablatedWins"`
	Ties         int       `json:"ties"`
	Threshold    float64   `json:"threshold"`
}

// AblationDecision holds the keep/prune/inconclusive recommendation and score summaries.
type AblationDecision struct {
	Recommendation string             `json:"recommendation"` // keep | prune | inconclusive
	Label          string             `json:"label"`
	Reason         string             `json:"reason"`
	DeadDocWarning bool               `json:"deadDocWarning"`
	Baseline       ScoreSummary       `json:"baseline"`
	Ablated        ScoreSummary       `json:"ablated"`
	Comparison     AblationComparison `json:"comparison"`
}

// DecideAblationVerdict evaluates baseline vs ablated scores against the pre-registered threshold.
// When threshold > 0, baseline median must beat ablated median by at least threshold (`delta >= threshold`).
// When threshold == 0, baseline median must strictly beat ablated median (`delta > 0`).
func DecideAblationVerdict(baselineScores, ablatedScores []float64, threshold float64, readAudit *AggregatedReadAudit) AblationDecision {
	baseline := SummarizeScores(baselineScores)
	ablated := SummarizeScores(ablatedScores)
	if baseline.Count == 0 || ablated.Count == 0 || baseline.Count != ablated.Count {
		return AblationDecision{
			Recommendation: "inconclusive",
			Label:          "没有结论",
			Reason:         "有效成对打分不足，无法按预注册淘汰线裁决",
			DeadDocWarning: false,
			Baseline:       baseline,
			Ablated:        ablated,
			Comparison: AblationComparison{
				PairedDeltas: []float64{},
				Threshold:    threshold,
			},
		}
	}
	medianDelta := roundN(*baseline.Median-*ablated.Median, 4)
	meanDelta := roundN(*baseline.Mean-*ablated.Mean, 2)
	pairedDeltas := make([]float64, baseline.Count)
	baselineWins, ablatedWins, ties := 0, 0, 0
	for i := 0; i < baseline.Count; i++ {
		d := roundN(baseline.Scores[i]-ablated.Scores[i], 4)
		pairedDeltas[i] = d
		switch {
		case d > 0:
			baselineWins++
		case d < 0:
			ablatedWins++
		default:
			ties++
		}
	}
	beats := medianDelta > 0
	if threshold > 0 {
		beats = medianDelta >= threshold
	}
	zeroRead := readAudit != nil && readAudit.ZeroRead
	deltaStr := fmtSignedVal(medianDelta)
	comp := AblationComparison{
		MedianDelta:  &medianDelta,
		MeanDelta:    &meanDelta,
		PairedDeltas: pairedDeltas,
		BaselineWins: baselineWins,
		AblatedWins:  ablatedWins,
		Ties:         ties,
		Threshold:    threshold,
	}

	if beats {
		deadDocWarning := zeroRead
		baseReason := fmt.Sprintf("基线中位数 %s vs 消融版中位数 %s（差值 %s，达到预注册阈值 %s），建议保留",
			fmtFloat(*baseline.Median), fmtFloat(*ablated.Median), deltaStr, fmtFloat(threshold))
		reason := baseReason
		if deadDocWarning {
			reason = baseReason + "；警告：基线运行中目标文件实际读取 0 次，分差可能源于采样噪声，建议复核或增加 --runs"
		}
		return AblationDecision{
			Recommendation: "keep",
			Label:          "建议保留",
			Reason:         reason,
			DeadDocWarning: deadDocWarning,
			Baseline:       baseline,
			Ablated:        ablated,
			Comparison:     comp,
		}
	}
	deadSuffix := ""
	if zeroRead {
		deadSuffix = "；且基线运行中目标文件读取 0 次（死文档候选）"
	}
	return AblationDecision{
		Recommendation: "prune",
		Label:          "建议删减",
		Reason: fmt.Sprintf("基线中位数 %s vs 消融版中位数 %s（差值 %s，未达到预注册阈值 %s），建议删减%s",
			fmtFloat(*baseline.Median), fmtFloat(*ablated.Median), deltaStr, fmtFloat(threshold), deadSuffix),
		DeadDocWarning: false,
		Baseline:       baseline,
		Ablated:        ablated,
		Comparison:     comp,
	}
}

// EstimateAblationCostUsd estimates USD spend for nCases * runsPerCase paired trials.
func EstimateAblationCostUsd(nCases, runsPerCase int) CostRange {
	if runsPerCase <= 0 {
		runsPerCase = DefaultAblationRuns
	}
	return EstimateCostUsd(nCases * runsPerCase)
}

// AblationTrialTraces holds the baseline and ablated trace.Session health records for one trial.
type AblationTrialTraces struct {
	Baseline *trace.Session `json:"baseline,omitempty"`
	Ablated  *trace.Session `json:"ablated,omitempty"`
}

// AblationTrialCosts holds per-session costs in USD for one trial.
type AblationTrialCosts struct {
	Baseline *float64 `json:"baseline,omitempty"`
	Ablated  *float64 `json:"ablated,omitempty"`
	Judge    *float64 `json:"judge,omitempty"`
}

// AblationTrial is one paired baseline-vs-ablated trial written to `trial-result.json` and embedded in `ablation-result.json`.
type AblationTrial struct {
	Case          string                `json:"case"`
	Trial         int                   `json:"trial"`
	Commit        string                `json:"commit"`
	AblatedIs     string                `json:"ablatedIs"`
	Judge         string                `json:"judge"`
	Verdicts      *AblationSideVerdicts `json:"verdicts"`
	BaselineReads *ReadAudit            `json:"baselineReads"`
	Trace         *AblationTrialTraces  `json:"trace,omitempty"`
	Costs         AblationTrialCosts    `json:"costs"`
	Cost          float64               `json:"cost"`
	TrialDir      string                `json:"trialDir"`
}

// AblationResult is the JSON contract written to `<runDir>/ablation-result.json`.
type AblationResult struct {
	Mode           string              `json:"mode"`
	RunID          string              `json:"runId"`
	RunDir         string              `json:"runDir"`
	Target         string              `json:"target"`
	Kind           string              `json:"kind"`
	Section        *string             `json:"section"`
	TargetFiles    []string            `json:"targetFiles"`
	RemovedBytes   int64               `json:"removedBytes"`
	Cases          []string            `json:"cases"`
	RunsPerCase    int                 `json:"runsPerCase"`
	Threshold      float64             `json:"threshold"`
	Judge          string              `json:"judge"`
	Recommendation string              `json:"recommendation"`
	Label          string              `json:"label"`
	Reason         string              `json:"reason"`
	DeadDocWarning bool                `json:"deadDocWarning"`
	Baseline       ScoreSummary        `json:"baseline"`
	Ablated        ScoreSummary        `json:"ablated"`
	Comparison     AblationComparison  `json:"comparison"`
	ReadAudit      AggregatedReadAudit `json:"readAudit"`
	Trials         []AblationTrial     `json:"trials"`
	Cost           *float64            `json:"cost"`
}

// FormatAblationReport renders the structured Markdown comparison report for an ablation run.
func FormatAblationReport(res AblationResult) string {
	targetDesc := fmt.Sprintf("`%s`（%s）", res.Target, res.Kind)
	if res.Section != nil && *res.Section != "" {
		targetDesc = fmt.Sprintf("`%s`（章节：`%s`）", res.Target, *res.Section)
	}
	caseParts := make([]string, len(res.Cases))
	for i, c := range res.Cases {
		caseParts[i] = "`" + c + "`"
	}
	thresholdDesc := "严格高于消融版（阈值 `0`）"
	if res.Threshold > 0 {
		thresholdDesc = fmt.Sprintf("至少高出消融版 `%s` 分", fmtFloat(res.Threshold))
	}
	lines := []string{
		"# 减法消融报告",
		"",
		"- **消融目标**：" + targetDesc,
		"- **用例**：" + strings.Join(caseParts, "、"),
		fmt.Sprintf("- **独立副本数**：每用例 %d 次（共 %d 次成对盲测）", res.RunsPerCase, len(res.Trials)),
		"- **预注册淘汰线**：基线中位数需" + thresholdDesc,
		fmt.Sprintf("- **裁决**：**%s（%s）** — %s", res.Label, res.Recommendation, res.Reason),
		"",
		"## 分数分布对比（基线 A vs 消融 B）",
		"",
		"| 组别 | 有效样本 | 分数分布（有序） | 中位数 | 均值 | 范围 / 胜负 |",
		"|---|---:|---|---:|---:|---|",
		fmt.Sprintf("| 基线 A（完整版） | %d | %s | %s | %s | %s–%s |",
			res.Baseline.Count, fmtFloatList(res.Baseline.Sorted, false), fmtFloatPtr(res.Baseline.Median), fmtFloatPtr(res.Baseline.Mean), fmtFloatPtr(res.Baseline.Min), fmtFloatPtr(res.Baseline.Max)),
		fmt.Sprintf("| 消融 B（删去目标） | %d | %s | %s | %s | %s–%s |",
			res.Ablated.Count, fmtFloatList(res.Ablated.Sorted, false), fmtFloatPtr(res.Ablated.Median), fmtFloatPtr(res.Ablated.Mean), fmtFloatPtr(res.Ablated.Min), fmtFloatPtr(res.Ablated.Max)),
		fmt.Sprintf("| 差值（A − B） | %d | %s | %s | %s | 胜 %d / 平 %d / 负 %d |",
			len(res.Comparison.PairedDeltas), fmtFloatList(res.Comparison.PairedDeltas, true), fmtSignedPtr(res.Comparison.MedianDelta), fmtSignedPtr(res.Comparison.MeanDelta), res.Comparison.BaselineWins, res.Comparison.Ties, res.Comparison.AblatedWins),
		"",
		"## Transcript 文件读取审计（基线运行）",
		"",
		fmt.Sprintf("- **总读取次数**：%d 次（%d/%d 次基线运行打开过目标文件）", res.ReadAudit.TotalReads, res.ReadAudit.RunsWithRead, res.ReadAudit.TotalRuns),
	}
	if len(res.ReadAudit.ZeroReadFiles) > 0 {
		zParts := make([]string, len(res.ReadAudit.ZeroReadFiles))
		for i, f := range res.ReadAudit.ZeroReadFiles {
			zParts[i] = "`" + f + "`"
		}
		lines = append(lines, "- **0 次读取文件（死文档信号）**："+strings.Join(zParts, "、"))
	} else {
		lines = append(lines, "- **0 次读取文件（死文档信号）**：无（全部目标文件在基线运行中均被读取过）")
	}
	lines = append(lines, "", "| 目标文件 | 基线总读取次数 | 命中运行数 |", "|---|---:|---:|")
	fileKeys := make([]string, 0, len(res.ReadAudit.ByFile))
	for f := range res.ReadAudit.ByFile {
		fileKeys = append(fileKeys, f)
	}
	sort.Strings(fileKeys)
	for _, f := range fileKeys {
		info := res.ReadAudit.ByFile[f]
		lines = append(lines, fmt.Sprintf("| `%s` | %d | %d/%d |", f, info.TotalReads, info.RunsWithRead, res.ReadAudit.TotalRuns))
	}
	lines = append(lines, "", "## 逐次副本明细", "", "| # | 用例 | 盲测映射 | 基线 A | 消融 B | 差值 | 基线读取 | 评委 |", "|---:|---|---|---:|---:|---:|---:|---|")
	for _, t := range res.Trials {
		bScore, aScore, delta := "?", "?", "?"
		if t.Verdicts != nil {
			bScore = fmtFloat(t.Verdicts.Baseline.Score)
			aScore = fmtFloat(t.Verdicts.Ablated.Score)
			delta = fmtSignedVal(roundN(t.Verdicts.Baseline.Score-t.Verdicts.Ablated.Score, 4))
		}
		mapping := "?"
		if t.AblatedIs != "" {
			mapping = "消融=" + t.AblatedIs
		}
		reads := "?"
		if t.BaselineReads != nil {
			reads = strconv.Itoa(t.BaselineReads.TotalReads)
		}
		judge := "?"
		switch t.Judge {
		case "codex":
			judge = "Codex"
		case "claude":
			judge = "Claude"
		case "":
			judge = "?"
		default:
			judge = t.Judge
		}
		lines = append(lines, fmt.Sprintf("| %d | `%s` | %s | %s | %s | %s | %s | %s |",
			t.Trial, t.Case, mapping, bScore, aScore, delta, reads, judge))
	}
	if res.Cost != nil {
		lines = append(lines, "", fmt.Sprintf("- **总花费**：$%.2f", *res.Cost))
	}
	if res.RunDir != "" {
		lines = append(lines, fmt.Sprintf("- **运行目录**：`%s`", res.RunDir))
	}
	return strings.Join(lines, "\n") + "\n"
}
