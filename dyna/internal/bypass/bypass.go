// Package bypass is the one table of what a hand-written `gh` / `git` command should have been: a dyna command that
// already does it. Three places read it: `dyna issues guard` and `dyna worktree guard` block the two rows they are
// about, and `dyna trace` counts every row as a detour a session took.
//
// When a dyna command is added that replaces a hand-written one, add its row here in the same change; the test in
// the app package fails for a row that points at a dyna command that does not exist.
package bypass

import (
	"regexp"
	"strings"
)

// StatusLabelPrefix starts every status label; it is the same text as issues.Prefix (a test in the issues package
// holds the two together), repeated here because issues imports this package.
const StatusLabelPrefix = "status:"

// Row is one hand-written command and the dyna command that replaces it.
type Row struct {
	// Key is the short name the hand-written command is counted under.
	Key string
	// Dyna lists the dyna commands (module and subcommand, as `dyna registry` names them) that do it instead.
	Dyna []string
	hit  func(segment string) bool
}

// Hits reports whether one command segment (see Segments) is this hand-written command.
func (r Row) Hits(segment string) bool { return r.hit(segment) }

const (
	word    = `(?:"[^"]*"|'[^']*'|\S+)`
	gitOpts = `(?:\s+(?:-[Cc]\s+` + word + `|--(?:git-dir|work-tree|namespace)\s+` + word + `|--[\w-]+(?:=` + word + `)?))*`
	ghOpts  = `(?:\s+(?:-R|--repo)(?:\s+|=)` + word + `)*`
)

var (
	labelFlag = regexp.MustCompile(`--(?:add|remove)-label(?:\s+|=)["']?([^\s"']+)`)
	// `dyna git push` is the dyna command, not a hand-written `git push` with something in front of it.
	dynaGit      = regexp.MustCompile(`(?:^|[\s/])dyna\s+git\s`)
	gitMergeSkip = regexp.MustCompile(`(?:^|\s)--(?:ff-only|squash|no-commit|abort|continue|quit)(?:\s|$)`)
	split        = regexp.MustCompile(`&&|\|\||[;|\n]`)
	leading      = regexp.MustCompile(`^\s*(?:cd\s+` + word + `|[A-Za-z_]\w*=` + word + `)(?:\s+|$)`)
)

func gh(sub string) func(string) bool {
	re := regexp.MustCompile(`\bgh` + ghOpts + `\s+` + sub + `\b`)
	return re.MatchString
}

func git(sub string) func(string) bool {
	re := regexp.MustCompile(`(?:^|\s)git` + gitOpts + `\s+` + sub + `(?:\s|$)`)
	return func(seg string) bool { return re.MatchString(seg) && !dynaGit.MatchString(seg) }
}

func gitMerge(seg string) bool {
	return git(`merge`)(seg) && !gitMergeSkip.MatchString(seg)
}

// editsStatusLabel is `gh issue edit` adding or removing a status:* label; any other label goes through.
func editsStatusLabel(seg string) bool {
	if !gh(`issue\s+edit`)(seg) {
		return false
	}
	for _, m := range labelFlag.FindAllStringSubmatch(seg, -1) {
		for _, l := range strings.Split(m[1], ",") {
			if strings.HasPrefix(strings.TrimSpace(l), StatusLabelPrefix) {
				return true
			}
		}
	}
	return false
}

// Keys of the rows the two guards enforce.
const (
	KeyIssueStatus    = "gh issue edit status"
	KeyWorktreeRemove = "git worktree remove"
)

// Table is the hand-written commands that have a dyna command.
var Table = []Row{
	{Key: KeyIssueStatus, Dyna: []string{"issues set"}, hit: editsStatusLabel},
	{Key: "gh issue create", Dyna: []string{"issues new"}, hit: gh(`issue\s+create`)},
	{Key: "gh issue view", Dyna: []string{"issues read", "issues show"}, hit: gh(`issue\s+view`)},
	{Key: "git worktree add", Dyna: []string{"worktree add"}, hit: git(`worktree\s+add`)},
	{Key: KeyWorktreeRemove, Dyna: []string{"worktree remove"}, hit: git(`worktree\s+remove`)},
	{Key: "gh pr create", Dyna: []string{"pr open"}, hit: gh(`pr\s+create`)},
	{Key: "gh pr ready", Dyna: []string{"pr ready"}, hit: gh(`pr\s+ready`)},
	{Key: "gh pr merge", Dyna: []string{"pr merge"}, hit: gh(`pr\s+merge`)},
	{Key: "gh pr view", Dyna: []string{"pr view"}, hit: gh(`pr\s+view`)},
	{Key: "gh pr checks", Dyna: []string{"pr checks"}, hit: gh(`pr\s+checks`)},
	{Key: "git push", Dyna: []string{"git push"}, hit: git(`push`)},
	{Key: "git merge", Dyna: []string{"git merge"}, hit: gitMerge},
}

// Segments splits a shell command line into its commands at `&&`, `||`, `;`, `|` and newlines, and takes the leading
// `cd <dir>` and `NAME=value` off each, so what is left starts with the command itself. Empty segments are dropped.
func Segments(command string) []string {
	var out []string
	for _, seg := range split.Split(command, -1) {
		for {
			loc := leading.FindStringIndex(seg)
			if loc == nil {
				break
			}
			seg = seg[loc[1]:]
		}
		if seg = strings.TrimSpace(seg); seg != "" {
			out = append(out, seg)
		}
	}
	return out
}

var heredocStart = regexp.MustCompile(`^<<-?\s*(?:'([^']+)'|"([^"]+)"|([A-Za-z_]\w*))`)

// Bare is the command line with the text a shell does not run taken out: what is inside quotes becomes spaces (the
// quotes stay), and the body of a here-document is dropped. A commit message or a script written through a
// heredoc that talks about `git push` is then not a `git push`. It is for counting what a session did; the guards
// judge the line as written, so they do not use it. A line with an unclosed quote comes back unchanged.
func Bare(command string) string {
	rs := []rune(command)
	var out strings.Builder
	var quote rune
	var pending []string // heredoc delimiters whose body starts after the current line
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case quote == 0 && c == '\\' && i+1 < len(rs):
			out.WriteRune(c)
			out.WriteRune(rs[i+1])
			i++
		case quote == '"' && c == '\\' && i+1 < len(rs):
			out.WriteString("  ")
			i++
		case quote != 0 && c == quote:
			out.WriteRune(c)
			quote = 0
		case quote != 0:
			out.WriteRune(' ')
		case c == '\'' || c == '"':
			quote = c
			out.WriteRune(c)
		case c == '<' && i+2 < len(rs) && rs[i+1] == '<' && rs[i+2] != '<' && (i == 0 || rs[i-1] != '<'):
			m := heredocStart.FindStringSubmatch(string(rs[i:]))
			if m == nil {
				out.WriteRune(c)
				continue
			}
			delim := m[1] + m[2] + m[3]
			pending = append(pending, delim)
			out.WriteString(m[0])
			i += len([]rune(m[0])) - 1
		case c == '\n' && len(pending) > 0:
			out.WriteRune(c)
			i = afterBodies(rs, i+1, pending) - 1
			pending = nil
		default:
			out.WriteRune(c)
		}
	}
	if quote != 0 {
		return command
	}
	return out.String()
}

// afterBodies is the index just past the here-document bodies that start at pos: each body runs to the line that is
// its delimiter (surrounding blanks allowed, as `<<-` does), or to the end of the text.
func afterBodies(rs []rune, pos int, delims []string) int {
	for _, delim := range delims {
		for pos < len(rs) {
			end := pos
			for end < len(rs) && rs[end] != '\n' {
				end++
			}
			line := strings.TrimSpace(string(rs[pos:end]))
			pos = min(end+1, len(rs))
			if line == delim {
				break
			}
		}
	}
	return pos
}

// Hits is the key of every row a command line hits, one entry per segment and row, in order.
func Hits(command string) []string {
	var keys []string
	for _, seg := range Segments(command) {
		for _, row := range Table {
			if row.hit(seg) {
				keys = append(keys, row.Key)
			}
		}
	}
	return keys
}

// Has reports whether a command line hits the row with this key.
func Has(command, key string) bool {
	for _, k := range Hits(command) {
		if k == key {
			return true
		}
	}
	return false
}
