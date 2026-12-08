package trace

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Claude Code 2.1.327 puts a timestamp on the assistant and user events (not on the init event, which comes first),
// so a stream's own timestamps miss the time before the first reply; the result event's duration_ms is the whole run.
func TestTheResultsDurationBeatsTheEventsTimestampsAndWithoutAResultTheirSpanIsTheTime(t *testing.T) {
	timed := func(final rec) string {
		steps := []step{asStep(amsg("m1", opus, usage(1, 1, 1, 1)), ""), asStep(amsg("m2", opus, usage(1, 1, 1, 1)), "")}
		var b strings.Builder
		b.WriteString(`{"type":"system","subtype":"init","session_id":"s1"}` + "\n")
		for i, st := range steps {
			line, _ := json.Marshal(rec{"type": st.typ, "session_id": "s1", "parent_tool_use_id": nil, "message": st.msg, "timestamp": fmt.Sprintf("2026-01-01T00:00:0%dZ", 3+2*i)})
			b.Write(line)
			b.WriteByte('\n')
		}
		if final != nil {
			line, _ := json.Marshal(final)
			b.Write(line)
		}
		return b.String()
	}
	withResult := readStreamText(t, timed(rec{"type": "result", "session_id": "s1", "duration_ms": 9000}))
	if withResult.WallMS != 9000 || withResult.AgentMS != 9000 {
		t.Fatalf("wall %d, agent %d", withResult.WallMS, withResult.AgentMS)
	}
	cut := readStreamText(t, timed(nil))
	if cut.WallMS != 2000 || cut.AgentMS != 2000 {
		t.Fatalf("wall %d, agent %d", cut.WallMS, cut.AgentMS)
	}
}
