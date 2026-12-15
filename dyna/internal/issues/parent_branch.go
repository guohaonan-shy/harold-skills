package issues

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
)

// UnmergedBranch is an integration branch of a parent issue that still has commits not merged into its base branch.
type UnmergedBranch struct {
	Repo    string
	Branch  string
	Base    string
	AheadBy int
}

type repoTarget struct {
	repo string
	base string // empty until resolved lazily
}

var devBaseBranchRe = regexp.MustCompile("(?m)^\\s*[-*]?\\s*基准分支\\s*[：:]\\s*`?([^`\\s]+)`?")

// readBaseBranchFromDev reads the base branch from DEVELOPMENT.md next to docs/ (under `## 分支`).
// Returns "" when the file or field is missing.
func readBaseBranchFromDev(docs string) string {
	abs, _ := filepath.Abs(docs)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(abs), "DEVELOPMENT.md"))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(b), "\n")
	inSection := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "## ") {
			if t == "## 分支" {
				inSection = true
				continue
			}
			if inSection {
				break
			}
		}
		if inSection {
			if m := devBaseBranchRe.FindStringSubmatch(l); m != nil {
				return strings.TrimSpace(m[1])
			}
		}
	}
	return ""
}

func defaultBranchOf(gh GH, repo string) string {
	out, err := gh([]string{"api", fmt.Sprintf("repos/%s", repo)})
	if err != nil {
		return "main"
	}
	var info struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := decode(out, &info); err != nil || info.DefaultBranch == "" {
		return "main"
	}
	return info.DefaultBranch
}

func targetRepos(docs, issueRepo string) (list []repoTarget, multi bool, err error) {
	rs, err := repos.Read(docs)
	if err != nil {
		return nil, false, err
	}
	if len(rs) > 0 {
		seen := map[string]bool{}
		for _, r := range rs {
			slug, err := r.GitHubRepo()
			if err != nil {
				return nil, true, err
			}
			low := strings.ToLower(slug)
			if seen[low] {
				continue
			}
			seen[low] = true
			list = append(list, repoTarget{repo: slug, base: r.Branch})
		}
		if issueRepo != "" && !seen[strings.ToLower(issueRepo)] {
			list = append([]repoTarget{{repo: issueRepo}}, list...)
		}
		return list, true, nil
	}
	if issueRepo == "" {
		return nil, false, nil
	}
	return []repoTarget{{repo: issueRepo}}, false, nil
}

func resolveBaseBranch(gh GH, docs string, t repoTarget) string {
	if t.base != "" {
		return t.base
	}
	if b := readBaseBranchFromDev(docs); b != "" {
		return b
	}
	return defaultBranchOf(gh, t.repo)
}

func matchingHeadBranches(gh GH, repo, prefix string) ([]string, error) {
	out, err := gh([]string{"api", fmt.Sprintf("repos/%s/git/matching-refs/heads/%s", repo, prefix)})
	if err != nil {
		return nil, err
	}
	var refs []struct {
		Ref string `json:"ref"`
	}
	if err := decode(out, &refs); err != nil {
		return nil, err
	}
	res := make([]string, 0, len(refs))
	for _, r := range refs {
		if b, ok := strings.CutPrefix(r.Ref, "refs/heads/"); ok && b != "" {
			res = append(res, b)
		}
	}
	return res, nil
}

func aheadBy(gh GH, repo, base, head string) (int, error) {
	out, err := gh([]string{"api", fmt.Sprintf("repos/%s/compare/%s...%s", repo, base, head)})
	if err != nil {
		return 0, err
	}
	var cmp struct {
		AheadBy int `json:"ahead_by"`
	}
	if err := decode(out, &cmp); err != nil {
		return 0, err
	}
	return cmp.AheadBy, nil
}

// unmergedParentBranches checks whether a parent issue still has integration branch commits not merged into its
// base branch across the project's repositories. It inspects remote branches matching `issue/<key>-` (plus lowercase
// when key has uppercase letters, e.g. Linear keys) as well as any non-base target branches observed on merged
// sub-issue PRs (extraByRepo). Any API error is returned (fail-closed) so the parent is never closed on uncertainty.
func unmergedParentBranches(gh GH, docs, key, issueRepo string, extraByRepo map[string][]string) ([]UnmergedBranch, bool, error) {
	if gh == nil {
		return nil, false, nil
	}
	targets, multi, err := targetRepos(docs, issueRepo)
	if err != nil {
		return nil, multi, err
	}
	var unmerged []UnmergedBranch
	for _, t := range targets {
		seen := map[string]bool{}
		var rawCandidates []string
		add := func(b string) {
			if b == "" || seen[b] {
				return
			}
			seen[b] = true
			rawCandidates = append(rawCandidates, b)
		}
		prefixes := []string{"issue/" + key + "-"}
		if low := strings.ToLower(key); low != key {
			prefixes = append(prefixes, "issue/"+low+"-")
		}
		for _, pfx := range prefixes {
			found, err := matchingHeadBranches(gh, t.repo, pfx)
			if err != nil {
				return nil, multi, fmt.Errorf("检查 %s 的父集成分支失败：%w", t.repo, err)
			}
			for _, b := range found {
				add(b)
			}
		}
		for r, bs := range extraByRepo {
			if strings.EqualFold(r, t.repo) {
				for _, b := range bs {
					add(b)
				}
			}
		}
		if len(rawCandidates) == 0 {
			continue
		}
		base := resolveBaseBranch(gh, docs, t)
		var candidates []string
		for _, b := range rawCandidates {
			if b != base {
				candidates = append(candidates, b)
			}
		}
		sort.Strings(candidates)
		for _, b := range candidates {
			ahead, err := aheadBy(gh, t.repo, base, b)
			if err != nil {
				return nil, multi, fmt.Errorf("比对 %s 分支 %s 与 %s 失败：%w", t.repo, b, base, err)
			}
			if ahead > 0 {
				unmerged = append(unmerged, UnmergedBranch{
					Repo:    t.repo,
					Branch:  b,
					Base:    base,
					AheadBy: ahead,
				})
			}
		}
	}
	return unmerged, multi, nil
}

func formatUnmergedParentProblem(id string, unmerged []UnmergedBranch, multi bool) string {
	parts := make([]string, 0, len(unmerged))
	for _, u := range unmerged {
		name := u.Branch
		if multi {
			name = u.Repo + ":" + u.Branch
		}
		parts = append(parts, fmt.Sprintf("%s（领先 %s %d 个提交）", name, u.Base, u.AheadBy))
	}
	return fmt.Sprintf("%s 的子 issue 已全关，但集成分支 %s尚未合入主分支，未自动翻成 done：请先开 PR 合入主分支", id, strings.Join(parts, "、"))
}
