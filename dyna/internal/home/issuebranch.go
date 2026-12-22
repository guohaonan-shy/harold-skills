package home

import (
	"fmt"
	"strings"
	"time"
)

// ExistingIssueBranch finds a unique local issue branch, then origin's when none is local.
// Multi-repository branches must be bound to project locally or change its home directory remotely.
func ExistingIssueBranch(repo, project, issue string, multi bool) (string, error) {
	prefix := "issue/" + issue + "-"
	var found []string
	for _, b := range refsUnder(repo, "refs/heads/issue/") {
		if !strings.HasPrefix(b, prefix) {
			continue
		}
		if !multi || BranchProject(repo, b) == project {
			found = append(found, b)
		}
	}
	if len(found) == 0 && git(repo, 0, "remote", "get-url", "origin").code == 0 {
		if r := git(repo, time.Minute, "fetch", "-q", "origin"); r.code != 0 {
			return "", fmt.Errorf("查询 origin 的 issue 分支失败：%s", r.text())
		}
		for _, b := range refsUnder(repo, "refs/remotes/origin/issue/") {
			if !strings.HasPrefix(b, "origin/"+prefix) {
				continue
			}
			if !multi {
				found = append(found, b)
				continue
			}
			if touched, ok := gitOut(repo, "diff", "--name-only", "HEAD..."+b, "--", "projects/"+project+"/"); ok && touched != "" {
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
	return "", fmt.Errorf("有几条项目 %s 的 #%s 的 issue 分支（%s），不知道用哪条：留一条再重跑", project, issue, strings.Join(found, "、"))
}

// BranchProject returns the project explicitly bound to a branch of repo.
func BranchProject(repo, branch string) string {
	name, _ := gitOut(repo, "config", "--get", projectKey(branch))
	return name
}

// SameRepository compares Git common directories, including linked worktrees and symlinks.
func SameRepository(a, b string) bool {
	x, ok := gitOut(a, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if !ok {
		return false
	}
	y, ok := gitOut(b, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return ok && realish(x) == realish(y)
}
