package eval

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/trace"
)

// DefaultAblationRuns is the default number of independent paired runs per case.
const DefaultAblationRuns = 3

var (
	winDriveRe        = regexp.MustCompile(`^[A-Za-z]:`)
	leadingDotSlRe    = regexp.MustCompile(`^(?:\./)+`)
	atxHeadingRe      = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*$`)
	headingPrefixRe   = regexp.MustCompile(`^#{1,6}\s+`)
	entrySlashSkillRe = regexp.MustCompile(`^\s*/([A-Za-z0-9._-]+:[A-Za-z0-9._-]+)(?:\s|$)`)
)

func fmtFloat(n float64) string {
	if n == 0 {
		n = 0
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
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
	Text           string // the removed section, heading line included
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
		Text:           removedText,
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

// ReadAudit holds per-run read counts of ablated target files: direct file reads (including Bash
// lexical path extraction, where any named path counts as a read), plus main-session and sub-agent
// Skill tool loads and opening "/<plugin>:<skill>" slash commands when mapped by skillFiles.
type ReadAudit struct {
	TotalReads int            `json:"totalReads"`
	ByFile     map[string]int `json:"byFile"`
	HitFiles   []string       `json:"hitFiles"`
}

// BuildSkillFileMap scans pluginDir/skills for SKILL.md files (skills/<skill>/SKILL.md and
// skills/<category>/<skill>/SKILL.md) and maps "<plugin>:<skill>" to the plugin-relative path.
func BuildSkillFileMap(pluginDir string) map[string]string {
	out := map[string]string{}
	if pluginDir == "" {
		return out
	}
	pluginName := manifestNameOf(pluginDir)
	if pluginName == "" {
		pluginName = filepath.Base(filepath.Clean(pluginDir))
	}
	skillsRoot := filepath.Join(pluginDir, "skills")
	_ = filepath.WalkDir(skillsRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "SKILL.md" {
			return nil
		}
		rel, err := filepath.Rel(pluginDir, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		parts := strings.Split(rel, "/")
		if (len(parts) != 3 && len(parts) != 4) || parts[0] != "skills" {
			return nil
		}
		skillName := parts[len(parts)-2]
		out[pluginName+":"+skillName] = rel
		return nil
	})
	return out
}

// EntrySlashSkill returns the qualified skill name when prompt opens with "/<plugin>:<skill>".
func EntrySlashSkill(prompt string) string {
	m := entrySlashSkillRe.FindStringSubmatch(prompt)
	if m == nil {
		return ""
	}
	return m[1]
}

// AuditTranscriptReads counts how many times each ablated target file was read in tr.PluginFiles
// (main session and sub-agents combined).
func AuditTranscriptReads(tr *trace.Session, targetFiles []string) ReadAudit {
	return AuditTranscriptReadsWithSkills(tr, targetFiles, nil, "")
}

// AuditTranscriptReadsWithSkills counts target file reads from tr.PluginFiles (including Bash lexical
// path extraction, where any named path counts as a read) together with Skill tool loads (main
// session and sub-agents, excluding loads in tr.InferredSkills that are already counted via
// tr.PluginFiles) and an opening "/<plugin>:<skill>" slash command mapped via skillFiles.
func AuditTranscriptReadsWithSkills(tr *trace.Session, targetFiles []string, skillFiles map[string]string, prompt string) ReadAudit {
	list := uniqueStrings(targetFiles)
	sort.Strings(list)
	byFile := make(map[string]int, len(list))
	if tr != nil {
		for _, f := range list {
			byFile[f] += tr.PluginFiles[f]
		}
		if len(skillFiles) > 0 {
			for skill, n := range tr.Skills {
				explicit := n - tr.InferredSkills[skill]
				if explicit <= 0 {
					continue
				}
				if rel, ok := skillFiles[skill]; ok {
					if _, want := byFile[rel]; want {
						byFile[rel] += explicit
					}
				}
			}
			for skill, n := range tr.Subagents.Skills {
				if rel, ok := skillFiles[skill]; ok {
					if _, want := byFile[rel]; want {
						byFile[rel] += n
					}
				}
			}
		}
	}
	if len(skillFiles) > 0 {
		if entry := EntrySlashSkill(prompt); entry != "" {
			if rel, ok := skillFiles[entry]; ok {
				if _, want := byFile[rel]; want {
					byFile[rel]++
				}
			}
		}
	}
	hitFiles := []string{}
	totalReads := 0
	for _, f := range list {
		n := byFile[f]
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

// AblationSideVerdicts maps an anonymous A/B replay-judge verdict back into baseline (with the target) vs
// ablated (without it).
type AblationSideVerdicts struct {
	Baseline VerdictItem `json:"baseline"`
	Ablated  VerdictItem `json:"ablated"`
}

// AblationVerdictsBySide un-blinds an A/B verdict into baseline and ablated.
func AblationVerdictsBySide(v *Verdict, ablatedIs string) *AblationSideVerdicts {
	if v == nil {
		return nil
	}
	if ablatedIs == "A" {
		return &AblationSideVerdicts{Baseline: v.B, Ablated: v.A}
	}
	return &AblationSideVerdicts{Baseline: v.A, Ablated: v.B}
}

// AblationSideCount is how many of one side's judged runs answered yes, out of the runs the judge answered.
type AblationSideCount struct {
	Yes   int `json:"yes"`
	Valid int `json:"valid"`
}

// AblationKind is one of the four kinds a case falls into, or inconclusive.
type AblationKind struct {
	Kind  string `json:"kind"` // internalized | useful | uncertain | regression | inconclusive
	Label string `json:"label"`
}

// ClassifyAblation sorts a case by its yes counts: with all yes and without all yes is internalized (a removal
// candidate); with all yes and without all no is useful; with all yes and without partly yes is uncertain (kept);
// with not all yes is a regression candidate. A side with no answered run is inconclusive.
func ClassifyAblation(with, without AblationSideCount) AblationKind {
	switch {
	case with.Valid == 0 || without.Valid == 0:
		return AblationKind{Kind: "inconclusive", Label: "无结论"}
	case with.Yes < with.Valid:
		return AblationKind{Kind: "regression", Label: "退化候选"}
	case without.Yes == without.Valid:
		return AblationKind{Kind: "internalized", Label: "已内化，可删候选"}
	case without.Yes == 0:
		return AblationKind{Kind: "useful", Label: "有用"}
	default:
		return AblationKind{Kind: "uncertain", Label: "不定，保留"}
	}
}

// AblationCaseVerdict is one case's yes counts on each side and its kind.
type AblationCaseVerdict struct {
	Case     string            `json:"case"`
	Runs     int               `json:"runs"`
	Baseline AblationSideCount `json:"baseline"`
	Ablated  AblationSideCount `json:"ablated"`
	AblationKind
}

// TallyAblationCase counts yes answers per side over the trials of one case the judge answered; a trial with no
// parsable yes/no for both products is left out of both sides.
func TallyAblationCase(name string, runs int, trials []AblationTrial) AblationCaseVerdict {
	v := AblationCaseVerdict{Case: name, Runs: runs}
	for _, t := range trials {
		if t.Verdicts == nil {
			continue
		}
		v.Baseline.Valid++
		v.Ablated.Valid++
		if t.Verdicts.Baseline.Answer == "yes" {
			v.Baseline.Yes++
		}
		if t.Verdicts.Ablated.Answer == "yes" {
			v.Ablated.Yes++
		}
	}
	v.AblationKind = ClassifyAblation(v.Baseline, v.Ablated)
	return v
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

func (c AblationTrialCosts) sum() float64 {
	sum := 0.0
	for _, v := range []*float64{c.Baseline, c.Ablated, c.Judge} {
		if v != nil {
			sum += *v
		}
	}
	return sum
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
	Mode         string                `json:"mode"`
	Harness      string                `json:"harness,omitempty"`
	RunID        string                `json:"runId"`
	RunDir       string                `json:"runDir"`
	Target       string                `json:"target"`
	Kind         string                `json:"kind"`
	Section      *string               `json:"section"`
	TargetFiles  []string              `json:"targetFiles"`
	RemovedBytes int64                 `json:"removedBytes"`
	Cases        []string              `json:"cases"`
	RunsPerCase  int                   `json:"runsPerCase"`
	Judge        string                `json:"judge"`
	CaseVerdicts []AblationCaseVerdict `json:"caseVerdicts"`
	ReadAudit    AggregatedReadAudit   `json:"readAudit"`
	Trials       []AblationTrial       `json:"trials"`
	Cost         *float64              `json:"cost"`
}

func answerLabel(v *AblationSideVerdicts, baseline bool) string {
	if v == nil {
		return "?"
	}
	a := v.Ablated.Answer
	if baseline {
		a = v.Baseline.Answer
	}
	switch a {
	case "yes":
		return "是"
	case "no":
		return "否"
	}
	return "?"
}

// FormatAblationReport renders the Markdown report for an ablation run: each case's kind with both sides' yes
// counts, the read audit of the target on the "with" side, and one row per run.
func FormatAblationReport(res AblationResult) string {
	targetDesc := fmt.Sprintf("`%s`（%s）", res.Target, res.Kind)
	if res.Section != nil && *res.Section != "" {
		targetDesc = fmt.Sprintf("`%s`（章节：`%s`）", res.Target, *res.Section)
	}
	caseParts := make([]string, len(res.Cases))
	for i, c := range res.Cases {
		caseParts[i] = "`" + c + "`"
	}
	lines := []string{
		"# 减法消融报告",
		"",
		"- **消融目标**：" + targetDesc,
		"- **用例**：" + strings.Join(caseParts, "、"),
		fmt.Sprintf("- **次数**：每用例「带」「不带」各 %d 次（共 %d 次成对盲测），判官答用例自己的是/否题", res.RunsPerCase, len(res.Trials)),
		"- **归类**：带全是、不带全是 → 已内化，可删候选；带全是、不带全否 → 有用；带全是、不带部分是 → 不定，保留；带不全是 → 退化候选",
	}
	if res.Harness != "" && res.Harness != HarnessClaude {
		lines = append(lines, "- **被测**："+HarnessLabel(res.Harness))
	}
	lines = append(lines,
		"",
		"## 逐个用例",
		"",
		"| 用例 | 带（答是/有效） | 不带（答是/有效） | 有效次数 | 归类 |",
		"|---|---:|---:|---:|---|",
	)
	for _, v := range res.CaseVerdicts {
		lines = append(lines, fmt.Sprintf("| `%s` | %d/%d | %d/%d | %d/%d | %s |",
			v.Case, v.Baseline.Yes, v.Baseline.Valid, v.Ablated.Yes, v.Ablated.Valid, v.Baseline.Valid, v.Runs, v.Label))
	}
	lines = append(lines,
		"",
		"## Transcript 文件读取审计（带）",
		"",
		fmt.Sprintf("- **总读取次数**：%d 次（%d/%d 次「带」运行打开过目标文件）", res.ReadAudit.TotalReads, res.ReadAudit.RunsWithRead, res.ReadAudit.TotalRuns),
	)
	if len(res.ReadAudit.ZeroReadFiles) > 0 {
		zParts := make([]string, len(res.ReadAudit.ZeroReadFiles))
		for i, f := range res.ReadAudit.ZeroReadFiles {
			zParts[i] = "`" + f + "`"
		}
		lines = append(lines, "- **0 次读取文件（死文档信号）**："+strings.Join(zParts, "、"))
	} else {
		lines = append(lines, "- **0 次读取文件（死文档信号）**：无（全部目标文件在「带」运行中均被读取过）")
	}
	lines = append(lines, "", "| 目标文件 | 「带」总读取次数 | 命中运行数 |", "|---|---:|---:|")
	fileKeys := make([]string, 0, len(res.ReadAudit.ByFile))
	for f := range res.ReadAudit.ByFile {
		fileKeys = append(fileKeys, f)
	}
	sort.Strings(fileKeys)
	for _, f := range fileKeys {
		info := res.ReadAudit.ByFile[f]
		lines = append(lines, fmt.Sprintf("| `%s` | %d | %d/%d |", f, info.TotalReads, info.RunsWithRead, res.ReadAudit.TotalRuns))
	}
	lines = append(lines, "", "## 逐次明细", "", "| # | 用例 | 盲测映射 | 带 | 不带 | 带读取 | 评委 |", "|---:|---|---|---|---|---:|---|")
	for _, t := range res.Trials {
		mapping := "?"
		if t.AblatedIs != "" {
			mapping = "不带=" + t.AblatedIs
		}
		reads := "?"
		if t.BaselineReads != nil {
			reads = strconv.Itoa(t.BaselineReads.TotalReads)
		}
		judge := "?"
		if t.Judge != "" {
			judge = FormatJudgeLabel(t.Judge, res.Harness)
		}
		lines = append(lines, fmt.Sprintf("| %d | `%s` | %s | %s | %s | %s | %s |",
			t.Trial, t.Case, mapping, answerLabel(t.Verdicts, true), answerLabel(t.Verdicts, false), reads, judge))
	}
	if res.Cost != nil {
		lines = append(lines, "", fmt.Sprintf("- **总花费**：$%.2f", *res.Cost))
	}
	if res.RunDir != "" {
		lines = append(lines, fmt.Sprintf("- **运行目录**：`%s`", res.RunDir))
	}
	return strings.Join(lines, "\n") + "\n"
}
