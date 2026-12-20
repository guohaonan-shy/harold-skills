package issues

import (
	"fmt"
	"regexp"
	"strings"
)

// StageMismatch is returned by StageMap.Match when an issue's platform state and labels do not match any stage rule.
const StageMismatch = "mismatch"

// StageHeading is the level-2 heading in ISSUE_TRACKER.md holding the stage mapping table.
const StageHeading = "状态"

// PlatformExpr is one platform-side expression for a stage.
// On Linear, State is the workflow state name (e.g. "In Progress"), Label is a single label name (e.g. "in-review") or "",
// and Local is true when the stage is anchored to State on Linear and tracked locally in home without a platform label.
// On GitHub, open stages have State "open" and Label "status:<name>" (or "" for backlog);
// closed stages have State "completed" or "not_planned" and Label "".
type PlatformExpr struct {
	State string
	Label string
	Local bool
}

// String formats the expression in the human-readable form used in ISSUE_TRACKER.md and error messages.
func (e PlatformExpr) String() string {
	if e.State == "open" {
		if e.Label == "" {
			return "无"
		}
		return e.Label
	}
	if e.Local {
		return e.State + " + 本地"
	}
	if e.Label == "" {
		return e.State + " + 无"
	}
	return e.State + " + " + e.Label
}

// StageRule is one stage's entry in a project's StageMap.
type StageRule struct {
	Stage  string
	Unused bool
	Write  PlatformExpr
	Also   []PlatformExpr
	Line   int // 1-based line number in ISSUE_TRACKER.md; 0 for defaults
}

// StageMatch is the result of matching an issue's platform state and labels against a StageMap.
type StageMatch struct {
	Stage        string
	ActualState  string
	ActualLabels []string
}

// WritePlan is the atomic platform update needed to put an issue into a target stage.
type WritePlan struct {
	Stage        string
	State        string
	Close        bool
	Local        bool
	Label        string
	RemoveLabels []string
	FinalLabels  []string
}

// StageMap maps between the eight fixed workflow stages and a project's platform representation.
type StageMap struct {
	Platform      string // "github" or "linear"
	Rules         map[string]StageRule
	ManagedLabels map[string]bool
	managedLower  map[string]bool
}

func isClosedStage(stage string) bool {
	_, ok := Closed[stage]
	return ok
}

// DefaultGitHubStageMap returns the standard GitHub stage mapping (status:* labels, backlog = no label,
// done = completed, canceled = not_planned). When skipTriage is true, triage and in-design are marked unused.
func DefaultGitHubStageMap(skipTriage bool) *StageMap {
	rules := map[string]StageRule{
		"backlog":     {Stage: "backlog", Write: PlatformExpr{State: "open", Label: ""}},
		"triage":      {Stage: "triage", Unused: skipTriage, Write: PlatformExpr{State: "open", Label: Label("triage")}},
		"in-design":   {Stage: "in-design", Unused: skipTriage, Write: PlatformExpr{State: "open", Label: Label("in-design")}},
		"todo":        {Stage: "todo", Write: PlatformExpr{State: "open", Label: Label("todo")}},
		"in-progress": {Stage: "in-progress", Write: PlatformExpr{State: "open", Label: Label("in-progress")}},
		"in-review":   {Stage: "in-review", Write: PlatformExpr{State: "open", Label: Label("in-review")}},
		"done":        {Stage: "done", Write: PlatformExpr{State: "completed"}},
		"canceled":    {Stage: "canceled", Write: PlatformExpr{State: "not_planned"}},
	}
	sm := &StageMap{Platform: "github", Rules: rules}
	sm.buildManagedLabels()
	return sm
}

// ReadStageMap reads and validates the stage map from the project's ISSUE_TRACKER.md next to docs.
func ReadStageMap(docs string) (*StageMap, error) {
	return ParseStageMap(ReadTracker(docs))
}

var stageHeadingRe = regexp.MustCompile(`^#{1,6}\s`)
var stageSepRe = regexp.MustCompile(`^\|?\s*:?-{2,}`)
var alsoSplitRe = regexp.MustCompile(`[、,，;；]`)

type tableRow struct {
	line  int
	cells []string
}

func splitTableCells(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return parts
}

func stripTicks(s string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(s), "`"))
}

func isNoneToken(s string) bool {
	t := strings.ToLower(stripTicks(s))
	return t == "" || t == "无" || t == "-" || t == "—" || t == "none"
}

func isLocalToken(s string) bool {
	t := strings.ToLower(stripTicks(s))
	return t == "本地" || t == "local"
}

func findStageTable(md string) (header []string, rows []tableRow, found bool) {
	lines := strings.Split(md, "\n")
	secStart := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "## "+StageHeading {
			secStart = i + 1
			break
		}
	}
	if secStart < 0 {
		return nil, nil, false
	}
	tableStart := -1
	for i := secStart; i < len(lines); i++ {
		if stageHeadingRe.MatchString(lines[i]) {
			break
		}
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			tableStart = i
			break
		}
	}
	if tableStart < 0 {
		return nil, nil, false
	}
	header = splitTableCells(lines[tableStart])
	for i := range header {
		header[i] = stripTicks(header[i])
	}
	for i := tableStart + 1; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(t, "|") {
			break
		}
		if stageSepRe.MatchString(t) {
			continue
		}
		rows = append(rows, tableRow{line: i + 1, cells: splitTableCells(t)})
	}
	return header, rows, true
}

func colIndex(header []string, names ...string) int {
	for i, h := range header {
		for _, n := range names {
			if h == n {
				return i
			}
		}
	}
	return -1
}

func cellAt(cells []string, idx int) string {
	if idx < 0 || idx >= len(cells) {
		return ""
	}
	return strings.TrimSpace(cells[idx])
}

func parseLinearExpr(raw string, closed bool) (PlatformExpr, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return PlatformExpr{}, fmt.Errorf("表达式为空")
	}
	parts := strings.Split(t, "+")
	if len(parts) > 2 {
		return PlatformExpr{}, fmt.Errorf("「%s」里只能有一个「+」（格式：<状态> + <label / 无 / 本地>）", raw)
	}
	state := stripTicks(parts[0])
	if state == "" {
		return PlatformExpr{}, fmt.Errorf("「%s」缺少状态名", raw)
	}
	label := ""
	local := false
	if len(parts) == 2 {
		rhs := strings.TrimSpace(parts[1])
		if rhs == "" {
			return PlatformExpr{}, fmt.Errorf("「%s」的「+」后面不能为空（没有 label 写「无」）", raw)
		}
		if isLocalToken(rhs) {
			if closed {
				return PlatformExpr{}, fmt.Errorf("关闭阶段不能使用「+ 本地」（「%s」）", raw)
			}
			local = true
		} else if !isNoneToken(rhs) {
			label = stripTicks(rhs)
		}
	}
	if closed {
		label = ""
	}
	return PlatformExpr{State: state, Label: label, Local: local}, nil
}

func parseGitHubExpr(raw string, closed bool) (PlatformExpr, error) {
	t := stripTicks(raw)
	if t == "" {
		return PlatformExpr{}, fmt.Errorf("表达式为空")
	}
	if strings.Contains(t, "+") {
		parts := strings.Split(t, "+")
		if len(parts) == 2 && isLocalToken(parts[1]) {
			return PlatformExpr{}, fmt.Errorf("GitHub 项目不支持「+ 本地」（「%s」）", raw)
		}
	}
	if closed {
		low := strings.ToLower(t)
		switch {
		case low == "completed" || strings.Contains(low, "completed"):
			return PlatformExpr{State: "completed"}, nil
		case low == "not_planned" || low == "not planned" || strings.Contains(low, "not_planned") || strings.Contains(low, "not planned"):
			return PlatformExpr{State: "not_planned"}, nil
		default:
			return PlatformExpr{}, fmt.Errorf("GitHub 关闭阶段「%s」只能是 completed 或 not_planned", raw)
		}
	}
	if isNoneToken(t) {
		return PlatformExpr{State: "open", Label: ""}, nil
	}
	if strings.Contains(t, "+") {
		parts := strings.Split(t, "+")
		if len(parts) != 2 {
			return PlatformExpr{}, fmt.Errorf("「%s」格式不对", raw)
		}
		rhs := strings.TrimSpace(parts[1])
		if isNoneToken(rhs) {
			return PlatformExpr{State: "open", Label: ""}, nil
		}
		return PlatformExpr{State: "open", Label: stripTicks(rhs)}, nil
	}
	return PlatformExpr{State: "open", Label: t}, nil
}

func parsePlatformExpr(platform, raw string, closed bool) (PlatformExpr, error) {
	if platform == "linear" {
		return parseLinearExpr(raw, closed)
	}
	return parseGitHubExpr(raw, closed)
}

// ParseStageMap parses and validates the stage mapping table in ISSUE_TRACKER.md.
// For GitHub projects without the new 「写成」 column, it returns DefaultGitHubStageMap.
// Legacy `triage：跳过` lines continue to be recognized.
func ParseStageMap(md string) (*StageMap, error) {
	platform := PlatformOf(md)
	legacySkip := skipRe.MatchString(md)

	header, rows, found := findStageTable(md)
	stageCol := colIndex(header, "阶段", "状态")
	writeCol := colIndex(header, "写成")
	alsoCol := colIndex(header, "也认作")
	legacyLinearCol := colIndex(header, "Linear 上")

	if !found || stageCol < 0 || (writeCol < 0 && !(platform == "linear" && legacyLinearCol >= 0)) {
		if platform == "github" {
			return DefaultGitHubStageMap(legacySkip), nil
		}
		return nil, fmt.Errorf("ISSUE_TRACKER.md 的「## %s」里没有阶段对照表（需要「阶段」「写成」列）", StageHeading)
	}

	isLegacyLinear := writeCol < 0 && platform == "linear" && legacyLinearCol >= 0
	if isLegacyLinear {
		writeCol = legacyLinearCol
	}

	rules := map[string]StageRule{}
	for _, row := range rows {
		stage := stripTicks(cellAt(row.cells, stageCol))
		if stage == "" {
			continue
		}
		if !contains(States, stage) {
			return nil, fmt.Errorf("第 %d 行：未知阶段「%s」（只能是 %s）", row.line, stage, strings.Join(States, " / "))
		}
		if prev, dup := rules[stage]; dup {
			return nil, fmt.Errorf("第 %d 行：阶段「%s」重复定义（已在第 %d 行定义）", row.line, stage, prev.Line)
		}

		writeRaw := cellAt(row.cells, writeCol)
		alsoRaw := cellAt(row.cells, alsoCol)
		closed := isClosedStage(stage)

		unused := stripTicks(writeRaw) == "不用" || (isLegacyLinear && (stripTicks(writeRaw) == "—" || stripTicks(writeRaw) == "-" || stripTicks(writeRaw) == "跳过"))
		if unused {
			if alsoRaw != "" && !isNoneToken(alsoRaw) {
				return nil, fmt.Errorf("第 %d 行：阶段「%s」标为「不用」，不能再写「也认作」", row.line, stage)
			}
			rules[stage] = StageRule{Stage: stage, Unused: true, Line: row.line}
			continue
		}

		var writeExpr PlatformExpr
		var alsoExprs []PlatformExpr
		if isLegacyLinear && alsoSplitRe.MatchString(writeRaw) {
			items := alsoSplitRe.Split(writeRaw, -1)
			for idx, item := range items {
				item = strings.TrimSpace(item)
				if item == "" {
					continue
				}
				ex, err := parsePlatformExpr(platform, item, closed)
				if err != nil {
					return nil, fmt.Errorf("第 %d 行（%s）：%v", row.line, stage, err)
				}
				if idx == 0 {
					writeExpr = ex
				} else {
					alsoExprs = append(alsoExprs, ex)
				}
			}
		} else {
			if alsoSplitRe.MatchString(writeRaw) {
				return nil, fmt.Errorf("第 %d 行（%s）：「写成」只能写一个组合，多个组合请放进「也认作」", row.line, stage)
			}
			ex, err := parsePlatformExpr(platform, writeRaw, closed)
			if err != nil {
				return nil, fmt.Errorf("第 %d 行（%s）：%v", row.line, stage, err)
			}
			writeExpr = ex
		}

		if alsoRaw != "" && !isNoneToken(alsoRaw) {
			for _, item := range alsoSplitRe.Split(alsoRaw, -1) {
				item = strings.TrimSpace(item)
				if item == "" || isNoneToken(item) {
					continue
				}
				ex, err := parsePlatformExpr(platform, item, closed)
				if err != nil {
					return nil, fmt.Errorf("第 %d 行（%s 的「也认作」）：%v", row.line, stage, err)
				}
				if ex.Local {
					return nil, fmt.Errorf("第 %d 行（%s 的「也认作」）：「也认作」不能写「+ 本地」，本地阶段只能在「写成」列声明", row.line, stage)
				}
				alsoExprs = append(alsoExprs, ex)
			}
		}

		rules[stage] = StageRule{
			Stage: stage,
			Write: writeExpr,
			Also:  alsoExprs,
			Line:  row.line,
		}
	}

	var missing []string
	for _, s := range States {
		if _, ok := rules[s]; !ok {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("阶段对照表缺少阶段：%s", strings.Join(missing, "、"))
	}

	if legacySkip {
		for _, s := range []string{"triage", "in-design"} {
			r := rules[s]
			r.Unused = true
			rules[s] = r
		}
	}

	sm := &StageMap{Platform: platform, Rules: rules}
	if err := sm.validate(); err != nil {
		return nil, err
	}
	sm.buildManagedLabels()
	return sm, nil
}

func normalizePlatformState(s string) string {
	t := strings.ToLower(strings.TrimSpace(s))
	if t == "not planned" {
		return "not_planned"
	}
	return t
}

func exprKey(closed bool, e PlatformExpr) string {
	if closed {
		return "closed:" + normalizePlatformState(e.State)
	}
	return "open:" + normalizePlatformState(e.State) + "|" + strings.ToLower(strings.TrimSpace(e.Label))
}

func (m *StageMap) validate() error {
	type owner struct {
		stage string
		line  int
		col   string
		expr  PlatformExpr
	}
	seen := map[string]owner{}
	closedStates := map[string]owner{}

	for _, s := range []string{"done", "canceled"} {
		r := m.Rules[s]
		if r.Unused {
			continue
		}
		entries := append([]struct {
			col  string
			expr PlatformExpr
		}{{"写成", r.Write}}, func() []struct {
			col  string
			expr PlatformExpr
		} {
			var out []struct {
				col  string
				expr PlatformExpr
			}
			for _, a := range r.Also {
				out = append(out, struct {
					col  string
					expr PlatformExpr
				}{"也认作", a})
			}
			return out
		}()...)
		for _, item := range entries {
			if item.expr.Local {
				return fmt.Errorf("阶段对照表无效：关闭阶段「%s」（第 %d 行，%s）不能使用「+ 本地」", s, r.Line, item.col)
			}
			k := exprKey(true, item.expr)
			if prev, ok := seen[k]; ok {
				return fmt.Errorf("阶段对照表冲突：「%s」（第 %d 行，%s）与「%s」（第 %d 行，%s）都匹配状态「%s」",
					prev.stage, prev.line, prev.col, s, r.Line, item.col, item.expr.State)
			}
			o := owner{stage: s, line: r.Line, col: item.col, expr: item.expr}
			seen[k] = o
			closedStates[normalizePlatformState(item.expr.State)] = o
		}
	}

	for _, s := range States {
		if isClosedStage(s) {
			continue
		}
		r := m.Rules[s]
		if r.Unused {
			continue
		}
		entries := []struct {
			col  string
			expr PlatformExpr
		}{{"写成", r.Write}}
		for _, a := range r.Also {
			entries = append(entries, struct {
				col  string
				expr PlatformExpr
			}{"也认作", a})
		}
		for _, item := range entries {
			if item.expr.Local {
				if m.Platform != "linear" {
					return fmt.Errorf("阶段对照表无效：GitHub 项目阶段「%s」（第 %d 行，%s）不支持「+ 本地」", s, r.Line, item.col)
				}
				if item.col == "也认作" {
					return fmt.Errorf("阶段对照表无效：「%s」（第 %d 行，也认作）不能写「+ 本地」", s, r.Line)
				}
			}
			if prev, clash := closedStates[normalizePlatformState(item.expr.State)]; clash {
				return fmt.Errorf("阶段对照表冲突：「%s」（第 %d 行，%s）使用了已关闭阶段「%s」（第 %d 行，%s）的状态「%s」（done / canceled 只看状态，忽略 label）",
					s, r.Line, item.col, prev.stage, prev.line, prev.col, item.expr.State)
			}
			if item.expr.Local {
				continue
			}
			k := exprKey(false, item.expr)
			if prev, ok := seen[k]; ok {
				return fmt.Errorf("阶段对照表冲突：「%s」（第 %d 行，%s）与「%s」（第 %d 行，%s）都匹配「%s」",
					prev.stage, prev.line, prev.col, s, r.Line, item.col, item.expr.String())
			}
			seen[k] = owner{stage: s, line: r.Line, col: item.col, expr: item.expr}
		}
	}
	return nil
}

func (m *StageMap) buildManagedLabels() {
	m.ManagedLabels = map[string]bool{}
	m.managedLower = map[string]bool{}
	for _, s := range States {
		if isClosedStage(s) {
			continue
		}
		r := m.Rules[s]
		if r.Unused {
			continue
		}
		if r.Write.Label != "" {
			m.ManagedLabels[r.Write.Label] = true
			m.managedLower[strings.ToLower(r.Write.Label)] = true
		}
		for _, a := range r.Also {
			if a.Label != "" {
				m.ManagedLabels[a.Label] = true
				m.managedLower[strings.ToLower(a.Label)] = true
			}
		}
	}
}

func (m *StageMap) isStageLabel(l string) bool {
	if m.Platform == "github" && strings.HasPrefix(l, Prefix) {
		return true
	}
	return m.managedLower[strings.ToLower(l)]
}

// IsLocalStage reports whether stage is an enabled local-tracked Linear stage (`<state> + 本地`).
func (m *StageMap) IsLocalStage(stage string) bool {
	if m == nil {
		return false
	}
	r, ok := m.Rules[stage]
	return ok && !r.Unused && !isClosedStage(stage) && r.Write.Local
}

// Match resolves an issue's platform state and labels into a workflow stage using the StageMap.
// Closed stages (done / canceled) match solely on platformState and ignore labels.
// When no rule matches, Stage is StageMismatch ("mismatch") and ActualState / ActualLabels preserve the raw values.
func (m *StageMap) Match(platformState string, labels []string) StageMatch {
	return m.MatchWithLocal(platformState, labels, "")
}

// MatchWithLocal resolves an issue's platform state, labels, and optional home-local stage override.
// Priority: closed stages -> platform managed stage labels -> local stage when anchored state matches -> regular open rules.
func (m *StageMap) MatchWithLocal(platformState string, labels []string, localStage string) StageMatch {
	copied := make([]string, len(labels))
	copy(copied, labels)
	res := StageMatch{
		Stage:        StageMismatch,
		ActualState:  platformState,
		ActualLabels: copied,
	}

	normState := normalizePlatformState(platformState)
	for _, s := range []string{"done", "canceled"} {
		r := m.Rules[s]
		if r.Unused {
			continue
		}
		if normalizePlatformState(r.Write.State) == normState {
			res.Stage = s
			return res
		}
		for _, a := range r.Also {
			if normalizePlatformState(a.State) == normState {
				res.Stage = s
				return res
			}
		}
	}

	var stageLabels []string
	for _, l := range labels {
		if m.isStageLabel(l) {
			stageLabels = append(stageLabels, l)
		}
	}
	if len(stageLabels) > 1 {
		return res
	}
	lbl := ""
	if len(stageLabels) == 1 {
		lbl = stageLabels[0]
	} else if ls := strings.TrimSpace(localStage); ls != "" {
		if m.IsLocalStage(ls) && normalizePlatformState(m.Rules[ls].Write.State) == normState {
			res.Stage = ls
			return res
		}
	}
	wantKey := exprKey(false, PlatformExpr{State: platformState, Label: lbl})
	for _, s := range States {
		if isClosedStage(s) {
			continue
		}
		r := m.Rules[s]
		if r.Unused {
			continue
		}
		if !r.Write.Local && exprKey(false, r.Write) == wantKey {
			res.Stage = s
			return res
		}
		for _, a := range r.Also {
			if !a.Local && exprKey(false, a) == wantKey {
				res.Stage = s
				return res
			}
		}
	}
	return res
}

// MatchGitHub matches a GitHub issue's labels, open flag, and close reason against the StageMap.
func (m *StageMap) MatchGitHub(labels []string, open bool, reason string) StageMatch {
	state := "open"
	if !open {
		if normalizePlatformState(reason) == "not_planned" {
			state = "not_planned"
		} else {
			state = "completed"
		}
	}
	return m.Match(state, labels)
}

// PlanWrite builds the atomic write plan to transition an issue carrying currentLabels into targetStage.
func (m *StageMap) PlanWrite(targetStage string, currentLabels []string) (WritePlan, error) {
	if !contains(States, targetStage) {
		return WritePlan{}, fmt.Errorf("「%s」不是 issue 的阶段（%s）", targetStage, strings.Join(States, " / "))
	}
	r, ok := m.Rules[targetStage]
	if !ok || r.Unused {
		return WritePlan{}, fmt.Errorf("项目对照表把阶段「%s」标为不用", targetStage)
	}
	closed := isClosedStage(targetStage)
	targetLabel := ""
	if !closed {
		targetLabel = r.Write.Label
	}

	var finalLabels []string
	var removeLabels []string
	for _, l := range currentLabels {
		if m.isStageLabel(l) {
			if targetLabel == "" || !strings.EqualFold(l, targetLabel) {
				removeLabels = append(removeLabels, l)
			}
			continue
		}
		finalLabels = append(finalLabels, l)
	}
	if targetLabel != "" {
		finalLabels = append(finalLabels, targetLabel)
	}
	return WritePlan{
		Stage:        targetStage,
		State:        r.Write.State,
		Close:        closed,
		Local:        r.Write.Local,
		Label:        targetLabel,
		RemoveLabels: removeLabels,
		FinalLabels:  finalLabels,
	}, nil
}
