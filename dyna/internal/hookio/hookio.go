// Package hookio decodes lifecycle hook stdin payloads and encodes hook responses across both snake_case
// (exit-code/stderr + plain stdout) and camelCase (JSON stdout, exit 0) hook wire protocols.
package hookio

import (
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// Protocol identifies which hook wire contract a caller speaks.
type Protocol int

const (
	// ProtocolSnake is the snake_case stdin contract (plain SessionStart stdout; exit 2 + stderr for deny/feedback).
	ProtocolSnake Protocol = iota
	// ProtocolCamel is the camelCase stdin contract (structured JSON stdout with exit 0).
	ProtocolCamel
)

// Event is the normalized fields read from one hook invocation's stdin.
type Event struct {
	Protocol       Protocol
	Raw            []byte
	EventName      string
	SessionID      string
	TranscriptPath string
	Cwd            string
	ToolName       string
	ToolID         string
	Command        string
	FilePath       string
	MCPServer      string
	MCPTool        string
}

var camelKeys = []string{
	"hookEventName",
	"toolCall",
	"conversationId",
	"workspacePaths",
	"transcriptPath",
	"artifactDirectoryPath",
	"stepIdx",
	"modelName",
}

// Read reads a hook payload from r. When r is nil, a TTY, empty, or invalid JSON it returns a snake_case Event
// without failing so SessionStart hooks degrade cleanly.
func Read(r io.Reader) Event {
	ev, _ := Parse(r)
	return ev
}

// Parse reads and decodes a JSON object hook payload from r. It returns ok=false when r is nil, a TTY, empty, or
// not a valid JSON object.
func Parse(r io.Reader) (Event, bool) {
	if r == nil || isTTY(r) {
		return Event{Protocol: ProtocolSnake}, false
	}
	raw, err := io.ReadAll(r)
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return Event{Protocol: ProtocolSnake}, false
	}
	return ParseBytes(raw)
}

// ParseBytes decodes a JSON object hook payload from raw bytes.
func ParseBytes(raw []byte) (Event, bool) {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return Event{Protocol: ProtocolSnake, Raw: raw}, false
	}
	ev := Event{Protocol: ProtocolSnake, Raw: raw}
	for _, k := range camelKeys {
		if _, exists := obj[k]; exists {
			ev.Protocol = ProtocolCamel
			break
		}
	}

	ev.EventName = firstString(obj, "hookEventName", "hook_event_name")
	ev.SessionID = firstString(obj, "conversationId", "session_id")
	ev.TranscriptPath = firstString(obj, "transcriptPath", "transcript_path")
	ev.Cwd = firstString(obj, "cwd")
	if ev.Cwd == "" {
		if arr, ok := obj["workspacePaths"].([]any); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok && s != "" {
					ev.Cwd = s
					break
				}
			}
		}
	}

	if tc, ok := obj["toolCall"].(map[string]any); ok {
		ev.ToolName = firstString(tc, "name")
		ev.ToolID = firstString(tc, "id")
		if args, ok := tc["args"].(map[string]any); ok {
			ev.Command = firstString(args, "CommandLine", "command", "commandLine")
			ev.FilePath = firstString(args, "Path", "path", "file_path", "filePath")
			ev.MCPServer = firstString(args, "ServerName", "serverName", "server_name")
			ev.MCPTool = firstString(args, "ToolName", "toolName", "tool_name")
		}
	}

	if ev.ToolName == "" {
		ev.ToolName = firstString(obj, "tool_name")
	}
	if ev.ToolID == "" {
		ev.ToolID = firstString(obj, "tool_use_id")
	}
	if ti, ok := obj["tool_input"].(map[string]any); ok {
		if ev.Command == "" {
			ev.Command = firstString(ti, "command", "CommandLine")
		}
		if ev.FilePath == "" {
			ev.FilePath = firstString(ti, "file_path", "Path", "path")
		}
	}

	return ev, true
}

// IsShellTool reports whether the tool call represents a shell command execution (or left tool name blank).
func (e Event) IsShellTool() bool {
	return e.ToolName == "" || e.ToolName == "Bash" || e.ToolName == "run_command"
}

// WriteSessionStart writes SessionStart injected context in the matching protocol format.
func (e Event) WriteSessionStart(out io.Writer, text string) error {
	if out == nil {
		out = os.Stdout
	}
	if e.Protocol != ProtocolCamel {
		_, err := io.WriteString(out, text)
		return err
	}
	if strings.TrimSpace(text) == "" {
		_, err := io.WriteString(out, "{}\n")
		return err
	}
	payload := struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}{
		InjectSteps: []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		}{
			{
				SystemMessage: struct {
					SystemMessage string `json:"systemMessage"`
				}{SystemMessage: text},
			},
		},
	}
	return writeJSONLine(out, payload)
}

// PreToolAllow allows a PreToolUse tool call.
func (e Event) PreToolAllow(out io.Writer) error {
	if e.Protocol != ProtocolCamel {
		return nil
	}
	if out == nil {
		out = os.Stdout
	}
	return writeJSONLine(out, map[string]string{"decision": "allow"})
}

// PreToolDeny blocks a PreToolUse tool call with reason.
func (e Event) PreToolDeny(out io.Writer, reason string) error {
	if e.Protocol != ProtocolCamel {
		return &nexterr.Exit{Code: 2, Msg: reason}
	}
	if out == nil {
		out = os.Stdout
	}
	return writeJSONLine(out, map[string]string{"decision": "deny", "reason": reason})
}

// PostToolAllow leaves a PostToolUse result untouched.
func (e Event) PostToolAllow(out io.Writer) error {
	if e.Protocol != ProtocolCamel {
		return nil
	}
	if out == nil {
		out = os.Stdout
	}
	_, err := io.WriteString(out, "{}\n")
	return err
}

// PostToolFeedback returns blocking PostToolUse feedback to the model.
func (e Event) PostToolFeedback(out io.Writer, msg string) error {
	if e.Protocol != ProtocolCamel {
		return &nexterr.Exit{Code: 2, Msg: msg}
	}
	if out == nil {
		out = os.Stdout
	}
	return writeJSONLine(out, map[string]string{"overwriteResult": msg})
}

func writeJSONLine(out io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = out.Write(append(b, '\n'))
	return err
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func isTTY(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
