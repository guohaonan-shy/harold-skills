package retro

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/jsstr"
)

// Squeeze one session transcript (Claude Code, Antigravity, or Codex) down to the conversation itself, for retro.
//
// A session transcript (Claude Code `~/.claude/projects/<project>/<session>.jsonl`, Antigravity
// `~/.gemini/antigravity-cli/brain/<conversation-id>/.system_generated/logs/transcript.jsonl`, or Codex
// `~/.codex/sessions/YYYY/MM/DD/rollout-<timestamp>-<session-id>.jsonl`) is megabytes of tool calls and tool output
// around a few dozen human sentences. The file keeps everything from the first turn on, even after the session was
// compacted, so it is the one place that still holds the opening turns once the context has lost them.
//
// The digest is: every human utterance, each with the conclusion of the AI reply right before it, the text the AI
// said after its last tool call, i.e. what the human was actually answering. An answer given in an AskUserQuestion
// card is a human utterance too (marked Card, with the questions and option labels it answered). Nothing else: no
// tool calls, no other tool output, no thinking/reasoning, no compaction summary, no harness-injected messages (task
// notifications, skill bodies, local command echoes, `!` shell input, AGENTS.md / environment_context wrappers).

// AIMaxDefault is how many characters of the AI's conclusion a digest keeps.
const AIMaxDefault = 1500

// notHumanPrefixes start the user-role records that a human did not type (Claude Code & Codex harness wrappers).
var notHumanPrefixes = []string{
	"<task-notification>",
	"<local-command-",
	"<bash-input>",
	"<bash-stdout>",
	"<bash-stderr>",
	"Another Claude session sent a message",
	"# AGENTS.md instructions for ",
	"<environment_context>",
	"<INSTRUCTIONS>",
	"<collaboration_mode>",
	"<user_instructions>",
	"<permissions instructions>",
	"<turn_aborted>",
}

var (
	reminderRe    = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)
	commandNameRe = regexp.MustCompile(`(?s)<command-name>(.*?)</command-name>`)
	commandArgsRe = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)
)

// Record is one line of a transcript.
type Record map[string]any

// ParseJSONL reads the records of a transcript, skipping blank lines, a half-written last line and noise.
func ParseJSONL(text string) []Record {
	var out []Record
	for _, line := range strings.Split(text, "\n") {
		if jsstr.Trim(line) == "" {
			continue
		}
		var r Record
		if err := json.Unmarshal([]byte(line), &r); err != nil || r == nil {
			continue
		}
		out = append(out, r)
	}
	return out
}

// truthy is JavaScript's truthiness of a decoded JSON value.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	}
	return true
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// humanParts is the parts of a message's content a human typed: the text blocks and images, each without injected
// reminders, minus the ones the harness wrote (task notifications, shell echoes).
func humanParts(content any) []string {
	var parts []string
	switch c := content.(type) {
	case string:
		parts = append(parts, c)
	case []any:
		for _, b := range c {
			block := asMap(b)
			switch {
			case (block["type"] == "text" || block["type"] == "input_text") && isString(block["text"]):
				parts = append(parts, str(block["text"]))
			case block["type"] == "image" || block["type"] == "input_image":
				parts = append(parts, "[图片]")
			}
		}
	}
	var kept []string
	for _, part := range parts {
		text := jsstr.Trim(reminderRe.ReplaceAllString(part, ""))
		if text == "" {
			continue
		}
		skip := false
		for _, p := range notHumanPrefixes {
			if strings.HasPrefix(text, p) {
				skip = true
			}
		}
		if !skip {
			kept = append(kept, text)
		}
	}
	return kept
}

// SlashCommand is the name of the slash command a human typed in this record, without the leading "/" ("" when the
// record is not a human message or holds no slash command). A text that merely starts with a slash is not one:
// Claude Code wraps a real command in <command-name>.
func SlashCommand(r Record) string {
	if r == nil || truthy(r["isSidechain"]) || r["type"] != "user" || truthy(r["isMeta"]) || truthy(r["isCompactSummary"]) {
		return ""
	}
	for _, text := range humanParts(asMap(r["message"])["content"]) {
		if name := commandNameRe.FindStringSubmatch(text); name != nil {
			return strings.TrimPrefix(jsstr.Trim(name[1]), "/")
		}
	}
	return ""
}

func humanText(content any) string {
	var cleaned []string
	for _, text := range humanParts(content) {
		if name := commandNameRe.FindStringSubmatch(text); name != nil {
			var fields []string
			if n := jsstr.Trim(name[1]); n != "" {
				fields = append(fields, n)
			}
			if args := commandArgsRe.FindStringSubmatch(text); args != nil {
				if a := jsstr.Trim(args[1]); a != "" {
					fields = append(fields, a)
				}
			}
			cleaned = append(cleaned, strings.Join(fields, " "))
		} else {
			cleaned = append(cleaned, text)
		}
	}
	return jsstr.Trim(strings.Join(cleaned, "\n"))
}

func isString(v any) bool { _, ok := v.(string); return ok }

// HumanUtterance is the text a human typed in this record, or "" when the record is not a human utterance.
// Supports Claude Code (`type: "user"`), Antigravity (`type: "USER_INPUT"`), and Codex (`type: "response_item"`,
// `payload.type: "message"`, `payload.role: "user"`).
func HumanUtterance(r Record) string {
	if r == nil || truthy(r["isSidechain"]) {
		return ""
	}
	switch r["type"] {
	case "user":
		if truthy(r["isMeta"]) || truthy(r["isCompactSummary"]) {
			return ""
		}
		return humanText(asMap(r["message"])["content"])
	case "USER_INPUT":
		src := str(r["source"])
		if src != "" && src != "USER_EXPLICIT" && !strings.HasPrefix(src, "USER") {
			return ""
		}
		return humanText(r["content"])
	case "response_item":
		p := asMap(r["payload"])
		if p["type"] == "message" && p["role"] == "user" {
			return humanText(p["content"])
		}
	}
	return ""
}

func recordTimestamp(r Record) string {
	if ts := str(r["timestamp"]); ts != "" {
		return ts
	}
	return str(r["created_at"])
}

func agyPreTokens(r Record) string {
	in, _ := r["input_tokens"].(float64)
	cache, _ := r["cache_read_tokens"].(float64)
	total := int64(in + cache)
	if total <= 0 {
		return ""
	}
	return strconv.FormatInt(total, 10)
}

func codexAssistantText(content any) []string {
	switch c := content.(type) {
	case string:
		if jsstr.Trim(c) != "" {
			return []string{c}
		}
	case []any:
		var out []string
		for _, b := range c {
			block := asMap(b)
			if (block["type"] == "output_text" || block["type"] == "text") && isString(block["text"]) {
				if s := str(block["text"]); jsstr.Trim(s) != "" {
					out = append(out, s)
				}
			}
		}
		return out
	}
	return nil
}

func isCodexToolCallType(t string) bool {
	switch t {
	case "custom_tool_call", "function_call", "local_shell_call", "web_search_call", "mcp_tool_call":
		return true
	}
	return false
}

func clip(text string, max int) string {
	if jsstr.Len(text) <= max {
		return text
	}
	tail := text
	if max != 0 { // slice(-0) is slice(0): the whole text
		tail = jsstr.Tail(text, max)
	}
	return fmt.Sprintf("[前略 %d 字] …%s", jsstr.Len(text)-max, tail)
}

// Turn is one human utterance with the conclusion of the AI reply before it.
type Turn struct {
	Index     int
	Timestamp string
	Human     string
	AI        string
	Card      bool // Human holds answers given in an AskUserQuestion card (plus anything typed in the same record)
}

// Event is a turn or a compaction marker, in file order.
type Event struct {
	Compact    bool
	Turn       Turn
	Trigger    string
	PreTokens  string // "" when the record had none
	HasTrigger bool
}

// Digest is the squeezed session.
type Digest struct {
	Turns       []Turn
	Events      []Event
	Compactions int
}

// Cards is how many of the turns are card answers.
func (d Digest) Cards() int {
	n := 0
	for _, t := range d.Turns {
		if t.Card {
			n++
		}
	}
	return n
}

// askToolName is the tool the AI asks a card with; the answer comes back as the result of that call, not as text.
const askToolName = "AskUserQuestion"

// cardAnswer is what the human answered in the card(s) this record answers, "" when none. asked holds the ids of
// the main session's AskUserQuestion calls. The record is recognised by structure: a tool_result block whose
// tool_use_id is one of those calls, not by how the result text starts (the words differ between Claude Code
// versions). Closing the card or an interrupted session is_error and answers nothing.
func cardAnswer(r Record, asked map[string]bool) string {
	if r["type"] != "user" || truthy(r["isMeta"]) || truthy(r["isCompactSummary"]) {
		return ""
	}
	blocks, _ := asMap(r["message"])["content"].([]any)
	var parts []string
	for _, b := range blocks {
		block := asMap(b)
		if block["type"] != "tool_result" || !asked[str(block["tool_use_id"])] || truthy(block["is_error"]) {
			continue
		}
		if text := renderCard(asMap(r["toolUseResult"])); text != "" {
			parts = append(parts, text)
		} else if text := jsstr.Trim(toolResultText(block["content"])); text != "" {
			parts = append(parts, text) // no structured result (an older format): the text as it is
		}
	}
	return strings.Join(parts, "\n\n")
}

func toolResultText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}
	var parts []string
	blocks, _ := content.([]any)
	for _, b := range blocks {
		if block := asMap(b); block["type"] == "text" && isString(block["text"]) {
			parts = append(parts, str(block["text"]))
		}
	}
	return strings.Join(parts, "\n")
}

// renderCard writes the structured result of one card: per question its text, the option labels, the answer and
// the note, if any. "" when the result has no answers.
func renderCard(result map[string]any) string {
	answers := asMap(result["answers"])
	if len(answers) == 0 {
		return ""
	}
	annotations := asMap(result["annotations"])
	var blocks []string
	done := map[string]bool{}
	write := func(question string, options []string) {
		answer, ok := answers[question]
		if !ok || done[question] {
			return
		}
		done[question] = true
		lines := []string{"问：" + question}
		if len(options) > 0 {
			lines = append(lines, "选项："+strings.Join(options, " / "))
		}
		lines = append(lines, "答："+scalarText(answer))
		if notes := str(asMap(annotations[question])["notes"]); notes != "" {
			lines = append(lines, "备注："+notes)
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	questions, _ := result["questions"].([]any)
	for _, q := range questions {
		qm := asMap(q)
		var labels []string
		opts, _ := qm["options"].([]any)
		for _, o := range opts {
			if l := str(asMap(o)["label"]); l != "" {
				labels = append(labels, l)
			}
		}
		write(str(qm["question"]), labels)
	}
	var rest []string // answers whose question the list does not hold: still the human's words
	for k := range answers {
		if !done[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		write(k, nil)
	}
	return strings.Join(blocks, "\n\n")
}

func scalarText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// Squeeze turns records into a digest.
func Squeeze(records []Record, aiMax int) Digest {
	var d Digest
	asked := map[string]bool{} // ids of the AskUserQuestion calls the AI made in the main session
	var current []string       // text said since the last tool call
	fallback := ""             // the last thing said before a tool call, for replies that end on one
	conclusion := func() string {
		if len(current) > 0 {
			return jsstr.Trim(strings.Join(current, "\n"))
		}
		return jsstr.Trim(fallback)
	}
	for _, r := range records {
		if r == nil || truthy(r["isSidechain"]) {
			continue
		}
		// Claude Code compaction
		if r["type"] == "system" && r["subtype"] == "compact_boundary" {
			d.Compactions++
			meta := asMap(r["compactMetadata"])
			ev := Event{Compact: true}
			if t, ok := meta["trigger"]; ok && t != nil {
				ev.Trigger, ev.HasTrigger = scalarText(t), true
			}
			if p := meta["preTokens"]; truthy(p) {
				ev.PreTokens = scalarText(p)
			}
			d.Events = append(d.Events, ev)
			continue
		}
		// Antigravity checkpoint (compaction)
		if r["type"] == "CHECKPOINT" {
			d.Compactions++
			ev := Event{Compact: true, Trigger: "checkpoint", HasTrigger: true, PreTokens: agyPreTokens(r)}
			d.Events = append(d.Events, ev)
			continue
		}
		// Codex compaction
		if r["type"] == "compacted" || (r["type"] == "event_msg" && asMap(r["payload"])["type"] == "context_compacted") {
			if len(d.Events) == 0 || !d.Events[len(d.Events)-1].Compact {
				d.Compactions++
				d.Events = append(d.Events, Event{Compact: true, Trigger: "compacted", HasTrigger: true})
			}
			continue
		}
		// Claude Code assistant message
		if r["type"] == "assistant" {
			msg := asMap(r["message"])
			if msg["model"] == "<synthetic>" {
				continue
			}
			blocks, _ := msg["content"].([]any)
			for _, b := range blocks {
				block := asMap(b)
				switch block["type"] {
				case "tool_use":
					if block["name"] == askToolName {
						asked[str(block["id"])] = true
					}
					if len(current) > 0 {
						fallback = strings.Join(current, "\n")
					}
					current = nil
				case "text":
					if s, ok := block["text"].(string); ok && jsstr.Trim(s) != "" {
						current = append(current, s)
					}
				}
			}
			continue
		}
		// Antigravity planner response (content + optional tool_calls; thinking is dropped)
		if r["type"] == "PLANNER_RESPONSE" {
			if s, ok := r["content"].(string); ok && jsstr.Trim(s) != "" {
				current = append(current, s)
			}
			if tools, _ := r["tool_calls"].([]any); len(tools) > 0 {
				if len(current) > 0 {
					fallback = strings.Join(current, "\n")
				}
				current = nil
			}
			continue
		}
		// Codex response_item (assistant text, tool calls, reasoning, tool outputs, developer/system messages)
		if r["type"] == "response_item" {
			p := asMap(r["payload"])
			pt := str(p["type"])
			switch {
			case pt == "message" && p["role"] == "assistant":
				current = append(current, codexAssistantText(p["content"])...)
				continue
			case isCodexToolCallType(pt):
				if len(current) > 0 {
					fallback = strings.Join(current, "\n")
				}
				current = nil
				continue
			case pt != "message" || p["role"] != "user":
				continue
			}
		}
		text, isCard := HumanUtterance(r), false
		if answer := cardAnswer(r, asked); answer != "" {
			if text != "" {
				answer += "\n\n打字：" + text // typed in the same record: after the card content
			}
			text, isCard = answer, true
		}
		if text == "" {
			continue
		}
		turn := Turn{Index: len(d.Turns) + 1, Timestamp: recordTimestamp(r), Human: text, AI: clip(conclusion(), aiMax), Card: isCard}
		current, fallback = nil, ""
		d.Turns = append(d.Turns, turn)
		d.Events = append(d.Events, Event{Turn: turn})
	}
	return d
}

func quote(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = jsstr.TrimEnd("> " + l)
	}
	return strings.Join(lines, "\n")
}

// Render is the digest as text.
func Render(d Digest) string {
	cards := ""
	if n := d.Cards(); n > 0 {
		cards = fmt.Sprintf("（其中 %d 条在提问卡片里）", n)
	}
	lines := []string{fmt.Sprintf("# 会话摘要：人的发言 %d 条%s，会话压缩过 %d 次", len(d.Turns), cards, d.Compactions), ""}
	for _, e := range d.Events {
		if e.Compact {
			trigger := "?"
			if e.HasTrigger {
				trigger = e.Trigger
			}
			extra := ""
			if e.PreTokens != "" {
				extra = "，压缩前约 " + e.PreTokens + " token"
			}
			lines = append(lines, fmt.Sprintf("--- 此处会话被压缩（%s%s）；压缩之前的发言上面都在 ---", trigger, extra), "")
			continue
		}
		lines = append(lines, jsstr.TrimEnd(fmt.Sprintf("## %d · %s", e.Turn.Index, e.Turn.Timestamp)), "")
		if e.Turn.AI != "" {
			lines = append(lines, "上一条 AI 回复的结论：", quote(e.Turn.AI), "")
		}
		who := "人："
		if e.Turn.Card {
			who = "人（提问卡片）："
		}
		lines = append(lines, who, e.Turn.Human, "")
	}
	return strings.Join(lines, "\n")
}

// Pick is the one file that matches, or why there is none: exactly one is the answer, never "the newest".
type Pick struct {
	OK         bool
	Path       string
	Reason     string // none | ambiguous
	Candidates []string
}

// PickSession judges the files that match.
func PickSession(paths []string) Pick {
	switch len(paths) {
	case 0:
		return Pick{Reason: "none"}
	case 1:
		return Pick{OK: true, Path: paths[0]}
	}
	return Pick{Reason: "ambiguous", Candidates: paths}
}

// FirstHumanUtterance is the first human utterance of a transcript file, reading only as far as it. "" when the
// file has none.
func FirstHumanUtterance(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	in := func(line []byte) string {
		if jsstr.Trim(string(line)) == "" {
			return ""
		}
		var r Record
		if json.Unmarshal(line, &r) != nil {
			return "" // a half-written line, or noise: skip
		}
		return HumanUtterance(r)
	}
	br := bufio.NewReaderSize(f, 64*1024)
	for {
		line, err := br.ReadBytes('\n')
		if t := in(line); t != "" {
			return t
		}
		if err != nil {
			return ""
		}
	}
}

// LocateQuery is what `retro locate` was asked.
type LocateQuery struct {
	Home      string
	SessionID string // --session, else CLAUDE_CODE_SESSION_ID / ANTIGRAVITY_CONVERSATION_ID / CODEX_THREAD_ID
	Marker    string
	Dir       string // --dir: limits both searches to this one directory
	AgyAppDir string // optional: ANTIGRAVITY_APP_DATA_DIR (for Orca-hosted agy sessions)
}

// Located is the answer of Locate: the Pick, what was looked for, and where.
type Located struct {
	Pick
	Looked []string
	Where  string
}

func subdirectories(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, filepath.Join(root, e.Name()))
		}
	}
	return out
}

func agyBrainRoots(q LocateQuery) []string {
	seen := map[string]bool{}
	var roots []string
	add := func(p string) {
		if p == "" {
			return
		}
		c := filepath.Clean(p)
		if seen[c] {
			return
		}
		seen[c] = true
		roots = append(roots, c)
	}
	if q.AgyAppDir != "" {
		add(filepath.Join(q.AgyAppDir, "brain"))
	}
	if q.Home != "" {
		add(filepath.Join(q.Home, ".gemini", "antigravity-cli", "brain"))
		add(filepath.Join(q.Home, ".gemini", "antigravity", "brain"))
	}
	return roots
}

func dedupeSorted(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		c := filepath.Clean(p)
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

func isTranscriptFileName(name string) bool {
	return strings.HasSuffix(name, ".jsonl") && name != "transcript_full.jsonl"
}

func matchesSessionFileName(base, sessionID string) bool {
	return base == sessionID+".jsonl" || strings.HasSuffix(base, "-"+sessionID+".jsonl")
}

func walkTranscripts(root string, match func(path string) bool) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if isTranscriptFileName(d.Name()) && (match == nil || match(p)) {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// Locate names this session's own transcript across Claude Code, Antigravity, and Codex, never "the newest one that
// looks right". By session id first:
//   - Claude Code: `~/.claude/projects/*/<ID>.jsonl`
//   - Antigravity: `~/.gemini/antigravity-cli/brain/<ID>/.system_generated/logs/transcript.jsonl` (and
//     `$ANTIGRAVITY_APP_DATA_DIR/brain/<ID>/...` / `~/.gemini/antigravity/brain/<ID>/...`)
//   - Codex: `~/.codex/sessions/**/rollout-...-<ID>.jsonl` (or `<ID>.jsonl`)
//
// With no id, or no such file, it falls back to the marker: the files whose first human utterance contains it (only
// the head of each file is read, up to that utterance; a marker that only sits in an AI tool call or harness wrapper
// does not count).
func Locate(q LocateQuery) Located {
	claudeRoot := filepath.Join(q.Home, ".claude", "projects")
	codexRoot := filepath.Join(q.Home, ".codex", "sessions")
	brainRoots := agyBrainRoots(q)

	var claudeDirs []string
	var where string
	if q.Dir != "" {
		where = q.Dir
	} else {
		claudeDirs = subdirectories(claudeRoot)
		parts := []string{fmt.Sprintf("%d project directories under %s", len(claudeDirs), claudeRoot)}
		for _, br := range brainRoots {
			if st, err := os.Stat(br); err == nil && st.IsDir() {
				parts = append(parts, br)
			}
		}
		if st, err := os.Stat(codexRoot); err == nil && st.IsDir() {
			parts = append(parts, codexRoot)
		}
		where = strings.Join(parts, ", ")
	}

	var looked []string
	if q.SessionID != "" {
		looked = append(looked, "session id "+q.SessionID)
		var byID []string
		if q.Dir != "" {
			// Direct Claude-style file, Antigravity brain subdir, or nested Codex rollout file under --dir.
			if p := filepath.Join(q.Dir, q.SessionID+".jsonl"); fileExists(p) {
				byID = append(byID, p)
			}
			if p := filepath.Join(q.Dir, q.SessionID, ".system_generated", "logs", "transcript.jsonl"); fileExists(p) {
				byID = append(byID, p)
			}
			byID = append(byID, walkTranscripts(q.Dir, func(p string) bool {
				return matchesSessionFileName(filepath.Base(p), q.SessionID)
			})...)
		} else {
			for _, d := range claudeDirs {
				p := filepath.Join(d, q.SessionID+".jsonl")
				if fileExists(p) {
					byID = append(byID, p)
				}
			}
			for _, br := range brainRoots {
				p := filepath.Join(br, q.SessionID, ".system_generated", "logs", "transcript.jsonl")
				if fileExists(p) {
					byID = append(byID, p)
				}
			}
			byID = append(byID, walkTranscripts(codexRoot, func(p string) bool {
				return matchesSessionFileName(filepath.Base(p), q.SessionID)
			})...)
		}
		byID = dedupeSorted(byID)
		if len(byID) > 0 || q.Marker == "" {
			return Located{Pick: PickSession(byID), Looked: looked, Where: where}
		}
	}
	if q.Marker != "" {
		looked = append(looked, fmt.Sprintf(`marker "%s" in the first human utterance`, q.Marker))
		var candidates []string
		if q.Dir != "" {
			candidates = walkTranscripts(q.Dir, nil)
		} else {
			for _, d := range claudeDirs {
				names, err := os.ReadDir(d)
				if err != nil {
					continue
				}
				for _, n := range names {
					if !n.IsDir() && isTranscriptFileName(n.Name()) {
						candidates = append(candidates, filepath.Join(d, n.Name()))
					}
				}
			}
			for _, br := range brainRoots {
				for _, convDir := range subdirectories(br) {
					p := filepath.Join(convDir, ".system_generated", "logs", "transcript.jsonl")
					if fileExists(p) {
						candidates = append(candidates, p)
					}
				}
			}
			candidates = append(candidates, walkTranscripts(codexRoot, nil)...)
		}
		candidates = dedupeSorted(candidates)
		var byMarker []string
		for _, p := range candidates {
			if strings.Contains(FirstHumanUtterance(p), q.Marker) {
				byMarker = append(byMarker, p)
			}
		}
		return Located{Pick: PickSession(byMarker), Looked: looked, Where: where}
	}
	return Located{Pick: Pick{Reason: "none"}, Looked: []string{"nothing (no session id in CLAUDE_CODE_SESSION_ID / ANTIGRAVITY_CONVERSATION_ID / CODEX_THREAD_ID or --session, no --marker)"}, Where: where}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Why is the sentence `retro locate` stops with when there is no single answer.
func (l Located) Why() string {
	looked := strings.Join(l.Looked, ", then ")
	if l.Reason == "none" {
		return fmt.Sprintf("no transcript found for %s in %s; fall back to export_transcript", looked, l.Where)
	}
	return fmt.Sprintf("%d transcripts match %s in %s: %s; fall back to export_transcript", len(l.Candidates), looked, l.Where, strings.Join(l.Candidates, ", "))
}
