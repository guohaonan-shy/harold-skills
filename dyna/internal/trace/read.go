// Package trace reads Claude Code session logs (~/.claude/projects/<dir>/<session id>.jsonl) into the health
// numbers of a session: turns, tokens, context size, cost, time, compactions, tool calls and errors, how many
// messages the human sent, and the labels (project, issue, idea-loop version, model, client version) that the
// numbers are compared by. The replay runner's `claude -p --output-format stream-json` event streams are read into
// the same fields (stream.go), by way of internal/claudestream.
//
// Field names are neutral (`tool_errors`, not a Claude-specific word) so another provider's adapter can fill the
// same shape. Nothing here calls a model or GitHub; it reads the one file and the subagent logs next to it.
package trace

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/retro"
)

// Tokens is a token count in the four kinds a log records.
type Tokens struct {
	Input      int64 `json:"input"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
	Output     int64 `json:"output"`
}

// Context is the size of the context over the replies: input + cache read + cache write of each reply.
type Context struct {
	Peak int64 `json:"peak"`
	Mean int64 `json:"mean"`
}

// SubagentTokens is Tokens for the subagents. Output is null when the log gives the output of the whole run in one
// number (the result event of an event stream): then the main session's output holds all of it, and there is no
// subagent part to tell.
type SubagentTokens struct {
	Input      int64  `json:"input"`
	CacheRead  int64  `json:"cache_read"`
	CacheWrite int64  `json:"cache_write"`
	Output     *int64 `json:"output"`
}

// Subagents is what the subagent logs of the session cost; main fields never include it.
type Subagents struct {
	Count   int            `json:"count"`
	Tokens  SubagentTokens `json:"tokens"`
	CostUSD *float64       `json:"cost_usd"`
	// Skills is the skills the subagents loaded (Skill calls), by name. The main session's own are in Session.Skills,
	// which never includes these; "did the run use a skill" asks both.
	Skills map[string]int `json:"skills"`
}

// Where the output tokens of a session come from. A session log has them exactly; an event stream's per-reply usage is
// a snapshot taken as each reply begins, with the output still uncounted, so the stream's result event is the source
// when there is one.
const (
	OutputFromTranscript = "transcript" // the session log's replies
	OutputFromResult     = "result"     // the result event's per-model summary: the whole run, sub-agents included
	OutputFromReplies    = "replies"    // the stream's replies, for a run cut off before its result event: far too small
)

// Session is the session-level health of one log. The shape is the contract of the whole #610 / #611 / #613
// group: later tickets add fields, none renames one.
type Session struct {
	SessionID     string   `json:"session_id"`
	Project       string   `json:"project"`
	Issue         *int     `json:"issue"`
	PluginVersion *string  `json:"plugin_version"`
	Model         string   `json:"model"`
	Models        []string `json:"models"`
	ClientVersion string   `json:"client_version"`
	Turns         int      `json:"turns"`
	HumanMessages int      `json:"human_messages"`
	WallMS        int64    `json:"wall_ms"`
	AgentMS       int64    `json:"agent_ms"`
	Tokens        Tokens   `json:"tokens"`
	// OutputTokensFrom says where Tokens.Output comes from (the OutputFrom constants); the input and cache counts are
	// always the replies' own.
	OutputTokensFrom string         `json:"output_tokens_from"`
	Context          Context        `json:"context"`
	CostUSD          *float64       `json:"cost_usd"`
	UnpricedModels   []string       `json:"unpriced_models"`
	Subagents        Subagents      `json:"subagents"`
	Compactions      int            `json:"compactions"`
	ToolCalls        map[string]int `json:"tool_calls"`
	ToolErrors       map[string]int `json:"tool_errors"`
	ToolRejected     int            `json:"tool_rejected"`
	Dyna             DynaUse        `json:"dyna"`
	// Bypass counts the hand-written gh / git commands that dyna has a command for (internal/bypass), only in a
	// session that loaded idea-loop; any other session has none.
	Bypass map[string]int `json:"bypass"`
	Skills map[string]int `json:"skills"`
	// SkillOrder is the main session's skill loads (Skill calls and slash commands, the same ones Skills counts) in the
	// order they happened, one entry per load, names as the log spells them: what was loaded before what.
	SkillOrder []string       `json:"skill_order"`
	References map[string]int `json:"references"`
	// PluginFiles is the files of a plugin the run read (a Read of a path under a plugin root, or a Bash command naming
	// one), by path inside the plugin, and Agents the agent types it started (Agent / Task calls), sub-agents' calls
	// included. PluginFiles is empty unless the reader was told where the plugin is (PluginScope).
	PluginFiles map[string]int `json:"plugin_files"`
	Agents      map[string]int `json:"agents"`

	// InferredSkills counts the subset of Skills inferred from direct file reads (such as Codex
	// command_execution reading SKILL.md) rather than explicit Skill tool calls or slash commands.
	// It is omitted from JSON to keep the Session JSON contract unchanged while letting callers avoid
	// double-counting against PluginFiles.
	InferredSkills map[string]int `json:"-"`

	// Kept for `scan`, not part of the JSON: when each human message (the opener left out, so as many as
	// HumanMessages) was sent, the zero time for one the log gives no time, and when the session began.
	humanAt   []time.Time
	started   time.Time
	bypassLog []bypassHit
}

// interruptPrefix starts the text Claude Code itself writes when the human interrupts a turn.
const interruptPrefix = "[Request interrupted by user"

// A tool call the human turned down, or interrupted: not a tool failure. The first two are what Claude Code writes
// when the human answers "no" to a permission prompt; the last when the human cuts a running tool call short.
var rejectedMarkers = []string{"The user doesn't want to proceed with this tool use", "tool use was rejected", interruptPrefix}

var (
	orcaDir     = regexp.MustCompile(`/orca/workspaces/([^/]+)/(\d+)-[^/]+`)
	worktreeDir = regexp.MustCompile(`/([^/]+)-worktrees/(\d+)-[^/]+`)
	pluginPath  = regexp.MustCompile(`idea-loop/(\d+\.\d+\.\d+[^/\s"\\]*)/skills/`)
)

func isTrue(v any) bool { b, _ := v.(bool); return b }

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func str(v any) string { s, _ := v.(string); return s }

func asInt(v any) int64 {
	f, _ := v.(float64)
	return int64(f)
}

func resultText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}
	var parts []string
	blocks, _ := content.([]any)
	for _, b := range blocks {
		if m := asMap(b); m["type"] == "text" {
			parts = append(parts, str(m["text"]))
		}
	}
	return strings.Join(parts, "\n")
}

// reply is one model reply: the rows of a log that share a message id, merged.
type reply struct {
	model string
	u     usageSum
}

func (r *reply) context() int64 { return r.u.Input + r.u.CacheRead + r.u.CacheWrite }

// merge keeps the largest of each count: a reply split over several rows repeats its usage on every row, and a row
// written while the reply was still streaming may hold a smaller output count than the last one.
func (r *reply) merge(u usageSum) {
	r.u.Input = max(r.u.Input, u.Input)
	r.u.CacheRead = max(r.u.CacheRead, u.CacheRead)
	r.u.CacheWrite = max(r.u.CacheWrite, u.CacheWrite)
	r.u.Output = max(r.u.Output, u.Output)
	r.u.Write1h = max(r.u.Write1h, u.Write1h)
}

func usageOf(m map[string]any) usageSum {
	u := usageSum{
		Input:      asInt(m["input_tokens"]),
		CacheRead:  asInt(m["cache_read_input_tokens"]),
		CacheWrite: asInt(m["cache_creation_input_tokens"]),
		Output:     asInt(m["output_tokens"]),
	}
	u.Write1h = asInt(asMap(m["cache_creation"])["ephemeral_1h_input_tokens"])
	return u
}

// analysis is what one pass over a log's records collects.
type analysis struct {
	replies     []*reply
	toolCalls   map[string]int
	toolErrors  map[string]int
	rejected    int
	compactions int
	human       int
	humanAt     []time.Time
	started     time.Time
	wall, agent int64
	cwd         string
	clientVer   string
	sessionID   string

	pluginFiles, agents                map[string]int
	scope                              PluginScope
	matchers                           []*regexp.Regexp
	refFiles                           []string
	skills, inferredSkills, references map[string]int
	skillOrder                         []string
	dynaCalls, dynaErrors              map[string]int
	bypass                             map[string]int
	bypassLog                          []bypassHit
}

func parseTime(r retro.Record) (time.Time, bool) {
	s := str(r["timestamp"])
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// isHuman is a record a human sent that counts as a message: the shared retro judgement, minus what Claude Code
// writes on its own when the human interrupts.
func isHuman(r retro.Record) bool {
	t := retro.HumanUtterance(r)
	return t != "" && !strings.HasPrefix(t, interruptPrefix)
}

// humanQueued is a message the human typed while the AI was busy, as Claude Code logs it when it is typed: a
// queue-operation record carrying the text. (The user record for it comes later, when the AI gets to it.)
func humanQueued(r retro.Record) bool {
	if r["type"] != "queue-operation" || r["operation"] != "enqueue" {
		return false
	}
	content := str(r["content"])
	if strings.HasPrefix(content, "<agent-message") {
		return false
	}
	return isHuman(retro.Record{"type": "user", "message": map[string]any{"content": content}})
}

// answersCard is a record that holds the result of an AskUserQuestion call: the human's answer to an option card, or
// the card closed without one. Either way the human was being waited for.
func answersCard(r retro.Record, asked map[string]bool) bool {
	if r["type"] != "user" {
		return false
	}
	blocks, _ := asMap(r["message"])["content"].([]any)
	for _, b := range blocks {
		if m := asMap(b); m["type"] == "tool_result" && asked[str(m["tool_use_id"])] {
			return true
		}
	}
	return false
}

// askedCards is the ids of the AskUserQuestion calls of the records that count.
func askedCards(records []retro.Record, all bool) map[string]bool {
	asked := map[string]bool{}
	for _, r := range records {
		if r["type"] != "assistant" || (!all && isTrue(r["isSidechain"])) {
			continue
		}
		blocks, _ := asMap(r["message"])["content"].([]any)
		for _, b := range blocks {
			if m := asMap(b); m["type"] == "tool_use" && m["name"] == askToolName {
				asked[str(m["id"])] = true
			}
		}
	}
	return asked
}

// endsWait says, per record, whether the time up to it was spent waiting for the human: the record is a human
// message, the answer to an option card (the human was being waited for from the card to the answer), a compact
// summary continuation, a synthetic assistant wake record, a message the human typed while the AI was busy, or a
// non-message record (a queue-operation, an attachment, a hook summary: Claude Code writes those a moment before the
// record they belong to) whose following message ends a wait.
func endsWait(records []retro.Record, all bool) []bool {
	out := make([]bool, len(records))
	asked := askedCards(records, all)
	nextHuman := false
	for i := len(records) - 1; i >= 0; i-- {
		r := records[i]
		if !all && isTrue(r["isSidechain"]) {
			continue
		}
		switch r["type"] {
		case "user":
			nextHuman = isHuman(r) || answersCard(r, asked) || isTrue(r["isCompactSummary"])
			out[i] = nextHuman
		case "assistant":
			nextHuman = str(asMap(r["message"])["model"]) == "<synthetic>"
			out[i] = nextHuman
		default:
			out[i] = nextHuman || humanQueued(r)
		}
	}
	return out
}

// analyze makes one pass over records. The main log counts only its own records (not a subagent's); a subagent log
// (all = true) is all subagent records.
func analyze(records []retro.Record, all bool, scope PluginScope, refFiles []string) analysis {
	a := analysis{
		scope: scope, matchers: scope.matchers(), refFiles: refFiles, pluginFiles: map[string]int{}, agents: map[string]int{},
		toolCalls: map[string]int{}, toolErrors: map[string]int{},
		skills: map[string]int{}, references: map[string]int{}, dynaCalls: map[string]int{}, dynaErrors: map[string]int{}, bypass: map[string]int{},
	}
	dynaKey := map[string]string{} // tool_use id -> the dyna command it was, when it was one
	byID := map[string]*reply{}
	toolName := map[string]string{} // tool_use id -> tool name
	// Time runs on the latest timestamp seen so far: a record written out of order never moves it back, so the
	// gaps add up to at most the wall time.
	var latest, earliest time.Time
	haveTime := false
	openerDropped := false
	waits := endsWait(records, all)
	for n, r := range records {
		if !all && isTrue(r["isSidechain"]) {
			continue
		}
		if a.sessionID == "" {
			a.sessionID = str(r["sessionId"])
		}
		if a.cwd == "" {
			a.cwd = str(r["cwd"])
		}
		if v := str(r["version"]); v != "" {
			a.clientVer = v
		}
		human := isHuman(r)
		recTime, ok := parseTime(r)
		if ok {
			switch {
			case !haveTime:
				earliest, latest, haveTime = recTime, recTime, true
			case recTime.After(latest):
				if !waits[n] {
					a.agent += recTime.Sub(latest).Milliseconds()
				}
				latest = recTime
			case recTime.Before(earliest):
				earliest = recTime
			}
		}
		msg := asMap(r["message"])
		switch r["type"] {
		case "assistant":
			model := str(msg["model"])
			if model == "<synthetic>" {
				continue
			}
			blocks, _ := msg["content"].([]any)
			for _, b := range blocks {
				if m := asMap(b); m["type"] == "tool_use" {
					id := str(m["id"])
					if _, dup := toolName[id]; dup && id != "" {
						continue
					}
					toolName[id] = str(m["name"])
					a.toolCalls[str(m["name"])]++
					if key := a.note(str(m["name"]), asMap(m["input"]), recTime); key != "" {
						dynaKey[id] = key
					}
				}
			}
			usage := asMap(msg["usage"])
			if usage == nil {
				continue
			}
			id := str(msg["id"])
			if id == "" {
				id = "row-" + strconv.Itoa(n)
			}
			rep := byID[id]
			if rep == nil {
				rep = &reply{model: model}
				byID[id] = rep
				a.replies = append(a.replies, rep)
			}
			rep.merge(usageOf(usage))
		case "user":
			if name := retro.SlashCommand(r); name != "" {
				a.loadSkill(name)
			}
			if human {
				if !openerDropped {
					openerDropped = true // the first message is the prompt the session opened with
				} else {
					a.human++
					at, _ := parseTime(r)
					a.humanAt = append(a.humanAt, at)
				}
			}
			blocks, _ := msg["content"].([]any)
			for _, b := range blocks {
				m := asMap(b)
				if m["type"] != "tool_result" || !isTrue(m["is_error"]) {
					continue
				}
				text := resultText(m["content"])
				rejected := false
				for _, marker := range rejectedMarkers {
					if strings.Contains(text, marker) {
						rejected = true
					}
				}
				if rejected {
					a.rejected++
					continue
				}
				if key := dynaKey[str(m["tool_use_id"])]; key != "" {
					a.dynaErrors[key]++
				}
				name := toolName[str(m["tool_use_id"])]
				if name == "" {
					name = "unknown"
				}
				a.toolErrors[name]++
			}
		case "system":
			if r["subtype"] == "compact_boundary" {
				a.compactions++
			}
		}
	}
	if haveTime {
		a.wall = latest.Sub(earliest).Milliseconds()
		a.started = earliest
	}
	return a
}

// tally sums the replies by model.
func tally(replies []*reply) (total Tokens, byModel map[string]*usageSum) {
	byModel = map[string]*usageSum{}
	for _, r := range replies {
		total.Input += r.u.Input
		total.CacheRead += r.u.CacheRead
		total.CacheWrite += r.u.CacheWrite
		total.Output += r.u.Output
		s := byModel[r.model]
		if s == nil {
			s = &usageSum{}
			byModel[r.model] = s
		}
		s.add(r.u)
	}
	return total, byModel
}

func round6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

// ReadSession reads the log at path: a Claude Code session log, with the subagent logs in the directory of the same
// name next to it, or the event stream of `claude -p --output-format stream-json --verbose`. The format is told from
// the shape of the records, not from the file name.
func ReadSession(path string, d Deps) (Session, error) {
	return ReadSessionWith(path, d, PluginScope{})
}

// ReadSessionWith is ReadSession with the place of a plugin told, so that PluginFiles is filled.
func ReadSessionWith(path string, d Deps, scope PluginScope) (Session, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Session{}, fmt.Errorf("读不了日志 %s：%v", path, err)
	}
	text := string(b)
	records := retro.ParseJSONL(text)
	for _, r := range records {
		if str(r["sessionId"]) != "" {
			return readTranscript(path, text, records, d, scope), nil
		}
	}
	if events := streamEvents(text); events != nil {
		return readStream(path, text, events, d, scope), nil
	}
	if agyEvents := agyStreamEvents(text); agyEvents != nil {
		return readAgyStream(path, text, agyEvents, d, scope), nil
	}
	if codexEvents := codexStreamEvents(text); codexEvents != nil {
		return readCodexStream(path, text, codexEvents, d, scope), nil
	}
	return Session{}, fmt.Errorf("认不出 %s 的日志格式：既不是 Claude Code 的会话日志（一行一条 JSON，记录带 sessionId），也不是 claude -p / agy -p --output-format stream-json 或 codex exec --json 的事件流", path)
}

// readTranscript reads a session log and its subagent logs.
func readTranscript(path, text string, records []retro.Record, d Deps, scope PluginScope) Session {
	main := analyze(records, false, scope, d.refFiles)
	if main.sessionID == "" {
		main.sessionID = sessionIDOfFile(path)
	}
	var subs []analysis
	versionTexts := []string{text}
	logs, _ := filepath.Glob(filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents", "agent-*.jsonl"))
	sort.Strings(logs)
	for _, p := range logs {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		subs = append(subs, analyze(retro.ParseJSONL(string(b)), true, scope, d.refFiles))
		versionTexts = append(versionTexts, string(b))
	}
	return build(main, subs, len(subs), versionTexts, d)
}

// build is the session of what the passes over its records found: main is the main session's own records; subs are
// the subagents'; subCount is how many subagents there were.
func build(main analysis, subs []analysis, subCount int, versionTexts []string, d Deps) Session {
	total, byModel := tally(main.replies)
	s := Session{
		SessionID:     main.sessionID,
		ClientVersion: main.clientVer,
		Turns:         len(main.replies),
		HumanMessages: main.human,
		humanAt:       main.humanAt,
		started:       main.started,
		WallMS:        main.wall,
		AgentMS:       main.agent,
		Tokens:        total,
		// readStream overwrites this for an event stream.
		OutputTokensFrom: OutputFromTranscript,
		PluginFiles:      main.pluginFiles,
		Agents:           main.agents,
		Compactions:      main.compactions,
		ToolCalls:        main.toolCalls,
		ToolErrors:       main.toolErrors,
		ToolRejected:     main.rejected,
		Dyna:             DynaUse{Calls: main.dynaCalls, Errors: main.dynaErrors, Source: "transcript"},
		Bypass:           map[string]int{},
		Skills:           main.skills,
		InferredSkills:   main.inferredSkills,
		SkillOrder:       append([]string{}, main.skillOrder...),
		References:       main.references,
		Models:           []string{},
		UnpricedModels:   []string{},
	}

	var ctxSum int64
	for _, r := range main.replies {
		c := r.context()
		ctxSum += c
		s.Context.Peak = max(s.Context.Peak, c)
	}
	if n := int64(len(main.replies)); n > 0 {
		s.Context.Mean = (ctxSum + n/2) / n
	}

	for m := range byModel {
		s.Models = append(s.Models, m)
	}
	sort.Slice(s.Models, func(i, j int) bool {
		a, b := byModel[s.Models[i]].Output, byModel[s.Models[j]].Output
		if a != b {
			return a > b
		}
		return s.Models[i] < s.Models[j]
	})
	if len(s.Models) > 0 {
		s.Model = s.Models[0]
	}
	cost, unpriced, ok := costOf(main.replies)
	if ok {
		c := round6(cost)
		s.CostUSD = &c
	}
	s.UnpricedModels = unpriced

	// Subagents: their own tokens and cost, never mixed into the main fields.
	subTotal := Tokens{}
	var subReplies []*reply
	s.Subagents.Skills = map[string]int{}
	for _, sub := range subs {
		for k, n := range sub.skills {
			s.Subagents.Skills[k] += n
		}
		// What a subagent read and started counts for the session: "was the changed file used" does not ask who used it.
		for k, n := range sub.pluginFiles {
			s.PluginFiles[k] += n
		}
		for k, n := range sub.agents {
			s.Agents[k] += n
		}
		t, _ := tally(sub.replies)
		subTotal.Input += t.Input
		subTotal.CacheRead += t.CacheRead
		subTotal.CacheWrite += t.CacheWrite
		subTotal.Output += t.Output
		subReplies = append(subReplies, sub.replies...)
	}
	s.Subagents.Count = subCount
	subOutput := subTotal.Output
	s.Subagents.Tokens = SubagentTokens{Input: subTotal.Input, CacheRead: subTotal.CacheRead, CacheWrite: subTotal.CacheWrite, Output: &subOutput}
	subCost, subUnpriced, subOK := costOf(subReplies)
	if subOK {
		c := round6(subCost)
		s.Subagents.CostUSD = &c
	}
	s.UnpricedModels = union(s.UnpricedModels, subUnpriced)

	s.Project, s.Issue = labelsOf(main.cwd, d)
	// The version is the first the plugin path shows, in the main log and then in the subagents'. A session that
	// loaded idea-loop has its hand-written gh / git counted, in the main session and in its subagents alike.
	for _, t := range versionTexts {
		if m := pluginPath.FindStringSubmatch(t); m != nil {
			v := m[1]
			s.PluginVersion = &v
			s.Bypass = main.bypass
			s.bypassLog = append([]bypassHit(nil), main.bypassLog...)
			for _, sub := range subs {
				for k, n := range sub.bypass {
					s.Bypass[k] += n
				}
				s.bypassLog = append(s.bypassLog, sub.bypassLog...)
			}
			break
		}
	}
	return s
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, l := range [][]string{a, b} {
		for _, x := range l {
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
	}
	sort.Strings(out)
	return out
}

// labelsOf is the repository name and issue number of the directory a session ran in: an Orca workspace
// `…/orca/workspaces/<repo>/<number>-<slug>`, or a `…/<repo>-worktrees/<number>-<slug>` worktree. Any other
// directory has no issue, and the repository is the name of the git repository it is in ("" when it is in none).
func labelsOf(cwd string, d Deps) (string, *int) {
	if cwd == "" {
		return "", nil
	}
	for _, re := range []*regexp.Regexp{orcaDir, worktreeDir} {
		if m := re.FindStringSubmatch(cwd); m != nil {
			if n, err := strconv.Atoi(m[2]); err == nil {
				return m[1], &n
			}
		}
	}
	if d.GitTop != nil {
		return d.GitTop(cwd), nil
	}
	return "", nil
}
