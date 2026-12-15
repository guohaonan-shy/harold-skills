package trace

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Samples for what a session loaded, read, called and detoured through (ticket 02). All made up; the shapes follow
// the real logs: a Skill tool_use carries input.skill, a Read carries input.file_path, a Bash carries input.command,
// and a slash command the human typed is a user record holding <command-name>.

func call(id, name string, input rec) rec {
	return rec{"type": "tool_use", "id": id, "name": name, "input": input}
}

func bash(id, command string) rec { return call(id, "Bash", rec{"command": command}) }

// loaded is a main-session record that shows idea-loop 0.2.0-beta.15 was loaded: the skill's own base directory.
func loaded() rec {
	r := said("2026-01-01T00:00:01Z", "Base directory for this skill: /h/.claude/plugins/cache/harold-skills/idea-loop/0.2.0-beta.15/skills/engineering/implement")
	r["isMeta"] = true
	return r
}

const plugin = "/h/.claude/plugins/cache/harold-skills/idea-loop/0.2.0-beta.15/"

func TestSkillToolCallsAndTheSlashCommandsTheHumanTypedAreBothCountedByName(t *testing.T) {
	slash := said("2026-01-01T00:00:00Z", "<command-message>grill</command-message>\n<command-name>/idea-loop:grill</command-name>\n<command-args>an idea</command-args>")
	s := session(t,
		slash,
		asst("m1", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 1), call("t1", "Skill", rec{"skill": "idea-loop:implement"}), call("t2", "Skill", rec{"skill": "idea-loop:implement", "args": "x"})),
		said("2026-01-01T00:00:03Z", "<command-name>/idea-loop:grill</command-name>"),
		said("2026-01-01T00:00:04Z", "<command-name>/clear</command-name>"),
		said("2026-01-01T00:00:05Z", "/tmp/x is a path I typed, not a command"),
	)
	want := map[string]int{"idea-loop:implement": 2, "idea-loop:grill": 2, "clear": 1}
	if !reflect.DeepEqual(s.Skills, want) {
		t.Fatalf("skills = %v", s.Skills)
	}
}

func TestAReferenceReadWithReadAndAgainInABashCommandCountsTwoAndCacheAndCheckoutPathsAreOneKey(t *testing.T) {
	key := "skills/engineering/issue-session/references/branch-and-pr.md"
	other := "skills/engineering/issue-session/references/other.md"
	third := "skills/design/uiux-design/references/design/motion.md"
	s := session(t,
		said("2026-01-01T00:00:00Z", "go"),
		loaded(),
		asst("m1", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 1),
			call("t1", "Read", rec{"file_path": plugin + key}),
			bash("t2", "sed -n '1,40p' /Users/h/work/idea-loop/"+key),
			bash("t3", "cat "+plugin+third+" "+plugin+third), // twice in one command is one read
			call("t4", "Read", rec{"file_path": "/work/app/README.md"}),
			bash("t5", "ls "+plugin+"skills/engineering/issue-session/references/"), // a directory, not a file
		),
	)
	want := map[string]int{key: 2, third: 1}
	if !reflect.DeepEqual(s.References, want) {
		t.Fatalf("references = %v", s.References)
	}
	if _, ok := s.References[other]; ok {
		t.Fatal("a reference nobody read is not in the map")
	}
}

func TestAHandWrittenGitPushInAChainIsABypassInASessionThatLoadedIdeaLoopAndNotADynaError(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "go"),
		loaded(),
		asst("m1", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 1), bash("t1", "cd x && git push && npm test")),
		toolResult("2026-01-01T00:00:03Z", "t1", "Exit code 1", true),
	)
	if !reflect.DeepEqual(s.Bypass, map[string]int{"git push": 1}) {
		t.Fatalf("bypass = %v", s.Bypass)
	}
	if len(s.Dyna.Errors) != 0 || len(s.Dyna.Calls) != 0 {
		t.Fatalf("a chained command is not a dyna call: %+v", s.Dyna)
	}
}

func TestTheSameGitPushInASessionWithoutAnIdeaLoopVersionIsNotCounted(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "go"),
		asst("m1", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 1), bash("t1", "cd x && git push && npm test")),
		toolResult("2026-01-01T00:00:03Z", "t1", "Exit code 1", true),
	)
	if s.PluginVersion != nil {
		t.Fatal("the sample must have no idea-loop version")
	}
	if s.Bypass == nil || len(s.Bypass) != 0 {
		t.Fatalf("bypass = %#v, want an empty object", s.Bypass)
	}
}

func TestASingleDynaCommandIsACallAndItsFailureAnError(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "go"),
		asst("m1", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 1),
			bash("t1", "dyna issues set /d/docs todo 5"),
			bash("t2", "~/.idea-loop/bin/dyna issues set /d/docs done 5"),
			bash("t3", "FOO=1 ../.tmp/dyna trace read x.jsonl"),
			bash("t4", "dyna issues show 5 | head -3"), // a pipeline is not one dyna command
			bash("t5", "dyna worktree"),                // a module without a subcommand
			bash("t6", "dyna"),
			bash("t7", "dyna issues set /d/docs todo 6"), // refused by the user
		),
		toolResult("2026-01-01T00:00:03Z", "t1", "不能翻", true),
		toolResult("2026-01-01T00:00:04Z", "t2", "ok", false),
		toolResult("2026-01-01T00:00:05Z", "t3", "ok", false),
		toolResult("2026-01-01T00:00:06Z", "t4", "boom", true),
		toolResult("2026-01-01T00:00:07Z", "t5", "ok", false),
		toolResult("2026-01-01T00:00:08Z", "t6", "ok", false),
		toolResult("2026-01-01T00:00:09Z", "t7", "The user doesn't want to proceed with this tool use. The tool use was rejected", true),
	)
	if want := map[string]int{"issues set": 3, "trace read": 1, "worktree": 1}; !reflect.DeepEqual(s.Dyna.Calls, want) {
		t.Fatalf("calls = %v", s.Dyna.Calls)
	}
	if want := map[string]int{"issues set": 1}; !reflect.DeepEqual(s.Dyna.Errors, want) {
		t.Fatalf("errors = %v", s.Dyna.Errors)
	}
	if s.Dyna.Source != "transcript" {
		t.Fatalf("source = %q", s.Dyna.Source)
	}
}

func TestEveryRowOfTheBypassTableIsCountedWhenASessionThatLoadedIdeaLoopTypesIt(t *testing.T) {
	cmds := []string{
		"git -C dir push", "gh -R o/r pr view 1", "FOO=1 git push", "git merge origin/main", "gh issue view 3", "gh issue create -t x",
		"gh issue edit 1 --add-label status:todo", "git worktree add ../x", "git worktree remove ../x", "gh pr create --fill", "gh pr ready 3",
		"gh pr merge 3", "gh pr checks 3",
		"git status", "gh issue list", "gh issue edit 1 --add-label kind:bug", "dyna git push",
	}
	var blocks []any
	for i, c := range cmds {
		blocks = append(blocks, bash("b"+string(rune('a'+i)), c))
	}
	s := session(t, said("2026-01-01T00:00:00Z", "go"), loaded(), asst("m1", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 1), blocks...))
	want := map[string]int{
		"git push": 2, "gh pr view": 1, "git merge": 1, "gh issue view": 1, "gh issue create": 1, "gh issue edit status": 1,
		"git worktree add": 1, "git worktree remove": 1, "gh pr create": 1, "gh pr ready": 1, "gh pr merge": 1, "gh pr checks": 1,
	}
	if !reflect.DeepEqual(s.Bypass, want) {
		t.Fatalf("bypass = %v", s.Bypass)
	}
}

func TestTheNewFieldsAreInTheJSONAsObjectsEvenWhenNothingHappened(t *testing.T) {
	s := session(t, said("2026-01-01T00:00:00Z", "go"), asst("m1", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 1)))
	out, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"skills":{}`, `"references":{}`, `"dyna":{"calls":{},"errors":{},"source":"transcript"}`, `"bypass":{}`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
}

// The time the human spends on an AskUserQuestion card is waiting, like the time before a message: it is not the AI
// working, and the answer is a tool result, not one of the human's messages.
func TestTheWaitOnAnAnswerCardIsNotAgentTimeAndTheAnswerIsNotAHumanMessage(t *testing.T) {
	answer := toolResult("2026-01-01T00:10:10Z", "ask1", "User has answered your questions: A", false)
	answer["toolUseResult"] = rec{"answers": rec{"which?": "A"}}
	closed := toolResult("2026-01-01T00:20:20Z", "ask2", "The user doesn't want to proceed with this tool use. The tool use was rejected", true)
	s := session(t,
		said("2026-01-01T00:00:00Z", "opening prompt"),
		asst("m1", opus, "2026-01-01T00:00:10Z", usage(1, 1, 1, 1), call("ask1", "AskUserQuestion", rec{})), // 10s of work
		answer, // ten minutes of waiting, then 10s of reading the answer
		asst("m2", opus, "2026-01-01T00:10:20Z", usage(1, 1, 1, 1), call("ask2", "AskUserQuestion", rec{})),
		closed, // ten minutes of waiting for a card the human closed
		asst("m3", opus, "2026-01-01T00:20:30Z", usage(1, 1, 1, 1)),
	)
	if s.HumanMessages != 0 {
		t.Fatalf("a card answer is not a human message: %d", s.HumanMessages)
	}
	// 10s to the first card, 10s from the answer to the second card, 10s from the closed card to the last reply.
	if s.AgentMS != 30*1000 {
		t.Fatalf("agent = %d", s.AgentMS)
	}
	if s.WallMS != (20*60+30)*1000 {
		t.Fatalf("wall = %d", s.WallMS)
	}
}

func TestOnlyAnAskUserQuestionResultIsAWaitAToolResultOfAnyOtherToolIsAIWork(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "opening prompt"),
		asst("m1", opus, "2026-01-01T00:00:10Z", usage(1, 1, 1, 1), bash("t1", "sleep 600")),
		toolResult("2026-01-01T00:10:10Z", "t1", "done", false),
	)
	if s.AgentMS != 610*1000 {
		t.Fatalf("agent = %d", s.AgentMS)
	}
}

func TestTextInsideQuotesAndHeredocsIsNotACommandAndAQuotedLineBreakDoesNotMakeADynaCallAChain(t *testing.T) {
	s := session(t,
		said("2026-01-01T00:00:00Z", "go"),
		loaded(),
		asst("m1", opus, "2026-01-01T00:00:02Z", usage(1, 1, 1, 1),
			bash("t1", "git commit -m \"$(cat <<'EOF'\nfix: stop the git push by hand\ngh pr view 3\nEOF\n)\""),
			bash("t2", "python3 - <<'EOF'\nprint('gh pr merge')\nEOF"),
			bash("t3", "dyna issues set docs todo 5 --comment=\"line one\nline two; git push\""),
			bash("t4", "git push"),
		),
		toolResult("2026-01-01T00:00:03Z", "t3", "refused", true),
	)
	if !reflect.DeepEqual(s.Bypass, map[string]int{"git push": 1}) {
		t.Fatalf("bypass = %v", s.Bypass)
	}
	if !reflect.DeepEqual(s.Dyna.Calls, map[string]int{"issues set": 1}) || !reflect.DeepEqual(s.Dyna.Errors, map[string]int{"issues set": 1}) {
		t.Fatalf("dyna = %+v", s.Dyna)
	}
}
