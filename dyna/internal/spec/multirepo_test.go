package spec

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A multi-repository project is one whose ISSUE_TRACKER.md (next to docs/) has a 「仓库」 table. There `check` asks
// every spec for a 「涉及仓库」 section and every ticket for a 「仓库」 line, with names from the table.

const reposTracker = "# Issue tracker：GitHub\n\n## 仓库\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n| acme/api | ~/code/api | main | 后端 |\n| acme/web | ~/code/web | main | 前端 |\n"

const sevenSections = "## 问题陈述\n\nx\n\n## 方案\n\nx\n\n## User Stories\n\nx\n\n## 实现决策\n\nx\n\n## 测试决策\n\nx\n\n## Out of scope\n\nx\n\n## 关联\n\nx\n"

const involved = "## 涉及仓库\n\n- `api`：加接口\n- web：页面接上\n\n"

const ticketOK = "# 01 — 接口和页面\n\n**Blocked by**：无——可立即开工\n**仓库**：api、`web`\n**设计冻结**：不涉及 UI\n\n## 要建什么\n\nx\n"

func repoProblems(t *testing.T, tracker, spec string, tickets map[string]string) []string {
	t.Helper()
	docs := project(t, "---\ntype: spec\nsummary: s\n---\n\n# 标题\n\n"+spec)
	if tracker != "" {
		write(t, filepath.Join(filepath.Dir(docs), "ISSUE_TRACKER.md"), tracker)
	}
	for name, text := range tickets {
		write(t, filepath.Join(docs, "spec", "practice-retry", "tickets", name), text)
	}
	return Check(docs).Problems
}

func TestAMultiRepositorySpecWithItsReposAndTicketsHasNoProblem(t *testing.T) {
	if got := repoProblems(t, reposTracker, involved+sevenSections, map[string]string{"01-a.md": ticketOK}); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
}

func TestAMultiRepositorySpecWithoutItsSectionIsReported(t *testing.T) {
	got := repoProblems(t, reposTracker, sevenSections, nil)
	if len(got) != 1 || !strings.Contains(got[0], "docs/spec/practice-retry/practice-retry.md") || !strings.Contains(got[0], "缺「涉及仓库」") {
		t.Fatalf("got %q", got)
	}
}

func TestASectionListingNoRepositoryIsReported(t *testing.T) {
	got := repoProblems(t, reposTracker, "## 涉及仓库\n\n待定。\n\n"+sevenSections, nil)
	if len(got) != 1 || !strings.Contains(got[0], "「涉及仓库」没列仓库") {
		t.Fatalf("got %q", got)
	}
}

func TestATicketWithoutItsRepoLineIsReported(t *testing.T) {
	ticket := strings.Replace(ticketOK, "**仓库**：api、`web`\n", "", 1)
	got := repoProblems(t, reposTracker, involved+sevenSections, map[string]string{"01-a.md": ticketOK, "02-b.md": ticket})
	if len(got) != 1 || !strings.Contains(got[0], "docs/spec/practice-retry/tickets/02-b.md") || !strings.Contains(got[0], "缺「**仓库**：」一行") {
		t.Fatalf("got %q", got)
	}
}

func TestARepositoryNotInTheTableIsReportedOncePerPlace(t *testing.T) {
	spec := "## 涉及仓库\n\n- api\n- mobile\n\n" + sevenSections
	ticket := strings.Replace(ticketOK, "api、`web`", "api、desktop", 1)
	got := repoProblems(t, reposTracker, spec, map[string]string{"01-a.md": ticket})
	if len(got) != 2 {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(got[0], "practice-retry.md") || !strings.Contains(got[0], "「mobile」不在") || !strings.Contains(got[0], "api、web") {
		t.Errorf("spec line: %q", got[0])
	}
	if !strings.Contains(got[1], "tickets/01-a.md") || !strings.Contains(got[1], "「desktop」不在") {
		t.Errorf("ticket line: %q", got[1])
	}
}

func TestAOneRepositoryProjectIsNotAskedForRepos(t *testing.T) {
	ticket := strings.Replace(ticketOK, "**仓库**：api、`web`\n", "", 1)
	single := "# Issue tracker：GitHub\n\n## 调度\n\n每小时一轮。\n"
	for _, tracker := range []string{"", single} {
		if got := repoProblems(t, tracker, sevenSections, map[string]string{"01-a.md": ticket}); len(got) != 0 {
			t.Errorf("tracker %q: got %q", tracker, got)
		}
	}
	// the same spec and ticket that a multi-repository project reports
	if got := repoProblems(t, reposTracker, sevenSections, map[string]string{"01-a.md": ticket}); len(got) != 2 {
		t.Errorf("multi-repository: got %q", got)
	}
}

func TestABrokenReposTableIsOneProblem(t *testing.T) {
	broken := "# Issue tracker：GitHub\n\n## 仓库\n\n| 仓库 | 本地路径 | 管什么 |\n|---|---|---|\n| acme/api | ~/api | 后端 |\n"
	got := repoProblems(t, broken, sevenSections, nil)
	if len(got) != 1 || !strings.Contains(got[0], "ISSUE_TRACKER.md") || !strings.Contains(got[0], "主分支") {
		t.Fatalf("got %q", got)
	}
}

func TestRepoNamesOfASpecSectionAndATicketLine(t *testing.T) {
	names, ok := involvedRepos(involved + sevenSections)
	if !ok || !reflect.DeepEqual(names, []string{"api", "web"}) {
		t.Errorf("section: %v %v", names, ok)
	}
	if _, ok := involvedRepos(sevenSections); ok {
		t.Error("no section")
	}
	names, ok = ticketRepos(ticketOK)
	if !ok || !reflect.DeepEqual(names, []string{"api", "web"}) {
		t.Errorf("ticket: %v %v", names, ok)
	}
	names, ok = ticketRepos("**仓库**: api, web\n")
	if !ok || !reflect.DeepEqual(names, []string{"api", "web"}) {
		t.Errorf("ascii punctuation: %v %v", names, ok)
	}
}
