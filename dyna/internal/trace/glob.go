package trace

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
	"unicode"
)

// Paths a Bash command writes with a wildcard (`cat idea-loop/skills/*/demo/*.md`) read the files the shell expands
// them to. dyna does not run the shell, so it reads each such word as a glob and holds it against files it knows of.

// wordSep splits a command into words the way the replay runner did: at spaces, quotes, `=`, parentheses, backticks
// and shell operators.
var wordSep = regexp.MustCompile("[\\s'\"`=();|&<>]+")

// globWords is the words of a command that have a `*`, `?` or `[`, a leading `./` dropped.
func globWords(command string) []string {
	var out []string
	for _, word := range wordSep.Split(command, -1) {
		if strings.ContainsAny(word, "*?[") {
			out = append(out, trimDotSlash(word))
		}
	}
	return out
}

// globsIn is the glob words of a command that are a valid pattern, each as a whole-path regexp. A word that is no
// valid pattern (`[z-a]`, an unknown class) is only text: it is left out, and the literal paths around it still count
// by the other rules.
func globsIn(command string) []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, word := range globWords(command) {
		if re, err := globRegexp(word); err == nil {
			out = append(out, re)
		}
	}
	return out
}

// referenceGlobsIn is the reference files among refs (paths from `skills/` on) that a glob word of the command points
// at. The word is held against them from its own `skills/` segment on, so the plugin cache, a checkout and a version
// wildcard before it all read alike; a word with no `skills/` segment names none.
func referenceGlobsIn(command string, refs []string) []string {
	if len(refs) == 0 {
		return nil
	}
	var out []string
	for _, word := range globWords(command) {
		at := skillsSegment(word)
		if at < 0 {
			continue
		}
		re, err := globRegexp(word[at:])
		if err != nil {
			continue
		}
		for _, ref := range refs {
			if re.MatchString(ref) {
				out = append(out, ref)
			}
		}
	}
	return out
}

// skillsSegment is where the first `skills/` that starts a path segment is in a word, -1 when none does.
func skillsSegment(word string) int {
	for k := 0; ; {
		i := strings.Index(word[k:], "skills/")
		if i < 0 {
			return -1
		}
		if at := k + i; at == 0 || word[at-1] == '/' {
			return at
		}
		k += i + 1
	}
}

func trimDotSlash(s string) string {
	for strings.HasPrefix(s, "./") {
		s = s[2:]
	}
	return s
}

// globRegexp reads a glob word by bash's rules: `*` does not cross a `/`, `**` does (and `**/` may also stand for no
// directory at all), `?` is one character but not `/`, `[…]` is a bracket expression (see bracketClass). A `[` that
// opens no bracket expression is a plain `[`.
func globRegexp(glob string) (*regexp.Regexp, error) {
	var re strings.Builder
	re.WriteString("^")
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch {
		case c == '*' && i+1 < len(glob) && glob[i+1] == '*':
			i++
			if i+1 < len(glob) && glob[i+1] == '/' {
				i++
				re.WriteString("(?:.*/)?")
			} else {
				re.WriteString(".*")
			}
		case c == '*':
			re.WriteString("[^/]*")
		case c == '?':
			re.WriteString("[^/]")
		case c == '[':
			class, end, ok, err := bracketClass(glob, i)
			if err != nil {
				return nil, err
			}
			if !ok {
				re.WriteString(`\[`)
				continue
			}
			re.WriteString(class)
			i = end
		default:
			re.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	re.WriteString("$")
	return regexp.Compile(re.String())
}

// bracketClass reads the bracket expression that opens at glob[i] as a character class that never matches `/`, and
// the index of its closing `]`. `!` or `^` first negates it, a `]` right after that is a member, `[:name:]` is a POSIX
// class. ok is false when no bracket expression opens here (no closing `]`, or a `/` inside: the shell then reads the
// `[` as itself); err when the expression is no valid class (a range written backwards, an unknown class name).
//
// Go's regexp has no lookahead, so `/` cannot be kept out by a guard the way the replay runner did (`(?!/)[…]`): the
// class is parsed into rune ranges and `/` is cut out of them.
func bracketClass(glob string, i int) (class string, end int, ok bool, err error) {
	j := i + 1
	negated := j < len(glob) && (glob[j] == '!' || glob[j] == '^')
	if negated {
		j++
	}
	var body strings.Builder
	if j < len(glob) && glob[j] == ']' {
		body.WriteString(`\]`)
		j++
	}
	for j < len(glob) && glob[j] != ']' {
		if strings.HasPrefix(glob[j:], "[:") {
			if close := strings.Index(glob[j+2:], ":]"); close >= 0 {
				body.WriteString(glob[j : j+2+close+2])
				j += 2 + close + 2
				continue
			}
		}
		switch glob[j] {
		case '/':
			return "", 0, false, nil
		case '\\', ']', '^', '[':
			body.WriteByte('\\')
		}
		body.WriteByte(glob[j])
		j++
	}
	if j >= len(glob) {
		return "", 0, false, nil
	}
	src := "[" + body.String() + "]"
	if negated {
		src = "[^" + body.String() + "]"
	}
	ranges, err := classRanges(src)
	if err != nil {
		return "", 0, false, err
	}
	return classOf(withoutSlash(ranges)), j, true, nil
}

// classRanges is the rune ranges (lo, hi pairs) a character class written in Go's syntax stands for.
func classRanges(src string) ([]rune, error) {
	parsed, err := syntax.Parse(src, syntax.Perl)
	if err != nil {
		return nil, err
	}
	switch parsed.Op {
	case syntax.OpCharClass:
		return parsed.Rune, nil
	case syntax.OpLiteral:
		if len(parsed.Rune) == 1 && parsed.Flags&syntax.FoldCase == 0 {
			return []rune{parsed.Rune[0], parsed.Rune[0]}, nil
		}
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return []rune{0, unicode.MaxRune}, nil
	case syntax.OpNoMatch:
		return nil, nil
	}
	return nil, fmt.Errorf("认不出字符组 %s", src)
}

func withoutSlash(ranges []rune) []rune {
	var out []rune
	for k := 0; k+1 < len(ranges); k += 2 {
		lo, hi := ranges[k], ranges[k+1]
		if lo <= '/' && '/' <= hi {
			if lo < '/' {
				out = append(out, lo, '/'-1)
			}
			if hi > '/' {
				out = append(out, '/'+1, hi)
			}
			continue
		}
		out = append(out, lo, hi)
	}
	return out
}

// classOf writes rune ranges as a class; no ranges is a class nothing matches.
func classOf(ranges []rune) string {
	if len(ranges) == 0 {
		return `[^\x00-\x{10FFFF}]`
	}
	var b strings.Builder
	b.WriteString("[")
	for k := 0; k+1 < len(ranges); k += 2 {
		fmt.Fprintf(&b, `\x{%x}`, ranges[k])
		if ranges[k+1] != ranges[k] {
			fmt.Fprintf(&b, `-\x{%x}`, ranges[k+1])
		}
	}
	b.WriteString("]")
	return b.String()
}
