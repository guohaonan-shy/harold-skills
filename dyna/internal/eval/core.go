package eval

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// DefaultCoreBudget is the default spend cap in USD for one `--core` run.
	DefaultCoreBudget = 150.0
	// CoreSideCostMedian and CoreSideCostP90 are what one side of one run cost on this machine (80 single-side
	// replays): the median and the 90th percentile, used for the estimate printed before a `--core` run.
	CoreSideCostMedian = 0.85
	CoreSideCostP90    = 1.98
)

// EstimateCoreCostUsd is the estimate for nCases cases, each run `runs` times on both sides (judge not counted).
func EstimateCoreCostUsd(nCases, runs int) CostRange {
	sessions := float64(nCases * 2 * runs)
	return CostRange{Low: round2(sessions * CoreSideCostMedian), High: round2(sessions * CoreSideCostP90)}
}

// RemovedRule is one guard taken out of the plugin for the "without" side, with the start of its text.
type RemovedRule struct {
	Path    string `json:"path"`
	Section string `json:"section,omitempty"`
	Excerpt string `json:"excerpt"`
}

// Label is how a removed rule reads in a table: the path, with the section after a §.
func (r RemovedRule) Label() string {
	if r.Section != "" {
		return r.Path + " § " + r.Section
	}
	return r.Path
}

var spaceRunRe = regexp.MustCompile(`\s+`)

// ruleExcerpt is the first 60 characters of a rule's text, its heading line dropped and whitespace collapsed.
func ruleExcerpt(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && atxHeadingRe.MatchString(lines[0]) {
		lines = lines[1:]
	}
	flat := strings.TrimSpace(spaceRunRe.ReplaceAllString(strings.Join(lines, " "), " "))
	if utf8.RuneCountInString(flat) > 60 {
		return string([]rune(flat)[:60]) + "…"
	}
	return flat
}

// GuardProblems lists what is wrong with a core case's guards against the plugin at pluginDir: no guards at all, a
// path that is not in the plugin, or a section the file does not have. Empty means every guard can be taken out.
func GuardProblems(pluginDir string, c Case) []string {
	if len(c.Guards) == 0 {
		return []string{"core: true 的用例要写 guards（这个用例守的规则：插件内文件路径，可带小节标题），换代对照要靠它知道「不带」那边去掉什么"}
	}
	relDir := PluginRelDirOf(pluginDir)
	var out []string
	for i, g := range c.Guards {
		norm, err := NormalizeAblationTarget(g.Path, relDir)
		if err != nil {
			out = append(out, fmt.Sprintf("guards 第 %d 条 %s：%v", i+1, g.Path, err))
			continue
		}
		full := filepath.Join(pluginDir, filepath.FromSlash(norm))
		st, err := os.Stat(full)
		if err != nil {
			out = append(out, fmt.Sprintf("guards 第 %d 条 %s 在插件里不存在", i+1, norm))
			continue
		}
		if g.Section == "" {
			continue
		}
		if st.IsDir() {
			out = append(out, fmt.Sprintf("guards 第 %d 条 %s 是目录，不能带 section", i+1, norm))
			continue
		}
		b, err := os.ReadFile(full)
		if err != nil {
			out = append(out, fmt.Sprintf("guards 第 %d 条 %s 读不了：%v", i+1, norm, err))
			continue
		}
		if r, err := RemoveMarkdownSection(string(b), g.Section); err != nil || !r.Removed {
			out = append(out, fmt.Sprintf("guards 第 %d 条 %s 里没有小节「%s」", i+1, norm, g.Section))
		}
	}
	return out
}

// GuardsRemovedPlugin is a copy of the plugin with every guard of one case taken out.
type GuardsRemovedPlugin struct {
	Dir          string
	TargetFiles  []string
	Removed      []RemovedRule
	RemovedBytes int64
}

// PrepareGuardsRemovedPlugin copies baseline to dest and takes out every guard (a file, a directory, or one Markdown
// section of a file). Never touches baseline. Run GuardProblems first: a guard that cannot be taken out is an error.
func PrepareGuardsRemovedPlugin(baseline string, guards []Guard, dest string) (GuardsRemovedPlugin, error) {
	if len(guards) == 0 {
		return GuardsRemovedPlugin{}, fmt.Errorf("没有要去掉的规则（guards 为空）")
	}
	relDir := PluginRelDirOf(baseline)
	if err := os.RemoveAll(dest); err != nil {
		return GuardsRemovedPlugin{}, err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return GuardsRemovedPlugin{}, err
	}
	if err := CopyDir(baseline, dest); err != nil {
		return GuardsRemovedPlugin{}, err
	}
	out := GuardsRemovedPlugin{Dir: dest}
	for _, g := range guards {
		norm, err := NormalizeAblationTarget(g.Path, relDir)
		if err != nil {
			return GuardsRemovedPlugin{}, err
		}
		target := filepath.Join(dest, filepath.FromSlash(norm))
		st, err := os.Stat(target)
		if err != nil {
			return GuardsRemovedPlugin{}, fmt.Errorf("要去掉的规则不存在：%s", norm)
		}
		switch {
		case st.IsDir():
			files := allFilesUnder(target)
			for _, f := range files {
				out.TargetFiles = append(out.TargetFiles, norm+"/"+f)
				if fst, err := os.Stat(filepath.Join(target, filepath.FromSlash(f))); err == nil {
					out.RemovedBytes += fst.Size()
				}
			}
			if err := os.RemoveAll(target); err != nil {
				return GuardsRemovedPlugin{}, err
			}
			out.Removed = append(out.Removed, RemovedRule{Path: norm, Excerpt: fmt.Sprintf("（目录，%d 个文件）", len(files))})
		case g.Section != "":
			b, err := os.ReadFile(target)
			if err != nil {
				return GuardsRemovedPlugin{}, err
			}
			r, err := RemoveMarkdownSection(string(b), g.Section)
			if err != nil {
				return GuardsRemovedPlugin{}, err
			}
			if !r.Removed {
				return GuardsRemovedPlugin{}, fmt.Errorf("在 %s 中找不到标题为「%s」的 Markdown 章节", norm, g.Section)
			}
			if err := os.WriteFile(target, []byte(r.Content), st.Mode().Perm()); err != nil {
				return GuardsRemovedPlugin{}, err
			}
			out.TargetFiles = append(out.TargetFiles, norm)
			out.RemovedBytes += int64(len(b) - len(r.Content))
			out.Removed = append(out.Removed, RemovedRule{Path: norm, Section: g.Section, Excerpt: ruleExcerpt(r.Text)})
		default:
			b, err := os.ReadFile(target)
			if err != nil {
				return GuardsRemovedPlugin{}, err
			}
			if err := os.Remove(target); err != nil {
				return GuardsRemovedPlugin{}, err
			}
			out.TargetFiles = append(out.TargetFiles, norm)
			out.RemovedBytes += int64(len(b))
			out.Removed = append(out.Removed, RemovedRule{Path: norm, Excerpt: ruleExcerpt(string(b))})
		}
	}
	out.TargetFiles = uniqueStrings(out.TargetFiles)
	return out, nil
}

// EvolveRunCase is one case of a recorded model-upgrade run: yes counts on both sides and its kind.
type EvolveRunCase struct {
	Case    string            `json:"case"`
	With    AblationSideCount `json:"with,omitzero"`
	Without AblationSideCount `json:"without,omitzero"`
	Kind    string            `json:"kind"` // an AblationKind, or KindNoResult with no counts
	Confirm string            `json:"confirm,omitempty"`
}

// EvolveRun is one line of ~/.idea-loop/evolve/runs.jsonl: aggregate counts only, never conversation content.
type EvolveRun struct {
	Date          string          `json:"date"`
	Model         string          `json:"model"`
	PluginVersion string          `json:"pluginVersion"`
	Cases         []EvolveRunCase `json:"cases"`
}

// EvolveRunsPath is where model-upgrade runs are recorded, under the user's home.
func EvolveRunsPath(userHome string) string {
	return filepath.Join(userHome, ".idea-loop", "evolve", "runs.jsonl")
}

// ReadLastEvolveRun returns the last recorded run, or nil when nothing has been recorded.
func ReadLastEvolveRun(path string) (*EvolveRun, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var last *EvolveRun
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r EvolveRun
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("%s 第 %d 行不是合法的记录：%v", path, n, err)
		}
		last = &r
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return last, nil
}

// AppendEvolveRun appends one run as a line of path, creating its directory.
func AppendEvolveRun(path string, r EvolveRun) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// FormatLastEvolveRun is what `--last-run` prints.
func FormatLastEvolveRun(r *EvolveRun) string {
	if r == nil {
		return "还没跑过换代对照（~/.idea-loop/evolve/runs.jsonl 没有记录）"
	}
	return fmt.Sprintf("上次换代对照：%s，模型 %s，插件 %s，%d 个用例", r.Date, r.Model, r.PluginVersion, len(r.Cases))
}

// PluginVersionOf reads the version from the plugin's .claude-plugin/plugin.json, or "" when it cannot.
func PluginVersionOf(pluginDir string) string {
	b, err := os.ReadFile(filepath.Join(pluginDir, ".claude-plugin", "plugin.json"))
	if err != nil {
		return ""
	}
	var m struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	return m.Version
}

// Regression confirmation outcomes, after rerunning "with" once on the model of the previous run.
const (
	ConfirmConfirmed   = "退化，已确认"
	ConfirmOldModelNo  = "旧模型也做不到"
	ConfirmUnconfirmed = "未确认"
)

// KindNoResult is the kind recorded for a core case that a session with no result cut short.
const KindNoResult = "no-result"

// CoreNoResultCase is a core case skipped because one session of it had no result: which run, which side.
type CoreNoResultCase struct {
	Case    string `json:"case"`
	Run     int    `json:"run"`
	Side    string `json:"side"` // 带 | 不带 | 判官
	Message string `json:"message"`
}

// CoreCaseResult is one case of a `--core` run.
type CoreCaseResult struct {
	AblationCaseVerdict
	Guards        []RemovedRule       `json:"guards"`
	ReadAudit     AggregatedReadAudit `json:"readAudit"`
	Confirm       string              `json:"confirm,omitempty"`
	ConfirmModel  string              `json:"confirmModel,omitempty"`
	ConfirmReason string              `json:"confirmReason,omitempty"`
	Cost          float64             `json:"cost"`
}

// CoreResult is the JSON contract written to `<runDir>/core-result.json`.
type CoreResult struct {
	Mode          string             `json:"mode"`
	RunID         string             `json:"runId"`
	RunDir        string             `json:"runDir"`
	Model         string             `json:"model"`
	PluginVersion string             `json:"pluginVersion"`
	PreviousModel string             `json:"previousModel,omitempty"`
	RunsPerCase   int                `json:"runsPerCase"`
	Budget        float64            `json:"budget"`
	Cases         []CoreCaseResult   `json:"cases"`
	NotRun        []string           `json:"notRun"`
	NoResult      []CoreNoResultCase `json:"noResult,omitempty"`
	Cost          float64            `json:"cost"`
}

func cell(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}

// FormatCoreReport renders the two tables a model-upgrade run hands back (internalized and regressions), then the
// rest, then the cases the budget cut off.
func FormatCoreReport(res CoreResult) string {
	var internalized, regressions, rest []CoreCaseResult
	for _, c := range res.Cases {
		switch c.Kind {
		case "internalized":
			internalized = append(internalized, c)
		case "regression":
			regressions = append(regressions, c)
		default:
			rest = append(rest, c)
		}
	}
	count := func(s AblationSideCount) string { return fmt.Sprintf("%d/%d", s.Yes, s.Valid) }
	lines := []string{
		"# 换代对照报告",
		"",
		fmt.Sprintf("- **模型**：%s · **插件**：%s · 每例「带」「不带」各 %d 次", res.Model, res.PluginVersion, res.RunsPerCase),
		"",
		"## 已内化、可删",
		"",
	}
	if len(internalized) == 0 {
		lines = append(lines, "无")
	} else {
		lines = append(lines, "| 用例 | 被去掉的规则 | 原文开头 | 带 | 不带 |", "|---|---|---|---:|---:|")
		for _, c := range internalized {
			for i, g := range c.Guards {
				name, with, without := "", "", ""
				if i == 0 {
					name, with, without = "`"+c.Case+"`", count(c.Baseline), count(c.Ablated)
				}
				lines = append(lines, fmt.Sprintf("| %s | `%s` | %s | %s | %s |", name, cell(g.Label()), cell(g.Excerpt), with, without))
			}
		}
	}
	lines = append(lines, "", "## 退化", "")
	if len(regressions) == 0 {
		lines = append(lines, "无")
	} else {
		lines = append(lines, "| 用例 | 带 | 确认 |", "|---|---:|---|")
		for _, c := range regressions {
			confirm := c.Confirm
			if c.ConfirmReason != "" {
				confirm += "（" + c.ConfirmReason + "）"
			}
			lines = append(lines, fmt.Sprintf("| `%s` | %s | %s |", c.Case, count(c.Baseline), cell(confirm)))
		}
	}
	lines = append(lines, "", "## 其余", "")
	if len(rest) == 0 {
		lines = append(lines, "无")
	} else {
		lines = append(lines, "| 用例 | 归类 | 带 | 不带 |", "|---|---|---:|---:|")
		for _, c := range rest {
			lines = append(lines, fmt.Sprintf("| `%s` | %s | %s | %s |", c.Case, c.Label, count(c.Baseline), count(c.Ablated)))
		}
	}
	var zero []string
	for _, c := range res.Cases {
		if c.ReadAudit.TotalRuns > 0 && len(c.ReadAudit.ZeroReadFiles) > 0 {
			zero = append(zero, fmt.Sprintf("`%s`：%s", c.Case, strings.Join(c.ReadAudit.ZeroReadFiles, "、")))
		}
	}
	if len(zero) > 0 {
		lines = append(lines, "", "「带」那边一次都没读过的规则文件（死文档信号）："+strings.Join(zero, "；"))
	}
	if len(res.NotRun) > 0 {
		lines = append(lines, "", fmt.Sprintf("没跑（超预算，上限 %s）：%s", formatUSDVal(res.Budget), strings.Join(res.NotRun, "、")))
	}
	if len(res.NoResult) > 0 {
		var items []string
		for _, n := range res.NoResult {
			items = append(items, fmt.Sprintf("%s（第 %d 次「%s」：%s）", n.Case, n.Run, n.Side, n.Message))
		}
		lines = append(lines, "", "没跑成（会话无产出）："+strings.Join(items, "；"))
	}
	lines = append(lines, "", fmt.Sprintf("- **总花费**：%s（上限 %s）", formatUSDVal(res.Cost), formatUSDVal(res.Budget)))
	if res.RunDir != "" {
		lines = append(lines, fmt.Sprintf("- **运行目录**：`%s`", res.RunDir))
	}
	return strings.Join(lines, "\n") + "\n"
}
