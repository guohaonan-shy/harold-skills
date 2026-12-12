package repos

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = "# Issue tracker：GitHub\n\n## 仓库\n\n一个产品跨几个仓库。\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n| `acme/api` | `~/code/api` | main | 后端接口 |\n| acme/web | /srv/web | develop | 前端页面 |\n\n## 调度\n\n每小时一轮。\n"

func TestParseReadsEachRowWithItsNameExpandedPathAndMainBranch(t *testing.T) {
	got, err := Parse(sample, "/Users/me")
	if err != nil {
		t.Fatal(err)
	}
	want := []Repo{
		{Name: "api", Slug: "acme/api", Path: "/Users/me/code/api", Branch: "main", About: "后端接口"},
		{Name: "web", Slug: "acme/web", Path: "/srv/web", Branch: "develop", About: "前端页面"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseTakesTheColumnsByTheirNamesNotTheirOrder(t *testing.T) {
	md := "## 仓库\n\n| 管什么 | 主分支 | 仓库 | 本地路径 |\n|---|---|---|---|\n| 后端 | main | acme/api | ~/api |\n"
	got, err := Parse(md, "/h")
	if err != nil || len(got) != 1 || got[0].Name != "api" || got[0].Path != "/h/api" || got[0].Branch != "main" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestAProjectWithoutTheSectionIsOneRepository(t *testing.T) {
	got, err := Parse("# Issue tracker：GitHub\n\n## 调度\n\n每小时一轮。\n", "/h")
	if err != nil || got != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestAHeaderMissingAColumnIsAnErrorNamingIt(t *testing.T) {
	md := "## 仓库\n\n| 仓库 | 本地路径 | 管什么 |\n|---|---|---|\n| acme/api | ~/api | 后端 |\n"
	_, err := Parse(md, "/h")
	if err == nil || !strings.Contains(err.Error(), "主分支") {
		t.Fatalf("got %v", err)
	}
}

func TestTheOldOneLineSectionIsNotATable(t *testing.T) {
	_, err := Parse("## 仓库\n\nacme/example-app\n", "/h")
	if err == nil || !strings.Contains(err.Error(), "表") {
		t.Fatalf("got %v", err)
	}
	if IsTable("## 仓库\n\nacme/example-app\n") {
		t.Fatal("a line naming one repository is not a 仓库 table")
	}
	if !IsTable(sample) {
		t.Fatal("the sample is one")
	}
}

func TestARelativePathOrAnEmptyCellIsAnError(t *testing.T) {
	for _, row := range []string{"| acme/api | code/api | main | 后端 |", "| acme/api | ~/api |  | 后端 |", "|  | ~/api | main | 后端 |"} {
		md := "## 仓库\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n" + row + "\n"
		if _, err := Parse(md, "/h"); err == nil {
			t.Errorf("%s: no error", row)
		}
	}
}

func TestTwoRowsWithTheSameNameAreAnError(t *testing.T) {
	md := "## 仓库\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n| acme/api | ~/a | main | x |\n| other/api | ~/b | main | y |\n"
	if _, err := Parse(md, "/h"); err == nil || !strings.Contains(err.Error(), "api") {
		t.Fatalf("got %v", err)
	}
}

func TestLocateFailsWithACloneCommandWhenTheLocalPathIsMissing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "api")
	r := Repo{Name: "api", Slug: "acme/api", Path: missing, Branch: "main"}
	err := r.Locate()
	if err == nil {
		t.Fatal("no error for a missing path")
	}
	if want := "git clone https://github.com/acme/api.git " + missing; !strings.Contains(err.Error(), want) {
		t.Fatalf("%v does not carry %q", err, want)
	}
	if err := os.MkdirAll(missing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := r.Locate(); err != nil {
		t.Fatalf("an existing path: %v", err)
	}
}

func TestCloneCommandUsesAURLAsItIsAndAsksForOneWhenOnlyANameIsGiven(t *testing.T) {
	if got := (Repo{Slug: "git@example.com:acme/api.git", Path: "/p"}).CloneCommand(); got != "git clone git@example.com:acme/api.git /p" {
		t.Errorf("got %q", got)
	}
	if got := (Repo{Slug: "api", Name: "api", Path: "/p"}).CloneCommand(); got != "git clone <api 的远端地址> /p" {
		t.Errorf("got %q", got)
	}
}

func TestNameIsTheLastPartOfTheRepositoryCell(t *testing.T) {
	for in, want := range map[string]string{"acme/api": "api", "https://github.com/acme/web.git": "web", "git@example.com:acme/agent.git": "agent", "api": "api"} {
		if got := nameOf(in); got != want {
			t.Errorf("%s: got %q", in, got)
		}
	}
}

func TestFindMatchesTheNameOrTheWholeCell(t *testing.T) {
	rs, _ := Parse(sample, "/h")
	if r, ok := Find(rs, "web"); !ok || r.Slug != "acme/web" {
		t.Errorf("by name: %+v %v", r, ok)
	}
	if r, ok := Find(rs, "acme/api"); !ok || r.Name != "api" {
		t.Errorf("by cell: %+v %v", r, ok)
	}
	if _, ok := Find(rs, "mobile"); ok {
		t.Error("found a repository the sample does not have")
	}
}

func TestReadTakesTheTrackerNextToDocs(t *testing.T) {
	proj := t.TempDir()
	docs := filepath.Join(proj, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	if rs, err := Read(docs); rs != nil || err != nil {
		t.Fatalf("no tracker: %+v %v", rs, err)
	}
	if err := os.WriteFile(filepath.Join(proj, "ISSUE_TRACKER.md"), []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	rs, err := Read(docs)
	if err != nil || len(rs) != 2 {
		t.Fatalf("got %+v %v", rs, err)
	}
}

func TestGitHubRepoIsOwnerSlashRepoFromTheCellOrTheCloneURLAndABareNameIsAnError(t *testing.T) {
	for slug, want := range map[string]string{"acme/api": "acme/api", "https://github.com/acme/api.git": "acme/api", "git@github.com:acme/web.git": "acme/web", "https://github.com/acme/web/": "acme/web"} {
		got, err := Repo{Name: nameOf(slug), Slug: slug}.GitHubRepo()
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v", slug, got, err)
		}
	}
	if _, err := (Repo{Name: "api", Slug: "api"}).GitHubRepo(); err == nil || !strings.Contains(err.Error(), "<owner>/<repo>") {
		t.Fatalf("got %v", err)
	}
}
