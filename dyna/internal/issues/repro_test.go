package issues_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

// Worded like a real triage comment that judged a bug real without reproducing it.
const readTheCodeOnly = "<!-- idea-loop -->\n结论：问题属实。\n\n读代码核对，没跑服务；没有写红测试复现。\n"

const ranIt = "<!-- idea-loop -->\n复现到了。\n\n```\n$ curl -s localhost:3000/api/quota\n{\"left\": -1}\n```\n"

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

func TestReproPassesOnAMinimizedCommentWithACommandAndItsOutput(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := open(7, "status:todo", "kind:bug")
	i.Comments = []comment{{Body: ranIt, CreatedAt: "2026-12-02T00:00:00Z", Minimized: true}}
	r := run(p, newFake(i), "repro", p.docs, "7")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `#7`, r.out)
}

func TestReproOnLinearReadsCommentsIncludingResolvedOnes(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()

	resolved := srv.addIssue("FA-7", 7, "已定稿隐藏分拣评论", "Todo", nil)
	resolved.Comments = []fakeLinearComment{
		{ID: "c1", Body: ranIt, CreatedAt: "2026-12-02T00:00:00Z", ResolvedAt: "2026-12-03T00:00:00Z", User: srv.viewer.LinearUser},
	}
	r := runLinear(p, nil, nil, srv, "repro", p.docs, "FA-7")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `FA-7.*有跑过的命令和输出`, r.out)

	missing := srv.addIssue("FA-8", 8, "只读代码没跑", "Backlog", []string{"triage"})
	missing.Comments = []fakeLinearComment{
		{ID: "c2", Body: readTheCodeOnly, CreatedAt: "2026-12-02T00:00:00Z", User: srv.viewer.LinearUser},
		{ID: "c3", Body: "人写的：\n\n```\n$ npm test\n1 failing\n```\n", CreatedAt: "2026-12-02T01:00:00Z", User: srv.viewer.LinearUser},
	}
	r = runLinear(p, nil, nil, srv, "repro", p.docs, "FA-8")
	refused(t, r, `FA-8`)
	mustMatch(t, `没有跑过的命令和输出`, r.err)
}

func TestReproPrefersHomePrivateNoteWithoutReadingRemoteComments(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	notePath := issues.IssueNotePath(p.docs, "7")
	must(t, os.MkdirAll(filepath.Dir(notePath), 0o755))
	must(t, os.WriteFile(notePath, []byte("复现到了。\n\n```\n$ curl -s localhost:3000/api/quota\n{\"left\": -1}\n```\n"), 0o644))

	f := newFake(open(7, "status:triage", "kind:bug"))
	f.fails = func(args []string) bool { return true }
	r := run(p, f, "repro", p.docs, "7")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `#7.*有跑过的命令和输出`, r.out)
	eq(t, len(f.raw), 0)

	pl := docsWith(t, nil, str(linearStageTracker), "")
	lNote := issues.IssueNotePath(pl.docs, "FA-7")
	must(t, os.MkdirAll(filepath.Dir(lNote), 0o755))
	must(t, os.WriteFile(lNote, []byte("复现到了。\n\n```\n$ npm test\n1 failing\n```\n"), 0o644))
	srv := newFakeLinearServer()
	rl := runLinear(pl, nil, nil, srv, "repro", pl.docs, "FA-7")
	eq(t, rl.code, 0, rl.err)
	mustMatch(t, `FA-7.*有跑过的命令和输出`, rl.out)
	eq(t, len(srv.queries), 0)
}

func TestReproFallsBackToIndexedCleanCommentWhenPrivateNoteHasNoCodeBlock(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	notePath := issues.IssueNotePath(p.docs, "9")
	must(t, os.MkdirAll(filepath.Dir(notePath), 0o755))
	must(t, os.WriteFile(notePath, []byte("只有文字说明，还没贴代码块\n"), 0o644))
	must(t, issues.RecordComment(p.docs, "9", "901", "2026-12-02T00:00:00Z"))

	i := open(9, "status:triage", "kind:bug")
	i.Comments = []comment{
		{URL: "https://github.com/o/r/issues/9#issuecomment-901", Body: "无标记但记在索引里：\n\n```\n$ go test\nFAIL\n```\n", CreatedAt: "2026-12-02T00:00:00Z"},
	}
	r := run(p, newFake(i), "repro", p.docs, "9")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `#9.*有跑过的命令和输出`, r.out)

	pl := docsWith(t, nil, str(linearStageTracker), "")
	must(t, issues.RecordComment(pl.docs, "FA-9", "c-idx", "2026-12-02T00:00:00Z"))
	srv := newFakeLinearServer()
	it := srv.addIssue("FA-9", 9, "索引评论", "Todo", nil)
	it.Comments = []fakeLinearComment{
		{ID: "c-idx", Body: "无标记但记在索引里：\n\n```\n$ go test\nFAIL\n```\n", CreatedAt: "2026-12-02T00:00:00Z", User: srv.viewer.LinearUser},
	}
	rl := runLinear(pl, nil, nil, srv, "repro", pl.docs, "FA-9")
	eq(t, rl.code, 0, rl.err)
	mustMatch(t, `FA-9.*有跑过的命令和输出`, rl.out)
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
