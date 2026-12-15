package bypass

import (
	"reflect"
	"strings"
	"testing"
)

func TestBareTakesOutWhatAShellDoesNotRun(t *testing.T) {
	for in, want := range map[string]string{
		`git commit -m "git push later"`:                   `git commit -m "              "`,
		`echo 'a; git merge x' && git push`:                `echo '              ' && git push`,
		"git commit -m \"line one\ngit push\"":             "git commit -m \"" + strings.Repeat(" ", 17) + "\"",
		"cat > x <<'EOF'\ngh pr view 1\ngit push\nEOF\nls": "cat > x <<'EOF'\nls",
		"cat <<-EOF\n\tgit push\n\tEOF":                    "cat <<-EOF\n",
		`grep "a \" git push" f`:                           `grep "             " f`,
		`echo it's; git push`:                              `echo it's; git push`, // an unclosed quote: left as written
		"cat <<< git push":                                 "cat <<< git push",
		"sed 's/a/b/' f | git push":                        "sed '      ' f | git push",
	} {
		if got := Bare(in); got != want {
			t.Errorf("Bare(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestACommitMessageWrittenThroughAHeredocIsNotWhatTheCommandRuns(t *testing.T) {
	cmd := "git commit -m \"$(cat <<'EOF'\nfix: git push on a detached head\ngh pr view 3\nEOF\n)\" && git push"
	if got := Bare(cmd); strings.Contains(got, "detached") || !strings.HasSuffix(got, "&& git push") {
		t.Fatalf("%q", got)
	}
	if got := Hits(Bare(cmd)); !reflect.DeepEqual(got, []string{"git push"}) {
		t.Fatal(got)
	}
}

func TestATextThatOnlyTalksAboutACommandIsNotACommandOnceBare(t *testing.T) {
	for _, cmd := range []string{
		`git commit -m "fix: git push on a detached head"`,
		"python3 - <<'EOF'\nprint('gh pr view')\nEOF",
		`echo "gh pr merge 3; git push"`,
	} {
		if got := Hits(Bare(cmd)); len(got) != 0 {
			t.Errorf("%q: %v", cmd, got)
		}
	}
	// What the guards judge is the line as written: they do not use Bare.
	if got := Hits(`echo "gh pr merge 3"`); len(got) != 1 {
		t.Fatal(got)
	}
}
