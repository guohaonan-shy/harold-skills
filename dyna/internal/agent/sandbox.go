package agent

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	sandboxGOOS     = runtime.GOOS
	sandboxExecPath = "/usr/bin/sandbox-exec"
)

// BuildSandboxProfile generates a macOS Seatbelt profile that allows default operations while denying
// file reads and writes under each existing, canonicalized path in denyPaths. Paths that do not exist
// or overlap (equal, ancestor, or descendant) with any path in allowPaths are skipped. Returns an empty
// string when no deny rules remain.
func BuildSandboxProfile(denyPaths []string, allowPaths ...string) string {
	allowed := normalizeAllowPaths(allowPaths)
	seen := make(map[string]bool, len(denyPaths))
	var rules []string
	for _, raw := range denyPaths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		resolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			continue
		}
		resolved = filepath.Clean(resolved)
		if seen[resolved] || overlapsAny(resolved, allowed) {
			continue
		}
		seen[resolved] = true
		rules = append(rules, fmt.Sprintf(`(deny file-read* file-write* (subpath "%s"))`, escapeSeatbeltString(resolved)))
	}
	if len(rules) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("(version 1)\n(allow default)\n")
	for _, r := range rules {
		b.WriteString(r)
		b.WriteByte('\n')
	}
	return b.String()
}

func appendReadOnlyAllowRules(profile string, readOnlyPaths []string) string {
	if profile == "" || len(readOnlyPaths) == 0 {
		return profile
	}
	seen := make(map[string]bool, len(readOnlyPaths))
	var b strings.Builder
	b.WriteString(profile)
	for _, raw := range readOnlyPaths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		resolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			continue
		}
		resolved = filepath.Clean(resolved)
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		b.WriteString(fmt.Sprintf("(allow file-read* (subpath \"%s\"))\n", escapeSeatbeltString(resolved)))
	}
	return b.String()
}

func normalizeAllowPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths)*2)
	var out []string
	add := func(p string) {
		p = filepath.Clean(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		add(abs)
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			add(resolved)
		}
	}
	return out
}

func overlapsAny(path string, allowed []string) bool {
	for _, a := range allowed {
		if isSameOrSubpath(path, a) || isSameOrSubpath(a, path) {
			return true
		}
	}
	return false
}

func isSameOrSubpath(parent, child string) bool {
	if parent == child {
		return true
	}
	sep := string(filepath.Separator)
	if parent == sep {
		return strings.HasPrefix(child, sep)
	}
	return strings.HasPrefix(child, parent+sep)
}

func escapeSeatbeltString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func isExecutableFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

func wrapWithSandbox(bin string, args []string, profile string, warn io.Writer) (string, []string) {
	if profile == "" {
		return bin, args
	}
	if sandboxGOOS == "darwin" && isExecutableFile(sandboxExecPath) {
		wrapped := make([]string, 0, len(args)+3)
		wrapped = append(wrapped, "-p", profile, bin)
		wrapped = append(wrapped, args...)
		return sandboxExecPath, wrapped
	}
	if warn == nil {
		warn = os.Stderr
	}
	fmt.Fprintf(warn, "告警：当前系统无 %s，未启用本机路径隔离\n", sandboxExecPath)
	return bin, args
}
