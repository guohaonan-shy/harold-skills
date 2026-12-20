package issues_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

const linearLocalTracker = `# Issue tracker：Linear

## 团队

- 团队：Agent Platform，key ` + "`FA`" + `

## 状态

| 阶段 | 写成 | 也认作 |
|---|---|---|
| backlog | Backlog + 无 | |
| triage | Backlog + 本地 | |
| in-design | Backlog + 本地 | |
| todo | Todo + 无 | |
| in-progress | In Progress + 无 | |
| in-review | In Review + 无 | |
| done | Done + 无 | |
| canceled | Canceled + 无 | Duplicate |
`

func TestLinearLocalStageFlowZeroNoiseAndLeftoverLabel(t *testing.T) {
	p := docsWith(t, map[string]string{"local": specText(sp{Issues: "[FA-1]", UI: "页面按钮"})}, str(linearLocalTracker), "")
	srv := newFakeLinearServer()
	it := srv.addIssue("FA-1", 1, "本地阶段流转", "Backlog", []string{"coding", "Bug"})
	it.Priority = 2

	r := runLinear(p, newFake(), nil, srv, "show", p.docs, "FA-1")
	eq(t, r.code, 0, r.err)
	var shown issues.Shown
	must(t, json.Unmarshal([]byte(r.out), &shown))
	eq(t, *shown.State, "backlog")

	r = runLinear(p, newFake(), nil, srv, "set", p.docs, "triage", "FA-1")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 0)
	st, err := issues.ReadLocalStage(p.docs, "FA-1")
	must(t, err)
	eq(t, st, "triage")

	r = runLinear(p, newFake(), nil, srv, "show", p.docs, "FA-1")
	eq(t, r.code, 0, r.err)
	must(t, json.Unmarshal([]byte(r.out), &shown))
	eq(t, *shown.State, "triage")

	r = runLinear(p, newFake(), nil, srv, "read", p.docs, "FA-1")
	eq(t, r.code, 0, r.err)
	var readOut issues.LinearRead
	must(t, json.Unmarshal([]byte(r.out), &readOut))
	eq(t, readOut.State, "triage")

	r = runLinear(p, newFake(), nil, srv, "check", p.docs, "in-design", "FA-1")
	eq(t, r.code, 0, r.err)
	mustMatch(t, `FA-1: triage → in-design 可以翻`, r.out)

	r = runLinear(p, newFake(), nil, srv, "backlog", p.docs)
	eq(t, r.code, 0, r.err)
	var backlogRows []issues.LinearBacklogRow
	must(t, json.Unmarshal([]byte(r.out), &backlogRows))
	eq(t, len(backlogRows), 0)

	r = runLinear(p, newFake(), nil, srv, "list", p.docs, "--state=triage")
	eq(t, r.code, 0, r.err)
	var listRows []issues.LinearListedIssue
	must(t, json.Unmarshal([]byte(r.out), &listRows))
	eq(t, len(listRows), 1)
	eq(t, listRows[0].Number, "FA-1")

	r = runLinear(p, newFake(), nil, srv, "candidates", p.docs, "--state=triage")
	eq(t, r.code, 0, r.err)
	var cands []issues.LinearCandidate
	must(t, json.Unmarshal([]byte(r.out), &cands))
	eq(t, len(cands), 1)
	eq(t, cands[0].Number, "FA-1")

	r = runLinear(p, newFake(), nil, srv, "set", p.docs, "in-design", "FA-1")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 0)
	st, err = issues.ReadLocalStage(p.docs, "FA-1")
	must(t, err)
	eq(t, st, "in-design")

	r = runLinear(p, newFake(), nil, srv, "set", p.docs, "backlog", "FA-1", "--comment=先放着，等外部接口")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 0)
	idx, err := issues.ReadCommentIndex(p.docs, "FA-1")
	must(t, err)
	eq(t, idx.Stage, "")
	eq(t, len(idx.Comments), 1)

	r = runLinear(p, newFake(), nil, srv, "set", p.docs, "triage", "FA-1")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 0)

	r = runLinear(p, newFake(), nil, srv, "set", p.docs, "todo", "FA-1", "--skip-design")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 1)
	eq(t, it.StateID, "st-todo")
	st, err = issues.ReadLocalStage(p.docs, "FA-1")
	must(t, err)
	eq(t, st, "")

	r = runLinear(p, newFake(), nil, srv, "set", p.docs, "triage", "FA-1", "--repair", "--comment=退回重新分拣")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.updateCalls), 2)
	eq(t, it.StateID, "st-backlog")
	st, err = issues.ReadLocalStage(p.docs, "FA-1")
	must(t, err)
	eq(t, st, "triage")
}

func TestLinearLocalStageDriftAutoHealAndReconcileCleanup(t *testing.T) {
	p := docsWith(t, nil, str(linearLocalTracker), "")
	srv := newFakeLinearServer()
	fa2 := srv.addIssue("FA-2", 2, "被拖到进行中", "Backlog", nil)
	fa3 := srv.addIssue("FA-3", 3, "被直接关闭", "Backlog", nil)
	srv.addIssue("FA-4", 4, "仍在分拣", "Backlog", nil)

	must(t, issues.WriteLocalStage(p.docs, "FA-2", "triage"))
	must(t, issues.WriteLocalStage(p.docs, "FA-3", "in-design"))
	must(t, issues.RecordComment(p.docs, "FA-3", "c-keep", "2026-01-01T00:00:00Z"))
	must(t, issues.WriteLocalStage(p.docs, "FA-4", "triage"))

	fa2.StateID = "st-inprog"
	fa3.StateID = "st-done"

	r := runLinear(p, newFake(), nil, srv, "show", p.docs, "FA-2")
	eq(t, r.code, 0, r.err)
	var shown issues.Shown
	must(t, json.Unmarshal([]byte(r.out), &shown))
	eq(t, *shown.State, "in-progress")

	r = runLinear(p, newFake(), nil, srv, "show", p.docs, "FA-3")
	eq(t, r.code, 0, r.err)
	must(t, json.Unmarshal([]byte(r.out), &shown))
	eq(t, *shown.State, "done")

	r = runLinear(p, newFake(), nil, srv, "reconcile", p.docs)
	eq(t, r.code, 0, r.err)

	st2, err := issues.ReadLocalStage(p.docs, "FA-2")
	must(t, err)
	eq(t, st2, "")

	idx3, err := issues.ReadCommentIndex(p.docs, "FA-3")
	must(t, err)
	eq(t, idx3.Stage, "")
	eq(t, len(idx3.Comments), 1)
	eq(t, idx3.Comments[0].ID, "c-keep")

	st4, err := issues.ReadLocalStage(p.docs, "FA-4")
	must(t, err)
	eq(t, st4, "triage")

	unusedTracker := strings.Replace(linearLocalTracker, "| in-design | Backlog + 本地 | |", "| in-design | 不用 | |", 1)
	p2 := docsWith(t, nil, str(unusedTracker), "")
	srv2 := newFakeLinearServer()
	srv2.addIssue("FA-5", 5, "规则已停用", "Backlog", nil)
	must(t, issues.WriteLocalStage(p2.docs, "FA-5", "in-design"))

	r = runLinear(p2, newFake(), nil, srv2, "reconcile", p2.docs)
	eq(t, r.code, 0, r.err)
	st5, err := issues.ReadLocalStage(p2.docs, "FA-5")
	must(t, err)
	eq(t, st5, "")
}

func TestLinearLocalStageNewParentAndRelations(t *testing.T) {
	p := docsWith(t, nil, str(linearLocalTracker), "")
	srv := newFakeLinearServer()
	srv.addIssue("FA-10", 10, "子一", "Backlog", nil)
	srv.addIssue("FA-11", 11, "子二", "Backlog", nil)
	must(t, issues.WriteLocalStage(p.docs, "FA-10", "in-design"))

	body := fileWith(t, "## 要解决什么\n共性问题\n\n## 子 issue 各自的问题\nFA-10 和 FA-11\n\n## 冲突或共用的地方\n共用状态层\n\n## 为什么放在一起\n一次改完\n")
	r := runLinear(p, newFake(), nil, srv, "new", p.docs, "父 issue", body, "--sub=FA-10", "--sub=FA-11")
	eq(t, r.code, 0, r.err)
	eq(t, len(srv.createCalls), 1)
	eq(t, srv.createCalls[0]["stateId"], "st-backlog")
	if lbls, ok := srv.createCalls[0]["labelIds"].([]any); ok && len(lbls) > 0 {
		t.Fatalf("expected no stage labels on parent create, got %v", lbls)
	}

	parentKey := r.lines()[0]
	st, err := issues.ReadLocalStage(p.docs, parentKey)
	must(t, err)
	eq(t, st, "triage")

	r = runLinear(p, newFake(), nil, srv, "show", p.docs, parentKey)
	eq(t, r.code, 0, r.err)
	var shown issues.Shown
	must(t, json.Unmarshal([]byte(r.out), &shown))
	eq(t, *shown.State, "triage")

	r = runLinear(p, newFake(), nil, srv, "sub", "list", p.docs, parentKey)
	eq(t, r.code, 0, r.err)
	var subs []issues.LinearSubRow
	must(t, json.Unmarshal([]byte(r.out), &subs))
	eq(t, len(subs), 2)
	byNum := map[string]string{}
	for _, s := range subs {
		byNum[s.Number] = s.State
	}
	eq(t, byNum["FA-10"], "in-design")
	eq(t, byNum["FA-11"], "backlog")

	srv.relations = append(srv.relations,
		fakeLinearRelation{ID: "rel-1", Type: "blocks", From: "FA-10", To: "FA-11"},
		fakeLinearRelation{ID: "rel-2", Type: "related", From: parentKey, To: "FA-11"},
	)

	r = runLinear(p, newFake(), nil, srv, "block", "list", p.docs, "FA-11")
	eq(t, r.code, 0, r.err)
	var blockers []issues.LinearIssueRow
	must(t, json.Unmarshal([]byte(r.out), &blockers))
	eq(t, len(blockers), 1)
	eq(t, blockers[0].Number, "FA-10")
	eq(t, blockers[0].State, "in-design")

	r = runLinear(p, newFake(), nil, srv, "related", "list", p.docs, "FA-11")
	eq(t, r.code, 0, r.err)
	var rels []issues.LinearIssueRow
	must(t, json.Unmarshal([]byte(r.out), &rels))
	eq(t, len(rels), 1)
	eq(t, rels[0].Number, parentKey)
	eq(t, rels[0].State, "triage")

	r = runLinear(p, newFake(), nil, srv, "queues", p.docs)
	eq(t, r.code, 0, r.err)
	var q struct {
		States []string `json:"states"`
	}
	must(t, json.Unmarshal([]byte(r.out), &q))
	eq(t, len(q.States), 4)
}
