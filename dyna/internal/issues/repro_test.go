package issues_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

// A triage comment like the one that let an unreproduced bug through: it says the code was read, nothing was run.
const readTheCodeOnly = "<!-- idea-loop -->\n结论：问题属实。\n\n读代码核对，没跑服务；没有写红测试复现。\n"

// An evidence comment with a command and what it printed.
const ranIt = "<!-- idea-loop -->\n复现到了。\n\n```\n$ curl -s localhost:3000/api/quota\n{\"left\": -1}\n```\n"

// A code block with only the command, no output.
const commandOnly = "<!-- idea-loop -->\n跑了：\n\n```\nnpm test\n```\n"

func TestReproFailsWhenTheEvidenceCommentOnlyReadTheCodeAndSaysWhatToDoNext(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := open(7, "status:triage", "kind:bug")
	i.Comments = []comment{{Body: readTheCodeOnly, CreatedAt: "2026-12-01T00:00:00Z"}}
	r := run(p, newFake(i), "repro", p.docs, "7")
	refused(t, r, `#7`)
	mustMatch(t, `没有跑过的命令和输出`, r.err)
	mustMatch(t, `idea-loop:verify`, r.err)
}

func TestReproPassesOnACommentWithACommandAndItsOutput(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := open(7, "status:triage", "kind:bug")
	i.Comments = []comment{{Body: readTheCodeOnly, CreatedAt: "2026-12-01T00:00:00Z"}, {Body: ranIt, CreatedAt: "2026-12-02T00:00:00Z"}}
	r := run(p, newFake(i), "repro", p.docs, "7")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `#7`, r.out)
}

func TestReproDoesNotCountAOneLineCodeBlock(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := open(7, "status:triage")
	i.Comments = []comment{{Body: commandOnly, CreatedAt: "2026-12-01T00:00:00Z"}}
	refused(t, run(p, newFake(i), "repro", p.docs, "7"), `没有跑过的命令和输出`)
}

func TestReproDoesNotCountACommentIdeaLoopDidNotWrite(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := open(7, "status:triage")
	i.Comments = []comment{{Body: "我这边试了：\n\n```\n$ npm test\n1 failing\n```\n", CreatedAt: "2026-12-01T00:00:00Z"}}
	refused(t, run(p, newFake(i), "repro", p.docs, "7"), `没有跑过的命令和输出`)
}

func TestReproFileChecksACommentNotPostedYetWithoutDocsOrGH(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.md")
	good := filepath.Join(dir, "good.md")
	must(t, os.WriteFile(bad, []byte("结论：问题属实。读代码核对，没跑服务。\n"), 0o644))
	must(t, os.WriteFile(good, []byte("复现到了。\n\n~~~\n$ node repro.mjs\nexpected 3, got 0\n~~~\n"), 0o644))
	r := cli(p, nil, nil, "issues", "repro", "--file", bad)
	refused(t, r, `没有跑过的命令和输出`)
	mustMatch(t, `idea-loop:verify`, r.err)
	r = cli(p, nil, nil, "issues", "repro", "--file", good)
	eq(t, r.code, 0, r.err)
	refused(t, cli(p, nil, nil, "issues", "repro", "--file", filepath.Join(dir, "none.md")), `none.md`)
}

func TestReproInALinearProjectPointsToTheFileForm(t *testing.T) {
	p := docsWith(t, nil, str(linearTracker), "")
	refused(t, cli(p, nil, nil, "issues", "repro", p.docs, "FA-7"), `--file`)
}

func TestHasRunOutputNeedsAFencedBlockOfAtLeastTwoLines(t *testing.T) {
	cases := map[string]bool{
		ranIt:                           true,
		commandOnly:                     false,
		readTheCodeOnly:                 false,
		"```\n\n$ ls\n\n```\n":          false,
		"```sh\n$ ls\na.txt\n```":       true,
		"  ```\n  $ ls\n  a.txt\n  ```": true,
		"`$ ls` 输出 `a.txt`":             false,
	}
	for body, want := range cases {
		eq(t, issues.HasRunOutput(body), want, body)
	}
}
