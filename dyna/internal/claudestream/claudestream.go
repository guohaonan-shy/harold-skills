// Package claudestream reads a `claude -p --output-format stream-json --verbose` event stream.
//
// `dyna agent claude run` and the eval runner (retro replay) start headless Claude Code
// sessions and need to know what a session did: which tools it called, whether a sub-agent or a browser got
// involved, what it cost. That reading lives here once. Every event carries `parent_tool_use_id`: empty is the
// calling session, anything else is a sub-agent.
package claudestream

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"regexp"
	"strings"
)

// Event is the part of one stream event the readers look at.
type Event struct {
	Type            string          `json:"type"`
	ParentToolUseID any             `json:"parent_tool_use_id"`
	Message         json.RawMessage `json:"message"`
	Result          json.RawMessage `json:"result"`
	TotalCostUSD    *float64        `json:"total_cost_usd"`
	NumTurns        *float64        `json:"num_turns"`
	DurationMs      *float64        `json:"duration_ms"`
	IsError         *bool           `json:"is_error"`
	APIErrorStatus  *float64        `json:"api_error_status"`
	ModelUsage      json.RawMessage `json:"modelUsage"`

	// What the session health reader (dyna trace) takes from the events on top of the tool calls: every event carries
	// the session id; the system `init` event has the working directory and the Claude Code version; a system event's
	// subtype tells `init` from `compact_boundary`. Timestamp is there only when the stream has one (it usually has not).
	SessionID         string      `json:"session_id"`
	Subtype           string      `json:"subtype"`
	CWD               string      `json:"cwd"`
	ClaudeCodeVersion string      `json:"claude_code_version"`
	Timestamp         string      `json:"timestamp"`
	MCPServers        []MCPServer `json:"mcp_servers"`
}

// MCPServer is one entry in a system/init event's mcp_servers list.
type MCPServer struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// MCPProblem describes a required MCP server that is missing or not connected in system/init.
type MCPProblem struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Actual string `json:"actual,omitempty"`
}

// MatchMCPServerName reports whether candidate matches required by exact name or by its last
// colon-delimited segment (case-sensitive).
func MatchMCPServerName(required, candidate string) bool {
	if required == "" || candidate == "" {
		return false
	}
	if candidate == required {
		return true
	}
	if idx := strings.LastIndexByte(candidate, ':'); idx >= 0 {
		return candidate[idx+1:] == required
	}
	return false
}

// IsMCPConnected reports whether status equals "connected" (case-insensitive).
func IsMCPConnected(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), "connected")
}

// CheckInitMCP verifies that every required server appears as connected in a system/init event.
// Returns checked=false for non-init events or when required is empty.
func CheckInitMCP(ev *Event, required []string) (bool, []MCPProblem) {
	if ev == nil || ev.Type != "system" || ev.Subtype != "init" || len(required) == 0 {
		return false, nil
	}
	var problems []MCPProblem
	for _, req := range required {
		var exact, suffix *MCPServer
		connected := false
		for i := range ev.MCPServers {
			srv := &ev.MCPServers[i]
			if !MatchMCPServerName(req, srv.Name) {
				continue
			}
			if IsMCPConnected(srv.Status) {
				connected = true
				break
			}
			if srv.Name == req {
				if exact == nil {
					exact = srv
				}
			} else if suffix == nil {
				suffix = srv
			}
		}
		if connected {
			continue
		}
		matched := exact
		if matched == nil {
			matched = suffix
		}
		if matched == nil {
			problems = append(problems, MCPProblem{Name: req, Status: "missing"})
			continue
		}
		st := strings.TrimSpace(matched.Status)
		if st == "" {
			st = "unknown"
		}
		problems = append(problems, MCPProblem{Name: req, Status: st, Actual: matched.Name})
	}
	return true, problems
}

type block struct {
	Type  string          `json:"type"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

func (b block) bashCommand() string {
	if b.Name != "Bash" {
		return ""
	}
	var in struct {
		Command string `json:"command"`
	}
	json.Unmarshal(b.Input, &in)
	return in.Command
}

// ParseEvent reads one line of the stream. A blank line, and a line that is not a JSON object (the last line of a
// run cut off by a timeout), give nil.
func ParseEvent(line string) *Event {
	if strings.TrimSpace(line) == "" {
		return nil
	}
	var ev Event
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		// A field of an unexpected type leaves the rest readable; anything else is not an event.
		var te *json.UnmarshalTypeError
		if !errors.As(err, &te) {
			return nil
		}
	}
	return &ev
}

// toolUses is the tool_use blocks of an assistant event, in order.
func (ev *Event) toolUses() []block {
	if ev.Type != "assistant" || len(ev.Message) == 0 {
		return nil
	}
	var msg struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(ev.Message, &msg) != nil || len(msg.Content) == 0 {
		return nil
	}
	var blocks []block
	if json.Unmarshal(msg.Content, &blocks) != nil {
		return nil
	}
	var out []block
	for _, b := range blocks {
		if b.Type == "tool_use" {
			out = append(out, b)
		}
	}
	return out
}

// Subagent is whether the event came from a sub-agent: its parent_tool_use_id is set (JavaScript truthiness, as the
// old reader had it).
func (ev *Event) Subagent() bool { return ev.fromSubagent() }

// ParentID is the parent_tool_use_id of a sub-agent's event, which names the sub-agent; "" for the calling session.
func (ev *Event) ParentID() string {
	if !ev.fromSubagent() {
		return ""
	}
	if s, ok := ev.ParentToolUseID.(string); ok {
		return s
	}
	return fmt.Sprint(ev.ParentToolUseID)
}

// MessageObject is the event's message as a generic object, the shape a session log's `message` has; nil when the
// event has none.
func (ev *Event) MessageObject() map[string]any {
	if len(ev.Message) == 0 {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(ev.Message, &m) != nil {
		return nil
	}
	return m
}

// fromSubagent is the test behind Subagent.
func (ev *Event) fromSubagent() bool {
	switch v := ev.ParentToolUseID.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case bool:
		return v
	case float64:
		return v != 0
	}
	return true
}

// Bucket counts what one party (the calling session, or its sub-agents) did.
type Bucket struct {
	Tools       map[string]int `json:"tools"`
	MobbinCalls int            `json:"mobbinCalls"`
}

// Result is what a session said at the end.
type Result struct {
	Text       string   `json:"text"`
	Cost       *float64 `json:"cost"`
	Turns      *float64 `json:"turns"`
	DurationMs *float64 `json:"durationMs"`
	IsError    bool     `json:"isError"`
	Models     []string `json:"models"`

	// usageLimit stays out of the JSON: the digest `dyna agent claude run` prints keeps its shape.
	usageLimit bool
}

// HitUsageLimit is whether the session ended because the account ran out of usage: an error result whose API status is
// 429. A rejected `rate_limit_event` does not say so (an account with extra usage goes on after one), and the wording of
// the text changes. A nil Result (no result event) gives false.
func (r *Result) HitUsageLimit() bool { return r != nil && r.usageLimit }

// Digest is the facts about who did what. Result is nil when the stream has no result event.
type Digest struct {
	Session   Bucket  `json:"session"`
	Subagents Bucket  `json:"subagents"`
	Result    *Result `json:"result"`
}

var mobbinTool = regexp.MustCompile(`(?i)^mcp__.*mobbin`)

// Digester condenses a stream one line at a time, so a run can be digested while it is still going.
type Digester struct {
	d Digest
}

// NewDigester starts an empty digest.
func NewDigester() *Digester {
	return &Digester{d: Digest{
		Session:   Bucket{Tools: map[string]int{}},
		Subagents: Bucket{Tools: map[string]int{}},
	}}
}

// Add reads one line.
func (g *Digester) Add(line string) {
	ev := ParseEvent(line)
	if ev == nil {
		return
	}
	g.AddEvent(ev)
}

// AddEvent reads one parsed event.
func (g *Digester) AddEvent(ev *Event) {
	switch ev.Type {
	case "result":
		r := &Result{
			Text:       textOf(ev.Result),
			Cost:       ev.TotalCostUSD,
			Turns:      ev.NumTurns,
			DurationMs: ev.DurationMs,
			Models:     keysOf(ev.ModelUsage),
		}
		if ev.IsError != nil {
			r.IsError = *ev.IsError
			r.usageLimit = r.IsError && ev.APIErrorStatus != nil && *ev.APIErrorStatus == 429
		}
		g.d.Result = r
	case "assistant":
		b := &g.d.Session
		if ev.fromSubagent() {
			b = &g.d.Subagents
		}
		for _, t := range ev.toolUses() {
			name := t.Name
			if name == "" {
				name = "undefined"
			}
			b.Tools[name]++
			if mobbinTool.MatchString(name) {
				b.MobbinCalls++
			}
		}
	}
}

// Digest is the digest so far.
func (g *Digester) Digest() Digest { return g.d }

// DigestLines condenses a stream given as lines.
func DigestLines(lines iter.Seq[string]) Digest {
	g := NewDigester()
	for l := range lines {
		g.Add(l)
	}
	return g.Digest()
}

// DigestText condenses a stream given as text.
func DigestText(text string) Digest {
	return DigestLines(func(yield func(string) bool) {
		for _, l := range strings.Split(text, "\n") {
			if !yield(l) {
				return
			}
		}
	})
}

// textOf is a result's text: a string as it is, nothing as "", anything else as its JSON.
func textOf(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// keysOf is an object's keys in the order they were written (a Go map would lose it).
func keysOf(raw json.RawMessage) []string {
	keys := []string{}
	if len(raw) == 0 {
		return keys
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return keys
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		key, ok := tok.(string)
		if !ok {
			break
		}
		keys = append(keys, key)
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			break
		}
	}
	return keys
}

// ModelOutputTokens is the output tokens the result event's per-model summary (`modelUsage`) gives, added up over the
// models: the whole run, sub-agents included. The second value is false when the event has no such summary, or it names
// no model with an `outputTokens` count; the per-reply usage of an event is a snapshot taken as the reply begins, with
// the output still uncounted, so it cannot stand in for this sum.
func (ev *Event) ModelOutputTokens() (int64, bool) {
	if len(ev.ModelUsage) == 0 {
		return 0, false
	}
	var byModel map[string]struct {
		OutputTokens *float64 `json:"outputTokens"`
	}
	if json.Unmarshal(ev.ModelUsage, &byModel) != nil {
		return 0, false
	}
	var sum int64
	found := false
	for _, u := range byModel {
		if u.OutputTokens != nil {
			sum += int64(*u.OutputTokens)
			found = true
		}
	}
	return sum, found
}

// Escalation is a session starting a plugin agent or opening a browser.
type Escalation struct {
	Kind string `json:"kind"` // agent | browser
	Tool string `json:"tool"`
}

var browserTool = regexp.MustCompile(`(?i)^mcp__.*(playwright|browser|chrome)`)

var browserCommand = regexp.MustCompile(`playwright-cli|@playwright/cli`)

// EscalationOfEvent is the first tool call in the event that starts an agent (Agent, or its older name Task) or
// opens a browser (an MCP tool of a playwright, browser or chrome server, or a Bash command that runs
// playwright-cli, reported as tool "Bash: playwright-cli"); nil when there is none.
func EscalationOfEvent(ev *Event) *Escalation {
	if ev == nil {
		return nil
	}
	for _, t := range ev.toolUses() {
		if t.Name == "Agent" || t.Name == "Task" {
			return &Escalation{Kind: "agent", Tool: t.Name}
		}
		if browserTool.MatchString(t.Name) {
			return &Escalation{Kind: "browser", Tool: t.Name}
		}
		if browserCommand.MatchString(t.bashCommand()) {
			return &Escalation{Kind: "browser", Tool: "Bash: playwright-cli"}
		}
	}
	return nil
}

// DetectEscalation is the first escalation in a whole stream, or nil.
func DetectEscalation(lines iter.Seq[string]) *Escalation {
	for l := range lines {
		if e := EscalationOfEvent(ParseEvent(l)); e != nil {
			return e
		}
	}
	return nil
}

// Lines reads a possibly huge stream line by line without holding it in memory. The last line counts even
// without a newline. A read error ends the sequence.
func Lines(r io.Reader) iter.Seq[string] {
	return func(yield func(string) bool) {
		br := bufio.NewReaderSize(r, 1<<20)
		for {
			line, err := br.ReadString('\n')
			if len(line) > 0 {
				if !yield(strings.TrimSuffix(line, "\n")) {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
}
