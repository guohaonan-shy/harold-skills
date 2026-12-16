package issues_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

func TestGitHubNoteSupersedeMinimizesOldIdeaLoopCommentsOnly(t *testing.T) {
	iss := open(10, "status:triage")
	iss.Comments = []comment{
		{ID: "IC_human", Body: "这是人手写的讨论", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "IC_legacy", Body: "🤖 idea-loop：旧前缀分拣日志", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "IC_legacy_html", Body: "<!-- idea-loop -->\n旧 HTML 标记草稿", CreatedAt: "2026-01-01T00:02:30Z"},
		{ID: "IC_marked", Body: issues.AIMarker + "\n\n旧的临时方案", CreatedAt: "2026-01-01T00:03:00Z"},
		{ID: "IC_already_hidden", Body: issues.AIMarker + "\n\n早已隐藏的草稿", CreatedAt: "2026-01-01T00:04:00Z", Minimized: true},
	}
	f := newFake(iss)
	p := docsWith(t, nil, nil, "o/r")
	bodyFile := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(bodyFile, []byte("最终方案摘要"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := run(p, f, "note", p.docs, "10", bodyFile, "--supersede")
	if r.code != 0 {
		t.Fatalf("unexpected exit %d: stderr=%q stdout=%q", r.code, r.err, r.out)
	}

	if len(iss.Comments) != 6 {
		t.Fatalf("expected 6 comments (5 old + 1 new), got %d", len(iss.Comments))
	}
	newCmt := iss.Comments[5]
	if !strings.HasPrefix(newCmt.Body, issues.AIMarker+"\n\n") {
		t.Errorf("new comment missing marker: %q", newCmt.Body)
	}
	if iss.Comments[0].Minimized {
		t.Errorf("human comment must not be minimized")
	}
	if !iss.Comments[1].Minimized {
		t.Errorf("legacy idea-loop comment must be minimized")
	}
	if !iss.Comments[2].Minimized {
		t.Errorf("legacy HTML marker idea-loop comment must be minimized")
	}
	if !iss.Comments[3].Minimized {
		t.Errorf("marked idea-loop comment must be minimized")
	}
	if newCmt.Minimized {
		t.Errorf("newly posted comment must not be minimized")
	}

	var minimizedIDs []string
	for _, call := range f.calls {
		joined := strings.Join(call, " ")
		if strings.Contains(joined, "minimizeComment") {
			if !strings.Contains(joined, "OUTDATED") {
				t.Errorf("expected OUTDATED classifier in %v", call)
			}
			for _, arg := range call {
				if id, ok := strings.CutPrefix(arg, "id="); ok {
					minimizedIDs = append(minimizedIDs, id)
				}
			}
		}
	}
	eq(t, minimizedIDs, []string{"IC_legacy", "IC_legacy_html", "IC_marked"})
}

func TestLinearNoteSupersedeResolvesOnlyUnhiddenRootIdeaLoopComments(t *testing.T) {
	srv := newFakeLinearServer()
	it := srv.addIssue("FA-10", 10, "Linear supersede test", "Backlog", []string{"triage"})
	it.Comments = []fakeLinearComment{
		{ID: "c-human", Body: "人工讨论", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "c-root-old", Body: issues.AIMarker + "\n旧的方案草稿", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "c-resolved", Body: issues.AIMarker + "\n已经 resolved 的旧评论", CreatedAt: "2026-01-01T00:03:00Z", ResolvedAt: "2026-01-01T00:03:30Z"},
		{ID: "c-reply", Body: issues.AIMarker + "\n带父评论的回复", CreatedAt: "2026-01-01T00:04:00Z", ParentID: "c-human"},
	}

	p := docsWith(t, nil, str(linearStageTracker), "o/r")
	bodyFile := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(bodyFile, []byte("Linear 最终方案"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := runLinear(p, nil, nil, srv, "note", p.docs, "FA-10", bodyFile, "--supersede")
	if r.code != 0 {
		t.Fatalf("unexpected exit %d: stderr=%q stdout=%q", r.code, r.err, r.out)
	}

	if len(srv.commentCalls) != 1 {
		t.Fatalf("expected 1 commentCreate, got %d", len(srv.commentCalls))
	}
	newBody, _ := srv.commentCalls[0]["body"].(string)
	if !strings.HasPrefix(newBody, issues.AIMarker+"\n\n") {
		t.Errorf("new Linear comment missing marker: %q", newBody)
	}
	eq(t, srv.resolveCalls, []string{"c-root-old"})
	if it.Comments[0].ResolvedAt != "" {
		t.Errorf("human comment must not be resolved")
	}
	if it.Comments[1].ResolvedAt == "" {
		t.Errorf("unhidden root idea-loop comment must be resolved")
	}
	if it.Comments[3].ResolvedAt != "" {
		t.Errorf("reply comment must not be resolved")
	}
	if it.Comments[4].ResolvedAt != "" {
		t.Errorf("newly posted comment must not be resolved")
	}
}

func TestSetSupersedeRequiresComment(t *testing.T) {
	iss := open(12, "status:triage")
	f := newFake(iss)
	p := docsWith(t, nil, nil, "o/r")

	r := run(p, f, "set", p.docs, "canceled", "12", "--supersede")
	if r.code == 0 {
		t.Fatalf("expected error when --supersede is passed without --comment")
	}
	if !strings.Contains(r.err, "--comment") {
		t.Errorf("expected error mentioning --comment, got %q", r.err)
	}
	if !iss.Open {
		t.Errorf("issue should not be modified when --supersede validation fails")
	}
}

func TestGitHubSetSupersedeAndPartialFailure(t *testing.T) {
	t.Run("hides old comments on close with --comment --supersede", func(t *testing.T) {
		iss := open(20, "status:triage")
		iss.Comments = []comment{
			{ID: "IC_h", Body: "人工回复", CreatedAt: "2026-01-01T00:01:00Z"},
			{ID: "IC_old1", Body: issues.AIMarker + "\n旧草稿 1", CreatedAt: "2026-01-01T00:02:00Z"},
			{ID: "IC_old2", Body: "🤖 idea-loop：旧前缀草稿 2", CreatedAt: "2026-01-01T00:03:00Z"},
		}
		f := newFake(iss)
		p := docsWith(t, nil, nil, "o/r")

		r := run(p, f, "set", p.docs, "canceled", "20", "--comment=不做这个需求", "--supersede")
		if r.code != 0 {
			t.Fatalf("unexpected exit %d: stderr=%q stdout=%q", r.code, r.err, r.out)
		}
		if iss.Open {
			t.Errorf("issue should be closed")
		}
		if len(iss.Comments) != 4 {
			t.Fatalf("expected 4 comments (3 old + 1 close comment), got %d", len(iss.Comments))
		}
		if iss.Comments[0].Minimized {
			t.Errorf("human comment must not be minimized")
		}
		if !iss.Comments[1].Minimized || !iss.Comments[2].Minimized {
			t.Errorf("both old idea-loop comments should be minimized: %+v", iss.Comments)
		}
		if iss.Comments[3].Minimized {
			t.Errorf("newly posted close comment must not be minimized")
		}
	})

	t.Run("partial hide failure keeps new comment and hints dyna issues hide", func(t *testing.T) {
		iss := open(21, "status:triage")
		iss.Comments = []comment{
			{ID: "IC_ok", URL: "https://github.com/o/r/issues/21#issuecomment-1", Body: issues.AIMarker + "\n旧 1", CreatedAt: "2026-01-01T00:01:00Z"},
			{ID: "IC_bad", URL: "https://github.com/o/r/issues/21#issuecomment-2", Body: issues.AIMarker + "\n旧 2", CreatedAt: "2026-01-01T00:02:00Z"},
		}
		f := newFake(iss)
		f.fails = func(args []string) bool {
			return strings.Contains(strings.Join(args, " "), "id=IC_bad")
		}
		p := docsWith(t, nil, nil, "o/r")

		r := run(p, f, "set", p.docs, "canceled", "21", "--comment=关闭理由", "--supersede")
		if r.code == 0 {
			t.Fatalf("expected error on partial hide failure")
		}
		if iss.Open {
			t.Errorf("issue flip must not be rolled back")
		}
		if len(iss.Comments) != 3 {
			t.Fatalf("new comment must not be rolled back, got %d comments", len(iss.Comments))
		}
		if !iss.Comments[0].Minimized {
			t.Errorf("IC_ok should still be minimized")
		}
		if iss.Comments[1].Minimized {
			t.Errorf("IC_bad failed so it stays unminimized")
		}
		if !strings.Contains(r.err, "issuecomment-2") || !strings.Contains(r.err, "dyna issues hide") {
			t.Errorf("expected error with failed comment ref and dyna issues hide hint, got %q", r.err)
		}
	})
}

func TestLinearSetSupersedeAndPartialFailure(t *testing.T) {
	t.Run("resolves old root idea-loop comments after set --comment --supersede", func(t *testing.T) {
		srv := newFakeLinearServer()
		it := srv.addIssue("FA-20", 20, "Linear set supersede", "Backlog", []string{"triage"})
		it.Comments = []fakeLinearComment{
			{ID: "c-human", Body: "人工", CreatedAt: "2026-01-01T00:01:00Z"},
			{ID: "c-old", Body: issues.AIMarker + "\n旧分拣", CreatedAt: "2026-01-01T00:02:00Z"},
		}
		p := docsWith(t, nil, str(linearStageTracker), "o/r")

		r := runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-20", "--comment=重复不再做", "--supersede")
		if r.code != 0 {
			t.Fatalf("unexpected exit %d: stderr=%q stdout=%q", r.code, r.err, r.out)
		}
		eq(t, srv.resolveCalls, []string{"c-old"})
		if it.Comments[0].ResolvedAt != "" {
			t.Errorf("human comment must not be resolved")
		}
		if it.Comments[1].ResolvedAt == "" {
			t.Errorf("old idea-loop comment must be resolved")
		}
		if len(it.Comments) != 3 || it.Comments[2].ResolvedAt != "" {
			t.Errorf("new comment must exist and stay unresolved")
		}
	})

	t.Run("partial hide failure on Linear keeps new comment and hints dyna issues hide", func(t *testing.T) {
		srv := newFakeLinearServer()
		srv.failResolveOn = "c-bad"
		it := srv.addIssue("FA-21", 21, "Linear partial fail", "Backlog", []string{"triage"})
		it.Comments = []fakeLinearComment{
			{ID: "c-ok", Body: issues.AIMarker + "\n旧 1", CreatedAt: "2026-01-01T00:01:00Z"},
			{ID: "c-bad", Body: issues.AIMarker + "\n旧 2", CreatedAt: "2026-01-01T00:02:00Z"},
		}
		p := docsWith(t, nil, str(linearStageTracker), "o/r")

		r := runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-21", "--comment=关闭理由", "--supersede")
		if r.code == 0 {
			t.Fatalf("expected error on partial hide failure")
		}
		if len(srv.commentCalls) != 1 {
			t.Errorf("new comment must remain posted")
		}
		if it.Comments[0].ResolvedAt == "" {
			t.Errorf("c-ok should still be resolved")
		}
		if !strings.Contains(r.err, "c-bad") || !strings.Contains(r.err, "dyna issues hide") {
			t.Errorf("expected error with c-bad and dyna issues hide hint, got %q", r.err)
		}
	})
}

func TestGitHubHideKeepsNewestByDefaultAndHidesAllWithFlag(t *testing.T) {
	iss := open(30, "status:triage")
	iss.Comments = []comment{
		{ID: "IC_1", Body: "🤖 idea-loop：第一条旧分拣", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "IC_human", Body: "人手写的讨论", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "IC_2", Body: issues.AIMarker + "\n第二条草稿", CreatedAt: "2026-01-01T00:03:00Z"},
		{ID: "IC_3", Body: issues.AIMarker + "\n第三条最新结论", CreatedAt: "2026-01-01T00:04:00Z"},
	}
	f := newFake(iss)
	p := docsWith(t, nil, nil, "o/r")

	r := run(p, f, "hide", p.docs, "30")
	if r.code != 0 {
		t.Fatalf("unexpected exit %d: stderr=%q stdout=%q", r.code, r.err, r.out)
	}
	if !strings.Contains(r.out, "2") {
		t.Errorf("expected output to report 2 hidden comments, got %q", r.out)
	}
	if !iss.Comments[0].Minimized || !iss.Comments[2].Minimized {
		t.Errorf("earlier 2 idea-loop comments should be minimized")
	}
	if iss.Comments[1].Minimized {
		t.Errorf("human comment must not be minimized")
	}
	if iss.Comments[3].Minimized {
		t.Errorf("newest idea-loop comment should be kept without --all")
	}

	rNoop := run(p, f, "hide", p.docs, "30")
	if rNoop.code != 0 {
		t.Fatalf("expected exit 0 when nothing to hide, got %d: %q", rNoop.code, rNoop.err)
	}
	if !strings.Contains(rNoop.out, "没有") {
		t.Errorf("expected clear message when nothing to hide, got %q", rNoop.out)
	}

	rAll := run(p, f, "hide", p.docs, "30", "--all")
	if rAll.code != 0 {
		t.Fatalf("unexpected exit %d on --all: stderr=%q stdout=%q", rAll.code, rAll.err, rAll.out)
	}
	if !iss.Comments[3].Minimized {
		t.Errorf("newest idea-loop comment should be minimized with --all")
	}
	if iss.Comments[1].Minimized {
		t.Errorf("human comment must still not be minimized with --all")
	}
}

func TestLinearHideKeepsNewestByDefaultAndHidesAllWithFlag(t *testing.T) {
	srv := newFakeLinearServer()
	it := srv.addIssue("FA-30", 30, "Linear hide test", "Backlog", []string{"triage"})
	it.Comments = []fakeLinearComment{
		{ID: "c-1", Body: "🤖 idea-loop：第一条旧分拣", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "c-human", Body: "人手写的讨论", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "c-2", Body: issues.AIMarker + "\n第二条草稿", CreatedAt: "2026-01-01T00:03:00Z"},
		{ID: "c-reply", Body: issues.AIMarker + "\n回复", CreatedAt: "2026-01-01T00:03:30Z", ParentID: "c-human"},
		{ID: "c-3", Body: issues.AIMarker + "\n第三条最新结论", CreatedAt: "2026-01-01T00:04:00Z"},
	}
	p := docsWith(t, nil, str(linearStageTracker), "o/r")

	r := runLinear(p, nil, nil, srv, "hide", p.docs, "FA-30")
	if r.code != 0 {
		t.Fatalf("unexpected exit %d: stderr=%q stdout=%q", r.code, r.err, r.out)
	}
	eq(t, srv.resolveCalls, []string{"c-1", "c-2"})
	if it.Comments[1].ResolvedAt != "" || it.Comments[3].ResolvedAt != "" || it.Comments[4].ResolvedAt != "" {
		t.Errorf("human, reply, and newest idea-loop comments must stay unresolved")
	}

	rNoop := runLinear(p, nil, nil, srv, "hide", p.docs, "FA-30")
	if rNoop.code != 0 {
		t.Fatalf("expected exit 0 when nothing to hide, got %d: %q", rNoop.code, rNoop.err)
	}
	if !strings.Contains(rNoop.out, "没有") {
		t.Errorf("expected clear message when nothing to hide, got %q", rNoop.out)
	}

	rAll := runLinear(p, nil, nil, srv, "hide", p.docs, "FA-30", "--all")
	if rAll.code != 0 {
		t.Fatalf("unexpected exit %d on --all: stderr=%q stdout=%q", rAll.code, rAll.err, rAll.out)
	}
	eq(t, srv.resolveCalls, []string{"c-1", "c-2", "c-3"})
	if it.Comments[1].ResolvedAt != "" || it.Comments[3].ResolvedAt != "" {
		t.Errorf("human and reply comments must still stay unresolved with --all")
	}
}
