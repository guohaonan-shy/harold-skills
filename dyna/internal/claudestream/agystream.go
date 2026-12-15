package claudestream

import (
	"encoding/json"
	"errors"
	"iter"
	"regexp"
	"strings"
)

// AgyEvent is one line of `agy --output-format stream-json` NDJSON output.
type AgyEvent struct {
	Event          string         `json:"event"`
	ConversationID string         `json:"conversation_id"`
	Init           *AgyInit       `json:"init"`
	StepUpdate     *AgyStepUpdate `json:"step_update"`
	Result         *AgyResult     `json:"result"`
}

// AgyInit is the payload of an `init` event.
type AgyInit struct {
	CWD            string   `json:"cwd"`
	Model          string   `json:"model"`
	Tools          []string `json:"tools"`
	PermissionMode string   `json:"permission_mode"`
}

// AgyStepUpdate is the payload of a `step_update` event.
type AgyStepUpdate struct {
	ConversationID  string       `json:"conversation_id"`
	StepIndex       *int         `json:"step_index"`
	State           string       `json:"state"`
	StepType        string       `json:"step_type"`
	ToolName        string       `json:"tool_name"`
	ToolInfo        *AgyToolInfo `json:"tool_info"`
	TextDelta       string       `json:"text_delta"`
	DurationSeconds *float64     `json:"duration_seconds"`
	Usage           *AgyUsage    `json:"usage"`
	Model           string       `json:"model"`
}

// AgyToolInfo is the tool call details inside a tool `step_update`.
type AgyToolInfo struct {
	Name       string         `json:"name"`
	Parameters map[string]any `json:"parameters"`
	Output     any            `json:"output"`
	Error      string         `json:"error"`
}

// AgyResult is the payload of a `result` event.
type AgyResult struct {
	ConversationID  string    `json:"conversation_id"`
	Status          string    `json:"status"`
	Response        string    `json:"response"`
	Error           string    `json:"error"`
	ErrorMessage    string    `json:"error_message"`
	Message         string    `json:"message"`
	DurationSeconds *float64  `json:"duration_seconds"`
	NumTurns        *float64  `json:"num_turns"`
	Usage           *AgyUsage `json:"usage"`
	Model           string    `json:"model"`
}

// AgyUsage is token usage reported on `agent_response` and `result` events.
type AgyUsage struct {
	InputTokens      int64 `json:"input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
	ThinkingTokens   int64 `json:"thinking_tokens"`
	CacheReadTokens  int64 `json:"cache_read_tokens"`
	CacheWriteTokens int64 `json:"cache_write_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

var agyEventTypes = map[string]bool{
	"init":        true,
	"step_update": true,
	"result":      true,
}

// ParseAgyEvent parses one line of `agy --output-format stream-json`.
// Blank lines, truncated/non-JSON lines, and non-agy events (such as Claude stream-json) return nil.
func ParseAgyEvent(line string) *AgyEvent {
	if strings.TrimSpace(line) == "" {
		return nil
	}
	var ev AgyEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		var te *json.UnmarshalTypeError
		if !errors.As(err, &te) {
			return nil
		}
	}
	if !agyEventTypes[ev.Event] {
		return nil
	}
	return &ev
}

// ToolNameOf returns the tool name of a tool step update, falling back to tool_info.name.
func (s *AgyStepUpdate) ToolNameOf() string {
	if s == nil {
		return ""
	}
	if s.ToolName != "" {
		return s.ToolName
	}
	if s.ToolInfo != nil {
		return s.ToolInfo.Name
	}
	return ""
}

// agyUsageLimitPattern matches 429, quota, usage limit, and rate limit signals in agy result/stderr text.
var agyUsageLimitPattern = regexp.MustCompile(`(?i)\b429\b|quota|usage[\s_-]*limit|rate[\s_-]*limit|resource[\s_-]*exhausted|too many requests`)

// IsUsageLimitText reports whether text contains a 429 / quota / usage limit / rate limit keyword.
func IsUsageLimitText(text string) bool {
	return agyUsageLimitPattern.MatchString(text)
}

// AgyDigester condenses an `agy --output-format stream-json` stream one line at a time into the shared Digest shape.
type AgyDigester struct {
	d            Digest
	seenToolStep map[int]bool
	models       []string
	seenModel    map[string]bool
}

// NewAgyDigester starts an empty agy digest.
func NewAgyDigester() *AgyDigester {
	return &AgyDigester{
		d: Digest{
			Session:   Bucket{Tools: map[string]int{}},
			Subagents: Bucket{Tools: map[string]int{}},
		},
		seenToolStep: map[int]bool{},
		models:       []string{},
		seenModel:    map[string]bool{},
	}
}

func (g *AgyDigester) noteModel(model string) {
	model = strings.TrimSpace(model)
	if model == "" || g.seenModel[model] {
		return
	}
	g.seenModel[model] = true
	g.models = append(g.models, model)
}

// Add parses and records one line of agy stream-json.
func (g *AgyDigester) Add(line string) {
	ev := ParseAgyEvent(line)
	if ev == nil {
		return
	}
	g.AddEvent(ev)
}

// AddEvent records one parsed agy event.
func (g *AgyDigester) AddEvent(ev *AgyEvent) {
	if ev == nil {
		return
	}
	switch ev.Event {
	case "init":
		if ev.Init != nil {
			g.noteModel(ev.Init.Model)
		}
	case "step_update":
		su := ev.StepUpdate
		if su == nil {
			return
		}
		g.noteModel(su.Model)
		if su.StepType != "tool" {
			return
		}
		if su.StepIndex != nil {
			if g.seenToolStep[*su.StepIndex] {
				return
			}
			g.seenToolStep[*su.StepIndex] = true
		}
		name := su.ToolNameOf()
		if name == "" {
			name = "undefined"
		}
		g.d.Session.Tools[name]++
		if mobbinTool.MatchString(name) {
			g.d.Session.MobbinCalls++
		}
	case "result":
		res := ev.Result
		if res == nil {
			return
		}
		g.noteModel(res.Model)
		text := res.Response
		errDetail := firstNonEmpty(res.Error, res.ErrorMessage, res.Message)
		if text == "" {
			text = errDetail
		}
		var durMs *float64
		if res.DurationSeconds != nil {
			ms := *res.DurationSeconds * 1000
			durMs = &ms
		}
		nonSuccess := res.Status != "" && !strings.EqualFold(res.Status, "SUCCESS")
		keywordHit := IsUsageLimitText(res.Status) || IsUsageLimitText(text) || IsUsageLimitText(errDetail)
		isErr := nonSuccess || errDetail != "" || keywordHit
		models := append([]string{}, g.models...)
		r := &Result{
			Text:       text,
			Cost:       nil,
			Turns:      res.NumTurns,
			DurationMs: durMs,
			IsError:    isErr,
			Models:     models,
			usageLimit: nonSuccess || keywordHit,
		}
		g.d.Result = r
	}
}

// NoteStderr inspects process stderr after the session ends so quota/rate-limit errors printed on stderr
// are flagged as usage limit even if agy exited before emitting a result event.
func (g *AgyDigester) NoteStderr(stderr string) {
	if !IsUsageLimitText(stderr) {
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
func (g *AgyDigester) Digest() Digest { return g.d }

// DigestAgyLines condenses an agy stream given as lines.
func DigestAgyLines(lines iter.Seq[string]) Digest {
	g := NewAgyDigester()
	for l := range lines {
		g.Add(l)
	}
	return g.Digest()
}

// DigestAgyText condenses an agy stream given as text.
func DigestAgyText(text string) Digest {
	return DigestAgyLines(func(yield func(string) bool) {
		for _, l := range strings.Split(text, "\n") {
			if !yield(l) {
				return
			}
		}
	})
}

// EscalationOfAgyEvent returns an Escalation if the event is a tool call that starts a subagent/workflow
// or invokes a browser tool; nil otherwise.
func EscalationOfAgyEvent(ev *AgyEvent) *Escalation {
	if ev == nil || ev.Event != "step_update" || ev.StepUpdate == nil || ev.StepUpdate.StepType != "tool" {
		return nil
	}
	name := ev.StepUpdate.ToolNameOf()
	if name == "" {
		return nil
	}
	if name == "invoke_subagent" || name == "run_workflow" {
		return &Escalation{Kind: "agent", Tool: name}
	}
	if isAgyBrowserTool(name) {
		return &Escalation{Kind: "browser", Tool: name}
	}
	return nil
}

func isAgyBrowserTool(name string) bool {
	if strings.HasPrefix(name, "browser_") || strings.Contains(name, "_browser_") {
		return true
	}
	switch name {
	case "open_browser_url", "read_browser_page", "capture_browser_screenshot":
		return true
	}
	return browserTool.MatchString(name)
}

// DetectAgyEscalation returns the first escalation in an agy stream, or nil.
func DetectAgyEscalation(lines iter.Seq[string]) *Escalation {
	for l := range lines {
		if e := EscalationOfAgyEvent(ParseAgyEvent(l)); e != nil {
			return e
		}
	}
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
