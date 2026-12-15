package app

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
	"github.com/spf13/cobra"
)

// EnvSessionID is the variable Claude Code sets in the Bash tool's child processes; its value is the file name of
// the session's log, so a call line can be hung on its session later.
const EnvSessionID = "CLAUDE_CODE_SESSION_ID"

const (
	// errorMax is how many characters of the first stderr line a call line keeps.
	errorMax = 200
	// stderrKept is how much of stderr is held to find that first line.
	stderrKept = 8 * 1024
)

// call is one line of ~/.idea-loop/log/dyna-calls-<YYYY-MM>.jsonl: one run of dyna.
type call struct {
	TS        string `json:"ts"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Command   string `json:"command"` // module and subcommand, such as "issues set"; never the arguments
	Exit      int    `json:"exit"`
	Ms        int64  `json:"ms"`
	Error     string `json:"error,omitempty"` // the first line of stderr, only when Exit is not 0
}

// stderrTee passes everything on to w unchanged and keeps the first bytes of it.
type stderrTee struct {
	w   io.Writer
	mu  sync.Mutex
	buf bytes.Buffer
}

func (t *stderrTee) Write(p []byte) (int, error) {
	t.mu.Lock()
	if room := stderrKept - t.buf.Len(); room > 0 {
		t.buf.Write(p[:min(room, len(p))])
	}
	t.mu.Unlock()
	return t.w.Write(p)
}

// firstLine is the first non-empty line of what was written, cut to errorMax characters.
func (t *stderrTee) firstLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, l := range strings.Split(t.buf.String(), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if utf8.RuneCountInString(l) > errorMax {
				l = string([]rune(l)[:errorMax])
			}
			return l
		}
	}
	return ""
}

// commandName is what was typed of the command: module and subcommand, without arguments. A module followed by
// a word it does not know keeps that word, so an unknown command shows up as what was typed.
func commandName(root *cobra.Command, args []string) string {
	cmd, rest, _ := root.Find(args)
	if cmd == nil {
		return ""
	}
	name := strings.TrimSpace(strings.TrimPrefix(cmd.CommandPath(), root.Name()))
	if cmd.HasSubCommands() {
		for _, a := range rest {
			if a == "--" {
				break
			}
			if !strings.HasPrefix(a, "-") {
				return strings.TrimSpace(name + " " + a)
			}
		}
	}
	return name
}

// writeCall appends one line to the month's file of end (local time). Anything that goes wrong is skipped: the
// log must never change what the command printed or the code it exits with.
func writeCall(env home.Env, c call, end time.Time) {
	dir := filepath.Join(home.UserHome(env), ".idea-loop", "log")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	line, err := json.Marshal(c)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "dyna-calls-"+end.Local().Format("2006-01")+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()
}
