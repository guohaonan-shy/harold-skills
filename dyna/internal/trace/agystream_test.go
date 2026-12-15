package trace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func agyJSONL(events ...map[string]any) string {
	var b strings.Builder
	for _, e := range events {
		line, _ := json.Marshal(e)
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func agyTool(index int, state, name string, params map[string]any, errMsg string) map[string]any {
	info := map[string]any{
		"name":       name,
		"parameters": params,
	}
	if errMsg != "" {
		info["error"] = errMsg
	}
	return map[string]any{
		"event": "step_update",
		"step_update": map[string]any{
			"conversation_id":  "agy-sess-1",
			"step_index":       index,
			"state":            state,
			"step_type":        "tool",
			"tool_name":        name,
			"duration_seconds": 0.25,
			"tool_info":        info,
		},
	}
}

func TestReadAgyStreamMapsFilesCommandsSkillsSubagentsTurnsDurationAndTokens(t *testing.T) {
	root := t.TempDir()
	pluginRoot := filepath.Join(root, ".agents", "plugins", "idea-loop")
	refRel := "skills/engineering/implement/references/a.md"
	globRefRel := "skills/engineering/demo/references/b.md"
	skillRel := "skills/productivity/grill/SKILL.md"
	for _, rel := range []string{refRel, globRefRel, skillRel, "agents/implementer.md"} {
		full := filepath.Join(pluginRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	streamText := agyJSONL(
		map[string]any{
			"event":           "init",
			"conversation_id": "agy-sess-1",
			"init": map[string]any{
				"cwd":   "/Users/h/orca/workspaces/harold-skills/778-eval-agy-harness",
				"model": "gemini-3-pro",
			},
		},
		// ACTIVE + DONE for same step_index must only count once
		agyTool(1, "ACTIVE", "read_file", map[string]any{"Path": filepath.Join(pluginRoot, filepath.FromSlash(skillRel))}, ""),
		agyTool(1, "DONE", "read_file", map[string]any{"Path": filepath.Join(pluginRoot, filepath.FromSlash(skillRel))}, ""),
		// view_file reading a reference file
		agyTool(2, "DONE", "view_file", map[string]any{"Path": filepath.Join(pluginRoot, filepath.FromSlash(refRel))}, ""),
		// run_command with glob matching plugin file & reference
		agyTool(3, "DONE", "run_command", map[string]any{"CommandLine": "cat idea-loop/skills/engineering/*/references/*.md"}, ""),
		// run_command calling dyna that errors
		agyTool(4, "ERROR", "run_command", map[string]any{"CommandLine": "dyna issues show 778"}, "exit status 1"),
		// invoke_subagent
		agyTool(5, "ACTIVE", "invoke_subagent", map[string]any{"TypeName": "implementer"}, ""),
		agyTool(5, "DONE", "invoke_subagent", map[string]any{"TypeName": "implementer"}, ""),
		// agent_response steps
		map[string]any{
			"event": "step_update",
			"step_update": map[string]any{
				"conversation_id":  "agy-sess-1",
				"step_index":       6,
				"state":            "ACTIVE",
				"step_type":        "agent_response",
				"text_delta":       "part 1",
				"duration_seconds": 1.0,
			},
		},
		map[string]any{
			"event": "step_update",
			"step_update": map[string]any{
				"conversation_id":  "agy-sess-1",
				"step_index":       6,
				"state":            "DONE",
				"step_type":        "agent_response",
				"text_delta":       "part 2",
				"duration_seconds": 2.0,
				"usage": map[string]any{
					"input_tokens":      1000,
					"cache_read_tokens": 200,
					"output_tokens":     30,
				},
			},
		},
		map[string]any{
			"event": "step_update",
			"step_update": map[string]any{
				"conversation_id":  "agy-sess-1",
				"step_index":       7,
				"state":            "DONE",
				"step_type":        "agent_response",
				"duration_seconds": 1.5,
				"usage": map[string]any{
					"input_tokens":      2000,
					"cache_read_tokens": 400,
					"output_tokens":     50,
				},
			},
		},
		map[string]any{
			"event": "result",
			"result": map[string]any{
				"conversation_id":  "agy-sess-1",
				"status":           "SUCCESS",
				"response":         "done",
				"duration_seconds": 4.83,
				"num_turns":        2,
				"usage": map[string]any{
					"input_tokens":      3000,
					"cache_read_tokens": 600,
					"output_tokens":     120,
				},
			},
		},
	)

	path := filepath.Join(t.TempDir(), "agy.stream.jsonl")
	if err := os.WriteFile(path, []byte(streamText), 0o644); err != nil {
		t.Fatal(err)
	}
	scope, err := NewPluginScope([]string{pluginRoot}, []string{"idea-loop"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := ReadSessionWith(path, Deps{refFiles: []string{refRel, globRefRel}}, scope)
	if err != nil {
		t.Fatalf("ReadSessionWith failed: %v", err)
	}

	if s.SessionID != "agy-sess-1" {
		t.Errorf("SessionID = %q, want agy-sess-1", s.SessionID)
	}
	if s.Project != "harold-skills" || s.Issue == nil || *s.Issue != 778 {
		t.Errorf("project/issue = %q/%v, want harold-skills/778", s.Project, s.Issue)
	}
	if s.Model != "gemini-3-pro" {
		t.Errorf("Model = %q, want gemini-3-pro", s.Model)
	}
	if s.Turns != 2 || s.HumanMessages != 0 {
		t.Errorf("Turns=%d HumanMessages=%d, want 2/0", s.Turns, s.HumanMessages)
	}
	if s.WallMS != 4830 || s.AgentMS != 4830 {
		t.Errorf("WallMS=%d AgentMS=%d, want 4830", s.WallMS, s.AgentMS)
	}
	if s.OutputTokensFrom != OutputFromResult {
		t.Errorf("OutputTokensFrom = %q, want %q", s.OutputTokensFrom, OutputFromResult)
	}
	wantTokens := Tokens{Input: 3000, CacheRead: 600, CacheWrite: 0, Output: 120}
	if s.Tokens != wantTokens {
		t.Errorf("Tokens = %+v, want %+v", s.Tokens, wantTokens)
	}
	if s.Context.Peak != 2400 || s.Context.Mean != 1800 {
		t.Errorf("Context = %+v, want peak=2400 mean=1800", s.Context)
	}
	if s.CostUSD != nil {
		t.Errorf("CostUSD = %v, want nil", *s.CostUSD)
	}
	if want := map[string]int{skillRel: 1, refRel: 2, globRefRel: 1}; !reflect.DeepEqual(s.PluginFiles, want) {
		t.Errorf("PluginFiles = %v, want %v", s.PluginFiles, want)
	}
	if want := map[string]int{refRel: 2, globRefRel: 1}; !reflect.DeepEqual(s.References, want) {
		t.Errorf("References = %v, want %v", s.References, want)
	}
	if want := map[string]int{"idea-loop:grill": 1}; !reflect.DeepEqual(s.Skills, want) {
		t.Errorf("Skills = %v, want %v", s.Skills, want)
	}
	if want := []string{"idea-loop:grill"}; !reflect.DeepEqual(s.SkillOrder, want) {
		t.Errorf("SkillOrder = %v, want %v", s.SkillOrder, want)
	}
	if want := map[string]int{"implementer": 1}; !reflect.DeepEqual(s.Agents, want) {
		t.Errorf("Agents = %v, want %v", s.Agents, want)
	}
	if s.Subagents.Count != 1 {
		t.Errorf("Subagents.Count = %d, want 1", s.Subagents.Count)
	}
	if want := map[string]int{"read_file": 1, "view_file": 1, "run_command": 2, "invoke_subagent": 1}; !reflect.DeepEqual(s.ToolCalls, want) {
		t.Errorf("ToolCalls = %v, want %v", s.ToolCalls, want)
	}
	if want := map[string]int{"run_command": 1}; !reflect.DeepEqual(s.ToolErrors, want) {
		t.Errorf("ToolErrors = %v, want %v", s.ToolErrors, want)
	}
	if s.Dyna.Calls["issues show"] != 1 || s.Dyna.Errors["issues show"] != 1 {
		t.Errorf("Dyna = %+v", s.Dyna)
	}
}

func TestReadAgyStreamWithoutResultUsesRepliesAndStepDurations(t *testing.T) {
	streamText := agyJSONL(
		map[string]any{"event": "init", "conversation_id": "cut-1", "init": map[string]any{"cwd": "/tmp"}},
		agyTool(1, "ACTIVE", "read_file", map[string]any{"Path": "/tmp/foo/skills/grill/SKILL.md"}, ""),
		map[string]any{
			"event": "step_update",
			"step_update": map[string]any{
				"conversation_id":  "cut-1",
				"step_index":       2,
				"state":            "DONE",
				"step_type":        "agent_response",
				"duration_seconds": 1.2,
				"usage": map[string]any{
					"input_tokens":  500,
					"output_tokens": 40,
				},
			},
		},
	)
	path := filepath.Join(t.TempDir(), "cut.jsonl")
	if err := os.WriteFile(path, []byte(streamText), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := ReadSession(path, Deps{})
	if err != nil {
		t.Fatalf("ReadSession failed: %v", err)
	}
	if s.Turns != 1 || s.Tokens.Output != 40 || s.OutputTokensFrom != OutputFromReplies {
		t.Errorf("Turns=%d Output=%d From=%q", s.Turns, s.Tokens.Output, s.OutputTokensFrom)
	}
	if s.WallMS != 1450 || s.AgentMS != 1450 {
		t.Errorf("WallMS=%d AgentMS=%d, want 1450", s.WallMS, s.AgentMS)
	}
	if s.Skills["foo:grill"] != 1 {
		t.Errorf("Skills = %v, want foo:grill=1", s.Skills)
	}
	if len(s.Agents) != 0 {
		t.Errorf("Agents without scope should be empty, got %v", s.Agents)
	}
}

func TestSkillNameFromPathCoversPluginCacheWorkspaceAndPlainPaths(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"/tmp/p/.agents/plugins/idea-loop/skills/productivity/grill/SKILL.md", "idea-loop:grill"},
		{"/Users/h/.claude/plugins/cache/harold-skills/idea-loop/0.1.0/skills/engineering/implement/SKILL.md", "idea-loop:implement"},
		{"/tmp/work/idea-loop/skills/grill/SKILL.md", "idea-loop:grill"},
		{"skills/grill/SKILL.md", "grill"},
		{"/tmp/p/.agents/plugins/idea-loop/skills/productivity/grill/references/a.md", ""},
		{"/tmp/p/README.md", ""},
	}
	for _, tc := range cases {
		if got := skillNameFromPath(tc.path); got != tc.want {
			t.Errorf("skillNameFromPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}
