package home

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
)

// A multi-repository project's issue works in a worktree of home (its workspace): the issue's spec, design and
// tickets are committed on the worktree's branch, and the code repositories are worktrees nested inside it. In
// such a worktree the project directory is the worktree's projects/<名字>/, not home's; memory stays in home.

// projectKey is the git config, per branch of home, naming the project an issue branch belongs to.
func projectKey(branch string) string { return "branch." + branch + ".idea-loop-project" }

// WorktreeOf is the top of the linked worktree of home that dir is in; ok is false for home's own checkout and for
// anything that is not home's repository (a code repository nested in the worktree included).
func WorktreeOf(dir string, env Env) (string, bool) {
	if dir == "" {
		return "", false
	}
	h := Dir(env)
	if !exists(h) {
		return "", false
	}
	out, ok := gitOut(dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	if !ok {
		return "", false
	}
	lines := strings.Split(out, "\n")
	if len(lines) < 2 {
		return "", false
	}
	top, common := lines[0], lines[1]
	if realish(top) == realish(h) {
		return "", false
	}
	homeCommon, ok := gitOut(h, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if !ok || realish(homeCommon) != realish(common) {
		return "", false
	}
	return realish(top), true
}

// IsMultiRepo is whether the project directory's ISSUE_TRACKER.md has the 「仓库」 table.
func IsMultiRepo(projectDir string) bool {
	b, err := os.ReadFile(filepath.Join(projectDir, "ISSUE_TRACKER.md"))
	return err == nil && repos.IsTable(string(b))
}

// boundProject is the project the worktree's branch was opened for (Bind), else the only multi-repository project
// the list has; "" when neither tells.
func boundProject(wt string, list []Entry) string {
	if branch, ok := gitOut(wt, "symbolic-ref", "--short", "HEAD"); ok && branch != "" {
		if name, ok := gitOut(wt, "config", "--get", projectKey(branch)); ok && name != "" {
			return name
		}
	}
	only := ""
	for _, e := range list {
		if unsafeName(e.Name) || !IsMultiRepo(filepath.Join(wt, "projects", e.Name)) {
			continue
		}
		if only != "" {
			return ""
		}
		only = e.Name
	}
	return only
}

// Workspace is where an issue session of a project opens: a worktree of Repo, on Base when the branch is new.
type Workspace struct {
	Project string
	Repo    string
	Docs    string
	// MultiRepo: Repo is home (the project's ISSUE_TRACKER.md has the 「仓库」 table); otherwise it is the clone.
	MultiRepo bool
	// Base is home's own main branch for a multi-repository project, "" otherwise (the caller's base stands).
	Base string
}

// SessionWorkspace is where an issue session of project opens: home for a multi-repository project, the project's
// clone otherwise.
func SessionWorkspace(project string, env Env) (Workspace, error) {
	found := Locate("", env, project)
	if !found.OK {
		return Workspace{}, found.Err()
	}
	if !IsMultiRepo(found.ProjectDir) {
		return Workspace{Project: project, Repo: found.CloneDir, Docs: found.Docs}, nil
	}
	h := Dir(env)
	base := "main"
	if ref, ok := gitOut(h, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); ok && ref != "" {
		base = ref
	} else if cur, ok := gitOut(h, "symbolic-ref", "--short", "HEAD"); ok && cur != "" {
		base = cur
	}
	return Workspace{Project: project, Repo: h, Docs: found.Docs, MultiRepo: true, Base: base}, nil
}

// Bind records, in home's git config, that branch is an issue branch of project: in that branch's worktree the
// project directory is the worktree's projects/<project>/.
func Bind(branch, project string, env Env) error {
	if branch == "" {
		return nexterr.Plain("多仓库项目的工作区开在 home 上，要给 --branch issue/<号>-<slug>")
	}
	if r := git(Dir(env), 0, "config", projectKey(branch), project); r.code != 0 {
		return nexterr.Plain("记下分支 %s 属于项目 %s 失败：%s", branch, project, r.text())
	}
	return nil
}
