package trace

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/bypass"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/gitrun"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/semver"
)

// `health` is the weekly health check of the machine: one scan of the longer window (references) with the shorter
// window (everything else) cut out of it by the time each log last changed, the fixed alert lines below, and the
// rows of the 健康度 section of dreaming's proposal table. It reads only; --write adds or replaces today's line of
// the snapshot file, which holds numbers and names, never a session's text.

// The alert lines, set from this machine's logs of 2026-11-30 ~ 2026-12-14 (1,939 sessions, 534 of them loaded
// idea-loop; the two registered development projects at n=88 and n=119). Their baselines are in the comments.
const (
	// dyna: a command called at least this often in the window, failing at least this share of the time (normal
	// commands fail rarely once the test runs are filtered out).
	dynaMinCalls  = 10
	dynaErrorRate = 0.20
	// bypass: one row of the detour table at least this often (14 days: git merge 1024, git push 705, gh issue view 669).
	bypassMinCount = 20
	// trends: only a registered project with at least this many sessions in the window.
	trendMinSessions = 10
	// north-star correction rounds per issue, median (no baseline yet; judged only when GitHub is read).
	correctionMax = 5
	// the model's working time per session, median (baseline 44.1m / 51.1m, ~1.5x).
	agentMSMax = 75 * 60 * 1000
	// cost per session with its subagents, median (baseline $7.56 / $8.04, ~1.5x).
	costMax = 12.0
	// sessions with at least one compaction, share (baseline 8.0% / 18.5%).
	compactionShareMax = 0.30
	// a session's tool errors over its tool calls, median (baseline 1.1% / 1.1%).
	toolErrorRateMax = 0.05
)

// checkCommands report a check's or a status's result through a non-zero exit; their failures are not dyna's.
var checkCommands = map[string]bool{
	"spec skill-lint": true, "dreaming table submit": true, "pr checks": true, "spec check": true, "home memory check": true,
}

var expectedExitCodes = map[string]map[int]bool{
	"eval replay":          {1: true, 3: true, 4: true},
	"eval route":           {1: true},
	"eval ablate":          {4: true},
	"pr body set":          {2: true},
	"pr candidates submit": {2: true},
}

// The metric names of a trend alert.
const (
	MetricCorrection      = "correction_rounds"
	MetricAgentMS         = "agent_ms"
	MetricCost            = "cost_usd"
	MetricCompactionShare = "compaction_share"
	MetricToolErrorRate   = "tool_error_rate"
)

// The dispositions of the 健康度 section (internal/dreaming holds the closed set).
const (
	dispositionIssue    = "开 issue：健康度"
	dispositionAblation = "提名消融"
	dispositionEvolve   = "提醒换代"
	dispositionRecord   = "仅记录"
)

// HealthProject is a registered project's numbers over its sessions in the window that loaded idea-loop.
type HealthProject struct {
	Project         string `json:"project"`
	N               int    `json:"n"`
	AgentMS         Stat   `json:"agent_ms"`
	CostUSD         Stat   `json:"cost_usd"`
	CompactionShare Rate   `json:"compaction_share"`
	// ToolErrorRate is the median of each session's tool errors over its tool calls (sessions with a tool call).
	ToolErrorRate Stat `json:"tool_error_rate"`
	// CorrectionRounds is the median over the project's issues of each issue's correction rounds; null when GitHub
	// was not read or no session has an intervention.
	CorrectionRounds *Stat `json:"correction_rounds"`
}

// ZeroReadRef is a reference file nobody read in the longer window. FirstAdded is when the plugin's clone first
// had it; null when that is unknown (no clone, or the file has no history there), and then it was not left out.
type ZeroReadRef struct {
	Path       string  `json:"path"`
	Skill      string  `json:"skill"`
	FirstAdded *string `json:"first_added"`
}

type DynaAlert struct {
	Command string  `json:"command"`
	Calls   int     `json:"calls"`
	Errors  int     `json:"errors"`
	Rate    float64 `json:"rate"`
}

type BypassAlert struct {
	Key            string   `json:"key"`
	Count          int      `json:"count"`
	Sessions       int      `json:"sessions"`
	PluginVersions []string `json:"plugin_versions"`
	Dyna           []string `json:"dyna"`
}

func (a BypassAlert) sourceSuffix() string {
	var parts []string
	if a.Sessions > 0 {
		parts = append(parts, fmt.Sprintf("%d 个会话", a.Sessions))
	}
	switch len(a.PluginVersions) {
	case 0:
	case 1:
		parts = append(parts, a.PluginVersions[0])
	default:
		parts = append(parts, a.PluginVersions[0]+" ~ "+a.PluginVersions[len(a.PluginVersions)-1])
	}
	if len(parts) == 0 {
		return ""
	}
	return "（" + strings.Join(parts, "，") + "）"
}

type TrendAlert struct {
	Project   string  `json:"project"`
	Metric    string  `json:"metric"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	N         int     `json:"n"`
}

// EvolveReminder compares the main model of the window with the model of the last line of
// ~/.idea-loop/evolve/runs.jsonl.
type EvolveReminder struct {
	Model     string  `json:"model"`
	LastModel *string `json:"last_model"`
	LastDate  *string `json:"last_date"`
	Needed    bool    `json:"needed"`
}

// Health is what `health --json` prints.
type Health struct {
	Date           string          `json:"date"`
	Window7d       Window          `json:"window_7d"`
	Window30d      Window          `json:"window_30d"`
	Projects       []HealthProject `json:"projects"`
	ZeroReadRefs   []ZeroReadRef   `json:"zero_read_refs"`
	DynaAlerts     []DynaAlert     `json:"dyna_alerts"`
	BypassAlerts   []BypassAlert   `json:"bypass_alerts"`
	TrendAlerts    []TrendAlert    `json:"trend_alerts"`
	EvolveReminder EvolveReminder  `json:"evolve_reminder"`
	ProposalRows   []string        `json:"proposal_rows"`
	ShouldPush     bool            `json:"should_push"`

	// Not in the JSON: what the terminal summary says about the run.
	sessions7d    int
	cacheVersion  string
	noClone       bool
	github        githubNotes
	refsAvailable int
}

type HealthOptions struct {
	Since     string // the window of everything but the references (default 7d)
	RefsSince string // the window of the references (default 30d)
	NoGitHub  bool
}

const defaultRefsSince = "30d"

// RunHealth is the health check.
func RunHealth(opts HealthOptions, d Deps) (Health, error) {
	d = d.scan()
	now := d.Now()
	since, err := ParseSince(orDefault(opts.Since, defaultSince), now)
	if err != nil {
		return Health{}, err
	}
	refsSince, err := ParseSince(orDefault(opts.RefsSince, defaultRefsSince), now)
	if err != nil {
		return Health{}, nexterr.Plain("--refs-since%s", strings.TrimPrefix(err.Error(), "--since"))
	}
	scanSince := orDefault(opts.RefsSince, defaultRefsSince)
	if since.Before(refsSince) {
		scanSince = orDefault(opts.Since, defaultSince)
	}
	res, err := Scan(ScanOptions{Since: scanSince, NoGitHub: true}, d)
	if err != nil {
		return Health{}, err
	}

	h := Health{
		Date:         now.Format("2006-01-02"),
		Window7d:     Window{Since: since.Format(time.RFC3339), Until: now.Format(time.RFC3339)},
		Window30d:    Window{Since: refsSince.Format(time.RFC3339), Until: now.Format(time.RFC3339)},
		Projects:     []HealthProject{},
		ZeroReadRefs: []ZeroReadRef{},
		DynaAlerts:   []DynaAlert{},
		BypassAlerts: []BypassAlert{},
		TrendAlerts:  []TrendAlert{},
		ProposalRows: []string{},
		cacheVersion: res.cacheVersion,
	}
	var week, refWindow []ScanSession
	for _, s := range res.Sessions {
		if !s.mod.Before(since) {
			week = append(week, s)
		}
		if !s.mod.Before(refsSince) {
			refWindow = append(refWindow, s)
		}
	}
	h.sessions7d = len(week)
	if opts.NoGitHub {
		h.github.skipped = true
	} else {
		h.github = attachGitHub(week, d)
	}

	rows := home.Projects(d.Env)
	h.Projects, h.TrendAlerts = projectHealth(week, rows, !opts.NoGitHub, since)
	h.DynaAlerts = dynaAlerts(week, since)
	h.BypassAlerts = bypassAlerts(week, since)
	h.refsAvailable = len(res.References)
	h.ZeroReadRefs, h.noClone = zeroReadRefs(zeroReads(res.References, refWindow), pluginClone(rows), refsSince)
	h.EvolveReminder = evolveReminder(week, home.UserHome(d.Env))
	h.ProposalRows = proposalRows(h)
	h.ShouldPush = h.EvolveReminder.Needed || len(h.TrendAlerts) > 0
	return h, nil
}

// projectHealth is the numbers of each registered project over its sessions that started in the window (falling back
// to file mtime when a log has no timestamps) and loaded idea-loop, and the lines they cross; a project with fewer
// than trendMinSessions sessions is listed but never flagged.
func projectHealth(week []ScanSession, rows []home.ProjectRow, github bool, since time.Time) ([]HealthProject, []TrendAlert) {
	by := map[string][]ScanSession{}
	for _, s := range week {
		if s.PluginVersion == nil {
			continue
		}
		if !s.started.IsZero() && s.started.Before(since) {
			continue
		}
		if row := matchProject(rows, s.Project); row != nil {
			by[row.Name] = append(by[row.Name], s)
		}
	}
	names := make([]string, 0, len(by))
	for n := range by {
		names = append(names, n)
	}
	sort.Strings(names)
	projects, alerts := []HealthProject{}, []TrendAlert{}
	for _, name := range names {
		ss := by[name]
		m := metricsOf(ss)
		var rates []float64
		perIssue := map[int]float64{}
		for _, s := range ss {
			if calls := sumCounts(s.ToolCalls); calls > 0 {
				rates = append(rates, float64(sumCounts(s.ToolErrors))/float64(calls))
			}
			if s.Intervention != nil && s.Issue != nil {
				perIssue[*s.Issue] += float64(s.Intervention.Correction)
			}
		}
		p := HealthProject{Project: name, N: len(ss), AgentMS: m.AgentMS, CostUSD: m.CostUSD, CompactionShare: m.CompactionShare, ToolErrorRate: median(rates)}
		if github && len(perIssue) > 0 {
			var xs []float64
			for _, v := range perIssue {
				xs = append(xs, v)
			}
			st := median(xs)
			p.CorrectionRounds = &st
		}
		projects = append(projects, p)
		if p.N < trendMinSessions {
			continue
		}
		over := func(metric string, v *float64, line float64) {
			if v != nil && *v > line {
				alerts = append(alerts, TrendAlert{Project: name, Metric: metric, Value: *v, Threshold: line, N: p.N})
			}
		}
		if p.CorrectionRounds != nil {
			over(MetricCorrection, p.CorrectionRounds.Median, correctionMax)
		}
		over(MetricAgentMS, p.AgentMS.Median, agentMSMax)
		over(MetricCost, p.CostUSD.Median, costMax)
		over(MetricCompactionShare, p.CompactionShare.Value, compactionShareMax)
		over(MetricToolErrorRate, p.ToolErrorRate.Median, toolErrorRateMax)
	}
	return projects, alerts
}

// dynaAlerts counts, of a call-log session, only the calls made since `since` (a session active in the week may have
// called long before it); a session read off its transcript has no time per call and counts whole.
func dynaAlerts(week []ScanSession, since time.Time) []DynaAlert {
	total := map[string]*DynaAlert{}
	add := func(cmd string, calls, errors int) {
		if total[cmd] == nil {
			total[cmd] = &DynaAlert{Command: cmd}
		}
		total[cmd].Calls += calls
		total[cmd].Errors += errors
	}
	for _, s := range week {
		if s.Dyna.Source == "call_log" {
			for _, c := range s.Dyna.log {
				if !c.at.Before(since) {
					failed := 0
					if c.exit != 0 && !expectedExitCodes[c.command][c.exit] {
						failed = 1
					}
					add(c.command, 1, failed)
				}
			}
			continue
		}
		for cmd, n := range s.Dyna.Calls {
			add(cmd, n, 0)
		}
		for cmd, n := range s.Dyna.Errors {
			add(cmd, 0, n)
		}
	}
	out := []DynaAlert{}
	for cmd, a := range total {
		if checkCommands[cmd] || a.Calls < dynaMinCalls {
			continue
		}
		a.Rate = float64(a.Errors) / float64(a.Calls)
		if a.Rate >= dynaErrorRate {
			out = append(out, *a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rate != out[j].Rate {
			return out[i].Rate > out[j].Rate
		}
		return out[i].Command < out[j].Command
	})
	return out
}

func sortVersions(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ra, ea := semver.ParseRelease(a)
		rb, eb := semver.ParseRelease(b)
		switch {
		case ea == nil && eb == nil:
			if c := ra.Compare(rb); c != 0 {
				return c < 0
			}
			return a < b
		case ea == nil:
			return true
		case eb == nil:
			return false
		default:
			return a < b
		}
	})
	return out
}

func bypassAlerts(week []ScanSession, since time.Time) []BypassAlert {
	type agg struct {
		count    int
		sessions int
		seenID   map[string]bool
		versions map[string]bool
	}
	byKey := map[string]*agg{}
	for _, s := range week {
		hits := map[string]int{}
		if len(s.bypassLog) > 0 {
			for _, h := range s.bypassLog {
				if h.at.IsZero() || !h.at.Before(since) {
					hits[h.key]++
				}
			}
		} else {
			for key, n := range s.Bypass {
				if n > 0 {
					hits[key] += n
				}
			}
		}
		for key, n := range hits {
			a := byKey[key]
			if a == nil {
				a = &agg{seenID: map[string]bool{}, versions: map[string]bool{}}
				byKey[key] = a
			}
			a.count += n
			if s.SessionID != "" {
				if !a.seenID[s.SessionID] {
					a.seenID[s.SessionID] = true
					a.sessions++
				}
			} else {
				a.sessions++
			}
			if s.PluginVersion != nil {
				if v := strings.TrimSpace(*s.PluginVersion); v != "" {
					a.versions[v] = true
				}
			}
		}
	}
	out := []BypassAlert{}
	for _, row := range bypass.Table {
		if a := byKey[row.Key]; a != nil && a.count >= bypassMinCount {
			out = append(out, BypassAlert{
				Key:            row.Key,
				Count:          a.count,
				Sessions:       a.sessions,
				PluginVersions: sortVersions(a.versions),
				Dyna:           row.Dyna,
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

// pluginClone is the clone directory of the registered project that holds the idea-loop plugin's source; "" when
// no registered clone does.
func pluginClone(rows []home.ProjectRow) string {
	for _, r := range rows {
		if r.CloneDir == "" {
			continue
		}
		if st, err := os.Stat(filepath.Join(r.CloneDir, "idea-loop", "skills")); err == nil && st.IsDir() {
			return r.CloneDir
		}
	}
	return ""
}

// zeroReadRefs is the references with no read, less those the clone first had after the window began (they had
// less than the window to be read). noClone says there was no clone to ask, so none was left out.
func zeroReadRefs(refs []Reference, clone string, since time.Time) ([]ZeroReadRef, bool) {
	out := []ZeroReadRef{}
	for _, r := range refs {
		if r.Reads > 0 {
			continue
		}
		z := ZeroReadRef{Path: r.Path, Skill: r.Skill}
		if clone != "" {
			added, err := gitrun.Run(clone, "log", "--diff-filter=A", "--follow", "--format=%aI", "-1", "--", "idea-loop/"+r.Path)
			if t, perr := time.Parse(time.RFC3339, strings.TrimSpace(added)); err == nil && perr == nil {
				if t.After(since) {
					continue
				}
				stamp := t.Format(time.RFC3339)
				z.FirstAdded = &stamp
			}
		}
		out = append(out, z)
	}
	return out, clone == ""
}

// mainModel is the model most of the window's idea-loop sessions ran on (ties go to the first by name); "" when
// none loaded idea-loop.
func mainModel(week []ScanSession) string {
	count := map[string]int{}
	for _, s := range week {
		if s.PluginVersion != nil && s.Model != "" {
			count[s.Model]++
		}
	}
	best := ""
	for m, n := range count {
		if best == "" || n > count[best] || (n == count[best] && m < best) {
			best = m
		}
	}
	return best
}

// lastEvolveRun is the date and model of the last line of runs.jsonl that reads; nil when there is none.
func lastEvolveRun(path string) *struct{ Date, Model string } {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var last *struct{ Date, Model string }
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		var r struct {
			Date  string `json:"date"`
			Model string `json:"model"`
		}
		if json.Unmarshal(sc.Bytes(), &r) == nil && r.Model != "" {
			last = &struct{ Date, Model string }{r.Date, r.Model}
		}
	}
	return last
}

func evolveReminder(week []ScanSession, userHome string) EvolveReminder {
	r := EvolveReminder{Model: mainModel(week)}
	last := lastEvolveRun(filepath.Join(userHome, ".idea-loop", "evolve", "runs.jsonl"))
	if last != nil {
		r.LastModel, r.LastDate = &last.Model, &last.Date
	}
	r.Needed = r.Model != "" && (last == nil || last.Model != r.Model)
	return r
}

// cell makes text one cell of a pipe table.
func cell(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.ReplaceAll(s, "|", `\|`)
}

func tableRow(cells ...string) string {
	for i, c := range cells {
		cells[i] = cell(c)
	}
	return "| " + strings.Join(cells, " | ") + " |"
}

func pct(x float64) string { return fmt.Sprintf("%.0f%%", x*100) }

// trendText is a trend metric's name, and a value of it as the summary and the proposal rows write it.
func trendText(metric string, v float64) (name, value string) {
	switch metric {
	case MetricCorrection:
		return "纠正轮（单 issue 中位数）", fmt.Sprintf("%.0f 轮", v)
	case MetricAgentMS:
		return "AI 干活时间（中位数）", clock(v)
	case MetricCost:
		return "单会话费用（中位数）", fmt.Sprintf("$%.2f", v)
	case MetricCompactionShare:
		return "上下文压缩占比", pct(v)
	case MetricToolErrorRate:
		return "工具报错率（中位数）", pct(v)
	}
	return metric, fmt.Sprintf("%g", v)
}

const healthSource = "dyna trace health"

func proposalRows(h Health) []string {
	rows := []string{}
	for _, a := range h.DynaAlerts {
		rows = append(rows, tableRow("dyna 子命令 "+a.Command,
			fmt.Sprintf("7 天调用 %d 次、报错 %d 次（%s），到了红线 %s", a.Calls, a.Errors, pct(a.Rate), pct(dynaErrorRate)),
			healthSource+"：去掉测试运行后的调用记录，单子命令调用 ≥ 10 次才判，校验类命令不判",
			dispositionIssue, dispositionRecord))
	}
	for _, a := range h.BypassAlerts {
		rows = append(rows, tableRow("手写 "+a.Key+"（该用 dyna "+strings.Join(a.Dyna, " / dyna ")+"）",
			fmt.Sprintf("7 天加载 idea-loop 的会话里 %d 次%s，到了红线 %d 次", a.Count, a.sourceSuffix(), bypassMinCount),
			healthSource+"：绕路对照表这一行的次数",
			dispositionIssue, dispositionRecord))
	}
	for _, a := range h.TrendAlerts {
		name, value := trendText(a.Metric, a.Value)
		_, line := trendText(a.Metric, a.Threshold)
		of := " 的"
		if name != "" && name[0] < 0x80 {
			of = " 的 "
		}
		rows = append(rows, tableRow("项目 "+a.Project+of+name,
			fmt.Sprintf("7 天 %d 个加载 idea-loop 的会话，%s，超过红线 %s", a.N, value, line),
			healthSource+"：只判登记的开发项目、样本 ≥ 10 个会话",
			dispositionIssue, dispositionRecord))
	}
	if len(h.ZeroReadRefs) > 0 {
		var paths []string
		for _, z := range h.ZeroReadRefs {
			paths = append(paths, z.Path)
		}
		found := "30 天里一次没被读过；已排除插件仓库首次提交不满 30 天的新文件"
		if h.noClone {
			found = "30 天里一次没被读过；找不到插件仓库的本地 clone，新文件没有排除"
		}
		rows = append(rows, tableRow(fmt.Sprintf("30 天零读取的 reference（%d 份）", len(paths)), found,
			strings.Join(paths, "、")+"；逐个手跑 dyna eval ablate <路径> 判能不能删",
			dispositionAblation, dispositionRecord))
	}
	if r := h.EvolveReminder; r.Needed {
		last := "~/.idea-loop/evolve/runs.jsonl 没有记录，还没跑过换代对照"
		if r.LastModel != nil {
			last = fmt.Sprintf("上次换代对照（%s）用的是 %s", *r.LastDate, *r.LastModel)
		}
		rows = append(rows, tableRow("换代对照", "近 7 天加载 idea-loop 的会话里最常用的模型是 "+r.Model+"；"+last,
			healthSource+"：按会话数数主力模型，比 runs.jsonl 最后一行",
			dispositionEvolve, dispositionRecord))
	}
	return rows
}

// snapshotLine is one line of the snapshot file: numbers and names only.
type snapshotLine struct {
	Date         string          `json:"date"`
	Window7d     Window          `json:"window_7d"`
	Window30d    Window          `json:"window_30d"`
	Projects     []HealthProject `json:"projects"`
	ZeroReadRefs int             `json:"zero_read_refs"`
	Alerts       snapshotAlerts  `json:"alerts"`
	MainModel    string          `json:"main_model"`
}

type snapshotAlerts struct {
	Dyna   []string `json:"dyna"`
	Bypass []string `json:"bypass"`
	Trend  []string `json:"trend"`
	Evolve bool     `json:"evolve"`
}

// WriteSnapshot puts today's line into the snapshot file: in place of a line of the same date, or at the end.
func WriteSnapshot(path string, h Health) error {
	line := snapshotLine{Date: h.Date, Window7d: h.Window7d, Window30d: h.Window30d, Projects: h.Projects,
		ZeroReadRefs: len(h.ZeroReadRefs), MainModel: h.EvolveReminder.Model,
		Alerts: snapshotAlerts{Dyna: []string{}, Bypass: []string{}, Trend: []string{}, Evolve: h.EvolveReminder.Needed}}
	for _, a := range h.DynaAlerts {
		line.Alerts.Dyna = append(line.Alerts.Dyna, a.Command)
	}
	for _, a := range h.BypassAlerts {
		line.Alerts.Bypass = append(line.Alerts.Bypass, a.Key)
	}
	for _, a := range h.TrendAlerts {
		line.Alerts.Trend = append(line.Alerts.Trend, a.Project+":"+a.Metric)
	}
	b, err := json.Marshal(line)
	if err != nil {
		return err
	}
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var kept []string
	replaced := false
	for _, l := range strings.Split(string(old), "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		var d struct {
			Date string `json:"date"`
		}
		if json.Unmarshal([]byte(l), &d) == nil && d.Date == h.Date {
			if !replaced {
				kept = append(kept, string(b))
				replaced = true
			}
			continue
		}
		kept = append(kept, l)
	}
	if !replaced {
		kept = append(kept, string(b))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(kept, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
