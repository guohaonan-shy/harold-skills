package trace

import (
	"regexp"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/bypass"
)

// What a session loaded, read, called and detoured through, read off its tool calls.

// DynaUse is the dyna commands a session called, and how many of those calls failed. Source says where the numbers
// come from: "transcript" is read off the log (a Bash command that is nothing but one dyna command, and its result);
// the call log dyna writes itself is the other source, added by the scan.
type DynaUse struct {
	Calls  map[string]int `json:"calls"`
	Errors map[string]int `json:"errors"`
	Source string         `json:"source"`
	log    []dynaCall     // the call log's lines one by one, so a window shorter than the scan's can be cut by their time
}

type dynaCall struct {
	at      time.Time
	command string
	exit    int
}

type bypassHit struct {
	at  time.Time
	key string
}

// askToolName is the tool the AI asks an option card with; the human's answer comes back as the result of that call.
const askToolName = "AskUserQuestion"

var (
	// A reference file under a skill, wherever the plugin sits: the plugin cache (…/idea-loop/<version>/skills/…) or a
	// checkout (…/idea-loop/skills/…). The match is the path from `skills/` on, which is the same in both.
	refPath = regexp.MustCompile(`(?:^|[^\w.-])(skills/(?:[\w.-]+/)+?references/(?:[\w.-]+/)*[\w.-]+\.md)\b`)
	// dyna as the command: `dyna`, or a path ending in it (`~/.idea-loop/bin/dyna`, `.tmp/dyna`), then its arguments.
	dynaCmd = regexp.MustCompile(`^["']?(?:[^\s"']*/)?dyna["']?(?:\s+(.*))?$`)
	cmdWord = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// referencesIn is the reference files named in a path or command, each once, as paths inside the plugin.
func referencesIn(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range refPath.FindAllStringSubmatch(text, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// dynaKeyOf is "<module> <subcommand>" of a Bash command that is one dyna command and nothing else ("<module>" when
// it has no subcommand, "" when the command is not one dyna command). A chain or a pipeline holds more than one
// command, and the failure may be in any of them, so it is not a dyna call. What is inside quotes and
// heredocs is text, not commands (bypass.Bare), so a message with a line break in it is still one command.
func dynaKeyOf(command string) string {
	segs := bypass.Segments(bypass.Bare(command))
	if len(segs) != 1 {
		return ""
	}
	m := dynaCmd.FindStringSubmatch(segs[0])
	if m == nil {
		return ""
	}
	fields := strings.Fields(m[1])
	if len(fields) == 0 || !cmdWord.MatchString(fields[0]) {
		return ""
	}
	key := fields[0]
	if len(fields) > 1 && cmdWord.MatchString(fields[1]) {
		key += " " + fields[1]
	}
	return key
}

func (a *analysis) loadSkill(name string) {
	a.skills[name]++
	a.skillOrder = append(a.skillOrder, name)
}

func (a *analysis) loadInferredSkill(name string) {
	a.loadSkill(name)
	if a.inferredSkills == nil {
		a.inferredSkills = map[string]int{}
	}
	a.inferredSkills[name]++
}

// note records what one tool call of the main session shows. It returns the dyna key of the call, "" when it is not
// a dyna call.
func (a *analysis) note(name string, input map[string]any, at time.Time) (dynaKey string) {
	for _, rel := range a.scope.filesOf(a.matchers, name, input) {
		a.pluginFiles[rel]++
	}
	// agentOf knows nothing of plugins: with no plugin asked about, agents stays empty like plugin_files, as --plugin-root
	// promises.
	if agent := agentOf(name, input); agent != "" && !a.scope.empty() {
		a.agents[agent]++
	}
	switch name {
	case "Skill":
		if s := str(input["skill"]); s != "" {
			a.loadSkill(s)
		}
	case "Read":
		for _, ref := range referencesIn(str(input["file_path"])) {
			a.references[ref]++
		}
	case "Bash":
		command := str(input["command"])
		seen := map[string]bool{}
		for _, ref := range append(referencesIn(command), referenceGlobsIn(command, a.refFiles)...) {
			if !seen[ref] {
				seen[ref] = true
				a.references[ref]++
			}
		}
		for _, key := range bypass.Hits(bypass.Bare(command)) {
			a.bypass[key]++
			a.bypassLog = append(a.bypassLog, bypassHit{at: at, key: key})
		}
		if dynaKey = dynaKeyOf(command); dynaKey != "" {
			a.dynaCalls[dynaKey]++
		}
	}
	return dynaKey
}
