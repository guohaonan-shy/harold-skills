// Package repos reads the 「仓库」 table of a project's ISSUE_TRACKER.md: the code repositories one product spans.
// A project with that section is a multi-repository project; one without it is one repository, and everything
// that reads the table behaves as before.
package repos

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Heading is the section's name, a level-2 heading of ISSUE_TRACKER.md.
const Heading = "仓库"

// The table's columns, found by their names.
const (
	ColRepo   = "仓库"
	ColPath   = "本地路径"
	ColBranch = "主分支"
	ColAbout  = "管什么"
)

var columns = []string{ColRepo, ColPath, ColBranch, ColAbout}

// Repo is one row of the table.
type Repo struct {
	Name   string `json:"name"`   // the last part of the 仓库 cell: what a spec's 「涉及仓库」 and a ticket's 「仓库」 line write
	Slug   string `json:"repo"`   // the 仓库 cell as written: `<owner>/<repo>`, a clone URL, or a bare name
	Path   string `json:"path"`   // the local clone, `~` expanded
	Branch string `json:"branch"` // the main branch
	About  string `json:"about"`
}

// Read is the table of the project <docs> belongs to (its ISSUE_TRACKER.md is next to docs/). Nil when there is no
// tracker or no 「仓库」 section.
func Read(docs string) ([]Repo, error) {
	abs, _ := filepath.Abs(docs)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(abs), "ISSUE_TRACKER.md"))
	if err != nil {
		return nil, nil
	}
	return Parse(string(b), userHome())
}

func userHome() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

var headingRe = regexp.MustCompile(`^#{1,6}\s`)

// section is the lines under `## 仓库` up to the next heading; ok is false when there is no such heading.
func section(md string) (lines []string, ok bool) {
	all := strings.Split(md, "\n")
	for i, l := range all {
		if strings.TrimSpace(l) != "## "+Heading {
			continue
		}
		for _, l := range all[i+1:] {
			if headingRe.MatchString(l) {
				break
			}
			lines = append(lines, l)
		}
		return lines, true
	}
	return nil, false
}

func cells(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i, p := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(p), "`")
	}
	return parts
}

var sepRe = regexp.MustCompile(`^\|?\s*:?-{2,}`)

// table is the header and rows of the first table in lines; nil when there is none.
func table(lines []string) (header []string, rows [][]string) {
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "|") {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, nil
	}
	header = cells(lines[start])
	for _, l := range lines[start+1:] {
		t := strings.TrimSpace(l)
		if !strings.HasPrefix(t, "|") {
			break
		}
		if sepRe.MatchString(t) {
			continue
		}
		rows = append(rows, cells(t))
	}
	return header, rows
}

// IsTable: the tracker has a 「仓库」 section holding a table with the four columns. The one-line section of the old
// issue model (it named the one repository) is not.
func IsTable(md string) bool {
	lines, ok := section(md)
	if !ok {
		return false
	}
	header, _ := table(lines)
	return header != nil && len(missingColumns(header)) == 0
}

func missingColumns(header []string) []string {
	var missing []string
	for _, c := range columns {
		found := false
		for _, h := range header {
			if h == c {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, c)
		}
	}
	return missing
}

// Parse reads the 「仓库」 table of an ISSUE_TRACKER.md: one Repo per row, `~` in a path expanded against home.
// Nil, nil when the section is missing (one repository). An error, naming what to fix, when the section has no
// table, the header lacks a column, a row lacks the name, path or branch, a path is relative, or two rows share a
// name.
func Parse(md, home string) ([]Repo, error) {
	lines, ok := section(md)
	if !ok {
		return nil, nil
	}
	header, rows := table(lines)
	if header == nil {
		return nil, fmt.Errorf("ISSUE_TRACKER.md 的「%s」一节没有表：写成一张表，列「%s」", Heading, strings.Join(columns, "」「"))
	}
	if missing := missingColumns(header); len(missing) > 0 {
		return nil, fmt.Errorf("ISSUE_TRACKER.md 的「%s」表缺列「%s」：表头要有「%s」", Heading, strings.Join(missing, "」「"), strings.Join(columns, "」「"))
	}
	at := map[string]int{}
	for i, h := range header {
		at[h] = i
	}
	get := func(row []string, col string) string {
		if i := at[col]; i < len(row) {
			return row[i]
		}
		return ""
	}
	var out []Repo
	seen := map[string]bool{}
	for _, row := range rows {
		slug, path, branch := get(row, ColRepo), get(row, ColPath), get(row, ColBranch)
		if slug == "" && path == "" && branch == "" {
			continue
		}
		if slug == "" || path == "" || branch == "" {
			return nil, fmt.Errorf("ISSUE_TRACKER.md 的「%s」表有一行缺「%s」「%s」或「%s」：%s", Heading, ColRepo, ColPath, ColBranch, strings.Join(row, " | "))
		}
		full := expand(path, home)
		if !filepath.IsAbs(full) {
			return nil, fmt.Errorf("ISSUE_TRACKER.md 的「%s」表里 %s 的本地路径「%s」不是绝对路径：写绝对路径或 ~/ 开头", Heading, slug, path)
		}
		name := nameOf(slug)
		if seen[name] {
			return nil, fmt.Errorf("ISSUE_TRACKER.md 的「%s」表里有两行都叫 %s：仓库名要各不相同", Heading, name)
		}
		seen[name] = true
		out = append(out, Repo{Name: name, Slug: slug, Path: filepath.Clean(full), Branch: branch, About: get(row, ColAbout)})
	}
	return out, nil
}

func expand(path, home string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}

// nameOf is the last part of a 仓库 cell: `acme/api`, `https://host/acme/api.git` and `git@host:acme/api.git` are
// all `api`.
func nameOf(slug string) string {
	s := strings.TrimSuffix(strings.TrimRight(slug, "/"), ".git")
	if i := strings.LastIndexAny(s, "/:"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func isURL(slug string) bool {
	return strings.Contains(slug, "://") || strings.HasPrefix(slug, "git@")
}

// CloneCommand is the command that puts the repository at its local path. A `<owner>/<repo>` cell clones from
// GitHub; a URL clones from itself; a bare name has no remote to give, so the command leaves a blank for it.
func (r Repo) CloneCommand() string {
	switch {
	case isURL(r.Slug):
		return "git clone " + r.Slug + " " + r.Path
	case strings.Contains(r.Slug, "/"):
		return "git clone https://github.com/" + strings.TrimSuffix(r.Slug, ".git") + ".git " + r.Path
	default:
		return "git clone <" + r.Name + " 的远端地址> " + r.Path
	}
}

// GitHubRepo is the `<owner>/<repo>` a PR of this repository is looked for in: the 仓库 cell as written, or the last
// two parts of a clone URL. A bare name has no owner, so it is an error naming what to write instead; it does not guess.
func (r Repo) GitHubRepo() (string, error) {
	s := strings.TrimSuffix(strings.TrimRight(r.Slug, "/"), ".git")
	if isURL(s) {
		if i := strings.Index(s, "://"); i >= 0 {
			s = s[i+3:]
			if j := strings.Index(s, "/"); j >= 0 {
				s = s[j+1:]
			}
		} else if j := strings.Index(s, ":"); j >= 0 {
			s = s[j+1:]
		}
	}
	parts := strings.Split(s, "/")
	if len(parts) < 2 || parts[len(parts)-2] == "" || parts[len(parts)-1] == "" {
		return "", fmt.Errorf("ISSUE_TRACKER.md 的「%s」表里 %s 只写了名字，找它的 PR 要 <owner>/<repo>：把「%s」格写成 <owner>/<repo> 或 clone 地址", Heading, r.Name, ColRepo)
	}
	return parts[len(parts)-2] + "/" + parts[len(parts)-1], nil
}

// Locate is nil when the local clone is there; otherwise an error that gives the clone command. It does not guess
// another place.
func (r Repo) Locate() error {
	if st, err := os.Stat(r.Path); err == nil && st.IsDir() {
		return nil
	}
	return fmt.Errorf("仓库 %s 的本地路径 %s 不存在（ISSUE_TRACKER.md 的「%s」表）：先 clone：%s", r.Name, r.Path, Heading, r.CloneCommand())
}

// Find is the row a spec or a ticket means by name: the short name, or the 仓库 cell as written.
func Find(rs []Repo, name string) (Repo, bool) {
	name = strings.Trim(strings.TrimSpace(name), "`")
	for _, r := range rs {
		if r.Name == name || r.Slug == name {
			return r, true
		}
	}
	return Repo{}, false
}
