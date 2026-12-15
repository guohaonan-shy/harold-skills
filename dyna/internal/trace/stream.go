package trace

import (
	"path/filepath"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/claudestream"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/retro"
)

// The other format a log comes in: the event stream of `claude -p --output-format stream-json --verbose`, which the
// replay runner leaves behind. Its events are read by claudestream (the one reader of that format); here each event
// is put in the shape of a session log's record, so the one pass over records (analyze) gives both formats the same
// fields.
//
// What differs from a session log:
//   - a sub-agent's events are in the same file, told by a parent_tool_use_id, and are read as a subagent log would be;
//   - the wall time is the result event's duration_ms, and the agent time is the same: a headless run waits for no human;
//   - nobody types in a headless run: human_messages is 0;
//   - the result event says what the whole run cost, which beats the price table.

var streamTypes = map[string]bool{"system": true, "assistant": true, "user": true, "result": true}

// streamEvents is the events of text when it is an event stream, nil when it is not: some event is of a type the
// stream has and carries session_id (every event of a real run does, a run cut off by a timeout has no result
// event but still has those).
func streamEvents(text string) []*claudestream.Event {
	var events []*claudestream.Event
	found := false
	for line := range claudestream.Lines(strings.NewReader(text)) {
		ev := claudestream.ParseEvent(line)
		if ev == nil {
			continue
		}
		events = append(events, ev)
		if ev.SessionID != "" && streamTypes[ev.Type] {
			found = true
		}
	}
	if !found {
		return nil
	}
	return events
}

// recordOf is the session-log record an event stands for.
func recordOf(ev *claudestream.Event) retro.Record {
	r := retro.Record{"type": ev.Type, "isSidechain": ev.Subagent()}
	for k, v := range map[string]string{
		"subtype": ev.Subtype, "sessionId": ev.SessionID, "cwd": ev.CWD, "version": ev.ClaudeCodeVersion, "timestamp": ev.Timestamp,
	} {
		if v != "" {
			r[k] = v
		}
	}
	if m := ev.MessageObject(); m != nil {
		r["message"] = m
	}
	return r
}

// sessionIDOfFile is the id a log's file name gives, for a log whose records name none.
func sessionIDOfFile(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// readStream reads an event stream.
func readStream(path, text string, events []*claudestream.Event, d Deps, scope PluginScope) Session {
	var mainRecs, subRecs []retro.Record
	subagents := map[string]bool{}
	var result *claudestream.Event
	for _, ev := range events {
		switch {
		case ev.Type == "result":
			if !ev.Subagent() {
				result = ev
			}
		case !streamTypes[ev.Type]:
		case ev.Subagent():
			subRecs = append(subRecs, recordOf(ev))
			subagents[ev.ParentID()] = true
		default:
			mainRecs = append(mainRecs, recordOf(ev))
		}
	}

	main := analyze(mainRecs, false, scope, d.refFiles)
	if main.sessionID == "" {
		main.sessionID = sessionIDOfFile(path)
	}
	main.human, main.humanAt = 0, nil
	// Nobody is waited for in a headless run, so the agent time is the wall time. The result event's duration_ms is the
	// whole run; the events' own timestamps (Claude Code 2.1.327 puts one on the assistant and user events only, so the
	// time before the first reply is not in them) are the span for a run cut off before its result event.
	if result != nil && result.DurationMs != nil {
		main.wall = int64(*result.DurationMs)
	}
	main.agent = main.wall
	var subs []analysis
	if len(subRecs) > 0 {
		subs = append(subs, analyze(subRecs, true, scope, d.refFiles))
	}

	s := build(main, subs, len(subagents), []string{text}, d)
	// The output of a reply in the stream is a snapshot from when the reply began, with most of it not yet counted (two
	// real runs: 43 against 2,956, and 1,109 against 116,032). The result event's per-model summary is the whole run
	// and is exact; the input and cache counts of the replies agree with it, so they stay. A run cut off before its
	// result event has only the replies, and its output is too small.
	s.OutputTokensFrom = OutputFromReplies
	if result != nil {
		if out, ok := result.ModelOutputTokens(); ok {
			s.Tokens.Output = out
			s.Subagents.Tokens.Output = nil
			s.OutputTokensFrom = OutputFromResult
		}
	}
	if result != nil && result.TotalCostUSD != nil {
		c := *result.TotalCostUSD
		s.CostUSD = &c
		s.Subagents.CostUSD = nil
		s.UnpricedModels = []string{}
	}
	return s
}
