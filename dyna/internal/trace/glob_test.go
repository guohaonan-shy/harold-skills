package trace

import "testing"

func TestGlobRegexpMultibyte(t *testing.T) {
	for _, c := range []struct {
		glob, path string
		want       bool
	}{
		{"docs/中文/*.md", "docs/中文/a.md", true},
		{"docs/中文/?.md", "docs/中文/甲.md", true},
		{"docs/中文/*.md", "docs/英文/a.md", false},
		{"docs/[中英]文/a.md", "docs/中文/a.md", true},
		{"docs/[中英]文/a.md", "docs/日文/a.md", false},
		{"docs/[!中]文/a.md", "docs/英文/a.md", true},
		{"docs/[!中]文/a.md", "docs/中文/a.md", false},
	} {
		re, err := globRegexp(c.glob)
		if err != nil {
			t.Fatalf("%s: %v", c.glob, err)
		}
		if got := re.MatchString(c.path); got != c.want {
			t.Errorf("%s against %s: %v, want %v", c.glob, c.path, got, c.want)
		}
	}
}
