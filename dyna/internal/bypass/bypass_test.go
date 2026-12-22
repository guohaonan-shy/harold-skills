package bypass

import (
	"reflect"
	"testing"
)

// One command that hits each row of the table.
var samples = map[string]string{
	"gh issue edit status": "gh issue edit 5 --add-label status:todo",
	"gh issue create":      `gh issue create --title "x" --body y`,
	"gh issue view":        "gh issue view 5 --json labels",
	"git worktree add":     "git worktree add ../wt -b issue/5-x",
	"git worktree remove":  "git worktree remove ../wt",
	"gh pr create":         "gh pr create --fill",
	"gh pr ready":          "gh pr ready 7",
	"gh pr merge":          "gh pr merge 7 --squash",
	"gh pr view":           "gh pr view 7",
	"gh pr checks":         "gh pr checks 7",
	"git push":             "git push origin issue/5-x",
	"git merge":            "git merge origin/main",
}

func TestEveryRowOfTheTableHasACommandThatHitsIt(t *testing.T) {
	for _, row := range Table {
		cmd, ok := samples[row.Key]
		if !ok {
			t.Errorf("no sample for row %q", row.Key)
			continue
		}
		if got := Hits(cmd); !reflect.DeepEqual(got, []string{row.Key}) {
			t.Errorf("%q: hits %v, want only %q", cmd, got, row.Key)
		}
		if len(row.Dyna) == 0 {
			t.Errorf("row %q names no dyna command", row.Key)
		}
	}
	if len(samples) != len(Table) {
		t.Errorf("%d samples for %d rows", len(samples), len(Table))
	}
}

func TestOptionsBeforeTheSubcommandAndLeadingCdOrAssignmentsStillHit(t *testing.T) {
	for cmd, want := range map[string]string{
		"git -C dir push":                                           "git push",
		"git -c user.name=x -C dir push origin x":                   "git push",
		`git -C "my dir" push`:                                      "git push",
		"git --no-pager merge x":                                    "git merge",
		"git --git-dir /r/.git worktree add x":                      "git worktree add",
		"gh -R o/r pr view 1":                                       "gh pr view",
		"gh --repo o/r pr view 1":                                   "gh pr view",
		"gh pr view 1 -R o/r":                                       "gh pr view",
		"FOO=1 git push":                                            "git push",
		`FOO="a b" BAR=2 git push`:                                  "git push",
		"cd x && git push":                                          "git push",
		"cd 'my dir' && FOO=1 gh pr checks 3":                       "gh pr checks",
		"gh -R o/r issue edit 3 --add-label status:done":            "gh issue edit status",
		"/opt/homebrew/bin/gh issue edit 3 --add-label status:todo": "gh issue edit status",
	} {
		if got := Hits(cmd); !reflect.DeepEqual(got, []string{want}) {
			t.Errorf("%q: hits %v, want [%s]", cmd, got, want)
		}
	}
}

func TestWhatIsNotAHandWrittenDynaCommandDoesNotHit(t *testing.T) {
	for _, cmd := range []string{
		"git status",
		"git log --oneline",
		"git pull",
		"git merge-base a b",
		"git worktree list",
		"git worktree prune",
		"gh issue list",
		"gh issue comment 1 --body x",
		"gh issue edit 1 --add-label kind:bug",
		"gh issue edit 1 --add-label priority:P0 --add-label kind:bug",
		"gh pr list",
		"gh pr diff 1",
		"gh api repos/o/r/issues",
		"dyna git push",
		"dyna git merge origin/main",
		"~/.idea-loop/bin/dyna git push",
		"dyna pr view 3",
		"dyna issues set docs todo 5",
		"echo ok",
		"",
	} {
		if got := Hits(cmd); len(got) != 0 {
			t.Errorf("%q should not hit: %v", cmd, got)
		}
	}
}

func TestGitMergeNonMergeModesDoNotHitWhileRegularMergesDo(t *testing.T) {
	for _, cmd := range []string{
		"git merge --ff-only origin/main",
		"git merge --ff-only",
		"git -C repo merge --ff-only origin/main",
		"git merge --squash feat/x",
		"git merge origin/main --squash",
		"git merge --no-commit feat/x",
		"git merge --no-commit --no-ff feat/x",
		"git merge --abort",
		"git merge --continue",
		"git merge --quit",
		"dyna git merge origin/main",
	} {
		if got := Hits(cmd); len(got) != 0 {
			t.Errorf("%q should not hit: %v", cmd, got)
		}
	}
	for _, cmd := range []string{
		"git merge origin/main",
		"git -C repo merge main",
		"git --no-pager merge main",
		"git merge feature--squash",
		"git merge --ff-only-custom origin/main",
		"git merge --abort2",
		"git merge --squash=x feat",
		"git merge origin/--ff-only",
		"git merge --ff-only && git merge origin/main",
	} {
		if got := Hits(cmd); !reflect.DeepEqual(got, []string{"git merge"}) {
			t.Errorf("%q: hits %v, want [git merge]", cmd, got)
		}
	}
}

func TestEachSegmentIsCountedAndCdOnlyOrAssignmentOnlySegmentsAreNot(t *testing.T) {
	got := Hits("cd x && git push && npm test; git push\nFOO=1 | git merge origin/main")
	if want := []string{"git push", "git push", "git merge"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if segs := Segments("cd x && FOO=1 && npm test"); !reflect.DeepEqual(segs, []string{"npm test"}) {
		t.Fatalf("%v", segs)
	}
}
