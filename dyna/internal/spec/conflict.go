package spec

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
)

var conflictFenceStart = regexp.MustCompile("^\\s*(`{3,}|~{3,})")

// IsBinary reports whether data looks like a binary file (contains a NUL byte in the first 8000 bytes, matching git).
func IsBinary(data []byte) bool {
	n := len(data)
	if n > 8000 {
		n = 8000
	}
	return bytes.IndexByte(data[:n], 0) >= 0
}

// ConflictMarkerLines returns the 1-based line numbers of unresolved git merge conflict markers in text.
// When markdown is true, lines inside fenced code blocks (``` or ~~~) are skipped so quoted examples do not trigger.
// A standalone `=======` is flagged only while inside an open `<<<<<<<` block so Markdown Setext H1 underlines are ignored.
func ConflictMarkerLines(text string, markdown bool) []int {
	var out []int
	var fence string
	inConflict := false
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if markdown {
			if fence != "" {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]) == "" {
					fence = ""
				}
				continue
			}
			if m := conflictFenceStart.FindStringSubmatch(line); m != nil {
				fence = m[1]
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
