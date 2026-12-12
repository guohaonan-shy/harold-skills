package trace

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

// Which files of a plugin a run read, and which of its agents it started: what the replay runner asks of a run to
// know whether a change was used ("exercised"). The files are counted as paths inside the plugin, so a run that read
// them through the plugin cache, through a checkout, or through the project's own copy gives the same keys.

// PluginScope says where a plugin is, in the spellings a run's paths can have. The zero value is "no plugin asked
// about": no file is counted. A scope with no Roots is the same: RelDirs only add spellings to a plugin whose root was
// given, they never say a plugin was asked about by themselves.
type PluginScope struct {
	// Roots are absolute directories the plugin was loaded from (a plugin cache directory, a checkout's `idea-loop/`).
	// A Read of a path under one, or a Bash command naming one, counts.
	Roots []string
	// RelDirs are where the plugin sits relative to the project (`idea-loop`). Only with Roots given: a Bash command that
	// names a file under one as a project-relative path then also counts; a Read always has an absolute path, so it is
	// matched by Roots.
	RelDirs []string
	// files is what is under the roots (paths inside the plugin, `.git` left out), listed when the scope is made: a
	// Bash path with a wildcard counts the files of it that the wildcard points at.
	files []string
}

func (p PluginScope) empty() bool { return len(p.Roots) == 0 }

// NewPluginScope tidies the spellings (no trailing slash; a root that exists also by its real path, since a run
// started under /tmp may report /private/tmp) and refuses what cannot be matched.
func NewPluginScope(roots, relDirs []string) (PluginScope, error) {
	var p PluginScope
	seen := map[string]bool{}
	add := func(dst *[]string, s string) {
		if !seen[s] {
			seen[s] = true
			*dst = append(*dst, s)
		}
	}
	for _, r := range roots {
		if !filepath.IsAbs(r) {
			return p, fmt.Errorf("--plugin-root 要绝对路径，拿到 %q", r)
		}
		clean := filepath.Clean(r)
		add(&p.Roots, clean)
		if real, err := filepath.EvalSymlinks(clean); err == nil && real != clean {
			add(&p.Roots, real)
		}
	}
	for _, d := range relDirs {
		clean := strings.Trim(filepath.ToSlash(filepath.Clean(d)), "/")
		if clean == "" || clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(d) {
			return p, fmt.Errorf("--plugin-rel-dir 要项目内的相对目录（如 idea-loop），拿到 %q", d)
		}
		add(&p.RelDirs, clean)
	}
	p.files = filesUnder(p.Roots)
	return p, nil
}

// filesUnder lists the files under the roots once each, as paths inside the root; a root that is gone or cannot be read
// gives none.
func filesUnder(roots []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range roots {
		_ = filepath.WalkDir(r, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if e.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(r, p)
			if err != nil {
				return nil
			}
			if rel = filepath.ToSlash(rel); !seen[rel] {
				seen[rel] = true
				out = append(out, rel)
			}
			return nil
		})
	}
	return out
}

// pathChars stops at glob and expansion characters too, so a pattern or `$VAR` is never read as a file name.
const pathChars = "[^\\s'\"`;|&<>()*?$\\\\{}\\[\\]!]+"

// before keeps the tail of a longer path (`/other/idea-loop/…`) from counting as a path under the scope. It is the
// same rule as the replay runner's `namesRelativePath`.
const before = "(?:^|[\\s'\"`=(;|&<>]|\\./)"

// matchers: the one group of each regexp is the path under the directory a command names.
func (p PluginScope) matchers() []*regexp.Regexp {
	if p.empty() {
		return nil
	}
	var out []*regexp.Regexp
	for _, r := range p.Roots {
		out = append(out, regexp.MustCompile(before+regexp.QuoteMeta(r)+"/("+pathChars+")"))
	}
	for _, d := range p.RelDirs {
		out = append(out, regexp.MustCompile(before+regexp.QuoteMeta(d)+"/("+pathChars+")"))
	}
	return out
}

// tidyPath is a path as the command wrote it, without the punctuation a sentence puts after it; "" when what is left is
// not a file (a command naming a directory, or a glob that stops at its `*`: globsIn counts a glob).
func tidyPath(p string) string {
	p = strings.TrimRight(p, ".,:")
	if p == "" || strings.HasSuffix(p, "/") {
		return ""
	}
	if !strings.Contains(filepath.Base(p), ".") {
		return ""
	}
	return p
}

// filesOf gives a file once per call: a command that names one file twice read it once.
func (p PluginScope) filesOf(matchers []*regexp.Regexp, name string, input map[string]any) []string {
	if p.empty() {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(rel string) {
		if rel != "" && !seen[rel] {
			seen[rel] = true
			out = append(out, rel)
		}
	}
	switch name {
	case "Read":
		path := str(input["file_path"])
		if path == "" || !filepath.IsAbs(path) {
			return nil
		}
		path = filepath.Clean(path)
		for _, r := range p.Roots {
			if rel, ok := strings.CutPrefix(path, r+"/"); ok {
				add(rel)
			}
		}
	case "Bash":
		command := str(input["command"])
		for _, re := range matchers {
			for _, m := range re.FindAllStringSubmatch(command, -1) {
				add(tidyPath(m[1]))
			}
		}
		// A wildcard path reads what the shell expands it to: the files under a root, or under a project-relative
		// directory, it points at.
		dirs := append(append([]string{}, p.Roots...), p.RelDirs...)
		for _, glob := range globsIn(command) {
			for _, f := range p.files {
				for _, d := range dirs {
					if glob.MatchString(d + "/" + f) {
						add(f)
						break
					}
				}
			}
		}
	}
	return out
}

// agentOf: Task is the older name of the Agent tool, and older logs still have it.
func agentOf(name string, input map[string]any) string {
	if name == "Agent" || name == "Task" {
		return str(input["subagent_type"])
	}
	return ""
}
