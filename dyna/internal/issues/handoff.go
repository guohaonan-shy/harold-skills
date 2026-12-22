package issues

import (
	"fmt"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/gitrun"
)

func checkHandoff(docs, from, to string, multi bool) error {
	if !multi {
		return nil
	}
	handoff := (from == "triage" && (to == "todo" || to == "in-design")) ||
		(from == "in-design" && to == "todo") ||
		(from == "in-progress" && (to == "triage" || to == "in-design"))
	if !handoff {
		return nil
	}
	root, err := gitrun.Run(docs, "rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("检查 home worktree 失败：%w；先用 dyna home commit 提交项目文档", err)
	}
	root = strings.TrimSpace(root)
	status, err := gitrun.Run(docs, "status", "--porcelain", "--untracked-files=all", "--", ".")
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("项目文档目录 %s 有未提交改动；先运行 dyna home commit \"保存跨阶段项目文档\" %q，再翻状态", docs, docs)
	}
	remotes, err := gitrun.Run(root, "remote")
	if err != nil {
		return err
	}
	hasOrigin := false
	for _, remote := range strings.Fields(remotes) {
		if remote == "origin" {
			hasOrigin = true
		}
	}
	if !hasOrigin {
		return nil
	}
	branch, err := gitrun.Run(root, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return fmt.Errorf("home worktree 当前不在分支上；先切回 issue 分支，再用 dyna git push --repo %q 推送", root)
	}
	branch = strings.TrimSpace(branch)
	fix := fmt.Sprintf("dyna git push --repo %q", root)
	if _, err := gitrun.Run(root, "fetch", "--quiet", "--no-tags", "origin", "refs/heads/"+branch); err != nil {
		return fmt.Errorf("无法确认 home 当前分支已推送到 origin/%s：%w；先运行 %s，再翻状态", branch, err, fix)
	}
	if _, err := gitrun.Run(root, "merge-base", "--is-ancestor", "HEAD", "FETCH_HEAD"); err != nil {
		return fmt.Errorf("home 当前分支 HEAD 尚未推送到 origin/%s；先运行 %s，再翻状态", branch, fix)
	}
	return nil
}
