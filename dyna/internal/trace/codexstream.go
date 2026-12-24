package trace

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/bypass"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
)

func codexStreamEvents(text string) []*claudestream.CodexEvent {
	var events []*claudestream.CodexEvent
	for line := range claudestream.Lines(strings.NewReader(text)) {
		ev := claudestream.ParseCodexEvent(line)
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

var skillPathInCommand = regexp.MustCompile(before + `([^\s'"` + "`" + `;|&<>()*?$\\{}\[\]!]*SKILL\.md)`)

func skillsInCommand(cmd string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range skillPathInCommand.FindAllStringSubmatch(cmd, -1) {
		p := strings.TrimRight(m[1], ".,:")
		if skill := skillNameFromPath(p); skill != "" && !seen[skill] {
			seen[skill] = true
			out = append(out, skill)
		}
	}
	return out
}

func skillNameFromScopeRel(rel string, scope PluginScope) string {
	if filepath.Base(filepath.ToSlash(rel)) != "SKILL.md" {
		return ""
	}
	slug := skillNameFromPath(rel)
	if slug == "" || strings.Contains(slug, ":") {
		return slug
	}
	if len(scope.RelDirs) > 0 {
		base := filepath.Base(filepath.ToSlash(scope.RelDirs[0]))
		if base != "" && base != "." {
			return base + ":" + slug
		}
	}
	for _, r := range scope.Roots {
		parts := strings.Split(strings.Trim(filepath.ToSlash(r), "/"), "/")
		for i := len(parts) - 1; i >= 0; i-- {
			seg := parts[i]
			if seg == "" || semverSeg.MatchString(seg) {
				continue
			}
			return seg + ":" + slug
		}
	}
	return slug
}

func codexItemError(item *claudestream.CodexItem) bool {
	if item == nil {
		return false
	}
	if item.ExitCode != nil && *item.ExitCode != 0 {
		return true
	}
	if claudestream.CodexErrorText(item.Error) != "" {
		return true
	}
	st := strings.ToLower(strings.TrimSpace(item.Status))
	return st == "failed" || st == "error"
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func readCodexStream(path, text string, events []*claudestream.CodexEvent, d Deps, scope PluginScope) Session {
	a := analysis{
		scope: scope, matchers: scope.matchers(), refFiles: d.refFiles,
		pluginFiles: map[string]int{}, agents: map[string]int{},
		toolCalls: map[string]int{}, toolErrors: map[string]int{},
		skills: map[string]int{}, references: map[string]int{},
		dynaCalls: map[string]int{}, dynaErrors: map[string]int{},
		bypass: map[string]int{},
	}

	var items []*claudestream.CodexItem
	byID := map[string]int{}
	turnsStarted := 0
	turnsCompleted := 0

	for _, ev := range events {
		switch ev.Type {
		case "thread.started":
			if a.sessionID == "" && ev.ThreadID != "" {
				a.sessionID = ev.ThreadID
			}
		case "turn.started":
			turnsStarted++
		case "item.started", "item.updated", "item.completed":
			if ev.Item == nil {
				continue
			}
			if ev.Item.ID != "" {
				if idx, ok := byID[ev.Item.ID]; ok {
					items[idx] = ev.Item
					continue
				}
				byID[ev.Item.ID] = len(items)
			}
			items = append(items, ev.Item)
		case "turn.completed":
			turnsCompleted++
			if ev.Usage != nil {
				a.replies = append(a.replies, &reply{
					u: usageSum{
						Input:      ev.Usage.InputTokens,
						CacheRead:  ev.Usage.CachedInputTokens,
						CacheWrite: ev.Usage.CacheWriteInputTokens,
						Output:     ev.Usage.OutputTokens,
					},
				})
			}
		}
	}

	subagentCount := 0
	for _, item := range items {
		switch item.Type {
		case "command_execution":
			a.toolCalls["command_execution"]++
			cmd := item.Command
			dynaKey := ""
			if cmd != "" {
				matchedPluginFiles := a.scope.filesOf(a.matchers, "Bash", map[string]any{"command": cmd})
				for _, rel := range matchedPluginFiles {
					a.pluginFiles[rel]++
				}
				seenSkills := map[string]bool{}
				for _, sk := range skillsInCommand(cmd) {
					seenSkills[sk] = true
					a.loadInferredSkill(sk)
				}
				for _, rel := range matchedPluginFiles {
					if sk := skillNameFromScopeRel(rel, a.scope); sk != "" && !seenSkills[sk] {
						seenSkills[sk] = true
						a.loadInferredSkill(sk)
					}
				}
				seenRefs := map[string]bool{}
				for _, ref := range append(referencesIn(cmd), referenceGlobsIn(cmd, a.refFiles)...) {
					if !seenRefs[ref] {
						seenRefs[ref] = true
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
			if codexItemError(item) {
				a.toolErrors["command_execution"]++
				if dynaKey != "" {
					a.dynaErrors[dynaKey]++
				}
			}
		case "file_change":
			a.toolCalls["file_change"]++
			if codexItemError(item) {
				a.toolErrors["file_change"]++
			}
		case "mcp_tool_call":
			name := claudestream.CodexMCPToolName(item)
			a.toolCalls[name]++
			if codexItemError(item) {
				a.toolErrors[name]++
			}
		case "collab_tool_call", "spawn_agent":
			name := firstNonEmptyStr(item.Tool, item.ToolName, item.Type)
			a.toolCalls[name]++
			subagentCount++
			if codexItemError(item) {
				a.toolErrors[name]++
			}
		case "error":
			msg := firstNonEmptyStr(item.Message, item.Text, claudestream.CodexErrorText(item.Error))
			if msg == "" || claudestream.IsCodexHookTrustWarning(msg) {
				continue
			}
			a.toolErrors["error"]++
		}
	}

	if a.sessionID == "" {
		a.sessionID = sessionIDOfFile(path)
	}
	a.human, a.humanAt = 0, nil

	s := build(a, nil, subagentCount, []string{text}, d)
	if turnsCompleted > 0 {
		s.Turns = turnsCompleted
	} else if s.Turns == 0 && turnsStarted > 0 {
		s.Turns = turnsStarted
	}
	s.OutputTokensFrom = OutputFromReplies
	// codex exec --json reports token usage only, without USD cost.
	s.CostUSD = nil
	s.Subagents.CostUSD = nil
	return s
}
