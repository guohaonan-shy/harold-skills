package trace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func codexJSONL(events ...map[string]any) string {
	var b strings.Builder
	for _, e := range events {
		line, _ := json.Marshal(e)
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func TestReadCodexStreamMapsToolsSkillsReferencesDynaBypassSubagentsTokensAndFiltersHookWarning(t *testing.T) {
	root := t.TempDir()
	pluginRoot := filepath.Join(root, ".codex", "plugins", "cache", "harold-skills", "idea-loop", "0.1.0")
	skillRel := "skills/productivity/evidence/SKILL.md"
	skill2Rel := "skills/engineering/implement/SKILL.md"
	refRel := "skills/engineering/implement/references/a.md"
	globRefRel := "skills/engineering/demo/references/b.md"
	for _, rel := range []string{skillRel, skill2Rel, refRel, globRefRel} {
		full := filepath.Join(pluginRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	streamText := codexJSONL(
		map[string]any{"type": "thread.started", "thread_id": "codex-sess-1"},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":      "item_warn",
				"type":    "error",
				"message": "`--dangerously-bypass-hook-trust` is enabled. Enabled hooks may run without review for this invocation.",
			},
		},
		map[string]any{"type": "turn.started"},
		map[string]any{
			"type": "item.started",
			"item": map[string]any{
				"id":      "item_1",
				"type":    "command_execution",
				"command": "/bin/zsh -lc 'cat " + filepath.Join(pluginRoot, filepath.FromSlash(skillRel)) + "'",
				"status":  "in_progress",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "item_1",
				"type":      "command_execution",
				"command":   "/bin/zsh -lc 'cat " + filepath.Join(pluginRoot, filepath.FromSlash(skillRel)) + "'",
				"exit_code": 0,
				"status":    "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "item_2",
				"type":      "command_execution",
				"command":   "/bin/zsh -lc 'sed -n 1,50p idea-loop/" + skill2Rel + " && cat idea-loop/skills/engineering/*/references/*.md'",
				"exit_code": 0,
				"status":    "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "item_3",
				"type":      "command_execution",
				"command":   "dyna issues show 780",
				"exit_code": 1,
				"status":    "failed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "item_4",
				"type":      "command_execution",
				"command":   "gh issue view 780",
				"exit_code": 0,
				"status":    "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":   "item_5",
				"type": "file_change",
				"changes": []map[string]any{
					{"path": "foo.go", "kind": "update"},
				},
				"status": "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":     "item_6",
				"type":   "mcp_tool_call",
				"server": "mobbin",
				"tool":   "search_screens",
				"status": "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":     "item_7",
				"type":   "collab_tool_call",
				"tool":   "spawn_agent",
				"status": "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":   "item_8",
				"type": "agent_message",
				"text": "done",
			},
		},
		map[string]any{
			"type": "turn.completed",
			"usage": map[string]any{
				"input_tokens":             1000,
				"cached_input_tokens":      200,
				"cache_write_input_tokens": 50,
				"output_tokens":            40,
			},
		},
		map[string]any{"type": "turn.started"},
		map[string]any{
			"type": "turn.completed",
			"usage": map[string]any{
				"input_tokens":             2000,
				"cached_input_tokens":      400,
				"cache_write_input_tokens": 100,
				"output_tokens":            60,
			},
		},
	)

	path := filepath.Join(t.TempDir(), "codex.stream.jsonl")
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

	if s.SessionID != "codex-sess-1" {
		t.Errorf("SessionID = %q, want codex-sess-1", s.SessionID)
	}
	if s.Turns != 2 || s.HumanMessages != 0 {
		t.Errorf("Turns=%d HumanMessages=%d, want 2/0", s.Turns, s.HumanMessages)
	}
	wantTokens := Tokens{Input: 3000, CacheRead: 600, CacheWrite: 150, Output: 100}
	if s.Tokens != wantTokens {
		t.Errorf("Tokens = %+v, want %+v", s.Tokens, wantTokens)
	}
	if s.CostUSD != nil {
		t.Errorf("CostUSD = %v, want nil", *s.CostUSD)
	}
	if s.Subagents.CostUSD != nil {
		t.Errorf("Subagents.CostUSD = %v, want nil", *s.Subagents.CostUSD)
	}
	if s.Subagents.Count != 1 {
		t.Errorf("Subagents.Count = %d, want 1", s.Subagents.Count)
	}
	wantPluginFiles := map[string]int{
		skillRel:   1,
		skill2Rel:  1,
		refRel:     1,
		globRefRel: 1,
	}
	if !reflect.DeepEqual(s.PluginFiles, wantPluginFiles) {
		t.Errorf("PluginFiles = %v, want %v", s.PluginFiles, wantPluginFiles)
	}
	wantRefs := map[string]int{refRel: 1, globRefRel: 1}
	if !reflect.DeepEqual(s.References, wantRefs) {
		t.Errorf("References = %v, want %v", s.References, wantRefs)
	}
	wantSkills := map[string]int{"idea-loop:evidence": 1, "idea-loop:implement": 1}
	if !reflect.DeepEqual(s.Skills, wantSkills) {
		t.Errorf("Skills = %v, want %v", s.Skills, wantSkills)
	}
	wantOrder := []string{"idea-loop:evidence", "idea-loop:implement"}
	if !reflect.DeepEqual(s.SkillOrder, wantOrder) {
		t.Errorf("SkillOrder = %v, want %v", s.SkillOrder, wantOrder)
	}
	wantTools := map[string]int{
		"command_execution":           4,
		"file_change":                 1,
		"mcp__mobbin__search_screens": 1,
		"spawn_agent":                 1,
	}
	if !reflect.DeepEqual(s.ToolCalls, wantTools) {
		t.Errorf("ToolCalls = %v, want %v", s.ToolCalls, wantTools)
	}
	wantToolErrors := map[string]int{"command_execution": 1}
	if !reflect.DeepEqual(s.ToolErrors, wantToolErrors) {
		t.Errorf("ToolErrors = %v, want %v", s.ToolErrors, wantToolErrors)
	}
	if s.Dyna.Calls["issues show"] != 1 || s.Dyna.Errors["issues show"] != 1 {
		t.Errorf("Dyna = %+v", s.Dyna)
	}
	if s.Bypass["gh issue view"] != 1 {
		t.Errorf("Bypass = %v, want gh issue view=1", s.Bypass)
	}
}

func TestReadCodexStreamWithoutScopeStillDetectsSkillAndNonHookErrors(t *testing.T) {
	streamText := codexJSONL(
		map[string]any{"type": "thread.started", "thread_id": "codex-no-scope"},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":      "w1",
				"type":    "error",
				"message": "`--dangerously-bypass-hook-trust` is enabled. Enabled hooks may run without review for this invocation.",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":      "e1",
				"type":    "error",
				"message": "something actually failed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "c1",
				"type":      "command_execution",
				"command":   `cat "/tmp/idea-loop/skills/productivity/grill/SKILL.md"`,
				"exit_code": 0,
				"status":    "completed",
			},
		},
		map[string]any{"type": "turn.started"},
	)
	path := filepath.Join(t.TempDir(), "codex-noscp.jsonl")
	if err := os.WriteFile(path, []byte(streamText), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := ReadSession(path, Deps{})
	if err != nil {
		t.Fatalf("ReadSession failed: %v", err)
	}
	if s.SessionID != "codex-no-scope" {
		t.Errorf("SessionID = %q", s.SessionID)
	}
	if s.Turns != 1 {
		t.Errorf("Turns = %d, want 1", s.Turns)
	}
	if want := map[string]int{"idea-loop:grill": 1}; !reflect.DeepEqual(s.Skills, want) {
		t.Errorf("Skills = %v, want %v", s.Skills, want)
	}
	if want := map[string]int{"error": 1}; !reflect.DeepEqual(s.ToolErrors, want) {
		t.Errorf("ToolErrors = %v, want %v", s.ToolErrors, want)
	}
}

func TestReadCodexStreamUnwrapsShellWrapperForCdAndVarReadsAndMarksInferredSkills(t *testing.T) {
	root := t.TempDir()
	pluginRoot := filepath.Join(root, ".codex", "plugins", "cache", "harold-skills", "idea-loop", "0.1.0")
	skillRel := "skills/engineering/implement/SKILL.md"
	refRel := "skills/engineering/implement/references/stop-and-resume.md"
	demoSkillRel := "skills/engineering/demo/SKILL.md"
	demoRefRel := "skills/engineering/demo/references/b.md"
	for _, rel := range []string{skillRel, refRel, demoSkillRel, demoRefRel} {
		full := filepath.Join(pluginRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	streamText := codexJSONL(
		map[string]any{"type": "thread.started", "thread_id": "codex-wrap-1"},
		map[string]any{"type": "turn.started"},
		map[string]any{
			"type": "item.started",
			"item": map[string]any{
				"id":      "item_1",
				"type":    "command_execution",
				"command": "/bin/zsh -lc 'cd " + pluginRoot + "/skills/engineering && cat implement/references/stop-and-resume.md'",
				"status":  "in_progress",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "item_1",
				"type":      "command_execution",
				"command":   "/bin/zsh -lc 'cd " + pluginRoot + "/skills/engineering && cat implement/references/stop-and-resume.md'",
				"exit_code": 0,
				"status":    "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "item_2",
				"type":      "command_execution",
				"command":   "/bin/bash -c 'S=" + pluginRoot + "/skills/engineering; cat $S/implement/SKILL.md'",
				"exit_code": 0,
				"status":    "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "item_3",
				"type":      "command_execution",
				"command":   "/bin/zsh -lc 'cd " + pluginRoot + "/skills/engineering && cat demo/references/b.md'",
				"exit_code": 0,
				"status":    "completed",
			},
		},
		map[string]any{
			"type": "item.completed",
			"item": map[string]any{
				"id":        "item_4",
				"type":      "command_execution",
				"command":   "/bin/bash -lc 'S=" + pluginRoot + "/skills; cat ${S}/engineering/demo/SKILL.md'",
				"exit_code": 0,
				"status":    "completed",
			},
		},
		map[string]any{
			"type":  "turn.completed",
			"usage": map[string]any{"input_tokens": 100, "output_tokens": 20},
		},
	)

	path := filepath.Join(t.TempDir(), "codex-wrap.jsonl")
	if err := os.WriteFile(path, []byte(streamText), 0o644); err != nil {
		t.Fatal(err)
	}
	scope, err := NewPluginScope([]string{pluginRoot}, []string{"idea-loop"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := ReadSessionWith(path, Deps{}, scope)
	if err != nil {
		t.Fatalf("ReadSessionWith failed: %v", err)
	}

	wantFiles := map[string]int{
		skillRel:     1,
		refRel:       1,
		demoSkillRel: 1,
		demoRefRel:   1,
	}
	if !reflect.DeepEqual(s.PluginFiles, wantFiles) {
		t.Errorf("PluginFiles = %v, want %v", s.PluginFiles, wantFiles)
	}
	wantSkills := map[string]int{"idea-loop:implement": 1, "idea-loop:demo": 1}
	if !reflect.DeepEqual(s.Skills, wantSkills) {
		t.Errorf("Skills = %v, want %v", s.Skills, wantSkills)
	}
	if !reflect.DeepEqual(s.InferredSkills, wantSkills) {
		t.Errorf("InferredSkills = %v, want %v", s.InferredSkills, wantSkills)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "inferred_skills") || strings.Contains(string(raw), "InferredSkills") {
		t.Errorf("Session JSON leaked InferredSkills: %s", raw)
	}
}
