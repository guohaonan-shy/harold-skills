package trace

import (
	"math"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/bypass"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
)

// agyStreamEvents parses text as an `agy --output-format stream-json` NDJSON stream.
// Returns nil when text contains no recognized agy events.
func agyStreamEvents(text string) []*claudestream.AgyEvent {
	var events []*claudestream.AgyEvent
	for line := range claudestream.Lines(strings.NewReader(text)) {
		ev := claudestream.ParseAgyEvent(line)
		if ev == nil {
			continue
		}
		events = append(events, ev)
	}
	if len(events) == 0 {
		return nil
	}
	return events
}

type agyStep struct {
	stepType  string
	state     string
	toolName  string
	params    map[string]any
	toolError string
	durSec    float64
	usage     *claudestream.AgyUsage
	model     string
}

var semverSeg = regexp.MustCompile(`^\d+\.\d+\.\d+`)

// skillNameFromPath extracts "<plugin>:<slug>" (or "<slug>" when no plugin directory precedes skills/)
// when p points to a skill's SKILL.md file; returns "" otherwise.
func skillNameFromPath(p string) string {
	s := filepath.ToSlash(strings.TrimSpace(p))
	if s == "" || filepath.Base(s) != "SKILL.md" {
		return ""
	}
	dir := filepath.ToSlash(filepath.Dir(s))
	var before, after string
	if idx := strings.LastIndex(dir, "/skills/"); idx >= 0 {
		before = dir[:idx]
		after = dir[idx+len("/skills/"):]
	} else if rest, ok := strings.CutPrefix(dir, "skills/"); ok {
		after = rest
	} else {
		return ""
	}
	after = strings.Trim(after, "/")
	if after == "" {
		return ""
	}
	parts := strings.Split(after, "/")
	slug := parts[len(parts)-1]
	if slug == "" {
		return ""
	}
	plugin := ""
	if before != "" {
		bParts := strings.Split(strings.Trim(before, "/"), "/")
		for i := len(bParts) - 1; i >= 0; i-- {
			seg := bParts[i]
			if seg == "" || semverSeg.MatchString(seg) {
				continue
			}
			plugin = seg
			break
		}
	}
	if plugin != "" {
		return plugin + ":" + slug
	}
	return slug
}

func agyParam(params map[string]any, keys ...string) string {
	if params == nil {
		return ""
	}
	for _, k := range keys {
		if v := str(params[k]); v != "" {
			return v
		}
	}
	return ""
}

// readAgyStream reads an `agy --output-format stream-json` event stream into the unified Session shape.
func readAgyStream(path, text string, events []*claudestream.AgyEvent, d Deps, scope PluginScope) Session {
	a := analysis{
		scope: scope, matchers: scope.matchers(), refFiles: d.refFiles,
		pluginFiles: map[string]int{}, agents: map[string]int{},
		toolCalls: map[string]int{}, toolErrors: map[string]int{},
		skills: map[string]int{}, references: map[string]int{},
		dynaCalls: map[string]int{}, dynaErrors: map[string]int{},
		bypass: map[string]int{},
	}

	var steps []*agyStep
	byIndex := map[int]*agyStep{}
	var result *claudestream.AgyResult
	defaultModel := ""

	for _, ev := range events {
		if a.sessionID == "" && ev.ConversationID != "" {
			a.sessionID = ev.ConversationID
		}
		switch ev.Event {
		case "init":
			if ev.Init != nil {
				if a.cwd == "" {
					a.cwd = ev.Init.CWD
				}
				if defaultModel == "" && ev.Init.Model != "" {
					defaultModel = ev.Init.Model
				}
			}
		case "step_update":
			su := ev.StepUpdate
			if su == nil {
				continue
			}
			if a.sessionID == "" && su.ConversationID != "" {
				a.sessionID = su.ConversationID
			}
			if defaultModel == "" && su.Model != "" {
				defaultModel = su.Model
			}
			var st *agyStep
			if su.StepIndex != nil {
				st = byIndex[*su.StepIndex]
				if st == nil {
					st = &agyStep{}
					byIndex[*su.StepIndex] = st
					steps = append(steps, st)
				}
			} else {
				st = &agyStep{}
				steps = append(steps, st)
			}
			if su.StepType != "" {
				st.stepType = su.StepType
			}
			if su.State != "" {
				st.state = su.State
			}
			if name := su.ToolNameOf(); name != "" {
				st.toolName = name
			}
			if su.ToolInfo != nil {
				if len(su.ToolInfo.Parameters) > 0 {
					st.params = su.ToolInfo.Parameters
				}
				if su.ToolInfo.Error != "" {
					st.toolError = su.ToolInfo.Error
				}
			}
			if su.DurationSeconds != nil {
				st.durSec = *su.DurationSeconds
			}
			if su.Usage != nil {
				st.usage = su.Usage
			}
			if su.Model != "" {
				st.model = su.Model
			}
		case "result":
			if ev.Result != nil {
				result = ev.Result
				if a.sessionID == "" && result.ConversationID != "" {
					a.sessionID = result.ConversationID
				}
				if defaultModel == "" && result.Model != "" {
					defaultModel = result.Model
				}
			}
		}
	}

	var stepDurationMS int64
	subagentCount := 0
	responseCount := 0

	for _, st := range steps {
		if st.durSec > 0 {
			stepDurationMS += int64(math.Round(st.durSec * 1000))
		}
		switch st.stepType {
		case "tool":
			name := st.toolName
			if name == "" {
				name = "unknown"
			}
			a.toolCalls[name]++
			dynaKey := ""
			switch name {
			case "read_file", "view_file":
				p := agyParam(st.params, "Path", "AbsolutePath", "path", "file_path")
				if p != "" {
					for _, rel := range a.scope.filesOf(a.matchers, "Read", map[string]any{"file_path": p}) {
						a.pluginFiles[rel]++
					}
					for _, ref := range referencesIn(p) {
						a.references[ref]++
					}
					if skill := skillNameFromPath(p); skill != "" {
						a.loadSkill(skill)
					}
				}
			case "run_command":
				cmd := agyParam(st.params, "CommandLine", "command_line", "command")
				if cmd != "" {
					for _, rel := range a.scope.filesOf(a.matchers, "Bash", map[string]any{"command": cmd}) {
						a.pluginFiles[rel]++
					}
					seen := map[string]bool{}
					for _, ref := range append(referencesIn(cmd), referenceGlobsIn(cmd, a.refFiles)...) {
						if !seen[ref] {
							seen[ref] = true
							a.references[ref]++
						}
					}
					for _, key := range bypass.Hits(bypass.Bare(cmd)) {
						a.bypass[key]++
					}
					if dynaKey = dynaKeyOf(cmd); dynaKey != "" {
						a.dynaCalls[dynaKey]++
					}
				}
			case "invoke_subagent":
				subagentCount++
				if agentType := agyParam(st.params, "TypeName", "type_name", "subagent_type"); agentType != "" && !a.scope.empty() {
					a.agents[agentType]++
				}
			}

			stateUpper := strings.ToUpper(st.state)
			switch {
			case stateUpper == "REJECTED" || stateUpper == "CANCELLED":
				a.rejected++
			case stateUpper == "ERROR" || stateUpper == "FAILED" || st.toolError != "":
				a.toolErrors[name]++
				if dynaKey != "" {
					a.dynaErrors[dynaKey]++
				}
			}
		case "agent_response":
			responseCount++
			if st.usage != nil {
				m := st.model
				if m == "" {
					m = defaultModel
				}
				a.replies = append(a.replies, &reply{
					model: m,
					u: usageSum{
						Input:      st.usage.InputTokens,
						CacheRead:  st.usage.CacheReadTokens,
						CacheWrite: st.usage.CacheWriteTokens,
						Output:     st.usage.OutputTokens,
					},
				})
			}
		}
	}

	if a.sessionID == "" {
		a.sessionID = sessionIDOfFile(path)
	}
	a.human, a.humanAt = 0, nil
	if result != nil && result.DurationSeconds != nil {
		a.wall = int64(math.Round(*result.DurationSeconds * 1000))
	} else {
		a.wall = stepDurationMS
	}
	a.agent = a.wall

	s := build(a, nil, subagentCount, []string{text}, d)
	if result != nil && result.NumTurns != nil && *result.NumTurns > 0 {
		s.Turns = int(*result.NumTurns)
	} else if s.Turns == 0 && responseCount > 0 {
		s.Turns = responseCount
	}
	if s.Model == "" && defaultModel != "" {
		s.Model = defaultModel
		s.Models = []string{defaultModel}
	}

	s.OutputTokensFrom = OutputFromReplies
	if result != nil && result.Usage != nil {
		s.Tokens.Output = result.Usage.OutputTokens
		s.Subagents.Tokens.Output = nil
		s.OutputTokensFrom = OutputFromResult
		if len(a.replies) == 0 {
			s.Tokens.Input = result.Usage.InputTokens
			s.Tokens.CacheRead = result.Usage.CacheReadTokens
			s.Tokens.CacheWrite = result.Usage.CacheWriteTokens
		}
	}
	// agy stream-json does not report USD cost.
	s.CostUSD = nil
	s.Subagents.CostUSD = nil
	return s
}
