package issues_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

const linearFieldsTracker = linearStageTracker + `
## 分类 label

- 类型：label 组 ` + "`类型`" + ` 里的 Bug / Feature / Improvement。
- 模块：下面每个父类一个 label：

- ` + "`seo`" + `：搜索流量
  - ` + "`blog`" + `：博客
- ` + "`billing`" + `：计费
`

// fieldsServer is the fake team with a kind group (类型) and module labels: seo is a group with blog in it,
// billing a plain label. A workspace label "Bug" outside the group is there too, and must not be the one used.
func fieldsServer() *fakeLinearServer {
	srv := newFakeLinearServer()
	srv.labels = append(srv.labels,
		issues.LinearLabel{ID: "grp-kind", Name: "类型", IsGroup: true},
		issues.LinearLabel{ID: "k-bug", Name: "Bug", ParentID: "grp-kind", ParentName: "类型"},
		issues.LinearLabel{ID: "k-feature", Name: "Feature", ParentID: "grp-kind", ParentName: "类型"},
		issues.LinearLabel{ID: "k-improvement", Name: "Improvement", ParentID: "grp-kind", ParentName: "类型"},
		issues.LinearLabel{ID: "grp-seo", Name: "seo", IsGroup: true},
		issues.LinearLabel{ID: "m-blog", Name: "blog", ParentID: "grp-seo", ParentName: "seo"},
		issues.LinearLabel{ID: "m-billing", Name: "billing"},
	)
	return srv
}

func labelNamesOf(srv *fakeLinearServer, key string) []string {
	var out []string
	for _, id := range srv.issues[key].LabelIDs {
		if l, ok := srv.labelByID(id); ok {
			out = append(out, l.Name)
		}
	}
	slices.Sort(out)
	return out
}

func noMutation(t *testing.T, srv *fakeLinearServer) {
	t.Helper()
	for _, q := range srv.queries {
		if strings.Contains(q, "mutation") {
			t.Fatalf("expected no mutation, got: %s", q)
		}
	}
}

func TestLinearNotePostsOneCommentWithTheAIMarkerAndPrintsItsAddress(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-7", 7, "重试", "Backlog", nil)

	r := runLinear(p, nil, nil, srv, "note", p.docs, "FA-7", fileWith(t, "评估：成立。\n"))
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-7: 已评论 https://linear.app/test/comment/cmt-1"})
	eq(t, len(srv.commentCalls), 1)
	eq(t, srv.commentCalls[0]["issueId"], "id-FA-7")
	eq(t, srv.commentCalls[0]["body"], issues.AIMarker+"\n\n评估：成立。")
	eq(t, len(srv.updateCalls), 0)

	r2 := runLinear(p, nil, nil, srv, "note", p.docs, "FA-7", fileWith(t, issues.AIMarker+"\n\n已带标记"))
	eq(t, r2.code, 0, r2.err)
	eq(t, srv.commentCalls[1]["body"], issues.AIMarker+"\n\n已带标记")

	r3 := runLinear(p, nil, nil, srv, "note", p.docs, "FA-7", fileWith(t, "🤖 idea-loop：旧前缀内容"))
	eq(t, r3.code, 0, r3.err)
	eq(t, srv.commentCalls[2]["body"], issues.AIMarker+"\n\n旧前缀内容")

	r4 := runLinear(p, nil, nil, srv, "note", p.docs, "FA-7", fileWith(t, "<!-- idea-loop -->\n旧 HTML 标记"))
	eq(t, r4.code, 0, r4.err)
	eq(t, srv.commentCalls[3]["body"], issues.AIMarker+"\n\n旧 HTML 标记")

	empty := runLinear(p, nil, nil, srv, "note", p.docs, "FA-7", fileWith(t, "  \n"))
	refused(t, empty, `评论是空的`)
	eq(t, len(srv.commentCalls), 4)
}

func TestLinearPriorityMapsP0ToP3OntoOneToFourAndNoneOntoZero(t *testing.T) {
	for p, want := range map[string]int{"P0": 1, "P1": 2, "P2": 3, "P3": 4, "none": 0} {
		got, err := issues.LinearPriorityValue(p)
		must(t, err)
		eq(t, got, want, p)
	}
	if _, err := issues.LinearPriorityValue("P4"); err == nil {
		t.Fatal("P4 should be refused")
	}
}

func TestLinearPriorityWritesOnlyThePriorityOfEachIssue(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-1", 1, "一", "In Progress", []string{"coding"})
	srv.addIssue("FA-2", 2, "二", "Backlog", nil)

	r := runLinear(p, nil, nil, srv, "priority", p.docs, "P1", "FA-1", "FA-2")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-1: P1", "FA-2: P1"})
	eq(t, len(srv.updateCalls), 2)
	for _, c := range srv.updateCalls {
		eq(t, c["input"], map[string]any{"priority": 2})
	}
	eq(t, srv.issues["FA-1"].Priority, 2)
	eq(t, labelNamesOf(srv, "FA-1"), []string{"coding"})
	eq(t, srv.issues["FA-1"].StateID, "st-inprog")

	none := runLinear(p, nil, nil, srv, "priority", p.docs, "none", "FA-1")
	eq(t, none.code, 0, none.err)
	eq(t, none.lines(), []string{"FA-1: 没有优先级"})
	eq(t, srv.issues["FA-1"].Priority, 0)

	bad := runLinear(p, nil, nil, srv, "priority", p.docs, "P9", "FA-1")
	refused(t, bad, `P0 / P1 / P2 / P3 / none`)
	eq(t, len(srv.updateCalls), 3)
}

func TestLinearKindSwapsTheLabelInsideTheKindGroupAndLeavesTheStageLabel(t *testing.T) {
	p := docsWith(t, nil, str(linearFieldsTracker), "")
	srv := fieldsServer()
	it := srv.addIssue("FA-3", 3, "三", "In Progress", []string{"coding"})
	it.LabelIDs = append(it.LabelIDs, "k-feature", "m-billing")

	r := runLinear(p, nil, nil, srv, "kind", p.docs, "FA-3", "bug")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-3: Bug"})
	eq(t, len(srv.updateCalls), 1)
	eq(t, srv.updateCalls[0]["input"], map[string]any{"addedLabelIds": []string{"k-bug"}, "removedLabelIds": []string{"k-feature"}})
	eq(t, labelNamesOf(srv, "FA-3"), []string{"Bug", "billing", "coding"})
	if !slices.Contains(srv.issues["FA-3"].LabelIDs, "k-bug") || slices.Contains(srv.issues["FA-3"].LabelIDs, "lbl-bug") {
		t.Fatalf("want the Bug inside 类型, got %v", srv.issues["FA-3"].LabelIDs)
	}

	again := runLinear(p, nil, nil, srv, "kind", p.docs, "FA-3", "bug")
	eq(t, again.code, 0, again.err)
	eq(t, len(srv.updateCalls), 1, "already that kind: nothing written")

	rollout := runLinear(p, nil, nil, srv, "kind", p.docs, "FA-3", "rollout")
	refused(t, rollout, `rollout[\s\S]*GitHub`)
	eq(t, len(srv.updateCalls), 1)
}

func TestLinearTypeSetsTheModuleLabelsAndLeavesStageAndKind(t *testing.T) {
	p := docsWith(t, nil, str(linearFieldsTracker), "")
	srv := fieldsServer()
	it := srv.addIssue("FA-4", 4, "四", "In Progress", []string{"coding"})
	it.LabelIDs = append(it.LabelIDs, "k-bug", "m-billing")

	r := runLinear(p, nil, nil, srv, "type", p.docs, "FA-4", "seo/blog")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-4: seo seo/blog"})
	eq(t, len(srv.updateCalls), 1)
	eq(t, srv.updateCalls[0]["input"], map[string]any{"addedLabelIds": []string{"m-blog"}, "removedLabelIds": []string{"m-billing"}})
	eq(t, labelNamesOf(srv, "FA-4"), []string{"Bug", "blog", "coding"})

	r = runLinear(p, nil, nil, srv, "type", p.docs, "FA-4", "billing")
	eq(t, r.code, 0, r.err)
	eq(t, labelNamesOf(srv, "FA-4"), []string{"Bug", "billing", "coding"})

	r = runLinear(p, nil, nil, srv, "type", p.docs, "FA-4", "seo")
	refused(t, r, `label 组`)
	r = runLinear(p, nil, nil, srv, "type", p.docs, "FA-4", "nope")
	refused(t, r, `不是这个项目的分类`)
	eq(t, len(srv.updateCalls), 2)
}

func TestLinearReadDownloadsTheUploadsAndOneFailureDoesNotFailTheRead(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	tmp := t.TempDir()
	p.env["TMPDIR"] = tmp
	srv := newFakeLinearServer()
	srv.addIssue("FA-9", 9, "父", "Backlog", []string{"triage"})
	it := srv.addIssue("FA-10", 10, "按钮错位", "In Progress", []string{"coding", "Bug"})
	it.ParentKey = "FA-9"
	it.Priority = 2
	it.Assignee = &srv.viewer.LinearUser
	it.Description = "看图：![shot](https://uploads.linear.app/org/aaa/shot.png)\n![bare](https://uploads.linear.app/org/ccc/3f2a9c)\n"
	other := issues.LinearUser{ID: "u-2", Name: "Ann", DisplayName: "ann"}
	it.Comments = []fakeLinearComment{
		{ID: "c2", Body: "第二条，另一张 https://uploads.linear.app/org/bbb/big.png", CreatedAt: "2026-12-02T00:00:00Z", User: other},
		{ID: "c1", Body: "第一条，同一张 https://uploads.linear.app/org/aaa/shot.png", CreatedAt: "2026-12-01T00:00:00Z", ResolvedAt: "2026-12-03T00:00:00Z", User: srv.viewer.LinearUser},
	}
	var asked []string
	files := func(url string) ([]byte, error) {
		asked = append(asked, url)
		if strings.Contains(url, "big") {
			return nil, fmt.Errorf("文件超过 25 MB，没下载")
		}
		if strings.HasSuffix(url, "3f2a9c") {
			return []byte("\x89PNG\r\n\x1a\n0000IHDR"), nil
		}
		return []byte("PNG-BYTES"), nil
	}
	r := runIO(p, func(io *app.IO) {
		io.LinearGraphQL = srv.gql()
		io.LinearFiles = files
	}, "issues", "read", p.docs, "FA-10")
	eq(t, r.code, 0, r.err)
	var got issues.LinearRead
	must(t, json.Unmarshal([]byte(r.out), &got))
	eq(t, got.Number, "FA-10")
	eq(t, got.State, "in-progress")
	eq(t, *got.Priority, "P1")
	eq(t, *got.Parent, "FA-9")
	eq(t, got.Assignees, []string{"harold"})
	eq(t, len(got.Comments), 2)
	eq(t, got.Comments[0].Body, "第一条，同一张 https://uploads.linear.app/org/aaa/shot.png")
	eq(t, got.Comments[0].Hidden, true)
	eq(t, got.Comments[1].Author, "ann")
	eq(t, got.Comments[1].Hidden, false)
	eq(t, asked, []string{"https://uploads.linear.app/org/aaa/shot.png", "https://uploads.linear.app/org/ccc/3f2a9c", "https://uploads.linear.app/org/bbb/big.png"})
	eq(t, len(got.Files), 3)
	eq(t, got.Files[0].URL, "https://uploads.linear.app/org/aaa/shot.png")
	b, err := os.ReadFile(got.Files[0].Path)
	must(t, err)
	eq(t, string(b), "PNG-BYTES")
	if !strings.HasPrefix(got.Files[0].Path, tmp) || !strings.Contains(got.Files[0].Path, "FA-10") {
		t.Fatalf("want the file under $TMPDIR/…/FA-10, got %s", got.Files[0].Path)
	}
	// a link with no extension (Linear's usual shape) is saved with the one its content says, so it opens as an image
	if !strings.HasSuffix(got.Files[1].Path, "3f2a9c.png") {
		t.Fatalf("want the extension from the content, got %s", got.Files[1].Path)
	}
	eq(t, got.Files[2].Path, "")
	mustMatch(t, `超过 25 MB`, got.Files[2].Error)
	noMutation(t, srv)
}

type recordingTransport struct {
	auth   []string
	status int
	body   string
	length int64
}

func (rt *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.auth = append(rt.auth, req.Header.Get("Authorization"))
	return &http.Response{StatusCode: rt.status, Body: io.NopCloser(strings.NewReader(rt.body)), ContentLength: rt.length, Request: req}, nil
}

func TestLinearFilesSendTheKeyAndRefuseTooBigOrFailedDownloads(t *testing.T) {
	ok := &recordingTransport{status: 200, body: "IMG", length: 3}
	b, err := issues.NewLinearFilesHTTP("lin_api_test", ok)("https://uploads.linear.app/o/a/x.png")
	must(t, err)
	eq(t, string(b), "IMG")
	eq(t, ok.auth, []string{"lin_api_test"})

	big := &recordingTransport{status: 200, body: "", length: issues.LinearFileMaxBytes + 1}
	_, err = issues.NewLinearFilesHTTP("k", big)("https://uploads.linear.app/o/a/y.png")
	mustMatch(t, `超过 25 MB`, fmt.Sprint(err))

	denied := &recordingTransport{status: 401, body: "no"}
	_, err = issues.NewLinearFilesHTTP("k", denied)("https://uploads.linear.app/o/a/z.png")
	mustMatch(t, `HTTP 401`, fmt.Sprint(err))
}

func TestLinearBacklogSkipsWhatTriageAskedAndNobodyAnswered(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	me := srv.viewer.LinearUser
	other := issues.LinearUser{ID: "u-2", DisplayName: "ann"}
	mk := func(key string, n int, created string) *fakeLinearIssue {
		it := srv.addIssue(key, n, "issue "+key, "Backlog", nil)
		it.CreatedAt, it.UpdatedAt = created, created
		return it
	}
	mk("FA-30", 30, "2026-12-03T00:00:00Z") // C: nothing asked
	d := mk("FA-20", 20, "2026-12-01T00:00:00Z")
	d.Comments = []fakeLinearComment{{ID: "d1", Body: "还要你补：复现步骤", CreatedAt: "2026-12-05T00:00:00Z", User: me}}
	d.UpdatedAt = "2026-12-05T00:00:30Z"
	e := mk("FA-21", 21, "2026-12-02T00:00:00Z")
	e.Comments = []fakeLinearComment{{ID: "e1", Body: "还要你补", CreatedAt: "2026-12-05T00:00:00Z", User: other}}
	e.UpdatedAt = "2026-12-05T00:00:00Z"
	f := mk("FA-22", 22, "2026-12-02T12:00:00Z")
	f.Comments = []fakeLinearComment{{ID: "f1", Body: "还要你补", CreatedAt: "2026-12-05T00:00:00Z", User: me}}
	f.UpdatedAt = "2026-12-06T00:00:00Z"
	g := mk("FA-23", 23, "2026-12-02T13:00:00Z")
	g.Comments = []fakeLinearComment{{ID: "g1", Body: issues.AIMarker + "\n还要你补：日志", CreatedAt: "2026-12-05T00:00:00Z", User: other}}
	g.UpdatedAt = "2026-12-05T00:00:30Z"
	h := mk("FA-24", 24, "2026-12-02T14:00:00Z")
	h.Comments = []fakeLinearComment{{ID: "h1", Body: "🤖 idea-loop：还要你补：旧前缀", CreatedAt: "2026-12-05T00:00:00Z", User: other}}
	h.UpdatedAt = "2026-12-05T00:00:30Z"
	j := mk("FA-25", 25, "2026-12-02T15:00:00Z")
	j.Comments = []fakeLinearComment{{ID: "j1", Body: issues.AIMarker + "\n还要你补：已隐藏不挡", CreatedAt: "2026-12-05T00:00:00Z", ResolvedAt: "2026-12-05T00:00:10Z", User: me}}
	j.UpdatedAt = "2026-12-05T00:00:30Z"
	k := mk("FA-26", 26, "2026-12-02T16:00:00Z")
	k.Comments = []fakeLinearComment{
		{ID: "k1", Body: issues.AIMarker + "\n还要你补：未隐藏", CreatedAt: "2026-12-05T00:00:00Z", User: other},
		{ID: "k2", Body: issues.AIMarker + "\n过时草稿", CreatedAt: "2026-12-05T00:00:10Z", ResolvedAt: "2026-12-05T00:00:15Z", User: other},
	}
	k.UpdatedAt = "2026-12-05T00:00:30Z"
	srv.addIssue("FA-40", 40, "triage 的", "Backlog", []string{"triage"})

	r := runLinear(p, nil, nil, srv, "backlog", p.docs)
	eq(t, r.code, 0, r.err)
	var rows []issues.LinearBacklogRow
	must(t, json.Unmarshal([]byte(r.out), &rows))
	var keys []string
	for _, row := range rows {
		keys = append(keys, row.Number)
	}
	eq(t, keys, []string{"FA-21", "FA-22", "FA-25", "FA-30"})

	limited := runLinear(p, nil, nil, srv, "backlog", p.docs, "1")
	must(t, json.Unmarshal([]byte(limited.out), &rows))
	eq(t, len(rows), 1)
	eq(t, rows[0].Number, "FA-21", "the skipped one does not use up the limit")
	noMutation(t, srv)
}

func TestLinearLabelsListsTeamsWithoutATeamAndReportsTheTeamWithIt(t *testing.T) {
	noTeam := docsWith(t, nil, str("# Issue tracker：Linear\n"), "")
	srv := fieldsServer()
	srv.otherTeams = []issues.LinearTeam{{Key: "ENG", Name: "Engineering"}}
	r := runLinear(noTeam, nil, nil, srv, "labels", noTeam.docs)
	eq(t, r.code, 0, r.err)
	var teams issues.LinearTeamsReport
	must(t, json.Unmarshal([]byte(r.out), &teams))
	eq(t, teams.Teams, []issues.LinearTeam{{Key: "ENG", Name: "Engineering"}, {Key: "FA", Name: "Agent Platform"}})

	// a project with no ISSUE_TRACKER.md yet: --linear says where, --team which team
	bare := docsWith(t, nil, nil, "")
	r = runLinear(bare, nil, nil, srv, "labels", bare.docs, "--linear")
	eq(t, r.code, 0, r.err)
	must(t, json.Unmarshal([]byte(r.out), &teams))
	eq(t, len(teams.Teams), 2)

	on := true
	srv.autoClose = &on
	srv.triageEnabled = true
	r = runLinear(bare, nil, nil, srv, "labels", bare.docs, "--linear", "--team=FA")
	eq(t, r.code, 0, r.err)
	var rep issues.LinearTeamReport
	must(t, json.Unmarshal([]byte(r.out), &rep))
	eq(t, rep.Team, issues.LinearTeam{Key: "FA", Name: "Agent Platform"})
	eq(t, rep.TriageEnabled, true)
	eq(t, *rep.AutoCloseParentIssues, true)
	eq(t, rep.States[0], issues.LinearStateName{Name: "Backlog", Type: "backlog"})
	var groups []string
	for _, g := range rep.Groups {
		groups = append(groups, g.Name+":"+strings.Join(g.Labels, ","))
	}
	eq(t, groups, []string{"idea-loop:triage,in-design,coding,in-review,on-hold", "类型:Bug,Feature,Improvement", "seo:blog"})
	eq(t, rep.Labels, []string{"Bug", "billing"})
	eq(t, rep.Missing, []string{})

	// the project's names the team lacks: a state of the stage map, a module and a child
	tracker := strings.Replace(linearFieldsTracker, "In Review + in-review", "QA + in-review", 1) + "- `ops`：运维\n"
	tracker = strings.Replace(tracker, "  - `blog`：博客\n", "  - `blog`：博客\n  - `docs`：文档\n", 1)
	named := docsWith(t, nil, &tracker, "")
	srv.labels = slices.DeleteFunc(srv.labels, func(l issues.LinearLabel) bool { return l.ID == "k-improvement" })
	r = runLinear(named, nil, nil, srv, "labels", named.docs)
	eq(t, r.code, 0, r.err)
	must(t, json.Unmarshal([]byte(r.out), &rep))
	eq(t, rep.Missing, []string{
		"状态「QA」（对照表 in-review 的也认作）",
		"label「Improvement」（分类 label 的类型）",
		"label「docs」（分类 label 的模块，在组「seo」里）",
		"label「ops」（分类 label 的模块）",
	})

	prune := runLinear(named, nil, nil, srv, "labels", named.docs, "--prune")
	refused(t, prune, `只读`)
	noMutation(t, srv)
}

func TestLinearMigrateIsStillRefused(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	r := runLinear(p, nil, nil, srv, "migrate", p.docs)
	refused(t, r, `「migrate」在 Linear 项目上不能用`)
	eq(t, len(srv.queries), 0)
}
