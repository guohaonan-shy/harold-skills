package trace

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/semver"
)

// What `scan` collects: every main session log of the machine whose file changed inside a time window, each read the
// way `read` reads one, then grouped by project and idea-loop version. The shape of ScanResult is the contract the
// #611 and #613 tickets read (`dyna trace scan --json`); later tickets add fields, none renames one.

// Window is the span of time a scan looked at.
type Window struct {
	Since string `json:"since"`
	Until string `json:"until"`
}

// Intervention is how much the human stepped in on a session's issue (see github.go): Decision is the human's messages
// while the issue was in triage or in-design, Correction those while it was in in-progress or in-review plus the
// human's notes on its pull requests (PRComments, counted once per issue, on its earliest session). null for a
// session on no issue, and when GitHub was not read.
type Intervention struct {
	Decision   int `json:"decision"`
	Correction int `json:"correction"`
	PRComments int `json:"pr_comments"`
}

// ScanSession is a session as `read` gives it, and the two facts that only a scan with GitHub knows.
type ScanSession struct {
	Session
	// Outcome is "done", "canceled" or "open" once GitHub is read; null for a session on no issue and when GitHub was
	// not read.
	Outcome      *string       `json:"outcome"`
	Intervention *Intervention `json:"intervention"`

	// mod is when the log file last changed: the time a window keeps or drops the session by.
	mod time.Time
}

// Stat is the median of one number over the sessions that have it, and how many that is.
type Stat struct {
	Median *float64 `json:"median"`
	N      int      `json:"n"`
}

// Rate is a share or a ratio worked out over the whole group (not a median): value is null when there is nothing to
// divide by.
type Rate struct {
	Value *float64 `json:"value"`
	N     int      `json:"n"`
}

// Metrics is the numbers of a set of sessions. N is how many sessions; each stat has its own n, which is smaller
// when some sessions lack the number (a session with an unpriced model has no cost).
type Metrics struct {
	N             int  `json:"n"`
	Turns         Stat `json:"turns"`
	HumanMessages Stat `json:"human_messages"`
	AgentMS       Stat `json:"agent_ms"`
	WallMS        Stat `json:"wall_ms"`
	ContextPeak   Stat `json:"context_peak"`
	ContextMean   Stat `json:"context_mean"`
	// TokensTotal is the four kinds of the main session summed (input, cache read, cache write, output); the
	// subagents' tokens are in each session's `subagents`.
	TokensTotal Stat `json:"tokens_total"`
	// CostUSD is the main session and its subagents; a session that has a null in either is left out (its n is
	// smaller than N).
	CostUSD Stat `json:"cost_usd"`
	// ToolErrorRate is all tool errors over all tool calls of the group, summed first.
	ToolErrorRate Rate `json:"tool_error_rate"`
	// The dyna error counts of the two sources are never put in one median: a call log counts what dyna itself
	// reported, a transcript only what the log shows of a one-command Bash call.
	DynaErrorsCallLog    Stat `json:"dyna_errors_call_log"`
	DynaErrorsTranscript Stat `json:"dyna_errors_transcript"`
	Bypass               Stat `json:"bypass"`
	// CompactionShare is the sessions with at least one compaction over all sessions of the group.
	CompactionShare Rate `json:"compaction_share"`
	// The human's rounds on the sessions' issues, over the sessions that have an intervention (n is smaller than N
	// when some have none): the north-star correction rounds, and the decision rounds that are only watched.
	InterventionDecision   Stat `json:"intervention_decision"`
	InterventionCorrection Stat `json:"intervention_correction"`
}

// Group is the sessions of one project and one idea-loop version; PluginVersion null is the project's sessions that
// never loaded idea-loop. Done is the sessions whose issue is done (empty until GitHub is read).
type Group struct {
	Project       string  `json:"project"`
	PluginVersion *string `json:"plugin_version"`
	All           Metrics `json:"all"`
	Done          Metrics `json:"done"`
}

// Reference is one reference file of the newest idea-loop in the plugin cache, and how often the sessions read it.
type Reference struct {
	Path  string `json:"path"`
	Skill string `json:"skill"`
	Reads int    `json:"reads"`
}

// DynaCount is how often a dyna command was called and how often it failed.
type DynaCount struct {
	Calls  int `json:"calls"`
	Errors int `json:"errors"`
}

// ScanResult is what `scan --json` prints.
type ScanResult struct {
	Window     Window               `json:"window"`
	Sessions   []ScanSession        `json:"sessions"`
	Groups     []Group              `json:"groups"`
	References []Reference          `json:"references"`
	Dyna       map[string]DynaCount `json:"dyna"`
	Bypass     map[string]int       `json:"bypass"`
	Skipped    int                  `json:"skipped"`

	// Not in the JSON: what the terminal summary says about the run.
	project       string
	cacheVersion  string // the idea-loop version the references were listed from; "" when there was no plugin cache
	callLogMonths int
	github        githubNotes
}

// ScanOptions is what the flags say.
type ScanOptions struct {
	Since   string // "7d", "12h", "30m" or "2026-12-01"
	Project string // keep only this project (any case); "" keeps all
	// NoGitHub leaves outcome and intervention null and asks GitHub nothing.
	NoGitHub bool
}

const defaultSince = "7d"

var relativeSince = regexp.MustCompile(`^(\d+)([dhm])$`)

// ParseSince is the start of the window: a span back from now ("7d", "12h", "30m"), or a day ("2026-12-01", the day
// begins at midnight local time).
func ParseSince(s string, now time.Time) (time.Time, error) {
	bad := nexterr.Plain("--since 认不出「%s」：写成 7d、30d、12h、30m（从现在往回数的天、小时、分钟）或 2026-12-01（日期）", s)
	s = strings.TrimSpace(s)
	if m := relativeSince.FindStringSubmatch(s); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			return time.Time{}, bad
		}
		unit := map[string]time.Duration{"d": 24 * time.Hour, "h": time.Hour, "m": time.Minute}[m[2]]
		return now.Add(-time.Duration(n) * unit), nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, now.Location())
	if err != nil {
		return time.Time{}, bad
	}
	if t.After(now) {
		return time.Time{}, nexterr.Plain("--since %s 在今天之后，窗口是空的", s)
	}
	return t, nil
}

// Scan reads every main session log under ~/.claude/projects whose file changed in the window.
func Scan(opts ScanOptions, d Deps) (ScanResult, error) {
	d = d.scan()
	now := d.Now()
	since, err := ParseSince(orDefault(opts.Since, defaultSince), now)
	if err != nil {
		return ScanResult{}, err
	}
	res := ScanResult{
		Window:     Window{Since: since.Format(time.RFC3339), Until: now.Format(time.RFC3339)},
		Sessions:   []ScanSession{},
		Groups:     []Group{},
		References: []Reference{},
		Dyna:       map[string]DynaCount{},
		Bypass:     map[string]int{},
		project:    opts.Project,
	}
	userHome := home.UserHome(d.Env)
	pluginDir, version := newestPlugin(userHome)
	refs := referenceFiles(pluginDir)
	for _, r := range refs {
		d.refFiles = append(d.refFiles, r.Path)
	}

	// Only the logs of main sessions: a subagent's log is one level deeper (<session>/subagents/…) and is read in
	// with its main session.
	files, _ := filepath.Glob(filepath.Join(userHome, ".claude", "projects", "*", "*.jsonl"))
	type found struct {
		path string
		mod  time.Time
		s    ScanSession
	}
	var kept []found
	for _, path := range files {
		st, err := os.Stat(path)
		if err != nil || st.ModTime().Before(since) {
			continue
		}
		s, err := ReadSession(path, d)
		if err != nil {
			res.Skipped++
			continue
		}
		if opts.Project != "" && !strings.EqualFold(s.Project, opts.Project) {
			continue
		}
		kept = append(kept, found{path, st.ModTime(), ScanSession{Session: s}})
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if !kept[i].mod.Equal(kept[j].mod) {
			return kept[i].mod.Before(kept[j].mod)
		}
		return kept[i].path < kept[j].path
	})

	calls, months := readCallLog(userHome, since, now)
	res.callLogMonths = months
	for _, k := range kept {
		s := k.s
		id := strings.TrimSuffix(filepath.Base(k.path), ".jsonl")
		use := calls[id]
		if use == nil {
			use = calls[s.SessionID]
		}
		if use != nil {
			s.Dyna = *use
		}
		s.mod = k.mod
		res.Sessions = append(res.Sessions, s)
	}

	if opts.NoGitHub {
		res.github.skipped = true
	} else {
		res.github = attachGitHub(res.Sessions, d)
	}

	res.Groups = groupSessions(res.Sessions)
	for _, s := range res.Sessions {
		for key, n := range s.Dyna.Calls {
			c := res.Dyna[key]
			c.Calls += n
			res.Dyna[key] = c
		}
		for key, n := range s.Dyna.Errors {
			c := res.Dyna[key]
			c.Errors += n
			res.Dyna[key] = c
		}
		for key, n := range s.Bypass {
			res.Bypass[key] += n
		}
	}
	res.References, res.cacheVersion = zeroReads(refs, res.Sessions), version
	return res, nil
}

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// callLine is the part of a line of ~/.idea-loop/log/dyna-calls-<YYYY-MM>.jsonl that a scan reads.
type callLine struct {
	TS        string `json:"ts"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Command   string `json:"command"`
	Exit      int    `json:"exit"`
}

// tempPrefixes are the system temporary directories (macOS and Linux) that test runs work in.
var tempPrefixes = []string{"/tmp/", "/private/tmp/", "/var/folders/", "/private/var/folders/"}

// ranInATest says a call line came from a test run, not a session: it ran in a system temporary directory, in a
// sandbox (sbx-) one, or in a package directory of dyna's Go code (go test runs a package's tests there; lines
// written before DYNA_NO_CALL_LOG existed). Such a line carries the id of the session that ran the tests, so it is
// not that session's call.
func ranInATest(cwd string) bool {
	for _, p := range tempPrefixes {
		if strings.HasPrefix(cwd, p) {
			return true
		}
	}
	return strings.Contains(cwd, "sbx-") || strings.Contains(cwd+"/", "/dyna/internal/")
}

// readCallLog reads the call log files of the months the window covers (dyna files a line under the month it ended
// in, local time) and counts only lines whose ts parses as RFC3339 and falls in [since, until]. A session with
// valid non-test lines outside the window still gets an empty call_log entry so Scan does not fall back to its
// transcript. Lines of test runs or with unparseable timestamps are skipped. It also says how many month files it
// found.
func readCallLog(userHome string, since, until time.Time) (map[string]*DynaUse, int) {
	out := map[string]*DynaUse{}
	found := 0
	first := time.Date(since.Year(), since.Month(), 1, 0, 0, 0, 0, since.Location())
	for m := first; !m.After(until); m = m.AddDate(0, 1, 0) {
		f, err := os.Open(filepath.Join(userHome, ".idea-loop", "log", "dyna-calls-"+m.Format("2006-01")+".jsonl"))
		if err != nil {
			continue
		}
		found++
		r := bufio.NewReaderSize(f, 1<<16)
		for {
			line, err := r.ReadBytes('\n')
			var c callLine
			if len(strings.TrimSpace(string(line))) > 0 && json.Unmarshal(line, &c) == nil && c.SessionID != "" && c.Command != "" && !ranInATest(c.Cwd) {
				if at, perr := time.Parse(time.RFC3339, c.TS); perr == nil {
					u := out[c.SessionID]
					if u == nil {
						u = &DynaUse{Calls: map[string]int{}, Errors: map[string]int{}, Source: "call_log"}
						out[c.SessionID] = u
					}
					if !at.Before(since) && !at.After(until) {
						u.Calls[c.Command]++
						if c.Exit != 0 {
							u.Errors[c.Command]++
						}
						u.log = append(u.log, dynaCall{at: at, command: c.Command, failed: c.Exit != 0})
					}
				}
			}
			if err != nil {
				break
			}
		}
		_ = f.Close()
	}
	return out, found
}

// zeroReads is the reference files with the reads of the sessions (main sessions only: a subagent's reads are not in a
// Session's references).
func zeroReads(refs []Reference, sessions []ScanSession) []Reference {
	reads := map[string]int{}
	for _, s := range sessions {
		for path, n := range s.References {
			reads[path] += n
		}
	}
	out := make([]Reference, 0, len(refs))
	for _, r := range refs {
		r.Reads = reads[r.Path]
		out = append(out, r)
	}
	return out
}

func referenceFiles(dir string) []Reference {
	refs := []Reference{}
	if dir == "" {
		return refs
	}
	root := filepath.Join(dir, "skills")
	_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		parts := strings.Split(rel, "/")
		for i, part := range parts {
			if part == "references" && i > 0 && i < len(parts)-1 {
				refs = append(refs, Reference{Path: rel, Skill: parts[i-1]})
				break
			}
		}
		return nil
	})
	sort.Slice(refs, func(i, j int) bool { return refs[i].Path < refs[j].Path })
	return refs
}

// newestPlugin is the folder of the highest idea-loop version in the plugin cache
// (~/.claude/plugins/cache/<marketplace>/idea-loop/<version>), and that version. Pre-release numbers count as
// numbers: 0.2.0-beta.15 is above 0.2.0-beta.9.
func newestPlugin(userHome string) (dir, version string) {
	folders, _ := filepath.Glob(filepath.Join(userHome, ".claude", "plugins", "cache", "*", "idea-loop", "*"))
	sort.Strings(folders)
	var best semver.Release
	for _, f := range folders {
		if st, err := os.Stat(filepath.Join(f, "skills")); err != nil || !st.IsDir() {
			continue
		}
		v, err := semver.ParseRelease(filepath.Base(f))
		if err != nil {
			continue
		}
		if dir == "" || v.Compare(best) > 0 {
			best, dir, version = v, f, filepath.Base(f)
		}
	}
	return dir, version
}

type groupKey struct {
	project string
	version string
	has     bool
}

// groupSessions makes one group per project and idea-loop version, in order: project name, then version (a session
// that never loaded idea-loop last).
func groupSessions(sessions []ScanSession) []Group {
	by := map[groupKey][]ScanSession{}
	var keys []groupKey
	for _, s := range sessions {
		k := groupKey{project: s.Project}
		if s.PluginVersion != nil {
			k.version, k.has = *s.PluginVersion, true
		}
		if _, ok := by[k]; !ok {
			keys = append(keys, k)
		}
		by[k] = append(by[k], s)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.project != b.project {
			return a.project < b.project
		}
		if a.has != b.has {
			return a.has
		}
		ra, ea := semver.ParseRelease(a.version)
		rb, eb := semver.ParseRelease(b.version)
		if ea == nil && eb == nil {
			if c := ra.Compare(rb); c != 0 {
				return c < 0
			}
		}
		return a.version < b.version
	})
	groups := make([]Group, 0, len(keys))
	for _, k := range keys {
		g := Group{Project: k.project}
		if k.has {
			v := k.version
			g.PluginVersion = &v
		}
		var done []ScanSession
		for _, s := range by[k] {
			if s.Outcome != nil && *s.Outcome == "done" {
				done = append(done, s)
			}
		}
		g.All, g.Done = metricsOf(by[k]), metricsOf(done)
		groups = append(groups, g)
	}
	return groups
}

func median(xs []float64) Stat {
	st := Stat{N: len(xs)}
	if len(xs) == 0 {
		return st
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	m := s[len(s)/2]
	if len(s)%2 == 0 {
		m = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	st.Median = &m
	return st
}

func rate(num, den float64, n int) Rate {
	r := Rate{N: n}
	if den > 0 {
		v := num / den
		r.Value = &v
	}
	return r
}

func sumCounts(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// totalCost is the main session and its subagents; null when either is unpriced.
func totalCost(s Session) *float64 {
	if s.CostUSD == nil {
		return nil
	}
	c := *s.CostUSD
	if s.Subagents.Count > 0 {
		if s.Subagents.CostUSD == nil {
			return nil
		}
		c += *s.Subagents.CostUSD
	}
	return &c
}

func metricsOf(ss []ScanSession) Metrics {
	var turns, human, agent, wall, peak, mean, tokens, cost, logErrs, textErrs, bypass, decision, correction []float64
	var toolErrors, toolCalls, compacted float64
	for _, s := range ss {
		turns = append(turns, float64(s.Turns))
		human = append(human, float64(s.HumanMessages))
		agent = append(agent, float64(s.AgentMS))
		wall = append(wall, float64(s.WallMS))
		peak = append(peak, float64(s.Context.Peak))
		mean = append(mean, float64(s.Context.Mean))
		tokens = append(tokens, float64(s.Tokens.Input+s.Tokens.CacheRead+s.Tokens.CacheWrite+s.Tokens.Output))
		if c := totalCost(s.Session); c != nil {
			cost = append(cost, *c)
		}
		errs := float64(sumCounts(s.Dyna.Errors))
		if s.Dyna.Source == "call_log" {
			logErrs = append(logErrs, errs)
		} else {
			textErrs = append(textErrs, errs)
		}
		bypass = append(bypass, float64(sumCounts(s.Bypass)))
		if in := s.Intervention; in != nil {
			decision = append(decision, float64(in.Decision))
			correction = append(correction, float64(in.Correction))
		}
		toolErrors += float64(sumCounts(s.ToolErrors))
		toolCalls += float64(sumCounts(s.ToolCalls))
		if s.Compactions > 0 {
			compacted++
		}
	}
	n := len(ss)
	return Metrics{
		N:     n,
		Turns: median(turns), HumanMessages: median(human), AgentMS: median(agent), WallMS: median(wall),
		ContextPeak: median(peak), ContextMean: median(mean), TokensTotal: median(tokens), CostUSD: median(cost),
		ToolErrorRate:     rate(toolErrors, toolCalls, n),
		DynaErrorsCallLog: median(logErrs), DynaErrorsTranscript: median(textErrs),
		Bypass:               median(bypass),
		CompactionShare:      rate(compacted, float64(n), n),
		InterventionDecision: median(decision), InterventionCorrection: median(correction),
	}
}

// Deps for a scan: where HOME is and what time it is, on top of what `read` needs.
func (d Deps) scan() Deps {
	d = d.read()
	if d.Env == nil {
		d.Env = home.OSEnv
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	// A scan asks git about the same directory once, however many sessions ran there.
	ask, seen := d.GitTop, map[string]string{}
	d.GitTop = func(dir string) string {
		if v, ok := seen[dir]; ok {
			return v
		}
		v := ask(dir)
		seen[dir] = v
		return v
	}
	return d
}
