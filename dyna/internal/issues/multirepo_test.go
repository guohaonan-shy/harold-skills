package issues_test

import (
	"encoding/json"
	"testing"
)

// A multi-repository project (ISSUE_TRACKER.md has a 「仓库」 table) changes several repositories for one issue, one PR
// in each, every one attached to the issue by `Refs <owner>/<repo>#<号>`. The issue goes to in-review only once every
// one of them is ready, and to done only once every one of them merged. A project without the table keeps searching
// its one repository.

const multiTracker = "# Issue tracker：GitHub\n\n## 仓库\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n| o/r | ~/code/r | main | 知识库、worker |\n| o/api | ~/code/api | main | 接口 |\n| https://github.com/o/web.git | ~/code/web | main | 页面 |\n"

func searchedRepos(f *fake) map[string]bool {
	repos := map[string]bool{}
	for _, c := range f.raw {
		if c[0] == "pr" {
			for k, a := range c {
				if a == "--repo" {
					repos[c[k+1]] = true
				}
			}
		}
	}
	return repos
}

func TestAMultiRepositoryIssueIsDoneOnlyOnceThePRInEveryRepositoryMergedNamingTheOneLeft(t *testing.T) {
	p := docsWith(t, nil, str(multiTracker), "")
	f := newFake(open(5, "status:in-review"))
	f.prs["o/api"] = []*fPR{pr(1, "Refs o/r#5", "MERGED", false)}
	f.prs["o/web"] = []*fPR{pr(2, "Refs o/r#5", "OPEN", false), pr(3, "Refs #5", "OPEN", true)}
	refused(t, run(p, f, "set", p.docs, "done", "5"), `#5：还有 PR 没合并：o/web#2（ready）`)
	eq(t, len(writes(f.calls)), 0)
	eq(t, searchedRepos(f), map[string]bool{"o/r": true, "o/api": true, "o/web": true})

	f.prs["o/web"][0].State = "MERGED"
	eq(t, run(p, f, "set", p.docs, "done", "5").lines(), []string{"#5: in-review → done（关闭，completed）"})
	mustMatch(t, markerThen(`合并的 PR：o/api#1、o/web#2。`), commentsOn(f.calls, 5)[0])
}

func TestAMultiRepositoryIssueWithOneReadyAndOneDraftPRDoesNotGoToInReview(t *testing.T) {
	p := docsWith(t, nil, str(multiTracker), "")
	f := newFake(open(7, "status:in-progress"))
	f.prs["o/api"] = []*fPR{pr(1, "Refs o/r#7", "OPEN", false)}
	f.prs["o/web"] = []*fPR{pr(2, "Refs o/r#7", "OPEN", true)}
	eq(t, run(p, f, "reconcile", p.docs).out, "")
	refused(t, run(p, f, "set", p.docs, "in-review", "7"), `#7：还有 PR 是 draft：o/web#2`)
	eq(t, len(writes(f.calls)), 0)

	f.prs["o/web"][0].IsDraft = false
	eq(t, run(p, f, "reconcile", p.docs).lines(), []string{"#7: in-progress → in-review（PR o/api#1、o/web#2 都已 ready）"})
}

func TestAMultiRepositoryIssueMergedInOneRepositoryOnlyIsNotClosedByReconcile(t *testing.T) {
	p := docsWith(t, nil, str(multiTracker), "")
	f := newFake(open(8, "status:in-review"))
	f.prs["o/api"] = []*fPR{pr(1, "Refs o/r#8", "MERGED", false)}
	f.prs["o/web"] = []*fPR{pr(2, "Refs o/r#8", "OPEN", false)}
	eq(t, run(p, f, "reconcile", p.docs).out, "")
	f.prs["o/web"][0].State = "MERGED"
	eq(t, run(p, f, "reconcile", p.docs).lines(), []string{"#8: in-review → done（PR o/api#1、o/web#2 都已合并）"})
}

func TestShowListsThePRsOfEveryRepositoryOfAMultiRepositoryProject(t *testing.T) {
	p := docsWith(t, nil, str(multiTracker), "")
	f := newFake(open(9, "status:in-progress"))
	f.prs["o/api"] = []*fPR{pr(1, "Refs o/r#9", "OPEN", true)}
	f.prs["o/web"] = []*fPR{pr(2, "Refs o/r#9", "OPEN", false)}
	r := run(p, f, "show", p.docs, "9")
	var v struct {
		PRs []struct {
			Repo   string `json:"repo"`
			Number int    `json:"number"`
			State  string `json:"state"`
		} `json:"prs"`
	}
	if err := json.Unmarshal([]byte(r.out), &v); err != nil {
		t.Fatalf("%v: %q %q", err, r.out, r.err)
	}
	eq(t, len(v.PRs), 2)
	eq(t, v.PRs[0].Repo+v.PRs[0].State, "o/apidraft")
	eq(t, v.PRs[1].Repo+v.PRs[1].State, "o/webready")
}

func TestAOneRepositoryProjectSearchesItsOwnRepositoryAndSetInReviewIsUnchecked(t *testing.T) {
	p := docsWith(t, nil, str("# Issue tracker：GitHub\n\n## 调度\n\n每小时一轮。\n"), "")
	f := newFake(open(5, "status:in-review"), open(6, "status:in-progress"))
	f.prs["o/r"] = []*fPR{pr(1, "Refs #5", "MERGED", false), pr(4, "Refs #6", "OPEN", true)}
	f.prs["o/api"] = []*fPR{pr(2, "Refs o/r#5", "OPEN", false)}
	eq(t, run(p, f, "set", p.docs, "done", "5").lines(), []string{"#5: in-review → done（关闭，completed）"})
	eq(t, searchedRepos(f), map[string]bool{"o/r": true})
	eq(t, run(p, f, "set", p.docs, "in-review", "6").lines(), []string{"#6: in-progress → in-review"})
}
