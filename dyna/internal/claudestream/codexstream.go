package claudestream

import (
	"encoding/json"
	"errors"
	"iter"
	"strings"
)

// CodexEvent is one line of `codex exec --json` JSONL output.
type CodexEvent struct {
	Type     string          `json:"type"`
	ThreadID string          `json:"thread_id"`
	Item     *CodexItem      `json:"item"`
	Usage    *CodexUsage     `json:"usage"`
	Error    json.RawMessage `json:"error"`
	Message  string          `json:"message"`
}

// CodexItem is the payload of an `item.started`, `item.updated`, or `item.completed` event.
type CodexItem struct {
	ID               string            `json:"id"`
	Type             string            `json:"type"`
	Text             string            `json:"text"`
	Message          string            `json:"message"`
	Command          string            `json:"command"`
	AggregatedOutput string            `json:"aggregated_output"`
	ExitCode         *int              `json:"exit_code"`
	Status           string            `json:"status"`
	Changes          []CodexFileChange `json:"changes"`
	Server           string            `json:"server"`
	Tool             string            `json:"tool"`
	ToolName         string            `json:"tool_name"`
	Arguments        map[string]any    `json:"arguments"`
	Prompt           string            `json:"prompt"`
	Error            json.RawMessage   `json:"error"`
}

// CodexFileChange is one file modification entry inside a `file_change` item.
type CodexFileChange struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

// CodexUsage is token usage reported on `turn.completed` events.
type CodexUsage struct {
	InputTokens           int64 `json:"input_tokens"`
	CachedInputTokens     int64 `json:"cached_input_tokens"`
	CacheWriteInputTokens int64 `json:"cache_write_input_tokens"`
	OutputTokens          int64 `json:"output_tokens"`
	ReasoningOutputTokens int64 `json:"reasoning_output_tokens"`
}

var codexEventTypes = map[string]bool{
	"thread.started": true,
	"turn.started":   true,
	"turn.completed": true,
	"turn.failed":    true,
	"item.started":   true,
	"item.updated":   true,
	"item.completed": true,
	"error":          true,
}

// ParseCodexEvent parses one line of `codex exec --json`.
// Blank lines, truncated/non-JSON lines, and non-codex events return nil.
func ParseCodexEvent(line string) *CodexEvent {
	if strings.TrimSpace(line) == "" {
		return nil
	}
	var ev CodexEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		var te *json.UnmarshalTypeError
		if !errors.As(err, &te) {
			return nil
		}
	}
	if !codexEventTypes[ev.Type] {
		return nil
	}
	return &ev
}

// CodexErrorText extracts a human-readable message from a Codex error payload (either a JSON string or
// an object with a `message` field).
func CodexErrorText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(firstNonEmpty(obj.Message, obj.Error))
	}
	return strings.TrimSpace(string(raw))
}

// IsCodexHookTrustWarning reports whether msg is the non-fatal notice emitted by `codex exec` when
// `--dangerously-bypass-hook-trust` is enabled.
func IsCodexHookTrustWarning(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "--dangerously-bypass-hook-trust") ||
		(strings.Contains(lower, "enabled hooks") && strings.Contains(lower, "without review"))
}

// CodexMCPToolName formats a Codex `mcp_tool_call` item into the `mcp__<server>__<tool>` convention
// shared across stream analyzers.
func CodexMCPToolName(item *CodexItem) string {
	if item == nil {
		return "mcp_tool_call"
	}
	server := strings.TrimSpace(item.Server)
	tool := strings.TrimSpace(firstNonEmpty(item.Tool, item.ToolName))
	if server != "" && tool != "" {
		return "mcp__" + server + "__" + tool
	}
	if tool != "" {
		return tool
	}
	if server != "" {
		return "mcp__" + server
	}
	return "mcp_tool_call"
}

// CodexDigester condenses a `codex exec --json` stream one line at a time into the shared Digest shape.
type CodexDigester struct {
	d              Digest
	threadID       string
	seenItems      map[string]bool
	models         []string
	seenModel      map[string]bool
	turnsCompleted int
	lastMessage    string
}

// NewCodexDigester starts an empty Codex digest.
func NewCodexDigester() *CodexDigester {
	return &CodexDigester{
		d: Digest{
			Session:   Bucket{Tools: map[string]int{}},
			Subagents: Bucket{Tools: map[string]int{}},
		},
		seenItems: map[string]bool{},
		models:    []string{},
		seenModel: map[string]bool{},
	}
}

// ThreadID returns the thread_id from `thread.started`, if seen.
func (g *CodexDigester) ThreadID() string { return g.threadID }

// NoteModel records a model name (for example from CLI flags, since `codex exec --json` omits it).
func (g *CodexDigester) NoteModel(model string) {
	model = strings.TrimSpace(model)
	if model == "" || g.seenModel[model] {
		return
	}
	g.seenModel[model] = true
	g.models = append(g.models, model)
}

// Add parses and records one line of `codex exec --json`.
func (g *CodexDigester) Add(line string) {
	ev := ParseCodexEvent(line)
	if ev == nil {
		return
	}
	g.AddEvent(ev)
}

// AddEvent records one parsed Codex event.
func (g *CodexDigester) AddEvent(ev *CodexEvent) {
	if ev == nil {
		return
	}
	switch ev.Type {
	case "thread.started":
		if ev.ThreadID != "" {
			g.threadID = ev.ThreadID
		}
	case "item.started", "item.updated", "item.completed":
		item := ev.Item
		if item == nil {
			return
		}
		switch item.Type {
		case "agent_message":
			if item.Text != "" {
				g.lastMessage = item.Text
			}
		case "error":
			msg := firstNonEmpty(item.Message, item.Text, CodexErrorText(item.Error))
			if msg == "" || IsCodexHookTrustWarning(msg) {
				return
			}
			g.recordFailure(msg)
		case "command_execution", "file_change", "mcp_tool_call", "collab_tool_call", "spawn_agent":
			if item.ID != "" {
				if g.seenItems[item.ID] {
					return
				}
				g.seenItems[item.ID] = true
			}
			name := codexToolName(item)
			g.d.Session.Tools[name]++
			if mobbinTool.MatchString(name) {
				g.d.Session.MobbinCalls++
			}
		}
	case "turn.completed":
		g.turnsCompleted++
		turns := float64(g.turnsCompleted)
		g.d.Result = &Result{
			Text:       g.lastMessage,
			Cost:       nil,
			Turns:      &turns,
			IsError:    false,
			Models:     append([]string{}, g.models...),
			usageLimit: false,
		}
	case "turn.failed", "error":
		msg := firstNonEmpty(CodexErrorText(ev.Error), ev.Message)
		if msg != "" && IsCodexHookTrustWarning(msg) {
			return
		}
		g.recordFailure(msg)
	}
}

func (g *CodexDigester) recordFailure(msg string) {
	var turns *float64
	if g.turnsCompleted > 0 {
		t := float64(g.turnsCompleted)
		turns = &t
	}
	text := firstNonEmpty(g.lastMessage, msg)
	g.d.Result = &Result{
		Text:       text,
		Cost:       nil,
		Turns:      turns,
		IsError:    true,
		Models:     append([]string{}, g.models...),
		usageLimit: IsUsageLimitText(msg),
	}
}

// NoteStderr inspects process stderr after the session ends so quota/rate-limit errors printed on stderr
// are flagged as usage limit when the session did not finish with a normal turn.completed.
func (g *CodexDigester) NoteStderr(stderr string) {
	if !IsUsageLimitText(stderr) {
		return
	}
	if g.d.Result != nil && !g.d.Result.IsError {
		return
	}
	trimmed := strings.TrimSpace(stderr)
	if g.d.Result == nil {
		g.d.Result = &Result{
			Text:       trimmed,
			Models:     append([]string{}, g.models...),
			IsError:    true,
			usageLimit: true,
		}
		return
	}
	g.d.Result.IsError = true
	g.d.Result.usageLimit = true
	if strings.TrimSpace(g.d.Result.Text) == "" {
		g.d.Result.Text = trimmed
	}
}

// Digest returns the digest collected so far.
func (g *CodexDigester) Digest() Digest { return g.d }

// DigestCodexLines condenses a Codex stream given as lines.
func DigestCodexLines(lines iter.Seq[string]) Digest {
	g := NewCodexDigester()
	for l := range lines {
		g.Add(l)
	}
	return g.Digest()
}

// DigestCodexText condenses a Codex stream given as text.
func DigestCodexText(text string) Digest {
	return DigestCodexLines(func(yield func(string) bool) {
		for _, l := range strings.Split(text, "\n") {
			if !yield(l) {
				return
			}
		}
	})
}

func codexToolName(item *CodexItem) string {
	switch item.Type {
	case "mcp_tool_call":
		return CodexMCPToolName(item)
	case "collab_tool_call":
		return firstNonEmpty(item.Tool, item.ToolName, "collab_tool_call")
	default:
		if item.Type != "" {
			return item.Type
		}
		return "undefined"
	}
}

// EscalationOfCodexEvent returns an Escalation if the event starts a subagent or invokes a browser tool
// (either via shell `playwright-cli` or a browser MCP tool); nil otherwise.
func EscalationOfCodexEvent(ev *CodexEvent) *Escalation {
	if ev == nil || ev.Item == nil {
		return nil
	}
	if ev.Type != "item.started" && ev.Type != "item.updated" && ev.Type != "item.completed" {
		return nil
	}
	item := ev.Item
	switch item.Type {
	case "collab_tool_call", "spawn_agent":
		return &Escalation{Kind: "agent", Tool: firstNonEmpty(item.Tool, item.ToolName, item.Type)}
	case "command_execution":
		if browserCommand.MatchString(item.Command) {
			return &Escalation{Kind: "browser", Tool: "command_execution: playwright-cli"}
		}
	case "mcp_tool_call":
		name := CodexMCPToolName(item)
		if isAgyBrowserTool(name) {
			return &Escalation{Kind: "browser", Tool: name}
		}
	}
	return nil
}

// DetectCodexEscalation returns the first escalation in a Codex stream, or nil.
func DetectCodexEscalation(lines iter.Seq[string]) *Escalation {
	for l := range lines {
		if e := EscalationOfCodexEvent(ParseCodexEvent(l)); e != nil {
			return e
		}
	}
	return nil
}
