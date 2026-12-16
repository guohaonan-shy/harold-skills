package issues_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

func mutationsOf(srv *fakeLinearServer) []string {
	var out []string
	for _, q := range srv.queries {
		if i := strings.Index(q, "mutation"); i >= 0 {
			for _, m := range []string{"issueCreate(", "issueUpdate(", "commentCreate(", "issueRelationCreate(", "issueRelationDelete("} {
				if strings.Contains(q, m) {
					out = append(out, strings.TrimSuffix(m, "("))
				}
			}
		}
	}
	return out
}

func TestLinearNewChecksTheTitleThenCreatesWithStageKindModuleAndPriorityInOneRequest(t *testing.T) {
	p := docsWith(t, nil, str(linearFieldsTracker), "")
	srv := fieldsServer()
	body := fileWith(t, goodBody)

	r := runLinear(p, nil, nil, srv, "new", p.docs, " 重试机制 ", body, "--priority=P1", "--kind=bug", "--type=seo/blog", "--type=billing")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-101"})
	eq(t, len(srv.createCalls), 1)
	in := srv.createCalls[0]
	eq(t, in["teamId"], "team-fa")
	eq(t, in["title"], "重试机制")
	eq(t, in["description"], goodBody)
	eq(t, in["stateId"], "st-backlog", "backlog is Backlog + 无")
	eq(t, in["labelIds"], []string{"k-bug", "m-blog", "m-billing"})
	eq(t, in["priority"], 2)
	// the duplicate check is a query on the team's open issues by title, made before the create
	var dupAt, createAt = -1, -1
	for i, q := range srv.queries {
		if strings.Contains(q, "containsIgnoreCase") && dupAt < 0 {
			dupAt = i
		}
		if strings.Contains(q, "issueCreate(") {
			createAt = i
		}
	}
	if dupAt < 0 || dupAt > createAt {
		t.Fatalf("want the title query before issueCreate, got %d / %d", dupAt, createAt)
	}
	eq(t, mutationsOf(srv), []string{"issueCreate"})

	// todo writes the stage map's todo (Todo + 无)
	r = runLinear(p, nil, nil, srv, "new", p.docs, "另一个", body, "--state=todo", "--priority=P0")
	eq(t, r.code, 0, r.err)
	eq(t, srv.createCalls[1]["stateId"], "st-todo")
	eq(t, srv.createCalls[1]["priority"], 1)
}

func TestLinearNewRefusesASameTitleOpenIssueAndWhatOnlyGitHubHas(t *testing.T) {
	p := docsWith(t, nil, str(linearFieldsTracker), "")
	srv := fieldsServer()
	srv.addIssue("FA-9", 9, "重试机制", "Todo", nil)
	srv.addIssue("FA-10", 10, "已关的同名", "Done", nil)
	body := fileWith(t, goodBody)

	refused(t, runLinear(p, nil, nil, srv, "new", p.docs, "重试机制", body), `已经有同标题的开着的 issue FA-9，没开`)
	// a closed issue with the title does not count
	eq(t, runLinear(p, nil, nil, srv, "new", p.docs, "已关的同名", body).code, 0)
	eq(t, len(srv.createCalls), 1)

	before := len(srv.queries)
	refused(t, runLinear(p, nil, nil, srv, "new", p.docs, "放量", body, "--kind=rollout", "--project=7", "--sub=FA-9"), `Linear 项目上不用`)
	refused(t, runLinear(p, nil, nil, srv, "new", p.docs, "放量", body, "--project=7"), `Linear 项目上不用`)
	refused(t, runLinear(p, nil, nil, srv, "new", p.docs, "缺节", fileWith(t, "## 问题\n只有一节\n")), `正文不合格`)
	refused(t, runLinear(p, nil, nil, srv, "new", p.docs, "todo 没优先级", body, "--state=todo"), `--priority`)
	eq(t, len(srv.queries), before, "refused before any request")
}

func TestLinearNewWithSubOpensATriageParentHangsTheChildrenAndTakesTheirHighestPriority(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-3", 3, "读错", "Backlog", nil).Priority = 3
	srv.addIssue("FA-4", 4, "漏读", "Backlog", nil).Priority = 2
	srv.addIssue("FA-5", 5, "关了", "Done", nil)

	refused(t, runLinear(p, nil, nil, srv, "new", p.docs, "判断规则", fileWith(t, parentBody), "--sub=FA-3,FA-5"), `FA-5 不是开着的 issue`)
	refused(t, runLinear(p, nil, nil, srv, "new", p.docs, "判断规则", fileWith(t, parentBody), "--sub=3"), `不是 Linear 的号`)
	eq(t, len(srv.createCalls), 0)

	r := runLinear(p, nil, nil, srv, "new", p.docs, "判断规则", fileWith(t, parentBody), "--sub=FA-3", "--sub=FA-4")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-101"})
	eq(t, srv.createCalls[0]["stateId"], "st-backlog")
	eq(t, srv.createCalls[0]["labelIds"], []string{"lbl-triage"}, "triage is Backlog + triage")
	eq(t, srv.issues["FA-3"].ParentKey, "FA-101")
	eq(t, srv.issues["FA-4"].ParentKey, "FA-101")
	eq(t, srv.issues["FA-101"].Priority, 2, "the parent takes P1, the highest of its sub-issues")
}

func TestLinearSubAddRemoveListWriteParentIDAndSyncTheParentsPriority(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-1", 1, "父", "Backlog", []string{"triage"})
	srv.addIssue("FA-2", 2, "子一", "Backlog", nil).Priority = 3
	srv.addIssue("FA-3", 3, "子二", "Todo", nil).Priority = 1

	r := runLinear(p, nil, nil, srv, "sub", "add", p.docs, "FA-1", "FA-2", "FA-3")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-2: 挂到 FA-1", "FA-3: 挂到 FA-1", "FA-1: 优先级 P0"})
	eq(t, srv.updateCalls[0]["input"], map[string]any{"parentId": "id-FA-1"})
	eq(t, srv.issues["FA-1"].Priority, 1)

	r = runLinear(p, nil, nil, srv, "sub", "list", p.docs, "FA-1")
	eq(t, r.code, 0, r.err)
	var rows []issues.LinearSubRow
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 2)
	eq(t, rows[0].Number, "FA-2")
	eq(t, rows[0].State, "backlog")
	eq(t, *rows[0].Priority, "P2")
	eq(t, rows[1].State, "todo")

	r = runLinear(p, nil, nil, srv, "sub", "remove", p.docs, "FA-1", "FA-3")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-3: 摘离 FA-1", "FA-1: 优先级 P2"})
	eq(t, srv.issues["FA-3"].ParentKey, "")
	if in := srv.updateCalls[len(srv.updateCalls)-2]["input"].(map[string]any); in["parentId"] != nil {
		t.Fatalf("remove writes parentId null, got %v", in)
	}
	eq(t, srv.issues["FA-1"].Priority, 3)

	refused(t, runLinear(p, nil, nil, srv, "sub", "remove", p.docs, "FA-1", "FA-3"), `FA-3 不在 FA-1 下面`)
}

func TestLinearSubRefusesAnInProgressParentAsGitHubDoes(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-1", 1, "父", "In Progress", []string{"coding"})
	srv.addIssue("FA-2", 2, "子一", "Backlog", nil).ParentKey = "FA-1"
	srv.addIssue("FA-3", 3, "新问题", "Backlog", nil)

	refused(t, runLinear(p, nil, nil, srv, "sub", "add", p.docs, "FA-1", "FA-3"), `FA-1 已经是 in-progress`)
	refused(t, runLinear(p, nil, nil, srv, "sub", "remove", p.docs, "FA-1", "FA-2"), `FA-1 是 in-progress，这次要摘的包括它最后一个子 issue`)
	eq(t, len(mutationsOf(srv)), 0)
}

func TestLinearBlockAndRelatedCreateAndDeleteRelations(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-1", 1, "被挡的", "Todo", nil)
	srv.addIssue("FA-2", 2, "挡路的", "In Progress", []string{"coding"})

	r := runLinear(p, nil, nil, srv, "block", "add", p.docs, "FA-1", "FA-2")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-1: 被 FA-2 挡着"})
	eq(t, srv.relationCalls, []map[string]any{{"issueId": "id-FA-2", "relatedIssueId": "id-FA-1", "type": "blocks"}})
	// adding it again writes nothing
	eq(t, runLinear(p, nil, nil, srv, "block", "add", p.docs, "FA-1", "FA-2").code, 0)
	eq(t, len(srv.relationCalls), 1)

	r = runLinear(p, nil, nil, srv, "block", "list", p.docs, "FA-1")
	eq(t, r.code, 0, r.err)
	var rows []issues.LinearIssueRow
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, rows, []issues.LinearIssueRow{{Number: "FA-2", Title: "挡路的", State: "in-progress", Open: true}})

	r = runLinear(p, nil, nil, srv, "block", "remove", p.docs, "FA-1", "FA-2")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-1: 不再被 FA-2 挡着"})
	eq(t, srv.relationCalls[1], map[string]any{"delete": "rel-1"})
	eq(t, len(srv.relations), 0)
	refused(t, runLinear(p, nil, nil, srv, "block", "remove", p.docs, "FA-1", "FA-2"), `FA-1 没有被 FA-2 挡着`)
	refused(t, runLinear(p, nil, nil, srv, "block", "add", p.docs, "FA-1", "FA-1"), `不能跟自己`)

	// related: undirected, either end removes it
	r = runLinear(p, nil, nil, srv, "related", "add", p.docs, "FA-1", "FA-2")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-1: 相关 FA-2"})
	eq(t, srv.relationCalls[2], map[string]any{"issueId": "id-FA-1", "relatedIssueId": "id-FA-2", "type": "related"})
	eq(t, runLinear(p, nil, nil, srv, "related", "add", p.docs, "FA-2", "FA-1").code, 0)
	eq(t, len(srv.relations), 1, "set once, seen from both ends")
	r = runLinear(p, nil, nil, srv, "related", "list", p.docs, "FA-2")
	rows = nil
	must(t, json.Unmarshal([]byte(r.out), &rows))
	eq(t, len(rows), 1)
	eq(t, rows[0].Number, "FA-1")
	r = runLinear(p, nil, nil, srv, "related", "remove", p.docs, "FA-2", "FA-1")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-2: 取消相关 FA-1"})
	eq(t, len(srv.relations), 0)
}

func TestLinearSetCanceledDuplicateOfWritesTheStageThenTheDuplicateRelation(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-1", 1, "原", "Todo", nil)
	srv.addIssue("FA-2", 2, "重复的", "In Progress", []string{"coding"})

	r := runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-2", "--duplicate-of=FA-1", "--comment=一样的报错")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-2: in-progress → canceled", "FA-2: 标成 FA-1 的重复"})
	eq(t, mutationsOf(srv), []string{"issueUpdate", "commentCreate", "issueRelationCreate"})
	eq(t, srv.updateCalls[0]["input"], map[string]any{"stateId": "st-canceled", "labelIds": []string{}})
	eq(t, srv.commentCalls[0]["body"], issues.AIMarker+"\n\n跟 FA-1 重复。一样的报错")
	eq(t, srv.relationCalls, []map[string]any{{"issueId": "id-FA-2", "relatedIssueId": "id-FA-1", "type": "duplicate"}})

	refused(t, runLinear(p, nil, nil, srv, "set", p.docs, "done", "FA-1", "--duplicate-of=FA-2"), `只和 canceled 一起用`)
	refused(t, runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-1", "--duplicate-of=FA-1"), `跟自己重复`)
}

func TestLinearDuplicateRelationFailureSaysSoAndARerunOnlyAddsTheRelation(t *testing.T) {
	p := docsWith(t, nil, str(linearStageTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-1", 1, "原", "Todo", nil)
	srv.addIssue("FA-2", 2, "重复的", "In Progress", []string{"coding"})
	srv.failRelationOn = "duplicate"

	r := runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-2", "--duplicate-of=FA-1")
	refused(t, r, `FA-2 已取消，重复关系没挂上.*重跑同一条命令`)
	eq(t, srv.stateByID(srv.issues["FA-2"].StateID).Name, "Canceled")
	eq(t, srv.commentCalls[0]["body"], issues.AIMarker+"\n\n跟 FA-1 重复。")

	srv.failRelationOn = ""
	updates, comments := len(srv.updateCalls), len(srv.commentCalls)
	r = runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-2", "--duplicate-of=FA-1")
	eq(t, r.code, 0, r.err)
	eq(t, r.lines(), []string{"FA-2: 标成 FA-1 的重复"})
	eq(t, len(srv.updateCalls), updates, "the stage is not written again")
	eq(t, len(srv.commentCalls), comments, "no second comment")
	eq(t, srv.relations[0], fakeLinearRelation{ID: "rel-1", Type: "duplicate", From: "FA-2", To: "FA-1"})

	// an issue Linear itself moved to Duplicate (canceled's 「也认作」) counts as canceled too; done ones are refused
	srv.issues["FA-2"].StateID = "st-dup"
	r = runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-2", "--duplicate-of=FA-1")
	eq(t, r.lines(), []string{"FA-2: 已是 FA-1 的重复"})
	srv.addIssue("FA-3", 3, "做完了", "Done", nil)
	refused(t, runLinear(p, nil, nil, srv, "set", p.docs, "canceled", "FA-3", "--duplicate-of=FA-1"), `已关闭`)
	eq(t, slices.ContainsFunc(srv.relations, func(r fakeLinearRelation) bool { return r.From == "FA-3" }), false)
}

func TestSetCanceledDuplicateOfOnGitHubPutsItIntoTheComment(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	f := newFake(open(3, "status:triage"), open(4, "status:todo"), open(5, "status:todo"))
	eq(t, run(p, f, "set", p.docs, "canceled", "4", "--duplicate-of=3").lines(), []string{"#4: todo → canceled（关闭，not planned）"})
	eq(t, commentsOn(f.calls, 4), []string{issues.AIMarker + "\n\n跟 #3 重复。"})
	run(p, f, "set", p.docs, "canceled", "5", "--duplicate-of=3", "--comment=同一个报错")
	eq(t, commentsOn(f.calls, 5), []string{issues.AIMarker + "\n\n跟 #3 重复。同一个报错"})
	refused(t, run(p, f, "set", p.docs, "backlog", "3", "--duplicate-of=4"), `只和 canceled 一起用`)
	refused(t, run(p, f, "set", p.docs, "canceled", "3", "--duplicate-of=3"), `跟自己重复`)
	eq(t, f.issues[3].Open, true)
}

func TestDuplicateCommentDoesNotRepeatWhatTheCommentAlreadySays(t *testing.T) {
	eq(t, issues.DuplicateComment("FA-1", ""), "跟 FA-1 重复。")
	eq(t, issues.DuplicateComment("FA-1", "跟 FA-1 重复"), "跟 FA-1 重复")
	eq(t, issues.DuplicateComment("#3", " 见日志 "), "跟 #3 重复。见日志")
}
