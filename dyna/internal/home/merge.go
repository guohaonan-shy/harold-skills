package home

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A multi-repository project's issue commits its spec, design, tickets and decision records on home's issue branch
// (the branch of its workspace, a worktree of home). When the issue closes, done or canceled, that branch is merged
// into home's main branch — the branch home itself has checked out — and pushed. Home has no PRs.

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

// layerIndexOf reports whether rel (relative to home) is an auto-generated layer index
// `projects/<project>/docs/<layer>/index.md` for one of Layers.
func layerIndexOf(rel string) (string, bool) {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 5 || parts[0] != "projects" || parts[2] != "docs" || parts[4] != "index.md" {
		return "", false
	}
	for _, l := range Layers {
		if parts[3] == l {
			return l, true
		}
	}
	return "", false
}

// MergeIssueBranch merges home's issue branch of project's issue #n into home's main branch and pushes it when home
// has an origin: fast-forward when it can, a merge commit otherwise. Unresolved conflict markers are refused before
// merging or finishing a manual merge. A conflict limited to the six auto-generated layer indexes (Layers) is
// settled by taking main's text around the table and regenerating each index from the merge; any other conflict
// stops the merge with main where it was, naming the files. No issue branch of the project: nothing to do, no lines.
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
	branch, err := ExistingIssueBranch(h, project, issue, true)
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
		stagedRes := git(h, 0, "diff", "--cached", "-z", "--name-only", "--diff-filter=ACMR")
		if stagedRes.code != 0 {
			return nil, stop("检查暂存区改动失败：" + stagedRes.text())
		}
		hits, err := checkConflictMarkersInGitRef(h, ":", splitNull(stagedRes.out))
		if err != nil {
			return nil, stop(err.Error())
		}
		if len(hits) > 0 {
			return nil, stop("以下文件还有未解决的冲突标记：\n" + formatConflictHits(hits) + "\n解完冲突并 git add 后重跑 " + rerun)
		}
		if _, err := must(gitRetry(h, "commit", "-q", "--no-edit"), "git commit "); err != nil {
			return nil, stop(err.Error())
		}
		return pushMain(h, main, hasOrigin, []string{fmt.Sprintf("home：%s 已合进 %s（合并提交，冲突由人解完）", branch, main)}), nil
	}
	if git(h, 0, "merge-base", "--is-ancestor", branch, "HEAD").code != 0 {
		diffRes := git(h, 0, "diff", "-z", "--name-only", "--diff-filter=ACMR", "HEAD..."+branch)
		if diffRes.code != 0 {
			return nil, stop("检查分支改动失败：" + diffRes.text())
		}
		hits, err := checkConflictMarkersInGitRef(h, branch+":", splitNull(diffRes.out))
		if err != nil {
			return nil, stop(err.Error())
		}
		if len(hits) > 0 {
			return nil, stop("分支里有未解决的冲突标记，主分支没动：\n" + formatConflictHits(hits) + "\n在分支上解完冲突并提交后重跑 " + rerun)
		}
	}
	if hasOrigin && git(h, time.Minute, "ls-remote", "--exit-code", "--heads", "origin", main).code == 0 {
		if r := git(h, time.Minute, "pull", "--rebase", "--autostash", "origin", main); r.code != 0 {
			git(h, 0, "rebase", "--abort")
			return nil, stop("先拉 origin 的 " + main + " 失败：" + r.text())
		}
	}

	var lines []string
	msg := "合并 issue 分支 " + branch
	if git(h, 0, "merge-base", "--is-ancestor", branch, "HEAD").code == 0 {
		lines = append(lines, fmt.Sprintf("home：%s 已在 %s 上，不用再合", branch, main))
		return pushMain(h, main, hasOrigin, lines), nil
	}
	switch {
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
			if _, ok := layerIndexOf(f); !ok {
				others = append(others, f)
			}
		}
		if len(others) > 0 {
			git(h, 0, "merge", "--abort")
			return nil, stop(fmt.Sprintf("冲突在 %s，主分支没动：在 home 里 git merge %s、解决冲突并 git add，再跑 %s", strings.Join(others, "、"), branch, rerun))
		}
		for _, f := range conflicted {
			layer, _ := layerIndexOf(f)
			if _, err := must(git(h, 0, "checkout", "--ours", "--", f), "git checkout "); err != nil {
				git(h, 0, "merge", "--abort")
				return nil, stop(err.Error())
			}
			docs := filepath.Join(h, filepath.Dir(filepath.Dir(f)))
			if _, err := WriteIndexes(docs, []string{layer}); err != nil {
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
		lines = append(lines, fmt.Sprintf("home：%s 已合进 %s（合并提交；%s 冲突，已重新生成）", branch, main, strings.Join(conflicted, "、")))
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
