package issues

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/repos"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/spec"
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
	base string
}

var devBaseBranchRe = regexp.MustCompile("(?m)^\\s*[-*]?\\s*基准分支\\s*[：:]\\s*`?([^`\\s]+)`?")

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
	b, err := defaultBranchOfStrict(gh, repo)
	if err != nil || b == "" {
		return "main"
	}
	return b
}

func defaultBranchOfStrict(gh GH, repo string) (string, error) {
	if gh == nil || repo == "" {
		return "main", nil
	}
	out, err := gh([]string{"api", fmt.Sprintf("repos/%s", repo)})
	if err != nil {
		return "", fmt.Errorf("查询 %s 默认分支失败：%w", repo, err)
	}
	var info struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := decode(out, &info); err != nil {
		return "", err
	}
	if info.DefaultBranch == "" {
		return "main", nil
	}
	return info.DefaultBranch, nil
}

func resolveProjectMainBranch(gh GH, docs, repo string, strict bool) (string, error) {
	if b := readBaseBranchFromDev(docs); b != "" {
		return b, nil
	}
	if strict {
		return defaultBranchOfStrict(gh, repo)
	}
	return defaultBranchOf(gh, repo), nil
}

// resolveIssueBaseBranch returns the target base branch for an issue of a single-repository project:
// the parent's integration branch when parentRef is in integration-branch mode, else the project's main branch.
// Multi-repository projects return ("", nil).
func resolveIssueBaseBranch(gh GH, docs, issueRepo, repo string, parentRef spec.IssueRef, mainBranch string, cache map[string]string) (string, error) {
	if repos.IsTable(ReadTracker(docs)) {
		return "", nil
	}
	target := repo
	if target == "" {
		target = issueRepo
	}
	if target == "" {
		return "", nil
	}
	if parentRef.IsKey() || parentRef.Num != 0 {
		key := parentRef.String()
		if cache != nil {
			if cached, ok := cache[key]; ok {
				if cached != "" {
					return cached, nil
				}
				goto fallbackMain
			}
		}
		branch, found, err := FindParentIntegrationBranch(gh, parentRef, issueRepo, target)
		if err != nil {
			return "", err
		}
		if cache != nil {
			cache[key] = branch
		}
		if found {
			return branch, nil
		}
	}
fallbackMain:
	if mainBranch != "" {
		return mainBranch, nil
	}
	return resolveBaseBranch(gh, docs, repoTarget{repo: target}), nil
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

// Fail-closed: any API error aborts so a parent issue is never closed on uncertainty.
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

func parentBranchPrefixes(key string) []string {
	prefixes := []string{"issue/" + key + "-"}
	if low := strings.ToLower(key); low != key {
		prefixes = append(prefixes, "issue/"+low+"-")
	}
	return prefixes
}

func matchingParentBranches(gh GH, repo, key string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, pfx := range parentBranchPrefixes(key) {
		found, err := matchingHeadBranches(gh, repo, pfx)
		if err != nil {
			return nil, err
		}
		for _, b := range found {
			if b == "" || seen[b] {
				continue
			}
			seen[b] = true
			out = append(out, b)
		}
	}
	sort.Strings(out)
	return out, nil
}

// FindParentIntegrationBranch resolves the integration branch of a parent issue in repo.
// Priority: (1) headRefName of an open (draft or ready) rollup PR attached to the parent in repo;
// (2) unique remote branch matching issue/<parent>-* (including lowercase for Linear keys).
// Returns ("", false, nil) when neither exists (direct-to-main mode), and errors on multiple matching branches
// without an open rollup PR or any API error.
func FindParentIntegrationBranch(gh GH, parentRef spec.IssueRef, issueRepo, repo string) (string, bool, error) {
	if gh == nil || repo == "" {
		return "", false, nil
	}
	var (
		prs []PR
		err error
	)
	if parentRef.IsKey() {
		prs, err = PRsOfLinear(gh, parentRef.Key, repo)
	} else {
		where := issueRepo
		if where == "" {
			where = repo
		}
		prs, err = prsIn(gh, parentRef.Num, where, repo)
	}
	if err != nil {
		return "", false, fmt.Errorf("查询 %s 在 %s 的汇总 PR 失败：%w", parentRef.Label(), repo, err)
	}
	return findParentIntegrationBranchWithPRs(gh, parentRef, repo, prs)
}

func findParentIntegrationBranchWithPRs(gh GH, parentRef spec.IssueRef, repo string, parentPRs []PR) (string, bool, error) {
	seenHeads := map[string]bool{}
	var openHeads []string
	for _, p := range parentPRs {
		if (p.State == "draft" || p.State == "ready") && p.HeadRef != "" && (repo == "" || p.Repo == "" || strings.EqualFold(p.Repo, repo)) {
			if !seenHeads[p.HeadRef] {
				seenHeads[p.HeadRef] = true
				openHeads = append(openHeads, p.HeadRef)
			}
		}
	}
	sort.Strings(openHeads)
	if len(openHeads) == 1 {
		return openHeads[0], true, nil
	}
	if len(openHeads) > 1 {
		return "", false, fmt.Errorf("%s 在 %s 挂着多条不同源分支的开着汇总 PR（%s），无法判断父集成分支", parentRef.Label(), repo, strings.Join(openHeads, "、"))
	}
	if gh == nil || repo == "" {
		return "", false, nil
	}
	matches, err := matchingParentBranches(gh, repo, parentRef.String())
	if err != nil {
		return "", false, fmt.Errorf("检查 %s 在 %s 的父集成分支失败：%w", parentRef.Label(), repo, err)
	}
	switch len(matches) {
	case 0:
		return "", false, nil
	case 1:
		return matches[0], true, nil
	default:
		return "", false, fmt.Errorf("%s 在 %s 匹配到多条父集成分支（%s），且没有开着的汇总 PR，无法判断基准分支：请先开汇总 PR 或删掉多余分支", parentRef.Label(), repo, strings.Join(matches, "、"))
	}
}

func hasOpenPR(prs []PR) bool {
	for _, p := range prs {
		if p.State == "draft" || p.State == "ready" {
			return true
		}
	}
	return false
}

func formatUnmergedBranchList(unmerged []UnmergedBranch, multi bool) string {
	parts := make([]string, 0, len(unmerged))
	for _, u := range unmerged {
		name := u.Branch
		if multi {
			name = u.Repo + ":" + u.Branch
		}
		parts = append(parts, fmt.Sprintf("%s（领先 %s %d 个提交）", name, u.Base, u.AheadBy))
	}
	return strings.Join(parts, "、")
}

func formatUnmergedParentProblem(id string, unmerged []UnmergedBranch, multi bool) string {
	return fmt.Sprintf("%s 的子 issue 已全关，但集成分支 %s尚未合入主分支，未自动翻成 done：请先开 PR 合入主分支", id, formatUnmergedBranchList(unmerged, multi))
}

func formatUnmergedParentRefusal(id string, unmerged []UnmergedBranch, multi bool) string {
	return fmt.Sprintf("%s 的集成分支 %s尚未合入主分支，不能翻成 done：请先开 PR 合入主分支", id, formatUnmergedBranchList(unmerged, multi))
}

var linearIssueURLRe = regexp.MustCompile(`^https?://linear\.app/[^/]+/issue/([A-Za-z][A-Za-z0-9]*-\d+)(?:/|$|\?)`)

func parseSessionIssueRef(raw string) (spec.IssueRef, error) {
	v := strings.TrimSpace(raw)
	if m := linearIssueURLRe.FindStringSubmatch(v); m != nil {
		return spec.IssueRef{Key: m[1]}, nil
	}
	v = strings.TrimPrefix(v, "#")
	return ref(v, "issue")
}

// ResolveSessionBase resolves the base ref for `dyna session open` on a single-repository project.
// When currentBase is empty or equals the project's main branch (with or without origin/), and the issue
// is a sub-issue of a parent in integration-branch mode, it returns "origin/<parent integration branch>".
// Custom non-main currentBase values are preserved. Multi-repository projects are untouched.
// Fails closed on remote query errors or ambiguous parent branches.
func ResolveSessionBase(d Deps, docs, issueArg, currentBase string) (string, error) {
	if docs == "" || strings.TrimSpace(issueArg) == "" || repos.IsTable(ReadTracker(docs)) {
		return currentBase, nil
	}
	r, err := parseSessionIssueRef(issueArg)
	if err != nil {
		return "", err
	}
	s, err := d.open(nil, "show", docs, "")
	if err != nil {
		return "", err
	}
	mainBranch, err := resolveProjectMainBranch(s.gh, s.docs, s.project.Repo, true)
	if err != nil {
		return "", err
	}
	if currentBase != "" && currentBase != mainBranch && currentBase != "origin/"+mainBranch {
		return currentBase, nil
	}

	var (
		parentRef spec.IssueRef
		issueRepo string
		target    = s.project.Repo
	)
	if s.linear || r.IsKey() {
		if !r.IsKey() {
			return "", fmt.Errorf("Linear issue 号应为 KEY-123 形式（给的是「%s」）", issueArg)
		}
		lc, err := s.linearClient()
		if err != nil {
			return "", err
		}
		it, err := lc.Issue(r.Key)
		if err != nil {
			return "", err
		}
		if it.ParentKey != "" {
			parentRef = spec.IssueRef{Key: it.ParentKey}
		}
	} else {
		it, err := ReadIssue(s.gh, r.Num)
		if err != nil {
			return "", err
		}
		issueRepo = it.Repo
		if target == "" {
			target = it.Repo
		}
		if it.Parent != 0 {
			parentRef = spec.IssueRef{Num: it.Parent}
		}
	}
	if !parentRef.IsKey() && parentRef.Num == 0 {
		return currentBase, nil
	}
	branch, found, err := FindParentIntegrationBranch(s.gh, parentRef, issueRepo, target)
	if err != nil {
		return "", err
	}
	if found {
		return "origin/" + branch, nil
	}
	return currentBase, nil
}

func parentIntegrationBranch(gh GH, docs string, parentRef spec.IssueRef, issueRepo string, parentPRs []PR) (string, bool, error) {
	if gh == nil {
		return "", false, nil
	}
	targets, multi, err := targetRepos(docs, issueRepo)
	if err != nil {
		return "", false, err
	}
	for _, t := range targets {
		var (
			branch string
			found  bool
		)
		if parentPRs != nil {
			branch, found, err = findParentIntegrationBranchWithPRs(gh, parentRef, t.repo, parentPRs)
		} else {
			branch, found, err = FindParentIntegrationBranch(gh, parentRef, issueRepo, t.repo)
		}
		if err != nil {
			return "", false, err
		}
		if found {
			if multi {
				return t.repo + ":" + branch, true, nil
			}
			return branch, true, nil
		}
	}
	return "", false, nil
}

func formatCrossGroupBlockRefusal(docs string, targetRef, blockerRef, parentRef spec.IssueRef, branch string) string {
	return fmt.Sprintf("%s 是集成分支父 issue %s（分支 %s）的子 issue，非同组 issue %s 不能直接依赖子 issue：请改为依赖父 issue，运行 dyna issues block add %s %s %s",
		blockerRef.Label(), parentRef.Label(), branch, targetRef.Label(), docs, targetRef.String(), parentRef.String())
}

func formatCrossGroupBlockProblem(docs string, targetRef, blockerRef, parentRef spec.IssueRef, branch string) string {
	return fmt.Sprintf("%s 被非同组的集成分支子 issue %s（父 issue %s，分支 %s）挡着：请改挂父 issue（dyna issues block remove %s %s %s && dyna issues block add %s %s %s）",
		targetRef.Label(), blockerRef.Label(), parentRef.Label(), branch, docs, targetRef.String(), blockerRef.String(), docs, targetRef.String(), parentRef.String())
}
