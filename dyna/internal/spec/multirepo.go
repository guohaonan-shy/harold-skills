package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
)

// InvolvedSection is the section a spec of a multi-repository project has, at level 2 or 3: the repositories this
// spec changes, one bullet each.
const InvolvedSection = "涉及仓库"

var (
	bulletRe     = regexp.MustCompile(`^\s*[-*]\s+(.*)$`)
	nameEndRe    = regexp.MustCompile(`[：:，,（(\s]`)
	ticketLineRe = regexp.MustCompile(`(?m)^\*\*仓库\*\*\s*[：:]\s*(.*)$`)
	nameSplitRe  = regexp.MustCompile(`[、,，\s]+`)
)

// itemName is the repository a bullet names: its first backticked word, or the text up to the first colon, comma,
// bracket or space.
func itemName(item string) string {
	item = strings.TrimSpace(item)
	if strings.HasPrefix(item, "`") {
		if end := strings.Index(item[1:], "`"); end >= 0 {
			return item[1 : end+1]
		}
	}
	if loc := nameEndRe.FindStringIndex(item); loc != nil {
		item = item[:loc[0]]
	}
	return strings.Trim(item, "`")
}

// InvolvedRepos are the repository names a spec's 「涉及仓库」 section lists; ok is false when it has no such section.
func InvolvedRepos(md string) (names []string, ok bool) { return involvedRepos(md) }

// involvedRepos are the names in a spec's 「涉及仓库」 section; ok is false when it has no such section.
func involvedRepos(md string) (names []string, ok bool) {
	fenced, in := false, false
	for _, l := range strings.Split(md, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := headingText.FindStringSubmatch(l); m != nil {
			if in {
				break
			}
			if (len(m[1]) == 2 || len(m[1]) == 3) && sameName(m[2], InvolvedSection) {
				in, ok = true, true
			}
			continue
		}
		if !in {
			continue
		}
		if m := bulletRe.FindStringSubmatch(l); m != nil {
			if n := itemName(m[1]); n != "" {
				names = append(names, n)
			}
		}
	}
	return names, ok
}

// ticketRepos are the names on a ticket's `**仓库**：` line; ok is false when it has no such line.
func ticketRepos(md string) (names []string, ok bool) {
	m := ticketLineRe.FindStringSubmatch(md)
	if m == nil {
		return nil, false
	}
	for _, n := range nameSplitRe.Split(m[1], -1) {
		if n = strings.Trim(n, "`"); n != "" {
			names = append(names, n)
		}
	}
	return names, true
}

func repoNames(rs []repos.Repo) string {
	names := make([]string, len(rs))
	for i, r := range rs {
		names[i] = r.Name
	}
	return strings.Join(names, "、")
}

// unknownRepos is one line per name the table does not have.
func unknownRepos(where string, names []string, rs []repos.Repo) []string {
	var out []string
	for _, n := range names {
		if _, ok := repos.Find(rs, n); !ok {
			out = append(out, fmt.Sprintf("%s里的仓库「%s」不在 ISSUE_TRACKER.md 的「仓库」表里（表里有：%s）。改成表里的仓库名，或先把它加进表", where, n, repoNames(rs)))
		}
	}
	return out
}

// RepoProblems is what a multi-repository project's spec and its tickets lack: the spec's 「涉及仓库」 section, a
// ticket's 「仓库」 line, or a repository name the table does not have. slug is the spec's directory under
// docs/spec/, md its text, dir that directory. Nothing when rs is empty (one repository).
func RepoProblems(slug, md, dir string, rs []repos.Repo) []string {
	if len(rs) == 0 {
		return nil
	}
	var problems []string
	file := "docs/spec/" + slug + "/" + slug + ".md"
	names, ok := involvedRepos(md)
	switch {
	case !ok:
		problems = append(problems, file+" 缺「"+InvolvedSection+"」一节（ISSUE_TRACKER.md 有「仓库」表，这是多仓库项目：列出这份 spec 要改的仓库）。照 idea-loop:to-spec 的模板补")
	case len(names) == 0:
		problems = append(problems, file+" 的「"+InvolvedSection+"」没列仓库：每个要改的仓库一行 `- <仓库名>`。照 idea-loop:to-spec 的模板补")
	default:
		problems = append(problems, unknownRepos(file+" 的「"+InvolvedSection+"」", names, rs)...)
	}
	tdir := filepath.Join(dir, "tickets")
	entries, _ := os.ReadDir(tdir)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		ticket := "docs/spec/" + slug + "/tickets/" + e.Name()
		names, ok := ticketRepos(readOrEmpty(filepath.Join(tdir, e.Name())))
		if !ok || len(names) == 0 {
			problems = append(problems, ticket+" 缺「**仓库**：」一行（多仓库项目：写这张工单改哪几个仓库）。照 idea-loop:to-ticket 的模板补")
			continue
		}
		problems = append(problems, unknownRepos(ticket+" 的「仓库」行", names, rs)...)
	}
	return problems
}
