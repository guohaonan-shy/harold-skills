package issues_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/app"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/issues"
)

type branchDiffResult struct {
	Base     string `json:"base"`
	Branches []struct {
		Branch string `json:"branch"`
		Kind   string `json:"kind"`
		Issue  any    `json:"issue"`
		Ahead  int    `json:"ahead"`
		Files  []struct {
			Path      string `json:"path"`
			Change    string `json:"change"`
			Added     int    `json:"added"`
			Deleted   int    `json:"deleted"`
			BaseLines int    `json:"baseLines"`
			RenameTo  string `json:"renameTo"`
		} `json:"files"`
	} `json:"branches"`
}

func TestBranchDiffRewriteBoundaryBinaryAndNewFiles(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	dir := branchDiffRepo(t)
	for _, name := range []string{"below", "half"} {
		var content string
		for i := range 100 {
			content += fmt.Sprintf("%s %d\n", name, i)
		}
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	must(t, os.WriteFile(filepath.Join(dir, "binary"), []byte("\x00old\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "becomes-binary"), []byte("old\ntext\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "empty"), nil, 0o644))
	diffCommit(t, dir, "base-files")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	for name, deleted := range map[string]int{"below": 49, "half": 50} {
		content, err := os.ReadFile(filepath.Join(dir, name))
		must(t, err)
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(strings.Split(string(content), "\n")[deleted:], "\n")), 0o644))
	}
	for name, content := range map[string]string{"binary": "\x00new\n", "becomes-binary": "\x00new\n", "empty": "first\n", "new": "new\n"} {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	diffCommit(t, dir, "issue/10-change")
	v := readDiff(t, diffRun(p, newFake(open(10)), dir, "below", "half", "binary", "becomes-binary", "empty", "new"))
	eq(t, len(v.Branches), 1)
	files := v.Branches[0].Files
	eq(t, len(files), 6)
	for _, file := range files {
		if file.Path == "half" {
			eq(t, file.Change, "rewritten")
			eq(t, file.Deleted, 50)
			eq(t, file.BaseLines, 100)
		} else {
			eq(t, file.Change, "modified")
		}
		if file.Path == "below" {
			eq(t, file.Deleted, 49)
			eq(t, file.BaseLines, 100)
		}
		if file.Path == "binary" || file.Path == "becomes-binary" || file.Path == "new" || file.Path == "empty" {
			eq(t, file.BaseLines, 0)
		}
	}
}

func TestBranchDiffUsesRootRelativePathsFromSubdirectory(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	dir := branchDiffRepo(t)
	subdir := filepath.Join(dir, "dyna")
	must(t, os.MkdirAll(subdir, 0o755))
	content, err := os.ReadFile(filepath.Join(dir, "b.go"))
	must(t, err)
	must(t, os.WriteFile(filepath.Join(subdir, "[target].go"), content, 0o644))
	diffCommit(t, dir, "base-files")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	for _, name := range []string{"b.go", "dyna/[target].go"} {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(strings.Split(string(content), "\n")[5:], "\n")), 0o644))
	}
	diffCommit(t, dir, "issue/10-parent")
	root := readDiff(t, diffRun(p, newFake(open(10)), dir, "b.go", "dyna/[target].go"))
	eq(t, len(root.Branches), 1)
	eq(t, len(root.Branches[0].Files), 2)
	for _, file := range root.Branches[0].Files {
		eq(t, file.BaseLines, 10)
		eq(t, file.Deleted, 5)
		eq(t, file.Change, "rewritten")
	}
	for _, explicitDir := range []bool{true, false} {
		t.Run(fmt.Sprintf("explicit-dir=%t", explicitDir), func(t *testing.T) {
			args := []string{"issues", "branch-diff", p.docs, "b.go", "dyna/[target].go"}
			if explicitDir {
				args = append(args, "--dir", subdir)
			} else {
				t.Chdir(subdir)
			}
			r := runIO(p, func(io *app.IO) {
				io.GH = func(string) issues.GH { return newFake(open(10)).gh }
				io.Git = func(dir string) issues.GH { return issues.ExecRunner("git", dir) }
			}, args...)
			eq(t, readDiff(t, r), root)
		})
	}
}

func TestBranchDiffFailsClosed(t *testing.T) {
	for _, scenario := range []string{"missing-base", "issues-api"} {
		t.Run(scenario, func(t *testing.T) {
			p := docsWith(t, nil, nil, "")
			dir := branchDiffRepo(t)
			f := newFake()
			if scenario == "missing-base" {
				gitAt(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
			} else {
				f.fails = func(args []string) bool { return len(args) > 1 && strings.Contains(args[1], "issues?state=open") }
			}
			r := diffRun(p, f, dir, "replay.mjs")
			if r.code == 0 || r.out != "" {
				t.Fatalf("must fail without JSON: %+v", r)
			}
			if scenario == "missing-base" {
				mustMatch(t, "远端基准分支 origin/main 不存在", r.err)
			} else {
				mustMatch(t, "查询开着 issue 列表失败", r.err)
			}
		})
	}
}

func TestBranchDiffSelectsMultiRepoBaseAndHonorsRepoOverride(t *testing.T) {
	tracker := "# Issue tracker：GitHub\n\n## 仓库\n\n| 仓库 | 本地路径 | 主分支 | 管什么 |\n|---|---|---|---|\n| o/r | /code/r | trunk | 主仓库 |\n| o/web | /code/web | develop | 前端 |\n"
	p := docsWith(t, nil, &tracker, "")
	dir := branchDiffRepo(t)
	gitAt(t, dir, "remote", "set-url", "origin", "git@github.com:o/web.git")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/develop", "HEAD")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/trunk", "HEAD")
	gitAt(t, dir, "rm", "replay.mjs")
	diffCommit(t, dir, "issue/10-parent")
	f := newFake(open(10))
	eq(t, readDiff(t, diffRun(p, f, dir, "replay.mjs")).Base, "origin/develop")
	eq(t, readDiff(t, diffRun(p, f, dir, "replay.mjs", "--repo", "o/r")).Base, "origin/trunk")
	for _, call := range f.raw {
		if len(call) > 1 && strings.Contains(call[1], "issues?state=open") {
			mustMatch(t, "repos/o/r/issues", call[1])
		}
	}
}

func TestBranchDiffLinearKeysAreCaseInsensitiveAndClosedKeysExcluded(t *testing.T) {
	p := docsWith(t, nil, str(linearTracker), "")
	dir := branchDiffRepo(t)
	gitAt(t, dir, "rm", "replay.mjs")
	diffCommit(t, dir, "issue/fa-10-parent")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/issue/FA-20-stale", "HEAD")
	srv := newFakeLinearServer()
	srv.addIssue("FA-10", 10, "open parent", "Todo", nil)
	srv.addIssue("FA-20", 20, "closed stale", "Done", nil)
	run := func(extra ...string) result {
		return runIO(p, func(io *app.IO) {
			io.GH = func(string) issues.GH { return newFake().gh }
			io.Git = func(dir string) issues.GH { return issues.ExecRunner("git", dir) }
			io.LinearGraphQL = srv.gql()
		}, append([]string{"issues", "branch-diff", p.docs, "replay.mjs", "--dir", dir}, extra...)...)
	}
	v := readDiff(t, run())
	eq(t, len(v.Branches), 1)
	eq(t, v.Branches[0].Issue, any("FA-10"))
	eq(t, len(readDiff(t, run("--exclude-issue", "fa-10")).Branches), 0)
}

func TestBranchDiffUsesThreePointDiffAndCurrentDirectory(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	dir := branchDiffRepo(t)
	gitAt(t, dir, "rm", "replay.mjs")
	diffCommit(t, dir, "issue/10-parent")
	gitAt(t, dir, "checkout", "-q", "--detach", "origin/main")
	must(t, os.WriteFile(filepath.Join(dir, "c.go"), []byte("main only\n"), 0o644))
	diffCommit(t, dir, "main-advanced")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	t.Chdir(dir)
	r := runIO(p, func(io *app.IO) {
		io.GH = func(string) issues.GH { return newFake(open(10)).gh }
		io.Git = func(dir string) issues.GH { return issues.ExecRunner("git", dir) }
	}, "issues", "branch-diff", p.docs, "replay.mjs", "c.go")
	v := readDiff(t, r)
	eq(t, len(v.Branches), 1)
	eq(t, len(v.Branches[0].Files), 1)
	eq(t, v.Branches[0].Files[0].Path, "replay.mjs")
	eq(t, v.Branches[0].Files[0].Change, "deleted")
}

func branchDiffRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitAt(t, dir, "init", "-q", "-b", "main")
	gitAt(t, dir, "remote", "add", "origin", "https://github.com/o/r.git")
	for _, name := range []string{"replay.mjs", "b.go", "c.go"} {
		var lines string
		for i := range 10 {
			lines += fmt.Sprintf("%s line %d\n", name, i)
		}
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(lines), 0o644))
	}
	gitAt(t, dir, "add", ".")
	gitAt(t, dir, "commit", "-qm", "base")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	return dir
}

func diffCommit(t *testing.T, dir, branch string) {
	t.Helper()
	gitAt(t, dir, "add", "-A")
	gitAt(t, dir, "commit", "-qm", branch)
	gitAt(t, dir, "update-ref", "refs/remotes/origin/"+branch, "HEAD")
}

func diffRun(p project, f *fake, dir string, files ...string) result {
	return cli(p, f, issues.ExecRunner("git", dir), append([]string{"issues", "branch-diff", p.docs, "--dir", dir}, files...)...)
}

func readDiff(t *testing.T, r result) branchDiffResult {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("branch-diff: %s %s", r.out, r.err)
	}
	var v branchDiffResult
	must(t, json.Unmarshal([]byte(r.out), &v))
	return v
}

func TestBranchDiffFiltersBranchesAndReportsFileChanges(t *testing.T) {
	p := docsWith(t, nil, nil, "")
	must(t, os.WriteFile(filepath.Join(filepath.Dir(p.docs), "DEVELOPMENT.md"), []byte("## 分支\n- 基准分支：`main`\n"), 0o644))
	dir := branchDiffRepo(t)
	gitAt(t, dir, "rm", "replay.mjs")
	b, err := os.ReadFile(filepath.Join(dir, "b.go"))
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, "b.go"), []byte(strings.Join(strings.Split(string(b), "\n")[6:], "\n")), 0o644))
	c, err := os.ReadFile(filepath.Join(dir, "c.go"))
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, "c.go"), []byte(strings.Replace(string(c), "line 0", "changed", 1)), 0o644))
	diffCommit(t, dir, "issue/10-open-parent")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/issue/20-closed-stale", "HEAD")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/issue/30-no-ahead", "origin/main")
	gitAt(t, dir, "checkout", "-q", "--detach", "origin/main")
	gitAt(t, dir, "mv", "c.go", "c2.go")
	diffCommit(t, dir, "release/0.2.0")
	f := newFake(open(10), closed(20), open(30))
	v := readDiff(t, diffRun(p, f, dir, "replay.mjs", "b.go", "c.go"))
	eq(t, v.Base, "origin/main")
	eq(t, len(v.Branches), 2)
	a, r := v.Branches[0], v.Branches[1]
	eq(t, a.Branch, "origin/issue/10-open-parent")
	eq(t, a.Kind, "issue")
	eq(t, a.Issue, any(float64(10)))
	eq(t, a.Ahead, 1)
	eq(t, len(a.Files), 3)
	eq(t, a.Files[0].Change, "rewritten")
	eq(t, a.Files[0].Deleted, 6)
	eq(t, a.Files[0].BaseLines, 10)
	eq(t, a.Files[1].Change, "modified")
	eq(t, a.Files[1].Added, 1)
	eq(t, a.Files[1].Deleted, 1)
	eq(t, a.Files[2].Path, "replay.mjs")
	eq(t, a.Files[2].Change, "deleted")
	eq(t, r.Kind, "release")
	eq(t, r.Issue, any(nil))
	eq(t, r.Files[0].Change, "renamed")
	eq(t, r.Files[0].RenameTo, "c2.go")
	v = readDiff(t, diffRun(p, f, dir, "replay.mjs", "--exclude-issue", "10"))
	eq(t, len(v.Branches), 0)
	gitAt(t, dir, "update-ref", "-d", "refs/remotes/origin/release/0.2.0")
	gitAt(t, dir, "update-ref", "refs/remotes/origin/release", "HEAD")
	v = readDiff(t, diffRun(p, f, dir, "c.go", "--exclude-issue", "10"))
	eq(t, len(v.Branches), 0)
	if !strings.Contains(diffRun(p, f, dir, "not-present").out, `"branches": []`) {
		t.Fatal("empty hits must be an array")
	}
}
