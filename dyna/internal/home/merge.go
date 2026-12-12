package home

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

// A multi-repository project's issue commits its spec, design, tickets and decision records on home's issue branch
// (the branch of its workspace, a worktree of home). When the issue closes, done or canceled, that branch is merged
// into home's main branch — the branch home itself has checked out — and pushed. Home has no PRs.

// issueBranchOf is home's branch issue/<n>-<slug> that was opened for project (Bind). A session that cleaned up
// before the issue closed took the local branch (and its binding) with it; then it is origin's issue/<n>-<slug>
// whose commits change projects/<project>/. "" when there is none.
func issueBranchOf(h, project, issue string) (string, error) {
	prefix := "issue/" + issue + "-"
	var found []string
	for _, b := range refsUnder(h, "refs/heads/issue/") {
		if !strings.HasPrefix(b, prefix) {
			continue
		}
		if name, ok := gitOut(h, "config", "--get", projectKey(b)); ok && name == project {
			found = append(found, b)
		}
	}
	if len(found) == 0 && git(h, 0, "remote", "get-url", "origin").code == 0 {
		git(h, time.Minute, "fetch", "-q", "origin")
		for _, b := range refsUnder(h, "refs/remotes/origin/issue/") {
			if !strings.HasPrefix(b, "origin/"+prefix) {
				continue
			}
			if touched, ok := gitOut(h, "diff", "--name-only", "HEAD..."+b, "--", "projects/"+project+"/"); ok && touched != "" {
				found = append(found, b)
			}
		}
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("home 有几条项目 %s 的 #%s 的 issue 分支（%s），不知道合哪条：留一条再重跑", project, issue, strings.Join(found, "、"))
}

// issueKeyRe is an issue's key as its branch issue/<key>-<slug> spells it: a GitHub number or a Linear key.
var issueKeyRe = regexp.MustCompile(`^([0-9]+|[A-Za-z][A-Za-z0-9]*-[0-9]+)$`)

// refsUnder are the short names of the refs under prefix; none when dir is not a git repository.
func refsUnder(dir, prefix string) []string {
	r := git(dir, 0, "for-each-ref", "--format=%(refname:short)", prefix)
	if r.code != 0 {
		return nil
	}
	return strings.Fields(r.out)
}

// isSpecIndex: a path, relative to home, that is some project's docs/spec/index.md.
func isSpecIndex(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return len(parts) == 5 && parts[0] == "projects" && parts[2] == "docs" && parts[3] == "spec" && parts[4] == "index.md"
}

// MergeIssueBranch merges home's issue branch of project's issue #n into home's main branch and pushes it when home
// has an origin: fast-forward when it can, a merge commit otherwise. A conflict in docs/spec/index.md only is
// settled by writing the index again from the specs the merge holds; any other conflict stops the merge with main
// where it was, naming the files. No issue branch of the project: nothing to do, no lines.
func MergeIssueBranch(project string, n int, env Env) ([]string, error) {
	return MergeIssue(project, strconv.Itoa(n), env)
}

// MergeIssue is MergeIssueBranch for an issue named by its key: a GitHub number ("7") or a Linear key ("ENG-123"),
// as its branch issue/<key>-<slug> spells it. A merge of the branch that home has in progress, its conflicts
// resolved by hand and added, is committed and pushed; a branch already on main needs nothing.
func MergeIssue(project, issue string, env Env) ([]string, error) {
	h := Dir(env)
	if !exists(h) {
		return nil, nil
	}
	branch, err := issueBranchOf(h, project, issue)
	if err != nil || branch == "" {
		return nil, err
	}
	rerun := fmt.Sprintf("dyna home merge-issue %s --project %s", issue, project)
	main, ok := gitOut(h, "symbolic-ref", "--short", "HEAD")
	if !ok || main == "" {
		return nil, fmt.Errorf("home 不在任何分支上，%s 没合进主分支：home 切回主分支后重跑 %s", branch, rerun)
	}
	stop := func(why string) error {
		return fmt.Errorf("home 的 %s 没合进 %s：%s", branch, main, why)
	}
	hasOrigin := git(h, 0, "remote", "get-url", "origin").code == 0
	if mergeHead, ok := gitOut(h, "rev-parse", "-q", "--verify", "MERGE_HEAD"); ok && mergeHead != "" {
		// a person merged the branch in home after a stop and resolved the conflicts: finish that merge
		if tip, _ := gitOut(h, "rev-parse", branch); mergeHead != tip {
			return nil, stop("home 里有一次别的合并没做完：先在 home 里做完它或 git merge --abort，再重跑 " + rerun)
		}
		if left := strings.Fields(git(h, 0, "diff", "--name-only", "--diff-filter=U").out); len(left) > 0 {
			return nil, stop("冲突还没解完：" + strings.Join(left, "、") + "，解完 git add 后重跑 " + rerun)
		}
		if _, err := must(gitRetry(h, "commit", "-q", "--no-edit"), "git commit "); err != nil {
			return nil, stop(err.Error())
		}
		return pushMain(h, main, hasOrigin, []string{fmt.Sprintf("home：%s 已合进 %s（合并提交，冲突由人解完）", branch, main)}), nil
	}
	if hasOrigin && git(h, time.Minute, "ls-remote", "--exit-code", "--heads", "origin", main).code == 0 {
		if r := git(h, time.Minute, "pull", "--rebase", "--autostash", "origin", main); r.code != 0 {
			git(h, 0, "rebase", "--abort")
			return nil, stop("先拉 origin 的 " + main + " 失败：" + r.text())
		}
	}

	var lines []string
	msg := "合并 issue 分支 " + branch
	switch {
	case git(h, 0, "merge-base", "--is-ancestor", branch, "HEAD").code == 0:
		lines = append(lines, fmt.Sprintf("home：%s 已在 %s 上，不用再合", branch, main))
	case gitRetry(h, "merge", "-q", "--ff-only", branch).code == 0:
		lines = append(lines, fmt.Sprintf("home：%s 已快进合进 %s", branch, main))
	default:
		r := gitRetry(h, "merge", "-q", "--no-ff", "--autostash", "-m", msg, branch)
		if r.code == 0 {
			lines = append(lines, fmt.Sprintf("home：%s 已合进 %s（合并提交）", branch, main))
			break
		}
		conflicted := strings.Fields(strings.TrimSpace(git(h, 0, "diff", "--name-only", "--diff-filter=U").out))
		if len(conflicted) == 0 {
			if git(h, 0, "rev-parse", "-q", "--verify", "MERGE_HEAD").code == 0 {
				git(h, 0, "merge", "--abort")
			}
			return nil, stop(r.text())
		}
		var others []string
		for _, f := range conflicted {
			if !isSpecIndex(f) {
				others = append(others, f)
			}
		}
		if len(others) > 0 {
			git(h, 0, "merge", "--abort")
			return nil, stop(fmt.Sprintf("冲突在 %s，主分支没动：在 home 里 git merge %s、解决冲突并 git add，再跑 %s", strings.Join(others, "、"), branch, rerun))
		}
		for _, f := range conflicted {
			// the index is the specs listed: take main's text around the table, list the specs the merge holds
			if _, err := must(git(h, 0, "checkout", "--ours", "--", f), "git checkout "); err != nil {
				git(h, 0, "merge", "--abort")
				return nil, stop(err.Error())
			}
			if err := spec.Reindex(filepath.Join(h, filepath.Dir(filepath.Dir(f)))); err != nil {
				git(h, 0, "merge", "--abort")
				return nil, stop("重新生成 " + f + " 失败：" + err.Error())
			}
			if _, err := must(gitRetry(h, "add", "--", f), "git add "); err != nil {
				git(h, 0, "merge", "--abort")
				return nil, stop(err.Error())
			}
		}
		if _, err := must(gitRetry(h, "commit", "-q", "--no-edit"), "git commit "); err != nil {
			git(h, 0, "merge", "--abort")
			return nil, stop(err.Error())
		}
		lines = append(lines, fmt.Sprintf("home：%s 已合进 %s（合并提交；%s 冲突，已从 spec 重新生成）", branch, main, strings.Join(conflicted, "、")))
	}

	return pushMain(h, main, hasOrigin, lines), nil
}

// pushMain pushes home's main branch when home has an origin that lacks some of main's commits; a failed push is a
// line, not an error.
func pushMain(h, main string, hasOrigin bool, lines []string) []string {
	if !hasOrigin {
		return lines
	}
	if ahead, ok := gitOut(h, "rev-list", "--count", "origin/"+main+".."+main); ok && ahead == "0" {
		return lines
	}
	if r := git(h, time.Minute, "push", "-u", "origin", main); r.code != 0 {
		return append(lines, "home 没推上去："+r.text())
	}
	return append(lines, "已推送到 origin")
}
