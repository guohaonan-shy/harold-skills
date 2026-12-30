package spec

import (
	"bytes"
	"strconv"
	"strings"
)

// IsBinary reports whether data looks like a binary file (contains a NUL byte in the first 8000 bytes, matching git).
func IsBinary(data []byte) bool {
	n := len(data)
	if n > 8000 {
		n = 8000
	}
	return bytes.IndexByte(data[:n], 0) >= 0
}

func trimFenceIndent(line string) (string, bool) {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	if n > 3 {
		return "", false
	}
	return line[n:], true
}

func openCodeFence(line string) (byte, int) {
	s, ok := trimFenceIndent(line)
	if !ok || len(s) < 3 || (s[0] != '`' && s[0] != '~') {
		return 0, 0
	}
	ch := s[0]
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0
	}
	if ch == '`' && strings.IndexByte(s[n:], '`') >= 0 {
		return 0, 0
	}
	return ch, n
}

func isClosingCodeFence(line string, ch byte, minLen int) bool {
	s, ok := trimFenceIndent(line)
	if !ok {
		return false
	}
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	if n < minLen {
		return false
	}
	return strings.Trim(s[n:], " \t") == ""
}

// ConflictMarkerLines returns the 1-based line numbers of unresolved git merge conflict markers in text.
// When markdown is true, lines inside CommonMark fenced code blocks (``` or ~~~, 0-3 leading spaces,
// no backticks in a backtick fence's info string) are skipped so quoted examples do not trigger.
// A standalone `=======` is flagged only while inside an open `<<<<<<<` block so Markdown Setext H1 underlines are ignored.
func ConflictMarkerLines(text string, markdown bool) []int {
	var out []int
	var fenceChar byte
	fenceLen := 0
	inConflict := false
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if markdown {
			if fenceLen > 0 {
				if isClosingCodeFence(line, fenceChar, fenceLen) {
					fenceChar, fenceLen = 0, 0
				}
				continue
			}
			if ch, n := openCodeFence(line); n > 0 {
				fenceChar, fenceLen = ch, n
				continue
			}
		}
		switch {
		case line == "<<<<<<<" || strings.HasPrefix(line, "<<<<<<< "):
			inConflict = true
			out = append(out, i+1)
		case line == "|||||||" || strings.HasPrefix(line, "||||||| "):
			out = append(out, i+1)
		case line == "=======":
			if inConflict {
				out = append(out, i+1)
			}
		case line == ">>>>>>>" || strings.HasPrefix(line, ">>>>>>> "):
			inConflict = false
			out = append(out, i+1)
		}
	}
	return out
}

// FormatConflictLines formats 1-based line numbers for user-facing error messages.
func FormatConflictLines(lines []int) string {
	parts := make([]string, len(lines))
	for i, n := range lines {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, "、")
}
