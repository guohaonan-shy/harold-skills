package issues_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

func deleteCommentCalls(calls [][]string) []string {
	var ids []string
	for _, c := range calls {
		if len(c) >= 4 && c[0] == "api" && c[1] == "-X" && c[2] == "DELETE" && strings.Contains(c[3], "issues/comments/") {
			parts := strings.Split(c[3], "/")
			ids = append(ids, parts[len(parts)-1])
		}
	}
	return ids
}

func TestGitHubNoteSupersedeDeletesIndexedAndLegacyCommentsOnly(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := open(12, "status:triage")
	i.Comments = []comment{
		{ID: "IC_human", URL: "https://github.com/o/r/issues/12#issuecomment-101", Body: "同事手写的背景说明", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "IC_idx", URL: "https://github.com/o/r/issues/12#issuecomment-102", Body: "之前无标记的方案草稿", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "IC_legacy_html", URL: "https://github.com/o/r/issues/12#issuecomment-103", Body: "<!-- idea-loop -->\n历史 HTML 标记草稿", CreatedAt: "2026-01-01T00:03:00Z"},
		{ID: "IC_legacy_prefix", URL: "https://github.com/o/r/issues/12#issuecomment-104", Body: "🤖 idea-loop：历史前缀草稿", CreatedAt: "2026-01-01T00:04:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "12", "102", "2026-01-01T00:02:00Z"))
	must(t, issues.RecordComment(p.docs, "12", "999", "2026-01-01T00:00:30Z"))

	f := newFake(i)
	r := run(p, f, "note", p.docs, "12", fileWith(t, "最终定稿方案\n"), "--supersede")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `#12: 已删除 3 条旧 idea-loop 评论`, r.out)

	eq(t, len(i.Comments), 2)
	eq(t, i.Comments[0].Body, "同事手写的背景说明")
	eq(t, i.Comments[1].Body, "最终定稿方案")
	if strings.Contains(i.Comments[1].Body, issues.AIMarker) || strings.Contains(i.Comments[1].Body, "<!-- idea-loop -->") || strings.Contains(i.Comments[1].Body, "🤖 idea-loop：") {
		t.Fatalf("new comment must be clean: %q", i.Comments[1].Body)
	}

	deleted := deleteCommentCalls(f.calls)
	eq(t, deleted, []string{"102", "999", "103", "104"})

	idx, err := issues.ReadCommentIndex(p.docs, "12")
	must(t, err)
	eq(t, len(idx.Comments), 1)
	if !strings.HasSuffix(i.Comments[1].URL, "#issuecomment-"+idx.Comments[0].ID) {
		t.Fatalf("index should hold only the new comment ID, got %+v vs %s", idx.Comments, i.Comments[1].URL)
	}
}

func TestLinearNoteSupersedeDeletesIndexedAndLegacyCommentsOnly(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	it := srv.addIssue("FA-7", 7, "重试", "Backlog", []string{"triage"})
	it.Comments = []fakeLinearComment{
		{ID: "c-human", Body: "同事手写评论", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "c-idx", Body: "之前无标记的方案草稿", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "c-legacy", Body: issues.AIMarker + "\n旧的方案草稿", CreatedAt: "2026-01-01T00:03:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "FA-7", "c-idx", "2026-01-01T00:02:00Z"))
	must(t, issues.RecordComment(p.docs, "FA-7", "c-gone", "2026-01-01T00:00:30Z"))

	r := runLinear(p, nil, nil, srv, "note", p.docs, "FA-7", fileWith(t, "最终定稿方案\n"), "--supersede")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `FA-7: 已删除 2 条旧 idea-loop 评论`, r.out)

	eq(t, len(it.Comments), 2)
	eq(t, it.Comments[0].ID, "c-human")
	eq(t, it.Comments[1].Body, "最终定稿方案")
	eq(t, srv.deleteCalls, []string{"c-idx", "c-gone", "c-legacy"})

	idx, err := issues.ReadCommentIndex(p.docs, "FA-7")
	must(t, err)
	eq(t, len(idx.Comments), 1)
	eq(t, idx.Comments[0].ID, it.Comments[1].ID)
}

func TestSetSupersedeRequiresComment(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f := newFake(open(1, "status:triage"))
	r := run(p, f, "set", p.docs, "canceled", "1", "--supersede")
	refused(t, r, `--supersede 必须配合 --comment 使用.*dyna issues clean`)
	eq(t, f.issues[1].Open, true)

	pl := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-1", 1, "测试", "Backlog", []string{"triage"})
	rl := runLinear(pl, nil, nil, srv, "set", pl.docs, "canceled", "FA-1", "--supersede")
	refused(t, rl, `--supersede 必须配合 --comment 使用.*dyna issues clean`)
	eq(t, len(srv.updateCalls), 0)
}

func TestGitHubSetSupersedeAndPartialFailure(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := open(20, "status:triage")
	i.Comments = []comment{
		{ID: "IC_human", URL: "https://github.com/o/r/issues/20#issuecomment-201", Body: "同事写的", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "IC_idx", URL: "https://github.com/o/r/issues/20#issuecomment-202", Body: "无标记草稿", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "IC_legacy", URL: "https://github.com/o/r/issues/20#issuecomment-203", Body: issues.AIMarker + "\n旧草稿", CreatedAt: "2026-01-01T00:03:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "20", "202", "2026-01-01T00:02:00Z"))
	f := newFake(i)

	r := run(p, f, "set", p.docs, "canceled", "20", "--comment=不再需要", "--supersede")
	eq(t, r.code, 0, r.err)
	eq(t, f.issues[20].Open, false)
	eq(t, len(i.Comments), 2)
	eq(t, i.Comments[0].Body, "同事写的")
	eq(t, i.Comments[1].Body, "不再需要")
	eq(t, deleteCommentCalls(f.calls), []string{"202", "203"})

	idx, err := issues.ReadCommentIndex(p.docs, "20")
	must(t, err)
	eq(t, len(idx.Comments), 1)
	if !strings.HasSuffix(i.Comments[1].URL, "#issuecomment-"+idx.Comments[0].ID) {
		t.Fatalf("index mismatch: %+v vs %s", idx.Comments, i.Comments[1].URL)
	}

	i2 := open(21, "status:triage")
	i2.Comments = []comment{
		{ID: "IC_ok", URL: "https://github.com/o/r/issues/21#issuecomment-211", Body: "旧 1", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "IC_bad", URL: "https://github.com/o/r/issues/21#issuecomment-212", Body: "旧 2", CreatedAt: "2026-01-01T00:02:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "21", "211", "2026-01-01T00:01:00Z"))
	must(t, issues.RecordComment(p.docs, "21", "212", "2026-01-01T00:02:00Z"))
	f2 := newFake(i2)
	f2.fails = func(args []string) bool {
		return len(args) >= 4 && args[0] == "api" && args[1] == "-X" && args[2] == "DELETE" && strings.HasSuffix(args[3], "/212")
	}

	r2 := run(p, f2, "set", p.docs, "canceled", "21", "--comment=关闭", "--supersede")
	refused(t, r2, `新评论已发出，但删除旧评论失败.*dyna issues clean`)
	eq(t, f2.issues[21].Open, false)
	eq(t, len(i2.Comments), 2)
	eq(t, i2.Comments[0].Body, "旧 2")
	eq(t, i2.Comments[1].Body, "关闭")

	idx2, err := issues.ReadCommentIndex(p.docs, "21")
	must(t, err)
	eq(t, idx2.Has("211"), false)
	eq(t, idx2.Has("212"), true)
	eq(t, len(idx2.Comments), 2)
}

func TestLinearSetSupersedeAndPartialFailure(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	it := srv.addIssue("FA-20", 20, "旧需求", "Backlog", []string{"triage"})
	it.Comments = []fakeLinearComment{
		{ID: "c-human", Body: "同事回复", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "c-idx", Body: "旧索引评论", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "c-legacy", Body: issues.AIMarker + "\n旧分拣", CreatedAt: "2026-01-01T00:03:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "FA-20", "c-idx", "2026-01-01T00:02:00Z"))

	r := runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-20", "--comment=取消", "--supersede")
	eq(t, r.code, 0, r.err)
	eq(t, len(it.Comments), 2)
	eq(t, it.Comments[0].ID, "c-human")
	eq(t, it.Comments[1].Body, "取消")
	eq(t, srv.deleteCalls, []string{"c-idx", "c-legacy"})

	idx, err := issues.ReadCommentIndex(p.docs, "FA-20")
	must(t, err)
	eq(t, len(idx.Comments), 1)
	eq(t, idx.Comments[0].ID, it.Comments[1].ID)

	srv2 := newFakeLinearServer()
	it2 := srv2.addIssue("FA-21", 21, "部分失败", "Backlog", []string{"triage"})
	it2.Comments = []fakeLinearComment{
		{ID: "c-ok", Body: "旧 1", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "c-bad", Body: "旧 2", CreatedAt: "2026-01-01T00:02:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "FA-21", "c-ok", "2026-01-01T00:01:00Z"))
	must(t, issues.RecordComment(p.docs, "FA-21", "c-bad", "2026-01-01T00:02:00Z"))
	srv2.failDeleteOn = "c-bad"

	r2 := runLinear(p, nil, nil, srv2, "set", p.docs, "canceled", "FA-21", "--comment=关闭", "--supersede")
	refused(t, r2, `新评论已发出，但删除旧评论失败.*dyna issues clean`)
	eq(t, len(it2.Comments), 2)
	eq(t, it2.Comments[0].ID, "c-bad")
	eq(t, it2.Comments[1].Body, "关闭")

	idx2, err := issues.ReadCommentIndex(p.docs, "FA-21")
	must(t, err)
	eq(t, idx2.Has("c-ok"), false)
	eq(t, idx2.Has("c-bad"), true)
	eq(t, idx2.Has(it2.Comments[1].ID), true)
}

func TestLinearSetBacklogWithoutCommentSucceedsAndRepairAndDoneStillRequireComment(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-31", 31, "先放着", "Backlog", []string{"triage"})
	srv.addIssue("FA-32", 32, "无 PR 关 done", "Backlog", []string{"triage"})

	r := runLinear(p, nil, nil, srv, "set", p.docs, "backlog", "FA-31")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.commentCalls), 0)

	refused(t, runLinear(p, nil, nil, srv, "set", p.docs, "todo", "FA-31", "--repair"), `--repair 必须带 --comment`)
	refused(t, runLinear(p, newFake(), nil, srv, "set", p.docs, "done", "FA-32"), `--comment.*证据`)
}

func TestGitHubCleanDefaultKeepsNewestAndAllDeletesEveryIdeaLoopComment(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := open(30, "status:triage")
	i.Comments = []comment{
		{ID: "IC_1", URL: "https://github.com/o/r/issues/30#issuecomment-301", Body: "<!-- idea-loop -->\n第一条分拣", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "IC_human", URL: "https://github.com/o/r/issues/30#issuecomment-302", Body: "同事回复", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "IC_2", URL: "https://github.com/o/r/issues/30#issuecomment-303", Body: "第二条草稿", CreatedAt: "2026-01-01T00:03:00Z"},
		{ID: "IC_3", URL: "https://github.com/o/r/issues/30#issuecomment-304", Body: "第三条最新方案", CreatedAt: "2026-01-01T00:04:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "30", "303", "2026-01-01T00:03:00Z"))
	must(t, issues.RecordComment(p.docs, "30", "304", "2026-01-01T00:04:00Z"))
	f := newFake(i)

	r := run(p, f, "clean", p.docs, "30")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `#30: 已删除 2 条 idea-loop 评论`, r.out)
	eq(t, len(i.Comments), 2)
	eq(t, i.Comments[0].Body, "同事回复")
	eq(t, i.Comments[1].Body, "第三条最新方案")

	idx, err := issues.ReadCommentIndex(p.docs, "30")
	must(t, err)
	eq(t, len(idx.Comments), 1)
	eq(t, idx.Comments[0].ID, "304")

	r2 := run(p, f, "clean", p.docs, "30")
	eq(t, r2.code, 0, r2.err)
	mustMatch(t, `没有可清理的旧 idea-loop 评论`, r2.out)

	r3 := run(p, f, "clean", p.docs, "30", "--all")
	eq(t, r3.code, 0, r3.err)
	mustMatch(t, `#30: 已删除 1 条 idea-loop 评论`, r3.out)
	eq(t, len(i.Comments), 1)
	eq(t, i.Comments[0].Body, "同事回复")

	idx, err = issues.ReadCommentIndex(p.docs, "30")
	must(t, err)
	eq(t, len(idx.Comments), 0)
}

func TestLinearCleanDefaultKeepsNewestAndAllDeletesEveryIdeaLoopComment(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	it := srv.addIssue("FA-30", 30, "清理", "Backlog", []string{"triage"})
	it.Comments = []fakeLinearComment{
		{ID: "c-1", Body: "🤖 idea-loop：第一条", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "c-human", Body: "同事回复", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "c-2", Body: "第二条", CreatedAt: "2026-01-01T00:03:00Z"},
		{ID: "c-3", Body: "第三条最新", CreatedAt: "2026-01-01T00:04:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "FA-30", "c-2", "2026-01-01T00:03:00Z"))
	must(t, issues.RecordComment(p.docs, "FA-30", "c-3", "2026-01-01T00:04:00Z"))

	r := runLinear(p, nil, nil, srv, "clean", p.docs, "FA-30")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `FA-30: 已删除 2 条 idea-loop 评论`, r.out)
	eq(t, len(it.Comments), 2)
	eq(t, it.Comments[0].ID, "c-human")
	eq(t, it.Comments[1].ID, "c-3")

	idx, err := issues.ReadCommentIndex(p.docs, "FA-30")
	must(t, err)
	eq(t, len(idx.Comments), 1)
	eq(t, idx.Comments[0].ID, "c-3")

	r2 := runLinear(p, nil, nil, srv, "clean", p.docs, "FA-30", "--all")
	eq(t, r2.code, 0, r2.err)
	mustMatch(t, `FA-30: 已删除 1 条 idea-loop 评论`, r2.out)
	eq(t, len(it.Comments), 1)
	eq(t, it.Comments[0].ID, "c-human")

	idx, err = issues.ReadCommentIndex(p.docs, "FA-30")
	must(t, err)
	eq(t, len(idx.Comments), 0)
}

func TestOldHideSubcommandIsRemoved(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f := newFake(open(1, "status:triage"))
	r := run(p, f, "hide", p.docs, "1")
	refused(t, r, `不认识的命令`)
}

func TestGitHubClosedRepairCommentSupersedePostsBeforeDeleting(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	i := closed(25)
	i.Labels = []string{"status:in-progress"}
	i.Comments = []comment{
		{ID: "IC_human", URL: "https://github.com/o/r/issues/25#issuecomment-251", Body: "同事回复", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "IC_idx", URL: "https://github.com/o/r/issues/25#issuecomment-252", Body: "旧索引评论", CreatedAt: "2026-01-01T00:02:00Z"},
		{ID: "IC_legacy", URL: "https://github.com/o/r/issues/25#issuecomment-253", Body: issues.AIMarker + "\n旧标记评论", CreatedAt: "2026-01-01T00:03:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "25", "252", "2026-01-01T00:02:00Z"))
	f := newFake(i)

	r := run(p, f, "set", p.docs, "done", "25", "--repair", "--comment=补齐关闭说明", "--supersede")
	eq(t, r.code, 0, r.err)
	eq(t, f.issues[25].Open, false)
	eq(t, f.issues[25].Labels, []string(nil))
	eq(t, len(i.Comments), 2)
	eq(t, i.Comments[0].Body, "同事回复")
	eq(t, i.Comments[1].Body, "补齐关闭说明")
	eq(t, deleteCommentCalls(f.calls), []string{"252", "253"})

	commentIdx, firstDeleteIdx := -1, -1
	for idx, c := range f.calls {
		if len(c) >= 2 && c[0] == "issue" && c[1] == "comment" && commentIdx == -1 {
			commentIdx = idx
		}
		if len(c) >= 4 && c[0] == "api" && c[1] == "-X" && c[2] == "DELETE" && strings.Contains(c[3], "issues/comments/") && firstDeleteIdx == -1 {
			firstDeleteIdx = idx
		}
	}
	if commentIdx == -1 || firstDeleteIdx == -1 || commentIdx > firstDeleteIdx {
		t.Fatalf("expected issue comment before DELETE, commentIdx=%d firstDeleteIdx=%d", commentIdx, firstDeleteIdx)
	}

	idx, err := issues.ReadCommentIndex(p.docs, "25")
	must(t, err)
	eq(t, len(idx.Comments), 1)
	if !strings.HasSuffix(i.Comments[1].URL, "#issuecomment-"+idx.Comments[0].ID) {
		t.Fatalf("index mismatch: %+v vs %s", idx.Comments, i.Comments[1].URL)
	}

	i2 := closed(26)
	i2.Labels = []string{"status:in-progress"}
	i2.Comments = []comment{
		{ID: "IC_idx2", URL: "https://github.com/o/r/issues/26#issuecomment-261", Body: "旧评论", CreatedAt: "2026-01-01T00:01:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "26", "261", "2026-01-01T00:01:00Z"))
	f2 := newFake(i2)
	f2.fails = func(args []string) bool {
		return len(args) >= 2 && args[0] == "issue" && args[1] == "comment"
	}

	r2 := run(p, f2, "set", p.docs, "done", "26", "--repair", "--comment=补齐关闭说明", "--supersede")
	refused(t, r2, `状态已翻好，评论没发出`)
	eq(t, deleteCommentCalls(f2.calls), []string(nil))
	eq(t, len(i2.Comments), 1)

	idx2, err := issues.ReadCommentIndex(p.docs, "26")
	must(t, err)
	eq(t, idx2.Has("261"), true)
}

func TestLocalStageAndCommentIndexCoexist(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")

	must(t, issues.WriteLocalStage(p.docs, "FA-40", ""))
	if _, err := os.Stat(issues.CommentIndexPath(p.docs, "FA-40")); !os.IsNotExist(err) {
		t.Fatalf("clearing local stage on non-existent index created file: %v", err)
	}

	must(t, issues.WriteLocalStage(p.docs, "FA-41", "triage"))
	must(t, issues.RecordComment(p.docs, "FA-41", "c-1", "2026-01-01T00:01:00Z"))
	must(t, issues.RecordComment(p.docs, "FA-41", "c-2", "2026-01-01T00:02:00Z"))
	gotStage, err := issues.ReadLocalStage(p.docs, "FA-41")
	must(t, err)
	eq(t, gotStage, "triage")

	srv := newFakeLinearServer()
	it := srv.addIssue("FA-41", 41, "共存测试", "Backlog", []string{"triage"})
	it.Comments = []fakeLinearComment{
		{ID: "c-1", Body: "旧评论", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "c-2", Body: "新评论", CreatedAt: "2026-01-01T00:02:00Z"},
	}
	r := runLinear(p, nil, nil, srv, "clean", p.docs, "FA-41")
	eq(t, r.code, 0, r.err)
	idx, err := issues.ReadCommentIndex(p.docs, "FA-41")
	must(t, err)
	eq(t, idx.Stage, "triage")
	eq(t, len(idx.Comments), 1)
	eq(t, idx.Comments[0].ID, "c-2")

	must(t, issues.WriteLocalStage(p.docs, "FA-41", ""))
	idx, err = issues.ReadCommentIndex(p.docs, "FA-41")
	must(t, err)
	eq(t, idx.Stage, "")
	eq(t, len(idx.Comments), 1)
	eq(t, idx.Comments[0].ID, "c-2")

	badPath := issues.CommentIndexPath(p.docs, "FA-42")
	must(t, os.MkdirAll(filepath.Dir(badPath), 0o755))
	must(t, os.WriteFile(badPath, []byte("{not-json"), 0o644))
	if _, err := issues.ReadLocalStage(p.docs, "FA-42"); err == nil {
		t.Fatalf("expected error on corrupted JSON, got nil")
	}
}

func TestNoteCommentFlagSupportsBothPlatformsAndValidatesInputs(t *testing.T) {
	// GitHub with --comment and --supersede
	p := docsWith(t, nil, nil, "")
	i := open(50, "status:triage")
	i.Comments = []comment{
		{ID: "IC_human", URL: "https://github.com/o/r/issues/50#issuecomment-501", Body: "同事回复", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "IC_old", URL: "https://github.com/o/r/issues/50#issuecomment-502", Body: "旧草稿", CreatedAt: "2026-01-01T00:02:00Z"},
	}
	must(t, issues.RecordComment(p.docs, "50", "502", "2026-01-01T00:02:00Z"))
	f := newFake(i)

	r := run(p, f, "note", p.docs, "50", "--comment=进度更新", "--supersede")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `#50: 已删除 1 条旧 idea-loop 评论`, r.out)
	eq(t, len(i.Comments), 2)
	eq(t, i.Comments[0].Body, "同事回复")
	eq(t, i.Comments[1].Body, "进度更新")

	// Linear with --comment and --supersede
	pl := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	it := srv.addIssue("FA-50", 50, "内联评论", "Backlog", []string{"triage"})
	it.Comments = []fakeLinearComment{
		{ID: "c-human", Body: "同事回复", CreatedAt: "2026-01-01T00:01:00Z"},
		{ID: "c-old", Body: "旧草稿", CreatedAt: "2026-01-01T00:02:00Z"},
	}
	must(t, issues.RecordComment(pl.docs, "FA-50", "c-old", "2026-01-01T00:02:00Z"))

	rl := runLinear(pl, nil, nil, srv, "note", pl.docs, "FA-50", "--comment=进度更新", "--supersede")
	eq(t, rl.code, 0, rl.err)
	mustMatch(t, `FA-50: 已删除 1 条旧 idea-loop 评论`, rl.out)
	eq(t, len(it.Comments), 2)
	eq(t, it.Comments[0].ID, "c-human")
	eq(t, it.Comments[1].Body, "进度更新")

	// Mutual exclusion: both file and --comment (including empty --comment)
	file := fileWith(t, "文件内容")
	refused(t, run(p, f, "note", p.docs, "50", file, "--comment=内联"), `不能同时传.*二选一`)
	refused(t, run(p, f, "note", p.docs, "50", file, "--comment="), `不能同时传.*二选一`)
	refused(t, runLinear(pl, nil, nil, srv, "note", pl.docs, "FA-50", file, "--comment=内联"), `不能同时传.*二选一`)

	// Missing both and blank --comment
	refused(t, run(p, f, "note", p.docs, "50"), `usage: dyna issues note.*--comment`)
	refused(t, run(p, f, "note", p.docs, "50", "--comment=   "), `评论是空的.*--comment`)
	refused(t, runLinear(pl, nil, nil, srv, "note", pl.docs, "FA-50", "--comment="), `评论是空的.*--comment`)

	// Missing file points user to --comment in both message and next hint
	wantNext := `下一条：dyna issues note <docs> <issue 号> --comment=<文字>`
	rMissGH := run(p, f, "note", p.docs, "50", "这是一段短评论")
	refused(t, rMissGH, `没有正文文件「这是一段短评论」.*--comment`)
	mustMatch(t, wantNext, rMissGH.err)
	if strings.Contains(rMissGH.err, "下一条：dyna issues show") {
		t.Fatalf("unexpected default next hint in %q", rMissGH.err)
	}
	rMissLinear := runLinear(pl, nil, nil, srv, "note", pl.docs, "FA-50", "这是一段短评论")
	refused(t, rMissLinear, `没有正文文件「这是一段短评论」.*--comment`)
	mustMatch(t, wantNext, rMissLinear.err)
	if strings.Contains(rMissLinear.err, "下一条：dyna issues show") {
		t.Fatalf("unexpected default next hint in %q", rMissLinear.err)
	}
	rEmptyFile := run(p, f, "note", p.docs, "50", "")
	refused(t, rEmptyFile, `没有正文文件「」.*--comment`)
	mustMatch(t, wantNext, rEmptyFile.err)
}
