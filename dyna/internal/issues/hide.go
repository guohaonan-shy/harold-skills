package issues

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
)

type ghComment struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	Body        string `json:"body"`
	CreatedAt   string `json:"createdAt"`
	IsMinimized bool   `json:"isMinimized"`
}

const mutationMinimizeComment = `mutation($id: ID!) {
  minimizeComment(input: {subjectId: $id, classifier: OUTDATED}) {
    minimizedComment {
      isMinimized
    }
  }
}`

func githubComments(gh GH, n int) ([]ghComment, error) {
	raw, err := gh([]string{"issue", "view", fmt.Sprint(n), "--json", "comments"})
	if err != nil {
		return nil, err
	}
	var v struct {
		Comments []ghComment `json:"comments"`
	}
	if err := decode(raw, &v); err != nil {
		return nil, err
	}
	return v.Comments, nil
}

func minimizeGitHubComment(gh GH, id string) error {
	return graphql(gh, mutationMinimizeComment, map[string]any{"id": id}, nil)
}

func unhiddenGitHubIdeaLoop(comments []ghComment, excludeURL string) []ghComment {
	var out []ghComment
	for _, c := range comments {
		if c.IsMinimized || c.ID == "" {
			continue
		}
		if excludeURL != "" && c.URL == excludeURL {
			continue
		}
		if !IsIdeaLoopComment(c.Body) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func hideGitHubTargets(gh GH, targets []ghComment, prefix string) (int, error) {
	hidden := 0
	var failed []string
	for _, c := range targets {
		if err := minimizeGitHubComment(gh, c.ID); err != nil {
			ref := c.ID
			if c.URL != "" {
				ref = c.URL
			}
			failed = append(failed, fmt.Sprintf("%s（%v）", ref, err))
			continue
		}
		hidden++
	}
	if len(failed) > 0 {
		return hidden, fmt.Errorf("%s隐藏旧评论失败（%d/%d 条未隐藏：%s）；可重跑 `dyna issues hide` 补藏",
			prefix, len(failed), len(targets), strings.Join(failed, "；"))
	}
	return hidden, nil
}

// SupersedeGitHubComments minimizes all unhidden idea-loop comments on GitHub issue n except the comment at
// excludeURL (when non-empty).
func SupersedeGitHubComments(gh GH, n int, excludeURL string) (int, error) {
	comments, err := githubComments(gh, n)
	if err != nil {
		return 0, fmt.Errorf("新评论已发出，但读取旧评论失败（%v）；可重跑 `dyna issues hide` 补藏", err)
	}
	targets := unhiddenGitHubIdeaLoop(comments, excludeURL)
	return hideGitHubTargets(gh, targets, "新评论已发出，但")
}

func unhiddenLinearIdeaLoop(comments []LinearComment, excludeID string) []LinearComment {
	var out []LinearComment
	for _, c := range comments {
		// Linear's commentResolve mutation only accepts top-level root comments; replies with a parent are skipped.
		if c.ID == "" || c.ResolvedAt != "" || c.ParentID != "" {
			continue
		}
		if excludeID != "" && c.ID == excludeID {
			continue
		}
		if !IsIdeaLoopComment(c.Body) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func hideLinearTargets(lc *LinearClient, targets []LinearComment, prefix string) (int, error) {
	hidden := 0
	var failed []string
	for _, c := range targets {
		if err := lc.ResolveComment(c.ID); err != nil {
			ref := c.ID
			if c.URL != "" {
				ref = c.URL
			}
			failed = append(failed, fmt.Sprintf("%s（%v）", ref, err))
			continue
		}
		hidden++
	}
	if len(failed) > 0 {
		return hidden, fmt.Errorf("%s隐藏旧评论失败（%d/%d 条未隐藏：%s）；可重跑 `dyna issues hide` 补藏",
			prefix, len(failed), len(targets), strings.Join(failed, "；"))
	}
	return hidden, nil
}

// SupersedeLinearComments resolves all unhidden top-level idea-loop comments on a Linear issue except excludeID.
func SupersedeLinearComments(lc *LinearClient, issueIDOrKey, excludeID string) (int, error) {
	comments, err := lc.Comments(issueIDOrKey)
	if err != nil {
		return 0, fmt.Errorf("新评论已发出，但读取旧评论失败（%v）；可重跑 `dyna issues hide` 补藏", err)
	}
	targets := unhiddenLinearIdeaLoop(comments, excludeID)
	return hideLinearTargets(lc, targets, "新评论已发出，但")
}

// HideGitHubComments minimizes unhidden idea-loop comments on GitHub issue n. By default it keeps the newest
// unhidden idea-loop comment; with all=true it minimizes all of them. Human comments are never minimized.
func HideGitHubComments(gh GH, n int, all bool) (int, error) {
	comments, err := githubComments(gh, n)
	if err != nil {
		return 0, err
	}
	targets := unhiddenGitHubIdeaLoop(comments, "")
	sort.SliceStable(targets, func(a, b int) bool { return targets[a].CreatedAt < targets[b].CreatedAt })
	if !all && len(targets) > 0 {
		targets = targets[:len(targets)-1]
	}
	if len(targets) == 0 {
		return 0, nil
	}
	return hideGitHubTargets(gh, targets, "")
}

// HideLinearComments resolves unhidden top-level idea-loop comments on a Linear issue. By default it keeps the
// newest unhidden root idea-loop comment; with all=true it resolves all of them. Human comments and replies are
// never resolved.
func HideLinearComments(lc *LinearClient, r spec.IssueRef, all bool) (int, error) {
	key, err := linearKeyOf(r)
	if err != nil {
		return 0, err
	}
	comments, err := lc.Comments(key)
	if err != nil {
		return 0, err
	}
	targets := unhiddenLinearIdeaLoop(comments, "")
	if !all && len(targets) > 0 {
		targets = targets[:len(targets)-1]
	}
	if len(targets) == 0 {
		return 0, nil
	}
	return hideLinearTargets(lc, targets, "")
}

func hideCommand(d Deps) *cobra.Command {
	c := leaf("hide <docs> <n>", "隐藏 #n 上未隐藏的旧 idea-loop 评论（默认保留最新一条，--all 全部隐藏；绝不隐藏人手写评论；GitHub 标为 OUTDATED，Linear 调 commentResolve）", registry.CallerSession,
		"dyna issues read <docs> <n>", func(cmd *cobra.Command, args []string) error {
			s, err := d.open(cmd, "hide", arg(args, 0), "")
			if err != nil {
				return err
			}
			if len(args) < 2 {
				return fmt.Errorf("usage: dyna issues hide <docs> <issue 号> [--all]")
			}
			all, _ := cmd.Flags().GetBool("all")
			if s.linear {
				r, err := ref(args[1], "issue")
				if err != nil {
					return err
				}
				lc, err := s.linearClient()
				if err != nil {
					return err
				}
				hidden, err := HideLinearComments(lc, r, all)
				if err != nil {
					return err
				}
				if hidden == 0 {
					s.println(fmt.Sprintf("%s: 没有可隐藏的旧 idea-loop 评论", r.Key))
					return nil
				}
				s.println(fmt.Sprintf("%s: 已隐藏 %d 条 idea-loop 评论", r.Key, hidden))
				return nil
			}
			n, err := num(args[1], "issue")
			if err != nil {
				return err
			}
			hidden, err := HideGitHubComments(s.gh, n, all)
			if err != nil {
				return err
			}
			if hidden == 0 {
				s.println(fmt.Sprintf("#%d: 没有可隐藏的旧 idea-loop 评论", n))
				return nil
			}
			s.println(fmt.Sprintf("#%d: 已隐藏 %d 条 idea-loop 评论", n, hidden))
			return nil
		})
	c.Flags().Bool("all", false, "连最新一条 idea-loop 评论也一起隐藏（仍不隐藏人手写评论）")
	return c
}
